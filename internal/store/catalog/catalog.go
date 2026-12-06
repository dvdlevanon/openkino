// Package catalog defines the CatalogStore: everything known about the
// library, derived from library/, people/ and companies/ and rebuildable at
// any time. The SQLite implementation lives in catalog/sqlite.
package catalog

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound means no row has the requested id.
var ErrNotFound = errors.New("not found")

// Title kinds.
const (
	KindMovie  = "movie"
	KindSeries = "series"
)

// Credit roles.
const (
	RoleActor    = "actor"
	RoleDirector = "director"
	RoleProducer = "producer"
	RoleWriter   = "writer"
)

// Subtitle sources.
const (
	SourceEmbedded      = "embedded"
	SourceLoose         = "loose"
	SourceOpenSubtitles = "opensubtitles"
)

// Dynamic ranges.
const (
	SDR   = "sdr"
	HDR10 = "hdr10"
	HLG   = "hlg"
)

// Search hit kinds.
const (
	HitTitle   = "title"
	HitPerson  = "person"
	HitCompany = "company"
)

// Title is a movie or a series with everything that belongs to it. Zero
// values mean unknown (Year, RuntimeMin, TMDBID) or none (Poster, Backdrop).
type Title struct {
	ID            string
	Kind          string
	Slug          string
	Title         string
	OriginalTitle string
	Year          int
	RuntimeMin    int
	Overview      string
	Folder        string // relative to the drive root
	AddedAt       time.Time
	Poster        string // file name in Folder
	Backdrop      string
	TMDBID        int64
	// AltTitles are its titles in other languages, for search only.
	AltTitles []string
	// Langs are its title, overview and poster in each metadata language,
	// and under NoText its poster without text. Title, Overview and Poster
	// above are the default language's.
	Langs map[string]Local

	Genres    []Genre
	Companies []Company // ID only is needed to write; reads fill Name and Logo
	Credits   []Credit
	Episodes  []Episode // series only
	Videos    []Video   // the movie's video, or one per episode
	// Trivia is written with the title, by language; Title and the
	// lists leave it out (read it with Trivia).
	Trivia map[string]Trivia
}

// Trivia is a title's facts and encyclopedia article in one language.
type Trivia struct {
	Source  string   `json:"source"`
	Facts   []Fact   `json:"facts,omitempty"`
	Article *Article `json:"article,omitempty"`
}

// Fact is one thing known about a title: an award, a place, money.
type Fact struct {
	Kind     string  `json:"kind"`
	Value    string  `json:"value,omitempty"`
	Year     int     `json:"year,omitempty"`
	Amount   float64 `json:"amount,omitempty"`
	Currency string  `json:"currency,omitempty"`
}

// Article is a title's encyclopedia article: its lead and sections.
type Article struct {
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Lead     string    `json:"lead,omitempty"`
	Sections []Section `json:"sections,omitempty"`
}

// Section is one part of an Article.
type Section struct {
	Heading string `json:"heading"`
	Level   int    `json:"level"`
	Text    string `json:"text,omitempty"`
}

// Episode is one episode of a series.
type Episode struct {
	ID         string // <series id>-s01e04
	Season     int
	Number     int
	Title      string
	Overview   string
	RuntimeMin int
	Folder     string
	Still      string
	IMDbID     string // the episode's own IMDb id, informational only
	TMDBID     int64
	Langs      map[string]Local // title and overview by language
}

// Local is a title's or an episode's text, and a title's poster, in one
// language.
type Local struct {
	Title    string
	Overview string
	Poster   string // file name in the title's folder
}

// NoText is the Langs key of a poster without text.
const NoText = "xx"

// Video is one playable file. Its ID is the movie's or the episode's ID.
type Video struct {
	ID          string
	EpisodeID   string // "" for a movie
	File        string // relative to the drive root
	Duration    time.Duration
	Width       int
	Height      int
	HDR         string
	SizeBytes   int64
	Container   string  // "mp4", "matroska", …
	Codec       string  // the video stream's: "av1", "h264", …
	BitDepth    int     // 0 if unknown
	FPS         float64 // 0 if unknown
	SourceName  string  // the file name it came with
	SourceSize  int64   // the source's size as it came; 0 if unknown
	Color       Color
	AudioTracks []AudioTrack
	Subtitles   []Subtitle
}

// AudioTrack is one audio stream of a video.
type AudioTrack struct {
	Index      int
	Language   string // ISO 639-1, "" if unknown
	Label      string
	Channels   int
	Codec      string // "aac", "ac3", …
	Layout     string // "5.1(side)", "stereo"; "" if unknown
	SampleRate int    // Hz; 0 if unknown
	BitRate    int    // bits per second; 0 if unknown
}

// Color is how a video stream encodes colour and brightness, in ffprobe's
// names ("" or 0 when not known).
type Color struct {
	Profile     string // the codec's profile: "High", "Main 10"
	PixFmt      string // "yuv420p10le"
	Chroma      string // "4:2:0"
	Primaries   string // "bt709", "bt2020"
	Transfer    string // "bt709", "smpte2084", "arib-std-b67"
	Matrix      string // "bt709", "bt2020nc"
	Range       string // "tv" (limited) or "pc" (full)
	MasterMax   float64
	MasterMin   float64 // the mastering display's luminance, in nits
	MaxCLL      int
	MaxFALL     int // content light levels, in nits
	DolbyVision int // the source's Dolby Vision profile, 0 if none
}

