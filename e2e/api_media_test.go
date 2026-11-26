package e2e

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fetched is an answer, read and closed.
type fetched struct {
	StatusCode int
	Header     http.Header
}

func fetch(t *testing.T, url string, header map[string]string) (fetched, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return fetched{StatusCode: resp.StatusCode, Header: resp.Header}, body
}

func TestMediaRanges(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	file, err := os.ReadFile(e.Path("library", "movies", "heat-1995-tt0113277", "video.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	url := s.URL + "/media/tt0113277/video"

	resp, body := fetch(t, url, nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "video/mp4" || resp.Header.Get("Accept-Ranges") != "bytes" ||
		!bytes.Equal(body, file) || resp.Header.Get("Cache-Control") == "" || resp.Header.Get("ETag") == "" {
		t.Fatalf("whole file: %d %v (%d of %d bytes)", resp.StatusCode, resp.Header, len(body), len(file))
	}
	etag := resp.Header.Get("ETag")

	resp, body = fetch(t, url, map[string]string{"Range": "bytes=100-199"})
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(body, file[100:200]) ||
		resp.Header.Get("Content-Range") != fmt.Sprintf("bytes 100-199/%d", len(file)) {
		t.Errorf("range: %d %v", resp.StatusCode, resp.Header)
	}
	resp, body = fetch(t, url, map[string]string{"Range": "bytes=-50"})
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(body, file[len(file)-50:]) {
		t.Errorf("suffix range: %d", resp.StatusCode)
	}
	resp, _ = fetch(t, url, map[string]string{"Range": fmt.Sprintf("bytes=%d-", len(file)+10)})
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("past the end: %d", resp.StatusCode)
	}
	resp, _ = fetch(t, url, map[string]string{"If-None-Match": etag})
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", resp.StatusCode)
	}

	// Subtitles: WebVTT, only the video's own.
	resp, body = fetch(t, s.URL+"/media/tt0113277/subs/he.opensubtitles-102.vtt", nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/vtt; charset=utf-8" || !strings.HasPrefix(string(body), "WEBVTT") {
		t.Errorf("subtitle: %d %v", resp.StatusCode, resp.Header)
	}
	for _, p := range []string{
		"/media/tt0113277/subs/he.opensubtitles-999.vtt",
		"/media/tt0113277/subs/..%2Fmeta.json",
		"/media/tt9999999/video",
	} {
		if resp, _ := fetch(t, s.URL+p, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: %d", p, resp.StatusCode)
		}
	}

	// Pictures: originals and resized copies, of titles, episodes, people, companies.
	for path, ct := range map[string]string{
		"/img/title/tt0113277/poster.jpg":             "image/jpeg",
		"/img/title/tt0113277/poster-200.jpg":         "image/jpeg",
		"/img/title/tt0113277/backdrop-1280.jpg":      "image/jpeg",
		"/img/title/tt0903747/poster-400.jpg":         "image/jpeg",
		"/img/episode/tt0903747-s01e04/still-400.jpg": "image/jpeg",
		"/img/person/nm0000134/photo-200.jpg":         "image/jpeg",
		"/img/company/tmdb-508/logo.png":              "image/png",
		"/img/company/tmdb-508/logo-200.png":          "image/png",
	} {
		resp, body := fetch(t, s.URL+path, nil)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != ct || len(body) == 0 {
			t.Errorf("GET %s: %d %s", path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
	for _, p := range []string{
		"/img/title/tt0113277/meta.json",
		"/img/title/tt0113277/..%2F..%2F..%2Fopenkino.yaml",
		"/img/title/tt0113277/still.jpg",  // a movie has none
		"/img/person/nm0000199/photo.jpg", // Pacino has no photo
		"/img/title/tt9999999/poster.jpg",
		"/img/album/tt0113277/poster.jpg",
	} {
		if resp, _ := fetch(t, s.URL+p, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: %d", p, resp.StatusCode)
		}
	}
}

// TestSeekInBrowser loads the video in headless Chromium, seeks, and
// checks the browser got there through range requests.
func TestSeekInBrowser(t *testing.T) {
	browser := findBrowser(t)
	e := libraryEnv(t)
	s := e.serve()

	page := `<!doctype html><meta charset="utf-8"><title>seek</title>
<video id="v" src="` + s.URL + `/media/tt0113277/video" muted preload="auto"></video>
<pre id="r">waiting</pre>
<script>
const v = document.getElementById("v"), r = document.getElementById("r");
v.addEventListener("loadedmetadata", () => { r.textContent = "metadata " + v.duration.toFixed(2); v.currentTime = 1.5; });
v.addEventListener("seeked", () => { r.textContent = "seeked " + v.currentTime.toFixed(2) + " of " + v.duration.toFixed(2); });
v.addEventListener("error", () => { r.textContent = "error " + (v.error && v.error.code) + " " + (v.error && v.error.message); });
</script>`
	ui := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, page)
	}))
	defer ui.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser, "--headless=new", "--no-sandbox", "--disable-gpu", "--mute-audio",
		"--no-first-run", "--user-data-dir="+t.TempDir(), "--autoplay-policy=no-user-gesture-required",
		"--virtual-time-budget=20000", "--dump-dom", ui.URL)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\n%s", browser, err, out)
	}
	m := regexp.MustCompile(`<pre id="r">([^<]*)</pre>`).FindSubmatch(out)
	if m == nil || !strings.HasPrefix(string(m[1]), "seeked 1.50 of 2.0") {
		t.Fatalf("the browser did not seek: %q\n%s", m, s.log())
	}
	// The browser fetched the video with range requests.
	if !regexp.MustCompile(`GET /media/tt0113277/video status=206 .* range="bytes=`).MatchString(s.log()) {
		t.Errorf("no range request in the server log:\n%s", s.log())
	}
}

// TestServeStopsWithStreams: Ctrl-C stops the server at once, even with
// videos streaming to players that stopped reading (paused, or slow),
// and it logs a clean stop.
func TestServeStopsWithStreams(t *testing.T) {
	e := libraryEnv(t)
	s := e.serve()
	// Far bigger than the socket buffers, so the writes block (sparse: cheap).
	if err := os.Truncate(e.Path("library", "movies", "heat-1995-tt0113277", "video.mp4"), 256<<20); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		resp, err := http.Get(s.URL + "/media/tt0113277/video") //nolint:noctx // closed by the server's stop
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if _, err := resp.Body.Read(make([]byte, 1024)); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond) // the server blocks on its writes
	start := time.Now()
	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
	_ = s.cmd.Wait()
	if took := time.Since(start); took > time.Second {
		t.Errorf("stopping took %s", took)
	}
	log := s.log()
	if !strings.Contains(log, "INFO  server   stopped up=") || strings.Contains(log, "ERROR") || strings.Contains(log, "still running") {
		t.Errorf("the log:\n%s", log)
	}
}
