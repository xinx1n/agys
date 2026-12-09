package agy

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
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
		return fmt.Errorf("未找到 agy 命令: %w", err)
	}
	if workDir != "" {
		if info, err := os.Stat(workDir); err == nil && info.IsDir() {
			if err := os.Chdir(workDir); err != nil {
				return fmt.Errorf("切换目录失败 (%s): %w", workDir, err)
			}
		}
	}
	args := ResumeArgs(id, addDir)
	return syscall.Exec(agyBin, args, os.Environ())
}

// ExecHandoff starts a fresh agy session in newDir pre-seeded with context from an old session.
func ExecHandoff(newDir, title, oldID, oldPath, note string) error {
	agyBin, err := exec.LookPath("agy")
	if err != nil {
		return fmt.Errorf("未找到 agy 命令: %w", err)
	}
	if newDir != "" {
		if err := os.Chdir(newDir); err != nil {
			return fmt.Errorf("切换目录失败 (%s): %w", newDir, err)
		}
	}
	prompt := BuildHandoffPrompt(title, oldID, oldPath, note)
	args := []string{"agy", "-i", prompt}
	return syscall.Exec(agyBin, args, os.Environ())
}

// BuildHandoffPrompt formats the initial context prompt for migrating a session to a new directory.
func BuildHandoffPrompt(title, oldID, oldPath, note string) string {
	var sb strings.Builder
	sb.WriteString("请作为以下历史会话的延续，在当前新目录中继续协助我：\n")
	if title != "" {
		sb.WriteString(fmt.Sprintf("- 原会话标题: %s\n", title))
	}
	sb.WriteString(fmt.Sprintf("- 原会话 ID: %s\n", oldID))
	if oldPath != "" {
		sb.WriteString(fmt.Sprintf("- 原工作目录: %s\n", oldPath))
	}
	if strings.TrimSpace(note) != "" {
		sb.WriteString(fmt.Sprintf("- 备注说明: %s\n", strings.TrimSpace(note)))
	}
	sb.WriteString("请先了解当前目录情况，并等待我确认下一步任务。")
	return sb.String()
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

// OpenDirectory opens target directory in Finder (default on macOS) or a custom command.
func OpenDirectory(dir, customCmd string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("目录为空")
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("目录不存在: %s", dir)
	}
	if strings.TrimSpace(customCmd) != "" {
		parts := strings.Fields(customCmd)
		args := append(parts[1:], dir)
		return exec.Command(parts[0], args...).Start()
	}
	return exec.Command("open", dir).Start()
}
