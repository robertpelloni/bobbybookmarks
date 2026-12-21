package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestIsGarbageIntake(t *testing.T) {
	valid := map[string]string{
		"SHORT_DESCRIPTION": "Finds things fast.",
		"LONG_DESCRIPTION":  "Two sentences here, plenty long.",
	}
	cases := []struct {
		name       string
		rdata      map[string]string
		garbage    bool
		wantReason string
	}{
		{"empty", map[string]string{}, true, "short description too short"},
		{"short sd", map[string]string{"SHORT_DESCRIPTION": "tiny", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "short description too short"},
		{"near-placeholder passes", map[string]string{"SHORT_DESCRIPTION": "placeholder!", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, false, ""},
		{"short beats placeholder na", map[string]string{"SHORT_DESCRIPTION": "N/A", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "short description too short"},
		{"short beats placeholder tbd", map[string]string{"SHORT_DESCRIPTION": "TBD", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "short description too short"},
		{"short beats placeholder none", map[string]string{"SHORT_DESCRIPTION": "none", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "short description too short"},
		{"placeholder word", map[string]string{"SHORT_DESCRIPTION": "placeholder", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "placeholder description"},
		{"placeholder phrase", map[string]string{"SHORT_DESCRIPTION": "No Description", "LONG_DESCRIPTION": strings.Repeat("x", 20)}, true, "placeholder description"},
		{"short ld", map[string]string{"SHORT_DESCRIPTION": "Finds things fast.", "LONG_DESCRIPTION": "short"}, true, "long description too short"},
		{"valid", valid, false, ""},
	}
	for _, c := range cases {
		got, reason := isGarbageIntake(c.rdata)
		if got != c.garbage || reason != c.wantReason {
			t.Errorf("%s: got (%v, %q), want (%v, %q)", c.name, got, reason, c.garbage, c.wantReason)
		}
	}
}

func TestComputeIntakeScoresInnovation(t *testing.T) {
	base := map[string]string{
		"SHORT_DESCRIPTION": "Finds things fast.",
		"LONG_DESCRIPTION":  strings.Repeat("x", 60),
		"MAIN_FEATURES":     "fast, reliable search",
		"TAGS":              "a, b",
	}
	cases := []struct {
		name     string
		score    string
		present  bool
		existing int
		want     int
	}{
		{"missing defaults 8", "", false, 0, 8},
		{"junk defaults 8", "high", true, 0, 8},
		{"float string defaults 8", "7.5", true, 0, 8},
		{"empty defaults 8", "", true, 0, 8},
		{"plain 7", "7", true, 0, 7},
		{"padded 9", " 9 ", true, 0, 9},
		{"high clamps 10", "15", true, 0, 10},
		{"low clamps 1", "0", true, 0, 1},
		{"negative clamps 1", "-3", true, 0, 1},
		{"existing wins", "6", true, 9, 9},
		{"existing lower loses", "8", true, 3, 8},
	}
	for _, c := range cases {
		rdata := map[string]string{}
		for k, v := range base {
			rdata[k] = v
		}
		if c.present {
			rdata["INNOVATION_SCORE"] = c.score
		}
		if got := computeIntakeScores(rdata, false, "", "", c.existing).Innovation; got != c.want {
			t.Errorf("%s: got innovation %d, want %d", c.name, got, c.want)
		}
	}
}

func TestComputeIntakeScoresTags(t *testing.T) {
	rdata := map[string]string{
		"LONG_DESCRIPTION": strings.Repeat("x", 60),
		"MAIN_FEATURES":    "fast search",
		"TAGS":             "Go, go, Machine Learning, a_b, , ",
	}
	got := computeIntakeScores(rdata, false, "", "", 0)
	want := []string{"go", "machine-learning", "a-b"}
	if !reflect.DeepEqual(got.Tags, want) {
		t.Fatalf("want tags %v, got %v", want, got.Tags)
	}
}

func TestComputeIntakeScoresHandComputed(t *testing.T) {
	// 60-rune desc (+12), 2 features (+12), 2 tags (+8): quality 0.32.
	// signal = round(7*4 + 0.32*30 + 6 + 60/50) = round(44.8) = 45.
	rdata := map[string]string{
		"SHORT_DESCRIPTION": "Finds things fast.",
		"LONG_DESCRIPTION":  strings.Repeat("x", 60),
		"MAIN_FEATURES":     "fast, reliable search",
		"TAGS":              "a, b",
		"INNOVATION_SCORE":  "7",
	}
	got := computeIntakeScores(rdata, false, "", "", 0)
	if got.Quality != 0.32 {
		t.Fatalf("want quality 0.32, got %v", got.Quality)
	}
	if got.Signal != 45 {
		t.Fatalf("want signal 45, got %d", got.Signal)
	}
	if got.Innovation != 7 || got.IsStandout != 0 || got.FeatCount != 2 {
		t.Fatalf("want innov 7 / standout 0 / feats 2, got %+v", got)
	}
}

func TestComputeIntakeScoresHighAndStandout(t *testing.T) {
	// 600-rune desc (+30), 5 features (+25), 6 tags (+15), title (+10),
	// owner (+10) = 90: quality 0.9 (the Python weights max at 90, so the
	// 1.0 cap never binds). signal = 8*4+27+15+10+5 = 89.
	rdata := map[string]string{
		"SHORT_DESCRIPTION": "Finds things fast.",
		"LONG_DESCRIPTION":  strings.Repeat("x", 600),
		"MAIN_FEATURES":     "aaaa, bbbb, cccc, dddd, eeee",
		"TAGS":              "a, b, c, d, e, f",
		"INNOVATION_SCORE":  "8",
	}
	got := computeIntakeScores(rdata, true, "robert", "Example Tool", 0)
	if got.Quality != 0.9 {
		t.Fatalf("want quality 0.9, got %v", got.Quality)
	}
	if got.Signal != 89 {
		t.Fatalf("want signal 89, got %d", got.Signal)
	}
	if got.IsStandout != 0 {
		t.Fatalf("want standout 0 at innovation 8, got %+v", got)
	}
	// Innovation 9 at quality 0.9 is standout: 9*4+27+15+10+5 = 93.
	rdata["INNOVATION_SCORE"] = "9"
	got = computeIntakeScores(rdata, true, "robert", "Example Tool", 0)
	if got.Signal != 93 || got.IsStandout != 1 {
		t.Fatalf("want signal 93 / standout 1, got %+v", got)
	}
}

func TestComputeIntakeScoresEmpty(t *testing.T) {
	got := computeIntakeScores(map[string]string{}, false, "", "", 0)
	if got.Quality != 0 || got.Signal != 32 || got.Innovation != 8 {
		t.Fatalf("want quality 0 / signal 32 / innov 8, got %+v", got)
	}
	if got.IsStandout != 0 || got.FeatCount != 0 || len(got.Tags) != 0 {
		t.Fatalf("want standout 0 / feats 0 / no tags, got %+v", got)
	}
}
