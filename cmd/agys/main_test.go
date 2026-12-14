package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteLaunchFilePreservesThreeLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launch")

	if err := writeLaunchFile(path, "/Users/demo/工作 项目", "abc-123", ""); err != nil {
		t.Fatalf("writeLaunchFile: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read launch file: %v", err)
	}
	want := "/Users/demo/工作 项目\nabc-123\n\n"
	if string(raw) != want {
		t.Fatalf("launch file = %q, want %q", string(raw), want)
	}

	if err := writeLaunchFile(path, "", "def-456\n", "/tmp/extra\r\n"); err != nil {
		t.Fatalf("writeLaunchFile empty workDir: %v", err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("read launch file: %v", err)
	}
	want = "\ndef-456\n/tmp/extra\n"
	if string(raw) != want {
		t.Fatalf("launch file = %q, want %q", string(raw), want)
	}
}

func TestShellInitUsesLaunchFile(t *testing.T) {
	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	root := newRootCmd()
	root.SetArgs([]string{"config", "shell-init"})
	execErr := root.Execute()
	_ = w.Close()
	os.Stdout = origStdout

	if execErr != nil {
		t.Fatalf("config shell-init failed: %v", execErr)
	}
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	out := buf.String()
	for _, want := range []string{"--launch-file", `cd "$work_dir"`, `agy --resume "$session_id"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected shell-init to contain %q, got:\n%s", want, out)
		}
	}
}
