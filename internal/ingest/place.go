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

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

const stageDir = "place" // in a job's directory: the title folder being assembled

// Place verifies the job, writes the final meta.json and moves the title
// folder into library/. The folder is assembled in the job's place/
// directory first and moved in one step; only then do the source and its
// loose files leave raw/ (by way of the trash). A crash at any point is
// picked up by running place again.
func (e *Env) Place(ctx context.Context, j *job.Job) (string, error) {
	m := j.Match
	stage := filepath.Join(j.Dir(), stageDir)
	dest, err := e.destination(j)
	if err != nil {
		return "", err
	}
	if e.placedAlready(dest, j) {
		return "already in the library at " + e.rel(dest), e.cleanRaw(j)
	}

	name := e.videoName(j)
	video := filepath.Join(stage, name)
	if _, err := os.Stat(video); err != nil {
		video = e.finalVideo(j)
	}
	r, err := e.Prober.Probe(ctx, video)
	if err != nil {
		return "", fmt.Errorf("the video to place: %w: %w", err, ErrFatal)
	}
	if rep := probe.Check(r); !rep.Compliant() && !Deferred(rep) {
		return "", fmt.Errorf("the video does not meet the media spec: %s: %w", rep, ErrFatal)
	}

	doc, err := meta.Load(filepath.Join(j.Dir(), meta.FileName))
	if err != nil {
		return "", err
	}
	p := r.Meta()
	now := e.Now()
	switch x := doc.(type) {
	case *meta.Movie:
		x.Video.File, x.Video.Probe, x.AddedAt = name, &p, now
	case *meta.Episode:
		x.Video.File, x.Video.Probe, x.AddedAt = name, &p, now
	}
	// Chapters come from the source as it came: a remuxed video.mp4 has
	// none. On a second try the source may be in the folder already.
	from := e.abs(j.Source.Path)
	if _, err := os.Stat(from); err != nil {
		from = video
	}
	if v := videoOf(doc); v != nil {
		if err := e.keepChapters(ctx, v, from); err != nil {
			return "", err
		}
	}
	if err := meta.Complete(doc); err != nil {
		return "", fmt.Errorf("meta.json is not complete: %w: %w", err, ErrFatal)
	}

	if _, err := os.Stat(dest); err == nil {
		if !m.Replace {
			return "", fmt.Errorf("%s is already in the library at %s: run identify to choose: %w", VideoID(m), e.rel(dest), ErrNeedsHuman)
		}
		if _, err := e.blob.Trash(e.rel(dest)); err != nil {
			return "", err
		}
	}

	// Assemble the folder.
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	for _, name := range append([]string{"poster.jpg", "backdrop.jpg", "still.jpg", "img", subsDir}, posterFiles(j.Dir())...) {
		if err := renameIfExists(filepath.Join(j.Dir(), name), filepath.Join(stage, name)); err != nil {
			return "", err
		}
	}
	if _, err := meta.Save(filepath.Join(stage, meta.FileName), doc); err != nil {
		return "", err
	}
	if video != filepath.Join(stage, name) {
		if err := e.blob.Move(e.rel(video), e.rel(filepath.Join(stage, name))); err != nil {
			return "", err
		}
	}

	if m.Kind == meta.KindSeries {
		if err := e.placeSeries(j, filepath.Dir(filepath.Dir(dest))); err != nil {
			return "", err
		}
	}
	if err := e.blob.Move(e.rel(stage), e.rel(dest)); err != nil {
		return "", err
	}
	if err := e.cleanRaw(j); err != nil {
		return "", err
	}
	return "placed at " + e.rel(dest), nil
}

// videoName is the video's file name in the library: video.mp4 when the
// job encoded it or the source is an MP4, else video.<the source's
// extension> (a source whose encode is deferred).
func (e *Env) videoName(j *job.Job) string {
	for _, p := range []string{filepath.Join(j.Dir(), EncodedName), filepath.Join(j.Dir(), stageDir, EncodedName)} {
		if _, err := os.Stat(p); err == nil {
			return EncodedName
		}
	}
	ext := strings.ToLower(filepath.Ext(j.Source.Path))
	if !slices.Contains(meta.VideoExts, ext) {
		ext = ".mp4"
	}
	return "video" + ext
}

// destination is where the job's video goes: library/movies/<slug>, or
// <series folder>/sNN/eNN.
func (e *Env) destination(j *job.Job) (string, error) {
	m := j.Match
	if m.Kind != meta.KindSeries {
		if dir, ok := findSlugDir(e.L.Movies(), m.ID); ok {
			return dir, nil
		}
		mv, err := meta.LoadAs[*meta.Movie](filepath.Join(j.Dir(), meta.FileName))
		if err != nil {
			return "", err
		}
		return filepath.Join(e.L.Movies(), mv.Slug), nil
	}
	series, ok := findSlugDir(e.L.Series(), m.ID)
	if !ok {
		s, err := meta.LoadAs[*meta.Series](filepath.Join(j.Dir(), seriesDir, meta.FileName))
		if err != nil {
			return "", err
		}
		series = filepath.Join(e.L.Series(), s.Slug)
	}
	return filepath.Join(series, fmt.Sprintf("s%02d", m.Season), fmt.Sprintf("e%02d", m.Episode)), nil
}

