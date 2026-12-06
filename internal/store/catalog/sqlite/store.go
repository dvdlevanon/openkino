// Package sqlite implements catalog.Store on SQLite, with queries generated
// by sqlc from queries/*.sql and the schema in migrations/*.sql.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/catalog/sqlite/db"
	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Options controls how the catalog is opened.
type Options struct {
	// ReadOnly opens an existing catalog without migrating it; its schema
	// must be current. The server opens the catalog this way.
	ReadOnly bool
	// InPlace opens a catalog others are reading, to change it where it is
	// (the server updating one video's subtitles): the journal mode stays
	// as it is, and Seal must not be called.
	InPlace bool
	// Scratch opens a new catalog that is thrown away if building it
	// fails: written without fsyncs (see sqlitedb.Options.NoSync). Sync
	// the file after Seal and Close, before renaming it into place.
	Scratch bool
	// Log, if set, hears slow queries and schema migrations.
	Log *slog.Logger
}

// Store is the SQLite catalog.Store.
type Store struct {
	db *sql.DB
	q  *db.Queries
	tx *sql.Tx // the Batch running now, if any
}

var _ catalog.Store = (*Store)(nil)

// ErrStale means a read-only catalog has an older schema and needs a rebuild.
var ErrStale = errors.New("catalog schema is out of date; run \"openkino build\"")

// Open opens the catalog at path. Unless read-only, it creates the file if
// needed and migrates it to the current schema.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	ms, err := sqlitedb.Migrations(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	d, err := sqlitedb.Open(ctx, path, sqlitedb.Options{ReadOnly: opts.ReadOnly, KeepJournalMode: opts.InPlace, NoSync: opts.Scratch, Log: opts.Log})
	if err != nil {
		return nil, err
	}
	if opts.ReadOnly {
		v, err := sqlitedb.Version(ctx, d)
		switch {
		case err != nil:
			d.Close()
			return nil, err
		case v > len(ms):
			d.Close()
			return nil, fmt.Errorf("%s: %w", path, sqlitedb.ErrTooNew)
		case v < len(ms):
			d.Close()
			return nil, fmt.Errorf("%s: %w", path, ErrStale)
		}
	} else {
		from, to, err := sqlitedb.Migrate(ctx, d, ms)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if opts.Log != nil && from != to && from != 0 {
			opts.Log.Info("catalog schema migrated", "from", from, "to", to)
		}
	}
	return &Store{db: d, q: db.New(d)}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// inTx runs fn in one transaction, or, inside a Batch, in a savepoint of
// the batch's: either way a failed write leaves nothing behind.
func (s *Store) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	if s.tx != nil {
		if _, err := s.tx.ExecContext(ctx, "SAVEPOINT put"); err != nil {
			return err
		}
		if err := fn(s.q.WithTx(s.tx)); err != nil {
			_, _ = s.tx.ExecContext(ctx, "ROLLBACK TO put")
			_, _ = s.tx.ExecContext(ctx, "RELEASE put")
			return err
		}
		_, err := s.tx.ExecContext(ctx, "RELEASE put")
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(s.q.WithTx(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Batch runs fn with every write the store makes in it (Put…, Delete…)
// joined in one transaction, committed when fn returns nil and rolled
// back otherwise. A catalog build writes tens of thousands of rows: one
// commit each would checkpoint the WAL, with its syncs, every few dozen.
// Not for concurrent use: nothing else may use the store while fn runs.
func (s *Store) Batch(ctx context.Context, fn func() error) error {
	if s.tx != nil {
		return errors.New("catalog: Batch inside Batch")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	s.tx = tx
	err = fn()
	s.tx = nil
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// PutPerson inserts or updates a person.
func (s *Store) PutPerson(ctx context.Context, p catalog.Person) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		if err := q.UpsertPerson(ctx, db.UpsertPersonParams{
			ID: p.ID, Name: p.Name, Bio: p.Bio, Photo: nullString(p.Photo), TmdbID: nullInt(p.TMDBID),
		}); err != nil {
			return fmt.Errorf("person %s: %w", p.ID, err)
		}
		if err := q.DeletePersonBios(ctx, p.ID); err != nil {
			return err
		}
		for _, l := range slices.Sorted(maps.Keys(p.Bios)) {
			if err := q.InsertPersonBio(ctx, db.InsertPersonBioParams{PersonID: p.ID, Language: l, Bio: p.Bios[l], Source: p.BioSources[l]}); err != nil {
				return fmt.Errorf("person %s bio %s: %w", p.ID, l, err)
			}
		}
		return q.UpsertSearchDoc(ctx, db.UpsertSearchDocParams{Kind: catalog.HitPerson, RefID: p.ID, Name: p.Name})
	})
}

// PutCompany inserts or updates a company.
func (s *Store) PutCompany(ctx context.Context, c catalog.Company) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		if err := q.UpsertCompany(ctx, db.UpsertCompanyParams{ID: c.ID, Name: c.Name, Logo: nullString(c.Logo)}); err != nil {
			return fmt.Errorf("company %s: %w", c.ID, err)
		}
		return q.UpsertSearchDoc(ctx, db.UpsertSearchDocParams{Kind: catalog.HitCompany, RefID: c.ID, Name: c.Name})
	})
}

