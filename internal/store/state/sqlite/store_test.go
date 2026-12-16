package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// clock is a settable time source.
type clock struct{ t atomic.Int64 }

func newClock(t time.Time) *clock { c := &clock{}; c.set(t); return c }
func (c *clock) set(t time.Time)  { c.t.Store(t.Unix()) }
func (c *clock) now() time.Time   { return time.Unix(c.t.Load(), 0).UTC() }

var t0 = time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)

func openAt(t *testing.T, path string, c *clock) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, Options{Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newStore(t *testing.T) (*Store, *clock) {
	t.Helper()
	c := newClock(t0)
	return openAt(t, filepath.Join(t.TempDir(), "state.db"), c), c
}

var defaultStyle = state.SubtitleStyle{SizePercent: 100, Color: "#ffffff", Outline: 2, Font: "sans-serif"}

func TestProfiles(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()

	// The guest is there from the start and keeps no history.
	ps, err := s.Profiles(ctx)
	if err != nil || len(ps) != 1 || ps[0].Name != "Guest" || ps[0].KeepHistory {
		t.Fatalf("initial profiles: %+v, %v", ps, err)
	}

	dana, err := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)
	if err != nil {
		t.Fatal(err)
	}
	want := state.Profile{ID: dana.ID, Name: "Dana", Color: "#3366ff", KeepHistory: true, UIZoom: 100, Style: defaultStyle, CreatedAt: t0}
	if dana != want {
		t.Errorf("created %+v\nwant    %+v", dana, want)
	}
	avi, err := s.CreateProfile(ctx, "Avi", "#00aa00", "🦊", true)
	if err != nil || avi.Icon != "🦊" {
		t.Fatalf("with an icon: %+v, %v", avi, err)
	}
	// Name, colour and icon change; the name stays unique.
	if err := s.UpdateProfile(ctx, avi.ID, "Avi B", "#112233", "🚀"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, avi.ID); got.Name != "Avi B" || got.Color != "#112233" || got.Icon != "🚀" || !got.KeepHistory {
		t.Errorf("updated: %+v", got)
	}
	if err := s.UpdateProfile(ctx, avi.ID, "Dana", "#112233", ""); err == nil {
		t.Error("renamed onto another profile's name")
	}
	if err := s.UpdateProfile(ctx, 999, "X", "#112233", ""); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("missing profile: %v", err)
	}
	if err := s.UpdateProfile(ctx, avi.ID, "Avi", "#00aa00", "🦊"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProfile(ctx, "Dana", "#000000", "", true); err == nil {
		t.Errorf("duplicate name accepted")
	}
	if _, err := s.CreateProfile(ctx, "", "#000000", "", true); err == nil {
		t.Errorf("empty name accepted")
	}

	ps, _ = s.Profiles(ctx)
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	if !reflect.DeepEqual(names, []string{"Avi", "Dana", "Guest"}) {
		t.Errorf("order = %v", names)
	}

	style := state.SubtitleStyle{SizePercent: 150, Color: "#ffff00", Outline: 4, Font: "serif"}
	if err := s.SetSubtitleStyle(ctx, dana.ID, style); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, dana.ID); got.Style != style {
		t.Errorf("style = %+v", got.Style)
	}
	for _, bad := range []state.SubtitleStyle{
		{SizePercent: 10, Color: "#fff", Outline: 1, Font: "x"},
		{SizePercent: 100, Color: "#fff", Outline: 11, Font: "x"},
	} {
		if err := s.SetSubtitleStyle(ctx, dana.ID, bad); err == nil {
			t.Errorf("style %+v accepted", bad)
		}
	}
	if err := s.SetSubtitleStyle(ctx, 999, style); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("style for missing profile: %v", err)
	}
	if _, err := s.Profile(ctx, 999); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("missing profile: %v", err)
	}
}

