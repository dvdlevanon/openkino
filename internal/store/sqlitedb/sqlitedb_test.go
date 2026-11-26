package sqlitedb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func migrationsFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for name, body := range files {
		m["m/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return m
}

var twoSteps = map[string]string{
	"0001_init.sql": "CREATE TABLE a (id INTEGER PRIMARY KEY, name TEXT NOT NULL);\nCREATE TABLE b (a_id INTEGER NOT NULL REFERENCES a(id));",
	"0002_more.sql": "ALTER TABLE a ADD COLUMN extra TEXT;",
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "x.db")
	db, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ms, err := Migrations(migrationsFS(twoSteps), "m")
	if err != nil {
		t.Fatal(err)
	}
	from, to, err := Migrate(ctx, db, ms[:1])
	if err != nil || from != 0 || to != 1 {
		t.Fatalf("first: %d -> %d, %v", from, to, err)
	}
	from, to, err = Migrate(ctx, db, ms)
	if err != nil || from != 1 || to != 2 {
		t.Fatalf("second: %d -> %d, %v", from, to, err)
	}
	from, to, err = Migrate(ctx, db, ms)
	if err != nil || from != 2 || to != 2 {
		t.Fatalf("idempotent: %d -> %d, %v", from, to, err)
	}
	if _, err := db.Exec("INSERT INTO a (id, name, extra) VALUES (1, 'x', 'y')"); err != nil {
		t.Errorf("schema not applied: %v", err)
	}
	// Foreign keys are enforced.
	if _, err := db.Exec("INSERT INTO b (a_id) VALUES (42)"); err == nil {
		t.Errorf("foreign key not enforced")
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v", mode, err)
	}

	// An older binary refuses a newer schema.
	_, _, err = Migrate(ctx, db, ms[:1])
	if !errors.Is(err, ErrTooNew) {
		t.Errorf("too new: %v", err)
	}
}

func TestMigrateFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, err := Migrations(migrationsFS(map[string]string{
		"0001_ok.sql":  "CREATE TABLE a (id INTEGER);",
		"0002_bad.sql": "CREATE TABLE b (id INTEGER); THIS IS NOT SQL;",
	}), "m")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Migrate(ctx, db, ms); err == nil || !strings.Contains(err.Error(), "0002_bad.sql") {
		t.Fatalf("Migrate: %v", err)
	}
	if v, _ := Version(ctx, db); v != 0 {
		t.Errorf("version after failure = %d, want 0", v)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name IN ('a', 'b')").Scan(&n); err != nil || n != 0 {
		t.Errorf("tables left behind: %d, %v", n, err)
	}
}

func TestConcurrentMigrate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "x.db")
	ms, _ := Migrations(migrationsFS(twoSteps), "m")
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Go(func() {
			db, err := Open(ctx, path, Options{})
			if err != nil {
				errs <- err
				return
			}
			defer db.Close()
			_, _, err = Migrate(ctx, db, ms)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestMigrationsValidation(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"gap", map[string]string{"0001_a.sql": "", "0003_c.sql": ""}, "expected version 0002"},
		{"bad name", map[string]string{"0001_a.sql": "", "notes.txt": ""}, `unexpected file "notes.txt"`},
		{"none", map[string]string{}, "none found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := migrationsFS(tt.files)
			if len(tt.files) == 0 {
				fsys["m"] = &fstest.MapFile{Mode: 0o755 | 1<<31} // empty dir
			}
			_, err := Migrations(fsys, "m")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestReadOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "x.db")
	rw, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ms, _ := Migrations(migrationsFS(twoSteps), "m")
	if _, _, err := Migrate(ctx, rw, ms); err != nil {
		t.Fatal(err)
	}
	rw.Close()

	ro, err := Open(ctx, path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if _, err := ro.Exec("INSERT INTO a (id, name) VALUES (1, 'x')"); err == nil {
		t.Errorf("write to read-only database succeeded")
	}
	if _, err := Open(ctx, filepath.Join(t.TempDir(), "missing.db"), Options{ReadOnly: true}); err == nil {
		t.Errorf("read-only open of a missing file succeeded")
	}
}

// TestNoSync: NoSync turns fsync off; otherwise WAL files sync at NORMAL.
func TestNoSync(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		opts Options
		want int // PRAGMA synchronous: 0 OFF, 1 NORMAL
	}{{Options{}, 1}, {Options{NoSync: true}, 0}} {
		db, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), c.opts)
		if err != nil {
			t.Fatal(err)
		}
		var got int
		if err := db.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&got); err != nil {
			t.Fatal(err)
		}
		db.Close()
		if got != c.want {
			t.Errorf("NoSync %v: synchronous %d, want %d", c.opts.NoSync, got, c.want)
		}
	}
}

// TestPreload reads the file and its WAL, and nothing for a missing one.
func TestPreload(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.db")
	if err := os.WriteFile(p, make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p+"-wal", make([]byte, 24), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := Preload(p); n != 1024 || err != nil {
		t.Errorf("Preload = %d, %v", n, err)
	}
	if n, err := Preload(filepath.Join(dir, "missing.db")); n != 0 || err != nil {
		t.Errorf("missing: %d, %v", n, err)
	}
}
