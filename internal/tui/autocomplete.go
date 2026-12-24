package tui

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/model"

	"github.com/charmbracelet/lipgloss"
)

type suggestKind int

const (
	suggestNone suggestKind = iota
	suggestTag
	suggestPath
	suggestSection
)

type suggestItem struct {
	Insert string
	Label  string
	Detail string
}

// detectActiveToken inspects the whitespace-delimited token around runePos
// and returns whether it triggers #, @, or sec: autocomplete.
func detectActiveToken(val string, runePos int) (kind suggestKind, prefix string, tokStart, tokEnd int) {
	runes := []rune(val)
	if runePos < 0 {
		runePos = 0
	}
	if runePos > len(runes) {
		runePos = len(runes)
	}

	tokStart = runePos
	for tokStart > 0 && !unicode.IsSpace(runes[tokStart-1]) {
		tokStart--
	}
	tokEnd = runePos
	for tokEnd < len(runes) && !unicode.IsSpace(runes[tokEnd]) {
		tokEnd++
	}

	tok := string(runes[tokStart:tokEnd])
	switch {
	case strings.HasPrefix(tok, "#"):
		return suggestTag, strings.TrimPrefix(tok, "#"), tokStart, tokEnd
	case strings.HasPrefix(tok, "@"):
		return suggestPath, strings.TrimPrefix(tok, "@"), tokStart, tokEnd
	case strings.HasPrefix(tok, "sec:"):
		return suggestSection, strings.TrimPrefix(tok, "sec:"), tokStart, tokEnd
	case strings.HasPrefix(tok, "section:"):
		return suggestSection, strings.TrimPrefix(tok, "section:"), tokStart, tokEnd
	default:
		return suggestNone, "", tokStart, tokEnd
	}
}

func (m *Model) clearSuggestions() {
	m.suggestKind = suggestNone
	m.suggestItems = nil
	m.suggestCursor = 0
	m.suggestBoxH = 0
}

func (m *Model) refreshSuggestions() {
	if !m.searchFocused {
		m.clearSuggestions()
		return
	}
	kind, prefix, tokStart, tokEnd := detectActiveToken(m.searchInput.Value(), m.searchInput.Position())
	m.suggestKind = kind
	m.suggestTokStart = tokStart
	m.suggestTokEnd = tokEnd
	if kind == suggestNone {
		m.suggestItems = nil
		m.suggestCursor = 0
		return
	}

	lowPrefix := strings.ToLower(prefix)
	var items []suggestItem

	switch kind {
	case suggestTag:
		for _, tc := range m.activeTagCounts() {
			if lowPrefix == "" || strings.Contains(strings.ToLower(tc.Tag), lowPrefix) {
				items = append(items, suggestItem{
					Insert: "#" + tc.Tag,
					Label:  "#" + tc.Tag,
					Detail: i18n.Tf("%d", "%d 条", tc.Count),
				})
			}
		}

	case suggestPath:
		seenDir := make(map[string]bool)
		for _, s := range m.allSessions {
			if model.IsSubagentSession(s) || m.filter.DesktopMode == s.IsCLI {
				continue
			}
			if !m.filter.ShowEmpty && model.IsEmptyGhostSession(s) {
				continue
			}
			dir := s.EffectiveDir
			if dir == "" || seenDir[dir] {
				continue
			}
			seenDir[dir] = true

			contracted := config.ContractHome(dir)
			base := filepath.Base(filepath.Clean(dir))
			if lowPrefix == "" ||
				strings.Contains(strings.ToLower(base), lowPrefix) ||
				strings.Contains(strings.ToLower(contracted), lowPrefix) {
				tok := derivePathToken(dir)
				items = append(items, suggestItem{
					Insert: "@" + tok,
					Label:  "@" + base,
					Detail: contracted,
				})
			}
		}

	case suggestSection:
		if m.cfg != nil {
			for _, sec := range m.cfg.Sections {
				if lowPrefix == "" ||
					strings.Contains(strings.ToLower(sec.ID), lowPrefix) ||
					strings.Contains(strings.ToLower(sec.Name), lowPrefix) {
					items = append(items, suggestItem{
						Insert: "sec:" + sec.ID,
						Label:  "sec:" + sec.ID,
						Detail: sec.Name,
					})
				}
			}
		}
		if lowPrefix == "" ||
			strings.Contains("unassigned", lowPrefix) ||
			strings.Contains("未分类", prefix) {
			items = append(items, suggestItem{
				Insert: "sec:" + model.SectionUnassigned,
				Label:  "sec:" + model.SectionUnassigned,
				Detail: i18n.T("Unassigned", "未分类"),
			})
		}
	}

	m.suggestItems = items
	if m.suggestCursor >= len(items) {
		m.suggestCursor = max(0, len(items)-1)
	}
}

