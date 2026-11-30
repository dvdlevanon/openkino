package ingest

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// rePart finds a film's part marker in a file name: CD1, cd 2, Disc1,
// DVD2… between separators or at the ends.
var rePart = regexp.MustCompile(`(?i)(^|[\s._\-\[(])(?:cd|dis[ck]|dvd)[\s._-]?([1-9])($|[\s._\-\])])`)

// part is one file of a film that came in parts.
type part struct {
	path   string // raw/…, absolute
	n      int    // 1 for CD1
	joined string // the film's name without the marker
}

// partOf reads a file name (without its extension) as a part of a film:
// "Movie - 1977 CD2" is part 2 of "Movie - 1977".
func partOf(base string) (n int, joined string, ok bool) {
	all := rePart.FindAllStringSubmatchIndex(base, -1)
	if len(all) == 0 {
		return 0, "", false
	}
	m := all[len(all)-1]
	n = int(base[m[4]] - '0')
	before, after := base[:m[2]], base[m[6]:]
	if open, closing := base[m[2]:m[3]], base[m[6]:m[7]]; (open == "[" || open == "(") && (closing == "]" || closing == ")") {
		after = base[m[7]:] // "Movie [CD1]": the brackets go with it
	}
	if before == "" {
		after = strings.TrimLeft(after, " ._-")
	}
	joined = strings.TrimRight(before+after, " ._-([")
	if joined == "" {
		return 0, "", false
	}
	return n, joined, true
}

// partKey groups the parts of one film wherever they are in raw/.
func partKey(joined string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(joined, func(r rune) bool { return strings.ContainsRune(" ._-", r) }), " "))
}

// joinParts finds films that came in parts (CD1, CD2…) in raw/ and joins
// each into one file, losslessly (the streams copied), before scan makes
// its jobs: raw/<folder>/<name>.mkv beside the first part, its length
// checked against theirs, then the parts go to the trash with any job a
// scan made of them. A part whose other parts are in the library (an
// older openkino took CD1 as the whole film) brings them back first, as
// redo would, when they are still the source as it came. Parts still
// missing leave the rest waiting, with no job. It returns what it did and
// the paths scan should leave alone.
func (e *Env) joinParts(ctx context.Context) (Results, map[string]bool) {
	var out Results
	wait := map[string]bool{}
	groups, err := e.findParts()
	if err != nil {
		return Results{{Item: "raw", Step: job.StepScan, Status: StatusFailed, Message: err.Error()}}, wait
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	pulled := false
	for _, k := range keys {
		if ctx.Err() != nil {
			break
		}
		if !complete(groups[k]) {
			if res := e.pullParts(ctx, groups[k]); len(res) > 0 {
				out = append(out, res...)
				pulled = true
			}
		}
	}
	if pulled { // read raw/ again, with the parts back
		if groups, err = e.findParts(); err != nil {
			return append(out, Outcome{Item: "raw", Step: job.StepScan, Status: StatusFailed, Message: err.Error()}), wait
		}
	}
	for _, k := range keys {
		g := groups[k]
		if ctx.Err() != nil {
			break
		}
		first := e.rel(g[0].path)
		if !complete(g) {
			for _, p := range g {
				wait[p.path] = true
			}
			out = append(out, Outcome{Item: first, Step: job.StepScan, Status: StatusSkipped,
				Message: fmt.Sprintf("part of %q: waiting for its other parts (%s)", g[0].joined, missingParts(g))})
			continue
		}
		o := e.joinGroup(ctx, g)
		if o.Status == StatusFailed {
			for _, p := range g {
				wait[p.path] = true
			}
		}
		out = append(out, o)
	}
	return out, wait
}

// findParts lists raw/'s parts by film.
func (e *Env) findParts() (map[string][]part, error) {
	groups := map[string][]part{}
	err := filepath.WalkDir(e.L.Raw(), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && p != e.L.Raw() {
				return filepath.SkipDir
			}
			return nil
		}
		if !hasExt(p, videoExts) {
			return nil
		}
		n, joined, ok := partOf(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())))
		if !ok {
			return nil
		}
		k := partKey(joined)
		groups[k] = append(groups[k], part{path: p, n: n, joined: joined})
		return nil
	})
	for k := range groups {
		slices.SortFunc(groups[k], func(a, b part) int { return a.n - b.n })
	}
	return groups, err
}

// complete: parts 1 to N, each once, N at least 2.
func complete(g []part) bool {
	if len(g) < 2 {
		return false
	}
	for i, p := range g {
		if p.n != i+1 {
			return false
		}
	}
	return true
}

func missingParts(g []part) string {
	have := map[int]bool{}
	top := 2
	for _, p := range g {
		have[p.n] = true
		top = max(top, p.n)
	}
	var miss []string
	for n := 1; n <= top; n++ {
		if !have[n] {
			miss = append(miss, fmt.Sprintf("part %d", n))
		}
	}
	if len(miss) == 0 {
		return "a part is there twice"
	}
	return strings.Join(miss, ", ")
}

