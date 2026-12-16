package cli

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/layout"
	"github.com/dvdlevanon/openkino/internal/logx"
)

// The scripts init writes into the root.
var (
	//go:embed ingest.sh
	ingestScript []byte
	//go:embed refresh.sh
	refreshScript []byte
	//go:embed encode.sh
	encodeScript []byte
	//go:embed subs.sh
	subsScript []byte
	//go:embed programme.sh
	programmeScript []byte
)

// scripts are the root's scripts by file name.
var scripts = []struct {
	name string
	data []byte
}{{"ingest.sh", ingestScript}, {"encode.sh", encodeScript}, {"refresh.sh", refreshScript}, {"subs.sh", subsScript}, {"programme.sh", programmeScript}}

// managedMarker is the line that lets init keep the scripts up to date.
const managedMarker = "# managed by openkino init"

// writeScript writes a script if it is missing, or replaces an older
// version that still carries the marker. It reports whether it wrote the
// file.
func writeScript(path string, data []byte) (bool, error) {
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case bytes.Equal(old, data) || !bytes.Contains(old, []byte(managedMarker)):
		return false, nil // up to date, or edited by hand
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

// keepScripts brings the root's managed scripts up to date with this
// openkino, so a new version's ingest.sh (say) runs without "init". A
// script newer than the root's is made. A running one is not disturbed: the new file is renamed into place and
// bash keeps reading the old one. Failures are only logged.
func keepScripts(l layout.Layout, log *slog.Logger) {
	for _, s := range scripts {
		path := filepath.Join(l.Root, s.name)
		if _, err := os.Stat(path); err != nil && !fileExists(filepath.Join(l.Root, scripts[0].name)) {
			continue // no scripts at all: init makes them
		}
		wrote, err := writeScript(path, s.data)
		switch {
		case err != nil:
			logx.Component(log, "scripts").Warn("cannot update a script", "file", s.name, "err", err)
		case wrote:
			logx.Component(log, "scripts").Info("script updated for this openkino", "file", s.name)
		}
	}
}

func moreCommands() []command {
	return []command{
		{name: "resolve", summary: "fix a job's match by hand: resolve <job> <imdb id | none>", run: runResolve},
		{name: "jobs", summary: "list jobs (--ready: ids ready to process; --summary)", run: runJobs},
		{name: "gc", summary: "clean up into trash/ (--purge deletes old trash; --dry-run)", run: runGC},
		{name: "queue", summary: "list library videos waiting for their encode (encode.sh encodes them)", run: runQueue},
		{name: "refresh", summary: "bring library titles up to date with the config (--dry-run)", run: runRefresh},
		{name: "shelves", summary: "fetch what Shelves need: filmographies and missing titles' cards (--dry-run)", run: runShelves},
		{name: "trivia", summary: "fetch the facts and articles library titles lack (--dry-run)", run: runTrivia},
		{name: "bios", summary: "fill the bios people lack in a metadata language from Wikipedia (--dry-run)", run: runBios},
		{name: "programme", summary: "plan the coming weeks of the simple mode's programme, and show it (--dry-run; --weeks N; --lang he)", run: runProgramme},
		{name: "redo", summary: "put a library video back into raw/ and erase its traces, for ingest.sh: redo <address | id> (--dry-run)", run: runRedo},
		{name: "audio", summary: "make audio playable until the encode: AAC, original language first (--dry-run)", run: runAudio},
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

func runRefresh(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "refresh")
	dry := fs.Bool("dry-run", false, "list what would be looked up, change nothing")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: openkino refresh [flags] [title id | folder name…]")
		fs.PrintDefaults()
	}
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	return report(stdio, *asJSON, "refresh", env.Refresh(ctx, pos, *dry))
}

func runTrivia(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "trivia")
	dry := fs.Bool("dry-run", false, "list what would be looked up, change nothing")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: openkino trivia [flags] [title id | folder name…]")
		fs.PrintDefaults()
	}
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	return report(stdio, *asJSON, "trivia", env.Trivia(ctx, pos, *dry, func(line string) { fmt.Fprintln(stdio.Stderr, "trivia: "+line) }))
}