func TestProgressAndHistory(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	p, _ := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)

	heat := state.Progress{ProfileID: p.ID, VideoID: "tt0113277", Position: 42*time.Minute + 500*time.Millisecond, Duration: 170 * time.Minute, Played: 40 * time.Minute}
	if err := s.SaveProgress(ctx, heat); err != nil {
		t.Fatal(err)
	}
	got, err := s.Progress(ctx, p.ID, heat.VideoID)
	heat.UpdatedAt = t0
	if err != nil || got != heat {
		t.Errorf("progress %+v, %v\nwant %+v", got, err, heat)
	}

	c.set(t0.Add(time.Hour))
	ep := state.Progress{ProfileID: p.ID, VideoID: "tt0903747-s01e01", Position: time.Minute, Duration: 58 * time.Minute}
	if err := s.SaveProgress(ctx, ep); err != nil {
		t.Fatal(err)
	}
	c.set(t0.Add(2 * time.Hour))
	if err := s.SetWatched(ctx, p.ID, "tt0903747-s01e01", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWatched(ctx, p.ID, "tt0110912", true); err != nil { // never started
		t.Fatal(err)
	}

	h, err := s.History(ctx, p.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, x := range h {
		ids = append(ids, x.VideoID)
	}
	if !reflect.DeepEqual(ids, []string{"tt0110912", "tt0903747-s01e01", "tt0113277"}) {
		t.Errorf("history order = %v", ids)
	}
	if h[1].Position != time.Minute || !h[1].Watched {
		t.Errorf("SetWatched lost the position or did not mark: %+v", h[1])
	}
	if h, _ := s.History(ctx, p.ID, 1); len(h) != 1 {
		t.Errorf("limit: %d rows", len(h))
	}

	if _, err := s.Progress(ctx, p.ID, "tt0"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("missing progress: %v", err)
	}

	// Out of Continue watching: no position, nothing played; watched stays.
	for _, id := range []string{"tt0113277", "tt0903747-s01e01"} {
		if err := s.ClearPosition(ctx, p.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Progress(ctx, p.ID, "tt0113277"); got.Position != 0 || got.Played != 0 || got.Watched || got.Duration != 170*time.Minute {
		t.Errorf("cleared: %+v", got)
	}
	if got, _ := s.Progress(ctx, p.ID, "tt0903747-s01e01"); got.Position != 0 || !got.Watched {
		t.Errorf("cleared, watched: %+v", got)
	}
	if err := s.ClearPosition(ctx, p.ID, "tt0"); err != nil {
		t.Errorf("clearing what was never there: %v", err)
	}
	if err := s.SaveProgress(ctx, state.Progress{ProfileID: 999, VideoID: "x"}); err == nil {
		t.Errorf("progress for a missing profile accepted")
	}
	if err := s.SaveProgress(ctx, state.Progress{ProfileID: p.ID, VideoID: "x", Position: -time.Second}); err == nil {
		t.Errorf("negative position accepted")
	}
}

func TestAudioChoice(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, _ := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)
	if _, err := s.AudioChoice(ctx, p.ID, "tt0113277"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("no choice yet: %v", err)
	}
	for _, track := range []int{1, 0} {
		if err := s.SetAudioChoice(ctx, p.ID, "tt0113277", track); err != nil {
			t.Fatal(err)
		}
		if got, err := s.AudioChoice(ctx, p.ID, "tt0113277"); err != nil || got != track {
			t.Errorf("audio choice = %d, %v; want %d", got, err, track)
		}
	}
}

func TestSubtitleChoice(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	he := state.SubtitleChoice{TargetID: "tt0113277", Scope: state.ScopeVideo, Language: "he", File: "subs/he.os-102.vtt"}
	en := state.SubtitleChoice{TargetID: "tt0113277", Scope: state.ScopeVideo, Language: "en", File: "subs/en.os-101.vtt"}

	// subs pick suggests per language.
	for _, ch := range []state.SubtitleChoice{he, en} {
		if ok, err := s.SuggestSubtitle(ctx, ch); err != nil || !ok {
			t.Fatalf("suggest %s: %v, %v", ch.Language, ok, err)
		}
	}
	// A person confirms another Hebrew file.
	c.set(t0.Add(time.Minute))
	mine := he
	mine.File = "subs/he.embedded-3.vtt"
	if err := s.ConfirmSubtitle(ctx, mine); err != nil {
		t.Fatal(err)
	}
	// A later suggestion does not override the person's choice, but updates an unconfirmed one.
	c.set(t0.Add(2 * time.Minute))
	if ok, err := s.SuggestSubtitle(ctx, he); err != nil || ok {
		t.Errorf("suggestion over a confirmed choice: %v, %v", ok, err)
	}
	en2 := en
	en2.File = "subs/en.os-999.vtt"
	if ok, err := s.SuggestSubtitle(ctx, en2); err != nil || !ok {
		t.Errorf("re-suggest: %v, %v", ok, err)
	}

	got, err := s.SubtitleChoices(ctx, "tt0113277")
	if err != nil {
		t.Fatal(err)
	}
	want := []state.SubtitleChoice{
		{TargetID: "tt0113277", Scope: state.ScopeVideo, Language: "en", File: "subs/en.os-999.vtt", UpdatedAt: t0.Add(2 * time.Minute)},
		{TargetID: "tt0113277", Scope: state.ScopeVideo, Language: "he", File: "subs/he.embedded-3.vtt", Confirmed: true, UpdatedAt: t0.Add(time.Minute)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("choices:\n got  %+v\n want %+v", got, want)
	}

	// Series default.
	series := state.SubtitleChoice{TargetID: "tt0903747", Scope: state.ScopeSeries, Language: "he", File: "subs/he.os-1.vtt"}
	if err := s.ConfirmSubtitle(ctx, series); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SubtitleChoices(ctx, "tt0903747"); len(got) != 1 || got[0].Scope != state.ScopeSeries || !got[0].Confirmed {
		t.Errorf("series default: %+v", got)
	}
	bad := series
	bad.Scope = "season"
	if err := s.ConfirmSubtitle(ctx, bad); err == nil {
		t.Errorf("bad scope accepted")
	}
}

func TestSyncMap(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	const video, file = "tt0113277", "subs/he.os-102.vtt"

	if got, err := s.SyncMap(ctx, video, file); err != nil || len(got) != 0 {
		t.Errorf("empty map: %v, %v", got, err)
	}
	anchors := []state.Anchor{
		{At: 20*time.Minute + 23*time.Second, Offset: 2 * time.Second, Mode: state.Slide},
		{At: 0, Offset: time.Second, Mode: state.Hold},
		{At: 61 * time.Minute, Offset: -300 * time.Millisecond, Mode: state.Hold},
	}
	if err := s.SetSyncMap(ctx, video, file, anchors); err != nil {
		t.Fatal(err)
	}
	got, err := s.SyncMap(ctx, video, file)
	want := []state.Anchor{anchors[1], anchors[0], anchors[2]}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("map = %+v, %v\nwant %+v", got, err, want)
	}

	// Replacing is atomic: a bad anchor leaves the old map.
	if err := s.SetSyncMap(ctx, video, file, []state.Anchor{{At: 0, Mode: state.Hold}, {At: time.Second, Mode: "wobble"}}); err == nil {
		t.Errorf("bad mode accepted")
	}
	if got, _ := s.SyncMap(ctx, video, file); len(got) != 3 {
		t.Errorf("failed replace changed the map: %+v", got)
	}
	// Duplicate times are rejected.
	if err := s.SetSyncMap(ctx, video, file, []state.Anchor{{At: 0, Mode: state.Hold}, {At: 0, Mode: state.Slide}}); err == nil {
		t.Errorf("duplicate anchor time accepted")
	}
	// Clearing (export bakes the map into the file and clears it).
	if err := s.SetSyncMap(ctx, video, file, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SyncMap(ctx, video, file); len(got) != 0 {
		t.Errorf("not cleared: %+v", got)
	}
}

func TestSubtitleRequests(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	r1, err := s.AddSubtitleRequest(ctx, "tt0113277", "he")
	if err != nil {
		t.Fatal(err)
	}
	c.set(t0.Add(time.Second))
	r2, _ := s.AddSubtitleRequest(ctx, "tt0903747-s01e01", "en")
	want1 := state.SubtitleRequest{ID: r1.ID, VideoID: "tt0113277", Language: "he", Status: state.RequestQueued, RequestedAt: t0, UpdatedAt: t0}
	if r1 != want1 {
		t.Errorf("request = %+v", r1)
	}

	c.set(t0.Add(time.Minute))
	if err := s.UpdateSubtitleRequest(ctx, r1.ID, state.RequestDone, "2 candidates added"); err != nil {
		t.Fatal(err)
	}
	queued, _ := s.SubtitleRequests(ctx, state.RequestQueued)
	if len(queued) != 1 || queued[0].ID != r2.ID {
		t.Errorf("queued = %+v", queued)
	}
	done, _ := s.SubtitleRequests(ctx, state.RequestDone)
	if len(done) != 1 || done[0].Message != "2 candidates added" || done[0].UpdatedAt != t0.Add(time.Minute) || done[0].RequestedAt != t0 {
		t.Errorf("done = %+v", done)
	}
	if err := s.UpdateSubtitleRequest(ctx, r2.ID, "lost", ""); err == nil {
		t.Errorf("bad status accepted")
	}
	if err := s.UpdateSubtitleRequest(ctx, 999, state.RequestDone, ""); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("missing request: %v", err)
	}
}

func TestMetadataLang(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#e50914", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if p.MetadataLang != "" {
		t.Errorf("new profile: %q", p.MetadataLang)
	}
	if err := s.SetMetadataLang(ctx, p.ID, "he"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.MetadataLang != "he" {
		t.Errorf("after setting: %q", got.MetadataLang)
	}
	if err := s.SetMetadataLang(ctx, 999, "he"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
	if err := s.RecordLookup(ctx, state.Lookup{ItemID: "tt1", Kind: state.LookupPoster, Language: "xx"}); err != nil {
		t.Errorf("a poster lookup: %v", err)
	}
}

func TestLookups(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	if _, err := s.LastLookup(ctx, "tt0113277", state.LookupSubtitles, "he"); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("no lookup yet: %v", err)
	}
	if err := s.RecordLookup(ctx, state.Lookup{ItemID: "tt0113277", Kind: state.LookupSubtitles, Language: "he"}); err != nil {
		t.Fatal(err)
	}
	later := t0.Add(48 * time.Hour)
	if err := s.RecordLookup(ctx, state.Lookup{ItemID: "tt0113277", Kind: state.LookupText, Language: "he", Found: true, At: later}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LastLookup(ctx, "tt0113277", state.LookupSubtitles, "he")
	want := state.Lookup{ItemID: "tt0113277", Kind: state.LookupSubtitles, Language: "he", At: t0}
	if err != nil || got != want {
		t.Errorf("subtitles = %+v, %v; want %+v (At defaults to now)", got, err, want)
	}
	c.set(later)
	if err := s.RecordLookup(ctx, state.Lookup{ItemID: "tt0113277", Kind: state.LookupSubtitles, Language: "he", Found: true}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.LastLookup(ctx, "tt0113277", state.LookupSubtitles, "he")
	if !got.Found || got.At != later {
		t.Errorf("after a second search = %+v; want it replaced", got)
	}
	if got, _ := s.LastLookup(ctx, "tt0113277", state.LookupText, "he"); !got.Found || got.At != later {
		t.Errorf("text = %+v", got)
	}
	if err := s.RecordLookup(ctx, state.Lookup{ItemID: "x", Kind: "posters", Language: "he"}); err == nil {
		t.Errorf("bad kind accepted")
	}
}

func TestEncodeOrder(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	if got, err := s.EncodeOrder(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty queue: %v %v", got, err)
	}
	for _, order := range [][]string{{"tt2", "tt1", "tt0903747-s01e04"}, {"tt1"}} {
		if err := s.SetEncodeOrder(ctx, order); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.EncodeOrder(ctx); !reflect.DeepEqual(got, order) {
			t.Errorf("order = %v, want %v", got, order)
		}
	}
	if err := s.SetEncodeOrder(ctx, []string{"tt1", "tt1"}); err == nil {
		t.Error("a video listed twice was accepted")
	}
	if got, _ := s.EncodeOrder(ctx); !reflect.DeepEqual(got, []string{"tt1"}) {
		t.Errorf("a failed save changed the order: %v", got)
	}
}

func TestReserveDownload(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()

	for i := range 3 {
		if ok, err := s.ReserveDownload(ctx, "user1", 3); err != nil || !ok {
			t.Fatalf("download %d: %v, %v", i+1, ok, err)
		}
	}
	if ok, err := s.ReserveDownload(ctx, "user1", 3); err != nil || ok {
		t.Errorf("over quota: %v, %v", ok, err)
	}
	if ok, _ := s.ReserveDownload(ctx, "user2", 0); ok {
		t.Errorf("zero limit allowed a download")
	}
	if ok, _ := s.ReserveDownload(ctx, "user2", 5); !ok {
		t.Errorf("second account refused")
	}
	if got, _ := s.UsageToday(ctx); !reflect.DeepEqual(got, map[string]int{"user1": 3, "user2": 1}) {
		t.Errorf("usage = %v", got)
	}

	// A new UTC day resets the count.
	c.set(time.Date(2026, 11, 23, 0, 0, 1, 0, time.UTC))
	if got, _ := s.UsageToday(ctx); len(got) != 0 {
		t.Errorf("usage on a new day = %v", got)
	}
	if ok, _ := s.ReserveDownload(ctx, "user1", 3); !ok {
		t.Errorf("new day refused")
	}
}

// TestReserveDownloadConcurrent races separate connections (like the CLI
// and the server) for the last downloads of an account.
func TestReserveDownloadConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	c := newClock(t0)
	const limit, workers, tries = 7, 4, 5
	stores := make([]*Store, workers)
	for i := range stores {
		stores[i] = openAt(t, path, c)
	}
	var granted atomic.Int64
	var wg sync.WaitGroup
	for _, s := range stores {
		wg.Go(func() {
			for range tries {
				ok, err := s.ReserveDownload(context.Background(), "user1", limit)
				if err != nil {
					t.Error(err)
					return
				}
				if ok {
					granted.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if granted.Load() != limit {
		t.Errorf("granted %d downloads, limit %d", granted.Load(), limit)
	}
	if got, _ := stores[0].UsageToday(context.Background()); got["user1"] != limit {
		t.Errorf("usage = %v", got)
	}
}

// TestStatePersists reopens the database, as after a server restart.
func TestStatePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	c := newClock(t0)
	ctx := context.Background()

	s, err := Open(ctx, path, Options{Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)
	_ = s.SaveProgress(ctx, state.Progress{ProfileID: p.ID, VideoID: "tt0113277", Position: time.Minute, Duration: time.Hour})
	_ = s.SetSyncMap(ctx, "tt0113277", "subs/he.vtt", []state.Anchor{{At: 0, Offset: time.Second, Mode: state.Hold}})
	_, _ = s.ReserveDownload(ctx, "user1", 5)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := openAt(t, path, c)
	if got, err := s2.Progress(ctx, p.ID, "tt0113277"); err != nil || got.Position != time.Minute {
		t.Errorf("progress after reopen: %+v, %v", got, err)
	}
	if got, _ := s2.SyncMap(ctx, "tt0113277", "subs/he.vtt"); len(got) != 1 || got[0].Offset != time.Second {
		t.Errorf("sync map after reopen: %+v", got)
	}
	if got, _ := s2.UsageToday(ctx); got["user1"] != 1 {
		t.Errorf("usage after reopen: %v", got)
	}
	if ps, _ := s2.Profiles(ctx); len(ps) != 2 {
		t.Errorf("profiles after reopen: %+v (guest seeded twice?)", ps)
	}
}

func TestUILang(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#e50914", "", true)
	if err != nil || p.UILang != "" {
		t.Fatalf("new profile: %q %v", p.UILang, err)
	}
	if err := s.SetUILang(ctx, p.ID, "he"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.UILang != "he" || got.MetadataLang != "" {
		t.Errorf("after setting: %+v", got)
	}
	if err := s.SetUILang(ctx, 999, "he"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestTheme(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil || p.Theme != "" {
		t.Fatalf("new profile: %q %v", p.Theme, err)
	}
	if err := s.SetTheme(ctx, p.ID, "candy"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.Theme != "candy" || got.UILang != "" || got.Color != "#7FB7E8" {
		t.Errorf("after setting: %+v", got)
	}
	if err := s.SetTheme(ctx, p.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.Theme != "" {
		t.Errorf("back to the colour's: %+v", got)
	}
	if err := s.SetTheme(ctx, 999, "candy"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestUIZoom(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil || p.UIZoom != 100 {
		t.Fatalf("new profile: %d %v", p.UIZoom, err)
	}
	if err := s.SetUIZoom(ctx, p.ID, 175); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.UIZoom != 175 || got.Theme != "" {
		t.Errorf("after setting: %+v", got)
	}
	for _, bad := range []int{state.ZoomMin - 1, state.ZoomMax + 1} {
		if err := s.SetUIZoom(ctx, p.ID, bad); err == nil {
			t.Errorf("%d%%: accepted", bad)
		}
	}
	if err := s.SetUIZoom(ctx, 999, 120); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestHomeSeed(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil || p.HomeSeed != 0 {
		t.Fatalf("new profile: %d %v", p.HomeSeed, err)
	}
	if err := s.SetHomeSeed(ctx, p.ID, 1<<62+7); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.HomeSeed != 1<<62+7 || got.UIZoom != 100 {
		t.Errorf("after setting: %+v", got)
	}
	if err := s.SetHomeSeed(ctx, 999, 1); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestKeyboard(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil || p.Keyboard != "" {
		t.Fatalf("new profile: %q %v", p.Keyboard, err)
	}
	if err := s.SetKeyboard(ctx, p.ID, "auto"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.Keyboard != "auto" || got.UIZoom != 100 {
		t.Errorf("after setting: %+v", got)
	}
	if err := s.SetKeyboard(ctx, 999, "auto"); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestForgetVideo(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tt1", "tt2"} {
		if err := s.SaveProgress(ctx, state.Progress{ProfileID: p.ID, VideoID: id, Position: time.Minute, Duration: time.Hour}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAudioChoice(ctx, p.ID, id, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddSubtitleRequest(ctx, id, "he"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetEncodeOrder(ctx, []string{"tt2", "tt1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetVideo(ctx, "tt1"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Progress(ctx, p.ID, "tt1"); err == nil && got.Position != 0 {
		t.Errorf("tt1's progress kept: %+v", got)
	}
	if got, _ := s.Progress(ctx, p.ID, "tt2"); got.Position != time.Minute {
		t.Errorf("tt2's progress lost: %+v", got)
	}
	if got, _ := s.AudioChoice(ctx, p.ID, "tt1"); got != 0 {
		t.Errorf("tt1's audio choice kept: %d", got)
	}
	reqs, _ := s.SubtitleRequests(ctx, state.RequestQueued)
	if len(reqs) != 1 || reqs[0].VideoID != "tt2" {
		t.Errorf("requests: %+v", reqs)
	}
	if got, _ := s.EncodeOrder(ctx); !reflect.DeepEqual(got, []string{"tt2"}) {
		t.Errorf("encode order: %v", got)
	}
}

func TestJourneyRuns(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if runs, err := s.JourneyRuns(ctx, p.ID); err != nil || len(runs) != 0 {
		t.Fatalf("new profile: %v %v", runs, err)
	}
	at, err := s.StartJourney(ctx, p.ID, "director-nm0000233")
	if err != nil || !at.Equal(t0) {
		t.Fatalf("start: %v %v", at, err)
	}
	c.set(t0.Add(time.Hour))
	if _, err := s.StartJourney(ctx, p.ID, "era-1990-crime"); err != nil {
		t.Fatal(err)
	}
	// Start again: a new start time, still one run.
	c.set(t0.Add(2 * time.Hour))
	if again, _ := s.StartJourney(ctx, p.ID, "director-nm0000233"); !again.Equal(t0.Add(2 * time.Hour)) {
		t.Errorf("start again: %v", again)
	}
	runs, err := s.JourneyRuns(ctx, p.ID)
	if err != nil || len(runs) != 2 || !runs["director-nm0000233"].Equal(t0.Add(2*time.Hour)) || !runs["era-1990-crime"].Equal(t0.Add(time.Hour)) {
		t.Errorf("runs: %v %v", runs, err)
	}
	if err := s.LeaveJourney(ctx, p.ID, "era-1990-crime"); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveJourney(ctx, p.ID, "never-started"); err != nil {
		t.Errorf("leave one never started: %v", err)
	}
	if runs, _ := s.JourneyRuns(ctx, p.ID); len(runs) != 1 {
		t.Errorf("after leaving: %v", runs)
	}
	// Another profile's are its own.
	if runs, _ := s.JourneyRuns(ctx, p.ID+1); len(runs) != 0 {
		t.Errorf("another profile: %v", runs)
	}
}

func TestRatings(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil {
		t.Fatal(err)
	}
	q, err := s.CreateProfile(ctx, "Noa", "#E87F7F", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Ratings(ctx, p.ID); err != nil || len(got) != 0 {
		t.Fatalf("new profile: %v %v", got, err)
	}
	for _, bad := range []int{0, 11, -1} {
		if err := s.SetRating(ctx, p.ID, "tt0133093", bad); err == nil {
			t.Errorf("rating %d: no error", bad)
		}
	}
	if err := s.SetRating(ctx, p.ID, "tt0133093", 8); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRating(ctx, p.ID, "tt0903747-s01e04", 10); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRating(ctx, q.ID, "tt0133093", 3); err != nil {
		t.Fatal(err)
	}
	// Rating again replaces it, with the new time.
	c.set(t0.Add(time.Hour))
	if err := s.SetRating(ctx, p.ID, "tt0133093", 9); err != nil {
		t.Fatal(err)
	}
	got, err := s.Ratings(ctx, p.ID)
	if err != nil || len(got) != 2 || got["tt0133093"].Rating != 9 || !got["tt0133093"].At.Equal(t0.Add(time.Hour)) || got["tt0903747-s01e04"].Rating != 10 {
		t.Fatalf("ratings: %+v %v", got, err)
	}
	if other, _ := s.Ratings(ctx, q.ID); len(other) != 1 || other["tt0133093"].Rating != 3 {
		t.Errorf("another profile's are its own: %+v", other)
	}
	for range 2 { // clearing twice is no error
		if err := s.ClearRating(ctx, p.ID, "tt0133093"); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Ratings(ctx, p.ID); len(got) != 1 {
		t.Errorf("after clearing: %+v", got)
	}
}

func TestWatchLater(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#7FB7E8", "", true)
	if err != nil {
		t.Fatal(err)
	}
	q, err := s.CreateProfile(ctx, "Noa", "#E87F7F", "", true)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(items []state.LaterItem) string {
		var out []string
		for _, it := range items {
			out = append(out, it.TitleID)
		}
		return strings.Join(out, " ")
	}
	if got, err := s.Later(ctx, p.ID); err != nil || len(got) != 0 {
		t.Fatalf("new profile: %v %v", got, err)
	}
	for i, id := range []string{"tt0113277", "tt0903747", "tt0133093"} {
		c.set(t0.Add(time.Duration(i) * time.Hour))
		if err := s.AddLater(ctx, p.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	// Adding again keeps its place and time.
	c.set(t0.Add(5 * time.Hour))
	if err := s.AddLater(ctx, p.ID, "tt0113277"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddLater(ctx, q.ID, "tt0113277"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Later(ctx, p.ID)
	if err != nil || ids(got) != "tt0133093 tt0903747 tt0113277" || !got[2].At.Equal(t0) {
		t.Fatalf("latest first: %+v %v", got, err)
	}
	for range 2 { // removing twice is no error
		if err := s.RemoveLater(ctx, p.ID, "tt0903747"); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Later(ctx, p.ID); ids(got) != "tt0133093 tt0113277" {
		t.Errorf("after removing: %+v", got)
	}
	if other, _ := s.Later(ctx, q.ID); ids(other) != "tt0113277" {
		t.Errorf("another profile's are its own: %+v", other)
	}
}

func TestUnwanted(t *testing.T) {
	s, c := newStore(t)
	ctx := context.Background()
	if err := s.SetUnwanted(ctx, "tt0140352"); err != nil {
		t.Fatal(err)
	}
	c.set(t0.Add(time.Hour))
	// Again keeps the first time; a second title.
	for _, id := range []string{"tt0140352", "tmdb-50001"} {
		if err := s.SetUnwanted(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.UnwantedTitles(ctx)
	if err != nil || len(got) != 2 || !got["tt0140352"].Equal(t0) || !got["tmdb-50001"].Equal(t0.Add(time.Hour)) {
		t.Fatalf("unwanted: %v %v", got, err)
	}
	for range 2 { // wanting again twice is no error
		if err := s.WantAgain(ctx, "tt0140352"); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.UnwantedTitles(ctx); len(got) != 1 || got["tmdb-50001"].IsZero() {
		t.Errorf("after want again: %v", got)
	}
}

// TestUIZoomMigration: the three named sizes of before become zooms.
func TestUIZoomMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	ms, err := sqlitedb.Migrations(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sqlitedb.Migrate(ctx, db, ms[:20]); err != nil { // before ui_zoom
		t.Fatal(err)
	}
	for _, p := range [][2]string{{"Small", "small"}, {"Large", "large"}, {"Normal", "normal"}, {"Unset", ""}} {
		if _, err := db.ExecContext(ctx, `INSERT INTO profiles (name, ui_size, created_at) VALUES (?, ?, 0)`, p[0], p[1]); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := openAt(t, path, newClock(t0))
	ps, err := s.Profiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"Guest": 100, "Small": 90, "Large": 125, "Normal": 100, "Unset": 100}
	for _, p := range ps {
		if p.UIZoom != want[p.Name] {
			t.Errorf("%s: %d%%, want %d%%", p.Name, p.UIZoom, want[p.Name])
		}
	}
}

// TestProgramme: a plan replaces what was to come and keeps what was.
func TestProgramme(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	row := func(n, place int, theme string) state.ProgrammeRow {
		return state.ProgrammeRow{From: day(n), Place: place, Theme: theme, Name: map[string]string{"en": theme, "he": "שם"}, Line: map[string]string{"en": "why"}, Titles: []string{"tt2", "tt1"}}
	}
	first := []state.ProgrammeRow{row(10, 0, "heist"), row(10, 1, "space"), row(17, 0, "war")}
	if err := s.PlanProgramme(ctx, day(10), first); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Programme(ctx); err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := s.PlanProgramme(ctx, day(16), []state.ProgrammeRow{row(17, 0, "laugh"), row(24, 1, "epic")}); err != nil {
		t.Fatal(err)
	}
	want := []state.ProgrammeRow{first[0], first[1], row(17, 0, "laugh"), row(24, 1, "epic")}
	if got, err := s.Programme(ctx); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("planned again: %+v %v", got, err)
	}
}

// TestSimpleMode: a profile starts in simple mode; what is not for the
// house is kept until let back in.
func TestSimpleMode(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	p, err := s.CreateProfile(ctx, "Dana", "#3366ff", "", true)
	if err != nil || p.Mode != "" {
		t.Fatalf("new profile: %+v %v", p, err)
	}
	if err := s.SetMode(ctx, p.ID, "advanced"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Profile(ctx, p.ID); got.Mode != "advanced" {
		t.Errorf("mode %q", got.Mode)
	}
	if err := s.SetMode(ctx, 999, ""); !errors.Is(err, state.ErrNotFound) {
		t.Errorf("no profile: %v", err)
	}
	for _, out := range []bool{true, true} { // again is no error
		if err := s.SetNotForUs(ctx, "tt1", out); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.NotForUs(ctx); err != nil || len(got) != 1 || !got["tt1"] {
		t.Errorf("not for us: %v %v", got, err)
	}
	if err := s.SetNotForUs(ctx, "tt1", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.NotForUs(ctx); len(got) != 0 {
		t.Errorf("after letting back in: %v", got)
	}
}
