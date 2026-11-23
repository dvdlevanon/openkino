package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// Files the meta step writes into a job's directory.
const (
	seriesDir  = "series"      // the series' meta.json and pictures, for an episode
	peopleFile = "people.json" // the credited people, for the people step
)

// maxCast is how many billed actors a title keeps.
const maxCast = 15

// personEntry is a credited person, as the people step needs them.
type personEntry struct {
	ID     string          `json:"id"`
	Person provider.Person `json:"person"`
}

// Meta fetches the title's metadata, credits, companies and pictures into
// the job's meta.json, in the configured metadata languages. An episode
// also gets its series' meta.json and pictures. A title kept under its own
// ok- id (not on any provider) gets what its name says.
func (e *Env) Meta(ctx context.Context, j *job.Job) (string, error) {
	m := j.Match
	video, err := e.videoMeta(ctx, j)
	if err != nil {
		return "", err
	}
	if m.Kind == meta.KindSeries {
		return e.episodeMeta(ctx, j, video)
	}
	movie := &meta.Movie{Video: video}
	people, err := e.titleInfo(ctx, j.Dir(), m, meta.KindMovie, &movie.TitleInfo)
	if err != nil {
		return "", err
	}
	if _, err := meta.Save(filepath.Join(j.Dir(), meta.FileName), movie); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: %d credits, %d people%s", movie.Slug, len(movie.Credits), people, pictures(movie.Poster, movie.Backdrop)), nil
}

func pictures(names ...string) string {
	n := 0
	for _, x := range names {
		if x != "" {
			n++
		}
	}
	return fmt.Sprintf(", %d picture(s)", n)
}

// videoMeta describes the video that place will put in the library.
func (e *Env) videoMeta(ctx context.Context, j *job.Job) (*meta.Video, error) {
	r, err := e.Prober.Probe(ctx, e.finalVideo(j))
	if err != nil {
		return nil, err
	}
	p := r.Meta()
	return &meta.Video{
		File: e.videoName(j),
		Source: &meta.Source{
			FileName: filepath.Base(j.Source.Path), ReleaseName: j.Source.ReleaseName,
			SizeBytes: j.Source.SizeBytes, OSHash: j.Source.OSHash,
		},
		Probe: &p,
	}, nil
}

func titleIDs(m *job.Match) meta.IDs {
	x := meta.IDs{TMDB: m.IDs.TMDB}
	switch {
	case ids.IsIMDbTitle(m.ID):
		x.IMDb = m.ID
	case ids.IsIMDbTitle(m.IDs.IMDb):
		x.IMDb = m.IDs.IMDb
	}
	return x
}

// onProvider reports whether the metadata providers know the title.
func onProvider(m *job.Match) bool {
	x := titleIDs(m)
	return x.IMDb != "" || x.TMDB != 0
}

