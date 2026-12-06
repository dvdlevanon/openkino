package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/journey"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
)

// library is the whole catalog in memory: a family's library is small,
// and browsing it is then plain Go. It is rebuilt when catalog.db changes.
type library struct {
	titles    map[string]*catalog.Title
	order     []*catalog.Title // by title, for browsing
	people    map[string]*catalog.Person
	companies map[string]*catalog.Company
	videos    map[string]videoRef // video id → where it is
	byPerson  map[string][]personCredit
	byCompany map[string][]*catalog.Title
	genres    []genreCount
	// journeys are the JourneyMaker's over this library; journeyByID
	// indexes them.
	journeys    []journey.Journey
	journeyByID map[string]int
	// shelves holds what Shelves are made from (see shelves.go).
	shelves  shelfData
	loadedAt time.Time
	store    *catalogsqlite.Store // for search
	// hidden are the titles left out of this view's lists (see view):
	// still found by id, never listed. Not nil only when the view shows
	// only what plays now.
	hidden map[string]bool

	// Views in other language orders (see localized), made on first use.
	mu    sync.Mutex
	views map[string]*library
}

// videoRef locates a video: its title and, for an episode, the episode.
type videoRef struct {
	title   *catalog.Title
	episode *catalog.Episode // nil for a movie
	video   *catalog.Video
}

type personCredit struct {
	title  *catalog.Title
	credit catalog.Credit
}

type genreCount struct {
	ID, Name string
	Count    int
}

func emptyLibrary() *library {
	return &library{
		titles: map[string]*catalog.Title{}, people: map[string]*catalog.Person{}, companies: map[string]*catalog.Company{},
		videos: map[string]videoRef{}, byPerson: map[string][]personCredit{}, byCompany: map[string][]*catalog.Title{},
	}
}

func loadLibrary(ctx context.Context, st *catalogsqlite.Store) (*library, error) {
	tids, err := st.TitleIDs(ctx)
	if err != nil {
		return nil, err
	}
	var titles []*catalog.Title
	for _, id := range tids {
		t, err := st.Title(ctx, id)
		if err != nil {
			return nil, err
		}
		titles = append(titles, &t)
	}
	people, err := st.People(ctx)
	if err != nil {
		return nil, err
	}
	companies, err := st.Companies(ctx)
	if err != nil {
		return nil, err
	}
	lib := indexLibrary(titles, people, companies)
	lib.store = st
	credits, err := st.FilmCredits(ctx)
	if err != nil {
		return nil, err
	}
	outside, err := st.OutsideTitles(ctx)
	if err != nil {
		return nil, err
	}
	lists, err := st.Lists(ctx)
	if err != nil {
		return nil, err
	}
	lib.shelves = makeShelfData(lib, credits, outside, lists)
	return lib, nil
}

// indexLibrary makes a library of titles, people and companies.
func indexLibrary(titles []*catalog.Title, people []catalog.Person, companies []catalog.Company) *library {
	lib := emptyLibrary()
	genres := map[string]*genreCount{}
	for _, tp := range titles {
		lib.order = append(lib.order, tp)
		lib.addTitle(tp)
		for _, c := range tp.Credits {
			lib.byPerson[c.PersonID] = append(lib.byPerson[c.PersonID], personCredit{tp, c})
		}
		for _, c := range tp.Companies {
			lib.byCompany[c.ID] = append(lib.byCompany[c.ID], tp)
		}
		for _, g := range tp.Genres {
			if genres[g.ID] == nil {
				genres[g.ID] = &genreCount{ID: g.ID, Name: g.Name}
			}
			genres[g.ID].Count++
		}
	}
	sort.SliceStable(lib.order, func(i, j int) bool {
		return strings.ToLower(lib.order[i].Title) < strings.ToLower(lib.order[j].Title)
	})
	for _, g := range genres {
		lib.genres = append(lib.genres, *g)
	}
	sort.Slice(lib.genres, func(i, j int) bool { return lib.genres[i].Name < lib.genres[j].Name })
	for i := range people {
		lib.people[people[i].ID] = &people[i]
	}
	for i := range companies {
		lib.companies[companies[i].ID] = &companies[i]
	}
	lib.journeys = makeJourneys(lib.order)
	lib.journeyByID = make(map[string]int, len(lib.journeys))
	for i, j := range lib.journeys {
		lib.journeyByID[j.ID] = i
	}
	lib.loadedAt = time.Now()
	return lib
}

