package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/store"
)

func sseServer(t *testing.T, events int, gap time.Duration) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for i := range events {
			fmt.Fprintf(w, "data: %d\n\n", i)
			flusher.Flush()
			select {
			case <-time.After(gap):
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func runUntil[T tea.Msg](t *testing.T, cmd tea.Cmd) T {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case T:
			return msg
		case tea.BatchMsg:
			queue = append(queue, msg...)
		}
	}
	var zero T
	t.Fatalf("command never produced %T", zero)
	return zero
}

func sendModel(t *testing.T, url string) Model {
	t.Helper()
	st, err := store.NewAt(t.TempDir())
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	m := New(st, "test")
	m.editor = m.editor.Load(&store.Request{Method: "GET", URL: url}, "")
	return m
}

func TestStreamingResponseKeepsReadingAfterHeadersArrive(t *testing.T) {
	m := sendModel(t, sseServer(t, 3, 20*time.Millisecond))

	next, cmd := m.doSend()
	m = next.(Model)
	ready := runUntil[streamReadyMsg](t, cmd)
	next, cmd = m.Update(ready)
	m = next.(Model)

	var lines int
	for {
		msg := cmd()
		next, cmd = m.Update(msg)
		m = next.(Model)
		if _, done := msg.(streamDoneMsg); done {
			break
		}
		lines++
	}
	if got := string(m.response.result.body); got != "data: 0\n\ndata: 1\n\ndata: 2\n\n" {
		t.Fatalf("stream body = %q after %d lines", got, lines)
	}
	if m.sendCancel != nil {
		t.Fatal("sendCancel should be released when the stream ends")
	}
}

func TestEscStopsAnActiveStream(t *testing.T) {
	m := sendModel(t, sseServer(t, 1000, 10*time.Millisecond))

	next, cmd := m.doSend()
	m = next.(Model)
	ready := runUntil[streamReadyMsg](t, cmd)
	next, _ = m.Update(ready)
	m = next.(Model)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.activeStream != nil || m.sendCancel != nil {
		t.Fatal("esc should close the stream and release its context")
	}
}

func TestTimeoutIsReportedAsAnErrorNotACancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	m := sendModel(t, srv.URL)
	m.timeout = 50 * time.Millisecond

	next, cmd := m.doSend()
	m = next.(Model)
	next, _ = m.Update(runUntil[responseMsg](t, cmd))
	m = next.(Model)

	if m.status == "request cancelled" {
		t.Fatal("a timeout must not be reported as a cancellation")
	}
	if m.response.err == nil || !strings.Contains(m.response.err.Error(), "no response within 50ms") {
		t.Fatalf("response error = %v, want a timeout", m.response.err)
	}
}

func TestStreamThatArrivesAfterEscIsClosed(t *testing.T) {
	m := sendModel(t, sseServer(t, 1000, 10*time.Millisecond))

	next, cmd := m.doSend()
	m = next.(Model)
	ready := runUntil[streamReadyMsg](t, cmd)
	m = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	next, _ = m.Update(ready)
	m = next.(Model)

	if m.activeStream != nil || m.response.loading || m.status != "request cancelled" {
		t.Fatalf("stream should be dropped after esc: stream=%v loading=%v status=%q", m.activeStream, m.response.loading, m.status)
	}
}

func TestEscCancelsALoadingRequestEvenWithAResponseSearchSet(t *testing.T) {
	m := sendModel(t, "http://127.0.0.1:1")
	m = m.focusPanel(rfResponse)
	m.response.query = "token"
	m.response = m.response.SetLoading(true)
	cancelled := false
	m.sendCancel = func() { cancelled = true }

	m = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})

	if !cancelled {
		t.Fatal("esc should cancel the request before clearing the search")
	}
}