// titleInfo fills a movie's or series' metadata and downloads its poster
// and backdrop into dir. It returns how many people it credited.
func (e *Env) titleInfo(ctx context.Context, dir string, m *job.Match, kind string, t *meta.TitleInfo) (int, error) {
	langs := e.Cfg.MetadataLangs
	t.ID = m.ID
	t.Year = m.Year
	if !onProvider(m) {
		t.Text = map[string]meta.Text{langs[0]: {Title: m.Title}}
		t.Slug = slugFor(t)
		return 0, nil
	}
	set, err := e.Providers(ctx, provider.CapMetadata)
	if err != nil {
		return 0, err
	}
	pt, err := set.Metadata.Title(ctx, titleIDs(m), kind, langs)
	if err != nil {
		return 0, err
	}
	if err := e.recordTexts(ctx, m.ID, langs, pt.Text); err != nil {
		return 0, err
	}
	t.IDs = pt.IDs
	if ids.IsIMDbTitle(t.ID) && t.IDs.IMDb != t.ID {
		t.IDs.IMDb = t.ID
	}
	t.OriginalTitle = pt.OriginalTitle
	t.OriginalLanguage = pt.OriginalLanguage
	t.Year = firstNonZero(pt.Year, m.Year)
	t.RuntimeMin = pt.RuntimeMin
	t.Text = pt.Text
	if len(t.Text) == 0 {
		t.Text = map[string]meta.Text{langs[0]: {Title: m.Title}}
	}
	t.Genres = pt.Genres
	for _, c := range pt.Companies {
		if c.IDs.TMDB != 0 {
			t.Companies = append(t.Companies, meta.CompanyRef{ID: ids.Company(c.IDs.TMDB), Name: c.Name})
		}
	}
	credits, people, err := e.resolveCredits(ctx, dir, pt.Credits)
	if err != nil {
		return 0, err
	}
	t.Credits = credits
	t.Slug = slugFor(t)

	art, err := e.Providers(ctx, provider.CapArtwork)
	if err != nil {
		return 0, err
	}
	a, err := art.Artwork.Artwork(ctx, provider.ArtRef{IDs: pt.IDs, Kind: kind}, langs)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		return 0, err
	}
	if t.Poster, err = e.fetchPicture(ctx, art.Artwork, a.Poster, dir, "poster"); err != nil {
		return 0, err
	}
	if err := e.fetchPosters(ctx, art.Artwork, a, dir, t); err != nil {
		return 0, err
	}
	for _, l := range append(slices.Clone(langs), meta.NoText) {
		_, has := t.Posters[l]
		if err := e.recordLookup(ctx, m.ID, state.LookupPoster, l, has); err != nil {
			return 0, err
		}
	}
	if t.Backdrop, err = e.fetchPicture(ctx, art.Artwork, a.Backdrop, dir, "backdrop"); err != nil {
		return 0, err
	}
	return people, nil
}

// slugFor is title-year-id, from the English title when there is one
// (slugs are plain ASCII).
func slugFor(t *meta.TitleInfo) string {
	name := meta.PickText(t.Text, []string{"en"}).Title
	base := meta.Slug(name)
	if base == "" {
		base = meta.Slug(t.OriginalTitle)
	}
	if t.Year != 0 {
		base = meta.Slug(base + " " + strconv.Itoa(t.Year))
	}
	if base == "" {
		return meta.Slug(t.ID)
	}
	return base + "-" + t.ID
}

