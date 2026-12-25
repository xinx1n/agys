package agy

import (
	"bytes"
	"strings"
	"testing"
)

func TestSanitizeTermTitleAndOSC0(t *testing.T) {
	got := FormatOSC0("◆ agys\x1b[31m · work\x07\r\n")
	want := "\x1b]0;◆ agys[31m · work\x07"
	if got != want {
		t.Fatalf("FormatOSC0 = %q, want %q", got, want)
	}
}

func TestFormatOSC7(t *testing.T) {
	tests := []struct {
		name string
		host string
		dir  string
		want string
	}{
		{
			name: "ascii path",
			host: "macbook.local",
			dir:  "/Users/demo/repos/agys",
			want: "\x1b]7;file://macbook.local/Users/demo/repos/agys\x07",
		},
		{
			name: "spaces and cjk",
			host: "host1",
			dir:  "/Users/demo/工作 项目",
			want: "\x1b]7;file://host1/Users/demo/%E5%B7%A5%E4%BD%9C%20%E9%A1%B9%E7%9B%AE\x07",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatOSC7(tc.host, tc.dir)
			if got != tc.want {
				t.Fatalf("FormatOSC7 = %q, want %q", got, tc.want)
			}
			if !strings.HasPrefix(got, "\x1b]7;file://") || !strings.HasSuffix(got, "\x07") {
				t.Fatalf("unexpected OSC7 envelope: %q", got)
			}
		})
	}
}

func TestFormatOSC7501(t *testing.T) {
	tests := []struct {
		name  string
		state string
		app   string
		want  string
	}{
		{name: "idle with app", state: "idle", app: "agys", want: "\x1b]7501;state=idle:app=agys\x1b\\"},
		{name: "working with app", state: "working", app: "agys", want: "\x1b]7501;state=working:app=agys\x1b\\"},
		{name: "clear omits app", state: "clear", app: "agys", want: "\x1b]7501;state=clear\x1b\\"},
		{name: "clear empty app", state: "clear", app: "", want: "\x1b]7501;state=clear\x1b\\"},
		{name: "empty state", state: "", app: "agys", want: ""},
		{name: "sanitizes delimiters and controls", state: "id:le;\r\n", app: "ag\x1bys \x07:1", want: "\x1b]7501;state=idle:app=agys1\x1b\\"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatOSC7501(tc.state, tc.app); got != tc.want {
				t.Fatalf("FormatOSC7501(%q, %q) = %q, want %q", tc.state, tc.app, got, tc.want)
			}
		})
	}
}

func TestRestoreTerminalTitleAndHandoff(t *testing.T) {
	var restoreBuf bytes.Buffer
	RestoreTerminalTitle(&restoreBuf, "~/repos/agys")
	wantRestore := "\x1b]0;~/repos/agys\x07\x1b[23;0t"
	if restoreBuf.String() != wantRestore {
		t.Fatalf("RestoreTerminalTitle = %q, want %q", restoreBuf.String(), wantRestore)
	}

	var handoffBuf bytes.Buffer
	HandoffTerminalForAgy(&handoffBuf, "/Users/demo/dotfiles")
	got := handoffBuf.String()
	for _, want := range []string{"\x1b]7501;state=clear\x1b\\", "\x1b[23;0t", "\x1b]7;file://", "/Users/demo/dotfiles\x07", "\x1b]0;agy · dotfiles\x07"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected HandoffTerminalForAgy output %q to contain %q", got, want)
		}
	}
}
