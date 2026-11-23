package meta

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/lang"
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	sourceIDRe = regexp.MustCompile(`^[A-Za-z0-9_]+(-[A-Za-z0-9_]+)*$`)
	osHashRe   = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// Validate checks that everything present in d is well formed. Fields still
// being filled in by the ingest steps may be missing; Complete checks those.
func Validate(d Doc) error {
	v := &validator{}
	d.validate(v)
	return v.err()
}

// Complete checks that d is valid and holds everything a library folder
// needs, as place requires before moving a job into library/.
func Complete(d Doc) error {
	v := &validator{}
	d.validate(v)
	d.complete(v)
	return v.err()
}

type validator struct {
	problems []string
}

func (v *validator) add(field, format string, args ...any) {
	v.problems = append(v.problems, field+": "+fmt.Sprintf(format, args...))
}

func (v *validator) err() error {
	if len(v.problems) == 0 {
		return nil
	}
	return &Error{Problems: v.problems}
}

func (v *validator) required(field, value string) {
	if strings.TrimSpace(value) == "" {
		v.add(field, "missing")
	}
}

func (v *validator) nonNegative(field string, n int64) {
	if n < 0 {
		v.add(field, "must not be negative, got %d", n)
	}
}

func (v *validator) number(field string, f float64) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		v.add(field, "must be a number of zero or more, got %v", f)
	}
}

func (v *validator) language(field, code string) {
	if code != "" && !lang.Valid(code) {
		v.add(field, "%q is not an ISO 639-1 language code", code)
	}
}

// fileName checks a plain file name in the item's folder with one of exts.
func (v *validator) fileName(field, name string, exts ...string) {
	if name == "" {
		return
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		v.add(field, "%q must be a file name in the folder, not a path", name)
		return
	}
	if !slices.Contains(exts, strings.ToLower(path.Ext(name))) {
		v.add(field, "%q must end in %s", name, strings.Join(exts, " or "))
	}
}

func (v *validator) ids(field string, x IDs, ownID string, isIMDb func(string) bool) {
	if x.IMDb != "" {
		switch {
		case !isIMDb(x.IMDb):
			v.add(field+".imdb", "%q is not an IMDb id", x.IMDb)
		case isIMDb(ownID) && x.IMDb != ownID:
			v.add(field+".imdb", "%q differs from id %q", x.IMDb, ownID)
		}
	}
	v.nonNegative(field+".tmdb", x.TMDB)
}

func (v *validator) texts(field string, texts map[string]Text) {
	for _, l := range sortedKeys(texts) {
		v.language(field+"."+l, l)
	}
}

func (v *validator) title(t *TitleInfo) {
	switch {
	case t.ID == "":
		v.add("id", "missing")
	case !ids.IsTitle(t.ID):
		v.add("id", "%q is not a title id (tt… or ok-…)", t.ID)
	}
	v.ids("ids", t.IDs, t.ID, ids.IsIMDbTitle)
	if t.Slug != "" {
		if !slugRe.MatchString(t.Slug) {
			v.add("slug", "%q must be lower-case letters, digits and single dashes", t.Slug)
		} else if ids.IsTitle(t.ID) && !strings.HasSuffix(t.Slug, "-"+t.ID) {
			v.add("slug", "%q must end with the id, -%s", t.Slug, t.ID)
		}
	}
	v.language("original_language", t.OriginalLanguage)
	if t.Year != 0 && (t.Year < 1870 || t.Year > 2200) {
		v.add("year", "%d is not a plausible year", t.Year)
	}
	v.nonNegative("runtime_min", int64(t.RuntimeMin))
	v.texts("text", t.Text)

	seen := map[string]bool{}
	for i, g := range t.Genres {
		f := fmt.Sprintf("genres[%d]", i)
		if !slugRe.MatchString(g.ID) {
			v.add(f+".id", "%q must be lower-case letters, digits and single dashes", g.ID)
		}
		v.required(f+".name", g.Name)
		if seen[g.ID] {
			v.add(f+".id", "%q is listed twice", g.ID)
		}
		seen[g.ID] = true
	}

	type creditKey struct{ person, role, character string }
	credits := map[creditKey]bool{}
	for i, c := range t.Credits {
		f := fmt.Sprintf("credits[%d]", i)
		if !ids.IsPerson(c.Person) {
			v.add(f+".person", "%q is not a person id (nm… or ok-…)", c.Person)
		}
		v.required(f+".name", c.Name)
		if !slices.Contains([]string{RoleActor, RoleDirector, RoleProducer, RoleWriter}, c.Role) {
			v.add(f+".role", "%q must be actor, director, producer or writer", c.Role)
		}
		v.nonNegative(f+".order", int64(c.Order))
		k := creditKey{c.Person, c.Role, c.Character}
		if credits[k] {
			v.add(f, "%s as %s %q is listed twice", c.Person, c.Role, c.Character)
		}
		credits[k] = true
	}

	clear(seen)
	for i, c := range t.Companies {
		f := fmt.Sprintf("companies[%d]", i)
		if !ids.IsCompany(c.ID) {
			v.add(f+".id", "%q is not a company id (tmdb-…)", c.ID)
		}
		v.required(f+".name", c.Name)
		if seen[c.ID] {
			v.add(f+".id", "%q is listed twice", c.ID)
		}
		seen[c.ID] = true
	}
	v.fileName("poster", t.Poster, ".jpg")
	for l, f := range t.Posters {
		if l != NoText && !lang.Valid(l) {
			v.add("posters", "%q is not an ISO 639-1 language code or %q", l, NoText)
		}
		v.required("posters."+l, f)
		v.fileName("posters."+l, f, ".jpg")
	}
	v.fileName("backdrop", t.Backdrop, ".jpg")
}

