// Package drivecopy copies titles to a plugged-in drive (a friend's USB
// stick): each video under a plain name, with its subtitles as SRT next to
// it, the sync map baked in. A language whose subtitle a person chose gets
// that one; a language nobody chose gets all of its candidates, numbered.
// No posters or metadata: just what a TV needs to play it.
package drivecopy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/syncmap"
	"github.com/dvdlevanon/openkino/internal/tool/filecopy"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

// Video is one video to copy and what is known of its subtitles.
type Video struct {
	Dir  string // folder under the destination: "" for a movie, "Show (2008)/Season 01" for an episode
	Name string // file name without extension: "Heat (1995)"
	File string // the video file, absolute
	Size int64
	Subs []Sub // all its subtitles, best first
	// Chosen is, per language, the subtitle a person chose (Sub.Rel).
	Chosen map[string]string
}

// Sub is one subtitle file of a video.
type Sub struct {
	Lang    string
	File    string // absolute, WebVTT
	Rel     string // relative to the video's folder, as choices name it
	Anchors []state.Anchor
}

// Item is one file to write: a copy of a video, or a subtitle made SRT.
type Item struct {
	Dst  string // relative to the destination folder, "/" separated
	Src  string // absolute
	Size int64
	Sub  *Sub // nil for a video
}

// Plan lists the files videos become.
func Plan(videos []Video) []Item {
	var out []Item
	for _, v := range videos {
		base := v.Name
		if v.Dir != "" {
			base = v.Dir + "/" + v.Name
		}
		out = append(out, Item{Dst: base + strings.ToLower(filepath.Ext(v.File)), Src: v.File, Size: v.Size})
		var langs []string
		for _, s := range v.Subs {
			if !slices.Contains(langs, s.Lang) {
				langs = append(langs, s.Lang)
			}
		}
		for _, l := range langs {
			var subs []Sub
			for _, s := range v.Subs {
				if s.Lang == l && (v.Chosen[l] == "" || v.Chosen[l] == s.Rel) {
					subs = append(subs, s)
				}
			}
			if len(subs) == 0 { // the chosen file is gone: all of them
				for _, s := range v.Subs {
					if s.Lang == l {
						subs = append(subs, s)
					}
				}
			}
			for i, s := range subs {
				name := base + "." + l
				if len(subs) > 1 {
					name += fmt.Sprintf(".%d", i+1)
				}
				size := int64(0)
				if fi, err := os.Stat(s.File); err == nil {
					size = fi.Size()
				}
				out = append(out, Item{Dst: name + ".srt", Src: s.File, Size: size, Sub: &s})
			}
		}
	}
	return out
}

// Total is how many bytes the items take.
func Total(items []Item) int64 {
	var n int64
	for _, it := range items {
		n += it.Size
	}
	return n
}

// fat32Max is the largest file FAT32 holds.
const fat32Max = 1<<32 - 1

// ErrTooBig means the items do not fit, or a file is too big for the
// drive's filesystem.
var ErrTooBig = errors.New("does not fit")

// Fits checks the items fit on a drive with free bytes left of filesystem
// type fsType: room for all, and on FAT32 ("vfat") no file of 4 GB or more.
func Fits(items []Item, fsType string, free uint64) error {
	if fsType == "vfat" || fsType == "msdos" {
		for _, it := range items {
			if it.Size > fat32Max {
				return fmt.Errorf("%s is %.1f GB, and this drive (FAT32) holds no file over 4 GB: %w", path(it.Dst), float64(it.Size)/1e9, ErrTooBig)
			}
		}
	}
	// Room for a few more bytes than the files: folders and SRT's growth.
	if need := uint64(Total(items)) + 1<<20; need > free {
		return fmt.Errorf("needs %.1f GB, the drive has %.1f GB free: %w", float64(need)/1e9, float64(free)/1e9, ErrTooBig)
	}
	return nil
}

func path(dst string) string { return dst[strings.LastIndex(dst, "/")+1:] }

// Progress is how far Run is.
type Progress struct {
	Done, Total      int64
	FilesDone, Files int
	Current          string // the file being written (its destination)
}

// Run writes the items under dest, one by one, reporting progress. A file
// already there with the expected size (a video) or at all (a subtitle) is
// kept: a run cut short (a stick pulled out) finishes on the next.
func Run(ctx context.Context, dest string, items []Item, report func(Progress)) error {
	p := Progress{Total: Total(items), Files: len(items)}
	tell := func() {
		if report != nil {
			report(p)
		}
	}
	for _, it := range items {
		p.Current = it.Dst
		tell()
		dst := filepath.Join(dest, filepath.FromSlash(it.Dst))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		base := p.Done
		var err error
		if it.Sub == nil {
			err = filecopy.Copy(ctx, it.Src, dst, func(n int64) { p.Done = base + n; tell() })
			if errors.Is(err, fs.ErrExist) {
				if fi, serr := os.Stat(dst); serr == nil && fi.Size() == it.Size {
					err = nil
				} else {
					err = fmt.Errorf("%s is there already, and differs", it.Dst)
				}
			}
		} else {
			err = writeSRT(ctx, it, dst)
			if errors.Is(err, fs.ErrExist) {
				err = nil
			}
		}
		if err != nil {
			return err
		}
		p.Done = base + it.Size
		p.FilesDone++
		tell()
	}
	p.Current = ""
	tell()
	return nil
}

// writeSRT writes a WebVTT subtitle as SRT, its sync map applied.
func writeSRT(ctx context.Context, it Item, dst string) error {
	data, err := os.ReadFile(it.Src)
	if err != nil {
		return err
	}
	text, _, err := subconv.Decode(data, nil)
	if err != nil {
		return fmt.Errorf("%s: %w", it.Src, err)
	}
	cues, err := subconv.Parse(text, subconv.VTT, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", it.Src, err)
	}
	if len(it.Sub.Anchors) > 0 {
		if err := syncmap.Validate(it.Sub.Anchors); err != nil {
			return fmt.Errorf("%s: %w", it.Src, err)
		}
		cues = syncmap.Apply(it.Sub.Anchors, cues)
	}
	return filecopy.WriteFile(ctx, dst, subconv.WriteSRT(cues))
}

// Clean makes s a file or folder name any drive takes (FAT32, exFAT,
// NTFS): no / \ : * ? " < > |, no control characters, no dot or space at
// the end, at most 120 characters.
func Clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`, r):
			return '-'
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120])
	}
	s = strings.TrimRight(s, ". ")
	return cmp.Or(s, "Untitled")
}

// MovieName is a movie's file name: "Heat (1995)".
func MovieName(title string, year int) string {
	if year > 0 {
		return Clean(fmt.Sprintf("%s (%d)", title, year))
	}
	return Clean(title)
}

// EpisodeDir is the folder of a season: "Breaking Bad (2008)/Season 01".
func EpisodeDir(series string, year, season int) string {
	return MovieName(series, year) + "/" + fmt.Sprintf("Season %02d", season)
}

// EpisodeName is an episode's file name: "Breaking Bad S01E04 - Cancer Man".
func EpisodeName(series string, season, number int, title string) string {
	n := fmt.Sprintf("%s S%02dE%02d", series, season, number)
	if title != "" {
		n += " - " + title
	}
	return Clean(n)
}
