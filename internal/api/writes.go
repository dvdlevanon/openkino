package api

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/syncmap"
)

// watchedAt is how far into a video it counts as watched.
const watchedAt = 0.9

var reColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type profileIn struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	Icon  string `json:"icon"` // an emoji, or "" for the initial
}

// read decodes and checks a profile's name, colour and icon.
func (in *profileIn) read(r *http.Request) error {
	if err := readJSON(r, in); err != nil {
		return err
	}
	in.Name, in.Icon = strings.TrimSpace(in.Name), strings.TrimSpace(in.Icon)
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 40:
		return errors.New("name: 1 to 40 characters")
	case !reColor.MatchString(in.Color):
		return errors.New(`color: "#rrggbb"`)
	case !iconOK(in.Icon):
		return errors.New("icon: one emoji (or empty)")
	}
	return nil
}

// iconOK: empty, or a short run of symbols (one emoji can be several code
// points) with no letters, digits or spaces.
func iconOK(icon string) bool {
	if len(icon) > 32 {
		return false
	}
	for _, c := range icon {
		if c < 0x80 || unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsSpace(c) {
			return false
		}
	}
	return true
}

// createProfile adds a profile (one that keeps its history).
func (s *Server) createProfile(w http.ResponseWriter, r *http.Request) {
	var in profileIn
	if err := in.read(r); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.State.CreateProfile(r.Context(), in.Name, in.Color, in.Icon, true)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.events().Info("profile created", "id", p.ID, "name", p.Name)
	writeJSON(w, http.StatusCreated, profileOfState(p))
}

// updateProfile changes a profile's name, colour and icon.
func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %q", r.PathValue("id")))
		return
	}
	var in profileIn
	if err := in.read(r); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = s.State.UpdateProfile(r.Context(), id, in.Name, in.Color, in.Icon)
	switch {
	case errors.Is(err, state.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
		return
	case err != nil:
		writeError(w, http.StatusConflict, err)
		return
	}
	p, err := s.State.Profile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profileOfState(p))
}

// putMetadataLang sets the language a profile sees metadata in: one of
// languages.metadata, or "" for the default.
func (s *Server) putMetadataLang(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "language", "languages.metadata", s.Cfg.MetadataLangs, s.State.SetMetadataLang)
}

// putUILang sets the language of a profile's interface: one of
// languages.ui, or "" for the default.
func (s *Server) putUILang(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "language", "languages.ui", s.Cfg.UILangs, s.State.SetUILang)
}

// Themes are the web UI's colour themes, one per profile colour; the UI
// draws them (web/src/lib/themes.js).
var Themes = []string{"cinema", "night", "forest", "sunset", "dusk", "sunny", "candy", "plain"}

// putTheme sets a profile's colour theme: one of Themes, or "" for the
// theme of its colour.
func (s *Server) putTheme(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "theme", "the themes", Themes, s.State.SetTheme)
}

// putZoom sets how big a profile's web UI is drawn: {"percent": n}, n
// from state.ZoomMin to state.ZoomMax (100 is normal).
func (s *Server) putZoom(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %q", r.PathValue("id")))
		return
	}
	var in struct {
		Percent *int `json:"percent"`
	}
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Percent == nil || *in.Percent < state.ZoomMin || *in.Percent > state.ZoomMax {
		writeError(w, http.StatusBadRequest, fmt.Errorf("percent must be from %d to %d", state.ZoomMin, state.ZoomMax))
		return
	}
	err = s.State.SetUIZoom(r.Context(), id, *in.Percent)
	switch {
	case errors.Is(err, state.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	p, err := s.State.Profile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profileOfState(p))
}

// Shows are which titles a profile's lists can show besides all ("").
var Shows = []string{"playable"}

// putShow sets which titles a profile's lists show: "playable" (only
// those a browser plays now), or "" for all.
func (s *Server) putShow(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "show", "the choices", Shows, s.State.SetShow)
}

// Keyboards are when the on-screen keyboard can open besides only from
// its button (""): "auto", whenever a text field gets focus.
var Keyboards = []string{"auto"}

// putKeyboard sets when a profile's on-screen keyboard opens: "auto", or
// "" for only from its button.
func (s *Server) putKeyboard(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "keyboard", "the choices", Keyboards, s.State.SetKeyboard)
}

