// Package outside reads and writes what openkino keeps about titles that
// are not in the library, for Shelves: a person's filmography
// (people/<id>/filmography.json) and a card per missing title
// (missing/<id>/card.json). Like meta.json they are plain JSON files on
// the drive; catalog.db is built from them.
package outside

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// File names.
const (
	FilmographyFile = "filmography.json"
	CardFile        = "card.json"
)

// Filmography is a person's films, as fetched.
type Filmography struct {
	Fetched time.Time `json:"fetched"`
	Films   []Film    `json:"films"`
}

// Film is one film of a filmography.
type Film struct {
	TMDB          int64    `json:"tmdb"`
	IMDb          string   `json:"imdb,omitempty"` // once a card lookup found it
	Title         string   `json:"title"`
	OriginalTitle string   `json:"original_title,omitempty"`
	Released      string   `json:"released,omitempty"` // YYYY-MM-DD
	Jobs          []string `json:"jobs"`
	Billing       int      `json:"billing,omitempty"`
	Votes         int      `json:"votes"`
	Rating        float64  `json:"rating,omitempty"`
	Documentary   bool     `json:"documentary,omitempty"`
}

// ListFile is lists/<id>.json: an outside list, best first.
type ListFile struct {
	ID      string      `json:"id"`
	Kind    string      `json:"kind"` // top, series, decade, genre, miniseries, or a curated list's id
	Decade  int         `json:"decade,omitempty"`
	Genre   string      `json:"genre,omitempty"`   // a genre's list: the genre's id
	Curated bool        `json:"curated,omitempty"` // a list people made (an award's winners), not one made from ratings
	Rules   int         `json:"rules,omitempty"`   // the rules it was made by (shelf.ListRules); older ones are made again
	Made    time.Time   `json:"made"`
	Entries []ListEntry `json:"entries"`
}

// ListEntry is one title of a list.
type ListEntry struct {
	IMDb   string  `json:"imdb"`
	Kind   string  `json:"kind"`
	Title  string  `json:"title"`
	Year   int     `json:"year,omitempty"`
	Votes  int     `json:"votes"`
	Rating float64 `json:"rating"`
}

// Card is a title a shelf lacks: enough to show it and to find it.
type Card struct {
	ID            string               `json:"id"` // tt… or tmdb-<n>
	IDs           meta.IDs             `json:"ids"`
	Kind          string               `json:"kind"`
	Title         string               `json:"title"`
	OriginalTitle string               `json:"original_title,omitempty"`
	Year          int                  `json:"year,omitempty"`
	RuntimeMin    int                  `json:"runtime_min,omitempty"`
	Text          map[string]meta.Text `json:"text,omitempty"`
	Poster        string               `json:"poster,omitempty"` // file in the card's folder
	Fetched       time.Time            `json:"fetched"`
}

// Load reads a JSON file into v.
func Load(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Save writes v as indented JSON, through a temp file and a rename.
func Save(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
