package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/drivecopy"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/state"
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

// copyIn is what to copy: a movie, series or episode id, and a series'
// season (0: all of it).
type copyIn struct {
	ID     string `json:"id"`
	Season int    `json:"season"`
}

// copyNameView is how a copy is named in a metadata language.
type copyNameView struct {
	Lang   string `json:"lang"`
	Label  string `json:"label"`
	Folder string `json:"folder"` // the first video's folder
	File   string `json:"file"`   // and its file name
}

// copySubView is a subtitle to offer: for a movie or an episode, each
// version (file set); for a series or a season, each language (each
// episode's shown version).
type copySubView struct {
	File      string  `json:"file,omitempty"`
	Language  string  `json:"language"`
	Source    string  `json:"source,omitempty"`
	Score     float64 `json:"score,omitempty"`
	Confirmed bool    `json:"confirmed,omitempty"`
	Shown     bool    `json:"shown,omitempty"` // the version the player shows in its language
	Videos    int     `json:"videos,omitempty"`
	Default   bool    `json:"default"`
}

type copyPreview struct {
	NameLang  string         `json:"name_lang"` // the profile's metadata language
	Names     []copyNameView `json:"names"`     // one per metadata language, different names only
	Videos    int            `json:"videos"`
	Bytes     int64          `json:"bytes"` // the videos'
	Subtitles []copySubView  `json:"subtitles"`
}

// copySource is a video to copy, its subtitles best first, and per
// language the version the player shows: the chosen one, else the best.
type copySource struct {
	ref       videoRef
	subs      []catalog.Subtitle
	shown     map[string]string
	confirmed map[string]bool
}

// copySources reads the videos' subtitles and choices: the video's own,
// unless the series' default overrides one it did not confirm (as the
// player does).
func (s *Server) copySources(ctx context.Context, refs []videoRef) ([]copySource, error) {
	var out []copySource
	for _, ref := range refs {
		src := copySource{ref: ref, subs: slices.Clone(ref.video.Subtitles), shown: map[string]string{}, confirmed: map[string]bool{}}
		slices.SortStableFunc(src.subs, func(a, b catalog.Subtitle) int { return cmp.Compare(b.Score, a.Score) })
		own, err := s.State.SubtitleChoices(ctx, ref.video.ID)
		if err != nil {
			return nil, err
		}
		chosen := map[string]state.SubtitleChoice{}
		for _, c := range own {
			chosen[c.Language] = c
		}
		if ref.episode != nil {
			series, err := s.State.SubtitleChoices(ctx, ref.title.ID)
			if err != nil {
				return nil, err
			}
			for _, c := range series {
				if !chosen[c.Language].Confirmed {
					chosen[c.Language] = c
				}
			}
		}
		for _, sub := range src.subs {
			if _, ok := src.shown[sub.Language]; !ok {
				src.shown[sub.Language] = sub.File
			}
			if c, ok := chosen[sub.Language]; ok && c.File == sub.File {
				src.shown[sub.Language], src.confirmed[sub.Language] = sub.File, c.Confirmed
			}
		}
		out = append(out, src)
	}
	return out, nil
}

// copyNames is a video's folder and file name.
func copyNames(ref videoRef) (dir, name string) {
	if ref.episode == nil {
		name = drivecopy.MovieName(ref.title.Title, ref.title.Year)
		return name, name
	}
	return drivecopy.EpisodeDir(ref.title.Title, ref.title.Year, ref.episode.Season),
		drivecopy.EpisodeName(ref.title.Title, ref.episode.Season, ref.episode.Number, ref.episode.Title)
}

// nameLib is the library named in a metadata language ("": the
// profile's), or false for a language the config does not fetch.
func (s *Server) nameLib(w http.ResponseWriter, r *http.Request, lang string) (*library, bool) {
	base, err := s.catalog.get(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return nil, false
	}
	if lang == "" {
		return base.localized(s.langsFor(r)), true
	}
	if !slices.Contains(s.Cfg.MetadataLangs, lang) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("names in %q: not one of the metadata languages %v", lang, s.Cfg.MetadataLangs))
		return nil, false
	}
	return base.localized(langOrder(lang, s.Cfg.MetadataLangs)), true
}

