package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// reTarget finds an id in what a person pastes: a UI address
// (…/watch/tt0756591-s01e28, …/title/tt0113277), an IMDb address
// (…/title/tt0289043/), or the id itself.
var reTarget = regexp.MustCompile(`(?:^|/)(tt\d{7,10}(?:-s\d{2,}e\d{2,})?|ok-[0-9a-z]+(?:-s\d{2,}e\d{2,})?)(?:$|[/?#])`)

// TargetID is the video or title id in an address or an id.
func TargetID(s string) (string, bool) {
	m := reTarget.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Redo puts a library video back into raw/ for ingest.sh to take again
// from the start: for a wrong match, or to process it again. The video
// file goes to raw/<release>/<release>.<ext>, named after its source, with
// "[imdbid-…]" when the right IMDb id is given so identify takes it as a
// hint. What it leaves behind goes to trash/: its library folder (a series
// left without episodes too) and its jobs; its queued subtitle searches
// are dropped. A title id redoes all its videos. Watch history and
// subtitle choices stay in state.db, keyed by the old id. The catalog is
// not rebuilt here.
func (e *Env) Redo(ctx context.Context, target, imdb string, dryRun bool) (Results, error) {
	id, ok := TargetID(target)
	if !ok {
		return nil, fmt.Errorf("%q: no video or title id in it", target)
	}
	if imdb != "" {
		right, ok := TargetID(imdb)
		if !ok || !strings.HasPrefix(right, "tt") || strings.Contains(right, "-") {
			return nil, fmt.Errorf("%q: not an IMDb title id or address", imdb)
		}
		imdb = right
	}
	all, err := e.libraryVideos()
	if err != nil {
		return nil, err
	}
	var todo []libVideo
	for _, v := range all {
		if v.id == id || v.titleID == id {
			todo = append(todo, v)
		}
	}
	if len(todo) == 0 {
		return nil, fmt.Errorf("%s: not in the library", id)
	}
	var res Results
	for _, v := range todo {
		o := Outcome{Item: v.id, Step: "redo"}
		dest := e.redoDest(v, imdb)
		if dryRun {
			o.Status, o.Message = StatusSkipped, "would move "+e.rel(filepath.Join(v.dir, v.video.File))+" to "+e.rel(dest)
		} else if err := e.redo(ctx, v, dest); err != nil {
			o.Status, o.Message = StatusFailed, err.Error()
		} else {
			o.Status, o.Message = StatusDone, "back in "+e.rel(dest)+": run ./ingest.sh"
		}
		res = append(res, o)
	}
	return res, nil
}

// redoDest is where a video goes in raw/: named after the release it came
// as, else its id.
func (e *Env) redoDest(v libVideo, imdb string) string {
	name := ""
	if src := v.video.Source; src != nil {
		name = src.ReleaseName
		if name == "" {
			name = strings.TrimSuffix(src.FileName, filepath.Ext(src.FileName))
		}
	}
	if name == "" {
		name = v.id
	}
	name = strings.NewReplacer("/", " ", `\`, " ").Replace(name)
	file := name
	if imdb != "" {
		file += " [imdbid-" + imdb + "]"
	}
	return filepath.Join(e.L.Raw(), name, file+filepath.Ext(v.video.File))
}

func (e *Env) redo(ctx context.Context, v libVideo, dest string) error {
	unlock, err := e.lockVideo(v.id)
	if errors.Is(err, job.ErrLocked) {
		return errors.New("being encoded or given an audio stopgap now: try again after it")
	}
	if err != nil {
		return err
	}
	defer func() { _ = unlock() }()

	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%s exists already", e.rel(dest))
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := e.blob.Move(e.rel(filepath.Join(v.dir, v.video.File)), e.rel(dest)); err != nil {
		return err
	}

	// The rest goes to trash/: the folder, and a series left empty.
	trash := v.dir
	if v.id != v.titleID {
		series := filepath.Dir(filepath.Dir(v.dir))
		if !e.otherEpisodes(series, v.dir) {
			trash = series
		}
	}
	if _, err := e.blob.Trash(e.rel(trash)); err != nil {
		return err
	}
	// Its jobs, so scan makes a new one (an unencoded source keeps its
	// name and hash, and so its job id).
	for _, parent := range []string{e.L.Work(), e.L.Failed()} {
		dirs, err := subdirs(parent)
		if err != nil {
			return err
		}
		for _, d := range dirs {
			j, err := job.Load(d, job.Options{Now: e.Now})
			if err != nil || j.Match == nil || VideoID(j.Match) != v.id {
				continue
			}
			if _, err := e.blob.Trash(e.rel(d)); err != nil {
				return err
			}
		}
	}
	st, err := e.State(ctx)
	if err != nil {
		return err
	}
	reqs, err := st.SubtitleRequests(ctx, state.RequestQueued)
	if err != nil {
		return err
	}
	for _, r := range reqs {
		if r.VideoID == v.id {
			if err := st.UpdateSubtitleRequest(ctx, r.ID, state.RequestFailed, "moved back to raw/"); err != nil {
				return err
			}
		}
	}
	return nil
}

// otherEpisodes reports whether a series folder has an episode besides
// the one in skip.
func (e *Env) otherEpisodes(series, skip string) bool {
	seasons, _ := subdirs(series)
	for _, sd := range seasons {
		eps, _ := subdirs(sd)
		for _, ed := range eps {
			if ed != skip {
				return true
			}
		}
	}
	return false
}