func (v *validator) completeTitle(t *TitleInfo) {
	v.required("slug", t.Slug)
	if PickText(t.Text, nil).Title == "" {
		v.add("text", "no title in any language")
	}
	if t.AddedAt.IsZero() {
		v.add("added_at", "missing")
	}
}

func (v *validator) video(field string, x *Video) {
	if x == nil {
		return
	}
	v.required(field+".file", x.File)
	v.fileName(field+".file", x.File, VideoExts...)
	if s := x.Source; s != nil {
		v.required(field+".source.file_name", s.FileName)
		if s.SizeBytes <= 0 {
			v.add(field+".source.size_bytes", "must be more than zero")
		}
		if s.OSHash != "" && !osHashRe.MatchString(s.OSHash) {
			v.add(field+".source.oshash", "%q must be 16 lower-case hex digits", s.OSHash)
		}
	}
	if p := x.Probe; p != nil {
		f := field + ".probe"
		v.required(f+".container", p.Container)
		if p.DurationMS <= 0 {
			v.add(f+".duration_ms", "must be more than zero")
		}
		if p.SizeBytes <= 0 {
			v.add(f+".size_bytes", "must be more than zero")
		}
		v.required(f+".video.codec", p.Video.Codec)
		if p.Video.Width <= 0 || p.Video.Height <= 0 {
			v.add(f+".video", "width and height must be more than zero, got %dx%d", p.Video.Width, p.Video.Height)
		}
		v.nonNegative(f+".video.bit_depth", int64(p.Video.BitDepth))
		if p.Video.HDR != SDR && p.Video.HDR != HDR10 && p.Video.HDR != HLG {
			v.add(f+".video.hdr", "%q must be sdr, hdr10 or hlg", p.Video.HDR)
		}
		v.number(f+".video.fps", p.Video.FPS)
		seen := map[int]bool{}
		for i, a := range p.Audio {
			af := fmt.Sprintf("%s.audio[%d]", f, i)
			v.nonNegative(af+".index", int64(a.Index))
			if seen[a.Index] {
				v.add(af+".index", "%d is listed twice", a.Index)
			}
			seen[a.Index] = true
			v.required(af+".codec", a.Codec)
			v.language(af+".language", a.Language)
			if a.Channels < 1 {
				v.add(af+".channels", "must be at least 1, got %d", a.Channels)
			}
		}
	}
	seen := map[string]bool{}
	for i, s := range x.Subtitles {
		f := fmt.Sprintf("%s.subtitles[%d]", field, i)
		switch {
		case s.Language == "":
			v.add(f+".language", "missing")
		case !lang.Valid(s.Language):
			v.add(f+".language", "%q is not an ISO 639-1 language code", s.Language)
		}
		ok := lang.Valid(s.Language)
		if !slices.Contains([]string{SourceEmbedded, SourceLoose, SourceOpenSubtitles}, s.Source) {
			v.add(f+".source", "%q must be embedded, loose or opensubtitles", s.Source)
			ok = false
		}
		if !sourceIDRe.MatchString(s.SourceID) {
			v.add(f+".source_id", "%q must be letters, digits, _ and single dashes", s.SourceID)
			ok = false
		}
		// The file name follows from the fields above, so check it only when they are valid.
		if want := SubtitleFile(s.Language, s.Source, s.SourceID); ok && s.File != want {
			v.add(f+".file", "%q must be %q", s.File, want)
		}
		if seen[s.File] {
			v.add(f+".file", "%q is listed twice", s.File)
		}
		seen[s.File] = true
		v.number(f+".fps", s.FPS)
		v.nonNegative(f+".downloads", int64(s.Downloads))
		v.number(f+".score", s.Score)
	}
}

