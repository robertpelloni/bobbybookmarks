package database

import (
	"log"
	"os"
	"path/filepath"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

var DB *sqlx.DB
var ArchiveDB *sqlx.DB
var ResolvedDBPath string
var ResolvedArchivePath string

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func resolveDBPath(name string) string {
	if name == "bookmarks.db" {
		if v := os.Getenv("BOBBY_DB"); v != "" {
			return v
		}
	}
	cands := []string{}
	cands = append(cands, filepath.Join(string(filepath.Separator)+"data", name))
	if exe, err := os.Executable(); err == nil {
		ed := filepath.Dir(exe)
		cands = append(cands, filepath.Join(ed, name))
		cands = append(cands, filepath.Join(ed, "..", name))
		cands = append(cands, filepath.Join(ed, "..", "..", name))
	}
	if cwd, err := os.Getwd(); err == nil {
		cands = append(cands, filepath.Join(cwd, name))
		cands = append(cands, filepath.Join(cwd, "..", name))
	}
	cands = append(cands, name)
	for _, p := range cands {
		abs, _ := filepath.Abs(p)
		if fileExists(abs) {
			return abs
		}
	}
	if exe, err := os.Executable(); err == nil {
		abs, _ := filepath.Abs(filepath.Join(filepath.Dir(exe), "..", name))
		return abs
	}
	abs, _ := filepath.Abs(name)
	return abs
}

func InitDB() {
	var err error
	ResolvedDBPath = resolveDBPath("bookmarks.db")
	log.Println("Connecting to main database at " + ResolvedDBPath)
	DB, err = sqlx.Connect("sqlite", ResolvedDBPath)
	if err != nil {
		log.Fatalf("CRITICAL: Failed to connect to database: " + err.Error())
	}
	IsBorgSchema = DetectSchema(DB)
	log.Printf("Main database connected (BorgSchema=%v).", IsBorgSchema)

	ResolvedArchivePath = resolveDBPath("bookmarks_archive.db")
	log.Println("Connecting to archive database at " + ResolvedArchivePath)
	ArchiveDB, err = sqlx.Connect("sqlite", ResolvedArchivePath)
	if err != nil {
		log.Println("Archive DB unavailable, continuing without archive: " + err.Error())
		ArchiveDB = nil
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
	);
	`
	DB.MustExec(schema)
	migcols := []string{
		"ADD COLUMN title TEXT",
		"ADD COLUMN description TEXT",
		"ADD COLUMN page_title TEXT",
		"ADD COLUMN page_description TEXT",
		"ADD COLUMN research_status TEXT DEFAULT 'pending'",
		"ADD COLUMN imported_at DATETIME DEFAULT CURRENT_TIMESTAMP",
		"ADD COLUMN researched_at DATETIME",
		"ADD COLUMN cluster_id INTEGER",
		"ADD COLUMN source TEXT",
		"ADD COLUMN is_duplicate BOOLEAN DEFAULT 0",
		"ADD COLUMN original_id INTEGER",
	}
	for _, m := range migcols {
		_, _ = DB.Exec("ALTER TABLE bookmarks " + m)
	}
	_, _ = DB.Exec("UPDATE bookmarks SET is_duplicate = 0 WHERE is_duplicate IS NULL")
	_, _ = DB.Exec("UPDATE bookmarks SET research_status = 'pending' WHERE research_status IS NULL")
	_, _ = DB.Exec("UPDATE bookmarks SET imported_at = created_at WHERE imported_at IS NULL")
}
