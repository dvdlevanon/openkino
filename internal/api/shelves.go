package api

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/shelf"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// imgMissing is the image kind of a missing title's card.
const imgMissing = "missing"

// shelfData is what Shelves are made from: everyone with a filmography,
// and the films it names that the library may lack.
type shelfData struct {
	people  []shelf.Person
	lists   []shelf.List
	outside map[int64]*catalog.OutsideTitle // by TMDB id
	byIMDb  map[string]*catalog.OutsideTitle
	cards   map[string]*catalog.OutsideTitle // by card id (its folder in missing/)
	byTMDB  map[int64]*catalog.Title         // library titles by TMDB id
}

func makeShelfData(lib *library, credits []catalog.FilmCredit, outside []catalog.OutsideTitle, lists []catalog.List) shelfData {
	d := shelfData{
		outside: map[int64]*catalog.OutsideTitle{}, byIMDb: map[string]*catalog.OutsideTitle{},
		cards: map[string]*catalog.OutsideTitle{}, byTMDB: map[int64]*catalog.Title{},
	}
	for i := range outside {
		d.index(&outside[i])
	}
	for _, l := range lists {
		sl := shelf.List{ID: l.ID, Kind: l.Kind, Decade: l.Decade, Genre: l.Genre}
		for _, x := range l.Entries {
			sl.Entries = append(sl.Entries, shelf.Rated{IMDb: x.IMDbID, Kind: x.Kind, Title: x.Title, Year: x.Year, Votes: x.Votes, Rating: x.Rating})
		}
		d.lists = append(d.lists, sl)
	}
	for _, t := range lib.order {
		if t.TMDBID != 0 && t.Kind == catalog.KindMovie {
			d.byTMDB[t.TMDBID] = t
		}
	}
	var cur *shelf.Person
	films := map[int64]int{}
	for _, c := range credits { // sorted by person, film, job
		if cur == nil || cur.ID != c.PersonID {
			name := c.PersonID
			if p := lib.people[c.PersonID]; p != nil {
				name = p.Name
			}
			d.people = append(d.people, shelf.Person{ID: c.PersonID, Name: name})
			cur, films = &d.people[len(d.people)-1], map[int64]int{}
		}
		i, ok := films[c.TMDBID]
		if !ok {
			o := d.outside[c.TMDBID]
			if o == nil {
				continue
			}
			i = len(cur.Films)
			films[c.TMDBID] = i
			cur.Films = append(cur.Films, shelf.Film{
				TMDB: o.TMDBID, IMDb: o.IMDbID, Title: o.Title, Released: o.Released, Votes: o.Votes, Documentary: o.Documentary,
			})
		}
		f := &cur.Films[i]
		f.Jobs = append(f.Jobs, c.Job)
		if c.Billing > 0 {
			f.Billing = c.Billing
		}
	}
	return d
}

// index adds a film the filmographies or lists name.
func (d *shelfData) index(o *catalog.OutsideTitle) {
	d.outside[o.TMDBID] = o
	if o.IMDbID != "" {
		d.byIMDb[o.IMDbID] = o
	}
	if o.CardID != "" {
		d.cards[o.CardID] = o
	}
}

// localized is the data with the cards' titles and overviews in langs.
func (d shelfData) localized(langs []string) shelfData {
	out := d
	out.outside = make(map[int64]*catalog.OutsideTitle, len(d.outside))
	out.byIMDb = make(map[string]*catalog.OutsideTitle, len(d.byIMDb))
	out.cards = make(map[string]*catalog.OutsideTitle, len(d.cards))
	for _, o := range d.outside {
		c := *o
		c.Title = pickText(o.Langs, langs, func(x catalog.Local) string { return x.Title }, o.Title)
		c.Overview = pickText(o.Langs, langs, func(x catalog.Local) string { return x.Overview }, o.Overview)
		out.index(&c)
	}
	return out
}

// owned finds a film in the library: by TMDB id, else by IMDb id.
func (l *library) ownedFilm(f shelf.Film) (*catalog.Title, bool) {
	if t, ok := l.shelves.byTMDB[f.TMDB]; ok && f.TMDB != 0 {
		return t, true
	}
	if f.IMDb != "" {
		if t, ok := l.titles[f.IMDb]; ok {
			return t, true
		}
	}
	return nil, false
}

// gold: every video encoded, with subtitles in every language in langs.
func gold(t *catalog.Title, langs []string) bool {
	if len(t.Videos) == 0 {
		return false
	}
	for _, v := range t.Videos {
		if v.Codec != "av1" {
			return false
		}
		for _, l := range langs {
			if !slices.ContainsFunc(v.Subtitles, func(s catalog.Subtitle) bool { return s.Language == l }) {
				return false
			}
		}
	}
	return true
}

