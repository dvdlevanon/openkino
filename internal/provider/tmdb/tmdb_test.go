package tmdb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/testkit"
	"github.com/dvdlevanon/openkino/internal/testkit/fakes"
)

var ctx = context.Background()

// settings parses a tmdb block the way openkino.yaml is parsed.
func settings(t *testing.T, block string) provider.Settings {
	t.Helper()
	cfg, err := config.Parse(config.FileName, []byte("languages: {subtitles: [he]}\nprovider_settings:\n  tmdb: "+block+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.ProviderSettingsFor(Name)
}

type sleeps []time.Duration

func newClient(t *testing.T) (*Client, *fakes.Server, *sleeps) {
	t.Helper()
	srv := fakes.TMDB(t)
	c, err := New(provider.Deps{Settings: settings(t, fmt.Sprintf("{api_key: %s, base_url: %s}", fakes.TMDBAPIKey, srv.URL()))})
	if err != nil {
		t.Fatal(err)
	}
	var s sleeps
	c.sleep = func(_ context.Context, d time.Duration) error {
		s = append(s, d)
		return nil
	}
	return c, srv, &s
}

func TestNew(t *testing.T) {
	tests := []struct {
		block, want string
	}{
		{"{}", "provider_settings.tmdb.api_key: missing"},
		{"{api_key: k, base_url: 'ftp://x'}", `provider_settings.tmdb.base_url: "ftp://x" is not an http(s) URL`},
		{"{api_key: k, base_url: '/relative'}", `is not an http(s) URL`},
		{"{api_key: k, apikey: k}", `unknown key "apikey"`},
	}
	for _, tt := range tests {
		_, err := New(provider.Deps{Settings: settings(t, tt.block)})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("New(%s) = %v, want %q", tt.block, err, tt.want)
		}
	}
	c, err := New(provider.Deps{Settings: settings(t, "{api_key: k}")})
	if err != nil || c.base != DefaultBaseURL || c.Name() != "tmdb" {
		t.Errorf("New = %+v, %v", c, err)
	}
}

func TestRegistered(t *testing.T) {
	srv := fakes.TMDB(t)
	reg, err := provider.NewRegistry(Factory)
	if err != nil {
		t.Fatal(err)
	}
	s := settings(t, fmt.Sprintf("{api_key: %s, base_url: %s}", fakes.TMDBAPIKey, srv.URL()))
	set, err := reg.Build(map[string][]string{
		provider.CapMetadata: {"tmdb"}, provider.CapArtwork: {"tmdb"}, provider.CapPeople: {"tmdb"},
	}, func(string) provider.Deps { return provider.Deps{Settings: s} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := set.Metadata.Search(ctx, provider.Query{Title: "Heat", Year: 1995, Kind: meta.KindMovie})
	if err != nil || len(got) != 1 || got[0].IDs.TMDB != 949 || got[0].Provider != "tmdb" {
		t.Errorf("Search = %+v, %v", got, err)
	}
	if p := reg.Check(map[string][]string{provider.CapSubtitles: {"tmdb"}}); len(p) != 1 {
		t.Errorf("tmdb offers subtitles? %v", p)
	}
}

func TestLookup(t *testing.T) {
	c, _, _ := newClient(t)
	tests := []struct {
		name string
		ids  meta.IDs
		kind string
		want provider.Candidate
	}{
		{"imdb movie", meta.IDs{IMDb: "tt0113277"}, "", provider.Candidate{
			Provider: "tmdb", IDs: meta.IDs{IMDb: "tt0113277", TMDB: 949}, Kind: meta.KindMovie,
			Title: "Heat", OriginalTitle: "Heat", Year: 1995, Popularity: 45.1,
			Overview: "Obsessive master thief Neil McCauley leads a top-notch crew on various daring heists throughout Los Angeles while determined detective Vincent Hanna pursues him without rest.",
		}},
		{"imdb series", meta.IDs{IMDb: "tt0903747"}, meta.KindSeries, provider.Candidate{
			Provider: "tmdb", IDs: meta.IDs{IMDb: "tt0903747", TMDB: 1396}, Kind: meta.KindSeries,
			Title: "Breaking Bad", OriginalTitle: "Breaking Bad", Year: 2008, Popularity: 250.3,
			Overview: "A chemistry teacher diagnosed with terminal lung cancer turns to cooking meth.",
		}},
		// Both ids (an .nfo's), no kind: the IMDb id says it is a movie.
		{"both ids", meta.IDs{IMDb: "tt0113277", TMDB: 949}, "", provider.Candidate{
			Provider: "tmdb", IDs: meta.IDs{IMDb: "tt0113277", TMDB: 949}, Kind: meta.KindMovie,
			Title: "Heat", OriginalTitle: "Heat", Year: 1995, Popularity: 45.1,
			Overview: "Obsessive master thief Neil McCauley leads a top-notch crew on various daring heists throughout Los Angeles while determined detective Vincent Hanna pursues him without rest.",
		}},
		{"tmdb id", meta.IDs{TMDB: 949}, meta.KindMovie, provider.Candidate{
			Provider: "tmdb", IDs: meta.IDs{IMDb: "tt0113277", TMDB: 949}, Kind: meta.KindMovie,
			Title: "Heat", OriginalTitle: "Heat", Year: 1995,
			Overview: "Obsessive master thief Neil McCauley leads a top-notch crew on various daring heists throughout Los Angeles while determined detective Vincent Hanna pursues him without rest.",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.Lookup(ctx, tt.ids, tt.kind)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}

	for _, tt := range []struct {
		ids  meta.IDs
		kind string
	}{
		{meta.IDs{IMDb: "tt0113277"}, meta.KindSeries}, // it is a movie
		{meta.IDs{IMDb: "tt9999999"}, ""},
	} {
		if _, err := c.Lookup(ctx, tt.ids, tt.kind); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("Lookup(%v, %q) = %v, want not found", tt.ids, tt.kind, err)
		}
	}
	if _, err := c.Lookup(ctx, meta.IDs{TMDB: 949}, ""); err == nil || !strings.Contains(err.Error(), "needs a kind") {
		t.Errorf("Lookup(tmdb id, no kind) = %v", err)
	}
	if _, err := c.Lookup(ctx, meta.IDs{}, ""); err == nil {
		t.Error("Lookup(no ids) succeeded")
	}
}

func TestSearch(t *testing.T) {
	c, srv, _ := newClient(t)

	got, err := c.Search(ctx, provider.Query{Title: "Heat", Kind: meta.KindMovie})
	if err != nil || len(got) != 2 || got[0].Year != 1995 || got[1].Year != 1986 || got[1].IDs.TMDB != 9399 {
		t.Errorf("Search(Heat) = %+v, %v", got, err)
	}
	req := srv.Requests()[0]
	if req.Query.Get("include_adult") != "false" || req.Query.Get("year") != "" {
		t.Errorf("query %v", req.Query)
	}

	// No kind: movies and series together, most popular first.
	got, err = c.Search(ctx, provider.Query{Title: "Breaking Bad"})
	if err != nil || len(got) != 2 {
		t.Fatalf("Search(Breaking Bad) = %+v, %v", got, err)
	}
	if got[0].Kind != meta.KindSeries || got[0].Title != "Breaking Bad" || got[0].Year != 2008 ||
		got[1].Kind != meta.KindMovie || got[1].Year != 2019 {
		t.Errorf("Search(Breaking Bad) = %+v", got)
	}

	if _, err := c.Search(ctx, provider.Query{Title: "Qwxzv Nothing", Kind: meta.KindMovie}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Search(nothing) = %v", err)
	}
	if _, err := c.Search(ctx, provider.Query{Title: " "}); err == nil {
		t.Error("Search(blank) succeeded")
	}
}

func TestTitleMovie(t *testing.T) {
	c, srv, _ := newClient(t)
	// By IMDb id alone: /find first, then the details.
	got, err := c.Title(ctx, meta.IDs{IMDb: "tt0113277"}, "", []string{"he", "en", "de"})
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Title{
		IDs:              meta.IDs{IMDb: "tt0113277", TMDB: 949},
		Kind:             meta.KindMovie,
		OriginalTitle:    "Heat",
		OriginalLanguage: "en",
		Year:             1995,
		RuntimeMin:       170,
		Text: map[string]meta.Text{
			"he": {Title: "היט", Overview: "נגנב מקצועי וצוותו מתכננים שוד, ובלש עקשן רודף אחריהם."},
			// The en translation is empty, so the default (en-US) fields are used.
			"en": {
				Title:    "Heat",
				Overview: "Obsessive master thief Neil McCauley leads a top-notch crew on various daring heists throughout Los Angeles while determined detective Vincent Hanna pursues him without rest.",
				Tagline:  "A Los Angeles crime saga.",
			},
		},
		Genres: []meta.Genre{{ID: "action", Name: "Action"}, {ID: "crime", Name: "Crime"}, {ID: "drama", Name: "Drama"}},
		Credits: []provider.Credit{
			{Person: meta.IDs{TMDB: 1158}, Name: "Al Pacino", Role: meta.RoleActor, Character: "Lt. Vincent Hanna", Order: 0},
			{Person: meta.IDs{TMDB: 380}, Name: "Robert De Niro", Role: meta.RoleActor, Character: "Neil McCauley", Order: 1},
			{Person: meta.IDs{TMDB: 638}, Name: "Michael Mann", Role: meta.RoleDirector},
			{Person: meta.IDs{TMDB: 638}, Name: "Michael Mann", Role: meta.RoleWriter},
			{Person: meta.IDs{TMDB: 638}, Name: "Michael Mann", Role: meta.RoleProducer},
		},
		Companies: []provider.Company{
			{IDs: meta.IDs{TMDB: 508}, Name: "Regency Enterprises"},
			{IDs: meta.IDs{TMDB: 174}, Name: "Warner Bros. Pictures"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if n := len(srv.Requests()); n != 2 {
		t.Errorf("%d requests, want 2 (find + details)", n)
	}
}

func TestTitleSeries(t *testing.T) {
	c, _, _ := newClient(t)
	got, err := c.Title(ctx, meta.IDs{IMDb: "tt0903747"}, meta.KindSeries, []string{"he", "en"})
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Title{
		IDs:              meta.IDs{IMDb: "tt0903747", TMDB: 1396},
		Kind:             meta.KindSeries,
		OriginalTitle:    "Breaking Bad",
		OriginalLanguage: "en",
		Year:             2008,
		RuntimeMin:       56, // the latest episode's: episode_run_time is empty
		Text: map[string]meta.Text{
			"he": {Title: "שובר שורות"},
			"en": {Title: "Breaking Bad", Overview: "A chemistry teacher diagnosed with terminal lung cancer turns to cooking meth.", Tagline: "Remember my name"},
		},
		Genres: []meta.Genre{{ID: "drama", Name: "Drama"}, {ID: "crime", Name: "Crime"}},
		Credits: []provider.Credit{
			{Person: meta.IDs{TMDB: 17419}, Name: "Bryan Cranston", Role: meta.RoleActor, Character: "Walter White", Order: 0},
			{Person: meta.IDs{TMDB: 84497}, Name: "Aaron Paul", Role: meta.RoleActor, Character: "Jesse Pinkman", Order: 1},
			// The creator, also listed as a writer, appears once; executive producers are not producers.
			{Person: meta.IDs{TMDB: 66633}, Name: "Vince Gilligan", Role: meta.RoleWriter},
		},
		Companies: []provider.Company{{IDs: meta.IDs{TMDB: 11073}, Name: "Sony Pictures Television Studios"}},
		Seasons:   []provider.Season{{Number: 0, Episodes: 9}, {Number: 1, Episodes: 7}, {Number: 2, Episodes: 13}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestEpisode(t *testing.T) {
	c, _, _ := newClient(t)
	for _, series := range []meta.IDs{{TMDB: 1396}, {IMDb: "tt0903747"}} {
		got, err := c.Episode(ctx, series, 1, 4, []string{"he", "en"})
		if err != nil {
			t.Fatal(err)
		}
		want := provider.Episode{
			IDs:    meta.IDs{IMDb: "tt1054726", TMDB: 62088},
			Season: 1, Number: 4, RuntimeMin: 48,
			Text: map[string]meta.Text{
				"he": {Title: "איש הסרטן", Overview: "וולט מספר למשפחתו על מחלתו."},
				"en": {Title: "Cancer Man", Overview: "Walt tells the rest of his family about his cancer."},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Episode(%v):\n got %+v\nwant %+v", series, got, want)
		}
	}
}

func TestArtwork(t *testing.T) {
	c, srv, _ := newClient(t)
	img := func(path string, w, h int, lang string) *provider.Image {
		return &provider.Image{Provider: "tmdb", URL: srv.URL() + "/t/p/original" + path, Width: w, Height: h, Language: lang}
	}

	// Posters prefer the first language that has one; backdrops prefer no
	// text, then the best voted, then the widest. Posters also come one per
	// language, and one without text.
	got, err := c.Artwork(ctx, provider.ArtRef{IDs: meta.IDs{TMDB: 949}, Kind: meta.KindMovie}, []string{"he", "en"})
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Artwork{
		Poster: img("/heat-poster-he.jpg", 1000, 1500, "he"), Backdrop: img("/heat-backdrop.jpg", 1920, 1080, provider.NoText),
		Posters: map[string]*provider.Image{
			"he": img("/heat-poster-he.jpg", 1000, 1500, "he"),
			"en": img("/heat-poster.jpg", 2000, 3000, "en"),
			"xx": img("/heat-poster-textless.jpg", 2000, 3000, provider.NoText),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v %+v %v\nwant %+v %+v %v", got.Poster, got.Backdrop, got.Posters, want.Poster, want.Backdrop, want.Posters)
	}

	ep, err := c.Artwork(ctx, provider.ArtRef{IDs: meta.IDs{TMDB: 1396}, Kind: meta.KindSeries, Season: 1, Number: 4}, []string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	if ep.Poster != nil || ep.Backdrop != nil || len(ep.Posters) != 0 || !reflect.DeepEqual(ep.Still, img("/bb-s01e04.jpg", 1920, 1080, provider.NoText)) {
		t.Errorf("episode artwork %+v", ep)
	}

	// The image base URL comes from /configuration, fetched once.
	n := 0
	for _, r := range srv.Requests() {
		if r.Path == "/3/configuration" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("/3/configuration fetched %d times", n)
	}

	// Fetch downloads the image itself.
	rc, err := c.Fetch(ctx, *got.Backdrop)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	want2, _ := os.ReadFile(testkit.Testdata(t, "recorded/tmdb/files/heat-backdrop.jpg"))
	if string(data) != string(want2) {
		t.Errorf("fetched %d bytes, want %d", len(data), len(want2))
	}
	srv.Handle(http.MethodGet, "/t/p/original/gone.jpg", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	if _, err := c.Fetch(ctx, *img("/gone.jpg", 0, 0, "")); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Fetch(gone) = %v", err)
	}
}

func TestBestImage(t *testing.T) {
	imgs := []imageJSON{
		{FilePath: "/fr.jpg", Language: "fr", VoteAverage: 9, Width: 4000},
		{FilePath: "/none-low.jpg", VoteAverage: 4, Width: 3000},
		{FilePath: "/none.jpg", VoteAverage: 5, Width: 1000},
		{FilePath: "/en.jpg", Language: "en", VoteAverage: 5, Width: 1000},
		{FilePath: "/en-wide.jpg", Language: "en", VoteAverage: 5, Width: 2000},
		{FilePath: "", Language: "he", VoteAverage: 10},
	}
	tests := []struct {
		order []string
		want  string
	}{
		{[]string{"he", "en", ""}, "/en-wide.jpg"},
		{[]string{"", "en"}, "/none.jpg"},
		{[]string{"de"}, "/fr.jpg"}, // nothing preferred: best voted
	}
	for _, tt := range tests {
		if got := bestImage(imgs, tt.order); got == nil || got.FilePath != tt.want {
			t.Errorf("bestImage(%v) = %+v, want %s", tt.order, got, tt.want)
		}
	}
	if got := bestImage(nil, nil); got != nil {
		t.Errorf("bestImage(nil) = %+v", got)
	}
}

func TestPerson(t *testing.T) {
	c, srv, _ := newClient(t)
	got, err := c.Person(ctx, meta.IDs{IMDb: "nm0000134"}, []string{"he", "en", "fr"})
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Person{
		IDs:         meta.IDs{IMDb: "nm0000134", TMDB: 380},
		Name:        "Robert De Niro",
		AlsoKnownAs: []string{"רוברט דה נירו", "Bobby D"},
		Bio: map[string]string{
			"he": "רוברט דה נירו הוא שחקן אמריקאי.",
			"en": "Robert Anthony De Niro is an American actor, director and producer.",
		},
		Photo: &provider.Image{Provider: "tmdb", URL: srv.URL() + "/t/p/original/de-niro.jpg"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if _, err := c.Person(ctx, meta.IDs{}, nil); err == nil {
		t.Error("Person(no ids) succeeded")
	}
}

func TestCompany(t *testing.T) {
	c, srv, _ := newClient(t)
	got, err := c.Company(ctx, meta.IDs{TMDB: 508})
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Company{IDs: meta.IDs{TMDB: 508}, Name: "Regency Enterprises",
		Logo: &provider.Image{Provider: "tmdb", URL: srv.URL() + "/t/p/original/regency.png"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestErrors(t *testing.T) {
	status := func(code int, body string, headers ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			for i := 0; i < len(headers); i += 2 {
				w.Header().Set(headers[i], headers[i+1])
			}
			w.WriteHeader(code)
			_, _ = io.WriteString(w, body)
		}
	}

	t.Run("bad key", func(t *testing.T) {
		c, srv, _ := newClient(t)
		srv.Handle(http.MethodGet, "/3/movie/1", status(401, `{"status_code":7,"status_message":"Invalid API key: You must be granted a valid key."}`))
		_, err := c.Title(ctx, meta.IDs{TMDB: 1}, meta.KindMovie, nil)
		if !errors.Is(err, provider.ErrUnavailable) || errors.Is(err, provider.ErrNotFound) {
			t.Errorf("err = %v", err)
		}
		if err == nil || err.Error() != "tmdb: GET /3/movie/1: 401 Unauthorized: Invalid API key: You must be granted a valid key. (check provider_settings.tmdb.api_key): unavailable" {
			t.Errorf("message %q", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		c, srv, _ := newClient(t)
		srv.Handle(http.MethodGet, "/3/movie/2", status(404, `{"status_code":34}`))
		if _, err := c.Title(ctx, meta.IDs{TMDB: 2}, meta.KindMovie, nil); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("rate limited, then fine", func(t *testing.T) {
		c, srv, sl := newClient(t)
		calls := 0
		srv.Handle(http.MethodGet, "/3/company/508", func(w http.ResponseWriter, r *http.Request) {
			calls++
			if calls < 3 {
				status(429, `{"status_code":25,"status_message":"Your request count is over the allowed limit."}`, "Retry-After", "1")(w, r)
				return
			}
			status(200, `{"id":508,"name":"Regency Enterprises"}`)(w, r)
		})
		got, err := c.Company(ctx, meta.IDs{TMDB: 508})
		if err != nil || got.Name != "Regency Enterprises" || calls != 3 {
			t.Errorf("Company = %+v, %v after %d calls", got, err, calls)
		}
		if !reflect.DeepEqual(*sl, sleeps{time.Second, time.Second}) {
			t.Errorf("slept %v", *sl)
		}
	})

	t.Run("server down", func(t *testing.T) {
		c, srv, sl := newClient(t)
		srv.Handle(http.MethodGet, "/3/company/508", status(503, "<html>down</html>"))
		_, err := c.Company(ctx, meta.IDs{TMDB: 508})
		if !errors.Is(err, provider.ErrUnavailable) || err.Error() != "tmdb: GET /3/company/508: 503 Service Unavailable: unavailable (after 3 attempts)" {
			t.Errorf("err = %v", err)
		}
		if len(*sl) != 2 || (*sl)[0] != 2*time.Second {
			t.Errorf("slept %v", *sl)
		}
	})

	t.Run("garbage", func(t *testing.T) {
		c, srv, _ := newClient(t)
		srv.Handle(http.MethodGet, "/3/company/508", status(200, "not json"))
		if _, err := c.Company(ctx, meta.IDs{TMDB: 508}); !errors.Is(err, provider.ErrUnavailable) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("cancelled while waiting to retry", func(t *testing.T) {
		c, srv, _ := newClient(t)
		srv.Handle(http.MethodGet, "/3/company/508", status(503, ""))
		cctx, cancel := context.WithCancel(ctx)
		c.sleep = func(ctx context.Context, d time.Duration) error {
			cancel()
			return sleepCtx(ctx, d)
		}
		if _, err := c.Company(cctx, meta.IDs{TMDB: 508}); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("network error hides the key", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		l.Close()
		c, err := New(provider.Deps{Settings: settings(t, "{api_key: sekrit-key, base_url: 'http://"+addr+"'}")})
		if err != nil {
			t.Fatal(err)
		}
		c.sleep = func(context.Context, time.Duration) error { return nil }
		_, err = c.Company(ctx, meta.IDs{TMDB: 508})
		if !errors.Is(err, provider.ErrUnavailable) || strings.Contains(err.Error(), "sekrit") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestFilmography(t *testing.T) {
	c, _, _ := newClient(t)
	got, err := c.Filmography(ctx, meta.IDs{TMDB: 638})
	if err != nil {
		t.Fatal(err)
	}
	by := map[int64]provider.Film{}
	for _, f := range got {
		by[f.IDs.TMDB] = f
	}
	if len(got) != 8 {
		t.Errorf("%d films, want 8 (one per film): %+v", len(got), got)
	}
	heat := by[949]
	if !reflect.DeepEqual(heat.Jobs, []string{meta.RoleDirector, meta.RoleProducer}) || heat.Released != "1995-12-15" || heat.Votes != 7800 || heat.Billing != 0 {
		t.Errorf("Heat: %+v", heat)
	}
	if a := by[2567]; !reflect.DeepEqual(a.Jobs, []string{meta.RoleProducer}) {
		t.Errorf("The Aviator: executive producer is not producer: %+v", a)
	}
	if d := by[50003]; !d.Documentary || d.Billing != 1 || !slices.Contains(d.Jobs, meta.RoleActor) {
		t.Errorf("documentary: %+v", d)
	}
	if h := by[50002]; h.Released != "" {
		t.Errorf("unreleased: %+v", h)
	}
}
