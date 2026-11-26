package ingest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// TestMetaCache: an unchanged meta.json is not read again, a changed one
// is, and one gone from the library is let go after the walk.
func TestMetaCache(t *testing.T) {
	data, err := os.ReadFile("../meta/testdata/v1/movie.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var c metaCache
	c.begin()
	first, err := loadAs[*meta.Movie](&c, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadAs[*meta.Movie](&c, b); err != nil {
		t.Fatal(err)
	}
	c.end()
	if again, _ := loadAs[*meta.Movie](&c, a); again != first {
		t.Error("an unchanged file was read again")
	}
	if _, err := loadAs[*meta.Series](&c, a); err == nil {
		t.Error("a movie loaded as a series")
	}

	// Rewritten the way meta.Save does: a new file renamed over it.
	first.Year = 2001
	if _, err := meta.Save(a+".x", first); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(a+".x", a); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(a, time.Now(), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	c.begin()
	changed, err := loadAs[*meta.Movie](&c, a)
	c.end() // b was not seen: dropped
	if err != nil || changed == first || changed.Year != 2001 {
		t.Errorf("changed file: %v, year %d", err, changed.Year)
	}
	if _, ok := c.docs[b]; ok || len(c.docs) != 1 {
		t.Errorf("cache holds %d files after b left", len(c.docs))
	}

	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAs[*meta.Movie](&c, a); err == nil {
		t.Error("a deleted file loaded from the cache")
	}
}
