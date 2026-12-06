package ingest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// biosChunk is how many people Bios asks about at a time: their bios are
// saved and their searches recorded before the next ones, so a stop keeps
// what was found.
const biosChunk = 500

// Bios fills the bios the library's people lack in a metadata language
// from encyclopedia articles (Wikipedia, through the bios providers), by
// their IMDb ids, many at a time. A bio the people provider gave is never
// replaced. A search that found nothing waits LookupWait, apart from the
// people provider's own searches. say reports progress, a line at most
// every 10 seconds. ingest.sh and refresh.sh run it, so a library gets
// them with no command.
func (e *Env) Bios(ctx context.Context, dryRun bool, say func(string)) Results {
	r := &refresher{e: e, ctx: ctx, dry: dryRun, stopped: map[string]string{}, left: map[string]int{}}
	people := map[string]bool{}
	for _, t := range r.titles(nil) {
		for _, c := range t.info.Credits {
			if ids.IsIMDbPerson(c.Person) {
				people[c.Person] = true
			}
		}
	}
	var set *provider.Set
	for _, lang := range e.Cfg.MetadataLangs {
		var want []string
		for _, id := range slices.Sorted(maps.Keys(people)) {
			p, err := meta.LoadAs[*meta.Person](e.personPath(id))
			if err != nil || p.Bio[lang] != "" {
				continue // never fetched (check reports it), or has one
			}
			next, err := e.waiting(ctx, id, state.LookupArticleBio, lang)
			if err != nil {
				r.add("bios "+lang, "", StatusFailed, err.Error())
				return r.finish()
			}
			if !next.IsZero() {
				r.waits++
				if r.next.IsZero() || next.Before(r.next) {
					r.next = next
				}
				continue
			}
			want = append(want, id)
		}
		if len(want) == 0 {
			continue
		}
		if dryRun {
			r.add("bios "+lang, "", StatusSkipped, fmt.Sprintf("would look for %d people's bios in %s", len(want), lang))
			continue
		}
		if set == nil {
			var err error
			if set, err = e.Providers(ctx, provider.CapBios); err != nil {
				r.add("bios", "", StatusSkipped, "stopped: "+err.Error())
				return r.finish()
			}
		}
		found, asked := 0, 0
		last := e.Now()
		for chunk := range slices.Chunk(want, biosChunk) {
			if ctx.Err() != nil {
				break
			}
			got, err := set.Bios.Bios(ctx, chunk, lang)
			if err != nil {
				status := StatusFailed
				if errors.Is(err, provider.ErrUnavailable) || errors.Is(err, provider.ErrNoProviders) || errors.Is(err, provider.ErrQuota) {
					status = StatusSkipped // no internet: the next run asks again
				}
				r.add("bios "+lang, "", status, fmt.Sprintf("stopped: %s; %d left for the next run", err, len(want)-asked))
				break
			}
			for _, id := range chunk {
				b, ok := got[id]
				if ok {
					if err := e.saveBio(id, lang, b); err != nil {
						r.add(id, "bios", StatusFailed, err.Error())
						continue
					}
					found++
				}
				if err := e.recordLookup(ctx, id, state.LookupArticleBio, lang, ok); err != nil {
					r.add(id, "bios", StatusFailed, err.Error())
				}
			}
			asked += len(chunk)
			if say != nil && (e.Now().Sub(last) >= 10*time.Second || asked == len(want)) {
				last = e.Now()
				say(fmt.Sprintf("%s: %d of %d people asked, %d bios found", lang, asked, len(want), found))
			}
		}
		if asked > 0 {
			status := StatusDone
			if found == 0 {
				status = StatusSkipped // nothing changed
			}
			r.add("bios "+lang, "", status, fmt.Sprintf("%d of %d people got a bio in %s; the rest are asked again in %d days",
				found, asked, lang, int(LookupWait.Hours()/24)))
		}
	}
	return r.finish()
}

func (e *Env) personPath(id string) string {
	return filepath.Join(e.L.People(), id, meta.FileName)
}

// saveBio writes a person's bio in lang, and where it is from.
func (e *Env) saveBio(id, lang string, b provider.Bio) error {
	path := e.personPath(id)
	p, err := meta.LoadAs[*meta.Person](path)
	if err != nil {
		return err
	}
	if p.Bio == nil {
		p.Bio = map[string]string{}
	}
	if p.BioSource == nil {
		p.BioSource = map[string]string{}
	}
	p.Bio[lang], p.BioSource[lang] = b.Text, b.Source
	_, err = meta.Save(path, p)
	return err
}
