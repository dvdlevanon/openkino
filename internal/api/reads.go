package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/suggest"
	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

type profileView struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	Icon        string    `json:"icon"`
	KeepHistory bool      `json:"keep_history"`
	Style       styleView `json:"subtitle_style"`
	// MetadataLang is the language the profile sees titles, overviews, bios
	// and posters in; "" is languages.default_metadata.
	MetadataLang string `json:"metadata_lang"`
	// UILang is the language of the profile's interface; "" means the
	// default (languages.default_ui).
	UILang string `json:"ui_lang"`
	// Theme is the profile's colour theme in the web UI; "" means the
	// theme of its colour.
	Theme string `json:"theme"`
	// UIZoom is how big the web UI is drawn, in percent (100: normal).
	UIZoom int `json:"ui_zoom"`
	// Show is which titles lists show: "playable" (only those a browser
	// plays now) or "" (all).
	Show string `json:"show"`
	// Keyboard is when the on-screen keyboard opens: "auto" (whenever a
	// text field gets focus) or "" (only from its button).
	Keyboard string `json:"keyboard"`
	// Mode is which openkino the profile sees: "advanced" or "" (simple).
	Mode string `json:"mode"`
	// HomeSeed orders the home rows; POST …/shuffle picks a new one.
	HomeSeed int64 `json:"home_seed"`
}

type styleView struct {
	SizePercent int    `json:"size_percent"`
	Color       string `json:"color"`
	Outline     int    `json:"outline"`
	Font        string `json:"font"`
}

func profileOfState(p state.Profile) profileView {
	return profileView{ID: p.ID, Name: p.Name, Color: p.Color, Icon: p.Icon, KeepHistory: p.KeepHistory, MetadataLang: p.MetadataLang, UILang: p.UILang, Theme: p.Theme, UIZoom: p.UIZoom, Show: p.Show, Keyboard: p.Keyboard, Mode: p.Mode, HomeSeed: p.HomeSeed,
		Style: styleView{SizePercent: p.Style.SizePercent, Color: p.Style.Color, Outline: p.Style.Outline, Font: p.Style.Font}}
}

func (s *Server) getProfiles(w http.ResponseWriter, r *http.Request) {
	ps, err := s.State.Profiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]profileView, 0, len(ps))
	for _, p := range ps {
		out = append(out, profileOfState(p))
	}
	writeJSON(w, http.StatusOK, out)
}

// watchingOf loads a profile's progress: the videos it started or
// watched, most recent first. A peek (state.Progress.Started) is kept in
// state.db, to add up, but nothing shows it: not Continue watching, a
// progress bar, a resume point, the history or the suggestions.
func (s *Server) watchingOf(ctx context.Context, p state.Profile) (*watching, []state.Progress, error) {
	all, err := s.State.History(ctx, p.ID, 100000)
	if err != nil {
		return nil, nil, err
	}
	hist := make([]state.Progress, 0, len(all))
	for _, h := range all {
		if h.Started() {
			hist = append(hist, h)
		}
	}
	rated, err := s.State.Ratings(ctx, p.ID)
	if err != nil {
		return nil, nil, err
	}
	later, err := s.State.Later(ctx, p.ID)
	if err != nil {
		return nil, nil, err
	}
	w := &watching{byVideo: map[string]state.Progress{}, rated: map[string]int{}, later: map[string]bool{}}
	for _, it := range later {
		w.later[it.TitleID] = true
		w.laterIDs = append(w.laterIDs, it.TitleID)
	}
	for _, h := range hist {
		w.byVideo[h.VideoID] = h
	}
	for id, r := range rated {
		w.rated[id] = r.Rating
	}
	return w, hist, nil
}

// resumeView is a video to continue.
type resumeView struct {
	Title    titleSummary `json:"title"`
	VideoID  string       `json:"video_id"`
	Episode  string       `json:"episode,omitempty"` // "S1 E4: Cancer Man"
	Progress progressView `json:"progress"`
}

func episodeLabel(e *catalog.Episode) string {
	if e == nil {
		return ""
	}
	l := fmt.Sprintf("S%d E%d", e.Season, e.Number)
	if e.Title != "" {
		l += ": " + e.Title
	}
	return l
}

type rowView struct {
	Kind   string            `json:"kind"`
	Label  string            `json:"label"`
	Reason string            `json:"reason"`
	Args   map[string]string `json:"args,omitempty"` // for the interface to word the row in its language
	Items  []rowItem         `json:"items"`
}

