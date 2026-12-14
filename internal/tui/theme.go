package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Theme holds refined adaptive Lipgloss styles for Dark and Light terminals.
type Theme struct {
	Accent       lipgloss.AdaptiveColor
	AccentSoft   lipgloss.AdaptiveColor
	Success      lipgloss.AdaptiveColor
	SuccessSoft  lipgloss.AdaptiveColor
	Warning      lipgloss.AdaptiveColor
	Danger       lipgloss.AdaptiveColor
	DangerSoft   lipgloss.AdaptiveColor
	Muted        lipgloss.AdaptiveColor
	Secondary    lipgloss.AdaptiveColor
	Border       lipgloss.AdaptiveColor
	BorderActive lipgloss.AdaptiveColor
	Surface      lipgloss.AdaptiveColor
	SelectBg     lipgloss.AdaptiveColor
	Text         lipgloss.AdaptiveColor

	BrandText      lipgloss.Style
	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	HeaderPill     lipgloss.Style
	HeaderPillOn   lipgloss.Style
	UsageWarn      lipgloss.Style
	UsageDanger    lipgloss.Style
	SearchBox      lipgloss.Style
	SearchBoxOn    lipgloss.Style
	Panel          lipgloss.Style
	PanelFocused   lipgloss.Style
	CardSelected   lipgloss.Style
	GroupTitle     lipgloss.Style
	GroupSelected  lipgloss.Style
	GroupCount     lipgloss.Style
	AccentRail     lipgloss.Style
	Divider        lipgloss.Style
	SubCard        lipgloss.Style
	Title          lipgloss.Style
	TitleSelected  lipgloss.Style
	SecondaryText  lipgloss.Style
	MutedText      lipgloss.Style
	TagChip        lipgloss.Style
	SectionHeader  lipgloss.Style
	KeyCap         lipgloss.Style
	KeyDesc        lipgloss.Style
	FooterSep      lipgloss.Style
	ToastOK        lipgloss.Style
	ToastErr       lipgloss.Style
	ModalBox       lipgloss.Style
	CursorBar      lipgloss.Style
	CursorBarDim   lipgloss.Style
	MatchHighlight lipgloss.Style
}

// DefaultTheme constructs a restrained, modern Linear / Tokyo Night adaptive palette.
func DefaultTheme() Theme {
	accent := lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#7AA2F7"}
	accentSoft := lipgloss.AdaptiveColor{Light: "#E0E7FF", Dark: "#1F2942"}
	success := lipgloss.AdaptiveColor{Light: "#059669", Dark: "#4ADE80"}
	successSoft := lipgloss.AdaptiveColor{Light: "#DCFCE7", Dark: "#142923"}
	warning := lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	danger := lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
	dangerSoft := lipgloss.AdaptiveColor{Light: "#FEE2E2", Dark: "#2D1B22"}
	muted := lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#64748B"}
	secondary := lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"}
	border := lipgloss.AdaptiveColor{Light: "#E2E8F0", Dark: "#283044"}
	borderActive := lipgloss.AdaptiveColor{Light: "#3B82F6", Dark: "#5B7FC7"}
	surface := lipgloss.AdaptiveColor{Light: "#F8FAFC", Dark: "#151923"}
	selectBg := lipgloss.AdaptiveColor{Light: "#EFF6FF", Dark: "#1B2234"}
	text := lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#E2E8F0"}

	return Theme{
		Accent:       accent,
		AccentSoft:   accentSoft,
		Success:      success,
		SuccessSoft:  successSoft,
		Warning:      warning,
		Danger:       danger,
		DangerSoft:   dangerSoft,
		Muted:        muted,
		Secondary:    secondary,
		Border:       border,
		BorderActive: borderActive,
		Surface:      surface,
		SelectBg:     selectBg,
		Text:         text,

		BrandText: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent).
			Background(accentSoft).
			Padding(0, 1),

		TabInactive: lipgloss.NewStyle().
			Foreground(secondary).
			Padding(0, 1),

		HeaderPill: lipgloss.NewStyle().
			Foreground(secondary).
			Background(surface).
			Padding(0, 1),

		HeaderPillOn: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent).
			Background(accentSoft).
			Padding(0, 1),

		UsageWarn: lipgloss.NewStyle().
			Foreground(warning).
			Background(surface).
			Padding(0, 1),

		UsageDanger: lipgloss.NewStyle().
			Foreground(danger).
			Background(dangerSoft).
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

		GroupTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(text),

		GroupSelected: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		GroupCount: lipgloss.NewStyle().
			Foreground(secondary).
			Background(surface).
			Padding(0, 1),

		AccentRail: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		Divider: lipgloss.NewStyle().
			Foreground(border),

		SubCard: lipgloss.NewStyle().
			Background(surface).
			Padding(0, 1),

		Title: lipgloss.NewStyle().
			Foreground(text),

		TitleSelected: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),

		SecondaryText: lipgloss.NewStyle().
			Foreground(secondary),

		MutedText: lipgloss.NewStyle().
			Foreground(muted),

		TagChip: lipgloss.NewStyle().
			Foreground(secondary).
			Background(surface).
			Padding(0, 1),

		SectionHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(secondary),

		KeyCap: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		KeyDesc: lipgloss.NewStyle().
			Foreground(muted),

		FooterSep: lipgloss.NewStyle().
			Foreground(border),

		ToastOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(success).
			Background(successSoft).
			Padding(0, 1),

		ToastErr: lipgloss.NewStyle().
			Bold(true).
			Foreground(danger).
			Background(dangerSoft).
			Padding(0, 1),

		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderActive).
			Padding(1, 2),

		CursorBar: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),

		CursorBarDim: lipgloss.NewStyle().
			Foreground(muted),

		MatchHighlight: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent).
			Background(accentSoft),
	}
}

