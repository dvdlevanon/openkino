package meta

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var added = time.Date(2026, 11, 22, 21, 30, 0, 0, time.UTC)

func heatVideo() *Video {
	return &Video{
		File: "video.mp4",
		Source: &Source{
			FileName:    "Heat.1995.1080p.BluRay.x264-GROUP.mkv",
			ReleaseName: "Heat.1995.1080p.BluRay.x264-GROUP",
			SizeBytes:   12_884_901_888,
			OSHash:      "8e245d9679d31e12",
		},
		Probe: &Probe{
			Container:  "mp4",
			DurationMS: 10_237_000,
			SizeBytes:  6_442_450_944,
			Video:      VideoStream{Codec: "av1", Width: 1920, Height: 800, BitDepth: 10, HDR: SDR, FPS: 23.976},
			Audio: []AudioStream{
				{Index: 0, Codec: "aac", Language: "en", Label: "English 5.1", Channels: 6},
				{Index: 1, Codec: "aac", Language: "he", Channels: 2},
			},
		},
		Subtitles: []Subtitle{
			{
				File: "subs/he.opensubtitles-101.vtt", Language: "he", Source: SourceOpenSubtitles, SourceID: "101",
				ReleaseName: "Heat.1995.1080p.BluRay.x264-GROUP", FPS: 23.976, Downloads: 5120,
				HashMatch: true, Score: 1, Reason: "file hash match",
			},
			{File: "subs/en.embedded-2.vtt", Language: "en", Source: SourceEmbedded, SourceID: "2", Score: 0.8, Reason: "from the source file"},
		},
	}
}

func heat() *Movie {
	return &Movie{
		TitleInfo: TitleInfo{
			ID:               "tt0113277",
			IDs:              IDs{IMDb: "tt0113277", TMDB: 949},
			Slug:             "heat-1995-tt0113277",
			OriginalTitle:    "Heat",
			OriginalLanguage: "en",
			Year:             1995,
			RuntimeMin:       170,
			Text: map[string]Text{
				"en": {Title: "Heat", Overview: "Obsessive master thief Neil McCauley leads a crew & a heist.", Tagline: "A Los Angeles crime saga"},
				"he": {Title: "היט"},
			},
			Genres: []Genre{{ID: "crime", Name: "Crime"}, {ID: "drama", Name: "Drama"}},
			Credits: []Credit{
				{Person: "nm0000199", Name: "Al Pacino", Role: RoleActor, Character: "Lt. Vincent Hanna", Order: 0},
				{Person: "nm0000134", Name: "Robert De Niro", Role: RoleActor, Character: "Neil McCauley", Order: 1},
				{Person: "nm0000520", Name: "Michael Mann", Role: RoleDirector},
				{Person: "nm0000520", Name: "Michael Mann", Role: RoleWriter},
			},
			Companies: []CompanyRef{{ID: "tmdb-508", Name: "Regency Enterprises"}},
			Poster:    "poster.jpg",
			Backdrop:  "backdrop.jpg",
			AddedAt:   added,
		},
		Video: heatVideo(),
	}
}

func breakingBad() *Series {
	return &Series{TitleInfo: TitleInfo{
		ID:      "tt0903747",
		IDs:     IDs{TMDB: 1396},
		Slug:    "breaking-bad-2008-tt0903747",
		Year:    2008,
		Text:    map[string]Text{"en": {Title: "Breaking Bad"}},
		Genres:  []Genre{{ID: "drama", Name: "Drama"}},
		Poster:  "poster.jpg",
		AddedAt: added,
	}}
}

func episode() *Episode {
	v := heatVideo()
	v.Subtitles = nil
	return &Episode{
		ID:         "tt0903747-s01e04",
		SeriesID:   "tt0903747",
		Season:     1,
		Number:     4,
		IDs:        IDs{IMDb: "tt1054726", TMDB: 62088},
		Text:       map[string]Text{"en": {Title: "Cancer Man", Overview: "Walt tells the rest of his family."}},
		RuntimeMin: 48,
		Still:      "still.jpg",
		AddedAt:    added,
		Video:      v,
	}
}

func person() *Person {
	return &Person{
		ID:          "nm0000134",
		IDs:         IDs{IMDb: "nm0000134", TMDB: 380},
		Name:        "Robert De Niro",
		AlsoKnownAs: []string{"רוברט דה נירו"},
		Bio:         map[string]string{"en": "Robert Anthony De Niro is an American actor."},
		Photo:       "photo.jpg",
	}
}

