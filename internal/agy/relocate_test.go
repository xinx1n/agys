package agy

import (
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func protoVarintField(fieldNum uint64, val uint64) []byte {
	var out []byte
	out = binary.AppendUvarint(out, (fieldNum<<3)|0)
	out = binary.AppendUvarint(out, val)
	return out
}

func protoBytesField(fieldNum uint64, payload []byte) []byte {
	var out []byte
	out = binary.AppendUvarint(out, (fieldNum<<3)|2)
	out = binary.AppendUvarint(out, uint64(len(payload)))
	out = append(out, payload...)
	return out
}

func TestRewriteProtoStringsAndJetbox(t *testing.T) {
	oldURI := "file:///Users/demo/old/proj"
	newURI := "file:///Users/demo/new/%E4%B8%AD%E6%96%87%E9%A1%B9%E7%9B%AE"

	nested := append(protoBytesField(1, []byte(oldURI)), protoBytesField(2, []byte(oldURI))...)
	rawOpaque := []byte{0xff, 0x00, 0xfe, 0xab} // non-protobuf binary blob in field 15
	msg := append(protoBytesField(1, nested), protoBytesField(6, []byte("conv-1"))...)
	msg = append(msg, protoBytesField(7, []byte(oldURI))...)
	msg = append(msg, protoBytesField(15, rawOpaque)...)

	rewritten, count, err := RewriteProtoStrings(msg, func(s string) (string, bool) {
		if s == oldURI {
			return newURI, true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("RewriteProtoStrings failed: %v", err)
	}
	if count != 3 {
		t.Fatalf("expected 3 replacements, got %d", count)
	}

	// Re-parse rewritten protobuf to verify all varint lengths are valid
	revCount := 0
	_, revCount, err = RewriteProtoStrings(rewritten, func(s string) (string, bool) {
		if s == newURI {
			return oldURI, true
		}
		return "", false
	})
	if err != nil || revCount != 3 {
		t.Fatalf("re-parse failed: revCount=%d err=%v", revCount, err)
	}

	// Test Jetbox entries: only conv-1 should be updated, conv-2 untouched
	entry1 := append(protoBytesField(1, []byte("conv-1")), protoBytesField(2, msg)...)
	entry2 := append(protoBytesField(1, []byte("conv-2")), protoBytesField(2, msg)...)
	jb := append(protoBytesField(1, entry1), protoBytesField(1, entry2)...)

	jbOut, jbCount, err := RewriteJetboxSummaryEntries(jb, map[string]bool{"conv-1": true}, func(s string) (string, bool) {
		if s == oldURI {
			return newURI, true
		}
		return "", false
	})
	if err != nil || jbCount != 3 {
		t.Fatalf("RewriteJetboxSummaryEntries failed: count=%d err=%v", jbCount, err)
	}
	if !strings.Contains(string(jbOut), newURI) || !strings.Contains(string(jbOut), oldURI) {
		t.Fatalf("expected conv-1 to have newURI and conv-2 to keep oldURI")
	}
}

func TestRelocateSessionsAndRollback(t *testing.T) {
	cliHome := t.TempDir()
	backupRoot := t.TempDir()
	oldDir := filepath.Join(t.TempDir(), "old-proj")
	newDir := filepath.Join(t.TempDir(), "新项目目录")
	_ = os.MkdirAll(oldDir, 0o755)
	_ = os.MkdirAll(newDir, 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "annotations"), 0o755)

	oldURI := EncodeFileURI(oldDir)
	id1 := "11111111-1111-1111-1111-111111111111"
	id2 := "22222222-2222-2222-2222-222222222222"

	nested := append(protoBytesField(1, []byte(oldURI)), protoBytesField(2, []byte(oldURI))...)
	trajBlob := append(protoBytesField(1, nested), protoBytesField(7, []byte(oldURI))...)
	rawSum := append(protoBytesField(1, []byte("测试会话")), protoBytesField(9, nested)...)

	// Create summary DB
	sumDBPath := filepath.Join(cliHome, "conversation_summaries.db")
	sumDB, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	_, err = sumDB.Exec(`
	CREATE TABLE conversation_summaries (
		conversation_id text PRIMARY KEY,
		title text NOT NULL DEFAULT "",
		preview text NOT NULL DEFAULT "",
		step_count integer NOT NULL DEFAULT 0,
		last_modified_time datetime NOT NULL,
		workspace_uris text NOT NULL,
		status text NOT NULL DEFAULT "",
		source text NOT NULL DEFAULT "",
		project_id text NOT NULL DEFAULT "",
		agent_name text NOT NULL DEFAULT "",
		parent_conversation_id text NOT NULL DEFAULT "",
		nesting_depth integer NOT NULL DEFAULT 0,
		battle_id text NOT NULL DEFAULT "",
		winning_conversation_id text NOT NULL DEFAULT "",
		not_fully_idle numeric NOT NULL DEFAULT false,
		killed numeric NOT NULL DEFAULT false,
		last_user_input_time datetime NOT NULL,
		last_user_input_step_index integer NOT NULL DEFAULT -1,
		app_data_dir text NOT NULL DEFAULT "",
		raw_summary blob,
		group_id text NOT NULL DEFAULT ""
	);
	CREATE VIRTUAL TABLE conversations_fts USING fts5(
		conversation_id UNINDEXED, chunk_index UNINDEXED, last_modified_time UNINDEXED,
		title, workspace, project, user_body, agent_body
	);
	`)
	if err != nil {
		t.Fatalf("create summary schema: %v", err)
	}
	wsJSON := `["` + oldURI + `"]`
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir, raw_summary) VALUES (?, '会话1', 10, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity-cli', ?)`, id1, wsJSON, rawSum)
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir, raw_summary) VALUES (?, '运行中会话', 10, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_RUNNING', '2026-12-09 10:00:00+00:00', 'antigravity-cli', ?)`, id2, wsJSON, rawSum)
	_, _ = sumDB.Exec(`INSERT INTO conversations_fts (conversation_id, chunk_index, last_modified_time, title, workspace, user_body) VALUES (?, 0, '2026-12-09 10:00:00+00:00', '会话1', ?, 'hello')`, id1, oldDir)
	sumDB.Close()

	// Create conversation DB for id1
	cDB, err := sql.Open("sqlite", filepath.Join(cliHome, "conversations", id1+".db"))
	if err != nil {
		t.Fatalf("open conv db: %v", err)
	}
	_, _ = cDB.Exec(`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob);`)
	_, _ = cDB.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)`, trajBlob)
	cDB.Close()

	// Refuses RUNNING session
	if _, err := RelocateSessions(RelocateRequest{
		CLIHome: cliHome, BackupRoot: backupRoot, SessionIDs: []string{id2}, OldDir: oldDir, NewDir: newDir,
	}); err == nil {
		t.Fatal("expected RelocateSessions to refuse RUNNING session")
	}

	// Refuses non-existent NewDir
	if _, err := RelocateSessions(RelocateRequest{
		CLIHome: cliHome, BackupRoot: backupRoot, SessionIDs: []string{id1}, OldDir: oldDir, NewDir: filepath.Join(cliHome, "missing"),
	}); err == nil {
		t.Fatal("expected RelocateSessions to refuse missing NewDir")
	}

	// Execute valid relocate
	res, err := RelocateSessions(RelocateRequest{
		CLIHome:    cliHome,
		BackupRoot: backupRoot,
		SessionIDs: []string{id1},
		OldDir:     oldDir,
		NewDir:     newDir,
	})
	if err != nil {
		t.Fatalf("RelocateSessions failed: %v", err)
	}

	sessions, err := LoadSessions(cliHome, "", false)
	if err != nil {
		t.Fatalf("LoadSessions after relocate failed: %v", err)
	}
	for _, s := range sessions {
		if s.ID == id1 {
			if len(s.WorkspacePaths) != 1 || s.WorkspacePaths[0] != newDir {
				t.Fatalf("expected relocated path %q, got %v", newDir, s.WorkspacePaths)
			}
		}
	}

	// Verify FTS workspace updated
	hits, err := SearchFullText(sumDBPath, filepath.Base(newDir), 10)
	if err != nil || hits[id1].ConversationID != id1 {
		t.Fatalf("expected FTS workspace updated to newDir, hits=%+v err=%v", hits, err)
	}

	// Verify Rollback restores original directory
	if _, err := RollbackBackup(backupRoot, res.BackupID); err != nil {
		t.Fatalf("RollbackBackup failed: %v", err)
	}
	sessionsAfterRB, err := LoadSessions(cliHome, "", false)
	if err != nil {
		t.Fatalf("LoadSessions after rollback failed: %v", err)
	}
	for _, s := range sessionsAfterRB {
		if s.ID == id1 {
			if len(s.WorkspacePaths) != 1 || s.WorkspacePaths[0] != oldDir {
				t.Fatalf("expected rolled-back path %q, got %v", oldDir, s.WorkspacePaths)
			}
		}
	}
}

func TestDesktopRelocateProjectSyncAndRollback(t *testing.T) {
	appHome := t.TempDir()
	projectsDir := t.TempDir()
	backupRoot := t.TempDir()
	oldDir := filepath.Join(t.TempDir(), "desk-old")
	existingTargetDir := filepath.Join(t.TempDir(), "desk-existing")
	brandNewDir := filepath.Join(t.TempDir(), "desk-new")
	for _, d := range []string{oldDir, existingTargetDir, brandNewDir} {
		_ = os.MkdirAll(d, 0o755)
	}
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)

	existingProjID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	_ = os.WriteFile(filepath.Join(projectsDir, existingProjID+".json"), []byte(`{
  "id": "`+existingProjID+`",
  "name": "desk-existing",
  "projectResources": {"resources": [{"folderUri": "`+EncodeFileURI(existingTargetDir)+`"}]},
  "permissionGrants": {"v2Migrated": true},
  "settings": {},
  "isWorkspaceOnly": false
}`), 0o644)

	id1 := "11111111-1111-4111-8111-111111111111"
	idOutside := "22222222-2222-4222-8222-222222222222"
	oldURI := EncodeFileURI(oldDir)
	oldProjID := "99999999-9999-4999-8999-999999999999"

	nestedOld := protoBytesField(1, []byte(oldURI))
	traj1 := append(protoBytesField(1, nestedOld), protoBytesField(7, []byte(oldURI))...)
	traj1 = append(traj1, protoBytesField(18, []byte(oldProjID))...)
	raw1 := append(protoBytesField(1, []byte("Desktop 1")), protoBytesField(9, nestedOld)...)
	raw1 = append(raw1, protoBytesField(17, traj1)...)

	trajOut := append(protoBytesField(6, []byte(idOutside)), protoBytesField(18, []byte("outside-of-project"))...)
	rawOut := append(protoBytesField(1, []byte("Desktop Outside")), protoBytesField(17, trajOut)...)

	sumDBPath := filepath.Join(appHome, "conversation_summaries.db")
	sumDB, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	_, err = sumDB.Exec(`
	CREATE TABLE conversation_summaries (
		conversation_id text PRIMARY KEY,
		title text NOT NULL DEFAULT "",
		preview text NOT NULL DEFAULT "",
		step_count integer NOT NULL DEFAULT 0,
		last_modified_time datetime NOT NULL,
		workspace_uris text NOT NULL,
		status text NOT NULL DEFAULT "",
		source text NOT NULL DEFAULT "",
		project_id text NOT NULL DEFAULT "",
		agent_name text NOT NULL DEFAULT "",
		parent_conversation_id text NOT NULL DEFAULT "",
		nesting_depth integer NOT NULL DEFAULT 0,
		battle_id text NOT NULL DEFAULT "",
		winning_conversation_id text NOT NULL DEFAULT "",
		not_fully_idle numeric NOT NULL DEFAULT false,
		killed numeric NOT NULL DEFAULT false,
		last_user_input_time datetime NOT NULL,
		last_user_input_step_index integer NOT NULL DEFAULT -1,
		app_data_dir text NOT NULL DEFAULT "",
		raw_summary blob,
		group_id text NOT NULL DEFAULT ""
	);`)
	if err != nil {
		t.Fatalf("create summary schema: %v", err)
	}
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, project_id, last_user_input_time, app_data_dir, raw_summary) VALUES (?, 'Desktop 1', 10, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', ?, '2026-12-09 10:00:00+00:00', 'antigravity', ?)`, id1, `["`+oldURI+`"]`, oldProjID, raw1)
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, project_id, last_user_input_time, app_data_dir, raw_summary) VALUES (?, 'Desktop Outside', 5, '2026-12-09 09:00:00+00:00', '', 'CASCADE_RUN_STATUS_IDLE', 'outside-of-project', '2026-12-09 09:00:00+00:00', 'antigravity', ?)`, idOutside, rawOut)
	sumDB.Close()

	for _, tc := range []struct {
		id   string
		blob []byte
	}{
		{id1, traj1},
		{idOutside, trajOut},
	} {
		cdb, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", tc.id+".db"))
		_, _ = cdb.Exec(`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob);`)
		_, _ = cdb.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)`, tc.blob)
		cdb.Close()
	}

	// Seed agyhub_summaries_proto.pb
	hubEntry := append(protoBytesField(1, []byte(id1)), protoBytesField(2, raw1)...)
	hubPath := filepath.Join(appHome, "agyhub_summaries_proto.pb")
	_ = os.WriteFile(hubPath, protoBytesField(1, hubEntry), 0o600)

	// 1) Relocate id1 to existingTargetDir -> should reuse existingProjID
	if _, err := RelocateSessions(RelocateRequest{
		CLIHome:     appHome,
		BackupRoot:  backupRoot,
		SessionIDs:  []string{id1},
		OldDir:      oldDir,
		NewDir:      existingTargetDir,
		IsDesktop:   true,
		ProjectsDir: projectsDir,
	}); err != nil {
		t.Fatalf("Desktop relocate to existing project failed: %v", err)
	}

	sessions, err := LoadSessions("", appHome, true)
	if err != nil {
		t.Fatalf("LoadSessions desktop failed: %v", err)
	}
	var gotID1 *RawSession
	for i := range sessions {
		if sessions[i].ID == id1 {
			gotID1 = &sessions[i]
		}
	}
	if gotID1 == nil || gotID1.ProjectID != existingProjID || len(gotID1.WorkspacePaths) != 1 || gotID1.WorkspacePaths[0] != existingTargetDir {
		t.Fatalf("unexpected relocated Desktop session: %+v", gotID1)
	}
	hubAfter, _ := os.ReadFile(hubPath)
	if !strings.Contains(string(hubAfter), EncodeFileURI(existingTargetDir)) || !strings.Contains(string(hubAfter), existingProjID) {
		t.Fatalf("expected agyhub_summaries_proto.pb to contain new URI and project ID")
	}

	// 2) Relocate outside-of-project session to brandNewDir -> creates new project JSON, then rollback removes it
	res2, err := RelocateSessions(RelocateRequest{
		CLIHome:     appHome,
		BackupRoot:  backupRoot,
		SessionIDs:  []string{idOutside},
		NewDir:      brandNewDir,
		IsDesktop:   true,
		ProjectsDir: projectsDir,
	})
	if err != nil {
		t.Fatalf("Desktop relocate outside-of-project failed: %v", err)
	}

	sessions2, _ := LoadSessions("", appHome, true)
	var newProjID string
	for _, s := range sessions2 {
		if s.ID == idOutside {
			newProjID = s.ProjectID
			if len(s.WorkspacePaths) != 1 || s.WorkspacePaths[0] != brandNewDir {
				t.Fatalf("expected outside session workspace %q, got %v", brandNewDir, s.WorkspacePaths)
			}
		}
	}
	if newProjID == "" || newProjID == "outside-of-project" {
		t.Fatalf("expected newly generated project ID, got %q", newProjID)
	}
	createdProjFile := filepath.Join(projectsDir, newProjID+".json")
	if _, err := os.Stat(createdProjFile); err != nil {
		t.Fatalf("expected created project json %s: %v", createdProjFile, err)
	}

	// Verify outside-of-project conversation DB blob now has brandNewDir URI
	cdbOut, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", idOutside+".db"))
	var blobAfter []byte
	_ = cdbOut.QueryRow(`SELECT data FROM trajectory_metadata_blob WHERE id='main'`).Scan(&blobAfter)
	cdbOut.Close()
	if !strings.Contains(string(blobAfter), EncodeFileURI(brandNewDir)) || !strings.Contains(string(blobAfter), newProjID) {
		t.Fatalf("expected trajectory_metadata_blob to contain new URI and project ID")
	}

	// Rollback should restore outside-of-project and delete created project json
	if _, err := RollbackBackup(backupRoot, res2.BackupID); err != nil {
		t.Fatalf("RollbackBackup desktop failed: %v", err)
	}
	if _, err := os.Stat(createdProjFile); !os.IsNotExist(err) {
		t.Fatalf("expected rollback to delete created project json %s", createdProjFile)
	}
	sessions3, _ := LoadSessions("", appHome, true)
	for _, s := range sessions3 {
		if s.ID == idOutside && (s.ProjectID != "outside-of-project" || len(s.WorkspacePaths) != 0) {
			t.Fatalf("expected rolled-back outside-of-project state, got %+v", s)
		}
	}
}

