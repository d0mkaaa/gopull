package tui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func copyToClipboard(s string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("clip")
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = strings.NewReader(s)
	return cmd.Run()
}

func copyCmd(content, name string) tea.Cmd {
	return func() tea.Msg {
		if err := copyToClipboard(content); err != nil {
			return errMsg{fmt.Errorf("copy %s: %w", name, err)}
		}
		return codeCopiedMsg{name: name}
	}
}
