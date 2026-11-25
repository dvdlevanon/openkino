package api

import (
	"net/url"
	"testing"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

func TestConditions(t *testing.T) {
	heat := &catalog.Title{ID: "tt0113277", Year: 1995,
		Genres:    []catalog.Genre{{ID: "action"}, {ID: "crime"}},
		Credits:   []catalog.Credit{{PersonID: "nm0000134"}},
		Companies: []catalog.Company{{ID: "tmdb-508"}}}
	tests := []struct {
		query string
		any   bool
		want  bool
	}{
		{"", false, true},
		{"f=genre:action&f=decade:1990&f=person:nm0000134", false, true},
		{"f=genre:action&f=decade:1980", false, false},
		{"f=genre:comedy&f=decade:1990", true, true},
		{"f=genre:comedy&f=year:1996", true, false},
		{"f=genre:action&f=genre:crime", false, true},
		{"f=company:tmdb-508&f=year:1995", false, true},
		{"genre=action&f=year:1996", false, false}, // the older single params are conditions too
		{"genre=action&f=year:1996", true, true},
	}
	for _, tt := range tests {
		q, _ := url.ParseQuery(tt.query)
		conds, err := conditions(q)
		if err != nil {
			t.Fatalf("%s: %v", tt.query, err)
		}
		if got := matchAll(conds, tt.any, heat); got != tt.want {
			t.Errorf("%s any=%v: %v, want %v", tt.query, tt.any, got, tt.want)
		}
	}
	for _, bad := range []string{"f=genre", "f=rating:9", "f=decade:nineties", "f=genre:", "year=last"} {
		q, _ := url.ParseQuery(bad)
		if _, err := conditions(q); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}
