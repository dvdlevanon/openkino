package tmdb

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// genreDocumentary is TMDB's genre id for documentaries.
const genreDocumentary = 99

type creditFilmJSON struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	ReleaseDate   string  `json:"release_date"`
	VoteCount     int     `json:"vote_count"`
	VoteAverage   float64 `json:"vote_average"`
	GenreIDs      []int   `json:"genre_ids"`
	Order         *int    `json:"order"` // cast only
	Job           string  `json:"job"`   // crew only
}

// Filmography implements provider.FilmographyProvider: the person's movie
// credits, one entry per film with every job they had in it.
func (c *Client) Filmography(ctx context.Context, x meta.IDs) ([]provider.Film, error) {
	id := x.TMDB
	if id == 0 {
		p, err := c.Person(ctx, x, nil)
		if err != nil {
			return nil, err
		}
		id = p.IDs.TMDB
	}
	var credits struct {
		Cast []creditFilmJSON `json:"cast"`
		Crew []creditFilmJSON `json:"crew"`
	}
	if err := c.get(ctx, "/3/person/"+strconv.FormatInt(id, 10)+"/movie_credits", nil, &credits); err != nil {
		return nil, err
	}
	var out []provider.Film
	at := map[int64]int{}
	add := func(f creditFilmJSON, job string, billing int) {
		i, ok := at[f.ID]
		if !ok {
			i = len(out)
			at[f.ID] = i
			out = append(out, provider.Film{
				IDs: meta.IDs{TMDB: f.ID}, Title: f.Title, OriginalTitle: f.OriginalTitle, Released: released(f.ReleaseDate),
				Votes: f.VoteCount, Rating: f.VoteAverage, Documentary: slices.Contains(f.GenreIDs, genreDocumentary),
			})
		}
		fl := &out[i]
		if !slices.Contains(fl.Jobs, job) {
			fl.Jobs = append(fl.Jobs, job)
		}
		if billing > 0 && (fl.Billing == 0 || billing < fl.Billing) {
			fl.Billing = billing
		}
	}
	for _, f := range credits.Cast {
		billing := 1000
		if f.Order != nil {
			billing = *f.Order + 1
		}
		add(f, meta.RoleActor, billing)
	}
	for _, f := range credits.Crew {
		switch f.Job {
		case "Director":
			add(f, meta.RoleDirector, 0)
		case "Producer":
			add(f, meta.RoleProducer, 0)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tmdb: no films for person %d: %w", id, provider.ErrNotFound)
	}
	return out, nil
}

// released keeps a full YYYY-MM-DD date.
func released(d string) string {
	if len(d) == len("2006-01-02") {
		return d
	}
	return ""
}
