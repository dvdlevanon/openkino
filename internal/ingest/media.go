package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/langdetect"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
	"github.com/dvdlevanon/openkino/internal/tool/encode"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

// EncodedName is the encoder's output in a job's directory.
const EncodedName = "video.mp4"

// Probe checks the job's source against the media spec. A source that can
// never be used (Dolby Vision 5, cut short) fails the job for a person.
func (e *Env) Probe(ctx context.Context, j *job.Job) (string, error) {
	r, err := e.Prober.Probe(ctx, e.abs(j.Source.Path))
	if errors.Is(err, probe.ErrNotVideo) {
		return "", fmt.Errorf("%w: %w", err, ErrFatal)
	}
	if err != nil {
		return "", err
	}
	rep := probe.Check(r)
	if rep.Fatal != "" {
		return "", fmt.Errorf("%s: %w", rep.Fatal, ErrFatal)
	}
	return rep.String(), nil
}

// ProbeFile describes any video file against the media spec, for "probe
// <file>" outside a job.
func (e *Env) ProbeFile(ctx context.Context, path string) (*probe.Result, probe.Report, error) {
	r, err := e.Prober.Probe(ctx, path)
	if err != nil {
		return nil, probe.Report{}, err
	}
	return r, probe.Check(r), nil
}

// finalVideo is the file place will move into the library: the encoder's
// output, or the source itself when it already met the spec.
func (e *Env) finalVideo(j *job.Job) string {
	enc := filepath.Join(j.Dir(), EncodedName)
	if _, err := os.Stat(enc); err == nil {
		return enc
	}
	return e.abs(j.Source.Path)
}

// Encode makes the source meet the media spec, touching only what probe
// rejects: a compliant source is kept as is, one that needs a new
// container is remuxed. Free space is checked first. Text subtitles inside
// the source are extracted for the subtitle steps.
func (e *Env) Encode(ctx context.Context, j *job.Job) (string, error) {
	src := e.abs(j.Source.Path)
	r, err := e.Prober.Probe(ctx, src)
	if err != nil {
		return "", err
	}
	rep := probe.Check(r)
	if rep.Fatal != "" {
		return "", fmt.Errorf("%s: %w", rep.Fatal, ErrFatal)
	}
	enc := e.Encoder()
	n, err := e.extractEmbedded(ctx, j, enc, src, r)
	if err != nil {
		return "", err
	}
	subs := ""
	if n > 0 {
		subs = fmt.Sprintf("; %d subtitle stream(s) extracted", n)
	}

	out := filepath.Join(j.Dir(), EncodedName)
	if rep.Compliant() {
		return "already meets the media spec: kept as is" + subs, nil
	}
	if _, err := os.Stat(out); err == nil {
		// Done before a crash, after the rename: keep it if it is good.
		if r2, err := e.Prober.Probe(ctx, out); err == nil && probe.Check(r2).Compliant() {
			return "already encoded" + subs, nil
		}
		if err := os.Remove(out); err != nil {
			return "", err
		}
	}
	need := uint64(float64(j.Source.SizeBytes)*1.1) + 1<<30
	if err := diskspace.Check(j.Dir(), need); err != nil {
		return "", err
	}
	enc.Progress = e.reportProgress(j, enc.Progress)
	defer clearProgress(j.Dir())
	plan, err := enc.Encode(ctx, src, out, r, rep)
	if err != nil {
		return "", err
	}
	return plan.Mode + ": " + rep.String() + subs, nil
}

// extractEmbedded writes the source's text subtitles to subs-src/ and adds
// them to the candidates.
func (e *Env) extractEmbedded(ctx context.Context, j *job.Job, enc encode.Encoder, src string, r *probe.Result) (int, error) {
	dir := filepath.Join(j.Dir(), subsSrcDir)
	got, err := enc.ExtractSubtitles(ctx, src, dir, r)
	if err != nil {
		return 0, err
	}
	if len(got) == 0 {
		return 0, nil
	}
	cs, err := loadCandidates(j.Dir())
	if err != nil {
		return 0, err
	}
	for _, x := range got {
		language := x.Stream.Language
		if language == "" {
			// Untagged: tell its language now, so subs fetch knows the
			// release already covers it.
			language = e.detectFile(x.Path)
		}
		cs.add(candidate{
			Raw: filepath.Base(x.Path), Source: meta.SourceEmbedded, SourceID: strconv.Itoa(x.Stream.Index),
			Language: language, ReleaseName: j.Source.ReleaseName, FPS: r.Video.FPS,
			Note: strings.TrimSpace(x.Stream.Title),
		})
	}
	return len(got), cs.save(j.Dir())
}

// detectFile tells the language of a subtitle file, or "" if unsure.
func (e *Env) detectFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	res, err := subconv.Convert(subconv.Input{Data: data, Format: formatOf(path), Languages: e.Cfg.SubtitleLangs})
	if err != nil {
		return ""
	}
	var text strings.Builder
	for _, c := range res.Cues {
		text.WriteString(c.Text + "\n")
	}
	if d := (langdetect.Rules{}).Detect(text.String()); d.Confidence >= 0.5 {
		return d.Language
	}
	return ""
}

// reportProgress passes an encode's progress on: to the log (next), to
// OnProgress, and every few seconds to the job's progress file.
func (e *Env) reportProgress(j *job.Job, next func(encode.Progress)) func(encode.Progress) {
	started := e.Now().UTC()
	var saved time.Time
	return func(p encode.Progress) {
		if next != nil {
			next(p)
		}
		sp := StepProgress{Step: job.StepEncode, PID: os.Getpid(), StartedAt: started, UpdatedAt: e.Now().UTC(),
			DoneMS: p.Done.Milliseconds(), TotalMS: p.Total.Milliseconds(), Speed: p.Speed, SizeBytes: p.SizeBytes}
		if e.OnProgress != nil {
			e.OnProgress(j.ID, sp)
		}
		if sp.UpdatedAt.Sub(saved) >= 2*time.Second {
			saved = sp.UpdatedAt
			if err := saveProgress(j.Dir(), sp); err != nil {
				e.Log.Warn("progress file", "job", j.ID, "err", err)
			}
		}
	}
}
