package cli

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d0mkaaa/gopull/internal/store"
)

func TestRunOneRetriesUntilSuccess(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	req := store.Request{Method: "GET", URL: srv.URL}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{max: 3})

	if row.Attempts != 3 {
		t.Fatalf("attempts = %d, want 3", row.Attempts)
	}
	if row.Status != http.StatusOK {
		t.Fatalf("status = %d, want 200", row.Status)
	}
}

func TestRunOneStopsAfterRetryBudget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	req := store.Request{Method: "GET", URL: srv.URL}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{max: 2})

	if row.Attempts != 3 {
		t.Fatalf("attempts = %d, want 3", row.Attempts)
	}
	if row.Status != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", row.Status)
	}
}

func TestRunOneDoesNotRetryClientError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	req := store.Request{Method: "GET", URL: srv.URL}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{max: 3})

	if row.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (4xx must not retry)", row.Attempts)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("server hit %d times, want 1", got)
	}
}

func TestRunOneNoRetryByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	req := store.Request{Method: "GET", URL: srv.URL}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{})

	if row.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1 with retries=0", row.Attempts)
	}
}

func TestRunOneDoesNotRetryPOSTAfterServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	req := store.Request{Method: "POST", URL: srv.URL, Body: store.Body{Mode: "raw", Raw: `{"name":"ada"}`}}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{max: 3})

	if row.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1 for POST", row.Attempts)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("server hit %d times, want 1", got)
	}
}

func TestRunOneRetriesPUTAfterServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	req := store.Request{Method: "put", URL: srv.URL}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 5*time.Second, retryPolicy{max: 3})

	if row.Attempts != 2 || row.Status != http.StatusNoContent {
		t.Fatalf("attempts = %d status = %d, want 2 and 204", row.Attempts, row.Status)
	}
}

func TestRunOneRetriesTransportErrorsForGET(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	req := store.Request{Method: "GET", URL: url}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 2*time.Second, retryPolicy{max: 2})

	if row.Attempts != 3 || row.Error == "" {
		t.Fatalf("attempts = %d error = %q, want 3 attempts and an error", row.Attempts, row.Error)
	}
}

func TestRunOneDoesNotRetryAMissingBodyFile(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
	}))
	defer srv.Close()

	req := store.Request{Method: "PUT", URL: srv.URL, Body: store.Body{Mode: "file", Raw: "/nonexistent/fictional-body.json"}}
	row := runOne(req, 1, store.ResolvedEnvironment{}, nil, nil, 2*time.Second, retryPolicy{max: 3, delay: time.Second})

	if row.Attempts != 1 || row.Error == "" {
		t.Fatalf("attempts = %d error = %q, want 1 attempt and an error", row.Attempts, row.Error)
	}
	if got := atomic.LoadInt32(&calls); got != 0 {
		t.Fatalf("server hit %d times, want 0", got)
	}
}
