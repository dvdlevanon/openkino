package ingest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ids"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/provider"
)

// NotOnIMDb is resolve's answer for a title with no IMDb id: it keeps its
// own ok- id.
const NotOnIMDb = "none"

// Resolve fixes a job's match by hand: imdbID is the movie's or the
// series' IMDb id (the season and episode still come from the name), or
// NotOnIMDb. A job in failed/ comes back to work/, its source back to
// raw/. Identify then runs
// again on it, keeping the person's match and asking about duplicates, so
// the job continues.
func (e *Env) Resolve(ctx context.Context, arg, imdbID string) Results {
	o := Outcome{Item: arg, Step: "resolve"}
	fail := func(err error) Results {
		o.Status, o.Message = StatusFailed, err.Error()
		return Results{o}
	}
	j, err := e.FindJob(arg)
	if err != nil {
		return fail(err)
	}
	o.Item = j.ID
	if imdbID != NotOnIMDb && !ids.IsIMDbTitle(imdbID) {
		return fail(fmt.Errorf("%q is not an IMDb title id (tt…) or %q", imdbID, NotOnIMDb))
	}
	if filepath.Dir(j.Dir()) == e.L.Failed() {
		if err := e.unstashSource(j.Dir()); err != nil {
			return fail(err)
		}
		dst := e.JobDir(j.ID)
		if err := e.blob.Move(e.rel(j.Dir()), e.rel(dst)); err != nil {
			return fail(err)
		}
		_ = os.Remove(filepath.Join(dst, "reason.txt"))
		if j, err = job.Load(dst, job.Options{Now: e.Now}); err != nil {
			return fail(err)
		}
	}
	unlock, err := job.Lock(j.Dir())
	if err != nil {
		return fail(err)
	}
	p := e.parse(j)
	m := &job.Match{Kind: p.Kind, Title: p.Title, Year: p.Year, Season: p.Season, Episode: p.Episode,
		Confidence: 1, Reason: "set by hand with resolve", By: ByHuman}
	if m.Kind == "" {
		m.Kind = meta.KindMovie
	}
	if imdbID != NotOnIMDb {
		set, err := e.Providers(ctx, provider.CapMetadata)
		if err != nil {
			_ = unlock()
			return fail(err)
		}
		c, err := set.Metadata.Lookup(ctx, meta.IDs{IMDb: imdbID}, "")
		if err != nil {
			_ = unlock()
			return fail(err)
		}
		m.Kind, m.ID, m.IDs, m.Title, m.Year = c.Kind, imdbID, c.IDs, c.Title, c.Year
		m.IDs.IMDb = imdbID
		if m.Kind == meta.KindSeries && m.Episode < 1 {
			_ = unlock()
			return fail(fmt.Errorf("%s is a series, but the file name has no episode number", c.Title))
		}
	}
	fillOKID(m, j)
	if err := j.Reset(job.StepIdentify); err != nil {
		_ = unlock()
		return fail(err)
	}
	j.Match = m
	j.Errors = nil
	if err := j.Save(); err != nil {
		_ = unlock()
		return fail(err)
	}
	_ = unlock()
	return e.RunStep(ctx, job.StepIdentify, []string{j.ID}, RunOptions{}, e.Identify)
}

// JobInfo is one job, for listings.
type JobInfo struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Next   string `json:"next,omitempty"`
	Source string `json:"source"`
	Match  string `json:"match,omitempty"`
	Error  string `json:"error,omitempty"`
	Failed bool   `json:"failed,omitempty"` // in failed/
	// Running is set while a process works on the job: the step and since
	// when, and how far it has got when the step reports that (encode).
	Running *Running `json:"running,omitempty"`
	// Stopped is how far a long step got before it was stopped (a crash,
	// Ctrl-C): it starts over on the next run.
	Stopped *StepProgress `json:"stopped,omitempty"`
}

// Running is a step in progress.
type Running struct {
	Step     string        `json:"step"`
	Since    time.Time     `json:"since,omitzero"`
	Progress *StepProgress `json:"progress,omitempty"`
}