type rowItem struct {
	Title   titleSummary      `json:"title"`
	VideoID string            `json:"video_id,omitempty"`
	Reason  string            `json:"reason"`
	Args    map[string]string `json:"args,omitempty"`
}

type homeView struct {
	Continue  []resumeView   `json:"continue"`
	Later     []titleSummary `json:"later"` // the profile's Watch later list, the latest added first
	Rows      []rowView      `json:"rows"`
	Genres    []genreView    `json:"genres"`
	GenreRows []genreRow     `json:"genre_rows"` // a row per genre, biggest first
}

// genreRow is a genre's titles on the home page, newest first; Count is
// how many it has in all (Browse lists them).
type genreRow struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Count int            `json:"count"`
	Items []titleSummary `json:"items"`
}

// genreRowSize is how many titles a home genre row shows.
const genreRowSize = 24

type genreView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (s *Server) getHome(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	p := profileOf(r)
	wt, hist, err := s.watchingOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	home := homeView{Continue: continueOf(lib, wt, hist), Later: laterOf(lib, wt, laterLimit), Rows: []rowView{}, Genres: genresOf(lib), GenreRows: genreRows(lib, wt, uint64(p.HomeSeed))}

	// The profile's seed orders the rows until it shuffles; ?seed=
	// overrides it (tests, and "Surprise me", which wants a fresh pick).
	seed := uint64(p.HomeSeed)
	if v := r.URL.Query().Get("seed"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			seed = n
		}
	}
	in := suggest.Input{Now: s.Now(), Seed: seed, Surprise: suggest.Filter{Kind: r.URL.Query().Get("surprise_kind"), Genre: r.URL.Query().Get("surprise_genre")}}
	for _, t := range lib.order {
		in.Library = append(in.Library, suggestTitle(t))
	}
	for _, h := range hist {
		in.History = append(in.History, suggest.Watch{VideoID: h.VideoID, Watched: h.Watched, UpdatedAt: h.UpdatedAt})
	}
	for _, row := range (suggest.Rules{}).Suggest(in) {
		rv := rowView{Kind: row.Kind, Label: row.Label, Reason: row.Reason, Args: row.Args}
		for _, it := range row.Items {
			t, ok := lib.titles[it.TitleID]
			if !ok || lib.hidden[t.ID] {
				continue
			}
			rv.Items = append(rv.Items, rowItem{Title: summary(t, wt), VideoID: it.VideoID, Reason: it.Reason, Args: it.Args})
		}
		if len(rv.Items) > 0 {
			home.Rows = append(home.Rows, rv)
		}
	}
	writeJSON(w, http.StatusOK, home)
}

// continueOf is what the profile began and did not finish, the latest
// first.
func continueOf(lib *library, wt *watching, hist []state.Progress) []resumeView {
	out := []resumeView{}
	for _, h := range hist {
		if h.Watched || h.Position <= 0 || len(out) == 10 {
			continue
		}
		ref, ok := lib.videos[h.VideoID]
		if !ok || lib.hidden != nil && !ingest.Plays(ref.video) { // only what plays now: not this one
			continue
		}
		out = append(out, resumeView{Title: summary(ref.title, wt), VideoID: h.VideoID,
			Episode: episodeLabel(ref.episode), Progress: *progressOf(h)})
	}
	return out
}

func suggestTitle(t *catalog.Title) suggest.Title {
	st := suggest.Title{ID: t.ID, Kind: t.Kind, Name: t.Title, Year: t.Year, AddedAt: t.AddedAt}
	for _, g := range t.Genres {
		st.Genres = append(st.Genres, suggest.Genre{ID: g.ID, Name: g.Name})
	}
	for _, c := range credits(t, catalog.RoleDirector) {
		st.Directors = append(st.Directors, suggest.Person{ID: c.PersonID, Name: c.Name})
	}
	for _, c := range credits(t, catalog.RoleActor) {
		st.Cast = append(st.Cast, suggest.Person{ID: c.PersonID, Name: c.Name})
	}
	for _, e := range t.Episodes {
		st.Episodes = append(st.Episodes, suggest.Episode{ID: e.ID, Season: e.Season, Number: e.Number})
	}
	return st
}

