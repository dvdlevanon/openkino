package e2e

import (
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

// cloneHeat copies Heat's library folder as another film by the same
// people (Michael Mann directing Pacino and De Niro): a library with
// enough of one director for a journey.
func (e *env) cloneHeat(id, title string, year int) {
	e.t.Helper()
	src := e.Path("library", "movies", "heat-1995-tt0113277")
	dst := e.Path("library", "movies", strings.ToLower(strings.ReplaceAll(title, " ", "-"))+"-"+id)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		testkit.Copy(e.t, p, filepath.Join(dst, rel))
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	path := filepath.Join(dst, "meta.json")
	m, err := meta.LoadAs[*meta.Movie](path)
	if err != nil {
		e.t.Fatal(err)
	}
	m.ID, m.IDs = id, meta.IDs{IMDb: id}
	m.Slug, m.Year, m.OriginalTitle = filepath.Base(dst), year, title
	for l, x := range m.Text {
		x.Title = title
		m.Text[l] = x
	}
	if _, err := meta.Save(path, m); err != nil {
		e.t.Fatal(err)
	}
}

// journeysEnv is the library with two more Michael Mann films, Thief
// (1981) and Collateral (2004), around Heat (1995).
func journeysEnv(t *testing.T) *server {
	t.Helper()
	e := libraryEnv(t)
	e.cloneHeat("tt0083190", "Thief", 1981)
	e.cloneHeat("tt0369339", "Collateral", 2004)
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	return e.serve()
}

type journeyJSON struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Group     string            `json:"group"`
	Label     string            `json:"label"`
	Reason    string            `json:"reason"`
	Args      map[string]string `json:"args"`
	Count     int               `json:"count"`
	Photo     map[string]string `json:"photo"`
	Posters   []map[string]string
	Started   bool         `json:"started"`
	Seen      int          `json:"seen"`
	Finished  bool         `json:"finished"`
	Next      *summaryJSON `json:"next"`
	TitleList []struct {
		Title         summaryJSON `json:"title"`
		Seen          bool        `json:"seen"`
		WatchedBefore bool        `json:"watched_before"`
		Next          bool        `json:"next"`
	} `json:"titles"`
}

