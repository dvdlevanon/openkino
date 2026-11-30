package ingest

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/dvdlevanon/openkino/internal/brain/nameparse"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// fakeSearch answers searches from a table by title and year, and records
// what was asked.
type fakeSearch struct {
	provider.MetadataProvider
	found map[string][]provider.Candidate // "title|year|kind"
	asked []string
}

func (f *fakeSearch) Search(_ context.Context, q provider.Query) ([]provider.Candidate, error) {
	key := q.Title + "|" + itoa(q.Year) + "|" + q.Kind
	f.asked = append(f.asked, key)
	if c := f.found[key]; len(c) > 0 {
		return c, nil
	}
	return nil, provider.ErrNotFound
}

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func movieCand(id int64, title string, year int) provider.Candidate {
	return provider.Candidate{IDs: meta.IDs{TMDB: id}, Kind: meta.KindMovie, Title: title, Year: year}
}

func TestSearchLoosely(t *testing.T) {
	junk := movieCand(1, "Argos: How Do They Really Do It?", 2022)
	argo := movieCand(68734, "Argo", 2012)
	sunrise := movieCand(76, "Before Sunrise", 1995)
	liaisons := movieCand(859, "Dangerous Liaisons", 1988)
	betrayed := movieCand(598439, "Betrayed", 2020)
	betrayed.OriginalTitle = "Den største forbrytelsen"
	charlie := movieCand(13521, "Charlie And A Half", 1974)
	charlie.OriginalTitle = "צ'רלי וחצי"
	tests := []struct {
		name   string
		p      nameparse.Result
		found  map[string][]provider.Candidate
		want   []int64 // TMDB ids in the pool
		asked  int     // searches made, at most
		lastAt string  // the search that settled it
	}{
		{
			// Junk from the strict search does not stop the looser one.
			name:  "a wrong year finds junk",
			p:     nameparse.Result{Kind: meta.KindMovie, Title: "Argo", Year: 2022},
			found: map[string][]provider.Candidate{"Argo|2022|movie": {junk}, "Argo||movie": {argo, junk}},
			want:  []int64{1, 68734},
		},
		{
			// Words dropped from the start: a prefix like "BS1".
			name:   "leading word",
			p:      nameparse.Result{Kind: meta.KindMovie, Title: "BS1 Before Sunrise", Year: 1995},
			found:  map[string][]provider.Candidate{"Before Sunrise|1995|": {sunrise}},
			want:   []int64{76},
			lastAt: "Before Sunrise|1995|",
		},
		{
			// A misspelt word: the other word, with the year, finds it.
			name:   "misspelt word",
			p:      nameparse.Result{Kind: meta.KindMovie, Title: "Dangerous Liazons", Year: 1988},
			found:  map[string][]provider.Candidate{"Dangerous|1988|": {liaisons, movieCand(2620, "Armed and Dangerous", 1986)}},
			want:   []int64{859, 2620},
			lastAt: "Dangerous|1988|",
		},
		{
			// Another spelling of a letter, in a title in its own language.
			name:   "transliterated word",
			p:      nameparse.Result{Kind: meta.KindMovie, Title: "Den Stoerste Forbrytelsen", Year: 2020},
			found:  map[string][]provider.Candidate{"Forbrytelsen|2020|": {betrayed}},
			want:   []int64{598439},
			lastAt: "Forbrytelsen|2020|",
		},
		{
			// Hebrew spelt fuller than TMDB has it; its words are short.
			name:   "short Hebrew word",
			p:      nameparse.Result{Kind: meta.KindMovie, Title: "צ'ארלי וחצי", Year: 1974},
			found:  map[string][]provider.Candidate{"וחצי|1974|": {charlie}},
			want:   []int64{13521},
			lastAt: "וחצי|1974|",
		},
		{
			// Without a year a single word finds too much: not looked up.
			name:  "no year, no single words",
			p:     nameparse.Result{Kind: meta.KindMovie, Title: "Dangerous Liazons"},
			found: map[string][]provider.Candidate{"Dangerous||": {liaisons}},
		},
		{
			// A clear match stops the search.
			name:   "clear at once",
			p:      nameparse.Result{Kind: meta.KindMovie, Title: "Before Sunrise", Year: 1995},
			found:  map[string][]provider.Candidate{"Before Sunrise|1995|movie": {sunrise}},
			want:   []int64{76},
			asked:  1,
			lastAt: "Before Sunrise|1995|movie",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeSearch{found: tt.found}
			pool, err := search(context.Background(), f, tt.p)
			if err != nil {
				t.Fatal(err)
			}
			var got []int64
			for _, c := range pool {
				got = append(got, c.IDs.TMDB)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("pool %v, want %v (asked %v)", got, tt.want, f.asked)
			}
			if tt.asked != 0 && len(f.asked) > tt.asked {
				t.Errorf("asked %d searches, want at most %d: %v", len(f.asked), tt.asked, f.asked)
			}
			if tt.lastAt != "" && f.asked[len(f.asked)-1] != tt.lastAt {
				t.Errorf("last search %q, want %q: %v", f.asked[len(f.asked)-1], tt.lastAt, f.asked)
			}
		})
	}
}

func TestNotTitle(t *testing.T) {
	for rel, want := range map[string]string{
		"Heat (1995)/Heat.mkv":                       "",
		"Heat (1995)/Featurettes/Making Of.mkv":      "an extra (Featurettes/)",
		"Heat (1995)/Behind The Scenes/Shootout.mkv": "an extra (Behind The Scenes/)",
		"Featurettes/Heat.mkv":                       "", // the top folder may be called anything
		"Heat (1995)/Heat.tmp.mp4":                   "a temporary file",
		"Heat (1995)/Sample/heat-sample.mkv":         "a sample",
	} {
		if got := notTitle(rel, true, 1<<20); got != want {
			t.Errorf("notTitle(%q) = %q, want %q", rel, got, want)
		}
	}
}
