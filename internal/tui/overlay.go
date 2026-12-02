package tui

import (
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/d0mkaaa/gopull/internal/plugins"
	"github.com/d0mkaaa/gopull/internal/store"
)

type overlay int

const (
	overlayNone overlay = iota
	overlayWelcome
	overlayPalette
	overlayHistory
	overlayPlugins
	overlayDiff
	overlayRunner
	overlaySettings
	overlayEnv
	overlayCheatsheet
	overlayImport
)

func (m Model) updateOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.overlay {
	case overlayWelcome:
		if m.welcomeStep < welcomeSteps-1 {
			m.welcomeStep++
			return m, nil
		}
		m.overlay = overlayNone
		m.welcomeStep = 0
		return m, markWelcomeSeenCmd(m.store)
	case overlayPalette:
		return m.updatePalette(msg)
	case overlayHistory:
		return m.updateHistory(msg)
	case overlayPlugins:
		return m.updatePlugins(msg)
	case overlayDiff:
		var cmd tea.Cmd
		m.diff, cmd = m.diff.Update(msg)
		return m, cmd
	case overlayRunner:
		if msg.Type == tea.KeyEsc && m.runner.done {
			m.overlay = overlayNone
		}
		return m, nil
	case overlaySettings:
		return m.updateSettings(msg)
	case overlayEnv:
		return m.updateEnvPicker(msg)
	case overlayCheatsheet:
		m.overlay = overlayNone
		return m, nil
	case overlayImport:
		return m.updateImportOverlay(msg)
	}
	return m, nil
}

func (m Model) viewOverlay() (string, bool) {
	var width int
	var content string
	switch m.overlay {
	case overlayDiff:
		width = m.overlayWidth(m.width - 6)
		content = m.diff.View()
	case overlayPalette:
		width = m.overlayWidth(64)
		content = m.palette.View()
	case overlayHistory:
		width = m.overlayWidth(116)
		content = m.history.SetSize(m.paneContentWidth(width), m.contentHeight()).View()
	case overlayPlugins:
		width = m.overlayWidth(96)
		content = m.pluginManager.SetSize(m.paneContentWidth(width), m.contentHeight()).View()
	case overlayRunner:
		width = m.overlayWidth(m.responsePaneWidth())
		content = m.runner.View()
	case overlayCheatsheet:
		width = m.overlayWidth(156)
		content = viewCheatsheet(m.paneContentWidth(width), m.contentHeight())
	case overlaySettings:
		width = m.overlayWidth(m.settings.overlayWidth())
		content = m.settings.View()
	case overlayImport:
		width = m.overlayWidth(76)
		content = lipgloss.JoinVertical(lipgloss.Left,
			sidebarTitle.Render("import collection"),
			"",
			hint.Render("file path or URL  (.json  .http  OpenAPI):"),
			m.importInput.View(),
			"",
			hint.Render("  enter import   esc cancel"),
		)
	case overlayEnv:
		width = m.overlayWidth(76)
		if m.envEditing {
			width = m.overlayWidth(86)
		}
		content = m.viewEnvManager()
	default:
		return "", false
	}
	return paneActive.Width(m.paneStyleWidth(width)).Render(content), true
}

func (m Model) openPalette() (tea.Model, tea.Cmd) {
	m.palette = newPalette(m.sidebar.Collections())
	m.overlay = overlayPalette
	return m, textinput.Blink
}

func (m Model) openSettings() (tea.Model, tea.Cmd) {
	m.settings = newSettings(m.theme, int(m.timeout.Seconds()), m.maxDisplayBytes, m.configDir, m.store.WorkspaceDir())
	m.overlay = overlaySettings
	return m, nil
}

func (m Model) openEnvManager() (tea.Model, tea.Cmd) {
	m.pendingEnvDeleteID = ""
	m.overlay = overlayEnv
	return m, nil
}

func (m Model) openPluginManager() (tea.Model, tea.Cmd) {
	var infos []plugins.Info
	if m.plugins != nil {
		infos = m.plugins.Infos()
	}
	m.pluginManager = newPluginManager(infos).SetSize(m.overlayContentWidth(96), m.contentHeight())
	m.overlay = overlayPlugins
	return m, nil
}

func (m Model) openImport() (tea.Model, tea.Cmd) {
	m.overlay = overlayImport
	m.importInput.Focus()
	m.status = ""
	return m, textinput.Blink
}

func (m Model) openDiff(currentBody string, entries []store.HistoryEntry) Model {
	if m.overlay != overlayNone && m.overlay != overlayHistory {
		return m
	}
	m.diff = newDiff(currentBody, entries).SetSize(m.paneContentWidth(m.responsePaneWidth()), m.contentHeight())
	m.overlay = overlayDiff
	return m
}

func (m Model) onHistoryBrowserLoaded(msg historyBrowserLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.withStatus("history failed: " + msg.err.Error())
	}
	if m.overlay != overlayNone {
		return m, nil
	}
	m.history = newHistory(msg.entries).SetSize(m.overlayContentWidth(112), m.contentHeight())
	m.overlay = overlayHistory
	return m, textinput.Blink
}
