package all

import (
	"slices"
	"testing"

	"github.com/dvdlevanon/openkino/internal/config"
)

func TestRegistry(t *testing.T) {
	r := Registry()
	if got := r.Names(); !slices.Equal(got, []string{"imdb", "opensubtitles", "tmdb", "wikidata"}) {
		t.Errorf("Names = %v", got)
	}
	// The default config only names providers this build has.
	cfg, err := config.Parse(config.FileName, []byte("languages: {subtitles: [he]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p := r.Check(cfg.Providers); p != nil {
		t.Errorf("default providers: %v", p)
	}
}
