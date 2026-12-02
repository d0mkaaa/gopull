package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/codegen"
)

func (m Model) doCurlExport() (tea.Model, tea.Cmd) {
	return m.doCodegenExport("curl")
}

func (m Model) doCodegenExport(targetID string) (tea.Model, tea.Cmd) {
	req := m.editor.BuildRequest()
	var gen codegen.Target
	for _, t := range codegen.Targets() {
		if t.ID == targetID {
			gen = t
			break
		}
	}
	if gen.Gen == nil {
		m.status = "unknown code format: " + targetID
		return m, clearStatusCmd()
	}
	return m, copyCmd(gen.Gen(req), gen.Name)
}

func (m Model) doExternalEditor() (tea.Model, tea.Cmd) {
	body := m.editor.BodyValue()
	return m, func() tea.Msg {
		tmp, err := os.CreateTemp("", "gopull-body-*.txt")
		if err != nil {
			return errMsg{fmt.Errorf("create temp file: %w", err)}
		}
		_, werr := tmp.WriteString(body)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr); err != nil {
			os.Remove(tmp.Name())
			return errMsg{fmt.Errorf("write temp file: %w", err)}
		}
		return externalEditorReadyMsg{path: tmp.Name()}
	}
}

func openExternalEditorCmd(path string) tea.Cmd {
	return tea.ExecProcess(externalEditorCmd(resolveEditor(), path), func(err error) tea.Msg {
		defer os.Remove(path)
		if err != nil {
			return externalEditorDoneMsg{err: err}
		}
		data, err := os.ReadFile(path)
		return externalEditorDoneMsg{body: string(data), err: err}
	})
}

func sanitizeFilename(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s)
}

func resolveEditor() string {
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	if e := os.Getenv("VISUAL"); e != "" {
		return e
	}
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "nano"
}

func externalEditorCmd(editor, file string) *exec.Cmd {
	// Editors like "code --wait" come as a single string with arguments.
	parts := strings.Fields(editor)
	if len(parts) == 1 {
		return exec.Command(editor, file)
	}
	args := append(parts[1:], file)
	return exec.Command(parts[0], args...)
}
