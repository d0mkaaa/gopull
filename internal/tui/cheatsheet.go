package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func viewCheatsheet(w, h int) string {
	type entry struct {
		key    string
		action string
	}
	type section struct {
		title   string
		entries []entry
	}

	sections := []section{
		{
			title: "global",
			entries: []entry{
				{"ctrl+r", "send request"},
				{"ctrl+s", "save request"},
				{"alt+n", "new request"},
				{"alt+p", "command palette"},
				{"alt+b", "toggle sidebar"},
				{"alt+o", "settings"},
				{"ctrl+e", "environment manager"},
				{"alt+h", "history browser"},
				{"alt+i", "import  (.json / .http / OpenAPI)"},
				{"ctrl+x", "export collection  (Postman JSON)"},
				{"esc", "cancel request or stop stream"},
				{"alt+q", "quit"},
				{"?", "this cheatsheet"},
			},
		},
		{
			title: "editor",
			entries: []entry{
				{"[  /  ]", "switch tabs  (body headers auth tests opts)"},
				{"tab / shift+tab", "move focus between panels"},
				{"up/down / space", "cycle standard methods"},
				{"letter key", "type custom method  (PROPFIND, REPORT...)"},
				{"esc", "cancel custom method"},
				{"alt+m", "toggle body mode  (raw / form / graphql)"},
				{"alt+j", "format JSON body"},
				{"alt+c", "copy request as curl"},
				{"alt+e", "open body in external editor"},
			},
		},
		{
			title: "response",
			entries: []entry{
				{"j / k", "scroll down / up"},
				{"g / G", "jump to top / bottom"},
				{"ctrl+d / ctrl+u", "half-page down / up"},
				{"t", "toggle JSON tree view"},
				{"space", "tree: expand / collapse node"},
				{"c / e", "tree: collapse all / expand all"},
				{"{ / }", "tree: prev / next sibling"},
				{"/", "search body"},
				{"n / N", "next / prev search match"},
				{"v", "visual line select"},
				{"y", "copy body to clipboard"},
				{"w", "save body to file"},
				{"D", "diff against history"},
				{"[  /  ]", "switch tabs  (body headers tests)"},
			},
		},
		{
			title: "sidebar",
			entries: []entry{
				{"enter", "open collection or request"},
				{"r", "run all requests in collection"},
				{"n", "rename selected item"},
				{"ctrl+d", "duplicate request"},
				{"ctrl+j / ctrl+k", "move request down / up"},
				{"d  d", "delete  (press twice to confirm)"},
				{"esc", "back to collections"},
				{"tab", "move focus to editor"},
			},
		},
		{
			title: "assertions  (tests tab)",
			entries: []entry{
				{"assert status == 200", ""},
				{"assert header Content-Type == application/json", ""},
				{"assert body contains \"token\"", ""},
				{"assert jsonpath $.data.id > 0", ""},
				{"assert response_time < 500", "ms"},
				{"set TOKEN = $.data.access_token", "extract to env var"},
			},
		},
	}

	accentSt := themed(lipgloss.NewStyle().Foreground(colorAccent).Bold(true))
	mutedSt := themed(lipgloss.NewStyle().Foreground(colorMuted))
	subtleSt := themed(lipgloss.NewStyle().Foreground(colorSubtle))

	const gap = 3
	cols := max(1, min(3, (w+gap)/(cheatsheetMinColumn+gap)))
	colW := max(1, (w-gap*(cols-1))/cols)

	renderSection := func(sec section) string {
		keyW := 0
		for _, e := range sec.entries {
			if e.action != "" {
				keyW = max(keyW, lipgloss.Width(e.key))
			}
		}
		keyW = min(keyW, colW/2)
		actionW := max(1, colW-keyW-4)
		lines := []string{accentSt.Render(sec.title)}
		for _, e := range sec.entries {
			if e.action == "" {
				lines = append(lines, mutedSt.Width(colW).Render("  "+e.key))
				continue
			}
			lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top,
				"  ",
				subtleSt.Width(keyW).Render(e.key),
				"  ",
				hint.Width(actionW).Render(e.action)))
		}
		return lipgloss.JoinVertical(lipgloss.Left, lines...)
	}

	columns := make([][]string, cols)
	heights := make([]int, cols)
	for _, sec := range sections {
		block := renderSection(sec)
		shortest := 0
		for i := range heights {
			if heights[i] < heights[shortest] {
				shortest = i
			}
		}
		if len(columns[shortest]) > 0 {
			columns[shortest] = append(columns[shortest], "")
			heights[shortest]++
		}
		columns[shortest] = append(columns[shortest], block)
		heights[shortest] += lipgloss.Height(block)
	}

	rendered := make([]string, 0, cols*2)
	for i, col := range columns {
		if i > 0 {
			rendered = append(rendered, strings.Repeat(" ", gap))
		}
		rendered = append(rendered, themed(lipgloss.NewStyle().Width(colW)).Render(lipgloss.JoinVertical(lipgloss.Left, col...)))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		sidebarTitle.Render("keybindings"),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, rendered...),
		"",
		hint.Render("  any key to close"),
	)
}

const cheatsheetMinColumn = 44
