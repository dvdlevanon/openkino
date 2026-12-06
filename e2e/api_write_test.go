package e2e

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestAPIProgress(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	dana := s.newProfile("Dana")

	// Half way: in progress, on home's continue row.
	var p struct {
		PositionMS int64 `json:"position_ms"`
		Watched    bool  `json:"watched"`
	}
	if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 1000, "duration_ms": 2000}, &p); code != 200 || p.Watched {
		t.Fatalf("progress: %d %+v", code, p)
	}
	var h homeJSON
	s.get("/api/home?seed=1", dana, 200, &h)
	if len(h.Continue) != 1 || h.Continue[0].VideoID != "tt0113277" {
		t.Errorf("continue: %+v", h.Continue)
	}
	var page pageJSON
	s.get("/api/titles?status=in-progress", dana, 200, &page)
	if !slices.Equal(ids(page.Items), []string{"tt0113277"}) || page.Items[0].Progress == nil || page.Items[0].Progress.PositionMS != 1000 {
		t.Errorf("in progress: %+v", page.Items)
	}

	// Past 90%: watched; a rewind does not unwatch it.
	s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 1850, "duration_ms": 2000}, &p)
	if !p.Watched {
		t.Errorf("at 92.5%%: %+v", p)
	}
	s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 100, "duration_ms": 2000}, &p)
	if !p.Watched {
		t.Errorf("after a rewind: %+v", p)
	}
	s.get("/api/titles?status=watched", dana, 200, &page)
	if !slices.Equal(ids(page.Items), []string{"tt0113277"}) {
		t.Errorf("watched: %v", ids(page.Items))
	}
	// Watched titles are not suggested again; the episode is.
	s.get("/api/home?seed=1", dana, 200, &h)
	for _, r := range h.Rows {
		for _, it := range r.Items {
			if it.Title.ID == "tt0113277" {
				t.Errorf("row %s suggests the watched Heat", r.Kind)
			}
		}
	}
	var hist []struct {
		VideoID string `json:"video_id"`
	}
	s.get("/api/history", dana, 200, &hist)
	if len(hist) != 1 || hist[0].VideoID != "tt0113277" {
		t.Errorf("history: %+v", hist)
	}

	// Unmark it.
	if code := s.do(http.MethodPut, "/api/watched/tt0113277", dana, map[string]bool{"watched": false}, nil); code != 200 {
		t.Errorf("unwatch: %d", code)
	}
	s.get("/api/titles?status=watched", dana, 200, &page)
	if len(page.Items) != 0 {
		t.Errorf("still watched: %v", ids(page.Items))
	}

	// The guest keeps no history.
	s.do(http.MethodPut, "/api/progress/tt0113277", guest, map[string]int64{"position_ms": 1000, "duration_ms": 2000}, nil)
	s.get("/api/history", guest, 200, &hist)
	if len(hist) != 0 {
		t.Errorf("guest history: %+v", hist)
	}

	var bad apiError
	for _, c := range []struct {
		path string
		body any
	}{
		{"/api/progress/tt0113277", map[string]int64{"position_ms": 999999, "duration_ms": 2000}},
		{"/api/progress/tt0113277", map[string]any{"position": 5}},
		{"/api/progress/tt9999999", map[string]int64{"position_ms": 1}},
	} {
		if code := s.do(http.MethodPut, c.path, dana, c.body, &bad); code != 400 && code != 404 {
			t.Errorf("PUT %s %v: %d %s", c.path, c.body, code, bad.Error)
		}
	}
}

