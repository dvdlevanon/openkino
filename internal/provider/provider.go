// Package provider defines the interfaces to outside sources of metadata,
// artwork, people and subtitles, a compile-time registry of implementations,
// and chains that try the configured providers in priority order, each the
// fallback for the one before.
//
// Implementations live in their own packages (provider/tmdb, …). They are
// registered by listing their Factory in one place in the code, never by
// init side effects or plugins: if it doesn't compile together, it doesn't
// run together.
package provider

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/store/state"
)

// Capabilities, as named under "providers:" in openkino.yaml.
const (
	CapMetadata  = "metadata"
	CapArtwork   = "artwork"
	CapPeople    = "people"
	CapSubtitles = "subtitles"
	CapLists     = "lists"
	CapCurated   = "curated"
	CapTrivia    = "trivia"
	CapBios      = "bios"
)

// Capabilities lists every capability in config order.
var Capabilities = []string{CapMetadata, CapArtwork, CapPeople, CapSubtitles, CapLists, CapCurated, CapTrivia, CapBios}

// Errors a provider returns; anything else is treated as unavailable too.
var (
	// ErrNotFound means the provider answered and has nothing for the request.
	ErrNotFound = errors.New("not found")
	// ErrUnavailable means the provider could not answer now (network,
	// server error, rate limit, bad credentials); a later run may succeed.
	ErrUnavailable = errors.New("unavailable")
	// ErrQuota means every account's daily quota is used up.
	ErrQuota = errors.New("daily quota used up")
	// ErrNoProviders means no provider is configured for a capability.
	ErrNoProviders = errors.New("no provider configured")
)

// Provider is what every implementation has.
type Provider interface {
	// Name is the provider's name in openkino.yaml.
	Name() string
}

// Query is a search for a title by name.
type Query struct {
	Title string
	Year  int    // 0 if unknown
	Kind  string // meta.KindMovie or meta.KindSeries; "" for either
}

// Candidate is a title a metadata provider offers for a query or a lookup.
type Candidate struct {
	Provider      string
	IDs           meta.IDs
	Kind          string // meta.KindMovie or meta.KindSeries
	Title         string // in the provider's default language
	OriginalTitle string
	Year          int
	Overview      string
	Popularity    float64 // provider-specific scale; only compared within one provider
}

// Title is everything a metadata provider knows about a movie or a series.
type Title struct {
	IDs              meta.IDs
	Kind             string
	OriginalTitle    string
	OriginalLanguage string
	Year             int
	RuntimeMin       int
	Text             map[string]meta.Text // by requested language, where available
	Genres           []meta.Genre
	Credits          []Credit
	Companies        []Company
	Seasons          []Season // series only
}

// Season is one season of a series and how many episodes it has.
type Season struct {
	Number   int
	Episodes int
}

// Episode is one episode of a series.
type Episode struct {
	IDs        meta.IDs // the episode's own ids
	Season     int
	Number     int
	Text       map[string]meta.Text
	RuntimeMin int
}

// Credit is a person's role in a title. The provider may not know the
// person's IMDb id; PeopleProvider.Person fills it in.
type Credit struct {
	Person    meta.IDs
	Name      string
	Role      string // meta.Role…
	Character string
	Order     int
}

// Person is what a people provider knows about someone.
type Person struct {
	IDs         meta.IDs
	Name        string
	AlsoKnownAs []string
	Bio         map[string]string // by requested language, where available
	Photo       *Image
}

// Company is a production company. Logo is set only by a people provider.
type Company struct {
	IDs  meta.IDs
	Name string
	Logo *Image
}

// Image is a picture a provider can fetch.
type Image struct {
	Provider string
	URL      string
	Width    int // 0 if unknown
	Height   int
	Language string // the language of its text; NoText for a picture without any
}

// NoText is the Language of a picture with no text on it (a textless
// poster), and its key in Artwork.Posters.
const NoText = "xx"