// Modes are the openkinos a profile can see besides simple mode ("").
var Modes = []string{"advanced"}

// putMode sets which openkino a profile sees: "advanced", or "" for simple
// mode.
func (s *Server) putMode(w http.ResponseWriter, r *http.Request) {
	s.putChoice(w, r, "mode", "the modes", Modes, s.State.SetMode)
}

// postShuffle gives a profile a new home seed, so its home rows come in a
// new order, and returns the profile.
func (s *Server) postShuffle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %q", r.PathValue("id")))
		return
	}
	// Below 2^53, so the number survives JSON in a browser.
	err = s.State.SetHomeSeed(r.Context(), id, rand.Int64N(1<<53))
	switch {
	case errors.Is(err, state.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	p, err := s.State.Profile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profileOfState(p))
}

// putChoice saves a profile's choice, the body's field, among allowed
// (named by what) with set, and returns the profile. "" is the default.
func (s *Server) putChoice(w http.ResponseWriter, r *http.Request, field, what string, allowed []string,
	set func(context.Context, int64, string) error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %q", r.PathValue("id")))
		return
	}
	var in map[string]string
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	for k := range in {
		if k != field {
			writeError(w, http.StatusBadRequest, fmt.Errorf("bad request body: unknown field %q", k))
			return
		}
	}
	v := in[field]
	if v != "" && !slices.Contains(allowed, v) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not one of %s %v", v, what, allowed))
		return
	}
	err = set(r.Context(), id, v)
	switch {
	case errors.Is(err, state.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	p, err := s.State.Profile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profileOfState(p))
}

func (s *Server) putStyle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %q", r.PathValue("id")))
		return
	}
	var in styleView
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var problems []error
	if in.SizePercent < 50 || in.SizePercent > 300 {
		problems = append(problems, fmt.Errorf("size_percent: %d is not between 50 and 300", in.SizePercent))
	}
	if !reColor.MatchString(in.Color) {
		problems = append(problems, fmt.Errorf(`color: %q is not "#rrggbb"`, in.Color))
	}
	if in.Outline < 0 || in.Outline > 10 {
		problems = append(problems, fmt.Errorf("outline: %d is not between 0 and 10", in.Outline))
	}
	if strings.TrimSpace(in.Font) == "" || len(in.Font) > 100 {
		problems = append(problems, errors.New("font: a CSS font family, up to 100 characters"))
	}
	if err := errors.Join(problems...); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = s.State.SetSubtitleStyle(r.Context(), id, state.SubtitleStyle{SizePercent: in.SizePercent, Color: in.Color, Outline: in.Outline, Font: in.Font})
	if errors.Is(err, state.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("no profile %d", id))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	p, err := s.State.Profile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profileOfState(p))
}

type progressIn struct {
	PositionMS int64 `json:"position_ms"`
	DurationMS int64 `json:"duration_ms"`
	// PlayedMS is how long the video really played since the last save,
	// seeks left out; it adds up to tell a start from a peek
	// (state.Progress.Started). A client that does not send it counts the
	// position as played, as before.
	PlayedMS *int64 `json:"played_ms"`
}