func TestAPISubtitlesAndStyle(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	dana := s.newProfile("Dana")
	he := "subs/he.opensubtitles-102.vtt"

	// A person confirms the Hebrew subtitle.
	var c choiceJSON
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/choice", dana, map[string]string{"language": "he", "file": he}, &c); code != 200 || !c.Confirmed {
		t.Fatalf("choice: %d %+v", code, c)
	}
	var bad apiError
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/choice", dana, map[string]string{"language": "he", "file": "subs/he.x.vtt"}, &bad); code != 400 {
		t.Errorf("unknown file: %d", code)
	}
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/choice", dana, map[string]string{"language": "he", "file": he, "scope": "series"}, &bad); code != 400 {
		t.Errorf("series scope on a movie: %d", code)
	}
	// The series default, for an episode.
	if code := s.do(http.MethodPut, "/api/subtitles/tt0903747-s01e04/choice", dana,
		map[string]string{"language": "he", "file": "subs/he.embedded-1.vtt", "scope": "series"}, &c); code != 200 || c.Scope != "series" {
		t.Errorf("series default: %d %+v", code, c)
	}
	var bb titleJSON
	s.get("/api/titles/tt0903747", dana, 200, &bb)
	if len(bb.SeriesDefault) != 1 || bb.SeriesDefault[0].File != "subs/he.embedded-1.vtt" {
		t.Errorf("series default: %+v", bb.SeriesDefault)
	}

	// A sync map: +1.5 s holding from the start.
	sync := map[string]any{"file": he, "anchors": []map[string]any{{"at_ms": 0, "offset_ms": 1500, "mode": "hold"}}}
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/sync", dana, sync, nil); code != 200 {
		t.Fatalf("sync: %d", code)
	}
	bad = apiError{}
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/sync", dana,
		map[string]any{"file": he, "anchors": []map[string]any{{"at_ms": 0, "offset_ms": 0, "mode": "jump"}}}, &bad); code != 400 || !strings.Contains(bad.Error, `mode "jump"`) {
		t.Errorf("bad sync: %d %s", code, bad.Error)
	}
	var v videoJSON
	s.get("/api/videos/tt0113277", dana, 200, &v)
	var hebrew subtitleJSON
	for _, sub := range v.Subtitles {
		if sub.File == he {
			hebrew = sub
		}
	}
	if len(hebrew.Sync) != 1 || hebrew.Sync[0].OffsetMS != 1500 {
		t.Errorf("sync map: %+v", hebrew)
	}
	chosen := ""
	for _, c := range v.Chosen {
		if c.Language == "he" && c.Confirmed {
			chosen = c.File
		}
	}
	if chosen != he {
		t.Errorf("chosen: %+v", v.Chosen)
	}

	// Export bakes it into the file; the map is cleared.
	var msg struct{ Status, Message string }
	if code := s.do(http.MethodPost, "/api/subtitles/tt0113277/export", dana, map[string]string{"file": he}, &msg); code != 200 || msg.Message != "exported "+he {
		t.Fatalf("export: %d %+v", code, msg)
	}
	resp, err := http.Get(s.URL + hebrew.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "00:00:01.700 --> 00:00:02.400") || resp.Header.Get("Content-Type") != "text/vtt; charset=utf-8" {
		t.Errorf("exported file (%s):\n%s", resp.Header.Get("Content-Type"), body)
	}
	v = videoJSON{}
	s.get("/api/videos/tt0113277", dana, 200, &v)
	for _, sub := range v.Subtitles {
		if sub.File == he && len(sub.Sync) != 0 {
			t.Errorf("map not cleared: %+v", sub.Sync)
		}
	}

	// Style, per profile, every problem reported.
	style := map[string]any{"size_percent": 140, "color": "#ffee00", "outline": 3, "font": "Noto Sans Hebrew"}
	var prof profileJSON
	if code := s.do(http.MethodPut, "/api/profiles/2/subtitle-style", 0, style, &prof); code != 200 || prof.Style.SizePercent != 140 || prof.Style.Font != "Noto Sans Hebrew" {
		t.Errorf("style: %d %+v", code, prof)
	}
	bad = apiError{}
	if code := s.do(http.MethodPut, "/api/profiles/2/subtitle-style", 0,
		map[string]any{"size_percent": 10, "color": "red", "outline": 30, "font": ""}, &bad); code != 400 ||
		!strings.Contains(bad.Error, "size_percent") || !strings.Contains(bad.Error, "color") || !strings.Contains(bad.Error, "outline") || !strings.Contains(bad.Error, "font") {
		t.Errorf("bad style: %d %s", code, bad.Error)
	}
	if code := s.do(http.MethodPut, "/api/profiles/9/subtitle-style", 0, style, &bad); code != 404 {
		t.Errorf("no profile: %d", code)
	}

	// Audio track.
	if code := s.do(http.MethodPut, "/api/audio/tt0113277", dana, map[string]int{"track": 0}, nil); code != 200 {
		t.Errorf("audio: %d", code)
	}
	if code := s.do(http.MethodPut, "/api/audio/tt0113277", dana, map[string]int{"track": 5}, &bad); code != 400 {
		t.Errorf("bad audio: %d", code)
	}

	// Everything persists across a restart.
	s.stop()
	s = e.serve()
	v = videoJSON{}
	s.get("/api/videos/tt0113277", dana, 200, &v)
	if v.AudioChoice == nil || *v.AudioChoice != 0 || v.Style.SizePercent != 140 {
		t.Errorf("after the restart: audio %v, style %+v", v.AudioChoice, v.Style)
	}
	confirmed := false
	for _, c := range v.Chosen {
		confirmed = confirmed || (c.Language == "he" && c.File == he && c.Confirmed)
	}
	if !confirmed {
		t.Errorf("choice lost: %+v", v.Chosen)
	}
	s.get("/api/titles/tt0903747", dana, 200, &bb)
	if len(bb.SeriesDefault) != 1 {
		t.Errorf("series default lost: %+v", bb.SeriesDefault)
	}
}