func runBios(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "bios")
	dry := fs.Bool("dry-run", false, "count what would be looked up, change nothing")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	return report(stdio, *asJSON, "bios", env.Bios(ctx, *dry, func(line string) { fmt.Fprintln(stdio.Stderr, "bios: "+line) }))
}

// runAudio makes stopgaps for the library videos that wait for their
// encode and whose audio a browser cannot play (see ingest.Stopgaps).
func runAudio(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "audio")
	dry := fs.Bool("dry-run", false, "list the videos that need a stopgap, change nothing")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: openkino audio [flags] [video id | title id | folder name…]")
		fs.PrintDefaults()
	}
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	if !*asJSON {
		on, done := liveProgress(stdio.Stderr, env.Now)
		env.OnProgress = on
		defer done()
	}
	res, err := env.Stopgaps(ctx, pos, *dry)
	if err != nil {
		return err
	}
	return report(stdio, *asJSON, "audio", res)
}

func runRedo(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "redo")
	dry := fs.Bool("dry-run", false, "say what would move, change nothing")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), `usage: openkino redo [flags] <video or title: id or UI address>

Puts a library video back into raw/ (a title: all its videos), named after
the release it came as, and erases every trace of it, as if it had never
been ingested; then run ./ingest.sh.
  openkino redo http://kino:7777/watch/tt0756591-s01e28`)
		fs.PrintDefaults()
	}
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return reported{ExitFailed}
	}
	env, err := openEnv(stdio, false)
	if err != nil {
		return err
	}
	defer env.Close()
	res, err := env.Redo(ctx, pos[0], *dry)
	if err != nil {
		return err
	}
	if !*dry && res.Worst() != ingest.StatusFailed {
		if _, err := env.Build(ctx); err != nil {
			return fmt.Errorf("catalog: %w", err)
		}
	}
	return report(stdio, *asJSON, "redo", res)
}

func runJobs(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "jobs")
	ready := fs.Bool("ready", false, "only the ids of jobs ready to process, one per line")
	summary := fs.Bool("summary", false, "what was added and what is left")
	since := fs.String("since", "", "with --summary: count titles added from this time (RFC 3339)")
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
		if _, err = fmt.Fprint(stdio.Stdout, s); err != nil {
			return err
		}
		printLeft(ctx, stdio, env)
		return nil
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
	w := *width
	if w == 0 {
		w = env.Cfg.Width
	}
	if w < 40 {
		return errors.New("--width: at least 40")
	}
	printJobs(stdio.Stdout, jobs, env.Now(), w)
	printLeft(ctx, stdio, env)
	return nil
}

// printLeft says what the other scripts have left to do.
func printLeft(ctx context.Context, stdio *IO, env *ingest.Env) {
	if q, err := env.EncodeQueue(ctx); err == nil && len(q) > 0 {
		fmt.Fprintf(stdio.Stdout, "\n%d video(s) in the library wait for their encode: ./openkino queue, ./encode.sh\n", len(q))
	}
	if r, err := env.QueuedRequests(ctx); err == nil && len(r) > 0 {
		fmt.Fprintf(stdio.Stdout, "%d subtitle search(es) wait for the quota: ./subs.sh --list, ./subs.sh\n", len(r))
	}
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

// runShelves fetches the filmographies and cards Shelves need.
func runShelves(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "shelves")
	dry := fs.Bool("dry-run", false, "count what would be fetched, change nothing")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	rep, err := env.Shelves(ctx, *dry, func(line string) { fmt.Fprintln(stdio.Stderr, "shelves: "+line) })
	if *asJSON {
		if werr := writeJSON(stdio.Stdout, rep); werr != nil {
			return werr
		}
	} else {
		for _, p := range rep.Problems {
			fmt.Fprintf(stdio.Stdout, "problem     %s\n", p)
		}
		verb := "fetched"
		if *dry {
			verb = "to fetch (dry run)"
		}
		lists := strconv.Itoa(rep.Lists)
		if rep.Lists < 0 {
			lists = "the"
		}
		fmt.Fprintf(stdio.Stdout, "shelves: %d people with a shelf; %d filmographies, %s lists and %d cards %s; %d titles missing\n",
			rep.People, rep.Filmographies, lists, rep.Cards, verb, rep.Missing)
	}
	return err
}