// addTitle makes a title and its videos found by id.
func (l *library) addTitle(tp *catalog.Title) {
	l.titles[tp.ID] = tp
	for i := range tp.Videos {
		v := &tp.Videos[i]
		ref := videoRef{title: tp, video: v}
		if v.EpisodeID != "" {
			for j := range tp.Episodes {
				if tp.Episodes[j].ID == v.EpisodeID {
					ref.episode = &tp.Episodes[j]
				}
			}
		}
		l.videos[v.ID] = ref
	}
}

// view is the library as a profile sees it: localized in langs and, with
// playableOnly, listing only the titles a browser plays now (see
// playable). The rest are still found by id (a link, the history), but no
// list, row, search, person, company, genre or journey shows them.
// Shelves are left as they are: they show what the house has. Made once
// per choice, while this catalog is loaded.
func (l *library) view(langs []string, playableOnly bool) *library {
	v := l.localized(langs)
	if !playableOnly {
		return v
	}
	key := strings.Join(langs, ",") + "|playable"
	l.mu.Lock()
	defer l.mu.Unlock()
	if x, ok := l.views[key]; ok {
		return x
	}
	var shown, hidden []*catalog.Title
	for _, t := range v.order {
		if playable(t) {
			shown = append(shown, t)
		} else {
			hidden = append(hidden, t)
		}
	}
	people := make([]catalog.Person, 0, len(v.people))
	for _, p := range v.people {
		people = append(people, *p)
	}
	companies := make([]catalog.Company, 0, len(v.companies))
	for _, c := range v.companies {
		companies = append(companies, *c)
	}
	x := indexLibrary(shown, people, companies)
	x.store = v.store
	x.shelves = v.shelves
	x.hidden = map[string]bool{}
	for _, t := range hidden {
		x.addTitle(t)
		x.hidden[t.ID] = true
	}
	if l.views == nil {
		l.views = map[string]*library{}
	}
	l.views[key] = x
	return x
}

// localized is the library as seen in langs (the language wanted, then
// the rest as fallback): each title's, episode's and person's text and
// each title's poster picked for them, and titles sorted by that name. It
// is made once per order, while this catalog is loaded.
func (l *library) localized(langs []string) *library {
	if len(langs) == 0 {
		return l
	}
	key := strings.Join(langs, ",")
	l.mu.Lock()
	defer l.mu.Unlock()
	if v, ok := l.views[key]; ok {
		return v
	}
	titles := make([]*catalog.Title, 0, len(l.order))
	for _, t := range l.order {
		c := *t
		c.Title = pickText(t.Langs, langs, func(x catalog.Local) string { return x.Title }, t.Title)
		c.Overview = pickText(t.Langs, langs, func(x catalog.Local) string { return x.Overview }, t.Overview)
		c.Poster = ingest.PickPoster(posters(t.Langs), t.Poster, langs)
		c.Episodes = slices.Clone(t.Episodes)
		for i := range c.Episodes {
			e := &c.Episodes[i]
			e.Title = pickText(e.Langs, langs, func(x catalog.Local) string { return x.Title }, e.Title)
			e.Overview = pickText(e.Langs, langs, func(x catalog.Local) string { return x.Overview }, e.Overview)
		}
		c.Videos = slices.Clone(t.Videos)
		titles = append(titles, &c)
	}
	people := make([]catalog.Person, 0, len(l.people))
	for _, p := range l.people {
		c := *p
		for _, lang := range langs {
			if b := p.Bios[lang]; b != "" {
				c.Bio = b
				break
			}
		}
		people = append(people, c)
	}
	companies := make([]catalog.Company, 0, len(l.companies))
	for _, c := range l.companies {
		companies = append(companies, *c)
	}
	v := indexLibrary(titles, people, companies)
	v.store = l.store
	v.shelves = l.shelves.localized(langs)
	if l.views == nil {
		l.views = map[string]*library{}
	}
	l.views[key] = v
	return v
}

