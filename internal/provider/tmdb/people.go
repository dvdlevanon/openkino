package tmdb

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

type imageJSON struct {
	FilePath    string  `json:"file_path"`
	Language    string  `json:"iso_639_1"` // "" (null) for images without text
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	VoteAverage float64 `json:"vote_average"`
}

type imagesJSON struct {
	Posters   []imageJSON `json:"posters"`
	Backdrops []imageJSON `json:"backdrops"`
	Stills    []imageJSON `json:"stills"`
}

// Artwork implements provider.ArtworkProvider. Posters prefer the first of
// langs that has one, then a poster without text; backdrops prefer no text,
// then langs. Ties go to the best voted, then the largest.
func (c *Client) Artwork(ctx context.Context, ref provider.ArtRef, langs []string) (provider.Artwork, error) {
	kind := ref.Kind
	if ref.Number > 0 {
		kind = meta.KindSeries
	}
	id, kind, err := c.resolve(ctx, ref.IDs, kind)
	if err != nil {
		return provider.Artwork{}, err
	}
	path := "/3/movie/" + strconv.FormatInt(id, 10) + "/images"
	switch {
	case ref.Number > 0:
		path = fmt.Sprintf("/3/tv/%d/season/%d/episode/%d/images", id, ref.Season, ref.Number)
	case kind == meta.KindSeries:
		path = "/3/tv/" + strconv.FormatInt(id, 10) + "/images"
	}
	var imgs imagesJSON
	v := url.Values{"include_image_language": {strings.Join(append(slices.Clone(langs), "null"), ",")}}
	if err := c.get(ctx, path, v, &imgs); err != nil {
		return provider.Artwork{}, err
	}

	var art provider.Artwork
	textFirst := append(slices.Clone(langs), "")
	textless := append([]string{""}, langs...)
	for _, pick := range []struct {
		dst   **provider.Image
		from  []imageJSON
		order []string
	}{
		{&art.Poster, imgs.Posters, textFirst},
		{&art.Backdrop, imgs.Backdrops, textless},
		{&art.Still, imgs.Stills, textless},
	} {
		best := bestImage(pick.from, pick.order)
		if best == nil {
			continue
		}
		if *pick.dst, err = c.image(ctx, best.FilePath, best.Width, best.Height); err != nil {
			return provider.Artwork{}, err
		}
		(*pick.dst).Language = cmp.Or(best.Language, provider.NoText)
	}
	for _, l := range append(slices.Clone(langs), "") {
		best := bestImage(slices.DeleteFunc(slices.Clone(imgs.Posters), func(im imageJSON) bool { return im.Language != l }), nil)
		if best == nil {
			continue
		}
		img, err := c.image(ctx, best.FilePath, best.Width, best.Height)
		if err != nil {
			return provider.Artwork{}, err
		}
		key := cmp.Or(l, provider.NoText)
		img.Language = key
		if art.Posters == nil {
			art.Posters = map[string]*provider.Image{}
		}
		art.Posters[key] = img
	}
	if art.Poster == nil && art.Backdrop == nil && art.Still == nil {
		return art, fmt.Errorf("tmdb: no artwork for %s: %w", path, provider.ErrNotFound)
	}
	return art, nil
}

// bestImage returns the image whose language comes first in order (others
// last), then the best voted, then the widest.
func bestImage(imgs []imageJSON, order []string) *imageJSON {
	rank := func(l string) int {
		if i := slices.Index(order, l); i >= 0 {
			return i
		}
		return len(order)
	}
	var best *imageJSON
	for i := range imgs {
		im := &imgs[i]
		if im.FilePath == "" {
			continue
		}
		if best == nil || cmp.Or(
			cmp.Compare(rank(im.Language), rank(best.Language)),
			cmp.Compare(best.VoteAverage, im.VoteAverage),
			cmp.Compare(best.Width, im.Width),
		) < 0 {
			best = im
		}
	}
	return best
}

type personJSON struct {
	ID           int64            `json:"id"`
	IMDbID       string           `json:"imdb_id"`
	Name         string           `json:"name"`
	AlsoKnownAs  []string         `json:"also_known_as"`
	Biography    string           `json:"biography"`
	ProfilePath  string           `json:"profile_path"`
	Translations translationsJSON `json:"translations"`
}

// Person implements provider.PeopleProvider.
func (c *Client) Person(ctx context.Context, x meta.IDs, langs []string) (provider.Person, error) {
	id := x.TMDB
	if id == 0 {
		if x.IMDb == "" {
			return provider.Person{}, fmt.Errorf("tmdb: person lookup needs an IMDb or TMDB id")
		}
		var found struct {
			People []struct {
				ID int64 `json:"id"`
			} `json:"person_results"`
		}
		if err := c.get(ctx, "/3/find/"+url.PathEscape(x.IMDb), url.Values{"external_source": {"imdb_id"}}, &found); err != nil {
			return provider.Person{}, err
		}
		if len(found.People) == 0 {
			return provider.Person{}, fmt.Errorf("tmdb: no person with IMDb id %s: %w", x.IMDb, provider.ErrNotFound)
		}
		id = found.People[0].ID
	}
	var p personJSON
	if err := c.get(ctx, "/3/person/"+strconv.FormatInt(id, 10), url.Values{"append_to_response": {"translations"}}, &p); err != nil {
		return provider.Person{}, err
	}
	out := provider.Person{
		IDs:         meta.IDs{IMDb: imdbOrEmpty(p.IMDbID, ids.IsIMDbPerson), TMDB: p.ID},
		Name:        p.Name,
		AlsoKnownAs: otherNames(p.AlsoKnownAs, p.Name),
	}
	for _, l := range langs {
		bio := ""
		for _, t := range p.Translations.Translations {
			if t.Language == l {
				bio = first(bio, strings.TrimSpace(t.Data.Biography))
			}
		}
		if l == "en" {
			bio = first(bio, strings.TrimSpace(p.Biography))
		}
		if bio != "" {
			if out.Bio == nil {
				out.Bio = map[string]string{}
			}
			out.Bio[l] = bio
		}
	}
	var err error
	if out.Photo, err = c.image(ctx, p.ProfilePath, 0, 0); err != nil {
		return provider.Person{}, err
	}
	return out, nil
}

// otherNames drops blanks, duplicates and the person's own name.
func otherNames(names []string, own string) []string {
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n != "" && n != own && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// Company implements provider.PeopleProvider.
func (c *Client) Company(ctx context.Context, x meta.IDs) (provider.Company, error) {
	if x.TMDB == 0 {
		return provider.Company{}, fmt.Errorf("tmdb: company lookup needs a TMDB id")
	}
	var co companyJSON
	if err := c.get(ctx, "/3/company/"+strconv.FormatInt(x.TMDB, 10), nil, &co); err != nil {
		return provider.Company{}, err
	}
	out := provider.Company{IDs: meta.IDs{TMDB: co.ID}, Name: co.Name}
	var err error
	if out.Logo, err = c.image(ctx, co.LogoPath, 0, 0); err != nil {
		return provider.Company{}, err
	}
	return out, nil
}
