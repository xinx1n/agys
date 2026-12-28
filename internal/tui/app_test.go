package tui

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	_ "modernc.org/sqlite"
)

func TestMain(m *testing.M) {
	i18n.Set(i18n.LangZH)
	os.Exit(m.Run())
}

func TestTUIRenderAndModalsSmoke(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cfg := config.DefaultConfig()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Now()
	m := Model{
		cfg:         cfg,
		cfgPath:     cfgDir + "/config.toml",
		metaStore:   st,
		theme:       DefaultTheme(),
		showPreview: true,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		filter: model.FilterState{
			GroupByProject: true,
		},
		allSessions: model.BuildSessions([]agy.RawSession{
			{
				ID:             "11111111-1111-1111-1111-111111111111",
				Title:          "中文测试会话标题",
				WorkspacePaths: []string{"/Users/demo/projects/demo"},
				LastModified:   now.Add(-1 * time.Hour),
				AppDataDir:     "antigravity-cli",
				StepCount:      12,
				DiskSizeBytes:  102400,
			},
			{
				ID:             "22222222-2222-2222-2222-222222222222",
				Title:          "同项目第二条会话",
				WorkspacePaths: []string{"/Users/demo/projects/demo"},
				LastModified:   now.Add(-2 * time.Hour),
				AppDataDir:     "antigravity-cli",
				StepCount:      5,
				DiskSizeBytes:  20480,
			},
		}, map[string]store.SessionMeta{}, cfg),
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// Wide terminal (grouped mode)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = updated.(Model)
	wide := m.View()
	if wide == "" || !strings.Contains(wide, "demo") {
		t.Fatal("expected non-empty wide grouped view containing project name")
	}

	// Narrow terminal
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(Model)
	if v := m.View(); v == "" {
		t.Fatal("expected non-empty narrow view")
	}

	// Restore wide and test 'm' toggle to flat mode and back
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m = updated.(Model)
	if m.filter.GroupByProject {
		t.Fatal("expected 'm' to toggle GroupByProject to false")
	}
	if v := m.View(); v == "" {
		t.Fatal("expected non-empty flat view")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m = updated.(Model)
	if !m.filter.GroupByProject {
		t.Fatal("expected 'm' to toggle GroupByProject back to true")
	}

	// Jump to group header with 'h' and inspect Project Summary view
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	m = updated.(Model)
	if _, ok := m.selectedGroupHeader(); !ok {
		t.Fatal("expected 'h' on grouped session to jump to group header")
	}
	if v := m.View(); !strings.Contains(v, "项目概览") {
		t.Fatal("expected group inspector to render 项目概览")
	}

	// Collapse group with space, then expand with 'z'
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)
	if len(m.entries) != 1 {
		t.Fatalf("expected 1 collapsed group header entry, got %d", len(m.entries))
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	m = updated.(Model)
	if len(m.entries) != 3 {
		t.Fatalf("expected 3 entries after 'z' expand all, got %d", len(m.entries))
	}

	// Move back to first session and test modals
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	for _, key := range []string{"t", "g", "f", "d", "?"} {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		m = updated.(Model)
		if m.activeModal == modalNone {
			t.Fatalf("expected modal to open for key %q", key)
		}
		if v := m.View(); v == "" {
			t.Fatalf("expected non-empty modal view for key %q", key)
		}
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = updated.(Model)
		if m.activeModal != modalNone {
			t.Fatalf("expected modal to close on Esc for key %q", key)
		}
	}
}

func TestBarCursorInput(t *testing.T) {
	theme := DefaultTheme()
	ti := textinput.New()
	ti.Placeholder = "搜索..."
	ti.Width = 30
	ti.SetValue("hello世界")
	ti.SetCursor(5)
	ti.Cursor.Blink = false

	rendered := renderBarInput(ti, true, theme)
	if !strings.Contains(rendered, "│") {
		t.Fatalf("expected vertical bar cursor '│', got %q", rendered)
	}
	if strings.Contains(rendered, "\x1b[7m") {
		t.Fatalf("expected NO reverse-video block cursor sequence, got %q", rendered)
	}

	unfocused := renderBarInput(ti, false, theme)
	if strings.Contains(unfocused, "│") {
		t.Fatalf("expected no cursor when unfocused, got %q", unfocused)
	}
}

func TestFooterANSIWidthAndNoGarble(t *testing.T) {
	m := Model{
		theme: DefaultTheme(),
		width: 140,
		filter: model.FilterState{
			GroupByProject: true,
		},
		entries:  []listEntry{{Kind: entrySession, GroupIdx: 0, SessionIdx: 0}},
		groups:   []model.ProjectGroup{{Name: "proj", Sessions: []model.Session{{DisplayTitle: "s1"}}}},
	}
	footer := m.renderFooter()
	if strings.ContainsRune(footer, '\uFFFD') {
		t.Fatalf("footer contains replacement character: %q", footer)
	}
	if w := lipgloss.Width(footer); w > m.width {
		t.Fatalf("footer width %d exceeds %d", w, m.width)
	}
	for _, want := range []string{"时间线", "全折叠", "分区", "备注", "目录", "维护", "帮助"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("expected grouped session footer to contain %q, got %q", want, footer)
		}
	}

	// On project group header: shows 展开/折叠 and omits session-only 备注
	m.entries = []listEntry{{Kind: entryGroupHeader, GroupIdx: 0, SessionIdx: -1}}
	groupFooter := m.renderFooter()
	if !strings.Contains(groupFooter, "展开/折叠") || !strings.Contains(groupFooter, "刷新") || !strings.Contains(groupFooter, "帮助") {
		t.Fatalf("expected group footer to contain 展开/折叠, 刷新, 帮助, got %q", groupFooter)
	}
	if strings.Contains(groupFooter, "备注") {
		t.Fatalf("expected group footer to omit session-only 备注, got %q", groupFooter)
	}

	// Flat mode: shows 分组 and omits 全折叠
	m.filter.GroupByProject = false
	m.filtered = []model.Session{{DisplayTitle: "s1"}}
	m.entries = []listEntry{{Kind: entrySession, SessionIdx: 0}}
	flatFooter := m.renderFooter()
	if !strings.Contains(flatFooter, "分组") || !strings.Contains(flatFooter, "备注") || !strings.Contains(flatFooter, "维护") {
		t.Fatalf("expected flat footer to contain 分组, 备注, 维护, got %q", flatFooter)
	}
	if strings.Contains(flatFooter, "全折叠") {
		t.Fatalf("expected flat footer to omit 全折叠, got %q", flatFooter)
	}

	m.width = 60
	narrow := m.renderFooter()
	if strings.ContainsRune(narrow, '\uFFFD') {
		t.Fatalf("narrow footer contains replacement character: %q", narrow)
	}
	if w := lipgloss.Width(narrow); w > m.width {
		t.Fatalf("narrow footer width %d exceeds %d", w, m.width)
	}
	if !strings.Contains(narrow, "帮助") {
		t.Fatalf("expected narrow footer to always keep '? 帮助', got %q", narrow)
	}

	// Verify 'v 隐藏' in detail pane and 'v 显示详情' when showPreview=false
	m.width = 140
	m.height = 36
	m.showPreview = true
	detail := m.renderDetailPane(66, 30)
	if !strings.Contains(detail, "v 隐藏") || !strings.Contains(detail, "x 压缩/删除") {
		t.Fatalf("expected detail pane to surface 'v 隐藏' and 'x 压缩/删除', got:\n%s", detail)
	}
	m.showPreview = false
	listOnly := (&m).renderListPane(136, 30)
	if !strings.Contains(listOnly, "v 显示详情") {
		t.Fatalf("expected list-only pane to surface 'v 显示详情', got:\n%s", listOnly)
	}
}

func TestSplitPaneHeightsAligned(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cfg := config.DefaultConfig()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Now()
	var raw []agy.RawSession
	for i := 0; i < 15; i++ {
		raw = append(raw, agy.RawSession{
			ID:             "id-" + string(rune('a'+i)),
			Title:          "测试会话项目条目",
			WorkspacePaths: []string{"/Users/demo/work/proj-" + string(rune('a'+(i%4)))},
			LastModified:   now.Add(-time.Duration(i) * time.Hour),
			AppDataDir:     "antigravity-cli",
			StepCount:      10,
			DiskSizeBytes:  1024,
		})
	}
	m := Model{
		cfg:         cfg,
		cfgPath:     cfgDir + "/config.toml",
		metaStore:   st,
		theme:       DefaultTheme(),
		showPreview: true,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		width:       140,
		height:      40,
		filter:      model.FilterState{GroupByProject: true},
		allSessions: model.BuildSessions(raw, map[string]store.SessionMeta{}, cfg),
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	bodyH := max(6, m.height-5)
	left := m.renderListPane(70, bodyH)
	right := m.renderDetailPane(66, bodyH)
	if lipgloss.Height(left) != lipgloss.Height(right) {
		t.Fatalf("grouped split pane heights differ: left=%d right=%d", lipgloss.Height(left), lipgloss.Height(right))
	}

	m.filter.GroupByProject = false
	(&m).rebuildEntries()
	leftFlat := m.renderListPane(70, bodyH)
	rightFlat := m.renderDetailPane(66, bodyH)
	if lipgloss.Height(leftFlat) != lipgloss.Height(rightFlat) {
		t.Fatalf("flat split pane heights differ: left=%d right=%d", lipgloss.Height(leftFlat), lipgloss.Height(rightFlat))
	}
}

func TestFilterModalCleanDesign(t *testing.T) {
	cfgDir := t.TempDir()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	m := Model{
		cfg:       config.DefaultConfig(),
		metaStore: st,
		theme:     DefaultTheme(),
		width:     120,
		height:    36,
		collapsed: make(map[string]bool),
		excerpts:  make(map[string]string),
	}
	(&m).openFilterModal()
	view := m.renderFilterModal()
	for _, bad := range []string{"⏱", "↺", "[ ]", "[✓]"} {
		if strings.Contains(view, bad) {
			t.Fatalf("expected filter modal to omit %q, got:\n%s", bad, view)
		}
	}
	if !strings.Contains(view, "时间范围") || !strings.Contains(view, "显示空白会话") {
		t.Fatalf("expected redesigned filter modal sections, got:\n%s", view)
	}
}

func TestToastInSearchBarKeepsFooterVisible(t *testing.T) {
	ti := textinput.New()
	ti.Placeholder = "搜索..."
	ti.Width = 40
	m := Model{
		theme:       DefaultTheme(),
		width:       120,
		height:      30,
		searchInput: ti,
		toastText:   "✓ 已复制路径: ~/projects/demo",
	}
	searchBar := m.renderSearchBar()
	if !strings.Contains(searchBar, "已复制路径") {
		t.Fatalf("expected toast inside search bar, got:\n%s", searchBar)
	}
	if w := lipgloss.Width(searchBar); w > m.width {
		t.Fatalf("search bar width %d exceeds %d", w, m.width)
	}
	footer := m.renderFooter()
	if !strings.Contains(footer, "恢复") || !strings.Contains(footer, "分组") || !strings.Contains(footer, "帮助") {
		t.Fatalf("expected footer shortcuts to remain visible during toast, got: %q", footer)
	}
}

func TestPersistCollapseAndViewMode(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cfg := config.DefaultConfig()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "Session 1",
			WorkspacePaths: []string{"/Users/demo/work/proj-a"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      10,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:         cfg,
		metaStore:   st,
		theme:       DefaultTheme(),
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		filter:      model.FilterState{GroupByProject: true},
		allSessions: sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// Collapse all via 'z' and toggle view mode via 'm'
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	m = updated.(Model)

	loadedCollapsed, err := st.LoadCollapsedGroups()
	if err != nil || !loadedCollapsed["/Users/demo/work/proj-a"] {
		t.Fatalf("expected collapsed group to be persisted, got %+v err=%v", loadedCollapsed, err)
	}
	if val, ok, err := st.GetUIState("group_by_project"); err != nil || !ok || val != "false" {
		t.Fatalf("expected group_by_project='false' persisted, got val=%q ok=%v err=%v", val, ok, err)
	}
}

func TestKeybindingAuditAndConsistency(t *testing.T) {
	cfgDir := t.TempDir()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "Keybinding Test",
			WorkspacePaths: []string{"/Users/demo/work/proj-a"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:         cfg,
		metaStore:   st,
		theme:       DefaultTheme(),
		width:       140,
		height:      40,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		filter:      model.FilterState{GroupByProject: true},
		allSessions: sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// 'M' toggles GroupByProject and must NOT open input modal
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("M")})
	m = updated.(Model)
	if m.filter.GroupByProject || m.activeModal != modalNone {
		t.Fatalf("expected 'M' to toggle GroupByProject without opening modal, got group=%v modal=%v", m.filter.GroupByProject, m.activeModal)
	}

	// 'N' and 'n' open Note input modal
	for _, key := range []string{"n", "N"} {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		m = updated.(Model)
		if m.activeModal != modalInput || m.inputModal.Purpose != inputNote {
			t.Fatalf("expected %q to open Note modal, got modal=%v purpose=%v", key, m.activeModal, m.inputModal.Purpose)
		}
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = updated.(Model)
	}

	// 'R' opens Alias/Rename input modal
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	m = updated.(Model)
	if m.activeModal != modalInput || m.inputModal.Purpose != inputAlias {
		t.Fatalf("expected 'R' to open Alias modal, got modal=%v purpose=%v", m.activeModal, m.inputModal.Purpose)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)

	// 'r' refreshes without opening a modal
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected 'r' to refresh without opening modal, got %v", m.activeModal)
	}

	// Help modal documents keybindings without cramming or truncation and fits within terminal widths
	for _, width := range []int{120, 96, 76} {
		m.width = width
		help := m.renderHelpModal()
		for _, want := range []string{"m / M", "z / Z", "Ctrl+F", "Ctrl+L", "Enter", "sec:work", "ft:关键词"} {
			if !strings.Contains(help, want) {
				t.Fatalf("width=%d: expected help modal to contain %q", width, want)
			}
		}
		if gotW := lipgloss.Width(help); gotW > width {
			t.Fatalf("width=%d: help modal width %d exceeds terminal width", width, gotW)
		}
		if strings.Contains(help, "...") || strings.Contains(help, "…") {
			t.Fatalf("width=%d: help modal should not truncate descriptions:\n%s", width, help)
		}
	}
}

func TestSelectedRowHighlightNoPatchyBg(t *testing.T) {
	m := Model{
		theme:     DefaultTheme(),
		collapsed: make(map[string]bool),
	}
	now := time.Now()
	g := model.ProjectGroup{
		Name:         "demo-proj",
		ParentDir:    "~/projects",
		SectionName:  "个人",
		SectionColor: "#34D399",
		Sessions: []model.Session{
			{
				DisplayTitle: "测试对话",
				Raw:          agy.RawSession{LastModified: now, DiskSizeBytes: 2048},
			},
		},
	}

	contentW := 68
	unselHeader := m.renderGroupHeaderLine(g, false, contentW, now)
	if lipgloss.Width(unselHeader) != contentW {
		t.Fatalf("expected unselected header width %d, got %d", contentW, lipgloss.Width(unselHeader))
	}
	selHeader := m.renderGroupHeaderLine(g, true, contentW, now)
	if lipgloss.Width(selHeader) != contentW {
		t.Fatalf("expected selected header width %d, got %d", contentW, lipgloss.Width(selHeader))
	}
	m.collapsed[g.Key] = true
	colHeader := m.renderGroupHeaderLine(g, true, contentW, now)
	if lipgloss.Width(colHeader) != contentW {
		t.Fatalf("expected collapsed header width %d, got %d", contentW, lipgloss.Width(colHeader))
	}
	g.IsCurrentDir = true
	curHeader := m.renderGroupHeaderLine(g, true, contentW, now)
	if lipgloss.Width(curHeader) != contentW {
		t.Fatalf("expected current-dir header width %d, got %d", contentW, lipgloss.Width(curHeader))
	}
	selSess := m.renderGroupedSessionLine(g.Sessions[0], true, contentW, now)
	if lipgloss.Width(selSess) != contentW {
		t.Fatalf("expected selected session width %d, got %d", contentW, lipgloss.Width(selSess))
	}
}

func TestListRightMetricMatchesSortAndGroupLayout(t *testing.T) {
	now := time.Date(2026, 12, 10, 11, 30, 0, 0, time.Local)
	userTime := time.Date(2026, 12, 9, 18, 45, 0, 0, time.Local)
	sess := model.Session{
		DisplayTitle: "测试对话",
		Raw: agy.RawSession{
			LastModified:  now,
			LastUserInput: userTime,
			DiskSizeBytes: 2 * 1024 * 1024,
			StepCount:     42,
		},
	}
	g := model.ProjectGroup{
		Key:             "/tmp/demo-proj",
		Name:            "demo-proj",
		ParentDir:       "~/projects",
		SectionName:     "个人",
		SectionColor:    "#34D399",
		Sessions:        []model.Session{sess},
		TotalSizeBytes:  sess.Raw.DiskSizeBytes,
		LatestModified:  now,
		LatestUserInput: userTime,
		MaxSteps:        42,
	}

	m := Model{
		theme:     DefaultTheme(),
		collapsed: make(map[string]bool),
		filter:    model.FilterState{Sort: model.SortModified},
	}
	contentW := 72

	expanded := ansi.Strip(m.renderGroupHeaderLine(g, false, contentW, now))
	if !strings.Contains(expanded, "demo-proj (1)") {
		t.Fatalf("expected count next to project name, got %q", expanded)
	}
	if strings.Contains(expanded, "条") || strings.Contains(expanded, "11:30") || strings.Contains(expanded, "2.0MB") {
		t.Fatalf("expected expanded group header right side to stay clean, got %q", expanded)
	}

	m.collapsed[g.Key] = true
	collapsedModified := ansi.Strip(m.renderGroupHeaderLine(g, false, contentW, now))
	if !strings.Contains(collapsedModified, "demo-proj (1)") || !strings.Contains(collapsedModified, "11:30") {
		t.Fatalf("expected collapsed header with count and modified time, got %q", collapsedModified)
	}

	sessModified := ansi.Strip(m.renderGroupedSessionLine(sess, false, contentW, now))
	if !strings.Contains(sessModified, "11:30") || strings.Contains(sessModified, "2.0MB") {
		t.Fatalf("expected modified sort session row to show time only, got %q", sessModified)
	}

	m.filter.Sort = model.SortUserInput
	sessUser := ansi.Strip(m.renderGroupedSessionLine(sess, false, contentW, now))
	if !strings.Contains(sessUser, "12-09") || strings.Contains(sessUser, "11:30") {
		t.Fatalf("expected user-input sort session row to show user-input date, got %q", sessUser)
	}

	m.filter.Sort = model.SortSize
	collapsedSize := ansi.Strip(m.renderGroupHeaderLine(g, false, contentW, now))
	sessSize := ansi.Strip(m.renderGroupedSessionLine(sess, false, contentW, now))
	if !strings.Contains(collapsedSize, "2.0MB") || strings.Contains(sessSize, "11:30") || !strings.Contains(sessSize, "2.0MB") {
		t.Fatalf("expected size sort to show size only, got group=%q sess=%q", collapsedSize, sessSize)
	}

	m.filter.Sort = model.SortSteps
	collapsedSteps := ansi.Strip(m.renderGroupHeaderLine(g, false, contentW, now))
	sessSteps := ansi.Strip(m.renderGroupedSessionLine(sess, false, contentW, now))
	if !strings.Contains(collapsedSteps, "42 步") || !strings.Contains(sessSteps, "42 步") || strings.Contains(sessSteps, "2.0MB") {
		t.Fatalf("expected steps sort to show step count only, got group=%q sess=%q", collapsedSteps, sessSteps)
	}
}

func TestAutoRefreshSyncsRenamedSession(t *testing.T) {
	cliHome := t.TempDir()
	cfgDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(cliHome, "annotations"), 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)

	dbPath := filepath.Join(cliHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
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
		conversation_id UNINDEXED, chunk_index UNINDEXED,
		title, workspace, project, user_body, agent_body
	);
	INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir)
	VALUES ('11111111-1111-1111-1111-111111111111', '原始标题', 5, '2026-12-09 10:00:00+00:00', '["file:///Users/demo/work/proj"]', '2026-12-09 10:00:00+00:00', 'antigravity-cli');
	`)
	db.Close()
	if err != nil {
		t.Fatalf("init test db: %v", err)
	}

	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	cfg.CLIHome = cliHome
	cfg.AppHome = ""

	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	if len(m.allSessions) != 1 || m.allSessions[0].DisplayTitle != "原始标题" {
		t.Fatalf("unexpected initial sessions: %+v", m.allSessions)
	}

	// Simulate agy CLI renaming the conversation via annotations/*.pbtxt
	annoPath := filepath.Join(cliHome, "annotations", "11111111-1111-1111-1111-111111111111.pbtxt")
	if err := os.WriteFile(annoPath, []byte(`title:"外部修改后的标题"`), 0o644); err != nil {
		t.Fatalf("write annotation: %v", err)
	}

	updated, _ := m.Update(autoRefreshTickMsg{})
	m = updated.(Model)
	if m.allSessions[0].DisplayTitle != "外部修改后的标题" {
		t.Fatalf("expected auto-refresh to sync renamed title, got %q", m.allSessions[0].DisplayTitle)
	}
	if !strings.Contains(m.toastText, "已同步") {
		t.Fatalf("expected sync toast, got %q", m.toastText)
	}
}

func TestSearchAutocompleteTagsPathsSections(t *testing.T) {
	cfgDir := t.TempDir()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	_ = st.AddTag("s1", "文档处理")

	cfg := config.DefaultConfig()
	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "文档处理会话",
			WorkspacePaths: []string{"/Users/demo/work/docs-proj"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      10,
		},
		{
			ID:             "s2",
			Title:          "个人实验",
			WorkspacePaths: []string{"/Users/demo/projects/agys"},
			LastModified:   now.Add(-time.Hour),
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{"s1": {ConversationID: "s1", Tags: []string{"文档处理"}}}, cfg)

	m := Model{
		cfg:         cfg,
		metaStore:   st,
		theme:       DefaultTheme(),
		width:       140,
		height:      40,
		showPreview: true,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		searchInput: func() textinput.Model {
			ti := textinput.New()
			ti.Width = 50
			return ti
		}(),
		filter:      model.FilterState{GroupByProject: true},
		allSessions: sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// 1. Focus search with '/' and type '@' -> list must NOT shrink, path suggestions appear
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("@")})
	m = updated.(Model)
	if len(m.filtered) != 2 {
		t.Fatalf("typing bare '@' should not filter out sessions, got %d", len(m.filtered))
	}
	if m.suggestKind != suggestPath || len(m.suggestItems) != 2 {
		t.Fatalf("expected 2 path suggestions, got kind=%v len=%d", m.suggestKind, len(m.suggestItems))
	}
	if view := m.View(); !strings.Contains(view, "补全项目路径") {
		t.Fatalf("expected autocomplete box in view")
	}
	// Accept with Tab
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if !strings.Contains(m.searchInput.Value(), "@docs-proj") || len(m.filtered) != 1 {
		t.Fatalf("expected Tab to insert @docs-proj and filter to 1, got val=%q len=%d", m.searchInput.Value(), len(m.filtered))
	}

	// 2. Clear and type '#' -> tag suggestions appear
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("#")})
	m = updated.(Model)
	if m.suggestKind != suggestTag || len(m.suggestItems) != 1 || m.suggestItems[0].Insert != "#文档处理" {
		t.Fatalf("expected #文档处理 tag suggestion, got kind=%v items=%+v", m.suggestKind, m.suggestItems)
	}

	// 3. Clear and type 'sec:' -> section suggestions appear
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(Model)
	for _, ch := range []rune("sec:") {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		m = updated.(Model)
	}
	if m.suggestKind != suggestSection || len(m.suggestItems) < 3 {
		t.Fatalf("expected section suggestions, got kind=%v len=%d", m.suggestKind, len(m.suggestItems))
	}

	// Verify split pane heights stay aligned with suggestBox visible
	_, suggestH := m.renderSuggestBox()
	m.suggestBoxH = suggestH
	bodyH := max(6, m.height-5-m.suggestBoxH)
	left := m.renderListPane(70, bodyH)
	right := m.renderDetailPane(66, bodyH)
	if lipgloss.Height(left) != lipgloss.Height(right) {
		t.Fatalf("split pane heights differ with suggestBox: left=%d right=%d", lipgloss.Height(left), lipgloss.Height(right))
	}
}

func TestCursorSyncWriterMovesHardwareCursorForIME(t *testing.T) {
	var out bytes.Buffer
	tracker := NewCursorTracker()
	cw := NewCursorSyncWriter(&out, tracker)

	tracker.Set(true, 3, 18)
	if _, err := cw.Write([]byte("frame1")); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if !strings.Contains(out.String(), "\x1b[3;18H\x1b[5 q\x1b[?25h") {
		t.Fatalf("expected hardware bar cursor positioning, got %q", out.String())
	}

	out.Reset()
	tracker.Set(false, 0, 0)
	if _, err := cw.Write([]byte("frame2")); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if !strings.Contains(out.String(), "\x1b[?25l\x1b[0 q") {
		t.Fatalf("expected cursor hide on blur, got %q", out.String())
	}

	out.Reset()
	if _, err := cw.Write([]byte("\x1b[?1049l")); err != nil {
		t.Fatalf("altscreen exit write failed: %v", err)
	}
	if strings.Contains(out.String(), "\x1b[3;18H") {
		t.Fatalf("should not reposition cursor on altscreen exit, got %q", out.String())
	}

	// Verify term.File interface satisfaction and Fd() delegation
	type termFile interface {
		io.ReadWriteCloser
		Fd() uintptr
	}
	var _ termFile = cw
	cwStd := NewCursorSyncWriter(os.Stdout, tracker)
	if cwStd.Fd() != os.Stdout.Fd() {
		t.Fatalf("expected Fd()=%d, got %d", os.Stdout.Fd(), cwStd.Fd())
	}
}

func TestSearchFocusSetsIMECursorPosition(t *testing.T) {
	tracker := NewCursorTracker()
	m := Model{
		cfg:           config.DefaultConfig(),
		theme:         DefaultTheme(),
		width:         120,
		height:        30,
		collapsed:     make(map[string]bool),
		excerpts:      make(map[string]string),
		cursorTracker: tracker,
		searchInput: func() textinput.Model {
			ti := textinput.New()
			ti.Width = 50
			return ti
		}(),
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = updated.(Model)
	_ = m.View()
	active, row, col0 := tracker.Snapshot()
	if !active || row != 3 || col0 <= 3 {
		t.Fatalf("expected active IME cursor at row 3 after '/', got active=%v row=%d col=%d", active, row, col0)
	}

	for _, r := range []rune("中文") {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	_ = m.View()
	active, row, col1 := tracker.Snapshot()
	if !active || row != 3 || col1-col0 != 4 {
		t.Fatalf("expected CJK '中文' (4 cells) to advance cursor by 4 cols, got col0=%d col1=%d", col0, col1)
	}
}

func TestDirModalRelocateAndBatchUI(t *testing.T) {
	cfgDir := t.TempDir()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "Session 1",
			WorkspacePaths: []string{"/Users/demo/work/proj-a"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:         cfg,
		metaStore:   st,
		theme:       DefaultTheme(),
		width:       120,
		height:      36,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		filter:      model.FilterState{GroupByProject: true},
		allSessions: sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// 1. On session without override: Mode 1 should show [1] 直接修改 agy 关联目录, [2] 仅在 agys 内映射, NO [3], NO Handoff
	(&m).openDirModal()
	m.dirModal.Mode = 1
	m.dirModal.ChosenDir = "/tmp"
	v1, _ := m.renderDirModal()
	if !strings.Contains(v1, "直接修改 agy 关联目录") || !strings.Contains(v1, "仅在 agys 内映射") {
		t.Fatalf("expected direct update and agys mapping options, got:\n%s", v1)
	}
	if strings.Contains(v1, "清除 agys 目录映射") || strings.Contains(v1, "Handoff") {
		t.Fatalf("expected no clear-override (when unset) and no Handoff, got:\n%s", v1)
	}
	// Every line in Mode 1 must fit within modal width (no ugly orphan wraps like "fork)")
	for _, line := range strings.Split(v1, "\n") {
		if strings.TrimSpace(line) == "fork)" {
			t.Fatalf("found orphan wrapped line 'fork)' in:\n%s", v1)
		}
	}

	// 2. When HasOverride is true, [3] 清除 agys 目录映射 appears
	m.dirModal.HasOverride = true
	v2, _ := m.renderDirModal()
	if !strings.Contains(v2, "清除 agys 目录映射") {
		t.Fatalf("expected clear-override option when HasOverride=true, got:\n%s", v2)
	}

	// 3. On Project Group Header: opens batch directory update
	m.activeModal = modalNone
	m.cursor = 0 // group header
	(&m).openDirModal()
	if !m.dirModal.IsBatch || len(m.dirModal.SessionIDs) != 1 {
		t.Fatalf("expected batch directory update on group header, got isBatch=%v ids=%v", m.dirModal.IsBatch, m.dirModal.SessionIDs)
	}
	m.dirModal.Mode = 1
	vBatch, _ := m.renderDirModal()
	if !strings.Contains(vBatch, "批量修改 agy 关联目录") {
		t.Fatalf("expected batch directory update option, got:\n%s", vBatch)
	}

	// 4. Tab completion inside d modal drills into subdirectories on disk
	fsRoot := t.TempDir()
	sub := filepath.Join(fsRoot, "target-proj")
	_ = os.MkdirAll(sub, 0o755)

	m.activeModal = modalNone
	(&m).openDirModal()
	m.dirModal.Input.SetValue(fsRoot + "/tar")
	m.dirModal.Input.SetCursor(len([]rune(m.dirModal.Input.Value())))
	(&m).refreshDirCandidates()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if !strings.HasSuffix(m.dirModal.Input.Value(), "target-proj/") {
		t.Fatalf("expected Tab to complete to target-proj/, got %q", m.dirModal.Input.Value())
	}
}

func TestSectionModalCreateAndDelete(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cfg, cfgPath, err := config.LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	tracker := NewCursorTracker()
	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "Study Session",
			WorkspacePaths: []string{"/Users/demo/study/go"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:           cfg,
		cfgPath:       cfgPath,
		metaStore:     st,
		theme:         DefaultTheme(),
		width:         120,
		height:        36,
		collapsed:     make(map[string]bool),
		excerpts:      make(map[string]string),
		cursorTracker: tracker,
		filter:        model.FilterState{GroupByProject: true},
		allSessions:   sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	// Open 'g' modal on session row -> verify all three category headers and spacing
	m.cursor = 1 // session row
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	m = updated.(Model)
	secView, _, _ := m.renderSectionModal()
	for _, want := range []string{"仅调整当前会话", "按目录自动归类", "管理分区"} {
		if !strings.Contains(secView, want) {
			t.Fatalf("expected section modal to contain category header %q, got:\n%s", want, secView)
		}
	}

	// Enter "+ 新建分区..."
	for i, opt := range m.sectionModal.Options {
		if opt.Kind == secActCreate {
			m.sectionModal.Cursor = i
			break
		}
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.sectionModal.Mode != sectionModeCreate {
		t.Fatalf("expected sectionModeCreate, got %v", m.sectionModal.Mode)
	}

	// Type "学习" and verify IME cursor tracker activates on NameInput
	for _, r := range []rune("学习") {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	_ = m.View()
	active, _, _ := tracker.Snapshot()
	if !active {
		t.Fatal("expected IME cursor tracker active on NameInput")
	}

	// Submit with Enter -> creates section & updates tabs immediately
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modal to close after creating section, got %v (err=%q)", m.activeModal, m.sectionModal.ErrText)
	}
	foundTab := false
	for _, tab := range m.tabs {
		if tab.Label == "学习" {
			foundTab = true
			break
		}
	}
	if !foundTab {
		t.Fatalf("expected new section tab '学习' in tabs: %+v", m.tabs)
	}

	// Open 'g' modal and enter "✕ 删除已有分区..."
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	m = updated.(Model)
	for i, opt := range m.sectionModal.Options {
		if opt.Kind == secActDelete {
			m.sectionModal.Cursor = i
			break
		}
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.sectionModal.Mode != sectionModeDelete {
		t.Fatalf("expected sectionModeDelete, got %v", m.sectionModal.Mode)
	}
	// Select last section ("学习") and confirm twice
	m.sectionModal.DelCursor = len(m.cfg.Sections) - 1
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	for _, tab := range m.tabs {
		if tab.Label == "学习" {
			t.Fatalf("expected section '学习' to be deleted from tabs")
		}
	}
}

func TestRenameModalPrefillsTitleAndSyncToggle(t *testing.T) {
	cfgDir := t.TempDir()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	tracker := NewCursorTracker()
	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "s1",
			Title:          "原始对话标题",
			WorkspacePaths: []string{"/Users/demo/work/proj-a"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:           cfg,
		metaStore:     st,
		theme:         DefaultTheme(),
		width:         120,
		height:        36,
		collapsed:     make(map[string]bool),
		excerpts:      make(map[string]string),
		cursorTracker: tracker,
		filter:        model.FilterState{GroupByProject: true},
		allSessions:   sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	m = updated.(Model)
	if m.inputModal.Purpose != inputAlias || m.inputModal.Input.Value() != "原始对话标题" {
		t.Fatalf("expected 'R' to prefill '原始对话标题', got purpose=%v val=%q", m.inputModal.Purpose, m.inputModal.Input.Value())
	}
	if !m.inputModal.SyncNative {
		t.Fatal("expected SyncNative=true by default for CLI session")
	}
	view := m.View()
	if !strings.Contains(view, "当前标题") || !strings.Contains(view, "同步修改 agy 原生标题") {
		t.Fatalf("expected reference title and sync toggle in view, got:\n%s", view)
	}
	active, _, _ := tracker.Snapshot()
	if !active {
		t.Fatal("expected IME cursor tracker active on rename input")
	}

	// Tab toggles between native rename and alias-only
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.inputModal.SyncNative {
		t.Fatal("expected Tab to toggle SyncNative to false")
	}
}

func TestChineseIMEPunctuationShortcuts(t *testing.T) {
	newM := func() Model {
		return Model{
			theme:       DefaultTheme(),
			width:       120,
			height:      36,
			collapsed:   make(map[string]bool),
			excerpts:    make(map[string]string),
			searchInput: textinput.New(),
		}
	}

	m := newM()
	// Full-width '？' opens help modal and pressing '？' again closes it
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'？'}})
	m = updated.(Model)
	if m.activeModal != modalHelp {
		t.Fatalf("expected modalHelp after pressing full-width '？', got %v", m.activeModal)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'？'}})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone after closing help with '？', got %v", m.activeModal)
	}

	// Full-width '、' and '／' focus search input
	for _, ch := range []rune{'、', '／'} {
		m2 := newM()
		updated, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		m2 = updated.(Model)
		if !m2.searchFocused {
			t.Fatalf("expected searchFocused=true after pressing %q", string(ch))
		}
	}
}

func TestSortModalAndPersistence(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cliDir := filepath.Join(cfgDir, "cli")
	if err := os.MkdirAll(cliDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(cliDir, "conversation_summaries.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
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
	INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir)
	VALUES ('11111111-1111-1111-1111-111111111111', 'Demo', 5, '2026-12-09 10:00:00+00:00', '["file:///Users/demo/work/proj"]', '2026-12-09 10:00:00+00:00', 'antigravity-cli');
	`)
	db.Close()
	if err != nil {
		t.Fatalf("init test db: %v", err)
	}
	cfg := config.DefaultConfig()
	cfg.CLIHome = cliDir
	cfg.AppHome = ""
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m.width = 120
	m.height = 36

	// Press 's' -> opens Sort modal
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = updated.(Model)
	if m.activeModal != modalSort {
		t.Fatalf("expected modalSort after 's', got %v", m.activeModal)
	}
	sortView := m.renderSortModal()
	if !strings.Contains(sortView, "排序方式") || !strings.Contains(sortView, "降序 ↓") || !strings.Contains(sortView, "升序 ↑") {
		t.Fatalf("unexpected sort modal render:\n%s", sortView)
	}

	// Move down twice (to 体积大小), toggle direction with Space (to Asc), press Enter
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if m.activeModal != modalNone || m.filter.Sort != model.SortSize || !m.filter.SortAsc {
		t.Fatalf("expected SortSize Asc after confirm, got modal=%v sort=%v asc=%v", m.activeModal, m.filter.Sort, m.filter.SortAsc)
	}
	if view := m.View(); !strings.Contains(view, "体积↑") {
		t.Fatalf("expected header pill '体积↑', got:\n%s", view)
	}

	// Press 'S' -> instant direction flip back to Desc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("S")})
	m = updated.(Model)
	if m.filter.Sort != model.SortSize || m.filter.SortAsc {
		t.Fatalf("expected 'S' to flip to Desc, got sort=%v asc=%v", m.filter.Sort, m.filter.SortAsc)
	}

	// Press 's' then '4' -> quick pick SortSteps Desc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
	m = updated.(Model)
	if m.activeModal != modalNone || m.filter.Sort != model.SortSteps || m.filter.SortAsc {
		t.Fatalf("expected quick pick '4' to select SortSteps Desc, got modal=%v sort=%v asc=%v", m.activeModal, m.filter.Sort, m.filter.SortAsc)
	}

	// Press 'S' -> flip to SortSteps Asc, then reload NewModel and verify persistence
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("S")})
	m = updated.(Model)

	m2, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel reload: %v", err)
	}
	if m2.filter.Sort != model.SortSteps || !m2.filter.SortAsc {
		t.Fatalf("expected persisted sort (SortSteps, Asc=true), got sort=%v asc=%v", m2.filter.Sort, m2.filter.SortAsc)
	}
}

