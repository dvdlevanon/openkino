package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

type profileJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Icon        string `json:"icon"`
	KeepHistory bool   `json:"keep_history"`
	Style       struct {
		SizePercent int    `json:"size_percent"`
		Color       string `json:"color"`
		Outline     int    `json:"outline"`
		Font        string `json:"font"`
	} `json:"subtitle_style"`
}

type summaryJSON struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Title    string            `json:"title"`
	Year     int               `json:"year"`
	Genres   []string          `json:"genres"`
	Poster   map[string]string `json:"poster"`
	Watched  bool              `json:"watched"`
	MyRating int               `json:"my_rating"`
	Later    bool              `json:"later"`
	Progress *struct {
		PositionMS int64 `json:"position_ms"`
		Watched    bool  `json:"watched"`
	} `json:"progress"`
}

type pageJSON struct {
	Items []summaryJSON `json:"items"`
	Total int           `json:"total"`
	Page  int           `json:"page"`
}

func ids(items []summaryJSON) []string {
	var out []string
	for _, s := range items {
		out = append(out, s.ID)
	}
	return out
}

// newProfile creates a profile that keeps its history and returns its id.
func (s *server) newProfile(name string) int64 {
	s.t.Helper()
	var p profileJSON
	if code := s.do(http.MethodPost, "/api/profiles", 0, map[string]string{"name": name, "color": "#3366ff"}, &p); code != http.StatusCreated {
		s.t.Fatalf("create profile: %d", code)
	}
	return p.ID
}

func TestAPIProfiles(t *testing.T) {
	e := newEnv(t) // no library yet: the server still serves profiles
	s := e.serve()
	var ps []profileJSON
	s.get("/api/profiles", 0, 200, &ps)
	if len(ps) != 1 || ps[0].Name != "Guest" || ps[0].KeepHistory || ps[0].Style.SizePercent != 100 {
		t.Fatalf("profiles %+v", ps)
	}
	dana := s.newProfile("Dana")
	ps = nil
	s.get("/api/profiles", 0, 200, &ps)
	i := slices.IndexFunc(ps, func(p profileJSON) bool { return p.Name == "Dana" })
	if len(ps) != 2 || i < 0 || ps[i].ID != dana || !ps[i].KeepHistory {
		t.Errorf("profiles %+v", ps)
	}
	var bad apiError
	if code := s.do(http.MethodPost, "/api/profiles", 0, map[string]string{"name": "", "color": "blue"}, &bad); code != 400 || !strings.Contains(bad.Error, "name") {
		t.Errorf("bad profile: %d %s", code, bad.Error)
	}
	// Name, colour and icon can change; checked like a new one.
	var changed profileJSON
	if code := s.do(http.MethodPut, fmt.Sprintf("/api/profiles/%d", dana), 0, map[string]string{"name": "Dana B", "color": "#112233", "icon": "🦊"}, &changed); code != 200 ||
		changed.Name != "Dana B" || changed.Icon != "🦊" || !changed.KeepHistory {
		t.Errorf("update: %d %+v", code, changed)
	}
	for _, c := range []struct {
		id   int64
		body map[string]string
		want int
	}{
		{dana, map[string]string{"name": "Dana", "color": "#112233", "icon": "<b>"}, 400},
		{dana, map[string]string{"name": "Guest", "color": "#112233"}, 409},
		{999, map[string]string{"name": "X", "color": "#112233"}, 404},
	} {
		if code := s.do(http.MethodPut, fmt.Sprintf("/api/profiles/%d", c.id), 0, c.body, nil); code != c.want {
			t.Errorf("PUT %d %v: %d, want %d", c.id, c.body, code, c.want)
		}
	}
	var langs struct {
		Subtitles []string `json:"subtitles"`
		Default   string   `json:"default"`
	}
	s.get("/api/languages", 0, 200, &langs)
	if !slices.Equal(langs.Subtitles, []string{"he", "en"}) || langs.Default != "he" {
		t.Errorf("languages %+v", langs)
	}
	// An empty library browses as empty.
	var page pageJSON
	s.get("/api/titles", guest, 200, &page)
	if page.Total != 0 || page.Items == nil {
		t.Errorf("empty library: %+v", page)
	}
}

