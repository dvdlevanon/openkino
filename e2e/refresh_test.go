package e2e

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// requests counts the calls the fakes received.
func (e *env) requests() int { return len(e.TMDB.Requests()) + len(e.Subs.Requests()) }

// TestRefresh: after adding a metadata and a subtitle language to the
// config, refresh.sh fills them in for the titles already in the library;
// running it again makes no network calls; a search that found nothing
// runs again only after 30 days.
func TestRefresh(t *testing.T) {
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "subtitles: [he, en]", "subtitles: [he]", 1))
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	e.step(0, "trivia") // as ingest.sh does after its jobs
	e.installBinary()

	// Nothing changed in the config: nothing to look up, ingest's searches
	// included (a person without an English bio is not asked again).
	before := e.requests()
	if r := runScript(t, e.Root, "refresh.sh", ""); r.Code != 0 || strings.Contains(r.Stdout, "done ") {
		t.Fatalf("refresh with nothing new: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if n := e.requests() - before; n != 0 {
		t.Fatalf("refresh with nothing new made %d request(s)", n)
	}

	// Hebrew metadata and English subtitles are added.
	cfg := strings.Replace(e.Config(), "metadata: [en]", "metadata: [he, en]", 1)
	e.WriteConfig(cfg)
	dry := e.step(0, "refresh", "--dry-run")
	if dry.Counts["done"] != 0 || dry.Counts["skipped"] == 0 || e.requests() != before {
		t.Fatalf("dry run: %+v (%d requests)", dry, e.requests()-before)
	}
	r := runScript(t, e.Root, "refresh.sh", "")
	if r.Code != 0 {
		t.Fatalf("refresh.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	heat := e.Path("library", "movies", "heat-1995-tt0113277")
	mv, err := meta.LoadAs[*meta.Movie](filepath.Join(heat, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mv.Text["he"].Title == "" || mv.Text["en"].Title != "Heat" {
		t.Errorf("Heat's texts: %+v", mv.Text)
	}
	// A poster per language, resized; English was the poster ingest chose.
	if mv.Posters["he"] != "poster.he.jpg" || mv.Posters["en"] != "poster.jpg" ||
		!e.Exists("library", "movies", "heat-1995-tt0113277", "poster.he.jpg") ||
		!e.Exists("library", "movies", "heat-1995-tt0113277", "img", "poster.he-200.jpg") {
		t.Errorf("Heat's posters: %v", mv.Posters)
	}
	hasEnglish := false
	for _, s := range mv.Video.Subtitles {
		hasEnglish = hasEnglish || s.Language == "en"
	}
	if !hasEnglish || !e.Exists("library", "movies", "heat-1995-tt0113277", "subs", "en.opensubtitles-101.vtt") {
		t.Errorf("Heat has no English subtitles: %+v", mv.Video.Subtitles)
	}
	series := e.Path("library", "series", "breaking-bad-2008-tt0903747")
	s, err := meta.LoadAs[*meta.Series](filepath.Join(series, "meta.json"))
	if err != nil || s.Text["he"].Title == "" {
		t.Errorf("series' Hebrew text: %+v %v", s.Text, err)
	}
	ep, err := meta.LoadAs[*meta.Episode](filepath.Join(series, "s01", "e04", "meta.json"))
	if err != nil || ep.Text["he"] == (meta.Text{}) {
		t.Errorf("episode's Hebrew text: %+v %v", ep.Text, err)
	}
	deNiro, err := meta.LoadAs[*meta.Person](e.Path("people", "nm0000134", "meta.json"))
	if err != nil || deNiro.Bio["he"] == "" {
		t.Errorf("De Niro's Hebrew bio: %+v %v", deNiro.Bio, err)
	}
	var home struct {
		Rows []homeRow `json:"rows"`
	}
	srv := e.serve()
	srv.get("/api/home", guest, http.StatusOK, &home)
	srv.stop()
	if !strings.Contains(r.Stdout, "== catalog") || !hebrewTitle(home.Rows) {
		t.Errorf("the catalog does not show the Hebrew titles: %+v\n%s", home.Rows, r.Stdout)
	}

	// Again: nothing to look up, so no network calls.
	before = e.requests()
	again := e.step(0, "refresh")
	if again.Counts["done"] != 0 || e.requests() != before {
		t.Fatalf("second refresh: %+v (%d requests)", again, e.requests()-before)
	}

	// 30 days later, the searches that found nothing run again, and only those.
	waiting := 0
	for _, o := range again.Results {
		if o.Item == "lookups" {
			waiting++
		}
	}
	if waiting != 1 {
		t.Fatalf("no searches waiting: %+v", again)
	}
	agedLookups(t, e.Path("db", "state.db"))
	later := e.step(0, "refresh")
	if later.Counts["done"] == 0 || e.requests() == before {
		t.Fatalf("after 30 days: %+v", later)
	}
	before = e.requests()
	if last := e.step(0, "refresh"); last.Counts["done"] != 0 || e.requests() != before {
		t.Errorf("refresh after the retry: %+v", last)
	}
}

type homeRow struct {
	Items []struct {
		Title summaryJSON `json:"title"`
	} `json:"items"`
}

// hebrewTitle reports whether a home row shows a title in Hebrew letters.
func hebrewTitle(rows []homeRow) bool {
	for _, r := range rows {
		for _, it := range r.Items {
			for _, c := range it.Title.Title {
				if c >= 0x05d0 && c <= 0x05ea {
					return true
				}
			}
		}
	}
	return false
}

// agedLookups moves every search that found nothing 31 days into the past.
func agedLookups(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res, err := db.ExecContext(ctx, "UPDATE lookups SET at = at - 31*86400 WHERE found = 0")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		t.Fatal("no search found nothing")
	}
}

// TestRefreshQuota: when the subtitle quota is used up, refresh stops
// searching subtitles, says what is left, and the next run (with quota)
// does it; nothing is recorded as "found nothing".
func TestRefreshQuota(t *testing.T) {
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "subtitles: [he, en]", "subtitles: [he]", 1))
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	e.step(0, "trivia") // as ingest.sh does after its jobs
	e.WriteConfig(e.Config())

	setUsage(t, e.Path("db", "state.db"), 20)
	out := e.step(0, "refresh")
	stopped := false
	for _, o := range out.Results {
		stopped = stopped || (o.Item == "subtitles" && strings.Contains(o.Message, "1 left for the next run"))
	}
	if !stopped || out.Counts["done"] != 0 {
		t.Fatalf("refresh without quota: %+v", out)
	}
	setUsage(t, e.Path("db", "state.db"), 0)
	out = e.step(0, "refresh")
	if out.Counts["done"] != 1 || !e.Exists("library", "movies", "heat-1995-tt0113277", "subs", "en.opensubtitles-101.vtt") {
		t.Fatalf("refresh with quota again: %+v", out)
	}
}

// setUsage sets today's downloads of the test account.
func setUsage(t *testing.T, path string, downloads int) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO subtitle_account_usage (account, day, downloads) VALUES ('user1', date('now'), ?)
		ON CONFLICT (account, day) DO UPDATE SET downloads = excluded.downloads`, downloads); err != nil {
		t.Fatal(err)
	}
}