// makeShelves runs the ShelfMaker over the library and the house's
// unwanted titles.
func (s *Server) makeShelves(r *http.Request, lib *library) ([]shelf.Shelf, error) {
	unwanted, err := s.State.UnwantedTitles(r.Context())
	if err != nil {
		return nil, err
	}
	keys := make(map[string]bool, len(unwanted))
	for k := range unwanted {
		keys[k] = true
	}
	return shelf.Rules{}.Make(shelf.Input{
		Today:  s.Now().Format(time.DateOnly),
		People: lib.shelves.people,
		Owned: func(f shelf.Film) (shelf.Owned, bool) {
			t, ok := lib.ownedFilm(f)
			if !ok {
				return shelf.Owned{}, false
			}
			return shelf.Owned{TitleID: t.ID, Gold: gold(t, s.Cfg.SubtitleLangs)}, true
		},
		Unwanted: keys,
		Lists:    lib.shelves.lists,
	}), nil
}

// shelfCard is a shelf as a card.
type shelfCard struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Label    string            `json:"label"`
	Args     map[string]string `json:"args,omitempty"`
	Photo    imageView         `json:"photo,omitempty"`
	Posters  []imageView       `json:"posters"` // owned titles' first
	Have     int               `json:"have"`
	Want     int               `json:"want"`
	Unwanted int               `json:"unwanted"`
	Stars    int               `json:"stars"`
	Gold     bool              `json:"gold"`
	Complete bool              `json:"complete"`
}

// missingView is a film a shelf lacks.
type missingView struct {
	ID         string    `json:"id"` // its key for "unwanted"
	Kind       string    `json:"kind"`
	TMDBID     int64     `json:"tmdb_id"`
	IMDbID     string    `json:"imdb_id,omitempty"`
	Title      string    `json:"title"`
	Year       int       `json:"year,omitempty"`
	Overview   string    `json:"overview,omitempty"`
	RuntimeMin int       `json:"runtime_min,omitempty"`
	Poster     imageView `json:"poster,omitempty"`
	Votes      int       `json:"votes"`
	Rating     float64   `json:"rating,omitempty"`
}

// shelfItem is one film on a shelf: owned (its title) or missing.
type shelfItem struct {
	Owned    bool          `json:"owned"`
	Gold     bool          `json:"gold"`
	Unwanted bool          `json:"unwanted"`
	Title    *titleSummary `json:"title,omitempty"`
	Missing  *missingView  `json:"missing,omitempty"`
}

type shelfDetail struct {
	shelfCard
	Items  []shelfItem  `json:"items"`
	Person *shelfPerson `json:"person,omitempty"` // a person's shelf: who they are
}

// shelfPerson is who a person's shelf is about: their bio and how many
// library titles they have in each role.
type shelfPerson struct {
	Bio       string         `json:"bio,omitempty"`
	BioSource string         `json:"bio_source,omitempty"`
	Roles     map[string]int `json:"roles"`
}

func (l *library) shelfPersonOf(id string) *shelfPerson {
	p := l.people[id]
	if p == nil {
		return nil
	}
	out := &shelfPerson{Bio: p.Bio, BioSource: bioSource(p), Roles: map[string]int{}}
	seen := map[string]bool{}
	for _, c := range l.byPerson[id] {
		if k := c.credit.Role + "|" + c.title.ID; !seen[k] {
			seen[k] = true
			out.Roles[c.credit.Role]++
		}
	}
	return out
}

func (l *library) shelfCardOf(sh shelf.Shelf, wt *watching) shelfCard {
	c := shelfCard{
		ID: sh.ID, Kind: sh.Kind, Label: sh.Name, Args: map[string]string{"person_id": sh.PersonID, "name": sh.Name},
		Have: sh.Have, Want: sh.Want, Stars: sh.Stars, Gold: sh.Gold, Complete: sh.Complete(), Posters: []imageView{},
	}
	if sh.Kind == shelf.KindList {
		c.Args = map[string]string{"list": sh.List.Kind, "count": fmt.Sprint(len(sh.Items))}
		if sh.List.Decade != 0 {
			c.Args["decade"] = fmt.Sprint(sh.List.Decade)
		}
		if sh.List.Genre != "" {
			c.Args["genre"] = sh.List.Genre
		}
	}
	if p := l.people[sh.PersonID]; p != nil {
		c.Photo = picture(imgPerson, p.ID, p.Photo, "photo")
	}
	for _, it := range sh.Items {
		if it.Unwanted {
			c.Unwanted++
		}
		if t := l.titles[it.TitleID]; it.Owned && t != nil && len(c.Posters) < postersIn && sh.Kind != shelf.KindList {
			if p := summary(t, wt).Poster; p != nil {
				c.Posters = append(c.Posters, p)
			}
		}
	}
	if sh.Kind == shelf.KindList {
		c.Posters = l.listPosters(sh, wt)
	}
	return c
}

