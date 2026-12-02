package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) View() string {
	if m.width == 0 {
		return "loading..."
	}

	var out string
	overlayView, hasOverlay := m.viewOverlay()
	switch {
	case m.overlay == overlayWelcome:
		out = viewWelcome(m.welcomeStep, m.width, m.height)
	case hasOverlay:
		out = m.withPinnedHint(m.placeOverlay(overlayView))
	default:
		out = m.withPinnedHint(m.viewPanes())
	}
	out = m.fitFrame(out)

	// OSC 11 sets the terminal's actual default background color so that
	// ANSI resets (ESC[0m) inside syntax-highlighted content reset to our
	// theme color instead of the terminal's native one.  Every frame we
	// re-assert it so theme switches take effect immediately.
	if colorBg != "" {
		out = "\033]11;" + string(colorBg) + "\007" + out
	}
	return out
}

func (m Model) viewPanes() string {
	paneStyle := func(p rootFocus) lipgloss.Style {
		if m.focus == p {
			return paneActive
		}
		return pane
	}
	var panes []string
	if m.sidebarVisible {
		panes = append(panes,
			m.renderPane(paneStyle(rfSidebar), m.sidebarPaneWidth(), m.sidebar.View()),
			themedSpace(paneGap))
	}
	panes = append(panes,
		m.renderPane(paneStyle(rfEditor), m.editorPaneWidth(), m.editor.View()),
		themedSpace(paneGap),
		m.renderPane(paneStyle(rfResponse), m.responsePaneWidth(), m.response.View()))
	return lipgloss.JoinHorizontal(lipgloss.Top, panes...)
}

func (m Model) withPinnedHint(body string) string {
	body = lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(max(1, m.height-2)).
		Render(body)
	return lipgloss.JoinVertical(lipgloss.Left, body, m.viewHint())
}

// placeOverlay centers an overlay panel within the content area (height-2)
// so there is always room for the hint bar below.
//
// When a background color is set we manually build each line of the backdrop
// rather than relying on lipgloss.WithWhitespaceBackground, which does not
// paint cells that already have an ANSI reset from syntax highlighting.
func (m Model) placeOverlay(overlay string) string {
	if colorBg == "" {
		return lipgloss.Place(m.width, max(1, m.height-2),
			lipgloss.Center, lipgloss.Center, overlay)
	}

	bgStyle := lipgloss.NewStyle().Background(colorBg)
	bgLine := bgStyle.Render(strings.Repeat(" ", m.width))

	overlayLines := strings.Split(overlay, "\n")
	oh := len(overlayLines)
	ow := lipgloss.Width(overlay)

	totalH := max(1, m.height-2)
	topPad := (totalH - oh) / 2
	if topPad < 0 {
		topPad = 0
	}
	leftPad := (m.width - ow) / 2
	if leftPad < 0 {
		leftPad = 0
	}

	rows := make([]string, totalH)
	for i := range rows {
		oi := i - topPad
		if oi < 0 || oi >= len(overlayLines) {
			rows[i] = bgLine
			continue
		}
		line := overlayLines[oi]
		lw := lipgloss.Width(line)
		rpad := m.width - leftPad - lw
		if rpad < 0 {
			rpad = 0
		}
		rows[i] = bgStyle.Render(strings.Repeat(" ", leftPad)) +
			line +
			bgStyle.Render(strings.Repeat(" ", rpad))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewHint() string {
	envLabel := "no env"
	if m.activeEnvName != "" {
		envLabel = m.activeEnvName
	}
	env := envBadge.Render(envLabel)

	// context breadcrumb: collection / request name
	var breadcrumb string
	if name := m.editor.requestName; name != "" {
		breadcrumb = statusBar.Render("  " + name)
	}

	// plugin indicator
	var pluginIndicator string
	if m.pluginInfo != "" {
		pluginIndicator = lipgloss.NewStyle().Foreground(colorMuted).Render("  " + m.pluginInfo)
	}

	left := env + breadcrumb + pluginIndicator

	var midRaw string
	midStyle := statusBar
	if m.status != "" {
		midRaw = m.status
		midStyle = hint
	} else {
		switch m.focus {
		case rfSidebar:
			if m.sidebar.PendingDelete() {
				midRaw = "d again to confirm   esc cancel"
				midStyle = statusErr
			} else if m.sidebar.InReqsMode() {
				midRaw = "up/down navigate   enter open   n rename   ctrl+d duplicate   ctrl+j/k move   d delete   esc back"
			} else {
				midRaw = "up/down navigate   enter open   r run   n rename   d delete   tab next"
			}
		case rfEditor:
			midRaw = "ctrl+r send   ctrl+s save   alt+/ complete   alt+j format   alt+m body mode   [/] tabs"
		case rfResponse:
			switch {
			case m.response.InVisualMode():
				midRaw = "j/k extend   y copy   esc cancel"
			case m.response.InTreeMode():
				midRaw = "j/k navigate   space toggle   c collapse   e expand   {/} sibling   t exit"
			case m.response.HasJSONTree():
				midRaw = "j/k scroll   / search   t tree   y copy   w save   D diff   [/] tabs"
			default:
				midRaw = "j/k scroll   / search   y copy   w save   D diff   [/] tabs"
			}
		}
	}

	versionRaw := "v" + m.version
	if m.updateAvailable != "" {
		versionRaw = "v" + m.version + " -> v" + m.updateAvailable + " available"
	}
	rightRaw := "alt+p palette  ctrl+e env  alt+h history  alt+l plugins  alt+o settings  alt+q quit"
	switch {
	case m.width < 92:
		rightRaw = "alt+p palette  alt+q quit"
	case m.width < 126:
		rightRaw = "alt+p palette  ctrl+e env  alt+h history  alt+q quit"
	}

	rightWidth := max(0, m.width-lipgloss.Width(left)-8)
	right := statusBar.Render(clipText(rightRaw, rightWidth))
	if rightWidth > 10 {
		right += "  " + statusBar.Render(clipText(versionRaw, max(0, rightWidth-lipgloss.Width(right)-2)))
	}

	midWidth := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if midWidth < 0 {
		midWidth = 0
	}
	mid := ""
	if midWidth >= 18 {
		mid = midStyle.Render(clipText(midRaw, midWidth))
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(mid) - lipgloss.Width(right) - 2
	if gap < 1 {
		gap = 1
	}
	bar := left + themedSpace(2) + mid + themedSpace(gap) + right
	sep := mutedRule(m.width)
	return sep + "\n" + bar
}
