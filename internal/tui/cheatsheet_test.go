package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestCheatsheetFitsItsWidth(t *testing.T) {
	for _, w := range []int{40, 72, 100, 150} {
		out := viewCheatsheet(w, 40)
		for i, line := range strings.Split(out, "\n") {
			if lw := lipgloss.Width(line); lw > w {
				t.Fatalf("width %d: line %d is %d wide: %q", w, i, lw, line)
			}
		}
	}
}

func TestCheatsheetFitsATypicalTerminalWhenWide(t *testing.T) {
	if h := lipgloss.Height(viewCheatsheet(150, 40)); h > 34 {
		t.Fatalf("cheatsheet is %d lines tall at width 150", h)
	}
}

func TestCheatsheetWrapsDescriptionsUnderThemselves(t *testing.T) {
	out := viewCheatsheet(72, 40)
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "(") && !strings.HasPrefix(line, "  ") {
			t.Fatalf("wrapped description starts at the left edge: %q", line)
		}
	}
	if !strings.Contains(out, "cancel request or stop stream") {
		t.Fatal("cheatsheet should list esc to cancel")
	}
}

func TestPaneFrameHoldsAFullContentWidthLineWithoutWrapping(t *testing.T) {
	m, _ := newTestModel(t)
	total := 40
	line := strings.Repeat("x", m.paneContentWidth(total))
	out := paneActive.Width(m.paneStyleWidth(total)).Render(line)
	if h := lipgloss.Height(out); h != 3 {
		t.Fatalf("frame is %d lines tall, the content line wrapped", h)
	}
	if w := lipgloss.Width(out); w != total {
		t.Fatalf("frame is %d wide, want %d", w, total)
	}
}

func TestCheatsheetOverlayDoesNotWrap(t *testing.T) {
	for _, width := range []int{100, 150} {
		m, _ := newTestModel(t)
		m.width = width
		m.overlay = overlayCheatsheet
		view, ok := m.viewOverlay()
		if !ok {
			t.Fatal("cheatsheet overlay did not render")
		}
		inner := viewCheatsheet(m.paneContentWidth(m.overlayWidth(156)), m.contentHeight())
		if got, want := lipgloss.Height(view), lipgloss.Height(inner)+2; got != want {
			t.Fatalf("width %d: overlay is %d lines, want %d", width, got, want)
		}
	}
}

func TestPaneClipsLinesWiderThanThePane(t *testing.T) {
	m, _ := newTestModel(t)
	total := 30
	out := m.renderPane(pane, total, strings.Repeat("y", 80)+"\nsecond")
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[2], "second") {
		t.Fatalf("the long first line wrapped onto the second row:\n%s", out)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != total {
			t.Fatalf("line %d is %d wide, want %d", i, w, total)
		}
	}
}
