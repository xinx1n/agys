package tui

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// CopyToClipboard copies text using pbcopy on macOS, falling back to OSC 52.
func CopyToClipboard(text string) error {
	if text == "" {
		return fmt.Errorf("空内容，无法复制")
	}
	if _, err := exec.LookPath("pbcopy"); err == nil {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	// OSC 52 fallback (for SSH / tmux / remote terminals)
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	_, err := fmt.Fprintf(os.Stdout, "\x1b]52;c;%s\x07", encoded)
	return err
}
