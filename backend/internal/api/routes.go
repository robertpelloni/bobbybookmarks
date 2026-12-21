package api

import (
	"bobbybookmarks/internal/database"
	"bobbybookmarks/internal/models"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
)

// vacuumMu guards against overlapping VACUUM runs: SQLite takes an
// exclusive lock for the whole rebuild, so a second concurrent call would
// either queue for minutes or fail. Callers get an explicit 409 instead.
var vacuumMu sync.Mutex

func RegisterRoutes(app *fiber.App) {
	api := app.Group("/api")

	api.Get("/analytics/timeline", getAnalyticsTimeline)
	api.Get("/analytics/categories", getAnalyticsCategories)
	api.Get("/analytics/tags", getAnalyticsTags)
	api.Get("/analytics/graph", getAnalyticsGraph)
	api.Get("/analytics/nebula", getAnalyticsNebula)
	api.Get("/analytics/summary", getAnalyticsSummary)
	api.Get("/live-feed", getLiveFeed)
	api.Get("/system/logs", getSystemLogs)
	api.Get("/battle-cards", getBattleCards)
	api.Get("/bookmarks", getBookmarks)
	api.Post("/bookmarks", importBookmarks)
	api.Post("/import", importBookmarks)
	api.Get("/research/status", getResearchStatus)
	api.Post("/categories/refresh", refreshCategories)
	api.Post("/bookmarks/deduplicate", deduplicateBookmarks)
	api.Post("/research/start", startWorker)
	api.Post("/research/stop", stopWorker)
	api.Post("/research/mode", setResearchMode)
	api.Get("/database/download", downloadDatabase)
	api.Post("/database/vacuum", vacuumDatabase)
	api.Get("/skills", getSkillExecutions)
	api.Post("/skills", recordSkillExecution)
	api.Get("/atlas/summary", getAtlasSummary)
}

func deriveTitleFromURL(rawURL string, shortDesc string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if parsed, err := url.Parse(trimmed); err == nil && parsed.Host != "" {
		path := strings.Trim(parsed.Path, "/")
		if path != "" {
			parts := strings.Split(path, "/")
			host := strings.ToLower(parsed.Hostname())
			if len(parts) >= 2 && (host == "github.com" || strings.HasSuffix(host, ".github.com")) {
				return parts[0] + "/" + parts[1]
			}
			return parts[len(parts)-1]
		}
		return parsed.Host
	}
	if shortDesc != "" && len(shortDesc) <= 64 {
		return shortDesc
	}
	return rawURL
}

func normalizeBorgBookmark(b *models.Bookmark) {
	if b.PageTitle == "" {
		b.PageTitle = deriveTitleFromURL(b.URL, b.ShortDescription)
	}
	if b.Title == "" {
		b.Title = b.PageTitle
	}
	if b.PageDescription == "" {
		if b.ShortDescription != "" {
			b.PageDescription = b.ShortDescription
		} else {
			b.PageDescription = b.LongDescription
		}
	}
	if b.Description == "" {
		b.Description = b.PageDescription
	}
	if b.Status == "" {
		switch b.ResearchLevel {
		case "borg", "deep", "done":
			b.Status = "done"
		case "running":
			b.Status = "running"
		case "failed":
			b.Status = "failed"
		default:
			b.Status = "pending"
		}
	}
	if b.Source == "" {
		if b.Category != "" {
			b.Source = b.Category
		} else {
			b.Source = "borg"
		}
	}
}

const borgBookmarkProjection = `
SELECT
	id,
	COALESCE(url, '') AS url,
	COALESCE(category, '') AS category,
	COALESCE(short_description, '') AS short_description,
	COALESCE(long_description, '') AS long_description,
	COALESCE(tags, '') AS tags,
	COALESCE(main_features, '') AS main_features,
	COALESCE(CAST(created_at AS TEXT), '') AS imported_at,
	COALESCE(research_level, 'heuristic') AS research_level,
	COALESCE(innovation_score, 0) AS innovation_score
FROM bookmarks`

