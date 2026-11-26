// Package probe is the Probe tool: it describes a video file with ffprobe
// (on PATH) and checks it against openkino's media spec. It is the single
// source of truth for compliance; the encoder only changes what Check
// rejects.
package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/dvdlevanon/openkino/internal/lang"
	"github.com/dvdlevanon/openkino/internal/meta"
)

// Dynamic ranges a file can have. SDR, HDR10 and HLG are kept as they are.
const (
	SDR         = meta.SDR
	HDR10       = meta.HDR10
	HLG         = meta.HLG
	DolbyVision = "dolby-vision" // with no HDR10 or HLG base layer (profile 5)
)

// ErrNotVideo means ffprobe could not read the file as media, or it has no
// video stream.
var ErrNotVideo = errors.New("not a readable video")

// Result describes a media file.
type Result struct {
	Container  string // "mp4", "matroska", "avi", …
	DurationMS int64
	SizeBytes  int64
	Faststart  bool // MP4 only: the index (moov) comes before the media data
	// Truncated means the file ends well before its stated duration.
	Truncated bool
	// LastPacketMS is where the video stream's packets actually end.
	LastPacketMS int64

	Video     Video
	Audio     []Audio
	Subtitles []Subtitle
	// Extra counts streams the library file must not carry: more video
	// streams (cover art), data and attachments.
	Extra int
}

// Video is the main video stream.
type Video struct {
	Index    int // stream index in the file
	Codec    string
	PixFmt   string
	BitDepth int
	Chroma   string // "4:2:0", "4:2:2", "4:4:4", or "" if unknown
	Width    int
	Height   int
	FPS      float64
	HDR      string // SDR, HDR10, HLG or DolbyVision
	// ColorPrimaries, ColorTransfer and ColorSpace are ffprobe's names
	// ("bt2020", "smpte2084", "bt2020nc"); "" if unset.
	ColorPrimaries string
	ColorTransfer  string
	ColorSpace     string
	ColorRange     string // "tv" (limited) or "pc" (full); "" if unset
	Profile        string // the codec's profile: "High", "Main 10"; "" if unknown
	// Mastering and ContentLight are the HDR10 static metadata, if any.
	Mastering    *Mastering
	ContentLight *ContentLight
	// DolbyVision is set when the stream carries Dolby Vision.
	DolbyVision *DolbyVisionConfig
}

// Mastering is the mastering display colour volume (SMPTE ST 2086), as
// ffprobe reports it: chromaticities and luminance as rational strings.
type Mastering struct {
	RedX, RedY, GreenX, GreenY, BlueX, BlueY string
	WhiteX, WhiteY                           string
	MinLuminance, MaxLuminance               string
}

// ContentLight is the content light level (MaxCLL, MaxFALL) in nits.
type ContentLight struct {
	MaxCLL, MaxFALL int
}

// DolbyVisionConfig is the Dolby Vision configuration record.
type DolbyVisionConfig struct {
	Profile int
	Level   int
	// Compatibility is the base layer's signal compatibility id: 0 none
	// (profile 5), 1 HDR10, 2 SDR, 4 HLG.
	Compatibility int
}

// Audio is one audio stream.
type Audio struct {
	Index         int // order among the file's audio streams (ffmpeg's 0:a:N)
	StreamIndex   int
	Codec         string
	Channels      int
	ChannelLayout string
	SampleRate    int    // Hz; 0 if unknown
	BitRate       int    // bits per second; 0 if unknown (MKV often leaves it out)
	Language      string // ISO 639-1, "" if untagged or unknown
	Title         string
	Default       bool
}

// Subtitle is one subtitle stream.
type Subtitle struct {
	Index       int // order among the file's subtitle streams (0:s:N)
	StreamIndex int
	Codec       string
	Text        bool // text-based (can become WebVTT); false for PGS, VobSub, DVB
	Language    string
	Title       string
	Forced      bool
}

// Prober runs ffprobe.
type Prober struct {
	// Bin is the ffprobe binary; "" means "ffprobe" on PATH.
	Bin string
}

