package api

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/journey"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// makeJourneys runs the JourneyMaker over the library.
func makeJourneys(titles []*catalog.Title) []journey.Journey {
	in := make([]journey.Title, 0, len(titles))
	for _, t := range titles {
		jt := journey.Title{ID: t.ID, Kind: t.Kind, Name: t.Title, Year: t.Year}
		for _, g := range t.Genres {
			jt.Genres = append(jt.Genres, journey.Genre{ID: g.ID, Name: g.Name})
		}
		for _, c := range credits(t, catalog.RoleDirector) {
			jt.Directors = append(jt.Directors, journey.Person{ID: c.PersonID, Name: c.Name})
		}
		for _, c := range credits(t, catalog.RoleActor) {
			jt.Cast = append(jt.Cast, journey.Person{ID: c.PersonID, Name: c.Name})
		}
		in = append(in, jt)
	}
	return journey.Rules{}.Make(in)
}

// journeyCard is a journey as a card: what it is, and where the profile
// is in it.
type journeyCard struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Group  string            `json:"group,omitempty"`
	Label  string            `json:"label"`
	Reason string            `json:"reason"`
	Args   map[string]string `json:"args,omitempty"`
	Count  int               `json:"count"`
	// Photo is the person's, for directors and actors.
	Photo   imageView   `json:"photo,omitempty"`
	Posters []imageView `json:"posters"` // the first few titles'
	// The profile's progress: Started once it pressed Start; Seen counts
	// titles watched since; Next is the one to watch (the first when not
	// started); Finished when all are seen.
	Started   bool          `json:"started"`
	StartedAt *time.Time    `json:"started_at,omitempty"`
	Seen      int           `json:"seen"`
	Finished  bool          `json:"finished"`
	Next      *titleSummary `json:"next,omitempty"`
	activity  time.Time     // the run's start or its latest title seen
}

// journeyStep is a title in a journey page.
type journeyStep struct {
	Title titleSummary `json:"title"`
	// Seen this time through; WatchedBefore when watched, but not since
	// the start.
	Seen          bool `json:"seen"`
	WatchedBefore bool `json:"watched_before"`
	Next          bool `json:"next"`
}

type journeyDetail struct {
	journeyCard
	Titles []journeyStep `json:"titles"`
}

type kindView struct {
	Kind     string        `json:"kind"`
	Count    int           `json:"count"`
	Posters  []imageView   `json:"posters"`  // a film strip's worth, a poster per journey
	Examples []exampleView `json:"examples"` // its biggest journeys, by name
}

// exampleView names a journey (the interface words it from kind and args).
type exampleView struct {
	ID    string            `json:"id"`
	Kind  string            `json:"kind"`
	Label string            `json:"label"`
	Args  map[string]string `json:"args,omitempty"`
}

// kindPosters and kindExamples are how many posters and names a kind's
// tile shows.
const (
	kindPosters  = 8
	kindExamples = 3
)

type groupView struct {
	ID      string      `json:"id"`
	Count   int         `json:"count"` // journeys in it
	Posters []imageView `json:"posters"`
}

// postersIn is how many posters a card or tile shows.
const postersIn = 4

// journeyProgress is a profile's place in a journey.
type journeyProgress struct {
	started   bool
	startedAt time.Time
	seen      []bool // by title, this time through
	before    []bool // watched, but not since the start
	next      int    // index of the next title, -1 when finished
	activity  time.Time
}

// seenSince: a movie watched, or every episode of a series, with the last
// progress after since and not half way through a new viewing.
func (w *watching) seenSince(t *catalog.Title, since time.Time) (seen bool, at time.Time) {
	if w == nil || len(t.Videos) == 0 {
		return false, time.Time{}
	}
	for _, v := range t.Videos {
		p, ok := w.byVideo[v.ID]
		if !ok || !p.Watched || p.UpdatedAt.Before(since) {
			return false, time.Time{}
		}
		if p.Position > 0 && p.Duration > 0 && p.Position*10 < p.Duration*9 {
			return false, time.Time{} // watched before, and now part way through again
		}
		if p.UpdatedAt.After(at) {
			at = p.UpdatedAt
		}
	}
	return true, at
}