// Subtitle is one subtitle candidate of a video.
type Subtitle struct {
	File     string // subs/<lang>.<source-id>.vtt, relative to the video's folder
	Language string
	Source   string
	SourceID string
	Score    float64
}

// Genre is a genre; its ID is the slug of its English name.
type Genre struct {
	ID   string
	Name string
}

// Credit is one person's role in a title. Name is filled on reads.
type Credit struct {
	PersonID     string
	Name         string
	Role         string
	Character    string
	BillingOrder int
}

// Person is someone in the credits.
type Person struct {
	ID   string
	Name string
	Bio  string            // in the default language
	Bios map[string]string // by language
	// BioSources are where bios come from, by language: an encyclopedia
	// article's link; none for the people provider's own.
	BioSources map[string]string
	Photo      string // file name in people/<id>/
	TMDBID     int64
}

// Company is a production company.
type Company struct {
	ID   string
	Name string
	Logo string // file name in companies/<id>/
}

// SearchHit is one search result.
type SearchHit struct {
	Kind string
	ID   string
	Name string
}

// FilmCredit is one job a person had in a film of their filmography.
type FilmCredit struct {
	PersonID string
	TMDBID   int64
	Job      string // RoleDirector, RoleProducer, RoleActor
	Billing  int    // as an actor: 1 for the top-billed
}

// OutsideTitle is a film a filmography names, in the library or not; with
// a card (CardID, its folder in missing/) when a shelf lacks it.
type OutsideTitle struct {
	TMDBID        int64
	IMDbID        string
	Kind          string
	Title         string
	OriginalTitle string
	Released      string // YYYY-MM-DD
	Year          int
	Votes         int
	Rating        float64
	Documentary   bool
	CardID        string
	Overview      string
	RuntimeMin    int
	Poster        string           // file in missing/<CardID>/
	Langs         map[string]Local // title and overview per language
}

// List is an outside list, its titles best first.
type List struct {
	ID      string
	Kind    string // top, series, decade, genre, miniseries, or a curated list's id
	Decade  int
	Genre   string // a genre's list: the genre's id
	Made    time.Time
	Entries []ListEntry
}

// ListEntry is one title of a list.
type ListEntry struct {
	IMDbID string
	Kind   string
	Title  string
	Year   int
	Votes  int
	Rating float64
}

// Reader reads the catalog.
type Reader interface {
	// Title returns a title with everything that belongs to it, but its
	// trivia.
	Title(ctx context.Context, id string) (Title, error)
	// Trivia is a title's trivia, by language; none is an empty map.
	Trivia(ctx context.Context, titleID string) (map[string]Trivia, error)
	Person(ctx context.Context, id string) (Person, error)
	Company(ctx context.Context, id string) (Company, error)
	// ResolveID returns the catalog id for id: id itself if a title has it,
	// or the ok- id an IMDb id was mapped to.
	ResolveID(ctx context.Context, id string) (string, error)
	// Search finds titles, people and companies whose names start with the
	// words in query, best matches first.
	Search(ctx context.Context, query string, limit int) ([]SearchHit, error)
	// TitleIDs lists every title's id; People and Companies list them all.
	TitleIDs(ctx context.Context) ([]string, error)
	People(ctx context.Context) ([]Person, error)
	Companies(ctx context.Context) ([]Company, error)
	// FilmCredits and OutsideTitles list the filmographies, for Shelves.
	FilmCredits(ctx context.Context) ([]FilmCredit, error)
	OutsideTitles(ctx context.Context) ([]OutsideTitle, error)
	// Lists are the outside lists.
	Lists(ctx context.Context) ([]List, error)
}

// Writer changes the catalog. People, companies and genres are shared, so
// write people and companies before the titles that credit them.
type Writer interface {
	PutPerson(ctx context.Context, p Person) error
	PutCompany(ctx context.Context, c Company) error
	// PutTitle replaces everything about t.ID atomically.
	PutTitle(ctx context.Context, t Title) error
	DeleteTitle(ctx context.Context, id string) error
	// PutSubtitles replaces a video's subtitle candidates.
	PutSubtitles(ctx context.Context, videoID string, subs []Subtitle) error
	// PutIDMapping records that an IMDb id turned up for an ok- id.
	PutIDMapping(ctx context.Context, okID, imdbID string) error
	// PutFilmography adds a person's film credits; PutOutsideTitle adds
	// or replaces a film they name.
	PutFilmography(ctx context.Context, credits []FilmCredit) error
	PutOutsideTitle(ctx context.Context, t OutsideTitle) error
	// PutList adds an outside list.
	PutList(ctx context.Context, l List) error
}

// Store is the CatalogStore.
type Store interface {
	Reader
	Writer
	Close() error
}