func firstNonZero(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

// episodeMeta writes the series' meta.json (into series/) and the
// episode's.
func (e *Env) episodeMeta(ctx context.Context, j *job.Job, video *meta.Video) (string, error) {
	m := j.Match
	sdir := filepath.Join(j.Dir(), seriesDir)
	if err := os.MkdirAll(sdir, 0o755); err != nil {
		return "", err
	}
	series := &meta.Series{}
	people, err := e.titleInfo(ctx, sdir, m, meta.KindSeries, &series.TitleInfo)
	if err != nil {
		return "", err
	}
	if _, err := meta.Save(filepath.Join(sdir, meta.FileName), series); err != nil {
		return "", err
	}
	ep := &meta.Episode{
		ID: VideoID(m), SeriesID: m.ID, Season: m.Season, Number: m.Episode, Video: video,
	}
	if onProvider(m) {
		set, err := e.Providers(ctx, provider.CapMetadata)
		if err != nil {
			return "", err
		}
		pe, err := set.Metadata.Episode(ctx, series.IDs, m.Season, m.Episode, e.Cfg.MetadataLangs)
		switch {
		case errors.Is(err, provider.ErrNotFound):
			if err := e.recordTexts(ctx, ep.ID, e.Cfg.MetadataLangs, nil); err != nil {
				return "", err
			}
		case err != nil:
			return "", err
		default:
			if err := e.recordTexts(ctx, ep.ID, e.Cfg.MetadataLangs, pe.Text); err != nil {
				return "", err
			}
			ep.IDs = meta.IDs{TMDB: pe.IDs.TMDB}
			if ids.IsIMDbTitle(pe.IDs.IMDb) {
				ep.IDs.IMDb = pe.IDs.IMDb
			}
			ep.Text, ep.RuntimeMin = pe.Text, pe.RuntimeMin
		}
		art, err := e.Providers(ctx, provider.CapArtwork)
		if err != nil {
			return "", err
		}
		a, err := art.Artwork.Artwork(ctx, provider.ArtRef{IDs: series.IDs, Kind: meta.KindSeries, Season: m.Season, Number: m.Episode}, e.Cfg.MetadataLangs)
		if err != nil && !errors.Is(err, provider.ErrNotFound) {
			return "", err
		}
		if ep.Still, err = e.fetchPicture(ctx, art.Artwork, a.Still, j.Dir(), "still"); err != nil {
			return "", err
		}
	}
	if _, err := meta.Save(filepath.Join(j.Dir(), meta.FileName), ep); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s S%02dE%02d: %d credits, %d people", series.Slug, m.Season, m.Episode, len(series.Credits), people), nil
}

// resolveCredits gives every credited person an openkino id: their IMDb
// id, or a stable ok- id. Known people (in people/) need no lookup. The
// people are saved for the people step.
func (e *Env) resolveCredits(ctx context.Context, dir string, credits []provider.Credit) ([]meta.Credit, int, error) {
	known, err := e.knownPeople()
	if err != nil {
		return nil, 0, err
	}
	var entries []personEntry
	byTMDB := map[int64]string{}
	var out []meta.Credit
	var set *provider.Set
	for _, c := range credits {
		if c.Role == meta.RoleActor && c.Order >= maxCast {
			continue
		}
		tmdb := c.Person.TMDB
		id, ok := byTMDB[tmdb]
		if !ok {
			id, ok = known[tmdb]
		}
		if !ok {
			if set == nil {
				if set, err = e.Providers(ctx, provider.CapPeople); err != nil {
					return nil, 0, err
				}
			}
			p, err := set.People.Person(ctx, c.Person, e.Cfg.MetadataLangs)
			switch {
			case errors.Is(err, provider.ErrNotFound):
				p = provider.Person{IDs: c.Person, Name: c.Name}
			case err != nil:
				return nil, 0, err
			}
			id = personID(p.IDs, c.Name)
			if err := e.recordBios(ctx, id, e.Cfg.MetadataLangs, p.Bio); err != nil {
				return nil, 0, err
			}
			entries = append(entries, personEntry{ID: id, Person: p})
		}
		byTMDB[tmdb] = id
		credit := meta.Credit{Person: id, Name: c.Name, Role: c.Role, Character: c.Character, Order: c.Order}
		if !slices.ContainsFunc(out, func(x meta.Credit) bool {
			return x.Person == credit.Person && x.Role == credit.Role && x.Character == credit.Character
		}) {
			out = append(out, credit)
		}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return nil, 0, err
	}
	if err := os.WriteFile(filepath.Join(dir, peopleFile), append(data, '\n'), 0o644); err != nil {
		return nil, 0, err
	}
	return out, len(byTMDB), nil
}

// personID is a person's IMDb id, or an ok- id from their TMDB id (or, with
// neither, their name), the same on every run.
func personID(x meta.IDs, name string) string {
	switch {
	case ids.IsIMDbPerson(x.IMDb):
		return x.IMDb
	case x.TMDB != 0:
		return okID(fmt.Sprintf("tmdb-person:%d", x.TMDB))
	}
	return okID("person:" + name)
}

// knownPeople maps TMDB person ids to the people already in people/.
func (e *Env) knownPeople() (map[int64]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.people != nil {
		return e.people, nil
	}
	e.people = map[int64]string{}
	entries, err := os.ReadDir(e.L.People())
	if errors.Is(err, os.ErrNotExist) {
		return e.people, nil
	}
	if err != nil {
		return nil, err
	}
	for _, ent := range entries {
		p, err := meta.LoadAs[*meta.Person](filepath.Join(e.L.People(), ent.Name(), meta.FileName))
		if err != nil {
			continue
		}
		if p.IDs.TMDB != 0 {
			e.people[p.IDs.TMDB] = p.ID
		}
	}
	return e.people, nil
}
