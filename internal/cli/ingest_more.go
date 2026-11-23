package cli

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

// ingestScript is ingest.sh, written into the root by init.
//
//go:embed ingest.sh
var ingestScript []byte

// managedMarker is the line that lets init keep ingest.sh up to date.
const managedMarker = "# managed by openkino init"

// writeIngestScript writes ingest.sh if it is missing, or replaces an
// older version that still carries the marker. It reports whether it
// wrote the file.
func writeIngestScript(path string) (bool, error) {
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case bytes.Equal(old, ingestScript) || !bytes.Contains(old, []byte(managedMarker)):
		return false, nil // up to date, or edited by hand
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, ingestScript, 0o755); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

func moreCommands() []command {
	return []command{
		{name: "resolve", summary: "fix a job's match by hand: resolve <job> <imdb id | none>", run: runResolve},
		{name: "jobs", summary: "list jobs (--ready: ids ready to process; --summary)", run: runJobs},
		{name: "gc", summary: "clean up into trash/ (--purge deletes old trash; --dry-run)", run: runGC},
	}
}

func runResolve(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "resolve", "resolve [flags] <job> <imdb id | none>")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		f.fs.Usage()
		return reported{ExitFailed}
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	return report(stdio, *f.asJSON, "resolve", env.Resolve(ctx, pos[0], strings.ToLower(pos[1])))
}

func runJobs(_ context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "jobs")
	ready := fs.Bool("ready", false, "only the ids of jobs ready to process, one per line")
	summary := fs.Bool("summary", false, "what was added and what is left")
	since := fs.String("since", "", "with --summary: count titles added from this time (RFC 3339)")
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
	switch {
	case *ready:
		ids, err := env.Ready()
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(stdio.Stdout, ids)
		}
		for _, id := range ids {
			fmt.Fprintln(stdio.Stdout, id)
		}
		return nil
	case *summary:
		t := time.Time{}
		if *since != "" {
			if t, err = time.Parse(time.RFC3339, *since); err != nil {
				return fmt.Errorf("--since: %w", err)
			}
		}
		s, err := env.Summarize(t)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(stdio.Stdout, s)
		}
		_, err = fmt.Fprint(stdio.Stdout, s)
		return err
	}
	jobs, err := env.ListJobs()
	if err != nil {
		return err
	}
	if *asJSON {
		if jobs == nil {
			jobs = []ingest.JobInfo{}
		}
		return writeJSON(stdio.Stdout, jobs)
	}
	for _, j := range jobs {
		where := "work/"
		if j.Failed {
			where = "failed/"
		}
		now := "next: " + orDash(j.Next)
		switch {
		case j.Running != nil:
			now = "RUNNING " + j.Running.Step
			if p := j.Running.Progress; p != nil {
				now += ": " + describe(*p)
			}
			if !j.Running.Since.IsZero() {
				now += " (for " + words(env.Now().Sub(j.Running.Since)) + ")"
			}
		case j.Stopped != nil:
			now += fmt.Sprintf(" (stopped at %.0f%%; starts over)", j.Stopped.Percent())
		}
		fmt.Fprintf(stdio.Stdout, "%-11s %s%s  %s  %s", j.Status, where, j.ID, now, j.Source)
		if j.Error != "" {
			fmt.Fprintf(stdio.Stdout, "  (%s)", j.Error)
		}
		fmt.Fprintln(stdio.Stdout)
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func runGC(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "gc")
	dry := fs.Bool("dry-run", false, "list what would be done, change nothing")
	purge := fs.Bool("purge", false, "also delete trash older than gc.trash_days")
	now := fs.Bool("now", false, "with --purge: empty the trash at once")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	if *now && !*purge {
		return errors.New("--now goes with --purge")
	}
	env, err := openEnv(stdio, false)
	if err != nil {
		return err
	}
	defer env.Close()
	acts, err := env.GC(ctx, ingest.GCOptions{DryRun: *dry, Purge: *purge, Now: *now})
	if *asJSON {
		if acts == nil {
			acts = []ingest.GCAction{}
		}
		if werr := writeJSON(stdio.Stdout, struct {
			DryRun  bool              `json:"dry_run"`
			Actions []ingest.GCAction `json:"actions"`
		}{*dry, acts}); werr != nil {
			return werr
		}
	} else {
		for _, a := range acts {
			fmt.Fprintf(stdio.Stdout, "%-19s %s: %s\n", a.Action, a.Path, a.Why)
		}
		verb := "done"
		if *dry {
			verb = "would do (dry run)"
		}
		fmt.Fprintf(stdio.Stdout, "gc: %d thing(s) %s\n", len(acts), verb)
	}
	return err
}