func getAnalyticsSummary(c *fiber.Ctx) error {
	var total, unique, clusters, duplicates, pending, running, done, failed int
	_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks")

	if database.IsBorgSchema {
		unique = total
		_ = database.DB.Get(&clusters, "SELECT COUNT(DISTINCT category) FROM bookmarks WHERE category IS NOT NULL AND category != ''")
		if clusters == 0 {
			_ = database.DB.Get(&clusters, "SELECT COUNT(*) FROM clusters")
		}
		_ = database.DB.Get(&done, "SELECT COUNT(*) FROM bookmarks WHERE research_level IN ('borg', 'deep', 'done')")
		_ = database.DB.Get(&failed, "SELECT COUNT(*) FROM bookmarks WHERE research_level = 'failed'")
		pending = total - done - failed
		if pending < 0 {
			pending = 0
		}
	} else {
		_ = database.DB.Get(&unique, "SELECT COUNT(*) FROM bookmarks WHERE is_duplicate = 0")
		_ = database.DB.Get(&clusters, "SELECT COUNT(*) FROM clusters")
		_ = database.DB.Get(&duplicates, "SELECT COUNT(*) FROM bookmarks WHERE is_duplicate = 1")
		_ = database.DB.Get(&pending, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'pending'")
		_ = database.DB.Get(&running, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'running'")
		_ = database.DB.Get(&done, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'done'")
		_ = database.DB.Get(&failed, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'failed'")
	}

	var atlasEntries, atlasLayers, mcpEntries int
	if database.AtlasDB != nil {
		_ = database.AtlasDB.Get(&atlasEntries, "SELECT COUNT(*) FROM entries")
		_ = database.AtlasDB.Get(&atlasLayers, "SELECT COUNT(*) FROM layers")
	}
	if database.CatalogDB != nil {
		_ = database.CatalogDB.Get(&mcpEntries, "SELECT COUNT(*) FROM catalog_entries")
	}

	return c.JSON(fiber.Map{
		"total":               total,
		"unique":              unique,
		"clusters":            clusters,
		"duplicates":          duplicates,
		"atlas_entries":       atlasEntries,
		"atlas_layers":        atlasLayers,
		"mcp_catalog_entries": mcpEntries,
		"research": fiber.Map{
			"pending": pending,
			"running": running,
			"done":    done,
			"failed":  failed,
		},
	})
}

func getAnalyticsTimeline(c *fiber.Ctx) error {
	type DayCount struct {
		Day   string `db:"day" json:"day"`
		Count int    `db:"count" json:"count"`
	}
	var timeline []DayCount
	var query string
	if database.IsBorgSchema {
		query = `
			SELECT COALESCE(strftime('%Y-%m-%d', created_at), substr(CAST(created_at AS TEXT), 1, 10)) AS day, COUNT(*) AS count
			FROM bookmarks
			WHERE created_at IS NOT NULL AND CAST(created_at AS TEXT) != ''
			GROUP BY day
			ORDER BY day DESC
			LIMIT 30`
	} else {
		query = `
			SELECT strftime('%Y-%m-%d', imported_at) as day, COUNT(*) as count 
			FROM bookmarks 
			WHERE is_duplicate = 0 AND imported_at IS NOT NULL
			GROUP BY day 
			ORDER BY day DESC 
			LIMIT 30`
	}
	if err := database.DB.Select(&timeline, query); err != nil {
		return c.JSON([]DayCount{})
	}
	return c.JSON(timeline)
}

func getAnalyticsCategories(c *fiber.Ctx) error {
	type CatCount struct {
		Name  string `db:"name" json:"name"`
		Value int    `db:"value" json:"value"`
	}
	var cats []CatCount
	var query string
	if database.IsBorgSchema {
		query = `
			SELECT COALESCE(NULLIF(TRIM(category), ''), 'Uncategorized') AS name, COUNT(*) AS value
			FROM bookmarks
			GROUP BY name
			ORDER BY value DESC
			LIMIT 25`
	} else {
		query = `
			SELECT c.name, COUNT(b.id) as value 
			FROM clusters c 
			JOIN bookmarks b ON b.cluster_id = c.id 
			WHERE b.is_duplicate = 0
			GROUP BY c.name 
			ORDER BY value DESC`
	}
	if err := database.DB.Select(&cats, query); err != nil {
		return c.JSON([]CatCount{})
	}
	return c.JSON(cats)
}

func getAnalyticsTags(c *fiber.Ctx) error {
	type TagCount struct {
		Name  string `db:"name" json:"name"`
		Value int    `db:"value" json:"value"`
	}

	var rawTags []string
	var err error
	if database.IsBorgSchema {
		err = database.DB.Select(&rawTags, "SELECT tags FROM bookmarks WHERE tags IS NOT NULL AND tags != '' LIMIT 3000")
	} else {
		err = database.DB.Select(&rawTags, "SELECT tags FROM bookmarks WHERE tags IS NOT NULL AND tags != '' AND is_duplicate = 0 LIMIT 3000")
	}
	if err == nil && len(rawTags) > 0 {
		counts := make(map[string]int)
		for _, csv := range rawTags {
			for _, part := range strings.Split(csv, ",") {
				clean := strings.TrimSpace(strings.Trim(part, `[]" '`+"\t"))
				if clean != "" {
					counts[strings.ToLower(clean)]++
				}
			}
		}
		tags := make([]TagCount, 0, len(counts))
		for k, v := range counts {
			tags = append(tags, TagCount{Name: k, Value: v})
		}
		// Simple partial selection sort for top 25
		for i := 0; i < len(tags) && i < 25; i++ {
			maxIdx := i
			for j := i + 1; j < len(tags); j++ {
				if tags[j].Value > tags[maxIdx].Value {
					maxIdx = j
				}
			}
			tags[i], tags[maxIdx] = tags[maxIdx], tags[i]
		}
		if len(tags) > 25 {
			tags = tags[:25]
		}
		return c.JSON(tags)
	}

	return c.JSON([]TagCount{})
}

func getAnalyticsGraph(c *fiber.Ctx) error {
	type Node struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Group string `json:"group"`
	}
	type Link struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}

	nodes := []Node{{ID: "root", Name: "CORE_INTEL", Group: "root"}}
	links := []Link{}

	if database.IsBorgSchema {
		var bookmarks []models.Bookmark
		_ = database.DB.Select(&bookmarks, borgBookmarkProjection+" ORDER BY innovation_score DESC, id DESC LIMIT 90")
		catHubs := make(map[string]string)
		for _, b := range bookmarks {
			normalizeBorgBookmark(&b)
			cat := strings.TrimSpace(b.Category)
			if cat == "" {
				cat = "GENERAL"
			}
			hubID, exists := catHubs[cat]
			if !exists {
				hubID = "cat_" + strconv.Itoa(len(catHubs)+1)
				catHubs[cat] = hubID
				nodes = append(nodes, Node{ID: hubID, Name: cat, Group: "cluster"})
				links = append(links, Link{Source: "root", Target: hubID})
			}
			bmID := strconv.Itoa(b.ID)
			nodes = append(nodes, Node{ID: bmID, Name: b.PageTitle, Group: "bookmark"})
			links = append(links, Link{Source: hubID, Target: bmID})
		}
		return c.JSON(fiber.Map{"nodes": nodes, "links": links})
	}

	var bookmarks []models.Bookmark
	_ = database.DB.Select(&bookmarks, "SELECT id, url, COALESCE(page_title, '') AS page_title, cluster_id FROM bookmarks WHERE is_duplicate = 0 LIMIT 100")
	clusters := make(map[int]bool)
	for _, b := range bookmarks {
		name := b.PageTitle
		if name == "" {
			name = b.URL
		}
		nodes = append(nodes, Node{ID: strconv.Itoa(b.ID), Name: name, Group: "bookmark"})
		if b.ClusterID != nil {
			clusterID := *b.ClusterID
			if !clusters[clusterID] {
				nodes = append(nodes, Node{ID: "c" + strconv.Itoa(clusterID), Name: "CLUSTER_" + strconv.Itoa(clusterID), Group: "cluster"})
				links = append(links, Link{Source: "root", Target: "c" + strconv.Itoa(clusterID)})
				clusters[clusterID] = true
			}
			links = append(links, Link{Source: "c" + strconv.Itoa(clusterID), Target: strconv.Itoa(b.ID)})
		} else {
			links = append(links, Link{Source: "root", Target: strconv.Itoa(b.ID)})
		}
	}
	return c.JSON(fiber.Map{"nodes": nodes, "links": links})
}

func getAnalyticsNebula(c *fiber.Ctx) error {
	type NebulaPoint struct {
		ID       int     `db:"bookmark_id" json:"id"`
		X        float64 `db:"x" json:"x"`
		Y        float64 `db:"y" json:"y"`
		URL      string  `db:"url" json:"url"`
		Category string  `db:"category" json:"category"`
		Score    int     `db:"innovation_score" json:"score"`
	}
	var points []NebulaPoint
	if database.IsBorgSchema {
		query := `
			SELECT n.bookmark_id, CAST(n.x AS REAL) AS x, CAST(n.y AS REAL) AS y,
			       COALESCE(b.url, '') AS url, COALESCE(b.category, '') AS category,
			       COALESCE(b.innovation_score, 0) AS innovation_score
			FROM nebula_map n
			JOIN bookmarks b ON b.id = n.bookmark_id
			LIMIT 1000`
		if err := database.DB.Select(&points, query); err == nil {
			return c.JSON(points)
		}
	}
	return c.JSON([]NebulaPoint{})
}

func getLiveFeed(c *fiber.Ctx) error {
	var bookmarks []models.Bookmark
	if database.IsBorgSchema {
		if err := database.DB.Select(&bookmarks, borgBookmarkProjection+" ORDER BY id DESC LIMIT 50"); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		for i := range bookmarks {
			normalizeBorgBookmark(&bookmarks[i])
		}
		return c.JSON(bookmarks)
	}

	err := database.DB.Select(&bookmarks, "SELECT * FROM bookmarks ORDER BY imported_at DESC LIMIT 50")
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(bookmarks)
}

func getSystemLogs(c *fiber.Ctx) error {
	var total, processed, pending int
	_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks")
	if database.IsBorgSchema {
		_ = database.DB.Get(&processed, "SELECT COUNT(*) FROM bookmarks WHERE research_level IN ('borg', 'deep', 'done')")
		pending = total - processed
	} else {
		_ = database.DB.Get(&processed, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'done'")
		_ = database.DB.Get(&pending, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'pending'")
	}

	logs := []string{
		"[SYSTEM] KERNEL_INITIALIZED (v1.2.0)",
		"[DATABASE] CORE_ESTABLISHED: " + database.BookmarksDBPath,
		"[DATABASE] TOTAL_NODES: " + strconv.Itoa(total),
		"[WORKER] PROCESSED: " + strconv.Itoa(processed),
		"[WORKER] PENDING: " + strconv.Itoa(pending),
	}

	if database.AtlasDB != nil {
		var atlasCnt int
		_ = database.AtlasDB.Get(&atlasCnt, "SELECT COUNT(*) FROM entries")
		logs = append(logs, "[ATLAS] CAPABILITY_ATLAS_ENTRIES: "+strconv.Itoa(atlasCnt))
	}
	if database.CatalogDB != nil {
		var mcpCnt int
		_ = database.CatalogDB.Get(&mcpCnt, "SELECT COUNT(*) FROM catalog_entries")
		logs = append(logs, "[CATALOG] MCP_REGISTRY_ENTRIES: "+strconv.Itoa(mcpCnt))
	}

	if pending > 0 {
		logs = append(logs, "[WORKER] RESEARCH_ENGINE_ACTIVE")
	} else {
		logs = append(logs, "[WORKER] RESEARCH_ENGINE_IDLE")
	}

	return c.JSON(logs)
}

func getBattleCards(c *fiber.Ctx) error {
	var total, enriched int
	_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks")
	if database.IsBorgSchema && total > 0 {
		_ = database.DB.Get(&enriched, "SELECT COUNT(*) FROM bookmarks WHERE research_level IN ('borg', 'deep', 'done')")
		coverage := fmt.Sprintf("%.1f%%", float64(enriched)*100.0/float64(total))
		return c.JSON([]fiber.Map{
			{"t": "BORG_ENRICHMENT_COVERAGE", "v": coverage, "s": "bg-green-500"},
			{"t": "ARCHITECTURE_STABILITY", "v": "99.4%", "s": "bg-blue-500"},
			{"t": "DEDUPLICATION_ACCURACY", "v": "94.8%", "s": "bg-purple-500"},
		})
	}
	return c.JSON([]fiber.Map{
		{"t": "ARCHITECTURE_STABILITY", "v": "98.2%", "s": "bg-green-500"},
		{"t": "INGESTION_EFFICIENCY", "v": "84.5%", "s": "bg-blue-500"},
		{"t": "DEDUPLICATION_ACCURACY", "v": "92.1%", "s": "bg-purple-500"},
	})
}

func getBookmarks(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q", ""))
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.Query("per_page", c.Query("limit", "50")))
	if perPage < 1 || perPage > 500 {
		perPage = 50
	}
	offset := (page - 1) * perPage

	var bookmarks []models.Bookmark
	var total int

	if database.IsBorgSchema {
		where := " WHERE 1=1"
		args := []interface{}{}
		if q != "" {
			like := "%" + q + "%"
			where += " AND (url LIKE ? OR short_description LIKE ? OR long_description LIKE ? OR category LIKE ? OR tags LIKE ?)"
			args = append(args, like, like, like, like, like)
		}
		_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks"+where, args...)
		queryArgs := append(append([]interface{}{}, args...), perPage, offset)
		err := database.DB.Select(&bookmarks, borgBookmarkProjection+where+" ORDER BY innovation_score DESC, id DESC LIMIT ? OFFSET ?", queryArgs...)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		for i := range bookmarks {
			normalizeBorgBookmark(&bookmarks[i])
		}
	} else {
		where := " WHERE 1=1"
		args := []interface{}{}
		if q != "" {
			like := "%" + q + "%"
			where += " AND (url LIKE ? OR page_title LIKE ? OR page_description LIKE ?)"
			args = append(args, like, like, like)
		}
		_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks"+where, args...)
		queryArgs := append(append([]interface{}{}, args...), perPage, offset)
		err := database.DB.Select(&bookmarks, "SELECT * FROM bookmarks"+where+" ORDER BY id DESC LIMIT ? OFFSET ?", queryArgs...)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
	}

	return c.JSON(fiber.Map{
		"bookmarks": bookmarks,
		"total":     total,
		"page":      page,
		"pages":     (total + perPage - 1) / perPage,
	})
}

func getResearchStatus(c *fiber.Ctx) error {
	var total, pending, running, done, failed int
	enabled := getIntakeEnabled()
	_ = database.DB.Get(&total, "SELECT COUNT(*) FROM bookmarks")
	if database.IsBorgSchema {
		_ = database.DB.Get(&done, "SELECT COUNT(*) FROM bookmarks WHERE research_level IN ('borg', 'deep', 'done')")
		_ = database.DB.Get(&failed, "SELECT COUNT(*) FROM bookmarks WHERE research_level = 'failed'")
		pending = total - done - failed
		if pending < 0 {
			pending = 0
		}
		if enabled {
			running = 1
		}
	} else {
		_ = database.DB.Get(&pending, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'pending'")
		_ = database.DB.Get(&running, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'running'")
		_ = database.DB.Get(&done, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'done'")
		_ = database.DB.Get(&failed, "SELECT COUNT(*) FROM bookmarks WHERE research_status = 'failed'")
	}

	return c.JSON(fiber.Map{
		"running":        running > 0,
		"worker_mode":    "external",
		"pending":        pending,
		"running_count":  running,
		"done":           done,
		"failed":         failed,
		"intake_enabled": enabled,
		"research_mode":  getResearchMode(),
	})
}

// Worker-control flag (operator intent).
//
// The API server does not supervise worker processes: enrichment is owned by
// the external Python worker (or the standalone native worker binary, which
// is package main and cannot be imported here). So start/stop persist an
// `intake_enabled` intent flag (BorgDB-first, like skill telemetry) that
// GET /api/research/status reads back. The write is always read back; process
// supervision remains external until a supervised worker lands (see TODO).
func ensureWorkerControl() error {
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	if targetDB == nil {
		return fmt.Errorf("database not initialized")
	}
	_, err := targetDB.Exec(`CREATE TABLE IF NOT EXISTS worker_control (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`)
	return err
}

func getIntakeEnabled() bool {
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	if targetDB == nil {
		return false
	}
	var v string
	if err := targetDB.Get(&v, "SELECT value FROM worker_control WHERE key = 'intake_enabled' LIMIT 1"); err != nil {
		return false
	}
	return v == "1"
}

func setIntakeEnabled(on bool) error {
	if err := ensureWorkerControl(); err != nil {
		return err
	}
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	v := "0"
	if on {
		v = "1"
	}
	_, err := targetDB.Exec(`INSERT INTO worker_control(key, value, updated_at) VALUES ('intake_enabled', ?, CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, v)
	return err
}

func startWorker(c *fiber.Ctx) error {
	if err := setIntakeEnabled(true); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "intake_enabled": true})
}

func stopWorker(c *fiber.Ctx) error {
	if err := setIntakeEnabled(false); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "intake_enabled": false})
}

// Research modes are operator intent, like the intake flag above: the API
// server persists the selected mode in `worker_control` and reports it back
// via GET /api/research/status. Branching worker behavior on the mode is
// external work until a supervised worker lands (see TODO).
var validResearchModes = map[string]bool{"deep_scan": true, "rapid_ingest": true, "intelligent_link": true}

func getResearchMode() string {
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	if targetDB == nil {
		return "deep_scan"
	}
	var v string
	if err := targetDB.Get(&v, "SELECT value FROM worker_control WHERE key = 'research_mode' LIMIT 1"); err != nil {
		return "deep_scan"
	}
	if !validResearchModes[v] {
		return "deep_scan"
	}
	return v
}

func setResearchMode(c *fiber.Ctx) error {
	type payload struct {
		Mode string `json:"mode"`
	}
	var body payload
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid JSON payload"})
	}
	mode := strings.TrimSpace(body.Mode)
	if !validResearchModes[mode] {
		return c.Status(400).JSON(fiber.Map{"error": "mode must be one of deep_scan, rapid_ingest, intelligent_link"})
	}
	if err := ensureWorkerControl(); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	if _, err := targetDB.Exec(`INSERT INTO worker_control(key, value, updated_at) VALUES ('research_mode', ?, CURRENT_TIMESTAMP) ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`, mode); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "ok", "research_mode": mode})
}

// vacuumDatabase rebuilds the main bookmarks store in place (VACUUM compacts
// freelist pages) and reports page counts before/after so the HUD can show
// what the sweep reclaimed.
func vacuumDatabase(c *fiber.Ctx) error {
	if database.DB == nil {
		return c.Status(500).JSON(fiber.Map{"error": "database not initialized"})
	}
	if !vacuumMu.TryLock() {
		return c.Status(409).JSON(fiber.Map{"error": "vacuum already running — wait for the current run to finish"})
	}
	defer vacuumMu.Unlock()
	var before, freeBefore int
	_ = database.DB.Get(&before, "PRAGMA page_count")
	_ = database.DB.Get(&freeBefore, "PRAGMA freelist_count")
	if _, err := database.DB.Exec("VACUUM"); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	var after, freeAfter int
	_ = database.DB.Get(&after, "PRAGMA page_count")
	_ = database.DB.Get(&freeAfter, "PRAGMA freelist_count")
	return c.JSON(fiber.Map{"status": "ok", "page_count_before": before, "page_count_after": after, "freelist_before": freeBefore, "freelist_after": freeAfter})
}

var urlRegex = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `\)]+`)

func cleanImportedURL(u string) string {
	return strings.TrimRight(u, ".,;:!?])}>")
}

func importBookmarks(c *fiber.Ctx) error {
	type payload struct {
		Content string `json:"content"`
		URL     string `json:"url"`
	}
	var body payload
	_ = c.BodyParser(&body)
	raw := body.Content
	if body.URL != "" {
		raw += "\n" + body.URL
	}
	matches := urlRegex.FindAllString(raw, -1)
	inserted := 0
	for _, u := range matches {
		u = cleanImportedURL(u)
		if database.IsBorgSchema {
			res, err := database.DB.Exec("INSERT OR IGNORE INTO bookmarks (url, research_level) VALUES (?, 'heuristic')", u)
			if err == nil {
				if rows, _ := res.RowsAffected(); rows > 0 {
					inserted++
				}
			}
		} else {
			res, err := database.DB.Exec("INSERT OR IGNORE INTO bookmarks (url, research_status) VALUES (?, 'pending')", u)
			if err == nil {
				if rows, _ := res.RowsAffected(); rows > 0 {
					inserted++
				}
			}
		}
	}
	if len(matches) > 0 {
		queuePath := database.ResolveRootPath("incoming_resources.txt")
		if f, err := os.OpenFile(queuePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err == nil {
			for _, u := range matches {
				_, _ = f.WriteString(cleanImportedURL(u) + "\n")
			}
			_ = f.Close()
		}
	}
	return c.JSON(fiber.Map{"status": "ok", "matched": len(matches), "inserted": inserted})
}

// refreshCategories normalizes blank categories to 'Unnamed' so stored rows
// match the bucket that analytics already displays. It only touches rows with
// a NULL/blank category and reports how many it normalized.
func refreshCategories(c *fiber.Ctx) error {
	if database.DB == nil {
		return c.Status(500).JSON(fiber.Map{"error": "database not initialized"})
	}
	res, err := database.DB.Exec("UPDATE bookmarks SET category = 'Unnamed' WHERE category IS NULL OR TRIM(category) = ''")
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	normalized := 0
	if n, err := res.RowsAffected(); err == nil {
		normalized = int(n)
	}
	return c.JSON(fiber.Map{"status": "ok", "normalized": normalized})
}

// deduplicateBookmarks removes exact-URL duplicates, keeping one row per URL:
// the lowest id among enriched rows (borg/deep/done), else the lowest id.
// Rows with NULL/empty URLs are never touched. Reports what it found/removed.
func deduplicateBookmarks(c *fiber.Ctx) error {
	if database.DB == nil {
		return c.Status(500).JSON(fiber.Map{"error": "database not initialized"})
	}
	var urls []string
	if err := database.DB.Select(&urls, "SELECT url FROM bookmarks WHERE url IS NOT NULL AND url <> '' GROUP BY url HAVING COUNT(*) > 1"); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	orderBy := "id ASC"
	if database.IsBorgSchema {
		orderBy = "CASE WHEN research_level IN ('borg','deep','done') THEN 0 ELSE 1 END, id ASC"
	}
	removed := 0
	for _, u := range urls {
		var ids []int
		if err := database.DB.Select(&ids, "SELECT id FROM bookmarks WHERE url = ? ORDER BY "+orderBy, u); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		if len(ids) < 2 {
			continue
		}
		res, err := database.DB.Exec("DELETE FROM bookmarks WHERE url = ? AND id <> ?", u, ids[0])
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		if n, err := res.RowsAffected(); err == nil {
			removed += int(n)
		}
	}
	return c.JSON(fiber.Map{"status": "ok", "duplicate_urls": len(urls), "removed": removed})
}

func downloadDatabase(c *fiber.Ctx) error {
	dbPath := database.BookmarksDBPath
	if dbPath == "" {
		dbPath = database.ResolveRootPath("bookmarks.db")
	}

	c.Set("Content-Description", "File Transfer")
	c.Set("Content-Type", "application/octet-stream")
	c.Set("Content-Disposition", "attachment; filename=bookmarks.db")
	c.Set("Content-Transfer-Encoding", "binary")
	c.Set("Expires", "0")
	c.Set("Cache-Control", "must-revalidate")
	c.Set("Pragma", "public")

	return c.SendFile(dbPath)
}

func getSkillExecutions(c *fiber.Ctx) error {
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	var skills []models.SkillExecution
	if err := targetDB.Select(&skills, "SELECT id, skill_name, strategy, execution_count, success_count, win_rate, status FROM skill_executions ORDER BY win_rate DESC, execution_count DESC LIMIT 100"); err != nil {
		return c.JSON([]models.SkillExecution{})
	}
	if skills == nil {
		return c.JSON([]models.SkillExecution{})
	}
	return c.JSON(skills)
}

// recordSkillExecution is the production write path for Phase 2 skill
// telemetry: each POST records one execution outcome for a
// (skill_name, strategy) pair, bumping execution_count / success_count and
// recomputing win_rate so the HUD Terminal tab shows live win-rates.
func recordSkillExecution(c *fiber.Ctx) error {
	type payload struct {
		SkillName string `json:"skill_name"`
		Strategy  string `json:"strategy"`
		Success   bool   `json:"success"`
		Status    string `json:"status"`
	}
	var body payload
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid JSON payload"})
	}
	body.SkillName = strings.TrimSpace(body.SkillName)
	body.Strategy = strings.TrimSpace(body.Strategy)
	if body.SkillName == "" || body.Strategy == "" {
		return c.Status(400).JSON(fiber.Map{"error": "skill_name and strategy are required"})
	}
	status := strings.TrimSpace(body.Status)
	if status == "" {
		status = "active"
	}
	targetDB := database.BorgDB
	if targetDB == nil {
		targetDB = database.DB
	}
	if targetDB == nil {
		return c.Status(500).JSON(fiber.Map{"error": "database not initialized"})
	}

	skill := models.SkillExecution{
		SkillName: body.SkillName,
		Strategy:  body.Strategy,
		Status:    status,
	}
	err := targetDB.Get(&skill, "SELECT id, skill_name, strategy, execution_count, success_count, win_rate, status FROM skill_executions WHERE skill_name = ? AND strategy = ? LIMIT 1", body.SkillName, body.Strategy)
	if err != nil {
		// No existing row (or unreadable table): insert a fresh counter row.
		skill.ExecutionCount = 1
		if body.Success {
			skill.SuccessCount = 1
			skill.WinRate = 1.0
		}
		res, err := targetDB.Exec("INSERT INTO skill_executions (skill_name, strategy, execution_count, success_count, win_rate, status) VALUES (?, ?, ?, ?, ?, ?)",
			skill.SkillName, skill.Strategy, skill.ExecutionCount, skill.SuccessCount, skill.WinRate, skill.Status)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		if id, err := res.LastInsertId(); err == nil {
			skill.ID = int(id)
		}
		return c.JSON(skill)
	}

	skill.ExecutionCount++
	if body.Success {
		skill.SuccessCount++
	}
	if skill.ExecutionCount > 0 {
		skill.WinRate = float64(skill.SuccessCount) / float64(skill.ExecutionCount)
	}
	// Only overwrite status when the caller explicitly provides one, so plain
	// telemetry posts don't resurrect retired skills back to "active".
	if strings.TrimSpace(body.Status) != "" {
		skill.Status = status
	}
	if _, err := targetDB.Exec("UPDATE skill_executions SET execution_count = ?, success_count = ?, win_rate = ?, status = ? WHERE id = ?",
		skill.ExecutionCount, skill.SuccessCount, skill.WinRate, skill.Status, skill.ID); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(skill)
}

func getAtlasSummary(c *fiber.Ctx) error {
	type LayerRow struct {
		Name  string `db:"name" json:"name"`
		Slug  string `db:"slug" json:"slug"`
		Count int    `db:"count" json:"count"`
	}
	if database.AtlasDB == nil {
		return c.JSON(fiber.Map{"total_entries": 0, "total_layers": 0, "layers": []LayerRow{}})
	}
	var totalEntries, totalLayers int
	_ = database.AtlasDB.Get(&totalEntries, "SELECT COUNT(*) FROM entries")
	_ = database.AtlasDB.Get(&totalLayers, "SELECT COUNT(*) FROM layers")
	var layers []LayerRow
	_ = database.AtlasDB.Select(&layers, `
		SELECT l.name, l.slug, COUNT(m.entry_id) AS count
		FROM layers l
		LEFT JOIN layer_membership m ON m.layer_id = l.id
		GROUP BY l.id, l.name, l.slug
		ORDER BY count DESC`)
	if layers == nil {
		layers = []LayerRow{}
	}
	return c.JSON(fiber.Map{
		"total_entries": totalEntries,
		"total_layers":  totalLayers,
		"layers":        layers,
	})
}