// PutTitle replaces everything about t.ID in one transaction.
func (s *Store) PutTitle(ctx context.Context, t catalog.Title) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		if err := putTitle(ctx, q, t); err != nil {
			return fmt.Errorf("title %s: %w", t.ID, err)
		}
		return nil
	})
}

func putTitle(ctx context.Context, q *db.Queries, t catalog.Title) error {
	if err := q.DeleteTitle(ctx, t.ID); err != nil { // cascades to everything below
		return err
	}
	if err := q.InsertTitle(ctx, db.InsertTitleParams{
		ID: t.ID, Kind: t.Kind, Slug: t.Slug, Title: t.Title, OriginalTitle: t.OriginalTitle,
		Year: nullInt(int64(t.Year)), RuntimeMin: nullInt(int64(t.RuntimeMin)), Overview: t.Overview,
		Folder: t.Folder, AddedAt: t.AddedAt.Unix(), Poster: nullString(t.Poster), Backdrop: nullString(t.Backdrop),
		TmdbID: nullInt(t.TMDBID),
	}); err != nil {
		return err
	}
	for _, g := range t.Genres {
		if err := q.UpsertGenre(ctx, db.UpsertGenreParams{ID: g.ID, Name: g.Name}); err != nil {
			return fmt.Errorf("genre %s: %w", g.ID, err)
		}
		if err := q.InsertTitleGenre(ctx, db.InsertTitleGenreParams{TitleID: t.ID, GenreID: g.ID}); err != nil {
			return fmt.Errorf("genre %s: %w", g.ID, err)
		}
	}
	for _, c := range t.Companies {
		if err := q.InsertTitleCompany(ctx, db.InsertTitleCompanyParams{TitleID: t.ID, CompanyID: c.ID}); err != nil {
			return fmt.Errorf("company %s: %w", c.ID, err)
		}
	}
	for _, c := range t.Credits {
		if err := q.InsertCredit(ctx, db.InsertCreditParams{
			TitleID: t.ID, PersonID: c.PersonID, Role: c.Role, Character: c.Character, BillingOrder: int64(c.BillingOrder),
		}); err != nil {
			return fmt.Errorf("credit %s %s: %w", c.Role, c.PersonID, err)
		}
	}
	for _, e := range t.Episodes {
		if err := q.InsertEpisode(ctx, db.InsertEpisodeParams{
			ID: e.ID, SeriesID: t.ID, Season: int64(e.Season), Number: int64(e.Number), Title: e.Title,
			Overview: e.Overview, RuntimeMin: nullInt(int64(e.RuntimeMin)), Folder: e.Folder,
			Still: nullString(e.Still), ImdbID: nullString(e.IMDbID), TmdbID: nullInt(e.TMDBID),
		}); err != nil {
			return fmt.Errorf("episode %s: %w", e.ID, err)
		}
		for _, l := range slices.Sorted(maps.Keys(e.Langs)) {
			x := e.Langs[l]
			if err := q.InsertEpisodeLang(ctx, db.InsertEpisodeLangParams{EpisodeID: e.ID, Language: l, Title: x.Title, Overview: x.Overview}); err != nil {
				return fmt.Errorf("episode %s %s: %w", e.ID, l, err)
			}
		}
	}
	for _, l := range slices.Sorted(maps.Keys(t.Trivia)) {
		doc, err := json.Marshal(t.Trivia[l])
		if err != nil {
			return fmt.Errorf("trivia %s: %w", l, err)
		}
		if err := q.InsertTitleTrivia(ctx, db.InsertTitleTriviaParams{TitleID: t.ID, Language: l, Doc: string(doc)}); err != nil {
			return fmt.Errorf("trivia %s: %w", l, err)
		}
	}
	for _, l := range slices.Sorted(maps.Keys(t.Langs)) {
		x := t.Langs[l]
		if err := q.InsertTitleLang(ctx, db.InsertTitleLangParams{TitleID: t.ID, Language: l, Title: x.Title, Overview: x.Overview, Poster: x.Poster}); err != nil {
			return fmt.Errorf("%s: %w", l, err)
		}
	}
	for _, v := range t.Videos {
		if err := putVideo(ctx, q, t.ID, v); err != nil {
			return fmt.Errorf("video %s: %w", v.ID, err)
		}
	}
	return q.UpsertSearchDoc(ctx, db.UpsertSearchDocParams{
		Kind: catalog.HitTitle, RefID: t.ID, Name: t.Title, Alt: altName(t.Title, append([]string{t.OriginalTitle}, t.AltTitles...)...),
	})
}

