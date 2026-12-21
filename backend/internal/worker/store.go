package main

import (
	"strings"

	"bobbybookmarks/internal/database"
)

// intakeCategoryAliases mirrors CAT_MAP in _research_worker_v3.py: legacy or
// alternate category labels the LLM may return, mapped to the canonical
// BORG_TAXONOMY member. 'Other' maps to "" (Python None): no category write.
var intakeCategoryAliases = map[string]string{
	"Connectivity & Interoperability (MCP/A2A)": "Connectivity / MCP / A2A",
	"Connectivity & Interoperability":           "Connectivity / MCP / A2A",
	"Development Tools & Libraries":             "Coding Tools & IDEs",
	"Vector Databases & Search":                 "Vector Databases & Embeddings",
	"Developer Workflow":                        "Developer Workflow & Tools",
	"Guides & Articles":                         "Guides & Industry Trends",
	"Infrastructure":                            "Infrastructure & Proxy Layers",
	"Other":                                     "",
	"Software Development":                      "Developer Workflow & Tools",
	"Software/Developer Tools":                  "Coding Tools & IDEs",
	"Software/Application Development Tool":     "Developer Workflow & Tools",
}

// mapIntakeCategory mirrors CAT_MAP.get(category, category) plus the
// reclassify_entry guard in _research_worker_v3.py: aliases resolve first,
// then the result is accepted only when it is a member of borgTaxonomy.
// It reports ("", false) when no category should be written (empty input,
// 'Other', or an unknown label), mirroring the reclassify no-op. It
// performs no I/O and no queue writes.
func mapIntakeCategory(category string) (string, bool) {
	mapped := category
	if alias, ok := intakeCategoryAliases[category]; ok {
		mapped = alias
	}
	if mapped == "" {
		return "", false
	}
	for _, member := range borgTaxonomy {
		if mapped == member {
			return mapped, true
		}
	}
	return mapped, false
}

// selectIngestDescriptions mirrors the field fallback in Python ingest_new_url
// (_research_worker_v3.py:418-420): short description as-is, long description
// falling back to the short one when empty, features as-is. Missing keys read
// as "". It performs no I/O and no queue writes.
func selectIngestDescriptions(rdata map[string]string) (shortDesc, longDesc, features string) {
	shortDesc = rdata["SHORT_DESCRIPTION"]
	longDesc = rdata["LONG_DESCRIPTION"]
	if longDesc == "" {
		longDesc = shortDesc
	}
	features = rdata["MAIN_FEATURES"]
	return shortDesc, longDesc, features
}

// bookmarkEnrichment is the bookmarks-table row update derived from one
// enrich_existing pass (_research_worker_v3.py:441-463). It carries only
// columns the bookmarks table actually has (EnsureSchema in
// backend/internal/database/db.go): quality, signal, and is_standout have
// no bookmarks columns — they exist only on atlas.db entries — so they are
// intentionally dropped here, not smuggled into another column. Tags use
// the bookmarks CSV convention ('agents,mcp,go'), not the atlas JSON
// array. DoneLevel is 'borg' on the Borg schema and 'done' on legacy,
// mirroring the counted done-states in backend/internal/api/routes.go.
type bookmarkEnrichment struct {
	Category   string
	ShortDesc  string
	LongDesc   string
	Features   string
	Tags       string
	Innovation int
	DoneLevel  string
}

// buildBookmarkEnrichment maps parsed LLM fields + computed scores onto a
// bookmarks-table row update without touching any database: category via
// mapIntakeCategory ("" when Other/unknown: no category write),
// descriptions via selectEnrichDescriptions, tags as the comma-joined
// normalized tag list, innovation straight from scores. It performs no I/O
// and no queue writes.
func buildBookmarkEnrichment(rdata map[string]string, scores intakeScores, existingSD string, borg bool) bookmarkEnrichment {
	category, ok := mapIntakeCategory(rdata["CATEGORY"])
	if !ok {
		category = ""
	}
	finalSD, longDesc, features := selectEnrichDescriptions(rdata, existingSD)
	done := "done"
	if borg {
		done = "borg"
	}
	return bookmarkEnrichment{
		Category:   category,
		ShortDesc:  finalSD,
		LongDesc:   longDesc,
		Features:   features,
		Tags:       strings.Join(scores.Tags, ","),
		Innovation: scores.Innovation,
		DoneLevel:  done,
	}
}

// applyBookmarkEnrichment writes one native enrichment to the bookmarks
// row, mirroring the enrich_existing UPDATE in _research_worker_v3.py but
// limited to columns the bookmarks table actually has (category only when
// mapIntakeCategory accepted it, descriptions, CSV tags, features,
// innovation; quality/signal/standout live only on atlas.db entries and are
// dropped). The status column marks the row done at the schema's done level
// (research_level='borg' on Borg, research_status='done' on legacy,
// mirroring the counted done-states in backend/internal/api/routes.go). It
// performs no other writes.
func applyBookmarkEnrichment(id int, e bookmarkEnrichment, borg bool) error {
	statusCol := "research_status"
	if borg {
		statusCol = "research_level"
	}
	if e.Category != "" {
		_, err := database.DB.Exec(`UPDATE bookmarks SET category = ?, short_description = ?, long_description = ?, tags = ?, main_features = ?, innovation_score = ?, `+statusCol+` = ? WHERE id = ?`,
			e.Category, e.ShortDesc, e.LongDesc, e.Tags, e.Features, e.Innovation, e.DoneLevel, id)
		return err
	}
	_, err := database.DB.Exec(`UPDATE bookmarks SET short_description = ?, long_description = ?, tags = ?, main_features = ?, innovation_score = ?, `+statusCol+` = ? WHERE id = ?`,
		e.ShortDesc, e.LongDesc, e.Tags, e.Features, e.Innovation, e.DoneLevel, id)
	return err
}

// selectEnrichDescriptions mirrors the field fallback in Python enrich_existing
// (_research_worker_v3.py:445-450): long description falls back to the short
// one when empty, and the kept short description is whichever is longer
// between the new one and the stored one (rune counts mirror Python len()).
// Missing keys read as "". It performs no I/O and no queue writes.
func selectEnrichDescriptions(rdata map[string]string, existingSD string) (finalSD, longDesc, features string) {
	shortDesc := rdata["SHORT_DESCRIPTION"]
	longDesc = rdata["LONG_DESCRIPTION"]
	if longDesc == "" {
		longDesc = shortDesc
	}
	if len([]rune(shortDesc)) > len([]rune(existingSD)) {
		finalSD = shortDesc
	} else if existingSD != "" {
		finalSD = existingSD
	} else {
		finalSD = shortDesc
	}
	features = rdata["MAIN_FEATURES"]
	return finalSD, longDesc, features
}