func TestI18nEnglishRendering(t *testing.T) {
	prev := i18n.Current()
	i18n.Set(i18n.LangEN)
	t.Cleanup(func() { i18n.Set(prev) })

	cfg := config.DefaultConfig()
	if cfg.Sections[0].Name != "Work" {
		t.Fatalf("expected English default section 'Work', got %q", cfg.Sections[0].Name)
	}

	now := time.Now()
	sessions := model.BuildSessions([]agy.RawSession{
		{
			ID:             "11111111-1111-4000-8000-000000000001",
			Title:          "Refactor payment webhook",
			WorkspacePaths: []string{"/Users/demo/work/api"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      42,
			DiskSizeBytes:  2048,
		},
	}, map[string]store.SessionMeta{}, cfg)

	m := Model{
		cfg:         cfg,
		theme:       DefaultTheme(),
		width:       120,
		height:      36,
		showPreview: true,
		collapsed:   make(map[string]bool),
		excerpts:    make(map[string]string),
		searchInput: textinput.New(),
		filter:      model.FilterState{GroupByProject: true},
		allSessions: sessions,
	}
	(&m).buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false, false)
	m.filtered = m.allSessions
	(&m).rebuildEntries()
	m.cursor = 1

	view := m.View()
	for _, want := range []string{"All", "Projects", "Session Details", "v hide", "x maint", "help"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected English main view to contain %q, got:\n%s", want, view)
		}
	}

	// Help modal in English must fit and never truncate
	for _, w := range []int{120, 96, 76} {
		m.width = w
		help := m.renderHelpModal()
		for _, want := range []string{"agys Cheatsheet", "Navigation & Views", "Session Actions", "Inline Search Syntax"} {
			if !strings.Contains(help, want) {
				t.Fatalf("width=%d: expected English help modal to contain %q", w, want)
			}
		}
		if gotW := lipgloss.Width(help); gotW > w {
			t.Fatalf("width=%d: English help modal width %d exceeds terminal width", w, gotW)
		}
		if strings.Contains(help, "...") || strings.Contains(help, "…") {
			t.Fatalf("width=%d: English help modal truncated:\n%s", w, help)
		}
	}

	m.width = 120
	if sv := m.renderSortModal(); !strings.Contains(sv, "Sort Order") || !strings.Contains(sv, "Sort Field") {
		t.Fatalf("unexpected English sort modal:\n%s", sv)
	}
	if fv := m.renderFilterModal(); !strings.Contains(fv, "Advanced Filters") || !strings.Contains(fv, "Pinned only") {
		t.Fatalf("unexpected English filter modal:\n%s", fv)
	}
	(&m).openSectionModal()
	if secv, _, _ := m.renderSectionModal(); !strings.Contains(secv, "Assign & Manage Sections") {
		t.Fatalf("unexpected English section modal:\n%s", secv)
	}
	(&m).openDirModal()
	if dv, _ := m.renderDirModal(); !strings.Contains(dv, "Change Session Directory") {
		t.Fatalf("unexpected English dir modal:\n%s", dv)
	}
	(&m).openInputModal(inputAlias)
	if iv, _, _ := m.renderInputModal(); !strings.Contains(iv, "Rename Conversation") {
		t.Fatalf("unexpected English input modal:\n%s", iv)
	}
}

