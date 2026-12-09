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
