package main

import (
	"testing"

	"bobbybookmarks/internal/database"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

// setupProcessNextDB wires an in-memory bookmarks table into the shared
// database globals so processNext can run hermetically (no workspace DB
// files touched). Returns the status column/value holding the queued row.
func setupProcessNextDB(t *testing.T, borg bool) (string, string) {
	t.Helper()
	return setupProcessNextDBWithURL(t, borg, "https://example.com")
}

func setupProcessNextDBWithURL(t *testing.T, borg bool, rawURL string) (string, string) {
	t.Helper()
	db := sqlx.MustConnect("sqlite", ":memory:")
	t.Cleanup(func() { db.Close() })
	// Enrichment columns mirror the real bookmarks tables so the native
	// enrich/store step runs hermetically (short_description/innovation feed
	// loadNativeContext; the rest receive applyBookmarkEnrichment writes).
	if borg {
		db.MustExec(`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY AUTOINCREMENT, url TEXT, research_level TEXT, category TEXT, short_description TEXT, long_description TEXT, tags TEXT, main_features TEXT, innovation_score INTEGER DEFAULT 0)`)
		db.MustExec(`INSERT INTO bookmarks (url, research_level) VALUES (?, 'heuristic')`, rawURL)
	} else {
		db.MustExec(`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY AUTOINCREMENT, url TEXT, research_status TEXT, category TEXT, short_description TEXT, long_description TEXT, tags TEXT, main_features TEXT, innovation_score INTEGER DEFAULT 0)`)
		db.MustExec(`INSERT INTO bookmarks (url, research_status) VALUES (?, 'pending')`, rawURL)
	}
	database.DB = db
	database.IsBorgSchema = borg
	if borg {
		return "research_level", "heuristic"
	}
	return "research_status", "pending"
}

// The worker is a fail-safe observer: Python deep_research owns enrichment,
// so a cycle must never mark, move, or drop the queued row.
func TestProcessNextLeavesQueuedRowUntouched(t *testing.T) {
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDB(t, borg)
		processNext()
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: queued row was consumed or altered, %s=%s count=%d, want 1", borg, col, val, count)
		}
	}
}

// An empty queue must be a silent no-op, not an error or a panic.
func TestProcessNextEmptyQueueNoOp(t *testing.T) {
	for _, borg := range []bool{false, true} {
		setupProcessNextDB(t, borg)
		database.DB.MustExec(`DELETE FROM bookmarks`)
		processNext()
	}
}

// stubNativeFetch replaces the native-mode HTTP fetch for one test and
// records the requested URL in fetched. The original is restored via
// Cleanup so production wiring is untouched.
func stubNativeFetch(t *testing.T, html string, ok bool, fetched *string) {
	t.Helper()
	orig := nativeFetchIntakeContent
	t.Cleanup(func() { nativeFetchIntakeContent = orig })
	nativeFetchIntakeContent = func(rawURL string) (string, bool) {
		if fetched != nil {
			*fetched = rawURL
		}
		return html, ok
	}
}

const nativeFetchStubHTML = `<html><body><main><p>Stubbed intake page body.</p></main></body></html>`

// Native mode applies the intake guard before any fetch: a skipped URL is
// logged, fetch is never called, and the row stays untouched.
func TestProcessNextNativeGuardSkipsLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDBWithURL(t, borg, "http://10.0.0.5/page")
		var fetched string
		stubNativeFetch(t, nativeFetchStubHTML, true, &fetched)
		processNext()
		if fetched != "" {
			t.Fatalf("borg=%v: guard-skipped URL reached fetch: %s", borg, fetched)
		}
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: skipped row was consumed or altered, count=%d, want 1", borg, count)
		}
	}
}

