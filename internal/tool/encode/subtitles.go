package encode

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// Extracted is a text subtitle stream written to its own file.
type Extracted struct {
	Stream probe.Subtitle
	Path   string // <dir>/embedded-<n>.srt or .ass
}

// ExtractSubtitles writes every text subtitle stream of src to dir, as
// embedded-<n>.srt (or .ass for ASS/SSA, to keep styling for the
// converter), n being the stream's order among the file's subtitles. Image
// subtitles (PGS, VobSub) are skipped: they cannot become text without OCR.
// Files already there are replaced.
func (e Encoder) ExtractSubtitles(ctx context.Context, src, dir string, r *probe.Result) ([]Extracted, error) {
	var out []Extracted
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", src}
	for _, s := range r.Subtitles {
		if !s.Text {
			continue
		}
		ext, codec, format := ".srt", "srt", "srt"
		if s.Codec == "ass" || s.Codec == "ssa" {
			ext, codec, format = ".ass", "copy", "ass"
		}
		path := filepath.Join(dir, "embedded-"+strconv.Itoa(s.Index)+ext)
		args = append(args, "-map", "0:"+strconv.Itoa(s.StreamIndex), "-c:s", codec, "-f", format, path)
		out = append(out, Extracted{Stream: s, Path: path})
	}
	if len(out) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := e.run(ctx, args, 0); err != nil {
		for _, x := range out {
			_ = os.Remove(x.Path)
		}
		return nil, fmt.Errorf("extract subtitles from %s: %w", filepath.Base(src), err)
	}
	return out, nil
}
