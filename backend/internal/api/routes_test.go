package api

import (
	"bobbybookmarks/internal/database"
	"bobbybookmarks/internal/models"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func TestBorgSchemaEndpointsAndSkillEngine(t *testing.T) {
	db, err := sqlx.Connect("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed opening in-memory sqlite: %v", err)
	}
	defer db.Close()

	database.DB = db
	database.BorgDB = db
	database.AtlasDB = nil
	database.CatalogDB = nil

	database.EnsureSchema()
	if !database.IsBorgSchema {
		t.Fatalf("expected IsBorgSchema=true after EnsureSchema on fresh DB")
	}
	if err := database.InitSkillEngine(db.DB); err != nil {
		t.Fatalf("InitSkillEngine failed: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO bookmarks (url, category, short_description, tags, research_level, innovation_score)
		VALUES ('https://github.com/example/agent-tool', 'AI Agents', 'Autonomous test harness', 'agents,mcp,go', 'borg', 92)
	`)
	if err != nil {
		t.Fatalf("insert bookmark failed: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO skill_executions (skill_name, strategy, execution_count, success_count, win_rate, status)
		VALUES ('github_repo', 'ast_readme_extract', 10, 9, 0.9, 'active')
	`)
	if err != nil {
		t.Fatalf("insert skill_execution failed: %v", err)
	}

	app := fiber.New()
	RegisterRoutes(app)

	for _, path := range []string{
		"/api/analytics/summary",
		"/api/analytics/categories",
		"/api/analytics/tags",
		"/api/analytics/graph",
		"/api/bookmarks?q=agent",
		"/api/live-feed",
		"/api/skills",
	} {
		req := httptest.NewRequest("GET", path, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("GET %s error: %v", path, err)
		}
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s expected 200, got %d", path, resp.StatusCode)
		}
	}

	req := httptest.NewRequest("GET", "/api/analytics/summary", nil)
	resp, _ := app.Test(req, -1)
	var summary map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
		t.Fatalf("decode summary failed: %v", err)
	}
	if int(summary["total"].(float64)) != 1 {
		t.Fatalf("expected total=1, got %v", summary["total"])
	}
}