type journeysHomeJSON struct {
	Continue []journeyJSON `json:"continue"`
	Pick     *journeyJSON  `json:"pick"`
	Kinds    []struct {
		Kind     string              `json:"kind"`
		Count    int                 `json:"count"`
		Posters  []map[string]string `json:"posters"`
		Examples []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"examples"`
	} `json:"kinds"`
}

func (j journeyJSON) order() []string {
	var out []string
	for _, x := range j.TitleList {
		out = append(out, x.Title.ID)
	}
	return out
}

func (j journeyJSON) step(id string) (seen, before, next bool) {
	for _, x := range j.TitleList {
		if x.Title.ID == id {
			return x.Seen, x.WatchedBefore, x.Next
		}
	}
	return false, false, false
}

// TestAPIJourneys: the kinds, a director's journey in release order, and a
// profile's way through it: Start, titles seen since (not before), Continue
// moving on, a re-watch half way not counting, Start again, Leave.
func TestAPIJourneys(t *testing.T) {
	s := journeysEnv(t)
	dana := s.newProfile("Dana")
	watch := func(id string, pos int64) {
		t.Helper()
		if code := s.do(http.MethodPut, "/api/progress/"+id, dana, map[string]int64{"position_ms": pos, "duration_ms": 2000}, nil); code != http.StatusOK {
			t.Fatalf("progress %s: %d", id, code)
		}
	}
	watch("tt0113277", 2000) // Heat, watched before any journey

	var home journeysHomeJSON
	s.get("/api/journeys", dana, http.StatusOK, &home)
	kinds := map[string]int{}
	for _, k := range home.Kinds {
		kinds[k.Kind] = k.Count
		if len(k.Posters) == 0 {
			t.Errorf("kind %s has no posters", k.Kind)
		}
	}
	// Mann directs three; Pacino and De Niro lead all three; one genre
	// per decade is too thin for an era.
	if kinds["director"] != 1 || kinds["actor"] != 2 || kinds["era"] != 0 || len(home.Continue) != 0 {
		t.Fatalf("journeys: kinds %v, continue %+v", kinds, home.Continue)
	}
	// Each kind names its biggest journeys; a poster per journey.
	for _, k := range home.Kinds {
		if len(k.Examples) != min(3, k.Count) || len(k.Posters) > k.Count {
			t.Errorf("kind %s: %d examples, %d posters for %d journeys", k.Kind, len(k.Examples), len(k.Posters), k.Count)
		}
	}
	// A journey for tonight: not started, the same until a shuffle.
	if home.Pick == nil || home.Pick.Started || home.Pick.Next == nil {
		t.Fatalf("pick: %+v", home.Pick)
	}
	var again journeysHomeJSON
	s.get("/api/journeys", dana, http.StatusOK, &again)
	if again.Pick == nil || again.Pick.ID != home.Pick.ID {
		t.Errorf("the pick changed without a shuffle: %v, then %v", home.Pick.ID, again.Pick)
	}

	var kind struct {
		Groups   []any         `json:"groups"`
		Journeys []journeyJSON `json:"journeys"`
	}
	s.get("/api/journeys?kind=director", dana, http.StatusOK, &kind)
	if len(kind.Journeys) != 1 || kind.Journeys[0].Label != "Michael Mann" || kind.Journeys[0].Count != 3 || kind.Groups != nil {
		t.Fatalf("directors: %+v", kind)
	}
	mann := kind.Journeys[0]
	if mann.Started || mann.Next == nil || mann.Next.ID != "tt0083190" || mann.Reason != "3 titles directed by Michael Mann" {
		t.Errorf("before the start: %+v", mann)
	}
	path := "/api/journeys/" + mann.ID
	read := func() journeyJSON {
		t.Helper()
		var j journeyJSON
		s.get(path, dana, http.StatusOK, &j)
		return j
	}
	post := func(method string) (int, journeyJSON) {
		t.Helper()
		var j journeyJSON
		return s.do(method, path+"/start", dana, nil, &j), j
	}

	j := read()
	if !slices.Equal(j.order(), []string{"tt0083190", "tt0113277", "tt0369339"}) {
		t.Fatalf("not in release order: %v", j.order())
	}
	if seen, before, _ := j.step("tt0113277"); seen || !before {
		t.Errorf("Heat before the start: seen %v, watched before %v", seen, before)
	}

	time.Sleep(1100 * time.Millisecond) // the start is after Heat's viewing (times are in seconds)
	if code, j := post(http.MethodPost); code != http.StatusOK || !j.Started || j.Seen != 0 || j.Next.ID != "tt0083190" {
		t.Fatalf("start: %d %+v", code, j)
	}
	var after journeysHomeJSON
	s.get("/api/journeys", dana, http.StatusOK, &after)
	if after.Pick != nil && after.Pick.ID == mann.ID {
		t.Errorf("a started journey is still the pick")
	}
	// Thief seen: Heat is next (watched before, it does not count).
	watch("tt0083190", 2000)
	j = read()
	if j.Seen != 1 || j.Next.ID != "tt0113277" {
		t.Errorf("after Thief: seen %d, next %+v", j.Seen, j.Next)
	}
	// Collateral seen, Heat skipped: back to Heat, the one left.
	watch("tt0369339", 2000)
	j = read()
	if _, _, next := j.step("tt0113277"); j.Seen != 2 || j.Next.ID != "tt0113277" || !next {
		t.Errorf("after Collateral: seen %d, next %+v", j.Seen, j.Next)
	}
	home = journeysHomeJSON{}
	s.get("/api/journeys", dana, http.StatusOK, &home)
	if len(home.Continue) != 1 || home.Continue[0].ID != mann.ID || home.Continue[0].Next.ID != "tt0113277" {
		t.Errorf("continue: %+v", home.Continue)
	}
	// Heat again, half way: not seen yet; to the end: finished, out of the strip.
	watch("tt0113277", 900)
	j = read()
	if j.Seen != 2 || j.Finished {
		t.Errorf("Heat half way: %+v", j)
	}
	watch("tt0113277", 1950)
	j = read()
	if j.Seen != 3 || !j.Finished || j.Next != nil {
		t.Errorf("all seen: %+v", j)
	}
	home = journeysHomeJSON{}
	s.get("/api/journeys", dana, http.StatusOK, &home)
	if len(home.Continue) != 0 {
		t.Errorf("a finished journey in the strip: %+v", home.Continue)
	}

	// Start again: nothing seen this time, all watched before.
	time.Sleep(1100 * time.Millisecond)
	_, j = post(http.MethodPost)
	if j.Seen != 0 || j.Finished || j.Next.ID != "tt0083190" {
		t.Errorf("start again: %+v", j)
	}
	if _, before, _ := j.step("tt0369339"); !before {
		t.Errorf("Collateral not marked watched before: %+v", j.TitleList)
	}
	// Another profile has its own.
	noa := s.newProfile("Noa")
	var other journeyJSON
	s.get(path, noa, http.StatusOK, &other)
	if other.Started || other.Seen != 0 {
		t.Errorf("Noa's: %+v", other)
	}
	// Leave.
	if code, j := post(http.MethodDelete); code != http.StatusOK || j.Started {
		t.Errorf("leave: %d %+v", code, j)
	}
	s.get("/api/journeys/director-nm0", dana, http.StatusNotFound, nil)
	s.get("/api/journeys?kind=nope", dana, http.StatusNotFound, nil)
	if code := s.do(http.MethodPost, "/api/journeys/director-nm0/start", dana, nil, nil); code != http.StatusNotFound {
		t.Errorf("start an unknown journey: %d", code)
	}
}

// TestAPIJourneyGroups: eras come in decades, a decade's journeys on asking.
func TestAPIJourneyGroups(t *testing.T) {
	e := libraryEnv(t)
	for i, y := range []int{1990, 1993, 1997} {
		e.cloneHeat("tt009000"+string(rune('1'+i)), "Crime Film "+string(rune('A'+i)), y)
	}
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	var eras struct {
		Groups []struct {
			ID    string `json:"id"`
			Count int    `json:"count"`
		} `json:"groups"`
		Journeys []journeyJSON `json:"journeys"`
	}
	s.get("/api/journeys?kind=era", guest, http.StatusOK, &eras)
	if len(eras.Groups) != 1 || eras.Groups[0].ID != "1990" || eras.Groups[0].Count == 0 || len(eras.Journeys) != 0 {
		t.Fatalf("eras: %+v", eras)
	}
	n := eras.Groups[0].Count
	eras.Groups, eras.Journeys = nil, nil
	s.get("/api/journeys?kind=era&group=1990", guest, http.StatusOK, &eras)
	if eras.Groups != nil || len(eras.Journeys) != n {
		t.Errorf("1990s: %+v", eras)
	}
	ok := false
	for _, j := range eras.Journeys {
		if j.Group != "1990" || j.Count != 4 {
			t.Errorf("a 1990s journey: %+v", j)
		}
		ok = ok || j.Args["genre"] == "crime"
	}
	if !ok {
		t.Errorf("no 1990s crime: %+v", eras.Journeys)
	}
}

// TestUIJourneys: Journeys › Directors › Michael Mann from the header;
// Start plays his first film; the Journeys page then offers it with the
// next one, and the journey page says where Dana is.
func TestUIJourneys(t *testing.T) {
	s := journeysEnv(t)
	dana := s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.click(`nav.sections a[href="/journeys"]`)
	b.see("Journeys")
	b.wait(`!!document.querySelector('a[data-kind="director"]') && !!document.querySelector('a[data-kind="actor"]') && !document.querySelector('a[data-kind="era"]')`)
	b.wait(`!document.querySelector('#journeys-continue')`)
	// Each kind names its biggest journeys under a running film strip.
	b.wait(`document.querySelector('a[data-kind="director"] .examples')?.textContent.includes("Michael Mann") && document.querySelectorAll('a[data-kind="director"] .reel img').length > 0`)
	b.wait(`!!document.querySelector('[data-pick] .btn.primary')`)
	b.click(`a[data-kind="director"]`)
	b.wait(`location.pathname === "/journeys/director"`)
	b.see("Michael Mann")
	b.see("3 titles directed by Michael Mann")
	b.click(`a[data-journey="director-nm0000520"]`)
	b.wait(`location.pathname === "/journey/director-nm0000520"`)
	// Breadcrumbs lead back; the titles are in release order.
	b.wait(`[...document.querySelectorAll('.crumbs a')].map(a => a.getAttribute("href")).join(" ") === "/journeys /journeys/director"`)
	b.wait(`[...document.querySelectorAll('.steps .name')].map(a => a.textContent).join(", ") === "Thief, Heat, Collateral"`)

	b.clickText("Start")
	b.wait(`location.pathname === "/watch/tt0083190"`)

	b.open("/journeys")
	b.wait(`!!document.querySelector('#journeys-continue')`)
	b.wait(`!!document.querySelector('[aria-labelledby="journeys-continue"] a.next[href="/watch/tt0083190"]')`)
	b.see("0 of 3")
	b.click(`[aria-labelledby="journeys-continue"] a.which`)
	b.wait(`location.pathname === "/journey/director-nm0000520"`)
	b.see("Continue: Thief")
	// The road: Thief watched is checked and the road to it painted;
	// Heat is next.
	if code := s.do(http.MethodPut, "/api/progress/tt0083190", dana, map[string]int64{"position_ms": 60000, "duration_ms": 60000}, nil); code != 200 {
		t.Fatalf("progress: %d", code) // played to the end (the player saved a part-way position when Start opened it)
	}
	b.open("/journey/director-nm0000520")
	b.wait(`!!document.querySelector('[data-road] li.seen[data-step="tt0083190"] .node svg') && !!document.querySelector('[data-road] li.next[data-step="tt0113277"]') && !!document.querySelector('[data-road] path.done')`)
	b.wait(`!document.querySelector('[data-finish]')`)
	b.eval(`new Promise(r => { document.querySelector('[data-road]').scrollIntoView(); setTimeout(() => r(true), 1700) })`)
	b.shot("road")
	b.see("Leave this journey")
	b.clickText("Leave this journey")
	b.see("Start")
	b.wait(`!document.querySelector('.mine')`)

	// The tab bar has it on a phone.
	pb := s.browser(phone)
	pb.as("Dana")
	pb.click(`.tabbar a[href="/journeys"]`)
	pb.wait(`location.pathname === "/journeys"`)
	pb.wait(`!!document.querySelector('a[data-kind="director"]')`)
	pb.noHorizontalScroll()
	pb.open("/journey/director-nm0000520")
	pb.see("Michael Mann")
	pb.wait(`document.querySelectorAll('[data-road] li').length === 3`)
	pb.noHorizontalScroll()
	pb.eval(`(document.querySelector('[data-road]').scrollIntoView(), true)`)
	pb.shot("road-phone")
}

// TestUIJourneyPortraits: a person's journey is framed like a poster
// (taller than wide), on the kind's page and its own; a kind's tile stays
// wide.
func TestUIJourneyPortraits(t *testing.T) {
	s := journeysEnv(t)
	b := s.browser(desktop)
	b.as("Guest")
	tall := func(sel string) string {
		return `(() => { const r = document.querySelector(` + jsString(sel) + `)?.getBoundingClientRect(); return !!r && r.height > r.width * 1.4 })()`
	}
	b.open("/journeys")
	b.wait(`(() => { const r = document.querySelector('a[data-kind="director"] .strip')?.getBoundingClientRect(); return !!r && r.width > r.height })()`)
	b.wait(tall(`[data-pick] .collage`)) // tonight's journey, framed like a poster
	b.open("/journeys/director")
	b.wait(tall(`a[data-journey="director-nm0000520"] .collage`))
	b.open("/journeys/actor")
	b.wait(tall(`a.card .collage`))
	b.open("/journey/director-nm0000520")
	b.wait(tall(`.pic .collage`))
	pb := s.browser(phone)
	pb.as("Guest")
	pb.open("/journeys/director")
	pb.wait(tall(`a.card .collage`))
	pb.noHorizontalScroll()
}

// TestSeriesPage: the API's series with the profile's place in them, and
// the page: in the header, "Your series" with a button that plays the next
// episode, the filters and sort in the URL.
func TestSeriesPage(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	type card struct {
		Title    summaryJSON `json:"title"`
		Seasons  int         `json:"seasons"`
		Episodes int         `json:"episodes"`
		Watched  int         `json:"watched"`
		Status   string      `json:"status"`
		Next     *struct {
			VideoID string `json:"video_id"`
			Season  int    `json:"season"`
			Number  int    `json:"number"`
		} `json:"next"`
	}
	read := func() card {
		t.Helper()
		var out struct {
			Series []card `json:"series"`
		}
		s.get("/api/series", dana, http.StatusOK, &out)
		if len(out.Series) != 1 || out.Series[0].Title.ID != "tt0903747" {
			t.Fatalf("series: %+v", out.Series)
		}
		return out.Series[0]
	}
	if c := read(); c.Status != "not-started" || c.Seasons != 1 || c.Episodes != 1 || c.Watched != 0 || c.Next == nil || c.Next.VideoID != "tt0903747-s01e04" {
		t.Errorf("not started: %+v", c)
	}
	s.do(http.MethodPut, "/api/progress/tt0903747-s01e04", dana, map[string]int64{"position_ms": 500, "duration_ms": 2000}, nil)
	if c := read(); c.Status != "watching" || c.Next == nil || c.Next.Season != 1 || c.Next.Number != 4 {
		t.Errorf("part way: %+v", c)
	}

	b := s.browser(desktop)
	b.as("Dana")
	b.click(`nav.sections a[href="/series"]`)
	b.wait(`location.pathname === "/series"`)
	b.see("Your series")
	b.wait(`!!document.querySelector('[aria-labelledby="series-yours"] a.card[href="/title/tt0903747?season=1"]')`)
	b.see("S1 E4")
	b.wait(`!!document.querySelector('a[data-series="tt0903747"]')`)
	b.click(`a.pill[href="/series?status=finished"]`)
	b.wait(`location.search === "?status=finished" && !document.querySelector('a[data-series]')`)
	b.see("No series here.")
	b.click(`a.pill[href="/series?status=watching"]`)
	b.wait(`!!document.querySelector('a[data-series="tt0903747"]')`)
	b.open("/series")
	b.click(`a[data-next="tt0903747-s01e04"]`)
	b.wait(`location.pathname === "/watch/tt0903747-s01e04"`)

	// Watched to the end: finished, no longer in "Your series".
	s.do(http.MethodPut, "/api/progress/tt0903747-s01e04", dana, map[string]int64{"position_ms": 1990, "duration_ms": 2000}, nil)
	if c := read(); c.Status != "finished" || c.Next != nil || c.Watched != 1 {
		t.Errorf("finished: %+v", c)
	}
	b.open("/series")
	b.wait(`!!document.querySelector('a[data-series="tt0903747"]') && !document.querySelector('#series-yours')`)

	pb := s.browser(phone)
	pb.as("Dana")
	pb.click(`.tabbar a[href="/series"]`)
	pb.wait(`location.pathname === "/series"`)
	pb.wait(`!!document.querySelector('a[data-series="tt0903747"]')`)
	pb.noHorizontalScroll()
}

// TestUIJourneyPick: tonight's journey starts with one click: it becomes
// the profile's and its first title plays; then another is picked.
func TestUIJourneyPick(t *testing.T) {
	s := journeysEnv(t)
	dana := s.newProfile("Dana")
	var home journeysHomeJSON
	s.get("/api/journeys", dana, http.StatusOK, &home)
	if home.Pick == nil || home.Pick.Next == nil {
		t.Fatalf("no pick: %+v", home.Pick)
	}
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/journeys")
	b.wait(`document.querySelector('[data-pick]')?.dataset.pick === ` + jsString(home.Pick.ID))
	b.click(`[data-pick] .btn.primary`)
	b.wait(`location.pathname !== "/journeys"`)
	var after journeysHomeJSON
	s.get("/api/journeys", dana, http.StatusOK, &after)
	if len(after.Continue) != 1 || after.Continue[0].ID != home.Pick.ID {
		t.Errorf("the pick is not the profile's after Start: %+v", after.Continue)
	}
	if after.Pick != nil && after.Pick.ID == home.Pick.ID {
		t.Errorf("the started journey is still the pick")
	}
}
