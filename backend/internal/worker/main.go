package main

import (
	"bobbybookmarks/internal/database"
	"bobbybookmarks/internal/models"
	"log"
	"os"
	"strings"
	"time"
)

// nativeIntakeEnabled gates the optional native Go intake path behind
// BOBBYBOOKMARKS_NATIVE_INTAKE=1. Default (unset/anything else) keeps the
// fail-safe: Python deep_research owns enrichment and the worker only
// observes the queue without marking, moving, or dropping rows.
func nativeIntakeEnabled() bool {
	return os.Getenv("BOBBYBOOKMARKS_NATIVE_INTAKE") == "1"
}

func main() {
	database.InitDB()
	log.Println("BobbyBookmarks Research Worker Active...")

	for {
		processNext()
		time.Sleep(5 * time.Second)
	}
}

func processNext() {
	var bm models.Bookmark
	if database.IsBorgSchema {
		err := database.DB.Get(&bm, "SELECT id, COALESCE(url, '') AS url FROM bookmarks WHERE research_level = 'heuristic' LIMIT 1")
		if err != nil {
			return
		}
		observeQueued(bm.ID, bm.URL, "heuristic", true)
		return
	}

	err := database.DB.Get(&bm, "SELECT id, COALESCE(url, '') AS url FROM bookmarks WHERE research_status = 'pending' LIMIT 1")
	if err != nil {
		return
	}

	observeQueued(bm.ID, bm.URL, "pending", false)
}

// nativeFetchIntakeContent performs the native-mode HTTP fetch. It is a
// variable (default fetchIntakeContent with the default timeout) so hermetic
// tests can stub network I/O without touching processNext.
var nativeFetchIntakeContent = func(rawURL string) (string, bool) {
	return fetchIntakeContent(rawURL, defaultFetchTimeout)
}

// observeQueued logs the queued URL for either schema. In native mode the
// intake guard runs first (mirroring _research_worker_v3.py: skipped URLs
// are logged and never enter the fetch/LLM queue); a passing URL runs the
// full fetch→extract→LLM→enrich sequence via runNativeIntake, which marks
// the row done only after a successful native enrichment. The default path
// is the fail-safe: the row is only observed, never written.
func observeQueued(id int, rawURL, kind string, borg bool) {
	if nativeIntakeEnabled() {
		if skip, reason := shouldSkipIntakeURL(rawURL); skip {
			log.Printf("Skipping %s: %s (native intake guard)\n", rawURL, reason)
			noteNativeSkipped()
			log.Printf("Native intake stats: %s\n", snapshotNativeStats().summary())
			return
		}
		runNativeIntake(id, rawURL, kind, borg)
		return
	}

	// Fail-safe: Python deep_research remains the enrichment owner until an
	// optional native Go worker mode lands (TODO.md). Never mark rows done here.
	log.Printf("Queued %s node awaiting Python deep_research worker: %s\n", kind, rawURL)
}

// nativeCallIntakeLLM performs the native-mode LLM enrichment call. It is a
// variable (default callIntakeLLM with the quality table, mirroring the
// prefer_big=True ingest path in _research_worker_v3.py) so hermetic tests
// can stub the model without a live LM Studio instance.
var nativeCallIntakeLLM = func(prompt string, preferBig bool) (string, string, bool) {
	return callIntakeLLM(prompt, preferBig)
}

// loadNativeContext reads the enrichment inputs for one queued row: the
// stored short description (kept when longer, mirroring enrich_existing)
// and the stored innovation score (kept when higher, mirroring
// compute_scores). A lookup failure falls back to ""/0 so a schema without
// these columns degrades to a plain enrich instead of stalling the loop.
func loadNativeContext(id int, borg bool) (existingSD string, existingInnov int) {
	_ = borg
	var row struct {
		SD  string `db:"sd"`
		Inn int    `db:"inn"`
	}
	if err := database.DB.Get(&row, "SELECT COALESCE(short_description, '') AS sd, COALESCE(innovation_score, 0) AS inn FROM bookmarks WHERE id = ?", id); err != nil {
		return "", 0
	}
	return row.SD, row.Inn
}

// runNativeIntake mirrors the Python ingest sequence fetch→extract→
// build_prompt→call_llm→parse→garbage-gate→scores→store
// (_research_worker_v3.py main PHASE 1 + enrich_existing field mapping):
// fetch the page, derive fit text plus GitHub/Reddit context, ask the LLM,
// and on a valid non-garbage response write the enrichment to the bookmarks
// row via applyBookmarkEnrichment. Any failure before the store (fetch,
// LLM, parse, garbage gate, DB error) leaves the row queued untouched.
func runNativeIntake(id int, rawURL, kind string, borg bool) {
	defer func() {
		log.Printf("Native intake stats: %s\n", snapshotNativeStats().summary())
	}()
	html, ok := nativeFetchIntakeContent(rawURL)
	if !ok {
		log.Printf("Native intake fetch returned no content, node left queued: %s\n", rawURL)
		noteNativeSkipped()
		return
	}
	noteNativeFetched()
	fit := extractFitMarkdown(html)
	gh, hasGH := extractGitHubMeta(rawURL, html)
	rc, hasReddit := extractRedditContext(rawURL)
	existingSD, existingInnov := loadNativeContext(id, borg)
	prompt := buildIntakePrompt(rawURL, fit, gh, hasGH, rc, hasReddit, existingSD)
	raw, model, ok := nativeCallIntakeLLM(prompt, true)
	if !ok {
		log.Printf("Native intake LLM failed, node left queued: %s\n", rawURL)
		noteNativeFailed()
		return
	}
	rdata, ok := parseIntakeResponse(raw)
	if !ok {
		log.Printf("Native intake parse failed (model=%s), node left queued: %s\n", model, rawURL)
		noteNativeFailed()
		return
	}
	if garbage, reason := isGarbageIntake(rdata); garbage {
		log.Printf("Native intake rejected %s: %s, node left queued\n", rawURL, reason)
		noteNativeRejected()
		return
	}
	isGH := strings.Contains(rawURL, "github.com")
	owner := ""
	if hasGH {
		owner = gh.Owner
	}
	pageTitle := extractPageTitle(html)
	scores := computeIntakeScores(rdata, isGH, owner, pageTitle, existingInnov)
	enrichment := buildBookmarkEnrichment(rdata, scores, existingSD, borg)
	if err := applyBookmarkEnrichment(id, enrichment, borg); err != nil {
		log.Printf("Native intake store failed for %s: %v, node left queued\n", rawURL, err)
		noteNativeFailed()
		return
	}
	noteNativeAccepted()
	log.Printf("Native intake enriched %s node: %s (model=%s, innovation=%d)\n", kind, rawURL, model, scores.Innovation)
}
