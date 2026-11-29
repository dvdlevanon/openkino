package ingest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/logx"
)

// JobDir is work/<id>.
func (e *Env) JobDir(id string) string { return filepath.Join(e.L.Work(), id) }

// Jobs loads every job in work/, sorted by id.
func (e *Env) Jobs() ([]*job.Job, error) {
	entries, err := os.ReadDir(e.L.Work())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*job.Job
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		j, err := job.Load(e.JobDir(ent.Name()), job.Options{Now: e.Now})
		if errors.Is(err, fs.ErrNotExist) {
			continue // not a job (yet)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, nil
}

// FindJob finds a job by id, or by its directory under work/ or failed/.
func (e *Env) FindJob(arg string) (*job.Job, error) {
	candidates := []string{arg}
	if !strings.ContainsRune(arg, os.PathSeparator) {
		candidates = []string{e.JobDir(arg), filepath.Join(e.L.Failed(), arg)}
	}
	for _, dir := range candidates {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		j, err := job.Load(abs, job.Options{Now: e.Now})
		if err == nil {
			return j, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("no job %q in work/ or failed/", arg)
}

// StepFunc does one step on a job and returns a one-line message.
type StepFunc func(ctx context.Context, j *job.Job) (string, error)

// RunOptions changes how RunStep picks jobs.
type RunOptions struct {
	// Force runs the step again even if it is done.
	Force bool
	// Waiting includes jobs that wait for a person (identify asks again).
	Waiting bool
}

// RunStep runs step on the jobs named by args, or on every job ready for it
// when there are none. Each job is locked while it runs; a done step is
// skipped (unless forced), so running a command twice changes nothing.
// A step returning ErrFatal moves its job to failed/; ErrNeedsHuman leaves
// it waiting in work/; any other error is recorded and the job stays
// active for the next run.
func (e *Env) RunStep(ctx context.Context, step string, args []string, opts RunOptions, fn StepFunc) Results {
	var targets []*job.Job
	explicit := len(args) > 0
	if explicit {
		for _, a := range args {
			j, err := e.FindJob(a)
			if err != nil {
				return Results{{Item: a, Step: step, Status: StatusFailed, Message: err.Error()}}
			}
			targets = append(targets, j)
		}
	} else {
		all, err := e.Jobs()
		if err != nil {
			return Results{{Item: "work/", Step: step, Status: StatusFailed, Message: err.Error()}}
		}
		for _, j := range all {
			if j.Status == job.StatusActive || (opts.Waiting && j.Status == job.StatusNeedsHuman) {
				targets = append(targets, j)
			}
		}
	}

	var out Results
	for _, j := range targets {
		if ctx.Err() != nil {
			out = append(out, Outcome{Item: j.ID, Step: step, Status: StatusSkipped, Message: Stopped})
			break
		}
		start := time.Now()
		o := e.runOne(ctx, step, j.Dir(), explicit, opts, fn)
		if o.Status == StatusSkipped && !explicit && o.Message == "" {
			continue // not ready for this step: say nothing
		}
		e.logStep(ctx, o, time.Since(start))
		out = append(out, o)
	}
	return out
}

// Stopped is the message of a step stopped by Ctrl-C.
const Stopped = "stopped (Ctrl-C): this step runs again next time"

func (e *Env) runOne(ctx context.Context, step, dir string, explicit bool, opts RunOptions, fn StepFunc) Outcome {
	o := Outcome{Item: filepath.Base(dir), Step: step}
	unlock, err := job.Lock(dir)
	if err != nil {
		o.Status, o.Message = StatusSkipped, err.Error()
		return o
	}
	defer func() { _ = unlock() }()
	j, err := job.Load(dir, job.Options{Now: e.Now}) // fresh, now that it is ours
	if err != nil {
		o.Status, o.Message = StatusFailed, err.Error()
		return o
	}
	if j.Status == job.StatusNeedsHuman && e.Ask == nil && j.DecidedBy() == buildinfo.Version {
		// Still nobody to ask, and this openkino already judged it: say
		// so without touching the job. Another openkino (a new binary)
		// tries again, so what it now decides alone is not asked.
		o.Status, o.Message = StatusNeedsHuman, "waits for a person"
		if n := len(j.Errors); n > 0 {
			o.Message = j.Errors[n-1].Message
		}
		return o
	}
	if j.Done(step) && !opts.Force {
		o.Status = StatusSkipped
		if explicit {
			o.Message = "already done"
		}
		return o
	}
	if missing := missingBefore(j, step); missing != "" {
		o.Status = StatusSkipped
		if explicit {
			o.Status, o.Message = StatusFailed, fmt.Sprintf("run %s first", missing)
		}
		return o
	}
	if err := j.Begin(step); err != nil {
		o.Status, o.Message = StatusFailed, err.Error()
		return o
	}
	msg, err := fn(ctx, j)
	o.Message = msg
	switch {
	case err == nil:
		if err := j.Finish(step); err != nil {
			o.Status, o.Message = StatusFailed, err.Error()
			return o
		}
		o.Status = StatusDone
		if step == job.StepPlace {
			// The job is in the library now; its work dir goes to the trash.
			if _, err := e.blob.Trash(e.rel(dir)); err != nil {
				e.Log.Warn("could not trash the finished job", "job", j.ID, "err", err)
			}
		}
	case ctx.Err() != nil:
		// Stopped (Ctrl-C) mid-step: not the job's fault, so not recorded,
		// and never a reason to move it to failed/.
		o.Status, o.Message = StatusSkipped, Stopped
	case errors.Is(err, ErrDropped):
		o.Status, o.Message = StatusDone, err.Error()
		_ = j.Fail(step, err.Error(), false)
		if _, err := e.blob.Trash(e.rel(dir)); err != nil {
			o.Message += " (and trashing the job: " + err.Error() + ")"
		}
	case errors.Is(err, ErrNeedsHuman):
		o.Status, o.Message = StatusNeedsHuman, err.Error()
		_ = j.Fail(step, err.Error(), true)
	case errors.Is(err, ErrFatal):
		o.Status, o.Message = StatusFailed, err.Error()
		_ = j.Fail(step, err.Error(), false)
		if moveErr := e.toFailed(j); moveErr != nil {
			o.Message += " (and moving it to failed/: " + moveErr.Error() + ")"
		} else {
			o.Message += "; moved to failed/" + j.ID
		}
	default:
		o.Status, o.Message = StatusFailed, err.Error()
		// Recorded, but the job stays active: a later run may succeed.
		j.Errors = append(j.Errors, job.Error{Step: step, At: e.Now(), Message: err.Error()})
		_ = j.Save()
	}
	return o
}

// missingBefore returns the first step before step that is not done.
func missingBefore(j *job.Job, step string) string {
	for _, s := range job.Steps[:slices.Index(job.Steps, step)] {
		if !j.Done(s) {
			return s
		}
	}
	return ""
}

// toFailed moves a job's directory to failed/<id>/, writes reason.txt and
// takes its source out of raw/ into it (see stashSource). A stop between
// the two leaves the source in raw/; scan's sweep moves it then.
func (e *Env) toFailed(j *job.Job) error {
	dst := j.Dir()
	if filepath.Dir(dst) != e.L.Failed() {
		dst = filepath.Join(e.L.Failed(), j.ID)
		if err := e.blob.Move(e.rel(j.Dir()), e.rel(dst)); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dst, "reason.txt"), []byte(j.Reason()), 0o644); err != nil {
		return err
	}
	return e.stashSource(j, dst)
}

// rel is a path relative to the root, slash-separated.
func (e *Env) rel(p string) string {
	r, err := filepath.Rel(e.L.Root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// abs is a root-relative path made absolute.
func (e *Env) abs(rel string) string { return filepath.Join(e.L.Root, filepath.FromSlash(rel)) }

// ToIdentify counts the jobs an identify run on args (none: every job)
// may still ask about: not identified and not matched by a person, and
// not in except (the jobs already asked about). Named jobs all count.
func (e *Env) ToIdentify(args []string, except map[string]bool) (int, error) {
	if len(args) > 0 {
		return max(len(args)-len(except), 0), nil
	}
	all, err := e.Jobs()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, j := range all {
		if !except[j.ID] && waitsForMatch(j) {
			n++
		}
	}
	return n, nil
}

// logStep logs a job step's outcome: done at info, anything else at warn,
// with the time it took.
func (e *Env) logStep(ctx context.Context, o Outcome, took time.Duration) {
	level := slog.LevelInfo
	if o.Status == StatusFailed || o.Status == StatusNeedsHuman {
		level = slog.LevelWarn
	}
	logx.Component(e.Log, "ingest").Log(ctx, level, o.Step+" "+o.Status, "job", o.Item, "took", took, "msg", o.Message)
}
