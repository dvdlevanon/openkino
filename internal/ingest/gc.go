package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/outside"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// GCOptions says what gc does.
type GCOptions struct {
	DryRun bool // list, change nothing
	Purge  bool // also delete trash older than the configured days
	Now    bool // with Purge: empty the trash at once
}

// GCAction is one thing gc did (or would do).
type GCAction struct {
	Path   string `json:"path"`
	Action string `json:"action"` // "trash", "remove empty folder", "purge"
	Why    string `json:"why"`
}

// GC cleans up, moving everything to trash/ first: unchosen subtitle
// candidates of titles with a confirmed choice once the title is older
// than the trash period; folders without meta.json; half-finished jobs
// older than that; temporary files; people and companies no title refers
// to. Empty folders are removed. --purge deletes old trash.
func (e *Env) GC(ctx context.Context, opts GCOptions) ([]GCAction, error) {
	keep := time.Duration(e.Cfg.TrashDays) * 24 * time.Hour
	cutoff := e.Now().Add(-keep)
	var acts []GCAction
	add := func(path, action, why string) {
		acts = append(acts, GCAction{Path: e.rel(path), Action: action, Why: why})
	}

	st, err := e.State(ctx)
	if err != nil {
		return nil, err
	}
	people, companies := map[string]bool{}, map[string]bool{}
	var subEdits []subEdit

	title := func(t *meta.TitleInfo) {
		for _, c := range t.Credits {
			people[c.Person] = true
		}
		for _, c := range t.Companies {
			companies[c.ID] = true
		}
	}
	video := func(dir, videoID, seriesID string, added time.Time, v *meta.Video) error {
		if v == nil || added.After(cutoff) {
			return nil
		}
		choices, err := st.SubtitleChoices(ctx, videoID)
		if err != nil {
			return err
		}
		if seriesID != "" {
			more, err := st.SubtitleChoices(ctx, seriesID)
			if err != nil {
				return err
			}
			choices = append(choices, more...)
		}
		// Per language: with a confirmed choice, the others can go.
		var drop []string
		for _, s := range v.Subtitles {
			if confirmedOther(choices, s) {
				drop = append(drop, s.File)
				add(filepath.Join(dir, s.File), "trash", fmt.Sprintf("an unchosen %s candidate; a %s subtitle is confirmed", s.Language, s.Language))
			}
		}
		if len(drop) > 0 {
			subEdits = append(subEdits, subEdit{dir: dir, drop: drop})
		}
		return nil
	}

	movies, err := subdirs(e.L.Movies())
	if err != nil {
		return nil, err
	}
	for _, d := range movies {
		m, err := meta.LoadAs[*meta.Movie](filepath.Join(d, meta.FileName))
		if errors.Is(err, fs.ErrNotExist) {
			add(d, "trash", "a library folder without meta.json")
			continue
		}
		if err != nil {
			continue // check reports it; gc never guesses
		}
		title(&m.TitleInfo)
		if err := video(d, m.ID, "", m.AddedAt, m.Video); err != nil {
			return nil, err
		}
	}
	series, err := subdirs(e.L.Series())
	if err != nil {
		return nil, err
	}
	for _, d := range series {
		s, err := meta.LoadAs[*meta.Series](filepath.Join(d, meta.FileName))
		if errors.Is(err, fs.ErrNotExist) {
			add(d, "trash", "a library folder without meta.json")
			continue
		}
		if err != nil {
			continue
		}
		title(&s.TitleInfo)
		eps, _ := filepath.Glob(filepath.Join(d, "s*", "e*"))
		for _, ed := range eps {
			ep, err := meta.LoadAs[*meta.Episode](filepath.Join(ed, meta.FileName))
			if errors.Is(err, fs.ErrNotExist) {
				add(ed, "trash", "an episode folder without meta.json")
				continue
			}
			if err != nil {
				continue
			}
			if err := video(ed, ep.ID, s.ID, ep.AddedAt, ep.Video); err != nil {
				return nil, err
			}
		}
	}
	for _, x := range []struct {
		dir  string
		used map[string]bool
		what string
	}{{e.L.People(), people, "person"}, {e.L.Companies(), companies, "company"}} {
		dirs, err := subdirs(x.dir)
		if err != nil {
			return nil, err
		}
		for _, d := range dirs {
			if !x.used[filepath.Base(d)] {
				add(d, "trash", "no title credits this "+x.what)
			}
		}
	}

	// Cards of titles no shelf lacks any more: placed, or off every shelf.
	wanted, lib, err := e.wantedCards()
	if err != nil {
		return nil, err
	}
	cards, err := subdirs(e.L.Missing())
	if err != nil {
		return nil, err
	}
	for _, d := range cards {
		var c outside.Card
		if err := outside.Load(filepath.Join(d, outside.CardFile), &c); err != nil {
			continue
		}
		switch {
		case lib.tmdb[c.IDs.TMDB] || c.IDs.IMDb != "" && lib.imdb[c.IDs.IMDb]:
			add(d, "trash", "a missing title's card; the title is in the library now")
		case !wanted.tmdb[c.IDs.TMDB] && !wanted.imdb[c.IDs.IMDb]:
			add(d, "trash", "a missing title's card no shelf wants")
		}
	}

	jobs, err := e.Jobs()
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		if j.UpdatedAt.Before(cutoff) && j.Status != job.StatusDone {
			add(j.Dir(), "trash", fmt.Sprintf("a half-finished job, untouched since %s", j.UpdatedAt.Format(time.DateOnly)))
		}
	}
	for _, top := range []string{e.L.Library(), e.L.Work(), e.L.People(), e.L.Companies(), e.L.DB()} {
		_ = filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // an unreadable folder is skipped, not fatal
			}
			n := d.Name()
			if strings.HasSuffix(n, ".tmp") || strings.HasSuffix(n, ".partial") || strings.HasSuffix(n, ".new") ||
				strings.HasSuffix(n, ".new-wal") || strings.HasSuffix(n, ".new-shm") {
				if fi, err := d.Info(); err == nil && fi.ModTime().Before(e.Now().Add(-24*time.Hour)) {
					add(p, "trash", "a temporary file left over")
				}
			}
			return nil
		})
	}

	if !opts.DryRun {
		for _, a := range acts {
			if _, err := e.blob.Trash(a.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return acts, err
			}
		}
		for _, se := range subEdits {
			if err := se.apply(); err != nil {
				return acts, err
			}
		}
	}

	// Empty folders (raw/ after placing, library/ after trashing); the
	// layout's own folders stay, and so does anything trashed above.
	layoutDirs := e.L.Dirs()
	trashed := map[string]bool{}
	for _, a := range acts {
		trashed[a.Path] = true
	}
	for _, top := range []string{e.L.Raw(), e.L.Library(), e.L.Work(), e.L.Failed()} {
		for _, d := range emptyDirs(top) {
			if slices.Contains(layoutDirs, d) || trashed[e.rel(d)] {
				continue
			}
			acts = append(acts, GCAction{Path: e.rel(d), Action: "remove empty folder", Why: "empty"})
			if !opts.DryRun {
				_ = os.Remove(d)
			}
		}
	}

	if opts.Purge {
		k := keep
		if opts.Now {
			k = 0
		}
		if opts.DryRun {
			acts = append(acts, GCAction{Path: "trash", Action: "purge", Why: fmt.Sprintf("trash older than %d days", e.Cfg.TrashDays)})
		} else {
			purged, err := e.blob.Purge(k)
			for _, p := range purged {
				acts = append(acts, GCAction{Path: p, Action: "purge", Why: "trash past its time"})
			}
			if err != nil {
				return acts, err
			}
		}
	}
	return acts, nil
}

