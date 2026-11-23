package ids

import "testing"

func TestKinds(t *testing.T) {
	tests := []struct {
		id                     string
		title, person, company bool
	}{
		{"tt0113277", true, false, false},
		{"tt10872600", true, false, false},
		{"nm0000134", false, true, false},
		{"ok-8e245d9679d31e12", true, true, false},
		{"tmdb-508", false, false, true},
		{"", false, false, false},
		{"tt123", false, false, false},
		{"TT0113277", false, false, false},
		{"ok-", false, false, false},
		{"ok-XYZ12345", false, false, false},
		{"tmdb-0", false, false, false},
		{"tmdb-", false, false, false},
		{"tt0113277-s01e01", false, false, false},
	}
	for _, tt := range tests {
		if got := IsTitle(tt.id); got != tt.title {
			t.Errorf("IsTitle(%q) = %v", tt.id, got)
		}
		if got := IsPerson(tt.id); got != tt.person {
			t.Errorf("IsPerson(%q) = %v", tt.id, got)
		}
		if got := IsCompany(tt.id); got != tt.company {
			t.Errorf("IsCompany(%q) = %v", tt.id, got)
		}
	}
	if got := Company(508); got != "tmdb-508" {
		t.Errorf("Company(508) = %q", got)
	}
}

func TestEpisode(t *testing.T) {
	if got := Episode("tt0903747", 1, 4); got != "tt0903747-s01e04" {
		t.Errorf("Episode = %q", got)
	}
	if got := Episode("tt0903747", 0, 123); got != "tt0903747-s00e123" {
		t.Errorf("Episode = %q", got)
	}
	tests := []struct {
		id             string
		series         string
		season, number int
		ok             bool
	}{
		{"tt0903747-s01e04", "tt0903747", 1, 4, true},
		{"ok-8e245d9679d31e12-s00e01", "ok-8e245d9679d31e12", 0, 1, true},
		{"tt0903747-s10e123", "tt0903747", 10, 123, true},
		{"tt0903747-s1e4", "", 0, 0, false},
		{"tt0903747-s01e00", "", 0, 0, false},
		{"tt0903747-s001e04", "", 0, 0, false}, // not canonical
		{"nm0000134-s01e01", "", 0, 0, false},
		{"tt0903747", "", 0, 0, false},
	}
	for _, tt := range tests {
		series, season, number, ok := ParseEpisode(tt.id)
		if series != tt.series || season != tt.season || number != tt.number || ok != tt.ok {
			t.Errorf("ParseEpisode(%q) = %q, %d, %d, %v", tt.id, series, season, number, ok)
		}
	}
}
