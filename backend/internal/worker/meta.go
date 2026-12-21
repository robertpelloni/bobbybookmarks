package main

import (
	"regexp"
	"strings"
)

// GitHub / Reddit context patterns for the intake metadata helpers,
// mirroring _research_worker_v3.py (the active intake worker).
var (
	// Matches Python re.match(r'https://github\.com/([^/]+)/([^/?#]+)', url):
	// anchored at the start, literal lowercase https, repo stops at / ? #.
	ghOwnerRepoRe = regexp.MustCompile(`^https://github\.com/([^/]+)/([^/?#]+)`)

	// Matches Python re.search(r'reddit\.com/r/([^/]+)/comments/([^/]+)/([^/?]+)', url):
	// unanchored; slug stops at / or ? (a # fragment stays in the slug).
	redditCommentsRe = regexp.MustCompile(`reddit\.com/r/([^/]+)/comments/([^/]+)/([^/?]+)`)

	classAttrRe = regexp.MustCompile(`(?is)<[a-zA-Z][a-zA-Z0-9]*\b[^>]*\bclass\s*=\s*("[^"]*"|'[^']*')[^>]*>(.*?)</[a-zA-Z][a-zA-Z0-9]*\s*>`)
	htmlTagRe   = regexp.MustCompile(`(?s)<[^>]*>`)

	// Matches Python BeautifulSoup soup.find('title'): first <title>
	// element, inner content captured for text extraction.
	pageTitleRe = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title\s*>`)
)

// ghDescMaxChars mirrors Python extract_gh_meta's about-text cap:
// get_text(strip=True)[:200] counts characters, so the cap counts runes.
const (
	ghDescMaxChars  = 200
	ghTopicsMaxTags = 10
)

// pageTitleMaxChars mirrors Python's page_title slice:
// title_tag.get_text(strip=True)[:200] counts characters, so the cap
// counts runes.
const pageTitleMaxChars = 200

// gitHubMeta mirrors the extract_gh_meta dict (_research_worker_v3.py):
// owner/repo from the URL plus description, topics, stars, and language
// scraped from the page HTML. Empty strings mean "not found", exactly as
// missing dict keys do in Python.
type gitHubMeta struct {
	Owner    string
	Repo     string
	Desc     string
	Topics   string
	Stars    string
	Language string
}

// redditContext mirrors the extract_reddit_context dict
// (_research_worker_v3.py): subreddit plus the de-underscored post slug.
type redditContext struct {
	Subreddit string
	PostSlug  string
}

// textOfFirstClassMatch returns the stripped inner text of the first element
// whose class attribute contains a case-insensitive match of classPattern,
// mirroring BeautifulSoup find(attrs={'class': re.compile(...)}) plus
// get_text(strip=True) (text nodes stripped individually and joined with
// no separator). It reports false when nothing matches.
func textOfFirstClassMatch(html, classPattern string) (string, bool) {
	classRe := regexp.MustCompile(`(?i)` + classPattern)
	for _, m := range classAttrRe.FindAllStringSubmatch(html, -1) {
		attr := strings.Trim(m[1], `"'`)
		if !classRe.MatchString(attr) {
			continue
		}
		if text := joinTextNodes(m[2]); text != "" {
			return text, true
		}
	}
	return "", false
}

// textsOfClassMatches returns the stripped inner text of every element whose
// class attribute matches, mirroring find_all(attrs={'class': ...}).
func textsOfClassMatches(html, classPattern string) []string {
	var out []string
	classRe := regexp.MustCompile(`(?i)` + classPattern)
	for _, m := range classAttrRe.FindAllStringSubmatch(html, -1) {
		attr := strings.Trim(m[1], `"'`)
		if !classRe.MatchString(attr) {
			continue
		}
		if text := joinTextNodes(m[2]); text != "" {
			out = append(out, text)
		}
	}
	return out
}

// joinTextNodes strips tags and joins the surviving text nodes with no
// separator after trimming each, mirroring get_text(strip=True).
func joinTextNodes(fragment string) string {
	const sep = "\x00"
	parts := strings.Split(htmlTagRe.ReplaceAllString(fragment, sep), sep)
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return strings.Join(parts, "")
}

// truncateRunes caps s at n runes, mirroring a Python [:n] character slice.
func truncateRunes(s string, n int) string {
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// extractGitHubMeta is a stdlib-only port of Python extract_gh_meta
// (_research_worker_v3.py): owner/repo from a literal
// https://github.com/owner/repo URL prefix, plus description, topics
// (first 10, comma-joined), stars, and language from class-patterned HTML.
// It returns false when nothing was found, mirroring Python's
// `return meta if meta else None`. It performs no I/O and no queue writes.
func extractGitHubMeta(rawURL, html string) (gitHubMeta, bool) {
	var meta gitHubMeta
	found := false
	if m := ghOwnerRepoRe.FindStringSubmatch(rawURL); m != nil {
		meta.Owner = m[1]
		meta.Repo = m[2]
		found = true
	}
	if html != "" {
		if desc, ok := textOfFirstClassMatch(html, `RepositoryDescription|about`); ok {
			meta.Desc = truncateRunes(desc, ghDescMaxChars)
			found = true
		}
		if topics := textsOfClassMatches(html, `topic-tag`); len(topics) > 0 {
			if len(topics) > ghTopicsMaxTags {
				topics = topics[:ghTopicsMaxTags]
			}
			meta.Topics = strings.Join(topics, ", ")
			found = true
		}
		if stars, ok := textOfFirstClassMatch(html, `stargazers|star`); ok {
			meta.Stars = stars
			found = true
		}
		if lang, ok := textOfFirstClassMatch(html, `programming-language|language-color`); ok {
			meta.Language = lang
			found = true
		}
	}
	return meta, found
}

// extractRedditContext is a stdlib-only port of Python extract_reddit_context
// (_research_worker_v3.py): subreddit and de-underscored post slug from a
// reddit.com/r/.../comments/... URL. It returns false for anything else,
// mirroring Python's None. It performs no I/O and no queue writes.
func extractRedditContext(rawURL string) (redditContext, bool) {
	m := redditCommentsRe.FindStringSubmatch(rawURL)
	if m == nil {
		return redditContext{}, false
	}
	return redditContext{
		Subreddit: m[1],
		PostSlug:  strings.ReplaceAll(m[3], "_", " "),
	}, true
}

// extractPageTitle is a stdlib-only port of the "Determine page title"
// step (_research_worker_v3.py:603-612): text of the first <title>
// element via joinTextNodes (mirroring get_text(strip=True)), capped at
// 200 runes. Missing title or empty HTML yields "", exactly as Python's
// ” default plus try/except does. It performs no I/O and no queue
// writes.
func extractPageTitle(html string) string {
	m := pageTitleRe.FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return truncateRunes(joinTextNodes(m[1]), pageTitleMaxChars)
}