// SectionBadge renders a quiet tinted section pill with a colored dot.
func (t Theme) SectionBadge(name, hexColor string) string {
	dotColor := lipgloss.Color(hexColor)
	if strings.TrimSpace(hexColor) == "" {
		dotColor = lipgloss.Color("#64748B")
	}
	dot := lipgloss.NewStyle().Foreground(dotColor).Background(t.Surface).Render("●")
	label := lipgloss.NewStyle().Foreground(t.Secondary).Background(t.Surface).Render(" " + name)
	pad := lipgloss.NewStyle().Background(t.Surface).Render(" ")
	return pad + dot + label + pad
}

// SectionDot renders a compact colored dot + section name without background fill.
func (t Theme) SectionDot(name, hexColor string) string {
	return t.SectionDotBg(name, hexColor, t.Surface, false)
}

// SectionDotBg renders a compact colored dot + section name, optionally inheriting row background.
func (t Theme) SectionDotBg(name, hexColor string, bg lipgloss.AdaptiveColor, useBg bool) string {
	dotColor := lipgloss.Color(hexColor)
	if strings.TrimSpace(hexColor) == "" {
		dotColor = lipgloss.Color("#64748B")
	}
	dotStyle := lipgloss.NewStyle().Foreground(dotColor)
	nameStyle := t.SecondaryText
	space := " "
	if useBg {
		dotStyle = dotStyle.Background(bg)
		nameStyle = nameStyle.Background(bg)
		space = lipgloss.NewStyle().Background(bg).Render(" ")
	}
	return dotStyle.Render("●") + space + nameStyle.Render(name)
}

// withBg applies bg when useBg is true.
func withBg(s lipgloss.Style, bg lipgloss.AdaptiveColor, useBg bool) lipgloss.Style {
	if useBg {
		return s.Background(bg)
	}
	return s
}

// bgStr renders plain text with bg when useBg is true.
func bgStr(text string, bg lipgloss.AdaptiveColor, useBg bool) string {
	if useBg {
		return lipgloss.NewStyle().Background(bg).Render(text)
	}
	return text
}

// StatusBadge renders a quiet status indicator pill.
func (t Theme) StatusBadge(running bool) string {
	if running {
		return lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success).
			Background(t.SuccessSoft).
			Padding(0, 1).
			Render("● RUNNING")
	}
	return lipgloss.NewStyle().
		Foreground(t.Muted).
		Background(t.Surface).
		Padding(0, 1).
		Render("○ IDLE")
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