// putProgress saves a position; past 90% the video counts as watched. The
// guest keeps no history: accepted, not saved.
func (s *Server) putProgress(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in progressIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	dur := time.Duration(in.DurationMS) * time.Millisecond
	if dur <= 0 {
		dur = ref.video.Duration
	}
	pos := time.Duration(in.PositionMS) * time.Millisecond
	if pos < 0 || dur <= 0 || pos > dur+5*time.Second {
		writeError(w, http.StatusBadRequest, fmt.Errorf("position %v is outside the video (%v)", pos, dur))
		return
	}
	p := profileOf(r)
	out := progressView{PositionMS: pos.Milliseconds(), DurationMS: dur.Milliseconds(), Watched: float64(pos) >= watchedAt*float64(dur), UpdatedAt: s.Now().UTC()}
	if !p.KeepHistory {
		writeJSON(w, http.StatusOK, out)
		return
	}
	prev, err := s.State.Progress(r.Context(), p.ID, ref.video.ID)
	if err != nil && !errors.Is(err, state.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out.Watched = out.Watched || prev.Watched // once watched, a rewind does not unwatch
	played := max(prev.Played, pos)
	if in.PlayedMS != nil {
		if *in.PlayedMS < 0 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("played_ms %d is negative", *in.PlayedMS))
			return
		}
		played = prev.Played + min(time.Duration(*in.PlayedMS)*time.Millisecond, dur)
	}
	if err := s.State.SaveProgress(r.Context(), state.Progress{ProfileID: p.ID, VideoID: ref.video.ID, Position: pos, Duration: dur, Played: min(played, 100*dur), Watched: out.Watched}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if out.Watched && !prev.Watched {
		s.watchedOff(r.Context(), p, ref.title)
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteProgress takes a video out of Continue watching: its position and
// time played are forgotten, watched stays.
func (s *Server) deleteProgress(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.ClearPosition(r.Context(), p.ID, ref.video.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type watchedIn struct {
	Watched bool `json:"watched"`
}

// putWatched marks a video watched or not; given a series' id, every
// episode of it the library has.
func (s *Server) putWatched(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	var title *catalog.Title
	var videos []string
	if t := lib.titles[r.PathValue("videoId")]; t != nil && t.Kind == catalog.KindSeries {
		title = t
		for _, v := range t.Videos {
			videos = append(videos, v.ID)
		}
	} else {
		_, ref, ok := s.findVideo(w, r)
		if !ok {
			return
		}
		title, videos = ref.title, []string{ref.video.ID}
	}
	var in watchedIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p := profileOf(r)
	if p.KeepHistory {
		for _, id := range videos {
			if err := s.State.SetWatched(r.Context(), p.ID, id, in.Watched); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
		}
		if in.Watched {
			s.watchedOff(r.Context(), p, title)
		}
	}
	writeJSON(w, http.StatusOK, in)
}

type audioIn struct {
	Track int `json:"track"`
}

func (s *Server) putAudio(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in audioIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !slices.ContainsFunc(ref.video.AudioTracks, func(a catalog.AudioTrack) bool { return a.Index == in.Track }) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("no audio track %d", in.Track))
		return
	}
	if p := profileOf(r); p.KeepHistory {
		if err := s.State.SetAudioChoice(r.Context(), p.ID, ref.video.ID, in.Track); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, in)
}

type choiceIn struct {
	Language string `json:"language"`
	File     string `json:"file"`
	Scope    string `json:"scope"` // "video" (default) or "series"
}

// putSubtitleChoice confirms a subtitle for the video, or as the default
// for its series. Shared by every profile.
func (s *Server) putSubtitleChoice(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in choiceIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !slices.ContainsFunc(ref.video.Subtitles, func(c catalog.Subtitle) bool { return c.File == in.File && c.Language == in.Language }) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s is not a %s subtitle of %s", in.File, in.Language, ref.video.ID))
		return
	}
	c := state.SubtitleChoice{TargetID: ref.video.ID, Scope: state.ScopeVideo, Language: in.Language, File: in.File}
	switch in.Scope {
	case "", state.ScopeVideo:
	case state.ScopeSeries:
		if ref.episode == nil {
			writeError(w, http.StatusBadRequest, errors.New("scope series: this video is not an episode"))
			return
		}
		c.TargetID, c.Scope = ref.title.ID, state.ScopeSeries
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf(`scope: %q must be "video" or "series"`, in.Scope))
		return
	}
	if err := s.State.ConfirmSubtitle(r.Context(), c); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	c.Confirmed = true
	writeJSON(w, http.StatusOK, choiceOf(c))
}

type syncIn struct {
	File    string       `json:"file"`
	Anchors []anchorView `json:"anchors"`
}

func (s *Server) putSync(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in syncIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !slices.ContainsFunc(ref.video.Subtitles, func(c catalog.Subtitle) bool { return c.File == in.File }) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s is not a subtitle of %s", in.File, ref.video.ID))
		return
	}
	anchors := make([]state.Anchor, 0, len(in.Anchors))
	for _, a := range in.Anchors {
		anchors = append(anchors, state.Anchor{At: time.Duration(a.AtMS) * time.Millisecond, Offset: time.Duration(a.OffsetMS) * time.Millisecond, Mode: a.Mode})
	}
	if err := syncmap.Validate(anchors); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.State.SetSyncMap(r.Context(), ref.video.ID, in.File, anchors); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

