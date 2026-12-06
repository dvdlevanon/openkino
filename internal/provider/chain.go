package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// Failure is one provider's error in a chain.
type Failure struct {
	Provider string
	Err      error
}

// ChainError means every provider in a chain failed. errors.Is(err,
// ErrNotFound) holds only when every provider said not found (so there is
// truly nothing); for any other target it holds when any provider's error
// matches, e.g. ErrQuota or ErrUnavailable mean a later run may do better.
type ChainError struct {
	Capability string
	Op         string
	Failures   []Failure
}

func (e *ChainError) Error() string {
	parts := make([]string, len(e.Failures))
	for i, f := range e.Failures {
		parts[i] = f.Provider + ": " + f.Err.Error()
	}
	return fmt.Sprintf("%s %s: %s", e.Capability, e.Op, strings.Join(parts, "; "))
}

// Is reports whether the chain failed because of target; see ChainError.
func (e *ChainError) Is(target error) bool {
	if target == ErrNotFound {
		for _, f := range e.Failures {
			if !errors.Is(f.Err, ErrNotFound) {
				return false
			}
		}
		return len(e.Failures) > 0
	}
	for _, f := range e.Failures {
		if errors.Is(f.Err, target) {
			return true
		}
	}
	return false
}

type chain[P Provider] struct {
	list []P
	cap  string
	log  *slog.Logger
}

func (c *chain[P]) Name() string {
	names := make([]string, len(c.list))
	for i, p := range c.list {
		names[i] = p.Name()
	}
	return strings.Join(names, ",")
}

func (c *chain[P]) byName(name string) (P, error) {
	for _, p := range c.list {
		if p.Name() == name {
			return p, nil
		}
	}
	var zero P
	return zero, fmt.Errorf("no %s provider %q", c.cap, name)
}

// try calls fn on each provider in priority order and returns the first
// result that is not an error and not empty. It stops early only when ctx
// is done.
func try[P Provider, R any](ctx context.Context, c *chain[P], op string, empty func(R) bool, fn func(P) (R, error)) (R, error) {
	var zero R
	if len(c.list) == 0 {
		return zero, fmt.Errorf("%s %s: %w", c.cap, op, ErrNoProviders)
	}
	var failures []Failure
	for i, p := range c.list {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		r, err := fn(p)
		if err == nil && !empty(r) {
			return r, nil
		}
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if err == nil {
			err = ErrNotFound
		}
		failures = append(failures, Failure{Provider: p.Name(), Err: err})
		if i < len(c.list)-1 {
			level := slog.LevelWarn
			if errors.Is(err, ErrNotFound) {
				level = slog.LevelDebug
			}
			c.log.Log(ctx, level, "provider failed, trying the next", "capability", c.cap, "op", op,
				"provider", p.Name(), "next", c.list[i+1].Name(), "err", err)
		}
	}
	return zero, &ChainError{Capability: c.cap, Op: op, Failures: failures}
}

func never[R any](R) bool { return false }

func stamp(img *Image, provider string) {
	if img != nil {
		img.Provider = provider
	}
}

// MetadataChain is a MetadataProvider over several, in priority order.
type MetadataChain struct{ chain[MetadataProvider] }

// Lookup implements MetadataProvider.
func (c *MetadataChain) Lookup(ctx context.Context, ids meta.IDs, kind string) (Candidate, error) {
	return try(ctx, &c.chain, "lookup", never, func(p MetadataProvider) (Candidate, error) {
		r, err := p.Lookup(ctx, ids, kind)
		r.Provider = p.Name()
		return r, err
	})
}

// Search implements MetadataProvider.
func (c *MetadataChain) Search(ctx context.Context, q Query) ([]Candidate, error) {
	return try(ctx, &c.chain, "search", isEmpty[Candidate], func(p MetadataProvider) ([]Candidate, error) {
		r, err := p.Search(ctx, q)
		for i := range r {
			r[i].Provider = p.Name()
		}
		return r, err
	})
}

// Title implements MetadataProvider.
func (c *MetadataChain) Title(ctx context.Context, ids meta.IDs, kind string, langs []string) (Title, error) {
	return try(ctx, &c.chain, "title", never, func(p MetadataProvider) (Title, error) {
		return p.Title(ctx, ids, kind, langs)
	})
}

