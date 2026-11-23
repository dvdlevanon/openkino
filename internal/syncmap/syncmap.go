// Package syncmap applies a subtitle sync map to cues and bakes it into a
// WebVTT file (export).
//
// A sync map is a list of anchors, each a time in the subtitle file's own
// timeline and an offset to add there. Before the first anchor its offset
// applies; after the last, the last one's. Between two anchors the first
// one's mode decides: Hold keeps its offset up to the next anchor (a jump,
// for a different cut); Slide moves linearly to the next anchor's offset
// (drift, from a different frame rate).
package syncmap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/state"
	"github.com/dvdlevanon/openkino/internal/tool/subconv"
)

// MaxOffset bounds an anchor's offset.
const MaxOffset = time.Hour

// Validate checks a sync map: anchors in increasing time from 0, a known
// mode each, and offsets within MaxOffset.
func Validate(anchors []state.Anchor) error {
	var problems []error
	for i, a := range anchors {
		switch {
		case a.At < 0:
			problems = append(problems, fmt.Errorf("anchor %d: time %v is before the start", i, a.At))
		case i > 0 && a.At <= anchors[i-1].At:
			problems = append(problems, fmt.Errorf("anchor %d: time %v is not after the previous anchor's %v", i, a.At, anchors[i-1].At))
		}
		if a.Mode != state.Hold && a.Mode != state.Slide {
			problems = append(problems, fmt.Errorf("anchor %d: mode %q must be %q or %q", i, a.Mode, state.Hold, state.Slide))
		}
		if a.Offset > MaxOffset || a.Offset < -MaxOffset {
			problems = append(problems, fmt.Errorf("anchor %d: offset %v is more than %v", i, a.Offset, MaxOffset))
		}
	}
	return errors.Join(problems...)
}

// Offset is the shift at time t of the subtitle's timeline, to the
// millisecond.
func Offset(anchors []state.Anchor, t time.Duration) time.Duration {
	n := len(anchors)
	switch {
	case n == 0:
		return 0
	case t <= anchors[0].At:
		return anchors[0].Offset
	case t >= anchors[n-1].At:
		return anchors[n-1].Offset
	}
	// The last anchor at or before t.
	k, _ := slices.BinarySearchFunc(anchors, t, func(a state.Anchor, t time.Duration) int {
		switch {
		case a.At <= t:
			return -1
		default:
			return 1
		}
	})
	a, b := anchors[k-1], anchors[k]
	if a.Mode != state.Slide {
		return a.Offset
	}
	frac := float64(t-a.At) / float64(b.At-a.At)
	ms := float64(a.Offset.Milliseconds()) + frac*float64((b.Offset-a.Offset).Milliseconds())
	return time.Duration(math.Round(ms)) * time.Millisecond
}

// Apply shifts cues by the sync map: each end by the offset at that time.
// A cue that crosses a backward jump keeps its length. Cues that end
// before 0 are dropped, ones starting before 0 start at 0, and the result
// is in start order.
func Apply(anchors []state.Anchor, cues []subconv.Cue) []subconv.Cue {
	out := make([]subconv.Cue, 0, len(cues))
	for _, c := range cues {
		start := c.Start + Offset(anchors, c.Start)
		end := c.End + Offset(anchors, c.End)
		if end <= start {
			end = start + (c.End - c.Start)
		}
		if end <= 0 {
			continue
		}
		start = max(start, 0)
		out = append(out, subconv.Cue{Start: start, End: end, Text: c.Text})
	}
	slices.SortStableFunc(out, func(a, b subconv.Cue) int { return int(a.Start - b.Start) })
	return out
}

// Export bakes the sync map into a WebVTT file and returns the new file.
// With no anchors the cues are rewritten unchanged.
func Export(vtt []byte, anchors []state.Anchor) ([]byte, error) {
	if err := Validate(anchors); err != nil {
		return nil, err
	}
	text, _, err := subconv.Decode(vtt, nil)
	if err != nil {
		return nil, err
	}
	cues, err := subconv.Parse(text, subconv.VTT, 0)
	if err != nil {
		return nil, err
	}
	return subconv.WriteVTT(Apply(anchors, cues)), nil
}
