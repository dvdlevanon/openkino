package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/drivecopy"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/tool/drives"
)

// Copies to a plugged-in drive: a friend's USB stick, plugged into the
// box. The folder picker and the copies stay under drives.roots.

type driveView struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

type driveFolderView struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Parent   string   `json:"parent,omitempty"`
	Folders  []string `json:"folders"`
	Writable bool     `json:"writable"`
	Type     string   `json:"type"`
	Free     uint64   `json:"free"`
	Total    uint64   `json:"total"`
}

func (s *Server) roots() drives.Roots { return drives.New(s.Cfg.DriveRoots) }

// getDrives lists the drives plugged in (not the library's own), and the roots to browse when a
// drive is not found as a mount of its own.
func (s *Server) getDrives(w http.ResponseWriter, _ *http.Request) {
	roots := s.roots()
	ds, err := roots.Drives()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := struct {
		Drives []driveView `json:"drives"`
		Roots  []string    `json:"roots"`
	}{Drives: []driveView{}, Roots: append([]string{}, roots...)}
	for _, d := range ds {
		if drives.SameDevice(d.Path, s.L.Root) {
			continue // the library's own disk, mounted again: not a drive to copy to
		}
		out.Drives = append(out.Drives, driveView{Path: d.Path, Name: d.Name, Type: d.Type, Free: d.Free, Total: d.Total})
	}
	writeJSON(w, http.StatusOK, out)
}

func driveFolderOf(f drives.Folder) driveFolderView {
	return driveFolderView{Path: f.Path, Name: filepath.Base(f.Path), Parent: f.Parent, Folders: f.Folders, Writable: f.Writable,
		Type: f.Type, Free: f.Free, Total: f.Total}
}

// driveError writes a folder error: outside the roots or missing is a 404.
func driveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, drives.ErrOutside), errors.Is(err, fs.ErrNotExist):
		writeError(w, http.StatusNotFound, err)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}

// getFolder is a folder under the roots: its subfolders and room.
func (s *Server) getFolder(w http.ResponseWriter, r *http.Request) {
	f, err := s.roots().Open(r.URL.Query().Get("path"))
	if err != nil {
		driveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, driveFolderOf(f))
}

// postFolder makes a folder ({"path": parent, "name": name}) and returns it.
func (s *Server) postFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	roots := s.roots()
	p, err := roots.Mkdir(in.Path, in.Name)
	if err != nil {
		driveError(w, err)
		return
	}
	f, err := roots.Open(p)
	if err != nil {
		driveError(w, err)
		return
	}
	s.events().Info("folder made on a drive", "path", p)
	writeJSON(w, http.StatusCreated, driveFolderOf(f))
}

// The copy queue: copies run one at a time, in the server's context, and
// are kept in memory (a restart ends them; what was written stays, and a
// new copy of the same title skips it).

const (
	copyQueued    = "queued"
	copyRunning   = "running"
	copyDone      = "done"
	copyFailed    = "failed"
	copyCancelled = "cancelled"
)

// keepFinished is how many finished copies the list keeps.
const keepFinished = 20

type copyJob struct {
	id       int64
	label    string
	dir      string
	items    []drivecopy.Item
	status   string
	progress drivecopy.Progress
	err      string
	started  time.Time
	finished time.Time
	cancel   context.CancelFunc
}

