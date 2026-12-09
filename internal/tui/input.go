package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// renderBarInput renders a textinput.Model with a thin vertical bar cursor ("│")
// instead of bubbles' default reverse-video block cursor.
func renderBarInput(ti textinput.Model, focused bool, theme Theme) string {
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
	if focused {
		if ti.Cursor.Blink {
			bar = theme.CursorBarDim.Render("│")
		} else {
			bar = theme.CursorBar.Render("│")
		}
	}

	// Empty input: show placeholder (with leading bar cursor if focused).
	if len(runes) == 0 {
		ph := ti.Placeholder
		if ti.Width > 0 {
			ph = truncateWidth(ph, max(1, ti.Width-2))
		}
		if focused {
			return bar + theme.MutedText.Render(ph)
		}
		return theme.MutedText.Render(ph)
	}

	// Compute visible rune window centered around pos so horizontal scrolling stays CJK-safe.
	maxW := ti.Width
	if maxW <= 0 {
		maxW = 60
	}
	availW := max(4, maxW-1) // reserve 1 cell for the vertical bar

	start := 0
	end := len(runes)

	// Walk backward from pos until we fill ~75% of availW, then forward to fill the rest.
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
		// If space remains at the right end, expand start leftward.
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

	var sb strings.Builder
	if before != "" {
		sb.WriteString(theme.Title.Render(before))
	}
	if focused {
		sb.WriteString(bar)
	}
	if after != "" {
		sb.WriteString(theme.Title.Render(after))
	}
	return sb.String()
}
