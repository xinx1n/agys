package agy

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	_ "modernc.org/sqlite"
)

// BackupFileEntry records a single file snapshotted prior to an in-place relocate.
type BackupFileEntry struct {
	RelPath    string `json:"rel_path"`
	BackupName string `json:"backup_name"`
	Existed    bool   `json:"existed"`
}

// BackupManifest describes a backup snapshot created by RelocateSessions.
type BackupManifest struct {
	BackupID   string            `json:"backup_id"`
	CreatedAt  time.Time         `json:"created_at"`
	CLIHome    string            `json:"cli_home"`
	SessionIDs []string          `json:"session_ids"`
	OldDir     string            `json:"old_dir"`
	NewDir     string            `json:"new_dir"`
	Files      []BackupFileEntry `json:"files"`
}

// RelocateRequest configures an in-place directory relocation for one or more sessions.
type RelocateRequest struct {
	CLIHome    string
	BackupRoot string
	SessionIDs []string
	OldDir     string
	NewDir     string
}

// RelocateResult summarizes a completed in-place directory relocation.
type RelocateResult struct {
	BackupID     string
	BackupDir    string
	RelocatedIDs []string
}

// EncodeFileURI converts a local directory path to agy's canonical file:// URI.
func EncodeFileURI(absPath string) string {
	clean := filepath.ToSlash(filepath.Clean(absPath))
	u := url.URL{
		Scheme: "file",
		Path:   clean,
	}
	return u.String()
}

