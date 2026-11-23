package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/brain/subscore"
	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

// FindMore searches subtitles for one language of a video already in the
// library, adds what it downloads as candidates (converted into the
// folder's subs/), re-ranks the language's candidates in meta.json, and
// suggests the best in state.db. It is what a queued request runs, and
// what the server's "find more" runs when it has internet.
func (e *Env) FindMore(ctx context.Context, videoID, language string) (string, error) {
	dir, _, err := e.FindVideo(videoID)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, meta.FileName)
	doc, err := meta.Load(path)
	if err != nil {
		return "", err
	}
	q, v, err := e.libraryQuery(dir, doc, language)
	if err != nil {
		return "", err
	}
	set, err := e.Providers(ctx, provider.CapSubtitles)
	if err != nil {
		return "", err
	}
	found, err := set.Subtitles.SearchSubtitles(ctx, q)
	if errors.Is(err, provider.ErrNotFound) {
		return "none found", nil
	}
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(e.L.Work(), ".find-more", videoID)
	defer os.RemoveAll(tmp)
	added := 0
	for _, r := range picks(found, language) {
		file := meta.SubtitleFile(language, meta.SourceOpenSubtitles, r.ID)
		if slices.ContainsFunc(v.Subtitles, func(s meta.Subtitle) bool { return s.File == file }) {
			continue
		}
		raw := filepath.Join(tmp, "opensubtitles-"+r.ID+subtitleExt(r.FileName))
		if err := e.downloadSubtitle(ctx, set.Subtitles, r, raw); err != nil {
			if added > 0 && (errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable)) {
				break // keep what came; the request is done for now
			}
			return "", err
		}
		data, err := os.ReadFile(raw)
		if err != nil {
			return "", err
		}
		res, err := subconv.Convert(subconv.Input{Data: data, Format: formatOf(raw), Languages: []string{language}, FPS: v.Probe.Video.FPS})
		if err != nil {
			e.Log.Warn("downloaded subtitle does not convert", "file", r.ID, "err", err)
			continue
		}
		if err := writeFile(filepath.Join(dir, file), res.VTT); err != nil {
			return "", err
		}
		v.Subtitles = append(v.Subtitles, meta.Subtitle{
			File: file, Language: language, Source: meta.SourceOpenSubtitles, SourceID: r.ID, ReleaseName: r.ReleaseName,
			FPS: r.FPS, Downloads: r.Downloads, HashMatch: r.HashMatch,
		})
		added++
	}
	if added == 0 {
		return "nothing new found", nil
	}
	best, err := e.rerank(dir, v, q.ReleaseName, language)
	if err != nil {
		return "", err
	}
	if _, err := meta.Save(path, doc); err != nil {
		return "", err
	}
	st, err := e.State(ctx)
	if err != nil {
		return "", err
	}
	if _, err := st.SuggestSubtitle(ctx, state.SubtitleChoice{TargetID: videoID, Scope: state.ScopeVideo, Language: language, File: best}); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d new %s candidate(s); best %s", added, language, best), nil
}

// libraryQuery describes a library video for a subtitle search.
func (e *Env) libraryQuery(dir string, doc meta.Doc, language string) (provider.SubtitleQuery, *meta.Video, error) {
	q := provider.SubtitleQuery{Languages: []string{language}}
	var v *meta.Video
	switch x := doc.(type) {
	case *meta.Movie:
		v = x.Video
		q.IDs, q.Title, q.Year = x.IDs, meta.PickText(x.Text, e.Cfg.MetadataLangs).Title, x.Year
		if ids.IsIMDbTitle(x.ID) {
			q.IDs.IMDb = x.ID
		}
	case *meta.Episode:
		v = x.Video
		q.Season, q.Number = x.Season, x.Number
		s, err := meta.LoadAs[*meta.Series](filepath.Join(filepath.Dir(filepath.Dir(dir)), meta.FileName))
		if err != nil {
			return q, nil, err
		}
		q.IDs, q.Title, q.Year = s.IDs, meta.PickText(s.Text, e.Cfg.MetadataLangs).Title, s.Year
		if ids.IsIMDbTitle(s.ID) {
			q.IDs.IMDb = s.ID
		}
	default:
		return q, nil, fmt.Errorf("%s: not a movie or an episode", dir)
	}
	if v == nil || v.Probe == nil {
		return q, nil, fmt.Errorf("%s: meta.json has no video", dir)
	}
	if s := v.Source; s != nil {
		q.OSHash, q.SizeBytes, q.ReleaseName = s.OSHash, s.SizeBytes, s.ReleaseName
	}
	return q, v, nil
}

// rerank scores a language's candidates again and returns the best file.
func (e *Env) rerank(dir string, v *meta.Video, release, language string) (string, error) {
	var in []subscore.Candidate
	for _, s := range v.Subtitles {
		if s.Language != language {
			continue
		}
		var last int64
		if data, err := os.ReadFile(filepath.Join(dir, s.File)); err == nil {
			if cues, err := subconv.Parse(string(data), subconv.VTT, 0); err == nil && len(cues) > 0 {
				last = cues[len(cues)-1].End.Milliseconds()
			}
		}
		in = append(in, subscore.Candidate{File: s.File, Language: s.Language, Source: s.Source, ReleaseName: s.ReleaseName,
			FPS: s.FPS, Downloads: s.Downloads, HashMatch: s.HashMatch, LastCueMS: last})
	}
	ranked := subscore.Rules{}.Rank(subscore.Video{ReleaseName: release, FPS: v.Probe.Video.FPS, DurationMS: v.Probe.DurationMS}, in)
	for i := range v.Subtitles {
		for _, r := range ranked {
			if r.File == v.Subtitles[i].File {
				v.Subtitles[i].Score, v.Subtitles[i].Reason = r.Score, r.Reason
			}
		}
	}
	slices.SortStableFunc(v.Subtitles, func(a, b meta.Subtitle) int {
		if a.Language != b.Language {
			return strings.Compare(a.Language, b.Language)
		}
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	if len(ranked) == 0 {
		return "", errors.New("no candidates")
	}
	return ranked[0].File, nil
}

// ProcessRequests runs the queued subtitle requests ("find more" from the
// UI, and languages a quota left pending). One that cannot run now (quota,
// no internet) stays queued for the next time.
func (e *Env) ProcessRequests(ctx context.Context) Results {
	st, err := e.State(ctx)
	if err != nil {
		return Results{{Item: "state.db", Step: "subs requests", Status: StatusFailed, Message: err.Error()}}
	}
	reqs, err := st.SubtitleRequests(ctx, state.RequestQueued)
	if err != nil {
		return Results{{Item: "state.db", Step: "subs requests", Status: StatusFailed, Message: err.Error()}}
	}
	var out Results
	for _, r := range reqs {
		o := Outcome{Item: r.VideoID + " " + r.Language, Step: "subs requests"}
		_ = st.UpdateSubtitleRequest(ctx, r.ID, state.RequestRunning, "")
		msg, err := e.FindMore(ctx, r.VideoID, r.Language)
		switch {
		case err == nil:
			o.Status, o.Message = StatusDone, msg
			_ = st.UpdateSubtitleRequest(ctx, r.ID, state.RequestDone, msg)
		case errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable):
			o.Status, o.Message = StatusSkipped, "still pending: "+err.Error()
			_ = st.UpdateSubtitleRequest(ctx, r.ID, state.RequestQueued, err.Error())
		default:
			o.Status, o.Message = StatusFailed, err.Error()
			_ = st.UpdateSubtitleRequest(ctx, r.ID, state.RequestFailed, err.Error())
		}
		out = append(out, o)
	}
	return out
}
