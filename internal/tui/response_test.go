package tui

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/d0mkaaa/gopull/internal/client"
)

func makeResponse() ResponseModel {
	return newResponse(120, 40)
}

func makeResult(code int, body string) *result {
	return buildResult(
		[]byte(body),
		http.Header{"Content-Type": []string{"application/json"}},
		http.StatusText(code),
		code,
		100*time.Millisecond,
		nil,
	)
}

func TestResponseSetResultClearsLoadingAndError(t *testing.T) {
	m := makeResponse()
	m.loading = true
	m.err = errors.New("previous error")

	m = m.SetResult(makeResult(200, `{"ok":true}`))

	if m.loading {
		t.Error("loading should be false after SetResult")
	}
	if m.err != nil {
		t.Errorf("err should be nil after SetResult, got %v", m.err)
	}
	if m.result == nil {
		t.Error("result should be set")
	}
}

func TestResponseSetResultClearsVisualMode(t *testing.T) {
	m := makeResponse()
	m.visualMode = true
	m.visualAnchor = 5

	m = m.SetResult(makeResult(200, `{}`))

	if m.visualMode {
		t.Error("visualMode should be cleared by SetResult")
	}
}

func TestResponseSetResultResetsToPreviewTab(t *testing.T) {
	m := makeResponse()
	m.tab = rtHeaders

	m = m.SetResult(makeResult(200, `{}`))

	if m.tab != rtPreview {
		t.Errorf("tab: got %v, want rtPreview", m.tab)
	}
}

func TestResponseSetResultClearsSearch(t *testing.T) {
	m := makeResponse()
	m.query = "foo"
	m.matchPositions = []int{0, 5}
	m.matchIndex = 1

	m = m.SetResult(makeResult(200, `{}`))

	if m.query != "" {
		t.Errorf("query should be cleared, got %q", m.query)
	}
	if len(m.matchPositions) != 0 {
		t.Errorf("matchPositions should be cleared, len=%d", len(m.matchPositions))
	}
}

func TestResponseSetLoadingClearsResult(t *testing.T) {
	m := makeResponse()
	m = m.SetResult(makeResult(200, `{"key":"value"}`))
	m = m.SetLoading(true)

	if !m.loading {
		t.Error("loading should be true")
	}
	if m.result != nil {
		t.Error("result should be nil after SetLoading(true)")
	}
	if m.err != nil {
		t.Error("err should be nil after SetLoading(true)")
	}
	if m.visualMode {
		t.Error("visualMode should be cleared by SetLoading")
	}
}

func TestResponseSetLoadingFalseDoesNotClearResult(t *testing.T) {
	m := makeResponse()
	m = m.SetResult(makeResult(200, `{}`))
	m = m.SetLoading(false)

	if m.result == nil {
		t.Error("SetLoading(false) should not clear an existing result")
	}
}

func TestResponseSetError(t *testing.T) {
	m := makeResponse()
	m = m.SetResult(makeResult(200, `{}`))

	sentinel := errors.New("connection refused")
	m = m.SetError(sentinel)

	if m.err != sentinel {
		t.Errorf("err: got %v, want %v", m.err, sentinel)
	}
	if m.result != nil {
		t.Error("result should be nil after SetError")
	}
	if m.loading {
		t.Error("loading should be false after SetError")
	}
	if m.visualMode {
		t.Error("visualMode should be cleared by SetError")
	}
}

func TestRenderTabsContainsAllNames(t *testing.T) {
	names := []string{"body", "headers", "tests"}
	out := renderTabs(names, 0, true)
	for _, name := range names {
		if !strings.Contains(out, name) {
			t.Errorf("renderTabs output missing %q", name)
		}
	}
}

func TestRenderTabsActiveIndexInRange(t *testing.T) {
	names := []string{"body", "headers", "tests"}
	// Rendering should not panic for any valid active index.
	for i := range names {
		out := renderTabs(names, i, true)
		if !strings.Contains(out, names[i]) {
			t.Errorf("active tab %d name %q missing from output", i, names[i])
		}
	}
}

func TestRenderTabsSingleTab(t *testing.T) {
	out := renderTabs([]string{"body"}, 0, true)
	if !strings.Contains(out, "body") {
		t.Errorf("single tab output missing name: %q", out)
	}
	if strings.Contains(out, "  ") {
		t.Errorf("single tab should have no spacer, got: %q", out)
	}
}