func company() *Company {
	return &Company{ID: "tmdb-508", IDs: IDs{TMDB: 508}, Name: "Regency Enterprises", Logo: "logo.png"}
}

// okMovie has no IMDb id of its own; one turned up later.
func okMovie() *Movie {
	return &Movie{TitleInfo: TitleInfo{
		ID:   "ok-8e245d9679d31e12",
		IDs:  IDs{IMDb: "tt0113277"},
		Slug: "home-video-ok-8e245d9679d31e12",
		Text: map[string]Text{"he": {Title: "סרט ביתי"}},
	}}
}

var golden = []struct {
	file string
	doc  func() Doc
}{
	{"movie.json", func() Doc { return heat() }},
	{"series.json", func() Doc { return breakingBad() }},
	{"episode.json", func() Doc { return episode() }},
	{"person.json", func() Doc { return person() }},
	{"company.json", func() Doc { return company() }},
	{"ok-movie.json", func() Doc { return okMovie() }},
}

func TestRoundTrip(t *testing.T) {
	for _, g := range golden {
		t.Run(g.file, func(t *testing.T) {
			want := g.doc()
			data, err := Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Unmarshal(data)
			if err != nil {
				t.Fatalf("%v\n%s", err, data)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("round trip changed the document:\n got %+v\nwant %+v", got, want)
			}
			again, err := Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again, data) {
				t.Errorf("re-encoding gave different bytes:\n%s\n%s", data, again)
			}
		})
	}
}

// TestGoldenV1 pins the version 1 format: these files must keep loading,
// and keep encoding to the same bytes. Never edit them; a format change
// that breaks this test needs a new Version and an upgrade path.
func TestGoldenV1(t *testing.T) {
	for _, g := range golden {
		t.Run(g.file, func(t *testing.T) {
			path := filepath.Join("testdata", "v1", g.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			want := g.doc()
			want.header().Schema, want.header().Kind = 1, want.kind()
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Load(%s):\n got %+v\nwant %+v", path, got, want)
			}
			out, err := Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out, data) {
				t.Errorf("Marshal differs from %s:\n%s", path, out)
			}
		})
	}
}