// RelocateSessions safely rebinds the workspace directory of target CLI conversations
// in-place across conversations/<id>.db, conversation_summaries.db, and jetbox_summaries_proto.pb,
// creating a complete restorable backup beforehand.
func RelocateSessions(req RelocateRequest) (*RelocateResult, error) {
	if len(req.SessionIDs) == 0 {
		return nil, errors.New(i18n.T("no sessions specified to update", "未指定需要修改目录的会话"))
	}
	newDir := filepath.Clean(strings.TrimSpace(req.NewDir))
	if newDir == "" || newDir == "." {
		return nil, errors.New(i18n.T("target directory cannot be empty", "目标目录不能为空"))
	}
	info, err := os.Stat(newDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf(i18n.T("target directory does not exist or is not a folder: %s", "目标目录不存在或不是文件夹: %s"), newDir)
	}
	newDir = config.CanonicalCasePath(newDir)
	oldDir := ""
	if strings.TrimSpace(req.OldDir) != "" {
		oldDir = filepath.Clean(strings.TrimSpace(req.OldDir))
		if oldDir == newDir {
			return nil, errors.New(i18n.T("target directory is the same as the original directory", "目标目录与原目录相同，无需修改"))
		}
	}

	summaryDBPath := filepath.Join(req.CLIHome, "conversation_summaries.db")
	targetSet := make(map[string]bool, len(req.SessionIDs))
	uniqueIDs := make([]string, 0, len(req.SessionIDs))
	for _, id := range req.SessionIDs {
		id = strings.TrimSpace(id)
		if id != "" && !targetSet[id] {
			targetSet[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	if len(uniqueIDs) == 0 {
		return nil, errors.New(i18n.T("no valid session IDs specified", "未指定有效的会话 ID"))
	}

	// Step 1: Read-only validation (ensure every target exists, is IDLE, and collect exact old URI variants).
	roDB, err := OpenReadOnly(summaryDBPath)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("failed to read agy index db: %w", "无法读取 agy 索引库: %w"), err)
	}
	oldURIs := make(map[string]bool)
	oldPaths := make(map[string]bool)
	if oldDir != "" {
		oldPaths[oldDir] = true
		oldURIs[EncodeFileURI(oldDir)] = true
		oldURIs["file://"+filepath.ToSlash(oldDir)] = true
	}

	for _, id := range uniqueIDs {
		var status, wsJSON string
		err := roDB.QueryRow(`SELECT COALESCE(status,''), COALESCE(workspace_uris,'') FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&status, &wsJSON)
		if err == sql.ErrNoRows {
			roDB.Close()
			return nil, fmt.Errorf(i18n.T("session not found in agy index db: %s", "会话不存在于 agy 索引库: %s"), id)
		}
		if err != nil {
			roDB.Close()
			return nil, err
		}
		if strings.Contains(strings.ToUpper(status), "RUNNING") {
			roDB.Close()
			return nil, fmt.Errorf(i18n.T("session %s is RUNNING; finish it before changing directory", "会话 %s 正在运行中 (RUNNING)，请先结束对话再修改目录"), id[:min(8, len(id))])
		}
		var uris []string
		if wsJSON != "" && wsJSON != "[]" {
			_ = json.Unmarshal([]byte(wsJSON), &uris)
		}
		for _, u := range uris {
			decoded := DecodeWorkspaceURI(u)
			if oldDir == "" || decoded == oldDir {
				oldURIs[u] = true
				oldURIs[strings.TrimRight(u, "/")] = true
				if decoded != "" {
					oldPaths[decoded] = true
					oldURIs[EncodeFileURI(decoded)] = true
					oldURIs["file://"+filepath.ToSlash(decoded)] = true
				}
			}
		}
	}
	roDB.Close()

	// Step 2: Create full backup snapshot before mutating anything.
	shortTag := uniqueIDs[0]
	if len(shortTag) > 8 {
		shortTag = shortTag[:8]
	}
	backupID := fmt.Sprintf("%s_%s", time.Now().Format("20060102-150405"), shortTag)
	if len(uniqueIDs) > 1 {
		backupID += fmt.Sprintf("_batch%d", len(uniqueIDs))
	}
	backupDir := filepath.Join(req.BackupRoot, backupID)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf(i18n.T("failed to create backup directory: %w", "创建备份目录失败: %w"), err)
	}

	relFiles := []string{
		"conversation_summaries.db",
		"conversation_summaries.db-wal",
		"conversation_summaries.db-shm",
		"jetbox_summaries_proto.pb",
	}
	for _, id := range uniqueIDs {
		relFiles = append(relFiles,
			filepath.Join("conversations", id+".db"),
			filepath.Join("conversations", id+".db-wal"),
			filepath.Join("conversations", id+".db-shm"),
		)
	}

	manifest := BackupManifest{
		BackupID:   backupID,
		CreatedAt:  time.Now(),
		CLIHome:    req.CLIHome,
		SessionIDs: uniqueIDs,
		OldDir:     oldDir,
		NewDir:     newDir,
	}
	for idx, rel := range relFiles {
		src := filepath.Join(req.CLIHome, rel)
		bname := fmt.Sprintf("%03d_%s", idx, strings.ReplaceAll(rel, string(filepath.Separator), "__"))
		entry := BackupFileEntry{
			RelPath:    rel,
			BackupName: bname,
		}
		if _, err := os.Stat(src); err == nil {
			entry.Existed = true
			if err := copyFile(src, filepath.Join(backupDir, bname)); err != nil {
				return nil, fmt.Errorf(i18n.T("failed to back up file (%s): %w", "备份文件失败 (%s): %w"), rel, err)
			}
		}
		manifest.Files = append(manifest.Files, entry)
	}
	mBytes, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(backupDir, "manifest.json"), mBytes, 0o644); err != nil {
		return nil, fmt.Errorf(i18n.T("failed to write backup manifest: %w", "写入备份清单失败: %w"), err)
	}

	// Build URI replacer.
	newURI := EncodeFileURI(newDir)
	uriReplacer := func(s string) (string, bool) {
		trimmed := strings.TrimRight(s, "/")
		if oldURIs[s] || oldURIs[trimmed] {
			return newURI, true
		}
		return "", false
	}

	// Step 3: Update each target conversations/<id>.db (trajectory_metadata_blob).
	for _, id := range uniqueIDs {
		convDBPath := filepath.Join(req.CLIHome, "conversations", id+".db")
		if _, err := os.Stat(convDBPath); err != nil {
			continue
		}
		if err := rewriteConversationDB(convDBPath, uriReplacer); err != nil {
			return nil, fmt.Errorf(i18n.T("failed to update session db %s (restore with agys rollback %s): %w", "更新会话库 %s 失败 (可用 agys rollback %s 还原): %w"), id[:min(8, len(id))], backupID, err)
		}
	}

	// Step 4: Update conversation_summaries.db (workspace_uris, raw_summary, conversations_fts).
	if err := rewriteSummaryDB(summaryDBPath, uniqueIDs, oldURIs, oldPaths, newDir, newURI, uriReplacer); err != nil {
		return nil, fmt.Errorf(i18n.T("failed to update index db (restore with agys rollback %s): %w", "更新索引库失败 (可用 agys rollback %s 还原): %w"), backupID, err)
	}

	// Step 5: Update jetbox_summaries_proto.pb if present.
	jetboxPath := filepath.Join(req.CLIHome, "jetbox_summaries_proto.pb")
	if jbData, err := os.ReadFile(jetboxPath); err == nil && len(jbData) > 0 {
		if updated, count, err := RewriteJetboxSummaryEntries(jbData, targetSet, uriReplacer); err == nil && count > 0 {
			_ = writeFileAtomic(jetboxPath, updated, 0o600)
		}
	}

	return &RelocateResult{
		BackupID:     backupID,
		BackupDir:    backupDir,
		RelocatedIDs: uniqueIDs,
	}, nil
}

func openReadWrite(dbPath string) (*sql.DB, error) {
	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(dbPath),
	}
	q := u.Query()
	q.Set("_busy_timeout", "5000")
	u.RawQuery = q.Encode()
	return sql.Open("sqlite", u.String())
}

func rewriteConversationDB(dbPath string, replacer func(string) (string, bool)) error {
	db, err := openReadWrite(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id, data FROM trajectory_metadata_blob`)
	if err != nil {
		return err
	}
	type blobRow struct {
		id   string
		data []byte
	}
	var updates []blobRow
	for rows.Next() {
		var id string
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			rows.Close()
			return err
		}
		if len(data) == 0 {
			continue
		}
		rewritten, count, err := RewriteProtoStrings(data, replacer)
		if err != nil {
			rows.Close()
			return err
		}
		if count > 0 {
			updates = append(updates, blobRow{id: id, data: rewritten})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, u := range updates {
		if _, err := tx.Exec(`UPDATE trajectory_metadata_blob SET data = ? WHERE id = ?`, u.data, u.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func rewriteSummaryDB(
	dbPath string,
	ids []string,
	oldURIs map[string]bool,
	oldPaths map[string]bool,
	newDir string,
	newURI string,
	replacer func(string) (string, bool),
) error {
	db, err := openReadWrite(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, id := range ids {
		var wsJSON string
		var rawSummary []byte
		if err := tx.QueryRow(`SELECT COALESCE(workspace_uris,''), raw_summary FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&wsJSON, &rawSummary); err != nil {
			return err
		}

		// Update workspace_uris JSON array
		var uris []string
		if wsJSON != "" && wsJSON != "[]" {
			_ = json.Unmarshal([]byte(wsJSON), &uris)
		}
		var newURIs []string
		replacedAny := false
		seenURI := make(map[string]bool)
		for _, u := range uris {
			if oldURIs[u] || oldURIs[strings.TrimRight(u, "/")] {
				if !seenURI[newURI] {
					newURIs = append(newURIs, newURI)
					seenURI[newURI] = true
				}
				replacedAny = true
			} else if !seenURI[u] {
				newURIs = append(newURIs, u)
				seenURI[u] = true
			}
		}
		if !replacedAny {
			if !seenURI[newURI] {
				newURIs = append([]string{newURI}, newURIs...)
			}
		}
		newWSBytes, _ := json.Marshal(newURIs)

		// Update raw_summary protobuf
		newRaw := rawSummary
		if len(rawSummary) > 0 {
			if rewritten, count, err := RewriteProtoStrings(rawSummary, replacer); err == nil && count > 0 {
				newRaw = rewritten
			}
		}

		if _, err := tx.Exec(`UPDATE conversation_summaries SET workspace_uris = ?, raw_summary = ? WHERE conversation_id = ?`, string(newWSBytes), newRaw, id); err != nil {
			return err
		}

		// Update FTS5 workspace column if table exists
		var hasFTS int
		_ = tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='conversations_fts'`).Scan(&hasFTS)
		if hasFTS > 0 {
			type ftsRow struct {
				rowid int64
				ws    string
			}
			frows, err := tx.Query(`SELECT rowid, COALESCE(workspace,'') FROM conversations_fts WHERE conversation_id = ?`, id)
			if err == nil {
				var fUpdates []ftsRow
				for frows.Next() {
					var rid int64
					var ws string
					if err := frows.Scan(&rid, &ws); err == nil {
						updatedWS := replaceWorkspaceText(ws, oldPaths, oldURIs, newDir)
						if updatedWS != ws {
							fUpdates = append(fUpdates, ftsRow{rowid: rid, ws: updatedWS})
						}
					}
				}
				frows.Close()
				for _, fu := range fUpdates {
					_, _ = tx.Exec(`UPDATE conversations_fts SET workspace = ? WHERE rowid = ?`, fu.ws, fu.rowid)
				}
			}
		}
	}

	return tx.Commit()
}

func replaceWorkspaceText(ws string, oldPaths, oldURIs map[string]bool, newDir string) string {
	if ws == "" {
		return newDir
	}
	res := ws
	for p := range oldPaths {
		if p != "" {
			res = strings.ReplaceAll(res, p, newDir)
		}
	}
	for u := range oldURIs {
		if u != "" {
			res = strings.ReplaceAll(res, u, EncodeFileURI(newDir))
		}
	}
	return res
}

// ListBackups lists all available relocate backups sorted newest first.
func ListBackups(backupRoot string) ([]BackupManifest, error) {
	entries, err := os.ReadDir(backupRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []BackupManifest
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		mPath := filepath.Join(backupRoot, e.Name(), "manifest.json")
		data, err := os.ReadFile(mPath)
		if err != nil {
			continue
		}
		var m BackupManifest
		if err := json.Unmarshal(data, &m); err == nil {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// RollbackBackup restores all files from a previously created backup snapshot.
func RollbackBackup(backupRoot, backupID string) (*BackupManifest, error) {
	backupDir := filepath.Join(backupRoot, backupID)
	data, err := os.ReadFile(filepath.Join(backupDir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf(i18n.T("backup %s not found: %w", "未找到备份 %s: %w"), backupID, err)
	}
	var m BackupManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}

	for _, f := range m.Files {
		dst := filepath.Join(m.CLIHome, f.RelPath)
		if !f.Existed {
			// Remove any -wal/-shm created after backup
			if strings.HasSuffix(f.RelPath, "-wal") || strings.HasSuffix(f.RelPath, "-shm") {
				_ = os.Remove(dst)
			}
			continue
		}
		src := filepath.Join(backupDir, f.BackupName)
		content, err := os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("failed to read backup file (%s): %w", "读取备份文件失败 (%s): %w"), f.BackupName, err)
		}
		if err := writeFileAtomic(dst, content, 0o600); err != nil {
			return nil, fmt.Errorf(i18n.T("failed to restore file (%s): %w", "恢复文件失败 (%s): %w"), f.RelPath, err)
		}
	}
	return &m, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".agys.tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
