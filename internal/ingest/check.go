package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/syncmap"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// Problem is one thing check found.
type Problem struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
}

// Check reports library problems: folders without a valid, complete
// meta.json, missing files, videos that do not meet the media spec (by
// what meta.json recorded; deep probes the files again), configured
// subtitle languages with no subtitle (unless a request is queued), people
// and companies no title uses, and jobs waiting for a person.
func (e *Env) Check(ctx context.Context, deep bool) ([]Problem, error) {
	c := &checker{e: e, ctx: ctx, deep: deep, people: map[string]bool{}, companies: map[string]bool{}}
	if st, err := e.State(ctx); err == nil {
		if reqs, err := st.SubtitleRequests(ctx, state.RequestQueued); err == nil {
			c.pending = reqs
		}
	}
	movies, err := subdirs(e.L.Movies())
	if err != nil {
		return nil, err
	}
	for _, d := range movies {
		m, ok := c.load(d, meta.KindMovie)
		if !ok {
			continue
		}
		mv := m.(*meta.Movie)
		c.title(d, &mv.TitleInfo)
		c.video(d, mv.ID, mv.Video)
	}
	series, err := subdirs(e.L.Series())
	if err != nil {
		return nil, err
	}
	for _, d := range series {
		s, ok := c.load(d, meta.KindSeries)
		if !ok {
			continue
		}
		sr := s.(*meta.Series)
		c.title(d, &sr.TitleInfo)
		seasons, _ := subdirs(d)
		for _, sd := range seasons {
			if filepath.Base(sd) == "img" || filepath.Base(sd) == subsDir {
				continue
			}
			eps, _ := subdirs(sd)
			for _, ed := range eps {
				doc, ok := c.load(ed, meta.KindEpisode)
				if !ok {
					continue
				}
				ep := doc.(*meta.Episode)
				if ep.SeriesID != sr.ID {
					c.add(ed, fmt.Sprintf("belongs to series %s, not %s", ep.SeriesID, sr.ID))
				}
				c.files(ed, ep.Still)
				c.video(ed, ep.ID, ep.Video)
			}
		}
	}
	c.orphans(e.L.People(), c.people, "person")
	c.orphans(e.L.Companies(), c.companies, "company")

	jobs, err := e.Jobs()
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		if j.Status == job.StatusNeedsHuman {
			msg := "waits for a person"
			if n := len(j.Errors); n > 0 {
				msg += ": " + j.Errors[n-1].Message
			}
			c.add(j.Dir(), msg)
		}
	}
	failed, _ := subdirs(e.L.Failed())
	for _, d := range failed {
		c.add(d, "failed: see reason.txt (openkino resolve fixes a match)")
	}
	sort.SliceStable(c.out, func(i, j int) bool { return c.out[i].Path < c.out[j].Path })
	return c.out, nil
}

type checker struct {
	e         *Env
	ctx       context.Context
	deep      bool
	pending   []state.SubtitleRequest
	people    map[string]bool
	companies map[string]bool
	out       []Problem
}

func (c *checker) add(path, problem string) {
	c.out = append(c.out, Problem{Path: c.e.rel(path), Problem: problem})
}

func (c *checker) load(dir, kind string) (meta.Doc, bool) {
	d, err := meta.Load(filepath.Join(dir, meta.FileName))
	if errors.Is(err, os.ErrNotExist) {
		c.add(dir, "no meta.json (an orphan folder; gc moves it to the trash)")
		return nil, false
	}
	if err != nil {
		c.add(dir, err.Error())
		return nil, false
	}
	if err := meta.Complete(d); err != nil {
		c.add(dir, "meta.json: "+err.Error())
	}
	want := map[string]bool{
		meta.KindMovie:   isKind[*meta.Movie](d),
		meta.KindSeries:  isKind[*meta.Series](d),
		meta.KindEpisode: isKind[*meta.Episode](d),
	}
	if !want[kind] {
		c.add(dir, "meta.json is not a "+kind)
		return nil, false
	}
	return d, true
}

func isKind[T meta.Doc](d meta.Doc) bool {
	_, ok := d.(T)
	return ok
}

func (c *checker) title(dir string, t *meta.TitleInfo) {
	if t.Slug != "" && filepath.Base(dir) != t.Slug {
		c.add(dir, fmt.Sprintf("folder name differs from the slug %q", t.Slug))
	}
	c.files(dir, t.Poster, t.Backdrop)
	for _, f := range t.Posters {
		c.files(dir, f)
	}
	for _, cr := range t.Credits {
		c.people[cr.Person] = true
		if _, err := os.Stat(filepath.Join(c.e.L.People(), cr.Person, meta.FileName)); err != nil {
			c.add(dir, fmt.Sprintf("credits %s (%s), who is not in people/", cr.Name, cr.Person))
		}
	}
	for _, co := range t.Companies {
		c.companies[co.ID] = true
	}
}