type fileIn struct {
	File string `json:"file"`
}

type messageView struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// postExport bakes a subtitle's sync map into its .vtt (and clears the map).
func (s *Server) postExport(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in fileIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !slices.ContainsFunc(ref.video.Subtitles, func(c catalog.Subtitle) bool { return c.File == in.File }) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s is not a subtitle of %s", in.File, ref.video.ID))
		return
	}
	msg, err := s.Ingest.SubsExport(r.Context(), ref.video.ID, in.File)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.events().Info("subtitles exported", "video", ref.video.ID, "file", in.File, "msg", msg)
	writeJSON(w, http.StatusOK, messageView{Status: "done", Message: msg})
}

type requestIn struct {
	Language string `json:"language"`
}

// liveSearch bounds a live "find more".
const liveSearch = 45 * time.Second

// postRequest is "find more": a live search when there is internet (and
// quota); otherwise the request is queued for subs.sh.
func (s *Server) postRequest(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	var in requestIn
	if err := readJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if !slices.Contains(s.Cfg.SubtitleLangs, in.Language) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a configured subtitle language (%s)", in.Language, strings.Join(s.Cfg.SubtitleLangs, ", ")))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), liveSearch)
	defer cancel()
	start := time.Now()
	msg, err := s.Ingest.FindMore(ctx, ref.video.ID, in.Language)
	if err == nil {
		s.events().Info("find more: searched", "video", ref.video.ID, "lang", in.Language, "took", time.Since(start), "msg", msg)
		if err := s.refreshSubtitles(r.Context(), ref); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, messageView{Status: state.RequestDone, Message: msg})
		return
	}
	if !errors.Is(err, provider.ErrUnavailable) && !errors.Is(err, provider.ErrQuota) &&
		!errors.Is(err, provider.ErrNoProviders) && !errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	req, qerr := s.State.AddSubtitleRequest(r.Context(), ref.video.ID, in.Language)
	if qerr == nil {
		qerr = s.State.UpdateSubtitleRequest(r.Context(), req.ID, state.RequestQueued, err.Error()) // why it waits
	}
	if qerr != nil {
		writeError(w, http.StatusInternalServerError, qerr)
		return
	}
	s.events().Warn("find more: no live search, queued for subs.sh", "video", ref.video.ID, "lang", in.Language, "why", err)
	writeJSON(w, http.StatusAccepted, requestView{ID: req.ID, Language: req.Language, Status: req.Status,
		Message: "queued for subs.sh: " + err.Error(), At: req.RequestedAt})
}

// refreshSubtitles copies a video's subtitles from its meta.json (which
// find more updated) into catalog.db, and reloads the library.
func (s *Server) refreshSubtitles(ctx context.Context, ref videoRef) error {
	dir := filepath.Join(s.L.Root, filepath.FromSlash(path.Dir(ref.video.File)))
	d, err := meta.Load(filepath.Join(dir, meta.FileName))
	if err != nil {
		return err
	}
	var v *meta.Video
	switch x := d.(type) {
	case *meta.Movie:
		v = x.Video
	case *meta.Episode:
		v = x.Video
	}
	if v == nil {
		return fmt.Errorf("%s: no video in meta.json", dir)
	}
	subs := make([]catalog.Subtitle, 0, len(v.Subtitles))
	for _, sub := range v.Subtitles {
		subs = append(subs, catalog.Subtitle{File: sub.File, Language: sub.Language, Source: sub.Source, SourceID: sub.SourceID, Score: sub.Score})
	}
	// In place: this server (and maybe a browser's requests right now) is
	// reading the file, so its journal mode must not change.
	st, err := catalogsqlite.Open(ctx, s.L.CatalogDB(), catalogsqlite.Options{InPlace: true, Log: logx.Component(s.Log, "db")})
	if err != nil {
		return err
	}
	err = st.PutSubtitles(ctx, ref.video.ID, subs)
	if cerr := st.Close(); err == nil {
		err = cerr
	}
	s.catalog.invalidate()
	if err == nil {
		logx.Component(s.Log, "catalog").Info("video's subtitles updated in catalog.db", "video", ref.video.ID, "subtitles", len(subs))
	}
	return err
}
