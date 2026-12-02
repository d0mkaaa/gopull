package tui

import (
	"context"
	"io"
	"net/http/cookiejar"
	"path/filepath"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/d0mkaaa/gopull/internal/plugins"
	"github.com/d0mkaaa/gopull/internal/store"
)

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

type rootFocus int

const (
	rfSidebar rootFocus = iota
	rfEditor
	rfResponse
)

type Model struct {
	sidebar  SidebarModel
	editor   EditorModel
	response ResponseModel
	spin     spinner.Model

	overlay     overlay
	welcomeStep int

	envPicker          list.Model
	envEditing         bool
	envEditor          EnvEditorModel
	pendingEnvDeleteID string
	environments       []*store.Environment
	activeEnvID        string
	activeEnvName      string
	envVars            map[string]string
	envSecrets         map[string]bool

	importInput   textinput.Model
	settings      SettingsModel
	diff          DiffModel
	history       HistoryModel
	palette       PaletteModel
	runner        RunnerModel
	pluginManager PluginManagerModel

	focus          rootFocus
	sidebarVisible bool

	timeout      time.Duration
	theme        string
	activeStream io.Closer
	sendCancel   context.CancelFunc
	sendSeq      int

	store           *store.Store
	configDir       string
	plugins         *plugins.Runner
	disabledPlugins map[string]bool
	cookieJar       *cookiejar.Jar
	pluginInfo      string
	status          string
	maxDisplayBytes int

	version         string
	updateAvailable string

	width  int
	height int
}

func New(st *store.Store, version string) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorAccent)

	ep := list.New(nil, list.NewDefaultDelegate(), 40, 10)
	ep.SetShowTitle(false)
	ep.SetShowHelp(false)
	ep.KeyMap.Quit.SetEnabled(false)

	ii := textinput.New()
	ii.Placeholder = "path/to/file.json  or  https://api.example.com/openapi.json"
	ii.CharLimit = 1024

	m := Model{
		sidebar:        newSidebar(30, 20),
		editor:         newEditor(60, 20),
		response:       newResponse(60, 20),
		spin:           sp,
		envPicker:      ep,
		envEditor:      newEnvEditor(),
		importInput:    ii,
		focus:          rfEditor,
		sidebarVisible: true,
		timeout:        30 * time.Second,
		theme:          "dark",
		store:          st,
		configDir:      st.Dir(),
		version:        version,
	}
	m.cookieJar, _ = cookiejar.New(nil)
	m.editor = m.editor.Focus()
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		loadDataCmd(m.store),
		loadPluginsCmd(m.store, filepath.Join(m.configDir, "plugins")),
		loadUserThemesCmd(m.configDir),
		checkUpdateCmd(m.version),
		m.spin.Tick,
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.relayout()
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.MouseMsg:
		m = m.focusClickedPane(msg)
	case spinner.TickMsg:
		if m.response.loading {
			var spinCmd tea.Cmd
			m.spin, spinCmd = m.spin.Update(msg)
			next, cmd := m.updateFocused(msg)
			return next, tea.Batch(spinCmd, cmd)
		}

	case dataLoadedMsg:
		return m.onDataLoaded(msg)
	case userThemesLoadedMsg:
		return m.onUserThemesLoaded(msg)
	case themeAppliedMsg:
		return m.onThemeApplied(msg)
	case customThemeSavedMsg:
		return m.onCustomThemeSaved(msg)
	case updateCheckMsg:
		m.updateAvailable = msg.latest
		return m, nil

	case focusEditorMsg:
		return m.focusPanel(rfEditor), nil
	case focusResponseMsg:
		if m.overlay == overlayDiff {
			m.overlay = overlayNone
		}
		return m.focusPanel(rfResponse), nil
	case focusSidebarMsg:
		if m.sidebarVisible {
			return m.focusPanel(rfSidebar), nil
		}
		return m.focusPanel(rfEditor), nil
	case loadRequestMsg:
		m.editor = m.editor.Load(msg.req, msg.collID)
		return m.focusPanel(rfEditor), nil

	case responseMsg:
		return m.onResponse(msg)
	case streamReadyMsg:
		return m.onStreamReady(msg)
	case streamLineMsg:
		if msg.seq != m.sendSeq {
			return m, nil
		}
		m.response = m.response.AppendStreamLine(msg.line)
		return m, msg.next
	case streamDoneMsg:
		return m.onStreamDone(msg)
	case runCollectionMsg:
		return m.onRunCollection(msg)
	case runnerResultMsg:
		return m.onRunnerResult(msg)

	case collectionsUpdatedMsg:
		m.sidebar = m.sidebar.Refresh(msg.cols)
		return m.withStatus(msg.status)
	case deleteRequestMsg:
		return m, deleteRequestCmd(m.store, msg.collID, msg.reqID)
	case deleteCollectionMsg:
		return m, deleteCollectionCmd(m.store, msg.collID)
	case renameCollectionMsg:
		return m, renameCollectionCmd(m.store, msg.collID, msg.name)
	case renameRequestMsg:
		return m, renameRequestCmd(m.store, msg.collID, msg.reqID, msg.name)
	case duplicateRequestMsg:
		return m, duplicateRequestCmd(m.store, msg.collID, msg.reqID)
	case moveRequestMsg:
		return m, moveRequestCmd(m.store, msg.collID, msg.reqID, msg.delta)
	case importDoneMsg:
		return m.onImportDone(msg)
	case exportDoneMsg:
		if msg.err != nil {
			return m.withStatus("export failed: " + msg.err.Error())
		}
		return m.withStatus("exported -> " + msg.path)
	case saveResponseMsg:
		return m, saveBodyCmd(msg.body, msg.contentType)
	case fileWrittenMsg:
		if msg.err != nil {
			return m.withStatus("write failed: " + msg.err.Error())
		}
		return m.withStatus("saved -> " + msg.path)
	case externalEditorReadyMsg:
		return m, openExternalEditorCmd(msg.path)
	case externalEditorDoneMsg:
		if msg.err == nil {
			m.editor = m.editor.SetBody(msg.body)
		}
		return m, nil

	case paletteExecMsg:
		m.overlay = overlayNone
		if msg.action == "load" {
			if msg.req != nil {
				m.editor = m.editor.Load(msg.req, msg.collID)
				m = m.focusPanel(rfEditor)
			}
			return m, nil
		}
		return m.runAction(msg.action)
	case openDiffMsg:
		return m, loadHistoryForDiffCmd(m.store, msg.currentBody)
	case historyLoadedMsg:
		return m.openDiff(msg.currentBody, msg.entries), nil
	case historyBrowserLoadedMsg:
		return m.onHistoryBrowserLoaded(msg)
	case historyActionMsg:
		return m.handleHistoryAction(msg)
	case environmentsUpdatedMsg:
		return m.onEnvironmentsUpdated(msg)
	case pluginsLoadedMsg:
		return m.onPluginsLoaded(msg)
	case pluginsUpdatedMsg:
		return m.onPluginsUpdated(msg)

	case codeCopiedMsg:
		return m.withStatus(msg.name + " copied to clipboard")
	case errMsg:
		return m.withStatus(msg.err.Error())
	case clearStatusMsg:
		m.status = ""
		return m, nil
	}

	return m.updateFocused(msg)
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.overlay != overlayNone {
		return m.updateOverlay(msg)
	}
	if msg.Type == tea.KeyEsc && !m.focusedPaneTakesText() {
		switch {
		case m.response.loading && m.sendCancel != nil:
			m.sendCancel()
			m.sendCancel = nil
			return m, nil
		case m.activeStream != nil:
			return m.stopStream(), nil
		}
	}
	if msg.String() == "?" && !m.focusedPaneTakesText() {
		m.overlay = overlayCheatsheet
		return m, nil
	}
	if action, ok := keyAction(msg); ok {
		return m.runAction(action)
	}
	return m.updateFocused(msg)
}