func TestAPIBrowse(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"tt0903747", "tt0113277"}}, // by title: Breaking Bad, Heat
		{"kind=movie", []string{"tt0113277"}},
		{"kind=series", []string{"tt0903747"}},
		{"genre=crime", []string{"tt0903747", "tt0113277"}},
		{"genre=action", []string{"tt0113277"}},
		{"year=1995", []string{"tt0113277"}},
		{"decade=2000", []string{"tt0903747"}},
		{"person=nm0000134", []string{"tt0113277"}},
		{"person=nm0186505", []string{"tt0903747"}},
		{"company=tmdb-508", []string{"tt0113277"}},
		{"sublang=he", []string{"tt0903747", "tt0113277"}},
		{"sublang=fr", nil},
		{"sort=-year", []string{"tt0903747", "tt0113277"}},
		{"sort=year", []string{"tt0113277", "tt0903747"}},
		{"status=unwatched", []string{"tt0903747", "tt0113277"}},
		{"status=watched", nil},
		{"page_size=1&page=2", []string{"tt0113277"}},
		// Conditions, all of them (AND) or any (OR); type, subtitles and
		// watched narrow either.
		{"f=genre:crime&f=decade:1990", []string{"tt0113277"}},
		{"f=genre:crime&f=decade:1990&match=all", []string{"tt0113277"}},
		{"f=genre:action&f=person:nm0186505", nil},
		{"f=genre:action&f=person:nm0186505&match=any", []string{"tt0903747", "tt0113277"}},
		{"f=company:tmdb-508&f=decade:2000&match=any", []string{"tt0903747", "tt0113277"}},
		{"f=company:tmdb-508&f=decade:2000&match=any&kind=series", []string{"tt0903747"}},
		{"f=year:1995&f=year:2008&match=any&sort=-year", []string{"tt0903747", "tt0113277"}},
	}
	for _, tt := range tests {
		var page pageJSON
		s.get("/api/titles?"+tt.query, guest, 200, &page)
		if !slices.Equal(ids(page.Items), tt.want) {
			t.Errorf("?%s: %v, want %v", tt.query, ids(page.Items), tt.want)
		}
	}
	var page pageJSON
	s.get("/api/titles?page_size=1", guest, 200, &page)
	if page.Total != 2 || len(page.Items) != 1 {
		t.Errorf("paging: %+v", page)
	}
	if p := page.Items[0].Poster; p["original"] != "/img/title/tt0903747/poster.jpg" || p["400"] != "/img/title/tt0903747/poster-400.jpg" {
		t.Errorf("poster %v", p)
	}
	for _, q := range []string{"sort=rating", "year=last", "status=maybe", "f=rating:9", "f=genre", "match=some"} {
		var err apiError
		if code := s.do(http.MethodGet, "/api/titles?"+q, guest, nil, &err); code != 400 || err.Error == "" {
			t.Errorf("?%s: %d %q", q, code, err.Error)
		}
	}
	// Browse's company picker: every company of the library, by name,
	// with how many titles.
	type company struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Titles int    `json:"titles"`
	}
	var cs struct {
		Companies []company `json:"companies"`
	}
	s.get("/api/companies", guest, 200, &cs)
	if len(cs.Companies) == 0 || !slices.IsSortedFunc(cs.Companies, func(a, b company) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}) {
		t.Errorf("companies: %+v", cs.Companies)
	}
	if i := slices.IndexFunc(cs.Companies, func(c company) bool {
		return c.ID == "tmdb-508"
	}); i < 0 || cs.Companies[i].Titles != 1 || cs.Companies[i].Name != "Regency Enterprises" {
		t.Errorf("Regency: %+v", cs.Companies)
	}
	// The profile is required, and must exist.
	var err apiError
	if code := s.do(http.MethodGet, "/api/titles", 0, nil, &err); code != 400 || !strings.Contains(err.Error, "X-Profile") {
		t.Errorf("no profile: %d %s", code, err.Error)
	}
	if code := s.do(http.MethodGet, "/api/titles", 99, nil, &err); code != 400 || !strings.Contains(err.Error, "no profile 99") {
		t.Errorf("unknown profile: %d %s", code, err.Error)
	}
}

type personJSON struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Character string            `json:"character"`
	Photo     map[string]string `json:"photo"`
}

type subtitleJSON struct {
	File     string `json:"file"`
	URL      string `json:"url"`
	Language string `json:"language"`
	Source   string `json:"source"`
	RTL      bool   `json:"rtl"`
	Sync     []struct {
		AtMS     int64  `json:"at_ms"`
		OffsetMS int64  `json:"offset_ms"`
		Mode     string `json:"mode"`
	} `json:"sync"`
}