// getCopyPreview is what the copy dialog offers for a title (?id=,
// ?season=): its names in each metadata language, and its subtitles, the
// one the player shows in ?subs= (the language this browser watches in;
// else the configured default, else the first) ticked.
func (s *Server) getCopyPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := copyIn{ID: q.Get("id")}
	in.Season, _ = strconv.Atoi(q.Get("season"))
	out := copyPreview{NameLang: s.langsFor(r)[0], Names: []copyNameView{}, Subtitles: []copySubView{}}
	var refs []videoRef
	for _, lang := range langOrder(out.NameLang, s.Cfg.MetadataLangs) {
		lib, ok := s.nameLib(w, r, lang)
		if !ok {
			return
		}
		label, rs := copyTarget(lib, in.ID, in.Season)
		if len(rs) == 0 {
			writeError(w, http.StatusNotFound, fmt.Errorf("nothing to copy for %q", in.ID))
			return
		}
		if refs == nil {
			refs = rs
		}
		dir, name := copyNames(rs[0])
		if !slices.ContainsFunc(out.Names, func(n copyNameView) bool { return n.Label == label && n.Folder == dir && n.File == name }) {
			out.Names = append(out.Names, copyNameView{Lang: lang, Label: label, Folder: dir,
				File: name + strings.ToLower(filepath.Ext(rs[0].video.File))})
		}
	}
	srcs, err := s.copySources(r.Context(), refs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var langs []string
	for _, src := range srcs {
		out.Bytes += src.ref.video.SizeBytes
		for _, sub := range src.subs {
			if !slices.Contains(langs, sub.Language) {
				langs = append(langs, sub.Language)
			}
		}
	}
	out.Videos = len(srcs)
	wanted := q.Get("subs")
	switch {
	case wanted == "off":
		wanted = ""
	case slices.Contains(langs, wanted):
	case slices.Contains(langs, s.Cfg.SubtitleLang):
		wanted = s.Cfg.SubtitleLang
	case len(langs) > 0:
		wanted = langs[0]
	}
	if !perLanguage(in.ID, refs) {
		src := srcs[0]
		for _, sub := range src.subs {
			shown := src.shown[sub.Language] == sub.File
			out.Subtitles = append(out.Subtitles, copySubView{File: sub.File, Language: sub.Language, Source: sub.Source, Score: sub.Score,
				Confirmed: shown && src.confirmed[sub.Language], Shown: shown, Default: shown && sub.Language == wanted})
		}
	} else {
		for _, l := range langs {
			n := 0
			for _, src := range srcs {
				if src.shown[l] != "" {
					n++
				}
			}
			out.Subtitles = append(out.Subtitles, copySubView{Language: l, Videos: n, Default: l == wanted})
		}
	}
	// The default language first, then as the video has them.
	slices.SortStableFunc(out.Subtitles, func(a, b copySubView) int {
		return cmp.Compare(boolInt(b.Language == wanted), boolInt(a.Language == wanted))
	})
	writeJSON(w, http.StatusOK, out)
}

// perLanguage: a series or a season offers its subtitles by language
// (each episode's shown version); a movie or an episode by file.
func perLanguage(id string, refs []videoRef) bool {
	return len(refs) != 1 || refs[0].video.ID != id
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// postCopy copies a title to a folder on a drive: {"id", "season",
// "dir": folder, "name_lang": the names' language ("": the profile's),
// "files": subtitle files (one video), "languages": subtitle languages
// (each video's shown version)}. The title gets a folder of its own in
// dir. It checks the folder is writable and the files fit, then queues
// the copy.
func (s *Server) postCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		copyIn
		Dir       string   `json:"dir"`
		NameLang  string   `json:"name_lang"`
		Files     []string `json:"files"`
		Languages []string `json:"languages"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	lib, ok := s.nameLib(w, r, in.NameLang)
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
	srcs, err := s.copySources(r.Context(), refs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if len(in.Files) > 0 && perLanguage(in.ID, refs) {
		writeError(w, http.StatusBadRequest, errors.New("subtitle files are for a movie or an episode; name languages for a series or a season"))
		return
	}
	var videos []drivecopy.Video
	for _, src := range srcs {
		v := src.ref.video
		dv := drivecopy.Video{File: filepath.Join(s.L.Root, filepath.FromSlash(v.File)), Size: v.SizeBytes}
		dv.Dir, dv.Name = copyNames(src.ref)
		for _, file := range in.Files {
			if !slices.ContainsFunc(src.subs, func(c catalog.Subtitle) bool { return c.File == file }) {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%s has no subtitle %q", v.ID, file))
				return
			}
		}
		for _, sub := range src.subs {
			byFile := slices.Contains(in.Files, sub.File)
			byLanguage := slices.Contains(in.Languages, sub.Language) && src.shown[sub.Language] == sub.File
			if !byFile && !byLanguage {
				continue
			}
			anchors, err := s.State.SyncMap(r.Context(), v.ID, sub.File)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			dv.Subs = append(dv.Subs, drivecopy.Sub{Lang: sub.Language, Rel: sub.File, Anchors: anchors,
				File: filepath.Join(s.L.Root, filepath.FromSlash(path.Join(path.Dir(v.File), sub.File)))})
		}
		videos = append(videos, dv)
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
