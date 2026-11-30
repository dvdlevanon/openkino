package shelf

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
)

const today = "2026-11-30"

func director(id int64, released string, votes int) Film {
	return Film{TMDB: id, Title: fmt.Sprint(id), Released: released, Jobs: []string{meta.RoleDirector}, Votes: votes}
}

func TestCounts(t *testing.T) {
	for _, tt := range []struct {
		f    Film
		want bool
	}{
		{director(1, "1995-12-15", 7800), true},
		{director(2, "1979-03-18", 60), false},      // little known
		{director(3, "", 5000), false},              // not out
		{director(4, "2027-06-01", 5000), false},    // out next year
		{director(5, "2026-11-30", MinVotes), true}, // out today
	} {
		if got := Counts(tt.f, today); got != tt.want {
			t.Errorf("Counts(%+v) = %v", tt.f, got)
		}
	}
}

func TestPick(t *testing.T) {
	ownedIDs := map[int64]bool{10: true}
	owned := func(f Film) bool { return ownedIDs[f.TMDB] }
	produced := Film{TMDB: 20, Released: "2000-01-01", Jobs: []string{meta.RoleProducer}, Votes: 9000}
	films := []Film{director(30, "2004-08-05", 6900), director(10, "1981-03-27", 60), produced, director(40, "1979-01-01", 60)}
	var got []int64
	for _, f := range Pick(films, meta.RoleDirector, today, owned) {
		got = append(got, f.TMDB)
	}
	// Owned counts though little known; produced is another job; release order.
	if !slices.Equal(got, []int64{10, 30}) {
		t.Errorf("Pick = %v", got)
	}

	// Over the cap: the most voted stay, and every owned one.
	var many []Film
	for i := range 50 {
		many = append(many, director(int64(100+i), fmt.Sprintf("19%02d-01-01", 50+i%40), 1000+i))
	}
	ownedIDs = map[int64]bool{100: true, 101: true}
	picked := Pick(many, meta.RoleDirector, today, owned)
	if len(picked) != MaxTitles {
		t.Fatalf("%d picked, want %d", len(picked), MaxTitles)
	}
	ids := map[int64]bool{}
	for _, f := range picked {
		ids[f.TMDB] = true
	}
	if !ids[100] || !ids[101] || !ids[149] || ids[102] {
		t.Errorf("cap kept the wrong films: %v", ids)
	}
}
