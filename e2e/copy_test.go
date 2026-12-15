package e2e

import (
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/testkit"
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

// usbEnv: Heat and an episode of Breaking Bad, with metadata in Hebrew
// (the default) and English, served; drives.roots is a folder holding a "plugged-in" USB
// stick.
func usbEnv(t *testing.T) (s *server, e *env, root, usb string) {
	t.Helper()
	e = newEnv(t)
	root = filepath.Join(t.TempDir(), "media")
	usb = filepath.Join(root, "david", "USB")
	if err := os.MkdirAll(usb, 0o755); err != nil {
		t.Fatal(err)
	}
	e.WriteConfig(strings.Replace(e.Config(), "metadata: [en]", "metadata: [he, en]", 1) + "\ndrives:\n  roots: [" + root + "]\n")
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	e.encodeAll()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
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
	if code := s.do(http.MethodPut, "/api/profiles/"+strconv.FormatInt(dana, 10)+"/metadata-language", dana, map[string]string{"language": "en"}, nil); code != http.StatusOK {
		t.Fatalf("Dana's metadata language: %d", code)
	}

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
	// What the dialog offers: the names in English (Dana's) and Hebrew,
	// and the subtitles, the chosen Hebrew one ticked.
	var pv struct {
		NameLang string `json:"name_lang"`
		Names    []struct {
			Lang, Label, Folder, File string
		} `json:"names"`
		Videos    int `json:"videos"`
		Subtitles []struct {
			File      string `json:"file"`
			Language  string `json:"language"`
			Confirmed bool   `json:"confirmed"`
			Videos    int    `json:"videos"`
			Default   bool   `json:"default"`
		} `json:"subtitles"`
	}
	s.get("/api/copies/preview?id=tt0113277&subs=he", dana, http.StatusOK, &pv)
	if pv.NameLang != "en" || len(pv.Names) != 2 || pv.Names[0].Label != "Heat (1995)" || pv.Names[0].Folder != "Heat (1995)" ||
		pv.Names[0].File != "Heat (1995).mp4" || pv.Names[1].Lang != "he" || pv.Names[1].Label == "Heat (1995)" || pv.Videos != 1 {
		t.Errorf("names: %+v", pv)
	}
	var en string
	defaults := 0
	for i, sub := range pv.Subtitles {
		if sub.Default {
			defaults++
			if i != 0 || sub.File != he || !sub.Confirmed {
				t.Errorf("the default: %d %+v", i, sub)
			}
		}
		if sub.Language == "en" {
			en = sub.File
		}
	}
	if defaults != 1 || en == "" {
		t.Errorf("subtitles: %+v", pv.Subtitles)
	}
	// English asked for: its version is the default.
	s.get("/api/copies/preview?id=tt0113277&subs=en", dana, http.StatusOK, &pv)
	if !pv.Subtitles[0].Default || pv.Subtitles[0].File != en {
		t.Errorf("English default: %+v", pv.Subtitles)
	}

	// Heat with its Hebrew subtitle alone: a folder of its own, the
	// subtitle named as the movie so players take it by themselves.
	var c copyJSON
	dest := filepath.Join(usb, "For Noa")
	if code := s.do(http.MethodPost, "/api/copies", dana, map[string]any{"id": "tt0113277", "dir": dest, "files": []string{he}}, &c); code != http.StatusAccepted || c.Label != "Heat (1995)" {
		t.Fatalf("copy: %d %+v", code, c)
	}
	c = waitCopy(t, s, c.ID)
	if c.Status != "done" || c.DoneBytes != c.TotalBytes || c.FilesDone != 2 || c.Files != 2 {
		t.Fatalf("copy: %+v", c)
	}
	if got := onDrive(dest); !slices.Equal(got, []string{"Heat (1995)/Heat (1995).mp4", "Heat (1995)/Heat (1995).srt"}) {
		t.Errorf("on the drive: %v", got)
	}
	lib := filepath.Join(e.Root, "library", "movies")
	vids, _ := filepath.Glob(filepath.Join(lib, "*", "video.mp4"))
	if len(vids) != 1 {
		t.Fatalf("library video: %v", vids)
	}
	a, _ := os.Stat(vids[0])
	b, _ := os.Stat(filepath.Join(dest, "Heat (1995)", "Heat (1995).mp4"))
	if a == nil || b == nil || a.Size() != b.Size() {
		t.Errorf("the video differs in size: %v %v", a, b)
	}
	orig, _ := time.Parse("15:04:05.000", firstTime(t, filepath.Join(filepath.Dir(vids[0]), filepath.FromSlash(he))))
	got, _ := time.Parse("15:04:05.000", firstTime(t, filepath.Join(dest, "Heat (1995)", "Heat (1995).srt")))
	if d := got.Sub(orig); d != 1500*time.Millisecond {
		t.Errorf("the Hebrew subtitle moved by %v, want 1.5s", d)
	}
	// Still in the library.
	if _, err := os.Stat(vids[0]); err != nil {
		t.Errorf("the library lost the video: %v", err)
	}

	// Named in Hebrew, two subtitles: named by language.
	heName := pv.Names[1].Label
	if code := s.do(http.MethodPost, "/api/copies", dana, map[string]any{"id": "tt0113277", "dir": dest, "name_lang": "he", "files": []string{he, en}}, &c); code != http.StatusAccepted || c.Label != heName {
		t.Fatalf("Hebrew names: %d %+v", code, c)
	}
	if c = waitCopy(t, s, c.ID); c.Status != "done" {
		t.Fatalf("Hebrew names: %+v", c)
	}
	if got := onDrive(filepath.Join(dest, heName)); !slices.Equal(got, []string{heName + ".en.srt", heName + ".he.srt", heName + ".mp4"}) {
		t.Errorf("Hebrew names: %v", got)
	}

	// Breaking Bad's first season, in its own folders.
	pv.Subtitles = nil
	s.get("/api/copies/preview?id=tt0903747&season=1", dana, http.StatusOK, &pv)
	if pv.Videos != 1 || len(pv.Subtitles) == 0 || pv.Subtitles[0].File != "" || pv.Subtitles[0].Videos != 1 || !pv.Subtitles[0].Default || pv.Subtitles[0].Language != "he" {
		t.Errorf("season preview: %+v", pv)
	}
	if code := s.do(http.MethodPost, "/api/copies", dana, map[string]any{"id": "tt0903747", "season": 1, "dir": usb, "languages": []string{"he"}}, &c); code != http.StatusAccepted || c.Label != "Breaking Bad (2008) S01" {
		t.Fatalf("season: %d %+v", code, c)
	}
	if c = waitCopy(t, s, c.ID); c.Status != "done" {
		t.Fatalf("season: %+v", c)
	}
	if got := onDrive(filepath.Join(usb, "Breaking Bad (2008)")); len(got) != 2 || !strings.HasPrefix(got[0], "Season 01/Breaking Bad S01E04") ||
		strings.TrimSuffix(got[0], ".mp4") != strings.TrimSuffix(got[1], ".srt") {
		t.Errorf("the season: %v", got)
	}

	// Refused: a folder outside, an unknown title or season, a language
	// not fetched, a subtitle the video has not.
	for _, bad := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"id": "tt0113277", "dir": e.Root}, http.StatusNotFound},
		{map[string]any{"id": "tt9999999", "dir": usb}, http.StatusNotFound},
		{map[string]any{"id": "tt0903747", "season": 9, "dir": usb}, http.StatusNotFound},
		{map[string]any{"id": "tt0113277", "dir": usb, "name_lang": "fr"}, http.StatusBadRequest},
		{map[string]any{"id": "tt0113277", "dir": usb, "files": []string{"subs/x.vtt"}}, http.StatusBadRequest},
	} {
		if code := s.do(http.MethodPost, "/api/copies", dana, bad.body, nil); code != bad.code {
			t.Errorf("%v: %d", bad.body, code)
		}
	}
	s.get("/api/copies/preview?id=tt9999999", dana, http.StatusNotFound, nil)
	// A finished copy leaves the list when deleted.
	if code := s.do(http.MethodDelete, "/api/copies/1", 0, nil, nil); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	var all []copyJSON
	s.get("/api/copies", 0, http.StatusOK, &all)
	if len(all) != 2 || all[0].ID != 2 {
		t.Errorf("after delete: %+v", all)
	}
	if code := s.do(http.MethodDelete, "/api/copies/99", 0, nil, nil); code != http.StatusNotFound {
		t.Errorf("delete unknown: %d", code)
	}
}

