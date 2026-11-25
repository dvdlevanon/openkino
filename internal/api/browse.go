package api

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// condition is one browse filter on a title: a genre, a decade, a year, a
// person (in any role) or a company. Browse joins them all with AND or
// with OR.
type condition struct {
	field string
	value string
	n     int // the year or decade
}

// condFields are the fields a condition can be on.
var condFields = []string{"genre", "decade", "year", "person", "company"}

// parseCondition reads "field:value", e.g. "genre:action", "decade:1990".
func parseCondition(s string) (condition, error) {
	field, value, ok := strings.Cut(s, ":")
	if !ok || value == "" || !slices.Contains(condFields, field) {
		return condition{}, fmt.Errorf("f: %q must be field:value, the field one of %s", s, strings.Join(condFields, ", "))
	}
	c := condition{field: field, value: value}
	if field == "decade" || field == "year" {
		n, err := strconv.Atoi(value)
		if err != nil {
			return condition{}, fmt.Errorf("f: %q: %q is not a number", s, value)
		}
		c.n = n
	}
	return c, nil
}

// conditions are the query's f= conditions, and the older single
// genre=, decade=, year=, person= and company= (each a condition too).
func conditions(q url.Values) ([]condition, error) {
	var out []condition
	for _, f := range q["f"] {
		c, err := parseCondition(f)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	for _, field := range condFields {
		if v := q.Get(field); v != "" {
			c, err := parseCondition(field + ":" + v)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a number", field, v)
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// matches reports whether t meets c.
func (c condition) matches(t *catalog.Title) bool {
	switch c.field {
	case "genre":
		return slices.ContainsFunc(t.Genres, func(g catalog.Genre) bool { return g.ID == c.value })
	case "decade":
		return t.Year != 0 && t.Year/10*10 == c.n
	case "year":
		return t.Year == c.n
	case "person":
		return slices.ContainsFunc(t.Credits, func(cr catalog.Credit) bool { return cr.PersonID == c.value })
	case "company":
		return slices.ContainsFunc(t.Companies, func(co catalog.Company) bool { return co.ID == c.value })
	}
	return false
}

// matchAll: with anyOf, t meets one of conds; otherwise all of them. No
// conditions: every title.
func matchAll(conds []condition, anyOf bool, t *catalog.Title) bool {
	if len(conds) == 0 {
		return true
	}
	for _, c := range conds {
		if c.matches(t) == anyOf {
			return anyOf
		}
	}
	return !anyOf
}

// companyCard is a company in browse's company picker.
type companyCard struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Logo   imageView `json:"logo,omitempty"`
	Titles int       `json:"titles"` // titles in the library from it
}

// getCompanies lists every company of the library's titles, by name, with
// its logo and how many titles it has.
func (s *Server) getCompanies(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	out := []companyCard{}
	for id, titles := range lib.byCompany {
		c, ok := lib.companies[id]
		if !ok || strings.TrimSpace(c.Name) == "" || len(titles) == 0 {
			continue
		}
		v := companyOf(*c)
		out = append(out, companyCard{ID: v.ID, Name: v.Name, Logo: v.Logo, Titles: len(titles)})
	}
	col := collate.New(language.Und, collate.IgnoreCase, collate.Loose)
	slices.SortFunc(out, func(a, b companyCard) int {
		if c := col.CompareString(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	writeJSON(w, http.StatusOK, struct {
		Companies []companyCard `json:"companies"`
	}{out})
}
