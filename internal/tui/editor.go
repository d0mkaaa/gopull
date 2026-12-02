package tui

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/d0mkaaa/gopull/internal/curlparse"
	"github.com/d0mkaaa/gopull/internal/store"
)

type editorTab int

const (
	etBody editorTab = iota
	etParams
	etHeaders
	etAuth
	etTests
	etOpts
)

var editorTabNames = []string{"body", "params", "headers", "auth", "tests", "opts"}

type authKind int

const (
	akNone authKind = iota
	akBearer
	akBasic
)

var authKindNames = []string{"none", "bearer", "basic"}

type editorInner int

const (
	eiMethod editorInner = iota
	eiURL
	eiContent
)

type editorCompletion struct {
	insert string
}

var headerCompletions = []string{
	"Content-Type",
	"Authorization",
	"Accept",
	"User-Agent",
	"Cache-Control",
	"If-None-Match",
	"If-Match",
	"X-Request-ID",
	"X-API-Key",
}

var contentTypeCompletions = []string{
	"application/json",
	"application/x-www-form-urlencoded",
	"multipart/form-data",
	"text/plain",
	"text/html",
	"application/xml",
	"application/octet-stream",
}

type EditorModel struct {
	method       textinput.Model
	url          textinput.Model
	bodyInput    textarea.Model
	queryInput   textarea.Model
	pathInput    textarea.Model
	headersInput textarea.Model
	testsInput   textarea.Model
	tokenInput   textinput.Model
	userInput    textinput.Model
	passInput    textinput.Model
	envKeys      []string

	tab         editorTab
	bodyMode    string // raw, form, graphql, multipart, file
	authKind    authKind
	authField   int // 0=first, 1=second; -1=type selector
	paramsField int // 0=query, 1=path
	inner       editorInner
	focused     bool

	methodCustom  bool   // true when user is typing a non-standard method
	lastStdMethod string // method value before entering custom mode

	optsField        int // 0=skipVerify, 1=disableRedirects, 2=cookieJar, 3=proxyURL, 4=timeout, 5=CA, 6=cert, 7=key
	skipVerify       bool
	disableRedirects bool
	useCookieJar     bool
	proxyInput       textinput.Model
	perReqTimeout    textinput.Model
	caBundleInput    textinput.Model
	clientCertInput  textinput.Model
	clientKeyInput   textinput.Model

	requestID    string
	collectionID string
	requestName  string

	// Completion cycling state. completionActive is cleared on any key except Complete.
	completionActive bool
	completionIdx    int
	completionAll    []editorCompletion
	completionVal    string // textinput value snapshot before first completion
	completionCursor int    // textinput cursor snapshot

	width  int
	height int
}

func newEditor(w, h int) EditorModel {
	m := textinput.New()
	m.Placeholder = "GET"
	m.SetValue("GET")
	m.Width = 8
	m.CharLimit = 10

	u := textinput.New()
	u.Placeholder = "https://httpbin.org/get  (or paste a curl command and press tab)"
	u.CharLimit = 1000

	b := textarea.New()
	b.Placeholder = "Request body..."
	b.ShowLineNumbers = false
	b.Prompt = ""

	q := textarea.New()
	q.Placeholder = "page=1\n# debug=true"
	q.ShowLineNumbers = false
	q.Prompt = ""

	p := textarea.New()
	p.Placeholder = "id=123\norg=acme"
	p.ShowLineNumbers = false
	p.Prompt = ""

	h2 := textarea.New()
	h2.Placeholder = "Content-Type: application/json\nAuthorization: Bearer token\n# X-Disabled-Header: value"
	h2.ShowLineNumbers = false
	h2.Prompt = ""

	t := textarea.New()
	t.Placeholder = "assert status == 200\nassert body contains \"id\"\nset TOKEN = $.data.access_token"
	t.ShowLineNumbers = false
	t.Prompt = ""

	tok := textinput.New()
	tok.Placeholder = "token"
	tok.EchoMode = textinput.EchoPassword
	tok.EchoCharacter = '*'

	usr := textinput.New()
	usr.Placeholder = "username"

	pass := textinput.New()
	pass.Placeholder = "password"
	pass.EchoMode = textinput.EchoPassword
	pass.EchoCharacter = '*'

	proxy := textinput.New()
	proxy.Placeholder = "http://proxy:8080"
	proxy.CharLimit = 256

	tout := textinput.New()
	tout.Placeholder = "0"
	tout.CharLimit = 6

	ca := textinput.New()
	ca.Placeholder = "/path/to/ca.pem"
	ca.CharLimit = 1024

	cert := textinput.New()
	cert.Placeholder = "/path/to/client.pem"
	cert.CharLimit = 1024

	key := textinput.New()
	key.Placeholder = "/path/to/client.key"
	key.CharLimit = 1024

	ed := EditorModel{
		method:          m,
		url:             u,
		bodyInput:       b,
		queryInput:      q,
		pathInput:       p,
		headersInput:    h2,
		testsInput:      t,
		tokenInput:      tok,
		userInput:       usr,
		passInput:       pass,
		proxyInput:      proxy,
		perReqTimeout:   tout,
		caBundleInput:   ca,
		clientCertInput: cert,
		clientKeyInput:  key,
		bodyMode:        "raw",
		authField:       -1,
		width:           w,
		height:          h,
	}
	return ed.setSize(w, h).RefreshTheme()
}

