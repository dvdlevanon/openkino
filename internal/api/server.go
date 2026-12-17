// Package api is openkino's server: the JSON API the web UI uses, the
// media files with HTTP range requests, and the embedded UI. It reads
// catalog.db and the library and writes state.db; "find more" and export
// also change a title's subtitle files, through the same code ingest uses.
// Watching never needs the internet.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/layout"
	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// Server is the openkino HTTP server.
type Server struct {
	L       layout.Layout
	Cfg     *config.Config
	State   state.Store
	Ingest  *ingest.Env // find more, export, the encode queue
	Log     *slog.Logger
	catalog *catalogHolder
	// Now is the clock; tests set it.
	Now func() time.Time
	// AllowRemote lets any address in (tests over a non-LAN interface).
	AllowRemote bool
	// UI is the built web UI; nil serves a page saying it is missing.
	UI fs.FS

	folderSizes folderSizes // the admin page's, measured in the background
	copies      copyQueue   // copies to plugged-in drives
	firstPlan   firstPlan   // the programme, when there is none
	baseMu      sync.Mutex
	base        context.Context //nolint:containedctx // Serve's, for work that outlives a request
}

// New makes a server for a root.
func New(l layout.Layout, cfg *config.Config, st state.Store, env *ingest.Env, log *slog.Logger) *Server {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Server{L: l, Cfg: cfg, State: st, Ingest: env, Log: log, catalog: &catalogHolder{path: l.CatalogDB(), log: log}, Now: time.Now}
}

// events is the log of what the family does that changes something
// (profiles, subtitles); the request lines say the rest.
func (s *Server) events() *slog.Logger { return logx.Component(s.Log, "event") }

// Close releases the catalog.
func (s *Server) Close() { s.catalog.close() }

