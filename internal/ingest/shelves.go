package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/shelf"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/outside"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// FilmographyAge is how long a fetched filmography is kept before
// shelves fetches it again (people make new films).
const FilmographyAge = 90 * 24 * time.Hour

// ShelvesReport is what shelves fetched, or would fetch.
type ShelvesReport struct {
	People        int      `json:"people"`        // people with a shelf
	Filmographies int      `json:"filmographies"` // fetched now
	Cards         int      `json:"cards"`         // missing titles' cards made now
	Missing       int      `json:"missing"`       // titles the shelves lack, with a card or not
	DryRun        bool     `json:"dry_run,omitempty"`
	Problems      []string `json:"problems,omitempty"`
}

// owned is what the library has, for shelves: movies by TMDB and IMDb id,
// and how many films each person directed.
type owned struct {
	tmdb     map[int64]bool
	imdb     map[string]bool
	directed map[string]int
}

func (o owned) has(f shelf.Film) bool {
	return f.TMDB != 0 && o.tmdb[f.TMDB] || f.IMDb != "" && o.imdb[f.IMDb]
}

// shelfLibrary reads the library's movies.
func (e *Env) shelfLibrary() (owned, error) {
	o := owned{tmdb: map[int64]bool{}, imdb: map[string]bool{}, directed: map[string]int{}}
	dirs, err := subdirs(e.L.Movies())
	if err != nil {
		return o, err
	}
	for _, d := range dirs {
		m, err := meta.LoadAs[*meta.Movie](filepath.Join(d, meta.FileName))
		if err != nil {
			continue // check reports it
		}
		x := titleRef(&m.TitleInfo)
		if x.TMDB != 0 {
			o.tmdb[x.TMDB] = true
		}
		if x.IMDb != "" {
			o.imdb[x.IMDb] = true
		}
		seen := map[string]bool{}
		for _, c := range m.Credits {
			if c.Role == meta.RoleDirector && !seen[c.Person] {
				seen[c.Person] = true
				o.directed[c.Person]++
			}
		}
	}
	return o, nil
}

