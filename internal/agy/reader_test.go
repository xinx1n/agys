package agy

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func createTestDB(t *testing.T, cliHome string) string {
	t.Helper()
	dbPath := filepath.Join(cliHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	defer db.Close()

	ddl := `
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
		conversation_id UNINDEXED,
		chunk_index UNINDEXED,
		chunk_first_step UNINDEXED,
		chunk_last_step UNINDEXED,
		last_modified_time UNINDEXED,
		step_count UNINDEXED,
		last_step_created_at UNINDEXED,
		archived UNINDEXED,
		user_step_byte_offsets UNINDEXED,
		agent_step_byte_offsets UNINDEXED,
		title,
		workspace,
		project,
		user_body,
		agent_body,
		tokenize = 'unicode61 remove_diacritics 2',
		prefix = '1 2 3'
	);`
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO conversation_summaries (conversation_id, title, preview, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir)
		VALUES
		('11111111-1111-1111-1111-111111111111', '', '中文会话测试标题', 120, '2026-12-08 08:36:48.988345+00:00', '["file:///Users/demo/work/%E6%B5%8B%E8%AF%95%E9%A1%B9%E7%9B%AE"]', 'CASCADE_RUN_STATUS_IDLE', '2026-12-08 08:30:00.1234+00:00', 'antigravity-cli'),
		('22222222-2222-2222-2222-222222222222', 'Go TUI Refactor', 'preview text', 42, '2026-12-07 05:51:50.829184+00:00', '["file:///Users/demo/projects/agys"]', 'CASCADE_RUN_STATUS_RUNNING', '2026-12-07 05:50:00+00:00', 'antigravity-cli');
	`)
	if err != nil {
		t.Fatalf("insert summaries: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO conversations_fts (conversation_id, chunk_index, last_modified_time, title, workspace, user_body, agent_body)
		VALUES
		('11111111-1111-1111-1111-111111111111', 0, '2026-12-08 08:36:48+00:00', '中文会话测试标题', '/Users/demo/work/测试项目', '请帮我下载文档正文里的图片并重写路径', '好的，使用 aiohttp 并发下载正文图片。'),
		('22222222-2222-2222-2222-222222222222', 0, '2026-12-07 05:51:50+00:00', 'Go TUI Refactor', '/Users/demo/projects/agys', 'Let us build a Bubble Tea interface', 'Sure, initializing Go modules.');
	`)
	if err != nil {
		t.Fatalf("insert fts: %v", err)
	}
	return dbPath
}

func TestReaderAndFTSSearch(t *testing.T) {
	cliHome := t.TempDir()
	_ = os.MkdirAll(filepath.Join(cliHome, "annotations"), 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)
	_ = os.WriteFile(filepath.Join(cliHome, "annotations", "11111111-1111-1111-1111-111111111111.pbtxt"), []byte(`title:"注解覆盖标题"`), 0o644)
	_ = os.WriteFile(filepath.Join(cliHome, "conversations", "11111111-1111-1111-1111-111111111111.db"), make([]byte, 2048), 0o644)

	dbPath := createTestDB(t, cliHome)

	sessions, err := LoadSessions(cliHome, "", false)
	if err != nil {
		t.Fatalf("LoadSessions failed: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessions))
	}
	if sessions[0].AnnotationTitle != "注解覆盖标题" {
		t.Fatalf("expected annotation title, got %q", sessions[0].AnnotationTitle)
	}
	if len(sessions[0].WorkspacePaths) != 1 || sessions[0].WorkspacePaths[0] != "/Users/demo/work/测试项目" {
		t.Fatalf("unexpected decoded workspace paths: %v", sessions[0].WorkspacePaths)
	}
	if sessions[0].DiskSizeBytes != 2048 {
		t.Fatalf("expected 2048 bytes, got %d", sessions[0].DiskSizeBytes)
	}

	// Test Chinese FTS5 substring search
	hits, err := SearchFullText(dbPath, "文档 图片", 20)
	if err != nil {
		t.Fatalf("SearchFullText Chinese failed: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("expected 1 Chinese hit, got %d", len(hits))
	}
	if _, ok := hits["11111111-1111-1111-1111-111111111111"]; !ok {
		t.Fatalf("expected session 11111111 in hits")
	}

	// Test English search
	hits2, err := SearchFullText(dbPath, "bubble", 20)
	if err != nil {
		t.Fatalf("SearchFullText English failed: %v", err)
	}
	if len(hits2) != 1 {
		t.Fatalf("expected 1 English hit, got %d", len(hits2))
	}

	// Test FetchPromptExcerpt
	ex, err := FetchPromptExcerpt(dbPath, "11111111-1111-1111-1111-111111111111")
	if err != nil || ex == "" {
		t.Fatalf("FetchPromptExcerpt failed: ex=%q err=%v", ex, err)
	}
}

func TestDataFingerprintDetectsAnnotationRename(t *testing.T) {
	cliHome := t.TempDir()
	_ = os.MkdirAll(filepath.Join(cliHome, "annotations"), 0o755)
	annoFile := filepath.Join(cliHome, "annotations", "11111111-1111-1111-1111-111111111111.pbtxt")
	_ = os.WriteFile(annoFile, []byte(`title:"旧标题"`), 0o644)

	fp1 := DataFingerprint(cliHome, "", false)
	if fp1 == "" {
		t.Fatal("expected non-empty fingerprint")
	}

	_ = os.WriteFile(annoFile, []byte(`title:"新改的标题"`), 0o644)
	fp2 := DataFingerprint(cliHome, "", false)
	if fp1 == fp2 {
		t.Fatalf("expected fingerprint to change after annotation rename, got %q", fp2)
	}
}