func TestRecordSkillExecution(t *testing.T) {
	db, err := sqlx.Connect("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed opening in-memory sqlite: %v", err)
	}
	defer db.Close()

	database.DB = db
	database.BorgDB = db
	database.AtlasDB = nil
	database.CatalogDB = nil

	database.EnsureSchema()
	if err := database.InitSkillEngine(db.DB); err != nil {
		t.Fatalf("InitSkillEngine failed: %v", err)
	}

	app := fiber.New()
	RegisterRoutes(app)

	post := func(body string) (int, models.SkillExecution) {
		req := httptest.NewRequest("POST", "/api/skills", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("POST /api/skills error: %v", err)
		}
		var skill models.SkillExecution
		if resp.StatusCode == 200 {
			if err := json.NewDecoder(resp.Body).Decode(&skill); err != nil {
				resp.Body.Close()
				t.Fatalf("decode skill response failed: %v", err)
			}
		}
		resp.Body.Close()
		return resp.StatusCode, skill
	}

	// First success creates the counter row.
	if code, skill := post(`{"skill_name":"github_repo","strategy":"ast_readme_extract","success":true}`); code != 200 {
		t.Fatalf("first POST expected 200, got %d", code)
	} else if skill.ExecutionCount != 1 || skill.SuccessCount != 1 || skill.WinRate != 1.0 {
		t.Fatalf("unexpected first row: %+v", skill)
	}

	// A failure bumps executions without bumping successes.
	if code, skill := post(`{"skill_name":"github_repo","strategy":"ast_readme_extract","success":false}`); code != 200 {
		t.Fatalf("second POST expected 200, got %d", code)
	} else if skill.ExecutionCount != 2 || skill.SuccessCount != 1 || skill.WinRate != 0.5 {
		t.Fatalf("unexpected second row: %+v", skill)
	}

	// Missing identifiers are rejected.
	req := httptest.NewRequest("POST", "/api/skills", strings.NewReader(`{"success":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("bad POST error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("bad POST expected 400, got %d", resp.StatusCode)
	}

	// The read path surfaces the recorded telemetry.
	req = httptest.NewRequest("GET", "/api/skills", nil)
	resp, err = app.Test(req, -1)
	if err != nil {
		t.Fatalf("GET /api/skills error: %v", err)
	}
	defer resp.Body.Close()
	var skills []models.SkillExecution
	if err := json.NewDecoder(resp.Body).Decode(&skills); err != nil {
		t.Fatalf("decode skills failed: %v", err)
	}
	if len(skills) != 1 || skills[0].ExecutionCount != 2 || skills[0].WinRate != 0.5 {
		t.Fatalf("unexpected skills list: %+v", skills)
	}

	// Same skill_name with a different strategy keys a separate row.
	if code, skill := post(`{"skill_name":"github_repo","strategy":"dom_fallback","success":true}`); code != 200 {
		t.Fatalf("strategy-split POST expected 200, got %d", code)
	} else if skill.ExecutionCount != 1 || skill.SuccessCount != 1 || skill.WinRate != 1.0 {
		t.Fatalf("unexpected strategy-split row: %+v", skill)
	}

	// Explicit status sticks; a later plain post preserves it.
	if code, skill := post(`{"skill_name":"github_repo","strategy":"ast_readme_extract","success":true,"status":"retired"}`); code != 200 {
		t.Fatalf("status POST expected 200, got %d", code)
	} else if skill.Status != "retired" || skill.ExecutionCount != 3 || skill.SuccessCount != 2 {
		t.Fatalf("unexpected status row: %+v", skill)
	}
	if code, skill := post(`{"skill_name":"github_repo","strategy":"ast_readme_extract","success":false}`); code != 200 {
		t.Fatalf("preservation POST expected 200, got %d", code)
	} else if skill.Status != "retired" || skill.ExecutionCount != 4 || skill.SuccessCount != 2 || skill.WinRate != 0.5 {
		t.Fatalf("status not preserved: %+v", skill)
	}
}

func TestControlAndHygieneEndpoints(t *testing.T) {
	oldDB, oldBorg, oldSchema := database.DB, database.BorgDB, database.IsBorgSchema
	defer func() { database.DB, database.BorgDB, database.IsBorgSchema = oldDB, oldBorg, oldSchema }()

	db, err := sqlx.Connect("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed opening in-memory sqlite: %v", err)
	}
	defer db.Close()

	database.DB = db
	database.BorgDB = db
	database.AtlasDB = nil
	database.CatalogDB = nil
	database.IsBorgSchema = true
	if _, err := db.Exec(`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY AUTOINCREMENT, url TEXT, category TEXT, research_level TEXT)`); err != nil {
		t.Fatalf("create bookmarks failed: %v", err)
	}

	app := fiber.New()
	RegisterRoutes(app)

	call := func(method, path string) (int, map[string]interface{}) {
		req := httptest.NewRequest(method, path, nil)
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("%s %s error: %v", method, path, err)
		}
		defer resp.Body.Close()
		var body map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode %s %s failed: %v", method, path, err)
		}
		return resp.StatusCode, body
	}

	// Intake flag roundtrip: absent table reads back disabled.
	if code, body := call("GET", "/api/research/status"); code != 200 {
		t.Fatalf("status expected 200, got %d", code)
	} else if body["intake_enabled"] != false || body["running"] != false {
		t.Fatalf("expected disabled intake, got %+v", body)
	}
	if code, body := call("POST", "/api/research/start"); code != 200 || body["intake_enabled"] != true {
		t.Fatalf("start expected intake_enabled=true, got %d %+v", code, body)
	}
	if code, body := call("GET", "/api/research/status"); code != 200 || body["intake_enabled"] != true || body["running"] != true {
		t.Fatalf("status after start expected enabled+running, got %d %+v", code, body)
	}
	if code, body := call("POST", "/api/research/stop"); code != 200 || body["intake_enabled"] != false {
		t.Fatalf("stop expected intake_enabled=false, got %d %+v", code, body)
	}
	if code, body := call("GET", "/api/research/status"); code != 200 || body["intake_enabled"] != false || body["running"] != false {
		t.Fatalf("status after stop expected disabled, got %d %+v", code, body)
	}

	// Blank-category normalization touches only blank rows.
	if _, err := db.Exec(`INSERT INTO bookmarks (url, category, research_level) VALUES
		('http://x/blank-null', NULL, 'heuristic'),
		('http://x/blank-spaces', '   ', 'heuristic'),
		('http://x/kept', 'Keep', 'borg')`); err != nil {
		t.Fatalf("insert category rows failed: %v", err)
	}
	if code, body := call("POST", "/api/categories/refresh"); code != 200 || int(body["normalized"].(float64)) != 2 {
		t.Fatalf("refresh expected normalized=2, got %d %+v", code, body)
	}
	var kept string
	if err := db.Get(&kept, `SELECT category FROM bookmarks WHERE url = 'http://x/kept'`); err != nil || kept != "Keep" {
		t.Fatalf("non-blank category must be untouched, got %q (%v)", kept, err)
	}

	// Exact-URL dedupe keeps the enriched row, spares NULL/empty URLs.
	for _, level := range []string{"heuristic", "borg", "heuristic"} {
		if _, err := db.Exec(`INSERT INTO bookmarks (url, category, research_level) VALUES ('http://x/dup', 'C', ?)`, level); err != nil {
			t.Fatalf("insert dup row failed: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO bookmarks (url, category, research_level) VALUES (NULL, 'C', 'heuristic'), ('', 'C', 'heuristic')`); err != nil {
		t.Fatalf("insert null/empty url rows failed: %v", err)
	}
	if code, body := call("POST", "/api/bookmarks/deduplicate"); code != 200 || int(body["duplicate_urls"].(float64)) != 1 || int(body["removed"].(float64)) != 2 {
		t.Fatalf("dedupe expected 1 group removed 2, got %d %+v", code, body)
	}
	var survivors []string
	if err := db.Select(&survivors, `SELECT research_level FROM bookmarks WHERE url = 'http://x/dup'`); err != nil || len(survivors) != 1 || survivors[0] != "borg" {
		t.Fatalf("dedupe must keep the enriched row, got %+v (%v)", survivors, err)
	}
	var untouchable int
	if err := db.Get(&untouchable, `SELECT COUNT(*) FROM bookmarks WHERE url IS NULL OR url = ''`); err != nil || untouchable != 2 {
		t.Fatalf("NULL/empty URL rows must survive, got %d (%v)", untouchable, err)
	}
}

