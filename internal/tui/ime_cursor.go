package tui

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

// CursorTracker stores the 1-based terminal coordinates where the hardware cursor
// should be placed after each Bubble Tea render frame so native OS IME candidate
// windows anchor directly at the active text input.
type CursorTracker struct {
	mu     sync.Mutex
	active bool
	row    int
	col    int
}

// NewCursorTracker creates a new CursorTracker.
func NewCursorTracker() *CursorTracker {
	return &CursorTracker{}
}

// Set updates the target hardware cursor state and 1-based coordinates.
func (c *CursorTracker) Set(active bool, row, col int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.active = active
	c.row = row
	c.col = col
	c.mu.Unlock()
}

// Snapshot reads the current hardware cursor state and coordinates.
func (c *CursorTracker) Snapshot() (active bool, row, col int) {
	if c == nil {
		return false, 0, 0
	}
	c.mu.Lock()
	active, row, col = c.active, c.row, c.col
	c.mu.Unlock()
	return active, row, col
}

// CursorSyncWriter wraps an output writer (such as os.Stdout) and appends ANSI
// cursor positioning + DECSCUSR bar cursor sequences right after each Bubble Tea
// frame when a text input is focused.
type CursorSyncWriter struct {
	out       io.Writer
	tracker   *CursorTracker
	mu        sync.Mutex
	lastShown bool
}

// NewCursorSyncWriter creates a CursorSyncWriter wrapping out.
func NewCursorSyncWriter(out io.Writer, tracker *CursorTracker) *CursorSyncWriter {
	return &CursorSyncWriter{
		out:     out,
		tracker: tracker,
	}
}

func (w *CursorSyncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if bytes.Contains(p, []byte("\x1b[?1049l")) {
		w.lastShown = false
		var buf bytes.Buffer
		buf.Grow(len(p) + 8)
		buf.Write(p)
		buf.WriteString("\x1b[0 q")
		if _, err := w.out.Write(buf.Bytes()); err != nil {
			return 0, err
		}
		return len(p), nil
	}

	active, row, col := w.tracker.Snapshot()
	if active && row > 0 && col > 0 {
		var buf bytes.Buffer
		buf.Grow(len(p) + 24)
		buf.Write(p)
		// Position hardware cursor, set blinking thin bar (DECSCUSR 5), and show cursor.
		fmt.Fprintf(&buf, "\x1b[%d;%dH\x1b[5 q\x1b[?25h", row, col)
		if _, err := w.out.Write(buf.Bytes()); err != nil {
			return 0, err
		}
		w.lastShown = true
		return len(p), nil
	}

	if w.lastShown {
		var buf bytes.Buffer
		buf.Grow(len(p) + 12)
		buf.Write(p)
		buf.WriteString("\x1b[?25l\x1b[0 q")
		if _, err := w.out.Write(buf.Bytes()); err != nil {
			return 0, err
		}
		w.lastShown = false
		return len(p), nil
	}

	return w.out.Write(p)
}

// Restore resets terminal cursor shape and visibility on program exit.
func (w *CursorSyncWriter) Restore() {
	if w == nil || w.out == nil {
		return
	}
	_, _ = io.WriteString(w.out, "\x1b[0 q\x1b[?25h")
}

// Read delegates to underlying reader if present (for term.File compatibility).
func (w *CursorSyncWriter) Read(p []byte) (int, error) {
	if r, ok := w.out.(io.Reader); ok {
		return r.Read(p)
	}
	return 0, io.EOF
}

// Close satisfies io.Closer without closing os.Stdout.
func (w *CursorSyncWriter) Close() error {
	return nil
}

// Fd delegates the file descriptor to the underlying TTY so Bubble Tea can
// query terminal dimensions and handle SIGWINCH.
func (w *CursorSyncWriter) Fd() uintptr {
	if f, ok := w.out.(interface{ Fd() uintptr }); ok {
		return f.Fd()
	}
	return ^uintptr(0)
}

// Name delegates the file name for termenv.File compatibility.
func (w *CursorSyncWriter) Name() string {
	if f, ok := w.out.(interface{ Name() string }); ok {
		return f.Name()
	}
	return ""
}
