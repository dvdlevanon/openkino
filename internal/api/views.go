package api

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/tool/imgresize"
)

// Image kinds in /img/{kind}/{id}/{name}.
const (
	imgTitle   = "title"
	imgEpisode = "episode"
	imgPerson  = "person"
	imgCompany = "company"
)

// imageView is a picture: the original and each resized copy, by width.
type imageView map[string]string

func picture(kind, id, file, sizeKind string) imageView {
	if file == "" {
		return nil
	}
	name := strings.TrimSuffix(file, path.Ext(file))
	ext := path.Ext(file)
	if ext != ".png" {
		ext = ".jpg"
	}
	v := imageView{"original": imgURL(kind, id, file)}
	for _, w := range imgresize.Widths[sizeKind] {
		v[fmt.Sprint(w)] = imgURL(kind, id, fmt.Sprintf("%s-%d%s", name, w, ext))
	}
	return v
}

func imgURL(kind, id, name string) string {
	return "/img/" + kind + "/" + url.PathEscape(id) + "/" + url.PathEscape(name)
}

// progressView is a profile's progress in one video.
type progressView struct {
	PositionMS int64     `json:"position_ms"`
	DurationMS int64     `json:"duration_ms"`
	Watched    bool      `json:"watched"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func progressOf(p state.Progress) *progressView {
	return &progressView{PositionMS: p.Position.Milliseconds(), DurationMS: p.Duration.Milliseconds(), Watched: p.Watched, UpdatedAt: p.UpdatedAt}
}

// titleSummary is a title in a list.
type titleSummary struct {
	ID         string        `json:"id"`
	Kind       string        `json:"kind"`
	Title      string        `json:"title"`
	Year       int           `json:"year,omitempty"`
	RuntimeMin int           `json:"runtime_min,omitempty"`
	Genres     []string      `json:"genres,omitempty"`
	Poster     imageView     `json:"poster,omitempty"`
	Backdrop   imageView     `json:"backdrop,omitempty"`
	AddedAt    time.Time     `json:"added_at"`
	Watched    bool          `json:"watched"`
	Progress   *progressView `json:"progress,omitempty"`  // a movie's, or the series' latest episode
	MyRating   int           `json:"my_rating,omitempty"` // the profile's, 1 to 10 (a series' as a whole)
	Later      bool          `json:"later,omitempty"`     // on the profile's Watch later list
}

func summary(t *catalog.Title, w *watching) titleSummary {
	s := titleSummary{
		ID: t.ID, Kind: t.Kind, Title: t.Title, Year: t.Year, RuntimeMin: t.RuntimeMin, AddedAt: t.AddedAt,
		Poster:   picture(imgTitle, t.ID, t.Poster, "poster"),
		Backdrop: picture(imgTitle, t.ID, t.Backdrop, "backdrop"),
	}
	for _, g := range t.Genres {
		s.Genres = append(s.Genres, g.Name)
	}
	s.Watched = w.titleWatched(t)
	s.MyRating = w.rating(t.ID)
	s.Later = w != nil && w.later[t.ID]
	if p, ok := w.latest(t); ok {
		s.Progress = progressOf(p)
	}
	return s
}

func summaries(ts []*catalog.Title, w *watching) []titleSummary {
	out := make([]titleSummary, 0, len(ts))
	for _, t := range ts {
		out = append(out, summary(t, w))
	}
	return out
}

// watching is a profile's progress, by video id, its ratings, by title or
// episode id, and its Watch later list.
type watching struct {
	byVideo  map[string]state.Progress
	rated    map[string]int
	later    map[string]bool
	laterIDs []string // the latest added first
}

// rating is the profile's rating of a title or an episode; 0 for none.
func (w *watching) rating(id string) int {
	if w == nil {
		return 0
	}
	return w.rated[id]
}

func (w *watching) titleWatched(t *catalog.Title) bool {
	if w == nil || len(t.Videos) == 0 {
		return false
	}
	for _, v := range t.Videos {
		if !w.byVideo[v.ID].Watched {
			return false
		}
	}
	return true
}

func (w *watching) inProgress(t *catalog.Title) bool {
	if w == nil {
		return false
	}
	for _, v := range t.Videos {
		if p, ok := w.byVideo[v.ID]; ok && (p.Position > 0 || p.Watched) {
			return !w.titleWatched(t)
		}
	}
	return false
}

// latest is the most recent progress in any of the title's videos.
func (w *watching) latest(t *catalog.Title) (state.Progress, bool) {
	var best state.Progress
	found := false
	if w == nil {
		return best, false
	}
	for _, v := range t.Videos {
		if p, ok := w.byVideo[v.ID]; ok && (!found || p.UpdatedAt.After(best.UpdatedAt)) {
			best, found = p, true
		}
	}
	return best, found
}

// personView is someone in the credits.
type personView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Character string    `json:"character,omitempty"`
	Photo     imageView `json:"photo,omitempty"`
}

func (l *library) person(c catalog.Credit) personView {
	v := personView{ID: c.PersonID, Name: c.Name, Character: c.Character}
	if p, ok := l.people[c.PersonID]; ok {
		v.Photo = picture(imgPerson, p.ID, p.Photo, "photo")
	}
	return v
}

type companyView struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Logo imageView `json:"logo,omitempty"`
}

func companyOf(c catalog.Company) companyView {
	return companyView{ID: c.ID, Name: c.Name, Logo: picture(imgCompany, c.ID, c.Logo, "logo")}
}

// subtitleView is one subtitle candidate of a video, for the player.
type subtitleView struct {
	File     string       `json:"file"`
	URL      string       `json:"url"`
	Language string       `json:"language"`
	Source   string       `json:"source"`
	Score    float64      `json:"score"`
	RTL      bool         `json:"rtl,omitempty"`
	Sync     []anchorView `json:"sync,omitempty"`
}

type anchorView struct {
	AtMS     int64  `json:"at_ms"`
	OffsetMS int64  `json:"offset_ms"`
	Mode     string `json:"mode"`
}

type audioView struct {
	Index      int    `json:"index"`
	Language   string `json:"language,omitempty"`
	Label      string `json:"label,omitempty"`
	Channels   int    `json:"channels"`
	Codec      string `json:"codec,omitempty"`
	Layout     string `json:"layout,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	BitRate    int    `json:"bit_rate,omitempty"`
}

// choiceView is the subtitle chosen for a language.
type choiceView struct {
	Language  string `json:"language"`
	File      string `json:"file"`
	Scope     string `json:"scope"`
	Confirmed bool   `json:"confirmed"`
}

// rtlLanguages are written right to left.
var rtlLanguages = map[string]bool{"he": true, "ar": true, "fa": true, "ur": true, "yi": true, "ps": true, "sd": true, "ug": true, "dv": true}

func mediaURL(videoID string) string { return "/media/" + url.PathEscape(videoID) + "/video" }

func subtitleURL(videoID, file string) string {
	return "/media/" + url.PathEscape(videoID) + "/subs/" + url.PathEscape(path.Base(file))
}
