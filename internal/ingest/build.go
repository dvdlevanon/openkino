package ingest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/outside"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
)

// BuildReport is what build put in the catalog.
type BuildReport struct {
	Movies    int      `json:"movies"`
	Series    int      `json:"series"`
	Episodes  int      `json:"episodes"`
	People    int      `json:"people"`
	Companies int      `json:"companies"`
	Problems  []string `json:"problems,omitempty"` // items left out, and why
}

// Build rebuilds catalog.db from library/, people/ and companies/. It
// writes a new file next to the live one, seals it (no WAL left) and
// renames it into place, so a reader sees either the old catalog or the
// new one. A meta.json that does not load is left out and reported.
// The new file is written in one transaction without fsyncs (it is thrown
// away if the build fails) and synced once, before the rename.
func (e *Env) Build(ctx context.Context) (BuildReport, error) {
	var rep BuildReport
	live := e.L.CatalogDB()
	tmp := live + ".new"
	for _, p := range []string{tmp, tmp + "-wal", tmp + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return rep, err
		}
	}
	start := time.Now()
	st, err := catalogsqlite.Open(ctx, tmp, catalogsqlite.Options{Scratch: true, Log: e.DBLog()})
	if err != nil {
		return rep, err
	}
	b := &builder{e: e, st: st, ctx: ctx, rep: &rep, people: map[string]bool{}, companies: map[string]bool{}}
	err = st.Batch(ctx, b.all)
	if err == nil {
		err = st.Seal(ctx)
	}
	if cerr := st.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = syncFile(tmp)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return rep, err
	}
	for _, p := range []string{live + "-wal", live + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return rep, err
		}
	}
	if err := os.Rename(tmp, live); err != nil {
		return rep, err
	}
	logx.Component(e.Log, "catalog").Info("catalog built", "movies", rep.Movies, "series", rep.Series, "episodes", rep.Episodes,
		"people", rep.People, "companies", rep.Companies, "problems", len(rep.Problems), "took", time.Since(start))
	return rep, nil
}

// syncFile flushes path to the disk.
func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

type builder struct {
	e         *Env
	st        *catalogsqlite.Store
	ctx       context.Context
	rep       *BuildReport
	people    map[string]bool
	companies map[string]bool
}

func (b *builder) problem(path string, err error) {
	b.rep.Problems = append(b.rep.Problems, fmt.Sprintf("%s: %v", b.e.rel(path), err))
}

func subdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ent := range entries {
		if ent.IsDir() && ent.Name()[0] != '.' {
			out = append(out, filepath.Join(dir, ent.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func (b *builder) all() error {
	langs := b.e.Cfg.MetadataLangs
	dirs, err := subdirs(b.e.L.People())
	if err != nil {
		return err
	}
	for _, d := range dirs {
		p, err := meta.LoadAs[*meta.Person](filepath.Join(d, meta.FileName))
		if err != nil {
			b.problem(d, err)
			continue
		}
		if err := b.st.PutPerson(b.ctx, catalog.Person{ID: p.ID, Name: p.Name, Bio: meta.PickString(p.Bio, langs), Bios: p.Bio, BioSources: p.BioSource, Photo: p.Photo, TMDBID: p.IDs.TMDB}); err != nil {
			return err
		}
		b.people[p.ID] = true
		b.rep.People++
	}
	if err := b.shelves(dirs); err != nil {
		return err
	}
	if dirs, err = subdirs(b.e.L.Companies()); err != nil {
		return err
	}
	for _, d := range dirs {
		c, err := meta.LoadAs[*meta.Company](filepath.Join(d, meta.FileName))
		if err != nil {
			b.problem(d, err)
			continue
		}
		if err := b.st.PutCompany(b.ctx, catalog.Company{ID: c.ID, Name: c.Name, Logo: c.Logo}); err != nil {
			return err
		}
		b.companies[c.ID] = true
		b.rep.Companies++
	}

	if dirs, err = subdirs(b.e.L.Movies()); err != nil {
		return err
	}
	for _, d := range dirs {
		m, err := meta.LoadAs[*meta.Movie](filepath.Join(d, meta.FileName))
		if err == nil {
			err = meta.Complete(m)
		}
		if err != nil {
			b.problem(d, err)
			continue
		}
		t, err := b.title(d, &m.TitleInfo, meta.KindMovie)
		if err != nil {
			return err
		}
		t.Videos = []catalog.Video{b.video(d, m.ID, "", m.Video)}
		if err := b.put(t, m.TitleInfo); err != nil {
			return err
		}
		b.rep.Movies++
	}

	if dirs, err = subdirs(b.e.L.Series()); err != nil {
		return err
	}
	for _, d := range dirs {
		s, err := meta.LoadAs[*meta.Series](filepath.Join(d, meta.FileName))
		if err == nil {
			err = meta.Complete(s)
		}
		if err != nil {
			b.problem(d, err)
			continue
		}
		t, err := b.title(d, &s.TitleInfo, meta.KindSeries)
		if err != nil {
			return err
		}
		eps, _ := filepath.Glob(filepath.Join(d, "s*", "e*", meta.FileName))
		sort.Strings(eps)
		for _, p := range eps {
			ep, err := meta.LoadAs[*meta.Episode](p)
			if err == nil {
				err = meta.Complete(ep)
			}
			if err == nil && ep.SeriesID != s.ID {
				err = fmt.Errorf("belongs to series %s, not %s", ep.SeriesID, s.ID)
			}
			if err != nil {
				b.problem(filepath.Dir(p), err)
				continue
			}
			text := meta.PickText(ep.Text, b.e.Cfg.MetadataLangs)
			t.Episodes = append(t.Episodes, catalog.Episode{
				ID: ep.ID, Season: ep.Season, Number: ep.Number, Title: text.Title, Overview: text.Overview,
				RuntimeMin: ep.RuntimeMin, Folder: b.e.rel(filepath.Dir(p)), Still: ep.Still, IMDbID: ep.IDs.IMDb, TMDBID: ep.IDs.TMDB,
				Langs: locals(ep.Text, nil),
			})
			t.Videos = append(t.Videos, b.video(filepath.Dir(p), ep.ID, ep.ID, ep.Video))
			b.rep.Episodes++
		}
		if err := b.put(t, s.TitleInfo); err != nil {
			return err
		}
		b.rep.Series++
	}
	return nil
}

// shelves adds the filmographies of the people in dirs and the films they
// name, with the cards in missing/, and the outside lists.
func (b *builder) shelves(people []string) error {
	films := map[int64]*catalog.OutsideTitle{}
	for _, d := range people {
		var fg outside.Filmography
		err := outside.Load(filepath.Join(d, outside.FilmographyFile), &fg)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			b.problem(filepath.Join(d, outside.FilmographyFile), err)
			continue
		}
		var credits []catalog.FilmCredit
		for _, f := range fg.Films {
			for _, job := range f.Jobs {
				c := catalog.FilmCredit{PersonID: filepath.Base(d), TMDBID: f.TMDB, Job: job}
				if job == meta.RoleActor {
					c.Billing = f.Billing
				}
				credits = append(credits, c)
			}
			if films[f.TMDB] == nil {
				year := 0
				if len(f.Released) >= 4 {
					year, _ = strconv.Atoi(f.Released[:4])
				}
				films[f.TMDB] = &catalog.OutsideTitle{
					TMDBID: f.TMDB, IMDbID: f.IMDb, Kind: meta.KindMovie, Title: f.Title, OriginalTitle: f.OriginalTitle,
					Released: f.Released, Year: year, Votes: f.Votes, Rating: f.Rating, Documentary: f.Documentary,
				}
			}
		}
		if err := b.st.PutFilmography(b.ctx, credits); err != nil {
			return err
		}
	}
	cards, err := subdirs(b.e.L.Missing())
	if err != nil {
		return err
	}
	langs := b.e.Cfg.MetadataLangs
	for _, d := range cards {
		var c outside.Card
		if err := outside.Load(filepath.Join(d, outside.CardFile), &c); err != nil {
			b.problem(d, err)
			continue
		}
		t := films[c.IDs.TMDB]
		if t == nil {
			t = &catalog.OutsideTitle{TMDBID: c.IDs.TMDB, Kind: c.Kind, Title: c.Title, OriginalTitle: c.OriginalTitle, Year: c.Year}
			films[c.IDs.TMDB] = t
		}
		text := meta.PickText(c.Text, langs)
		t.CardID, t.IMDbID, t.Poster, t.RuntimeMin = filepath.Base(d), c.IDs.IMDb, c.Poster, c.RuntimeMin
		t.Title, t.Overview = cmp.Or(text.Title, t.Title), text.Overview
		if c.Year != 0 {
			t.Year = c.Year
		}
		t.Langs = locals(c.Text, nil)
	}
	for _, id := range slices.Sorted(maps.Keys(films)) {
		if err := b.st.PutOutsideTitle(b.ctx, *films[id]); err != nil {
			return err
		}
	}
	lists, err := b.e.loadLists()
	if err != nil {
		b.problem(b.e.L.Lists(), err)
		return nil
	}
	for _, l := range lists {
		cl := catalog.List{ID: l.ID, Kind: l.Kind, Decade: l.Decade, Genre: l.Genre, Made: l.Made}
		for _, x := range l.Entries {
			cl.Entries = append(cl.Entries, catalog.ListEntry{IMDbID: x.IMDb, Kind: x.Kind, Title: x.Title, Year: x.Year, Votes: x.Votes, Rating: x.Rating})
		}
		if err := b.st.PutList(b.ctx, cl); err != nil {
			return err
		}
	}
	return nil
}

// title maps a meta.json title to the catalog, adding minimal people and
// companies the title names but whose folders are missing.
func (b *builder) title(dir string, ti *meta.TitleInfo, kind string) (catalog.Title, error) {
	langs := b.e.Cfg.MetadataLangs
	text := meta.PickText(ti.Text, langs)
	t := catalog.Title{
		ID: ti.ID, Kind: kind, Slug: ti.Slug, Title: text.Title, OriginalTitle: ti.OriginalTitle,
		Year: ti.Year, RuntimeMin: ti.RuntimeMin, Overview: text.Overview, Folder: b.e.rel(dir),
		AddedAt: ti.AddedAt, Poster: PickPoster(ti.Posters, ti.Poster, langs), Backdrop: ti.Backdrop, TMDBID: ti.IDs.TMDB,
		Langs: locals(ti.Text, ti.Posters),
	}
	for _, x := range ti.Text {
		if x.Title != "" && x.Title != t.Title {
			t.AltTitles = append(t.AltTitles, x.Title)
		}
	}
	sort.Strings(t.AltTitles)
	for l, x := range ti.Trivia {
		if t.Trivia == nil {
			t.Trivia = map[string]catalog.Trivia{}
		}
		t.Trivia[l] = catalogTrivia(x)
	}
	for _, g := range ti.Genres {
		t.Genres = append(t.Genres, catalog.Genre{ID: g.ID, Name: g.Name})
	}
	for _, c := range ti.Companies {
		if !b.companies[c.ID] {
			if err := b.st.PutCompany(b.ctx, catalog.Company{ID: c.ID, Name: c.Name}); err != nil {
				return t, err
			}
			b.companies[c.ID] = true
		}
		t.Companies = append(t.Companies, catalog.Company{ID: c.ID})
	}
	for _, c := range ti.Credits {
		if !b.people[c.Person] {
			if err := b.st.PutPerson(b.ctx, catalog.Person{ID: c.Person, Name: c.Name}); err != nil {
				return t, err
			}
			b.people[c.Person] = true
		}
		t.Credits = append(t.Credits, catalog.Credit{PersonID: c.Person, Role: c.Role, Character: c.Character, BillingOrder: c.Order})
	}
	return t, nil
}

func catalogTrivia(x meta.Trivia) catalog.Trivia {
	out := catalog.Trivia{Source: x.Source}
	for _, f := range x.Facts {
		out.Facts = append(out.Facts, catalog.Fact{Kind: f.Kind, Value: f.Value, Year: f.Year, Amount: f.Amount, Currency: f.Currency})
	}
	if a := x.Article; a != nil {
		out.Article = &catalog.Article{Title: a.Title, URL: a.URL, Lead: a.Lead}
		for _, sec := range a.Sections {
			out.Article.Sections = append(out.Article.Sections, catalog.Section{Heading: sec.Heading, Level: sec.Level, Text: sec.Text})
		}
	}
	return out
}

// locals are a title's or an episode's texts and posters by language.
func locals(texts map[string]meta.Text, posters map[string]string) map[string]catalog.Local {
	out := map[string]catalog.Local{}
	for l, x := range texts {
		out[l] = catalog.Local{Title: x.Title, Overview: x.Overview}
	}
	for l, f := range posters {
		x := out[l]
		x.Poster = f
		out[l] = x
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// PickPoster is the poster to show for langs (the one wanted first, then
// the rest): one in the first language, else one without text, else one
// in the other languages in order, else fallback.
func PickPoster(posters map[string]string, fallback string, langs []string) string {
	if len(langs) == 0 {
		return fallback
	}
	for _, l := range append([]string{langs[0], meta.NoText}, langs[1:]...) {
		if f := posters[l]; f != "" {
			return f
		}
	}
	return fallback
}

func (b *builder) put(t catalog.Title, ti meta.TitleInfo) error {
	if err := b.st.PutTitle(b.ctx, t); err != nil {
		return fmt.Errorf("%s: %w", t.Folder, err)
	}
	if ids.IsOK(ti.ID) && ids.IsIMDbTitle(ti.IDs.IMDb) {
		return b.st.PutIDMapping(b.ctx, ti.ID, ti.IDs.IMDb)
	}
	return nil
}

// video maps a meta.json video; subtitles listed but missing on disk are
// left out.
func (b *builder) video(dir, id, episodeID string, v *meta.Video) catalog.Video {
	p := v.Probe
	out := catalog.Video{
		ID: id, EpisodeID: episodeID, File: b.e.rel(filepath.Join(dir, v.File)),
		Duration: time.Duration(p.DurationMS) * time.Millisecond, Width: p.Video.Width, Height: p.Video.Height,
		HDR: p.Video.HDR, SizeBytes: p.SizeBytes,
		Container: p.Container, Codec: p.Video.Codec, BitDepth: p.Video.BitDepth, FPS: p.Video.FPS,
		Color: catalog.Color{
			Profile: p.Video.Profile, PixFmt: p.Video.PixFmt, Chroma: p.Video.Chroma,
			Primaries: p.Video.ColorPrimaries, Transfer: p.Video.ColorTransfer, Matrix: p.Video.ColorSpace, Range: p.Video.ColorRange,
			MasterMax: p.Video.MasteringMaxNits, MasterMin: p.Video.MasteringMinNits,
			MaxCLL: p.Video.MaxCLL, MaxFALL: p.Video.MaxFALL, DolbyVision: p.Video.DolbyVision,
		},
	}
	if v.Source != nil {
		out.SourceName, out.SourceSize = v.Source.FileName, v.Source.SizeBytes
	}
	for _, a := range p.Audio {
		out.AudioTracks = append(out.AudioTracks, catalog.AudioTrack{Index: a.Index, Language: a.Language, Label: a.Label, Channels: a.Channels, Codec: a.Codec,
			Layout: a.Layout, SampleRate: a.SampleRate, BitRate: a.BitRate})
	}
	for _, s := range v.Subtitles {
		if _, err := os.Stat(filepath.Join(dir, s.File)); err != nil {
			b.problem(filepath.Join(dir, s.File), errors.New("listed in meta.json but missing"))
			continue
		}
		out.Subtitles = append(out.Subtitles, catalog.Subtitle{File: s.File, Language: s.Language, Source: s.Source, SourceID: s.SourceID, Score: s.Score})
	}
	return out
}
