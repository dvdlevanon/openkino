package ingest

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/dvdlevanon/openkino/internal/brain/programme"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// ProgrammeWeeks is how many weeks ahead the programme is planned.
const ProgrammeWeeks = 13

// How many votes weigh as much as the average rating: IMDb's, and the
// metadata provider's, which has about a hundredth as many.
const (
	imdbWeight  = 25000
	otherWeight = 250
	voteScale   = 100
)

// ProgrammeReport is the programme: the rows on now, then those to come.
type ProgrammeReport struct {
	DryRun bool               `json:"dry_run,omitempty"`
	On     []ProgrammeRowInfo `json:"on"`
	Coming []ProgrammeRowInfo `json:"coming"`
}

// ProgrammeRowInfo is a row with its titles' names.
type ProgrammeRowInfo struct {
	From   string            `json:"from"` // YYYY-MM-DD
	Place  int               `json:"place"`
	Theme  string            `json:"theme"`
	Name   map[string]string `json:"name"`
	Line   map[string]string `json:"line"`
	Titles []ProgrammeTitle  `json:"titles"`
}

// ProgrammeTitle is a title in a row.
type ProgrammeTitle struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Year    int    `json:"year,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

// Programme plans the simple mode's programme for the coming weeks and
// keeps it (a dry run only reports it). The rows on now are not changed.
// Titles are named in lang where the library has it.
func (e *Env) Programme(ctx context.Context, weeks int, lang string, dryRun bool) (ProgrammeReport, error) {
	rep := ProgrammeReport{DryRun: dryRun}
	cat, err := catalogsqlite.Open(ctx, e.L.CatalogDB(), catalogsqlite.Options{ReadOnly: true, Log: e.DBLog()})
	if err != nil {
		return rep, fmt.Errorf("catalog: %w", err)
	}
	defer cat.Close()
	st, err := e.State(ctx)
	if err != nil {
		return rep, err
	}
	titles, err := allTitles(ctx, cat)
	if err != nil {
		return rep, err
	}
	in := programme.Input{Today: e.Now().Local(), Weeks: weeks}
	if in.Library, err = programmeLibrary(ctx, cat, titles); err != nil {
		return rep, err
	}
	if in.Seen, in.Likes, err = houseHistory(ctx, st, titles); err != nil {
		return rep, err
	}
	if in.Out, err = st.NotForUs(ctx); err != nil {
		return rep, err
	}
	today := programme.Day(in.Today)
	kept, err := st.Programme(ctx)
	if err != nil {
		return rep, err
	}
	for _, r := range kept {
		if !r.From.After(today) {
			in.Before = append(in.Before, programme.Row{Place: r.Place, From: r.From, Theme: r.Theme, Name: r.Name, Line: r.Line, Titles: r.Titles})
		}
	}
	plan := programme.Rules{}.Plan(in)
	if !dryRun {
		rows := make([]state.ProgrammeRow, 0, len(plan))
		for _, r := range plan {
			rows = append(rows, state.ProgrammeRow{From: r.From, Place: r.Place, Theme: r.Theme, Name: r.Name, Line: r.Line, Titles: r.Titles})
		}
		if err := st.PlanProgramme(ctx, today, rows); err != nil {
			return rep, err
		}
	}

	byID := make(map[string]*catalog.Title, len(titles))
	for i := range titles {
		byID[titles[i].ID] = &titles[i]
	}
	info := func(r programme.Row) ProgrammeRowInfo {
		out := ProgrammeRowInfo{From: r.From.Format(time.DateOnly), Place: r.Place, Theme: r.Theme, Name: r.Name, Line: r.Line}
		for _, id := range r.Titles {
			t := byID[id]
			if t == nil {
				continue // it left the library
			}
			name := t.Title
			if l := t.Langs[lang]; l.Title != "" {
				name = l.Title
			}
			out.Titles = append(out.Titles, ProgrammeTitle{ID: id, Title: name, Year: t.Year, Minutes: t.RuntimeMin})
		}
		return out
	}
	all := slices.Concat(in.Before, plan)
	for _, r := range programme.On(all, today) {
		rep.On = append(rep.On, info(r))
	}
	for _, r := range all {
		if r.From.After(today) {
			rep.Coming = append(rep.Coming, info(r))
		}
	}
	return rep, nil
}

func allTitles(ctx context.Context, cat catalog.Reader) ([]catalog.Title, error) {
	ids, err := cat.TitleIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.Title, 0, len(ids))
	for _, id := range ids {
		t, err := cat.Title(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// programmeLibrary is the library as the editor sees it: what browsers
// play now, with what the outside lists and the filmographies say of it.
func programmeLibrary(ctx context.Context, cat catalog.Reader, titles []catalog.Title) ([]programme.Title, error) {
	type rating struct{ score, fame float64 }
	// fame grows with the digits of the votes: about 1 for two million of
	// IMDb's.
	fame := func(votes int) float64 { return math.Log10(float64(max(votes, 1))) / 6.3 }
	outsides, err := cat.OutsideTitles(ctx)
	if err != nil {
		return nil, err
	}
	type key struct {
		kind string
		id   int64
	}
	other := map[key]rating{}
	for _, o := range outsides {
		if o.Votes > 0 && o.TMDBID != 0 {
			other[key{o.Kind, o.TMDBID}] = rating{programme.Weigh(o.Rating, o.Votes, otherWeight), fame(o.Votes * voteScale)}
		}
	}
	lists, err := cat.Lists(ctx)
	if err != nil {
		return nil, err
	}
	imdb, on := map[string]rating{}, map[string][]string{}
	for _, l := range lists {
		for _, x := range l.Entries {
			on[x.IMDbID] = append(on[x.IMDbID], l.ID)
			if x.Votes > 0 {
				imdb[x.IMDbID] = rating{programme.Weigh(x.Rating, x.Votes, imdbWeight), fame(x.Votes)}
			}
		}
	}

	var out []programme.Title
	for i := range titles {
		t := &titles[i]
		if !slices.ContainsFunc(t.Videos, func(v catalog.Video) bool { return Plays(&v) }) {
			continue
		}
		p := programme.Title{ID: t.ID, Kind: t.Kind, Name: t.Title, Year: t.Year, Minutes: t.RuntimeMin, Overview: t.Overview, Lists: on[t.ID]}
		if en := t.Langs["en"]; en.Title != "" || en.Overview != "" { // the themes' words are English
			p.Name, p.Overview = cmp.Or(en.Title, p.Name), cmp.Or(en.Overview, p.Overview)
		}
		for _, g := range t.Genres {
			p.Genres = append(p.Genres, g.ID)
		}
		r, ok := imdb[t.ID]
		if !ok {
			r, ok = other[key{t.Kind, t.TMDBID}]
		}
		p.Rated, p.Score, p.Fame = ok, r.score, r.fame
		credits := slices.Clone(t.Credits)
		slices.SortStableFunc(credits, func(a, b catalog.Credit) int { return a.BillingOrder - b.BillingOrder })
		for _, c := range credits {
			switch c.Role {
			case catalog.RoleDirector:
				p.Directors = append(p.Directors, programme.Person{ID: c.PersonID, Name: c.Name})
			case catalog.RoleActor:
				p.Cast = append(p.Cast, programme.Person{ID: c.PersonID, Name: c.Name})
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// houseHistory is what the profiles watched, together: the titles finished
// or begun (those are on Continue watching), and how each was liked, by its
// ratings, or a little for having been finished.
func houseHistory(ctx context.Context, st state.Store, titles []catalog.Title) (seen map[string]bool, likes map[string]float64, err error) {
	titleOf := map[string]string{}
	for _, t := range titles {
		for _, v := range t.Videos {
			titleOf[v.ID] = t.ID
		}
		for _, ep := range t.Episodes {
			titleOf[ep.ID] = t.ID
		}
		titleOf[t.ID] = t.ID
	}
	profiles, err := st.Profiles(ctx)
	if err != nil {
		return nil, nil, err
	}
	seen, likes = map[string]bool{}, map[string]float64{}
	rated := map[string]bool{}
	for _, p := range profiles {
		ratings, err := st.Ratings(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		for id, r := range ratings {
			if t := titleOf[id]; t != "" {
				likes[t] = max(-1, min(1, float64(r.Rating-6)/3))
				rated[t] = true
			}
		}
		history, err := st.History(ctx, p.ID, math.MaxInt32)
		if err != nil {
			return nil, nil, err
		}
		for _, h := range history {
			t := titleOf[h.VideoID]
			if t == "" || !h.Started() {
				continue
			}
			seen[t] = true
			if h.Watched && !rated[t] {
				likes[t] = 0.5
			}
		}
	}
	return seen, likes, nil
}