// Native mode with a clean public URL runs fetch/extract/metadata and still
// performs no writes when the LLM fails: the row stays queued.
func TestProcessNextNativeGuardPassLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDBWithURL(t, borg, "https://github.com/robert/example")
		var fetched string
		stubNativeFetch(t, nativeFetchStubHTML, true, &fetched)
		stubNativeLLM(t, "", "", false, nil)
		processNext()
		if fetched != "https://github.com/robert/example" {
			t.Fatalf("borg=%v: fetch got %q, want the queued URL", borg, fetched)
		}
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: passed row was consumed or altered, count=%d, want 1", borg, count)
		}
	}
}

// stubNativeLLM replaces the native-mode LLM call for one test. The
// production wiring is restored via Cleanup. gotPreferBig records the flag
// the worker passed, pinning the prefer-big quality-table routing that
// mirrors the Python ingest path.
func stubNativeLLM(t *testing.T, raw, model string, ok bool, gotPreferBig *bool) {
	t.Helper()
	orig := nativeCallIntakeLLM
	t.Cleanup(func() { nativeCallIntakeLLM = orig })
	nativeCallIntakeLLM = func(prompt string, preferBig bool) (string, string, bool) {
		if gotPreferBig != nil {
			*gotPreferBig = preferBig
		}
		return raw, model, ok
	}
}

const nativeEnrichStubJSON = `{"CATEGORY":"Coding Tools & IDEs","SHORT_DESCRIPTION":"A fast code search tool for large repos","LONG_DESCRIPTION":"A fast code search tool for large repos with ranking and filters.","MAIN_FEATURES":"fast search, ranking, filters","INNOVATION_SCORE":8,"TAGS":"search, code, tools"}`

// readNativeRow returns the enrichment-relevant columns of the single test
// row for either schema.
func readNativeRow(t *testing.T, borg bool) (status, category, sd, ld, tags, feat string, innov int) {
	t.Helper()
	statusCol := "research_status"
	if borg {
		statusCol = "research_level"
	}
	var row struct {
		Status   string `db:"status"`
		Category string `db:"category"`
		SD       string `db:"sd"`
		LD       string `db:"ld"`
		Tags     string `db:"tags"`
		Feat     string `db:"feat"`
		Innov    int    `db:"innov"`
	}
	q := "SELECT " + statusCol + " AS status, COALESCE(category, '') AS category, COALESCE(short_description, '') AS sd, COALESCE(long_description, '') AS ld, COALESCE(tags, '') AS tags, COALESCE(main_features, '') AS feat, COALESCE(innovation_score, 0) AS innov FROM bookmarks LIMIT 1"
	if err := database.DB.Get(&row, q); err != nil {
		t.Fatalf("borg=%v: readback failed: %v", borg, err)
	}
	return row.Status, row.Category, row.SD, row.LD, row.Tags, row.Feat, row.Innov
}

// Native mode with a valid LLM response enriches the row: status moves to
// the schema done level and the mapped fields land in bookmarks columns.
func TestProcessNextNativeEnrichSuccessStoresRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		setupProcessNextDBWithURL(t, borg, "https://example.com/tool")
		stubNativeFetch(t, nativeFetchStubHTML, true, nil)
		var preferBig bool
		stubNativeLLM(t, nativeEnrichStubJSON, "test-model", true, &preferBig)
		processNext()
		if !preferBig {
			t.Fatalf("borg=%v: LLM called without prefer-big quality routing", borg)
		}
		wantStatus := "done"
		if borg {
			wantStatus = "borg"
		}
		status, category, sd, ld, tags, feat, innov := readNativeRow(t, borg)
		if status != wantStatus {
			t.Fatalf("borg=%v: status=%q, want %q", borg, status, wantStatus)
		}
		if category != "Coding Tools & IDEs" {
			t.Fatalf("borg=%v: category=%q, want taxonomy member", borg, category)
		}
		if sd != "A fast code search tool for large repos" {
			t.Fatalf("borg=%v: short_description=%q", borg, sd)
		}
		if ld != "A fast code search tool for large repos with ranking and filters." {
			t.Fatalf("borg=%v: long_description=%q", borg, ld)
		}
		if tags != "search,code,tools" {
			t.Fatalf("borg=%v: tags=%q, want normalized CSV", borg, tags)
		}
		if feat != "fast search, ranking, filters" {
			t.Fatalf("borg=%v: main_features=%q", borg, feat)
		}
		if innov != 8 {
			t.Fatalf("borg=%v: innovation_score=%d, want 8", borg, innov)
		}
	}
}

