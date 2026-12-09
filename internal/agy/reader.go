package agy

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// RawSession represents a session read directly from agy's local read-only files.
type RawSession struct {
	ID              string
	Title           string
	Preview         string
	AnnotationTitle string
	WorkspacePaths  []string
	Status          string
	Source          string
	ProjectID       string
	GroupID         string
	ParentID        string
	StepCount       int
	LastModified    time.Time
	LastUserInput   time.Time
	AppDataDir      string
	DiskSizeBytes   int64
	HasLocalDB      bool
	OriginDBPath    string
}

var pbtxtTitleRe = regexp.MustCompile(`title:"((?:\\.|[^"\\])*)"`)

// OpenReadOnly opens an existing SQLite database in strict read-only mode.
func OpenReadOnly(dbPath string) (*sql.DB, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}
	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(dbPath),
	}
	q := u.Query()
	q.Set("mode", "ro")
	q.Set("_busy_timeout", "2000")
	q.Set("_query_only", "1")
	u.RawQuery = q.Encode()
	return sql.Open("sqlite", u.String())
}

// LoadSessions reads sessions from cliHome (and optionally appHome) without modifying agy data.
func LoadSessions(cliHome, appHome string, includeApp bool) ([]RawSession, error) {
	cliDB := filepath.Join(cliHome, "conversation_summaries.db")
	cliRows, err := readSummaryDB(cliDB, cliHome)
	if err != nil {
		return nil, fmt.Errorf("read cli db %s: %w", cliDB, err)
	}

	seen := make(map[string]bool, len(cliRows))
	out := make([]RawSession, 0, len(cliRows))
	for _, r := range cliRows {
		isCLI := r.AppDataDir == "antigravity-cli" || r.HasLocalDB
		if !includeApp && !isCLI {
			continue
		}
		seen[r.ID] = true
		out = append(out, r)
	}

	if includeApp && appHome != "" && appHome != cliHome {
		appDB := filepath.Join(appHome, "conversation_summaries.db")
		if _, err := os.Stat(appDB); err == nil {
			appRows, err := readSummaryDB(appDB, appHome)
			if err == nil {
				for _, r := range appRows {
					if seen[r.ID] {
						continue
					}
					if r.AppDataDir == "" {
						r.AppDataDir = "antigravity"
					}
					seen[r.ID] = true
					out = append(out, r)
				}
			}
		}
	}

	return out, nil
}