// pickText is the first non-empty field of langs in order, else fallback.
func pickText(byLang map[string]catalog.Local, langs []string, field func(catalog.Local) string, fallback string) string {
	for _, l := range langs {
		if s := field(byLang[l]); s != "" {
			return s
		}
	}
	return fallback
}

func posters(byLang map[string]catalog.Local) map[string]string {
	out := map[string]string{}
	for l, x := range byLang {
		if x.Poster != "" {
			out[l] = x.Poster
		}
	}
	return out
}

// title finds a title by its id, or by an IMDb id an ok- title was later
// mapped to.
func (l *library) title(ctx context.Context, id string) (*catalog.Title, bool) {
	if t, ok := l.titles[id]; ok {
		return t, true
	}
	if l.store != nil && ids.IsIMDbTitle(id) {
		if okID, err := l.store.ResolveID(ctx, id); err == nil {
			t, found := l.titles[okID]
			return t, found
		}
	}
	return nil, false
}

// catalogHolder keeps the library loaded from catalog.db and reloads it
// when build swaps in a new file.
type catalogHolder struct {
	path string
	log  *slog.Logger // nil: none

	mu    sync.Mutex
	lib   *library
	stamp fileStamp
}

type fileStamp struct {
	ino   uint64
	size  int64
	mtime time.Time
}

func stampOf(path string) (fileStamp, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, err
	}
	st := fileStamp{size: fi.Size(), mtime: fi.ModTime()}
	if sys, ok := fi.Sys().(*syscall.Stat_t); ok {
		st.ino = sys.Ino
	}
	return st, nil
}

// get returns the current library, loading or reloading it first if the
// file changed. Without a catalog.db yet, the library is empty.
func (h *catalogHolder) get(ctx context.Context) (*library, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, err := stampOf(h.path)
	if errors.Is(err, os.ErrNotExist) {
		if h.lib == nil || h.stamp != (fileStamp{}) {
			h.closeLocked()
			h.lib, h.stamp = emptyLibrary(), fileStamp{}
		}
		return h.lib, nil
	}
	if err != nil {
		return nil, err
	}
	if h.lib != nil && st == h.stamp {
		return h.lib, nil
	}
	start := time.Now()
	var dbLog *slog.Logger
	if h.log != nil {
		dbLog = logx.Component(h.log, "db")
	}
	// Read through once in order first: loading, and search after it, then
	// find the file in memory instead of seeking all over a cold disk.
	preloaded, _ := sqlitedb.Preload(h.path)
	read := time.Since(start)
	store, err := catalogsqlite.Open(ctx, h.path, catalogsqlite.Options{ReadOnly: true, Log: dbLog})
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	lib, err := loadLibrary(ctx, store)
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("catalog: %w", err)
	}
	if h.log != nil {
		what := "catalog loaded"
		if h.lib != nil {
			what = "catalog reloaded: catalog.db changed"
		}
		logx.Component(h.log, "catalog").Info(what, "titles", len(lib.titles), "videos", len(lib.videos),
			"people", len(lib.people), "companies", len(lib.companies), "read", logx.Size(preloaded), "read_took", read, "took", time.Since(start))
	}
	h.closeLocked()
	h.lib, h.stamp = lib, st
	return lib, nil
}

// invalidate makes the next get reload (after the server itself wrote the
// catalog).
func (h *catalogHolder) invalidate() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stamp = fileStamp{ino: ^uint64(0)}
}

func (h *catalogHolder) closeLocked() {
	if h.lib != nil && h.lib.store != nil {
		_ = h.lib.store.Close()
	}
}

func (h *catalogHolder) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closeLocked()
	h.lib = nil
}

// credits of a role, in billing order.
func credits(t *catalog.Title, role string) []catalog.Credit {
	var out []catalog.Credit
	for _, c := range t.Credits {
		if c.Role == role {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b catalog.Credit) int { return a.BillingOrder - b.BillingOrder })
	return out
}

// bioSource is where the bio a person is shown comes from: the link of
// the article it is the lead of, or "" for the people provider's own.
func bioSource(p *catalog.Person) string {
	for lang, b := range p.Bios {
		if b == p.Bio {
			return p.BioSources[lang]
		}
	}
	return ""
}
