package e2e

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

type copyJSON struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	Dir        string `json:"dir"`
	Status     string `json:"status"`
	DoneBytes  int64  `json:"done_bytes"`
	TotalBytes int64  `json:"total_bytes"`
	FilesDone  int    `json:"files_done"`
	Files      int    `json:"files"`
	Error      string `json:"error"`
}

type driveFolderJSON struct {
	Path     string   `json:"path"`
	Parent   string   `json:"parent"`
	Folders  []string `json:"folders"`
	Writable bool     `json:"writable"`
	Free     uint64   `json:"free"`
}

// usbEnv: the library, served, with drives.roots a folder holding a
// "plugged-in" USB stick.
func usbEnv(t *testing.T) (s *server, e *env, root, usb string) {
	t.Helper()
	e = libraryEnv(t)
	root = filepath.Join(t.TempDir(), "media")
	usb = filepath.Join(root, "david", "USB")
	if err := os.MkdirAll(usb, 0o755); err != nil {
		t.Fatal(err)
	}
	e.WriteConfig(e.Config() + "\ndrives:\n  roots: [" + root + "]\n")
	return e.serve(), e, root, usb
}

// waitCopy waits for a copy to finish and returns it.
func waitCopy(t *testing.T, s *server, id int64) copyJSON {
	t.Helper()
	var got copyJSON
	until(t, "the copy to finish", func() bool {
		var all []copyJSON
		s.get("/api/copies", 0, http.StatusOK, &all)
		for _, c := range all {
			if c.ID == id {
				got = c
			}
		}
		return got.Status == "done" || got.Status == "failed" || got.Status == "cancelled"
	})
	return got
}