// applyTextareaTheme stamps the current theme colors onto a textarea widget.
func applyTextareaTheme(t *textarea.Model) {
	base := lipgloss.NewStyle()
	if colorBg != "" {
		base = base.Background(colorBg)
	}
	text := lipgloss.NewStyle().Foreground(colorText)
	placeholder := lipgloss.NewStyle().Foreground(colorMuted)
	cursorLine := lipgloss.NewStyle().Foreground(colorText)
	endOfBuffer := lipgloss.NewStyle().Foreground(colorBorder)
	prompt := lipgloss.NewStyle().Foreground(colorSubtle)
	blurredText := lipgloss.NewStyle().Foreground(colorSubtle)
	blurredPlaceholder := lipgloss.NewStyle().Foreground(colorBorder)
	cursor := lipgloss.NewStyle().Foreground(colorAccent)
	if colorBg != "" {
		text = text.Background(colorBg)
		placeholder = placeholder.Background(colorBg)
		cursorLine = cursorLine.Background(colorBg)
		endOfBuffer = endOfBuffer.Background(colorBg)
		prompt = prompt.Background(colorBg)
		blurredText = blurredText.Background(colorBg)
		blurredPlaceholder = blurredPlaceholder.Background(colorBg)
		cursor = cursor.Background(colorBg)
	}

	t.FocusedStyle = textarea.Style{
		Base:        base,
		Text:        text,
		Placeholder: placeholder,
		CursorLine:  cursorLine,
		EndOfBuffer: endOfBuffer,
		Prompt:      prompt,
	}
	t.BlurredStyle = textarea.Style{
		Base:        base,
		Text:        blurredText,
		Placeholder: blurredPlaceholder,
		CursorLine:  base,
		EndOfBuffer: endOfBuffer,
		Prompt:      blurredPlaceholder,
	}
	t.Cursor.Style = cursor
}

// applyTextinputTheme stamps the current theme colors onto a textinput widget.
func applyTextinputTheme(t *textinput.Model) {
	placeholder := lipgloss.NewStyle().Foreground(colorMuted)
	text := lipgloss.NewStyle().Foreground(colorText)
	prompt := lipgloss.NewStyle().Foreground(colorSubtle)
	cursor := lipgloss.NewStyle().Foreground(colorAccent)
	if colorBg != "" {
		placeholder = placeholder.Background(colorBg)
		text = text.Background(colorBg)
		prompt = prompt.Background(colorBg)
		cursor = cursor.Background(colorBg)
	}
	t.PlaceholderStyle = placeholder
	t.TextStyle = text
	t.PromptStyle = prompt
	t.Cursor.Style = cursor
}

// RefreshTheme re-applies the current theme palette to every input widget.
// Call this after applyTheme() to keep input colors in sync.
func (m EditorModel) RefreshTheme() EditorModel {
	applyTextareaTheme(&m.bodyInput)
	applyTextareaTheme(&m.queryInput)
	applyTextareaTheme(&m.pathInput)
	applyTextareaTheme(&m.headersInput)
	applyTextareaTheme(&m.testsInput)
	applyTextinputTheme(&m.method)
	applyTextinputTheme(&m.url)
	applyTextinputTheme(&m.tokenInput)
	applyTextinputTheme(&m.userInput)
	applyTextinputTheme(&m.passInput)
	applyTextinputTheme(&m.proxyInput)
	applyTextinputTheme(&m.perReqTimeout)
	applyTextinputTheme(&m.caBundleInput)
	applyTextinputTheme(&m.clientCertInput)
	applyTextinputTheme(&m.clientKeyInput)
	return m
}

func (m EditorModel) SetEnvVars(vars map[string]string) EditorModel {
	if len(vars) == 0 {
		m.envKeys = nil
		return m
	}
	envKeys := make([]string, 0, len(vars))
	for k := range vars {
		if strings.TrimSpace(k) != "" {
			envKeys = append(envKeys, k)
		}
	}
	sort.Strings(envKeys)
	m.envKeys = envKeys
	return m
}

func (m EditorModel) Update(msg tea.Msg) (EditorModel, tea.Cmd) {
	if !m.focused {
		return m, nil
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		var cmd tea.Cmd
		var handled bool
		if m, cmd, handled = m.handleKey(km); handled {
			return m, cmd
		}
	}
	return m.updateInput(msg)
}

func (m EditorModel) handleKey(km tea.KeyMsg) (EditorModel, tea.Cmd, bool) {
	if !key.Matches(km, keys.Complete) {
		m.completionActive = false
	}
	if parsed, ok := m.pastedCurl(km); ok {
		return m.Load(&parsed, m.collectionID), nil, true
	}
	inBody := m.inner == eiContent && m.tab == etBody
	switch {
	case key.Matches(km, keys.Complete):
		if next, ok := m.applyCompletion(); ok {
			return next, nil, true
		}
		return m, nil, true
	case key.Matches(km, keys.Next):
		next, cmd := m.tabForward()
		return next, cmd, true
	case key.Matches(km, keys.Prev):
		next, cmd := m.tabBackward()
		return next, cmd, true
	case key.Matches(km, keys.TabLeft):
		return m.prevTab(), nil, true
	case key.Matches(km, keys.TabRight):
		return m.nextTab(), nil, true
	case key.Matches(km, keys.BodyMode) && inBody:
		return m.cycleBodyMode(), nil, true
	case key.Matches(km, keys.PrettyPrint) && inBody:
		if v := m.bodyInput.Value(); prettyJSON([]byte(v)) != v {
			m.bodyInput.SetValue(prettyJSON([]byte(v)))
		}
		return m, nil, true
	}

	switch {
	case m.inner == eiMethod:
		return m.handleMethodKey(km)
	case m.inner == eiContent && m.tab == etAuth && m.authField < 0:
		return m.handleAuthKindKey(km)
	case m.inner == eiContent && m.tab == etParams && (km.Type == tea.KeyUp || km.Type == tea.KeyDown):
		m.paramsField = 1 - m.paramsField
		return m.focusContent(), nil, true
	case m.inner == eiContent && m.tab == etOpts:
		return m.handleOptsKey(km)
	}
	return m, nil, false
}

