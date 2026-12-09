package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Theme holds adaptive Lipgloss styles for Dark and Light terminals.
type Theme struct {
	Accent       lipgloss.AdaptiveColor
	AccentSoft   lipgloss.AdaptiveColor
	Success      lipgloss.AdaptiveColor
	Warning      lipgloss.AdaptiveColor
	Danger       lipgloss.AdaptiveColor
	Muted        lipgloss.AdaptiveColor
	Subtle       lipgloss.AdaptiveColor
	Border       lipgloss.AdaptiveColor
	BorderActive lipgloss.AdaptiveColor
	SelectBg     lipgloss.AdaptiveColor
	Text         lipgloss.AdaptiveColor

	BrandBadge    lipgloss.Style
	TabActive     lipgloss.Style
	TabInactive   lipgloss.Style
	StatusPill    lipgloss.Style
	SearchBox     lipgloss.Style
	SearchBoxOn   lipgloss.Style
	Panel         lipgloss.Style
	PanelFocused  lipgloss.Style
	CardSelected  lipgloss.Style
	Title         lipgloss.Style
	TitleSelected lipgloss.Style
	MutedText     lipgloss.Style
	TagChip       lipgloss.Style
	SectionHeader lipgloss.Style
	KeyHint       lipgloss.Style
	KeyDesc       lipgloss.Style
	ToastOK       lipgloss.Style
	ToastErr      lipgloss.Style
	ModalBox      lipgloss.Style
}

// DefaultTheme constructs a refined adaptive TrueColor palette.
func DefaultTheme() Theme {
	accent := lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#60A5FA"}
	accentSoft := lipgloss.AdaptiveColor{Light: "#DBEAFE", Dark: "#1E3A5F"}
	success := lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"}
	warning := lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	danger := lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	muted := lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"}
	subtle := lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#6B7280"}
	border := lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#374151"}
	borderActive := accent
	selectBg := lipgloss.AdaptiveColor{Light: "#EFF6FF", Dark: "#1E293B"}
	text := lipgloss.AdaptiveColor{Light: "#111827", Dark: "#F3F4F6"}

	return Theme{
		Accent:       accent,
		AccentSoft:   accentSoft,
		Success:      success,
		Warning:      warning,
		Danger:       danger,
		Muted:        muted,
		Subtle:       subtle,
		Border:       border,
		BorderActive: borderActive,
		SelectBg:     selectBg,
		Text:         text,

		BrandBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(accent).
			Padding(0, 1),

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#1D4ED8", Dark: "#93C5FD"}).
			Background(accentSoft).
			Padding(0, 1),

		TabInactive: lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1),

		StatusPill: lipgloss.NewStyle().
			Foreground(muted).
			Border(lipgloss.NormalBorder(), false, false, false, false).
			Padding(0, 1),

		SearchBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1),

		SearchBoxOn: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderActive).
			Padding(0, 1),

		Panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1),

		PanelFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderActive).
			Padding(0, 1),

		CardSelected: lipgloss.NewStyle().
			Background(selectBg),

		Title: lipgloss.NewStyle().
			Foreground(text).
			Bold(false),

		TitleSelected: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),

		MutedText: lipgloss.NewStyle().
			Foreground(muted),

		TagChip: lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#4B5563", Dark: "#CBD5E1"}).
			Background(lipgloss.AdaptiveColor{Light: "#F3F4F6", Dark: "#334155"}).
			Padding(0, 1),

		SectionHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		KeyHint: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		KeyDesc: lipgloss.NewStyle().
			Foreground(muted),

		ToastOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(success).
			Padding(0, 1),

		ToastErr: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(danger).
			Padding(0, 1),

		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(1, 2),
	}
}

// SectionBadge renders a colored section pill.
func (t Theme) SectionBadge(name, hexColor string) string {
	c := lipgloss.Color(hexColor)
	if strings.TrimSpace(hexColor) == "" {
		c = lipgloss.Color("#6B7280")
	}
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(c).
		Bold(true).
		Padding(0, 1).
		Render(name)
}

// truncateWidth truncates s to fit maxWidth terminal cells, preserving ANSI escapes and appending "…" if truncated.
func truncateWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	return ansi.Truncate(s, maxWidth, "…")
}

// padRightWidth pads s with spaces so its display width equals width.
func padRightWidth(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}