// Episode implements MetadataProvider.
func (c *MetadataChain) Episode(ctx context.Context, series meta.IDs, season, number int, langs []string) (Episode, error) {
	return try(ctx, &c.chain, "episode", never, func(p MetadataProvider) (Episode, error) {
		return p.Episode(ctx, series, season, number, langs)
	})
}

// ArtworkChain is an ArtworkProvider over several, in priority order.
type ArtworkChain struct{ chain[ArtworkProvider] }

// Artwork implements ArtworkProvider. A provider with no picture at all is
// treated as not found.
func (c *ArtworkChain) Artwork(ctx context.Context, ref ArtRef, langs []string) (Artwork, error) {
	empty := func(a Artwork) bool {
		return a.Poster == nil && a.Backdrop == nil && a.Still == nil && len(a.Posters) == 0
	}
	return try(ctx, &c.chain, "artwork", empty, func(p ArtworkProvider) (Artwork, error) {
		a, err := p.Artwork(ctx, ref, langs)
		stamp(a.Poster, p.Name())
		stamp(a.Backdrop, p.Name())
		stamp(a.Still, p.Name())
		for _, img := range a.Posters {
			stamp(img, p.Name())
		}
		return a, err
	})
}

// Fetch implements ImageFetcher, using the provider that returned img.
func (c *ArtworkChain) Fetch(ctx context.Context, img Image) (io.ReadCloser, error) {
	p, err := c.byName(img.Provider)
	if err != nil {
		return nil, err
	}
	return p.Fetch(ctx, img)
}

// PeopleChain is a PeopleProvider over several, in priority order.
type PeopleChain struct{ chain[PeopleProvider] }

// Person implements PeopleProvider.
func (c *PeopleChain) Person(ctx context.Context, ids meta.IDs, langs []string) (Person, error) {
	return try(ctx, &c.chain, "person", never, func(p PeopleProvider) (Person, error) {
		r, err := p.Person(ctx, ids, langs)
		stamp(r.Photo, p.Name())
		return r, err
	})
}

// Company implements PeopleProvider.
func (c *PeopleChain) Company(ctx context.Context, ids meta.IDs) (Company, error) {
	return try(ctx, &c.chain, "company", never, func(p PeopleProvider) (Company, error) {
		r, err := p.Company(ctx, ids)
		stamp(r.Logo, p.Name())
		return r, err
	})
}

// Fetch implements ImageFetcher, using the provider that returned img.
func (c *PeopleChain) Fetch(ctx context.Context, img Image) (io.ReadCloser, error) {
	p, err := c.byName(img.Provider)
	if err != nil {
		return nil, err
	}
	return p.Fetch(ctx, img)
}

// Filmography implements FilmographyProvider over the people providers
// that have it.
func (c *PeopleChain) Filmography(ctx context.Context, ids meta.IDs) ([]Film, error) {
	var with chain[FilmographyProvider]
	with.cap, with.log = c.cap, c.log
	for _, p := range c.list {
		if f, ok := p.(FilmographyProvider); ok {
			with.list = append(with.list, f)
		}
	}
	return try(ctx, &with, "filmography", never, func(p FilmographyProvider) ([]Film, error) {
		return p.Filmography(ctx, ids)
	})
}

// SubtitleChain is a SubtitleProvider over several, in priority order.
type SubtitleChain struct{ chain[SubtitleProvider] }

// SearchSubtitles implements SubtitleProvider.
func (c *SubtitleChain) SearchSubtitles(ctx context.Context, q SubtitleQuery) ([]SubtitleResult, error) {
	return try(ctx, &c.chain, "search", isEmpty[SubtitleResult], func(p SubtitleProvider) ([]SubtitleResult, error) {
		r, err := p.SearchSubtitles(ctx, q)
		for i := range r {
			r[i].Provider = p.Name()
		}
		return r, err
	})
}

// DownloadSubtitle implements SubtitleProvider, using the provider that found r.
func (c *SubtitleChain) DownloadSubtitle(ctx context.Context, r SubtitleResult) (io.ReadCloser, error) {
	p, err := c.byName(r.Provider)
	if err != nil {
		return nil, err
	}
	return p.DownloadSubtitle(ctx, r)
}