func TestUsageTopBarPillCachingModalAndCooldown(t *testing.T) {
	cliDir := t.TempDir()
	cfgDir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(cliDir, "conversation_summaries.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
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
	INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, last_user_input_time, app_data_dir)
	VALUES ('11111111-1111-1111-1111-111111111111', 'Demo', 5, '2026-12-09 10:00:00+00:00', '["file:///Users/demo/work/proj"]', '2026-12-09 10:00:00+00:00', 'antigravity-cli');
	`)
	db.Close()
	if err != nil {
		t.Fatalf("init test db: %v", err)
	}

	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	cfg.CLIHome = cliDir
	cfg.AppHome = ""
	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m.width = 140
	m.height = 40

	fetchCalls := 0
	mockSnap := &agy.UsageSnapshot{
		FetchedAt: time.Now(),
		Groups: []agy.UsageGroup{
			{
				Name:        "Gemini Models",
				Description: "Models within this group: Gemini 4 Neon, Gemini 4 Carbon",
				Buckets: []agy.UsageBucket{
					{ID: "gemini-5h", Name: "Five Hour Limit Remaining", Window: "5h", RemainingFraction: 0.81},
					{ID: "gemini-weekly", Name: "Weekly Limit Remaining", Window: "weekly", RemainingFraction: 0.19},
				},
			},
			{
				Name:        "Claude and GPT models",
				Description: "Models within this group: Claude Opus 5.5, Claude Sonnet 5.5",
				Buckets: []agy.UsageBucket{
					{ID: "3p-5h", Name: "Five Hour Limit Remaining", Window: "5h", RemainingFraction: 1.0},
					{ID: "3p-weekly", Name: "Weekly Limit Remaining", Window: "weekly", RemainingFraction: 1.0},
				},
			},
		},
	}
	m.usageFetcher = func(context.Context) (*agy.UsageSnapshot, error) {
		fetchCalls++
		return mockSnap, nil
	}

	// 1. Startup usageStartMsg triggers async fetch; while loading without cache, no stub pill renders.
	updated, cmd := m.Update(usageStartMsg{})
	m = updated.(Model)
	if cmd == nil || fetchCalls != 0 {
		t.Fatalf("expected async cmd without blocking before execution")
	}
	loadingBar := ansi.Strip((&m).renderTopBar())
	if strings.Contains(loadingBar, "◈") || strings.Contains(loadingBar, "Gemini") || strings.Contains(loadingBar, "…") {
		t.Fatalf("expected no stub pill while loading without cache, got %q", loadingBar)
	}
	msg := cmd()
	updated, _ = m.Update(msg)
	m = updated.(Model)
	if fetchCalls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fetchCalls)
	}

	rawTopBar := (&m).renderTopBar()
	if !strings.HasSuffix(rawTopBar, " ") || lipgloss.Width(rawTopBar) != m.width {
		t.Fatalf("expected TopBar width=%d with unstyled trailing space, got width=%d", m.width, lipgloss.Width(rawTopBar))
	}
	topBar := ansi.Strip(rawTopBar)
	if !strings.Contains(topBar, "u Gemini 81%/19%") {
		t.Fatalf("expected Gemini pill in TopBar, got %q", topBar)
	}
	if !m.usageRegion.Active {
		t.Fatalf("expected usageRegion active")
	}

	// Medium and compact fallbacks when width shrinks.
	foundMedium, foundCompact := false, false
	for w := 80; w <= 140; w++ {
		m.width = w
		bar := ansi.Strip((&m).renderTopBar())
		if strings.Contains(bar, "u G 81%/19%") && !strings.Contains(bar, "u Gemini 81%/19%") {
			foundMedium = true
		}
		if strings.Contains(bar, "u G 19%") && !strings.Contains(bar, "u G 81%/19%") {
			foundCompact = true
		}
	}
	if !foundMedium || !foundCompact {
		t.Fatalf("expected medium (u G 81%%/19%%) and compact (u G 19%%) fallbacks, got medium=%v compact=%v", foundMedium, foundCompact)
	}
	m.width = 140
	_ = (&m).renderTopBar()

	// 2. Pressing 'r' within cooldown should NOT re-fetch usage.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = updated.(Model)
	if m.usageLoading {
		t.Fatalf("expected 'r' within cooldown not to trigger usage fetch")
	}

	// 3. Clicking usageRegion opens modalUsage showing both Gemini and Claude/GPT groups.
	clickX := m.usageRegion.StartX
	updated, _ = m.Update(tea.MouseMsg{X: clickX, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if mp, ok := updated.(*Model); ok {
		m = *mp
	} else {
		m = updated.(Model)
	}
	if m.activeModal != modalUsage {
		t.Fatalf("expected modalUsage on click, got %v", m.activeModal)
	}
	modalView := ansi.Strip(m.renderUsageModal())
	for _, want := range []string{"Gemini Models", "Claude and GPT models", "81%", "19%", "100%"} {
		if !strings.Contains(modalView, want) {
			t.Fatalf("expected %q in usage modal, got:\n%s", want, modalView)
		}
	}

	// 4. Pressing 'r' inside modalUsage forces a refresh even inside cooldown.
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected manual refresh cmd inside modalUsage")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if fetchCalls != 2 {
		t.Fatalf("expected 2 fetch calls after manual modal refresh, got %d", fetchCalls)
	}

	// 5. Rebuilding NewModel loads cached usage immediately from meta.db.
	m2, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel reload: %v", err)
	}
	if m2.usageSnap == nil || len(m2.usageSnap.Groups) != 2 {
		t.Fatalf("expected cached usageSnap loaded on startup")
	}

	// 6. show_usage = false hides TopBar pill and skips startup fetch.
	disabled := false
	cfgDisabled := config.DefaultConfig()
	cfgDisabled.CLIHome = cliDir
	cfgDisabled.AppHome = ""
	cfgDisabled.ShowUsage = &disabled
	m3, err := NewModel(cfgDisabled, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel disabled: %v", err)
	}
	m3.width = 140
	m3.usageFetcher = func(context.Context) (*agy.UsageSnapshot, error) {
		t.Fatal("usageFetcher must not run when show_usage=false")
		return nil, nil
	}
	updated, cmd = m3.Update(usageStartMsg{})
	m3 = updated.(Model)
	if cmd != nil {
		t.Fatalf("expected nil cmd when show_usage=false")
	}
	if bar := ansi.Strip((&m3).renderTopBar()); strings.Contains(bar, "Gemini") || strings.Contains(bar, "G 81%") || strings.Contains(bar, "G 19%") {
		t.Fatalf("expected no usage pill when show_usage=false, got %q", bar)
	}
}

func TestInputModalMouseToggle(t *testing.T) {
	m := Model{
		theme:  DefaultTheme(),
		width:  100,
		height: 30,
		filter: model.FilterState{GroupByProject: true},
		entries: []listEntry{
			{Kind: entrySession, GroupIdx: 0, SessionIdx: 0, Height: 1},
		},
		groups: []model.ProjectGroup{
			{
				Key: "/Users/demo/work/proj",
				Sessions: []model.Session{
					{
						DisplayTitle: "重构订单支付回调",
						IsCLI:        true,
						Raw:          agy.RawSession{ID: "sess-1"},
					},
				},
			},
		},
		cursor: 0,
	}

	// Pressing 'R' opens input modal and returns tea.DisableMouse.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	m = updated.(Model)
	if m.activeModal != modalInput {
		t.Fatalf("expected modalInput, got %v", m.activeModal)
	}
	if cmd == nil || cmd() != tea.DisableMouse() {
		t.Fatalf("expected tea.DisableMouse on opening input modal")
	}

	// Esc closes modal and restores mouse capture via tea.EnableMouseCellMotion.
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone on Esc, got %v", m.activeModal)
	}
	if cmd == nil || cmd() != tea.EnableMouseCellMotion() {
		t.Fatalf("expected tea.EnableMouseCellMotion on closing input modal")
	}
}

func TestDesktopModeSwitchActionsAndSubagentFilter(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)

	cliHome := t.TempDir()
	appHome := t.TempDir()
	projOld := filepath.Join(t.TempDir(), "desk-old")
	projNew := filepath.Join(t.TempDir(), "desk-new")
	_ = os.MkdirAll(projOld, 0o755)
	_ = os.MkdirAll(projNew, 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)

	createDB := func(home, appDir, id, title, uri, agentName string) {
		dbPath := filepath.Join(home, "conversation_summaries.db")
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS conversation_summaries (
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
		ws := "[]"
		if uri != "" {
			ws = `["` + uri + `"]`
		}
		_, err = db.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir, agent_name) VALUES (?, ?, 10, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', ?, ?)`,
			id, title, ws, appDir, agentName)
		if err != nil {
			t.Fatalf("insert row: %v", err)
		}
		db.Close()
	}

	createDB(cliHome, "antigravity-cli", "cli-1", "CLI Session", agy.EncodeFileURI(projOld), "")
	createDB(appHome, "antigravity", "desk-1", "Desktop Session", agy.EncodeFileURI(projOld), "")
	createDB(appHome, "antigravity", "desk-sub", "", "", "self")

	cfg := config.DefaultConfig()
	cfg.CLIHome = cliHome
	cfg.AppHome = appHome
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	openedApp := false
	m.openDesktopApp = func() error {
		openedApp = true
		return nil
	}
	m.width = 110
	m.height = 30

	// Starts in CLI mode with 1 CLI session
	if len(m.filtered) != 1 || m.filtered[0].Raw.ID != "cli-1" {
		t.Fatalf("expected only cli-1 in CLI mode, got %+v", m.filtered)
	}
	if bar := ansi.Strip((&m).renderTopBar()); !strings.Contains(bar, "CLI") || strings.Contains(bar, "Desktop") {
		t.Fatalf("expected CLI pill in TopBar, got %q", bar)
	}

	// Press 'a' -> switches strictly to Desktop mode (subagent desk-sub excluded)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = updated.(Model)
	if !m.filter.DesktopMode || len(m.filtered) != 1 || m.filtered[0].Raw.ID != "desk-1" {
		t.Fatalf("expected only desk-1 in Desktop mode, got mode=%v filtered=%+v", m.filter.DesktopMode, m.filtered)
	}
	if bar := ansi.Strip((&m).renderTopBar()); !strings.Contains(bar, "Desktop") {
		t.Fatalf("expected Desktop pill in TopBar, got %q", bar)
	}

	// Select desk-1 (index 1, after group header 0)
	m.cursor = 1

	// Pressing 'x' on Desktop does NOT open maint modal
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected maint modal to be blocked on Desktop, got %v", m.activeModal)
	}

	// Pressing Enter on Desktop calls openDesktopApp without quitting
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if !openedApp {
		t.Fatalf("expected openDesktopApp to be called on Enter")
	}
	if m.pendingLaunch != nil {
		t.Fatalf("expected no CLI pendingLaunch in Desktop mode")
	}
	if cmd != nil && cmd() == tea.Quit() {
		t.Fatalf("expected Enter on Desktop not to quit TUI")
	}

	// Pressing 'd' on Desktop opens dir modal and allows relocating via [1]
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	if m.activeModal != modalDir {
		t.Fatalf("expected modalDir, got %v", m.activeModal)
	}
	m.dirModal.Input.SetValue(projNew)
	m.dirModal.CursorMoved = false
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.dirModal.Mode != 1 {
		t.Fatalf("expected dirModal Mode=1, got %d", m.dirModal.Mode)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone after Desktop relocate, got %v (toast=%q)", m.activeModal, m.toastText)
	}
	if len(m.filtered) != 1 || m.filtered[0].EffectiveDir != config.CanonicalCasePath(projNew) {
		t.Fatalf("expected desk-1 relocated to %q, got %+v", projNew, m.filtered)
	}
}

