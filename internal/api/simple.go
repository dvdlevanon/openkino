package api

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/programme"
	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// Simple mode's home: the programme's rows on now, and one big title.

// planAgainAfter is how long to wait before planning the first programme
// again when the library was too small for one.
const planAgainAfter = time.Minute

type simpleView struct {
	Big      *bigView        `json:"big"` // null when no title of the rows has a backdrop
	Continue []resumeView    `json:"continue"`
	Rows     []programmeView `json:"rows"` // the row that started last first
}

type bigView struct {
	titleSummary
	Overview string `json:"overview"`
}

type programmeView struct {
	Theme string         `json:"theme"`
	Name  string         `json:"name"` // in the profile's interface language
	Line  string         `json:"line"`
	Items []titleSummary `json:"items"`
}

// firstPlan keeps the server from planning twice at once, or at every
// page of a library too small for a programme.
type firstPlan struct {
	mu    sync.Mutex
	tried time.Time
}

// rowsOn are the programme's rows on today. When there is no programme at
// all (an upgrade, or a new library) the first one is planned here.
func (s *Server) rowsOn(ctx context.Context) ([]programme.Row, error) {
	on := func() ([]programme.Row, error) {
		kept, err := s.State.Programme(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]programme.Row, 0, len(kept))
		for _, r := range kept {
			rows = append(rows, programme.Row{Place: r.Place, From: r.From, Theme: r.Theme, Name: r.Name, Line: r.Line, Titles: r.Titles})
		}
		return programme.On(rows, programme.Day(s.Now().Local())), nil
	}
	rows, err := on()
	if err != nil || len(rows) > 0 || s.Ingest == nil {
		return rows, err
	}
	s.firstPlan.mu.Lock()
	defer s.firstPlan.mu.Unlock()
	if rows, err = on(); err != nil || len(rows) > 0 || s.Now().Sub(s.firstPlan.tried) < planAgainAfter {
		return rows, err
	}
	s.firstPlan.tried = s.Now()
	rep, err := s.Ingest.Programme(ctx, ingest.ProgrammeWeeks, "", false)
	if err != nil {
		// Home still has Continue watching.
		s.Log.Warn("cannot plan the first programme", "err", err)
		return nil, nil
	}
	s.events().Info("programme planned", "on", len(rep.On), "coming", len(rep.Coming))
	return on()
}

func (s *Server) getSimple(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	ctx, p := r.Context(), profileOf(r)
	wt, hist, err := s.watchingOf(ctx, p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out, err := s.State.NotForUs(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rows, err := s.rowsOn(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// What the profile watched is not offered to it.
	offered := func(t *catalog.Title) bool { return t != nil && !out[t.ID] && !wt.titleWatched(t) && playable(t) }
	v := simpleView{Continue: continueOf(lib, wt, hist), Rows: []programmeView{}}
	lang := cmp.Or(p.UILang, s.Cfg.UILangs[0])
	var all []*catalog.Title // what the big title is picked from
	slices.SortStableFunc(rows, func(a, b programme.Row) int { return b.From.Compare(a.From) })
	for _, row := range rows {
		pv := programmeView{Theme: row.Theme, Name: cmp.Or(row.Name[lang], row.Name["en"]), Line: cmp.Or(row.Line[lang], row.Line["en"])}
		for _, id := range row.Titles {
			if t := lib.titles[id]; offered(t) {
				pv.Items = append(pv.Items, summary(t, wt))
				all = append(all, t)
			}
		}
		if len(pv.Items) > 0 {
			v.Rows = append(v.Rows, pv)
		}
	}
	if t := bigOf(all, s.Now().Local()); t != nil {
		v.Big = &bigView{titleSummary: summary(t, wt), Overview: t.Overview}
	}
	writeJSON(w, http.StatusOK, v)
}

// bigOf picks the week's big title: the same from one change day to the
// next, unless it was watched or taken out.
func bigOf(titles []*catalog.Title, now time.Time) *catalog.Title {
	day := programme.Day(now)
	day = day.AddDate(0, 0, -((int(day.Weekday()) - int(programme.ChangeDay) + 7) % 7))
	var best *catalog.Title
	var least uint64
	for _, t := range titles {
		if t.Backdrop == "" {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(day.Format(time.DateOnly) + t.ID))
		if n := h.Sum64(); best == nil || n < least {
			best, least = t, n
		}
	}
	return best
}

// putNotForUs keeps a title out of simple mode's programme, for the whole
// house; deleteNotForUs lets it back in.
func (s *Server) putNotForUs(w http.ResponseWriter, r *http.Request)    { s.setNotForUs(w, r, true) }
func (s *Server) deleteNotForUs(w http.ResponseWriter, r *http.Request) { s.setNotForUs(w, r, false) }

func (s *Server) setNotForUs(w http.ResponseWriter, r *http.Request, out bool) {
	t, ok := s.laterTitle(w, r)
	if !ok {
		return
	}
	if err := s.State.SetNotForUs(r.Context(), t.ID, out); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("%s: %w", t.ID, err))
		return
	}
	s.events().Info("not for us", "title", t.ID, "out", out)
	w.WriteHeader(http.StatusNoContent)
}