func (m EditorModel) pastedCurl(km tea.KeyMsg) (store.Request, bool) {
	if m.inner != eiURL || (km.Type != tea.KeyTab && km.Type != tea.KeyEnter) {
		return store.Request{}, false
	}
	val := strings.TrimSpace(m.url.Value())
	if !curlparse.LooksLikeCurl(val) {
		return store.Request{}, false
	}
	parsed, err := curlparse.Parse(val)
	return parsed, err == nil
}

func (m EditorModel) cycleBodyMode() EditorModel {
	switch m.bodyMode {
	case "raw":
		m.bodyMode = "form"
		m.bodyInput.Placeholder = "Key: Value\nKey2: Value2"
	case "form":
		m.bodyMode = "graphql"
		if strings.TrimSpace(m.bodyInput.Value()) == "" {
			m.bodyInput.SetValue("{\n  \"query\": \"\",\n  \"variables\": {}\n}")
		}
		m.bodyInput.Placeholder = "{\"query\": \"\", \"variables\": {}}"
	case "graphql":
		m.bodyMode = "multipart"
		m.bodyInput.Placeholder = "name=value\nfile avatar=C:\\path\\avatar.png"
	case "multipart":
		m.bodyMode = "file"
		m.bodyInput.Placeholder = "C:\\path\\body.json"
	default:
		m.bodyMode = "raw"
		m.bodyInput.Placeholder = "Request body..."
	}
	return m
}

