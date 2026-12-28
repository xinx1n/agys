package agy

import (
	"crypto/rand"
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
	BackupID     string            `json:"backup_id"`
	CreatedAt    time.Time         `json:"created_at"`
	CLIHome      string            `json:"cli_home"`
	IsDesktop    bool              `json:"is_desktop,omitempty"`
	SessionIDs   []string          `json:"session_ids"`
	OldDir       string            `json:"old_dir"`
	NewDir       string            `json:"new_dir"`
	Files        []BackupFileEntry `json:"files"`
	CreatedFiles []string          `json:"created_files,omitempty"`
}

// RelocateRequest configures an in-place directory or Desktop project relocation for one or more sessions.
type RelocateRequest struct {
	CLIHome                string
	BackupRoot             string
	SessionIDs             []string
	OldDir                 string
	NewDir                 string
	IsDesktop              bool
	ProjectsDir            string
	TargetProjectID        string
	TargetProjectName      string
	TargetDirs             []string
	IncludeOrphanSubagents bool
}

// RelocateResult summarizes a completed in-place directory relocation.
type RelocateResult struct {
	BackupID     string
	BackupDir    string
	RelocatedIDs []string
	ChildIDs     []string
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

	isDetach := req.IsDesktop && req.TargetProjectID == OutsideOfProjectID
	isExplicitProject := req.IsDesktop && req.TargetProjectID != "" && !isDetach

	oldDir := ""
	if strings.TrimSpace(req.OldDir) != "" {
		oldDir = config.CanonicalCasePath(filepath.Clean(strings.TrimSpace(req.OldDir)))
	}

	var (
		newDir            string
		targetDirs        []string
		targetURIs        []string
		targetProjectID   string
		targetProjectName string
	)

	switch {
	case isDetach:
		targetProjectID = OutsideOfProjectID
	case isExplicitProject:
		targetProjectID = req.TargetProjectID
		targetProjectName = strings.TrimSpace(req.TargetProjectName)
		rawDirs := req.TargetDirs
		if len(rawDirs) == 0 && strings.TrimSpace(req.NewDir) != "" {
			rawDirs = []string{req.NewDir}
		}
		seenDir := make(map[string]bool)
		for _, d := range rawDirs {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			canon := config.CanonicalCasePath(filepath.Clean(d))
			if seenDir[canon] {
				continue
			}
			seenDir[canon] = true
			targetDirs = append(targetDirs, canon)
			targetURIs = append(targetURIs, EncodeFileURI(canon))
		}
		if len(targetDirs) > 0 {
			newDir = targetDirs[0]
		}
	default:
		newDir = filepath.Clean(strings.TrimSpace(req.NewDir))
		if newDir == "" || newDir == "." {
			return nil, errors.New(i18n.T("target directory cannot be empty", "目标目录不能为空"))
		}
		info, err := os.Stat(newDir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf(i18n.T("target directory does not exist or is not a folder: %s", "目标目录不存在或不是文件夹: %s"), newDir)
		}
		newDir = config.CanonicalCasePath(newDir)
		if !req.IsDesktop && oldDir != "" && oldDir == newDir {
			return nil, errors.New(i18n.T("target directory is the same as the original directory", "目标目录与原目录相同，无需修改"))
		}
		targetDirs = []string{newDir}
		targetURIs = []string{EncodeFileURI(newDir)}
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
	oldProjectIDs := make(map[string]bool)
	hadOldURI := make(map[string]bool, len(uniqueIDs))
	if oldDir != "" {
		oldPaths[oldDir] = true
		oldURIs[EncodeFileURI(oldDir)] = true
		oldURIs["file://"+filepath.ToSlash(oldDir)] = true
	}

	allPrimaryAlreadyDetached := true
	allPrimarySameProject := true
	for _, id := range uniqueIDs {
		var status, wsJSON, projectID string
		err := roDB.QueryRow(`SELECT COALESCE(status,''), COALESCE(workspace_uris,''), COALESCE(project_id,'') FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&status, &wsJSON, &projectID)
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
		trimmedPID := strings.TrimSpace(projectID)
		if trimmedPID != "" {
			oldProjectIDs[trimmedPID] = true
		}
		var uris []string
		if wsJSON != "" && wsJSON != "[]" {
			_ = json.Unmarshal([]byte(wsJSON), &uris)
		}
		if trimmedPID != OutsideOfProjectID || len(uris) > 0 {
			allPrimaryAlreadyDetached = false
		}
		if trimmedPID != targetProjectID || !stringSlicesEqual(uris, targetURIs) {
			allPrimarySameProject = false
		}
		for _, u := range uris {
			hadOldURI[id] = true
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

	// Discover explicit child subagents, side-question threads, and (when batch-relocating) orphan subagents.
	childrenByParent := make(map[string][]string)
	if crows, err := roDB.Query(`SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE COALESCE(parent_conversation_id, '') != ''`); err == nil {
		for crows.Next() {
			var cid, pid string
			if err := crows.Scan(&cid, &pid); err == nil {
				cid = strings.TrimSpace(cid)
				pid = strings.TrimSpace(pid)
				if cid != "" && pid != "" {
					childrenByParent[pid] = append(childrenByParent[pid], cid)
				}
			}
		}
		crows.Close()
	}
	var hasParentsTable int
	if err := roDB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='conversation_parents'`).Scan(&hasParentsTable); err == nil && hasParentsTable > 0 {
		if prows, err := roDB.Query(`SELECT conversation_id, parent_id FROM conversation_parents`); err == nil {
			for prows.Next() {
				var cid, pid string
				if err := prows.Scan(&cid, &pid); err == nil {
					cid = strings.TrimSpace(cid)
					pid = strings.TrimSpace(pid)
					if cid != "" && pid != "" {
						childrenByParent[pid] = append(childrenByParent[pid], cid)
					}
				}
			}
			prows.Close()
		}
	}

	var childIDs []string
	queue := append([]string{}, uniqueIDs...)
	enqueueChild := func(cid string) {
		if cid == "" || targetSet[cid] {
			return
		}
		targetSet[cid] = true
		childIDs = append(childIDs, cid)
		queue = append(queue, cid)
	}
	bfs := func() {
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, cid := range childrenByParent[cur] {
				enqueueChild(cid)
			}
		}
	}
	bfs()

	if req.IncludeOrphanSubagents && oldDir != "" {
		canonOldDir := config.CanonicalCasePath(oldDir)
		if orows, err := roDB.Query(`SELECT conversation_id, COALESCE(workspace_uris, '') FROM conversation_summaries WHERE COALESCE(parent_conversation_id, '') = '' AND (COALESCE(agent_name, '') != '' OR COALESCE(nesting_depth, 0) > 0)`); err == nil {
			for orows.Next() {
				var cid, wsJSON string
				if err := orows.Scan(&cid, &wsJSON); err != nil {
					continue
				}
				cid = strings.TrimSpace(cid)
				if cid == "" || targetSet[cid] {
					continue
				}
				for _, p := range ParseWorkspaceURIs(wsJSON) {
					if config.CanonicalCasePath(p) == canonOldDir {
						enqueueChild(cid)
						break
					}
				}
			}
			orows.Close()
		}
		bfs()
	}

	summaryIDs := append([]string{}, uniqueIDs...)
	for _, cid := range childIDs {
		var status, wsJSON, projectID string
		err := roDB.QueryRow(`SELECT COALESCE(status,''), COALESCE(workspace_uris,''), COALESCE(project_id,'') FROM conversation_summaries WHERE conversation_id = ?`, cid).Scan(&status, &wsJSON, &projectID)
		if err == sql.ErrNoRows {
			// Side-question threads in conversation_parents have no row in conversation_summaries;
			// mark hadOldURI=true so we only rewrite existing URI/project fields in their DB blob.
			hadOldURI[cid] = true
			continue
		}
		if err != nil {
			roDB.Close()
			return nil, err
		}
		if strings.Contains(strings.ToUpper(status), "RUNNING") {
			roDB.Close()
			return nil, fmt.Errorf(i18n.T("child session %s is RUNNING; finish it before changing directory", "子会话 %s 正在运行中 (RUNNING)，请先结束对话再修改目录"), cid[:min(8, len(cid))])
		}
		summaryIDs = append(summaryIDs, cid)
		if pid := strings.TrimSpace(projectID); pid != "" {
			oldProjectIDs[pid] = true
		}
		var uris []string
		if wsJSON != "" && wsJSON != "[]" {
			_ = json.Unmarshal([]byte(wsJSON), &uris)
		}
		for _, u := range uris {
			hadOldURI[cid] = true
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

	if isDetach && allPrimaryAlreadyDetached {
		return nil, errors.New(i18n.T("session is already outside of any project", "会话已处于无项目状态，无需修改"))
	}
	if isExplicitProject && allPrimarySameProject {
		return nil, errors.New(i18n.T("target project is the same as the original project", "目标项目与原项目相同，无需修改"))
	}

	allIDs := append(append([]string{}, uniqueIDs...), childIDs...)

	var createdProjectFile string
	if req.IsDesktop && !isDetach && !isExplicitProject {
		projectsDir := strings.TrimSpace(req.ProjectsDir)
		if projectsDir == "" {
			projectsDir = DefaultProjectsDir(req.CLIHome)
		}
		pid, pname, createdPath, err := resolveOrCreateDesktopProject(projectsDir, newDir)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("failed to resolve desktop project: %w", "解析或创建 Desktop 项目配置失败: %w"), err)
		}
		targetProjectID = pid
		targetProjectName = pname
		createdProjectFile = createdPath
		if oldDir != "" && oldDir == newDir && oldProjectIDs[targetProjectID] && len(oldProjectIDs) == 1 {
			return nil, errors.New(i18n.T("target directory is the same as the original directory", "目标目录与原目录相同，无需修改"))
		}
	}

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
		"agyhub_summaries_proto.pb",
	}
	for _, id := range allIDs {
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
		IsDesktop:  req.IsDesktop,
		SessionIDs: allIDs,
		OldDir:     oldDir,
		NewDir:     newDir,
	}
	if createdProjectFile != "" {
		manifest.CreatedFiles = append(manifest.CreatedFiles, createdProjectFile)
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

	// Build URI (and Desktop project_id) replacer.
	newURI := ""
	if len(targetURIs) > 0 {
		newURI = targetURIs[0]
	}
	uriReplacer := func(s string) (string, bool) {
		trimmed := strings.TrimRight(s, "/")
		if newURI != "" && (oldURIs[s] || oldURIs[trimmed]) {
			return newURI, true
		}
		if req.IsDesktop && targetProjectID != "" && oldProjectIDs[s] && s != targetProjectID {
			return targetProjectID, true
		}
		return "", false
	}

	// Step 3: Update each target conversations/<id>.db (trajectory_metadata_blob).
	for _, id := range allIDs {
		convDBPath := filepath.Join(req.CLIHome, "conversations", id+".db")
		if _, err := os.Stat(convDBPath); err != nil {
			continue
		}
		if err := rewriteConversationDB(convDBPath, uriReplacer, req.IsDesktop, targetURIs, targetProjectID); err != nil {
			return nil, fmt.Errorf(i18n.T("failed to update session db %s (restore with agys rollback %s): %w", "更新会话库 %s 失败 (可用 agys rollback %s 还原): %w"), id[:min(8, len(id))], backupID, err)
		}
	}

	// Step 4: Update conversation_summaries.db (workspace_uris, project_id, raw_summary, conversations_fts).
	if err := rewriteSummaryDB(summaryDBPath, summaryIDs, oldURIs, oldPaths, newDir, targetDirs, targetURIs, req.IsDesktop, targetProjectID, targetProjectName, uriReplacer); err != nil {
		return nil, fmt.Errorf(i18n.T("failed to update index db (restore with agys rollback %s): %w", "更新索引库失败 (可用 agys rollback %s 还原): %w"), backupID, err)
	}

	// Step 5: Update summary proto caches if present.
	if pbPath := filepath.Join(req.CLIHome, "jetbox_summaries_proto.pb"); true {
		if pbData, err := os.ReadFile(pbPath); err == nil && len(pbData) > 0 {
			if updated, count, err := RewriteJetboxSummaryEntries(pbData, targetSet, uriReplacer); err == nil && count > 0 {
				_ = writeFileAtomic(pbPath, updated, 0o600)
			}
		}
	}
	if hubPath := filepath.Join(req.CLIHome, "agyhub_summaries_proto.pb"); true {
		if hubData, err := os.ReadFile(hubPath); err == nil && len(hubData) > 0 {
			if req.IsDesktop {
				if updated, count, err := UpdateAgyhubSummaryEntries(hubData, targetSet, targetURIs, targetProjectID); err == nil && count > 0 {
					_ = writeFileAtomic(hubPath, updated, 0o600)
				}
			} else if updated, count, err := RewriteJetboxSummaryEntries(hubData, targetSet, uriReplacer); err == nil && count > 0 {
				_ = writeFileAtomic(hubPath, updated, 0o600)
			}
		}
	}

	return &RelocateResult{
		BackupID:     backupID,
		BackupDir:    backupDir,
		RelocatedIDs: uniqueIDs,
		ChildIDs:     childIDs,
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

func rewriteConversationDB(dbPath string, replacer func(string) (string, bool), isDesktop bool, targetURIs []string, targetProjectID string) error {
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
		if isDesktop && id == "main" {
			updatedData, err := UpdateDesktopTrajectoryMetadata(data, targetURIs, targetProjectID)
			if err != nil {
				rows.Close()
				return err
			}
			updates = append(updates, blobRow{id: id, data: updatedData})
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
	targetDirs []string,
	targetURIs []string,
	isDesktop bool,
	targetProjectID string,
	targetProjectName string,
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

		if isDesktop {
			newWS := ""
			if len(targetURIs) > 0 {
				b, _ := json.Marshal(targetURIs)
				newWS = string(b)
			}
			newRaw := rawSummary
			if len(rawSummary) > 0 {
				if updatedRaw, err := UpdateDesktopSummaryPayload(rawSummary, targetURIs, targetProjectID); err == nil {
					newRaw = updatedRaw
				}
			}
			if _, err := tx.Exec(`UPDATE conversation_summaries SET workspace_uris = ?, project_id = ?, raw_summary = ? WHERE conversation_id = ?`, newWS, targetProjectID, newRaw, id); err != nil {
				return err
			}

			var hasFTS int
			_ = tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='conversations_fts'`).Scan(&hasFTS)
			if hasFTS > 0 {
				wsNames := make([]string, 0, len(targetDirs))
				for _, d := range targetDirs {
					if base := filepath.Base(d); base != "" && base != "." {
						wsNames = append(wsNames, base)
					}
				}
				ftsWS := strings.Join(wsNames, " ")
				frows, ferr := tx.Query(`SELECT rowid FROM conversations_fts WHERE conversation_id = ?`, id)
				if ferr == nil {
					var rowIDs []int64
					for frows.Next() {
						var rid int64
						if frows.Scan(&rid) == nil {
							rowIDs = append(rowIDs, rid)
						}
					}
					frows.Close()
					for _, rid := range rowIDs {
						_, _ = tx.Exec(`UPDATE conversations_fts SET workspace = ?, project = ? WHERE rowid = ?`, ftsWS, targetProjectName, rid)
					}
				}
			}
			continue
		}

		// Update workspace_uris JSON array (CLI)
		newURI := ""
		if len(targetURIs) > 0 {
			newURI = targetURIs[0]
		}
		var uris []string
		if wsJSON != "" && wsJSON != "[]" {
			_ = json.Unmarshal([]byte(wsJSON), &uris)
		}
		var newURIs []string
		replacedAny := false
		seenURI := make(map[string]bool)
		for _, u := range uris {
			if oldURIs[u] || oldURIs[strings.TrimRight(u, "/")] {
				if newURI != "" && !seenURI[newURI] {
					newURIs = append(newURIs, newURI)
					seenURI[newURI] = true
				}
				replacedAny = true
			} else if !seenURI[u] {
				newURIs = append(newURIs, u)
				seenURI[u] = true
			}
		}
		if !replacedAny && newURI != "" && !seenURI[newURI] {
			newURIs = append([]string{newURI}, newURIs...)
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
	for _, createdPath := range m.CreatedFiles {
		if strings.TrimSpace(createdPath) != "" {
			if err := os.Remove(createdPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf(i18n.T("failed to remove created file (%s): %w", "清理新建文件失败 (%s): %w"), createdPath, err)
			}
		}
	}
	return &m, nil
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func resolveOrCreateDesktopProject(projectsDir, newDir string) (string, string, string, error) {
	projects, err := LoadDesktopProjects(projectsDir)
	if err != nil {
		return "", "", "", err
	}
	for _, proj := range projects {
		for _, d := range proj.Dirs {
			if d == newDir {
				return proj.ID, proj.Name, "", nil
			}
		}
	}

	pid, err := newUUIDv4()
	if err != nil {
		return "", "", "", err
	}
	name := filepath.Base(newDir)
	proj := desktopProjectFile{
		ID:   pid,
		Name: name,
		ProjectResources: desktopProjectResources{
			Resources: []desktopProjectResource{
				{FolderURI: EncodeFileURI(newDir)},
			},
		},
		PermissionGrants: map[string]any{"v2Migrated": true},
		Settings:         map[string]any{},
		IsWorkspaceOnly:  false,
	}
	outBytes, err := json.MarshalIndent(proj, "", "  ")
	if err != nil {
		return "", "", "", err
	}
	outBytes = append(outBytes, '\n')
	outPath := filepath.Join(projectsDir, pid+".json")
	if err := writeFileAtomic(outPath, outBytes, 0o644); err != nil {
		return "", "", "", err
	}
	return pid, name, outPath, nil
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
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
