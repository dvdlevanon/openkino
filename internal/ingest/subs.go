package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/brain/langdetect"
	"github.com/dvdlevanon/openkino/internal/brain/subscore"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/lang"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

const (
	subsSrcDir     = "subs-src"        // original subtitle files, before conversion
	candidatesFile = "candidates.json" // in subs-src/
	subsDir        = "subs"            // converted WebVTT, as in the library
	maxSubFile     = 10 << 20
)

// candidate is one subtitle file on its way to becoming a WebVTT candidate.
type candidate struct {
	Raw         string  `json:"raw"` // file name in subs-src/
	Source      string  `json:"source"`
	SourceID    string  `json:"source_id"`
	Language    string  `json:"language,omitempty"` // tagged, or detected by convert
	ReleaseName string  `json:"release_name,omitempty"`
	FPS         float64 `json:"fps,omitempty"`
	Downloads   int     `json:"downloads,omitempty"`
	HashMatch   bool    `json:"hash_match,omitempty"`
	Note        string  `json:"note,omitempty"`
	// Set by convert.
	VTT       string `json:"vtt,omitempty"` // subs/<lang>.<source>-<id>.vtt
	LastCueMS int64  `json:"last_cue_ms,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	Problem   string `json:"problem,omitempty"` // why it was not converted
}

type candidates struct {
	List []candidate `json:"candidates"`
}

func loadCandidates(dir string) (*candidates, error) {
	data, err := os.ReadFile(filepath.Join(dir, subsSrcDir, candidatesFile))
	if errors.Is(err, os.ErrNotExist) {
		return &candidates{}, nil
	}
	if err != nil {
		return nil, err
	}
	var cs candidates
	if err := json.Unmarshal(data, &cs); err != nil {
		return nil, fmt.Errorf("%s: %w", candidatesFile, err)
	}
	return &cs, nil
}

func (cs *candidates) save(dir string) error {
	data, err := json.MarshalIndent(cs, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, subsSrcDir, candidatesFile), append(data, '\n'))
}

// add adds c unless a candidate with the same source and id is there.
func (cs *candidates) add(c candidate) bool {
	if slices.ContainsFunc(cs.List, func(x candidate) bool { return x.Source == c.Source && x.SourceID == c.SourceID }) {
		return false
	}
	cs.List = append(cs.List, c)
	return true
}

func (cs *candidates) has(language string) bool {
	return slices.ContainsFunc(cs.List, func(c candidate) bool {
		return c.Language == language && c.Source != meta.SourceOpenSubtitles
	})
}

// SubsFetch gathers subtitle candidates: the loose files that came with
// the source, then OpenSubtitles for each configured language the release
// itself does not cover. One file is downloaded per language when it
// matches the source's hash, else the two best, to save quota. When the
// quota runs out (or the provider is down) the missing languages are
// queued in state.db for the next run and the job goes on.
func (e *Env) SubsFetch(ctx context.Context, j *job.Job) (string, error) {
	cs, err := loadCandidates(j.Dir())
	if err != nil {
		return "", err
	}
	loose, err := e.addLoose(j, cs)
	if err != nil {
		return "", err
	}
	var want []string
	for _, l := range e.Cfg.SubtitleLangs {
		if !cs.has(l) {
			want = append(want, l)
		}
	}
	got, note := 0, ""
	if len(want) > 0 {
		got, note, err = e.fetchOpenSubtitles(ctx, j, cs, want)
		if err != nil {
			return "", err
		}
	}
	if err := cs.save(j.Dir()); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("%d candidate(s): %d loose, %d downloaded", len(cs.List), loose, got)
	if note != "" {
		msg += "; " + note
	}
	return msg, nil
}

// addLoose copies the loose subtitle files into subs-src/, with the
// language their names give ("Heat.he.srt", "Heat.Hebrew.srt").
func (e *Env) addLoose(j *job.Job, cs *candidates) (int, error) {
	n := 0
	for _, x := range j.Source.Extras {
		if !hasExt(x, subtitleExts) {
			continue
		}
		data, err := os.ReadFile(e.abs(x))
		if err != nil {
			return n, err
		}
		if len(data) > maxSubFile {
			continue
		}
		sum := sha256.Sum256(data)
		sid := hex.EncodeToString(sum[:4])
		c := candidate{
			Raw: "loose-" + sid + strings.ToLower(filepath.Ext(x)), Source: meta.SourceLoose, SourceID: sid,
			Language: languageFromName(x, j.Source.ReleaseName), ReleaseName: j.Source.ReleaseName,
		}
		if !cs.add(c) {
			continue
		}
		if err := writeFile(filepath.Join(j.Dir(), subsSrcDir, c.Raw), data); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// languageFromName reads a language from the words of a subtitle file's
// name that are not part of the video's name.
func languageFromName(path, release string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	base = strings.TrimPrefix(strings.ToLower(base), strings.ToLower(release))
	words := strings.FieldsFunc(base, func(r rune) bool { return r == '.' || r == '_' || r == '-' || r == ' ' || r == '[' || r == ']' })
	for _, w := range slices.Backward(words) {
		if len(w) == 2 && lang.Valid(w) {
			return w
		}
		if c, ok := lang.FromAlpha3(w); ok && len(w) == 3 {
			return c
		}
		if c, ok := lang.FromName(w); ok {
			return c
		}
	}
	return ""
}

func (e *Env) subtitleQuery(j *job.Job, langs []string) provider.SubtitleQuery {
	m := j.Match
	q := provider.SubtitleQuery{
		Languages: langs, OSHash: j.Source.OSHash, SizeBytes: j.Source.SizeBytes,
		IDs: titleIDs(m), Title: m.Title, Year: m.Year, ReleaseName: j.Source.ReleaseName,
	}
	if m.Kind == meta.KindSeries {
		q.Season, q.Number = m.Season, m.Episode
	}
	return q
}

func (e *Env) fetchOpenSubtitles(ctx context.Context, j *job.Job, cs *candidates, want []string) (int, string, error) {
	set, err := e.Providers(ctx, provider.CapSubtitles)
	if err != nil {
		// No accounts configured: nothing to fetch, nothing to queue.
		return 0, "no subtitle provider: " + err.Error(), nil //nolint:nilerr // a note, not a failure
	}
	// No download left today: queue them for subs.sh without a search.
	if d, ok := set.Subtitles.(provider.DownloadChecker); ok {
		if err := d.CanDownload(ctx); err != nil {
			return 0, e.queue(ctx, j, want, err), nil
		}
	}
	found, err := set.Subtitles.SearchSubtitles(ctx, e.subtitleQuery(j, want))
	switch {
	case errors.Is(err, provider.ErrNotFound):
		for _, l := range want {
			if err := e.recordLookup(ctx, VideoID(j.Match), state.LookupSubtitles, l, false); err != nil {
				return 0, "", err
			}
		}
		return 0, "none found for " + strings.Join(want, ", "), nil
	case err != nil:
		return 0, e.queue(ctx, j, want, err), nil
	}
	got := 0
	var stopped error // quota or outage: stop downloading, queue what is missing
	for _, l := range want {
		if stopped != nil {
			break
		}
		for _, r := range picks(found, l) {
			c := candidate{
				Raw: "opensubtitles-" + r.ID + subtitleExt(r.FileName), Source: meta.SourceOpenSubtitles, SourceID: r.ID,
				Language: l, ReleaseName: r.ReleaseName, FPS: r.FPS, Downloads: r.Downloads, HashMatch: r.HashMatch,
			}
			if slices.ContainsFunc(cs.List, func(x candidate) bool { return x.Source == c.Source && x.SourceID == c.SourceID }) {
				continue
			}
			err := e.downloadSubtitle(ctx, set.Subtitles, r, filepath.Join(j.Dir(), subsSrcDir, c.Raw))
			if errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable) {
				stopped = err
				break
			}
			if err != nil {
				return got, "", err
			}
			cs.add(c)
			got++
		}
	}
	var pending []string
	for _, l := range want {
		has := slices.ContainsFunc(cs.List, func(c candidate) bool { return c.Language == l })
		if !has && stopped != nil {
			pending = append(pending, l) // queued below; not a search that found nothing
			continue
		}
		if err := e.recordLookup(ctx, VideoID(j.Match), state.LookupSubtitles, l, has); err != nil {
			return got, "", err
		}
	}
	if len(pending) == 0 {
		return got, "", nil
	}
	return got, e.queue(ctx, j, pending, stopped), nil
}

// picks chooses what to download in one language: the file matching the
// source's hash if there is one, else the two best.
func picks(found []provider.SubtitleResult, language string) []provider.SubtitleResult {
	var out []provider.SubtitleResult
	for _, r := range found {
		if r.Language != language {
			continue
		}
		if r.HashMatch {
			return []provider.SubtitleResult{r}
		}
		if len(out) < 2 {
			out = append(out, r)
		}
	}
	return out
}

func subtitleExt(name string) string {
	if hasExt(name, subtitleExts) {
		return strings.ToLower(filepath.Ext(name))
	}
	return ".srt"
}

func (e *Env) downloadSubtitle(ctx context.Context, p provider.SubtitleProvider, r provider.SubtitleResult, dst string) error {
	rc, err := p.DownloadSubtitle(ctx, r)
	if err != nil {
		return err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxSubFile))
	if err != nil {
		return err
	}
	return writeFile(dst, data)
}

// queue records "subs pending" for languages: a queued request in
// state.db, which a later run (or the server, with internet) picks up.
func (e *Env) queue(ctx context.Context, j *job.Job, langs []string, why error) string {
	st, err := e.State(ctx)
	if err != nil {
		return "subs pending, but state.db: " + err.Error()
	}
	queued, err := st.SubtitleRequests(ctx, state.RequestQueued)
	if err != nil {
		return "subs pending, but state.db: " + err.Error()
	}
	vid := VideoID(j.Match)
	for _, l := range langs {
		if slices.ContainsFunc(queued, func(r state.SubtitleRequest) bool { return r.VideoID == vid && r.Language == l }) {
			continue
		}
		req, err := st.AddSubtitleRequest(ctx, vid, l)
		if err == nil && why != nil {
			err = st.UpdateSubtitleRequest(ctx, req.ID, state.RequestQueued, why.Error()) // why it waits
		}
		if err != nil {
			return "subs pending, but state.db: " + err.Error()
		}
	}
	return fmt.Sprintf("subs pending for %s (%v): queued for subs.sh", strings.Join(langs, ", "), why)
}

// SubsConvert turns every candidate into UTF-8 WebVTT in subs/, detecting
// its encoding and, when it is not tagged, its language. Candidates in
// languages the config does not ask for are left out.
func (e *Env) SubsConvert(ctx context.Context, j *job.Job) (string, error) {
	cs, err := loadCandidates(j.Dir())
	if err != nil {
		return "", err
	}
	fps := 0.0
	if v, err := jobVideo(j); err == nil && v.Probe != nil {
		fps = v.Probe.Video.FPS
	}
	done, skipped := 0, 0
	var notes []string
	for i := range cs.List {
		c := &cs.List[i]
		if c.VTT != "" {
			if _, err := os.Stat(filepath.Join(j.Dir(), c.VTT)); err == nil {
				continue
			}
		}
		c.Problem = ""
		if err := e.convertOne(j.Dir(), c, fps); err != nil {
			c.Problem = err.Error()
			skipped++
			notes = append(notes, c.Raw+": "+err.Error())
			continue
		}
		done++
		notes = append(notes, fmt.Sprintf("%s %s", c.Language, c.Encoding))
	}
	if err := cs.save(j.Dir()); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("%d converted, %d skipped", done, skipped)
	if len(notes) > 0 {
		msg += " (" + strings.Join(notes, "; ") + ")"
	}
	return msg, ctx.Err()
}

func (e *Env) convertOne(dir string, c *candidate, fps float64) error {
	data, err := os.ReadFile(filepath.Join(dir, subsSrcDir, c.Raw))
	if err != nil {
		return err
	}
	langs := e.Cfg.SubtitleLangs
	if c.Language != "" {
		langs = append([]string{c.Language}, langs...)
	}
	res, err := subconv.Convert(subconv.Input{Data: data, Format: formatOf(c.Raw), Languages: langs, FPS: fps})
	if err != nil {
		return err
	}
	if c.Language == "" {
		var text strings.Builder
		for _, cue := range res.Cues {
			text.WriteString(cue.Text + "\n")
		}
		d := langdetect.Rules{}.Detect(text.String())
		if d.Language == "" || d.Confidence < 0.5 {
			return fmt.Errorf("language unknown (%s)", d.Reason)
		}
		c.Language = d.Language
	}
	if !slices.Contains(e.Cfg.SubtitleLangs, c.Language) {
		return fmt.Errorf("%s is not a configured subtitle language", c.Language)
	}
	c.VTT = meta.SubtitleFile(c.Language, c.Source, c.SourceID)
	c.LastCueMS = res.Cues[len(res.Cues)-1].End.Milliseconds()
	c.Encoding = res.Encoding
	return writeFile(filepath.Join(dir, c.VTT), res.VTT)
}

func formatOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ass", ".ssa":
		return subconv.ASS
	case ".vtt":
		return subconv.VTT
	case ".sub":
		return subconv.MicroDVD
	case ".srt":
		return subconv.SRT
	}
	return ""
}

// jobVideo reads the video part of the job's meta.json.
func jobVideo(j *job.Job) (*meta.Video, error) {
	d, err := meta.Load(filepath.Join(j.Dir(), meta.FileName))
	if err != nil {
		return nil, err
	}
	switch x := d.(type) {
	case *meta.Movie:
		return x.Video, nil
	case *meta.Episode:
		return x.Video, nil
	}
	return nil, fmt.Errorf("%s is not a movie or an episode", meta.FileName)
}

// SubsPick ranks the converted candidates with the SubtitleScorer, records
// them with their scores in meta.json, and suggests the best per language
// as the default in state.db (never over a person's choice).
func (e *Env) SubsPick(ctx context.Context, j *job.Job) (string, error) {
	cs, err := loadCandidates(j.Dir())
	if err != nil {
		return "", err
	}
	path := filepath.Join(j.Dir(), meta.FileName)
	doc, err := meta.Load(path)
	if err != nil {
		return "", err
	}
	var v *meta.Video
	switch x := doc.(type) {
	case *meta.Movie:
		v = x.Video
	case *meta.Episode:
		v = x.Video
	}
	if v == nil || v.Probe == nil {
		return "", errors.New("meta.json has no video; run meta first")
	}
	var in []subscore.Candidate
	for _, c := range cs.List {
		if c.VTT == "" {
			continue
		}
		in = append(in, subscore.Candidate{
			File: c.VTT, Language: c.Language, Source: c.Source, ReleaseName: c.ReleaseName,
			FPS: c.FPS, Downloads: c.Downloads, HashMatch: c.HashMatch, LastCueMS: c.LastCueMS,
		})
	}
	ranked := subscore.Rules{}.Rank(subscore.Video{
		ReleaseName: j.Source.ReleaseName, FPS: v.Probe.Video.FPS, DurationMS: v.Probe.DurationMS,
	}, in)
	v.Subtitles = nil
	for _, r := range ranked {
		c := cs.List[slices.IndexFunc(cs.List, func(c candidate) bool { return c.VTT == r.File })]
		v.Subtitles = append(v.Subtitles, meta.Subtitle{
			File: r.File, Language: r.Language, Source: r.Source, SourceID: c.SourceID, ReleaseName: r.ReleaseName,
			FPS: r.FPS, Downloads: r.Downloads, HashMatch: r.HashMatch, Score: r.Score, Reason: r.Reason,
		})
	}
	if _, err := meta.Save(path, doc); err != nil {
		return "", err
	}

	st, err := e.State(ctx)
	if err != nil {
		return "", err
	}
	var picked []string
	for _, l := range e.Cfg.SubtitleLangs {
		best, ok := subscore.Best(ranked, l)
		if !ok {
			picked = append(picked, l+": none")
			continue
		}
		if _, err := st.SuggestSubtitle(ctx, state.SubtitleChoice{
			TargetID: VideoID(j.Match), Scope: state.ScopeVideo, Language: l, File: best.File,
		}); err != nil {
			return "", err
		}
		picked = append(picked, fmt.Sprintf("%s: %s (%.2f)", l, best.File, best.Score))
	}
	return strings.Join(picked, ", "), nil
}
