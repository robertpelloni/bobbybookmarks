package main

import (
	"strings"
	"testing"
)

// The prompt carries the URL, the taxonomy, and the JSON-only instruction;
// the page content is capped like the Python fit_text[:2000] slice.
func TestBuildIntakePromptBareURL(t *testing.T) {
	p := buildIntakePrompt("https://example.com/tool", "", gitHubMeta{}, false, redditContext{}, false, "")
	if !strings.Contains(p, "URL: https://example.com/tool") {
		t.Fatalf("want URL line, got:\n%s", p)
	}
	if !strings.Contains(p, "Agent Orchestration & Workflow") || !strings.Contains(p, "Security & Red Teaming") {
		t.Fatalf("want full taxonomy, got:\n%s", p)
	}
	if !strings.Contains(p, "Return ONLY the JSON object") {
		t.Fatalf("want JSON-only instruction, got:\n%s", p)
	}
	if strings.Contains(p, "Page content:") {
		t.Fatalf("want no page-content section for empty fit text, got:\n%s", p)
	}
	if strings.Contains(p, "Existing description:") {
		t.Fatalf("want no existing-description line, got:\n%s", p)
	}
}

func TestBuildIntakePromptContextLines(t *testing.T) {
	gh := gitHubMeta{Owner: "robert", Repo: "example", Desc: "Does things", Topics: "go, llm", Language: "Go"}
	rc := redditContext{Subreddit: "LocalLLaMA", PostSlug: "my cool post"}
	p := buildIntakePrompt("https://github.com/robert/example", strings.Repeat("x", 100),
		gh, true, rc, true, "A prior one-liner")
	for _, want := range []string{
		"GitHub: robert/example",
		"About: Does things",
		"Topics: go, llm",
		"Language: Go",
		"Subreddit: r/LocalLLaMA",
		"Post: my cool post",
		"Existing description: A prior one-liner",
		"Page content:",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("want %q, got:\n%s", want, p)
		}
	}
}

func TestBuildIntakePromptCapsAndGates(t *testing.T) {
	// Short fit text (<=50 runes) and stub descriptions (<=5 runes) stay out.
	p := buildIntakePrompt("https://example.com/a", "tiny", gitHubMeta{}, false, redditContext{}, false, "tiny")
	if strings.Contains(p, "Page content:") {
		t.Fatalf("want short fit text omitted, got:\n%s", p)
	}
	if strings.Contains(p, "Existing description:") {
		t.Fatalf("want stub description omitted, got:\n%s", p)
	}
	// Long fit text is capped at 2000 runes in the prompt.
	long := strings.Repeat("y", 2500)
	p = buildIntakePrompt("https://example.com/a", long, gitHubMeta{}, false, redditContext{}, false, "")
	after := p[strings.Index(p, "Page content:\n")+len("Page content:\n"):]
	if got := len([]rune(after[:strings.Index(after, "\n\nReturn ONLY")])); got > 2000 {
		t.Fatalf("want page content capped at 2000 runes, got %d", got)
	}
}

func TestParseIntakeResponseDirectJSON(t *testing.T) {
	raw := `{"CATEGORY": "Search & Discovery", "SHORT_DESCRIPTION": "Finds things fast.", "LONG_DESCRIPTION": "Two sentences here.", "MAIN_FEATURES": "a, b, c", "INNOVATION_SCORE": 7, "TAGS": "search, go"}`
	m, ok := parseIntakeResponse(raw)
	if !ok {
		t.Fatalf("want direct JSON accepted")
	}
	if m["CATEGORY"] != "Search & Discovery" || m["INNOVATION_SCORE"] != "7" {
		t.Fatalf("want fields decoded, got %v", m)
	}
}

func TestParseIntakeResponseCodeBlock(t *testing.T) {
	raw := "Here you go:\n```json\n" +
		`{"CATEGORY": "Guides & Industry Trends", "SHORT_DESCRIPTION": "A fine guide.", "LONG_DESCRIPTION": "Longer text here.", "TAGS": "guide"}` +
		"\n```"
	m, ok := parseIntakeResponse(raw)
	if !ok || m["CATEGORY"] != "Guides & Industry Trends" {
		t.Fatalf("want fenced JSON accepted, got %v %v", m, ok)
	}
}

func TestParseIntakeResponseKeyValueFallback(t *testing.T) {
	raw := `CATEGORY: "Coding Tools & IDEs"` + "\n" +
		`SHORT_DESCRIPTION: "Edits code."` + "\n" +
		`LONG_DESCRIPTION: "A longer story about editing."`
	m, ok := parseIntakeResponse(raw)
	if !ok || m["CATEGORY"] != "Coding Tools & IDEs" {
		t.Fatalf("want bare key-value fallback accepted, got %v %v", m, ok)
	}
}

func TestParseIntakeResponseRejectsThin(t *testing.T) {
	for _, raw := range []string{"", "   ", "nothing useful here",
		`{"CATEGORY": "Search & Discovery", "TAGS": "x"}`} {
		if m, ok := parseIntakeResponse(raw); ok {
			t.Fatalf("want %q rejected, got %v", raw, m)
		}
	}
}