type choiceJSON struct {
	Language  string `json:"language"`
	File      string `json:"file"`
	Scope     string `json:"scope"`
	Confirmed bool   `json:"confirmed"`
}

type videoJSON struct {
	ID         string `json:"id"`
	TitleID    string `json:"title_id"`
	Episode    string `json:"episode"`
	URL        string `json:"url"`
	DurationMS int64  `json:"duration_ms"`
	Width      int    `json:"width"`
	HDR        string `json:"hdr"`
	Audio      []struct {
		Index    int    `json:"index"`
		Language string `json:"language"`
		Channels int    `json:"channels"`
	} `json:"audio"`
	AudioChoice *int           `json:"audio_choice"`
	Subtitles   []subtitleJSON `json:"subtitles"`
	Chosen      []choiceJSON   `json:"subtitle_choice"`
	DefaultLang string         `json:"default_subtitle_language"`
	Progress    *struct {
		PositionMS int64 `json:"position_ms"`
		Watched    bool  `json:"watched"`
	} `json:"progress"`
	Style struct {
		SizePercent int `json:"size_percent"`
	} `json:"subtitle_style"`
	Requests []struct {
		Language string `json:"language"`
		Status   string `json:"status"`
	} `json:"subtitle_requests"`
}

type titleJSON struct {
	summaryJSON
	Overview  string       `json:"overview"`
	Cast      []personJSON `json:"cast"`
	Directors []personJSON `json:"directors"`
	Writers   []personJSON `json:"writers"`
	Producers []personJSON `json:"producers"`
	Companies []struct {
		ID   string            `json:"id"`
		Name string            `json:"name"`
		Logo map[string]string `json:"logo"`
	} `json:"companies"`
	Video   *videoJSON `json:"video"`
	Seasons []struct {
		Number   int `json:"number"`
		Episodes int `json:"episodes"`
		Watched  int `json:"watched"`
	} `json:"seasons"`
	SeriesDefault []choiceJSON `json:"series_subtitles"`
	UpNext        []struct {
		Title   summaryJSON `json:"title"`
		VideoID string      `json:"video_id"`
		Reason  string      `json:"reason"`
	} `json:"up_next"`
}

func TestAPITitle(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()

	var heat titleJSON
	s.get("/api/titles/tt0113277", guest, 200, &heat)
	if heat.Title != "Heat" || heat.Year != 1995 || !strings.Contains(heat.Overview, "Neil McCauley") ||
		len(heat.Cast) != 2 || heat.Cast[0].Name != "Al Pacino" || heat.Cast[1].Character != "Neil McCauley" ||
		heat.Cast[1].Photo["200"] != "/img/person/nm0000134/photo-200.jpg" || len(heat.Directors) != 1 ||
		heat.Directors[0].ID != "nm0000520" || len(heat.Companies) != 2 {
		t.Errorf("heat: %+v", heat)
	}
	logo := ""
	for _, c := range heat.Companies {
		if c.ID == "tmdb-508" {
			logo = c.Logo["200"]
		}
	}
	if logo != "/img/company/tmdb-508/logo-200.png" {
		t.Errorf("logo %q", logo)
	}
	v := heat.Video
	if v == nil || v.ID != "tt0113277" || v.URL != "/media/tt0113277/video" || v.Width != 320 || v.HDR != "sdr" ||
		len(v.Audio) != 1 || v.Audio[0].Language != "en" || v.DefaultLang != "he" {
		t.Fatalf("video %+v", v)
	}
	var langs []string
	for _, sub := range v.Subtitles {
		langs = append(langs, sub.Language)
		if sub.Language == "he" && (!sub.RTL || sub.URL != "/media/tt0113277/subs/he.opensubtitles-102.vtt") {
			t.Errorf("hebrew subtitle %+v", sub)
		}
	}
	slices.Sort(langs)
	if !slices.Equal(langs, []string{"en", "he"}) || len(v.Chosen) != 2 || v.Chosen[0].Confirmed {
		t.Errorf("subtitles %v, chosen %+v", langs, v.Chosen)
	}

	var bb titleJSON
	s.get("/api/titles/tt0903747", guest, 200, &bb)
	if bb.Kind != "series" || bb.Video != nil || len(bb.Seasons) != 1 || bb.Seasons[0].Episodes != 1 ||
		len(bb.UpNext) == 0 || bb.UpNext[0].VideoID != "tt0903747-s01e04" || bb.UpNext[0].Reason != "Next: S1 E4: Cancer Man" {
		t.Errorf("breaking bad: %+v", bb)
	}
	// Heat's up next: Breaking Bad shares crime and drama.
	if len(heat.UpNext) != 1 || heat.UpNext[0].Title.ID != "tt0903747" || !strings.HasPrefix(heat.UpNext[0].Reason, "More ") {
		t.Errorf("heat up next: %+v", heat.UpNext)
	}

	var eps []struct {
		ID        string            `json:"id"`
		Number    int               `json:"number"`
		Title     string            `json:"title"`
		Still     map[string]string `json:"still"`
		Subtitles []string          `json:"subtitle_languages"`
	}
	s.get("/api/titles/tt0903747/seasons/1", guest, 200, &eps)
	if len(eps) != 1 || eps[0].Title != "Cancer Man" || eps[0].Still["original"] != "/img/episode/tt0903747-s01e04/still.jpg" || len(eps[0].Subtitles) != 2 {
		t.Errorf("season 1: %+v", eps)
	}
	var ev videoJSON
	s.get("/api/videos/tt0903747-s01e04", guest, 200, &ev)
	if ev.TitleID != "tt0903747" || ev.Episode != "S1 E4: Cancer Man" || len(ev.Subtitles) != 2 {
		t.Errorf("episode video %+v", ev)
	}

	var e404 apiError
	for _, p := range []string{"/api/titles/tt9999999", "/api/titles/tt0903747/seasons/7", "/api/titles/tt0113277/seasons/1", "/api/videos/tt9999999", "/api/people/nm9", "/api/companies/tmdb-1", "/api/nope"} {
		if code := s.do(http.MethodGet, p, guest, nil, &e404); code != 404 || e404.Error == "" {
			t.Errorf("GET %s: %d %q", p, code, e404.Error)
		}
	}
}