func TestAPIFindMore(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()

	// Online: English from OpenSubtitles joins the loose English one.
	var msg struct{ Status, Message string }
	if code := s.do(http.MethodPost, "/api/subtitles/tt0113277/requests", guest, map[string]string{"language": "en"}, &msg); code != 200 || msg.Status != "done" {
		t.Fatalf("find more: %d %+v\n%s", code, msg, s.log())
	}
	var v videoJSON
	s.get("/api/videos/tt0113277", guest, 200, &v)
	var files []string
	for _, sub := range v.Subtitles {
		files = append(files, sub.File)
	}
	if !slices.Contains(files, "subs/en.opensubtitles-101.vtt") || !e.Exists("library", "movies", "heat-1995-tt0113277", "subs", "en.opensubtitles-101.vtt") {
		t.Errorf("subtitles after find more: %v", files)
	}
	// Asked again: nothing new.
	if s.do(http.MethodPost, "/api/subtitles/tt0113277/requests", guest, map[string]string{"language": "en"}, &msg); msg.Message != "nothing new found" {
		t.Errorf("again: %+v", msg)
	}
	var bad apiError
	if code := s.do(http.MethodPost, "/api/subtitles/tt0113277/requests", guest, map[string]string{"language": "fr"}, &bad); code != 400 {
		t.Errorf("unconfigured language: %d", code)
	}

	// Offline (the provider unreachable): queued for subs.sh.
	s.stop()
	e.WriteConfig(strings.Replace(e.Config(), e.Subs.URL(), "http://127.0.0.1:9", 1))
	s = e.serve()
	var q struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	if code := s.do(http.MethodPost, "/api/subtitles/tt0903747-s01e04/requests", guest, map[string]string{"language": "en"}, &q); code != 202 || q.Status != "queued" {
		t.Fatalf("offline find more: %d %+v", code, q)
	}
	s.get("/api/videos/tt0903747-s01e04", guest, 200, &v)
	if len(v.Requests) != 1 || v.Requests[0].Status != "queued" || v.Requests[0].Language != "en" {
		t.Errorf("requests: %+v", v.Requests)
	}
}