// Probe describes the file at path.
func (p Prober) Probe(ctx context.Context, path string) (*Result, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("probe %s: not a regular file", path)
	}
	streams, err := p.run(ctx, "-show_format", "-show_streams", path)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // stopped (Ctrl-C), not a broken file
		}
		return nil, fmt.Errorf("probe %s: %w: %w", path, err, ErrNotVideo)
	}
	r, err := parse(streams)
	if err != nil {
		return nil, fmt.Errorf("probe %s: %w", path, err)
	}
	// HDR10 static metadata is per frame in many files, so read the first frame.
	frame, err := p.run(ctx, "-show_frames", "-read_intervals", "%+#1", "-select_streams", strconv.Itoa(r.Video.Index), path)
	if err == nil {
		err = parseFrame(frame, &r.Video)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("probe %s: reading the first frame: %w", path, err)
	}
	if err := p.checkEnd(ctx, path, r); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("probe %s: reading the end: %w", path, err)
	}
	if r.Container == "mp4" {
		if r.Faststart, err = faststart(path); err != nil {
			return nil, fmt.Errorf("probe %s: %w", path, err)
		}
	}
	return r, nil
}

// checkEnd reads the video packets of the last seconds to see whether the
// file really lasts as long as it says.
func (p Prober) checkEnd(ctx context.Context, path string, r *Result) error {
	start := max(0, float64(r.DurationMS)/1000-10)
	out, err := p.run(ctx, "-show_entries", "packet=pts_time,dts_time", "-select_streams", strconv.Itoa(r.Video.Index),
		"-read_intervals", strconv.FormatFloat(start, 'f', 3, 64)+"%", path)
	if ctx.Err() != nil {
		return ctx.Err() // stopped (Ctrl-C), not a file cut short
	}
	if err != nil {
		// A file cut short can make the read itself fail.
		r.Truncated = true
		return nil //nolint:nilerr // an unreadable end is the answer, not an error
	}
	r.LastPacketMS = lastPacketMS(out)
	r.Truncated = truncated(r.DurationMS, r.LastPacketMS)
	return nil
}

// truncated: the packets stop more than a second (and more than 2%) short
// of the stated duration.
func truncated(durationMS, lastMS int64) bool {
	missing := durationMS - lastMS
	return missing > 1000 && float64(missing) > 0.02*float64(durationMS)
}

func lastPacketMS(out []byte) int64 {
	var v struct {
		Packets []struct {
			PTS string `json:"pts_time"`
			DTS string `json:"dts_time"`
		} `json:"packets"`
	}
	if json.Unmarshal(out, &v) != nil {
		return 0
	}
	var last float64
	for _, p := range v.Packets {
		for _, s := range []string{p.PTS, p.DTS} {
			if f, err := strconv.ParseFloat(s, 64); err == nil && f > last {
				last = f
			}
		}
	}
	return int64(math.Round(last * 1000))
}

func (p Prober) run(ctx context.Context, args ...string) ([]byte, error) {
	bin := p.Bin
	if bin == "" {
		bin = "ffprobe"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return nil, fmt.Errorf("%s not found on PATH (install ffmpeg)", bin)
	}
	cmd := exec.CommandContext(ctx, bin, append([]string{"-v", "error", "-print_format", "json"}, args...)...)
	// Its own process group: Ctrl-C on the terminal stops openkino, which
	// stops ffprobe, so a stopped read is never taken for a broken file.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		// The file name is already in the caller's message.
		msg = strings.TrimPrefix(msg, args[len(args)-1]+": ")
		return nil, fmt.Errorf("ffprobe: %s", firstNonEmpty(msg, err.Error()))
	}
	return out, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ffprobe's JSON, only the fields openkino uses.
