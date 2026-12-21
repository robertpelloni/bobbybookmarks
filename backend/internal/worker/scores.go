package main

import (
	"math"
	"strconv"
	"strings"
)

// intakeScores mirrors the dict returned by Python compute_scores
// (_research_worker_v3.py:352-412): quality is 0.0-1.0, signal is 0-100,
// innovation is the clamped-then-maxed score, IsStandout is 1/0 (mirroring
// Python's int flag), Tags are normalized/deduped, FeatCount is the number
// of substantive comma-separated features.
type intakeScores struct {
	Quality    float64
	Signal     int
	Innovation int
	IsStandout int
	Tags       []string
	FeatCount  int
}

// garbagePlaceholders mirrors the placeholder set in Python is_garbage:
// compared against the lowercased short description.
var garbagePlaceholders = map[string]bool{
	"n/a": true, "none": true, "no description": true,
	"placeholder": true, "tbd": true,
}

// isGarbageIntake is a pure port of Python is_garbage
// (_research_worker_v3.py:334-344): short (<8 runes) or placeholder short
// descriptions and short (<10 runes) long descriptions are noise. Lengths
// use rune counts to mirror Python's character len(). It performs no I/O
// and no queue writes.
func isGarbageIntake(rdata map[string]string) (bool, string) {
	sd := rdata["SHORT_DESCRIPTION"]
	if len([]rune(sd)) < 8 {
		return true, "short description too short"
	}
	if garbagePlaceholders[strings.ToLower(sd)] {
		return true, "placeholder description"
	}
	if len([]rune(rdata["LONG_DESCRIPTION"])) < 10 {
		return true, "long description too short"
	}
	return false, ""
}

// parseIntakeInnovation mirrors the innovation block of Python
// compute_scores: missing/unparseable INNOVATION_SCORE defaults to 8
// (Python int() raises on floats and junk alike, hence a plain integer
// parse with an 8 fallback), then clamped to 1-10. Only the parsed value
// is clamped; the existing-innovation max below mirrors Python exactly.
func parseIntakeInnovation(rdata map[string]string) int {
	innovation := 8
	if s, ok := rdata["INNOVATION_SCORE"]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			innovation = n
		} else {
			innovation = 8
		}
	}
	if innovation < 1 {
		return 1
	}
	if innovation > 10 {
		return 10
	}
	return innovation
}

// normalizeIntakeTags mirrors the tag normalization in Python
// compute_scores: split on commas, drop blanks, lowercase, spaces and
// underscores become dashes, deduped in first-seen order.
func normalizeIntakeTags(tagsStr string) []string {
	var clean []string
	seen := map[string]bool{}
	for _, raw := range strings.Split(tagsStr, ",") {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		t := strings.ReplaceAll(strings.ToLower(s), " ", "-")
		t = strings.ReplaceAll(t, "_", "-")
		if !seen[t] {
			seen[t] = true
			clean = append(clean, t)
		}
	}
	return clean
}

// countIntakeFeatures mirrors the feat_count line of Python compute_scores:
// comma-separated features whose trimmed form is longer than 3 runes.
func countIntakeFeatures(features string) int {
	n := 0
	for _, raw := range strings.Split(features, ",") {
		if len([]rune(strings.TrimSpace(raw))) > 3 {
			n++
		}
	}
	return n
}

// computeIntakeScores is a pure port of Python compute_scores
// (_research_worker_v3.py:352-412): quality from description/feature/tag/
// title/owner weights capped at 1.0, signal from innovation/quality/
// features/description/GitHub weights rounded to 0-100, standout when
// innovation >= 9 with quality >= 0.8. The rounding uses half-even to mirror
// Python's round(). It performs no I/O and no queue writes.
func computeIntakeScores(rdata map[string]string, isGH bool, owner, pageTitle string, existingInnovation int) intakeScores {
	longDesc := rdata["LONG_DESCRIPTION"]
	features := rdata["MAIN_FEATURES"]
	cleanTags := normalizeIntakeTags(rdata["TAGS"])

	innovation := parseIntakeInnovation(rdata)
	newInnov := innovation
	if existingInnovation > newInnov {
		newInnov = existingInnovation
	}

	score := 0.0
	switch ldLen := len([]rune(longDesc)); {
	case ldLen > 500:
		score += 30
	case ldLen > 300:
		score += 25
	case ldLen > 150:
		score += 20
	case ldLen > 50:
		score += 12
	case ldLen > 10:
		score += 6
	}

	featCount := countIntakeFeatures(features)
	switch {
	case featCount >= 5:
		score += 25
	case featCount >= 4:
		score += 22
	case featCount >= 3:
		score += 18
	case featCount >= 2:
		score += 12
	case featCount >= 1:
		score += 6
	}

	switch tagCount := len(cleanTags); {
	case tagCount >= 6:
		score += 15
	case tagCount >= 4:
		score += 12
	case tagCount >= 2:
		score += 8
	case tagCount >= 1:
		score += 4
	}

	if len([]rune(pageTitle)) > 5 {
		score += 10
	}
	if len([]rune(owner)) > 1 {
		score += 10
	}
	quality := score / 100
	if quality > 1 {
		quality = 1
	}

	featScore := featCount * 3
	if featScore > 15 {
		featScore = 15
	}
	descScore := float64(len([]rune(longDesc))) / 50.0
	if descScore > 10 {
		descScore = 10
	}
	ghBonus := 0.0
	if isGH {
		ghBonus = 5
	}
	signal := int(math.RoundToEven(float64(newInnov*4) + quality*30 + float64(featScore) + descScore + ghBonus))
	if signal < 0 {
		signal = 0
	}
	if signal > 100 {
		signal = 100
	}

	standout := 0
	if newInnov >= 9 && quality >= 0.8 {
		standout = 1
	}

	return intakeScores{
		Quality:    quality,
		Signal:     signal,
		Innovation: newInnov,
		IsStandout: standout,
		Tags:       cleanTags,
		FeatCount:  featCount,
	}
}