// TestAPIPeekIsNotAStart: a video opened to check something (a jump to the
// middle, a minute's look) stays off Continue watching, the in-progress
// list, the history and the player's resume point, until it really played
// for five minutes or a tenth of it, peeks added up; and it can be taken
// off Continue watching by hand.
func TestAPIPeekIsNotAStart(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	put := func(pos, played int64) {
		t.Helper()
		body := map[string]int64{"position_ms": pos, "duration_ms": 600000, "played_ms": played}
		if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, body, nil); code != 200 {
			t.Fatalf("progress %d/%d: %d", pos, played, code)
		}
	}
	started := func() bool {
		t.Helper()
		var h homeJSON
		s.get("/api/home?seed=1", dana, 200, &h)
		var page pageJSON
		s.get("/api/titles?status=in-progress", dana, 200, &page)
		var hist []struct {
			VideoID string `json:"video_id"`
		}
		s.get("/api/history", dana, 200, &hist)
		var v struct {
			Progress *struct {
				PositionMS int64 `json:"position_ms"`
			} `json:"progress"`
		}
		s.get("/api/videos/tt0113277", dana, 200, &v)
		on := []bool{len(h.Continue) == 1, len(page.Items) == 1, len(hist) == 1, v.Progress != nil}
		if slices.Contains(on, !on[0]) {
			t.Fatalf("continue, in progress, history and resume disagree: %v", on)
		}
		return on[0]
	}

	put(300000, 5000) // a jump to the middle, five seconds' look
	if started() {
		t.Error("a peek counts as started")
	}
	put(320000, 30000)
	if started() {
		t.Error("35 s of a 10 min video counts as started")
	}
	put(350000, 30000) // 65 s in all: past a tenth
	if !started() {
		t.Error("a tenth played, peeks added up: not started")
	}

	// Taken off Continue watching: gone, and it starts over.
	if code := s.do(http.MethodDelete, "/api/progress/tt0113277", dana, nil, nil); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	if started() {
		t.Error("still on Continue watching after the delete")
	}
	put(10000, 10000)
	if started() {
		t.Error("the time played before the delete still counts")
	}

	if code := s.do(http.MethodDelete, "/api/progress/tt0113277", guest, nil, nil); code != http.StatusNoContent {
		t.Errorf("guest delete: %d", code)
	}
	if code := s.do(http.MethodDelete, "/api/progress/tt9999999", dana, nil, nil); code != http.StatusNotFound {
		t.Errorf("delete of a missing video: %d", code)
	}
	if code := s.do(http.MethodPut, "/api/progress/tt0113277", dana, map[string]int64{"position_ms": 1, "duration_ms": 600000, "played_ms": -1}, nil); code != http.StatusBadRequest {
		t.Errorf("negative played_ms: %d", code)
	}
}