// pullParts brings back from the library the parts of g it holds as whole
// films: a movie whose source was one of g's missing parts, not yet
// encoded (still the file it came as, of the same kind as g's).
func (e *Env) pullParts(ctx context.Context, g []part) Results {
	have := map[int]bool{}
	for _, p := range g {
		have[p.n] = true
	}
	vids, err := e.libraryVideos(nil)
	if err != nil {
		return nil
	}
	var out Results
	for _, v := range vids {
		if _, ok := v.doc.(*meta.Movie); !ok || v.video == nil || v.video.Source == nil {
			continue
		}
		src := v.video.Source.FileName
		n, joined, ok := partOf(strings.TrimSuffix(src, filepath.Ext(src)))
		if !ok || have[n] || partKey(joined) != partKey(g[0].joined) {
			continue
		}
		if !strings.EqualFold(filepath.Ext(v.video.File), filepath.Ext(src)) {
			out = append(out, Outcome{Item: v.titleID, Step: job.StepScan, Status: StatusSkipped,
				Message: fmt.Sprintf("holds part %d of %q, already encoded: it cannot be joined", n, g[0].joined)})
			continue
		}
		res, err := e.Redo(ctx, v.id, false)
		if err != nil {
			out = append(out, Outcome{Item: v.titleID, Step: job.StepScan, Status: StatusFailed, Message: err.Error()})
			continue
		}
		for _, r := range res {
			if r.Status == StatusDone {
				r.Step, r.Message = job.StepScan, fmt.Sprintf("held only part %d of %q: %s, to join", n, g[0].joined, r.Message)
			}
			out = append(out, r)
		}
		have[n] = true
	}
	return out
}

// joinGroup joins one film's parts.
func (e *Env) joinGroup(ctx context.Context, g []part) Outcome {
	dir := filepath.Dir(g[0].path)
	dst := filepath.Join(dir, g[0].joined+".mkv")
	o := Outcome{Item: e.rel(dst), Step: job.StepScan}
	fail := func(err error) Outcome {
		o.Status, o.Message = StatusFailed, fmt.Sprintf("joining %d parts: %v", len(g), err)
		return o
	}
	paths := make([]string, len(g))
	var want int64
	var first *probe.Result
	prober := e.Prober
	for i, p := range g {
		paths[i] = p.path
		r, err := prober.Probe(ctx, p.path)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", e.rel(p.path), err))
		}
		if first == nil {
			first = r
		} else if why := sameStreams(first, r); why != "" {
			return fail(fmt.Errorf("%s: %s", e.rel(p.path), why))
		}
		want += r.DurationMS
	}
	if _, err := os.Stat(dst); err != nil {
		tmp := dst + ".partial"
		if err := e.Encoder().Concat(ctx, paths, tmp); err != nil {
			return fail(err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			return fail(err)
		}
	}
	// A joined file from a run cut short before the parts went is checked
	// the same way.
	r, err := prober.Probe(ctx, dst)
	if err != nil {
		return fail(err)
	}
	if diff := r.DurationMS - want; diff < -max(2000, want/100) || diff > max(2000, want/100) {
		_ = os.Remove(dst)
		return fail(fmt.Errorf("the joined file lasts %s, the parts %s", ms(r.DurationMS), ms(want)))
	}
	trashed := 0
	jobs, _ := e.Jobs()
	for _, p := range g {
		rel := e.rel(p.path)
		for _, j := range jobs {
			if j.Source.Path == rel {
				if _, err := e.blob.Trash(e.rel(j.Dir())); err == nil {
					trashed++
				}
			}
		}
		if _, err := e.blob.Trash(rel); err != nil {
			return fail(err)
		}
	}
	o.Status = StatusDone
	o.Message = fmt.Sprintf("joined %d parts of %q (%s); the parts went to the trash", len(g), g[0].joined, ms(want))
	if trashed > 0 {
		o.Message += fmt.Sprintf(", with %d job(s) made of them", trashed)
	}
	return o
}

// sameStreams says why two parts cannot be joined as they are, "" if they can.
func sameStreams(a, b *probe.Result) string {
	switch {
	case a.Video.Codec == "" || b.Video.Codec == "":
		return "no video"
	case a.Video.Codec != b.Video.Codec:
		return fmt.Sprintf("its video is %s, the first part's %s", b.Video.Codec, a.Video.Codec)
	case a.Video.Width != b.Video.Width || a.Video.Height != b.Video.Height:
		return fmt.Sprintf("its picture is %dx%d, the first part's %dx%d", b.Video.Width, b.Video.Height, a.Video.Width, a.Video.Height)
	case len(a.Audio) != len(b.Audio):
		return fmt.Sprintf("it has %d audio tracks, the first part %d", len(b.Audio), len(a.Audio))
	}
	for i := range a.Audio {
		if a.Audio[i].Codec != b.Audio[i].Codec {
			return fmt.Sprintf("its audio is %s, the first part's %s", b.Audio[i].Codec, a.Audio[i].Codec)
		}
	}
	return ""
}

func ms(n int64) string {
	s := n / 1000
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}
