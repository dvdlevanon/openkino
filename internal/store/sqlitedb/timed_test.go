package sqlitedb

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSlowLog: with a logger, statements, rows read and commits at or
// over the threshold are logged with the file and the SQL; the
// connection still works as a plain one.
func TestSlowLog(t *testing.T) {
	ctx := context.Background()
	var b bytes.Buffer
	log := slog.New(slog.NewTextHandler(&b, nil))
	db, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), Options{Log: log, Slow: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "CREATE TABLE t (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (?), (?)", 1, 2); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT\n  sum(n)\nFROM t").Scan(&n); err != nil || n != 3 {
		t.Fatalf("sum %d, %v", n, err)
	}
	st, err := db.PrepareContext(ctx, "SELECT count(*) FROM t WHERE n > ?")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.QueryRowContext(ctx, 1).Scan(&n); err != nil || n != 1 {
		t.Fatalf("count %d, %v", n, err)
	}
	st.Close()
	for _, want := range []string{
		`msg="slow query" db=x.db`, `sql="CREATE TABLE t (n INTEGER)"`, `sql="INSERT INTO t VALUES (?), (?)"`,
		`msg="slow commit"`, `sql="SELECT sum(n) FROM t"`, `sql="SELECT count(*) FROM t WHERE n > ?"`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %s in:\n%s", want, b.String())
		}
	}
}

// TestNotSlow: under the threshold nothing is logged.
func TestNotSlow(t *testing.T) {
	ctx := context.Background()
	var b bytes.Buffer
	db, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), Options{Log: slog.New(slog.NewTextHandler(&b, nil)), Slow: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "CREATE TABLE t (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if b.Len() != 0 {
		t.Errorf("logged: %s", b.String())
	}
}
