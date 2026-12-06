package ingest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// Refresh steps, as outcomes name them.
const (
	refreshText   = "text"
	refreshBio    = "bio"
	refreshPoster = "posters"
	refreshSubs   = "subtitles"
	refreshProbe  = "probe"
	refreshTrivia = "trivia"
)

// Refresh brings library titles (all, or those targets name by id or
// slug) up to date with the config: title and episode texts and people's
// bios in each metadata language, and subtitle candidates in each subtitle
// language that has none. Only what is missing is looked up, and a search
// that found nothing waits LookupWait before it runs again, so a second
// run does nothing. It never encodes, identifies or changes ids, and keeps
// people's subtitle choices. dryRun only says what it would look up.
func (e *Env) Refresh(ctx context.Context, targets []string, dryRun bool) Results {
	r := &refresher{e: e, ctx: ctx, dry: dryRun, stopped: map[string]string{}, left: map[string]int{}}
	titles := r.titles(targets)
	for _, t := range titles {
		r.text(t.dir, t.id, t.kind, t.doc, t.info, meta.IDs{})
		r.posters(t.dir, t.id, t.kind, t.doc, t.info)
		for _, ep := range t.episodes {
			r.text(ep.dir, ep.doc.ID, meta.KindEpisode, ep.doc, nil, titleRef(t.info))
		}
	}
	r.triviaAll(titles, nil)
	people := map[string]bool{}
	for _, t := range titles {
		for _, c := range t.info.Credits {
			people[c.Person] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(people)) {
		r.bio(id)
	}
	for _, t := range titles {
		if mv, ok := t.doc.(*meta.Movie); ok {
			r.probe(t.dir, mv.ID, mv, mv.Video)
		}
		for _, ep := range t.episodes {
			r.probe(ep.dir, ep.doc.ID, ep.doc, ep.doc.Video)
		}
	}
	for _, t := range titles {
		if mv, ok := t.doc.(*meta.Movie); ok {
			r.subs(mv.ID, mv.Video)
		}
		for _, ep := range t.episodes {
			r.subs(ep.doc.ID, ep.doc.Video)
		}
	}
	return r.finish()
}

type refresher struct {
	e       *Env
	ctx     context.Context
	dry     bool
	out     Results
	stopped map[string]string // capability → why it stopped for this run
	left    map[string]int    // items not looked up because their capability stopped
	waits   int               // searches waiting for LookupWait
	next    time.Time         // the first of them to be due
}

type refreshTitle struct {
	dir, id, kind string
	doc           meta.Doc // *meta.Movie or *meta.Series
	info          *meta.TitleInfo
	episodes      []refreshEpisode
}

type refreshEpisode struct {
	dir string
	doc *meta.Episode
}

// probe probes a video again when meta.json was written before it kept
// the details the title page shows (colour, profile, audio layout): local
// and quick, once per video.
func (r *refresher) probe(dir, item string, doc meta.Doc, v *meta.Video) {
	if v == nil || v.Probe == nil || v.Probe.Video.PixFmt != "" {
		return
	}
	if r.dry {
		r.add(item, refreshProbe, StatusSkipped, "would probe "+v.File+" again for its colour and audio details")
		return
	}
	res, err := r.e.Prober.Probe(r.ctx, filepath.Join(dir, v.File))
	if err != nil {
		r.add(item, refreshProbe, StatusFailed, err.Error())
		return
	}
	p := res.Meta()
	v.Probe = &p
	if _, err := meta.Save(filepath.Join(dir, meta.FileName), doc); err != nil {
		r.add(item, refreshProbe, StatusFailed, err.Error())
		return
	}
	r.add(item, refreshProbe, StatusDone, "colour and audio details recorded")
}

func (r *refresher) add(item, step, status, msg string) {
	full := "refresh"
	if step != "" {
		full += " " + step
		msg = step + ": " + msg // the text output shows the message, not the step
	}
	r.out = append(r.out, Outcome{Item: item, Step: full, Status: status, Message: msg})
}

// titles loads the library's movies and series (with their episodes),
// keeping those targets name.
func (r *refresher) titles(targets []string) []refreshTitle {
	e := r.e
	matched := map[string]bool{}
	named := func(id, dir string) bool {
		if len(targets) == 0 {
			return true
		}
		for _, t := range targets {
			if t == id || t == filepath.Base(dir) {
				matched[t] = true
				return true
			}
		}
		return false
	}
	var out []refreshTitle
	movies, err := subdirs(e.L.Movies())
	if err != nil {
		r.add(e.rel(e.L.Movies()), "", StatusFailed, err.Error())
	}
	for _, d := range movies {
		mv, err := meta.LoadAs[*meta.Movie](filepath.Join(d, meta.FileName))
		if err != nil {
			r.add(e.rel(d), "", StatusFailed, err.Error())
			continue
		}
		if named(mv.ID, d) {
			out = append(out, refreshTitle{dir: d, id: mv.ID, kind: meta.KindMovie, doc: mv, info: &mv.TitleInfo})
		}
	}
	series, err := subdirs(e.L.Series())
	if err != nil {
		r.add(e.rel(e.L.Series()), "", StatusFailed, err.Error())
	}
	for _, d := range series {
		s, err := meta.LoadAs[*meta.Series](filepath.Join(d, meta.FileName))
		if err != nil {
			r.add(e.rel(d), "", StatusFailed, err.Error())
			continue
		}
		all := named(s.ID, d)
		t := refreshTitle{dir: d, id: s.ID, kind: meta.KindSeries, doc: s, info: &s.TitleInfo}
		seasons, _ := subdirs(d)
		for _, sd := range seasons {
			eps, _ := subdirs(sd)
			for _, ed := range eps {
				ep, err := meta.LoadAs[*meta.Episode](filepath.Join(ed, meta.FileName))
				if err != nil {
					continue // not an episode folder (img/, subs/), or check reports it
				}
				if all || named(ep.ID, ed) {
					t.episodes = append(t.episodes, refreshEpisode{dir: ed, doc: ep})
				}
			}
		}
		if all || len(t.episodes) > 0 {
			out = append(out, t)
		}
	}
	for _, t := range targets {
		if !matched[t] {
			r.add(t, "", StatusFailed, "no title or episode with this id or folder name in the library")
		}
	}
	return out
}

// titleRef is the ids a provider knows a title by.
func titleRef(t *meta.TitleInfo) meta.IDs {
	x := t.IDs
	if x.IMDb == "" && ids.IsIMDbTitle(t.ID) {
		x.IMDb = t.ID
	}
	return x
}

// missing returns the languages of langs that has lacks and whose last
// search is not waiting.
func (r *refresher) missing(item, kind string, langs []string, has func(string) bool) ([]string, error) {
	var out []string
	for _, l := range langs {
		if has(l) {
			continue
		}
		next, err := r.e.waiting(r.ctx, item, kind, l)
		if err != nil {
			return nil, err
		}
		if !next.IsZero() {
			r.waits++
			if r.next.IsZero() || next.Before(r.next) {
				r.next = next
			}
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

// due works out what an item lacks and reports whether to look it up now:
// not in a dry run (which only says), and not once its capability stopped.
func (r *refresher) due(item, step, capability, kind string, langs []string, has func(string) bool) ([]string, bool) {
	if r.ctx.Err() != nil {
		return nil, false
	}
	want, err := r.missing(item, kind, langs, has)
	if err != nil {
		r.add(item, step, StatusFailed, err.Error())
		return nil, false
	}
	if len(want) == 0 {
		return nil, false
	}
	if r.dry {
		r.add(item, step, StatusSkipped, "would look up "+strings.Join(want, ", "))
		return nil, false
	}
	if _, ok := r.stopped[capability]; ok {
		r.left[capability]++
		return nil, false
	}
	return want, true
}

// failed records a lookup that went wrong. Quota used up, the provider
// unreachable or not set up stop that capability for this run.
func (r *refresher) failed(item, step, capability string, err error) {
	if errors.Is(err, provider.ErrQuota) || errors.Is(err, provider.ErrUnavailable) || errors.Is(err, provider.ErrNoProviders) {
		r.stopped[capability] = err.Error()
		r.left[capability]++
		return
	}
	r.add(item, step, StatusFailed, err.Error())
}

// text fills a title's (info set) or an episode's (series set) missing
// texts.
func (r *refresher) text(dir, item, kind string, doc meta.Doc, info *meta.TitleInfo, series meta.IDs) {
	e := r.e
	texts := func() map[string]meta.Text {
		if info != nil {
			return info.Text
		}
		return doc.(*meta.Episode).Text
	}
	if info != nil && titleRef(info) == (meta.IDs{}) {
		return // not on any provider: nothing to look up
	}
	if info == nil && series == (meta.IDs{}) {
		return
	}
	has := func(l string) bool { _, ok := texts()[l]; return ok }
	want, ok := r.due(item, refreshText, provider.CapMetadata, state.LookupText, e.Cfg.MetadataLangs, has)
	if !ok {
		return
	}
	set, err := e.Providers(r.ctx, provider.CapMetadata)
	if err != nil {
		r.failed(item, refreshText, provider.CapMetadata, err)
		return
	}
	var got map[string]meta.Text
	if info != nil {
		var t provider.Title
		t, err = set.Metadata.Title(r.ctx, titleRef(info), kind, want)
		got = t.Text
	} else {
		ep := doc.(*meta.Episode)
		var pe provider.Episode
		pe, err = set.Metadata.Episode(r.ctx, series, ep.Season, ep.Number, want)
		got = pe.Text
	}
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		r.failed(item, refreshText, provider.CapMetadata, err)
		return
	}
	var added []string
	for _, l := range want {
		if got[l] == (meta.Text{}) {
			continue
		}
		if info != nil {
			if info.Text == nil {
				info.Text = map[string]meta.Text{}
			}
			info.Text[l] = got[l]
		} else {
			ep := doc.(*meta.Episode)
			if ep.Text == nil {
				ep.Text = map[string]meta.Text{}
			}
			ep.Text[l] = got[l]
		}
		added = append(added, l)
	}
	r.save(item, refreshText, filepath.Join(dir, meta.FileName), doc, added, want, func() error {
		return e.recordTexts(r.ctx, item, want, got)
	})
}

// posters fills a title's missing posters: one per metadata language, and
// one without text.
func (r *refresher) posters(dir, item, kind string, doc meta.Doc, info *meta.TitleInfo) {
	e := r.e
	if titleRef(info) == (meta.IDs{}) {
		return
	}
	keys := append(slices.Clone(e.Cfg.MetadataLangs), meta.NoText)
	has := func(l string) bool { _, ok := info.Posters[l]; return ok }
	want, ok := r.due(item, refreshPoster, provider.CapArtwork, state.LookupPoster, keys, has)
	if !ok {
		return
	}
	set, err := e.Providers(r.ctx, provider.CapArtwork)
	if err != nil {
		r.failed(item, refreshPoster, provider.CapArtwork, err)
		return
	}
	a, err := set.Artwork.Artwork(r.ctx, provider.ArtRef{IDs: titleRef(info), Kind: kind}, e.Cfg.MetadataLangs)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		r.failed(item, refreshPoster, provider.CapArtwork, err)
		return
	}
	only := map[string]*provider.Image{}
	for _, l := range want {
		if img := a.Posters[l]; img != nil {
			only[l] = img
		}
	}
	// No a.Poster: the folder's poster.jpg may be another picture, so each is downloaded.
	if err := e.fetchPosters(r.ctx, set.Artwork, provider.Artwork{Posters: only}, dir, info); err != nil {
		r.failed(item, refreshPoster, provider.CapArtwork, err)
		return
	}
	var added []string
	for _, l := range want {
		if f, ok := info.Posters[l]; ok {
			added = append(added, l)
			if _, err := resizePicture(dir, f, "poster"); err != nil {
				r.add(item, refreshPoster, StatusFailed, err.Error())
				return
			}
		}
	}
	r.save(item, refreshPoster, filepath.Join(dir, meta.FileName), doc, added, want, func() error {
		for _, l := range want {
			if err := e.recordLookup(r.ctx, item, state.LookupPoster, l, has(l)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Trivia fetches the facts and articles library titles (all, or those
// targets name) lack in a metadata language, as Refresh does with the
// rest: a search that found nothing waits LookupWait. ingest.sh runs it,
// so titles added before trivia existed get theirs with no command. say
// reports progress, a line at most every 10 seconds.
func (e *Env) Trivia(ctx context.Context, targets []string, dryRun bool, say func(string)) Results {
	r := &refresher{e: e, ctx: ctx, dry: dryRun, stopped: map[string]string{}, left: map[string]int{}}
	r.triviaAll(r.titles(targets), say)
	return r.finish()
}

// triviaAll looks up the trivia these titles lack, triviaChunk at a time.
func (r *refresher) triviaAll(titles []refreshTitle, say func(string)) {
	e, ctx := r.e, r.ctx
	type job struct {
		t    refreshTitle
		imdb string
		want []string
	}
	var todo []job
	for _, t := range titles {
		imdb := titleRef(t.info).IMDb
		if imdb == "" {
			continue // only a title with an IMDb id can be looked up
		}
		has := func(l string) bool { _, ok := t.info.Trivia[l]; return ok }
		if want, ok := r.due(t.id, refreshTrivia, provider.CapTrivia, state.LookupTrivia, e.Cfg.MetadataLangs, has); ok {
			todo = append(todo, job{t, imdb, want})
		}
	}
	if len(todo) == 0 {
		return
	}
	if say != nil {
		say(fmt.Sprintf("%d of %d titles to look up", len(todo), len(titles)))
	}
	set, err := e.Providers(ctx, provider.CapTrivia)
	if err != nil {
		for _, j := range todo {
			r.failed(j.t.id, refreshTrivia, provider.CapTrivia, err)
		}
		return
	}
	start, last, looked := e.Now(), e.Now(), 0
	for chunk := range slices.Chunk(todo, triviaChunk) {
		if _, stopped := r.stopped[provider.CapTrivia]; stopped || ctx.Err() != nil {
			r.left[provider.CapTrivia] += len(chunk)
			continue
		}
		var ids, langs []string
		for _, j := range chunk {
			ids = append(ids, j.imdb)
			for _, l := range j.want {
				if !slices.Contains(langs, l) {
					langs = append(langs, l)
				}
			}
		}
		got, err := set.Trivia.Trivia(ctx, ids, langs)
		if err != nil {
			for _, j := range chunk {
				r.failed(j.t.id, refreshTrivia, provider.CapTrivia, err)
			}
			continue
		}
		for _, j := range chunk {
			r.saveTrivia(j.t, j.want, got[j.imdb])
		}
		looked += len(chunk)
		if now := e.Now(); say != nil && (now.Sub(last) >= 10*time.Second || looked == len(todo)) {
			last = now
			line := fmt.Sprintf("%d of %d titles looked up", looked, len(todo))
			if looked < len(todo) {
				line += ", about " + timeLeft(now.Sub(start)/time.Duration(looked)*time.Duration(len(todo)-looked)) + " left"
			}
			say(line)
		}
	}
}

// triviaChunk is how many titles Trivia asks about at once: their trivia
// is saved and their searches recorded before the next ones, so a stop
// keeps what was found.
const triviaChunk = 50

// timeLeft is an estimate for reading: "under a minute", "7m", "1h20m".
func timeLeft(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	m := int(d.Round(time.Minute).Minutes())
	switch {
	case m < 60:
		return fmt.Sprintf("%dm", m)
	case m%60 == 0:
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%dm", m/60, m%60)
}

// saveTrivia keeps what was found of a title's trivia in the languages it
// wanted, and records each language's search.
func (r *refresher) saveTrivia(t refreshTitle, want []string, got map[string]provider.Trivia) {
	e, info := r.e, t.info
	has := func(l string) bool { _, ok := info.Trivia[l]; return ok }
	var added []string
	for _, l := range want {
		x, ok := got[l]
		if !ok {
			continue
		}
		if info.Trivia == nil {
			info.Trivia = map[string]meta.Trivia{}
		}
		info.Trivia[l] = triviaOf(x)
		added = append(added, l)
	}
	r.save(t.id, refreshTrivia, filepath.Join(t.dir, meta.FileName), t.doc, added, want, func() error {
		for _, l := range want {
			if err := e.recordLookup(r.ctx, t.id, state.LookupTrivia, l, has(l)); err != nil {
				return err
			}
		}
		return nil
	})
}

func triviaOf(t provider.Trivia) meta.Trivia {
	out := meta.Trivia{Source: t.Source}
	for _, f := range t.Facts {
		out.Facts = append(out.Facts, meta.Fact{Kind: f.Kind, Value: f.Value, Year: f.Year, Amount: f.Amount, Currency: f.Currency})
	}
	if a := t.Article; a != nil {
		out.Article = &meta.Article{Title: a.Title, URL: a.URL, Lead: a.Lead}
		for _, s := range a.Sections {
			out.Article.Sections = append(out.Article.Sections, meta.Section{Heading: s.Heading, Level: s.Level, Text: s.Text})
		}
	}
	return out
}

// save writes doc when something was added, records the searches and says
// what happened.
func (r *refresher) save(item, step, path string, doc meta.Doc, added, want []string, record func() error) {
	if len(added) > 0 {
		if _, err := meta.Save(path, doc); err != nil {
			r.add(item, step, StatusFailed, err.Error())
			return
		}
	}
	if err := record(); err != nil {
		r.add(item, step, StatusFailed, err.Error())
		return
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, "added "+strings.Join(added, ", "))
	}
	var none []string
	for _, l := range want {
		if !slices.Contains(added, l) {
			none = append(none, l)
		}
	}
	if len(none) > 0 {
		parts = append(parts, fmt.Sprintf("none in %s (searched again in %d days)", strings.Join(none, ", "), int(LookupWait.Hours()/24)))
	}
	r.add(item, step, StatusDone, strings.Join(parts, "; "))
}

// bio fills a person's missing bios.
func (r *refresher) bio(id string) {
	e := r.e
	path := filepath.Join(e.L.People(), id, meta.FileName)
	p, err := meta.LoadAs[*meta.Person](path)
	if err != nil {
		return // a person never fetched (or broken): check reports it
	}
	if p.IDs == (meta.IDs{}) {
		return
	}
	has := func(l string) bool { return p.Bio[l] != "" }
	want, ok := r.due(id, refreshBio, provider.CapPeople, state.LookupBio, e.Cfg.MetadataLangs, has)
	if !ok {
		return
	}
	set, err := e.Providers(r.ctx, provider.CapPeople)
	if err != nil {
		r.failed(id, refreshBio, provider.CapPeople, err)
		return
	}
	got, err := set.People.Person(r.ctx, p.IDs, want)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		r.failed(id, refreshBio, provider.CapPeople, err)
		return
	}
	var added []string
	for _, l := range want {
		if got.Bio[l] == "" {
			continue
		}
		if p.Bio == nil {
			p.Bio = map[string]string{}
		}
		p.Bio[l] = got.Bio[l]
		added = append(added, l)
	}
	r.save(id, refreshBio, path, p, added, want, func() error {
		return e.recordBios(r.ctx, id, want, got.Bio)
	})
}

// subs searches subtitles, as "find more" does, in each subtitle language
// a video has no candidate in.
func (r *refresher) subs(videoID string, v *meta.Video) {
	if v == nil || v.Probe == nil {
		return
	}
	has := func(l string) bool {
		return slices.ContainsFunc(v.Subtitles, func(s meta.Subtitle) bool { return s.Language == l })
	}
	want, ok := r.due(videoID, refreshSubs, provider.CapSubtitles, state.LookupSubtitles, r.e.Cfg.SubtitleLangs, has)
	if !ok {
		return
	}
	for _, l := range want {
		if _, stopped := r.stopped[provider.CapSubtitles]; stopped {
			r.left[provider.CapSubtitles]++
			return
		}
		msg, err := r.e.FindMore(r.ctx, videoID, l)
		if err != nil {
			r.failed(videoID, refreshSubs, provider.CapSubtitles, err)
			continue
		}
		r.add(videoID, refreshSubs+" "+l, StatusDone, msg)
	}
}

func (r *refresher) finish() Results {
	for _, c := range slices.Sorted(maps.Keys(r.stopped)) {
		r.out = append(r.out, Outcome{Item: c, Step: "refresh", Status: StatusSkipped,
			Message: fmt.Sprintf("stopped: %s; %d left for the next run", r.stopped[c], r.left[c])})
	}
	if r.waits > 0 {
		r.out = append(r.out, Outcome{Item: "lookups", Step: "refresh", Status: StatusSkipped,
			Message: fmt.Sprintf("%d search(es) that found nothing wait %d days before running again (the first on %s)",
				r.waits, int(LookupWait.Hours()/24), r.next.Format("2006-01-02"))})
	}
	if err := r.ctx.Err(); err != nil {
		r.out = append(r.out, Outcome{Item: "refresh", Step: "refresh", Status: StatusFailed, Message: err.Error()})
	}
	return r.out
}
