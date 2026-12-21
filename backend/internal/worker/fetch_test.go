package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Ports the Python fetch_content contract (_research_worker_v3.py,
// deep_research.py): body only on HTTP 200, "no content" otherwise, never
// an error or panic out of the helper.
func TestFetchIntakeContentSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != intakeUserAgent {
			t.Errorf("User-Agent=%q, want %q", got, intakeUserAgent)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>hello</body></html>"))
	}))
	t.Cleanup(srv.Close)

	body, ok := fetchIntakeContent(srv.URL, 5*time.Second)
	if !ok {
		t.Fatal("fetchIntakeContent returned ok=false for HTTP 200, want true")
	}
	if body == "" {
		t.Fatal("fetchIntakeContent returned empty body for HTTP 200, want content")
	}
}

func TestFetchIntakeContentNon200IsNoContent(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusForbidden} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		body, ok := fetchIntakeContent(srv.URL, 5*time.Second)
		srv.Close()
		if ok || body != "" {
			t.Fatalf("status %d: got (%q, %v), want (\"\", false)", status, body, ok)
		}
	}
}

func TestFetchIntakeContentFailuresAreNoContent(t *testing.T) {
	// Unparseable URL: no request is ever made.
	if body, ok := fetchIntakeContent("://bad-url", 5*time.Second); ok || body != "" {
		t.Fatalf("unparseable: got (%q, %v), want (\"\", false)", body, ok)
	}
	// Connection refused: httptest server closed before the fetch.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Close()
	if body, ok := fetchIntakeContent(srv.URL, 5*time.Second); ok || body != "" {
		t.Fatalf("refused: got (%q, %v), want (\"\", false)", body, ok)
	}
	// Timeout: server sleeps past the client deadline.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
	}))
	t.Cleanup(slow.Close)
	if body, ok := fetchIntakeContent(slow.URL, 50*time.Millisecond); ok || body != "" {
		t.Fatalf("timeout: got (%q, %v), want (\"\", false)", body, ok)
	}
}
