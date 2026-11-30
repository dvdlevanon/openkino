// Package encode is the Encoder tool: it turns a probed source into a file
// that meets the media spec, with ffmpeg (on PATH). It changes only what
// probe.Check rejected: a compliant video stream is copied, compliant audio
// tracks are copied, and a file whose streams are all fine is only remuxed.
// It also extracts text subtitles to separate files.
package encode

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// ErrNothingToDo means the source already meets the media spec.
var ErrNothingToDo = errors.New("already meets the media spec")

// Modes of a plan.
const (
	ModeRemux  = "remux"  // streams copied into a new MP4
	ModeEncode = "encode" // at least one stream re-encoded
)

// Options are the encoder settings from openkino.yaml.
type Options struct {
	CRF    int // SVT-AV1 quality, 0-63
	Preset int // SVT-AV1 speed, 0-13
}

// Encoder runs ffmpeg.
type Encoder struct {
	// Bin is the ffmpeg binary; "" means "ffmpeg" on PATH.
	Bin     string
	Options Options
	// Progress, if set, is called as the encode advances (about twice a
	// second, as ffmpeg reports).
	Progress func(Progress)
}

// Progress is how far an encode has got.
type Progress struct {
	Done, Total time.Duration // position in the source, and its length
	Speed       float64       // source time per wall-clock time (2 = twice real time); 0 when not known yet
	SizeBytes   int64         // written so far
}

// Plan is what Encode will do.
type Plan struct {
	Mode string
	Args []string // ffmpeg arguments after the input, up to (not including) the output
}

// Shape is how a plan departs from the plain one.
type Shape struct {
	// CopyVideo keeps the video stream as it is even when the media spec
	// rejects it: a stopgap that fixes only the audio (minutes, not hours)
	// until the video's encode.
	CopyVideo bool
	// FirstAudio (ISO 639-1) puts the first audio track in this language
	// first, as the default: browsers play the first track. "" keeps the
	// source's order.
	FirstAudio string
}

// MakePlan works out the ffmpeg arguments for a source from its probe
// result and report.
func (e Encoder) MakePlan(r *probe.Result, rep probe.Report) (Plan, error) {
	return e.MakeShapedPlan(r, rep, Shape{})
}

// MakeShapedPlan is MakePlan, shaped by s.
func (e Encoder) MakeShapedPlan(r *probe.Result, rep probe.Report, s Shape) (Plan, error) {
	if rep.Fatal != "" {
		return Plan{}, fmt.Errorf("cannot encode: %s", rep.Fatal)
	}
	audio := AudioOrder(r.Audio, s.FirstAudio)
	reordered := len(audio) > 0 && audio[0].Index != r.Audio[0].Index
	if rep.Compliant() && !reordered {
		return Plan{}, ErrNothingToDo
	}
	p := Plan{Mode: ModeRemux}
	args := []string{"-map", "0:" + strconv.Itoa(r.Video.Index)}
	for _, a := range audio {
		args = append(args, "-map", "0:"+strconv.Itoa(a.StreamIndex))
	}
	// Stream tags (language, title) are kept; the source's global tags are
	// not. Nor are chapters: in an MP4 they become a text track, a stream
	// the media spec does not allow; meta.json keeps them instead.
	args = append(args, "-map_metadata:g", "-1", "-map_chapters", "-1")

	if len(rep.Video) > 0 && !s.CopyVideo {
		p.Mode = ModeEncode
		args = append(args, "-c:v", "libsvtav1",
			"-crf", strconv.Itoa(e.Options.CRF), "-preset", strconv.Itoa(e.Options.Preset),
			"-pix_fmt", "yuv420p10le")
		args = append(args, colorArgs(r.Video)...)
		if params := svtParams(r.Video); params != "" {
			args = append(args, "-svtav1-params", params)
		}
	} else {
		args = append(args, "-c:v", "copy")
	}

	// Codec options name output tracks, which follow audio's order.
	for i, a := range audio {
		n := strconv.Itoa(i)
		if _, ok := rep.Audio[a.Index]; !ok {
			args = append(args, "-c:a:"+n, "copy")
		} else {
			p.Mode = ModeEncode
			// Channels are kept as in the source: 5.1 stays 5.1.
			args = append(args, "-c:a:"+n, "aac", "-b:a:"+n, aacBitrate(a.Channels))
		}
		if reordered {
			d := "0"
			if i == 0 {
				d = "default"
			}
			args = append(args, "-disposition:a:"+n, d)
		}
	}
	args = append(args, "-movflags", "+faststart", "-f", "mp4")
	p.Args = args
	return p, nil
}

