package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/shelf"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/outside"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// FilmographyAge is how long a fetched filmography is kept before
// shelves fetches it again (people make new films).
const FilmographyAge = 90 * 24 * time.Hour

// ListsAge is how long the outside lists are kept before shelves makes
// them again from fresh ratings.
const ListsAge = 30 * 24 * time.Hour

// ShelvesReport is what shelves fetched, or would fetch.
type ShelvesReport struct {
	People        int      `json:"people"`        // people with a shelf
	Filmographies int      `json:"filmographies"` // fetched now
	Lists         int      `json:"lists"`         // outside lists made now
	Cards         int      `json:"cards"`         // missing titles' cards made now
	Missing       int      `json:"missing"`       // titles the shelves lack, with a card or not
	DryRun        bool     `json:"dry_run,omitempty"`
	Problems      []string `json:"problems,omitempty"`
}

// owned is what the library has, for shelves: titles by TMDB (movies)
// and IMDb id, and how many films each person directed.
type owned struct {
	tmdb     map[int64]bool
	imdb     map[string]bool
	directed map[string]int
	produced map[string]int
	led      map[string]int // lead roles (billed in the top three)
}

func (o owned) has(f shelf.Film) bool {
	return f.TMDB != 0 && o.tmdb[f.TMDB] || f.IMDb != "" && o.imdb[f.IMDb]
}

// shelfLibrary reads the library's titles.
func (e *Env) shelfLibrary() (owned, error) {
	o := owned{tmdb: map[int64]bool{}, imdb: map[string]bool{}, directed: map[string]int{}, produced: map[string]int{}, led: map[string]int{}}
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
			if k := c.Role + " " + c.Person; !seen[k] {
				seen[k] = true
				switch c.Role {
				case meta.RoleDirector:
					o.directed[c.Person]++
				case meta.RoleProducer:
					o.produced[c.Person]++
				case meta.RoleActor:
					if shelf.Lead(c.Order + 1) {
						o.led[c.Person]++
					} else {
						delete(seen, k) // a later, higher billing may still lead
					}
				}
			}
		}
	}
	if dirs, err = subdirs(e.L.Series()); err != nil {
		return o, err
	}
	for _, d := range dirs {
		s, err := meta.LoadAs[*meta.Series](filepath.Join(d, meta.FileName))
		if err != nil {
			continue
		}
		if x := titleRef(&s.TitleInfo); x.IMDb != "" {
			o.imdb[x.IMDb] = true
		}
	}
	return o, nil
}