func TestMaintenanceAndModeEndpoints(t *testing.T) {
	oldDB, oldBorg, oldSchema := database.DB, database.BorgDB, database.IsBorgSchema
	defer func() { database.DB, database.BorgDB, database.IsBorgSchema = oldDB, oldBorg, oldSchema }()

	db, err := sqlx.Connect("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed opening in-memory sqlite: %v", err)
	}
	defer db.Close()

	database.DB = db
	database.BorgDB = db
	database.AtlasDB = nil
	database.CatalogDB = nil
	database.IsBorgSchema = true
	if _, err := db.Exec(`CREATE TABLE bookmarks (id INTEGER PRIMARY KEY AUTOINCREMENT, url TEXT, category TEXT, research_level TEXT)`); err != nil {
		t.Fatalf("create bookmarks failed: %v", err)
	}

	app := fiber.New()
	RegisterRoutes(app)

	call := func(method, path, body string) (int, map[string]interface{}) {
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("%s %s error: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode %s %s failed: %v", method, path, err)
		}
		return resp.StatusCode, out
	}

	// Research mode defaults to deep_scan, roundtrips on valid set, rejects junk.
	if code, body := call("GET", "/api/research/status", ""); code != 200 || body["research_mode"] != "deep_scan" {
		t.Fatalf("status expected default research_mode=deep_scan, got %d %+v", code, body)
	}
	if code, body := call("POST", "/api/research/mode", `{"mode":"rapid_ingest"}`); code != 200 || body["research_mode"] != "rapid_ingest" {
		t.Fatalf("mode set expected rapid_ingest, got %d %+v", code, body)
	}
	if code, body := call("GET", "/api/research/status", ""); code != 200 || body["research_mode"] != "rapid_ingest" || body["intake_enabled"] != false {
		t.Fatalf("status after mode set must read back rapid_ingest, got %d %+v", code, body)
	}
	if code, _ := call("POST", "/api/research/mode", `{"mode":"turbo"}`); code != 400 {
		t.Fatalf("bogus mode expected 400, got %d", code)
	}
	if code, _ := call("POST", "/api/research/mode", `{bad json`); code != 400 {
		t.Fatalf("malformed mode body expected 400, got %d", code)
	}

	// VACUUM reports page counts on a scratch database.
	if code, body := call("POST", "/api/database/vacuum", ""); code != 200 || body["status"] != "ok" {
		t.Fatalf("vacuum expected ok, got %d %+v", code, body)
	} else if _, ok := body["page_count_after"].(float64); !ok {
		t.Fatalf("vacuum must report page_count_after, got %+v", body)
	}

	// A second overlapping VACUUM must get an explicit 409, never a
	// silent queue or a bare ok (P1 2026-12-21: vacuum lock contention).
	vacuumMu.Lock()
	func() {
		defer vacuumMu.Unlock()
		if code, body := call("POST", "/api/database/vacuum", ""); code != 409 {
			t.Fatalf("overlapping vacuum expected 409, got %d %+v", code, body)
		} else if _, ok := body["error"].(string); !ok || body["error"] == "" {
			t.Fatalf("overlapping vacuum must carry a non-empty error, got %+v", body)
		}
	}()
}