// listCover is how many posters make a list's cover (a 3 × 3 mosaic).
const listCover = 9

// listPosters are a list's posters for its cover: listCover of them,
// spread evenly over the whole list, owned and missing alike (not the
// unwanted), so the cover is a glimpse of all it holds, not of its first
// few films.
func (l *library) listPosters(sh shelf.Shelf, wt *watching) []imageView {
	all := []imageView{}
	for _, it := range sh.Items {
		var p imageView
		switch {
		case it.Unwanted:
		case it.Owned:
			if t := l.titles[it.TitleID]; t != nil {
				p = summary(t, wt).Poster
			}
		default:
			p = l.missingOf(it.Film, it.Key).Poster
		}
		if p != nil {
			all = append(all, p)
		}
	}
	if len(all) <= listCover {
		return all
	}
	out := make([]imageView, 0, listCover)
	for i := range listCover {
		out = append(out, all[i*len(all)/listCover])
	}
	return out
}

func (l *library) missingOf(f shelf.Film, key string) *missingView {
	m := &missingView{ID: key, Kind: cmp.Or(f.Kind, catalog.KindMovie), TMDBID: f.TMDB, IMDbID: f.IMDb, Title: f.Title, Year: f.Year, Votes: f.Votes}
	if len(f.Released) >= 4 {
		fmt.Sscanf(f.Released[:4], "%d", &m.Year) //nolint:errcheck // a bad date leaves no year
	}
	o := l.shelves.outside[f.TMDB]
	if f.TMDB == 0 && f.IMDb != "" {
		o = l.shelves.byIMDb[f.IMDb]
	}
	if o != nil {
		m.TMDBID = o.TMDBID
		m.Title, m.Overview, m.RuntimeMin, m.Rating = o.Title, o.Overview, o.RuntimeMin, o.Rating
		if o.IMDbID != "" {
			m.IMDbID = o.IMDbID
		}
		if o.Year != 0 {
			m.Year = o.Year
		}
		if o.CardID != "" {
			m.Poster = picture(imgMissing, o.CardID, o.Poster, "poster")
		}
	}
	return m
}

// getShelves lists the shelves (?kind= narrows to a kind, ?stars=complete
// to the complete ones), the closest to complete first, with the kinds
// and their counts.
func (s *Server) getShelves(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	shelves, err := s.makeShelves(r, lib)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	type kindCount struct {
		Kind     string `json:"kind"`
		Count    int    `json:"count"`
		Complete int    `json:"complete"`
	}
	var kinds []kindCount
	kind, stars := r.URL.Query().Get("kind"), r.URL.Query().Get("stars")
	out := []shelfCard{}
	complete := 0
	for _, sh := range shelves {
		i := slices.IndexFunc(kinds, func(k kindCount) bool { return k.Kind == sh.Kind })
		if i < 0 {
			kinds = append(kinds, kindCount{Kind: sh.Kind})
			i = len(kinds) - 1
		}
		kinds[i].Count++
		if sh.Complete() {
			kinds[i].Complete++
			complete++
		}
		if kind != "" && sh.Kind != kind || stars == "complete" && !sh.Complete() {
			continue
		}
		out = append(out, lib.shelfCardOf(sh, wt))
	}
	if kinds == nil {
		kinds = []kindCount{}
	}
	// The tabs in the order shelves are made: directors first, actors last.
	slices.SortStableFunc(kinds, func(a, b kindCount) int { return cmp.Compare(kindOrder(a.Kind), kindOrder(b.Kind)) })
	writeJSON(w, http.StatusOK, struct {
		Kinds    []kindCount `json:"kinds"`
		Complete int         `json:"complete"`
		Shelves  []shelfCard `json:"shelves"`
	}{kinds, complete, out})
}

// kindOrder is where a kind of shelf comes among the tabs.
func kindOrder(kind string) int {
	if i := slices.Index([]string{shelf.KindDirector, shelf.KindList, shelf.KindProducer, shelf.KindActor}, kind); i >= 0 {
		return i
	}
	return 99
}