// A profile rates a movie, a series and an episode, 1 to 10; Browse
// filters and sorts by it; the guest's are not kept.
func TestAPIRatings(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	dana := s.newProfile("Dana")
	noa := s.newProfile("Noa")

	for _, c := range []struct {
		id string
		r  int
	}{{"tt0113277", 8}, {"tt0903747", 9}, {"tt0903747-s01e04", 10}} {
		if code := s.do(http.MethodPut, "/api/ratings/"+c.id, dana, map[string]int{"rating": c.r}, nil); code != 200 {
			t.Fatalf("rate %s: %d", c.id, code)
		}
	}
	s.do(http.MethodPut, "/api/ratings/tt0113277", noa, map[string]int{"rating": 3}, nil)

	var tv titleJSON
	s.get("/api/titles/tt0113277", dana, 200, &tv)
	if tv.MyRating != 8 {
		t.Errorf("Heat for Dana: %d", tv.MyRating)
	}
	s.get("/api/titles/tt0113277", noa, 200, &tv)
	if tv.MyRating != 3 {
		t.Errorf("Heat for Noa: %d", tv.MyRating)
	}
	var eps []struct {
		ID       string `json:"id"`
		MyRating int    `json:"my_rating"`
	}
	s.get("/api/titles/tt0903747/seasons/1", dana, 200, &eps)
	if len(eps) != 1 || eps[0].MyRating != 10 {
		t.Errorf("the episode: %+v", eps)
	}
	var v struct {
		RateID   string `json:"rate_id"`
		MyRating int    `json:"my_rating"`
	}
	s.get("/api/videos/tt0903747-s01e04", dana, 200, &v)
	if v.RateID != "tt0903747-s01e04" || v.MyRating != 10 {
		t.Errorf("the episode's video: %+v", v)
	}
	s.get("/api/videos/tt0113277", dana, 200, &v)
	if v.RateID != "tt0113277" || v.MyRating != 8 {
		t.Errorf("the movie's video: %+v", v)
	}

	// Browse: by rating, at least; not rated; best first.
	var page pageJSON
	for _, c := range []struct {
		q    string
		want []string
	}{
		{"rating=9", []string{"tt0903747"}},
		{"rating=8", []string{"tt0903747", "tt0113277"}},
		{"rating=none", nil},
		{"sort=-rating", []string{"tt0903747", "tt0113277"}},
	} {
		s.get("/api/titles?"+c.q, dana, 200, &page)
		if !slices.Equal(ids(page.Items), c.want) {
			t.Errorf("%s: %v, want %v", c.q, ids(page.Items), c.want)
		}
	}
	s.get("/api/titles?rating=none", noa, 200, &page)
	if !slices.Equal(ids(page.Items), []string{"tt0903747"}) {
		t.Errorf("Noa, not rated: %v", ids(page.Items))
	}
	s.get("/api/titles?sort=-rating", noa, 200, &page)
	if !slices.Equal(ids(page.Items), []string{"tt0113277", "tt0903747"}) {
		t.Errorf("Noa, best first: %v", ids(page.Items))
	}

	// History carries what each row rates.
	s.do(http.MethodPut, "/api/watched/tt0903747-s01e04", dana, map[string]bool{"watched": true}, nil)
	var hist []struct {
		RateID   string `json:"rate_id"`
		MyRating int    `json:"my_rating"`
	}
	s.get("/api/history", dana, 200, &hist)
	if len(hist) != 1 || hist[0].RateID != "tt0903747-s01e04" || hist[0].MyRating != 10 {
		t.Errorf("history: %+v", hist)
	}

	// Taking one back.
	if code := s.do(http.MethodDelete, "/api/ratings/tt0113277", dana, nil, nil); code != 204 {
		t.Errorf("clear: %d", code)
	}
	s.get("/api/titles?rating=none", dana, 200, &page)
	if !slices.Equal(ids(page.Items), []string{"tt0113277"}) {
		t.Errorf("after clearing: %v", ids(page.Items))
	}

	// The guest's rating is accepted, not kept.
	if code := s.do(http.MethodPut, "/api/ratings/tt0113277", guest, map[string]int{"rating": 5}, nil); code != 200 {
		t.Errorf("guest: %d", code)
	}
	tv = titleJSON{}
	s.get("/api/titles/tt0113277", guest, 200, &tv)
	if tv.MyRating != 0 {
		t.Errorf("guest kept %d", tv.MyRating)
	}

	var bad apiError
	for _, c := range []struct {
		method, path string
		body         any
		code         int
	}{
		{http.MethodPut, "/api/ratings/tt0113277", map[string]int{"rating": 0}, 400},
		{http.MethodPut, "/api/ratings/tt0113277", map[string]int{"rating": 11}, 400},
		{http.MethodPut, "/api/ratings/tt9999999", map[string]int{"rating": 5}, 404},
		{http.MethodDelete, "/api/ratings/tt9999999", nil, 404},
		{http.MethodGet, "/api/titles?rating=11", nil, 400},
		{http.MethodGet, "/api/titles?rating=good", nil, 400},
	} {
		if code := s.do(c.method, c.path, dana, c.body, &bad); code != c.code {
			t.Errorf("%s %s %v: %d, want %d (%s)", c.method, c.path, c.body, code, c.code, bad.Error)
		}
	}
}