func putVideo(ctx context.Context, q *db.Queries, titleID string, v catalog.Video) error {
	if err := q.InsertVideo(ctx, db.InsertVideoParams{
		ID: v.ID, TitleID: titleID, EpisodeID: nullString(v.EpisodeID), File: v.File,
		DurationMs: v.Duration.Milliseconds(), Width: int64(v.Width), Height: int64(v.Height),
		Hdr: v.HDR, SizeBytes: v.SizeBytes,
		Container: v.Container, VideoCodec: v.Codec, BitDepth: int64(v.BitDepth), Fps: v.FPS,
		SourceName: v.SourceName, SourceSize: v.SourceSize,
		Profile: v.Color.Profile, PixFmt: v.Color.PixFmt, Chroma: v.Color.Chroma,
		ColorPrimaries: v.Color.Primaries, ColorTransfer: v.Color.Transfer, ColorSpace: v.Color.Matrix, ColorRange: v.Color.Range,
		MasteringMax: v.Color.MasterMax, MasteringMin: v.Color.MasterMin,
		MaxCll: int64(v.Color.MaxCLL), MaxFall: int64(v.Color.MaxFALL), DolbyVision: int64(v.Color.DolbyVision),
	}); err != nil {
		return err
	}
	for _, a := range v.AudioTracks {
		if err := q.InsertAudioTrack(ctx, db.InsertAudioTrackParams{
			VideoID: v.ID, Idx: int64(a.Index), Language: a.Language, Label: a.Label, Channels: int64(a.Channels), Codec: a.Codec,
			Layout: a.Layout, SampleRate: int64(a.SampleRate), BitRate: int64(a.BitRate),
		}); err != nil {
			return fmt.Errorf("audio track %d: %w", a.Index, err)
		}
	}
	return putSubtitles(ctx, q, v.ID, v.Subtitles)
}

func putSubtitles(ctx context.Context, q *db.Queries, videoID string, subs []catalog.Subtitle) error {
	if err := q.DeleteSubtitles(ctx, videoID); err != nil {
		return err
	}
	for _, sub := range subs {
		if err := q.UpsertSubtitle(ctx, db.UpsertSubtitleParams{
			VideoID: videoID, File: sub.File, Language: sub.Language, Source: sub.Source,
			SourceID: sub.SourceID, Score: sub.Score,
		}); err != nil {
			return fmt.Errorf("subtitle %s: %w", sub.File, err)
		}
	}
	return nil
}

// PutSubtitles replaces a video's subtitle candidates.
func (s *Store) PutSubtitles(ctx context.Context, videoID string, subs []catalog.Subtitle) error {
	return s.inTx(ctx, func(q *db.Queries) error { return putSubtitles(ctx, q, videoID, subs) })
}