// shelfPeople are the people with a shelf, sorted.
func (o owned) shelfPeople() []string {
	var out []string
	for p, n := range o.directed {
		if n >= shelf.MinDirected {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func (e *Env) filmographyPath(person string) string {
	return filepath.Join(e.L.People(), person, outside.FilmographyFile)
}

func shelfFilms(fg outside.Filmography) []shelf.Film {
	out := make([]shelf.Film, 0, len(fg.Films))
	for _, f := range fg.Films {
		out = append(out, shelf.Film{
			TMDB: f.TMDB, IMDb: f.IMDb, Title: f.Title, Released: f.Released, Jobs: f.Jobs,
			Billing: f.Billing, Votes: f.Votes, Documentary: f.Documentary,
		})
	}
	return out
}

// cardIndex maps the TMDB ids of the cards in missing/ to their folders.
func (e *Env) cardIndex() (map[int64]string, error) {
	out := map[int64]string{}
	dirs, err := subdirs(e.L.Missing())
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		var c outside.Card
		if err := outside.Load(filepath.Join(d, outside.CardFile), &c); err != nil {
			continue
		}
		if c.IDs.TMDB != 0 {
			out[c.IDs.TMDB] = d
		}
	}
	return out, nil
}

// Shelves fetches what Shelves need: the filmography of each person with a
// shelf (directors of two or more library films), when it has none or it
// is older than FilmographyAge, and a card for each film their shelves
// lack. Nothing is fetched twice; a dry run only counts.
func (e *Env) Shelves(ctx context.Context, dryRun bool) (ShelvesReport, error) {
	rep := ShelvesReport{DryRun: dryRun}
	lib, err := e.shelfLibrary()
	if err != nil {
		return rep, err
	}
	people := lib.shelfPeople()
	rep.People = len(people)
	today := e.Now().Format(time.DateOnly)
	cards, err := e.cardIndex()
	if err != nil {
		return rep, err
	}
	var set *provider.Set
	providers := func(capability string) (*provider.Set, error) {
		return e.Providers(ctx, capability)
	}

	for _, person := range people {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		path := e.filmographyPath(person)
		var fg outside.Filmography
		err := outside.Load(path, &fg)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			rep.Problems = append(rep.Problems, fmt.Sprintf("%s: %v", e.rel(path), err))
			continue
		}
		if err != nil || e.Now().Sub(fg.Fetched) > FilmographyAge {
			rep.Filmographies++
			if dryRun {
				continue
			}
			if set == nil {
				if set, err = providers(provider.CapPeople); err != nil {
					return rep, err
				}
			}
			if fg, err = e.fetchFilmography(ctx, set, person); err != nil {
				if errors.Is(err, provider.ErrUnavailable) || ctx.Err() != nil {
					return rep, err
				}
				rep.Problems = append(rep.Problems, fmt.Sprintf("%s: %v", person, err))
				continue
			}
			if err := outside.Save(path, fg); err != nil {
				return rep, err
			}
		}

		changed := false
		for _, f := range shelf.Pick(shelfFilms(fg), meta.RoleDirector, today, lib.has) {
			if lib.has(f) {
				continue
			}
			rep.Missing++
			if _, ok := cards[f.TMDB]; ok || f.TMDB == 0 {
				continue
			}
			if dryRun {
				rep.Cards++
				continue
			}
			c, err := e.fetchCard(ctx, f.TMDB)
			if err != nil {
				if errors.Is(err, provider.ErrUnavailable) || ctx.Err() != nil {
					return rep, err
				}
				rep.Problems = append(rep.Problems, fmt.Sprintf("%s: film %d: %v", person, f.TMDB, err))
				continue
			}
			if c.IDs.IMDb != "" {
				for i := range fg.Films {
					if fg.Films[i].TMDB == f.TMDB {
						fg.Films[i].IMDb = c.IDs.IMDb
						changed = true
					}
				}
			}
			if lib.imdb[c.IDs.IMDb] {
				rep.Missing--
				continue // the library has it under its IMDb id
			}
			dir := filepath.Join(e.L.Missing(), c.ID)
			if c.Poster, err = e.cardPoster(ctx, c, dir); err != nil {
				return rep, err
			}
			if err := outside.Save(filepath.Join(dir, outside.CardFile), c); err != nil {
				return rep, err
			}
			cards[f.TMDB] = dir
			rep.Cards++
		}
		if changed {
			if err := outside.Save(path, fg); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// fetchFilmography asks the people providers for a person's films. A
// person no provider knows gets an empty filmography, kept like any other.
func (e *Env) fetchFilmography(ctx context.Context, set *provider.Set, person string) (outside.Filmography, error) {
	fg := outside.Filmography{Fetched: e.Now(), Films: []outside.Film{}}
	fp, ok := set.People.(provider.FilmographyProvider)
	if !ok {
		return fg, fmt.Errorf("no people provider lists filmographies: %w", provider.ErrNoProviders)
	}
	p, err := meta.LoadAs[*meta.Person](filepath.Join(e.L.People(), person, meta.FileName))
	if err != nil {
		return fg, err
	}
	x := p.IDs
	if x.IMDb == "" && p.ID != "" && p.ID[:2] == "nm" {
		x.IMDb = p.ID
	}
	films, err := fp.Filmography(ctx, x)
	if errors.Is(err, provider.ErrNotFound) {
		return fg, nil
	}
	if err != nil {
		return fg, err
	}
	for _, f := range films {
		fg.Films = append(fg.Films, outside.Film{
			TMDB: f.IDs.TMDB, IMDb: f.IDs.IMDb, Title: f.Title, OriginalTitle: f.OriginalTitle, Released: f.Released,
			Jobs: f.Jobs, Billing: f.Billing, Votes: f.Votes, Rating: f.Rating, Documentary: f.Documentary,
		})
	}
	return fg, nil
}

// fetchCard describes a missing film, by its TMDB id, in the metadata
// languages.
func (e *Env) fetchCard(ctx context.Context, tmdb int64) (outside.Card, error) {
	set, err := e.Providers(ctx, provider.CapMetadata)
	if err != nil {
		return outside.Card{}, err
	}
	t, err := set.Metadata.Title(ctx, meta.IDs{TMDB: tmdb}, meta.KindMovie, e.Cfg.MetadataLangs)
	if err != nil {
		return outside.Card{}, err
	}
	c := outside.Card{
		ID: t.IDs.IMDb, IDs: meta.IDs{IMDb: t.IDs.IMDb, TMDB: tmdb}, Kind: meta.KindMovie,
		Title: meta.PickText(t.Text, e.Cfg.MetadataLangs).Title, OriginalTitle: t.OriginalTitle,
		Year: t.Year, RuntimeMin: t.RuntimeMin, Text: t.Text, Fetched: e.Now(),
	}
	if c.ID == "" {
		c.ID = "tmdb-" + strconv.FormatInt(tmdb, 10)
	}
	if c.Title == "" {
		c.Title = t.OriginalTitle
	}
	return c, nil
}

// cardPoster fetches a card's poster and its resized copies; none is not
// an error.
func (e *Env) cardPoster(ctx context.Context, c outside.Card, dir string) (string, error) {
	set, err := e.Providers(ctx, provider.CapArtwork)
	if err != nil {
		return "", err
	}
	art, err := set.Artwork.Artwork(ctx, provider.ArtRef{IDs: c.IDs, Kind: c.Kind}, e.Cfg.MetadataLangs)
	if errors.Is(err, provider.ErrNotFound) || err == nil && art.Poster == nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file, err := e.fetchPicture(ctx, set.Artwork, art.Poster, dir, "poster")
	if err != nil || file == "" {
		return "", err
	}
	if _, err := resizePicture(dir, file, "poster"); err != nil {
		return "", err
	}
	return file, nil
}

// wantedCards are the TMDB ids of the films the shelves lack, from the
// filmographies on the drive (no network), for gc.
func (e *Env) wantedCards() (map[int64]bool, owned, error) {
	lib, err := e.shelfLibrary()
	if err != nil {
		return nil, lib, err
	}
	today := e.Now().Format(time.DateOnly)
	out := map[int64]bool{}
	for _, person := range lib.shelfPeople() {
		var fg outside.Filmography
		if err := outside.Load(e.filmographyPath(person), &fg); err != nil {
			continue
		}
		for _, f := range shelf.Pick(shelfFilms(fg), meta.RoleDirector, today, lib.has) {
			if !lib.has(f) {
				out[f.TMDB] = true
			}
		}
	}
	return out, lib, nil
}
