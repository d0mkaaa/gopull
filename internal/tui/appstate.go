package tui

import (
	"context"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/store"
	"github.com/d0mkaaa/gopull/internal/update"
)

type dataLoadedMsg struct {
	cols            []*store.Collection
	envs            []*store.Environment
	state           *store.AppState
	timeout         time.Duration
	theme           string
	loadErr         string
	keybindings     map[string]string
	maxDisplayBytes int
}

func loadDataCmd(st *store.Store) tea.Cmd {
	return func() tea.Msg {
		var loadErr string
		cols, err := st.LoadCollections()
		if err != nil {
			loadErr = err.Error()
		}
		envs, _ := st.LoadEnvironments()
		state, _ := st.LoadState()
		if state == nil {
			state = &store.AppState{}
		}
		cfg, _ := st.LoadConfig()
		timeout := 30 * time.Second
		theme := "dark"
		if cfg != nil {
			if cfg.TimeoutSecs > 0 {
				timeout = time.Duration(cfg.TimeoutSecs) * time.Second
			}
			if cfg.Theme != "" {
				theme = cfg.Theme
			}
		}
		maxDisplay := 5 * 1024 * 1024
		if cfg != nil && cfg.MaxDisplayBytes > 0 {
			maxDisplay = cfg.MaxDisplayBytes
		}
		kb, _ := st.LoadKeybindings()
		return dataLoadedMsg{
			cols:            cols,
			envs:            envs,
			state:           state,
			timeout:         timeout,
			theme:           theme,
			loadErr:         loadErr,
			keybindings:     kb,
			maxDisplayBytes: maxDisplay,
		}
	}
}

func markWelcomeSeenCmd(st *store.Store) tea.Cmd {
	return func() tea.Msg {
		state, _ := st.LoadState()
		if state == nil {
			state = &store.AppState{}
		}
		state.SeenWelcome = true
		_ = st.SaveState(state)
		return nil
	}
}

// saveStateAndQuitCmd persists session state (active env/collection) without
// clobbering fields like SeenWelcome that are written elsewhere.
func saveStateAndQuitCmd(st *store.Store, activeEnvID, activeCollID string) tea.Cmd {
	return func() tea.Msg {
		state, _ := st.LoadState()
		if state == nil {
			state = &store.AppState{}
		}
		state.ActiveEnvID = activeEnvID
		state.ActiveCollectionID = activeCollID
		_ = st.SaveState(state)
		return tea.Quit()
	}
}

type updateCheckMsg struct {
	latest string
}

func checkUpdateCmd(current string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		latest, _ := update.Newer(ctx, update.ReleasesURL, current)
		return updateCheckMsg{latest: latest}
	}
}

func clearStatusCmd() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{}
	})
}

func loadUserThemesCmd(configDir string) tea.Cmd {
	return func() tea.Msg {
		themesDir := filepath.Join(configDir, "themes")
		WriteExampleTheme(themesDir)
		return userThemesLoadedMsg{themes: LoadUserThemes(themesDir)}
	}
}

type userThemesLoadedMsg struct{ themes []Theme }

func (m Model) onUserThemesLoaded(msg userThemesLoadedMsg) (tea.Model, tea.Cmd) {
	for _, t := range msg.themes {
		themeRegistry[t.name] = t
	}
	applyTheme(themeByID(m.theme))
	return m.refreshTheme(), nil
}

func (m Model) onDataLoaded(msg dataLoadedMsg) (tea.Model, tea.Cmd) {
	m.theme = msg.theme
	m.timeout = msg.timeout
	m.maxDisplayBytes = msg.maxDisplayBytes
	applyTheme(themeByID(msg.theme))
	m = m.refreshTheme()
	m.sidebar = m.sidebar.Refresh(msg.cols)
	m.environments = msg.envs
	m.refreshEnvPicker()
	if e := findEnv(msg.envs, msg.state.ActiveEnvID); e != nil {
		m = m.applyEnv(e)
	}
	if len(msg.keybindings) > 0 {
		applyKeyOverrides(msg.keybindings)
	}
	if !msg.state.SeenWelcome && m.overlay == overlayNone {
		m.overlay = overlayWelcome
	}
	if msg.loadErr != "" {
		return m.withStatus("load error: " + msg.loadErr)
	}
	return m, nil
}