// DeleteTitle removes a title and everything that belongs to it.
func (s *Store) DeleteTitle(ctx context.Context, id string) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		if err := q.DeleteTitle(ctx, id); err != nil {
			return err
		}
		return q.DeleteSearchDoc(ctx, db.DeleteSearchDocParams{Kind: catalog.HitTitle, RefID: id})
	})
}

// PutIDMapping records that an IMDb id turned up for an ok- id.
func (s *Store) PutIDMapping(ctx context.Context, okID, imdbID string) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		return q.UpsertIDMapping(ctx, db.UpsertIDMappingParams{OkID: okID, ImdbID: imdbID})
	})
}

// Trivia reads a title's trivia, by language.
func (s *Store) Trivia(ctx context.Context, titleID string) (map[string]catalog.Trivia, error) {
	rows, err := s.q.ListTitleTrivia(ctx, titleID)
	if err != nil {
		return nil, fmt.Errorf("trivia of %s: %w", titleID, err)
	}
	out := make(map[string]catalog.Trivia, len(rows))
	for _, r := range rows {
		var t catalog.Trivia
		if err := json.Unmarshal([]byte(r.Doc), &t); err != nil {
			return nil, fmt.Errorf("trivia of %s in %s: %w", titleID, r.Language, err)
		}
		out[r.Language] = t
	}
	return out, nil
}

// Title returns a title with everything that belongs to it, but its trivia.
func (s *Store) Title(ctx context.Context, id string) (catalog.Title, error) {
	var t catalog.Title
	err := s.inReadTx(ctx, func(q *db.Queries) error {
		row, err := q.GetTitle(ctx, id)
		if err != nil {
			return notFound(err, "title", id)
		}
		t = catalog.Title{
			ID: row.ID, Kind: row.Kind, Slug: row.Slug, Title: row.Title, OriginalTitle: row.OriginalTitle,
			Year: int(row.Year.Int64), RuntimeMin: int(row.RuntimeMin.Int64), Overview: row.Overview,
			Folder: row.Folder, AddedAt: time.Unix(row.AddedAt, 0).UTC(), Poster: row.Poster.String,
			Backdrop: row.Backdrop.String, TMDBID: row.TmdbID.Int64,
		}
		return s.fillTitle(ctx, q, &t)
	})
	return t, err
}