func (m EditorModel) handleMethodKey(km tea.KeyMsg) (EditorModel, tea.Cmd, bool) {
	switch {
	case m.methodCustom && km.Type == tea.KeyEsc:
		m.methodCustom = false
		m.method.SetValue(m.lastStdMethod)
	case m.methodCustom:
		return m, nil, false
	case km.Type == tea.KeyUp || km.Type == tea.KeyDown:
		m.cycleMethod(km.Type == tea.KeyDown)
	case km.Type == tea.KeySpace:
		m.cycleMethod(true)
	case km.Type == tea.KeyRunes:
		m.lastStdMethod = strings.ToUpper(strings.TrimSpace(m.method.Value()))
		if m.lastStdMethod == "" {
			m.lastStdMethod = "GET"
		}
		m.methodCustom = true
		m.method.SetValue(strings.ToUpper(string(km.Runes)))
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m EditorModel) handleAuthKindKey(km tea.KeyMsg) (EditorModel, tea.Cmd, bool) {
	n := len(authKindNames)
	switch km.Type {
	case tea.KeyLeft:
		m.authKind = authKind((int(m.authKind) + n - 1) % n)
	case tea.KeyRight:
		m.authKind = authKind((int(m.authKind) + 1) % n)
	case tea.KeyEnter:
		if m.authKind != akNone {
			m.authField = 0
			m = m.focusAuthField()
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m EditorModel) handleOptsKey(km tea.KeyMsg) (EditorModel, tea.Cmd, bool) {
	switch km.Type {
	case tea.KeyUp:
		if m.optsField > 0 {
			m.optsField--
			m = m.focusOptsField()
		}
	case tea.KeyDown:
		if m.optsField < 7 {
			m.optsField++
			m = m.focusOptsField()
		}
	case tea.KeyLeft, tea.KeyRight:
		switch m.optsField {
		case 0:
			m.skipVerify = !m.skipVerify
		case 1:
			m.disableRedirects = !m.disableRedirects
		case 2:
			m.useCookieJar = !m.useCookieJar
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m EditorModel) updateInput(msg tea.Msg) (EditorModel, tea.Cmd) {
	var cmd tea.Cmd
	switch m.inner {
	case eiMethod:
		m.method, cmd = m.method.Update(msg)
		if v := strings.ToUpper(m.method.Value()); m.methodCustom && v != m.method.Value() {
			m.method.SetValue(v)
		}
	case eiURL:
		m.url, cmd = m.url.Update(msg)
	case eiContent:
		cmd = m.updateContentInput(msg)
	}
	return m, cmd
}

func (m EditorModel) tabForward() (EditorModel, tea.Cmd) {
	switch m.inner {
	case eiMethod:
		m.inner = eiURL
		m.method.Blur()
		m.url.Focus()
	case eiURL:
		m.inner = eiContent
		m.url.Blur()
		m = m.focusContent()
	case eiContent:
		if m.tab == etAuth && m.authField >= 0 {
			max := 0
			if m.authKind == akBasic {
				max = 1
			}
			if m.authField < max {
				m.authField++
				m = m.focusAuthField()
				return m, nil
			}
		}
		m = m.blurContent()
		return m, func() tea.Msg { return focusResponseMsg{} }
	}
	return m, nil
}

func (m EditorModel) tabBackward() (EditorModel, tea.Cmd) {
	switch m.inner {
	case eiURL:
		m.inner = eiMethod
		m.url.Blur()
		m.method.Focus()
	case eiContent:
		if m.tab == etAuth && m.authField > 0 {
			m.authField--
			m = m.focusAuthField()
			return m, nil
		}
		m.inner = eiURL
		m = m.blurContent()
		m.url.Focus()
	case eiMethod:
		m = m.blurContent()
		return m, func() tea.Msg { return focusSidebarMsg{} }
	}
	return m, nil
}

func (m EditorModel) prevTab() EditorModel {
	if m.tab > 0 {
		m.tab--
	}
	m.authField = -1
	if m.inner == eiContent {
		return m.focusContent()
	}
	return m
}

func (m EditorModel) nextTab() EditorModel {
	if int(m.tab) < len(editorTabNames)-1 {
		m.tab++
	}
	m.authField = -1
	if m.inner == eiContent {
		return m.focusContent()
	}
	return m
}

func (m EditorModel) focusContent() EditorModel {
	m.bodyInput.Blur()
	m.queryInput.Blur()
	m.pathInput.Blur()
	m.headersInput.Blur()
	m.testsInput.Blur()
	m.tokenInput.Blur()
	m.userInput.Blur()
	m.passInput.Blur()
	m.proxyInput.Blur()
	m.perReqTimeout.Blur()
	switch m.tab {
	case etBody:
		m.bodyInput.Focus()
	case etParams:
		if m.paramsField == 1 {
			m.pathInput.Focus()
		} else {
			m.queryInput.Focus()
		}
	case etHeaders:
		m.headersInput.Focus()
	case etTests:
		m.testsInput.Focus()
	case etAuth:
		if m.authField >= 0 {
			m = m.focusAuthField()
		}
	case etOpts:
		m = m.focusOptsField()
	}
	return m
}

func (m EditorModel) blurContent() EditorModel {
	m.bodyInput.Blur()
	m.queryInput.Blur()
	m.pathInput.Blur()
	m.headersInput.Blur()
	m.testsInput.Blur()
	m.tokenInput.Blur()
	m.userInput.Blur()
	m.passInput.Blur()
	m.proxyInput.Blur()
	m.perReqTimeout.Blur()
	return m
}

func (m EditorModel) focusOptsField() EditorModel {
	m.proxyInput.Blur()
	m.perReqTimeout.Blur()
	m.caBundleInput.Blur()
	m.clientCertInput.Blur()
	m.clientKeyInput.Blur()
	switch m.optsField {
	case 3:
		m.proxyInput.Focus()
	case 4:
		m.perReqTimeout.Focus()
	case 5:
		m.caBundleInput.Focus()
	case 6:
		m.clientCertInput.Focus()
	case 7:
		m.clientKeyInput.Focus()
	}
	return m
}

func (m EditorModel) focusAuthField() EditorModel {
	m.tokenInput.Blur()
	m.userInput.Blur()
	m.passInput.Blur()
	switch m.authKind {
	case akBearer:
		m.tokenInput.Focus()
	case akBasic:
		if m.authField == 0 {
			m.userInput.Focus()
		} else {
			m.passInput.Focus()
		}
	}
	return m
}

func (m *EditorModel) updateContentInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.tab {
	case etBody:
		m.bodyInput, cmd = m.bodyInput.Update(msg)
	case etParams:
		if m.paramsField == 1 {
			m.pathInput, cmd = m.pathInput.Update(msg)
		} else {
			m.queryInput, cmd = m.queryInput.Update(msg)
		}
	case etHeaders:
		m.headersInput, cmd = m.headersInput.Update(msg)
	case etTests:
		m.testsInput, cmd = m.testsInput.Update(msg)
	case etAuth:
		if m.authField >= 0 {
			cmd = m.updateAuthInput(msg)
		}
	case etOpts:
		cmd = m.updateOptsInput(msg)
	}
	return cmd
}

func (m *EditorModel) updateOptsInput(msg tea.Msg) tea.Cmd {
	inputs := map[int]*textinput.Model{
		3: &m.proxyInput,
		4: &m.perReqTimeout,
		5: &m.caBundleInput,
		6: &m.clientCertInput,
		7: &m.clientKeyInput,
	}
	input, ok := inputs[m.optsField]
	if !ok {
		return nil
	}
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	return cmd
}

func (m *EditorModel) updateAuthInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.authKind {
	case akBearer:
		m.tokenInput, cmd = m.tokenInput.Update(msg)
	case akBasic:
		if m.authField == 0 {
			m.userInput, cmd = m.userInput.Update(msg)
		} else {
			m.passInput, cmd = m.passInput.Update(msg)
		}
	}
	return cmd
}

// activeTextInput returns a pointer to whichever textinput.Model currently
// has focus, or nil if the active field is a textarea.
func (m *EditorModel) activeTextInput() *textinput.Model {
	switch m.inner {
	case eiURL:
		return &m.url
	case eiContent:
		switch m.tab {
		case etAuth:
			switch m.authKind {
			case akBearer:
				return &m.tokenInput
			case akBasic:
				if m.authField == 0 {
					return &m.userInput
				}
				return &m.passInput
			}
		case etOpts:
			switch m.optsField {
			case 3:
				return &m.proxyInput
			case 5:
				return &m.caBundleInput
			case 6:
				return &m.clientCertInput
			case 7:
				return &m.clientKeyInput
			}
		}
	}
	return nil
}

func (m EditorModel) applyCompletion() (EditorModel, bool) {
	ti := m.activeTextInput()

	// Cycle: if we're in completion mode on a textinput field, restore the
	// pre-completion state and advance to the next suggestion.
	if m.completionActive && ti != nil && len(m.completionAll) > 1 {
		ti.SetValue(m.completionVal)
		ti.SetCursor(m.completionCursor)
		m.completionIdx = (m.completionIdx + 1) % len(m.completionAll)
		next := m.completionAll[m.completionIdx]
		if next.insert != "" {
			insertTextInput(ti, next.insert)
		}
		return m, true
	}

	suggestions := m.completionSuggestions()
	if len(suggestions) == 0 || suggestions[0].insert == "" {
		m.completionActive = false
		return m, false
	}

	// Snapshot textinput state before inserting so cycling can restore it.
	if ti != nil {
		m.completionVal = ti.Value()
		m.completionCursor = ti.Position()
		m.completionAll = suggestions
		m.completionIdx = 0
		m.completionActive = len(suggestions) > 1
	}

	insert := suggestions[0].insert

	switch m.inner {
	case eiURL:
		insertTextInput(&m.url, insert)
	case eiContent:
		switch m.tab {
		case etBody:
			m.bodyInput.InsertString(insert)
		case etParams:
			if m.paramsField == 1 {
				m.pathInput.InsertString(insert)
			} else {
				m.queryInput.InsertString(insert)
			}
		case etHeaders:
			m.headersInput.InsertString(insert)
		case etTests:
			m.testsInput.InsertString(insert)
		case etAuth:
			switch m.authKind {
			case akBearer:
				insertTextInput(&m.tokenInput, insert)
			case akBasic:
				if m.authField == 0 {
					insertTextInput(&m.userInput, insert)
				} else if m.authField == 1 {
					insertTextInput(&m.passInput, insert)
				}
			}
		case etOpts:
			switch m.optsField {
			case 3:
				insertTextInput(&m.proxyInput, insert)
			case 5:
				insertTextInput(&m.caBundleInput, insert)
			case 6:
				insertTextInput(&m.clientCertInput, insert)
			case 7:
				insertTextInput(&m.clientKeyInput, insert)
			default:
				return m, false
			}
		default:
			return m, false
		}
	default:
		return m, false
	}
	return m, true
}

func (m EditorModel) completionSuggestions() []editorCompletion {
	switch m.inner {
	case eiURL:
		return m.envCompletions(textinputPrefix(m.url))
	case eiContent:
		switch m.tab {
		case etBody:
			return m.envCompletions(textareaPrefix(m.bodyInput))
		case etParams:
			if m.paramsField == 1 {
				prefix := textareaPrefix(m.pathInput)
				if out := m.envCompletions(prefix); len(out) > 0 {
					return out
				}
				return pathParamCompletions(prefix, m.url.Value(), m.pathInput.Value())
			}
			return m.envCompletions(textareaPrefix(m.queryInput))
		case etHeaders:
			return m.headerCompletions(textareaPrefix(m.headersInput))
		case etTests:
			return m.envCompletions(textareaPrefix(m.testsInput))
		case etAuth:
			switch m.authKind {
			case akBearer:
				return m.envCompletions(textinputPrefix(m.tokenInput))
			case akBasic:
				if m.authField == 0 {
					return m.envCompletions(textinputPrefix(m.userInput))
				}
				if m.authField == 1 {
					return m.envCompletions(textinputPrefix(m.passInput))
				}
			}
		case etOpts:
			switch m.optsField {
			case 3:
				return m.envCompletions(textinputPrefix(m.proxyInput))
			case 5:
				return m.envCompletions(textinputPrefix(m.caBundleInput))
			case 6:
				return m.envCompletions(textinputPrefix(m.clientCertInput))
			case 7:
				return m.envCompletions(textinputPrefix(m.clientKeyInput))
			}
		}
	}
	return nil
}

func (m EditorModel) envCompletions(prefix string) []editorCompletion {
	if len(m.envKeys) == 0 {
		return nil
	}
	idx := strings.LastIndex(prefix, "{{")
	if idx < 0 {
		return nil
	}
	fragment := prefix[idx:]
	if strings.Contains(fragment, "}}") || strings.ContainsAny(fragment, " \t\r\n") {
		return nil
	}

	var out []editorCompletion
	for _, key := range m.envKeys {
		candidate := "{{" + key + "}}"
		if hasFoldPrefix(candidate, fragment) {
			out = append(out, editorCompletion{insert: suffixAfterPrefix(candidate, fragment)})
		}
	}
	return out
}

func (m EditorModel) headerCompletions(prefix string) []editorCompletion {
	if out := m.envCompletions(prefix); len(out) > 0 {
		return out
	}
	line := strings.TrimLeft(prefix, " \t")
	if strings.HasPrefix(line, "#") {
		line = strings.TrimLeft(strings.TrimPrefix(line, "#"), " \t")
	}
	colon := strings.Index(line, ":")
	if colon < 0 {
		namePrefix := strings.TrimSpace(line)
		if strings.ContainsAny(namePrefix, " =") {
			return nil
		}
		return listCompletions(headerCompletions, namePrefix, ": ")
	}

	name := strings.ToLower(strings.TrimSpace(line[:colon]))
	if name != "content-type" && name != "accept" {
		return nil
	}
	valuePrefix := strings.TrimLeft(line[colon+1:], " \t")
	if strings.ContainsAny(valuePrefix, " \t;") {
		return nil
	}
	return listCompletions(contentTypeCompletions, valuePrefix, "")
}

func pathParamCompletions(prefix, rawURL, current string) []editorCompletion {
	token := paramToken(prefix)
	if strings.ContainsAny(token, "=: \t") {
		return nil
	}
	present := make(map[string]bool)
	for _, p := range parseParams(current) {
		present[p.Key] = true
	}

	var out []editorCompletion
	for _, name := range urlPathParams(rawURL) {
		if present[name] {
			continue
		}
		candidate := name + "="
		if hasFoldPrefix(candidate, token) {
			out = append(out, editorCompletion{insert: suffixAfterPrefix(candidate, token)})
		}
	}
	return out
}

func listCompletions(values []string, prefix, suffix string) []editorCompletion {
	var out []editorCompletion
	for _, value := range values {
		if hasFoldPrefix(value, prefix) {
			out = append(out, editorCompletion{insert: suffixAfterPrefix(value, prefix) + suffix})
		}
	}
	return out
}

func textinputPrefix(t textinput.Model) string {
	runes := []rune(t.Value())
	pos := min(max(t.Position(), 0), len(runes))
	return string(runes[:pos])
}

func textareaPrefix(t textarea.Model) string {
	lines := strings.Split(t.Value(), "\n")
	row := t.Line()
	if row < 0 || row >= len(lines) {
		return ""
	}
	runes := []rune(lines[row])
	offset := min(max(t.LineInfo().CharOffset, 0), len(runes))
	return string(runes[:offset])
}

func insertTextInput(t *textinput.Model, insert string) {
	runes := []rune(t.Value())
	pos := min(max(t.Position(), 0), len(runes))
	next := string(runes[:pos]) + insert + string(runes[pos:])
	t.SetValue(next)
	t.SetCursor(pos + len([]rune(insert)))
}

func paramToken(prefix string) string {
	token := strings.TrimLeft(prefix, " \t")
	if strings.HasPrefix(token, "#") {
		token = strings.TrimLeft(strings.TrimPrefix(token, "#"), " \t")
	}
	return strings.TrimSpace(token)
}

func urlPathParams(raw string) []string {
	path := raw
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		path = u.Path
	}
	seen := make(map[string]bool)
	var out []string
	runes := []rune(path)
	for i := 0; i < len(runes); i++ {
		if runes[i] != ':' {
			continue
		}
		start := i + 1
		end := start
		for end < len(runes) && isPathParamChar(runes[end]) {
			end++
		}
		if end == start {
			continue
		}
		name := string(runes[start:end])
		if !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
		i = end - 1
	}
	return out
}

func isPathParamChar(r rune) bool {
	return r == '_' || r == '-' ||
		(r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9')
}

func hasFoldPrefix(value, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix))
}

func suffixAfterPrefix(value, prefix string) string {
	valueRunes := []rune(value)
	prefixRunes := []rune(prefix)
	if len(prefixRunes) > len(valueRunes) {
		return ""
	}
	return string(valueRunes[len(prefixRunes):])
}

func (m *EditorModel) cycleMethod(forward bool) {
	current := strings.ToUpper(strings.TrimSpace(m.method.Value()))
	idx := 0
	for i, v := range methods {
		if v == current {
			idx = i
			break
		}
	}
	if forward {
		idx = (idx + 1) % len(methods)
	} else {
		idx = (idx + len(methods) - 1) % len(methods)
	}
	m.method.SetValue(methods[idx])
}

func (m EditorModel) View() string {
	mv := m.method.Value()
	if mv == "" {
		mv = "GET"
	}

	methodHint := ""
	if m.inner == eiMethod && m.focused {
		if m.methodCustom {
			methodHint = hint.Render("  enter confirm  esc cancel")
		} else {
			methodHint = hint.Render("  up/down space cycle  letter custom")
		}
	}
	badge := methodBadge(mv)
	if lipgloss.Width(badge)+lipgloss.Width(methodHint)+10 > m.width {
		methodHint = ""
	}
	url := m.url
	url.Width = max(1, m.width-lipgloss.Width(badge)-lipgloss.Width(methodHint)-2)
	topRow := lipgloss.JoinHorizontal(lipgloss.Center,
		badge, methodHint, "  ", url.View(),
	)

	focusedContent := m.inner == eiContent && m.focused
	tabNames := editorTabNames
	if m.width < 40 {
		tabNames = []string{"body", "par", "hdr", "auth", "test", "opt"}
	}
	tabs := renderTabs(tabNames, int(m.tab), focusedContent)

	var content string
	switch m.tab {
	case etBody:
		var modeLabel string
		switch m.bodyMode {
		case "form":
			modeLabel = formMode.Render("form")
		case "graphql":
			modeLabel = formMode.Render("graphql")
		case "multipart":
			modeLabel = formMode.Render("multipart")
		case "file":
			modeLabel = formMode.Render("file")
		default:
			modeLabel = hint.Render("raw")
		}
		content = lipgloss.JoinVertical(lipgloss.Left,
			modeLabel+hint.Render("  alt+m toggle  alt+/ vars"),
			m.bodyInput.View(),
		)
	case etParams:
		queryLabel := hint.Render("query params")
		pathLabel := hint.Render("path params")
		if m.paramsField == 0 && focusedContent {
			queryLabel = tabActive.Render("query params")
		}
		if m.paramsField == 1 && focusedContent {
			pathLabel = tabActive.Render("path params")
		}
		content = lipgloss.JoinVertical(lipgloss.Left,
			queryLabel+hint.Render("  key=value, # disabled  alt+/ vars"),
			m.queryInput.View(),
			pathLabel+hint.Render("  :id placeholders in URL  alt+/ fill"),
			m.pathInput.View(),
		)
	case etHeaders:
		content = m.headersInput.View()
	case etTests:
		content = m.testsInput.View()
	case etAuth:
		content = m.viewAuth()
	case etOpts:
		content = m.viewOpts()
	}

	return lipgloss.JoinVertical(lipgloss.Left, topRow, mutedRule(m.ruleWidth()), tabs, content)
}

func (m EditorModel) ruleWidth() int {
	return max(0, m.width-2)
}

func (m EditorModel) viewAuth() string {
	var typeParts []string
	for i, name := range authKindNames {
		if authKind(i) == m.authKind {
			typeParts = append(typeParts, tabActive.Render(name))
		} else {
			typeParts = append(typeParts, tabInactive.Render(name))
		}
	}
	if m.authField < 0 && m.focused {
		typeParts = append([]string{hint.Render("<--> ")}, typeParts...)
	}
	typeRow := strings.Join(typeParts, "  ")

	var fields string
	switch m.authKind {
	case akNone:
		fields = hint.Render("no auth")
	case akBearer:
		fields = lipgloss.JoinVertical(lipgloss.Left,
			hint.Render("token"), m.tokenInput.View(),
		)
	case akBasic:
		fields = lipgloss.JoinVertical(lipgloss.Left,
			hint.Render("username"), m.userInput.View(),
			hint.Render("password"), m.passInput.View(),
		)
	}
	return lipgloss.JoinVertical(lipgloss.Left, typeRow, "", fields)
}

func (m EditorModel) viewOpts() string {
	boolStr := func(v bool) string {
		if v {
			return tabActive.Render("yes")
		}
		return hint.Render("no")
	}
	focused := m.inner == eiContent && m.focused

	line := func(label string, val string, active bool) string {
		sel := "  "
		if active && focused {
			sel = hint.Render("-> ")
		}
		return sel + hint.Render(fmt.Sprintf("%-20s", label)) + val
	}

	skipVal := boolStr(m.skipVerify) + hint.Render("  <- ->")
	redirVal := boolStr(m.disableRedirects) + hint.Render("  <- ->")
	cookieVal := boolStr(m.useCookieJar) + hint.Render("  <- ->")

	return lipgloss.JoinVertical(lipgloss.Left,
		line("skip TLS verify", skipVal, m.optsField == 0),
		line("disable redirects", redirVal, m.optsField == 1),
		line("cookie jar", cookieVal, m.optsField == 2),
		line("proxy URL", m.proxyInput.View(), m.optsField == 3),
		line("timeout override", m.perReqTimeout.View()+hint.Render(" sec  (0 = global)"), m.optsField == 4),
		line("CA bundle", m.caBundleInput.View(), m.optsField == 5),
		line("client cert", m.clientCertInput.View(), m.optsField == 6),
		line("client key", m.clientKeyInput.View(), m.optsField == 7),
	)
}

func (m EditorModel) TakesText() bool {
	return m.focused && (m.inner != eiMethod || m.methodCustom)
}

func (m EditorModel) Focus() EditorModel {
	m.focused = true
	m.inner = eiMethod
	m.methodCustom = false
	m.method.Focus()
	return m
}

func (m EditorModel) Blur() EditorModel {
	m.focused = false
	m.method.Blur()
	m.url.Blur()
	return m.blurContent()
}

func (m EditorModel) setSize(w, h int) EditorModel {
	m.width = w
	m.height = h
	inner := max(1, w)
	m.url.Width = max(10, inner-16)
	contentH := max(3, h-7)
	m.bodyInput.SetWidth(inner)
	m.bodyInput.SetHeight(contentH)
	paramH := max(2, (contentH-2)/2)
	m.queryInput.SetWidth(inner)
	m.queryInput.SetHeight(paramH)
	m.pathInput.SetWidth(inner)
	m.pathInput.SetHeight(max(2, contentH-paramH-2))
	m.headersInput.SetWidth(inner)
	m.headersInput.SetHeight(contentH)
	m.testsInput.SetWidth(inner)
	m.testsInput.SetHeight(contentH)
	tokW := max(20, inner-2)
	m.tokenInput.Width = tokW
	m.userInput.Width = tokW
	m.passInput.Width = tokW
	m.proxyInput.Width = max(20, inner-16)
	m.perReqTimeout.Width = 8
	m.caBundleInput.Width = max(20, inner-16)
	m.clientCertInput.Width = max(20, inner-16)
	m.clientKeyInput.Width = max(20, inner-16)
	return m
}

func (m EditorModel) Load(r *store.Request, collID string) EditorModel {
	m.method.SetValue(r.Method)
	m.url.SetValue(r.URL)
	m.bodyInput.SetValue(r.Body.Raw)
	m.queryInput.SetValue(formatParams(r.Query))
	m.pathInput.SetValue(formatParams(r.Path))
	m.bodyMode = r.Body.Mode
	if m.bodyMode == "" {
		m.bodyMode = "raw"
	}
	m.testsInput.SetValue(r.Tests)
	m.requestID = r.ID
	m.collectionID = collID
	m.requestName = r.Name

	var sb strings.Builder
	for _, h := range r.Headers {
		if h.Enabled {
			sb.WriteString(h.Key + ": " + h.Value + "\n")
		} else {
			sb.WriteString("# " + h.Key + ": " + h.Value + "\n")
		}
	}
	m.headersInput.SetValue(strings.TrimRight(sb.String(), "\n"))

	switch r.Auth.Type {
	case "bearer":
		m.authKind = akBearer
		m.tokenInput.SetValue(r.Auth.Token)
	case "basic":
		m.authKind = akBasic
		m.userInput.SetValue(r.Auth.User)
		m.passInput.SetValue(r.Auth.Pass)
	default:
		m.authKind = akNone
	}
	m.authField = -1

	m.skipVerify = r.Options.SkipTLSVerify
	m.disableRedirects = r.Options.DisableRedirects
	m.useCookieJar = r.Options.UseCookieJar
	m.proxyInput.SetValue(r.Options.ProxyURL)
	m.caBundleInput.SetValue(r.Options.CABundlePath)
	m.clientCertInput.SetValue(r.Options.ClientCertPath)
	m.clientKeyInput.SetValue(r.Options.ClientKeyPath)
	if r.Options.TimeoutSecs > 0 {
		m.perReqTimeout.SetValue(fmt.Sprintf("%d", r.Options.TimeoutSecs))
	} else {
		m.perReqTimeout.SetValue("")
	}
	return m
}

func (m EditorModel) BuildRequest() store.Request {
	r := store.Request{
		ID:    m.requestID,
		Name:  m.requestName,
		Tests: m.testsInput.Value(),
		Body:  store.Body{Mode: m.bodyMode, Raw: m.bodyInput.Value()},
	}
	r.Method = strings.ToUpper(strings.TrimSpace(m.method.Value()))
	r.URL = strings.TrimSpace(m.url.Value())
	if r.Method == "" {
		r.Method = "GET"
	}

	for _, line := range strings.Split(m.headersInput.Value(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		enabled := true
		if strings.HasPrefix(line, "#") {
			enabled = false
			line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		}
		if line == "" {
			continue
		}
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		r.Headers = append(r.Headers, store.Header{
			Key:     strings.TrimSpace(line[:idx]),
			Value:   strings.TrimSpace(line[idx+1:]),
			Enabled: enabled,
		})
	}

	switch m.authKind {
	case akBearer:
		r.Auth = store.Auth{Type: "bearer", Token: m.tokenInput.Value()}
	case akBasic:
		r.Auth = store.Auth{Type: "basic", User: m.userInput.Value(), Pass: m.passInput.Value()}
	default:
		r.Auth = store.Auth{Type: "none"}
	}

	r.Options.SkipTLSVerify = m.skipVerify
	r.Options.DisableRedirects = m.disableRedirects
	r.Options.UseCookieJar = m.useCookieJar
	r.Options.ProxyURL = m.proxyInput.Value()
	r.Options.CABundlePath = m.caBundleInput.Value()
	r.Options.ClientCertPath = m.clientCertInput.Value()
	r.Options.ClientKeyPath = m.clientKeyInput.Value()
	r.Query = parseParams(m.queryInput.Value())
	r.Path = parseParams(m.pathInput.Value())
	if v := m.perReqTimeout.Value(); v != "" && v != "0" {
		n := 0
		fmt.Sscanf(v, "%d", &n)
		r.Options.TimeoutSecs = n
	}
	return r
}

func parseParams(s string) []store.Param {
	var out []store.Param
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		enabled := true
		if strings.HasPrefix(line, "#") {
			enabled = false
			line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			idx = strings.Index(line, ":")
		}
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		if key == "" {
			continue
		}
		out = append(out, store.Param{
			Key:     key,
			Value:   strings.TrimSpace(line[idx+1:]),
			Enabled: enabled,
		})
	}
	return out
}

func formatParams(params []store.Param) string {
	var b strings.Builder
	for _, p := range params {
		if p.Key == "" {
			continue
		}
		if !p.Enabled {
			b.WriteString("# ")
		}
		b.WriteString(p.Key)
		b.WriteString("=")
		b.WriteString(p.Value)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m EditorModel) TestsScript() string {
	return m.testsInput.Value()
}

// BodyValue returns the current raw body text.
func (m EditorModel) BodyValue() string {
	return m.bodyInput.Value()
}

// SetBody replaces the body textarea content.
func (m EditorModel) SetBody(s string) EditorModel {
	m.bodyInput.SetValue(s)
	return m
}