func (l *library) progressIn(j *journey.Journey, w *watching, runs map[string]time.Time) journeyProgress {
	n := len(j.Titles)
	pr := journeyProgress{seen: make([]bool, n), before: make([]bool, n), next: 0}
	pr.startedAt, pr.started = runs[j.ID]
	pr.activity = pr.startedAt
	last := -1
	for i, id := range j.Titles {
		t := l.titles[id]
		if t == nil {
			continue
		}
		if pr.started {
			if ok, at := w.seenSince(t, pr.startedAt); ok {
				pr.seen[i], last = true, i
				if at.After(pr.activity) {
					pr.activity = at
				}
				continue
			}
		}
		pr.before[i] = w.titleWatched(t)
	}
	if !pr.started {
		return pr
	}
	pr.next = -1
	for i := last + 1; i < n && pr.next < 0; i++ {
		if !pr.seen[i] {
			pr.next = i
		}
	}
	for i := 0; i < n && pr.next < 0; i++ {
		if !pr.seen[i] {
			pr.next = i
		}
	}
	return pr
}

func (l *library) card(j *journey.Journey, w *watching, runs map[string]time.Time) journeyCard {
	pr := l.progressIn(j, w, runs)
	c := journeyCard{ID: j.ID, Kind: j.Kind, Group: j.Group, Label: j.Label, Reason: j.Reason, Args: j.Args,
		Count: len(j.Titles), Started: pr.started, Posters: l.posters(j.Titles), activity: pr.activity}
	if pid := j.Args["person_id"]; pid != "" {
		if p, ok := l.people[pid]; ok {
			c.Photo = picture(imgPerson, p.ID, p.Photo, "photo")
		}
	}
	if pr.started {
		at := pr.startedAt
		c.StartedAt = &at
	}
	for _, s := range pr.seen {
		if s {
			c.Seen++
		}
	}
	c.Finished = pr.started && pr.next < 0
	if pr.next >= 0 {
		if t := l.titles[j.Titles[pr.next]]; t != nil {
			s := summary(t, w)
			c.Next = &s
		}
	}
	return c
}

func (l *library) posters(ids []string) []imageView {
	out := []imageView{}
	for _, id := range ids {
		if len(out) == postersIn {
			break
		}
		if t := l.titles[id]; t != nil && t.Poster != "" {
			out = append(out, picture(imgTitle, t.ID, t.Poster, "poster"))
		}
	}
	return out
}

func (l *library) journey(id string) (*journey.Journey, bool) {
	i, ok := l.journeyByID[id]
	if !ok {
		return nil, false
	}
	return &l.journeys[i], true
}

// pick is a journey to suggest for tonight: one the profile has not
// started, of a director or an actor with a photo (else any not started),
// of three titles or more; chosen by the profile's home seed, so it stays
// until the profile shuffles.
func (l *library) pick(runs map[string]time.Time, seed uint64) *journey.Journey {
	var best, rest []*journey.Journey
	for i := range l.journeys {
		j := &l.journeys[i]
		if _, started := runs[j.ID]; started || len(j.Titles) < 3 {
			continue
		}
		if p, ok := l.people[j.Args["person_id"]]; ok && p.Photo != "" {
			best = append(best, j)
		} else {
			rest = append(rest, j)
		}
	}
	if len(best) == 0 {
		best = rest
	}
	if len(best) == 0 {
		return nil
	}
	return best[rand.New(rand.NewPCG(seed, 0x6a6f75726e6579)).IntN(len(best))]
}

