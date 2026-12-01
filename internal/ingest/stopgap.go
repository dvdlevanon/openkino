package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/lang"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
	"github.com/dvdlevanon/openkino/internal/tool/encode"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// stopgapName is the stopgap being written, next to the source.
const stopgapName = ".video.stopgap.mp4"

// stopgapWorkDir (in work/) holds the stopgaps' lock and progress: one
// process makes stopgaps at a time, beside an encode.
const stopgapWorkDir = ".audio"

// BrowserAudio are the audio codecs browsers play.
var BrowserAudio = []string{"aac", "mp3", "opus", "flac"}

// stopgapReasons says why a library video that waits for its encode needs
// a stopgap now: audio the browser cannot play (AC3, DTS, TrueHD: the
// picture plays, silent), or a first track not in the title's original
// language (browsers play the first track). Empty means it needs none.
func stopgapReasons(v *meta.Video, original string) []string {
	if !Waiting(v) || len(v.Probe.Audio) == 0 {
		return nil
	}
	var why []string
	var codecs []string
	for _, a := range v.Probe.Audio {
		if !slices.Contains(BrowserAudio, a.Codec) && !slices.Contains(codecs, a.Codec) {
			codecs = append(codecs, a.Codec)
		}
	}
	if len(codecs) > 0 {
		why = append(why, "audio the browser does not play ("+strings.Join(codecs, ", ")+")")
	}
	if original != "" && v.Probe.Audio[0].Language != original &&
		slices.ContainsFunc(v.Probe.Audio, func(a meta.AudioStream) bool { return a.Language == original }) {
		why = append(why, "the "+lang.Name(original)+" track first")
	}
	return why
}

// Stopgaps makes the library videos that wait for their encode playable in
// the meantime (see Stopgap): those of targets (video or title ids), or
// all. With dryRun it only says what it would do. It runs beside
// encode.sh, locking each video it changes; a video being encoded is
// skipped (its encode fixes the audio).
func (e *Env) Stopgaps(ctx context.Context, targets []string, dryRun bool) (Results, error) {
	all, err := e.libraryVideos(nil)
	if err != nil {
		return nil, err
	}
	// A target is a video id, a title id or a title's folder name.
	is := func(v libVideo, t string) bool {
		folder := v.dir
		if v.id != v.titleID {
			folder = filepath.Dir(filepath.Dir(v.dir)) // series/<folder>/s01/e04
		}
		return t == v.id || t == v.titleID || t == filepath.Base(folder)
	}
	var todo []libVideo
	for _, t := range targets {
		if !slices.ContainsFunc(all, func(v libVideo) bool { return is(v, t) }) {
			return nil, fmt.Errorf("%s: not in the library", t)
		}
	}
	for _, v := range all {
		if len(targets) > 0 && !slices.ContainsFunc(targets, func(t string) bool { return is(v, t) }) {
			continue
		}
		if len(stopgapReasons(v.video, v.language)) > 0 {
			todo = append(todo, v)
		}
	}
	var res Results
	if dryRun {
		for _, v := range todo {
			res = append(res, Outcome{Item: v.id, Step: "audio", Status: StatusSkipped,
				Message: "would make a stopgap: " + strings.Join(stopgapReasons(v.video, v.language), "; ")})
		}
		return res, nil
	}
	if len(todo) == 0 {
		return res, nil
	}
	work := filepath.Join(e.L.Work(), stopgapWorkDir)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, err
	}
	unlock, err := job.Lock(work)
	if errors.Is(err, job.ErrLocked) {
		return Results{{Item: "audio", Step: "audio", Status: StatusSkipped,
			Message: fmt.Sprintf("another process makes stopgaps now; %d video(s) wait for one: run this again after it", len(todo))}}, nil
	}
	if err != nil {
		return nil, err
	}
	defer unlock() //nolint:errcheck // the lock goes with the process anyway
	for _, v := range todo {
		o := Outcome{Item: v.id, Step: "audio", Status: StatusDone}
		o.Message, err = e.stopgapLocked(ctx, v, work)
		switch {
		case errors.Is(err, ErrVideoBusy):
			o.Status, o.Message = StatusSkipped, "being encoded now: its encode fixes the audio"
		case err != nil:
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			o.Status, o.Message = StatusFailed, err.Error()
		}
		res = append(res, o)
	}
	return res, ctx.Err()
}

