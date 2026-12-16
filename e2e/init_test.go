package e2e

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
)

var layoutDirs = []string{
	"raw", "work", "failed", "library", "library/movies", "library/series",
	"people", "companies", "db", "trash", "logs",
}

func TestInitFreshRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "drive")
	r := openkino(t, t.TempDir(), "init", "--subtitles", "he,en", "--json", root)
	if r.Code != 0 {
		t.Fatalf("init: exit %d: %s", r.Code, r.Stderr)
	}
	var got struct {
		Root    string   `json:"root"`
		Created []string `json:"created"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &got); err != nil {
		t.Fatalf("bad JSON: %v\n%s", err, r.Stdout)
	}
	n := len(got.Created)
	if got.Root != root || n != len(layoutDirs)+8 || got.Created[n-7] != "db/catalog.db" || got.Created[n-6] != "db/state.db" ||
		got.Created[n-5] != "ingest.sh" || got.Created[n-4] != "encode.sh" || got.Created[n-3] != "refresh.sh" || got.Created[n-2] != "subs.sh" ||
		got.Created[n-1] != "programme.sh" {
		t.Errorf("init result: %+v", got)
	}
	for _, d := range layoutDirs {
		if fi, err := os.Stat(filepath.Join(root, d)); err != nil || !fi.IsDir() {
			t.Errorf("%s: not a directory (%v)", d, err)
		}
	}
	fi, err := os.Stat(filepath.Join(root, "openkino.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("openkino.yaml mode = %v, want 0600", fi.Mode().Perm())
	}

	// The catalog exists with the current schema, empty.
	ctx := context.Background()
	cat, err := catalogsqlite.Open(ctx, filepath.Join(root, "db", "catalog.db"), catalogsqlite.Options{ReadOnly: true})
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	defer cat.Close()
	if hits, err := cat.Search(ctx, "anything", 10); err != nil || len(hits) != 0 {
		t.Errorf("fresh catalog search: %v, %v", hits, err)
	}

	// ingest.sh and refresh.sh are there and runnable.
	for _, s := range []string{"ingest.sh", "encode.sh", "refresh.sh", "subs.sh", "programme.sh"} {
		if fi, err := os.Stat(filepath.Join(root, s)); err != nil || fi.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s: %v %v", s, fi, err)
		}
	}

	// state.db exists with the guest profile.
	checkGuestOnly(t, root)

	// The new root works for other commands, found from deep inside it.
	r = openkino(t, filepath.Join(root, "library", "movies"), "config")
	if r.Code != 0 || !strings.Contains(r.Stdout, "he, en (shown by default: he)") {
		t.Errorf("config in new root: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}

	// Running init again changes nothing.
	r = openkino(t, root, "init")
	if r.Code != 0 || !strings.Contains(r.Stdout, "already initialised; nothing to do") {
		t.Errorf("second init: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	checkGuestOnly(t, root)
}

// checkGuestOnly opens the root's state.db and expects just the guest profile.
func checkGuestOnly(t *testing.T, root string) {
	t.Helper()
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, filepath.Join(root, "db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	defer st.Close()
	ps, err := st.Profiles(ctx)
	if err != nil || len(ps) != 1 || ps[0].Name != "Guest" || ps[0].KeepHistory {
		t.Errorf("profiles: %+v, %v", ps, err)
	}
}

func TestInitKeepsExistingConfig(t *testing.T) {
	root := t.TempDir()
	const cfg = "languages: {subtitles: [ar]}\n"
	writeConfig(t, root, cfg)
	r := openkino(t, root, "init", "--subtitles", "he")
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Stderr)
	}
	data, _ := os.ReadFile(filepath.Join(root, "openkino.yaml"))
	if string(data) != cfg {
		t.Errorf("config was rewritten:\n%s", data)
	}
}

func TestInitFailsClearly(t *testing.T) {
	t.Run("broken existing config", func(t *testing.T) {
		root := t.TempDir()
		writeConfig(t, root, "languages: {subtitles: [heb]}\n")
		r := openkino(t, root, "init")
		if r.Code != 1 || !strings.Contains(r.Stderr, "is not a usable root") || !strings.Contains(r.Stderr, `"heb"`) {
			t.Errorf("exit %d: %s", r.Code, r.Stderr)
		}
	})
	t.Run("file where a directory belongs", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "raw"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		r := openkino(t, root, "init")
		if r.Code != 1 || !strings.Contains(r.Stderr, "raw exists but is not a directory") {
			t.Errorf("exit %d: %s", r.Code, r.Stderr)
		}
	})
	t.Run("nested inside a root", func(t *testing.T) {
		root := t.TempDir()
		if r := openkino(t, root, "init"); r.Code != 0 {
			t.Fatalf("init: %s", r.Stderr)
		}
		r := openkino(t, root, "init", filepath.Join(root, "raw", "inner"))
		if r.Code != 1 || !strings.Contains(r.Stderr, "is inside the openkino root "+root) {
			t.Errorf("exit %d: %s", r.Code, r.Stderr)
		}
	})
	t.Run("bad language flag", func(t *testing.T) {
		r := openkino(t, t.TempDir(), "init", "--subtitles", "heb")
		if r.Code != 1 || !strings.Contains(r.Stderr, `--subtitles: "heb" is not an ISO 639-1`) {
			t.Errorf("exit %d: %s", r.Code, r.Stderr)
		}
	})
}

func TestInitRefusesNewerCatalog(t *testing.T) {
	root := t.TempDir()
	if r := openkino(t, root, "init"); r.Code != 0 {
		t.Fatalf("init: %s", r.Stderr)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "db", "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	r := openkino(t, root, "init")
	if r.Code != 1 || !strings.Contains(r.Stderr, "newer than this openkino") {
		t.Errorf("exit %d: %s", r.Code, r.Stderr)
	}
}
