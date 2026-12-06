// Package meta reads, writes and validates meta.json, the self-contained
// description of one library folder: a movie, a series, an episode, a person
// or a company. The library can be rebuilt from these files alone.
//
// Every file starts with "schema" (the format version) and "kind". Files
// from a newer openkino are refused rather than half-read; unknown fields are
// errors, so a typo never silently drops data. Optional fields are left out
// when empty. Times are UTC.
package meta

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Version is the meta.json format this build writes and the newest it reads.
const Version = 1

// FileName is the name of the file in every library folder.
const FileName = "meta.json"

// Kinds.
const (
	KindMovie   = "movie"
	KindSeries  = "series"
	KindEpisode = "episode"
	KindPerson  = "person"
	KindCompany = "company"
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

// Doc is one meta.json document: *Movie, *Series, *Episode, *Person or *Company.
type Doc interface {
	header() *Header
	kind() string
	validate(v *validator)
	complete(v *validator)
}

// Header starts every document. Marshal fills it in.
type Header struct {
	Schema int    `json:"schema"`
	Kind   string `json:"kind"`
}

func (h *Header) header() *Header { return h }

// IDs are the ids other sources know a thing by. IMDb is set on an ok- item
// when its IMDb id turned up later; the item keeps its ok- id.
type IDs struct {
	IMDb string `json:"imdb,omitempty"`
	TMDB int64  `json:"tmdb,omitempty"`
}

// Text is the translatable text of a title or an episode, in one language.
type Text struct {
	Title    string `json:"title,omitempty"`
	Overview string `json:"overview,omitempty"`
	Tagline  string `json:"tagline,omitempty"`
}

// Genre is a genre; ID is the slug of its English name.
type Genre struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Credit is one person's role in a title. Name is kept so the folder stays
// readable alone.
type Credit struct {
	Person    string `json:"person"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Character string `json:"character,omitempty"`
	Order     int    `json:"order"`
}

// CompanyRef points to a company in companies/.
type CompanyRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TitleInfo is what movies and series share.
type TitleInfo struct {
	ID               string          `json:"id"`
	IDs              IDs             `json:"ids,omitzero"`
	Slug             string          `json:"slug,omitempty"`
	OriginalTitle    string          `json:"original_title,omitempty"`
	OriginalLanguage string          `json:"original_language,omitempty"`
	Year             int             `json:"year,omitempty"`
	RuntimeMin       int             `json:"runtime_min,omitempty"`
	Text             map[string]Text `json:"text,omitempty"` // by ISO 639-1 language
	Genres           []Genre         `json:"genres,omitempty"`
	Credits          []Credit        `json:"credits,omitempty"`
	Companies        []CompanyRef    `json:"companies,omitempty"`
	Poster           string          `json:"poster,omitempty"` // file name in the folder
	// Posters are the posters in each metadata language (and under NoText
	// the one without text), by language; a file may be Poster itself.
	Posters  map[string]string `json:"posters,omitempty"`
	Backdrop string            `json:"backdrop,omitempty"`
	AddedAt  time.Time         `json:"added_at,omitzero"`
	// Trivia is what is known beyond the card (facts, the encyclopedia
	// article), by metadata language.
	Trivia map[string]Trivia `json:"trivia,omitempty"`
}

// Trivia is a title's facts and article in one language, and where they
// came from.
type Trivia struct {
	Source  string   `json:"source"` // the provider
	Facts   []Fact   `json:"facts,omitempty"`
	Article *Article `json:"article,omitempty"`
}

// Fact is one thing known about a title (see provider.Fact for the kinds).
type Fact struct {
	Kind     string  `json:"kind"`
	Value    string  `json:"value,omitempty"`
	Year     int     `json:"year,omitempty"`
	Amount   float64 `json:"amount,omitempty"`
	Currency string  `json:"currency,omitempty"`
}

// Article is a title's encyclopedia article: its lead and the sections
// kept, as plain text.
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

// Movie is library/movies/<slug>/meta.json.
type Movie struct {
	Header
	TitleInfo
	Video *Video `json:"video,omitempty"`
}

// Series is library/series/<slug>/meta.json. Its episodes have their own
// files in s01/e01/.
type Series struct {
	Header
	TitleInfo
}

// Episode is library/series/<slug>/sNN/eNN/meta.json.
type Episode struct {
	Header
	ID         string          `json:"id"` // <series id>-s01e04
	SeriesID   string          `json:"series_id"`
	Season     int             `json:"season"`
	Number     int             `json:"number"`
	IDs        IDs             `json:"ids,omitzero"` // the episode's own IMDb id is informational only
	Text       map[string]Text `json:"text,omitempty"`
	RuntimeMin int             `json:"runtime_min,omitempty"`
	Still      string          `json:"still,omitempty"`
	AddedAt    time.Time       `json:"added_at,omitzero"`
	Video      *Video          `json:"video,omitempty"`
}

// Person is people/<id>/meta.json.
type Person struct {
	Header
	ID          string            `json:"id"`
	IDs         IDs               `json:"ids,omitzero"`
	Name        string            `json:"name"`
	AlsoKnownAs []string          `json:"also_known_as,omitempty"`
	Bio         map[string]string `json:"bio,omitempty"`        // by language
	BioSource   map[string]string `json:"bio_source,omitempty"` // by language: the article a bio is from (none: the people provider's)
	Photo       string            `json:"photo,omitempty"`
}

// Company is companies/<id>/meta.json.
type Company struct {
	Header
	ID   string `json:"id"`
	IDs  IDs    `json:"ids,omitzero"`
	Name string `json:"name"`
	Logo string `json:"logo,omitempty"`
}

// Video is the playable file of a movie or an episode.
type Video struct {
	File      string     `json:"file"` // in the folder: video.mp4, or video.<ext> (the source as it came) until encoded
	Source    *Source    `json:"source,omitempty"`
	Probe     *Probe     `json:"probe,omitempty"`
	Subtitles []Subtitle `json:"subtitles,omitempty"`
	// Chapters are the source's chapters (named points in the film), kept
	// here because the library's MP4 carries none.
	Chapters []Chapter `json:"chapters,omitempty"`
}

// Chapter is a named stretch of a video.
type Chapter struct {
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
	Title   string `json:"title,omitempty"`
}

// Source is the file the video was made from, as it arrived in raw/.
type Source struct {
	FileName    string `json:"file_name"`
	ReleaseName string `json:"release_name,omitempty"`
	SizeBytes   int64  `json:"size_bytes"`
	// OSHash is the OpenSubtitles hash of the source, computed before any
	// re-encode, so subtitle searches can still match it later.
	OSHash string `json:"oshash,omitempty"`
}

// Probe describes the video file in the folder.
type Probe struct {
	Container  string        `json:"container"`
	DurationMS int64         `json:"duration_ms"`
	SizeBytes  int64         `json:"size_bytes"`
	Video      VideoStream   `json:"video"`
	Audio      []AudioStream `json:"audio,omitempty"`
}

// VideoStream is the video stream of a file.
type VideoStream struct {
	Codec    string  `json:"codec"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	BitDepth int     `json:"bit_depth,omitempty"`
	HDR      string  `json:"hdr"`
	FPS      float64 `json:"fps,omitempty"`
	// What the technical details show; empty in files probed before they
	// were kept (refresh fills them in).
	Profile        string `json:"profile,omitempty"`         // "High", "Main 10"
	PixFmt         string `json:"pix_fmt,omitempty"`         // "yuv420p10le"
	Chroma         string `json:"chroma,omitempty"`          // "4:2:0"
	ColorPrimaries string `json:"color_primaries,omitempty"` // ffprobe's names: "bt709", "bt2020"
	ColorTransfer  string `json:"color_transfer,omitempty"`  // "bt709", "smpte2084", "arib-std-b67"
	ColorSpace     string `json:"color_space,omitempty"`     // the matrix: "bt709", "bt2020nc"
	ColorRange     string `json:"color_range,omitempty"`     // "tv" (limited) or "pc" (full)
	// HDR10 static metadata: the mastering display's luminance and the
	// content light levels, in nits.
	MasteringMaxNits float64 `json:"mastering_max_nits,omitempty"`
	MasteringMinNits float64 `json:"mastering_min_nits,omitempty"`
	MaxCLL           int     `json:"max_cll,omitempty"`
	MaxFALL          int     `json:"max_fall,omitempty"`
	DolbyVision      int     `json:"dolby_vision,omitempty"` // the source's Dolby Vision profile, 0 if none
}

// AudioStream is one audio stream of a file.
type AudioStream struct {
	Index      int    `json:"index"` // order among the file's audio streams
	Codec      string `json:"codec"`
	Language   string `json:"language,omitempty"` // ISO 639-1
	Label      string `json:"label,omitempty"`
	Channels   int    `json:"channels"`
	Layout     string `json:"layout,omitempty"`      // ffprobe's: "5.1(side)", "stereo"
	SampleRate int    `json:"sample_rate,omitempty"` // Hz
	BitRate    int    `json:"bit_rate,omitempty"`    // bits per second
}

// Subtitle is one subtitle candidate, with what the scorer needs and what it
// decided.
type Subtitle struct {
	File        string  `json:"file"` // SubtitleFile(Language, Source, SourceID)
	Language    string  `json:"language"`
	Source      string  `json:"source"`
	SourceID    string  `json:"source_id"`
	ReleaseName string  `json:"release_name,omitempty"`
	FPS         float64 `json:"fps,omitempty"`
	Downloads   int     `json:"downloads,omitempty"`
	HashMatch   bool    `json:"hash_match,omitempty"`
	Score       float64 `json:"score,omitempty"`
	Reason      string  `json:"reason,omitempty"`
}

// NoText is the key, in TitleInfo.Posters, of a poster with no text on it.
const NoText = "xx"

// PosterFile is the file name of a poster in a language (or NoText).
func PosterFile(language string) string { return "poster." + language + ".jpg" }

// VideoExts are the video file extensions openkino takes in raw/, and that
// a library video waiting for its encode may have.
var VideoExts = []string{".mkv", ".mp4", ".m4v", ".avi", ".mov", ".ts", ".m2ts", ".mts", ".wmv", ".mpg", ".mpeg", ".webm", ".flv"}

// SubtitleFile is where a candidate lives, relative to the video's folder:
// subs/<lang>.<source>-<source id>.vtt.
func SubtitleFile(language, source, sourceID string) string {
	return "subs/" + language + "." + source + "-" + sourceID + ".vtt"
}

// PickText returns the text in the first of langs that has each field,
// falling back to any other language (in code order) for fields still empty.
func PickText(texts map[string]Text, langs []string) Text {
	var t Text
	for _, l := range pickOrder(texts, langs) {
		x := texts[l]
		t.Title = first(t.Title, x.Title)
		t.Overview = first(t.Overview, x.Overview)
		t.Tagline = first(t.Tagline, x.Tagline)
	}
	return t
}

// PickString returns the value for the first of langs that has one, else any
// other non-empty value (in code order).
func PickString(values map[string]string, langs []string) string {
	for _, l := range pickOrder(values, langs) {
		if values[l] != "" {
			return values[l]
		}
	}
	return ""
}

func pickOrder[V any](m map[string]V, langs []string) []string {
	order := slices.Clone(langs)
	for _, l := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(order, l) {
			order = append(order, l)
		}
	}
	return order
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (*Movie) kind() string   { return KindMovie }
func (*Series) kind() string  { return KindSeries }
func (*Episode) kind() string { return KindEpisode }
func (*Person) kind() string  { return KindPerson }
func (*Company) kind() string { return KindCompany }

func newDoc(kind string) Doc {
	switch kind {
	case KindMovie:
		return &Movie{}
	case KindSeries:
		return &Series{}
	case KindEpisode:
		return &Episode{}
	case KindPerson:
		return &Person{}
	case KindCompany:
		return &Company{}
	}
	return nil
}

// Slug turns a name into lower-case ASCII letters and digits joined by single
// dashes ("Action & Adventure" → "action-adventure"). Other characters,
// including accented and non-Latin letters, act as separators.
func Slug(s string) string {
	var b []byte
	dash := false
	for _, r := range strings.ToLower(s) {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			if dash && len(b) > 0 {
				b = append(b, '-')
			}
			b = append(b, byte(r))
			dash = false
			continue
		}
		dash = true
	}
	return string(b)
}