// stopgapLocked makes one stopgap with the video locked, its progress in work.
func (e *Env) stopgapLocked(ctx context.Context, lv libVideo, work string) (string, error) {
	unlock, err := e.lockVideo(lv.id)
	if err != nil {
		return "", err
	}
	defer unlock() //nolint:errcheck // the lock goes with the process anyway
	return e.stopgap(ctx, lv, work)
}

// stopgap rewrites one library video with its video stream copied and its
// audio made playable (AAC, channels kept) with the original language's
// track first, as video.mp4. Like an encode, it is verified (as long as
// the source, every track playable) before it replaces the source, which
// is then deleted; the video stays in the encode queue, and its encode
// later copies this audio. A swap cut short is finished on the next run.
func (e *Env) stopgap(ctx context.Context, lv libVideo, work string) (string, error) {
	v := lv.video
	path := filepath.Join(lv.dir, meta.FileName)
	src := filepath.Join(lv.dir, v.File)
	if err := e.keepChapters(ctx, v, src); err != nil {
		return "", err
	}
	final := filepath.Join(lv.dir, EncodedName)
	tmp := filepath.Join(lv.dir, stopgapName)
	why := strings.Join(stopgapReasons(v, lv.language), "; ")

	if v.File != EncodedName {
		if r, ok := e.stopgapDone(ctx, final, v.Probe.DurationMS, len(v.Probe.Audio)); ok {
			return e.swapIn(lv.dir, path, lv.doc, v, src, final, r, "finished a stopgap cut short")
		}
		if err := removeIfExists(final); err != nil {
			return "", err
		}
	}
	if err := removeIfExists(tmp); err != nil {
		return "", err
	}
	r, err := e.Prober.Probe(ctx, src)
	if err != nil {
		return "", err
	}
	rep := probe.Check(r)
	if rep.Fatal != "" {
		return "", fmt.Errorf("%s: %s", v.File, rep.Fatal)
	}
	if err := diskspace.Check(lv.dir, uint64(r.SizeBytes)+1<<30); err != nil {
		return "", err
	}
	enc := e.Encoder()
	enc.Progress = e.progressTo(lv.id, work, enc.Progress)
	defer clearProgress(work)
	shape := encode.Shape{CopyVideo: true, FirstAudio: lv.language}
	if _, err := enc.EncodeShaped(ctx, src, tmp, r, rep, shape); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%w; the source is kept as it was", err)
	}
	out, ok := e.stopgapDone(ctx, tmp, r.DurationMS, len(r.Audio))
	if !ok {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%s: the stopgap is not as long as the source or its audio is not playable; the source is kept", lv.id)
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	return e.swapIn(lv.dir, path, lv.doc, v, src, final, out, "stopgap until the encode: "+why)
}

// stopgapDone probes a stopgap: an MP4 as long as the source (within 2
// seconds or 0.5%), with all its audio tracks, each one AAC.
func (e *Env) stopgapDone(ctx context.Context, file string, wantMS int64, tracks int) (*probe.Result, bool) {
	if _, err := os.Stat(file); err != nil {
		return nil, false
	}
	r, err := e.Prober.Probe(ctx, file)
	if err != nil || len(r.Audio) != tracks || r.Container != "mp4" {
		return nil, false
	}
	for _, a := range r.Audio {
		if a.Codec != "aac" {
			return nil, false
		}
	}
	diff := r.DurationMS - wantMS
	if diff < 0 {
		diff = -diff
	}
	return r, diff <= max(2000, wantMS/200)
}