func TestMarshalFormat(t *testing.T) {
	data, err := Marshal(company())
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema": 1,
  "kind": "company",
  "id": "tmdb-508",
  "ids": {
    "tmdb": 508
  },
  "name": "Regency Enterprises",
  "logo": "logo.png"
}
`
	if string(data) != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}
	// HTML characters stay readable.
	data, err = Marshal(heat())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("crew & a heist")) {
		t.Errorf("& was escaped:\n%s", data)
	}
}

func TestVersions(t *testing.T) {
	tests := []struct {
		name, data, want string
	}{
		{"missing schema", `{"kind":"movie","id":"tt0113277"}`, "schema: missing"},
		{"schema zero", `{"schema":0,"kind":"movie","id":"tt0113277"}`, "schema: must be a version number, got 0"},
		{"schema string", `{"schema":"1","kind":"movie","id":"tt0113277"}`, `schema: must be a version number, got "1"`},
		{"schema fraction", `{"schema":1.5,"kind":"movie","id":"tt0113277"}`, "schema: must be a version number, got 1.5"},
		{"newer", `{"schema":2,"kind":"movie","id":"tt0113277","new_field":true}`, "schema 2 is written by a newer openkino (this one reads up to 1); upgrade openkino"},
		{"missing kind", `{"schema":1,"id":"tt0113277"}`, "kind: missing"},
		{"unknown kind", `{"schema":1,"kind":"album","id":"tt0113277"}`, `kind: unknown kind "album"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Unmarshal([]byte(tt.data))
			if err == nil || err.Error() != tt.want {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
			if tt.name == "newer" && !errors.Is(err, ErrTooNew) {
				t.Errorf("%v is not ErrTooNew", err)
			}
		})
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name, data, want string
	}{
		{"unknown field", `{"schema":1,"kind":"movie","id":"tt0113277","titel":"Heat"}`, `unknown field "titel"`},
		{"wrong type", `{"schema":1,"kind":"movie","id":"tt0113277","video":{"file":"video.mp4","probe":{"video":{"width":"wide"}}}}`, "video.probe.video.width: must be a whole number, got string"},
		{"wrong container", `{"schema":1,"kind":"movie","id":"tt0113277","text":[]}`, "text: must be an object, got array"},
		{"bad time", `{"schema":1,"kind":"movie","id":"tt0113277","added_at":"yesterday"}`, `times must be RFC 3339 like 2026-11-23T10:00:00Z, got "yesterday"`},
		{"syntax", "{\"schema\":1,\n\"kind\":\"movie\",,}", "line 2, column 16: not valid JSON: invalid character ',' looking for beginning of object key string"},
		{"truncated", `{"schema":1,"kind":"movie","id":"tt0113277"`, "line 1, column 43: not valid JSON: unexpected end of JSON input"},
		{"trailing data", `{"schema":1,"kind":"movie","id":"tt0113277"} {}`, "line 1, column 46: not valid JSON: invalid character '{' after top-level value"},
		{"not an object", `[1]`, "document: must be an object, got array"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Unmarshal([]byte(tt.data))
			if err == nil || err.Error() != tt.want {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "meta.") || strings.Contains(err.Error(), "json:") {
				t.Errorf("Go names leak into %q", err)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name  string
		doc   func() Doc
		wants []string
	}{
		{"bad ids", func() Doc {
			m := heat()
			m.ID = "tt123"
			m.IDs.IMDb = "nm0000134"
			m.IDs.TMDB = -1
			return m
		}, []string{`id: "tt123" is not a title id`, `ids.imdb: "nm0000134" is not an IMDb id`, "ids.tmdb: must not be negative, got -1"}},
		{"imdb differs", func() Doc { m := heat(); m.IDs.IMDb = "tt0000001"; return m }, []string{`ids.imdb: "tt0000001" differs from id "tt0113277"`}},
		{"slug", func() Doc { m := heat(); m.Slug = "heat-1995"; return m }, []string{`slug: "heat-1995" must end with the id, -tt0113277`}},
		{"slug chars", func() Doc { m := heat(); m.Slug = "Heat--tt0113277"; return m }, []string{"slug: \"Heat--tt0113277\" must be lower-case letters, digits and single dashes"}},
		{"languages", func() Doc {
			m := heat()
			m.OriginalLanguage = "eng"
			m.Text["heb"] = Text{Title: "x"}
			m.Video.Probe.Audio[1].Language = "Hebrew"
			m.Video.Subtitles[0].Language = "iw"
			return m
		}, []string{
			`original_language: "eng" is not an ISO 639-1 language code`,
			`text.heb: "heb" is not an ISO 639-1 language code`,
			`video.probe.audio[1].language: "Hebrew" is not an ISO 639-1 language code`,
			`video.subtitles[0].language: "iw" is not an ISO 639-1 language code`,
		}},
		{"credits", func() Doc {
			m := heat()
			m.Credits = append(m.Credits, Credit{Person: "tt0113277", Role: "gaffer", Order: -1}, m.Credits[0])
			return m
		}, []string{
			`credits[4].person: "tt0113277" is not a person id`,
			"credits[4].name: missing",
			`credits[4].role: "gaffer" must be actor, director, producer or writer`,
			"credits[4].order: must not be negative",
			`credits[5]: nm0000199 as actor "Lt. Vincent Hanna" is listed twice`,
		}},
		{"genres and companies", func() Doc {
			m := heat()
			m.Genres = append(m.Genres, Genre{ID: "Sci Fi"}, Genre{ID: "crime", Name: "Crime"})
			m.Companies = append(m.Companies, CompanyRef{ID: "508", Name: "x"})
			return m
		}, []string{`genres[2].id: "Sci Fi" must be lower-case`, "genres[2].name: missing", `genres[3].id: "crime" is listed twice`, `companies[1].id: "508" is not a company id`}},
		{"images", func() Doc {
			m := heat()
			m.Poster = "img/poster.jpg"
			m.Backdrop = "backdrop.png"
			return m
		}, []string{`poster: "img/poster.jpg" must be a file name in the folder, not a path`, `backdrop: "backdrop.png" must end in .jpg`}},
		{"video", func() Doc {
			m := heat()
			m.Video.File = "../video.mp4"
			m.Video.Source.OSHash = "8E245D9679D31E12"
			m.Video.Source.SizeBytes = 0
			p := m.Video.Probe
			p.DurationMS = 0
			p.Video.HDR = "dolby-vision"
			p.Video.Width = 0
			p.Audio[1].Index = 0
			p.Audio[1].Channels = 0
			return m
		}, []string{
			`video.file: "../video.mp4" must be a file name in the folder, not a path`,
			"video.source.size_bytes: must be more than zero",
			`video.source.oshash: "8E245D9679D31E12" must be 16 lower-case hex digits`,
			"video.probe.duration_ms: must be more than zero",
			"video.probe.video: width and height must be more than zero, got 0x800",
			`video.probe.video.hdr: "dolby-vision" must be sdr, hdr10 or hlg`,
			"video.probe.audio[1].index: 0 is listed twice",
			"video.probe.audio[1].channels: must be at least 1, got 0",
		}},
		{"subtitles", func() Doc {
			m := heat()
			s := &m.Video.Subtitles[1]
			s.File = "subs/en.vtt"
			s.Source = "addic7ed"
			s.SourceID = "a/b"
			s.Score = -1
			m.Video.Subtitles = append(m.Video.Subtitles, m.Video.Subtitles[0])
			return m
		}, []string{
			`video.subtitles[1].source: "addic7ed" must be embedded, loose or opensubtitles`,
			`video.subtitles[1].source_id: "a/b" must be letters, digits, _ and single dashes`,
			"video.subtitles[1].score: must be a number of zero or more, got -1",
			`video.subtitles[2].file: "subs/he.opensubtitles-101.vtt" is listed twice`,
		}},
		{"subtitle file", func() Doc {
			m := heat()
			m.Video.Subtitles[1].File = "subs/en.vtt"
			return m
		}, []string{`video.subtitles[1].file: "subs/en.vtt" must be "subs/en.embedded-2.vtt"`}},
		{"episode", func() Doc {
			e := episode()
			e.ID = "tt0903747-s1e4"
			e.Still = "still.png"
			return e
		}, []string{`id: "tt0903747-s1e4" must be "tt0903747-s01e04" (series id, season and number)`, `still: "still.png" must end in .jpg`}},
		{"episode numbers", func() Doc {
			e := episode()
			e.Season = -1
			e.Number = 0
			return e
		}, []string{"season: must not be negative, got -1", "number: must be at least 1, got 0"}},
		{"episode of nothing", func() Doc { e := episode(); e.SeriesID = "nm0000134"; return e }, []string{`series_id: "nm0000134" is not a title id`}},
		{"person", func() Doc {
			p := person()
			p.ID = "tt0113277"
			p.Name = " "
			p.Bio["xx"] = "?"
			return p
		}, []string{`id: "tt0113277" is not a person id`, "name: missing", `bio.xx: "xx" is not an ISO 639-1 language code`}},
		{"company", func() Doc {
			c := company()
			c.IDs = IDs{IMDb: "tt0113277", TMDB: 509}
			c.Logo = "logo.svg"
			return c
		}, []string{"ids.imdb: companies have no IMDb id", `ids.tmdb: 509 differs from id "tmdb-508"`, `logo: "logo.svg" must end in .png or .jpg`}},
		{"missing ids", func() Doc { return &Company{} }, []string{"id: missing", "name: missing"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.doc())
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("Validate = %v, want problems", err)
			}
			if len(e.Problems) != len(tt.wants) {
				t.Errorf("got %d problems, want %d:\n%v", len(e.Problems), len(tt.wants), err)
			}
			for _, w := range tt.wants {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("missing %q in:\n%v", w, err)
				}
			}
			if _, err := Marshal(tt.doc()); err == nil {
				t.Error("Marshal accepted an invalid document")
			}
		})
	}
}