func (s *Store) fillTitle(ctx context.Context, q *db.Queries, t *catalog.Title) error {
	genres, err := q.ListTitleGenres(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, g := range genres {
		t.Genres = append(t.Genres, catalog.Genre{ID: g.ID, Name: g.Name})
	}
	companies, err := q.ListTitleCompanies(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, c := range companies {
		t.Companies = append(t.Companies, catalog.Company{ID: c.ID, Name: c.Name, Logo: c.Logo.String})
	}
	credits, err := q.ListCredits(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, c := range credits {
		t.Credits = append(t.Credits, catalog.Credit{
			PersonID: c.PersonID, Name: c.Name, Role: c.Role, Character: c.Character, BillingOrder: int(c.BillingOrder),
		})
	}
	langs, err := q.ListTitleLangs(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, l := range langs {
		if t.Langs == nil {
			t.Langs = map[string]catalog.Local{}
		}
		t.Langs[l.Language] = catalog.Local{Title: l.Title, Overview: l.Overview, Poster: l.Poster}
	}
	episodes, err := q.ListEpisodes(ctx, t.ID)
	if err != nil {
		return err
	}
	epLangs, err := q.ListEpisodeLangs(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, e := range episodes {
		ep := catalog.Episode{
			ID: e.ID, Season: int(e.Season), Number: int(e.Number), Title: e.Title, Overview: e.Overview,
			RuntimeMin: int(e.RuntimeMin.Int64), Folder: e.Folder, Still: e.Still.String,
			IMDbID: e.ImdbID.String, TMDBID: e.TmdbID.Int64,
		}
		for _, l := range epLangs {
			if l.EpisodeID == e.ID {
				if ep.Langs == nil {
					ep.Langs = map[string]catalog.Local{}
				}
				ep.Langs[l.Language] = catalog.Local{Title: l.Title, Overview: l.Overview}
			}
		}
		t.Episodes = append(t.Episodes, ep)
	}
	videos, err := q.ListVideos(ctx, t.ID)
	if err != nil {
		return err
	}
	for _, v := range videos {
		video := catalog.Video{
			ID: v.ID, EpisodeID: v.EpisodeID.String, File: v.File, Duration: time.Duration(v.DurationMs) * time.Millisecond,
			Width: int(v.Width), Height: int(v.Height), HDR: v.Hdr, SizeBytes: v.SizeBytes,
			Container: v.Container, Codec: v.VideoCodec, BitDepth: int(v.BitDepth), FPS: v.Fps,
			SourceName: v.SourceName, SourceSize: v.SourceSize,
			Color: catalog.Color{
				Profile: v.Profile, PixFmt: v.PixFmt, Chroma: v.Chroma,
				Primaries: v.ColorPrimaries, Transfer: v.ColorTransfer, Matrix: v.ColorSpace, Range: v.ColorRange,
				MasterMax: v.MasteringMax, MasterMin: v.MasteringMin,
				MaxCLL: int(v.MaxCll), MaxFALL: int(v.MaxFall), DolbyVision: int(v.DolbyVision),
			},
		}
		tracks, err := q.ListAudioTracks(ctx, v.ID)
		if err != nil {
			return err
		}
		for _, a := range tracks {
			video.AudioTracks = append(video.AudioTracks, catalog.AudioTrack{
				Index: int(a.Idx), Language: a.Language, Label: a.Label, Channels: int(a.Channels), Codec: a.Codec,
				Layout: a.Layout, SampleRate: int(a.SampleRate), BitRate: int(a.BitRate),
			})
		}
		subs, err := q.ListSubtitles(ctx, v.ID)
		if err != nil {
			return err
		}
		for _, sub := range subs {
			video.Subtitles = append(video.Subtitles, catalog.Subtitle{
				File: sub.File, Language: sub.Language, Source: sub.Source, SourceID: sub.SourceID, Score: sub.Score,
			})
		}
		t.Videos = append(t.Videos, video)
	}
	return nil
}

// inReadTx runs fn in a read transaction so it sees one consistent snapshot.
func (s *Store) inReadTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // read-only: nothing to undo
	return fn(s.q.WithTx(tx))
}

// Person returns a person.
func (s *Store) Person(ctx context.Context, id string) (catalog.Person, error) {
	p, err := s.q.GetPerson(ctx, id)
	if err != nil {
		return catalog.Person{}, notFound(err, "person", id)
	}
	out := catalog.Person{ID: p.ID, Name: p.Name, Bio: p.Bio, Photo: p.Photo.String, TMDBID: p.TmdbID.Int64}
	bios, err := s.q.ListBiosOf(ctx, id)
	if err != nil {
		return catalog.Person{}, err
	}
	for _, b := range bios {
		if out.Bios == nil {
			out.Bios = map[string]string{}
		}
		out.Bios[b.Language] = b.Bio
		if b.Source != "" {
			if out.BioSources == nil {
				out.BioSources = map[string]string{}
			}
			out.BioSources[b.Language] = b.Source
		}
	}
	return out, nil
}

// Company returns a company.
func (s *Store) Company(ctx context.Context, id string) (catalog.Company, error) {
	c, err := s.q.GetCompany(ctx, id)
	if err != nil {
		return catalog.Company{}, notFound(err, "company", id)
	}
	return catalog.Company{ID: c.ID, Name: c.Name, Logo: c.Logo.String}, nil
}

// ResolveID returns the catalog id for a title id or a mapped IMDb id.
func (s *Store) ResolveID(ctx context.Context, id string) (string, error) {
	exists, err := s.q.TitleExists(ctx, id)
	if err != nil {
		return "", err
	}
	if exists {
		return id, nil
	}
	okID, err := s.q.OKIDForIMDb(ctx, id)
	if err != nil {
		return "", notFound(err, "title", id)
	}
	return okID, nil
}

// TitleIDs lists every title's id.
func (s *Store) TitleIDs(ctx context.Context) ([]string, error) {
	return s.q.ListTitleIDs(ctx)
}

// People lists every person.
func (s *Store) People(ctx context.Context) ([]catalog.Person, error) {
	rows, err := s.q.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	bios, err := s.q.ListPersonBios(ctx)
	if err != nil {
		return nil, err
	}
	byPerson, sources := map[string]map[string]string{}, map[string]map[string]string{}
	for _, b := range bios {
		if byPerson[b.PersonID] == nil {
			byPerson[b.PersonID] = map[string]string{}
		}
		byPerson[b.PersonID][b.Language] = b.Bio
		if b.Source != "" {
			if sources[b.PersonID] == nil {
				sources[b.PersonID] = map[string]string{}
			}
			sources[b.PersonID][b.Language] = b.Source
		}
	}
	out := make([]catalog.Person, 0, len(rows))
	for _, p := range rows {
		out = append(out, catalog.Person{ID: p.ID, Name: p.Name, Bio: p.Bio, Bios: byPerson[p.ID], BioSources: sources[p.ID], Photo: p.Photo.String, TMDBID: p.TmdbID.Int64})
	}
	return out, nil
}

// Companies lists every company.
func (s *Store) Companies(ctx context.Context) ([]catalog.Company, error) {
	rows, err := s.q.ListCompanies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.Company, 0, len(rows))
	for _, c := range rows {
		out = append(out, catalog.Company{ID: c.ID, Name: c.Name, Logo: c.Logo.String})
	}
	return out, nil
}

// Search finds titles, people and companies by name prefix.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]catalog.SearchHit, error) {
	fts := ftsQuery(query)
	if fts == "" || limit <= 0 {
		return nil, nil
	}
	rows, err := s.q.Search(ctx, db.SearchParams{Query: fts, MaxResults: int64(limit)})
	if err != nil {
		return nil, err
	}
	hits := make([]catalog.SearchHit, 0, len(rows))
	for _, r := range rows {
		hits = append(hits, catalog.SearchHit{Kind: r.Kind, ID: r.RefID, Name: r.Name})
	}
	return hits, nil
}

// ftsQuery turns free text into an FTS5 query: every word must appear as a
// word prefix. Words are quoted, so user input is never FTS syntax.
func ftsQuery(q string) string {
	words := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, `"`+w+`"*`)
	}
	return strings.Join(parts, " ")
}