// placedAlready: dest holds this job's video (a crash after the move).
func (e *Env) placedAlready(dest string, j *job.Job) bool {
	d, err := meta.Load(filepath.Join(dest, meta.FileName))
	if err != nil {
		return false
	}
	var v *meta.Video
	switch x := d.(type) {
	case *meta.Movie:
		v = x.Video
	case *meta.Episode:
		v = x.Video
	}
	return v != nil && v.Source != nil && v.Source.OSHash == j.Source.OSHash
}

// placeSeries creates the series folder, or refreshes its meta.json (the
// metadata is newer; the date it was added stays) and adds missing
// pictures.
func (e *Env) placeSeries(j *job.Job, dir string) error {
	src := filepath.Join(j.Dir(), seriesDir)
	s, err := meta.LoadAs[*meta.Series](filepath.Join(src, meta.FileName))
	if err != nil {
		return err
	}
	s.AddedAt = e.Now()
	if old, err := meta.LoadAs[*meta.Series](filepath.Join(dir, meta.FileName)); err == nil {
		s.AddedAt = old.AddedAt
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range append([]string{"poster.jpg", "backdrop.jpg", "img"}, posterFiles(src)...) {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			continue
		}
		if err := renameIfExists(filepath.Join(src, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	// Posters per language the folder has but this job did not bring stay listed.
	for _, f := range posterFiles(dir) {
		l := strings.TrimSuffix(strings.TrimPrefix(f, "poster."), ".jpg")
		if _, ok := s.Posters[l]; !ok {
			if s.Posters == nil {
				s.Posters = map[string]string{}
			}
			s.Posters[l] = f
		}
	}
	// Pictures the folder has but this job did not bring stay named.
	for name, field := range map[string]*string{"poster.jpg": &s.Poster, "backdrop.jpg": &s.Backdrop} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			*field = name
		}
	}
	if err := meta.Complete(s); err != nil {
		return fmt.Errorf("series meta.json: %w: %w", err, ErrFatal)
	}
	_, err = meta.Save(filepath.Join(dir, meta.FileName), s)
	return err
}

// posterFiles are the posters per language in dir (poster.<lang>.jpg).
func posterFiles(dir string) []string {
	paths, _ := filepath.Glob(filepath.Join(dir, "poster.*.jpg"))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	return out
}

// cleanRaw sends what is left of the source in raw/ to the trash: the
// release's folder as one piece (see rawTop), or else just the job's files.
// What else is in such a folder is the release's clutter: screenshots,
// samples, notes, archives.
func (e *Env) cleanRaw(j *job.Job) error {
	paths, err := e.rawLeft(j)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if _, err := e.blob.Trash(p); err != nil {
			return err
		}
	}
	return nil
}

// rawLeft is what of j's source is still in raw/, root-relative: the
// highest folder above it in raw/ that holds nothing else still to ingest
// (see pending), as one piece, or else those of the job's files that are
// still there.
func (e *Env) rawLeft(j *job.Job) ([]string, error) {
	own := map[string]bool{}
	for _, p := range append([]string{j.Source.Path}, j.Source.Extras...) {
		own[e.abs(p)] = true
	}
	raw := e.L.Raw()
	top := ""
	for dir := filepath.Dir(e.abs(j.Source.Path)); strings.HasPrefix(dir, raw+string(filepath.Separator)); dir = filepath.Dir(dir) {
		busy, err := pending(dir, own)
		if errors.Is(err, os.ErrNotExist) {
			continue // gone already: a crash after it was moved
		}
		if err != nil {
			return nil, err
		}
		if busy {
			break
		}
		top = dir
	}
	if top != "" {
		return []string{e.rel(top)}, nil
	}
	var out []string
	for _, p := range append([]string{j.Source.Path}, j.Source.Extras...) {
		if _, err := os.Lstat(e.abs(p)); err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// downloading are the names of files still being downloaded.
var downloading = []string{".part", ".partial", ".crdownload", ".!qb", ".!ut", ".tmp", ".download"}

// pending reports whether dir still holds something ingest may want,
// besides the files in skip: a video that is a title (see notTitle: not
// a sample, an extra or a temporary file), or a file still downloading.
// Anything else (archives, images, notes) is the release's
// clutter: once its video is placed, it goes to the trash with the folder.
func pending(dir string, skip map[string]bool) (bool, error) {
	busy := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || skip[p] {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if (hasExt(p, videoExts) && notTitle(rel, false, fi.Size()) == "") || hasExt(p, downloading) {
			busy = true
			return filepath.SkipAll
		}
		return nil
	})
	return busy, err
}

func renameIfExists(from, to string) error {
	if _, err := os.Lstat(from); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, err := os.Lstat(to); err == nil {
		return nil // moved there before a crash
	}
	return os.Rename(from, to)
}