// Handler is every route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Reads.
	mux.HandleFunc("GET /api/profiles", s.getProfiles)
	mux.HandleFunc("POST /api/profiles", s.createProfile)
	mux.HandleFunc("PUT /api/profiles/{id}", s.updateProfile)
	mux.HandleFunc("GET /api/home", s.withProfile(s.getHome))
	mux.HandleFunc("GET /api/simple", s.withProfile(s.getSimple))
	mux.HandleFunc("PUT /api/not-for-us/{id}", s.withProfile(s.putNotForUs))
	mux.HandleFunc("DELETE /api/not-for-us/{id}", s.withProfile(s.deleteNotForUs))
	mux.HandleFunc("GET /api/series", s.withProfile(s.getSeries))
	mux.HandleFunc("GET /api/journeys", s.withProfile(s.getJourneys))
	mux.HandleFunc("GET /api/journeys/{id}", s.withProfile(s.getJourney))
	mux.HandleFunc("POST /api/journeys/{id}/start", s.withProfile(s.postJourneyStart))
	mux.HandleFunc("DELETE /api/journeys/{id}/start", s.withProfile(s.deleteJourneyStart))
	mux.HandleFunc("GET /api/shelves", s.withProfile(s.getShelves))
	mux.HandleFunc("GET /api/shelves/missing", s.withProfile(s.getShelvesMissing))
	mux.HandleFunc("GET /api/shelves/missing.txt", s.withProfile(s.getShelvesMissingText))
	mux.HandleFunc("GET /api/shelves/{id}", s.withProfile(s.getShelf))
	mux.HandleFunc("PUT /api/unwanted/{id}", s.withProfile(s.putUnwanted))
	mux.HandleFunc("DELETE /api/unwanted/{id}", s.withProfile(s.deleteUnwanted))
	mux.HandleFunc("GET /api/genres", s.getGenres)
	mux.HandleFunc("GET /api/languages", s.getLanguages)
	mux.HandleFunc("GET /api/titles", s.withProfile(s.getTitles))
	mux.HandleFunc("GET /api/titles/{id}", s.withProfile(s.getTitle))
	mux.HandleFunc("GET /api/titles/{id}/links", s.withProfile(s.getTitleLinks))
	mux.HandleFunc("GET /api/titles/{id}/trivia", s.withProfile(s.getTitleTrivia))
	mux.HandleFunc("GET /api/titles/{id}/seasons/{n}", s.withProfile(s.getSeason))
	mux.HandleFunc("GET /api/videos/{videoId}", s.withProfile(s.getVideo))
	mux.HandleFunc("GET /api/people", s.withProfile(s.getPeople))
	mux.HandleFunc("GET /api/people/{id}", s.withProfile(s.getPerson))
	mux.HandleFunc("GET /api/people/{id}/links", s.withProfile(s.getPersonLinks))
	mux.HandleFunc("GET /api/companies", s.getCompanies)
	mux.HandleFunc("GET /api/companies/{id}", s.withProfile(s.getCompany))
	mux.HandleFunc("GET /api/search", s.getSearch)
	mux.HandleFunc("GET /api/history", s.withProfile(s.getHistory))
	mux.HandleFunc("GET /api/encode-queue", s.getEncodeQueue)
	mux.HandleFunc("GET /api/subtitle-queue", s.getSubtitleQueue)
	// Writes.
	mux.HandleFunc("PUT /api/profiles/{id}/subtitle-style", s.putStyle)
	mux.HandleFunc("PUT /api/profiles/{id}/metadata-language", s.putMetadataLang)
	mux.HandleFunc("PUT /api/profiles/{id}/ui-language", s.putUILang)
	mux.HandleFunc("PUT /api/profiles/{id}/theme", s.putTheme)
	mux.HandleFunc("PUT /api/profiles/{id}/zoom", s.putZoom)
	mux.HandleFunc("PUT /api/profiles/{id}/show", s.putShow)
	mux.HandleFunc("PUT /api/profiles/{id}/keyboard", s.putKeyboard)
	mux.HandleFunc("PUT /api/profiles/{id}/mode", s.putMode)
	mux.HandleFunc("GET /api/drives", s.getDrives)
	mux.HandleFunc("GET /api/drives/folder", s.getFolder)
	mux.HandleFunc("POST /api/drives/folder", s.postFolder)
	mux.HandleFunc("GET /api/copies", s.getCopies)
	mux.HandleFunc("GET /api/copies/preview", s.withProfile(s.getCopyPreview))
	mux.HandleFunc("POST /api/copies", s.withProfile(s.postCopy))
	mux.HandleFunc("DELETE /api/copies/{id}", s.deleteCopy)
	mux.HandleFunc("POST /api/profiles/{id}/shuffle", s.postShuffle)
	mux.HandleFunc("GET /api/admin", s.getAdmin)
	mux.HandleFunc("PUT /api/progress/{videoId}", s.withProfile(s.putProgress))
	mux.HandleFunc("DELETE /api/progress/{videoId}", s.withProfile(s.deleteProgress))
	mux.HandleFunc("PUT /api/watched/{videoId}", s.withProfile(s.putWatched))
	mux.HandleFunc("PUT /api/ratings/{id}", s.withProfile(s.putRating))
	mux.HandleFunc("DELETE /api/ratings/{id}", s.withProfile(s.deleteRating))
	mux.HandleFunc("GET /api/later", s.withProfile(s.getLater))
	mux.HandleFunc("PUT /api/later/{id}", s.withProfile(s.putLater))
	mux.HandleFunc("DELETE /api/later/{id}", s.withProfile(s.deleteLater))
	mux.HandleFunc("PUT /api/audio/{videoId}", s.withProfile(s.putAudio))
	mux.HandleFunc("PUT /api/subtitles/{videoId}/choice", s.putSubtitleChoice)
	mux.HandleFunc("PUT /api/subtitles/{videoId}/sync", s.putSync)
	mux.HandleFunc("POST /api/subtitles/{videoId}/export", s.postExport)
	mux.HandleFunc("POST /api/subtitles/{videoId}/requests", s.postRequest)
	mux.HandleFunc("PUT /api/encode-queue", s.putEncodeQueue)
	// Files.
	mux.HandleFunc("GET /media/{videoId}/video", s.getVideoFile)
	mux.HandleFunc("GET /media/{videoId}/subs/{file}", s.getSubtitleFile)
	mux.HandleFunc("GET /img/{kind}/{id}/{name}", s.getImage)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, errors.New("no such API endpoint"))
	})
	mux.Handle("/", uiHandler(s.UI))
	return s.logRequests(s.recover(s.lanOnly(mux)))
}

// SlowRequest is how long a request may take before its line is a
// warning (video streams excepted: they last as long as the watching).
const SlowRequest = time.Second