func TestModalOverlayRendersToastOnError(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)

	cliHome := t.TempDir()
	projDir := filepath.Join(t.TempDir(), "proj-same")
	_ = os.MkdirAll(projDir, 0o755)
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)

	dbPath := filepath.Join(cliHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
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
	INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, last_user_input_time, app_data_dir)
	VALUES ('11111111-1111-1111-1111-111111111111', 'Demo', 5, '2026-12-09 10:00:00+00:00', ?, 'CASCADE_RUN_STATUS_IDLE', '2026-12-09 10:00:00+00:00', 'antigravity-cli');
	`, `["`+agy.EncodeFileURI(projDir)+`"]`)
	if err != nil {
		t.Fatalf("insert row: %v", err)
	}
	db.Close()

	cfg := config.DefaultConfig()
	cfg.CLIHome = cliHome
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m.width = 100
	m.height = 30
	m.cursor = 1

	// Open dir modal and confirm with the SAME directory -> triggers validation error toast.
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.dirModal.Mode != 1 {
		t.Fatalf("expected dirModal Mode=1, got %d", m.dirModal.Mode)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = updated.(Model)
	if m.activeModal != modalDir || !m.toastErr || m.toastText == "" {
		t.Fatalf("expected modalDir to stay open with error toast, modal=%v toastErr=%v toast=%q", m.activeModal, m.toastErr, m.toastText)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, m.toastText) {
		t.Fatalf("expected modal overlay view to render toast %q, got:\n%s", m.toastText, view)
	}
}

func TestFilterModalDraftSpaceEnterEsc(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{
			DisplayTitle: "Pinned CLI",
			IsCLI:        true,
			SectionID:    "work",
			Raw:          agy.RawSession{ID: "s1", StepCount: 10, LastModified: now},
			Meta:         store.SessionMeta{Pinned: true, Tags: []string{"bug"}},
		},
		{
			DisplayTitle: "Regular CLI",
			IsCLI:        true,
			SectionID:    "work",
			Raw:          agy.RawSession{ID: "s2", StepCount: 5, LastModified: now.Add(-48 * time.Hour)},
		},
	}

	m := Model{
		cfg:         config.DefaultConfig(),
		theme:       DefaultTheme(),
		width:       100,
		height:      30,
		allSessions: sessions,
		filtered:    sessions,
		excerpts:    make(map[string]string),
		counts:      model.SectionCounts(sessions, false, false),
		filter:      model.FilterState{GroupByProject: true},
	}
	(&m).rebuildEntries()

	// 1. Open filter modal, press Space on PinnedOnly (cursor 0) -> draft changes, live filter unchanged
	(&m).openFilterModal()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)
	if !m.filterModal.Draft.PinnedOnly || m.filter.PinnedOnly {
		t.Fatalf("expected draft.PinnedOnly=true and m.filter.PinnedOnly=false, got draft=%v live=%v", m.filterModal.Draft.PinnedOnly, m.filter.PinnedOnly)
	}
	if len(m.filtered) != 2 {
		t.Fatalf("expected live filtered list unchanged before Enter, got %d", len(m.filtered))
	}

	// Move to TimeWindow (cursor 5) and press Right -> draft changes to 24h, live unchanged
	m.filterModal.Cursor = 5
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	if m.filterModal.Draft.TimeWindow != "24h" || m.filter.TimeWindow != "" {
		t.Fatalf("expected draft.TimeWindow='24h' and live='', got draft=%q live=%q", m.filterModal.Draft.TimeWindow, m.filter.TimeWindow)
	}

	// 2. Press Esc -> discards all draft changes and closes modal
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone on Esc, got %v", m.activeModal)
	}
	if m.filter.PinnedOnly || m.filter.TimeWindow != "" || len(m.filtered) != 2 {
		t.Fatalf("expected Esc to discard draft edits, got filter=%+v len=%d", m.filter, len(m.filtered))
	}

	// 3. Re-open, toggle PinnedOnly with Space, press Enter -> applies and closes
	(&m).openFilterModal()
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone on Enter, got %v", m.activeModal)
	}
	if !m.filter.PinnedOnly || len(m.filtered) != 1 || m.filtered[0].Raw.ID != "s1" {
		t.Fatalf("expected Enter to apply PinnedOnly and filter to s1, got filter=%+v filtered=%+v", m.filter, m.filtered)
	}

	// 4. Re-open, press 'r' -> resets draft, then Enter -> clears PinnedOnly
	(&m).openFilterModal()
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = updated.(Model)
	if m.filterModal.Draft.PinnedOnly || !m.filter.PinnedOnly {
		t.Fatalf("expected 'r' to reset draft only before Enter")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.filter.PinnedOnly || len(m.filtered) != 2 {
		t.Fatalf("expected Enter after 'r' to restore 2 sessions, got filter=%+v len=%d", m.filter, len(m.filtered))
	}
}

func TestDesktopInspectorAndProjectBindModal(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)

	geminiRoot := t.TempDir()
	cliHome := filepath.Join(geminiRoot, "antigravity-cli")
	appHome := filepath.Join(geminiRoot, "antigravity")
	projectsDir := filepath.Join(geminiRoot, "config", "projects")
	_ = os.MkdirAll(filepath.Join(cliHome, "conversations"), 0o755)
	_ = os.MkdirAll(filepath.Join(appHome, "conversations"), 0o755)
	_ = os.MkdirAll(projectsDir, 0o755)

	projFolder := filepath.Join(t.TempDir(), "dotfiles-repo")
	_ = os.MkdirAll(projFolder, 0o755)
	projID := "926b00f8-e0eb-4a8a-9bac-efc521b591d3"
	_ = os.WriteFile(filepath.Join(projectsDir, projID+".json"), []byte(`{
  "id": "`+projID+`",
  "name": "My Dotfiles",
  "projectResources": {"resources": [{"folderUri": "`+agy.EncodeFileURI(projFolder)+`"}]}
}`), 0o644)
	_ = os.WriteFile(filepath.Join(projectsDir, "ghost.json"), []byte(`{
  "id": "deadbeef-dead-4dea-8dea-deadbeefdead",
  "name": "Deleted Ghost Project",
  "projectResources": {"resources": [{"folderUri": "file:///tmp/definitely-missing-ghost-dir-xyz"}]}
}`), 0o644)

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
	);`

	cliDB, _ := sql.Open("sqlite", filepath.Join(cliHome, "conversation_summaries.db"))
	_, _ = cliDB.Exec(ddl)
	cliDB.Close()

	cid := "cfe9cee5-59fe-4025-a141-58919cc200f2"
	appDB, _ := sql.Open("sqlite", filepath.Join(appHome, "conversation_summaries.db"))
	_, _ = appDB.Exec(ddl)
	_, _ = appDB.Exec(`INSERT INTO conversation_summaries (conversation_id, title, step_count, last_modified_time, workspace_uris, status, project_id, last_user_input_time, app_data_dir) VALUES (?, 'Reviewing Go Zshrc', 6, '2026-12-28 06:47:35+00:00', '', 'CASCADE_RUN_STATUS_IDLE', ?, '2026-12-28 06:47:35+00:00', 'antigravity')`, cid, agy.OutsideOfProjectID)
	appDB.Close()

	cdb, _ := sql.Open("sqlite", filepath.Join(appHome, "conversations", cid+".db"))
	_, _ = cdb.Exec(`CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob);`)
	_, _ = cdb.Exec(`INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', X'322463666539636565352d353966652d343032352d613134312d353839313963633230306632')`)
	cdb.Close()

	cfg := config.DefaultConfig()
	cfg.CLIHome = cliHome
	cfg.AppHome = appHome
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	m, err := NewModel(cfg, filepath.Join(cfgDir, "config.toml"), st, model.FilterState{DesktopMode: true, GroupByProject: true})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m.width = 120
	m.height = 32
	m.cursor = 1 // unassigned session

	viewBefore := ansi.Strip(m.View())
	if !strings.Contains(viewBefore, "outside-of-project") {
		t.Fatalf("expected inspector to show outside-of-project before binding, got:\n%s", viewBefore)
	}

	// Open 'P' modal -> excludes deleted ghost project -> pick 'My Dotfiles' -> Enter
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'P'}})
	m = updated.(Model)
	if m.activeModal != modalProject || len(m.projectModal.Options) != 1 || m.projectModal.Options[0].ID != projID {
		t.Fatalf("expected modalProject with [My Dotfiles], got modal=%v opts=%+v", m.activeModal, m.projectModal.Options)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.activeModal != modalNone {
		t.Fatalf("expected modalNone after binding Desktop project, got %v (toast=%q)", m.activeModal, m.toastText)
	}
	if len(m.filtered) != 1 || m.filtered[0].DesktopProjectName != "My Dotfiles" || m.filtered[0].EffectiveDir != config.CanonicalCasePath(projFolder) {
		t.Fatalf("expected session bound to My Dotfiles (%q), got %+v", projFolder, m.filtered)
	}

	viewAfter := ansi.Strip(m.View())
	if !strings.Contains(viewAfter, "My Dotfiles") {
		t.Fatalf("expected inspector to show 'My Dotfiles' after binding, got:\n%s", viewAfter)
	}

	// Pressing 'P' in CLI mode is rejected with toast
	m.filter.DesktopMode = false
	m.activeModal = modalNone
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'P'}})
	m = updated.(Model)
	if m.activeModal != modalNone || !m.toastErr {
		t.Fatalf("expected P in CLI mode to stay in modalNone with error toast, got modal=%v err=%v", m.activeModal, m.toastErr)
	}
}

