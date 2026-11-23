package subscore

import (
	"strings"
	"testing"
)

var heat = Video{ReleaseName: "Heat.1995.1080p.BluRay.x264-AMIABLE", FPS: 23.976, DurationMS: 10_237_000}

func cand(file, release string, fps float64, downloads int, lastMS int64) Candidate {
	return Candidate{File: file, Language: "he", Source: "opensubtitles", ReleaseName: release, FPS: fps, Downloads: downloads, LastCueMS: lastMS}
}

func files(r []Ranked) []string {
	var out []string
	for _, x := range r {
		out = append(out, x.File)
	}
	return out
}

func TestHashMatchWins(t *testing.T) {
	perfect := cand("perfect", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 90000, 10_100_000)
	hashed := cand("hashed", "Heat.DVDRip.XviD", 25, 3, 5_000_000) // bad on every other count
	hashed.HashMatch = true
	got := Rules{}.Rank(heat, []Candidate{perfect, hashed})
	if got[0].File != "hashed" || got[0].Score != 1 || got[0].Reason != "matches the source file's hash" {
		t.Errorf("got %+v", got)
	}
	if got[1].Score >= 1 {
		t.Errorf("no hash match reached %.3f", got[1].Score)
	}
}

func TestRanking(t *testing.T) {
	full := int64(10_100_000)
	tests := []struct {
		name  string
		cands []Candidate
		want  []string
	}{
		{"same release group first", []Candidate{
			cand("other-group", "Heat.1995.1080p.BluRay.x264-SPARKS", 23.976, 5000, full),
			cand("same-group", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 5000, full),
			cand("web", "Heat.1995.1080p.WEB-DL.DD5.1.H264-FGT", 23.976, 5000, full),
		}, []string{"same-group", "other-group", "web"}},
		{"wrong frame rate loses", []Candidate{
			cand("pal", "Heat.1995.1080p.BluRay.x264-AMIABLE", 25, 5000, full),
			cand("film", "Heat.1995.720p.BluRay.x264-AMIABLE", 23.976, 5000, full),
		}, []string{"film", "pal"}},
		{"a partial track loses", []Candidate{
			cand("forced", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 5000, 3_000_000),
			cand("full", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 5000, full),
		}, []string{"full", "forced"}},
		{"another cut loses", []Candidate{
			cand("extended", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 5000, heat.DurationMS+20*60_000),
			cand("theatrical", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 5000, full),
		}, []string{"theatrical", "extended"}},
		{"popularity breaks a tie", []Candidate{
			cand("few", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 10, full),
			cand("many", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 40000, full),
		}, []string{"many", "few"}},
		{"embedded beats a guess", []Candidate{
			cand("downloaded", "Heat.1995.720p.HDTV", 0, 100, 0),
			{File: "embedded", Language: "he", Source: "embedded", LastCueMS: full},
		}, []string{"embedded", "downloaded"}},
		{"equal scores: by file", []Candidate{
			cand("b", "", 0, 0, 0),
			cand("a", "", 0, 0, 0),
		}, []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Rules{}.Rank(heat, tt.cands)
			if strings.Join(files(got), ",") != strings.Join(tt.want, ",") {
				for _, r := range got {
					t.Logf("%s %.3f %s", r.File, r.Score, r.Reason)
				}
				t.Errorf("order %v, want %v", files(got), tt.want)
			}
			for _, r := range got {
				if r.Score < 0 || r.Score > 1 || r.Reason == "" {
					t.Errorf("%s: score %.3f, reason %q", r.File, r.Score, r.Reason)
				}
			}
		})
	}
}

func TestReasons(t *testing.T) {
	got := Rules{}.Rank(heat, []Candidate{
		cand("pal", "Heat.1995.1080p.BluRay.x264-AMIABLE", 25, 1, heat.DurationMS+10*60_000),
		cand("short", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 1, 5_000_000),
	})
	for _, r := range got {
		var want []string
		switch r.File {
		case "pal":
			want = []string{"release 100% alike", "made for 25 fps, the video is 24", "runs 10 min past the end"}
		case "short":
			want = []string{"same frame rate", "ends at 49% of the video"}
		}
		for _, w := range want {
			if !strings.Contains(r.Reason, w) {
				t.Errorf("%s: reason %q lacks %q", r.File, r.Reason, w)
			}
		}
	}
}

func TestBest(t *testing.T) {
	en := cand("en1", "Heat.1995.1080p.BluRay.x264-AMIABLE", 23.976, 1, 10_100_000)
	en.Language = "en"
	ranked := Rules{}.Rank(heat, []Candidate{cand("he1", "x", 25, 1, 1000), en})
	if b, ok := Best(ranked, "he"); !ok || b.File != "he1" {
		t.Errorf("Best(he) = %+v, %v", b, ok)
	}
	if b, ok := Best(ranked, "en"); !ok || b.File != "en1" {
		t.Errorf("Best(en) = %+v, %v", b, ok)
	}
	if _, ok := Best(ranked, "fr"); ok {
		t.Error("Best(fr) found something")
	}
	if got := (Rules{}).Rank(heat, nil); len(got) != 0 {
		t.Errorf("Rank(nil) = %v", got)
	}
}

func TestReleaseSimilarity(t *testing.T) {
	tests := []struct {
		a, b     string
		min, max float64
	}{
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "Heat.1995.1080p.BluRay.x264-AMIABLE.srt", 1, 1},
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "heat.1995.720p.bluray.x264-amiable", 0.9, 0.95},
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "Heat.1995.1080p.BluRay.x264-SPARKS", 0.4, 0.5},
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "Heat 1995 BluRay", 0.6, 0.8},
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "Casino.1995.DVDRip", 0.1, 0.4},
		{"", "Heat", 0, 0},
	}
	for _, tt := range tests {
		if got := ReleaseSimilarity(tt.a, tt.b); got < tt.min || got > tt.max {
			t.Errorf("ReleaseSimilarity(%q, %q) = %.3f, want %.2f-%.2f", tt.a, tt.b, got, tt.min, tt.max)
		}
	}
}

func TestDurationFit(t *testing.T) {
	dur := int64(6_000_000)
	for _, tt := range []struct {
		last int64
		want float64
	}{
		{6_000_000, 1}, {5_200_000, 1}, {6_020_000, 1}, // ends in the last 15%, or just after
		{3_600_000, 0}, {4_350_000, 0.5}, // 60% → 0, 72.5% → half way
		{6_000_000 + 105_000, 0.5}, {6_000_000 + 200_000, 0}, // past the end
	} {
		if got := durationFit(tt.last, dur); absf(got-tt.want) > 0.01 {
			t.Errorf("durationFit(%d) = %.3f, want %.2f", tt.last, got, tt.want)
		}
	}
}

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