func (c *checker) files(dir string, names ...string) {
	for _, n := range names {
		if n == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			c.add(dir, n+" is listed in meta.json but missing")
		}
	}
}

func (c *checker) video(dir, id string, v *meta.Video) {
	if v == nil {
		return
	}
	path := filepath.Join(dir, v.File)
	if _, err := os.Stat(path); err != nil {
		c.add(dir, v.File+" is missing")
		return
	}
	// A video waiting for its encode is not a problem: queue lists it.
	switch p := v.Probe; {
	case Waiting(v):
	case p != nil && p.Container != "mp4":
		c.add(dir, fmt.Sprintf("%s is %s/%s, not the media spec's mp4/av1", v.File, p.Container, p.Video.Codec))
	}
	if c.deep {
		if r, err := c.e.Prober.Probe(c.ctx, path); err != nil {
			c.add(dir, err.Error())
		} else if rep := probe.Check(r); !rep.Compliant() && !Deferred(rep) {
			c.add(dir, v.File+": "+rep.String())
		}
	}
	have := map[string]bool{}
	for _, s := range v.Subtitles {
		c.files(dir, s.File)
		have[s.Language] = true
	}
	for _, l := range c.e.Cfg.SubtitleLangs {
		if have[l] {
			continue
		}
		if slices.ContainsFunc(c.pending, func(r state.SubtitleRequest) bool { return r.VideoID == id && r.Language == l }) {
			c.add(dir, "no "+l+" subtitles yet (a search is queued)")
			continue
		}
		c.add(dir, "no "+l+" subtitles")
	}
}

func (c *checker) orphans(dir string, used map[string]bool, what string) {
	dirs, _ := subdirs(dir)
	for _, d := range dirs {
		if !used[filepath.Base(d)] {
			c.add(d, "no title credits this "+what+" (gc moves it to the trash)")
		}
	}
}

// FindVideo finds a library video folder by its id (tt…, ok-…, or an
// episode's tt…-s01e04) or by its folder.
func (e *Env) FindVideo(arg string) (string, string, error) {
	if fi, err := os.Stat(arg); err == nil && fi.IsDir() {
		abs, _ := filepath.Abs(arg)
		d, err := meta.Load(filepath.Join(abs, meta.FileName))
		if err != nil {
			return "", "", err
		}
		switch x := d.(type) {
		case *meta.Movie:
			return abs, x.ID, nil
		case *meta.Episode:
			return abs, x.ID, nil
		}
		return "", "", fmt.Errorf("%s is not a movie or an episode folder", arg)
	}
	if series, season, number, ok := ids.ParseEpisode(arg); ok {
		m := &job.Match{Kind: meta.KindSeries, ID: series, Season: season, Episode: number}
		if dir, ok := e.LibraryDir(m); ok {
			return dir, arg, nil
		}
	} else if dir, ok := findSlugDir(e.L.Movies(), arg); ok {
		return dir, arg, nil
	}
	return "", "", fmt.Errorf("no video %q in the library", arg)
}

// SubsExport bakes the sync maps of a video's subtitles into their .vtt
// files and clears the maps; file limits it to one subtitle.
func (e *Env) SubsExport(ctx context.Context, target, file string) (string, error) {
	dir, videoID, err := e.FindVideo(target)
	if err != nil {
		return "", err
	}
	st, err := e.State(ctx)
	if err != nil {
		return "", err
	}
	v, err := videoIn(dir)
	if err != nil {
		return "", err
	}
	var done []string
	for _, s := range v.Subtitles {
		if file != "" && s.File != file {
			continue
		}
		anchors, err := st.SyncMap(ctx, videoID, s.File)
		if err != nil {
			return "", err
		}
		if len(anchors) == 0 {
			continue
		}
		path := filepath.Join(dir, s.File)
		in, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		out, err := syncmap.Export(in, anchors)
		if err != nil {
			return "", fmt.Errorf("%s: %w", s.File, err)
		}
		if err := writeFile(path, out); err != nil {
			return "", err
		}
		if err := st.SetSyncMap(ctx, videoID, s.File, nil); err != nil {
			return "", err
		}
		done = append(done, s.File)
	}
	if len(done) == 0 {
		return "no sync map to export", nil
	}
	return "exported " + strings.Join(done, ", "), nil
}

func videoIn(dir string) (*meta.Video, error) {
	d, err := meta.Load(filepath.Join(dir, meta.FileName))
	if err != nil {
		return nil, err
	}
	switch x := d.(type) {
	case *meta.Movie:
		return x.Video, nil
	case *meta.Episode:
		return x.Video, nil
	}
	return nil, fmt.Errorf("%s: not a movie or an episode", dir)
}