func TestRenderTabsActiveMarkerAndSpacerPresent(t *testing.T) {
	out := renderTabs([]string{"a", "b", "c"}, 0, true)
	if !strings.Contains(out, " a ") {
		t.Errorf("active tab should be padded, got: %q", out)
	}
	if !strings.Contains(out, " ") {
		t.Errorf("tabs should be spaced, got: %q", out)
	}
}

func TestBuildResultParsesJSONBody(t *testing.T) {
	raw := `{"name":"Alice","age":30}`
	r := makeResult(200, raw)

	if r.code != 200 {
		t.Errorf("code: got %d, want 200", r.code)
	}
	if r.size != len(raw) {
		t.Errorf("size: got %d, want %d", r.size, len(raw))
	}
	if !strings.Contains(r.plainBody, "Alice") {
		t.Errorf("plainBody should contain 'Alice': %q", r.plainBody)
	}
}

func TestBuildResultSetsElapsed(t *testing.T) {
	r := makeResult(200, `{}`)
	if r.elapsed != 100*time.Millisecond {
		t.Errorf("elapsed: got %v, want 100ms", r.elapsed)
	}
}

func TestBuildResultTrimsMIMEParams(t *testing.T) {
	r := buildResult(
		[]byte(`{}`),
		http.Header{"Content-Type": []string{"application/json; charset=utf-8"}},
		"200 OK", 200,
		0,
		nil,
	)
	if r.contentType != "application/json" {
		t.Errorf("contentType: got %q, want %q", r.contentType, "application/json")
	}
}

func TestBuildResultNon200Code(t *testing.T) {
	r := makeResult(404, `{"error":"not found"}`)
	if r.code != 404 {
		t.Errorf("code: got %d, want 404", r.code)
	}
	if !strings.Contains(r.plainBody, "not found") {
		t.Errorf("plainBody should contain error: %q", r.plainBody)
	}
}

func TestResponsePreviewSummarizesJSON(t *testing.T) {
	m := makeResponse()
	m = m.SetResult(makeResult(200, `{"data":[{"id":1}],"meta":{"page":1}}`))

	out := m.previewPlain()
	for _, want := range []string{"response preview", "json", "object, 2 keys", "data", "meta"} {
		if !strings.Contains(out, want) {
			t.Fatalf("preview missing %q:\n%s", want, out)
		}
	}
}

func TestResponsePreviewExtractsHTMLText(t *testing.T) {
	r := buildResult(
		[]byte(`<html><head><title>Hello</title></head><body><h1>Welcome</h1><p>Readable text.</p></body></html>`),
		http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		"200 OK",
		200,
		12*time.Millisecond,
		nil,
	)
	m := makeResponse().SetResult(r)

	out := m.previewPlain()
	for _, want := range []string{"html", "Hello", "Welcome", "Readable text."} {
		if !strings.Contains(out, want) {
			t.Fatalf("preview missing %q:\n%s", want, out)
		}
	}
}

func TestTimingWaitExcludesRedirectTime(t *testing.T) {
	tm := &client.Timing{
		Redirect: 300 * time.Millisecond,
		DNS:      10 * time.Millisecond,
		TTFB:     350 * time.Millisecond,
		Total:    360 * time.Millisecond,
	}
	out := strings.Join(timingLines(tm, 80, true), "\n")
	if !strings.Contains(out, "redirect") || !strings.Contains(out, "300ms") {
		t.Fatalf("redirect phase missing:\n%s", out)
	}
	if !strings.Contains(out, "wait") || !strings.Contains(out, "40ms") {
		t.Fatalf("wait should be 40ms after removing redirect and dns:\n%s", out)
	}
}

func TestWrapTextIgnoresColorCodesWhenMeasuring(t *testing.T) {
	line := highlight([]byte(`{"name": "Ada Example", "active": true}`), "application/json")
	if strings.Contains(line, "\n") {
		t.Fatalf("highlighted sample unexpectedly spans lines: %q", line)
	}
	if got := wrapText(line, 60); strings.Count(got, "\n") != 0 {
		t.Fatalf("a 39-column highlighted line wrapped at width 60:\n%s", got)
	}
}

func TestWrapTextKeepsIndentationOnWrappedLines(t *testing.T) {
	got := wrapText(`    "description": "one two three four five six"`, 30)
	for _, line := range strings.Split(got, "\n") {
		if !strings.HasPrefix(line, "    ") {
			t.Fatalf("wrapped line lost its indent: %q\nfull:\n%s", line, got)
		}
		if lipgloss.Width(line) > 30 {
			t.Fatalf("line wider than 30: %q", line)
		}
	}
}