// TestUICopyToDrive: "Copy to USB" on a movie's page opens a dialog: the
// names' language (switched to English), the subtitles with the one shown
// when watching ticked, then the drive's folders; a new folder, "Copy
// here", and the movie lands in a folder of its own, its one subtitle
// named as it. The top bar shows the copy, and so does the queue page. The
// player has the button too, and pauses for it; a season copies from the
// series page; a phone has no sideways scroll in the dialog.
func TestUICopyToDrive(t *testing.T) {
	s, _, root, usb := usbEnv(t)
	// The test's "drive" is a folder, not a mount: browse to it from the root.
	s.newProfile("Dana")
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/title/tt0113277")
	b.click(`main button[data-copy-to="tt0113277"]`)
	b.wait(`!!document.querySelector("[data-copy-dialog] [data-made]")`)
	b.see("No drive is plugged in yet")
	// Names in Hebrew (Dana's metadata language), switched to English.
	b.wait(`document.querySelector("[data-made]").dataset.made !== "Heat (1995)/Heat (1995).mp4"`)
	b.eval(`(() => { const s = document.querySelector('select[name="copy-names"]'); s.value = "en"; s.dispatchEvent(new Event("change")); return true })()`)
	b.wait(`document.querySelector("[data-made]").dataset.made === "Heat (1995)/Heat (1995).mp4"`)
	// One subtitle ticked: the Hebrew one, the configured default.
	b.wait(`(() => { const on = [...document.querySelectorAll("[data-sub]")].filter((c) => c.checked); return on.length === 1 && on[0].dataset.sub.startsWith("subs/he.") })()`)
	b.see("One subtitle is named like the video")
	b.shot("options")
	b.clickText(root)
	b.click(`[data-folder="david"]`)
	b.click(`[data-folder="USB"]`)
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(usb))
	b.click(`[data-new-folder]`)
	b.typeInto(`input[name="new-folder"]`, "For Noa")
	b.clickText("Make")
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(filepath.Join(usb, "For Noa")))
	b.shot("folder")
	b.wait(`!document.querySelector("[data-copy-here]").disabled`)
	b.click(`[data-copy-here]`)
	b.see("Copying. Its progress is in the top bar")
	b.clickText("OK")
	b.wait(`!document.querySelector("[data-copy-dialog]")`)

	// The top bar: the copy, done.
	b.click(`[data-copies]`)
	b.wait(`!!document.querySelector('[data-copy][data-status="done"]')`)
	b.see("safe to unplug")
	b.shot("done")
	if got := onDrive(filepath.Join(usb, "For Noa")); !slices.Equal(got, []string{"Heat (1995)/Heat (1995).mp4", "Heat (1995)/Heat (1995).srt"}) {
		t.Errorf("on the drive: %v", got)
	}
	// Back up the tree stops at the root.
	b.open("/title/tt0113277")
	b.click(`main button[data-copy-to="tt0113277"]`)
	b.clickText(root)
	b.click(`[data-up]`)
	b.see("Plug a USB drive into the box")
	b.eval(`(document.querySelector("[data-copy-dialog] .x").click(), true)`)

	// From the player: it pauses, the dialog opens over it.
	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector("video") && document.querySelector("video").readyState > 0`)
	b.eval(`(document.querySelector("video").play().catch(() => {}), true)`)
	b.click(`.player button[data-copy-to="tt0113277"]`)
	b.wait(`!!document.querySelector("[data-copy-dialog] [data-made]") && document.querySelector("video").paused`)
	b.shot("player")
	b.eval(`(document.querySelector("[data-copy-dialog] .x").click(), true)`)
	b.wait(`!document.querySelector("[data-copy-dialog]")`)

	// A season, from the series page: subtitles by language.
	b.open("/title/tt0903747")
	b.click(`button[data-copy-to="tt0903747"][data-season="1"]`)
	b.wait(`document.querySelector('[data-sub="he"]')?.checked === true`)
	b.see("1 episode")
	b.clickText(root)
	b.click(`[data-folder="david"]`)
	b.click(`[data-folder="USB"]`)
	b.wait(`document.querySelector("[data-path]")?.dataset.path === ` + jsString(usb))
	b.wait(`!document.querySelector("[data-copy-here]").disabled`)
	b.click(`[data-copy-here]`)
	b.see("Copying.")
	// The queue page lists both.
	b.open("/queue?show=copies")
	b.wait(`document.querySelectorAll('[data-copy][data-status="done"]').length === 2`)
	if got := onDrive(usb); len(got) != 4 || !strings.HasSuffix(got[1], ".srt") {
		t.Errorf("the season on the drive: %v", got)
	}
	b.shot("queue")

	pb := s.browser(phone)
	pb.as("Dana")
	pb.open("/title/tt0113277")
	pb.click(`main button[data-copy-to="tt0113277"]`)
	pb.clickText(root)
	pb.wait(`!!document.querySelector('[data-folder="david"]')`)
	pb.noHorizontalScroll()
	pb.shot("phone")
}

// onDrive lists the files under dir, relative, sorted.
func onDrive(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}