// getShelf is one shelf with its films in order.
func (s *Server) getShelf(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	shelves, err := s.makeShelves(r, lib)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	i := slices.IndexFunc(shelves, func(sh shelf.Shelf) bool { return sh.ID == r.PathValue("id") })
	if i < 0 {
		writeError(w, http.StatusNotFound, errors.New("no such shelf"))
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sh := shelves[i]
	d := shelfDetail{shelfCard: lib.shelfCardOf(sh, wt), Items: []shelfItem{}}
	if sh.PersonID != "" {
		d.Person = lib.shelfPersonOf(sh.PersonID)
	}
	for _, it := range sh.Items {
		x := shelfItem{Owned: it.Owned, Gold: it.Gold, Unwanted: it.Unwanted}
		if t := lib.titles[it.TitleID]; it.Owned && t != nil {
			ts := summary(t, wt)
			x.Title = &ts
		} else {
			x.Owned = false
			x.Missing = lib.missingOf(it.Film, it.Key)
		}
		d.Items = append(d.Items, x)
	}
	writeJSON(w, http.StatusOK, d)
}

// getShelvesMissing is the shopping list: every missing film once, by
// priority, with the shelves it would fill.
func (s *Server) getShelvesMissing(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	shelves, err := s.makeShelves(r, lib)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	names := map[string]shelf.Shelf{}
	for _, sh := range shelves {
		names[sh.ID] = sh
	}
	type shelfRef struct {
		ID    string            `json:"id"`
		Label string            `json:"label"`
		Kind  string            `json:"kind"`
		Args  map[string]string `json:"args,omitempty"`
		Want  int               `json:"want"` // missing from it, this one included
	}
	type wanted struct {
		Title    *missingView `json:"title"`
		Priority float64      `json:"priority"`
		Shelves  []shelfRef   `json:"shelves"`
	}
	out := []wanted{}
	for _, x := range shelf.Wants(shelves) {
		wn := wanted{Title: lib.missingOf(x.Item.Film, x.Item.Key), Priority: x.Priority}
		for _, id := range x.Shelves {
			sh := names[id]
			wn.Shelves = append(wn.Shelves, shelfRef{ID: id, Label: sh.Name, Kind: sh.Kind, Args: lib.shelfCardOf(sh, nil).Args, Want: sh.Want})
		}
		out = append(out, wn)
	}
	writeJSON(w, http.StatusOK, struct {
		Missing []wanted `json:"missing"`
	}{out})
}

// getShelvesMissingText is the missing films as plain text, a name per
// line with its year ("Heat (1995)"), to download: the shopping list's films by priority, or one
// shelf's (?shelf=) in its order. Names are in ?lang= when the cards have
// it (then in the metadata languages' order); series are left out, and so
// is what the house does not want.
func (s *Server) getShelvesMissingText(w http.ResponseWriter, r *http.Request) {
	full, err := s.catalog.get(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	lib := full.view(langOrder(r.URL.Query().Get("lang"), s.Cfg.MetadataLangs), false)
	shelves, err := s.makeShelves(r, lib)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var items []shelf.Item
	if id := r.URL.Query().Get("shelf"); id != "" {
		i := slices.IndexFunc(shelves, func(sh shelf.Shelf) bool { return sh.ID == id })
		if i < 0 {
			writeError(w, http.StatusNotFound, errors.New("no such shelf"))
			return
		}
		for _, it := range shelves[i].Items {
			if !it.Owned && !it.Unwanted {
				items = append(items, it)
			}
		}
	} else {
		for _, x := range shelf.Wants(shelves) {
			items = append(items, x.Item)
		}
	}
	var b strings.Builder
	for _, it := range items {
		m := lib.missingOf(it.Film, it.Key)
		name := strings.TrimSpace(m.Title)
		if m.Kind != catalog.KindMovie || name == "" {
			continue
		}
		if m.Year != 0 {
			name += fmt.Sprintf(" (%d)", m.Year)
		}
		b.WriteString(name + "\n")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="missing.txt"`)
	_, _ = io.WriteString(w, b.String())
}

// putUnwanted: the house does not want a title (a missing film's key).
func (s *Server) putUnwanted(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" || len(id) > 64 {
		writeError(w, http.StatusBadRequest, errors.New("bad title id"))
		return
	}
	if err := s.State.SetUnwanted(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.Log.Info("unwanted", "title", id)
	w.WriteHeader(http.StatusNoContent)
}

// deleteUnwanted: the house wants the title again.
func (s *Server) deleteUnwanted(w http.ResponseWriter, r *http.Request) {
	if err := s.State.WantAgain(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.Log.Info("wanted again", "title", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
