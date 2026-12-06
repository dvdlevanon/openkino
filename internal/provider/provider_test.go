package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/meta"
)

// fake implements every capability. Each call is logged as "name.op"; errs
// sets the error an op returns, empty makes it return nothing.
type fake struct {
	name  string
	calls *[]string
	errs  map[string]error
	empty map[string]bool
}

func (f *fake) Name() string { return f.name }

func (f *fake) call(op string) error {
	*f.calls = append(*f.calls, f.name+"."+op)
	return f.errs[op]
}

func (f *fake) Lookup(_ context.Context, ids meta.IDs, kind string) (Candidate, error) {
	if err := f.call("lookup"); err != nil {
		return Candidate{}, err
	}
	return Candidate{IDs: ids, Kind: kind, Title: f.name}, nil
}

func (f *fake) Search(_ context.Context, q Query) ([]Candidate, error) {
	if err := f.call("search"); err != nil || f.empty["search"] {
		return nil, err
	}
	return []Candidate{{Title: q.Title + " by " + f.name}, {Title: "another"}}, nil
}

func (f *fake) Title(_ context.Context, ids meta.IDs, kind string, langs []string) (Title, error) {
	if err := f.call("title"); err != nil {
		return Title{}, err
	}
	return Title{IDs: ids, Kind: kind, OriginalTitle: f.name, Text: map[string]meta.Text{langs[0]: {Title: f.name}}}, nil
}

func (f *fake) Episode(_ context.Context, series meta.IDs, season, number int, _ []string) (Episode, error) {
	if err := f.call("episode"); err != nil {
		return Episode{}, err
	}
	return Episode{IDs: series, Season: season, Number: number}, nil
}

func (f *fake) Fetch(_ context.Context, img Image) (io.ReadCloser, error) {
	if err := f.call("fetch"); err != nil {
		return nil, err
	}
	return io.NopCloser(strings.NewReader(f.name + ":" + img.URL)), nil
}

func (f *fake) Artwork(_ context.Context, _ ArtRef, _ []string) (Artwork, error) {
	if err := f.call("artwork"); err != nil || f.empty["artwork"] {
		return Artwork{}, err
	}
	return Artwork{Poster: &Image{URL: "/poster.jpg"}, Backdrop: &Image{URL: "/backdrop.jpg"}}, nil
}

func (f *fake) Person(_ context.Context, ids meta.IDs, _ []string) (Person, error) {
	if err := f.call("person"); err != nil {
		return Person{}, err
	}
	return Person{IDs: ids, Name: f.name, Photo: &Image{URL: "/photo.jpg"}}, nil
}

func (f *fake) Company(_ context.Context, ids meta.IDs) (Company, error) {
	if err := f.call("company"); err != nil {
		return Company{}, err
	}
	return Company{IDs: ids, Name: f.name, Logo: &Image{URL: "/logo.png"}}, nil
}

func (f *fake) DownloadSubtitle(_ context.Context, r SubtitleResult) (io.ReadCloser, error) {
	if err := f.call("download"); err != nil {
		return nil, err
	}
	return io.NopCloser(strings.NewReader(f.name + ":" + r.ID)), nil
}

func (f *fake) SearchSubtitles(_ context.Context, q SubtitleQuery) ([]SubtitleResult, error) {
	if err := f.call("subs"); err != nil || f.empty["subs"] {
		return nil, err
	}
	return []SubtitleResult{{ID: "1", Language: q.Languages[0]}}, nil
}

// world is a registry of fakes a, b and c with every capability (c has only
// metadata), sharing one call log.
type world struct {
	calls []string
	fakes map[string]*fake
	made  []string
	reg   *Registry
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{fakes: map[string]*fake{}}
	var factories []Factory
	for _, name := range []string{"a", "b", "c"} {
		f := &fake{name: name, calls: &w.calls, errs: map[string]error{}, empty: map[string]bool{}}
		w.fakes[name] = f
		caps := Capabilities
		if name == "c" {
			caps = []string{CapMetadata}
		}
		factories = append(factories, Factory{Name: name, Caps: caps, New: func(d Deps) (Provider, error) {
			w.made = append(w.made, name)
			var s struct{ Fail bool }
			if err := d.Settings.Decode(&s); err != nil {
				return nil, err
			}
			if s.Fail {
				return nil, errors.New("bad settings")
			}
			return f, nil
		}})
	}
	reg, err := NewRegistry(factories...)
	if err != nil {
		t.Fatal(err)
	}
	w.reg = reg
	return w
}