// Artwork is a title's or an episode's pictures; nil when there is none.
type Artwork struct {
	Poster   *Image // the best for the languages asked, in order
	Backdrop *Image
	Still    *Image // episodes only
	// Posters is the best poster in each language asked that has one, and
	// under NoText the best without text.
	Posters map[string]*Image
}

// ArtRef says whose artwork to fetch: a title, or one episode of a series
// (Season and Number set, IDs being the series').
type ArtRef struct {
	IDs    meta.IDs
	Kind   string
	Season int
	Number int // 0 for the title itself
}

// SubtitleQuery describes the video subtitles are wanted for. Providers use
// what they can, best first: the file hash, then ids, then the release name.
type SubtitleQuery struct {
	Languages   []string // ISO 639-1
	OSHash      string   // of the original source
	SizeBytes   int64    // of the original source
	IDs         meta.IDs // the movie's or the series'
	Season      int      // episodes only
	Number      int
	Title       string
	Year        int
	ReleaseName string
}

// SubtitleResult is one subtitle a provider offers.
type SubtitleResult struct {
	Provider    string
	ID          string // the provider's id, used as the candidate's source id
	Language    string
	ReleaseName string
	FileName    string
	FPS         float64
	Downloads   int
	HashMatch   bool // matched by the source file's hash
}

// MetadataProvider finds titles and describes them.
type MetadataProvider interface {
	Provider
	// Lookup finds a title by ids another source gave (an IMDb id, or the
	// provider's own). kind may be "" when unknown.
	Lookup(ctx context.Context, ids meta.IDs, kind string) (Candidate, error)
	// Search finds titles by name, best first; none is ErrNotFound.
	Search(ctx context.Context, q Query) ([]Candidate, error)
	// Title describes a title, with text in each of langs it has.
	Title(ctx context.Context, ids meta.IDs, kind string, langs []string) (Title, error)
	// Episode describes one episode of the series with ids.
	Episode(ctx context.Context, series meta.IDs, season, number int, langs []string) (Episode, error)
}

// ImageFetcher downloads images a provider returned.
type ImageFetcher interface {
	Provider
	// Fetch opens the image; the caller closes it.
	Fetch(ctx context.Context, img Image) (io.ReadCloser, error)
}

// ArtworkProvider finds posters, backdrops and episode stills.
type ArtworkProvider interface {
	ImageFetcher
	Artwork(ctx context.Context, ref ArtRef, langs []string) (Artwork, error)
}

// PeopleProvider describes people and companies.
type PeopleProvider interface {
	ImageFetcher
	Person(ctx context.Context, ids meta.IDs, langs []string) (Person, error)
	Company(ctx context.Context, ids meta.IDs) (Company, error)
}

// Film is one film in a person's filmography: what they did in it and how
// known it is.
type Film struct {
	IDs           meta.IDs // the provider's id; IMDb when it knows it
	Title         string
	OriginalTitle string
	Released      string   // YYYY-MM-DD; "" when not released or unknown
	Jobs          []string // meta.RoleDirector, RoleProducer, RoleActor
	Billing       int      // as an actor: 1 for the top-billed; 0 when not acting
	Votes         int
	Rating        float64 // 0-10
	Documentary   bool
}

// FilmographyProvider lists the films a person made. People providers
// that can implement it too; the people chain asks those.
type FilmographyProvider interface {
	Provider
	// Filmography lists the person's films as director, producer (not
	// executive) and actor; none is ErrNotFound.
	Filmography(ctx context.Context, person meta.IDs) ([]Film, error)
}

// Rated is a title with its rating, as an outside list source knows it.
type Rated struct {
	IMDb   string
	Kind   string // meta.KindMovie or meta.KindSeries
	Title  string
	Year   int
	Votes  int
	Rating float64  // 0-10
	Genres []string // IMDb's genre names: Horror, Sci-Fi
	Mini   bool     // a miniseries
}

// ListProvider gives the rated titles outside lists are made from.
type ListProvider interface {
	Provider
	// Rated lists every movie and series with at least minVotes votes.
	Rated(ctx context.Context, minVotes int) ([]Rated, error)
}

