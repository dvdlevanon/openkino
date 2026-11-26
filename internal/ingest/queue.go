package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// Files of the library encode, in work/.encode/.
const (
	encodeWorkDir = ".encode"
	videoLocksDir = ".locks"     // work/.locks/<video id>/: held while a process changes the video
	speedFile     = "speed.json" // the last encode's average speed, for estimates
	encodingName  = ".video.encoding.mp4"
)

// QueuedVideo is a library video waiting for its encode.
type QueuedVideo struct {
	VideoID    string    `json:"video_id"`
	TitleID    string    `json:"title_id"` // the movie, or the episode's series
	Title      string    `json:"title"`    // "Heat (1995)", "Breaking Bad S01E04"
	Folder     string    `json:"folder"`
	File       string    `json:"file"`
	Codec      string    `json:"codec"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	SizeBytes  int64     `json:"size_bytes"`
	DurationMS int64     `json:"duration_ms"`
	AddedAt    time.Time `json:"added_at"`
	Ordered    bool      `json:"ordered"` // put in place by a person
	// EstimateMS is how long its encode should take, at the last encode's
	// speed; 0 before any encode ran.
	EstimateMS int64 `json:"estimate_ms,omitempty"`
}

// Waiting reports whether a library video still waits for its encode, by
// what meta.json recorded: its video stream is not 10-bit AV1.
func Waiting(v *meta.Video) bool {
	if v == nil || v.Probe == nil {
		return false
	}
	return v.Probe.Video.Codec != "av1" || v.Probe.Video.BitDepth != 10
}

// libVideo is a movie's or an episode's video in the library.
type libVideo struct {
	dir, id, titleID, title string
	language                string // the title's original language (ISO 639-1), "" if unknown
	doc                     meta.Doc
	video                   *meta.Video
	added                   time.Time
}

// libraryVideos lists the library's videos; folders that do not load are
// left out (check reports them). With a cache (the server's), unchanged
// meta.json files are not read again.
func (e *Env) libraryVideos(cache *metaCache) ([]libVideo, error) {
	if cache != nil {
		cache.begin()
		defer cache.end()
	}
	var out []libVideo
	movies, err := subdirs(e.L.Movies())
	if err != nil {
		return nil, err
	}
	for _, d := range movies {
		mv, err := loadAs[*meta.Movie](cache, filepath.Join(d, meta.FileName))
		if err != nil {
			continue
		}
		title := meta.PickText(mv.Text, e.Cfg.MetadataLangs).Title
		if mv.Year != 0 {
			title = fmt.Sprintf("%s (%d)", title, mv.Year)
		}
		out = append(out, libVideo{dir: d, id: mv.ID, titleID: mv.ID, title: title, language: mv.OriginalLanguage,
			doc: mv, video: mv.Video, added: mv.AddedAt})
	}
	series, err := subdirs(e.L.Series())
	if err != nil {
		return nil, err
	}
	for _, d := range series {
		s, err := loadAs[*meta.Series](cache, filepath.Join(d, meta.FileName))
		if err != nil {
			continue
		}
		name := meta.PickText(s.Text, e.Cfg.MetadataLangs).Title
		seasons, _ := subdirs(d)
		for _, sd := range seasons {
			eps, _ := subdirs(sd)
			for _, ed := range eps {
				ep, err := loadAs[*meta.Episode](cache, filepath.Join(ed, meta.FileName))
				if err != nil {
					continue
				}
				out = append(out, libVideo{dir: ed, id: ep.ID, titleID: s.ID, language: s.OriginalLanguage, doc: ep, video: ep.Video, added: ep.AddedAt,
					title: fmt.Sprintf("%s S%02dE%02d", name, ep.Season, ep.Number)})
			}
		}
	}
	return out, nil
}

// EncodeQueue lists the library videos waiting for their encode, in the
// order encode.sh takes them: as people ordered them in the UI, then the
// rest oldest first.
func (e *Env) EncodeQueue(ctx context.Context) ([]QueuedVideo, error) {
	videos, err := e.libraryVideos(&e.metas)
	if err != nil {
		return nil, err
	}
	st, err := e.State(ctx)
	if err != nil {
		return nil, err
	}
	order, err := st.EncodeOrder(ctx)
	if err != nil {
		return nil, err
	}
	speed := e.lastSpeed()
	var out []QueuedVideo
	for _, v := range videos {
		if !Waiting(v.video) {
			continue
		}
		p := v.video.Probe
		q := QueuedVideo{
			VideoID: v.id, TitleID: v.titleID, Title: v.title, Folder: e.rel(v.dir), File: v.video.File,
			Codec: p.Video.Codec, Width: p.Video.Width, Height: p.Video.Height, SizeBytes: p.SizeBytes,
			DurationMS: p.DurationMS, AddedAt: v.added, Ordered: slices.Contains(order, v.id),
		}
		if speed > 0 {
			q.EstimateMS = int64(float64(p.DurationMS) / speed)
		}
		out = append(out, q)
	}
	pos := func(id string) int {
		if i := slices.Index(order, id); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(out, func(a, b QueuedVideo) int {
		if d := pos(a.VideoID) - pos(b.VideoID); d != 0 {
			return d
		}
		if c := a.AddedAt.Compare(b.AddedAt); c != 0 {
			return c
		}
		return strings.Compare(a.VideoID, b.VideoID)
	})
	return out, nil
}

// SetEncodeOrder saves the order people gave the queue: videoIDs first, in
// that order. Ids not waiting for an encode are refused.
func (e *Env) SetEncodeOrder(ctx context.Context, videoIDs []string) error {
	queue, err := e.EncodeQueue(ctx)
	if err != nil {
		return err
	}
	for _, id := range videoIDs {
		if !slices.ContainsFunc(queue, func(q QueuedVideo) bool { return q.VideoID == id }) {
			return fmt.Errorf("%s does not wait for an encode: %w", id, ErrNotQueued)
		}
	}
	st, err := e.State(ctx)
	if err != nil {
		return err
	}
	return st.SetEncodeOrder(ctx, videoIDs)
}

// ErrNotQueued means the video does not wait for an encode.
var ErrNotQueued = errors.New("not in the encode queue")

// ErrEncodeRunning means another encode runs (encode.sh elsewhere): only
// one at a time.
var ErrEncodeRunning = errors.New("another encode is running (only one at a time)")

// ErrVideoBusy means another process is changing this video now (the audio
// stopgap while encoding, or the encode while making a stopgap).
var ErrVideoBusy = errors.New("another process is working on this video now")

// lockVideo holds a library video while it is changed, so the encode and
// the audio stopgap, which may run at the same time, never touch the same
// video.
func (e *Env) lockVideo(videoID string) (func() error, error) {
	dir := filepath.Join(e.L.Work(), videoLocksDir, videoID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	unlock, err := job.Lock(dir)
	if errors.Is(err, job.ErrLocked) {
		return nil, fmt.Errorf("%s: %w", videoID, ErrVideoBusy)
	}
	return unlock, err
}

// EncodeWorkDir is where the library encode keeps its lock and progress.
func (e *Env) EncodeWorkDir() string { return filepath.Join(e.L.Work(), encodeWorkDir) }

// EncodeRunning returns the library encode's progress while one runs.
func (e *Env) EncodeRunning() (StepProgress, bool) {
	dir := e.EncodeWorkDir()
	if !job.Held(dir) {
		return StepProgress{}, false
	}
	p, ok := LoadProgress(dir)
	if !ok {
		return StepProgress{Step: job.StepEncode}, true
	}
	return p, true
}

// EncodeVideo encodes a library video that waits for its encode: the AV1
// file is written next to the source, verified (it meets the media spec
// and lasts as long), swapped in as video.mp4, meta.json updated, and the
// source deleted (not trashed: one copy at all times). Only one runs at a
// time. A crash or Ctrl-C leaves the source as it was; the next run starts
// over, or finishes a swap that was cut short.
func (e *Env) EncodeVideo(ctx context.Context, videoID string) (string, error) {
	work := e.EncodeWorkDir()
	if err := os.MkdirAll(work, 0o755); err != nil {
		return "", err
	}
	unlock, err := job.Lock(work)
	if errors.Is(err, job.ErrLocked) {
		return "", ErrEncodeRunning
	}
	if err != nil {
		return "", err
	}
	defer unlock() //nolint:errcheck // the lock goes with the process anyway
	unlockVideo, err := e.lockVideo(videoID)
	if err != nil {
		return "", err
	}
	defer unlockVideo() //nolint:errcheck // as above

	dir, _, err := e.FindVideo(videoID)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, meta.FileName)
	doc, err := meta.Load(path)
	if err != nil {
		return "", err
	}
	v := videoOf(doc)
	if v == nil {
		return "", fmt.Errorf("%s: meta.json has no video", videoID)
	}
	src := filepath.Join(dir, v.File)
	final := filepath.Join(dir, EncodedName)
	tmp := filepath.Join(dir, encodingName)
	if err := e.keepChapters(ctx, v, src); err != nil {
		return "", err
	}

	// A swap cut short: video.mp4 is the verified encode, the source still there.
	if v.File != EncodedName {
		if r, err := e.verified(ctx, final, v.Probe); err == nil {
			return e.swapIn(dir, path, doc, v, src, final, r, "finished an encode cut short")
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
	if rep.Compliant() {
		p := r.Meta()
		v.Probe = &p
		if _, err := meta.Save(path, doc); err != nil {
			return "", err
		}
		return "already meets the media spec", nil
	}
	need := uint64(float64(r.SizeBytes)*1.1) + 1<<30
	if err := diskspace.Check(dir, need); err != nil {
		return "", err
	}
	enc := e.Encoder()
	enc.Progress = e.progressTo(videoID, work, enc.Progress)
	defer clearProgress(work)
	started := time.Now()
	if _, err := enc.Encode(ctx, src, tmp, r, rep); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	out, err := e.verified(ctx, tmp, &meta.Probe{DurationMS: r.DurationMS})
	if err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%s: the encoded file is not kept: %w; the source is kept", videoID, err)
	}
	if took := time.Since(started); took > 0 {
		e.saveSpeed(float64(r.DurationMS) / float64(took.Milliseconds()))
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("encoded (%s): %s → %s in %s", rep, sizeText(r.SizeBytes), sizeText(out.SizeBytes), time.Since(started).Round(time.Second))
	return e.swapIn(dir, path, doc, v, src, final, out, msg)
}

// keepChapters records the chapters of src (the video as it came) in v,
// unless v has them already: the MP4 the library gets carries none (see
// encode). A file whose chapters cannot be read is logged and goes on.
func (e *Env) keepChapters(ctx context.Context, v *meta.Video, src string) error {
	if v.Chapters != nil {
		return nil
	}
	cs, err := e.Prober.Chapters(ctx, src)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		e.Log.Warn("chapters not read", "file", e.rel(src), "err", err)
		return nil
	}
	for _, c := range cs {
		v.Chapters = append(v.Chapters, meta.Chapter{StartMS: c.StartMS, EndMS: c.EndMS, Title: c.Title})
	}
	return nil
}

// swapIn records the new video.mp4 (an encode or a stopgap) in meta.json, then deletes the
// source (unless it was video.mp4 itself, which the encode replaced).
func (e *Env) swapIn(dir, path string, doc meta.Doc, v *meta.Video, src, final string, r *probe.Result, msg string) (string, error) {
	p := r.Meta()
	v.File, v.Probe = EncodedName, &p
	if _, err := meta.Save(path, doc); err != nil {
		return "", err
	}
	if src != final {
		if err := removeIfExists(src); err != nil {
			return "", err
		}
	}
	e.Log.Info("video.mp4 swapped in", "folder", e.rel(dir), "what", msg)
	return msg, nil
}

// verified probes an encoded file: it must meet the media spec and last as
// long as want (within 2 seconds or 0.5%). The error says what is wrong.
func (e *Env) verified(ctx context.Context, file string, want *meta.Probe) (*probe.Result, error) {
	if want == nil {
		return nil, errors.New("the source's length is not known")
	}
	if _, err := os.Stat(file); err != nil {
		return nil, err
	}
	r, err := e.Prober.Probe(ctx, file)
	if err != nil {
		return nil, err
	}
	if rep := probe.Check(r); !rep.Compliant() {
		return nil, fmt.Errorf("it does not meet the media spec: %s", rep)
	}
	diff := r.DurationMS - want.DurationMS
	if diff < 0 {
		diff = -diff
	}
	if diff > max(2000, want.DurationMS/200) {
		return nil, fmt.Errorf("it lasts %s, the source %s", clock(r.DurationMS), clock(want.DurationMS))
	}
	return r, nil
}

// clock is a length as h:mm:ss.
func clock(ms int64) string {
	s := (ms + 500) / 1000
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

func videoOf(d meta.Doc) *meta.Video {
	switch x := d.(type) {
	case *meta.Movie:
		return x.Video
	case *meta.Episode:
		return x.Video
	}
	return nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func sizeText(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// lastSpeed is the last library encode's speed (video time per wall-clock
// time), or 0 when none ran yet.
func (e *Env) lastSpeed() float64 {
	data, err := os.ReadFile(filepath.Join(e.EncodeWorkDir(), speedFile))
	if err != nil {
		return 0
	}
	var s struct {
		Speed float64 `json:"speed"`
	}
	if json.Unmarshal(data, &s) != nil || s.Speed <= 0 {
		return 0
	}
	return s.Speed
}

func (e *Env) saveSpeed(speed float64) {
	data, _ := json.Marshal(struct {
		Speed float64 `json:"speed"`
	}{speed})
	if err := writeFile(filepath.Join(e.EncodeWorkDir(), speedFile), data); err != nil {
		e.Log.Warn("saving the encode speed", "err", err)
	}
}
