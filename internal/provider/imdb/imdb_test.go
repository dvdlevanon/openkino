package imdb

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRated(t *testing.T) {
	files := map[string][]byte{
		"/title.ratings.tsv.gz": gz(t, "tconst\taverageRating\tnumVotes\n"+
			"tt0113277\t8.3\t700000\ntt0903747\t9.5\t2100000\ntt0000001\t6.0\t200\ntt0000002\t7.0\t90000\ntt0000003\t7.0\t90000\ntt0000004\t9.3\t950000\n"),
		"/title.basics.tsv.gz": gz(t, "tconst\ttitleType\tprimaryTitle\toriginalTitle\tisAdult\tstartYear\tendYear\truntimeMinutes\tgenres\n"+
			"tt0113277\tmovie\tHeat\tHeat\t0\t1995\t\\N\t170\tCrime\n"+
			"tt0903747\ttvSeries\tBreaking Bad\tBreaking Bad\t0\t2008\t2013\t49\tCrime\n"+
			"tt0000001\tmovie\tLittle Known\tLittle Known\t0\t2001\t\\N\t90\tDrama\n"+
			"tt0000002\tshort\tA Short\tA Short\t0\t2001\t\\N\t9\tShort\n"+
			"tt0000003\tmovie\tAdult\tAdult\t1\t2001\t\\N\t90\tAdult\n"+
			"tt0000004\ttvMiniSeries\tChernobyl\tChernobyl\t0\t2019\t2019\t330\tDrama,History\n"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	c := &Client{base: srv.URL, http: srv.Client()}
	got, err := c.Rated(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	want := []provider.Rated{
		{IMDb: "tt0113277", Kind: meta.KindMovie, Title: "Heat", Year: 1995, Votes: 700000, Rating: 8.3, Genres: []string{"Crime"}},
		{IMDb: "tt0903747", Kind: meta.KindSeries, Title: "Breaking Bad", Year: 2008, Votes: 2100000, Rating: 9.5, Genres: []string{"Crime"}},
		{IMDb: "tt0000004", Kind: meta.KindSeries, Title: "Chernobyl", Year: 2019, Votes: 950000, Rating: 9.3, Genres: []string{"Drama", "History"}, Mini: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	c.base = srv.URL + "/nothing"
	if _, err := c.Rated(context.Background(), 1000); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("missing files: %v", err)
	}
}
