package tui

import (
	"context"
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/store"
)

func TestEscCancelsInFlightRequest(t *testing.T) {
	st, err := store.NewAt(t.TempDir())
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	m := New(st, "test")
	m.response = m.response.SetLoading(true)

	cancelled := false
	m.sendCancel = func() { cancelled = true }

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	nm := next.(Model)

	if !cancelled {
		t.Fatal("Esc did not invoke the cancel func")
	}
	if nm.sendCancel != nil {
		t.Fatal("sendCancel should be cleared after cancelling")
	}
}

func TestEscIgnoredWhenNotLoading(t *testing.T) {
	st, err := store.NewAt(t.TempDir())
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	m := New(st, "test")

	cancelled := false
	m.sendCancel = func() { cancelled = true }

	m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if cancelled {
		t.Fatal("cancel should not fire when no request is loading")
	}
}

func TestCancelledResponseShowsFriendlyStatus(t *testing.T) {
	st, err := store.NewAt(t.TempDir())
	if err != nil {
		t.Fatalf("NewAt: %v", err)
	}
	m := New(st, "test")
	m.response = m.response.SetLoading(true)

	next, _ := m.Update(responseMsg{err: fmt.Errorf("send: %w", context.Canceled)})
	nm := next.(Model)

	if nm.status != "request cancelled" {
		t.Fatalf("status = %q, want %q", nm.status, "request cancelled")
	}
	if nm.response.loading {
		t.Fatal("loading should be cleared after cancellation")
	}
	if nm.response.err != nil {
		t.Fatalf("cancelled request should not surface a raw error, got %v", nm.response.err)
	}
}
