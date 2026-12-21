package database

import (
	"log"
	"os"
	"path/filepath"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

var (
	DB              *sqlx.DB
	ArchiveDB       *sqlx.DB
	BorgDB          *sqlx.DB
	AtlasDB         *sqlx.DB
	CatalogDB       *sqlx.DB
	BookmarksDBPath string
	IsBorgSchema    bool
)

// ResolveRootPath locates an existing file/directory across the workspace root
// (., .., ../.., ../../..) first, falling back to container volume (/data).
func ResolveRootPath(rel string) string {
	candidates := []string{
		rel,
		filepath.Join("..", rel),
		filepath.Join("..", "..", rel),
		filepath.Join("..", "..", "..", rel),
		filepath.Join("/data", rel),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil {
			if info.IsDir() || info.Size() > 0 {
				return c
			}
		}
	}
	for _, c := range candidates[:4] {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return rel
}

// configureSQLitePool serializes access through a single pooled connection
// and sets a busy-timeout so short overlaps (e.g. a control write racing a
// live-view read) wait instead of failing fast with SQLITE_BUSY. Without
// this, a long exclusive operation like VACUUM makes concurrent endpoints
// return instant 500s/zeros (P1 2026-12-21: vacuum lock contention).
func configureSQLitePool(db *sqlx.DB) {
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		log.Printf("PRAGMA busy_timeout failed: %v", err)
	}
}

func connectOptionalDB(rel string) *sqlx.DB {
	p := ResolveRootPath(rel)
	if info, err := os.Stat(p); err != nil || info.Size() == 0 {
		return nil
	}
	db, err := sqlx.Connect("sqlite", p)
	if err != nil {
		log.Printf("Optional DB %s not connected: %v", p, err)
		return nil
	}
	configureSQLitePool(db)
	return db
}

func DetectSchema(db *sqlx.DB) bool {
	type colInfo struct {
		Cid        int     `db:"cid"`
		Name       string  `db:"name"`
		Type       string  `db:"type"`
		NotNull    int     `db:"notnull"`
		DfltValue  *string `db:"dflt_value"`
		PrimaryKey int     `db:"pk"`
	}
	var cols []colInfo
	if err := db.Select(&cols, "PRAGMA table_info(bookmarks)"); err != nil {
		return false
	}
	hasShortDesc := false
	hasResearchStatus := false
	for _, c := range cols {
		if c.Name == "short_description" || c.Name == "research_level" {
			hasShortDesc = true
		}
		if c.Name == "research_status" {
			hasResearchStatus = true
		}
	}
	return hasShortDesc && !hasResearchStatus
}

func InitDB() {
	var err error
	BookmarksDBPath = ResolveRootPath("bookmarks.db")
	log.Printf("Connecting to main database at %s...", BookmarksDBPath)
	DB, err = sqlx.Connect("sqlite", BookmarksDBPath)
	if err != nil {
		log.Fatalf("CRITICAL: Failed to connect to database %s: %v", BookmarksDBPath, err)
	}
	configureSQLitePool(DB)
	IsBorgSchema = DetectSchema(DB)
	log.Printf("Main database connected (BorgSchema=%v).", IsBorgSchema)

	ArchiveDB = connectOptionalDB("bookmarks_archive.db")
	BorgDB = connectOptionalDB("borg.db")
	AtlasDB = connectOptionalDB("atlas.db")
	CatalogDB = connectOptionalDB("catalog.db")

	if BorgDB != nil {
		_ = InitSkillEngine(BorgDB.DB)
	} else {
		_ = InitSkillEngine(DB.DB)
	}
	log.Println("Database initialization complete.")
}

func EnsureSchema() {
	var tableCount int
	_ = DB.Get(&tableCount, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='bookmarks'")
	if tableCount == 0 {
		schema := `
		CREATE TABLE IF NOT EXISTS bookmarks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT UNIQUE,
			category TEXT,
			short_description TEXT,
			long_description TEXT,
			tags TEXT,
			main_features TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			research_level TEXT DEFAULT 'heuristic',
			innovation_score INTEGER DEFAULT 0
		);`
		DB.MustExec(schema)
		IsBorgSchema = true
	}

	auxSchema := `
	CREATE TABLE IF NOT EXISTS clusters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE
	);
	CREATE TABLE IF NOT EXISTS tags (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE
	);`
	DB.MustExec(auxSchema)

	// P0 guard (2026-12-21): the live 60MB bookmarks.db had no indexes, so
	// COUNT(*) + leading-wildcard LIKE + ORDER BY innovation_score scans in
	// getBookmarks/getAnalytics* forced full-table reads under pure-Go
	// SQLite. IF NOT EXISTS keeps this idempotent; the first run on a
	// large file pays a one-time build, every query after is indexed.
	DB.MustExec(`CREATE INDEX IF NOT EXISTS idx_bookmarks_innovation_score ON bookmarks(innovation_score DESC, id DESC)`)
	DB.MustExec(`CREATE INDEX IF NOT EXISTS idx_bookmarks_category ON bookmarks(category)`)
	DB.MustExec(`CREATE INDEX IF NOT EXISTS idx_bookmarks_research_level ON bookmarks(research_level)`)
	DB.MustExec(`CREATE INDEX IF NOT EXISTS idx_bookmarks_url ON bookmarks(url)`)
}
