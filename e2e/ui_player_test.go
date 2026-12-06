package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// seekTo pauses the player's video and moves it to sec seconds.
func (b *browser) seekTo(sec float64) {
	b.t.Helper()
	b.wait(`(() => { const v = document.querySelector('video'); return !!v && v.readyState >= 1 })()`)
	b.eval(fmt.Sprintf(`new Promise(r => { const v = document.querySelector('video'); v.pause();
		v.addEventListener('seeked', () => r(true), { once: true }); v.currentTime = %g; })`, sec))
}

// cue waits until the subtitle shown contains text ("" for none).
func (b *browser) cue(text string) {
	b.t.Helper()
	if text == "" {
		b.wait(`!document.querySelector('.cue')`)
		return
	}
	b.wait(`[...document.querySelectorAll('.cue')].some(c => c.textContent.includes(` + jsString(text) + `))`)
}

type playerSub struct {
	File     string `json:"file"`
	Language string `json:"language"`
	Sync     []struct {
		AtMS     int64  `json:"at_ms"`
		OffsetMS int64  `json:"offset_ms"`
		Mode     string `json:"mode"`
	} `json:"sync"`
}

type playerVideo struct {
	Subtitles []playerSub `json:"subtitles"`
	Progress  *struct {
		PositionMS int64 `json:"position_ms"`
	} `json:"progress"`
}

// until polls the server until ok, or fails the test.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestUIPlayer(t *testing.T) {
	s := libraryEnv(t).serve()
	dana := s.newProfile("Dana")
	he := func() playerSub {
		var v playerVideo
		s.get("/api/videos/tt0113277", dana, http.StatusOK, &v)
		for _, sub := range v.Subtitles {
			if sub.Language == "he" {
				return sub
			}
		}
		t.Fatal("no Hebrew subtitle")
		return playerSub{}
	}
	b := s.browser(desktop)
	b.as("Dana")
	b.open("/title/tt0113277")
	b.click(`a.play`)
	b.wait(`location.pathname === "/watch/tt0113277"`)
	b.see("Heat")

	// Drawn by openkino, right to left.
	b.seekTo(0.5)
	b.cue("אל תיקשר לשום דבר")
	b.wait(`document.querySelector('.cue')?.lang === "he" && [...document.querySelectorAll('.cue .line')].every(l => l.dir === "rtl")`)
	// Each line ends on the left: the full stop of "שאתה לא מוכן לעזוב." is left of its first letter.
	b.wait(`(() => {
		const t = document.querySelectorAll('.cue .line')[1]?.lastElementChild?.firstChild;
		if (!t) return false;
		const at = (i) => { const r = document.createRange(); r.setStart(t, i); r.setEnd(t, i + 1); return r.getBoundingClientRect() };
		return t.data.endsWith('.') && at(t.length - 1).right <= at(0).left;
	})()`)

	// Too early by a second: nudge +1s here. An anchor at this point holds +1s.
	b.clickText("Audio & subtitles")
	b.see("Sync")
	b.click(`button[aria-label="Subtitles 1 second later"]`)
	b.cue("") // at 0.5 s nothing shows now
	b.wait(`document.querySelector('[aria-label="Offset here"]')?.textContent === "+1.0s"`)
	b.wait(`document.querySelectorAll('[aria-label="Sync anchors"] li').length === 1`)
	until(t, "the sync map saved", func() bool { return len(he().Sync) == 1 })
	if a := he().Sync[0]; a.AtMS != 500 || a.OffsetMS != 1000 || a.Mode != "hold" {
		t.Errorf("anchor %+v", a)
	}
	b.seekTo(1.5) // the first cue now runs 1.2-1.9 s
	b.cue("אל תיקשר לשום דבר")

	// A fine nudge near the anchor moves it rather than adding one.
	b.click(`button[aria-label="Subtitles 0.1 seconds earlier"]`)
	b.wait(`document.querySelector('[aria-label="Offset here"]')?.textContent === "+0.9s"`)
	until(t, "the nudge saved", func() bool { sync := he().Sync; return len(sync) == 1 && sync[0].OffsetMS == 900 })

	// Export: the times go into the file and the map is cleared.
	b.clickText("Save into the file")
	b.wait(`document.querySelectorAll('[aria-label="Sync anchors"] li').length === 0`)
	if sync := he().Sync; len(sync) != 0 {
		t.Errorf("sync after export: %+v", sync)
	}
	_, vtt := fetch(t, s.URL+"/media/tt0113277/subs/he.opensubtitles-102.vtt", nil)
	if !strings.Contains(string(vtt), "00:00:01.100 --> 00:00:01.800") {
		t.Errorf("exported file:\n%s", vtt)
	}
	b.seekTo(1.5)
	b.cue("אל תיקשר לשום דבר") // from the rewritten file

	// Style, saved for the profile.
	b.eval(`(() => { const r = document.querySelector('input[name=size]'); r.value = 150;
		r.dispatchEvent(new Event('input', { bubbles: true })); return true })()`)
	b.wait(`Math.abs(parseFloat(getComputedStyle(document.querySelector('.cue')).fontSize) - innerHeight * 0.075) < 1`) // 150% of 5vh
	until(t, "the style saved", func() bool {
		var ps []profileJSON
		s.get("/api/profiles", 0, http.StatusOK, &ps)
		for _, p := range ps {
			if p.ID == dana {
				return p.Style.SizePercent == 150
			}
		}
		return false
	})

	// Another language.
	b.clickText("English")
	b.cue("I'm going to the coast.")
	b.wait(`document.querySelector('.cue')?.dir !== "rtl"`)

	// Find more, live against the fake OpenSubtitles.
	b.clickText("Search English subtitles again")
	b.wait(`(document.querySelector('.find .msg')?.textContent || "").length > 0`)

	// Volume: the slider, mute, and both remembered for the profile.
	b.eval(`(() => { const r = document.querySelector('input[aria-label=Volume]'); r.value = 0.3;
		r.dispatchEvent(new Event('input', { bubbles: true })); return true })()`)
	b.wait(`Math.abs(document.querySelector('video').volume - 0.3) < 0.01 && !document.querySelector('video').muted`)
	b.click(`button[aria-label=Mute]`)
	b.wait(`document.querySelector('video').muted && !!document.querySelector('button[aria-label=Unmute]')`)
	b.open("/watch/tt0113277")
	b.wait(`(() => { const v = document.querySelector('video'); return !!v && v.readyState >= 1 && v.muted && Math.abs(v.volume - 0.3) < 0.01 })()`)
	b.click(`button[aria-label=Unmute]`)
	b.wait(`!document.querySelector('video').muted`)

	// Leaving saves the position; coming back resumes there. It really
	// played first: a peek is not a start (TestAPIPeekIsNotAStart).
	b.eval(`(() => { const v = document.querySelector('video'); v.currentTime = 0; v.play(); return true })()`)
	b.wait(`document.querySelector('video').currentTime >= 0.6`)
	b.seekTo(1.0)
	b.click(`a[aria-label="Back"]`)
	b.wait(`location.pathname === "/title/tt0113277"`)
	until(t, "the progress saved", func() bool {
		var v playerVideo
		s.get("/api/videos/tt0113277", dana, http.StatusOK, &v)
		return v.Progress != nil && v.Progress.PositionMS >= 900
	})
	b.open("/watch/tt0113277")
	b.wait(`(() => { const v = document.querySelector('video'); return !!v && v.readyState >= 1 && v.currentTime >= 0.9 })()`)
}

