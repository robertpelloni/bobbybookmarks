package main

import (
	"strings"
	"testing"
)

// Ports the Python extract_fit_markdown contract
// (_research_worker_v3.py): noise stripped, main content preferred,
// blank-line collapsed, 150-line / 3000-char caps, never an error.
func TestExtractFitMarkdownEmpty(t *testing.T) {
	for _, html := range []string{"", "   \n  "} {
		if got := extractFitMarkdown(html); got != "" {
			t.Fatalf("extractFitMarkdown(%q) = %q, want empty", html, got)
		}
	}
}

func TestExtractFitMarkdownStripsNoise(t *testing.T) {
	html := `<html><head><style>.x{color:red}</style><script>var x = 1;</script></head>` +
		`<body><nav>nav links</nav><header>site header</header>` +
		`<p>Real content here</p><aside>ad box</aside><footer>foot links</footer></body></html>`
	got := extractFitMarkdown(html)
	if !strings.Contains(got, "Real content here") {
		t.Fatalf("want visible content kept, got %q", got)
	}
	for _, noise := range []string{"var x = 1", "nav links", "site header", "ad box", "foot links", "color:red"} {
		if strings.Contains(got, noise) {
			t.Fatalf("want noise %q stripped, got %q", noise, got)
		}
	}
	if strings.ContainsAny(got, "<>") {
		t.Fatalf("want tags stripped, got %q", got)
	}
}

func TestExtractFitMarkdownPrefersMain(t *testing.T) {
	html := `<html><body><div>Outside boilerplate blurb</div>` +
		`<main><p>Inside main story</p></main></body></html>`
	got := extractFitMarkdown(html)
	if !strings.Contains(got, "Inside main story") {
		t.Fatalf("want main content kept, got %q", got)
	}
	if strings.Contains(got, "Outside boilerplate") {
		t.Fatalf("want outside-main content dropped, got %q", got)
	}
}

func TestExtractFitMarkdownArticleAndRoleMainFallback(t *testing.T) {
	article := `<html><body><div>Chrome</div><article><p>Article body</p></article></body></html>`
	if got := extractFitMarkdown(article); !strings.Contains(got, "Article body") || strings.Contains(got, "Chrome") {
		t.Fatalf("article fallback wrong, got %q", got)
	}
	role := `<html><body><div>Chrome</div><div role="main"><p>Role body</p></div></body></html>`
	if got := extractFitMarkdown(role); !strings.Contains(got, "Role body") || strings.Contains(got, "Chrome") {
		t.Fatalf("role=main fallback wrong, got %q", got)
	}
}

func TestExtractFitMarkdownStripsClassNoise(t *testing.T) {
	html := `<html><body><div class="sidebar">side links</div><p>Keep me</p>` +
		`<div class="comments">user chatter</div></body></html>`
	got := extractFitMarkdown(html)
	if !strings.Contains(got, "Keep me") {
		t.Fatalf("want kept content, got %q", got)
	}
	for _, noise := range []string{"side links", "user chatter"} {
		if strings.Contains(got, noise) {
			t.Fatalf("want class noise %q stripped, got %q", noise, got)
		}
	}
}

func TestExtractFitMarkdownCaps(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("<p>line content number here</p>")
	}
	if got := extractFitMarkdown(sb.String()); strings.Count(got, "\n")+1 > fitMaxLines {
		t.Fatalf("want at most %d lines, got %d", fitMaxLines, strings.Count(got, "\n")+1)
	}
	long := "<p>" + strings.Repeat("x", fitMaxChars+500) + "</p>"
	if got := extractFitMarkdown(long); len([]rune(got)) > fitMaxChars {
		t.Fatalf("want at most %d chars, got %d", fitMaxChars, len([]rune(got)))
	}
}