// shelfPeople are the people who may have a shelf, by the library's
// credits, sorted: their filmographies are fetched.
func (o owned) shelfPeople() []string {
	set := map[string]bool{}
	for _, x := range []struct {
		n   map[string]int
		min int
	}{{o.directed, shelf.MinDirected}, {o.produced, shelf.MinProduced}, {o.led, shelf.MinLead}} {
		for p, n := range x.n {
			if n >= x.min {
				set[p] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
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

// cards indexes the cards in missing/ by TMDB and IMDb id.
type cards struct {
	tmdb map[int64]bool
	imdb map[string]bool
	// byTMDB and byIMDb link a card's two ids.
	byTMDB map[int64]string
	byIMDb map[string]int64
}

func newCards() cards {
	return cards{tmdb: map[int64]bool{}, imdb: map[string]bool{}, byTMDB: map[int64]string{}, byIMDb: map[string]int64{}}
}

// both fills in a film's other id from the cards.
func (c cards) both(f shelf.Film) shelf.Film {
	if f.IMDb == "" {
		f.IMDb = c.byTMDB[f.TMDB]
	}
	if f.TMDB == 0 && f.IMDb != "" {
		f.TMDB = c.byIMDb[f.IMDb]
	}
	return f
}

func (c cards) has(f shelf.Film) bool {
	return f.TMDB != 0 && c.tmdb[f.TMDB] || f.IMDb != "" && c.imdb[f.IMDb]
}

func (c cards) add(card outside.Card) {
	if card.IDs.TMDB != 0 {
		c.tmdb[card.IDs.TMDB] = true
	}
	if card.IDs.IMDb != "" {
		c.imdb[card.IDs.IMDb] = true
	}
	if card.IDs.TMDB != 0 && card.IDs.IMDb != "" {
		c.byTMDB[card.IDs.TMDB], c.byIMDb[card.IDs.IMDb] = card.IDs.IMDb, card.IDs.TMDB
	}
}

func (e *Env) cardIndex() (cards, error) {
	out := newCards()
	dirs, err := subdirs(e.L.Missing())
	if err != nil {
		return out, err
	}
	for _, d := range dirs {
		var c outside.Card
		if err := outside.Load(filepath.Join(d, outside.CardFile), &c); err == nil {
			out.add(c)
		}
	}
	return out, nil
}

// loadLists reads the outside lists in lists/, by id.
func (e *Env) loadLists() ([]outside.ListFile, error) {
	files, err := filepath.Glob(filepath.Join(e.L.Lists(), "*.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var out []outside.ListFile
	for _, f := range files {
		var l outside.ListFile
		if err := outside.Load(f, &l); err != nil {
			return nil, fmt.Errorf("%s: %w", e.rel(f), err)
		}
		out = append(out, l)
	}
	return out, nil
}

// ShelfList is a list file as the brain's list.
func ShelfList(l outside.ListFile) shelf.List {
	sl := shelf.List{ID: l.ID, Kind: l.Kind, Decade: l.Decade, Genre: l.Genre, Curated: l.Curated}
	for _, x := range l.Entries {
		sl.Entries = append(sl.Entries, shelf.Rated{IMDb: x.IMDb, Kind: x.Kind, Title: x.Title, Year: x.Year, Votes: x.Votes, Rating: x.Rating})
	}
	return sl
}

// missingFilms are the films the shelves lack, from what is on the drive
// (no network): the ShelfMaker's shelves over the filmographies and
// lists, as the server makes them, unwanted films included.
func (e *Env) missingFilms(lib owned) ([]shelf.Film, error) {
	in := shelf.Input{
		Today: e.Now().Format(time.DateOnly),
		Owned: func(f shelf.Film) (shelf.Owned, bool) { return shelf.Owned{}, lib.has(f) },
	}
	for _, person := range lib.shelfPeople() {
		var fg outside.Filmography
		if err := outside.Load(e.filmographyPath(person), &fg); err == nil {
			in.People = append(in.People, shelf.Person{ID: person, Films: shelfFilms(fg)})
		}
	}
	lists, err := e.loadLists()
	if err != nil {
		return nil, err
	}
	for _, l := range lists {
		in.Lists = append(in.Lists, ShelfList(l))
	}
	var out []shelf.Film
	for _, s := range (shelf.Rules{}).Make(in) {
		for _, it := range s.Items {
			if !it.Owned {
				out = append(out, it.Film)
			}
		}
	}
	return out, nil
}

// Shelves fetches what Shelves need: the filmography of each person with a
// shelf (directors of two or more library films), when it has none or it
// is older than FilmographyAge; the outside lists, when older than
// ListsAge; and a card for each film the shelves lack. Nothing is fetched
// twice, and a title no provider knows is looked up again only after
// LookupWait; a dry run only counts.
func (e *Env) Shelves(ctx context.Context, dryRun bool, say func(string)) (ShelvesReport, error) {
	rep := ShelvesReport{DryRun: dryRun}
	if say == nil {
		say = func(string) {}
	}
	lib, err := e.shelfLibrary()
	if err != nil {
		return rep, err
	}
	people := lib.shelfPeople()
	rep.People = len(people)
	tick := e.ticker(say)
	for i, person := range people {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if err := e.shelfFilmography(ctx, person, dryRun, &rep); err != nil {
			return rep, err
		}
		tick(i+1 == len(people), func() string {
			return fmt.Sprintf("filmographies: %d of %d people checked, %d fetched", i+1, len(people), rep.Filmographies)
		})
	}
	if err := e.shelfLists(ctx, dryRun, &rep, say); err != nil {
		return rep, err
	}

	idx, err := e.cardIndex()
	if err != nil {
		return rep, err
	}
	missing, err := e.missingFilms(lib)
	if err != nil {
		return rep, err
	}
	// Each missing film once (it may be on a director's shelf and a list),
	// and those without a card yet.
	seen := newCards()
	var todo []shelf.Film
	for _, f := range missing {
		f = idx.both(f)
		if seen.has(f) {
			continue
		}
		seen.add(outside.Card{IDs: meta.IDs{TMDB: f.TMDB, IMDb: f.IMDb}})
		if !idx.has(f) {
			todo = append(todo, f)
		}
	}
	if len(todo) > 0 && !dryRun {
		say(fmt.Sprintf("cards: up to %d missing titles have none yet; making them (a lookup and a poster each)", len(todo)))
	}
	start := e.Now()
	for i, f := range todo {
		if idx.has(f) {
			continue // a card made for it under its other id
		}
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		card, err := e.shelfCard(ctx, lib, f, dryRun, &rep)
		if err != nil {
			if errors.Is(err, provider.ErrUnavailable) || errors.Is(err, provider.ErrNoProviders) || ctx.Err() != nil {
				rep.Problems = append(rep.Problems, fmt.Sprintf("cards: %v (the rest next run)", err))
				break
			}
			rep.Problems = append(rep.Problems, fmt.Sprintf("%s: %v", f.Title, err))
		}
		if card != nil {
			idx.add(*card)
		}
		if !dryRun {
			done := i + 1
			tick(done == len(todo), func() string {
				line := fmt.Sprintf("cards: %d of %d, %d made", done, len(todo), rep.Cards)
				if el := e.Now().Sub(start); done < len(todo) && el > 0 {
					left := time.Duration(float64(el) / float64(done) * float64(len(todo)-done))
					line += ", about " + left.Round(time.Minute).String() + " left"
				}
				return line
			})
		}
	}
	// What is missing, each film once now that its cards link its ids;
	// one a card found in the library under its IMDb id is not.
	counted := newCards()
	for _, f := range missing {
		if f = idx.both(f); !counted.has(f) && !lib.has(f) {
			counted.add(outside.Card{IDs: meta.IDs{TMDB: f.TMDB, IMDb: f.IMDb}})
			rep.Missing++
		}
	}
	return rep, nil
}

// shelfFilmography fetches a person's filmography when it is missing or
// stale.
func (e *Env) shelfFilmography(ctx context.Context, person string, dryRun bool, rep *ShelvesReport) error {
	path := e.filmographyPath(person)
	var fg outside.Filmography
	err := outside.Load(path, &fg)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		rep.Problems = append(rep.Problems, fmt.Sprintf("%s: %v", e.rel(path), err))
		return nil
	}
	if err == nil && e.Now().Sub(fg.Fetched) <= FilmographyAge {
		return nil
	}
	rep.Filmographies++
	if dryRun {
		return nil
	}
	set, err := e.Providers(ctx, provider.CapPeople)
	if err != nil {
		return err
	}
	if fg, err = e.fetchFilmography(ctx, set, person); err != nil {
		if errors.Is(err, provider.ErrUnavailable) || ctx.Err() != nil {
			return err
		}
		rep.Problems = append(rep.Problems, fmt.Sprintf("%s: %v", person, err))
		return nil
	}
	return outside.Save(path, fg)
}

// shelfLists makes the outside lists again when they are older than
// ListsAge or made by older rules (shelf.ListRules): those made from fresh ratings, and the curated ones (an
// award's winners), which need the ratings too (each title's name, year
// and votes). Curated lists that are missing are fetched even when the
// rated ones are fresh (an upgrade brings them in at the next run). A
// failure (no internet) keeps the old lists.
func (e *Env) shelfLists(ctx context.Context, dryRun bool, rep *ShelvesReport, say func(string)) error {
	lists, err := e.loadLists()
	if err != nil {
		return err
	}
	stale := func(curated bool) bool {
		n := 0
		for _, l := range lists {
			if l.Curated == curated {
				n++
				if e.Now().Sub(l.Made) > ListsAge || l.Rules < shelf.ListRules {
					return true
				}
			}
		}
		return n == 0
	}
	staleRated, staleCurated := stale(false), stale(true)
	if !staleRated && !staleCurated {
		return nil
	}
	if dryRun {
		rep.Lists = -1 // to make; how many is known after the download
		return nil
	}
	var curated []provider.Curated
	if staleCurated {
		curated, err = e.curatedLists(ctx, rep, say)
		if err != nil {
			return err
		}
		if len(curated) == 0 && !staleRated {
			return nil // nothing new to make: no need for the ratings
		}
	}
	set, err := e.Providers(ctx, provider.CapLists)
	if err != nil {
		if errors.Is(err, provider.ErrNoProviders) {
			return nil
		}
		return err
	}
	say("lists: downloading IMDb's ratings (some 200 MB; takes a while)")
	rated, err := set.Lists.Rated(ctx, shelf.MinDecadeVotes)
	if errors.Is(err, provider.ErrNotFound) {
		return nil // the source has no ratings: no lists
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rep.Problems = append(rep.Problems, fmt.Sprintf("lists: %v", err))
		return nil
	}
	in := make([]shelf.Rated, 0, len(rated))
	byID := make(map[string]shelf.Rated, len(rated))
	for _, r := range rated {
		sr := shelf.Rated{IMDb: r.IMDb, Kind: r.Kind, Title: r.Title, Year: r.Year, Votes: r.Votes, Rating: r.Rating, Genres: r.Genres, Mini: r.Mini}
		in = append(in, sr)
		byID[r.IMDb] = sr
	}
	made := e.Now()
	keep := map[string]bool{}
	save := func(l shelf.List) error {
		lf := outside.ListFile{ID: l.ID, Kind: l.Kind, Decade: l.Decade, Genre: l.Genre, Curated: l.Curated, Rules: shelf.ListRules, Made: made, Entries: []outside.ListEntry{}}
		for _, r := range l.Entries {
			lf.Entries = append(lf.Entries, outside.ListEntry{IMDb: r.IMDb, Kind: r.Kind, Title: r.Title, Year: r.Year, Votes: r.Votes, Rating: r.Rating})
		}
		if err := outside.Save(filepath.Join(e.L.Lists(), l.ID+".json"), lf); err != nil {
			return err
		}
		keep[l.ID+".json"] = true
		rep.Lists++
		return nil
	}
	for _, l := range shelf.MakeLists(in, made.Year()) {
		if err := save(l); err != nil {
			return err
		}
	}
	for _, c := range curated {
		if l := shelf.MakeCurated(c.ID, c.IMDb, byID); l != nil {
			if err := save(*l); err != nil {
				return err
			}
		}
	}
	say(fmt.Sprintf("lists: %d made from %d rated titles", rep.Lists, len(rated)))
	// A list the new ratings no longer make goes (a decade emptied out);
	// a curated one that could not be fetched now stays as it was.
	for _, l := range lists {
		f := l.ID + ".json"
		if keep[f] || l.Curated && !slices.ContainsFunc(curated, func(c provider.Curated) bool { return c.ID == l.ID }) {
			continue
		}
		if err := os.Remove(filepath.Join(e.L.Lists(), f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// curatedLists fetches the curated lists; none when there is no provider
// or it has none, and a problem when it fails.
func (e *Env) curatedLists(ctx context.Context, rep *ShelvesReport, say func(string)) ([]provider.Curated, error) {
	set, err := e.Providers(ctx, provider.CapCurated)
	if errors.Is(err, provider.ErrNoProviders) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	say("lists: asking for awards and collections")
	curated, err := set.Curated.Curated(ctx)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, provider.ErrNotFound):
		return nil, nil
	case err != nil:
		rep.Problems = append(rep.Problems, fmt.Sprintf("lists: %v", err))
		return nil, nil
	}
	return curated, nil
}

// shelfCard makes the card of a missing film; nil when there is none to
// make (not found, or looked up lately and not found).
func (e *Env) shelfCard(ctx context.Context, lib owned, f shelf.Film, dryRun bool, rep *ShelvesReport) (*outside.Card, error) {
	kind := f.Kind
	if kind == "" {
		kind = meta.KindMovie
	}
	tmdb := f.TMDB
	if tmdb == 0 {
		// A list's title: find it on TMDB by its IMDb id, unless that
		// found nothing lately.
		if at, err := e.waiting(ctx, f.IMDb, state.LookupCard, ""); err != nil || !at.IsZero() {
			return nil, err
		}
		if dryRun {
			rep.Cards++
			return nil, nil
		}
		set, err := e.Providers(ctx, provider.CapMetadata)
		if err != nil {
			return nil, err
		}
		cand, err := set.Metadata.Lookup(ctx, meta.IDs{IMDb: f.IMDb}, kind)
		if errors.Is(err, provider.ErrNotFound) {
			return nil, e.recordLookup(ctx, f.IMDb, state.LookupCard, "", false)
		}
		if err != nil {
			return nil, err
		}
		tmdb = cand.IDs.TMDB
	} else if dryRun {
		rep.Cards++
		return nil, nil
	}
	c, err := e.fetchCard(ctx, tmdb, kind)
	if err != nil {
		return nil, err
	}
	if c.IDs.IMDb == "" {
		c.IDs.IMDb = f.IMDb
		if c.IDs.IMDb != "" {
			c.ID = c.IDs.IMDb
		}
	}
	if f.TMDB != 0 && c.IDs.IMDb != "" {
		if err := e.noteIMDb(f.TMDB, c.IDs.IMDb); err != nil {
			return nil, err
		}
	}
	if lib.imdb[c.IDs.IMDb] {
		return &c, nil // owned under its IMDb id: no card
	}
	dir := filepath.Join(e.L.Missing(), c.ID)
	if c.Poster, err = e.cardPoster(ctx, c, dir); err != nil {
		return nil, err
	}
	if err := outside.Save(filepath.Join(dir, outside.CardFile), c); err != nil {
		return nil, err
	}
	if f.IMDb != "" {
		if err := e.recordLookup(ctx, f.IMDb, state.LookupCard, "", true); err != nil {
			return nil, err
		}
	}
	rep.Cards++
	return &c, nil
}

// noteIMDb records a film's IMDb id in every filmography that names it
// by its TMDB id, so the library matches it by either.
func (e *Env) noteIMDb(tmdb int64, imdb string) error {
	files, err := filepath.Glob(filepath.Join(e.L.People(), "*", outside.FilmographyFile))
	if err != nil {
		return err
	}
	for _, p := range files {
		var fg outside.Filmography
		if err := outside.Load(p, &fg); err != nil {
			continue
		}
		changed := false
		for i := range fg.Films {
			if fg.Films[i].TMDB == tmdb && fg.Films[i].IMDb != imdb {
				fg.Films[i].IMDb, changed = imdb, true
			}
		}
		if changed {
			if err := outside.Save(p, fg); err != nil {
				return err
			}
		}
	}
	return nil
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
	if x.IMDb == "" && strings.HasPrefix(p.ID, "nm") {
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

// fetchCard describes a missing title, by its TMDB id, in the metadata
// languages.
func (e *Env) fetchCard(ctx context.Context, tmdb int64, kind string) (outside.Card, error) {
	set, err := e.Providers(ctx, provider.CapMetadata)
	if err != nil {
		return outside.Card{}, err
	}
	t, err := set.Metadata.Title(ctx, meta.IDs{TMDB: tmdb}, kind, e.Cfg.MetadataLangs)
	if err != nil {
		return outside.Card{}, err
	}
	c := outside.Card{
		ID: t.IDs.IMDb, IDs: meta.IDs{IMDb: t.IDs.IMDb, TMDB: tmdb}, Kind: kind,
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

// wantedCards are the films the shelves lack, by TMDB and IMDb id, from
// what is on the drive (no network), for gc.
func (e *Env) wantedCards() (cards, owned, error) {
	want := newCards()
	lib, err := e.shelfLibrary()
	if err != nil {
		return want, lib, err
	}
	missing, err := e.missingFilms(lib)
	if err != nil {
		return want, lib, err
	}
	for _, f := range missing {
		if f.TMDB != 0 {
			want.tmdb[f.TMDB] = true
		}
		if f.IMDb != "" {
			want.imdb[f.IMDb] = true
		}
	}
	return want, lib, nil
}

// ticker says a progress line at most every 10 seconds, and always the
// last one.
func (e *Env) ticker(say func(string)) func(last bool, line func() string) {
	var at time.Time
	return func(last bool, line func() string) {
		if now := time.Now(); last || now.Sub(at) >= 10*time.Second {
			at = now
			say(line())
		}
	}
}