func TestAPIWatchLater(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	dana := s.newProfile("Dana")
	noa := s.newProfile("Noa")
	later := func(profile int64) []string {
		t.Helper()
		var list []summaryJSON
		s.get("/api/later", profile, 200, &list)
		for _, it := range list {
			if !it.Later {
				t.Errorf("%s on the list without later", it.ID)
			}
		}
		out := ids(list)
		slices.Sort(out) // added in the same second: the order is the store's to test
		return out
	}

	for _, id := range []string{"tt0113277", "tt0903747", "tt0113277"} { // twice is fine
		if code := s.do(http.MethodPut, "/api/later/"+id, dana, nil, nil); code != 200 {
			t.Fatalf("add %s: %d", id, code)
		}
	}
	if got := later(dana); !slices.Equal(got, []string{"tt0113277", "tt0903747"}) {
		t.Errorf("Dana's list: %v", got)
	}
	if got := later(noa); len(got) != 0 {
		t.Errorf("Noa's list is her own: %v", got)
	}

	// Every title view says whether it is on the list; home has the row.
	var tv titleJSON
	s.get("/api/titles/tt0113277", dana, 200, &tv)
	if !tv.Later {
		t.Error("Heat's page: not on the list")
	}
	tv = titleJSON{}
	s.get("/api/titles/tt0113277", noa, 200, &tv)
	if tv.Later {
		t.Error("Heat's page for Noa: on the list")
	}
	var page pageJSON
	s.get("/api/titles", dana, 200, &page)
	for _, it := range page.Items {
		if !it.Later {
			t.Errorf("browse: %s not on the list", it.ID)
		}
	}
	var home struct {
		Later []summaryJSON `json:"later"`
	}
	s.get("/api/home", dana, 200, &home)
	if len(home.Later) != 2 {
		t.Errorf("home's row: %v", ids(home.Later))
	}

	// Half way through stays; watched to the end leaves.
	put := func(video string, pos int64) {
		t.Helper()
		if code := s.do(http.MethodPut, "/api/progress/"+video, dana, map[string]int64{"position_ms": pos}, nil); code != 200 {
			t.Fatalf("progress %s: %d", video, code)
		}
	}
	var v videoJSON
	s.get("/api/videos/tt0113277", dana, 200, &v)
	put("tt0113277", v.DurationMS/2)
	if got := later(dana); len(got) != 2 {
		t.Errorf("half watched: %v", got)
	}
	put("tt0113277", v.DurationMS)
	if got := later(dana); !slices.Equal(got, []string{"tt0903747"}) {
		t.Errorf("Heat watched: %v", got)
	}
	// A series leaves once every episode is watched, marked by hand too.
	s.do(http.MethodPut, "/api/watched/tt0903747-s01e04", dana, map[string]bool{"watched": true}, nil)
	if got := later(dana); len(got) != 0 {
		t.Errorf("Breaking Bad watched: %v", got)
	}

	// Taken off by hand.
	s.do(http.MethodPut, "/api/later/tt0113277", noa, nil, nil)
	if code := s.do(http.MethodDelete, "/api/later/tt0113277", noa, nil, nil); code != 204 {
		t.Errorf("remove: %d", code)
	}
	if got := later(noa); len(got) != 0 {
		t.Errorf("after removing: %v", got)
	}

	// The guest's is accepted, not kept.
	if code := s.do(http.MethodPut, "/api/later/tt0113277", guest, nil, nil); code != 200 {
		t.Errorf("guest: %d", code)
	}
	if got := later(guest); len(got) != 0 {
		t.Errorf("guest kept %v", got)
	}

	var bad apiError
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/api/later/tt9999999"},
		{http.MethodPut, "/api/later/tt0903747-s01e04"}, // an episode is not a title
		{http.MethodDelete, "/api/later/tt9999999"},
	} {
		if code := s.do(c.method, c.path, dana, nil, &bad); code != 404 {
			t.Errorf("%s %s: %d, want 404 (%s)", c.method, c.path, code, bad.Error)
		}
	}
}
