//go:build screenshots

package tui

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"
)

func TestGenerateScreenshots(t *testing.T) {
	chromeBin := findChromeBinary()
	if chromeBin == "" {
		t.Fatal("Chrome/Chromium binary not found; set AGYS_CHROME_BIN or install Google Chrome")
	}

	origHome := os.Getenv("HOME")
	t.Setenv("HOME", "/Users/demo")
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Set(prev) })

	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	tmpDir := t.TempDir()

	only := strings.ToLower(strings.TrimSpace(os.Getenv("AGYS_SHOTS_LANG")))
	if only == "" || only == "zh" {
		generateLocaleScreenshots(t, chromeBin, origHome, tmpDir, filepath.Join(repoRoot, "docs", "images"), i18n.LangZH)
	}
	if only == "" || only == "en" {
		generateLocaleScreenshots(t, chromeBin, origHome, tmpDir, filepath.Join(repoRoot, "docs", "images", "en"), i18n.LangEN)
	}
}

func findChromeBinary() string {
	if env := strings.TrimSpace(os.Getenv("AGYS_CHROME_BIN")); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func generateLocaleScreenshots(t *testing.T, chromeBin, chromeHome, tmpDir, outDir string, lang i18n.Lang) {
	t.Helper()
	i18n.Set(lang)

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	now := time.Now()
	today1432 := time.Date(now.Year(), now.Month(), now.Day(), 14, 32, 0, 0, now.Location())
	today1108 := time.Date(now.Year(), now.Month(), now.Day(), 11, 8, 0, 0, now.Location())
	if today1432.After(now) {
		today1432 = now.Add(-25 * time.Minute)
	}
	if today1108.After(now) {
		today1108 = now.Add(-2 * time.Hour)
	}

	cfg := &config.Config{
		Language:      string(lang),
		DefaultSource: "cli",
		Sections: []config.SectionConfig{
			{ID: "work", Name: i18n.T("Work", "工作"), Color: "#58A6FF", MatchPaths: []string{"~/work/**"}},
			{ID: "personal", Name: i18n.T("Personal", "个人"), Color: "#3FB950", MatchPaths: []string{"~/projects/**"}},
			{ID: "temp", Name: i18n.T("Temp", "临时"), Color: "#D29922", MatchPaths: []string{"~/tmp/**"}},
		},
	}

	abs := func(rel string) string { return filepath.Join("/Users/demo", rel) }

	raw := []agy.RawSession{
		{
			ID:             "a1b2c3d4-1111-4000-8000-000000000001",
			Title:          i18n.T("Refactor payment webhook idempotency", "重构订单支付回调幂等性校验"),
			Status:         "RUNNING",
			StepCount:      186,
			DiskSizeBytes:  14200 * 1024,
			LastModified:   today1432,
			LastUserInput:  today1432,
			WorkspacePaths: []string{abs("work/acme-api")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "a1b2c3d4-1111-4000-8000-000000000002",
			Title:          i18n.T("Debug Redis connection pool timeouts", "排查 Redis 连接池偶发超时"),
			Status:         "IDLE",
			StepCount:      74,
			DiskSizeBytes:  5800 * 1024,
			LastModified:   today1108,
			LastUserInput:  today1108,
			WorkspacePaths: []string{abs("work/acme-api")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "a1b2c3d4-1111-4000-8000-000000000003",
			Title:          i18n.T("Update OpenAPI v3 specification", "补充 OpenAPI v3 接口规范"),
			Status:         "IDLE",
			StepCount:      32,
			DiskSizeBytes:  1900 * 1024,
			LastModified:   now.AddDate(0, 0, -2),
			LastUserInput:  now.AddDate(0, 0, -2),
			WorkspacePaths: []string{abs("work/acme-api")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "b2c3d4e5-2222-4000-8000-000000000004",
			Title:          i18n.T("Optimize dashboard first-paint latency", "优化数据看板首屏加载耗时"),
			Status:         "IDLE",
			StepCount:      96,
			DiskSizeBytes:  8400 * 1024,
			LastModified:   now.AddDate(0, 0, -1),
			LastUserInput:  now.AddDate(0, 0, -1),
			WorkspacePaths: []string{abs("work/web-console")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "b2c3d4e5-2222-4000-8000-000000000005",
			Title:          i18n.T("Fix dark-mode table border contrast", "修复暗色模式表格边框对比度"),
			Status:         "IDLE",
			StepCount:      28,
			DiskSizeBytes:  2300 * 1024,
			LastModified:   now.AddDate(0, 0, -5),
			LastUserInput:  now.AddDate(0, 0, -5),
			WorkspacePaths: []string{abs("work/web-console")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "c3d4e5f6-3333-4000-8000-000000000006",
			Title:          i18n.T("Migrate Kubernetes Ingress to Gateway API", "迁移 Kubernetes Ingress 至 Gateway API"),
			Status:         "IDLE",
			StepCount:      54,
			DiskSizeBytes:  4100 * 1024,
			LastModified:   now.AddDate(0, 0, -3),
			LastUserInput:  now.AddDate(0, 0, -3),
			WorkspacePaths: []string{abs("work/deploy-infra")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "d4e5f6a7-4444-4000-8000-000000000007",
			Title:          i18n.T("Implement SQLite FTS5 full-text search", "实现 FTS5 全文检索与搜索补全"),
			Status:         "IDLE",
			StepCount:      112,
			DiskSizeBytes:  6200 * 1024,
			LastModified:   now.AddDate(0, 0, -1),
			LastUserInput:  now.AddDate(0, 0, -1),
			WorkspacePaths: []string{abs("projects/agys")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "d4e5f6a7-4444-4000-8000-000000000008",
			Title:          i18n.T("Align right-side columns in project view", "优化项目分组视图右侧列对齐"),
			Status:         "IDLE",
			StepCount:      48,
			DiskSizeBytes:  3100 * 1024,
			LastModified:   now.AddDate(0, 0, -4),
			LastUserInput:  now.AddDate(0, 0, -4),
			WorkspacePaths: []string{abs("projects/agys")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "e5f6a7b8-5555-4000-8000-000000000009",
			Title:          i18n.T("Configure Ghostty theme and keybindings", "配置 Ghostty 终端主题与快捷键"),
			Status:         "IDLE",
			StepCount:      24,
			DiskSizeBytes:  1600 * 1024,
			LastModified:   now.AddDate(0, 0, -7),
			LastUserInput:  now.AddDate(0, 0, -7),
			WorkspacePaths: []string{abs("projects/dotfiles")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "f6a7b8c9-6666-4000-8000-000000000010",
			Title:          i18n.T("Benchmark SQLite WAL vs in-memory index", "对比 SQLite WAL 与内存索引查询性能"),
			Status:         "IDLE",
			StepCount:      19,
			DiskSizeBytes:  890 * 1024,
			LastModified:   now.AddDate(0, 0, -8),
			LastUserInput:  now.AddDate(0, 0, -8),
			WorkspacePaths: []string{abs("tmp/sql-bench")},
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "07b8c9d0-7777-4000-8000-000000000011",
			Title:          i18n.T("Summarize Raft consensus paper notes", "整理 Raft 分布式共识算法读书笔记"),
			Status:         "IDLE",
			StepCount:      22,
			DiskSizeBytes:  1100 * 1024,
			LastModified:   now.AddDate(0, 0, -17),
			LastUserInput:  now.AddDate(0, 0, -17),
			WorkspacePaths: []string{abs("notes/reading")},
			AppDataDir:     "antigravity-cli",
		},
	}

	meta := map[string]store.SessionMeta{
		"a1b2c3d4-1111-4000-8000-000000000001": {
			Pinned: true,
			Tags:   []string{"backend", "urgent"},
			Note:   i18n.T("Finish load test in staging before Friday release", "需在周五发布前完成沙箱压测"),
		},
		"b2c3d4e5-2222-4000-8000-000000000004": {Tags: []string{"frontend"}},
		"c3d4e5f6-3333-4000-8000-000000000006": {Tags: []string{"devops"}},
		"d4e5f6a7-4444-4000-8000-000000000007": {Tags: []string{"go", "tui"}},
	}

	sessions := model.BuildSessions(raw, meta, cfg)
	for i := range sessions {
		sessions[i].DirExists = !strings.HasSuffix(sessions[i].EffectiveDir, "deploy-infra")
	}

	newDemoModel := func() Model {
		ti := textinput.New()
		ti.Placeholder = i18n.T("Search title / path / #tag / sec:work / @path / ft:body...", "搜索标题 / 路径 / #标签 / sec:work / @路径 / ft:正文...")
		ti.CharLimit = 200
		ti.Width = 50

		m := Model{
			cfg:         cfg,
			theme:       DefaultTheme(),
			width:       128,
			height:      34,
			showPreview: true,
			collapsed:   make(map[string]bool),
			excerpts: map[string]string{
				"a1b2c3d4-1111-4000-8000-000000000001": i18n.T(
					"Review idempotency key generation in payment/callback.go so duplicate webhooks trigger only one state transition, and add concurrency tests.",
					"请检查 payment/callback.go 中的幂等键生成逻辑，确保重复回调仅触发一次状态流转，并补充并发测试。",
				),
				"d4e5f6a7-4444-4000-8000-000000000007": i18n.T(
					"Use SQLite FTS5 virtual table for sub-millisecond full-text search across conversation bodies, toggled via Ctrl+F.",
					"使用 SQLite FTS5 对话全文检索替代全表 LIKE 扫描，并支持在 TUI 搜索框内通过 Ctrl+F 一键切换。",
				),
			},
			filter:      model.FilterState{GroupByProject: true},
			searchInput: ti,
			allSessions: sessions,
			usageSnap: &agy.UsageSnapshot{
				FetchedAt: today1432,
				Groups: []agy.UsageGroup{
					{
						Name:        "Gemini Models",
						Description: "Models within this group: Gemini 4 Neon, Gemini 4 Carbon, Gemini 4 Hydrogen",
						Buckets: []agy.UsageBucket{
							{
								ID:                "gemini-5h",
								Name:              "Five Hour Limit Remaining",
								Window:            "5h",
								RemainingFraction: 0.84,
								ResetTime:         now.Add(2*time.Hour + 35*time.Minute).UTC().Format(time.RFC3339),
							},
							{
								ID:                "gemini-weekly",
								Name:              "Weekly Limit Remaining",
								Window:            "weekly",
								RemainingFraction: 0.42,
								ResetTime:         now.Add(58 * time.Hour).UTC().Format(time.RFC3339),
							},
						},
					},
					{
						Name:        "Claude and GPT models",
						Description: "Models within this group: Claude Opus 5.5, Claude Sonnet 5.5",
						Buckets: []agy.UsageBucket{
							{
								ID:                "3p-5h",
								Name:              "Five Hour Limit Remaining",
								Window:            "5h",
								RemainingFraction: 1.0,
							},
							{
								ID:                "3p-weekly",
								Name:              "Weekly Limit Remaining",
								Window:            "weekly",
								RemainingFraction: 0.96,
								ResetTime:         now.Add(102 * time.Hour).UTC().Format(time.RFC3339),
							},
						},
					},
				},
			},
		}
		(&m).buildTabs()
		m.counts = model.SectionCounts(m.allSessions, false, false)
		m.filtered = model.ApplyFilter(m.allSessions, m.filter, m.ftsHits, now)
		(&m).rebuildEntries()
		return m
	}

	renderPNG := func(name, ansiView, winTitle string) {
		htmlPath := filepath.Join(tmpDir, fmt.Sprintf("%s-%s.html", lang, name))
		pngPath := filepath.Join(outDir, name+".png")
		profileDir := filepath.Join(tmpDir, fmt.Sprintf("chrome-%s-%s", lang, name))
		if err := os.WriteFile(htmlPath, []byte(renderShotHTML(ansiView, winTitle, lang)), 0o644); err != nil {
			t.Fatalf("write html %s: %v", htmlPath, err)
		}
		cmd := exec.Command(
			chromeBin,
			"--headless=new",
			"--disable-gpu",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-background-networking",
			"--disable-sync",
			"--use-mock-keychain",
			"--password-store=basic",
			"--user-data-dir="+profileDir,
			"--force-device-scale-factor=2",
			"--hide-scrollbars",
			"--window-size=1102,718",
			"--screenshot="+pngPath,
			"file://"+htmlPath,
		)
		if chromeHome != "" {
			env := make([]string, 0, len(os.Environ()))
			for _, kv := range os.Environ() {
				if strings.HasPrefix(kv, "HOME=") {
					continue
				}
				env = append(env, kv)
			}
			cmd.Env = append(env, "HOME="+chromeHome)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("chrome screenshot %s failed: %v\n%s", pngPath, err, string(out))
		}
	}

	// 1. Overview
	m1 := newDemoModel()
	m1.cursor = 1
	renderPNG("overview", m1.View(), "agys — ~/work/acme-api")

	// 2. FTS5 Full-Text Search
	m2 := newDemoModel()
	m2.filter.FullTextMode = true
	m2.filter.Query = "SQLite"
	m2.searchInput.SetValue("SQLite")
	m2.ftsHits = map[string]agy.FTSHit{
		"d4e5f6a7-4444-4000-8000-000000000007": {
			ConversationID: "d4e5f6a7-4444-4000-8000-000000000007",
			Field:          i18n.T("Assistant", "助手回复"),
			Snippet: i18n.T(
				"Integrated SQLite FTS5 virtual table conversations_fts for millisecond full-text search and centered snippet highlighting.",
				"已接入 SQLite FTS5 虚拟表 conversations_fts，针对中文和代码标识提供毫秒级正文全文检索与摘要片段高亮。",
			),
			MatchedTerm: "SQLite",
		},
		"f6a7b8c9-6666-4000-8000-000000000010": {
			ConversationID: "f6a7b8c9-6666-4000-8000-000000000010",
			Field:          i18n.T("User", "用户消息"),
			Snippet: i18n.T(
				"Benchmark SQLite WAL mode vs in-memory index under 100k concurrent read/write queries.",
				"对比 SQLite WAL 模式与内存索引在 10 万条记录下的并发读写延迟表现。",
			),
			MatchedTerm: "SQLite",
		},
	}
	m2.filtered = model.ApplyFilter(m2.allSessions, m2.filter, m2.ftsHits, now)
	(&m2).rebuildEntries()
	m2.cursor = 1
	renderPNG("search-fts", m2.View(), i18n.T("agys — FTS5 Full-Text Search", "agys — FTS5 全文检索"))

	// 3. Change Session Directory modal
	m3 := newDemoModel()
	for i, ent := range m3.entries {
		if ent.Kind == entrySession && m3.groups[ent.GroupIdx].Sessions[ent.SessionIdx].Raw.ID == "c3d4e5f6-3333-4000-8000-000000000006" {
			m3.cursor = i
			break
		}
	}
	(&m3).openDirModal()
	m3.dirModal.Input.SetValue("~/work/deploy-platform")
	m3.dirModal.Input.CursorEnd()
	m3.dirModal.Candidates = []dirCandidate{
		{Path: "~/work/deploy-platform", Source: i18n.T("Nearby", "附近目录")},
		{Path: "~/work/acme-api", Source: i18n.T("Project", "已有项目")},
		{Path: "~/work/web-console", Source: i18n.T("Project", "已有项目")},
		{Path: "~/projects/agys", Source: i18n.T("Project", "已有项目")},
	}
	m3.dirModal.Cursor = 0
	renderPNG("relocate", m3.View(), i18n.T("agys — Change Session Directory", "agys — 修改会话目录"))

	// 4. Model Quota Overview modal
	m4 := newDemoModel()
	m4.activeModal = modalUsage
	renderPNG("usage", m4.View(), i18n.T("agys — Model Quota Overview", "agys — 模型配额概览"))
}

func shotBoxDrawingSVG(r rune) string {
	switch r {
	case '│':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="4" y1="0" x2="4" y2="18" stroke="currentColor" stroke-width="1"/></svg>`
	case '┃':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="4" y1="0" x2="4" y2="18" stroke="currentColor" stroke-width="2.5"/></svg>`
	case '─':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="0" y1="9" x2="8" y2="9" stroke="currentColor" stroke-width="1"/></svg>`
	case '╭':
		return `<svg viewBox="0 0 8 18" width="8" height="18"><path d="M4 18 L4 13 Q4 9 8 9" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '╮':
		return `<svg viewBox="0 0 8 18" width="8" height="18"><path d="M0 9 Q4 9 4 13 L4 18" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '╰':
		return `<svg viewBox="0 0 8 18" width="8" height="18"><path d="M4 0 L4 5 Q4 9 8 9" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '╯':
		return `<svg viewBox="0 0 8 18" width="8" height="18"><path d="M0 9 Q4 9 4 5 L4 0" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '┌':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><path d="M4 18 L4 9 L8 9" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '┐':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><path d="M0 9 L4 9 L4 18" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '└':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><path d="M4 0 L4 9 L8 9" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '┘':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><path d="M0 9 L4 9 L4 0" fill="none" stroke="currentColor" stroke-width="1"/></svg>`
	case '├':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="4" y1="0" x2="4" y2="18" stroke="currentColor" stroke-width="1"/><line x1="4" y1="9" x2="8" y2="9" stroke="currentColor" stroke-width="1"/></svg>`
	case '┤':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="4" y1="0" x2="4" y2="18" stroke="currentColor" stroke-width="1"/><line x1="0" y1="9" x2="4" y2="9" stroke="currentColor" stroke-width="1"/></svg>`
	case '┬':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="0" y1="9" x2="8" y2="9" stroke="currentColor" stroke-width="1"/><line x1="4" y1="9" x2="4" y2="18" stroke="currentColor" stroke-width="1"/></svg>`
	case '┴':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="0" y1="9" x2="8" y2="9" stroke="currentColor" stroke-width="1"/><line x1="4" y1="0" x2="4" y2="9" stroke="currentColor" stroke-width="1"/></svg>`
	case '┼':
		return `<svg viewBox="0 0 8 18" width="8" height="18" shape-rendering="crispEdges"><line x1="0" y1="9" x2="8" y2="9" stroke="currentColor" stroke-width="1"/><line x1="4" y1="0" x2="4" y2="18" stroke="currentColor" stroke-width="1"/></svg>`
	default:
		return ""
	}
}

func renderShotHTML(ansiStr, windowTitle string, lang i18n.Lang) string {
	type textStyle struct {
		fg, bg                 string
		bold, dim, italic, udl bool
	}
	basic := []string{"#161b22", "#ff7b72", "#3fb950", "#d29922", "#58a6ff", "#bc8cff", "#39c5cf", "#b1bac4"}
	bright := []string{"#6e7681", "#ffa198", "#56d364", "#e3b341", "#79c0ff", "#d2a8ff", "#56d4dd", "#f0f6fc"}
	ansi256 := func(n int) string {
		if n < 0 {
			return ""
		}
		if n < 8 {
			return basic[n]
		}
		if n < 16 {
			return bright[n-8]
		}
		if n < 232 {
			n -= 16
			c := func(v int) int {
				if v == 0 {
					return 0
				}
				return 55 + v*40
			}
			return fmt.Sprintf("#%02x%02x%02x", c(n/36), c((n%36)/6), c(n%6))
		}
		v := 8 + (n-232)*10
		return fmt.Sprintf("#%02x%02x%02x", v, v, v)
	}

	var body strings.Builder
	for _, line := range strings.Split(ansiStr, "\n") {
		body.WriteString(`<div class="row">`)
		var st textStyle
		i := 0
		for i < len(line) {
			if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && ((line[j] >= '0' && line[j] <= '9') || line[j] == ';') {
					j++
				}
				if j < len(line) && line[j] == 'm' {
					p := line[i+2 : j]
					if p == "" {
						st = textStyle{}
					} else {
						parts := strings.Split(p, ";")
						for k := 0; k < len(parts); k++ {
							code, _ := strconv.Atoi(parts[k])
							switch {
							case code == 0:
								st = textStyle{}
							case code == 1:
								st.bold = true
							case code == 2:
								st.dim = true
							case code == 3:
								st.italic = true
							case code == 4:
								st.udl = true
							case code == 22:
								st.bold, st.dim = false, false
							case code == 23:
								st.italic = false
							case code == 24:
								st.udl = false
							case code == 39:
								st.fg = ""
							case code == 49:
								st.bg = ""
							case code >= 30 && code <= 37:
								st.fg = basic[code-30]
							case code >= 90 && code <= 97:
								st.fg = bright[code-90]
							case code >= 40 && code <= 47:
								st.bg = basic[code-40]
							case code >= 100 && code <= 107:
								st.bg = bright[code-100]
							case code == 38 && k+1 < len(parts):
								if parts[k+1] == "5" && k+2 < len(parts) {
									n, _ := strconv.Atoi(parts[k+2])
									st.fg = ansi256(n)
									k += 2
								} else if parts[k+1] == "2" && k+4 < len(parts) {
									r, _ := strconv.Atoi(parts[k+2])
									g, _ := strconv.Atoi(parts[k+3])
									b, _ := strconv.Atoi(parts[k+4])
									st.fg = fmt.Sprintf("#%02x%02x%02x", r, g, b)
									k += 4
								}
							case code == 48 && k+1 < len(parts):
								if parts[k+1] == "5" && k+2 < len(parts) {
									n, _ := strconv.Atoi(parts[k+2])
									st.bg = ansi256(n)
									k += 2
								} else if parts[k+1] == "2" && k+4 < len(parts) {
									r, _ := strconv.Atoi(parts[k+2])
									g, _ := strconv.Atoi(parts[k+3])
									b, _ := strconv.Atoi(parts[k+4])
									st.bg = fmt.Sprintf("#%02x%02x%02x", r, g, b)
									k += 4
								}
							}
						}
					}
					i = j + 1
					continue
				}
			}

			r := rune(line[i])
			sz := 1
			if r >= 0x80 {
				for _, rr := range line[i:] {
					r = rr
					sz = len(string(rr))
					break
				}
			}
			i += sz

			var css []string
			if st.fg != "" {
				css = append(css, "color:"+st.fg)
			}
			if st.bg != "" {
				css = append(css, "background-color:"+st.bg)
			}
			if st.bold {
				css = append(css, "font-weight:700")
			}
			if st.dim {
				css = append(css, "opacity:0.75")
			}
			if st.italic {
				css = append(css, "font-style:italic")
			}
			if st.udl {
				css = append(css, "text-decoration:underline")
			}

			svg := shotBoxDrawingSVG(r)
			cls := "c1"
			if svg == "" && lipgloss.Width(string(r)) == 2 {
				cls = "c2"
			}
			c := svg
			if c == "" {
				if r == ' ' {
					c = "&nbsp;"
				} else {
					c = html.EscapeString(string(r))
				}
			}
			if len(css) > 0 {
				body.WriteString(`<span class="` + cls + `" style="` + strings.Join(css, ";") + `">` + c + `</span>`)
			} else {
				body.WriteString(`<span class="` + cls + `">` + c + `</span>`)
			}
		}
		body.WriteString("</div>")
	}

	htmlLang := "en"
	if lang == i18n.LangZH {
		htmlLang = "zh-CN"
	}
	return fmt.Sprintf(`<!DOCTYPE html><html lang="%s"><head><meta charset="utf-8"><style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body { background: #070a0f; font-family: "SF Mono", "Menlo", "Monaco", "PingFang SC", "Hiragino Sans GB", "Heiti SC", monospace; -webkit-font-smoothing: antialiased; }
  .stage { display: inline-block; padding: 24px; background: radial-gradient(circle at 20%% 0%%, #121a2a 0%%, #070a0f 70%%); }
  .window { background: #0d1117; border: 1px solid #2b3446; border-radius: 12px; box-shadow: 0 20px 50px rgba(0,0,0,0.65); overflow: hidden; }
  .titlebar { height: 32px; background: #131924; border-bottom: 1px solid #212938; display: flex; align-items: center; padding: 0 14px; position: relative; }
  .dots { display: flex; gap: 8px; } .dot { width: 11px; height: 11px; border-radius: 50%%; }
  .dot.red { background: #ff5f56; } .dot.yellow { background: #ffbd2e; } .dot.green { background: #27c93f; }
  .title { position: absolute; left: 50%%; transform: translateX(-50%%); color: #8b949e; font-size: 12px; font-weight: 500; }
  .screen { padding: 12px 14px; color: #e6edf3; font-size: 12.5px; font-variant-ligatures: none; }
  .row { display: flex; height: 18px; line-height: 18px; white-space: nowrap; }
  .c1 { display: inline-flex; align-items: center; justify-content: center; width: 8px; flex: 0 0 8px; height: 18px; overflow: visible; }
  .c2 { display: inline-flex; align-items: center; justify-content: center; width: 16px; flex: 0 0 16px; height: 18px; }
</style></head><body><div class="stage"><div class="window"><div class="titlebar"><div class="dots"><span class="dot red"></span><span class="dot yellow"></span><span class="dot green"></span></div><div class="title">%s</div></div><div class="screen">%s</div></div></div></body></html>`, htmlLang, html.EscapeString(windowTitle), body.String())
}
