package agy

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/xinx1n/agys/internal/i18n"
)

// ResumeArgs builds argv for launching agy --resume.
func ResumeArgs(id, addDir string) []string {
	args := []string{"agy", "--resume", id}
	if strings.TrimSpace(addDir) != "" {
		args = append(args, "--add-dir", addDir)
	}
	return args
}

// ExecResume replaces the current process with `agy --resume <id>` inside workDir.
func ExecResume(id, workDir, addDir string) error {
	agyBin, err := exec.LookPath("agy")
	if err != nil {
		return fmt.Errorf(i18n.T("agy command not found: %w", "未找到 agy 命令: %w"), err)
	}
	if workDir != "" {
		if info, err := os.Stat(workDir); err == nil && info.IsDir() {
			if err := os.Chdir(workDir); err != nil {
				return fmt.Errorf(i18n.T("failed to chdir (%s): %w", "切换目录失败 (%s): %w"), workDir, err)
			}
			absDir, err := filepath.Abs(workDir)
			if err != nil {
				absDir = filepath.Clean(workDir)
			}
			_ = os.Setenv("PWD", absDir)
			if IsTerminalFile(os.Stdout) {
				HandoffTerminalForAgy(os.Stdout, absDir)
			}
		} else if IsTerminalFile(os.Stdout) {
			HandoffTerminalForAgy(os.Stdout, "")
		}
	} else if IsTerminalFile(os.Stdout) {
		HandoffTerminalForAgy(os.Stdout, "")
	}
	args := ResumeArgs(id, addDir)
	return syscall.Exec(agyBin, args, os.Environ())
}

// RunCompact runs `agy conversations compact -y <id>` and returns output.
func RunCompact(id string) (string, error) {
	cmd := exec.Command("agy", "conversations", "compact", "-y", id)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// RunClean runs `agy conversations clean -y <id>` and returns output.
func RunClean(id string) (string, error) {
	cmd := exec.Command("agy", "conversations", "clean", "-y", id)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// OpenDesktopApp launches or focuses the Antigravity Desktop application.
func OpenDesktopApp() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf(i18n.T("opening Antigravity App is not supported on %s", "当前系统 (%s) 暂不支持直接打开 Antigravity App"), runtime.GOOS)
	}
	return exec.Command("open", "-a", "Antigravity").Start()
}

// OpenDirectory opens target directory in Finder (default on macOS) or a custom command.
func OpenDirectory(dir, customCmd string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New(i18n.T("directory is empty", "目录为空"))
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf(i18n.T("directory does not exist: %s", "目录不存在: %s"), dir)
	}
	if strings.TrimSpace(customCmd) != "" {
		parts := strings.Fields(customCmd)
		args := append(parts[1:], dir)
		return exec.Command(parts[0], args...).Start()
	}
	return exec.Command("open", dir).Start()
}
