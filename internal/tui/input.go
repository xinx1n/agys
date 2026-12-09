package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// renderBarInput renders a textinput.Model with a thin vertical bar cursor ("│")
// instead of bubbles' default reverse-video block cursor.
func renderBarInput(ti textinput.Model, focused bool, theme Theme) string {
	s, _ := renderBarInputWithOffset(ti, focused, theme, false)
	return s
}

// renderBarInputWithOffset renders ti and also returns the 0-based display-column offset
// of the cursor within the rendered field. When useHardwareCursor is true and focused,
// no virtual "│" character is injected so the terminal's native DECSCUSR bar cursor
// sits cleanly at that exact column and anchors OS IME candidate windows.
func renderBarInputWithOffset(ti textinput.Model, focused bool, theme Theme, useHardwareCursor bool) (string, int) {
	val := ti.Value()
	runes := []rune(val)
	pos := ti.Position()
	if pos < 0 {
		pos = 0
	}
	if pos > len(runes) {
		pos = len(runes)
	}

	bar := ""
	if focused && !useHardwareCursor {
		if ti.Cursor.Blink {
			bar = theme.CursorBarDim.Render("│")
		} else {
			bar = theme.CursorBar.Render("│")
		}
	}

	// Empty input: show placeholder (with leading bar cursor if virtual).
	if len(runes) == 0 {
		ph := ti.Placeholder
		if ti.Width > 0 {
			ph = truncateWidth(ph, max(1, ti.Width-2))
		}
		if focused {
			return bar + theme.MutedText.Render(ph), 0
		}
		return theme.MutedText.Render(ph), 0
	}

	// Compute visible rune window centered around pos so horizontal scrolling stays CJK-safe.
	maxW := ti.Width
	if maxW <= 0 {
		maxW = 60
	}
	availW := max(4, maxW-1) // reserve 1 cell for the cursor

	start := 0
	end := len(runes)

	if lipgloss.Width(val) > availW {
		beforeBudget := max(2, availW*3/4)
		w := 0
		start = pos
		for start > 0 {
			rw := lipgloss.Width(string(runes[start-1]))
			if w+rw > beforeBudget {
				break
			}
			w += rw
			start--
		}
		end = pos
		for end < len(runes) {
			rw := lipgloss.Width(string(runes[end]))
			if w+rw > availW {
				break
			}
			w += rw
			end++
		}
		for start > 0 {
			rw := lipgloss.Width(string(runes[start-1]))
			if w+rw > availW {
				break
			}
			w += rw
			start--
		}
	}

	before := string(runes[start:pos])
	after := string(runes[pos:end])
	cursorOff := lipgloss.Width(before)

	var sb strings.Builder
	if before != "" {
		sb.WriteString(theme.Title.Render(before))
	}
	if focused && !useHardwareCursor {
		sb.WriteString(bar)
	}
	if after != "" {
		sb.WriteString(theme.Title.Render(after))
	}
	return sb.String(), cursorOff
}