// confirmedOther: a person confirmed another subtitle in s's language.
func confirmedOther(choices []state.SubtitleChoice, s meta.Subtitle) bool {
	return slices.ContainsFunc(choices, func(c state.SubtitleChoice) bool {
		return c.Confirmed && c.Language == s.Language && c.File != s.File
	})
}

// subEdit removes trashed candidates from a meta.json.
type subEdit struct {
	dir  string
	drop []string
}

func (se subEdit) apply() error {
	path := filepath.Join(se.dir, meta.FileName)
	d, err := meta.Load(path)
	if err != nil {
		return err
	}
	var v *meta.Video
	switch x := d.(type) {
	case *meta.Movie:
		v = x.Video
	case *meta.Episode:
		v = x.Video
	}
	if v == nil {
		return nil
	}
	v.Subtitles = slices.DeleteFunc(v.Subtitles, func(s meta.Subtitle) bool { return slices.Contains(se.drop, s.File) })
	_, err = meta.Save(path, d)
	return err
}

// emptyDirs lists folders under top (not top itself) that hold nothing,
// deepest first, counting folders that only hold empty folders.
func emptyDirs(top string) []string {
	var all []string
	_ = filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != top {
			all = append(all, p)
		}
		return nil
	})
	slices.SortFunc(all, func(a, b string) int {
		return strings.Count(b, string(os.PathSeparator)) - strings.Count(a, string(os.PathSeparator))
	})
	gone := map[string]bool{}
	var out []string
	for _, d := range all {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		empty := true
		for _, ent := range entries {
			if !ent.IsDir() || !gone[filepath.Join(d, ent.Name())] {
				empty = false
				break
			}
		}
		if empty {
			gone[d] = true
			out = append(out, d)
		}
	}
	return out
}