func TestRelocateCascadesSubagentsAndSideQuestions(t *testing.T) {
	appHome := t.TempDir()
	projectsDir := t.TempDir()
	backupRoot := t.TempDir()
	oldDir := filepath.Join(t.TempDir(), "old-proj")
	otherDir := filepath.Join(t.TempDir(), "other-proj")
	newDir := filepath.Join(t.TempDir(), "new-proj")
	for _, d := range []string{oldDir, otherDir, newDir} {
		_ = os.MkdirAll(d, 0o755)
	}
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)

	oldURI := EncodeFileURI(oldDir)
	otherURI := EncodeFileURI(otherDir)
	newURI := EncodeFileURI(newDir)

	mainID := "11111111-1111-4111-8111-111111111111"
	subID := "22222222-2222-4222-8222-222222222222"
	grandID := "33333333-3333-4333-8333-333333333333"
	sideID := "44444444-4444-4444-8444-444444444444"
	orphanSameID := "55555555-5555-4555-8555-555555555555"
	orphanOtherID := "66666666-6666-4666-8666-666666666666"

	makeBlob := func(uri string) []byte {
		return append(protoBytesField(1, protoBytesField(1, []byte(uri))), protoBytesField(7, []byte(uri))...)
	}

	sumDBPath := filepath.Join(appHome, "conversation_summaries.db")
	sumDB, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	_, err = sumDB.Exec(`
	CREATE TABLE conversation_summaries (
		conversation_id text PRIMARY KEY,
		title text NOT NULL DEFAULT "",
		preview text NOT NULL DEFAULT "",
		step_count integer NOT NULL DEFAULT 0,
		last_modified_time datetime NOT NULL,
		workspace_uris text NOT NULL,
		status text NOT NULL DEFAULT "",
		source text NOT NULL DEFAULT "",
		project_id text NOT NULL DEFAULT "",
		agent_name text NOT NULL DEFAULT "",
		parent_conversation_id text NOT NULL DEFAULT "",
		nesting_depth integer NOT NULL DEFAULT 0,
		battle_id text NOT NULL DEFAULT "",
		winning_conversation_id text NOT NULL DEFAULT "",
		not_fully_idle numeric NOT NULL DEFAULT false,
		killed numeric NOT NULL DEFAULT false,
		last_user_input_time datetime NOT NULL,
		last_user_input_step_index integer NOT NULL DEFAULT -1,
		app_data_dir text NOT NULL DEFAULT "",
		raw_summary blob,
		group_id text NOT NULL DEFAULT ""
	);
	CREATE TABLE conversation_parents (
		conversation_id TEXT PRIMARY KEY,
		parent_id TEXT NOT NULL
	) WITHOUT ROWID;`)
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}

	oldWS := `["` + oldURI + `"]`
	otherWS := `["` + otherURI + `"]`
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir, parent_conversation_id, nesting_depth, agent_name) VALUES
		(?, 'Main', 10, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity', '', 0, ''),
		(?, '', 5, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity', ?, 1, 'research'),
		(?, '', 3, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity', ?, 2, 'browser'),
		(?, '', 8, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity', '', 0, 'self'),
		(?, '', 8, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity', '', 0, 'self')`,
		mainID, oldWS,
		subID, oldWS, mainID,
		grandID, oldWS, subID,
		orphanSameID, oldWS,
		orphanOtherID, otherWS,
	)
	_, _ = sumDB.Exec(`INSERT INTO conversation_parents (conversation_id, parent_id) VALUES (?, ?)`, sideID, mainID)
	sumDB.Close()

	for id, uri := range map[string]string{
		mainID:        oldURI,
		subID:         oldURI,
		grandID:       oldURI,
		sideID:        oldURI,
		orphanSameID:  oldURI,
		orphanOtherID: otherURI,
	} {
		cdb, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", id+".db"))
		_, _ = cdb.Exec(`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob);`)
		_, _ = cdb.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)`, makeBlob(uri))
		cdb.Close()
	}

	readBlob := func(id string) string {
		cdb, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", id+".db"))
		defer cdb.Close()
		var data []byte
		_ = cdb.QueryRow(`SELECT data FROM trajectory_metadata_blob WHERE id='main'`).Scan(&data)
		return string(data)
	}

	// 1) Single-session relocate: cascades explicit children + side-question, leaves orphan subagents untouched.
	res1, err := RelocateSessions(RelocateRequest{
		CLIHome:                appHome,
		BackupRoot:             backupRoot,
		SessionIDs:             []string{mainID},
		OldDir:                 oldDir,
		NewDir:                 newDir,
		IsDesktop:              true,
		ProjectsDir:            projectsDir,
		IncludeOrphanSubagents: false,
	})
	if err != nil {
		t.Fatalf("single relocate failed: %v", err)
	}
	if len(res1.ChildIDs) != 3 {
		t.Fatalf("expected 3 cascaded children (sub, grand, side), got %v", res1.ChildIDs)
	}
	for _, id := range []string{mainID, subID, grandID, sideID} {
		if !strings.Contains(readBlob(id), newURI) {
			t.Fatalf("expected %s blob to contain newURI", id)
		}
	}
	if !strings.Contains(readBlob(orphanSameID), oldURI) {
		t.Fatalf("expected orphanSameID to stay on oldURI during single relocate")
	}
	if !strings.Contains(readBlob(orphanOtherID), otherURI) {
		t.Fatalf("expected orphanOtherID to stay on otherURI")
	}

	// Rollback single relocate restores all 4 conversations.
	if _, err := RollbackBackup(backupRoot, res1.BackupID); err != nil {
		t.Fatalf("rollback single failed: %v", err)
	}
	for _, id := range []string{mainID, subID, grandID, sideID} {
		if !strings.Contains(readBlob(id), oldURI) {
			t.Fatalf("expected %s blob restored to oldURI after rollback", id)
		}
	}

	// 2) Batch relocate with IncludeOrphanSubagents=true: also cascades same-dir orphan self subagent.
	res2, err := RelocateSessions(RelocateRequest{
		CLIHome:                appHome,
		BackupRoot:             backupRoot,
		SessionIDs:             []string{mainID},
		OldDir:                 oldDir,
		NewDir:                 newDir,
		IsDesktop:              true,
		ProjectsDir:            projectsDir,
		IncludeOrphanSubagents: true,
	})
	if err != nil {
		t.Fatalf("batch relocate failed: %v", err)
	}
	if len(res2.ChildIDs) != 4 {
		t.Fatalf("expected 4 cascaded children (including orphanSameID), got %v", res2.ChildIDs)
	}
	if !strings.Contains(readBlob(orphanSameID), newURI) {
		t.Fatalf("expected orphanSameID to migrate to newURI in batch mode")
	}
	if !strings.Contains(readBlob(orphanOtherID), otherURI) {
		t.Fatalf("expected orphanOtherID to remain on otherURI")
	}
}

func TestDesktopProjectLoadAndMultiFolderRelocate(t *testing.T) {
	root := t.TempDir()
	appHome := filepath.Join(root, "antigravity")
	projectsDir := filepath.Join(root, "config", "projects")
	backupRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)
	_ = os.MkdirAll(projectsDir, 0o755)

	d1 := filepath.Join(t.TempDir(), "folder-one")
	d2 := filepath.Join(t.TempDir(), "folder-two")
	d3 := filepath.Join(t.TempDir(), "folder-three")
	for _, d := range []string{d1, d2, d3} {
		_ = os.MkdirAll(d, 0o755)
	}

	multiProjID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	_ = os.WriteFile(filepath.Join(projectsDir, multiProjID+".json"), []byte(`{
  "id": "`+multiProjID+`",
  "name": "月报_公司和中心",
  "projectResources": {
    "resources": [
      {"folderUri": "`+EncodeFileURI(d1)+`"},
      {"gitFolder": {"folderUri": "`+EncodeFileURI(d2)+`"}},
      {"folderUri": "`+EncodeFileURI(d3)+`"}
    ]
  }
}`), 0o644)
	_ = os.WriteFile(filepath.Join(projectsDir, "default-cli-project.json"), []byte(`{"id":"default-cli-project","name":"CLI Project"}`), 0o644)
	_ = os.WriteFile(filepath.Join(projectsDir, "sidecar.json"), []byte(`{"id":"cccccccc-cccc-4ccc-8ccc-cccccccccccc","name":"swarm/swarm_board","sidecar":{"sidecarId":"swarm/swarm_board"}}`), 0o644)

	projects, err := LoadDesktopProjects(projectsDir)
	if err != nil {
		t.Fatalf("LoadDesktopProjects failed: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != multiProjID || projects[0].Name != "月报_公司和中心" || len(projects[0].Dirs) != 3 {
		t.Fatalf("unexpected loaded projects: %+v", projects)
	}

	cid := "77777777-7777-4777-8777-777777777777"
	trajOut := append(protoBytesField(6, []byte(cid)), protoBytesField(18, []byte(OutsideOfProjectID))...)
	rawOut := append(protoBytesField(1, []byte("Unassigned Chat")), protoBytesField(17, trajOut)...)

	sumDBPath := filepath.Join(appHome, "conversation_summaries.db")
	sumDB, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	_, err = sumDB.Exec(`
	CREATE TABLE conversation_summaries (
		conversation_id text PRIMARY KEY,
		title text NOT NULL DEFAULT "",
		preview text NOT NULL DEFAULT "",
		step_count integer NOT NULL DEFAULT 0,
		last_modified_time datetime NOT NULL,
		workspace_uris text NOT NULL,
		status text NOT NULL DEFAULT "",
		source text NOT NULL DEFAULT "",
		project_id text NOT NULL DEFAULT "",
		agent_name text NOT NULL DEFAULT "",
		parent_conversation_id text NOT NULL DEFAULT "",
		nesting_depth integer NOT NULL DEFAULT 0,
		battle_id text NOT NULL DEFAULT "",
		winning_conversation_id text NOT NULL DEFAULT "",
		not_fully_idle numeric NOT NULL DEFAULT false,
		killed numeric NOT NULL DEFAULT false,
		last_user_input_time datetime NOT NULL,
		last_user_input_step_index integer NOT NULL DEFAULT -1,
		app_data_dir text NOT NULL DEFAULT "",
		raw_summary blob,
		group_id text NOT NULL DEFAULT ""
	);
	CREATE VIRTUAL TABLE conversations_fts USING fts5(
		conversation_id UNINDEXED, chunk_index UNINDEXED, last_modified_time UNINDEXED,
		title, workspace, project, user_body, agent_body
	);`)
	if err != nil {
		t.Fatalf("create summary schema: %v", err)
	}
	_, _ = sumDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, project_id, last_user_input_time, app_data_dir, raw_summary) VALUES (?, 'Unassigned Chat', 5, '2026-12-09 10:00:00+00:00', '', 'CASCADE_RUN_STATUS_IDLE', ?, '2026-12-09 10:00:00+00:00', 'antigravity', ?)`, cid, OutsideOfProjectID, rawOut)
	_, _ = sumDB.Exec(`INSERT INTO conversations_fts (conversation_id, chunk_index, last_modified_time, title, workspace, project, user_body) VALUES (?, 0, '2026-12-09 10:00:00+00:00', 'Unassigned Chat', '', '', 'hello')`, cid)
	sumDB.Close()

	cdb, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", cid+".db"))
	_, _ = cdb.Exec(`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob);`)
	_, _ = cdb.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)`, trajOut)
	cdb.Close()

	hubEntry := append(protoBytesField(1, []byte(cid)), protoBytesField(2, rawOut)...)
	hubPath := filepath.Join(appHome, "agyhub_summaries_proto.pb")
	_ = os.WriteFile(hubPath, protoBytesField(1, hubEntry), 0o600)

	// 1) Bind outside-of-project chat to the 3-folder Desktop project
	if _, err := RelocateSessions(RelocateRequest{
		CLIHome:           appHome,
		BackupRoot:        backupRoot,
		SessionIDs:        []string{cid},
		IsDesktop:         true,
		ProjectsDir:       projectsDir,
		TargetProjectID:   multiProjID,
		TargetProjectName: "月报_公司和中心",
		TargetDirs:        projects[0].Dirs,
	}); err != nil {
		t.Fatalf("bind multi-folder Desktop project failed: %v", err)
	}

	sessions, err := LoadSessions("", appHome, true)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("LoadSessions failed: %+v err=%v", sessions, err)
	}
	if sessions[0].ProjectID != multiProjID || len(sessions[0].WorkspacePaths) != 3 {
		t.Fatalf("expected project_id=%q and 3 workspace paths, got %+v", multiProjID, sessions[0])
	}

	hubAfter, _ := os.ReadFile(hubPath)
	for _, u := range projects[0].URIs {
		if !strings.Contains(string(hubAfter), u) {
			t.Fatalf("expected agyhub_summaries_proto.pb to contain %q", u)
		}
	}
	if !strings.Contains(string(hubAfter), multiProjID) {
		t.Fatalf("expected agyhub_summaries_proto.pb to contain %q", multiProjID)
	}

	// Verify FTS project column updated
	sumRO, _ := OpenReadOnly(sumDBPath)
	var ftsProj string
	_ = sumRO.QueryRow(`SELECT project FROM conversations_fts WHERE conversation_id=?`, cid).Scan(&ftsProj)
	sumRO.Close()
	if ftsProj != "月报_公司和中心" {
		t.Fatalf("expected FTS project updated, got %q", ftsProj)
	}

	// 2) Detach back to outside-of-project, then rollback to restore 3-folder project
	resDetach, err := RelocateSessions(RelocateRequest{
		CLIHome:         appHome,
		BackupRoot:      backupRoot,
		SessionIDs:      []string{cid},
		IsDesktop:       true,
		ProjectsDir:     projectsDir,
		TargetProjectID: OutsideOfProjectID,
	})
	if err != nil {
		t.Fatalf("detach Desktop project failed: %v", err)
	}

	sessionsDetached, _ := LoadSessions("", appHome, true)
	if sessionsDetached[0].ProjectID != OutsideOfProjectID || len(sessionsDetached[0].WorkspacePaths) != 0 {
		t.Fatalf("expected detached outside-of-project state, got %+v", sessionsDetached[0])
	}
	hubDetached, _ := os.ReadFile(hubPath)
	if strings.Contains(string(hubDetached), EncodeFileURI(d1)) || !strings.Contains(string(hubDetached), OutsideOfProjectID) {
		t.Fatalf("expected agyhub_summaries_proto.pb cleared of URIs and set to outside-of-project")
	}

	if _, err := RollbackBackup(backupRoot, resDetach.BackupID); err != nil {
		t.Fatalf("RollbackBackup detach failed: %v", err)
	}
	sessionsRestored, _ := LoadSessions("", appHome, true)
	if sessionsRestored[0].ProjectID != multiProjID || len(sessionsRestored[0].WorkspacePaths) != 3 {
		t.Fatalf("expected 3-folder project restored after rollback, got %+v", sessionsRestored[0])
	}
}