func (m Model) updateFocused(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.overlay == overlayImport {
		m.importInput, cmd = m.importInput.Update(msg)
		return m, cmd
	}
	switch m.focus {
	case rfSidebar:
		m.sidebar, cmd = m.sidebar.Update(msg)
	case rfEditor:
		m.editor, cmd = m.editor.Update(msg)
	case rfResponse:
		m.response, cmd = m.response.Update(msg)
	}
	return m, cmd
}

func (m Model) focusedPaneTakesText() bool {
	switch m.focus {
	case rfSidebar:
		return m.sidebar.TakesText()
	case rfEditor:
		return m.editor.TakesText()
	case rfResponse:
		return m.response.TakesText()
	}
	return false
}

func (m Model) focusClickedPane(msg tea.MouseMsg) Model {
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return m
	}
	sideEnd := 0
	if m.sidebarVisible {
		sideEnd = m.sidebarPaneWidth() + paneGap
	}
	editorEnd := sideEnd + m.editorPaneWidth() + paneGap
	target := rfResponse
	switch {
	case m.sidebarVisible && msg.X < sideEnd:
		target = rfSidebar
	case msg.X < editorEnd:
		target = rfEditor
	}
	if target == m.focus {
		return m
	}
	return m.focusPanel(target)
}

func (m Model) focusPanel(p rootFocus) Model {
	m.sidebar = m.sidebar.Blur()
	m.editor = m.editor.Blur()
	m.response = m.response.Blur()
	m.focus = p
	switch p {
	case rfSidebar:
		m.sidebar = m.sidebar.Focus()
	case rfEditor:
		m.editor = m.editor.Focus()
	case rfResponse:
		m.response = m.response.Focus()
	}
	return m
}

func (m Model) withStatus(status string) (tea.Model, tea.Cmd) {
	if status == "" {
		return m, nil
	}
	m.status = status
	return m, clearStatusCmd()
}

func (m Model) mergeEnvVars(updates map[string]string) Model {
	if len(updates) == 0 {
		return m
	}
	if m.envVars == nil {
		m.envVars = make(map[string]string, len(updates))
	}
	for k, v := range updates {
		m.envVars[k] = v
	}
	return m
}