// ListJobs lists the jobs in work/ and failed/.
func (e *Env) ListJobs() ([]JobInfo, error) {
	var out []JobInfo
	add := func(j *job.Job, failed bool) {
		info := JobInfo{ID: j.ID, Status: j.Status, Source: j.Source.Path, Failed: failed}
		if next, ok := j.Next(); ok {
			info.Next = next
		}
		if j.Match != nil {
			info.Match = j.Match.ID + " " + j.Match.Title
		}
		// The last error, but not a Ctrl-C an older openkino recorded.
		for _, x := range slices.Backward(j.Errors) {
			if !strings.Contains(x.Message, context.Canceled.Error()) {
				info.Error = x.Step + ": " + x.Message
				break
			}
		}
		if !failed {
			p, hasProgress := LoadProgress(j.Dir())
			switch {
			case job.Held(j.Dir()):
				info.Running = &Running{Step: info.Next, Since: j.Steps[info.Next].StartedAt}
				if hasProgress && p.Step == info.Next {
					info.Running.Progress = &p
				}
			case hasProgress:
				info.Stopped = &p
			}
		}
		out = append(out, info)
	}
	jobs, err := e.Jobs()
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		add(j, false)
	}
	dirs, err := subdirs(e.L.Failed())
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		if j, err := job.Load(d, job.Options{Now: e.Now}); err == nil {
			add(j, true)
		}
	}
	return out, nil
}

// Ready are the ids of active jobs whose match is settled, so the long
// steps can run on them unattended.
func (e *Env) Ready() ([]string, error) {
	jobs, err := e.Jobs()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, j := range jobs {
		if j.Status == job.StatusActive && j.Done(job.StepIdentify) {
			out = append(out, j.ID)
		}
	}
	return out, nil
}

// Summary is what ingest.sh reports at the end of a run.
type Summary struct {
	Added   []string  `json:"added"`   // library folders added since the run started
	Waiting []JobInfo `json:"waiting"` // jobs that wait for a person
	Failed  []JobInfo `json:"failed"`  // jobs in failed/
	Retry   []JobInfo `json:"retry"`   // active jobs whose last step failed (retried next run)
}

// Summarize lists what was added since a time, and what is left.
func (e *Env) Summarize(since time.Time) (Summary, error) {
	var s Summary
	for _, top := range []string{e.L.Movies(), e.L.Series()} {
		var paths []string
		if top == e.L.Movies() {
			paths, _ = filepath.Glob(filepath.Join(top, "*", meta.FileName))
		} else {
			paths, _ = filepath.Glob(filepath.Join(top, "*", "s*", "e*", meta.FileName))
		}
		for _, p := range paths {
			d, err := meta.Load(p)
			if err != nil {
				continue
			}
			var added time.Time
			switch x := d.(type) {
			case *meta.Movie:
				added = x.AddedAt
			case *meta.Episode:
				added = x.AddedAt
			}
			if !added.Before(since) {
				s.Added = append(s.Added, e.rel(filepath.Dir(p)))
			}
		}
	}
	sort.Strings(s.Added)
	jobs, err := e.ListJobs()
	if err != nil {
		return s, err
	}
	for _, j := range jobs {
		switch {
		case j.Failed:
			s.Failed = append(s.Failed, j)
		case j.Status == job.StatusNeedsHuman:
			s.Waiting = append(s.Waiting, j)
		case j.Error != "":
			s.Retry = append(s.Retry, j)
		}
	}
	return s, nil
}

// String is the summary for people.
func (s Summary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "added: %d\n", len(s.Added))
	for _, a := range s.Added {
		fmt.Fprintf(&b, "  %s\n", a)
	}
	section := func(title string, list []JobInfo, hint string) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s: %d (%s)\n", title, len(list), hint)
		for _, j := range list {
			fmt.Fprintf(&b, "  %s (%s): %s\n", j.ID, j.Source, j.Error)
		}
	}
	section("waiting for you", s.Waiting, "run ./ingest.sh on a terminal to answer, or openkino resolve <job> <imdb id>")
	section("failed", s.Failed, "see failed/<job>/reason.txt; openkino resolve fixes a wrong match")
	section("will retry", s.Retry, "the next run tries again")
	return b.String()
}
