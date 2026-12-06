package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
)

func openStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var (
	deNiro = catalog.Person{ID: "nm0000134", Name: "Robert De Niro", Bio: "American actor.", Photo: "photo.jpg", TMDBID: 380,
		Bios: map[string]string{"en": "American actor.", "he": "שחקן אמריקאי."}, BioSources: map[string]string{"he": "https://he.wikipedia.org/wiki/x"}}
	pacino  = catalog.Person{ID: "nm0000199", Name: "Al Pacino", TMDBID: 1158}
	mann    = catalog.Person{ID: "nm0000520", Name: "Michael Mann", TMDBID: 638}
	regency = catalog.Company{ID: "tmdb-508", Name: "Regency Enterprises", Logo: "logo.png"}
	warner  = catalog.Company{ID: "tmdb-174", Name: "Warner Bros. Pictures"}
)

func heat() catalog.Title {
	return catalog.Title{
		ID: "tt0113277", Kind: catalog.KindMovie, Slug: "heat-1995-tt0113277", Title: "Heat", OriginalTitle: "Heat",
		Year: 1995, RuntimeMin: 170, Overview: "A Los Angeles crime saga.",
		Folder: "library/movies/heat-1995-tt0113277", AddedAt: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC),
		Poster: "poster.jpg", Backdrop: "backdrop.jpg", TMDBID: 949,
		Langs: map[string]catalog.Local{
			"en":           {Title: "Heat", Overview: "A Los Angeles crime saga.", Poster: "poster.jpg"},
			"he":           {Title: "היט", Poster: "poster.he.jpg"},
			catalog.NoText: {Poster: "poster.xx.jpg"},
		},
		Genres:    []catalog.Genre{{ID: "action", Name: "Action"}, {ID: "crime", Name: "Crime"}},
		Companies: []catalog.Company{regency, warner},
		Credits: []catalog.Credit{
			{PersonID: pacino.ID, Name: pacino.Name, Role: catalog.RoleActor, Character: "Lt. Vincent Hanna", BillingOrder: 0},
			{PersonID: deNiro.ID, Name: deNiro.Name, Role: catalog.RoleActor, Character: "Neil McCauley", BillingOrder: 1},
			{PersonID: mann.ID, Name: mann.Name, Role: catalog.RoleDirector},
			{PersonID: mann.ID, Name: mann.Name, Role: catalog.RoleProducer},
			{PersonID: mann.ID, Name: mann.Name, Role: catalog.RoleWriter},
		},
		Videos: []catalog.Video{{
			ID: "tt0113277", File: "library/movies/heat-1995-tt0113277/video.mp4",
			Duration: 170*time.Minute + 1500*time.Millisecond, Width: 3840, Height: 1600, HDR: catalog.HDR10, SizeBytes: 21_000_000_000,
			AudioTracks: []catalog.AudioTrack{
				{Index: 0, Language: "en", Label: "English 5.1", Channels: 6},
				{Index: 1, Language: "he", Label: "Hebrew dub", Channels: 2},
			},
			Subtitles: []catalog.Subtitle{
				{File: "subs/en.os-101.vtt", Language: "en", Source: catalog.SourceOpenSubtitles, SourceID: "os-101", Score: 0.9},
				{File: "subs/en.embedded-2.vtt", Language: "en", Source: catalog.SourceEmbedded, SourceID: "embedded-2", Score: 0.7},
				{File: "subs/he.os-102.vtt", Language: "he", Source: catalog.SourceOpenSubtitles, SourceID: "os-102", Score: 0.8},
			},
		}},
	}
}