// CanDownload implements DownloadChecker: nil when any provider in the
// chain may download (one that cannot tell counts as may).
func (c *SubtitleChain) CanDownload(ctx context.Context) error {
	var last error
	for _, p := range c.list {
		d, ok := p.(DownloadChecker)
		if !ok {
			return nil
		}
		if last = d.CanDownload(ctx); last == nil {
			return nil
		}
	}
	return last
}

func isEmpty[T any](s []T) bool { return len(s) == 0 }

var (
	_ MetadataProvider = (*MetadataChain)(nil)
	_ ArtworkProvider  = (*ArtworkChain)(nil)
	_ PeopleProvider   = (*PeopleChain)(nil)
	_ SubtitleProvider = (*SubtitleChain)(nil)
	_ DownloadChecker  = (*SubtitleChain)(nil)
)

// ListChain is a ListProvider over several, in priority order.
type ListChain struct{ chain[ListProvider] }

// Rated implements ListProvider.
func (c *ListChain) Rated(ctx context.Context, minVotes int) ([]Rated, error) {
	return try(ctx, &c.chain, "rated", func(r []Rated) bool { return len(r) == 0 }, func(p ListProvider) ([]Rated, error) {
		return p.Rated(ctx, minVotes)
	})
}

// CuratedChain is a CuratedProvider over several, in priority order.
type CuratedChain struct{ chain[CuratedProvider] }

// Curated implements CuratedProvider.
func (c *CuratedChain) Curated(ctx context.Context) ([]Curated, error) {
	return try(ctx, &c.chain, "curated", func(r []Curated) bool { return len(r) == 0 }, func(p CuratedProvider) ([]Curated, error) {
		return p.Curated(ctx)
	})
}

// TriviaChain is a TriviaProvider over several, in priority order: each
// is asked about the titles the ones before knew nothing about.
type TriviaChain struct{ chain[TriviaProvider] }

// Trivia implements TriviaProvider. It fails only when every provider
// asked failed.
func (c *TriviaChain) Trivia(ctx context.Context, imdbIDs, languages []string) (map[string]map[string]Trivia, error) {
	if len(c.list) == 0 {
		return nil, fmt.Errorf("%s trivia: %w", c.cap, ErrNoProviders)
	}
	out := map[string]map[string]Trivia{}
	left := imdbIDs
	var failures []Failure
	for _, p := range c.list {
		if len(left) == 0 {
			break
		}
		got, err := p.Trivia(ctx, left, languages)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failures = append(failures, Failure{Provider: p.Name(), Err: err})
			continue
		}
		var rest []string
		for _, id := range left {
			if t, ok := got[id]; ok && len(t) > 0 {
				out[id] = t
			} else {
				rest = append(rest, id)
			}
		}
		left = rest
	}
	if len(failures) == len(c.list) {
		return nil, &ChainError{Capability: c.cap, Op: "trivia", Failures: failures}
	}
	return out, nil
}

// BioChain is a BioProvider over several, in priority order: each is
// asked for the people the ones before had no bio of.
type BioChain struct{ chain[BioProvider] }

// Bios implements BioProvider.
func (c *BioChain) Bios(ctx context.Context, imdbIDs []string, language string) (map[string]Bio, error) {
	if len(c.list) == 0 {
		return nil, fmt.Errorf("%s bios: %w", c.cap, ErrNoProviders)
	}
	out := map[string]Bio{}
	left := imdbIDs
	var failures []Failure
	for _, p := range c.list {
		if len(left) == 0 {
			break
		}
		got, err := p.Bios(ctx, left, language)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failures = append(failures, Failure{Provider: p.Name(), Err: err})
			continue
		}
		var rest []string
		for _, id := range left {
			if b, ok := got[id]; ok && b.Text != "" {
				out[id] = b
			} else {
				rest = append(rest, id)
			}
		}
		left = rest
	}
	if len(failures) == len(c.list) {
		return nil, &ChainError{Capability: c.cap, Op: "bios", Failures: failures}
	}
	return out, nil
}
