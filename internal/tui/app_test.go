package tui

import (
	"strings"
	"testing"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/model"
	"github.com/xinx1n/agys/internal/store"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestTUIRenderAndModalsSmoke(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", cfgDir)
	cfg := config.DefaultConfig()
	st, err := store.Open(cfgDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	m := Model{
		cfg:         cfg,
		cfgPath:     cfgDir + "/config.toml",
		metaStore:   st,
		theme:       DefaultTheme(),
		showPreview: true,
		excerpts:    make(map[string]string),
		allSessions: model.BuildSessions([]agy.RawSession{
			{
				ID:             "11111111-1111-1111-1111-111111111111",
				Title:          "中文测试会话标题",
				WorkspacePaths: []string{"/Users/demo/projects/demo"},
				AppDataDir:     "antigravity-cli",
				StepCount:      12,
				DiskSizeBytes:  102400,
			},
		}, map[string]store.SessionMeta{}, cfg),
	}
	m.buildTabs()
	m.counts = model.SectionCounts(m.allSessions, false)
	m.filtered = m.allSessions

	// Wide terminal
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = updated.(Model)
	if v := m.View(); v == "" {
		t.Fatal("expected non-empty wide view")
	}

	// Narrow terminal
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(Model)
	if v := m.View(); v == "" {
		t.Fatal("expected non-empty narrow view")
	}

	// Open and close Tag, Section, Filter, Dir, Help modals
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

func TestFooterANSIWidthAndNoGarble(t *testing.T) {
	m := Model{
		theme: DefaultTheme(),
		width: 120,
	}
	footer := m.renderFooter()
	if strings.ContainsRune(footer, '\uFFFD') {
		t.Fatalf("footer contains replacement character: %q", footer)
	}
	if w := lipgloss.Width(footer); w > m.width {
		t.Fatalf("footer width %d exceeds %d", w, m.width)
	}
	for _, want := range []string{"分区", "改目录", "搜索"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("expected wide footer to contain %q, got %q", want, footer)
		}
	}

	m.width = 60
	narrow := m.renderFooter()
	if strings.ContainsRune(narrow, '\uFFFD') {
		t.Fatalf("narrow footer contains replacement character: %q", narrow)
	}
	if w := lipgloss.Width(narrow); w > m.width {
		t.Fatalf("narrow footer width %d exceeds %d", w, m.width)
	}
}
