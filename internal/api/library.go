package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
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
	loadedAt  time.Time
	store     *catalogsqlite.Store // for search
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
	lib := emptyLibrary()
	lib.store = st
	tids, err := st.TitleIDs(ctx)
	if err != nil {
		return nil, err
	}
	genres := map[string]*genreCount{}
	for _, id := range tids {
		t, err := st.Title(ctx, id)
		if err != nil {
			return nil, err
		}
		tp := &t
		lib.titles[id] = tp
		lib.order = append(lib.order, tp)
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
			lib.videos[v.ID] = ref
		}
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
	people, err := st.People(ctx)
	if err != nil {
		return nil, err
	}
	for i := range people {
		lib.people[people[i].ID] = &people[i]
	}
	companies, err := st.Companies(ctx)
	if err != nil {
		return nil, err
	}
	for i := range companies {
		lib.companies[companies[i].ID] = &companies[i]
	}
	lib.loadedAt = time.Now()
	return lib, nil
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
	store, err := catalogsqlite.Open(ctx, h.path, catalogsqlite.Options{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	lib, err := loadLibrary(ctx, store)
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("catalog: %w", err)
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
