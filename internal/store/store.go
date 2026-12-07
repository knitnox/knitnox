// Package store owns the SQLite database: connection, migrations and every query.
// No other package writes SQL.
package store

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"knitnox/internal/secret"

	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

type Store struct {
	DB        *sql.DB
	Box       *secret.Box // encrypts API keys / MCP headers at rest
	UploadDir string      // image attachments live here
	path      string      // the database file
}

// keepBefore names the migrations that delete data for good. Before one of
// them changes a database that is already in use, a copy of the database is
// written next to it (CopyBefore), so that the step can be undone by hand.
// The copy holds the database only: uploaded files are not in it.
var keepBefore = map[string]bool{"020_single_user": true, "021_no_feed": true}

// CopyBefore is the file that holds the database as it was before the given
// migration ran.
func CopyBefore(dbPath, version string) string {
	return filepath.Join(filepath.Dir(dbPath), "knitnox-before-"+version+".db")
}

// Open opens (creating if needed) the database file and applies migrations.
func Open(path string, box *secret.Box) (*Store, error) {
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(10000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	s := &Store{DB: db, Box: box, UploadDir: filepath.Join(filepath.Dir(path), "uploads"), path: path}
	if err := os.MkdirAll(s.UploadDir, 0o700); err != nil {
		return nil, err
	}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// migrate applies every migrations/NNN_name.sql not yet recorded, in order.
func (s *Store) migrate() error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		return err
	}
	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	var kept bool
	var inUse int // migrations applied before this start: 0 on a new install
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&inUse); err != nil {
		return err
	}
	for _, f := range files {
		version := strings.TrimSuffix(filepath.Base(f), ".sql")
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if keepBefore[version] && inUse > 0 && !kept { // one copy per start: the first holds the oldest state
			if err := s.keepCopy(version); err != nil {
				return fmt.Errorf("%s deletes data, and the copy of the database that is kept first could not be written: %w", version, err)
			}
			kept = true
		}
		body, err := migrationFS.ReadFile(f)
		if err != nil {
			return err
		}
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", version, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version) VALUES (?)`, version); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// keepCopy writes the database as it is now to CopyBefore(version) and checks
// that the copy can be read. A copy that is already there is left alone: it is
// from an earlier attempt, and so from before anything was changed.
func (s *Store) keepCopy(version string) error {
	dest := CopyBefore(s.path, version)
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	if _, err := s.DB.Exec(`VACUUM INTO ?`, filepath.ToSlash(dest)); err != nil {
		os.Remove(dest)
		return err
	}
	if err := CheckDatabaseFile(dest); err != nil {
		os.Remove(dest)
		return err
	}
	return nil
}

// Now returns the current UTC time in the database's text format.
func Now() string { return FormatTime(time.Now()) }

func FormatTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05") }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
