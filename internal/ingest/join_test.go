package ingest

import "testing"

func TestPartOf(t *testing.T) {
	for _, tt := range []struct {
		base   string
		n      int
		joined string
	}{
		{"Movie - 1977 CD2", 2, "Movie - 1977"},
		{"Movie.2001.CD1.XviD-GRP", 1, "Movie.2001.XviD-GRP"},
		{"movie (1984) cd 1", 1, "movie (1984)"},
		{"Movie_Disc2", 2, "Movie"},
		{"Movie.DVD1", 1, "Movie"},
		{"Movie [CD1]", 1, "Movie"},
		{"CD1 Movie", 1, "Movie"},
	} {
		n, joined, ok := partOf(tt.base)
		if !ok || n != tt.n || joined != tt.joined {
			t.Errorf("partOf(%q) = %d %q %v, want %d %q", tt.base, n, joined, ok, tt.n, tt.joined)
		}
	}
	for _, base := range []string{"Heat 1995", "ABCD1", "Movie CD", "Discovery 2", "CD1", "Movie.CD10"} {
		if n, joined, ok := partOf(base); ok {
			t.Errorf("partOf(%q) = %d %q, want no part", base, n, joined)
		}
	}
	if partKey("Movie.2001.XviD-GRP") != partKey("movie 2001 xvid grp") {
		t.Error("partKey depends on separators or case")
	}
}
