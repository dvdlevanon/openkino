package probe

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The media spec.
const (
	wantContainer = "mp4"
	wantVideo     = "av1"
	wantPixFmt    = "yuv420p10le"
	wantAudio     = "aac"
)

// Report says what a file needs to meet the media spec.
type Report struct {
	// Fatal is why the file cannot go into the library at all (it goes to
	// failed/); "" if it can.
	Fatal string
	// Video lists why the video stream must be re-encoded; empty means it
	// is kept as is.
	Video []string
	// Audio lists, by audio index, why a track must become AAC; tracks not
	// listed are kept as they are.
	Audio map[int]string
	// Remux lists why the file must be rewritten even when no stream is
	// re-encoded (wrong container, index at the end, extra streams).
	Remux []string
}

// Compliant reports whether the file can go into the library unchanged.
func (r Report) Compliant() bool {
	return r.Fatal == "" && len(r.Video) == 0 && len(r.Audio) == 0 && len(r.Remux) == 0
}

// Encode reports whether any stream must be re-encoded (as opposed to only
// remuxed).
func (r Report) Encode() bool { return len(r.Video) > 0 || len(r.Audio) > 0 }

// String sums the report up in one line.
func (r Report) String() string {
	switch {
	case r.Fatal != "":
		return "cannot be used: " + r.Fatal
	case r.Compliant():
		return "compliant"
	}
	var parts []string
	if len(r.Video) > 0 {
		parts = append(parts, "video: "+strings.Join(r.Video, ", "))
	}
	for _, i := range slices.Sorted(maps.Keys(r.Audio)) {
		parts = append(parts, fmt.Sprintf("audio %d: %s", i, r.Audio[i]))
	}
	if len(r.Remux) > 0 {
		parts = append(parts, "remux: "+strings.Join(r.Remux, ", "))
	}
	return strings.Join(parts, "; ")
}

// Check compares a probe result with the media spec: one MP4 with
// faststart, AV1 10-bit 4:2:0 video, every audio track AAC (channels kept),
// nothing else inside; SDR or HDR10, resolution as is.
func Check(r *Result) Report {
	var rep Report
	switch {
	case r.Truncated:
		rep.Fatal = fmt.Sprintf("the file is cut short: it should last %s but ends at %s", ms(r.DurationMS), ms(r.LastPacketMS))
		return rep
	case r.Video.HDR == DolbyVision:
		rep.Fatal = fmt.Sprintf("Dolby Vision profile %d has no HDR10 base layer to keep", r.Video.DolbyVision.Profile)
		return rep
	case r.Video.HDR == HLG:
		rep.Fatal = "HLG HDR is not supported yet (only SDR and HDR10)"
		return rep
	case r.Video.Width <= 0 || r.Video.Height <= 0:
		rep.Fatal = "the video stream has no size"
		return rep
	}

	v := r.Video
	if v.Codec != wantVideo {
		rep.Video = append(rep.Video, fmt.Sprintf("codec is %s, not AV1", v.Codec))
	}
	if v.PixFmt != wantPixFmt {
		switch {
		case v.BitDepth != 10:
			rep.Video = append(rep.Video, fmt.Sprintf("%d-bit, not 10-bit", v.BitDepth))
		case v.Chroma != "4:2:0":
			rep.Video = append(rep.Video, fmt.Sprintf("chroma %s, not 4:2:0", firstNonEmpty(v.Chroma, v.PixFmt)))
		default:
			rep.Video = append(rep.Video, fmt.Sprintf("pixel format %s, not %s", v.PixFmt, wantPixFmt))
		}
	}

	for _, a := range r.Audio {
		if a.Codec != wantAudio {
			if rep.Audio == nil {
				rep.Audio = map[int]string{}
			}
			rep.Audio[a.Index] = fmt.Sprintf("%s, not AAC", a.Codec)
		}
	}

	if r.Container != wantContainer {
		rep.Remux = append(rep.Remux, fmt.Sprintf("container is %s, not MP4", r.Container))
	} else if !r.Faststart {
		rep.Remux = append(rep.Remux, "no faststart (index at the end)")
	}
	if n := len(r.Subtitles); n > 0 {
		rep.Remux = append(rep.Remux, fmt.Sprintf("%d subtitle stream(s) inside (kept as separate files)", n))
	}
	if r.Extra > 0 {
		rep.Remux = append(rep.Remux, fmt.Sprintf("%d extra stream(s) (cover art, data, attachments)", r.Extra))
	}
	return rep
}

func ms(n int64) string {
	return fmt.Sprintf("%.1fs", float64(n)/1000)
}