// firstTime is the first cue's start in a subtitle file, as written.
func firstTime(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(\d\d:\d\d:\d\d[.,]\d\d\d) -->`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf("%s: no cue in %q", path, b)
	}
	return strings.Replace(m[1], ",", ".", 1)
}

// TestAPICopyToDrive: the folder picker sees only the drive roots; a movie
// goes to a USB folder with its chosen subtitle as SRT, synced, and the
// other languages' subtitles; a season goes in Show/Season folders; bad
// targets are refused.
func TestAPICopyToDrive(t *testing.T) {
	s, e, root, usb := usbEnv(t)
	dana := s.newProfile("Dana")

	var drives struct {
		Roots []string `json:"roots"`
	}
	s.get("/api/drives", dana, http.StatusOK, &drives)
	if !slices.Equal(drives.Roots, []string{root}) {
		t.Errorf("roots: %v", drives.Roots)
	}
	var f driveFolderJSON
	s.get("/api/drives/folder?path="+url.QueryEscape(filepath.Dir(usb)), dana, http.StatusOK, &f)
	if !slices.Equal(f.Folders, []string{"USB"}) || f.Parent != root {
		t.Errorf("folder: %+v", f)
	}
	// Nothing outside the roots: the library, a way up, a relative path.
	for _, p := range []string{e.Root, root + "/..", "library"} {
		s.get("/api/drives/folder?path="+url.QueryEscape(p), dana, http.StatusNotFound, nil)
	}
	// A new folder for the friend.
	if code := s.do(http.MethodPost, "/api/drives/folder", dana, map[string]string{"path": usb, "name": "For Noa"}, &f); code != http.StatusCreated || f.Path != filepath.Join(usb, "For Noa") || !f.Writable {
		t.Fatalf("mkdir: %d %+v", code, f)
	}
	if code := s.do(http.MethodPost, "/api/drives/folder", dana, map[string]string{"path": e.Root, "name": "x"}, nil); code != http.StatusNotFound {
		t.Errorf("mkdir outside: %d", code)
	}

	// Heat, its Hebrew subtitle chosen and 1.5 s late.
	he := "subs/he.opensubtitles-102.vtt"
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/choice", dana, map[string]string{"language": "he", "file": he}, nil); code != 200 {
		t.Fatalf("choice: %d", code)
	}
	sync := map[string]any{"file": he, "anchors": []map[string]any{{"at_ms": 0, "offset_ms": 1500, "mode": "hold"}}}
	if code := s.do(http.MethodPut, "/api/subtitles/tt0113277/sync", dana, sync, nil); code != 200 {
		t.Fatalf("sync: %d", code)
	}
	var v playerVideo
	s.get("/api/videos/tt0113277", dana, http.StatusOK, &v)
	var c copyJSON
	dest := filepath.Join(usb, "For Noa")
	if code := s.do(http.MethodPost, "/api/copies", dana, map[string]any{"id": "tt0113277", "dir": dest}, &c); code != http.StatusAccepted || c.Label != "Heat (1995)" {
		t.Fatalf("copy: %d %+v", code, c)
	}
	c = waitCopy(t, s, c.ID)
	if c.Status != "done" || c.DoneBytes != c.TotalBytes || c.FilesDone != c.Files {
		t.Fatalf("copy: %+v", c)
	}
	names, _ := filepath.Glob(filepath.Join(dest, "*"))
	for i := range names {
		names[i] = filepath.Base(names[i])
	}
	// The video, the chosen Hebrew one alone, every other language's.
	want := []string{"Heat (1995).he.srt", "Heat (1995).mp4"}
	for _, sub := range v.Subtitles {
		if sub.Language != "he" {
			want = append(want, "Heat (1995)."+sub.Language+".srt") // one each in this library
		}
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Errorf("on the drive: %v\nwant %v", names, want)
	}
	lib := filepath.Join(e.Root, "library", "movies")
	vids, _ := filepath.Glob(filepath.Join(lib, "*", "video.mp4"))
	if len(vids) != 1 {
		t.Fatalf("library video: %v", vids)
	}
	a, _ := os.Stat(vids[0])
	b, _ := os.Stat(filepath.Join(dest, "Heat (1995).mp4"))
	if a == nil || b == nil || a.Size() != b.Size() {
		t.Errorf("the video differs in size: %v %v", a, b)
	}
	orig, _ := time.Parse("15:04:05.000", firstTime(t, filepath.Join(filepath.Dir(vids[0]), filepath.FromSlash(he))))
	got, _ := time.Parse("15:04:05.000", firstTime(t, filepath.Join(dest, "Heat (1995).he.srt")))
	if d := got.Sub(orig); d != 1500*time.Millisecond {
		t.Errorf("the Hebrew subtitle moved by %v, want 1.5s", d)
	}
	// Still in the library.
	if _, err := os.Stat(vids[0]); err != nil {
		t.Errorf("the library lost the video: %v", err)
	}

	// Breaking Bad's first season, in its own folders.
	if code := s.do(http.MethodPost, "/api/copies", dana, map[string]any{"id": "tt0903747", "season": 1, "dir": usb}, &c); code != http.StatusAccepted || c.Label != "Breaking Bad (2008) S01" {
		t.Fatalf("season: %d %+v", code, c)
	}
	if c = waitCopy(t, s, c.ID); c.Status != "done" {
		t.Fatalf("season: %+v", c)
	}
	eps, _ := filepath.Glob(filepath.Join(usb, "Breaking Bad (2008)", "Season 01", "Breaking Bad S01E04*.mp4"))
	if len(eps) != 1 {
		t.Errorf("episode: %v", eps)
	}

	// Refused: a folder outside, an unknown title or season.
	for _, bad := range []map[string]any{
		{"id": "tt0113277", "dir": e.Root},
		{"id": "tt9999999", "dir": usb},
		{"id": "tt0903747", "season": 9, "dir": usb},
	} {
		if code := s.do(http.MethodPost, "/api/copies", dana, bad, nil); code != http.StatusNotFound {
			t.Errorf("%v: %d", bad, code)
		}
	}
	// A finished copy leaves the list when deleted.
	if code := s.do(http.MethodDelete, "/api/copies/1", 0, nil, nil); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	var all []copyJSON
	s.get("/api/copies", 0, http.StatusOK, &all)
	if len(all) != 1 || all[0].ID != 2 {
		t.Errorf("after delete: %+v", all)
	}
	if code := s.do(http.MethodDelete, "/api/copies/99", 0, nil, nil); code != http.StatusNotFound {
		t.Errorf("delete unknown: %d", code)
	}
}

// TestUICopyToDrive: "Copy to USB" on a movie's page opens a dialog that
// shows the plugged-in drive; inside it a new folder is made and the movie
// copied there. The top bar's copies button shows the copy, and so does the
// queue page. A season copies from the series page; a phone has no
// sideways scroll in the dialog.
func TestUICopyToDrive(t *testing.T) {
	s, _, root, usb := usbEnv(t)
	// The test's "drive" is a folder, not a mount: browse to it from the root.
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/title/tt0113277")
	b.click(`button[data-copy-to="tt0113277"]`)
	b.wait(`!!document.querySelector("[data-copy-dialog]")`)
	b.see("No drive is plugged in yet")
	b.shot("drives")
	b.clickText(root)
	b.click(`[data-folder="david"]`)
	b.click(`[data-folder="USB"]`)
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(usb))
	b.click(`[data-new-folder]`)
	b.typeInto(`input[name="new-folder"]`, "For Noa")
	b.clickText("Make")
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(filepath.Join(usb, "For Noa")))
	b.shot("folder")
	b.click(`[data-copy-here]`)
	b.see("Copying. Its progress is in the top bar")
	b.clickText("OK")
	b.wait(`!document.querySelector("[data-copy-dialog]")`)

	// The top bar: the copy, done.
	b.click(`[data-copies]`)
	b.wait(`!!document.querySelector('[data-copy][data-status="done"]')`)
	b.see("safe to unplug")
	b.shot("done")
	if _, err := os.Stat(filepath.Join(usb, "For Noa", "Heat (1995).mp4")); err != nil {
		t.Errorf("the movie is not on the drive: %v", err)
	}
	// Back up the tree stops at the root.
	b.open("/title/tt0113277")
	b.click(`button[data-copy-to="tt0113277"]`)
	b.clickText(root)
	b.click(`[data-up]`)
	b.see("Plug a USB drive into the box")
	b.eval(`(document.querySelector("[data-copy-dialog] .x").click(), true)`)

	// A season, from the series page.
	b.open("/title/tt0903747")
	b.click(`button[data-copy-to="tt0903747"][data-season="1"]`)
	b.clickText(root)
	b.click(`[data-folder="david"]`)
	b.click(`[data-folder="USB"]`)
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(usb))
	b.click(`[data-copy-here]`)
	b.see("Copying.")
	// The queue page lists both.
	b.open("/queue?show=copies")
	b.wait(`document.querySelectorAll('[data-copy][data-status="done"]').length === 2`)
	if eps, _ := filepath.Glob(filepath.Join(usb, "Breaking Bad (2008)", "Season 01", "*.mp4")); len(eps) != 1 {
		t.Errorf("the season on the drive: %v", eps)
	}
	b.see("Breaking Bad (2008) S01")
	b.shot("queue")

	pb := s.browser(phone)
	pb.as("Dana")
	pb.open("/title/tt0113277")
	pb.click(`button[data-copy-to="tt0113277"]`)
	pb.clickText(root)
	pb.wait(`!!document.querySelector('[data-folder="david"]')`)
	pb.noHorizontalScroll()
	pb.shot("phone")
}