// derivePathToken picks a space-free token for @path matching.
func derivePathToken(dir string) string {
	clean := filepath.Clean(dir)
	base := filepath.Base(clean)
	if base != "" && !strings.ContainsAny(base, " \t") {
		return base
	}
	parts := strings.Split(filepath.ToSlash(clean), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		p := parts[i]
		if p != "" && !strings.ContainsAny(p, " \t") {
			return p
		}
	}
	return strings.ReplaceAll(base, " ", "")
}

func (m *Model) acceptSuggestion() bool {
	if m.suggestKind == suggestNone || len(m.suggestItems) == 0 {
		return false
	}
	if m.suggestCursor < 0 || m.suggestCursor >= len(m.suggestItems) {
		return false
	}
	chosen := m.suggestItems[m.suggestCursor]

	runes := []rune(m.searchInput.Value())
	start := max(0, min(m.suggestTokStart, len(runes)))
	end := max(start, min(m.suggestTokEnd, len(runes)))

	insertRunes := []rune(chosen.Insert + " ")
	next := make([]rune, 0, len(runes)-(end-start)+len(insertRunes))
	next = append(next, runes[:start]...)
	next = append(next, insertRunes...)
	next = append(next, runes[end:]...)

	m.searchInput.SetValue(string(next))
	m.searchInput.SetCursor(start + len(insertRunes))
	m.applyFilter()
	m.refreshSuggestions()
	return true
}

func (m Model) renderSuggestBox() (string, int) {
	if !m.searchFocused || m.suggestKind == suggestNone {
		return "", 0
	}

	var title, emptyMsg string
	switch m.suggestKind {
	case suggestTag:
		title = i18n.T("Tag Suggestions", "补全标签")
		emptyMsg = i18n.T("No tags yet (press t on a session to add)", "暂无可用标签（选中会话按 t 添加）")
	case suggestPath:
		title = i18n.T("Path Suggestions", "补全项目路径")
		emptyMsg = i18n.T("No matching project paths", "没有匹配的项目路径")
	case suggestSection:
		title = i18n.T("Section Suggestions", "补全分区")
		emptyMsg = i18n.T("No matching sections", "没有匹配的分区")
	}

	boxW := max(24, m.width-2)
	innerW := max(16, boxW-4)

	var lines []string
	hint := i18n.T("↑/↓ Select · Tab/Enter Complete · Esc Exit", "↑/↓ 选择 · Tab/Enter 补全 · Esc 退出")
	headerLeft := m.theme.SectionHeader.Render(title)
	headerRight := m.theme.MutedText.Render(hint)
	gap := max(1, innerW-lipgloss.Width(headerLeft)-lipgloss.Width(headerRight))
	if lipgloss.Width(headerLeft)+lipgloss.Width(headerRight)+1 > innerW {
		lines = append(lines, headerLeft)
	} else {
		lines = append(lines, headerLeft+strings.Repeat(" ", gap)+headerRight)
	}

	if len(m.suggestItems) == 0 {
		lines = append(lines, "  "+m.theme.MutedText.Render(emptyMsg))
	} else {
		maxShow := 6
		start := 0
		if m.suggestCursor >= maxShow {
			start = m.suggestCursor - maxShow + 1
		}
		end := min(len(m.suggestItems), start+maxShow)
		for i := start; i < end; i++ {
			it := m.suggestItems[i]
			focused := i == m.suggestCursor
			rail := "  "
			labelStyle := m.theme.Title
			if focused {
				rail = m.theme.AccentRail.Render("┃") + " "
				labelStyle = m.theme.TitleSelected
			}
			labelMax := max(10, innerW/2)
			labelStr := labelStyle.Render(truncateWidth(it.Label, labelMax))
			detailMax := max(8, innerW-lipgloss.Width(rail)-lipgloss.Width(labelStr)-3)
			detailStr := m.theme.MutedText.Render(truncateWidth(it.Detail, detailMax))
			rowGap := max(1, innerW-lipgloss.Width(rail)-lipgloss.Width(labelStr)-lipgloss.Width(detailStr))
			lines = append(lines, rail+labelStr+strings.Repeat(" ", rowGap)+detailStr)
		}
	}

	rendered := m.theme.PanelFocused.Width(boxW).Render(strings.Join(lines, "\n"))
	return rendered, lipgloss.Height(rendered)
}
