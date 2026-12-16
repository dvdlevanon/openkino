package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// waitingEnv is a root with Heat and Breaking Bad S01E04 in the library,
// both waiting for their encode, and catalog.db built.
func waitingEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	return e
}

type queueJSON struct {
	Items []struct {
		VideoID string `json:"video_id"`
		TitleID string `json:"title_id"`
		Title   string `json:"title"`
		Ordered bool   `json:"ordered"`
	} `json:"items"`
}

func (q queueJSON) ids() string {
	var out []string
	for _, it := range q.Items {
		out = append(out, it.VideoID)
	}
	return strings.Join(out, " ")
}

// TestAPIEncodeQueue: the queue lists what waits, takes a new order, and
// refuses a video that does not wait.
func TestAPIEncodeQueue(t *testing.T) {
	e := waitingEnv(t)
	s := e.serve()
	var q queueJSON
	s.get("/api/encode-queue", guest, http.StatusOK, &q)
	if len(q.Items) != 2 || q.Items[0].Title == "" {
		t.Fatalf("queue: %+v", q)
	}
	want := "tt0903747-s01e04 tt0113277"
	if code := s.do(http.MethodPut, "/api/encode-queue", guest, map[string][]string{"video_ids": strings.Fields(want)}, &q); code != http.StatusOK || q.ids() != want || !q.Items[0].Ordered {
		t.Fatalf("put: %d %+v", code, q)
	}
	if r := e.Run("queue", "--ids"); strings.Join(strings.Fields(r.Stdout), " ") != want {
		t.Errorf("openkino queue does not follow the UI's order: %q", r.Stdout)
	}
	if code := s.do(http.MethodPut, "/api/encode-queue", guest, map[string][]string{"video_ids": {"tt9999999"}}, nil); code != http.StatusBadRequest {
		t.Errorf("an unknown video: %d", code)
	}
	s.stop()

	// Encoded, a video leaves the queue.
	e.encodeAll()
	s = e.serve()
	s.get("/api/encode-queue", guest, http.StatusOK, &q)
	if len(q.Items) != 0 {
		t.Errorf("queue after encoding: %+v", q)
	}
}

// TestUIEncodeQueue: the queue page lists the waiting videos and moves one
// to the top; a title page puts its video first with "Encode next".
func TestUIEncodeQueue(t *testing.T) {
	e := waitingEnv(t)
	s := e.serve()
	var q queueJSON
	s.get("/api/encode-queue", guest, http.StatusOK, &q)
	last := q.Items[1]

	b := s.browser(desktop)
	b.as("Guest")
	b.click(`header a[aria-label="Queues"]`)
	b.wait(`location.pathname === "/queue"`)
	b.see("Encode queue")
	b.see("2 waiting")
	// By place and link, not by name: which of the two waits last varies,
	// and the page writes an episode its own way (S1 E4).
	b.click(`ol li:last-child .moves button[aria-label$="to the top"]`)
	b.wait(`document.querySelector("ol li .t")?.getAttribute("href") === ` + jsString("/title/"+last.TitleID))
	if r := e.Run("queue", "--ids"); strings.Fields(r.Stdout)[0] != last.VideoID {
		t.Errorf("after Top, the queue is %q", r.Stdout)
	}

	// The other title, from its page.
	other := q.Items[0]
	b.open("/title/" + other.TitleID)
	b.see("waiting to be converted")
	b.clickText("Encode next")
	b.see("Next in line.")
	if r := e.Run("queue", "--ids"); strings.Fields(r.Stdout)[0] != other.VideoID {
		t.Errorf("after Encode next, the queue is %q", r.Stdout)
	}
}

// TestUISubtitleQueue: the subtitle searches a quota left queued are on
// the queues page, in their own tab, with the reason they wait.
func TestUISubtitleQueue(t *testing.T) {
	e := quotaEnv(t)
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s := e.serve()
	var q struct {
		Items []struct {
			VideoID  string `json:"video_id"`
			Title    string `json:"title"`
			Language string `json:"language"`
			Message  string `json:"message"`
		} `json:"items"`
	}
	s.get("/api/subtitle-queue", guest, http.StatusOK, &q)
	if len(q.Items) != 2 || q.Items[0].VideoID != "tt0113277" || q.Items[0].Title != "Heat" || q.Items[0].Message == "" {
		t.Fatalf("subtitle queue: %+v", q)
	}

	b := s.browser(desktop)
	b.as("Guest")
	b.click(`header a[aria-label="Queues"]`)
	b.see("Encode queue")
	b.click(`a[href="/queue?show=subtitles"]`)
	b.see("2 waiting")
	b.see("Heat")
	b.see("quota")
	b.noHorizontalScroll()
}
