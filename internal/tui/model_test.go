package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/store"
)

func newTestModel(t *testing.T) (Model, *store.Store) {
	t.Helper()
	st, err := store.NewAt(t.TempDir())
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	m := New(st, "test")
	m.width, m.height = 140, 40
	m.relayout()
	return m, st
}

func press(t *testing.T, m Model, keys ...tea.KeyMsg) Model {
	t.Helper()
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	return m
}

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestQuestionMarkIsTypedIntoTheURLField(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyTab}, runes("a"), runes("?"), runes("b"))

	if m.overlay != overlayNone {
		t.Fatalf("overlay = %v, want none", m.overlay)
	}
	if got := m.editor.url.Value(); got != "a?b" {
		t.Fatalf("url = %q, want %q", got, "a?b")
	}
}

func TestQuestionMarkOpensCheatsheetFromTheMethodSelector(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, runes("?"))

	if m.overlay != overlayCheatsheet {
		t.Fatalf("overlay = %v, want cheatsheet", m.overlay)
	}
	m = press(t, m, runes("x"))
	if m.overlay != overlayNone {
		t.Fatalf("any key should close the cheatsheet, overlay = %v", m.overlay)
	}
}

func TestOnlyOneOverlayIsOpenAtATime(t *testing.T) {
	m, _ := newTestModel(t)
	next, _ := m.runAction("settings")
	m = next.(Model)
	if m.overlay != overlaySettings {
		t.Fatalf("overlay = %v, want settings", m.overlay)
	}
	m = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone {
		t.Fatalf("esc should close settings, overlay = %v", m.overlay)
	}

	next, _ = m.runAction("palette")
	m = next.(Model)
	next, _ = m.Update(paletteExecMsg{action: "env"})
	m = next.(Model)
	if m.overlay != overlayEnv {
		t.Fatalf("palette action should replace the palette with the env manager, overlay = %v", m.overlay)
	}
}

func TestPaletteQuitSavesSessionState(t *testing.T) {
	m, st := newTestModel(t)
	m.activeEnvID = "env-local"

	next, _ := m.runAction("palette")
	m = next.(Model)
	_, cmd := m.Update(paletteExecMsg{action: "quit"})
	if cmd == nil {
		t.Fatal("quit should return a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("quit command should end the program")
	}
	state, err := st.LoadState()
	if err != nil || state == nil || state.ActiveEnvID != "env-local" {
		t.Fatalf("state = %+v, %v; want active env saved", state, err)
	}
}

func TestEscLeavesSidebarModeBeforeCancellingARequest(t *testing.T) {
	m, _ := newTestModel(t)
	m = m.focusPanel(rfSidebar)
	m.sidebar.renaming = true
	m.response = m.response.SetLoading(true)
	cancelled := false
	m.sendCancel = func() { cancelled = true }

	m = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})

	if cancelled {
		t.Fatal("esc should end the rename first, not cancel the request")
	}
	if m.sidebar.renaming {
		t.Fatal("esc should have ended the rename")
	}
}

func TestStaleStreamEndDoesNotTouchTheCurrentRequest(t *testing.T) {
	m, _ := newTestModel(t)
	m.sendSeq = 2
	cancelled := false
	m.sendCancel = func() { cancelled = true }
	m.response = m.response.SetLoading(true)

	next, _ := m.Update(streamDoneMsg{seq: 1})
	m = next.(Model)

	if cancelled || m.sendCancel == nil || !m.response.loading {
		t.Fatal("a stream from an earlier send must not change the current request")
	}
}

func TestImportDoneRefreshesSidebarFromTheMessage(t *testing.T) {
	m, _ := newTestModel(t)
	col := &store.Collection{ID: "c1", Name: "Fictional API", Requests: map[string]*store.Request{}}

	next, _ := m.Update(importDoneMsg{col: col, cols: []*store.Collection{col}})
	m = next.(Model)

	if got := m.sidebar.Collections(); len(got) != 1 || got[0].Name != "Fictional API" {
		t.Fatalf("sidebar collections = %v", got)
	}
	if m.status != "imported: Fictional API" {
		t.Fatalf("status = %q", m.status)
	}
}

func TestSavedCustomThemeIsRestoredOnStartup(t *testing.T) {
	_, st := newTestModel(t)
	if err := st.SaveConfig(&store.Config{TimeoutSecs: 30, Theme: "harbor"}); err != nil {
		t.Fatal(err)
	}
	msg, ok := loadDataCmd(st)().(dataLoadedMsg)
	if !ok || msg.theme != "harbor" {
		t.Fatalf("theme = %q, want harbor", msg.theme)
	}
}

func TestLoadUserThemesDoesNotWriteTheSharedRegistry(t *testing.T) {
	dir := t.TempDir()
	theme := `{"name":"harbor-test","accent":"#88c0d0"}`
	if err := os.WriteFile(filepath.Join(dir, "harbor.json"), []byte(theme), 0o644); err != nil {
		t.Fatal(err)
	}

	themes := LoadUserThemes(dir)
	if len(themes) != 1 || themes[0].name != "harbor-test" {
		t.Fatalf("themes = %v", themes)
	}
	if _, ok := themeRegistry["harbor-test"]; ok {
		t.Fatal("loading themes in a command must not touch the registry")
	}

	m, _ := newTestModel(t)
	m.theme = "harbor-test"
	next, _ := m.Update(userThemesLoadedMsg{themes: themes})
	_ = next
	t.Cleanup(func() { delete(themeRegistry, "harbor-test"); applyTheme(darkTheme) })
	if _, ok := themeRegistry["harbor-test"]; !ok {
		t.Fatal("the update loop should register loaded themes")
	}
}

func TestLateHistoryResultDoesNotReplaceAnOpenOverlay(t *testing.T) {
	m, _ := newTestModel(t)
	next, _ := m.runAction("settings")
	m = next.(Model)

	next, _ = m.Update(historyBrowserLoadedMsg{entries: []store.HistoryEntry{}})
	m = next.(Model)
	if m.overlay != overlaySettings {
		t.Fatalf("overlay = %v, want settings to stay open", m.overlay)
	}

	next, _ = m.Update(historyLoadedMsg{currentBody: "{}"})
	m = next.(Model)
	if m.overlay != overlaySettings {
		t.Fatalf("overlay = %v, want settings to stay open", m.overlay)
	}
}

func TestAltIOpensImport(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i"), Alt: true})
	if m.overlay != overlayImport {
		t.Fatalf("overlay = %v, want import", m.overlay)
	}
}

func TestImportBindingDoesNotCollideWithTab(t *testing.T) {
	if action, ok := keyAction(tea.KeyMsg{Type: tea.KeyTab}); ok {
		t.Fatalf("tab is bound to %q", action)
	}
}

func TestTabParsesACurlCommandPastedIntoTheURLField(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m.editor.url.SetValue(`curl -X POST https://api.example.com/users -H 'Content-Type: application/json' -d '{"name":"ada"}'`)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyTab})

	req := m.editor.BuildRequest()
	if req.Method != "POST" || req.URL != "https://api.example.com/users" {
		t.Fatalf("method %q url %q, want the parsed curl request", req.Method, req.URL)
	}
	if req.Body.Raw != `{"name":"ada"}` {
		t.Fatalf("body = %q", req.Body.Raw)
	}
}