// logRequests logs every request once it is answered: method and URL as
// asked (path and query), status, time, bytes sent, who asked, and the
// profile. The API and media at info, images and web UI files at debug
// (a page loads dozens); client errors and slow requests at warn, server
// errors at error.
func (s *Server) logRequests(next http.Handler) http.Handler {
	log := logx.Component(s.Log, "http")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		took := time.Since(start)
		path := r.URL.Path
		stream := strings.HasPrefix(path, "/media/") && strings.HasSuffix(path, "/video")
		level := slog.LevelInfo
		switch {
		case rec.status >= 500:
			level = slog.LevelError
		case rec.status >= 400, took >= SlowRequest && !stream:
			level = slog.LevelWarn
		case !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/media/"):
			level = slog.LevelDebug
		}
		if !log.Enabled(r.Context(), level) {
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		args := []any{"status", rec.status, "took", took, "size", logx.Size(rec.bytes), "from", host}
		if p := r.Header.Get("X-Profile"); p != "" {
			args = append(args, "profile", p)
		}
		if rg := r.Header.Get("Range"); rg != "" {
			args = append(args, "range", rg)
		}
		if rec.err != "" {
			args = append(args, "err", rec.err)
		}
		if took >= SlowRequest && !stream {
			args = append(args, "slow", true)
		}
		log.Log(r.Context(), level, r.Method+" "+r.URL.RequestURI(), args...)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
	err    string // the error answered, if any
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the real writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Serve listens on addr until ctx is done, then shuts down gracefully.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.baseMu.Lock()
	s.base = ctx
	s.baseMu.Unlock()
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Requests' contexts come from ctx, so streams and long handlers stop
	// now; the rest get a moment to finish, then their connections close.
	shut, cancel := context.WithTimeout(context.Background(), ShutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shut); err != nil {
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		logx.Component(s.Log, "server").Warn("requests still running at shutdown: their connections are closed", "waited", ShutdownGrace)
		_ = srv.Close()
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// ShutdownGrace is how long the server waits for requests to finish when
// it stops.
const ShutdownGrace = 2 * time.Second

// lanOnly refuses requests from addresses outside the local network.
func (s *Server) lanOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.AllowRemote {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			ip := net.ParseIP(host)
			if err != nil || ip == nil || !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() {
				writeError(w, http.StatusForbidden, errors.New("openkino serves the local network only"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler { //nolint:errorlint // re-panic the sentinel as net/http expects
					panic(v)
				}
				logx.Component(s.Log, "http").Error("panic", "url", r.URL.RequestURI(), "panic", v, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, errors.New("internal error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// profileKey is the request context key of the active profile.
type profileKey struct{}

// withProfile requires the X-Profile header naming an existing profile.
func (s *Server) withProfile(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Get("X-Profile")
		if v == "" {
			writeError(w, http.StatusBadRequest, errors.New("the X-Profile header is required"))
			return
		}
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("X-Profile %q is not a profile id", v))
			return
		}
		p, err := s.State.Profile(r.Context(), id)
		if errors.Is(err, state.ErrNotFound) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("no profile %d", id))
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), profileKey{}, p)))
	}
}

func profileOf(r *http.Request) state.Profile {
	p, _ := r.Context().Value(profileKey{}).(state.Profile)
	return p
}

func (s *Server) lib(w http.ResponseWriter, r *http.Request) (*library, bool) {
	lib, err := s.catalog.get(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return nil, false
	}
	p := s.profileFor(r)
	return lib.view(langOrder(p.MetadataLang, s.Cfg.MetadataLangs), p.Show == "playable"), true
}

// langsFor is the metadata language order for a request: the profile's
// language (X-Profile), then the config's order.
func (s *Server) langsFor(r *http.Request) []string {
	return langOrder(s.profileFor(r).MetadataLang, s.Cfg.MetadataLangs)
}

// profileFor is the request's profile (X-Profile); the zero profile if
// none.
func (s *Server) profileFor(r *http.Request) state.Profile {
	p, ok := r.Context().Value(profileKey{}).(state.Profile)
	if !ok {
		if id, err := strconv.ParseInt(r.Header.Get("X-Profile"), 10, 64); err == nil {
			p, _ = s.State.Profile(r.Context(), id)
		}
	}
	return p
}

// langOrder puts lang first in langs; "" or a language not in langs keeps
// langs as they are.
func langOrder(lang string, langs []string) []string {
	if lang == "" || !slices.Contains(langs, lang) {
		return langs
	}
	return append([]string{lang}, slices.DeleteFunc(slices.Clone(langs), func(l string) bool { return l == lang })...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, err error) {
	if rec, ok := w.(*statusRecorder); ok {
		rec.err = err.Error() // for the request's log line
	}
	writeJSON(w, status, errorBody{Error: err.Error()})
}

// readJSON decodes a request body, refusing unknown fields.
func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("bad request body: %w", err)
	}
	return nil
}