func readSummaryDB(dbPath, homeDir string) ([]RawSession, error) {
	db, err := OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	const query = `
		SELECT
			conversation_id,
			COALESCE(title, ''),
			COALESCE(preview, ''),
			COALESCE(step_count, 0),
			COALESCE(last_modified_time, ''),
			COALESCE(workspace_uris, ''),
			COALESCE(status, ''),
			COALESCE(source, ''),
			COALESCE(project_id, ''),
			COALESCE(parent_conversation_id, ''),
			COALESCE(last_user_input_time, ''),
			COALESCE(app_data_dir, ''),
			COALESCE(group_id, '')
		FROM conversation_summaries
		ORDER BY last_modified_time DESC`

	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []RawSession
	for rows.Next() {
		var (
			id, title, preview, modStr, wsJSON string
			status, source, projectID          string
			parentID, userInputStr, appDir     string
			groupID                            string
			stepCount                          int
		)
		if err := rows.Scan(
			&id, &title, &preview, &stepCount, &modStr, &wsJSON,
			&status, &source, &projectID, &parentID, &userInputStr, &appDir, &groupID,
		); err != nil {
			return nil, err
		}

		s := RawSession{
			ID:             id,
			Title:          strings.TrimSpace(title),
			Preview:        strings.TrimSpace(preview),
			WorkspacePaths: ParseWorkspaceURIs(wsJSON),
			Status:         strings.TrimSpace(status),
			Source:         strings.TrimSpace(source),
			ProjectID:      strings.TrimSpace(projectID),
			GroupID:        strings.TrimSpace(groupID),
			ParentID:       strings.TrimSpace(parentID),
			StepCount:      stepCount,
			LastModified:   ParseTimestamp(modStr),
			LastUserInput:  ParseTimestamp(userInputStr),
			AppDataDir:     strings.TrimSpace(appDir),
			OriginDBPath:   dbPath,
		}

		// Resolve annotation title & local conversation DB size.
		annoPath := filepath.Join(homeDir, "annotations", id+".pbtxt")
		if annoTitle := ReadAnnotationTitle(annoPath); annoTitle != "" {
			s.AnnotationTitle = annoTitle
		}
		convFile := filepath.Join(homeDir, "conversations", id+".db")
		if info, err := os.Stat(convFile); err == nil {
			s.HasLocalDB = true
			s.DiskSizeBytes = info.Size()
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, nil
}

// ParseWorkspaceURIs decodes a JSON array of file:// URIs into clean local filesystem paths.
func ParseWorkspaceURIs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" || raw == "null" {
		return nil
	}
	var uris []string
	if err := json.Unmarshal([]byte(raw), &uris); err != nil {
		return nil
	}
	out := make([]string, 0, len(uris))
	seen := make(map[string]bool, len(uris))
	for _, u := range uris {
		p := DecodeWorkspaceURI(u)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// DecodeWorkspaceURI converts a file:// URI (percent-encoded or raw UTF-8) to a clean path.
func DecodeWorkspaceURI(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}
	if strings.HasPrefix(uri, "file://") {
		p := strings.TrimPrefix(uri, "file://")
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
		return filepath.Clean(p)
	}
	if unescaped, err := url.PathUnescape(uri); err == nil {
		return filepath.Clean(unescaped)
	}
	return filepath.Clean(uri)
}

// ParseTimestamp parses SQLite timestamp strings from conversation_summaries into local time.
func ParseTimestamp(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		time.RFC3339Nano,
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local()
		}
	}
	return time.Time{}
}

// ReadAnnotationTitle extracts the title field from an annotations/*.pbtxt file.
func ReadAnnotationTitle(pbtxtPath string) string {
	data, err := os.ReadFile(pbtxtPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ""
		}
		return ""
	}
	m := pbtxtTitleRe.FindSubmatch(data)
	if len(m) < 2 {
		return ""
	}
	raw := `"` + string(m[1]) + `"`
	if unquoted, err := strconv.Unquote(raw); err == nil {
		return strings.TrimSpace(unquoted)
	}
	return strings.TrimSpace(string(m[1]))
}

// DataFingerprint returns a fast filesystem fingerprint of agy's summary DB, WAL,
// and annotations directory so the TUI can detect external changes (e.g. renames in agy CLI)
// without running SQLite queries on every tick.
func DataFingerprint(cliHome, appHome string, includeApp bool) string {
	var sb strings.Builder
	appendHomeFP(&sb, cliHome)
	if includeApp && appHome != "" && appHome != cliHome {
		sb.WriteByte('|')
		appendHomeFP(&sb, appHome)
	}
	return sb.String()
}

func appendHomeFP(sb *strings.Builder, home string) {
	if home == "" {
		return
	}
	for _, name := range []string{"conversation_summaries.db", "conversation_summaries.db-wal"} {
		p := filepath.Join(home, name)
		if info, err := os.Stat(p); err == nil {
			fmt.Fprintf(sb, "%s:%d:%d;", name, info.Size(), info.ModTime().UnixNano())
		}
	}
	annoDir := filepath.Join(home, "annotations")
	entries, err := os.ReadDir(annoDir)
	if err != nil {
		return
	}
	var maxMod int64
	var totalSize int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			totalSize += info.Size()
			if ns := info.ModTime().UnixNano(); ns > maxMod {
				maxMod = ns
			}
		}
	}
	fmt.Fprintf(sb, "anno:%d:%d:%d;", len(entries), totalSize, maxMod)
}