// wheel turns the mouse wheel over the picture: dy > 0 is towards the
// person, as when scrolling a page down. (Chrome's DevTools protocol
// refuses a wheel event without a sideways delta, so the page gets it.)
func (b *browser) wheel(dy float64) {
	b.t.Helper()
	b.eval(fmt.Sprintf(`document.querySelector("video").dispatchEvent(new WheelEvent("wheel", { deltaY: %g, bubbles: true, cancelable: true })) === false`, dy))
}

// TestUIPlayerWheel: the mouse wheel over the picture turns the volume,
// 5% a notch, says how loud, and the volume is remembered.
func TestUIPlayerWheel(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/watch/tt0113277")
	volume := func(want float64) {
		t.Helper()
		b.wait(fmt.Sprintf(`Math.abs(document.querySelector("video").volume - %g) < 0.001`, want))
	}
	b.wait(`!!document.querySelector("video") && document.querySelector("video").readyState >= 1`)
	volume(1)
	b.wheel(100)
	volume(0.95)
	b.see("Volume 95%")
	b.wheel(300)
	volume(0.8)
	b.see("Volume 80%")
	b.wheel(-100)
	volume(0.85)
	// A touchpad's small steps add up to a notch.
	for range 4 {
		b.wheel(25)
	}
	volume(0.8)
	b.wheel(10000)
	volume(0)
	b.wait(`document.querySelector("video").muted`)
	b.wheel(-200)
	volume(0.1)
	b.wait(`!document.querySelector("video").muted`)
	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector("video") && document.querySelector("video").readyState >= 1`)
	volume(0.1)
}

// TestUIPlayerDoubleClick: a click on the picture plays or pauses; a
// double click goes full screen and back, and leaves playing as it was.
func TestUIPlayerDoubleClick(t *testing.T) {
	s := libraryEnv(t).serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector("video") && document.querySelector("video").readyState >= 1`)
	b.eval(`(() => { const v = document.querySelector("video"); v.loop = true; v.pause(); return true })()`)
	b.wait(`document.querySelector("video").paused`)

	b.click(`video`)
	b.wait(`!document.querySelector("video").paused`)

	b.run("double click", chromedp.DoubleClick(chromedp.CSS(`video`), chromedp.NodeVisible))
	b.wait(`document.fullscreenElement !== null`)
	time.Sleep(400 * time.Millisecond) // longer than a click waits
	if paused := evalAs[bool](b, `document.querySelector("video").paused`); paused {
		t.Error("a double click paused the video")
	}
	b.run("double click", chromedp.DoubleClick(chromedp.CSS(`video`), chromedp.NodeVisible))
	b.wait(`document.fullscreenElement === null`)
	time.Sleep(400 * time.Millisecond)
	if paused := evalAs[bool](b, `document.querySelector("video").paused`); paused {
		t.Error("a double click paused the video")
	}
}
