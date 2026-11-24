package ingest

import (
	"slices"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

func TestLanguageFromName(t *testing.T) {
	rel := "Heat.1995.1080p.BluRay.x264-AMIABLE"
	for path, want := range map[string]string{
		"raw/Heat/" + rel + ".he.srt":        "he",
		"raw/Heat/" + rel + ".heb.srt":       "he",
		"raw/Heat/" + rel + ".Hebrew.srt":    "he",
		"raw/Heat/" + rel + ".en.forced.srt": "en",
		"raw/Heat/Subs/2_English.srt":        "en",
		"raw/Heat/" + rel + ".srt":           "",
		"raw/Heat/" + rel + ".x264.srt":      "",
	} {
		if got := languageFromName(path, rel); got != want {
			t.Errorf("languageFromName(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestPicks(t *testing.T) {
	r := func(id, l string, hash bool) provider.SubtitleResult {
		return provider.SubtitleResult{ID: id, Language: l, HashMatch: hash}
	}
	found := []provider.SubtitleResult{r("1", "he", false), r("2", "en", false), r("3", "he", false), r("4", "he", true), r("5", "he", false)}
	ids := func(rs []provider.SubtitleResult) []string {
		var out []string
		for _, x := range rs {
			out = append(out, x.ID)
		}
		return out
	}
	if got := ids(picks(found, "he")); !slices.Equal(got, []string{"4"}) {
		t.Errorf("he: %v (a hash match alone)", got)
	}
	if got := ids(picks(found, "en")); !slices.Equal(got, []string{"2"}) {
		t.Errorf("en: %v", got)
	}
	if got := ids(picks(found[:3], "he")); !slices.Equal(got, []string{"1", "3"}) {
		t.Errorf("he without a hash match: %v (the two best)", got)
	}
}

func TestOKIDs(t *testing.T) {
	j := &job.Job{Source: job.Source{OSHash: "8e245d9679d31e12"}}
	m := &job.Match{Kind: meta.KindMovie, Title: "Home Video"}
	fillOKID(m, j)
	if m.ID != "ok-8e245d9679d31e12" {
		t.Errorf("movie: %s", m.ID)
	}
	// Episodes of one unknown series share an id, whatever the file.
	a := &job.Match{Kind: meta.KindSeries, Title: "Family Trip"}
	b := &job.Match{Kind: meta.KindSeries, Title: "family trip"}
	fillOKID(a, j)
	fillOKID(b, &job.Job{Source: job.Source{OSHash: "0000000000000001"}})
	if a.ID != b.ID || !ids.IsOK(a.ID) {
		t.Errorf("series: %s vs %s", a.ID, b.ID)
	}
	// People without an IMDb id: stable, from the TMDB id.
	if p := personID(meta.IDs{TMDB: 66633}, "Vince Gilligan"); p != personID(meta.IDs{TMDB: 66633}, "V. Gilligan") || !ids.IsOK(p) {
		t.Errorf("person: %s", p)
	}
	if p := personID(meta.IDs{IMDb: "nm0000134", TMDB: 380}, ""); p != "nm0000134" {
		t.Errorf("person with IMDb: %s", p)
	}
}

func TestSlugFor(t *testing.T) {
	tests := []struct {
		t    meta.TitleInfo
		want string
	}{
		{meta.TitleInfo{ID: "tt0113277", Year: 1995, Text: map[string]meta.Text{"en": {Title: "Heat"}, "he": {Title: "היט"}}}, "heat-1995-tt0113277"},
		{meta.TitleInfo{ID: "tt0113277", Year: 1995, OriginalTitle: "Heat", Text: map[string]meta.Text{"he": {Title: "היט"}}}, "heat-1995-tt0113277"},
		{meta.TitleInfo{ID: "ok-8e245d9679d31e12", Text: map[string]meta.Text{"he": {Title: "סרט ביתי"}}}, "ok-8e245d9679d31e12"},
		{meta.TitleInfo{ID: "ok-8e245d9679d31e12", Year: 2019, Text: map[string]meta.Text{"he": {Title: "סרט"}}}, "2019-ok-8e245d9679d31e12"},
	}
	for _, tt := range tests {
		got := slugFor(&tt.t)
		if got != tt.want {
			t.Errorf("slugFor(%+v) = %q, want %q", tt.t.Text, got, tt.want)
		}
		if !strings.HasSuffix(got, tt.t.ID) {
			t.Errorf("%q does not end with the id", got)
		}
	}
}

func TestResultsWorst(t *testing.T) {
	r := Results{{Status: StatusDone}, {Status: StatusNeedsHuman}, {Status: StatusSkipped}}
	if r.Worst() != StatusNeedsHuman || r.Summary() != "1 done, 1 skipped, 1 needs-human" {
		t.Errorf("%s, %s", r.Worst(), r.Summary())
	}
	if (append(r, Outcome{Status: StatusFailed})).Worst() != StatusFailed {
		t.Error("failed is worst")
	}
	if (Results{}).Summary() != "nothing to do" {
		t.Error("empty summary")
	}
}

func TestEpisodeAnswer(t *testing.T) {
	for in, want := range map[string][2]int{"4": {1, 4}, "s01e04": {1, 4}, "S2E10": {2, 10}, "1x04": {1, 4}, " s01 e04 ": {1, 4}} {
		s, e, ok := episodeAnswer(in)
		if !ok || s != want[0] || e != want[1] {
			t.Errorf("%q: %d %d %v", in, s, e, ok)
		}
	}
	for _, in := range []string{"", "nope", "0", "s01", "e04x"} {
		if _, _, ok := episodeAnswer(in); ok {
			t.Errorf("%q read as an episode", in)
		}
	}
}
