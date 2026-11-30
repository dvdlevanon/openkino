package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/hasher"
)

var (
	videoExts    = meta.VideoExts
	subtitleExts = []string{".srt", ".ass", ".ssa", ".sub", ".vtt"}
	reSubsDir    = regexp.MustCompile(`(?i)^sub(s|titles?)?$`) // a subtitle folder beside the video
	reSample     = regexp.MustCompile(`(?i)(^|[ ._\-\[(])sample([ ._\-\])]|$)`)
)

// sampleMax is the size under which a file named "sample" is a sample clip.
const sampleMax = 500 << 20

func hasExt(name string, exts []string) bool {
	return slices.Contains(exts, strings.ToLower(filepath.Ext(name)))
}

// Scan finds videos in raw/ (or under the given paths inside it), groups
// each with its loose subtitles and .nfo, and creates one job per video
// that has none yet. Sample clips are skipped. Running it again creates
// nothing new.
func (e *Env) Scan(ctx context.Context, paths []string) Results {
	if len(paths) == 0 {
		paths = []string{e.L.Raw()}
	}
	whole := len(paths) == 1 && paths[0] == e.L.Raw()
	var out Results
	if whole {
		out = append(out, e.stashFailed()...)
	}
	// Films that came in parts are joined first; parts still waiting for
	// the others get no job.
	joined, wait := e.joinParts(ctx)
	out = append(out, joined...)
	e.partsWaiting = wait
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			out = append(out, Outcome{Item: p, Step: job.StepScan, Status: StatusFailed, Message: err.Error()})
			continue
		}
		if r, err := filepath.Rel(e.L.Raw(), abs); err != nil || strings.HasPrefix(r, "..") {
			out = append(out, Outcome{Item: p, Step: job.StepScan, Status: StatusFailed, Message: "not inside raw/"})
			continue
		}
		out = append(out, e.scanTree(ctx, abs)...)
	}
	if whole {
		out = append(out, e.sweepRaw()...)
	}
	return out
}

// stashFailed takes the sources of failed jobs still in raw/ into their
// folders in failed/: a stop between failing a job and moving its source
// leaves it behind, and jobs failed before that rule left theirs.
func (e *Env) stashFailed() Results {
	var out Results
	failed, _ := subdirs(e.L.Failed())
	for _, d := range failed {
		j, err := job.Load(d, job.Options{Now: e.Now})
		if err != nil {
			continue
		}
		if _, err := os.Lstat(e.abs(j.Source.Path)); err != nil {
			continue
		}
		o := Outcome{Item: j.Source.Path, Step: job.StepScan, Status: StatusDone, Message: "failed earlier: moved out of raw/ to failed/" + j.ID}
		if err := e.stashSource(j, d); err != nil {
			o.Status, o.Message = StatusFailed, "moving it to failed/"+j.ID+": "+err.Error()
		}
		out = append(out, o)
	}
	return out
}

// sweepRaw tidies what placing a title leaves behind when a run stops
// between placing it and cleaning its raw/ folder (Ctrl-C): a folder in
// raw/ that no job comes from, with no video in it and nothing still
// downloading, goes to trash/, whatever else it holds.
func (e *Env) sweepRaw() Results {
	var out Results
	entries, err := os.ReadDir(e.L.Raw())
	if err != nil {
		return append(out, Outcome{Item: "raw/", Step: job.StepScan, Status: StatusFailed, Message: err.Error()})
	}
	used := map[string]bool{} // raw/ folders active jobs come from
	jobs, _ := e.Jobs()
	for _, j := range jobs {
		if parts := strings.SplitN(j.Source.Path, "/", 3); len(parts) == 3 {
			used[parts[1]] = true
		}
	}
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") || used[ent.Name()] {
			continue
		}
		dir := filepath.Join(e.L.Raw(), ent.Name())
		busy, err := pending(dir, nil)
		if err != nil {
			continue
		}
		o := Outcome{Item: e.rel(dir), Step: job.StepScan}
		if !busy {
			if _, err := e.blob.Trash(e.rel(dir)); err != nil {
				o.Status, o.Message = StatusFailed, err.Error()
			} else {
				o.Status, o.Message = StatusDone, "no video left in it (the rest of a placed title): moved to trash/"
			}
			out = append(out, o)
			continue
		}
	}
	return out
}

// extrasDirs are the folders a release keeps its extras in, as Jellyfin,
// Plex and Kodi name them: featurettes, interviews, deleted scenes…
// Their videos are not titles of their own.
var extrasDirs = map[string]bool{
	"featurettes": true, "extras": true, "behind the scenes": true, "deleted scenes": true,
	"interviews": true, "scenes": true, "shorts": true, "trailers": true, "clips": true,
	"other": true, "bonus": true, "bonus features": true, "special features": true,
}