// Native mode with a failed LLM call leaves the row queued and unmarked.
func TestProcessNextNativeLLMFailureLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDBWithURL(t, borg, "https://example.com/tool")
		stubNativeFetch(t, nativeFetchStubHTML, true, nil)
		stubNativeLLM(t, "", "", false, nil)
		processNext()
		status, _, sd, _, _, _, _ := readNativeRow(t, borg)
		if status != val {
			t.Fatalf("borg=%v: status=%q, want still-queued %q", borg, status, val)
		}
		if sd != "" {
			t.Fatalf("borg=%v: short_description=%q, want untouched", borg, sd)
		}
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: row was consumed, count=%d, want 1", borg, count)
		}
	}
}

// Native mode with an unparseable LLM response leaves the row queued.
func TestProcessNextNativeParseFailureLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		_, val := setupProcessNextDBWithURL(t, borg, "https://example.com/tool")
		stubNativeFetch(t, nativeFetchStubHTML, true, nil)
		stubNativeLLM(t, "not json at all {{{", "test-model", true, nil)
		processNext()
		status, _, sd, _, _, _, _ := readNativeRow(t, borg)
		if status != val {
			t.Fatalf("borg=%v: status=%q, want still-queued %q", borg, status, val)
		}
		if sd != "" {
			t.Fatalf("borg=%v: short_description=%q, want untouched", borg, sd)
		}
	}
}

// Native mode with a garbage LLM response (placeholder description) leaves
// the row queued, mirroring the Python REJECTED path.
func TestProcessNextNativeGarbageLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		_, val := setupProcessNextDBWithURL(t, borg, "https://example.com/tool")
		stubNativeFetch(t, nativeFetchStubHTML, true, nil)
		stubNativeLLM(t, `{"CATEGORY":"Coding Tools & IDEs","SHORT_DESCRIPTION":"n/a","LONG_DESCRIPTION":"tool for code","MAIN_FEATURES":"search","INNOVATION_SCORE":8,"TAGS":"search"}`, "test-model", true, nil)
		processNext()
		status, _, sd, _, _, _, _ := readNativeRow(t, borg)
		if status != val {
			t.Fatalf("borg=%v: status=%q, want still-queued %q", borg, status, val)
		}
		if sd != "" {
			t.Fatalf("borg=%v: short_description=%q, want untouched", borg, sd)
		}
	}
}

// Native mode with a failed fetch leaves the row queued without writes.
func TestProcessNextNativeFetchFailureLeavesRow(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "1")
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDBWithURL(t, borg, "https://example.com/gone")
		var fetched string
		stubNativeFetch(t, "", false, &fetched)
		processNext()
		if fetched != "https://example.com/gone" {
			t.Fatalf("borg=%v: fetch got %q, want the queued URL", borg, fetched)
		}
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: fetch-failed row was consumed or altered, count=%d, want 1", borg, count)
		}
	}
}

// Default (flag unset) never filters: even a guard-skippable URL is only
// observed for the Python worker, and the row stays untouched.
func TestProcessNextDefaultIgnoresGuard(t *testing.T) {
	t.Setenv("BOBBYBOOKMARKS_NATIVE_INTAKE", "")
	for _, borg := range []bool{false, true} {
		col, val := setupProcessNextDBWithURL(t, borg, "http://10.0.0.5/page")
		processNext()
		var count int
		if err := database.DB.Get(&count, "SELECT COUNT(*) FROM bookmarks WHERE "+col+" = ?", val); err != nil {
			t.Fatalf("borg=%v: recount failed: %v", borg, err)
		}
		if count != 1 {
			t.Fatalf("borg=%v: default path altered the row, count=%d, want 1", borg, count)
		}
	}
}