// AudioOrder is the audio tracks with the first one in language moved to
// the front; the rest keep their order. language "" (or no track in it)
// keeps the order as it is.
func AudioOrder(audio []probe.Audio, language string) []probe.Audio {
	out := slices.Clone(audio)
	if language == "" {
		return out
	}
	i := slices.IndexFunc(out, func(a probe.Audio) bool { return a.Language == language })
	if i > 0 {
		first := out[i]
		copy(out[1:i+1], out[:i])
		out[0] = first
	}
	return out
}

// aacBitrate is 64 kb/s per channel, at least 128 kb/s.
func aacBitrate(channels int) string {
	return strconv.Itoa(max(128, 64*max(channels, 1))) + "k"
}

// colorArgs tags the output with the source's colour description, so HDR
// stays HDR and SDR stays SDR.
func colorArgs(v probe.Video) []string {
	var args []string
	for _, c := range []struct{ flag, value string }{
		{"-color_primaries", v.ColorPrimaries},
		{"-color_trc", v.ColorTransfer},
		{"-colorspace", v.ColorSpace},
	} {
		if c.value != "" {
			args = append(args, c.flag, c.value)
		}
	}
	return args
}

// svtParams passes HDR10 static metadata to SVT-AV1 explicitly.
func svtParams(v probe.Video) string {
	if v.HDR != probe.HDR10 {
		return ""
	}
	params := []string{"enable-hdr=1"}
	if m := v.Mastering; m != nil {
		params = append(params, fmt.Sprintf("mastering-display=G(%s,%s)B(%s,%s)R(%s,%s)WP(%s,%s)L(%s,%s)",
			ratio(m.GreenX, 4), ratio(m.GreenY, 4), ratio(m.BlueX, 4), ratio(m.BlueY, 4),
			ratio(m.RedX, 4), ratio(m.RedY, 4), ratio(m.WhiteX, 4), ratio(m.WhiteY, 4),
			ratio(m.MaxLuminance, 4), ratio(m.MinLuminance, 4)))
	}
	if c := v.ContentLight; c != nil {
		params = append(params, fmt.Sprintf("content-light=%d,%d", c.MaxCLL, c.MaxFALL))
	}
	return strings.Join(params, ":")
}

// ratio turns ffprobe's "34000/50000" into "0.6800".
func ratio(s string, decimals int) string {
	n, d, ok := strings.Cut(s, "/")
	num, err1 := strconv.ParseFloat(n, 64)
	den := 1.0
	var err2 error
	if ok {
		den, err2 = strconv.ParseFloat(d, 64)
	}
	if err1 != nil || err2 != nil || den == 0 {
		return "0"
	}
	return strconv.FormatFloat(num/den, 'f', decimals, 64)
}

// Encode writes the compliant version of src to dst (an .mp4). It writes to
// a temporary file next to dst and renames it into place only when ffmpeg
// succeeds, so dst is either complete or absent. dst must not exist.
func (e Encoder) Encode(ctx context.Context, src, dst string, r *probe.Result, rep probe.Report) (Plan, error) {
	return e.EncodeShaped(ctx, src, dst, r, rep, Shape{})
}

