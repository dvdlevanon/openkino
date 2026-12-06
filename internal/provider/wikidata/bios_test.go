package wikidata

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// biosWiki fakes Wikidata (an article for each person in articles that the
// query asks about) and Wikipedia (a lead per page; a page in redirects is
// answered under its target), counting the requests to each.
func biosWiki(t *testing.T, articles map[string]string, leads, redirects map[string]string) (*Client, *int, *int) {
	t.Helper()
	var queries, extracts int
	asked := regexp.MustCompile(`"(nm\d+)"`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sparql" {
			queries++
			q := r.URL.Query().Get("query")
			if !strings.Contains(q, "<https://he.wikipedia.org/>") {
				t.Errorf("query: %s", q)
			}
			var rows []map[string]any
			for _, m := range asked.FindAllStringSubmatch(q, -1) {
				if page, ok := articles[m[1]]; ok {
					rows = append(rows, map[string]any{"imdb": map[string]string{"value": m[1]}, "article": map[string]string{"value": "https://he.wikipedia.org/wiki/" + page}})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{"bindings": rows}})
			return
		}
		extracts++
		q := r.URL.Query()
		if r.URL.Path != "/he/w/api.php" || q.Get("exintro") != "1" || q.Get("redirects") != "1" {
			t.Errorf("wikipedia request: %s", r.URL)
		}
		titles := strings.Split(q.Get("titles"), "|")
		if len(titles) > BioExtractBatch {
			t.Errorf("%d titles in one request", len(titles))
		}
		var pages, redirected []map[string]any
		for _, title := range titles {
			if to, ok := redirects[title]; ok {
				redirected = append(redirected, map[string]any{"from": title, "to": to})
				title = to
			}
			if lead, ok := leads[title]; ok {
				pages = append(pages, map[string]any{"title": title, "extract": lead})
			} else {
				pages = append(pages, map[string]any{"title": title, "missing": true})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"query": map[string]any{"redirects": redirected, "pages": pages}})
	}))
	t.Cleanup(srv.Close)
	return &Client{base: srv.URL, wiki: srv.URL + "/{lang}", http: srv.Client(), log: slog.New(slog.DiscardHandler)}, &queries, &extracts
}

func TestBios(t *testing.T) {
	articles := map[string]string{"nm0000520": "מייקל_מאן", "nm0000134": "רוברט_דה_נירו", "nm0000158": "טום_הנקס"}
	leads := map[string]string{
		"מייקל מאן":     "מייקל קנת מאן הוא במאי, תסריטאי ומפיק קולנוע אמריקאי.\n\n\n\nידוע בסרטיו היט ושודדים.",
		"רוברט דה נירו": "רוברט דה נירו הוא שחקן קולנוע אמריקאי.",
		// Tom Hanks's page is a redirect, and the lead it leads to is empty.
		"תומאס הנקס": "",
	}
	c, queries, _ := biosWiki(t, articles, leads, map[string]string{"טום הנקס": "תומאס הנקס"})
	got, err := c.Bios(context.Background(), []string{"nm0000520", "nm0000134", "nm0000158", "nm9999999", "tt0113277", "nm0000520"}, "he")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || *queries != 1 {
		t.Fatalf("bios: %+v (%d queries)", got, *queries)
	}
	mann := got["nm0000520"]
	if mann.Text != "מייקל קנת מאן הוא במאי, תסריטאי ומפיק קולנוע אמריקאי.\n\nידוע בסרטיו היט ושודדים." {
		t.Errorf("Mann's lead: %q", mann.Text)
	}
	if mann.Source != "https://he.wikipedia.org/wiki/%D7%9E%D7%99%D7%99%D7%A7%D7%9C_%D7%9E%D7%90%D7%9F" {
		t.Errorf("Mann's source: %s", mann.Source)
	}
	if got["nm0000134"].Text == "" {
		t.Errorf("De Niro: %+v", got)
	}

	// None at all is no error; a bad language is not asked.
	if none, err := c.Bios(context.Background(), []string{"nm9999999"}, "he"); err != nil || len(none) != 0 {
		t.Errorf("nobody: %v %v", none, err)
	}
	if _, err := c.Bios(context.Background(), []string{"nm0000520"}, "he> ."); err == nil {
		t.Error("a bad language was asked")
	}
}

// TestBiosBatches: 150 people are two queries, 30 articles two requests.
func TestBiosBatches(t *testing.T) {
	articles, leads := map[string]string{}, map[string]string{}
	var ids []string
	for i := range 150 {
		id := fmt.Sprintf("nm%07d", i+1)
		ids = append(ids, id)
		if i%5 == 0 {
			page := fmt.Sprintf("אדם %d", i)
			articles[id], leads[page] = strings.ReplaceAll(page, " ", "_"), "על "+page+"."
		}
	}
	c, queries, extracts := biosWiki(t, articles, leads, nil)
	got, err := c.Bios(context.Background(), ids, "he")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 30 || *queries != 2 || *extracts != 2 {
		t.Errorf("%d bios in %d queries and %d requests", len(got), *queries, *extracts)
	}
}

func TestBiosQuery(t *testing.T) {
	q := BiosQuery([]string{"nm2", "nm1"}, "he")
	if !strings.Contains(q, `VALUES ?imdb { "nm1" "nm2" }`) || !strings.Contains(q, "<https://he.wikipedia.org/>") {
		t.Error(q)
	}
}
