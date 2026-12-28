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
	AgentName       string
	NestingDepth    int
	HasParent       bool
	StepCount       int
	LastModified    time.Time
	LastUserInput   time.Time
	AppDataDir      string
	DiskSizeBytes   int64
	HasLocalDB      bool
	Archived        bool
	OriginDBPath    string
}

var (
	pbtxtTitleRe    = regexp.MustCompile(`title:"((?:\\.|[^"\\])*)"`)
	pbtxtArchivedRe = regexp.MustCompile(`\barchived\s*:\s*true\b`)
)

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

// IsSubagent reports whether this row is a child/subagent session that should be hidden from top-level lists.
func (r RawSession) IsSubagent() bool {
	return r.ParentID != "" || r.HasParent || r.NestingDepth > 0 || r.AgentName != ""
}

// LoadSessions reads sessions strictly from either cliHome (desktopMode=false) or appHome (desktopMode=true).
// Subagent sessions are excluded.
func LoadSessions(cliHome, appHome string, desktopMode bool) ([]RawSession, error) {
	if !desktopMode {
		cliDB := filepath.Join(cliHome, "conversation_summaries.db")
		cliRows, err := readSummaryDB(cliDB, cliHome)
		if err != nil {
			return nil, fmt.Errorf("read cli db %s: %w", cliDB, err)
		}
		out := make([]RawSession, 0, len(cliRows))
		for _, r := range cliRows {
			if r.IsSubagent() {
				continue
			}
			isCLI := r.AppDataDir == "antigravity-cli" || (r.AppDataDir == "" && r.HasLocalDB)
			if !isCLI {
				continue
			}
			if r.AppDataDir == "" {
				r.AppDataDir = "antigravity-cli"
			}
			out = append(out, r)
		}
		return out, nil
	}

	if appHome == "" {
		return nil, nil
	}
	appDB := filepath.Join(appHome, "conversation_summaries.db")
	appRows, err := readSummaryDB(appDB, appHome)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read desktop db %s: %w", appDB, err)
	}
	out := make([]RawSession, 0, len(appRows))
	for _, r := range appRows {
		if r.IsSubagent() {
			continue
		}
		isDesktop := r.AppDataDir == "antigravity" || (r.AppDataDir == "" && r.HasLocalDB)
		if !isDesktop {
			continue
		}
		if r.AppDataDir == "" {
			r.AppDataDir = "antigravity"
		}
		out = append(out, r)
	}
	return out, nil
}

// LoadAllSessions reads non-subagent sessions from both cliHome and appHome, deduplicated by ID.
func LoadAllSessions(cliHome, appHome string) ([]RawSession, error) {
	cliOut, cliErr := LoadSessions(cliHome, appHome, false)
	deskOut, deskErr := LoadSessions(cliHome, appHome, true)
	if cliErr != nil && len(deskOut) == 0 {
		return nil, cliErr
	}
	if cliErr != nil && deskErr != nil {
		return nil, cliErr
	}
	seen := make(map[string]bool, len(cliOut)+len(deskOut))
	out := make([]RawSession, 0, len(cliOut)+len(deskOut))
	for _, r := range cliOut {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
		}
	}
	for _, r := range deskOut {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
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

	parented := make(map[string]bool)
	var hasParentsTable int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='conversation_parents'`).Scan(&hasParentsTable); err == nil && hasParentsTable > 0 {
		if prows, err := db.Query(`SELECT conversation_id FROM conversation_parents`); err == nil {
			for prows.Next() {
				var cid string
				if err := prows.Scan(&cid); err == nil && strings.TrimSpace(cid) != "" {
					parented[strings.TrimSpace(cid)] = true
				}
			}
			prows.Close()
		}
	}

	archivedInFTS := make(map[string]bool)
	if arows, err := db.Query(`SELECT DISTINCT conversation_id FROM conversations_fts WHERE archived = 1`); err == nil {
		for arows.Next() {
			var cid string
			if err := arows.Scan(&cid); err == nil && strings.TrimSpace(cid) != "" {
				archivedInFTS[strings.TrimSpace(cid)] = true
			}
		}
		arows.Close()
	}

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
			COALESCE(agent_name, ''),
			COALESCE(nesting_depth, 0),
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
			parentID, agentName                string
			userInputStr, appDir, groupID      string
			stepCount, nestingDepth            int
		)
		if err := rows.Scan(
			&id, &title, &preview, &stepCount, &modStr, &wsJSON,
			&status, &source, &projectID, &parentID, &agentName, &nestingDepth, &userInputStr, &appDir, &groupID,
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
			AgentName:      strings.TrimSpace(agentName),
			NestingDepth:   nestingDepth,
			HasParent:      parented[strings.TrimSpace(id)],
			StepCount:      stepCount,
			LastModified:   ParseTimestamp(modStr),
			LastUserInput:  ParseTimestamp(userInputStr),
			AppDataDir:     strings.TrimSpace(appDir),
			OriginDBPath:   dbPath,
		}

		// Resolve annotation title, archived status, & local conversation DB size.
		annoPath := filepath.Join(homeDir, "annotations", id+".pbtxt")
		annoTitle, annoArchived, annoExists := ReadAnnotation(annoPath)
		if annoTitle != "" {
			s.AnnotationTitle = annoTitle
		}
		if annoExists {
			s.Archived = annoArchived
		} else {
			s.Archived = archivedInFTS[strings.TrimSpace(id)]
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

// ReadAnnotation extracts title and archived status from an annotations/*.pbtxt file.
func ReadAnnotation(pbtxtPath string) (title string, archived bool, exists bool) {
	data, err := os.ReadFile(pbtxtPath)
	if err != nil {
		return "", false, false
	}
	exists = true
	archived = pbtxtArchivedRe.Match(data)
	if m := pbtxtTitleRe.FindSubmatch(data); len(m) >= 2 {
		raw := `"` + string(m[1]) + `"`
		if unquoted, err := strconv.Unquote(raw); err == nil {
			title = strings.TrimSpace(unquoted)
		} else {
			title = strings.TrimSpace(string(m[1]))
		}
	}
	return title, archived, true
}

// ReadAnnotationTitle extracts the title field from an annotations/*.pbtxt file.
func ReadAnnotationTitle(pbtxtPath string) string {
	title, _, _ := ReadAnnotation(pbtxtPath)
	return title
}

// DataFingerprint returns a fast filesystem fingerprint of the active source's summary DB, WAL,
// and annotations directory so the TUI can detect external changes without running SQLite queries on every tick.
func DataFingerprint(cliHome, appHome string, desktopMode bool) string {
	var sb strings.Builder
	if desktopMode {
		appendHomeFP(&sb, appHome)
	} else {
		appendHomeFP(&sb, cliHome)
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