type noSettings struct{ fail bool }

func (s noSettings) Decode(v any) error {
	if s.fail {
		v.(*struct{ Fail bool }).Fail = true
	}
	return nil
}

func (w *world) build(t *testing.T, providers map[string][]string) *Set {
	t.Helper()
	set, err := w.reg.Build(providers, func(string) Deps { return Deps{Settings: noSettings{}} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func (w *world) takeCalls() []string {
	c := w.calls
	w.calls = nil
	return c
}

func TestCapabilitiesMatchConfig(t *testing.T) {
	want := []string{config.CapMetadata, config.CapArtwork, config.CapPeople, config.CapSubtitles, config.CapLists, config.CapCurated, config.CapTrivia, config.CapBios}
	if !slices.Equal(Capabilities, want) {
		t.Errorf("Capabilities = %v, config has %v", Capabilities, want)
	}
}

func TestFallbackOrder(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	set := w.build(t, map[string][]string{CapMetadata: {"b", "a", "c"}})
	b, a := w.fakes["b"], w.fakes["a"]

	// The first in the list answers; the others are not asked.
	got, err := set.Metadata.Search(ctx, Query{Title: "Heat"})
	if err != nil || got[0].Title != "Heat by b" || got[0].Provider != "b" || got[1].Provider != "b" {
		t.Fatalf("Search = %+v, %v", got, err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"b.search"}) {
		t.Errorf("calls %v", c)
	}

	// b has nothing: a, the next one, answers.
	b.empty["search"] = true
	got, err = set.Metadata.Search(ctx, Query{Title: "Heat"})
	if err != nil || got[0].Provider != "a" {
		t.Fatalf("Search = %+v, %v", got, err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"b.search", "a.search"}) {
		t.Errorf("calls %v", c)
	}

	// b is down and a has nothing: c answers.
	b.errs["search"] = fmt.Errorf("tmdb: 503: %w", ErrUnavailable)
	a.errs["search"] = ErrNotFound
	got, err = set.Metadata.Search(ctx, Query{Title: "Heat"})
	if err != nil || got[0].Provider != "c" {
		t.Fatalf("Search = %+v, %v", got, err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"b.search", "a.search", "c.search"}) {
		t.Errorf("calls %v", c)
	}

	// Every method falls back the same way.
	b.errs["title"] = ErrUnavailable
	title, err := set.Metadata.Title(ctx, meta.IDs{IMDb: "tt0113277"}, meta.KindMovie, []string{"he"})
	if err != nil || title.OriginalTitle != "a" || title.IDs.IMDb != "tt0113277" {
		t.Errorf("Title = %+v, %v", title, err)
	}
	b.errs["lookup"] = ErrNotFound
	cand, err := set.Metadata.Lookup(ctx, meta.IDs{IMDb: "tt0113277"}, "")
	if err != nil || cand.Provider != "a" {
		t.Errorf("Lookup = %+v, %v", cand, err)
	}
	b.errs["episode"] = errors.New("connection refused")
	ep, err := set.Metadata.Episode(ctx, meta.IDs{IMDb: "tt0903747"}, 1, 4, []string{"en"})
	if err != nil || ep.Number != 4 {
		t.Errorf("Episode = %+v, %v", ep, err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"b.title", "a.title", "b.lookup", "a.lookup", "b.episode", "a.episode"}) {
		t.Errorf("calls %v", c)
	}
	if got := set.Metadata.Name(); got != "b,a,c" {
		t.Errorf("Name = %q", got)
	}
}

func TestAllFail(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	set := w.build(t, map[string][]string{CapMetadata: {"a", "b"}, CapSubtitles: {"a", "b"}})

	// Nothing anywhere: ErrNotFound, and the error names each provider.
	w.fakes["a"].errs["search"] = ErrNotFound
	w.fakes["b"].empty["search"] = true
	_, err := set.Metadata.Search(ctx, Query{Title: "Nothing"})
	if !errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnavailable) {
		t.Errorf("Search = %v, want only ErrNotFound", err)
	}
	if err == nil || err.Error() != "metadata search: a: not found; b: not found" {
		t.Errorf("message %q", err)
	}

	// One provider out of quota, one with nothing: not "not found", since a
	// later run may find something; but ErrQuota.
	w.fakes["a"].errs["subs"] = fmt.Errorf("all 3 accounts: %w", ErrQuota)
	w.fakes["b"].errs["subs"] = ErrNotFound
	_, err = set.Subtitles.SearchSubtitles(ctx, SubtitleQuery{Languages: []string{"he"}})
	if errors.Is(err, ErrNotFound) || !errors.Is(err, ErrQuota) {
		t.Errorf("Search = %v, want ErrQuota and not ErrNotFound", err)
	}
	var ce *ChainError
	if !errors.As(err, &ce) || len(ce.Failures) != 2 || ce.Failures[0].Provider != "a" {
		t.Errorf("ChainError = %+v", ce)
	}
}

func TestCancelStopsTheChain(t *testing.T) {
	w := newWorld(t)
	set := w.build(t, map[string][]string{CapMetadata: {"a", "b"}})
	ctx, cancel := context.WithCancel(context.Background())

	// Cancelled before the call: nobody is asked.
	cancel()
	_, err := set.Metadata.Search(ctx, Query{Title: "Heat"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Search = %v", err)
	}
	if c := w.takeCalls(); len(c) != 0 {
		t.Errorf("calls after cancel: %v", c)
	}
}

// TestCancelDuringCall: a fails because the context was cancelled during
// its call, so b is not tried.
func TestCancelDuringCall(t *testing.T) {
	w := newWorld(t)
	set := w.build(t, map[string][]string{CapMetadata: {"a", "b"}})
	ctx, cancel := context.WithCancel(context.Background())
	set.Metadata.(*MetadataChain).list[0] = cancelling{w.fakes["a"], cancel}
	_, err := set.Metadata.Title(ctx, meta.IDs{}, meta.KindMovie, []string{"en"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Title = %v", err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"a.title"}) {
		t.Errorf("calls %v", c)
	}
}

type cancelling struct {
	*fake
	cancel context.CancelFunc
}

func (c cancelling) Title(context.Context, meta.IDs, string, []string) (Title, error) {
	_ = c.call("title")
	c.cancel()
	return Title{}, fmt.Errorf("get: %w", context.Canceled)
}

func TestNoProviders(t *testing.T) {
	w := newWorld(t)
	set := w.build(t, map[string][]string{})
	_, err := set.Subtitles.SearchSubtitles(context.Background(), SubtitleQuery{})
	if !errors.Is(err, ErrNoProviders) || errors.Is(err, ErrNotFound) {
		t.Errorf("Search = %v", err)
	}
}

func TestImagesAndDownloadsUseTheirProvider(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	set := w.build(t, map[string][]string{
		CapArtwork:   {"a", "b"},
		CapPeople:    {"b", "a"},
		CapSubtitles: {"a", "b"},
	})

	// a has no artwork: b's is used, and fetching it goes to b.
	w.fakes["a"].empty["artwork"] = true
	art, err := set.Artwork.Artwork(ctx, ArtRef{Kind: meta.KindMovie}, []string{"en"})
	if err != nil || art.Poster.Provider != "b" || art.Backdrop.Provider != "b" || art.Still != nil {
		t.Fatalf("Artwork = %+v, %v", art, err)
	}
	if got := read(t)(set.Artwork.Fetch(ctx, *art.Poster)); got != "b:/poster.jpg" {
		t.Errorf("Fetch = %q", got)
	}

	p, err := set.People.Person(ctx, meta.IDs{TMDB: 380}, []string{"en"})
	if err != nil || p.Name != "b" || p.Photo.Provider != "b" {
		t.Fatalf("Person = %+v, %v", p, err)
	}
	w.fakes["b"].errs["company"] = ErrUnavailable
	co, err := set.People.Company(ctx, meta.IDs{TMDB: 508})
	if err != nil || co.Logo.Provider != "a" {
		t.Fatalf("Company = %+v, %v", co, err)
	}
	if got := read(t)(set.People.Fetch(ctx, *co.Logo)); got != "a:/logo.png" {
		t.Errorf("Fetch = %q", got)
	}

	w.fakes["a"].empty["subs"] = true
	subs, err := set.Subtitles.SearchSubtitles(ctx, SubtitleQuery{Languages: []string{"he"}})
	if err != nil || subs[0].Provider != "b" || subs[0].Language != "he" {
		t.Fatalf("Search = %+v, %v", subs, err)
	}
	if got := read(t)(set.Subtitles.DownloadSubtitle(ctx, subs[0])); got != "b:1" {
		t.Errorf("Download = %q", got)
	}
	// Downloads never fall back: the candidate belongs to its provider.
	w.fakes["b"].errs["download"] = ErrQuota
	w.takeCalls()
	if _, err := set.Subtitles.DownloadSubtitle(ctx, subs[0]); !errors.Is(err, ErrQuota) {
		t.Errorf("Download = %v", err)
	}
	if c := w.takeCalls(); !slices.Equal(c, []string{"b.download"}) {
		t.Errorf("calls %v", c)
	}
	if _, err := set.Subtitles.DownloadSubtitle(ctx, SubtitleResult{Provider: "zz"}); err == nil || err.Error() != `no subtitles provider "zz"` {
		t.Errorf("Download(unknown) = %v", err)
	}
}

// read returns a function reading what an open call returned:
// read(t)(p.Fetch(ctx, img)).
func read(t *testing.T) func(io.ReadCloser, error) string {
	return func(rc io.ReadCloser, err error) string {
		t.Helper()
		return readAll(t, rc, err)
	}
}

func readAll(t *testing.T, rc io.ReadCloser, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBuild(t *testing.T) {
	w := newWorld(t)
	// A provider serving several capabilities is created once.
	w.build(t, map[string][]string{CapMetadata: {"a", "c"}, CapArtwork: {"a"}, CapPeople: {"a"}, CapSubtitles: {"b", "a"}})
	if !slices.Equal(w.made, []string{"a", "c", "b"}) {
		t.Errorf("made %v", w.made)
	}

	_, err := w.reg.Build(map[string][]string{CapMetadata: {"a"}},
		func(string) Deps { return Deps{Settings: noSettings{fail: true}} }, nil)
	if err == nil || err.Error() != "provider a: bad settings" {
		t.Errorf("Build(bad settings) = %v", err)
	}

	_, err = w.reg.Build(map[string][]string{CapPeople: {"c"}}, func(string) Deps { return Deps{Settings: noSettings{}} }, nil)
	if err == nil || !strings.Contains(err.Error(), `providers.people[0]: "c" has no people (it has: metadata)`) {
		t.Errorf("Build(wrong capability) = %v", err)
	}
}

func TestBuildChecksImplementation(t *testing.T) {
	// A factory that claims a capability its provider lacks fails at Build.
	reg, err := NewRegistry(Factory{Name: "liar", Caps: []string{CapSubtitles}, New: func(Deps) (Provider, error) {
		return named("liar"), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Build(map[string][]string{CapSubtitles: {"liar"}}, func(string) Deps { return Deps{} }, nil)
	if err == nil || err.Error() != "provider liar says it has subtitles but does not implement it" {
		t.Errorf("Build = %v", err)
	}
}

type named string

func (n named) Name() string { return string(n) }

func TestCheck(t *testing.T) {
	w := newWorld(t)
	problems := w.reg.Check(map[string][]string{
		CapMetadata:  {"a", "imdb-scraper"},
		CapSubtitles: {"c"},
	})
	want := []string{
		`providers.metadata[1]: unknown provider "imdb-scraper" (this build has: a, b, c)`,
		`providers.subtitles[0]: "c" has no subtitles (it has: metadata)`,
	}
	if !slices.Equal(problems, want) {
		t.Errorf("Check =\n%s\nwant\n%s", strings.Join(problems, "\n"), strings.Join(want, "\n"))
	}
	if p := w.reg.Check(map[string][]string{CapMetadata: {"c", "a"}, CapPeople: {"b"}}); p != nil {
		t.Errorf("Check(valid) = %v", p)
	}
}

func TestNewRegistry(t *testing.T) {
	nop := func(Deps) (Provider, error) { return named("x"), nil }
	tests := []struct {
		factories []Factory
		want      string
	}{
		{[]Factory{{Name: "x", New: nop}, {Name: "x", New: nop}}, `provider "x" is registered twice`},
		{[]Factory{{Name: "x", Caps: []string{"music"}, New: nop}}, `provider "x": unknown capability "music"`},
		{[]Factory{{Name: "", New: nop}}, `provider "": factory needs a name and New`},
		{[]Factory{{Name: "x"}}, `provider "x": factory needs a name and New`},
	}
	for _, tt := range tests {
		if _, err := NewRegistry(tt.factories...); err == nil || err.Error() != tt.want {
			t.Errorf("NewRegistry = %v, want %q", err, tt.want)
		}
	}
}
