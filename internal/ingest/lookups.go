package ingest

import (
	"context"
	"errors"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// LookupWait is how long refresh waits before searching again for
// something a search did not find (a title with no Hebrew subtitles is not
// searched every run).
const LookupWait = 30 * 24 * time.Hour

// recordLookup records in state.db that a search ran now.
func (e *Env) recordLookup(ctx context.Context, item, kind, language string, found bool) error {
	st, err := e.State(ctx)
	if err != nil {
		return err
	}
	return st.RecordLookup(ctx, state.Lookup{ItemID: item, Kind: kind, Language: language, Found: found, At: e.Now()})
}

// recordTexts records a text search of a title or an episode in langs.
func (e *Env) recordTexts(ctx context.Context, item string, langs []string, got map[string]meta.Text) error {
	for _, l := range langs {
		if err := e.recordLookup(ctx, item, state.LookupText, l, got[l] != (meta.Text{})); err != nil {
			return err
		}
	}
	return nil
}

// recordBios records a bio search of a person in langs.
func (e *Env) recordBios(ctx context.Context, person string, langs []string, got map[string]string) error {
	for _, l := range langs {
		if err := e.recordLookup(ctx, person, state.LookupBio, l, got[l] != ""); err != nil {
			return err
		}
	}
	return nil
}

// waiting returns when a search may run again, or the zero time if it may
// run now: one ran within LookupWait.
func (e *Env) waiting(ctx context.Context, item, kind, language string) (time.Time, error) {
	st, err := e.State(ctx)
	if err != nil {
		return time.Time{}, err
	}
	l, err := st.LastLookup(ctx, item, kind, language)
	if errors.Is(err, state.ErrNotFound) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	if next := l.At.Add(LookupWait); next.After(e.Now()) {
		return next, nil
	}
	return time.Time{}, nil
}
