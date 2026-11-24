package tmdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/lang"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// Wire types: only the fields openkino uses.

type genreJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type companyJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logo_path"`
}

type castJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character"`
	Order     int    `json:"order"`
}

type crewJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Job  string `json:"job"`
}

type creditsJSON struct {
	Cast []castJSON `json:"cast"`
	Crew []crewJSON `json:"crew"`
}

type translationsJSON struct {
	Translations []struct {
		Language string `json:"iso_639_1"`
		Data     struct {
			Title     string `json:"title"` // movies
			Name      string `json:"name"`  // series and episodes
			Overview  string `json:"overview"`
			Tagline   string `json:"tagline"`
			Biography string `json:"biography"` // people
		} `json:"data"`
	} `json:"translations"`
}

type externalIDsJSON struct {
	IMDbID string `json:"imdb_id"`
}

type movieJSON struct {
	ID                  int64            `json:"id"`
	IMDbID              string           `json:"imdb_id"`
	Title               string           `json:"title"`
	OriginalTitle       string           `json:"original_title"`
	OriginalLanguage    string           `json:"original_language"`
	ReleaseDate         string           `json:"release_date"`
	Runtime             int              `json:"runtime"`
	Tagline             string           `json:"tagline"`
	Overview            string           `json:"overview"`
	Popularity          float64          `json:"popularity"`
	Genres              []genreJSON      `json:"genres"`
	ProductionCompanies []companyJSON    `json:"production_companies"`
	Credits             creditsJSON      `json:"credits"`
	ExternalIDs         externalIDsJSON  `json:"external_ids"`
	Translations        translationsJSON `json:"translations"`
}

type tvJSON struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	OriginalName     string `json:"original_name"`
	OriginalLanguage string `json:"original_language"`
	FirstAirDate     string `json:"first_air_date"`
	EpisodeRunTime   []int  `json:"episode_run_time"` // often empty now
	LastEpisode      *struct {
		Runtime int `json:"runtime"`
	} `json:"last_episode_to_air"`
	Tagline             string           `json:"tagline"`
	Overview            string           `json:"overview"`
	Popularity          float64          `json:"popularity"`
	Genres              []genreJSON      `json:"genres"`
	ProductionCompanies []companyJSON    `json:"production_companies"`
	CreatedBy           []crewJSON       `json:"created_by"`
	Credits             creditsJSON      `json:"credits"`
	ExternalIDs         externalIDsJSON  `json:"external_ids"`
	Translations        translationsJSON `json:"translations"`
	Seasons             []struct {
		SeasonNumber int `json:"season_number"`
		EpisodeCount int `json:"episode_count"`
	} `json:"seasons"`
}

type episodeJSON struct {
	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	Overview      string           `json:"overview"`
	SeasonNumber  int              `json:"season_number"`
	EpisodeNumber int              `json:"episode_number"`
	Runtime       int              `json:"runtime"`
	ExternalIDs   externalIDsJSON  `json:"external_ids"`
	Translations  translationsJSON `json:"translations"`
}

// resultJSON is a search or find result, a movie or a series.
type resultJSON struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Name          string  `json:"name"`
	OriginalTitle string  `json:"original_title"`
	OriginalName  string  `json:"original_name"`
	ReleaseDate   string  `json:"release_date"`
	FirstAirDate  string  `json:"first_air_date"`
	Overview      string  `json:"overview"`
	Popularity    float64 `json:"popularity"`
}

const appendDetails = "credits,external_ids,translations"

func (r resultJSON) candidate(kind string) provider.Candidate {
	c := provider.Candidate{
		Provider:   Name,
		IDs:        meta.IDs{TMDB: r.ID},
		Kind:       kind,
		Overview:   r.Overview,
		Popularity: r.Popularity,
	}
	if kind == meta.KindMovie {
		c.Title, c.OriginalTitle, c.Year = r.Title, r.OriginalTitle, year(r.ReleaseDate)
	} else {
		c.Title, c.OriginalTitle, c.Year = r.Name, r.OriginalName, year(r.FirstAirDate)
	}
	return c
}

// Lookup implements provider.MetadataProvider. An IMDb id is looked up
// through /find; a TMDB id needs the kind, since movie and series ids
// overlap. With both ids and no kind, the IMDb id says the kind.
func (c *Client) Lookup(ctx context.Context, x meta.IDs, kind string) (provider.Candidate, error) {
	if x.TMDB != 0 && (kind != "" || x.IMDb == "") {
		t, err := c.Title(ctx, x, kind, []string{"en"})
		if err != nil {
			return provider.Candidate{}, err
		}
		return provider.Candidate{
			Provider: Name, IDs: t.IDs, Kind: t.Kind, Title: t.Text["en"].Title,
			OriginalTitle: t.OriginalTitle, Year: t.Year, Overview: t.Text["en"].Overview,
		}, nil
	}
	if x.IMDb == "" {
		return provider.Candidate{}, errors.New("tmdb: lookup needs an IMDb or TMDB id")
	}
	var found struct {
		Movies []resultJSON `json:"movie_results"`
		TV     []resultJSON `json:"tv_results"`
	}
	if err := c.get(ctx, "/3/find/"+url.PathEscape(x.IMDb), url.Values{"external_source": {"imdb_id"}}, &found); err != nil {
		return provider.Candidate{}, err
	}
	var cand provider.Candidate
	switch {
	case len(found.Movies) > 0 && kind != meta.KindSeries:
		cand = found.Movies[0].candidate(meta.KindMovie)
	case len(found.TV) > 0 && kind != meta.KindMovie:
		cand = found.TV[0].candidate(meta.KindSeries)
	default:
		return provider.Candidate{}, fmt.Errorf("tmdb: no %s with IMDb id %s: %w", kindName(kind), x.IMDb, provider.ErrNotFound)
	}
	cand.IDs.IMDb = x.IMDb
	return cand, nil
}