func (v *validator) completeVideo(field string, x *Video) {
	if x == nil {
		v.add(field, "missing")
		return
	}
	if x.Source == nil {
		v.add(field+".source", "missing")
	} else if x.Source.OSHash == "" {
		v.add(field+".source.oshash", "missing")
	}
	if x.Probe == nil {
		v.add(field+".probe", "missing")
	}
}

func (m *Movie) validate(v *validator) {
	v.title(&m.TitleInfo)
	v.video("video", m.Video)
}

func (m *Movie) complete(v *validator) {
	v.completeTitle(&m.TitleInfo)
	v.completeVideo("video", m.Video)
}

func (s *Series) validate(v *validator) { v.title(&s.TitleInfo) }
func (s *Series) complete(v *validator) { v.completeTitle(&s.TitleInfo) }

func (e *Episode) validate(v *validator) {
	ok := true
	if !ids.IsTitle(e.SeriesID) {
		v.add("series_id", "%q is not a title id (tt… or ok-…)", e.SeriesID)
		ok = false
	}
	if e.Season < 0 {
		v.add("season", "must not be negative, got %d", e.Season)
		ok = false
	}
	if e.Number < 1 {
		v.add("number", "must be at least 1, got %d", e.Number)
		ok = false
	}
	// The id follows from the fields above, so check it only when they are valid.
	if want := ids.Episode(e.SeriesID, e.Season, e.Number); ok && e.ID != want {
		v.add("id", "%q must be %q (series id, season and number)", e.ID, want)
	}
	if e.IDs.IMDb != "" && !ids.IsIMDbTitle(e.IDs.IMDb) {
		v.add("ids.imdb", "%q is not an IMDb id", e.IDs.IMDb)
	}
	v.nonNegative("ids.tmdb", e.IDs.TMDB)
	v.texts("text", e.Text)
	v.nonNegative("runtime_min", int64(e.RuntimeMin))
	v.fileName("still", e.Still, ".jpg")
	v.video("video", e.Video)
}

func (e *Episode) complete(v *validator) {
	if e.AddedAt.IsZero() {
		v.add("added_at", "missing")
	}
	v.completeVideo("video", e.Video)
}

func (p *Person) validate(v *validator) {
	switch {
	case p.ID == "":
		v.add("id", "missing")
	case !ids.IsPerson(p.ID):
		v.add("id", "%q is not a person id (nm… or ok-…)", p.ID)
	}
	v.ids("ids", p.IDs, p.ID, ids.IsIMDbPerson)
	v.required("name", p.Name)
	for i, n := range p.AlsoKnownAs {
		v.required(fmt.Sprintf("also_known_as[%d]", i), n)
	}
	for _, l := range sortedKeys(p.Bio) {
		v.language("bio."+l, l)
	}
	v.fileName("photo", p.Photo, ".jpg")
}

func (*Person) complete(*validator) {}

func (c *Company) validate(v *validator) {
	switch {
	case c.ID == "":
		v.add("id", "missing")
	case !ids.IsCompany(c.ID):
		v.add("id", "%q is not a company id (tmdb-…)", c.ID)
	}
	if c.IDs.IMDb != "" {
		v.add("ids.imdb", "companies have no IMDb id")
	}
	if c.IDs.TMDB != 0 && ids.Company(c.IDs.TMDB) != c.ID {
		v.add("ids.tmdb", "%d differs from id %q", c.IDs.TMDB, c.ID)
	}
	v.required("name", c.Name)
	v.fileName("logo", c.Logo, ".png", ".jpg")
}

func (*Company) complete(*validator) {}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
