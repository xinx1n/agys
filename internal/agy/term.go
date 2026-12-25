package agy

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// IsTerminalFile reports whether f is a character device (interactive TTY).
func IsTerminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// SanitizeTermTitle strips control characters that could break OSC escape sequences.
func SanitizeTermTitle(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\x1b', '\x07', '\r', '\n':
			continue
		default:
			sb.WriteRune(r)
		}
	}
	return strings.TrimSpace(sb.String())
}

// FormatOSC0 builds an OSC 0 sequence to set the terminal tab/window title.
func FormatOSC0(title string) string {
	return fmt.Sprintf("\x1b]0;%s\x07", SanitizeTermTitle(title))
}

// FormatOSC7 builds an OSC 7 sequence reporting the active working directory to the terminal.
func FormatOSC7(host, absDir string) string {
	u := url.URL{
		Scheme: "file",
		Host:   host,
		Path:   filepath.ToSlash(filepath.Clean(absDir)),
	}
	return fmt.Sprintf("\x1b]7;%s\x07", u.String())
}

// PushTerminalTitle saves the current terminal title onto the xterm title stack.
func PushTerminalTitle(w io.Writer) {
	if w != nil {
		_, _ = io.WriteString(w, "\x1b[22;0t")
	}
}

// PopTerminalTitle restores the previously saved terminal title from the xterm title stack.
func PopTerminalTitle(w io.Writer) {
	if w != nil {
		_, _ = io.WriteString(w, "\x1b[23;0t")
	}
}

// RestoreTerminalTitle sets a non-empty fallback title first (for terminals without title-stack support
// like WezTerm/Otty), then pops the xterm title stack (for terminals that support CSI 22/23;0t).
func RestoreTerminalTitle(w io.Writer, fallback string) {
	if strings.TrimSpace(fallback) != "" {
		SetTerminalTitle(w, fallback)
	}
	PopTerminalTitle(w)
}

// sanitizeOSCParam strips control characters, delimiters, and whitespace from OSC 7501 values.
func sanitizeOSCParam(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\x1b', '\x07', '\r', '\n', ';', ':', ' ', '\t':
			continue
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// FormatOSC7501 builds an OSC 7501 program status sequence.
func FormatOSC7501(state, app string) string {
	state = sanitizeOSCParam(state)
	if state == "" {
		return ""
	}
	app = sanitizeOSCParam(app)
	if state == "clear" || app == "" {
		return fmt.Sprintf("\x1b]7501;state=%s\x1b\\", state)
	}
	return fmt.Sprintf("\x1b]7501;state=%s:app=%s\x1b\\", state, app)
}

// SetTerminalStatus emits an OSC 7501 program status sequence.
func SetTerminalStatus(w io.Writer, state, app string) {
	if w == nil {
		return
	}
	if seq := FormatOSC7501(state, app); seq != "" {
		_, _ = io.WriteString(w, seq)
	}
}

// ClearTerminalStatus clears any previously reported OSC 7501 program status.
func ClearTerminalStatus(w io.Writer) {
	SetTerminalStatus(w, "clear", "")
}

// HandoffTerminalForAgy clears agys's OSC 7501 status, balances the title stack,
// updates OSC 7 working directory, and sets a concise handoff title so WezTerm/Otty
// never display a blank tab.
func HandoffTerminalForAgy(w io.Writer, absDir string) {
	ClearTerminalStatus(w)
	PopTerminalTitle(w)
	if strings.TrimSpace(absDir) != "" {
		SetTerminalCWD(w, absDir)
		SetTerminalTitle(w, "agy · "+filepath.Base(filepath.Clean(absDir)))
		return
	}
	SetTerminalTitle(w, "agy")
}

// SetTerminalTitle emits an OSC 0 sequence setting the terminal tab/window title.
func SetTerminalTitle(w io.Writer, title string) {
	if w != nil {
		_, _ = io.WriteString(w, FormatOSC0(title))
	}
}

// SetTerminalCWD emits an OSC 7 sequence informing the terminal of the new working directory.
func SetTerminalCWD(w io.Writer, absDir string) {
	if w == nil || strings.TrimSpace(absDir) == "" {
		return
	}
	host, _ := os.Hostname()
	_, _ = io.WriteString(w, FormatOSC7(host, absDir))
}