// Curated is a list people made (an award's winners, a collection), as
// IMDb ids in the list's own order.
type Curated struct {
	ID   string // oscar-best-picture, criterion
	IMDb []string
}

// CuratedProvider gives the curated lists it knows.
type CuratedProvider interface {
	Provider
	// Curated gives every list it knows; one it cannot get is left out.
	// Nothing at all is ErrNotFound or ErrUnavailable.
	Curated(ctx context.Context) ([]Curated, error)
}

// Fact kinds: what a title's fact says.
const (
	FactAward      = "award"       // an award it won (Value, Year)
	FactNominated  = "nominated"   // an award it was nominated for (Value, Year)
	FactBasedOn    = "based-on"    // the work it adapts
	FactFilmedIn   = "filmed-in"   // a filming location
	FactSetIn      = "set-in"      // where its story takes place
	FactFollows    = "follows"     // the film before it in its series
	FactFollowedBy = "followed-by" // the film after it
	FactBudget     = "budget"      // Amount in Currency
	FactBoxOffice  = "box-office"  // Amount in Currency, the largest figure known
)

// Fact is one thing known about a title, worded in one language.
type Fact struct {
	Kind     string
	Value    string  // a name in the language asked for (or English)
	Year     int     // an award's year; 0 if not known
	Amount   float64 // a budget or box office
	Currency string  // ISO 4217, e.g. USD
}

// Section is a part of an encyclopedia article: its heading, how deep
// (2 for a section, 3 for a subsection…) and its plain text.
type Section struct {
	Heading string
	Level   int
	Text    string
}

// Article is a title's encyclopedia article, in one language: its lead
// and the sections worth reading beside the film (not its plot or cast).
type Article struct {
	Title    string
	URL      string
	Lead     string
	Sections []Section
}

// Trivia is what is known about a title beyond its card, in one language.
type Trivia struct {
	Source  string // the provider that knew it
	Facts   []Fact
	Article *Article // nil when there is none in that language
}

// TriviaProvider gives facts and background about a title.
type TriviaProvider interface {
	Provider
	// Trivia gives what it knows about the title with this IMDb id in
	// each of languages, by language (a language it knows nothing in is
	// left out); a title it knows nothing about is ErrNotFound.
	Trivia(ctx context.Context, imdbID string, languages []string) (map[string]Trivia, error)
}

// Bio is a person's bio from an encyclopedia, and the page it is from.
type Bio struct {
	Text   string
	Source string // the page's URL
}

// BioProvider gives people's bios from an encyclopedia.
type BioProvider interface {
	Provider
	// Bios gives the bios it has in language of the people with these
	// IMDb ids (nm…), by id; those it has none of are left out. None at
	// all is an empty map, not an error.
	Bios(ctx context.Context, imdbIDs []string, language string) (map[string]Bio, error)
}

// SubtitleProvider searches and downloads subtitles.
type SubtitleProvider interface {
	Provider
	// SearchSubtitles finds subtitles in any of q.Languages; none is ErrNotFound.
	SearchSubtitles(ctx context.Context, q SubtitleQuery) ([]SubtitleResult, error)
	// DownloadSubtitle opens a subtitle file; the caller closes it.
	DownloadSubtitle(ctx context.Context, r SubtitleResult) (io.ReadCloser, error)
}

// DownloadChecker is a SubtitleProvider that can tell, without spending a
// download, whether one is left today: ErrQuota when none is, so a caller
// can skip searches that could not download anything.
type DownloadChecker interface {
	CanDownload(ctx context.Context) error
}

// Settings is a provider's block from provider_settings in openkino.yaml.
type Settings interface {
	// Decode decodes the settings into v, rejecting unknown keys.
	Decode(v any) error
}

// Deps is what a provider gets when it is created.
type Deps struct {
	Settings Settings
	HTTP     *http.Client
	Usage    state.AccountUsage // download counts, for providers with daily quotas
	Logger   *slog.Logger
}

// Factory creates one kind of provider.
type Factory struct {
	Name string
	// Caps are the capabilities the provider implements.
	Caps []string
	New  func(Deps) (Provider, error)
}