func TestAPIPeopleCompaniesSearch(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	var p struct {
		Name   string `json:"name"`
		Bio    string `json:"bio"`
		Titles map[string][]struct {
			ID        string `json:"id"`
			Character string `json:"character"`
		} `json:"titles"`
	}
	s.get("/api/people/nm0000134", guest, 200, &p)
	if p.Name != "Robert De Niro" || !strings.Contains(p.Bio, "American actor") || len(p.Titles["actor"]) != 1 || p.Titles["actor"][0].Character != "Neil McCauley" {
		t.Errorf("de niro %+v", p)
	}
	p.Titles = nil
	s.get("/api/people/nm0000520?role=director", guest, 200, &p)
	if len(p.Titles) != 1 || len(p.Titles["director"]) != 1 {
		t.Errorf("mann as director: %+v", p.Titles)
	}
	var c struct {
		Name   string        `json:"name"`
		Titles []summaryJSON `json:"titles"`
	}
	s.get("/api/companies/tmdb-508", guest, 200, &c)
	if c.Name != "Regency Enterprises" || len(c.Titles) != 1 || c.Titles[0].ID != "tt0113277" {
		t.Errorf("regency %+v", c)
	}
	var sr struct {
		Titles    []summaryJSON `json:"titles"`
		People    []personJSON  `json:"people"`
		Companies []struct {
			ID string `json:"id"`
		} `json:"companies"`
	}
	for q, want := range map[string]string{"hea": "title tt0113277", "breaking": "title tt0903747", "de nir": "person nm0000134",
		"regency": "company tmdb-508", "tt0113277": "title tt0113277"} {
		sr.Titles, sr.People, sr.Companies = nil, nil, nil
		s.get("/api/search?q="+url.QueryEscape(q), 0, 200, &sr)
		var got []string
		for _, x := range sr.Titles {
			got = append(got, "title "+x.ID)
		}
		for _, x := range sr.People {
			got = append(got, "person "+x.ID)
		}
		for _, x := range sr.Companies {
			got = append(got, "company "+x.ID)
		}
		if !slices.Contains(got, want) {
			t.Errorf("search %q: %v, want %s", q, got, want)
		}
	}
	s.get("/api/search?q=", 0, 200, &sr)
	if len(sr.Titles)+len(sr.People)+len(sr.Companies) != 0 {
		t.Errorf("empty search: %+v", sr)
	}
}