type ffStream struct {
	Index          int               `json:"index"`
	CodecName      string            `json:"codec_name"`
	CodecType      string            `json:"codec_type"`
	PixFmt         string            `json:"pix_fmt"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	AvgFrameRate   string            `json:"avg_frame_rate"`
	RFrameRate     string            `json:"r_frame_rate"`
	BitsPerRaw     string            `json:"bits_per_raw_sample"`
	ColorPrimaries string            `json:"color_primaries"`
	ColorTransfer  string            `json:"color_transfer"`
	ColorSpace     string            `json:"color_space"`
	ColorRange     string            `json:"color_range"`
	Profile        string            `json:"profile"`
	SampleRate     string            `json:"sample_rate"`
	BitRate        string            `json:"bit_rate"`
	Channels       int               `json:"channels"`
	ChannelLayout  string            `json:"channel_layout"`
	Disposition    map[string]int    `json:"disposition"`
	Tags           map[string]string `json:"tags"`
	SideData       []sideData        `json:"side_data_list"`
}

type sideData map[string]any

func (s sideData) str(k string) string {
	switch v := s[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func (s sideData) int(k string) int {
	switch v := s[k].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

type ffOutput struct {
	Streams []ffStream `json:"streams"`
	Format  struct {
		FormatName string            `json:"format_name"`
		Duration   string            `json:"duration"`
		Size       string            `json:"size"`
		Tags       map[string]string `json:"tags"`
	} `json:"format"`
}

// Chapter is one of a file's chapters.
type Chapter struct {
	StartMS, EndMS int64
	Title          string
}

// Chapters lists the chapters of the file at path, in order; none is nil.
func (p Prober) Chapters(ctx context.Context, path string) ([]Chapter, error) {
	out, err := p.run(ctx, "-show_chapters", path)
	if err != nil {
		return nil, fmt.Errorf("chapters of %s: %w", path, err)
	}
	return parseChapters(out)
}

func parseChapters(data []byte) ([]Chapter, error) {
	var out struct {
		Chapters []struct {
			StartTime string            `json:"start_time"`
			EndTime   string            `json:"end_time"`
			Tags      map[string]string `json:"tags"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unexpected ffprobe output: %w", err)
	}
	var cs []Chapter
	for _, c := range out.Chapters {
		start, err1 := strconv.ParseFloat(c.StartTime, 64)
		end, err2 := strconv.ParseFloat(c.EndTime, 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("unexpected chapter times %q to %q", c.StartTime, c.EndTime)
		}
		cs = append(cs, Chapter{StartMS: int64(math.Round(start * 1000)), EndMS: int64(math.Round(end * 1000)), Title: title(c.Tags)})
	}
	return cs, nil
}

// parse turns ffprobe's -show_format -show_streams JSON into a Result.
func parse(data []byte) (*Result, error) {
	var out ffOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("unexpected ffprobe output: %w", err)
	}
	if out.Format.FormatName == "" {
		return nil, ErrNotVideo
	}
	r := &Result{Container: container(out.Format.FormatName, out.Format.Tags["major_brand"])}
	if d, err := strconv.ParseFloat(out.Format.Duration, 64); err == nil {
		r.DurationMS = int64(math.Round(d * 1000))
	}
	r.SizeBytes, _ = strconv.ParseInt(out.Format.Size, 10, 64)

	haveVideo := false
	for _, s := range out.Streams {
		switch s.CodecType {
		case "video":
			if s.Disposition["attached_pic"] == 1 || haveVideo {
				r.Extra++
				continue
			}
			haveVideo = true
			r.Video = video(s)
		case "audio":
			r.Audio = append(r.Audio, Audio{
				Index:         len(r.Audio),
				StreamIndex:   s.Index,
				Codec:         s.CodecName,
				Channels:      s.Channels,
				ChannelLayout: s.ChannelLayout,
				SampleRate:    atoi(s.SampleRate),
				BitRate:       atoi(s.BitRate),
				Language:      language(s.Tags),
				Title:         title(s.Tags),
				Default:       s.Disposition["default"] == 1,
			})
		case "subtitle":
			r.Subtitles = append(r.Subtitles, Subtitle{
				Index:       len(r.Subtitles),
				StreamIndex: s.Index,
				Codec:       s.CodecName,
				Text:        textSubtitle(s.CodecName),
				Language:    language(s.Tags),
				Title:       title(s.Tags),
				Forced:      s.Disposition["forced"] == 1,
			})
		default:
			r.Extra++
		}
	}
	if !haveVideo {
		return nil, fmt.Errorf("no video stream: %w", ErrNotVideo)
	}
	if r.DurationMS <= 0 {
		return nil, fmt.Errorf("unknown duration: %w", ErrNotVideo)
	}
	return r, nil
}