// ownFirst orders cards: the profile's unfinished ones, latest activity
// first, then the rest as the maker gave them.
func ownFirst(cs []journeyCard) {
	rank := func(c journeyCard) int {
		if c.Started && !c.Finished {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(cs, func(a, b journeyCard) int {
		if r := cmp.Compare(rank(a), rank(b)); r != 0 || rank(a) == 1 {
			return r
		}
		return b.activity.Compare(a.activity)
	})
}

// getJourneys: without kind, the profile's unfinished journeys and the
// kinds; with kind, its groups (when it has them and no group is asked
// for) or its journeys.
func (s *Server) getJourneys(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	p := profileOf(r)
	wt, _, err := s.watchingOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runs, err := s.State.JourneyRuns(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	kind, group := r.URL.Query().Get("kind"), r.URL.Query().Get("group")
	if kind == "" {
		out := struct {
			Continue []journeyCard `json:"continue"`
			Pick     *journeyCard  `json:"pick,omitempty"`
			Kinds    []kindView    `json:"kinds"`
		}{Continue: []journeyCard{}, Kinds: []kindView{}}
		for _, k := range journey.Kinds {
			kv := kindView{Kind: k, Posters: []imageView{}, Examples: []exampleView{}}
			var of []*journey.Journey
			for i := range lib.journeys {
				if j := &lib.journeys[i]; j.Kind == k {
					of = append(of, j)
				}
			}
			kv.Count = len(of)
			// The biggest first: their posters and names show the kind best.
			slices.SortStableFunc(of, func(a, b *journey.Journey) int { return len(b.Titles) - len(a.Titles) })
			used := map[string]bool{}
			for _, j := range of {
				if len(kv.Posters) == kindPosters {
					break
				}
				for _, id := range j.Titles {
					if t := lib.titles[id]; t != nil && t.Poster != "" && !used[id] {
						used[id] = true
						kv.Posters = append(kv.Posters, picture(imgTitle, t.ID, t.Poster, "poster"))
						break
					}
				}
			}
			for _, j := range of[:min(kindExamples, len(of))] {
				kv.Examples = append(kv.Examples, exampleView{ID: j.ID, Kind: j.Kind, Label: j.Label, Args: j.Args})
			}
			if kv.Count > 0 {
				out.Kinds = append(out.Kinds, kv)
			}
		}
		if j := lib.pick(runs, uint64(p.HomeSeed)); j != nil {
			c := lib.card(j, wt, runs)
			out.Pick = &c
		}
		for id := range runs {
			if j, ok := lib.journey(id); ok {
				if c := lib.card(j, wt, runs); !c.Finished {
					out.Continue = append(out.Continue, c)
				}
			}
		}
		ownFirst(out.Continue)
		writeJSON(w, http.StatusOK, out)
		return
	}
	if !slices.Contains(journey.Kinds, kind) {
		writeError(w, http.StatusNotFound, fmt.Errorf("no journeys of kind %q", kind))
		return
	}
	out := struct {
		Kind     string        `json:"kind"`
		Group    string        `json:"group,omitempty"`
		Groups   []groupView   `json:"groups,omitempty"`
		Journeys []journeyCard `json:"journeys"`
	}{Kind: kind, Group: group, Journeys: []journeyCard{}}
	grouped := false
	for i := range lib.journeys {
		j := &lib.journeys[i]
		if j.Kind != kind {
			continue
		}
		if j.Group != "" && group == "" {
			grouped = true
			if n := len(out.Groups); n == 0 || out.Groups[n-1].ID != j.Group {
				out.Groups = append(out.Groups, groupView{ID: j.Group, Posters: []imageView{}})
			}
			g := &out.Groups[len(out.Groups)-1]
			g.Count++
			if len(g.Posters) < postersIn {
				g.Posters = append(g.Posters, lib.posters(j.Titles[:1])...)
			}
			continue
		}
		if group != "" && j.Group != group {
			continue
		}
		out.Journeys = append(out.Journeys, lib.card(j, wt, runs))
	}
	if !grouped {
		out.Groups = nil
	}
	ownFirst(out.Journeys)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getJourney(w http.ResponseWriter, r *http.Request) {
	s.journeyDetail(w, r, http.StatusOK)
}

func (s *Server) journeyDetail(w http.ResponseWriter, r *http.Request, status int) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	j, ok := lib.journey(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no journey %q", r.PathValue("id")))
		return
	}
	p := profileOf(r)
	wt, _, err := s.watchingOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runs, err := s.State.JourneyRuns(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	pr := lib.progressIn(j, wt, runs)
	out := journeyDetail{journeyCard: lib.card(j, wt, runs), Titles: []journeyStep{}}
	for i, id := range j.Titles {
		t := lib.titles[id]
		if t == nil {
			continue
		}
		out.Titles = append(out.Titles, journeyStep{Title: summary(t, wt), Seen: pr.seen[i], WatchedBefore: pr.before[i], Next: i == pr.next})
	}
	writeJSON(w, status, out)
}

// postJourneyStart starts the journey for the profile, or starts it again.
func (s *Server) postJourneyStart(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if _, ok := lib.journey(id); !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no journey %q", id))
		return
	}
	if _, err := s.State.StartJourney(r.Context(), profileOf(r).ID, id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.journeyDetail(w, r, http.StatusOK)
}

// deleteJourneyStart: the profile leaves the journey.
func (s *Server) deleteJourneyStart(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if strings.TrimSpace(id) == "" {
		writeError(w, http.StatusNotFound, errors.New("no journey"))
		return
	}
	if err := s.State.LeaveJourney(r.Context(), profileOf(r).ID, id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.journeyDetail(w, r, http.StatusOK)
}
