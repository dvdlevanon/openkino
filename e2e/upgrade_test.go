package e2e

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestUpgradeNeedsNothing: a new openkino needs no one-time command. Any
// command brings the managed scripts up to date (one edited by hand, the
// marker gone, is left alone), and serve builds a catalog an older
// openkino made before it serves.
func TestUpgradeNeedsNothing(t *testing.T) {
	e := libraryEnv(t)
	current, err := os.ReadFile(e.Path("ingest.sh"))
	if err != nil {
		t.Fatal(err)
	}
	// As an older openkino wrote them.
	old := strings.Replace(string(current), "\"$ok\" shelves", "# no shelves yet", 1)
	if err := os.WriteFile(e.Path("ingest.sh"), []byte(old), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := "#!/usr/bin/env bash\necho my own refresh\n"
	if err := os.WriteFile(e.Path("refresh.sh"), []byte(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	// A script the older openkino did not have.
	if err := os.Remove(e.Path("programme.sh")); err != nil {
		t.Fatal(err)
	}
	if r := e.Run("jobs"); r.Code != 0 {
		t.Fatalf("jobs: %s%s", r.Stdout, r.Stderr)
	}
	if got, _ := os.ReadFile(e.Path("ingest.sh")); string(got) != string(current) {
		t.Error("ingest.sh was not brought up to date")
	}
	if fi, err := os.Stat(e.Path("programme.sh")); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("programme.sh was not made: %v", err)
	}
	if got, _ := os.ReadFile(e.Path("refresh.sh")); string(got) != mine {
		t.Error("a script edited by hand was replaced")
	}

	// A catalog an older openkino built: its schema one version behind.
	db, err := sql.Open("sqlite", e.Path("db", "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = " + itoa(v-1)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := e.serve()
	var res struct {
		Total int `json:"total"`
	}
	s.get("/api/titles", s.newProfile("Dana"), http.StatusOK, &res)
	if res.Total != 2 || !strings.Contains(s.log(), "catalog.db is from an older openkino: building it") {
		t.Errorf("titles %d; log:\n%s", res.Total, s.log())
	}
}