// genreRows are the genres, biggest first, each with titles drawn from the
// whole genre in an order of the profile's seed: the same until it shuffles,
// and not the same order in every genre.
func genreRows(lib *library, wt *watching, seed uint64) []genreRow {
	genres := slices.Clone(lib.genres)
	slices.SortStableFunc(genres, func(a, b genreCount) int { return b.Count - a.Count })
	out := make([]genreRow, 0, len(genres))
	for _, g := range genres {
		row := genreRow{ID: g.ID, Name: g.Name, Count: g.Count, Items: []titleSummary{}}
		h := fnv.New64a()
		h.Write([]byte(g.ID))
		order := slices.Clone(lib.order)
		rand.New(rand.NewPCG(seed, h.Sum64())).Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, t := range order {
			if len(row.Items) == genreRowSize {
				break
			}
			if slices.ContainsFunc(t.Genres, func(x catalog.Genre) bool { return x.ID == g.ID }) {
				row.Items = append(row.Items, summary(t, wt))
			}
		}
		out = append(out, row)
	}
	return out
}

func genresOf(lib *library) []genreView {
	out := make([]genreView, 0, len(lib.genres))
	for _, g := range lib.genres {
		out = append(out, genreView(g))
	}
	return out
}

// languagesView is the configured subtitle languages, for filters.
type languagesView struct {
	Subtitles       []string `json:"subtitles"`
	Default         string   `json:"default"`
	Metadata        []string `json:"metadata"`
	DefaultMetadata string   `json:"default_metadata"`
	UI              []string `json:"ui"`
	DefaultUI       string   `json:"default_ui"`
}

func (s *Server) getLanguages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, languagesView{Subtitles: s.Cfg.SubtitleLangs, Default: s.Cfg.SubtitleLang,
		Metadata: s.Cfg.MetadataLangs, DefaultMetadata: s.Cfg.MetadataLangs[0], UI: s.Cfg.UILangs, DefaultUI: s.Cfg.UILangs[0]})
}

func (s *Server) getGenres(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, genresOf(lib))
}

