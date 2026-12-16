// Package state defines the StateStore: everything people did (profiles,
// progress, subtitle choices and sync maps, audio choices, subtitle requests,
// OpenSubtitles account usage, searches of outside sources). It is never
// rebuilt. The SQLite implementation lives in state/sqlite.
package state

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound means no row has the requested key.
var ErrNotFound = errors.New("not found")

// Profile is one person (or the guest) watching.
type Profile struct {
	ID          int64
	Name        string
	Color       string
	Icon        string // an emoji shown on the colour; "" shows the initial
	KeepHistory bool   // false for the guest
	// MetadataLang is the language the profile sees titles, overviews, bios
	// and posters in; "" means the config's default.
	MetadataLang string
	// UILang is the language of the profile's interface; "" means the
	// config's default.
	UILang string
	// Theme is the profile's colour theme in the web UI; "" means the
	// theme of its colour.
	Theme string
	// UIZoom is how big the web UI is drawn, in percent (ZoomMin to
	// ZoomMax; 100 is normal).
	UIZoom int
	// Show is which titles the profile's lists show: "playable" (only
	// those a browser plays now) or "" (all).
	Show string
	// Keyboard is when the web UI's on-screen keyboard opens: "auto"
	// (whenever a text field gets focus) or "" (only from its button).
	Keyboard string
	// Mode is which openkino the profile sees: "advanced" (everything) or
	// "" (simple mode, the default).
	Mode string
	// HomeSeed orders the profile's home rows; a new one (the top bar's
	// shuffle) gives a new order.
	HomeSeed  int64
	Style     SubtitleStyle
	CreatedAt time.Time
}

// ZoomMin and ZoomMax bound a profile's UI zoom, in percent.
const (
	ZoomMin = 30
	ZoomMax = 400
)

// SubtitleStyle is how a profile wants subtitles drawn.
type SubtitleStyle struct {
	SizePercent int    // 50-300, 100 is the default size
	Color       string // CSS colour, e.g. #ffffff
	Outline     int    // outline width in px, 0-10
	Font        string
}

// Progress is how far a profile got in a video.
type Progress struct {
	ProfileID int64
	VideoID   string
	Position  time.Duration
	Duration  time.Duration
	Played    time.Duration // really played, in all, seeks left out
	Watched   bool
	UpdatedAt time.Time
}

// startedAfter is how long a video must really play before it counts as
// started, unless a tenth of it is less: a peek (checking the picture or
// the subtitles, jumping around) is not a start.
const startedAfter = 5 * time.Minute

// Started reports whether the profile really began the video, rather than
// opened it to look: watched, or played for five minutes or a tenth of it,
// whichever is less.
func (p Progress) Started() bool {
	if p.Watched {
		return true
	}
	need := min(startedAfter, p.Duration/10)
	return p.Position > 0 && p.Played > 0 && p.Played >= need
}

// Choice scopes.
const (
	ScopeVideo  = "video"
	ScopeSeries = "series" // the default for a series' episodes
)

// SubtitleChoice is the chosen subtitle for a video (or a series) in one language.
type SubtitleChoice struct {
	TargetID  string // video id, or series id for ScopeSeries
	Scope     string
	Language  string
	File      string // subs/<lang>.<source-id>.vtt, relative to the video folder
	Confirmed bool   // chosen by a person, not just suggested by subs pick
	UpdatedAt time.Time
}

// Anchor modes.
const (
	Hold  = "hold"  // the offset holds until the next anchor (a jump: a different cut)
	Slide = "slide" // the offset slides linearly to the next anchor's (drift)
)

// Anchor is one point of a subtitle sync map: at At, in the subtitle
// file's own timeline (before shifting), cues move by Offset. Mode says what
// happens between this anchor and the next. internal/syncmap applies it.
type Anchor struct {
	At     time.Duration
	Offset time.Duration
	Mode   string
}

// Subtitle request statuses.
const (
	RequestQueued  = "queued"
	RequestRunning = "running"
	RequestDone    = "done"
	RequestFailed  = "failed"
)

// SubtitleRequest is a "find more" request from the UI.
type SubtitleRequest struct {
	ID          int64
	VideoID     string
	Language    string
	Status      string
	Message     string
	RequestedAt time.Time
	UpdatedAt   time.Time
}