func breakingBad() catalog.Title {
	const id = "tt0903747"
	folder := "library/series/breaking-bad-2008-" + id
	return catalog.Title{
		ID: id, Kind: catalog.KindSeries, Slug: "breaking-bad-2008-" + id, Title: "Breaking Bad", OriginalTitle: "Breaking Bad",
		Year: 2008, Folder: folder, AddedAt: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		Genres: []catalog.Genre{{ID: "crime", Name: "Crime"}, {ID: "drama", Name: "Drama"}},
		Episodes: []catalog.Episode{
			{ID: id + "-s01e01", Season: 1, Number: 1, Title: "Pilot", RuntimeMin: 58, Folder: folder + "/s01/e01", IMDbID: "tt0959621", TMDBID: 62085,
				Langs: map[string]catalog.Local{"en": {Title: "Pilot"}, "he": {Title: "פרק הפיילוט", Overview: "מורה לכימיה."}}},
			{ID: id + "-s01e02", Season: 1, Number: 2, Title: "Cat's in the Bag...", Folder: folder + "/s01/e02", Still: "still.jpg"},
		},
		Videos: []catalog.Video{
			{ID: id + "-s01e01", EpisodeID: id + "-s01e01", File: folder + "/s01/e01/video.mp4", Duration: 58 * time.Minute, Width: 1920, Height: 1080, HDR: catalog.SDR, SizeBytes: 1e9,
				AudioTracks: []catalog.AudioTrack{{Index: 0, Language: "en", Channels: 2}}},
			{ID: id + "-s01e02", EpisodeID: id + "-s01e02", File: folder + "/s01/e02/video.mp4", Duration: 48 * time.Minute, Width: 1920, Height: 1080, HDR: catalog.SDR, SizeBytes: 9e8,
				AudioTracks: []catalog.AudioTrack{{Index: 0, Language: "", Channels: 2}}},
		},
	}
}