type pageView struct {
	Items    []titleSummary `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// getTitles is browse: filters, sort, pages.
func (s *Server) getTitles(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	q := r.URL.Query()
	intParam := func(name string) (int, error) {
		v := q.Get(name)
		if v == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("%s: %q is not a number", name, v)
		}
		return n, nil
	}
	page, err1 := intParam("page")
	size, err2 := intParam("page_size")
	conds, err3 := conditions(q)
	if err := errors.Join(err1, err2, err3); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var anyOf bool
	switch q.Get("match") {
	case "", "all":
	case "any":
		anyOf = true
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("match: %q must be all or any", q.Get("match")))
		return
	}
	kind, status, sublang, sortBy := q.Get("kind"), q.Get("status"), q.Get("sublang"), q.Get("sort")
	switch status {
	case "", "watched", "unwatched", "in-progress":
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("status: %q must be watched, unwatched or in-progress", status))
		return
	}
	// rating: the profile's own, "none" for not rated, a number for that
	// or more.
	rating, atLeast := q.Get("rating"), 0
	if rating != "" && rating != "none" {
		n, err := strconv.Atoi(rating)
		if err != nil || n < 1 || n > 10 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("rating: %q must be none or 1 to 10", rating))
			return
		}
		atLeast = n
	}
	var list []*catalog.Title
	for _, t := range lib.order {
		// Type, subtitles and watched narrow whatever the conditions find.
		if kind != "" && t.Kind != kind || sublang != "" && !hasSubtitles(t, sublang) || !matchAll(conds, anyOf, t) {
			continue
		}
		switch status {
		case "watched":
			if !wt.titleWatched(t) {
				continue
			}
		case "unwatched":
			if wt.titleWatched(t) || wt.inProgress(t) {
				continue
			}
		case "in-progress":
			if !wt.inProgress(t) {
				continue
			}
		}
		if mine := wt.rating(t.ID); rating == "none" && mine > 0 || atLeast > 0 && mine < atLeast {
			continue
		}
		list = append(list, t)
	}
	switch sortBy {
	case "", "title":
	case "year":
		slices.SortStableFunc(list, func(a, b *catalog.Title) int { return cmp.Compare(a.Year, b.Year) })
	case "-year":
		slices.SortStableFunc(list, func(a, b *catalog.Title) int { return cmp.Compare(b.Year, a.Year) })
	case "added", "-added":
		slices.SortStableFunc(list, func(a, b *catalog.Title) int { return b.AddedAt.Compare(a.AddedAt) })
	case "-rating": // the profile's, best first, not rated last
		slices.SortStableFunc(list, func(a, b *catalog.Title) int { return cmp.Compare(wt.rating(b.ID), wt.rating(a.ID)) })
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("sort: %q must be title, year, -year, added or -rating", sortBy))
		return
	}
	if size <= 0 || size > 200 {
		size = 48
	}
	if page < 1 {
		page = 1
	}
	out := pageView{Items: []titleSummary{}, Total: len(list), Page: page, PageSize: size}
	if from := (page - 1) * size; from < len(list) {
		out.Items = summaries(list[from:min(from+size, len(list))], wt)
	}
	writeJSON(w, http.StatusOK, out)
}

// hasSubtitles: every video of the title has a subtitle in language.
func hasSubtitles(t *catalog.Title, language string) bool {
	if len(t.Videos) == 0 {
		return false
	}
	for _, v := range t.Videos {
		if !slices.ContainsFunc(v.Subtitles, func(s catalog.Subtitle) bool { return s.Language == language }) {
			return false
		}
	}
	return true
}

// titleView is a movie's or series' page.
type titleView struct {
	titleSummary
	OriginalTitle string        `json:"original_title,omitempty"`
	Overview      string        `json:"overview,omitempty"`
	Cast          []personView  `json:"cast"`
	Directors     []personView  `json:"directors"`
	Writers       []personView  `json:"writers"`
	Producers     []personView  `json:"producers"`
	Companies     []companyView `json:"companies"`
	Video         *videoView    `json:"video,omitempty"`   // movies
	Seasons       []seasonView  `json:"seasons,omitempty"` // series
	SeriesDefault []choiceView  `json:"series_subtitles,omitempty"`
	UpNext        []upNextView  `json:"up_next"`
	NotForUs      bool          `json:"not_for_us,omitempty"` // kept out of simple mode's programme
}

type seasonView struct {
	Number   int `json:"number"`
	Episodes int `json:"episodes"`
	Watched  int `json:"watched"`
}

type upNextView struct {
	Title   titleSummary `json:"title"`
	VideoID string       `json:"video_id,omitempty"`
	Reason  string       `json:"reason"`
	// ReasonKind and Args word Reason in the interface's language:
	// "next-episode" (season, episode), "director" and "actor" (person),
	// "genre" (genre, an id, and genre_name).
	ReasonKind string            `json:"reason_kind,omitempty"`
	Args       map[string]string `json:"args,omitempty"`
}

func (s *Server) findTitle(w http.ResponseWriter, r *http.Request) (*library, *catalog.Title, bool) {
	lib, ok := s.lib(w, r)
	if !ok {
		return nil, nil, false
	}
	t, found := lib.title(r.Context(), r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no title %q", r.PathValue("id")))
		return nil, nil, false
	}
	return lib, t, true
}

func (s *Server) getTitle(w http.ResponseWriter, r *http.Request) {
	lib, t, ok := s.findTitle(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	wt, _, err := s.watchingOf(ctx, profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v := titleView{titleSummary: summary(t, wt), OriginalTitle: t.OriginalTitle, Overview: t.Overview,
		Cast: []personView{}, Directors: []personView{}, Writers: []personView{}, Producers: []personView{},
		Companies: []companyView{}, UpNext: []upNextView{}}
	out, err := s.State.NotForUs(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v.NotForUs = out[t.ID]
	if v.OriginalTitle == t.Title {
		v.OriginalTitle = ""
	}
	for _, role := range []struct {
		name string
		dst  *[]personView
	}{{catalog.RoleActor, &v.Cast}, {catalog.RoleDirector, &v.Directors}, {catalog.RoleWriter, &v.Writers}, {catalog.RoleProducer, &v.Producers}} {
		for _, c := range credits(t, role.name) {
			*role.dst = append(*role.dst, lib.person(c))
		}
	}
	for _, c := range t.Companies {
		v.Companies = append(v.Companies, companyOf(c))
	}
	if t.Kind == catalog.KindSeries {
		seasons := map[int]*seasonView{}
		for _, e := range t.Episodes {
			if seasons[e.Season] == nil {
				seasons[e.Season] = &seasonView{Number: e.Season}
			}
			seasons[e.Season].Episodes++
			if wt.byVideo[e.ID].Watched {
				seasons[e.Season].Watched++
			}
		}
		for _, sv := range seasons {
			v.Seasons = append(v.Seasons, *sv)
		}
		slices.SortFunc(v.Seasons, func(a, b seasonView) int { return a.Number - b.Number })
		choices, err := s.State.SubtitleChoices(ctx, t.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		for _, c := range choices {
			v.SeriesDefault = append(v.SeriesDefault, choiceOf(c))
		}
		if next, ok := nextEpisode(t, wt); ok {
			v.UpNext = append(v.UpNext, upNextView{Title: summary(t, wt), VideoID: next.ID, Reason: "Next: " + episodeLabel(next),
				ReasonKind: "next-episode", Args: map[string]string{"season": strconv.Itoa(next.Season), "episode": strconv.Itoa(next.Number), "title": next.Title}})
		}
	} else if len(t.Videos) > 0 {
		vv, err := s.videoView(ctx, lib.videos[t.Videos[0].ID], profileOf(r), wt)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		v.Video = &vv
	}
	v.UpNext = append(v.UpNext, upNext(lib, t, wt)...)
	writeJSON(w, http.StatusOK, v)
}

// nextEpisode is the first episode after the last one watched (the first
// episode for a series not started).
func nextEpisode(t *catalog.Title, wt *watching) (*catalog.Episode, bool) {
	eps := make([]*catalog.Episode, 0, len(t.Episodes))
	for i := range t.Episodes {
		eps = append(eps, &t.Episodes[i])
	}
	slices.SortFunc(eps, func(a, b *catalog.Episode) int { return cmp.Or(a.Season-b.Season, a.Number-b.Number) })
	last := -1
	for i, e := range eps {
		if wt.byVideo[e.ID].Watched {
			last = i
		}
	}
	for _, e := range eps[last+1:] {
		if !wt.byVideo[e.ID].Watched {
			return e, true
		}
	}
	return nil, false
}

// upNext suggests other unwatched titles: same director, then a lead
// actor, then a genre; each says why.
func upNext(lib *library, t *catalog.Title, wt *watching) []upNextView {
	var out []upNextView
	seen := map[string]bool{t.ID: true}
	add := func(reason, kind string, args map[string]string, match func(*catalog.Title) bool) {
		for _, o := range lib.order {
			if len(out) == 8 {
				return
			}
			if !seen[o.ID] && !wt.titleWatched(o) && match(o) {
				seen[o.ID] = true
				out = append(out, upNextView{Title: summary(o, wt), Reason: reason, ReasonKind: kind, Args: args})
			}
		}
	}
	for _, d := range credits(t, catalog.RoleDirector) {
		add("Directed by "+d.Name, "director", map[string]string{"person": d.Name}, func(o *catalog.Title) bool {
			return slices.ContainsFunc(credits(o, catalog.RoleDirector), func(c catalog.Credit) bool { return c.PersonID == d.PersonID })
		})
	}
	cast := credits(t, catalog.RoleActor)
	for _, a := range cast[:min(len(cast), 2)] {
		add("With "+a.Name, "actor", map[string]string{"person": a.Name}, func(o *catalog.Title) bool {
			c := credits(o, catalog.RoleActor)
			return slices.ContainsFunc(c[:min(len(c), 3)], func(c catalog.Credit) bool { return c.PersonID == a.PersonID })
		})
	}
	for _, g := range t.Genres {
		add("More "+strings.ToLower(g.Name), "genre", map[string]string{"genre": g.ID, "genre_name": g.Name}, func(o *catalog.Title) bool {
			return slices.ContainsFunc(o.Genres, func(x catalog.Genre) bool { return x.ID == g.ID })
		})
	}
	return out
}

func choiceOf(c state.SubtitleChoice) choiceView {
	return choiceView{Language: c.Language, File: c.File, Scope: c.Scope, Confirmed: c.Confirmed}
}

// videoView is everything the player needs for one video.
type videoView struct {
	ID          string         `json:"id"`
	TitleID     string         `json:"title_id"`
	Episode     string         `json:"episode,omitempty"`
	URL         string         `json:"url"`
	DurationMS  int64          `json:"duration_ms"`
	Width       int            `json:"width"`
	Height      int            `json:"height"`
	HDR         string         `json:"hdr"`
	SizeBytes   int64          `json:"size_bytes"`
	Tech        techView       `json:"tech"`
	Audio       []audioView    `json:"audio"`
	AudioChoice *int           `json:"audio_choice,omitempty"`
	Subtitles   []subtitleView `json:"subtitles"`
	Chosen      []choiceView   `json:"subtitle_choice"` // per language: this video's, else the series default
	DefaultLang string         `json:"default_subtitle_language"`
	Progress    *progressView  `json:"progress,omitempty"`
	// RateID is what rating this video rates: the movie, or the episode.
	RateID   string        `json:"rate_id"`
	MyRating int           `json:"my_rating,omitempty"`
	Style    styleView     `json:"subtitle_style"`
	Requests []requestView `json:"subtitle_requests,omitempty"`
}

// techView is what the technical details show beyond videoView's size and
// resolution.
type techView struct {
	File       string  `json:"file"` // relative to the drive root
	Container  string  `json:"container"`
	Codec      string  `json:"codec"`
	BitDepth   int     `json:"bit_depth,omitempty"`
	FPS        float64 `json:"fps,omitempty"`
	BitrateBPS int64   `json:"bitrate_bps,omitempty"` // the whole file's, on average
	SourceName string  `json:"source_name,omitempty"`
	SourceSize int64   `json:"source_size,omitempty"`
	// Encoded is false while the video waits for its AV1 encode (encode.sh).
	Encoded bool      `json:"encoded"`
	Color   colorView `json:"color"`
}

// colorView is how the video stream encodes colour and brightness, in
// ffprobe's names; the UI explains them.
type colorView struct {
	Profile     string  `json:"profile,omitempty"`
	PixFmt      string  `json:"pix_fmt,omitempty"`
	Chroma      string  `json:"chroma,omitempty"`
	Primaries   string  `json:"primaries,omitempty"`
	Transfer    string  `json:"transfer,omitempty"`
	Matrix      string  `json:"matrix,omitempty"`
	Range       string  `json:"range,omitempty"`
	MasterMax   float64 `json:"mastering_max_nits,omitempty"`
	MasterMin   float64 `json:"mastering_min_nits,omitempty"`
	MaxCLL      int     `json:"max_cll,omitempty"`
	MaxFALL     int     `json:"max_fall,omitempty"`
	DolbyVision int     `json:"dolby_vision,omitempty"`
}

func techOf(v catalog.Video) techView {
	t := techView{File: v.File, Container: v.Container, Codec: v.Codec, BitDepth: v.BitDepth, FPS: v.FPS,
		SourceName: v.SourceName, SourceSize: v.SourceSize, Encoded: v.Codec == "av1" && v.BitDepth == 10}
	c := v.Color
	t.Color = colorView{Profile: c.Profile, PixFmt: c.PixFmt, Chroma: c.Chroma, Primaries: c.Primaries, Transfer: c.Transfer,
		Matrix: c.Matrix, Range: c.Range, MasterMax: c.MasterMax, MasterMin: c.MasterMin,
		MaxCLL: c.MaxCLL, MaxFALL: c.MaxFALL, DolbyVision: c.DolbyVision}
	if ms := v.Duration.Milliseconds(); ms > 0 {
		t.BitrateBPS = v.SizeBytes * 8 * 1000 / ms
	}
	return t
}

type requestView struct {
	ID       int64     `json:"id"`
	Language string    `json:"language"`
	Status   string    `json:"status"`
	Message  string    `json:"message,omitempty"`
	At       time.Time `json:"requested_at"`
}

func (s *Server) videoView(ctx context.Context, ref videoRef, p state.Profile, wt *watching) (videoView, error) {
	v := ref.video
	out := videoView{
		ID: v.ID, TitleID: ref.title.ID, Episode: episodeLabel(ref.episode), URL: mediaURL(v.ID),
		DurationMS: v.Duration.Milliseconds(), Width: v.Width, Height: v.Height, HDR: v.HDR, SizeBytes: v.SizeBytes,
		Tech:  techOf(*v),
		Audio: []audioView{}, Subtitles: []subtitleView{}, Chosen: []choiceView{}, DefaultLang: s.Cfg.SubtitleLang,
		Style: profileOfState(p).Style, RateID: rateID(ref),
	}
	out.MyRating = wt.rating(out.RateID)
	for _, a := range v.AudioTracks {
		out.Audio = append(out.Audio, audioView{Index: a.Index, Language: a.Language, Label: a.Label, Channels: a.Channels, Codec: a.Codec,
			Layout: a.Layout, SampleRate: a.SampleRate, BitRate: a.BitRate})
	}
	for _, sub := range v.Subtitles {
		anchors, err := s.State.SyncMap(ctx, v.ID, sub.File)
		if err != nil {
			return out, err
		}
		sv := subtitleView{File: sub.File, URL: subtitleURL(v.ID, sub.File), Language: sub.Language, Source: sub.Source,
			Score: sub.Score, RTL: rtlLanguages[sub.Language]}
		for _, a := range anchors {
			sv.Sync = append(sv.Sync, anchorView{AtMS: a.At.Milliseconds(), OffsetMS: a.Offset.Milliseconds(), Mode: a.Mode})
		}
		out.Subtitles = append(out.Subtitles, sv)
	}
	// The video's own choice wins over the series default, per language.
	own, err := s.State.SubtitleChoices(ctx, v.ID)
	if err != nil {
		return out, err
	}
	for _, c := range own {
		out.Chosen = append(out.Chosen, choiceOf(c))
	}
	if ref.episode != nil {
		series, err := s.State.SubtitleChoices(ctx, ref.title.ID)
		if err != nil {
			return out, err
		}
		for _, c := range series {
			if !slices.ContainsFunc(own, func(o state.SubtitleChoice) bool { return o.Language == c.Language && o.Confirmed }) {
				out.Chosen = slices.DeleteFunc(out.Chosen, func(x choiceView) bool { return x.Language == c.Language })
				out.Chosen = append(out.Chosen, choiceOf(c))
			}
		}
	}
	if p, ok := wt.byVideo[v.ID]; ok {
		out.Progress = progressOf(p)
	}
	if track, err := s.State.AudioChoice(ctx, p.ID, v.ID); err == nil {
		out.AudioChoice = &track
	} else if !errors.Is(err, state.ErrNotFound) {
		return out, err
	}
	for _, status := range []string{state.RequestQueued, state.RequestRunning, state.RequestFailed} {
		reqs, err := s.State.SubtitleRequests(ctx, status)
		if err != nil {
			return out, err
		}
		for _, rq := range reqs {
			if rq.VideoID == v.ID {
				out.Requests = append(out.Requests, requestView{ID: rq.ID, Language: rq.Language, Status: rq.Status, Message: rq.Message, At: rq.RequestedAt})
			}
		}
	}
	return out, nil
}

func (s *Server) findVideo(w http.ResponseWriter, r *http.Request) (*library, videoRef, bool) {
	lib, ok := s.lib(w, r)
	if !ok {
		return nil, videoRef{}, false
	}
	ref, found := lib.videos[r.PathValue("videoId")]
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no video %q", r.PathValue("videoId")))
		return nil, videoRef{}, false
	}
	return lib, ref, true
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v, err := s.videoView(r.Context(), ref, profileOf(r), wt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type episodeView struct {
	ID         string        `json:"id"`
	VideoID    string        `json:"video_id"`
	Season     int           `json:"season"`
	Number     int           `json:"number"`
	Title      string        `json:"title,omitempty"`
	Overview   string        `json:"overview,omitempty"`
	RuntimeMin int           `json:"runtime_min,omitempty"`
	Still      imageView     `json:"still,omitempty"`
	DurationMS int64         `json:"duration_ms"`
	Subtitles  []string      `json:"subtitle_languages"`
	Progress   *progressView `json:"progress,omitempty"`
	MyRating   int           `json:"my_rating,omitempty"`
}

func (s *Server) getSeason(w http.ResponseWriter, r *http.Request) {
	lib, t, ok := s.findTitle(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || t.Kind != catalog.KindSeries {
		writeError(w, http.StatusNotFound, fmt.Errorf("no season %q of %s", r.PathValue("n"), t.ID))
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := []episodeView{}
	for _, e := range t.Episodes {
		if e.Season != n {
			continue
		}
		ev := episodeView{ID: e.ID, VideoID: e.ID, Season: e.Season, Number: e.Number, Title: e.Title, Overview: e.Overview,
			RuntimeMin: e.RuntimeMin, Still: picture(imgEpisode, e.ID, e.Still, "still"), Subtitles: []string{}}
		if ref, ok := lib.videos[e.ID]; ok {
			ev.DurationMS = ref.video.Duration.Milliseconds()
			for _, sub := range ref.video.Subtitles {
				if !slices.Contains(ev.Subtitles, sub.Language) {
					ev.Subtitles = append(ev.Subtitles, sub.Language)
				}
			}
		}
		if p, ok := wt.byVideo[e.ID]; ok {
			ev.Progress = progressOf(p)
		}
		ev.MyRating = wt.rating(e.ID)
		out = append(out, ev)
	}
	if len(out) == 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("no season %d of %s", n, t.ID))
		return
	}
	slices.SortFunc(out, func(a, b episodeView) int { return a.Number - b.Number })
	writeJSON(w, http.StatusOK, out)
}

type creditedTitle struct {
	titleSummary
	Character string `json:"character,omitempty"`
}

type personPage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bio  string `json:"bio,omitempty"`
	// BioSource is the article the bio is the lead of; none for the
	// people provider's own.
	BioSource string                     `json:"bio_source,omitempty"`
	Photo     imageView                  `json:"photo,omitempty"`
	Titles    map[string][]creditedTitle `json:"titles"` // by role
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	p, found := lib.people[id]
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no person %q", id))
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	role := r.URL.Query().Get("role")
	out := personPage{ID: p.ID, Name: p.Name, Bio: p.Bio, BioSource: bioSource(p), Photo: picture(imgPerson, p.ID, p.Photo, "photo"), Titles: map[string][]creditedTitle{}}
	for _, c := range lib.byPerson[id] {
		if role != "" && c.credit.Role != role {
			continue
		}
		list := out.Titles[c.credit.Role]
		if slices.ContainsFunc(list, func(x creditedTitle) bool { return x.ID == c.title.ID }) {
			continue
		}
		out.Titles[c.credit.Role] = append(list, creditedTitle{titleSummary: summary(c.title, wt), Character: c.credit.Character})
	}
	for _, list := range out.Titles {
		slices.SortStableFunc(list, func(a, b creditedTitle) int { return cmp.Compare(b.Year, a.Year) })
	}
	writeJSON(w, http.StatusOK, out)
}

type companyPage struct {
	companyView
	Titles []titleSummary `json:"titles"`
}

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	c, found := lib.companies[id]
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no company %q", id))
		return
	}
	wt, _, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	titles := slices.Clone(lib.byCompany[id])
	slices.SortStableFunc(titles, func(a, b *catalog.Title) int { return cmp.Compare(b.Year, a.Year) })
	writeJSON(w, http.StatusOK, companyPage{companyView: companyOf(*c), Titles: summaries(titles, wt)})
}

type searchView struct {
	Titles    []titleSummary `json:"titles"`
	People    []personView   `json:"people"`
	Companies []companyView  `json:"companies"`
}

func (s *Server) getSearch(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	out := searchView{Titles: []titleSummary{}, People: []personView{}, Companies: []companyView{}}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || lib.store == nil {
		writeJSON(w, http.StatusOK, out)
		return
	}
	// An IMDb id finds its title directly.
	if ids.IsIMDbTitle(q) || ids.IsOK(q) {
		if t, ok := lib.title(r.Context(), q); ok {
			out.Titles = append(out.Titles, summary(t, nil))
		}
	}
	hits, err := lib.store.Search(r.Context(), q, 40)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, h := range hits {
		switch h.Kind {
		case catalog.HitTitle:
			if t, ok := lib.titles[h.ID]; ok && !lib.hidden[t.ID] && !slices.ContainsFunc(out.Titles, func(x titleSummary) bool { return x.ID == t.ID }) {
				out.Titles = append(out.Titles, summary(t, nil))
			}
		case catalog.HitPerson:
			if p, ok := lib.people[h.ID]; ok {
				out.People = append(out.People, personView{ID: p.ID, Name: p.Name, Photo: picture(imgPerson, p.ID, p.Photo, "photo")})
			}
		case catalog.HitCompany:
			if c, ok := lib.companies[h.ID]; ok {
				out.Companies = append(out.Companies, companyOf(*c))
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type historyView struct {
	Title    titleSummary `json:"title"`
	VideoID  string       `json:"video_id"`
	Episode  string       `json:"episode,omitempty"`
	Progress progressView `json:"progress"`
	RateID   string       `json:"rate_id"` // the movie, or the episode
	MyRating int          `json:"my_rating,omitempty"`
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	wt, hist, err := s.watchingOf(r.Context(), profileOf(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := []historyView{}
	for _, h := range hist {
		ref, ok := lib.videos[h.VideoID]
		if !ok {
			continue
		}
		rid := rateID(ref)
		out = append(out, historyView{Title: summary(ref.title, wt), VideoID: h.VideoID, Episode: episodeLabel(ref.episode),
			Progress: *progressOf(h), RateID: rid, MyRating: wt.rating(rid)})
	}
	writeJSON(w, http.StatusOK, out)
}