func TestArchivedSessionDisplayInListAndInspector(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{
			DisplayTitle: "Archived Chat",
			IsCLI:        false,
			IsArchived:   true,
			SectionID:    "work",
			SectionName:  "工作",
			SectionColor: "#60A5FA",
			Raw:          agy.RawSession{ID: "arch-1", StepCount: 5, LastModified: now},
		},
		{
			DisplayTitle: "Active Chat",
			IsCLI:        false,
			IsArchived:   false,
			SectionID:    "work",
			SectionName:  "工作",
			SectionColor: "#60A5FA",
			Raw:          agy.RawSession{ID: "act-1", StepCount: 5, LastModified: now.Add(-time.Hour)},
		},
	}

	m := Model{
		cfg:         config.DefaultConfig(),
		theme:       DefaultTheme(),
		width:       120,
		height:      30,
		allSessions: sessions,
		filtered:    sessions,
		excerpts:    make(map[string]string),
		counts:      model.SectionCounts(sessions, true, false),
		filter:      model.FilterState{DesktopMode: true, GroupByProject: true},
		showPreview: true,
	}
	(&m).rebuildEntries()
	m.cursor = 1 // select arch-1

	viewArch := ansi.Strip(m.View())
	if !strings.Contains(viewArch, i18n.T("Archived", "已归档")) {
		t.Fatalf("expected archived badge in list/inspector, got:\n%s", viewArch)
	}

	// Switch to non-archived session: inspector should not show Archived pill
	m.cursor = 2
	insp := ansi.Strip(m.renderSessionInspector(sessions[1], 50, 24, 46))
	if strings.Contains(insp, i18n.T("Archived", "已归档")) {
		t.Fatalf("expected non-archived inspector not to show Archived badge, got:\n%s", insp)
	}
}