// Search implements provider.MetadataProvider. With no kind it searches
// movies and series and returns both, most popular first.
func (c *Client) Search(ctx context.Context, q provider.Query) ([]provider.Candidate, error) {
	if strings.TrimSpace(q.Title) == "" {
		return nil, errors.New("tmdb: search needs a title")
	}
	var out []provider.Candidate
	for _, kind := range []string{meta.KindMovie, meta.KindSeries} {
		if q.Kind != "" && q.Kind != kind {
			continue
		}
		path, yearKey := "/3/search/movie", "year"
		if kind == meta.KindSeries {
			path, yearKey = "/3/search/tv", "first_air_date_year"
		}
		v := url.Values{"query": {q.Title}, "include_adult": {"false"}}
		if q.Year != 0 {
			v.Set(yearKey, strconv.Itoa(q.Year))
		}
		var page struct {
			Results []resultJSON `json:"results"`
		}
		if err := c.get(ctx, path, v, &page); err != nil {
			return nil, err
		}
		for _, r := range page.Results {
			out = append(out, r.candidate(kind))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tmdb: no %s matches %q: %w", kindName(q.Kind), q.Title, provider.ErrNotFound)
	}
	if q.Kind == "" {
		slices.SortStableFunc(out, func(a, b provider.Candidate) int {
			switch {
			case a.Popularity > b.Popularity:
				return -1
			case a.Popularity < b.Popularity:
				return 1
			}
			return 0
		})
	}
	return out, nil
}

// resolve finds the TMDB id and kind for ids.
func (c *Client) resolve(ctx context.Context, x meta.IDs, kind string) (int64, string, error) {
	if x.TMDB != 0 {
		if kind != meta.KindMovie && kind != meta.KindSeries {
			return 0, "", fmt.Errorf("tmdb: TMDB id %d needs a kind (movie or series)", x.TMDB)
		}
		return x.TMDB, kind, nil
	}
	cand, err := c.Lookup(ctx, x, kind)
	if err != nil {
		return 0, "", err
	}
	return cand.IDs.TMDB, cand.Kind, nil
}

// Title implements provider.MetadataProvider: one request per title, with
// credits, external ids and every translation appended.
func (c *Client) Title(ctx context.Context, x meta.IDs, kind string, langs []string) (provider.Title, error) {
	id, kind, err := c.resolve(ctx, x, kind)
	if err != nil {
		return provider.Title{}, err
	}
	v := url.Values{"append_to_response": {appendDetails}}
	if kind == meta.KindMovie {
		var m movieJSON
		if err := c.get(ctx, "/3/movie/"+strconv.FormatInt(id, 10), v, &m); err != nil {
			return provider.Title{}, err
		}
		return provider.Title{
			IDs:              meta.IDs{IMDb: imdbOrEmpty(first(m.IMDbID, m.ExternalIDs.IMDbID), ids.IsIMDbTitle), TMDB: m.ID},
			Kind:             meta.KindMovie,
			OriginalTitle:    m.OriginalTitle,
			OriginalLanguage: language(m.OriginalLanguage),
			Year:             year(m.ReleaseDate),
			RuntimeMin:       m.Runtime,
			Text:             texts(m.Translations, langs, meta.Text{Title: m.Title, Overview: m.Overview, Tagline: m.Tagline}),
			Genres:           genres(m.Genres),
			Credits:          credits(nil, m.Credits),
			Companies:        companies(m.ProductionCompanies),
		}, nil
	}
	var t tvJSON
	if err := c.get(ctx, "/3/tv/"+strconv.FormatInt(id, 10), v, &t); err != nil {
		return provider.Title{}, err
	}
	out := provider.Title{
		IDs:              meta.IDs{IMDb: imdbOrEmpty(t.ExternalIDs.IMDbID, ids.IsIMDbTitle), TMDB: t.ID},
		Kind:             meta.KindSeries,
		OriginalTitle:    t.OriginalName,
		OriginalLanguage: language(t.OriginalLanguage),
		Year:             year(t.FirstAirDate),
		Text:             texts(t.Translations, langs, meta.Text{Title: t.Name, Overview: t.Overview, Tagline: t.Tagline}),
		Genres:           genres(t.Genres),
		Credits:          credits(t.CreatedBy, t.Credits),
		Companies:        companies(t.ProductionCompanies),
	}
	switch {
	case len(t.EpisodeRunTime) > 0:
		out.RuntimeMin = t.EpisodeRunTime[0]
	case t.LastEpisode != nil:
		// TMDB leaves episode_run_time empty for many series: the latest
		// episode's runtime stands for a typical one.
		out.RuntimeMin = t.LastEpisode.Runtime
	}
	for _, s := range t.Seasons {
		out.Seasons = append(out.Seasons, provider.Season{Number: s.SeasonNumber, Episodes: s.EpisodeCount})
	}
	return out, nil
}

// Episode implements provider.MetadataProvider.
func (c *Client) Episode(ctx context.Context, series meta.IDs, season, number int, langs []string) (provider.Episode, error) {
	id, _, err := c.resolve(ctx, series, meta.KindSeries)
	if err != nil {
		return provider.Episode{}, err
	}
	var e episodeJSON
	path := fmt.Sprintf("/3/tv/%d/season/%d/episode/%d", id, season, number)
	if err := c.get(ctx, path, url.Values{"append_to_response": {"external_ids,translations"}}, &e); err != nil {
		return provider.Episode{}, err
	}
	return provider.Episode{
		IDs:        meta.IDs{IMDb: imdbOrEmpty(e.ExternalIDs.IMDbID, ids.IsIMDbTitle), TMDB: e.ID},
		Season:     e.SeasonNumber,
		Number:     e.EpisodeNumber,
		Text:       texts(e.Translations, langs, meta.Text{Title: e.Name, Overview: e.Overview}),
		RuntimeMin: e.Runtime,
	}, nil
}

// texts picks the translation for each of langs. The untranslated fields
// (TMDB's default, en-US) stand for English when there is no en translation.
func texts(tr translationsJSON, langs []string, english meta.Text) map[string]meta.Text {
	out := map[string]meta.Text{}
	for _, l := range langs {
		var t meta.Text
		for _, x := range tr.Translations {
			if x.Language != l {
				continue
			}
			// A language can have several regional translations; take the first that has each field.
			t.Title = first(t.Title, x.Data.Title, x.Data.Name)
			t.Overview = first(t.Overview, x.Data.Overview)
			t.Tagline = first(t.Tagline, x.Data.Tagline)
		}
		if l == "en" {
			t.Title = first(t.Title, english.Title)
			t.Overview = first(t.Overview, english.Overview)
			t.Tagline = first(t.Tagline, english.Tagline)
		}
		if t != (meta.Text{}) {
			out[l] = t
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func genres(gs []genreJSON) []meta.Genre {
	var out []meta.Genre
	for _, g := range gs {
		if id := meta.Slug(g.Name); id != "" {
			out = append(out, meta.Genre{ID: id, Name: g.Name})
		}
	}
	return out
}

func companies(cs []companyJSON) []provider.Company {
	var out []provider.Company
	for _, c := range cs {
		out = append(out, provider.Company{IDs: meta.IDs{TMDB: c.ID}, Name: c.Name})
	}
	return out
}

// crewRoles maps TMDB crew jobs to openkino's roles.
var crewRoles = map[string]string{
	"Director":   meta.RoleDirector,
	"Producer":   meta.RoleProducer,
	"Writer":     meta.RoleWriter,
	"Screenplay": meta.RoleWriter,
}

// credits turns cast and crew into openkino credits: cast as actors in
// billing order, then directors, writers (series creators first) and
// producers, each person once per role.
func credits(createdBy []crewJSON, cr creditsJSON) []provider.Credit {
	var out []provider.Credit
	for _, a := range cr.Cast {
		out = append(out, provider.Credit{Person: meta.IDs{TMDB: a.ID}, Name: a.Name, Role: meta.RoleActor, Character: a.Character, Order: a.Order})
	}
	crew := map[string][]crewJSON{meta.RoleWriter: createdBy}
	for _, p := range cr.Crew {
		if role, ok := crewRoles[p.Job]; ok {
			crew[role] = append(crew[role], p)
		}
	}
	for _, role := range []string{meta.RoleDirector, meta.RoleWriter, meta.RoleProducer} {
		seen := map[int64]bool{}
		for _, p := range crew[role] {
			if seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			out = append(out, provider.Credit{Person: meta.IDs{TMDB: p.ID}, Name: p.Name, Role: role, Order: len(seen) - 1})
		}
	}
	return out
}

func year(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0
	}
	return y
}

// language keeps a valid ISO 639-1 code; TMDB uses "xx" for "no language".
func language(code string) string {
	if !lang.Valid(code) {
		return ""
	}
	return code
}

func first(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func kindName(kind string) string {
	switch kind {
	case meta.KindMovie:
		return "movie"
	case meta.KindSeries:
		return "series"
	}
	return "title"
}

// imdbOrEmpty keeps only well-formed IMDb ids; TMDB often has "" or null.
func imdbOrEmpty(id string, valid func(string) bool) string {
	if valid(id) {
		return id
	}
	return ""
}
