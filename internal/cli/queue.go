package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/job"
)

// isVideoID tells a library video id (tt…, tt…-s01e04, ok-…) from a job id.
func isVideoID(s string) bool {
	if _, _, _, ok := ids.ParseEpisode(s); ok {
		return true
	}
	return ids.IsIMDbTitle(s) || strings.HasPrefix(s, "ok-")
}

// runEncode is the encode step on jobs, or, given library video ids, their
// AV1 encodes (what encode.sh runs).
func runEncode(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "encode", "encode [flags] [job…]\n       openkino encode [flags] <library video id…>")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	library := len(pos) > 0
	for _, p := range pos {
		library = library && isVideoID(p)
	}
	if !library {
		return runStep(ctx, stdio, job.StepEncode, job.StepEncode, args, false, func(e *ingest.Env) ingest.StepFunc { return e.Encode })
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	if !*f.asJSON {
		on, done := liveProgress(stdio.Stderr, env.Now)
		env.OnProgress = on
		defer done()
	}
	var res ingest.Results
	busy := false
	for _, id := range pos {
		o := ingest.Outcome{Item: id, Step: "encode", Status: ingest.StatusDone}
		msg, err := env.EncodeVideo(ctx, id)
		o.Message = msg
		switch {
		case errors.Is(err, ingest.ErrEncodeRunning):
			fmt.Fprintln(stdio.Stderr, "openkino encode:", err)
			return reported{ExitEncodeRunning}
		case errors.Is(err, ingest.ErrVideoBusy):
			o.Status, o.Message = ingest.StatusSkipped, "the audio stopgap is changing it now: it is encoded later"
			busy = true
		case err != nil:
			o.Status, o.Message = ingest.StatusFailed, err.Error()
		}
		res = append(res, o)
		if ctx.Err() != nil {
			break
		}
	}
	if err := report(stdio, *f.asJSON, "encode", res); err != nil || !busy {
		return err
	}
	return reported{ExitVideoBusy}
}

// runQueue lists the encode queue.
func runQueue(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "queue")
	idsOnly := fs.Bool("ids", false, "only the video ids, in order, one per line (for encode.sh)")
	width := fs.Int("width", 0, "characters per line (default: cli.width in openkino.yaml)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, false)
	if err != nil {
		return err
	}
	defer env.Close()
	q, err := env.EncodeQueue(ctx)
	if err != nil {
		return err
	}
	switch {
	case *asJSON:
		if q == nil {
			q = []ingest.QueuedVideo{}
		}
		return writeJSON(stdio.Stdout, q)
	case *idsOnly:
		for _, v := range q {
			fmt.Fprintln(stdio.Stdout, v.VideoID)
		}
		return nil
	}
	w := *width
	if w == 0 {
		w = env.Cfg.Width
	}
	if w < 40 {
		return fmt.Errorf("--width: at least 40")
	}
	running, isRunning := env.EncodeRunning()
	printQueue(stdio.Stdout, q, running, isRunning, w)
	return nil
}

// printQueue writes the queue as a table no wider than width.
func printQueue(w io.Writer, q []ingest.QueuedVideo, running ingest.StepProgress, isRunning bool, width int) {
	var b strings.Builder
	var total int64
	for _, v := range q {
		total += v.EstimateMS
	}
	head := fmt.Sprintf("%d video(s) wait for their encode", len(q))
	switch {
	case len(q) == 0:
		head = "nothing waits for its encode"
	case total > 0:
		head += ", about " + words(time.Duration(total)*time.Millisecond) + " at the last encode's speed"
	}
	if isRunning {
		head += "; encoding " + running.Item + " now"
	}
	b.WriteString(fit(head, width) + "\n")
	if len(q) > 0 {
		b.WriteString(strings.Repeat("─", width) + "\n")
	}
	// #, title, id, codec and size, length, file size, estimate, state.
	const fixed = 4 + 2 + 18 + 2 + 15 + 2 + 7 + 2 + 7 + 2 + 7
	titleW := max(10, width-fixed-2-20)
	for i, v := range q {
		est := "-"
		if v.EstimateMS > 0 {
			est = "~" + words(time.Duration(v.EstimateMS)*time.Millisecond)
		}
		state := ""
		if isRunning && running.Item == v.VideoID {
			state = "ENCODING"
			if running.TotalMS > 0 {
				state += " " + describe(running)
			}
		}
		line := fmt.Sprintf("%4d  %-*s  %-18s  %-15s  %7s  %7s  %7s", i+1, titleW, fit(v.Title, titleW), fit(v.VideoID, 18),
			fit(fmt.Sprintf("%s %dx%d", v.Codec, v.Width, v.Height), 15), clockOf(v.DurationMS), sizeOf(v.SizeBytes), est)
		if state != "" {
			line += "  " + state
		}
		b.WriteString(fit(line, width) + "\n")
	}
	fmt.Fprint(w, b.String())
}