type homeJSON struct {
	Continue []struct {
		VideoID string      `json:"video_id"`
		Episode string      `json:"episode"`
		Title   summaryJSON `json:"title"`
	} `json:"continue"`
	Rows []struct {
		Kind   string `json:"kind"`
		Label  string `json:"label"`
		Reason string `json:"reason"`
		Items  []struct {
			Title   summaryJSON `json:"title"`
			VideoID string      `json:"video_id"`
			Reason  string      `json:"reason"`
		} `json:"items"`
	} `json:"rows"`
	Genres []struct {
		ID    string `json:"id"`
		Count int    `json:"count"`
	} `json:"genres"`
	GenreRows []struct {
		ID    string        `json:"id"`
		Items []summaryJSON `json:"items"`
	} `json:"genre_rows"`
}

// genreRow is the ids in a home genre row.
func (h homeJSON) genreRow(id string) []string {
	for _, g := range h.GenreRows {
		if g.ID == id {
			return ids(g.Items)
		}
	}
	return nil
}

func TestAPIHome(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	var h homeJSON
	s.get("/api/home?seed=1", guest, 200, &h)
	var kinds []string
	for _, r := range h.Rows {
		kinds = append(kinds, r.Kind)
		if r.Label == "" || r.Reason == "" || len(r.Items) == 0 || r.Items[0].Reason == "" {
			t.Errorf("row %+v", r)
		}
	}
	if !slices.Equal(kinds, []string{"recently-added", "surprise"}) || len(h.Continue) != 0 {
		t.Errorf("guest home: rows %v, continue %+v", kinds, h.Continue)
	}
	crime := 0
	for _, g := range h.Genres {
		if g.ID == "crime" {
			crime = g.Count
		}
	}
	if crime != 2 {
		t.Errorf("genres %+v", h.Genres)
	}
}

// TestAPIHomeSeed: the profile's seed orders the home rows, the same on
// every visit, until a shuffle picks a new seed (kept in state.db).
func TestAPIHomeSeed(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	shuffle := "/api/profiles/" + strconv.FormatInt(dana, 10) + "/shuffle"
	var h homeJSON
	s.get("/api/home", dana, 200, &h)
	first := h.genreRow("crime")
	if len(first) != 2 {
		t.Fatalf("crime row: %v", first)
	}
	for range 5 {
		s.get("/api/home", dana, 200, &h)
		if got := h.genreRow("crime"); !slices.Equal(got, first) {
			t.Fatalf("the same seed, another order: %v then %v", first, got)
		}
	}
	// Shuffles give new seeds; one of them the other order (two titles).
	var p struct {
		HomeSeed int64 `json:"home_seed"`
	}
	seeds := map[int64]bool{0: true}
	changed := false
	for range 30 {
		if code := s.do(http.MethodPost, shuffle, dana, nil, &p); code != http.StatusOK {
			t.Fatalf("shuffle: %d", code)
		}
		if seeds[p.HomeSeed] {
			t.Fatalf("seed %d again", p.HomeSeed)
		}
		seeds[p.HomeSeed] = true
		s.get("/api/home", dana, 200, &h)
		if !slices.Equal(h.genreRow("crime"), first) {
			changed = true
			break
		}
	}
	if !changed {
		t.Error("30 shuffles, the crime row always in the same order")
	}
	// The seed is the profile's.
	var ps []struct {
		ID       int64 `json:"id"`
		HomeSeed int64 `json:"home_seed"`
	}
	s.get("/api/profiles", dana, 200, &ps)
	for _, x := range ps {
		if x.ID == dana && x.HomeSeed != p.HomeSeed {
			t.Errorf("profiles: seed %d, want %d", x.HomeSeed, p.HomeSeed)
		}
	}
	if code := s.do(http.MethodPost, "/api/profiles/999/shuffle", dana, nil, nil); code != http.StatusNotFound {
		t.Errorf("unknown profile: %d", code)
	}
}

// TestAPICatalogSwap: build swaps catalog.db while the server runs; the
// server serves the new catalog without a restart.
func TestAPICatalogSwap(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	e.Run("build")
	s := e.serve()
	var page pageJSON
	s.get("/api/titles", guest, 200, &page)
	if page.Total != 1 {
		t.Fatalf("before: %+v", page)
	}
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatal(r.Stderr)
	}
	s.get("/api/titles", guest, 200, &page)
	if page.Total != 2 {
		t.Errorf("after the swap: %+v\n%s", page, s.log())
	}
}