// Lookup kinds: what was searched for, in a language.
const (
	LookupSubtitles  = "subtitles"   // subtitles for a video
	LookupText       = "text"        // a title's or an episode's title, overview and tagline
	LookupBio        = "bio"         // a person's bio
	LookupPoster     = "poster"      // a title's poster in a language (or none: xx)
	LookupCard       = "card"        // a missing title (Shelves) by its IMDb id
	LookupTrivia     = "trivia"      // a title's facts and article
	LookupArticleBio = "bio-article" // a person's bio from an encyclopedia article (apart from the people provider's)
)

// Lookup is the last search for something in one language.
type Lookup struct {
	ItemID   string // video, title or person id
	Kind     string
	Language string
	Found    bool // the search found something
	At       time.Time
}

// Profiles reads and changes profiles.
type Profiles interface {
	Profiles(ctx context.Context) ([]Profile, error)
	Profile(ctx context.Context, id int64) (Profile, error)
	// CreateProfile adds a profile with the default subtitle style.
	CreateProfile(ctx context.Context, name, color, icon string, keepHistory bool) (Profile, error)
	// UpdateProfile changes a profile's name, colour and icon.
	UpdateProfile(ctx context.Context, id int64, name, color, icon string) error
	SetSubtitleStyle(ctx context.Context, profileID int64, s SubtitleStyle) error
	// SetMetadataLang sets the profile's metadata language; "" is the default.
	SetMetadataLang(ctx context.Context, id int64, language string) error
	// SetUILang sets the profile's interface language; "" is the default.
	SetUILang(ctx context.Context, id int64, language string) error
	// SetTheme sets the profile's colour theme; "" is its colour's.
	SetTheme(ctx context.Context, id int64, theme string) error
	// SetUIZoom sets how big the profile's web UI is, in percent.
	SetUIZoom(ctx context.Context, id int64, percent int) error
	// SetShow sets which titles the profile's lists show; "" is all.
	SetShow(ctx context.Context, id int64, show string) error
	// SetKeyboard sets when the profile's on-screen keyboard opens; "" is
	// only from its button.
	SetKeyboard(ctx context.Context, id int64, keyboard string) error
	// SetMode sets which openkino the profile sees; "" is simple mode.
	SetMode(ctx context.Context, id int64, mode string) error
	// SetHomeSeed sets the seed that orders the profile's home rows.
	SetHomeSeed(ctx context.Context, id int64, seed int64) error
}

// Watching records progress and history.
type Watching interface {
	Progress(ctx context.Context, profileID int64, videoID string) (Progress, error)
	SaveProgress(ctx context.Context, p Progress) error
	SetWatched(ctx context.Context, profileID int64, videoID string, watched bool) error
	// ClearPosition forgets where the profile is in a video and how long it
	// played it (it leaves Continue watching); watched stays as it was.
	ClearPosition(ctx context.Context, profileID int64, videoID string) error
	// History returns a profile's progress, most recent first.
	History(ctx context.Context, profileID int64, limit int) ([]Progress, error)
	AudioChoice(ctx context.Context, profileID int64, videoID string) (int, error)
	SetAudioChoice(ctx context.Context, profileID int64, videoID string, track int) error
}

// Subtitles records subtitle choices, sync maps and requests.
type Subtitles interface {
	SubtitleChoices(ctx context.Context, targetID string) ([]SubtitleChoice, error)
	// ConfirmSubtitle records a person's choice.
	ConfirmSubtitle(ctx context.Context, c SubtitleChoice) error
	// SuggestSubtitle records subs pick's choice unless a person already
	// confirmed one; it reports whether it was recorded.
	SuggestSubtitle(ctx context.Context, c SubtitleChoice) (bool, error)
	// SyncMap returns the anchors for a video's subtitle file, in time order.
	SyncMap(ctx context.Context, videoID, file string) ([]Anchor, error)
	// SetSyncMap replaces the anchors; none clears the map.
	SetSyncMap(ctx context.Context, videoID, file string, anchors []Anchor) error
	AddSubtitleRequest(ctx context.Context, videoID, language string) (SubtitleRequest, error)
	SubtitleRequests(ctx context.Context, status string) ([]SubtitleRequest, error)
	UpdateSubtitleRequest(ctx context.Context, id int64, status, message string) error
}

// AccountUsage counts OpenSubtitles downloads per account per UTC day.
type AccountUsage interface {
	// ReserveDownload counts one download for account today unless it has
	// reached dailyLimit; it reports whether the download may go ahead.
	// It is atomic across processes.
	ReserveDownload(ctx context.Context, account string, dailyLimit int) (bool, error)
	// UsageToday returns downloads used today, by account.
	UsageToday(ctx context.Context) (map[string]int, error)
}

