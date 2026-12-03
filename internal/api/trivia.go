package api

import (
	"cmp"
	"maps"
	"net/http"
	"slices"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// triviaView is what a title page shows beyond the card: facts in the
// profile's language (else the next one there is), and the encyclopedia
// article in the first language that has one, saying which.
type triviaView struct {
	Wanted   string       `json:"wanted"`             // the profile's language
	Language string       `json:"language,omitempty"` // the facts'
	Facts    []factView   `json:"facts"`
	Article  *articleView `json:"article,omitempty"`
	Source   string       `json:"source,omitempty"` // the provider
}

type factView struct {
	Kind     string  `json:"kind"`
	Value    string  `json:"value,omitempty"`
	Year     int     `json:"year,omitempty"`
	Amount   float64 `json:"amount,omitempty"`
	Currency string  `json:"currency,omitempty"`
}

type articleView struct {
	Language string        `json:"language"`
	Title    string        `json:"title"`
	URL      string        `json:"url"`
	Lead     string        `json:"lead,omitempty"`
	Sections []sectionView `json:"sections"`
}

type sectionView struct {
	Heading string `json:"heading"`
	Level   int    `json:"level"`
	Text    string `json:"text,omitempty"`
}

// getTitleTrivia reads a title's trivia from catalog.db (it is not held
// in memory). Languages go in the profile's order, then English, then any.
func (s *Server) getTitleTrivia(w http.ResponseWriter, r *http.Request) {
	lib, t, ok := s.findTitle(w, r)
	if !ok {
		return
	}
	out := triviaView{Facts: []factView{}}
	if l := s.langsFor(r); len(l) > 0 {
		out.Wanted = l[0]
	}
	if lib.store == nil {
		writeJSON(w, http.StatusOK, out)
		return
	}
	all, err := lib.store.Trivia(r.Context(), t.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	order := append(slices.Clone(s.langsFor(r)), "en")
	order = append(order, slices.Sorted(maps.Keys(all))...)
	for _, l := range order {
		x, ok := all[l]
		if !ok {
			continue
		}
		if out.Language == "" && len(x.Facts) > 0 {
			out.Language, out.Source = l, x.Source
			for _, f := range x.Facts {
				out.Facts = append(out.Facts, factView(f))
			}
		}
		if out.Article == nil && x.Article != nil {
			out.Article = articleOf(l, x.Article)
			out.Source = cmp.Or(out.Source, x.Source)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func articleOf(lang string, a *catalog.Article) *articleView {
	v := &articleView{Language: lang, Title: a.Title, URL: a.URL, Lead: a.Lead, Sections: []sectionView{}}
	for _, s := range a.Sections {
		v.Sections = append(v.Sections, sectionView(s))
	}
	return v
}
