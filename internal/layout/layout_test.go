package layout

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInitCreatesEverythingOnce(t *testing.T) {
	l, err := New(filepath.Join(t.TempDir(), "drive"))
	if err != nil {
		t.Fatal(err)
	}
	created, err := l.Init()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(created, l.Dirs()) {
		t.Errorf("created %v\nwant    %v", created, l.Dirs())
	}
	if problems := l.Verify(); len(problems) > 0 {
		t.Errorf("Verify after Init: %v", problems)
	}
	created, err = l.Init()
	if err != nil || len(created) != 0 {
		t.Errorf("second Init: created %v, err %v", created, err)
	}
}

func TestInitAcceptsSymlinkedDirs(t *testing.T) {
	l, _ := New(t.TempDir())
	elsewhere := t.TempDir()
	if err := os.Mkdir(l.Library(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, l.Movies()); err != nil {
		t.Fatal(err)
	}
	created, err := l.Init()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(created, l.Movies()) {
		t.Errorf("Init replaced the symlinked movies dir")
	}
	if problems := l.Verify(); len(problems) > 0 {
		t.Errorf("Verify: %v", problems)
	}
}

func TestInitFileInTheWay(t *testing.T) {
	l, _ := New(t.TempDir())
	if err := os.WriteFile(l.Raw(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Init(); err == nil || !strings.Contains(err.Error(), "raw exists but is not a directory") {
		t.Errorf("Init: %v", err)
	}
}

func TestVerifyReportsEachProblem(t *testing.T) {
	l, _ := New(t.TempDir())
	if _, err := l.Init(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(l.Logs()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(l.Trash()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.Trash(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, p := range l.Verify() {
		msgs = append(msgs, p.Error())
	}
	want := []string{"trash: not a directory", `logs: missing (run "openkino init")`}
	if !slices.Equal(msgs, want) {
		t.Errorf("Verify = %q\nwant     %q", msgs, want)
	}
}

func TestVerifyNotWritable(t *testing.T) {
	l, _ := New(t.TempDir())
	if _, err := l.Init(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(l.DB(), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(l.DB(), 0o755) })
	if checkWritable(l.DB()) == nil {
		// root, or root in a user namespace (scripts/offline.sh), ignores permissions.
		t.Skip("permissions are not enforced for this user")
	}
	problems := l.Verify()
	if len(problems) != 1 || !strings.HasPrefix(problems[0].Error(), "db: not writable") {
		t.Errorf("Verify = %v", problems)
	}
}

func TestPaths(t *testing.T) {
	l := Layout{Root: "/k"}
	for got, want := range map[string]string{
		l.Config():    "/k/openkino.yaml",
		l.Movies():    "/k/library/movies",
		l.Series():    "/k/library/series",
		l.CatalogDB(): "/k/db/catalog.db",
		l.StateDB():   "/k/db/state.db",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if l.Rel("/k/library/movies") != "library/movies" {
		t.Errorf("Rel = %s", l.Rel("/k/library/movies"))
	}
}