// seed writes people and companies, then the titles.
func seed(t *testing.T, s *Store, titles ...catalog.Title) {
	t.Helper()
	ctx := context.Background()
	for _, p := range []catalog.Person{deNiro, pacino, mann} {
		if err := s.PutPerson(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []catalog.Company{regency, warner} {
		if err := s.PutCompany(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	for _, ti := range titles {
		if err := s.PutTitle(ctx, ti); err != nil {
			t.Fatal(err)
		}
	}
}

// sorted returns want in the order reads return them.
func readOrder(ti catalog.Title) catalog.Title {
	// Credits: role, billing order, name. Companies and genres: name.
	// Subtitles: language, score desc, file. Only Heat needs reordering.
	if ti.ID == "tt0113277" {
		c := ti.Credits
		ti.Credits = []catalog.Credit{c[0], c[1], c[2], c[3], c[4]}
		ti.Companies = []catalog.Company{regency, warner}
	}
	return ti
}

func TestTitleRoundTrip(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s, heat(), breakingBad())
	ctx := context.Background()

	for _, want := range []catalog.Title{heat(), breakingBad()} {
		got, err := s.Title(ctx, want.ID)
		if err != nil {
			t.Fatal(err)
		}
		want = readOrder(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s round trip:\n got  %+v\n want %+v", want.ID, got, want)
		}
	}
}

func TestPutTitleReplaces(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s, heat())
	ctx := context.Background()

	changed := heat()
	changed.Title = "Heat (Director's Cut)"
	changed.Genres = changed.Genres[:1]
	changed.Credits = changed.Credits[:1]
	changed.Videos[0].Subtitles = nil
	if err := s.PutTitle(ctx, changed); err != nil {
		t.Fatal(err)
	}
	got, err := s.Title(ctx, changed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != changed.Title || len(got.Genres) != 1 || len(got.Credits) != 1 || len(got.Videos[0].Subtitles) != 0 {
		t.Errorf("not replaced: %+v", got)
	}
	hits, _ := s.Search(ctx, "director", 10)
	if len(hits) != 1 || hits[0].Name != changed.Title {
		t.Errorf("search not updated: %+v", hits)
	}
}

func TestTrivia(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	ctx := context.Background()
	h := heat()
	h.Trivia = map[string]catalog.Trivia{
		"en": {Source: "wikidata", Facts: []catalog.Fact{{Kind: "set-in", Value: "Los Angeles"}, {Kind: "budget", Amount: 6e7, Currency: "USD"}},
			Article: &catalog.Article{Title: "Heat (1995 film)", URL: "https://en.wikipedia.org/wiki/Heat_(1995_film)", Lead: "Heat is a 1995 crime film.",
				Sections: []catalog.Section{{Heading: "Production", Level: 2, Text: "Mann wrote it in 1979."}}}},
		"he": {Source: "wikidata", Facts: []catalog.Fact{{Kind: "set-in", Value: "לוס אנג'לס"}}},
	}
	seed(t, s, h)
	got, err := s.Trivia(ctx, h.ID)
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got["en"], h.Trivia["en"]) || !reflect.DeepEqual(got["he"], h.Trivia["he"]) {
		t.Fatalf("trivia: %+v %v", got, err)
	}
	// Title leaves it out; writing the title again without it drops it.
	if tt, _ := s.Title(ctx, h.ID); tt.Trivia != nil {
		t.Errorf("Title read the trivia")
	}
	h.Trivia = nil
	if err := s.PutTitle(ctx, h); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Trivia(ctx, h.ID); err != nil || len(got) != 0 {
		t.Errorf("after: %+v %v", got, err)
	}
	if got, err := s.Trivia(ctx, "tt0000000"); err != nil || len(got) != 0 {
		t.Errorf("unknown title: %+v %v", got, err)
	}
}

func TestPutTitleIsAtomic(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s, heat())
	ctx := context.Background()

	bad := heat()
	bad.Title = "Broken"
	bad.Credits = append(bad.Credits, catalog.Credit{PersonID: "nm9999999", Role: catalog.RoleActor})
	err := s.PutTitle(ctx, bad)
	if err == nil || !strings.Contains(err.Error(), "credit actor nm9999999") {
		t.Fatalf("PutTitle with unknown person: %v", err)
	}
	got, err := s.Title(ctx, bad.ID)
	if err != nil || got.Title != "Heat" || len(got.Credits) != 5 {
		t.Errorf("failed write changed the title: %+v, %v", got, err)
	}
}

// TestBatch: writes in a Batch land together on commit and not at all on
// an error; a write that fails inside it leaves nothing of its own, and
// the batch goes on.
func TestBatch(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "catalog.db")
	s, err := Open(ctx, path, Options{Scratch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	boom := errors.New("boom")
	err = s.Batch(ctx, func() error {
		seed(t, s, heat())
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Batch: %v", err)
	}
	if ids, _ := s.TitleIDs(ctx); len(ids) != 0 {
		t.Errorf("rolled back batch left titles %v", ids)
	}

	err = s.Batch(ctx, func() error {
		seed(t, s, heat())
		bad := heat()
		bad.ID, bad.Slug, bad.Title = "tt0000001", "broken-tt0000001", "Broken"
		bad.Credits = append(bad.Credits, catalog.Credit{PersonID: "nm9999999", Role: catalog.RoleActor})
		if err := s.PutTitle(ctx, bad); err == nil {
			t.Error("PutTitle with an unknown person succeeded")
		}
		if err := s.PutIDMapping(ctx, "ok-0123456789abcdef", "tt7654321"); err != nil {
			return err
		}
		return s.Batch(ctx, func() error { return nil })
	})
	if err == nil || !strings.Contains(err.Error(), "Batch inside Batch") {
		t.Fatalf("nested Batch: %v", err)
	}

	err = s.Batch(ctx, func() error {
		seed(t, s, heat())
		bad := heat()
		bad.ID, bad.Slug, bad.Title = "tt0000001", "broken-tt0000001", "Broken"
		bad.Credits = append(bad.Credits, catalog.Credit{PersonID: "nm9999999", Role: catalog.RoleActor})
		if err := s.PutTitle(ctx, bad); err == nil {
			t.Error("PutTitle with an unknown person succeeded")
		}
		return s.PutIDMapping(ctx, "ok-0123456789abcdef", "tt7654321")
	})
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := s.TitleIDs(ctx); !slices.Equal(ids, []string{heat().ID}) {
		t.Errorf("titles after the batch: %v, want only Heat", ids)
	}
	if id, err := s.ResolveID(ctx, "tt7654321"); err != nil || id != "ok-0123456789abcdef" {
		t.Errorf("id mapping written in the batch: %q, %v", id, err)
	}
	if err := s.Seal(ctx); err != nil {
		t.Fatal(err)
	}
	s.Close()
	ro, err := Open(ctx, path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if got, err := ro.Title(ctx, heat().ID); err != nil || got.Title != "Heat" {
		t.Errorf("sealed scratch catalog: %+v, %v", got.Title, err)
	}
}

func TestDeleteTitleCascades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	s := openStore(t, path)
	seed(t, s, heat(), breakingBad())
	ctx := context.Background()

	if err := s.DeleteTitle(ctx, "tt0903747"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Title(ctx, "tt0903747"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("deleted title: %v", err)
	}
	for table, want := range map[string]int{"episodes": 0, "videos": 1, "audio_tracks": 2, "title_genres": 2, "search_docs": 6} {
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d rows, want %d (%v)", table, n, want, err)
		}
	}
	if hits, _ := s.Search(ctx, "breaking", 10); len(hits) != 0 {
		t.Errorf("deleted title still found: %+v", hits)
	}
}

func TestPeopleAndCompanies(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s)
	ctx := context.Background()
	if got, err := s.Person(ctx, deNiro.ID); err != nil || !reflect.DeepEqual(got, deNiro) {
		t.Errorf("Person = %+v, %v", got, err)
	}
	if got, err := s.Company(ctx, regency.ID); err != nil || got != regency {
		t.Errorf("Company = %+v, %v", got, err)
	}
	updated := deNiro
	updated.Bio = "Updated."
	if err := s.PutPerson(ctx, updated); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Person(ctx, deNiro.ID); got.Bio != "Updated." {
		t.Errorf("person not updated: %+v", got)
	}
	if _, err := s.Person(ctx, "nm0"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("missing person: %v", err)
	}
	if _, err := s.Company(ctx, "tmdb-0"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("missing company: %v", err)
	}
	people, err := s.People(ctx)
	if err != nil || len(people) == 0 || !slices.ContainsFunc(people, func(p catalog.Person) bool { return p.ID == deNiro.ID && p.Bio == "Updated." }) {
		t.Errorf("People = %+v, %v", people, err)
	}
	companies, err := s.Companies(ctx)
	if err != nil || !slices.Contains(companies, regency) {
		t.Errorf("Companies = %+v, %v", companies, err)
	}
	if err := s.PutTitle(ctx, heat()); err != nil {
		t.Fatal(err)
	}
	ids, err := s.TitleIDs(ctx)
	if err != nil || !slices.Equal(ids, []string{heat().ID}) {
		t.Errorf("TitleIDs = %v, %v", ids, err)
	}
}

func TestPutSubtitles(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s, heat())
	ctx := context.Background()
	subs := []catalog.Subtitle{{File: "subs/he.os-555.vtt", Language: "he", Source: catalog.SourceOpenSubtitles, SourceID: "os-555", Score: 0.95}}
	if err := s.PutSubtitles(ctx, "tt0113277", subs); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Title(ctx, "tt0113277")
	if !reflect.DeepEqual(got.Videos[0].Subtitles, subs) {
		t.Errorf("subtitles = %+v", got.Videos[0].Subtitles)
	}
	if err := s.PutSubtitles(ctx, "tt0000000", subs); err == nil {
		t.Errorf("subtitles for an unknown video accepted")
	}
}

func TestResolveID(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	ctx := context.Background()
	ok := heat()
	ok.ID, ok.Slug, ok.Folder = "ok-3f9a1c2b", "heat-1995-ok-3f9a1c2b", "library/movies/heat-1995-ok-3f9a1c2b"
	ok.Videos[0].ID = ok.ID
	ok.Videos[0].File = ok.Folder + "/video.mp4"
	seed(t, s, ok)

	if err := s.PutIDMapping(ctx, ok.ID, "tt0113277"); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{ok.ID: ok.ID, "tt0113277": ok.ID} {
		if got, err := s.ResolveID(ctx, in); err != nil || got != want {
			t.Errorf("ResolveID(%s) = %q, %v", in, got, err)
		}
	}
	if _, err := s.ResolveID(ctx, "tt0000001"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	if err := s.PutIDMapping(ctx, "tt123", "tt456"); err == nil {
		t.Errorf("mapping from a non ok- id accepted")
	}
}

func TestSearch(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	he := heat()
	he.ID, he.Slug, he.Folder, he.Title, he.OriginalTitle = "tt9999999", "hom-tt9999999", "library/movies/hom", "חום", "Hom"
	he.Videos, he.Credits, he.Companies = nil, nil, nil
	bb := breakingBad()
	bb.AltTitles = []string{"שובר שורות"} // its Hebrew title, from the other metadata language
	seed(t, s, heat(), bb, he)
	ctx := context.Background()

	tests := []struct {
		query string
		want  []string // ids, in order
	}{
		{"heat", []string{"tt0113277"}},
		{"HE", []string{"tt0113277"}},        // prefix, case-insensitive
		{"robert de", []string{"nm0000134"}}, // every word must match
		{"bros", []string{"tmdb-174"}},       // companies
		{"breaking bad", []string{"tt0903747"}},
		{"חו", []string{"tt9999999"}},    // Hebrew prefix
		{"hom", []string{"tt9999999"}},   // original title
		{"שובר", []string{"tt0903747"}},  // a title in another language
		{`"heat`, []string{"tt0113277"}}, // FTS syntax in input is ignored
		{"heat OR bad", nil},             // OR is a word, not an operator
		{"   ", nil},
		{"zzz", nil},
	}
	for _, tt := range tests {
		hits, err := s.Search(ctx, tt.query, 10)
		if err != nil {
			t.Errorf("Search(%q): %v", tt.query, err)
			continue
		}
		var ids []string
		for _, h := range hits {
			ids = append(ids, h.ID)
		}
		if !reflect.DeepEqual(ids, tt.want) {
			t.Errorf("Search(%q) = %v, want %v", tt.query, ids, tt.want)
		}
	}
	if hits, _ := s.Search(ctx, "heat", 10); len(hits) == 1 && (hits[0].Kind != catalog.HitTitle || hits[0].Name != "Heat") {
		t.Errorf("hit = %+v", hits[0])
	}
}

func TestOpenReadOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "catalog.db")
	if _, err := Open(ctx, path, Options{ReadOnly: true}); err == nil {
		t.Fatalf("read-only open of a missing catalog succeeded")
	}
	s := openStore(t, path)
	seed(t, s, heat())
	s.Close()

	ro, err := Open(ctx, path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if got, err := ro.Title(ctx, "tt0113277"); err != nil || got.Title != "Heat" {
		t.Errorf("read-only Title: %+v, %v", got, err)
	}
	if err := ro.PutPerson(ctx, deNiro); err == nil {
		t.Errorf("write through a read-only store succeeded")
	}
}

func TestOpenReadOnlyStale(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "catalog.db")
	d, err := sqlitedb.Open(ctx, path, sqlitedb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("CREATE TABLE old (x INTEGER)"); err != nil { // version 0
		t.Fatal(err)
	}
	d.Close()
	if _, err := Open(ctx, path, Options{ReadOnly: true}); !errors.Is(err, ErrStale) {
		t.Errorf("stale catalog: %v", err)
	}

	d, _ = sqlitedb.Open(ctx, path, sqlitedb.Options{})
	if _, err := d.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	for _, ro := range []bool{true, false} {
		if _, err := Open(ctx, path, Options{ReadOnly: ro}); !errors.Is(err, sqlitedb.ErrTooNew) {
			t.Errorf("newer catalog (read-only %v): %v", ro, err)
		}
	}
}

func TestSchemaConstraints(t *testing.T) {
	s := openStore(t, filepath.Join(t.TempDir(), "catalog.db"))
	seed(t, s)
	ctx := context.Background()
	tests := []struct {
		name string
		edit func(*catalog.Title)
	}{
		{"bad kind", func(ti *catalog.Title) { ti.Kind = "show" }},
		{"bad role", func(ti *catalog.Title) { ti.Credits[0].Role = "gaffer" }},
		{"bad hdr", func(ti *catalog.Title) { ti.Videos[0].HDR = "dolby-vision" }},
		{"bad subtitle source", func(ti *catalog.Title) { ti.Videos[0].Subtitles[0].Source = "web" }},
		{"movie video with another id", func(ti *catalog.Title) { ti.Videos[0].ID = "tt1" }},
		{"zero channels", func(ti *catalog.Title) { ti.Videos[0].AudioTracks[0].Channels = 0 }},
		{"unknown company", func(ti *catalog.Title) { ti.Companies = []catalog.Company{{ID: "tmdb-1"}} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ti := heat()
			tt.edit(&ti)
			if err := s.PutTitle(ctx, ti); err == nil {
				t.Errorf("accepted")
			}
		})
	}
	if _, err := s.Title(ctx, "tt0113277"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("a rejected title was stored: %v", err)
	}
	var fk int
	if err := s.db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d, %v", fk, err)
	}
	_ = sql.ErrNoRows
}
