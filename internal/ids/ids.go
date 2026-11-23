// Package ids knows the shape of openkino's ids: IMDb ids for titles
// (tt0113277), episodes (tt0903747-s01e04) and people (nm0000134); ok-<hash>
// when there is no IMDb id; tmdb-<n> for companies.
package ids

import (
	"fmt"
	"regexp"
	"strconv"
)

var (
	imdbTitle  = regexp.MustCompile(`^tt[0-9]{7,10}$`)
	imdbPerson = regexp.MustCompile(`^nm[0-9]{7,10}$`)
	okID       = regexp.MustCompile(`^ok-[0-9a-f]{8,64}$`)
	company    = regexp.MustCompile(`^tmdb-[1-9][0-9]*$`)
	episode    = regexp.MustCompile(`^(.+)-s([0-9]{2,})e([0-9]{2,})$`)
)

// IsIMDbTitle reports whether id is an IMDb title id (tt…).
func IsIMDbTitle(id string) bool { return imdbTitle.MatchString(id) }

// IsIMDbPerson reports whether id is an IMDb person id (nm…).
func IsIMDbPerson(id string) bool { return imdbPerson.MatchString(id) }

// IsOK reports whether id is an ok-<hash> id.
func IsOK(id string) bool { return okID.MatchString(id) }

// IsTitle reports whether id is a valid movie or series id.
func IsTitle(id string) bool { return IsIMDbTitle(id) || IsOK(id) }

// IsPerson reports whether id is a valid person id.
func IsPerson(id string) bool { return IsIMDbPerson(id) || IsOK(id) }

// IsCompany reports whether id is a valid company id.
func IsCompany(id string) bool { return company.MatchString(id) }

// Company returns the id of the company TMDB knows as n.
func Company(n int64) string { return "tmdb-" + strconv.FormatInt(n, 10) }

// Episode returns the id of an episode: <series id>-s01e04.
func Episode(seriesID string, season, number int) string {
	return fmt.Sprintf("%s-s%02de%02d", seriesID, season, number)
}

// ParseEpisode splits an episode id into its series id, season and number.
func ParseEpisode(id string) (seriesID string, season, number int, ok bool) {
	m := episode.FindStringSubmatch(id)
	if m == nil || !IsTitle(m[1]) {
		return "", 0, 0, false
	}
	season, err1 := strconv.Atoi(m[2])
	number, err2 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || number < 1 || Episode(m[1], season, number) != id {
		return "", 0, 0, false
	}
	return m[1], season, number, true
}