func video(s ffStream) Video {
	v := Video{
		Index:          s.Index,
		Codec:          s.CodecName,
		PixFmt:         s.PixFmt,
		Width:          s.Width,
		Height:         s.Height,
		FPS:            rate(s.AvgFrameRate),
		ColorPrimaries: unknownIsEmpty(s.ColorPrimaries),
		ColorTransfer:  unknownIsEmpty(s.ColorTransfer),
		ColorSpace:     unknownIsEmpty(s.ColorSpace),
		ColorRange:     unknownIsEmpty(s.ColorRange),
		Profile:        unknownIsEmpty(s.Profile),
	}
	if v.FPS == 0 {
		v.FPS = rate(s.RFrameRate)
	}
	v.BitDepth, v.Chroma = pixFmt(s.PixFmt)
	if v.BitDepth == 0 {
		v.BitDepth, _ = strconv.Atoi(s.BitsPerRaw)
	}
	readSideData(s.SideData, &v)
	v.HDR = dynamicRange(v)
	return v
}

// parseFrame adds what the first frame says (HDR10 metadata, and colour
// information some containers keep only there).
func parseFrame(data []byte, v *Video) error {
	var out struct {
		Frames []struct {
			ColorPrimaries string     `json:"color_primaries"`
			ColorTransfer  string     `json:"color_transfer"`
			ColorSpace     string     `json:"color_space"`
			SideData       []sideData `json:"side_data_list"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return fmt.Errorf("unexpected ffprobe output: %w", err)
	}
	if len(out.Frames) == 0 {
		return nil
	}
	f := out.Frames[0]
	v.ColorPrimaries = firstNonEmpty(v.ColorPrimaries, unknownIsEmpty(f.ColorPrimaries))
	v.ColorTransfer = firstNonEmpty(v.ColorTransfer, unknownIsEmpty(f.ColorTransfer))
	v.ColorSpace = firstNonEmpty(v.ColorSpace, unknownIsEmpty(f.ColorSpace))
	readSideData(f.SideData, v)
	v.HDR = dynamicRange(*v)
	return nil
}

func readSideData(list []sideData, v *Video) {
	for _, sd := range list {
		switch sd.str("side_data_type") {
		case "Mastering display metadata":
			if v.Mastering == nil {
				v.Mastering = &Mastering{
					RedX: sd.str("red_x"), RedY: sd.str("red_y"),
					GreenX: sd.str("green_x"), GreenY: sd.str("green_y"),
					BlueX: sd.str("blue_x"), BlueY: sd.str("blue_y"),
					WhiteX: sd.str("white_point_x"), WhiteY: sd.str("white_point_y"),
					MinLuminance: sd.str("min_luminance"), MaxLuminance: sd.str("max_luminance"),
				}
			}
		case "Content light level metadata":
			if v.ContentLight == nil {
				v.ContentLight = &ContentLight{MaxCLL: sd.int("max_content"), MaxFALL: sd.int("max_average")}
			}
		case "DOVI configuration record":
			v.DolbyVision = &DolbyVisionConfig{
				Profile:       sd.int("dv_profile"),
				Level:         sd.int("dv_level"),
				Compatibility: sd.int("dv_bl_signal_compatibility_id"),
			}
		}
	}
}

// dynamicRange classifies a stream. Dolby Vision with an HDR10 or HLG base
// layer (profiles 7, 8.1, 8.4) counts as that base layer, which is what
// remains after an AV1 encode; without one (profile 5) it is DolbyVision.
func dynamicRange(v Video) string {
	if dv := v.DolbyVision; dv != nil {
		switch dv.Compatibility {
		case 1, 6:
			return HDR10
		case 2:
			return SDR
		case 4:
			return HLG
		}
		if dv.Profile == 5 || dv.Compatibility == 0 {
			return DolbyVision
		}
	}
	switch v.ColorTransfer {
	case "smpte2084":
		return HDR10
	case "arib-std-b67":
		return HLG
	}
	return SDR
}

func container(formatName, brand string) string {
	first, _, _ := strings.Cut(formatName, ",")
	if strings.Contains(formatName, "mp4") {
		if strings.TrimSpace(brand) == "qt" {
			return "mov"
		}
		return "mp4"
	}
	return first
}

// pixFmt returns the bit depth and chroma subsampling of an ffmpeg pixel
// format name such as yuv420p10le.
func pixFmt(name string) (int, string) {
	if name == "" {
		return 0, ""
	}
	depth := 8
	for _, d := range []int{16, 14, 12, 10, 9} {
		if strings.Contains(name, "p"+strconv.Itoa(d)) {
			depth = d
			break
		}
	}
	chroma := ""
	switch {
	case strings.HasPrefix(name, "yuv420"), strings.HasPrefix(name, "yuvj420"), strings.HasPrefix(name, "nv12"), strings.HasPrefix(name, "p010"):
		chroma = "4:2:0"
	case strings.HasPrefix(name, "yuv422"), strings.HasPrefix(name, "yuvj422"):
		chroma = "4:2:2"
	case strings.HasPrefix(name, "yuv444"), strings.HasPrefix(name, "yuvj444"):
		chroma = "4:4:4"
	}
	if strings.HasPrefix(name, "p010") {
		depth = 10
	}
	return depth, chroma
}

func rate(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	if !ok {
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	num, err1 := strconv.ParseFloat(n, 64)
	den, err2 := strconv.ParseFloat(d, 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0
	}
	return math.Round(num/den*1000) / 1000
}

func unknownIsEmpty(s string) string {
	if s == "unknown" || s == "reserved" {
		return ""
	}
	return s
}

// tag reads a tag case-insensitively (Matroska and MP4 differ).
func tag(tags map[string]string, key string) string {
	for k, v := range tags {
		if strings.EqualFold(k, key) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// title is a stream's title: "title" in Matroska, "name" in MP4.
func title(tags map[string]string) string {
	return firstNonEmpty(tag(tags, "title"), tag(tags, "name"))
}

// language maps a stream's language tag (ISO 639-2 like "heb", or already
// 639-1) to ISO 639-1; "und" and unknown codes become "".
func language(tags map[string]string) string {
	code := strings.ToLower(tag(tags, "language"))
	if lang.Valid(code) {
		return code
	}
	if c, ok := lang.FromAlpha3(code); ok {
		return c
	}
	return ""
}

func textSubtitle(codec string) bool {
	switch codec {
	case "subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text", "microdvd", "subviewer", "realtext", "sami", "stl":
		return true
	}
	return false
}

// Meta returns the probe results as kept in meta.json.
func (r *Result) Meta() meta.Probe {
	p := meta.Probe{
		Container:  r.Container,
		DurationMS: r.DurationMS,
		SizeBytes:  r.SizeBytes,
		Video: meta.VideoStream{
			Codec: r.Video.Codec, Width: r.Video.Width, Height: r.Video.Height,
			BitDepth: r.Video.BitDepth, HDR: r.Video.HDR, FPS: r.Video.FPS,
			Profile: r.Video.Profile, PixFmt: r.Video.PixFmt, Chroma: r.Video.Chroma,
			ColorPrimaries: r.Video.ColorPrimaries, ColorTransfer: r.Video.ColorTransfer,
			ColorSpace: r.Video.ColorSpace, ColorRange: r.Video.ColorRange,
		},
	}
	if m := r.Video.Mastering; m != nil {
		p.Video.MasteringMaxNits, p.Video.MasteringMinNits = fraction(m.MaxLuminance), fraction(m.MinLuminance)
	}
	if c := r.Video.ContentLight; c != nil {
		p.Video.MaxCLL, p.Video.MaxFALL = c.MaxCLL, c.MaxFALL
	}
	if dv := r.Video.DolbyVision; dv != nil {
		p.Video.DolbyVision = dv.Profile
	}
	for _, a := range r.Audio {
		p.Audio = append(p.Audio, meta.AudioStream{Index: a.Index, Codec: a.Codec, Language: a.Language, Label: a.Title, Channels: a.Channels,
			Layout: a.ChannelLayout, SampleRate: a.SampleRate, BitRate: a.BitRate})
	}
	return p
}

// atoi is s as a number, 0 if it is not one ("N/A").
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// fraction is ffprobe's "40000000/10000" as a number; 0 if it is not one.
func fraction(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	num, err := strconv.ParseFloat(n, 64)
	if err != nil {
		return 0
	}
	if !ok {
		return num
	}
	den, err := strconv.ParseFloat(d, 64)
	if err != nil || den == 0 {
		return 0
	}
	return num / den
}
