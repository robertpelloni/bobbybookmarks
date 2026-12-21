package main

import (
	"io"
	"net/http"
	"strings"
	"time"
)

// intakeUserAgent mirrors the browser User-Agent sent by
// _research_worker_v3.py fetch_content / deep_research.py fetch_content.
const intakeUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"

// defaultFetchTimeout mirrors the 15s timeout of _research_worker_v3.py
// fetch_content (deep_research.py uses 10s; callers needing that pass it
// explicitly).
const defaultFetchTimeout = 15 * time.Second

// fetchIntakeContent is a pure-I/O port of Python fetch_content
// (_research_worker_v3.py / deep_research.py): GET rawURL with a browser
// User-Agent, following redirects, and return the body only on HTTP 200.
// Any failure (unparseable URL, network error, non-200 status, unreadable
// body) returns ("", false) so callers treat it as "no content" exactly as
// the Python workers treat a None return. A non-positive timeout selects
// defaultFetchTimeout. It performs no queue writes.
func fetchIntakeContent(rawURL string, timeout time.Duration) (string, bool) {
	if timeout <= 0 {
		timeout = defaultFetchTimeout
	}
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", intakeUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", false
	}
	return string(body), true
}