func TestControlEndpointsNeedDB(t *testing.T) {
	oldDB, oldBorg := database.DB, database.BorgDB
	database.DB, database.BorgDB = nil, nil
	defer func() { database.DB, database.BorgDB = oldDB, oldBorg }()

	app := fiber.New()
	RegisterRoutes(app)

	// The HUD banners surface the `error` field, so every control POST must
	// fail with that shape — never a bare ok or an empty body.
	for _, tc := range []struct{ path, body string }{
		{"/api/research/start", ""},
		{"/api/research/stop", ""},
		{"/api/research/mode", `{"mode":"deep_scan"}`},
		{"/api/categories/refresh", ""},
		{"/api/bookmarks/deduplicate", ""},
		{"/api/database/vacuum", ""},
	} {
		var req *http.Request
		if tc.body == "" {
			req = httptest.NewRequest("POST", tc.path, nil)
		} else {
			req = httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("POST %s error: %v", tc.path, err)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != 500 {
			t.Fatalf("POST %s without DB expected 500, got %d", tc.path, resp.StatusCode)
		}
		msg, _ := body["error"].(string)
		if msg == "" {
			t.Fatalf("POST %s without DB must carry a non-empty error field, got %+v", tc.path, body)
		}
	}
}

func TestLiveRealDatabasesIntegration(t *testing.T) {
	// P0 guard (2026-12-21): this test used to open the live 60MB
	// bookmarks.db and crawl leading-wildcard LIKE searches against it,
	// hanging pure-Go SQLite past the 10m go test timeout. Default to a
	// scratch in-memory Borg DB so `go test ./...` stays fast and
	// deterministic; set BOBBYBOOKMARKS_LIVE_DB_TEST=1 to also exercise
	// the real files on a shelled session.
	if os.Getenv("BOBBYBOOKMARKS_LIVE_DB_TEST") == "1" {
		testLiveRealDatabases(t)
		return
	}

	prevDB, prevBorg, prevAtlas, prevCatalog := database.DB, database.BorgDB, database.AtlasDB, database.CatalogDB
	prevSchema, prevPath := database.IsBorgSchema, database.BookmarksDBPath
	defer func() {
		database.DB, database.BorgDB, database.AtlasDB, database.CatalogDB = prevDB, prevBorg, prevAtlas, prevCatalog
		database.IsBorgSchema, database.BookmarksDBPath = prevSchema, prevPath
	}()

	db, err := sqlx.Connect("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed opening scratch sqlite: %v", err)
	}
	defer db.Close()

	database.DB = db
	database.BorgDB = db
	database.AtlasDB = nil
	database.CatalogDB = nil
	database.BookmarksDBPath = ":memory:"
	database.EnsureSchema()
	database.IsBorgSchema = true
	if err := database.InitSkillEngine(db.DB); err != nil {
		t.Fatalf("InitSkillEngine failed: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO bookmarks (url, category, short_description, long_description, tags, research_level, innovation_score)
		VALUES
		('https://github.com/example/mcp-tool', 'AI Agents', 'mcp scratch harness', 'scratch', 'mcp,agents', 'borg', 92),
		('https://example.com/plain', 'Guides', 'plain scratch seed', 'scratch', 'docs', 'heuristic', 10),
		('https://example.com/failed', 'Guides', 'failed scratch seed', 'scratch', 'docs', 'failed', 1)`)
	if err != nil {
		t.Fatalf("seed scratch bookmarks failed: %v", err)
	}

	app := fiber.New()
	RegisterRoutes(app)

	for _, path := range []string{
		"/api/analytics/summary",
		"/api/analytics/timeline",
		"/api/analytics/categories",
		"/api/analytics/tags",
		"/api/analytics/graph",
		"/api/analytics/nebula",
		"/api/live-feed",
		"/api/system/logs",
		"/api/battle-cards",
		"/api/bookmarks?limit=5&q=mcp",
		"/api/research/status",
		"/api/skills",
		"/api/atlas/summary",
	} {
		req := httptest.NewRequest("GET", path, nil)
		resp, err := app.Test(req, 60000)
		if err != nil {
			t.Fatalf("GET %s error: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s expected 200, got %d", path, resp.StatusCode)
		}
	}

	req := httptest.NewRequest("GET", "/api/analytics/summary", nil)
	resp, err := app.Test(req, 60000)
	if err != nil {
		t.Fatalf("GET /api/analytics/summary error: %v", err)
	}
	defer resp.Body.Close()
	var summary map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
		t.Fatalf("decode summary failed: %v", err)
	}
	if int(summary["total"].(float64)) != 3 {
		t.Fatalf("expected total=3, got %v", summary["total"])
	}
	t.Logf("Scratch DB summary: total=%v, clusters=%v, atlas_entries=%v, mcp_catalog_entries=%v",
		summary["total"], summary["clusters"], summary["atlas_entries"], summary["mcp_catalog_entries"])
}

func testLiveRealDatabases(t *testing.T) {
	database.InitDB()
	database.EnsureSchema()

	app := fiber.New()
	RegisterRoutes(app)

	for _, path := range []string{
		"/api/analytics/summary",
		"/api/analytics/timeline",
		"/api/analytics/categories",
		"/api/analytics/tags",
		"/api/analytics/graph",
		"/api/analytics/nebula",
		"/api/live-feed",
		"/api/system/logs",
		"/api/battle-cards",
		"/api/bookmarks?limit=5&q=mcp",
		"/api/research/status",
		"/api/skills",
		"/api/atlas/summary",
	} {
		req := httptest.NewRequest("GET", path, nil)
		resp, err := app.Test(req, 60000)
		if err != nil {
			t.Fatalf("GET %s error: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s expected 200, got %d", path, resp.StatusCode)
		}
	}

	req := httptest.NewRequest("GET", "/api/analytics/summary", nil)
	resp, _ := app.Test(req, 60000)
	defer resp.Body.Close()
	var summary map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&summary)
	t.Logf("Live DB summary: total=%v, clusters=%v, atlas_entries=%v, mcp_catalog_entries=%v",
		summary["total"], summary["clusters"], summary["atlas_entries"], summary["mcp_catalog_entries"])
}