// Lookups records searches of outside sources.
type Lookups interface {
	// RecordLookup records a search, replacing the last one for its item,
	// kind and language.
	RecordLookup(ctx context.Context, l Lookup) error
	// LastLookup returns the last search; ErrNotFound if there was none.
	LastLookup(ctx context.Context, itemID, kind, language string) (Lookup, error)
}

// EncodeQueue keeps the order people gave the encode queue.
type EncodeQueue interface {
	// EncodeOrder returns the ordered video ids, first to encode first.
	EncodeOrder(ctx context.Context) ([]string, error)
	// SetEncodeOrder replaces the order.
	SetEncodeOrder(ctx context.Context, videoIDs []string) error
}

// Forgetting drops what state.db keeps about a video that left the
// library to be ingested again (redo).
type Forgetting interface {
	// ForgetVideo deletes the video's progress, choices, sync maps,
	// subtitle requests, lookups and encode queue place.
	ForgetVideo(ctx context.Context, videoID string) error
}

// Journeys records which journeys a profile started, and when.
type Journeys interface {
	// StartJourney starts a journey for the profile now, or starts it
	// again; it returns the start time.
	StartJourney(ctx context.Context, profileID int64, journeyID string) (time.Time, error)
	// LeaveJourney forgets it; leaving one never started is no error.
	LeaveJourney(ctx context.Context, profileID int64, journeyID string) error
	// JourneyRuns are the profile's journeys and when each was started.
	JourneyRuns(ctx context.Context, profileID int64) (map[string]time.Time, error)
}

// Unwanted keeps the titles the house said it does not want, for Shelves.
type Unwanted interface {
	// SetUnwanted marks a title unwanted (again is no error).
	SetUnwanted(ctx context.Context, titleID string) error
	// WantAgain takes the mark back; a title not marked is no error.
	WantAgain(ctx context.Context, titleID string) error
	// UnwantedTitles are the marked titles and when each was marked.
	UnwantedTitles(ctx context.Context) (map[string]time.Time, error)
}

// Rating is a profile's rating of a movie, a series or an episode.
type Rating struct {
	ItemID string // title id, or episode id (tt…-s01e04)
	Rating int    // 1 to 10
	At     time.Time
}

// Ratings keeps what each profile thought of what it watched.
type Ratings interface {
	// SetRating rates an item 1 to 10, replacing an earlier rating.
	SetRating(ctx context.Context, profileID int64, itemID string, rating int) error
	// ClearRating takes a rating back; none is no error.
	ClearRating(ctx context.Context, profileID int64, itemID string) error
	// Ratings are the profile's ratings, by item id.
	Ratings(ctx context.Context, profileID int64) (map[string]Rating, error)
}

// LaterItem is a title on a profile's Watch later list.
type LaterItem struct {
	TitleID string // a movie or a series
	At      time.Time
}

// WatchLater keeps each profile's list of titles it means to watch.
type WatchLater interface {
	// AddLater puts a title on the list; one already there keeps its time.
	AddLater(ctx context.Context, profileID int64, titleID string) error
	// RemoveLater takes a title off the list; one not there is no error.
	RemoveLater(ctx context.Context, profileID int64, titleID string) error
	// Later is the profile's list, the latest added first.
	Later(ctx context.Context, profileID int64) ([]LaterItem, error)
}

// ProgrammeRow is a row of the simple mode's programme. It is on from its
// day until the next one of its place starts.
type ProgrammeRow struct {
	From   time.Time // a day, at 00:00 UTC
	Place  int
	Theme  string
	Name   map[string]string // by interface language
	Line   map[string]string
	Titles []string // title ids, in order
}

// Programme keeps the simple mode's programme, for the whole house.
type Programme interface {
	// Programme is every row, past and to come, by start and place.
	Programme(ctx context.Context) ([]ProgrammeRow, error)
	// PlanProgramme replaces the rows that start after a day; the others
	// stay as they are.
	PlanProgramme(ctx context.Context, after time.Time, rows []ProgrammeRow) error
	// SetNotForUs keeps a title out of the programme for good (again is no
	// error), or lets it back in.
	SetNotForUs(ctx context.Context, titleID string, out bool) error
	// NotForUs are the titles kept out.
	NotForUs(ctx context.Context) (map[string]bool, error)
}

// Store is the StateStore.
type Store interface {
	Profiles
	Watching
	Ratings
	WatchLater
	Journeys
	Unwanted
	Subtitles
	AccountUsage
	Lookups
	EncodeQueue
	Programme
	Forgetting
	Close() error
}
