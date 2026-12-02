package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func releaseServer(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestNewerReportsAHigherRelease(t *testing.T) {
	url := releaseServer(t, http.StatusOK, `{"tag_name":"v0.8.0"}`)
	got, err := Newer(context.Background(), url, "0.7.0")
	if err != nil || got != "0.8.0" {
		t.Fatalf("got %q, %v; want 0.8.0", got, err)
	}
}

func TestNewerIsEmptyWhenCurrentIsLatest(t *testing.T) {
	url := releaseServer(t, http.StatusOK, `{"tag_name":"v0.7.0"}`)
	got, err := Newer(context.Background(), url, "v0.7.0")
	if err != nil || got != "" {
		t.Fatalf("got %q, %v; want empty", got, err)
	}
}

func TestNewerIsEmptyWhenCurrentIsAhead(t *testing.T) {
	url := releaseServer(t, http.StatusOK, `{"tag_name":"v0.6.0"}`)
	if got, err := Newer(context.Background(), url, "0.7.0"); err != nil || got != "" {
		t.Fatalf("got %q, %v; want empty", got, err)
	}
}

func TestNewerReturnsAnErrorForNonOKStatus(t *testing.T) {
	url := releaseServer(t, http.StatusForbidden, `{"message":"rate limited"}`)
	if got, err := Newer(context.Background(), url, "0.7.0"); err == nil || got != "" {
		t.Fatalf("got %q, %v; want an error", got, err)
	}
}

func TestNewerReturnsAnErrorForMalformedJSON(t *testing.T) {
	url := releaseServer(t, http.StatusOK, `{"tag_name":`)
	if got, err := Newer(context.Background(), url, "0.7.0"); err == nil || got != "" {
		t.Fatalf("got %q, %v; want an error", got, err)
	}
}

func TestNewerReturnsAnErrorWhenCancelled(t *testing.T) {
	url := releaseServer(t, http.StatusOK, `{"tag_name":"v9.0.0"}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := Newer(ctx, url, "0.7.0"); err == nil || got != "" {
		t.Fatalf("got %q, %v; want an error", got, err)
	}
}

func TestGreaterComparesNumericParts(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.10.0", "0.9.0", true},
		{"1.0.0", "0.99.99", true},
		{"0.7.1", "0.7.0", true},
		{"0.7.0", "0.7.0", false},
		{"0.7", "0.7.0", false},
		{"0.7.0-rc1", "0.7.0", false},
		{"0.7.0", "0.6.9-rc1", true},
		{"garbage", "0.0.1", false},
	}
	for _, c := range cases {
		if got := Greater(c.a, c.b); got != c.want {
			t.Errorf("Greater(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
