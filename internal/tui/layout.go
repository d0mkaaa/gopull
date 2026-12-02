package tui

import (
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) relayout() {
	contentH := m.contentHeight()

	sideW := m.sidebarPaneWidth()
	edW := m.editorPaneWidth()
	respW := m.responsePaneWidth()

	if m.sidebarVisible {
		m.sidebar = m.sidebar.SetSize(m.paneContentWidth(sideW), contentH)
	}
	m.editor = m.editor.setSize(m.paneContentWidth(edW), contentH)
	m.response = m.response.SetSize(m.paneContentWidth(respW), contentH)

	m.envPicker.SetSize(68, min(len(m.environments)+4, 14))
	m.envEditor = m.envEditor.SetSize(m.overlayContentWidth(82), contentH)
	m.history = m.history.SetSize(m.overlayContentWidth(112), contentH)
}

func (m Model) sidebarPaneWidth() int {
	if !m.sidebarVisible {
		return 0
	}
	avail := max(1, m.width-visiblePaneGaps(m.sidebarVisible))
	if avail < 72 {
		return max(1, min(24, avail/3))
	}
	return min(32, max(1, avail/5))
}

func (m Model) editorPaneWidth() int {
	avail := max(1, m.width-visiblePaneGaps(m.sidebarVisible))
	if m.sidebarVisible {
		avail -= m.sidebarPaneWidth()
	}
	return max(1, avail/2)
}

func (m Model) responsePaneWidth() int {
	avail := max(1, m.width-visiblePaneGaps(m.sidebarVisible))
	if m.sidebarVisible {
		avail -= m.sidebarPaneWidth()
	}
	return max(1, avail-m.editorPaneWidth())
}

const (
	paneGap          = 1
	paneChromeWidth  = 4
	paneBorderWidth  = 2
	paneChromeHeight = 2
)

func visiblePaneGaps(sidebar bool) int {
	if sidebar {
		return paneGap * 2
	}
	return paneGap
}

func (m Model) contentHeight() int {
	return max(1, m.height-2-paneChromeHeight)
}

func (m Model) paneContentWidth(total int) int {
	return max(1, total-paneChromeWidth)
}

func (m Model) paneStyleWidth(total int) int {
	return max(1, total-paneBorderWidth)
}

func (m Model) renderPane(s lipgloss.Style, totalWidth int, content string) string {
	content = lipgloss.NewStyle().MaxWidth(m.paneContentWidth(totalWidth)).Render(content)
	return s.
		Width(m.paneStyleWidth(totalWidth)).
		Height(m.contentHeight()).
		Render(content)
}

func (m Model) overlayWidth(maxTotal int) int {
	return max(1, min(maxTotal, max(1, m.width-2)))
}

func (m Model) overlayContentWidth(maxTotal int) int {
	return m.paneContentWidth(m.overlayWidth(maxTotal))
}

func (m Model) fitFrame(out string) string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(out)
}