func TestComplete(t *testing.T) {
	for _, g := range golden[:5] {
		if err := Complete(g.doc()); err != nil {
			t.Errorf("%s: %v", g.file, err)
		}
	}
	// A movie still being ingested is valid but not complete.
	m := &Movie{TitleInfo: TitleInfo{ID: "tt0113277", Text: map[string]Text{"en": {Overview: "no title yet"}}}}
	if err := Validate(m); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	err := Complete(m)
	for _, w := range []string{"slug: missing", "text: no title in any language", "added_at: missing", "video: missing"} {
		if err == nil || !strings.Contains(err.Error(), w) {
			t.Errorf("Complete = %v, want %q", err, w)
		}
	}
	m = heat()
	m.Video.Source = nil
	m.Video.Probe = nil
	if err := Complete(m); err == nil || !strings.Contains(err.Error(), "video.source: missing") || !strings.Contains(err.Error(), "video.probe: missing") {
		t.Errorf("Complete = %v", err)
	}
	m = heat()
	m.Video.Source.OSHash = ""
	if err := Complete(m); err == nil || err.Error() != "video.source.oshash: missing" {
		t.Errorf("Complete = %v", err)
	}
	e := episode()
	e.Video = nil
	if err := Complete(e); err == nil || err.Error() != "video: missing" {
		t.Errorf("Complete(episode) = %v", err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)

	changed, err := Save(path, heat())
	if err != nil || !changed {
		t.Fatalf("Save = %v, %v", changed, err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	// Saving the same document again changes nothing, not even the mtime.
	changed, err = Save(path, heat())
	if err != nil || changed {
		t.Fatalf("second Save = %v, %v", changed, err)
	}
	if fi, _ := os.Stat(path); !fi.ModTime().Equal(old) {
		t.Error("an unchanged Save rewrote the file")
	}

	m, err := LoadAs[*Movie](path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Video.Source.OSHash != "8e245d9679d31e12" {
		t.Errorf("loaded %+v", m)
	}
	if _, err := LoadAs[*Series](path); err == nil || err.Error() != path+`: kind: want "series", got "movie"` {
		t.Errorf("LoadAs[*Series] = %v", err)
	}

	m.Year = 1996
	if changed, err := Save(path, m); err != nil || !changed {
		t.Fatalf("Save changed = %v, %v", changed, err)
	}
	if m2, _ := LoadAs[*Movie](path); m2.Year != 1996 {
		t.Errorf("year %d", m2.Year)
	}

	// An invalid document is refused and the file is left as it was.
	before, _ := os.ReadFile(path)
	m.Slug = "nope"
	if _, err := Save(path, m); err == nil || !strings.HasPrefix(err.Error(), path+": slug:") {
		t.Errorf("Save(invalid) = %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("an invalid Save touched the file")
	}

	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(filepath.Join(dir, "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load(missing) = %v", err)
	}
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte(`{"schema":9,"kind":"movie"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if !errors.Is(err, ErrTooNew) || !strings.HasPrefix(err.Error(), path+": schema 9") {
		t.Errorf("Load(newer) = %v", err)
	}
}

func TestPickText(t *testing.T) {
	texts := map[string]Text{
		"en": {Title: "Heat", Overview: "English overview", Tagline: "English tagline"},
		"he": {Title: "היט", Overview: ""},
		"fr": {Overview: "Résumé"},
	}
	tests := []struct {
		langs []string
		want  Text
	}{
		{[]string{"he", "en"}, Text{Title: "היט", Overview: "English overview", Tagline: "English tagline"}},
		{[]string{"fr", "he"}, Text{Title: "היט", Overview: "Résumé", Tagline: "English tagline"}},
		{[]string{"de"}, Text{Title: "Heat", Overview: "English overview", Tagline: "English tagline"}},
		{nil, Text{Title: "Heat", Overview: "English overview", Tagline: "English tagline"}},
	}
	for _, tt := range tests {
		if got := PickText(texts, tt.langs); got != tt.want {
			t.Errorf("PickText(%v) = %+v, want %+v", tt.langs, got, tt.want)
		}
	}
	if got := PickText(nil, []string{"en"}); got != (Text{}) {
		t.Errorf("PickText(nil) = %+v", got)
	}
	bio := map[string]string{"en": "English", "he": ""}
	if got := PickString(bio, []string{"he", "en"}); got != "English" {
		t.Errorf("PickString = %q", got)
	}
	if got := PickString(nil, []string{"he"}); got != "" {
		t.Errorf("PickString(nil) = %q", got)
	}
}

func TestSubtitleFile(t *testing.T) {
	if got := SubtitleFile("he", SourceOpenSubtitles, "101"); got != "subs/he.opensubtitles-101.vtt" {
		t.Errorf("SubtitleFile = %q", got)
	}
}

func TestSlug(t *testing.T) {
	tests := map[string]string{
		"Science Fiction":    "science-fiction",
		"Action & Adventure": "action-adventure",
		"  Heat (1995)  ":    "heat-1995",
		"Sci-Fi & Fantasy":   "sci-fi-fantasy",
		"WALL·E":             "wall-e",
		"היט":                "",
		"":                   "",
	}
	for in, want := range tests {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
		if got := Slug(in); got != "" && !slugRe.MatchString(got) {
			t.Errorf("Slug(%q) = %q is not a valid slug", in, got)
		}
	}
}
