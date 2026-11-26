// Package sqlitedb opens SQLite databases the way openkino uses them and
// applies embedded schema migrations. It is shared by the catalog and state
// stores and knows nothing about their schemas.
package sqlitedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // registers the pure-Go "sqlite" driver
)

// Options controls how a database is opened.
type Options struct {
	// ReadOnly opens the database without write access.
	ReadOnly bool
	// KeepJournalMode leaves the database's journal mode as it is instead
	// of switching it to WAL. Switching needs the file to itself, so a
	// writer that opens a file other connections have open (the server
	// updating catalog.db it is reading) must not switch.
	KeepJournalMode bool
	// NoSync turns fsync off (synchronous=OFF): for a new file that is
	// thrown away if writing it fails (a catalog build), synced by the
	// caller once it is complete. On a disk drive under btrfs each sync
	// costs 100ms or more.
	NoSync bool
	// BusyTimeout is how long a statement waits for another writer's lock.
	// Zero means 5 seconds. The CLI and the server can both write state.db.
	BusyTimeout time.Duration
	// Log, if set, hears slow statements and commits (SlowQuery or
	// longer), and transactions that waited long for a lock.
	Log *slog.Logger
	// Slow is the threshold for Log; zero means SlowQuery.
	Slow time.Duration
}

// Open opens (creating it unless read-only) the SQLite database at path with
// foreign keys on, WAL journaling and immediate write transactions, so two
// processes writing at once wait for each other instead of failing.
func Open(ctx context.Context, path string, opts Options) (*sql.DB, error) {
	timeout := opts.BusyTimeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", timeout.Milliseconds()))
	q.Add("_txlock", "immediate")
	if opts.ReadOnly {
		q.Set("mode", "ro")
	} else if !opts.KeepJournalMode {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
	}
	if opts.NoSync && !opts.ReadOnly {
		q.Add("_pragma", "synchronous(OFF)") // after NORMAL: the last one wins
	}
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + q.Encode()
	var (
		db  *sql.DB
		err error
	)
	if opts.Log != nil {
		slow := opts.Slow
		if slow == 0 {
			slow = SlowQuery
		}
		db = sql.OpenDB(&timedConnector{dsn: dsn, name: filepath.Base(path), log: opts.Log, slow: slow})
	} else if db, err = sql.Open("sqlite", dsn); err != nil {
		return nil, err
	}
	// Switching a new database to WAL can fail with SQLITE_BUSY without
	// waiting for the busy timeout when another process is doing the same,
	// so retry until the timeout is spent.
	deadline := time.Now().Add(timeout)
	for {
		err = db.PingContext(ctx)
		if err == nil || !isBusy(err) || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}

// isBusy reports whether err is SQLITE_BUSY or one of its extended codes.
func isBusy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && coded.Code()&0xff == sqliteBusy
}

const sqliteBusy = 5 // SQLITE_BUSY

// ErrTooNew means the database was written by a newer openkino.
var ErrTooNew = errors.New("database schema is newer than this openkino")

// Migration is one numbered schema step.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)

// Migrations reads NNNN_name.sql files from dir in fsys. Versions must start
// at 1 and have no gaps, so a missing file is caught at startup.
func Migrations(fsys fs.FS, dir string) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var ms []Migration
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if e.IsDir() || m == nil {
			return nil, fmt.Errorf("migrations: unexpected file %q (want NNNN_name.sql)", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		data, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		ms = append(ms, Migration{Version: v, Name: e.Name(), SQL: string(data)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Version < ms[j].Version })
	for i, m := range ms {
		if m.Version != i+1 {
			return nil, fmt.Errorf("migrations: %s: expected version %04d", m.Name, i+1)
		}
	}
	if len(ms) == 0 {
		return nil, errors.New("migrations: none found")
	}
	return ms, nil
}

// Migrate brings db up to the latest migration in one immediate transaction
// and returns the versions before and after. The schema version lives in
// PRAGMA user_version. A database newer than the migrations is refused.
func Migrate(ctx context.Context, db *sql.DB, ms []Migration) (from, to int, err error) {
	tx, err := db.BeginTx(ctx, nil) // BEGIN IMMEDIATE (see Open): one migrator at a time
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&from); err != nil {
		return 0, 0, err
	}
	latest := ms[len(ms)-1].Version
	if from > latest {
		return from, from, fmt.Errorf("%w: schema version %d, this openkino knows up to %d", ErrTooNew, from, latest)
	}
	for _, m := range ms[from:] {
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return from, from, fmt.Errorf("migration %s: %w", m.Name, err)
		}
	}
	// PRAGMA does not take parameters; latest is an int we produced.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", latest)); err != nil {
		return from, from, err
	}
	if err := tx.Commit(); err != nil {
		return from, from, err
	}
	return from, latest, nil
}

// Version returns the schema version of db.
func Version(ctx context.Context, db *sql.DB) (int, error) {
	var v int
	err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// Preload reads the database at path (and its WAL) through once, so the
// operating system holds it in memory: on a disk drive one pass in order
// takes a fraction of the time SQLite's scattered reads of a cold file
// do (a search's first query, loading the catalog). It returns the bytes
// read; a missing file reads nothing.
func Preload(path string) (int64, error) {
	var n int64
	for _, p := range []string{path, path + "-wal"} {
		f, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return n, err
		}
		m, err := io.Copy(io.Discard, f)
		f.Close()
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