type copyView struct {
	ID         int64     `json:"id"`
	Label      string    `json:"label"`
	Dir        string    `json:"dir"`
	Status     string    `json:"status"`
	DoneBytes  int64     `json:"done_bytes"`
	TotalBytes int64     `json:"total_bytes"`
	FilesDone  int       `json:"files_done"`
	Files      int       `json:"files"`
	Current    string    `json:"current,omitempty"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at,omitzero"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

type copyQueue struct {
	mu   sync.Mutex
	jobs []*copyJob
	next int64
	turn sync.Mutex // held by the running copy
}

func (q *copyQueue) view(j *copyJob) copyView {
	return copyView{ID: j.id, Label: j.label, Dir: j.dir, Status: j.status, DoneBytes: j.progress.Done, TotalBytes: j.progress.Total,
		FilesDone: j.progress.FilesDone, Files: j.progress.Files, Current: j.progress.Current, Error: j.err,
		StartedAt: j.started, FinishedAt: j.finished}
}

func (q *copyQueue) list() []copyView {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []copyView{}
	for _, j := range q.jobs {
		out = append(out, q.view(j))
	}
	return out
}

// add queues a job and forgets the oldest finished ones past keepFinished.
func (q *copyQueue) add(j *copyJob) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.next++
	j.id = q.next
	j.status = copyQueued
	j.progress = drivecopy.Progress{Total: drivecopy.Total(j.items), Files: len(j.items)}
	q.jobs = append(q.jobs, j)
	finished := 0
	for i := len(q.jobs) - 1; i >= 0; i-- {
		if st := q.jobs[i].status; st == copyDone || st == copyFailed || st == copyCancelled {
			finished++
			if finished > keepFinished {
				q.jobs = slices.Delete(q.jobs, i, i+1)
			}
		}
	}
}

// run copies a job when its turn comes.
func (s *Server) runCopy(ctx context.Context, j *copyJob) {
	q := &s.copies
	q.turn.Lock()
	defer q.turn.Unlock()
	q.mu.Lock()
	if j.status != copyQueued { // cancelled while waiting
		q.mu.Unlock()
		return
	}
	j.status, j.started = copyRunning, s.Now()
	q.mu.Unlock()
	err := drivecopy.Run(ctx, j.dir, j.items, func(p drivecopy.Progress) {
		q.mu.Lock()
		j.progress = p
		q.mu.Unlock()
	})
	q.mu.Lock()
	defer q.mu.Unlock()
	j.finished = s.Now()
	switch {
	case err == nil:
		j.status = copyDone
		s.events().Info("copied to a drive", "what", j.label, "dir", j.dir, "files", len(j.items))
	case ctx.Err() != nil:
		j.status = copyCancelled
		s.events().Info("copy to a drive cancelled", "what", j.label, "dir", j.dir)
	default:
		j.status, j.err = copyFailed, err.Error()
		s.events().Warn("copy to a drive failed", "what", j.label, "dir", j.dir, "err", err)
	}
}

func (s *Server) getCopies(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.copies.list())
}

// deleteCopy cancels a queued or running copy; a finished one leaves the
// list.
func (s *Server) deleteCopy(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	q := &s.copies
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, j := range q.jobs {
		if j.id != id {
			continue
		}
		switch j.status {
		case copyQueued:
			j.status, j.finished = copyCancelled, s.Now()
		case copyRunning:
			j.cancel()
		default:
			q.jobs = slices.Delete(q.jobs, i, i+1)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeError(w, http.StatusNotFound, fmt.Errorf("no copy %d", id))
}

// postCopy copies a title to a folder on a drive: {"id": movie, series or
// episode id, "season": n (a series' season; 0: all), "dir": folder}. It
// checks the folder is writable and the files fit, then queues the copy.
func (s *Server) postCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Season int    `json:"season"`
		Dir    string `json:"dir"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	label, refs := copyTarget(lib, in.ID, in.Season)
	if len(refs) == 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("nothing to copy for %q", in.ID))
		return
	}
	f, err := s.roots().Open(in.Dir)
	if err != nil {
		driveError(w, err)
		return
	}
	if !f.Writable {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s cannot be written to", f.Path))
		return
	}
	videos, err := s.copyVideos(r.Context(), refs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	items := drivecopy.Plan(videos)
	if err := drivecopy.Fits(items, f.Type, f.Free); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithCancel(s.baseContext())
	j := &copyJob{label: label, dir: f.Path, items: items, cancel: cancel}
	s.copies.add(j)
	s.events().Info("copy to a drive queued", "what", label, "dir", f.Path, "files", len(items), "bytes", drivecopy.Total(items))
	go func() {
		defer cancel()
		s.runCopy(ctx, j)
	}()
	s.copies.mu.Lock()
	v := s.copies.view(j)
	s.copies.mu.Unlock()
	writeJSON(w, http.StatusAccepted, v)
}

