package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// borgTaxonomy mirrors BORG_TAXONOMY in _research_worker_v3.py: the fixed
// category set the LLM must pick from when enriching an intake URL.
var borgTaxonomy = []string{
	"Agent Orchestration & Workflow",
	"Context Engineering & Isolation",
	"Memory & Persistence Architecture",
	"Interface & Developer UX",
	"Connectivity / MCP / A2A",
	"Infrastructure & Proxy Layers",
	"Guides & Industry Trends",
	"Coding Harness Tools",
	"AI Agents & Frameworks",
	"Search & Discovery",
	"Coding Tools & IDEs",
	"Developer Workflow & Tools",
	"Vector Databases & Embeddings",
	"Security & Red Teaming",
}

// intakeFieldNames mirrors FIELD_NAMES in _research_worker_v3.py: the fields
// the enrichment prompt asks for and the response parser accepts.
var intakeFieldNames = []string{
	"CATEGORY",
	"SHORT_DESCRIPTION",
	"LONG_DESCRIPTION",
	"MAIN_FEATURES",
	"INNOVATION_SCORE",
	"TAGS",
}

// buildIntakePrompt is a pure port of Python build_prompt
// (_research_worker_v3.py): assemble the URL / GitHub / Reddit / existing
// description / page-content context lines, then wrap them in the fixed
// JSON-only instruction template. Page content is capped at 2000 runes,
// mirroring the Python fit_text[:2000] character slice. It performs no I/O
// and no queue writes.
func buildIntakePrompt(rawURL, fitText string, gh gitHubMeta, hasGH bool, rc redditContext, hasReddit bool, existingSD string) string {
	var parts []string
	parts = append(parts, "URL: "+rawURL)
	if hasGH {
		if gh.Owner != "" && gh.Repo != "" {
			parts = append(parts, "GitHub: "+gh.Owner+"/"+gh.Repo)
		}
		if gh.Desc != "" {
			parts = append(parts, "About: "+gh.Desc)
		}
		if gh.Topics != "" {
			parts = append(parts, "Topics: "+gh.Topics)
		}
		if gh.Language != "" {
			parts = append(parts, "Language: "+gh.Language)
		}
	}
	if hasReddit {
		if rc.Subreddit != "" {
			parts = append(parts, "Subreddit: r/"+rc.Subreddit)
		}
		if rc.PostSlug != "" {
			parts = append(parts, "Post: "+rc.PostSlug)
		}
	}
	if len([]rune(existingSD)) > 5 {
		parts = append(parts, "Existing description: "+existingSD)
	}
	if len([]rune(fitText)) > 50 {
		parts = append(parts, "Page content:\n"+truncateRunes(fitText, 2000))
	}
	context := strings.Join(parts, "\n")
	return fmt.Sprintf(`Analyze this AI/developer tool or resource. Return a JSON object with these fields:

- CATEGORY: one of [%s]
- SHORT_DESCRIPTION: 1-sentence description (max 150 chars)
- LONG_DESCRIPTION: 2-3 sentence detailed description
- MAIN_FEATURES: comma-separated list of 3-6 key features
- INNOVATION_SCORE: 1-10 (10=paradigm shift, 5=incremental, 1=marginal)
- TAGS: comma-separated lowercase tags (5-8 tags)

Context:
%s

Return ONLY the JSON object, no other text.`, strings.Join(borgTaxonomy, ", "), context)
}

// kvPatterns mirrors the per-field fallback patterns in Python
// parse_llm_response: quoted "FIELD": "value", quoted "FIELD": number,
// bare FIELD: "value", bare FIELD: number.
func kvPatterns(field string) []*regexp.Regexp {
	q := regexp.QuoteMeta(field)
	return []*regexp.Regexp{
		regexp.MustCompile(`"` + q + `"\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(`"` + q + `"\s*:\s*(\d+)`),
		regexp.MustCompile(q + `\s*:\s*"((?:[^"\\]|\\.)*)"`),
		regexp.MustCompile(q + `\s*:\s*(\d+)`),
	}
}

// stringifyIntakeValue mirrors Python stringify for parsed LLM values:
// nil becomes "", strings pass through, numbers render plainly.
func stringifyIntakeValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(t)
	}
}

// parseIntakeResponse is a pure port of Python parse_llm_response
// (_research_worker_v3.py): (1) direct JSON object, (2) JSON inside
// ```json / ``` code blocks, (3) per-field key-value extraction. It
// reports false when fewer than 3 known fields were recovered, mirroring
// Python's `result if len(result) >= 3 else None`. It performs no I/O and
// no queue writes.
func parseIntakeResponse(raw string) (map[string]string, bool) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, false
	}
	if m, ok := decodeIntakeJSON(text); ok {
		return m, true
	}
	for _, delim := range []string{"```json", "```"} {
		if !strings.Contains(text, delim) {
			continue
		}
		for _, part := range strings.Split(text, delim)[1:] {
			block := part
			if end := strings.Index(block, "```"); end >= 0 {
				block = block[:end]
			}
			if m, ok := decodeIntakeJSON(strings.TrimSpace(block)); ok {
				return m, true
			}
		}
	}
	result := map[string]string{}
	for _, field := range intakeFieldNames {
		for _, re := range kvPatterns(field) {
			if m := re.FindStringSubmatch(text); m != nil {
				result[field] = m[1]
				break
			}
		}
	}
	if len(result) >= 3 {
		return result, true
	}
	return nil, false
}

// decodeIntakeJSON accepts a JSON object whose values are strings or
// numbers (mirroring the LLM's INNOVATION_SCORE), keeping only known
// fields. Fewer than 3 known fields is not a valid enrichment.
func decodeIntakeJSON(text string) (map[string]string, bool) {
	var v map[string]any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return nil, false
	}
	known := map[string]bool{}
	for _, f := range intakeFieldNames {
		known[f] = true
	}
	result := map[string]string{}
	for k, val := range v {
		if known[k] {
			result[k] = stringifyIntakeValue(val)
		}
	}
	if len(result) >= 3 {
		return result, true
	}
	return nil, false
}