// notTitle says why a video file is not a title to ingest, "" if it is
// one: a sample; an extra, in a folder like Featurettes/ (below the top
// folder, when inRelease: raw/Featurettes/ itself may be anything); or a
// temporary file ("….tmp.mp4", what an interrupted conversion leaves).
// rel is the file's path below the folder looked at.
func notTitle(rel string, inRelease bool, size int64) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	name := parts[len(parts)-1]
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	dirs := parts[:len(parts)-1]
	if inRelease && len(dirs) > 0 {
		dirs = dirs[1:]
	}
	for _, d := range dirs {
		if extrasDirs[strings.ToLower(strings.TrimSpace(d))] {
			return "an extra (" + d + "/)"
		}
	}
	switch {
	case reSample.MatchString(stem) && size < sampleMax:
		return "a sample"
	case strings.HasSuffix(strings.ToLower(stem), ".tmp"):
		return "a temporary file"
	}
	return ""
}

func (e *Env) scanTree(ctx context.Context, root string) Results {
	// Videos by folder, so loose files can be matched to them.
	dirs := map[string][]string{}
	others := map[string][]string{}
	var order []string // folders in the order met, each once
	met := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		dir := filepath.Dir(p)
		if !met[dir] {
			met[dir] = true
			order = append(order, dir)
		}
		switch {
		case hasExt(p, videoExts):
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if rel, err := filepath.Rel(e.L.Raw(), p); err == nil && notTitle(rel, true, fi.Size()) != "" {
				return nil
			}
			dirs[dir] = append(dirs[dir], p)
		case hasExt(p, subtitleExts) || strings.EqualFold(filepath.Ext(p), ".nfo"):
			others[dir] = append(others[dir], p)
		}
		return nil
	})
	if err != nil {
		return Results{{Item: e.rel(root), Step: job.StepScan, Status: StatusFailed, Message: err.Error()}}
	}

	var out Results
	for _, dir := range order {
		videos := slices.DeleteFunc(dirs[dir], func(v string) bool { return e.partsWaiting[v] })
		for _, v := range videos {
			out = append(out, e.scanOne(v, videos, e.extras(dir, v, videos, others)))
		}
	}
	return out
}

// extras are the loose files that belong to video: with one video in the
// folder, every subtitle and .nfo there and in a "Subs" (or "Sub",
// "Subtitles") folder below it;
// with several, those whose names start with the video's.
func (e *Env) extras(dir, video string, videos []string, others map[string][]string) []string {
	var cands []string
	cands = append(cands, others[dir]...)
	for sub, files := range others {
		if filepath.Dir(sub) == dir && reSubsDir.MatchString(filepath.Base(sub)) {
			cands = append(cands, files...)
		}
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(video), filepath.Ext(video)))
	var out []string
	for _, c := range cands {
		name := strings.ToLower(filepath.Base(c))
		if len(videos) == 1 || strings.HasPrefix(name, base+".") || strings.HasPrefix(name, base+"_") {
			out = append(out, e.rel(c))
		}
	}
	slices.Sort(out)
	return out
}

func (e *Env) scanOne(video string, siblings, extras []string) Outcome {
	rel := e.rel(video)
	o := Outcome{Item: rel, Step: job.StepScan}
	fi, err := os.Stat(video)
	if err != nil {
		o.Status, o.Message = StatusFailed, err.Error()
		return o
	}
	hash, err := hasher.OSHash(video)
	if err != nil {
		o.Status, o.Message = StatusFailed, err.Error()
		return o
	}
	release := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	id := job.ID(release, hash)
	if _, err := os.Stat(filepath.Join(e.L.Failed(), id, job.FileName)); err == nil {
		o.Status, o.Message = StatusSkipped, fmt.Sprintf("failed earlier: see failed/%s/reason.txt", id)
		return o
	}
	src := job.Source{Path: rel, Extras: extras, SizeBytes: fi.Size(), OSHash: hash, ReleaseName: release, Siblings: len(siblings)}
	_, err = job.Create(e.JobDir(id), id, src, job.Options{Now: e.Now})
	switch {
	case errors.Is(err, job.ErrExists):
		o.Status, o.Message = StatusSkipped, "job "+id+" exists"
	case err != nil:
		o.Status, o.Message = StatusFailed, err.Error()
	default:
		o.Item, o.Status = id, StatusDone
		o.Message = "new job for " + rel
		if len(extras) > 0 {
			o.Message += fmt.Sprintf(" (+%d loose file(s))", len(extras))
		}
	}
	return o
}
