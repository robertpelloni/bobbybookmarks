package main

import (
	"regexp"
	"strings"
)

// Noise and structure patterns for extractFitMarkdown, mirroring
// _research_worker_v3.py extract_fit_markdown (the active intake worker).
// Go's regexp has no backreferences, so closing tags match any element
// close; extraction still prefers <main>/<article>/role=main inner content.
var (
	fitNoiseBlockRe  = regexp.MustCompile(`(?is)<(script|style|nav|footer|header|aside)[^>]*>.*?</(?:script|style|nav|footer|header|aside)\s*>`)
	fitClassNoiseRe  = regexp.MustCompile(`(?is)<[a-zA-Z][^>]*\bclass\s*=\s*["'][^"']*(sidebar|nav|footer|header|comment)[^"']*["'][^>]*>.*?</[a-zA-Z][a-zA-Z0-9]*\s*>`)
	fitMainSectionRe = regexp.MustCompile(`(?is)<(?:main|article)\b[^>]*>(.*?)</(?:main|article)\s*>`)
	fitRoleMainRe    = regexp.MustCompile(`(?is)<[a-zA-Z][a-zA-Z0-9]*\b[^>]*\brole\s*=\s*["']?main["']?[^>]*>(.*?)</[a-zA-Z][a-zA-Z0-9]*\s*>`)
	fitTagRe         = regexp.MustCompile(`(?s)<[^>]*>`)
)

// fitMaxLines and fitMaxChars mirror the Python truncation:
// '\n'.join(lines[:150])[:3000]. The char cap counts runes, as the
// Python slice counts characters.
const (
	fitMaxLines = 150
	fitMaxChars = 3000
)

// extractFitMarkdown is a stdlib-only port of Python extract_fit_markdown
// (_research_worker_v3.py): strip noise blocks (script/style/nav/footer/
// header/aside plus sidebar/nav/footer/header/comment classed elements),
// prefer <main>/<article>/role=main content, then return up to 150
// non-blank lines capped at 3000 chars. The Python url parameter is
// unused by the implementation, so it is omitted here. It performs no
// I/O and no queue writes.
func extractFitMarkdown(html string) string {
	if html == "" {
		return ""
	}
	cleaned := fitNoiseBlockRe.ReplaceAllString(html, "")
	cleaned = fitClassNoiseRe.ReplaceAllString(cleaned, "")
	if m := fitMainSectionRe.FindStringSubmatch(cleaned); m != nil {
		cleaned = m[1]
	} else if m := fitRoleMainRe.FindStringSubmatch(cleaned); m != nil {
		cleaned = m[1]
	}
	text := fitTagRe.ReplaceAllString(cleaned, "\n")
	lines := make([]string, 0, fitMaxLines)
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
			if len(lines) >= fitMaxLines {
				break
			}
		}
	}
	joined := strings.Join(lines, "\n")
	if len([]rune(joined)) > fitMaxChars {
		joined = string([]rune(joined)[:fitMaxChars])
	}
	return joined
}
