package e2e

import (
	"net/http"
	"testing"
)

// TestAPITechDetails: a video carries its technical details; one waiting
// for its encode says so.
func TestAPITechDetails(t *testing.T) {
	e := waitingEnv(t)
	s := e.serve()
	var v struct {
		Tech struct {
			File       string  `json:"file"`
			Container  string  `json:"container"`
			Codec      string  `json:"codec"`
			BitDepth   int     `json:"bit_depth"`
			FPS        float64 `json:"fps"`
			BitrateBPS int64   `json:"bitrate_bps"`
			SourceName string  `json:"source_name"`
			Encoded    bool    `json:"encoded"`
			Color      struct {
				PixFmt string `json:"pix_fmt"`
				Chroma string `json:"chroma"`
			} `json:"color"`
		} `json:"tech"`
		Audio []struct {
			Codec      string `json:"codec"`
			Layout     string `json:"layout"`
			SampleRate int    `json:"sample_rate"`
		} `json:"audio"`
	}
	s.get("/api/videos/tt0113277", guest, http.StatusOK, &v)
	if v.Tech.File != "library/movies/heat-1995-tt0113277/video.mkv" || v.Tech.Container != "matroska" || v.Tech.Codec != "h264" ||
		v.Tech.BitDepth != 8 || v.Tech.FPS < 23 || v.Tech.BitrateBPS == 0 || v.Tech.SourceName != heatRelease+".mkv" || v.Tech.Encoded ||
		v.Tech.Color.PixFmt != "yuv420p" || v.Tech.Color.Chroma != "4:2:0" ||
		len(v.Audio) != 1 || v.Audio[0].Codec != "aac" || v.Audio[0].Layout != "stereo" || v.Audio[0].SampleRate != 48000 {
		t.Errorf("before the encode: %+v", v)
	}
	s.stop()
	e.encodeAll()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	s = e.serve()
	s.get("/api/videos/tt0113277", guest, http.StatusOK, &v)
	if v.Tech.Codec != "av1" || v.Tech.BitDepth != 10 || !v.Tech.Encoded || v.Tech.Container != "mp4" || v.Tech.Color.PixFmt != "yuv420p10le" {
		t.Errorf("after the encode: %+v", v.Tech)
	}
}

// TestUITechDetailsAndInfoDrawer: the movie page's technical details open
// on a click; the player's info drawer, closed at first, shows the
// description, cast and the same details, and Escape closes it.
func TestUITechDetailsAndInfoDrawer(t *testing.T) {
	e := waitingEnv(t)
	s := e.serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.open("/title/tt0113277")
	b.wait(`document.querySelector("details.geek") && !document.querySelector("details.geek").open`)
	b.click(`details.geek summary`)
	b.see("H.264 (AVC)")
	b.see("Chroma subsampling")
	b.see("Standard dynamic range")
	b.see("Waiting for its AV1 encode")
	b.see(heatRelease + ".mkv")

	b.open("/watch/tt0113277")
	b.wait(`!!document.querySelector("video")`)
	b.wait(`!document.querySelector("aside.info")`)
	b.clickText("Info")
	b.wait(`!!document.querySelector("aside.info")`)
	b.wait(`document.querySelector("aside.info").innerText.includes("Robert De Niro")`)
	b.wait(`document.querySelector("aside.info").innerText.includes("Technical details")`)
	b.wait(`document.querySelector("aside.info").innerText.includes("320 × 180 (SD)")`)
	// One side panel at a time.
	b.clickText("Audio & subtitles")
	b.wait(`!document.querySelector("aside.info") && !!document.querySelector("aside.panel")`)
	b.clickText("Info")
	b.wait(`!!document.querySelector("aside.info")`)
	evalAs[bool](b, `(() => { window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" })); return true })()`)
	b.wait(`!document.querySelector("aside.info")`)
}
