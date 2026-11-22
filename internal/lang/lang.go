// Package lang knows ISO 639 language codes. openkino uses ISO 639-1 ("he",
// "en") everywhere; three-letter ISO 639-2 tags from media files are mapped
// at the edge with FromAlpha3.
package lang

import "strings"

//go:generate go run ./gen /usr/share/iso-codes/json/iso_639-2.json codes_gen.go

// Valid reports whether code is a known ISO 639-1 code (lower case).
func Valid(code string) bool {
	_, ok := names[code]
	return ok
}

// Name returns the English name of an ISO 639-1 code, or "" if unknown.
func Name(code string) string {
	return names[code]
}

// FromAlpha3 maps an ISO 639-2 code ("heb", "fre" or "fra") to ISO 639-1.
// Case is ignored.
func FromAlpha3(code string) (string, bool) {
	c, ok := alpha3[strings.ToLower(code)]
	return c, ok
}
