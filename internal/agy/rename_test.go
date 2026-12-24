package agy

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestUpsertAnnotationTitle(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c1.pbtxt")

	// 1. Create new file with special chars ($1 and quotes)
	if err := UpsertAnnotationTitle(p, `新版 "测试" $1`); err != nil {
		t.Fatalf("create pbtxt: %v", err)
	}
	if got := ReadAnnotationTitle(p); got != `新版 "测试" $1` {
		t.Fatalf("unexpected title: %q", got)
	}

	// 2. Update existing file preserving other fields
	existing := `title:"旧标题"  last_user_view_time:{seconds:1796003941  nanos:312000000}  permission_preset:AGENT_PERMISSION_PRESET_TURBO`
	_ = os.WriteFile(p, []byte(existing), 0o644)
	if err := UpsertAnnotationTitle(p, "改名后的中文标题"); err != nil {
		t.Fatalf("update pbtxt: %v", err)
	}
	raw, _ := os.ReadFile(p)
	if !strings.Contains(string(raw), "permission_preset:AGENT_PERMISSION_PRESET_TURBO") {
		t.Fatalf("expected existing fields preserved, got %q", string(raw))
	}
	if got := ReadAnnotationTitle(p); got != "改名后的中文标题" {
		t.Fatalf("expected updated title, got %q", got)
	}
}

func TestRenameConversationEndToEnd(t *testing.T) {
	cliHome := t.TempDir()
	_ = os.MkdirAll(filepath.Join(cliHome, "annotations"), 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)

	id1 := "11111111-1111-1111-1111-111111111111"
	id2 := "22222222-2222-2222-2222-222222222222"

	raw1 := append(protoBytesField(1, []byte("旧对话名称")), protoVarintField(2, 42)...)
	raw2 := append(protoBytesField(1, []byte("另一个对话")), protoVarintField(2, 99)...)

	sumDBPath := filepath.Join(cliHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	_, err = db.Exec(`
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
		t.Fatalf("create schema: %v", err)
	}
	_, _ = db.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir, raw_summary) VALUES (?, '旧对话名称', 10, '2026-12-09 10:00:00+00:00', '["file:///Users/demo/proj"]', '2026-12-09 10:00:00+00:00', 'antigravity-cli', ?)`, id1, raw1)
	_, _ = db.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir, raw_summary) VALUES (?, '另一个对话', 5, '2026-12-09 09:00:00+00:00', '["file:///Users/demo/proj"]', '2026-12-09 09:00:00+00:00', 'antigravity-cli', ?)`, id2, raw2)
	_, _ = db.Exec(`INSERT INTO conversations_fts (conversation_id, chunk_index, last_modified_time, title, workspace, user_body) VALUES (?, 0, '2026-12-09 10:00:00+00:00', '旧对话名称', '/Users/demo/proj', 'hello')`, id1)
	db.Close()

	// Seed jetbox_summaries_proto.pb with both entries
	entry1 := append(protoBytesField(1, []byte(id1)), protoBytesField(2, raw1)...)
	entry2 := append(protoBytesField(1, []byte(id2)), protoBytesField(2, raw2)...)
	jb := append(protoBytesField(1, entry1), protoBytesField(1, entry2)...)
	jbPath := filepath.Join(cliHome, "jetbox_summaries_proto.pb")
	_ = os.WriteFile(jbPath, jb, 0o600)

	if err := RenameConversation(cliHome, id1, "全新重命名标题"); err != nil {
		t.Fatalf("RenameConversation failed: %v", err)
	}

	sessions, err := LoadSessions(cliHome, "", false)
	if err != nil {
		t.Fatalf("LoadSessions failed: %v", err)
	}
	for _, s := range sessions {
		if s.ID == id1 {
			if s.Title != "全新重命名标题" || s.AnnotationTitle != "全新重命名标题" {
				t.Fatalf("expected renamed title everywhere, got title=%q anno=%q", s.Title, s.AnnotationTitle)
			}
		}
		if s.ID == id2 && s.Title != "另一个对话" {
			t.Fatalf("sibling session title altered: %q", s.Title)
		}
	}

	hits, err := SearchFullText(sumDBPath, "全新重命名标题", 10)
	if err != nil || hits[id1].ConversationID != id1 {
		t.Fatalf("expected FTS title updated, hits=%+v err=%v", hits, err)
	}

	jbAfter, _ := os.ReadFile(jbPath)
	if !strings.Contains(string(jbAfter), "全新重命名标题") || !strings.Contains(string(jbAfter), "另一个对话") {
		t.Fatalf("expected jetbox_summaries_proto.pb to update id1 and keep id2")
	}
}

func TestDesktopRenameEndToEnd(t *testing.T) {
	appHome := t.TempDir()
	_ = os.MkdirAll(filepath.Join(appHome, "annotations"), 0o755)
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)

	id1 := "33333333-3333-4333-8333-333333333333"
	raw1 := append(protoBytesField(1, []byte("Desktop 旧标题")), protoVarintField(2, 12)...)

	sumDBPath := filepath.Join(appHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", sumDBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	_, err = db.Exec(`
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
		t.Fatalf("create schema: %v", err)
	}
	_, _ = db.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir, raw_summary) VALUES (?, 'Desktop 旧标题', 10, '2026-12-09 10:00:00+00:00', '["file:///Users/demo/proj"]', '2026-12-09 10:00:00+00:00', 'antigravity', ?)`, id1, raw1)
	db.Close()

	hubEntry := append(protoBytesField(1, []byte(id1)), protoBytesField(2, raw1)...)
	hubPath := filepath.Join(appHome, "agyhub_summaries_proto.pb")
	_ = os.WriteFile(hubPath, protoBytesField(1, hubEntry), 0o600)

	if err := RenameConversation(appHome, id1, "Desktop 新标题"); err != nil {
		t.Fatalf("Desktop RenameConversation failed: %v", err)
	}

	sessions, err := LoadSessions("", appHome, true)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("LoadSessions desktop failed: %+v err=%v", sessions, err)
	}
	if sessions[0].Title != "Desktop 新标题" || sessions[0].AnnotationTitle != "Desktop 新标题" {
		t.Fatalf("expected renamed desktop title, got title=%q anno=%q", sessions[0].Title, sessions[0].AnnotationTitle)
	}
	hubAfter, _ := os.ReadFile(hubPath)
	if !strings.Contains(string(hubAfter), "Desktop 新标题") {
		t.Fatalf("expected agyhub_summaries_proto.pb to contain renamed title")
	}
}