func TestFilterModalArchivedFilter(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{
			DisplayTitle: "Active Chat",
			IsCLI:        false,
			IsArchived:   false,
			SectionID:    "work",
			SectionName:  "工作",
			SectionColor: "#60A5FA",
			Raw:          agy.RawSession{ID: "act-1", StepCount: 5, LastModified: now},
		},
		{
			DisplayTitle: "Archived Chat",
			IsCLI:        false,
			IsArchived:   true,
			SectionID:    "work",
			SectionName:  "工作",
			SectionColor: "#60A5FA",
			Raw:          agy.RawSession{ID: "arch-1", StepCount: 5, LastModified: now.Add(-time.Hour)},
		},
	}

	m := Model{
		cfg:         config.DefaultConfig(),
		theme:       DefaultTheme(),
		width:       120,
		height:      30,
		allSessions: sessions,
		filtered:    sessions,
		excerpts:    make(map[string]string),
		counts:      model.SectionCounts(sessions, true, false),
		filter:      model.FilterState{DesktopMode: true, GroupByProject: true},
	}
	(&m).rebuildEntries()

	// 1. Open filter modal, move to row 6 (Archive Status), cycle Space/Right -> "active", live unchanged
	(&m).openFilterModal()
	m.filterModal.Cursor = 6
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(Model)
	if m.filterModal.Draft.ArchivedFilter != "active" || m.filter.ArchivedFilter != "" {
		t.Fatalf("expected draft='active' and live='', got draft=%q live=%q", m.filterModal.Draft.ArchivedFilter, m.filter.ArchivedFilter)
	}

	// Left cycles back to ""
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(Model)
	if m.filterModal.Draft.ArchivedFilter != "" {
		t.Fatalf("expected Left from 'active' to return '', got %q", m.filterModal.Draft.ArchivedFilter)
	}

	// Left again wraps to "archived"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(Model)
	if m.filterModal.Draft.ArchivedFilter != "archived" {
		t.Fatalf("expected Left from '' to wrap to 'archived', got %q", m.filterModal.Draft.ArchivedFilter)
	}

	// Esc discards draft
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.filter.ArchivedFilter != "" || len(m.filtered) != 2 {
		t.Fatalf("expected Esc to discard ArchivedFilter, got %q len=%d", m.filter.ArchivedFilter, len(m.filtered))
	}

	// 2. Re-open, select "active" with Right, press Enter -> filters to act-1 and shows chip
	(&m).openFilterModal()
	m.filterModal.Cursor = 6
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.filter.ArchivedFilter != "active" || len(m.filtered) != 1 || m.filtered[0].Raw.ID != "act-1" {
		t.Fatalf("expected Enter to apply 'active', got filter=%q filtered=%+v", m.filter.ArchivedFilter, m.filtered)
	}
	barActive := ansi.Strip(m.renderSearchBar())
	if !strings.Contains(barActive, i18n.T("Active only", "仅未归档")) {
		t.Fatalf("expected search bar chip for Active only, got %q", barActive)
	}

	// 3. Re-open, Right -> "archived", Enter -> filters to arch-1 and shows chip
	(&m).openFilterModal()
	m.filterModal.Cursor = 6
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.filter.ArchivedFilter != "archived" || len(m.filtered) != 1 || m.filtered[0].Raw.ID != "arch-1" {
		t.Fatalf("expected Enter to apply 'archived', got filter=%q filtered=%+v", m.filter.ArchivedFilter, m.filtered)
	}
	barArch := ansi.Strip(m.renderSearchBar())
	if !strings.Contains(barArch, i18n.T("Archived only", "仅已归档")) {
		t.Fatalf("expected search bar chip for Archived only, got %q", barArch)
	}

	// 4. Ctrl+L clears ArchivedFilter back to ""
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	m = updated.(Model)
	if m.filter.ArchivedFilter != "" || len(m.filtered) != 2 {
		t.Fatalf("expected Ctrl+L to clear ArchivedFilter, got %q len=%d", m.filter.ArchivedFilter, len(m.filtered))
	}

	// 5. 'r' inside filter modal resets ArchivedFilter
	(&m).openFilterModal()
	m.filterModal.Draft.ArchivedFilter = "archived"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = updated.(Model)
	if m.filterModal.Draft.ArchivedFilter != "" {
		t.Fatalf("expected 'r' to reset draft ArchivedFilter, got %q", m.filterModal.Draft.ArchivedFilter)
	}
}