// altName joins a title's other names for the search index.
func altName(title string, others ...string) string {
	var out []string
	for _, o := range others {
		if o != "" && o != title && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return strings.Join(out, " ")
}

// Seal makes the database a single self-contained file, ready to be
// renamed over a live catalog: the WAL is checkpointed into it, the
// journal mode switched off WAL, and the file vacuumed. Building writes
// pages all over the file, which on a copy-on-write filesystem (btrfs)
// leaves it in thousands of pieces; VACUUM writes it again in page order,
// so the server reads it from a disk drive in one sweep. Close it
// afterwards.
func (s *Store) Seal(ctx context.Context) error {
	for _, q := range []string{"PRAGMA wal_checkpoint(TRUNCATE)", "PRAGMA journal_mode=DELETE", "VACUUM"} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("seal: %s: %w", q, err)
		}
	}
	return nil
}

func notFound(err error, what, id string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s %s: %w", what, id, catalog.ErrNotFound)
	}
	return err
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
func nullInt(n int64) sql.NullInt64      { return sql.NullInt64{Int64: n, Valid: n != 0} }

// PutFilmography adds a person's film credits.
func (s *Store) PutFilmography(ctx context.Context, credits []catalog.FilmCredit) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		for _, c := range credits {
			if err := q.InsertFilmCredit(ctx, db.InsertFilmCreditParams{
				PersonID: c.PersonID, TmdbID: c.TMDBID, Job: c.Job, Billing: int64(c.Billing),
			}); err != nil {
				return fmt.Errorf("filmography %s %d: %w", c.PersonID, c.TMDBID, err)
			}
		}
		return nil
	})
}