// copyTarget is what an id (and season) copies, and its label: a movie, a
// series (all of it, or a season) or an episode, in episode order.
func copyTarget(lib *library, id string, season int) (string, []videoRef) {
	if t, ok := lib.titles[id]; ok {
		if t.Kind != catalog.KindSeries {
			ref, ok := lib.videos[videoOfMovie(t)]
			if !ok {
				return "", nil
			}
			return drivecopy.MovieName(t.Title, t.Year), []videoRef{ref}
		}
		var refs []videoRef
		for _, e := range t.Episodes {
			if ref, ok := lib.videos[e.ID]; ok && (season == 0 || e.Season == season) {
				refs = append(refs, ref)
			}
		}
		slices.SortFunc(refs, func(a, b videoRef) int {
			if a.episode.Season != b.episode.Season {
				return a.episode.Season - b.episode.Season
			}
			return a.episode.Number - b.episode.Number
		})
		label := drivecopy.MovieName(t.Title, t.Year)
		if season > 0 {
			label += fmt.Sprintf(" S%02d", season)
		}
		return label, refs
	}
	if ref, ok := lib.videos[id]; ok && ref.episode != nil {
		return drivecopy.EpisodeName(ref.title.Title, ref.episode.Season, ref.episode.Number, ref.episode.Title), []videoRef{ref}
	}
	return "", nil
}

// videoOfMovie is a movie's video id: its only video's.
func videoOfMovie(t *catalog.Title) string {
	if len(t.Videos) == 0 {
		return ""
	}
	return t.Videos[0].ID
}

// copyVideos describes the videos for drivecopy: files, names, every
// subtitle with its sync map, and the confirmed choices (an episode's own,
// else its series').
func (s *Server) copyVideos(ctx context.Context, refs []videoRef) ([]drivecopy.Video, error) {
	var out []drivecopy.Video
	for _, ref := range refs {
		v := ref.video
		dv := drivecopy.Video{File: filepath.Join(s.L.Root, filepath.FromSlash(v.File)), Size: v.SizeBytes, Chosen: map[string]string{}}
		if ref.episode == nil {
			dv.Name = drivecopy.MovieName(ref.title.Title, ref.title.Year)
		} else {
			dv.Dir = drivecopy.EpisodeDir(ref.title.Title, ref.title.Year, ref.episode.Season)
			dv.Name = drivecopy.EpisodeName(ref.title.Title, ref.episode.Season, ref.episode.Number, ref.episode.Title)
		}
		folder := path.Dir(v.File)
		subs := slices.Clone(v.Subtitles)
		slices.SortStableFunc(subs, func(a, b catalog.Subtitle) int {
			switch {
			case a.Score > b.Score:
				return -1
			case a.Score < b.Score:
				return 1
			}
			return 0
		})
		for _, sub := range subs {
			anchors, err := s.State.SyncMap(ctx, v.ID, sub.File)
			if err != nil {
				return nil, err
			}
			dv.Subs = append(dv.Subs, drivecopy.Sub{Lang: sub.Language, Rel: sub.File, Anchors: anchors,
				File: filepath.Join(s.L.Root, filepath.FromSlash(path.Join(folder, sub.File)))})
		}
		targets := []string{v.ID}
		if ref.episode != nil {
			targets = append(targets, ref.title.ID) // the series' default, weaker
		}
		for _, id := range targets {
			cs, err := s.State.SubtitleChoices(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, c := range cs {
				if c.Confirmed && dv.Chosen[c.Language] == "" {
					dv.Chosen[c.Language] = c.File
				}
			}
		}
		out = append(out, dv)
	}
	return out, nil
}
