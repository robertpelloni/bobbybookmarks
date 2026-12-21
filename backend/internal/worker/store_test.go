package main

import (
	"testing"
)

// Aliased labels resolve to the canonical taxonomy member.
func TestMapIntakeCategoryAlias(t *testing.T) {
	for in, want := range map[string]string{
		"Development Tools & Libraries":             "Coding Tools & IDEs",
		"Connectivity & Interoperability":           "Connectivity / MCP / A2A",
		"Vector Databases & Search":                 "Vector Databases & Embeddings",
		"Software/Application Development Tool":     "Developer Workflow & Tools",
		"Infrastructure":                            "Infrastructure & Proxy Layers",
		"Guides & Articles":                         "Guides & Industry Trends",
		"Software Development":                      "Developer Workflow & Tools",
		"Software/Developer Tools":                  "Coding Tools & IDEs",
		"Connectivity & Interoperability (MCP/A2A)": "Connectivity / MCP / A2A",
		"Developer Workflow":                        "Developer Workflow & Tools",
	} {
		got, ok := mapIntakeCategory(in)
		if !ok || got != want {
			t.Fatalf("mapIntakeCategory(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}
}

// 'Other' maps to Python None: no category write.
func TestMapIntakeCategoryOther(t *testing.T) {
	if got, ok := mapIntakeCategory("Other"); ok || got != "" {
		t.Fatalf("mapIntakeCategory(Other) = (%q, %v), want (\"\", false)", got, ok)
	}
}

// Canonical members pass through; unknown labels are returned unwritten.
func TestMapIntakeCategoryPassthrough(t *testing.T) {
	if got, ok := mapIntakeCategory("Search & Discovery"); !ok || got != "Search & Discovery" {
		t.Fatalf("want taxonomy member kept, got (%q, %v)", got, ok)
	}
	if got, ok := mapIntakeCategory("Nonexistent Category"); ok || got != "Nonexistent Category" {
		t.Fatalf("want unknown label unwritten, got (%q, %v)", got, ok)
	}
	if got, ok := mapIntakeCategory(""); ok || got != "" {
		t.Fatalf("want empty input unwritten, got (%q, %v)", got, ok)
	}
}

// Ingest: empty long description falls back to the short one.
func TestSelectIngestDescriptionsFallback(t *testing.T) {
	rdata := map[string]string{
		"SHORT_DESCRIPTION": "Finds things fast.",
		"LONG_DESCRIPTION":  "",
		"MAIN_FEATURES":     "a, b, c",
	}
	sd, ld, feat := selectIngestDescriptions(rdata)
	if sd != "Finds things fast." || ld != "Finds things fast." || feat != "a, b, c" {
		t.Fatalf("want fallback to short, got (%q, %q, %q)", sd, ld, feat)
	}
	rdata["LONG_DESCRIPTION"] = "A longer two-sentence description."
	_, ld, _ = selectIngestDescriptions(rdata)
	if ld != "A longer two-sentence description." {
		t.Fatalf("want long kept when present, got %q", ld)
	}
}

// Enrich keeps whichever short description is longer (existing or new).
func TestSelectEnrichDescriptionsKeepBetter(t *testing.T) {
	rdata := map[string]string{
		"SHORT_DESCRIPTION": "New and much longer one-liner here.",
		"LONG_DESCRIPTION":  "",
		"MAIN_FEATURES":     "x, y",
	}
	finalSD, ld, _ := selectEnrichDescriptions(rdata, "Old.")
	if finalSD != "New and much longer one-liner here." {
		t.Fatalf("want longer new description kept, got %q", finalSD)
	}
	if ld != "New and much longer one-liner here." {
		t.Fatalf("want long fallback to short, got %q", ld)
	}

	finalSD, _, _ = selectEnrichDescriptions(rdata, "An existing stored description that is clearly the longest of all.")
	if finalSD != "An existing stored description that is clearly the longest of all." {
		t.Fatalf("want longer existing description kept, got %q", finalSD)
	}
}

// Enrich with no stored description keeps the new one, even when empty.
func TestSelectEnrichDescriptionsNoExisting(t *testing.T) {
	rdata := map[string]string{"SHORT_DESCRIPTION": "", "LONG_DESCRIPTION": "", "MAIN_FEATURES": ""}
	finalSD, ld, feat := selectEnrichDescriptions(rdata, "")
	if finalSD != "" || ld != "" || feat != "" {
		t.Fatalf("want empty triple, got (%q, %q, %q)", finalSD, ld, feat)
	}
	rdata["SHORT_DESCRIPTION"] = "Fresh one-liner."
	finalSD, _, _ = selectEnrichDescriptions(rdata, "")
	if finalSD != "Fresh one-liner." {
		t.Fatalf("want new description when nothing stored, got %q", finalSD)
	}
}

// Borg-schema mapping: alias category resolves, longer new description
// wins, tags join as CSV, innovation passes through, done level is borg.
func TestBuildBookmarkEnrichmentBorg(t *testing.T) {
	rdata := map[string]string{
		"CATEGORY":          "Development Tools & Libraries",
		"SHORT_DESCRIPTION": "New and much longer one-liner here.",
		"LONG_DESCRIPTION":  "",
		"MAIN_FEATURES":     "fast search, filters, themes",
	}
	scores := intakeScores{Quality: 0.85, Signal: 72, Innovation: 8, IsStandout: 0, Tags: []string{"search", "dev-tools"}, FeatCount: 3}
	got := buildBookmarkEnrichment(rdata, scores, "Old.", true)
	if got.Category != "Coding Tools & IDEs" {
		t.Fatalf("want alias resolved, got %q", got.Category)
	}
	if got.ShortDesc != "New and much longer one-liner here." || got.LongDesc != "New and much longer one-liner here." {
		t.Fatalf("want longer new description kept, got (%q, %q)", got.ShortDesc, got.LongDesc)
	}
	if got.Features != "fast search, filters, themes" {
		t.Fatalf("want features passed through, got %q", got.Features)
	}
	if got.Tags != "search,dev-tools" {
		t.Fatalf("want CSV tags, got %q", got.Tags)
	}
	if got.Innovation != 8 || got.DoneLevel != "borg" {
		t.Fatalf("want (8, borg), got (%d, %q)", got.Innovation, got.DoneLevel)
	}
}

// Legacy schema keeps the longer stored description and marks done; an
// unmapped category writes nothing.
func TestBuildBookmarkEnrichmentLegacyKeepsExisting(t *testing.T) {
	rdata := map[string]string{
		"CATEGORY":          "Nonexistent Category",
		"SHORT_DESCRIPTION": "New.",
		"LONG_DESCRIPTION":  "A fresh long description.",
		"MAIN_FEATURES":     "x",
	}
	scores := intakeScores{Innovation: 9, Tags: nil}
	got := buildBookmarkEnrichment(rdata, scores, "An existing stored description that is clearly the longest of all.", false)
	if got.Category != "" {
		t.Fatalf("want unknown category unwritten, got %q", got.Category)
	}
	if got.ShortDesc != "An existing stored description that is clearly the longest of all." {
		t.Fatalf("want longer existing description kept, got %q", got.ShortDesc)
	}
	if got.LongDesc != "A fresh long description." {
		t.Fatalf("want long kept when present, got %q", got.LongDesc)
	}
	if got.Tags != "" {
		t.Fatalf("want empty tags for nil list, got %q", got.Tags)
	}
	if got.Innovation != 9 || got.DoneLevel != "done" {
		t.Fatalf("want (9, done), got (%d, %q)", got.Innovation, got.DoneLevel)
	}
}

// 'Other' never produces a category write on either schema.
func TestBuildBookmarkEnrichmentOtherCategory(t *testing.T) {
	rdata := map[string]string{"CATEGORY": "Other", "SHORT_DESCRIPTION": "A real one-liner here."}
	for _, borg := range []bool{false, true} {
		got := buildBookmarkEnrichment(rdata, intakeScores{Innovation: 7}, "", borg)
		if got.Category != "" {
			t.Fatalf("borg=%v: want Other unwritten, got %q", borg, got.Category)
		}
	}
}