// PutOutsideTitle adds or replaces a film a filmography names.
func (s *Store) PutOutsideTitle(ctx context.Context, t catalog.OutsideTitle) error {
	texts, err := json.Marshal(t.Langs)
	if err != nil {
		return err
	}
	if t.Langs == nil {
		texts = []byte("{}")
	}
	return s.inTx(ctx, func(q *db.Queries) error {
		return q.UpsertOutsideTitle(ctx, db.UpsertOutsideTitleParams{
			TmdbID: t.TMDBID, ImdbID: t.IMDbID, Kind: t.Kind, Title: t.Title, OriginalTitle: t.OriginalTitle,
			Released: t.Released, Year: int64(t.Year), Votes: int64(t.Votes), Rating: t.Rating, Documentary: boolInt(t.Documentary),
			CardID: t.CardID, Overview: t.Overview, RuntimeMin: int64(t.RuntimeMin), Poster: t.Poster, Texts: string(texts),
		})
	})
}

// FilmCredits lists every filmography's credits.
func (s *Store) FilmCredits(ctx context.Context) ([]catalog.FilmCredit, error) {
	rows, err := s.q.ListFilmCredits(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.FilmCredit, 0, len(rows))
	for _, r := range rows {
		out = append(out, catalog.FilmCredit{PersonID: r.PersonID, TMDBID: r.TmdbID, Job: r.Job, Billing: int(r.Billing)})
	}
	return out, nil
}

// OutsideTitles lists every film the filmographies name.
func (s *Store) OutsideTitles(ctx context.Context) ([]catalog.OutsideTitle, error) {
	rows, err := s.q.ListOutsideTitles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.OutsideTitle, 0, len(rows))
	for _, r := range rows {
		t := catalog.OutsideTitle{
			TMDBID: r.TmdbID, IMDbID: r.ImdbID, Kind: r.Kind, Title: r.Title, OriginalTitle: r.OriginalTitle,
			Released: r.Released, Year: int(r.Year), Votes: int(r.Votes), Rating: r.Rating, Documentary: r.Documentary != 0,
			CardID: r.CardID, Overview: r.Overview, RuntimeMin: int(r.RuntimeMin), Poster: r.Poster,
		}
		if err := json.Unmarshal([]byte(r.Texts), &t.Langs); err != nil {
			return nil, fmt.Errorf("outside title %d: texts: %w", r.TmdbID, err)
		}
		if len(t.Langs) == 0 {
			t.Langs = nil
		}
		out = append(out, t)
	}
	return out, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// PutList adds an outside list with its titles.
func (s *Store) PutList(ctx context.Context, l catalog.List) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		if err := q.InsertList(ctx, db.InsertListParams{ID: l.ID, Kind: l.Kind, Decade: int64(l.Decade), Genre: l.Genre, Made: l.Made.Unix()}); err != nil {
			return fmt.Errorf("list %s: %w", l.ID, err)
		}
		for i, e := range l.Entries {
			if err := q.InsertListTitle(ctx, db.InsertListTitleParams{
				ListID: l.ID, Rank: int64(i + 1), ImdbID: e.IMDbID, Kind: e.Kind, Title: e.Title,
				Year: int64(e.Year), Votes: int64(e.Votes), Rating: e.Rating,
			}); err != nil {
				return fmt.Errorf("list %s #%d: %w", l.ID, i+1, err)
			}
		}
		return nil
	})
}

// Lists lists the outside lists, each with its titles in rank order.
func (s *Store) Lists(ctx context.Context) ([]catalog.List, error) {
	rows, err := s.q.ListLists(ctx)
	if err != nil {
		return nil, err
	}
	titles, err := s.q.ListListTitles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.List, 0, len(rows))
	at := map[string]int{}
	for _, r := range rows {
		at[r.ID] = len(out)
		out = append(out, catalog.List{ID: r.ID, Kind: r.Kind, Decade: int(r.Decade), Genre: r.Genre, Made: time.Unix(r.Made, 0).UTC()})
	}
	for _, t := range titles {
		i, ok := at[t.ListID]
		if !ok {
			continue
		}
		out[i].Entries = append(out[i].Entries, catalog.ListEntry{
			IMDbID: t.ImdbID, Kind: t.Kind, Title: t.Title, Year: int(t.Year), Votes: int(t.Votes), Rating: t.Rating,
		})
	}
	return out, nil
}
