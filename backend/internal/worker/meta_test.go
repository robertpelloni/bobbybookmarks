package main

import (
	"strings"
	"testing"
)

// Ports the Python extract_gh_meta / extract_reddit_context contract
// (_research_worker_v3.py): owner+repo from the URL, class-patterned HTML
// fields, false on empty input, reddit slug de-underscored. The helpers
// stay hermetic: no I/O, no queue writes.
func TestExtractGitHubMetaURLOnly(t *testing.T) {
	meta, ok := extractGitHubMeta("https://github.com/owner/repo", "")
	if !ok {
		t.Fatal("want ok for a github owner/repo URL")
	}
	if meta.Owner != "owner" || meta.Repo != "repo" {
		t.Fatalf("want owner/repo, got %+v", meta)
	}
	if meta.Desc != "" || meta.Topics != "" || meta.Stars != "" || meta.Language != "" {
		t.Fatalf("want no HTML fields from empty html, got %+v", meta)
	}
}

func TestExtractGitHubMetaRepoStopsAtQuery(t *testing.T) {
	meta, ok := extractGitHubMeta("https://github.com/owner/repo?tab=stars", "")
	if !ok || meta.Repo != "repo" {
		t.Fatalf("want repo without query suffix, got %+v ok=%v", meta, ok)
	}
}

func TestExtractGitHubMetaEmpty(t *testing.T) {
	for _, url := range []string{"", "https://example.com/x", "http://github.com/owner/repo"} {
		if _, ok := extractGitHubMeta(url, ""); ok {
			t.Fatalf("extractGitHubMeta(%q, empty) = ok, want false (mirrors Python literal https match)", url)
		}
	}
}

func TestExtractGitHubMetaHTMLFields(t *testing.T) {
	html := `<html><body>` +
		`<p class="RepositoryDescription">A handy tool</p>` +
		`<a class="topic-tag">go</a><a class="topic-tag">cli</a>` +
		`<span class="stargazers">1.2k</span>` +
		`<span class="programming-language">Go</span>` +
		`</body></html>`
	meta, ok := extractGitHubMeta("https://example.com/not-github", html)
	if !ok {
		t.Fatal("want ok when HTML fields match")
	}
	if meta.Owner != "" || meta.Repo != "" {
		t.Fatalf("want no owner/repo for non-github URL, got %+v", meta)
	}
	if meta.Desc != "A handy tool" {
		t.Fatalf("want desc, got %q", meta.Desc)
	}
	if meta.Topics != "go, cli" {
		t.Fatalf("want joined topics, got %q", meta.Topics)
	}
	if meta.Stars != "1.2k" {
		t.Fatalf("want stars, got %q", meta.Stars)
	}
	if meta.Language != "Go" {
		t.Fatalf("want language, got %q", meta.Language)
	}
}

func TestExtractGitHubMetaCaps(t *testing.T) {
	desc := strings.Repeat("d", ghDescMaxChars+50)
	var sb strings.Builder
	sb.WriteString(`<p class="about">` + desc + `</p>`)
	for i := 0; i < ghTopicsMaxTags+5; i++ {
		sb.WriteString(`<a class="topic-tag">t</a>`)
	}
	meta, ok := extractGitHubMeta("", sb.String())
	if !ok {
		t.Fatal("want ok when HTML fields match")
	}
	if len([]rune(meta.Desc)) != ghDescMaxChars {
		t.Fatalf("want desc capped at %d runes, got %d", ghDescMaxChars, len([]rune(meta.Desc)))
	}
	if got := strings.Count(meta.Topics, ", ") + 1; got != ghTopicsMaxTags {
		t.Fatalf("want %d topics joined, got %d (%q)", ghTopicsMaxTags, got, meta.Topics)
	}
}

func TestExtractRedditContext(t *testing.T) {
	ctx, ok := extractRedditContext("https://www.reddit.com/r/golang/comments/abc123/some_post_title/")
	if !ok {
		t.Fatal("want ok for a reddit comments URL")
	}
	if ctx.Subreddit != "golang" {
		t.Fatalf("want subreddit golang, got %q", ctx.Subreddit)
	}
	if ctx.PostSlug != "some post title" {
		t.Fatalf("want de-underscored slug, got %q", ctx.PostSlug)
	}
}

func TestExtractRedditContextEmpty(t *testing.T) {
	for _, url := range []string{
		"",
		"https://example.com/r/golang/comments/abc/slug",
		"https://www.reddit.com/r/golang/",
		"https://www.reddit.com/r/golang/comments/abc123/",
	} {
		if _, ok := extractRedditContext(url); ok {
			t.Fatalf("extractRedditContext(%q) = ok, want false (mirrors Python None)", url)
		}
	}
}

// Ports the "Determine page title" step (_research_worker_v3.py:603-612):
// first <title> text stripped and capped, "" when absent (mirrors the
// Python ” default plus try/except). Hermetic: no I/O, no queue writes.
func TestExtractPageTitleBasic(t *testing.T) {
	got := extractPageTitle(`<html><head><title>  A handy tool  </title></head><body>x</body></html>`)
	if got != "A handy tool" {
		t.Fatalf("want stripped title, got %q", got)
	}
}

func TestExtractPageTitleMissing(t *testing.T) {
	for _, html := range []string{"", "<html><body>no title here</body></html>", "<html><head></head></html>"} {
		if got := extractPageTitle(html); got != "" {
			t.Fatalf("extractPageTitle(%q) = %q, want empty (mirrors Python '' default)", html, got)
		}
	}
}

func TestExtractPageTitleFirstAndCaseInsensitive(t *testing.T) {
	got := extractPageTitle(`<HTML><HEAD><TITLE>First</TITLE><title>Second</title></HEAD></HTML>`)
	if got != "First" {
		t.Fatalf("want first title element (mirrors soup.find), got %q", got)
	}
}

func TestExtractPageTitleCaps(t *testing.T) {
	long := strings.Repeat("t", pageTitleMaxChars+50)
	got := extractPageTitle(`<title>` + long + `</title>`)
	if len([]rune(got)) != pageTitleMaxChars {
		t.Fatalf("want title capped at %d runes, got %d", pageTitleMaxChars, len([]rune(got)))
	}
}