// EncodeShaped is Encode, shaped by s.
func (e Encoder) EncodeShaped(ctx context.Context, src, dst string, r *probe.Result, rep probe.Report, s Shape) (Plan, error) {
	p, err := e.MakeShapedPlan(r, rep, s)
	if err != nil {
		return Plan{}, err
	}
	if _, err := os.Lstat(dst); err == nil {
		return Plan{}, fmt.Errorf("encode: %s already exists", dst)
	}
	tmp := dst + ".partial"
	_ = os.Remove(tmp) // left over from a crash
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", src}, p.Args...)
	if e.Progress != nil {
		args = append(args, "-progress", "pipe:1", "-nostats")
	}
	args = append(args, tmp)
	if err := e.run(ctx, args, time.Duration(r.DurationMS)*time.Millisecond); err != nil {
		_ = os.Remove(tmp)
		return Plan{}, fmt.Errorf("encode %s: %w", filepath.Base(src), err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return Plan{}, err
	}
	return p, nil
}

func (e Encoder) bin() (string, error) {
	bin := e.Bin
	if bin == "" {
		bin = "ffmpeg"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "", fmt.Errorf("%s not found on PATH (install ffmpeg)", bin)
	}
	return bin, nil
}

func (e Encoder) run(ctx context.Context, args []string, total time.Duration) error {
	bin, err := e.bin()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "SVT_LOG=1") // SVT-AV1: errors only
	// Its own process group: Ctrl-C on the terminal stops openkino, which
	// stops ffmpeg and drops the half-written file.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	var stdout io.ReadCloser
	if e.Progress != nil {
		if stdout, err = cmd.StdoutPipe(); err != nil {
			return err
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if stdout != nil {
		readProgress(stdout, total, e.Progress)
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg: %s", lastLine(stderr.String(), err))
	}
	return nil
}

// readProgress reads ffmpeg's -progress output: blocks of key=value
// lines, each ending with a "progress=" line.
func readProgress(r io.Reader, total time.Duration, report func(Progress)) {
	p := Progress{Total: total}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "out_time_us":
			if us, err := strconv.ParseInt(v, 10, 64); err == nil && us >= 0 {
				p.Done = min(time.Duration(us)*time.Microsecond, total)
			}
		case "speed": // "1.82x", or "N/A" at first
			if x, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "x"), 64); err == nil && x > 0 {
				p.Speed = x
			}
		case "total_size":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
				p.SizeBytes = n
			}
		case "progress":
			if v == "end" {
				p.Done = total
			}
			report(p)
		}
	}
	// Keep the pipe drained even if a line was too long to scan, so ffmpeg never blocks.
	_, _ = io.Copy(io.Discard, r)
}

func lastLine(s string, err error) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return err.Error()
	}
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// Concat joins parts end to end into out, a Matroska file, copying every
// video, audio and subtitle stream as it is: a film that came on two CDs.
// The parts must have the same streams (codec, size); nothing is
// re-encoded. A failed join leaves no out.
func (e Encoder) Concat(ctx context.Context, parts []string, out string) error {
	if len(parts) < 2 {
		return errors.New("concat: needs two parts or more")
	}
	var list strings.Builder
	for _, p := range parts {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(abs, "'", `'\''`))
	}
	listFile := out + ".list"
	if err := os.WriteFile(listFile, []byte(list.String()), 0o644); err != nil {
		return err
	}
	defer os.Remove(listFile)
	args := []string{
		"-hide_banner", "-nostdin", "-y", "-loglevel", "error",
		"-fflags", "+genpts", "-f", "concat", "-safe", "0", "-i", listFile,
		"-map", "0:v", "-map", "0:a?", "-map", "0:s?", "-c", "copy", "-f", "matroska", out,
	}
	if err := e.run(ctx, args, 0); err != nil {
		_ = os.Remove(out)
		return err
	}
	return nil
}
