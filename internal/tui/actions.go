package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

func keyAction(msg tea.KeyMsg) (string, bool) {
	bindings := []struct {
		binding *key.Binding
		action  string
	}{
		{&keys.Palette, "palette"},
		{&keys.Quit, "quit"},
		{&keys.Send, "send"},
		{&keys.Save, "save"},
		{&keys.NewRequest, "new"},
		{&keys.ToggleSidebar, "sidebar"},
		{&keys.Settings, "settings"},
		{&keys.EnvPicker, "env"},
		{&keys.History, "history"},
		{&keys.Plugins, "plugins"},
		{&keys.Import, "import"},
		{&keys.Export, "export"},
		{&keys.CurlExport, "curl_export"},
		{&keys.ExternalEditor, "external_editor"},
	}
	for _, b := range bindings {
		if key.Matches(msg, *b.binding) {
			return b.action, true
		}
	}
	return "", false
}

func (m Model) runAction(action string) (tea.Model, tea.Cmd) {
	if id, ok := strings.CutPrefix(action, "codegen:"); ok {
		return m.doCodegenExport(id)
	}
	switch action {
	case "palette":
		return m.openPalette()
	case "send":
		return m.doSend()
	case "save":
		return m.doSave()
	case "new":
		m.editor = newEditor(m.editor.width, m.editor.height).SetEnvVars(m.envVars).Focus()
		m.focus = rfEditor
		m.status = ""
		return m, nil
	case "sidebar":
		m.sidebarVisible = !m.sidebarVisible
		if !m.sidebarVisible && m.focus == rfSidebar {
			m = m.focusPanel(rfEditor)
		}
		m.relayout()
		return m, nil
	case "settings":
		return m.openSettings()
	case "env":
		return m.openEnvManager()
	case "history":
		return m, loadHistoryBrowserCmd(m.store)
	case "plugins":
		return m.openPluginManager()
	case "import":
		return m.openImport()
	case "export":
		return m.exportCollection(postmanExport)
	case "export_http":
		return m.exportCollection(httpFileExport)
	case "export_plain":
		return m.exportCollection(plainExport)
	case "curl_export":
		return m.doCurlExport()
	case "external_editor":
		return m.doExternalEditor()
	case "quit":
		return m, saveStateAndQuitCmd(m.store, m.activeEnvID, m.sidebar.activeCollID)
	}
	return m, nil
}
