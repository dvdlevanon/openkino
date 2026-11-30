package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/layout"
	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/provider/all"
)

// reported is an error whose details were already printed; it only sets
// the exit code.
type reported struct{ code int }

func (r reported) Error() string { return fmt.Sprintf("exit %d", r.code) }

// stepFlags are the flags every step command has.
type stepFlags struct {
	fs      *flag.FlagSet
	asJSON  *bool
	force   *bool
	verbose *bool
}

func newStepFlags(stdio *IO, name, usage string) stepFlags {
	fs, asJSON := newFlags(stdio, name)
	f := stepFlags{fs: fs, asJSON: asJSON,
		force:   fs.Bool("force", false, "run the step again even where it is done"),
		verbose: fs.Bool("verbose", false, "log progress to stderr"),
	}
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: openkino "+usage)
		fs.PrintDefaults()
	}
	return f
}

// OpenEnv finds the root, loads and checks the config and makes the
// ingest Env, logging to log. For commands from higher layers.
func OpenEnv(stdio *IO, log *slog.Logger) (*ingest.Env, error) { return openEnvWith(stdio, log) }

// Logger is the log a command writes: openkino's columns (logx), to out,
// at def, or one level more with verbose; OPENKINO_LOG (debug, info,
// warn, error) sets the level for any command.
func Logger(stdio *IO, out io.Writer, def slog.Level, verbose bool) *slog.Logger {
	level := def
	if verbose {
		level -= 4 // warn → info → debug
	}
	getenv := stdio.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	level = logx.ParseLevel(getenv("OPENKINO_LOG"), level)
	return logx.New(out, level)
}

// openEnv makes the Env of an admin command: warnings to stderr (stdout
// is the command's output, which scripts read), info with --verbose.
func openEnv(stdio *IO, verbose bool) (*ingest.Env, error) {
	return openEnvWith(stdio, Logger(stdio, stdio.Stderr, slog.LevelWarn, verbose))
}

// openEnvWith finds the root, loads the config and makes the ingest Env.
func openEnvWith(stdio *IO, log *slog.Logger) (*ingest.Env, error) {
	start := time.Now()
	root, cfg, err := loadRoot(stdio)
	if err != nil {
		return nil, err
	}
	l, err := layout.New(root)
	if err != nil {
		return nil, err
	}
	logx.Component(log, "config").Info("config loaded", "root", root, "took", time.Since(start))
	keepScripts(l, log)
	env, err := ingest.NewEnv(l, cfg, all.Registry(), log)
	if err != nil {
		return nil, err
	}
	if stdio.Interactive {
		env.Ask = &terminal{in: bufio.NewReader(stdio.Stdin), out: stdio.Stderr}
	}
	return env, nil
}

// terminal asks questions on stdin/stderr.
type terminal struct {
	in  *bufio.Reader
	out io.Writer
	// line is the read still waiting for a line, from an Ask that gave up
	// (Ctrl-C); the next Ask takes its answer.
	line chan readLine
}

type readLine struct {
	s   string
	err error
}

func (t *terminal) Ask(ctx context.Context, lines []string, prompt string) (string, error) {
	for _, l := range lines {
		fmt.Fprintln(t.out, l)
	}
	fmt.Fprint(t.out, prompt)
	if t.line == nil {
		t.line = make(chan readLine, 1)
		go func() {
			s, err := t.in.ReadString('\n')
			t.line <- readLine{s, err}
		}()
	}
	var r readLine
	select {
	case <-ctx.Done():
		fmt.Fprintln(t.out)
		return "", ctx.Err() // the read goes on; nothing else asks after Ctrl-C
	case r = <-t.line:
		t.line = nil
	}
	if r.err != nil && (r.s == "" || !errors.Is(r.err, io.EOF)) {
		if errors.Is(r.err, io.EOF) {
			return "", fmt.Errorf("no answer (end of input): %w", ingest.ErrNeedsHuman)
		}
		return "", r.err
	}
	return strings.TrimSpace(r.s), nil
}

// report prints results and turns them into an exit code.
func report(stdio *IO, asJSON bool, command string, res ingest.Results) error {
	if asJSON {
		if res == nil {
			res = ingest.Results{}
		}
		if err := writeJSON(stdio.Stdout, struct {
			Command string         `json:"command"`
			Results ingest.Results `json:"results"`
			Counts  map[string]int `json:"counts"`
		}{command, res, res.Count()}); err != nil {
			return err
		}
	} else {
		var b strings.Builder
		for _, o := range res {
			fmt.Fprintf(&b, "%-11s %s", o.Status, o.Item)
			if o.Message != "" {
				fmt.Fprintf(&b, ": %s", o.Message)
			}
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s: %s\n", command, res.Summary())
		if _, err := fmt.Fprint(stdio.Stdout, b.String()); err != nil {
			return err
		}
	}
	switch res.Worst() {
	case ingest.StatusFailed:
		return reported{ExitFailed}
	case ingest.StatusNeedsHuman:
		return reported{ExitNeedsHuman}
	}
	return nil
}

// stepCommand makes a command that runs one job step on the jobs named
// on the command line, or on every job ready for it.
func stepCommand(step, summary string, waiting bool, fn func(*ingest.Env) ingest.StepFunc) command {
	return command{name: step, summary: summary, run: func(ctx context.Context, stdio *IO, args []string) error {
		return runStep(ctx, stdio, step, step, args, waiting, fn)
	}}
}

func runStep(ctx context.Context, stdio *IO, step, name string, args []string, waiting bool, fn func(*ingest.Env) ingest.StepFunc) error {
	f := newStepFlags(stdio, name, name+" [flags] [job…]")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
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
	res := env.RunStep(ctx, step, pos, ingest.RunOptions{Force: *f.force, Waiting: waiting}, fn(env))
	return report(stdio, *f.asJSON, name, res)
}

func ingestCommands() []command {
	return []command{
		{name: "scan", summary: "find videos in raw/ and create a job for each new one", run: runScan},
		{name: job.StepIdentify, summary: "work out what each job's video is (asks when unsure; --no-ask leaves those waiting)", run: runIdentify},
		{name: "probe", summary: "check a job's source (or any video file) against the media spec", run: runProbe},
		{name: job.StepEncode, summary: "a job: extract subtitles, remux; a library video id: its AV1 encode", run: runEncode},
		stepCommand(job.StepMeta, "fetch metadata, credits and pictures into meta.json", false,
			func(e *ingest.Env) ingest.StepFunc { return e.Meta }),
		stepCommand(job.StepPeople, "fetch missing people and companies into people/ and companies/", false,
			func(e *ingest.Env) ingest.StepFunc { return e.People }),
		stepCommand(job.StepImages, "make the resized pictures the UI loads", false,
			func(e *ingest.Env) ingest.StepFunc { return e.Images }),
		{name: "subs", summary: "subtitles: fetch, convert, pick, export", run: runSubs},
		stepCommand(job.StepPlace, "verify a finished job and move it into library/", false,
			func(e *ingest.Env) ingest.StepFunc { return e.Place }),
		{name: "build", summary: "rebuild catalog.db from library/", run: runBuild},
		{name: "check", summary: "report library problems", run: runCheck},
	}
}

// runIdentify runs identify. --no-ask asks nothing: an unclear job waits,
// so ingest.sh can match everything it can first and ask after. Each
// question is headed with its place among those this run may still ask
// ("question 3 of 9"), counted again at each, since one answer can settle
// other jobs (a series chosen for one episode, for its others).
func runIdentify(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, job.StepIdentify, "identify [flags] [job…]")
	noAsk := f.fs.Bool("no-ask", false, "ask nothing: jobs that need a person wait for a later run")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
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
	if *noAsk {
		env.Ask = nil
	}
	fn := env.Identify
	if env.Ask != nil {
		q := &numbered{Asker: env.Ask, asked: map[string]bool{}, count: func(except map[string]bool) (int, error) {
			return env.ToIdentify(pos, except)
		}}
		env.Ask = q
		fn = func(ctx context.Context, j *job.Job) (string, error) {
			q.job, q.shown = j.ID, false
			return env.Identify(ctx, j)
		}
	}
	res := env.RunStep(ctx, job.StepIdentify, pos, ingest.RunOptions{Force: *f.force, Waiting: true}, fn)
	return report(stdio, *f.asJSON, job.StepIdentify, res)
}

// numbered heads the first question about each job with how many jobs
// were asked about so far, of those plus the ones that may still ask.
type numbered struct {
	ingest.Asker
	job   string          // the job identify runs on now
	shown bool            // its heading is out
	asked map[string]bool // jobs asked about in this run
	count func(except map[string]bool) (int, error)
}

func (q *numbered) Ask(ctx context.Context, lines []string, prompt string) (string, error) {
	if !q.shown {
		q.shown = true
		q.asked[q.job] = true
		left, err := q.count(q.asked)
		if err != nil {
			return "", err
		}
		heading := fmt.Sprintf("── question %d of %d ──", len(q.asked), len(q.asked)+left)
		lines = append([]string{"", heading}, strings.TrimPrefix(strings.Join(lines, "\n"), "\n"))
	}
	return q.Asker.Ask(ctx, lines, prompt)
}

func runScan(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "scan", "scan [flags] [path in raw/…]")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	return report(stdio, *f.asJSON, "scan", env.Scan(ctx, pos))
}

func runProbe(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "probe", "probe [flags] [job… | video file]")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	// A video file outside any job: just describe it.
	if len(pos) == 1 {
		if _, err := env.FindJob(pos[0]); err != nil {
			r, rep, err := env.ProbeFile(ctx, pos[0])
			if err != nil {
				return err
			}
			if *f.asJSON {
				return writeJSON(stdio.Stdout, struct {
					Result    any    `json:"result"`
					Compliant bool   `json:"compliant"`
					Report    string `json:"report"`
				}{r, rep.Compliant(), rep.String()})
			}
			fmt.Fprintf(stdio.Stdout, "%s: %dx%d %s %s, %d audio, %d subtitle stream(s)\n%s\n",
				pos[0], r.Video.Width, r.Video.Height, r.Video.Codec, r.Video.HDR, len(r.Audio), len(r.Subtitles), rep)
			if rep.Fatal != "" {
				return reported{ExitFailed}
			}
			return nil
		}
	}
	res := env.RunStep(ctx, job.StepProbe, pos, ingest.RunOptions{Force: *f.force}, env.Probe)
	return report(stdio, *f.asJSON, "probe", res)
}

func runSubs(ctx context.Context, stdio *IO, args []string) error {
	steps := map[string]struct {
		step string
		fn   func(*ingest.Env) ingest.StepFunc
	}{
		"fetch":   {job.StepSubsFetch, func(e *ingest.Env) ingest.StepFunc { return e.SubsFetch }},
		"convert": {job.StepSubsConvert, func(e *ingest.Env) ingest.StepFunc { return e.SubsConvert }},
		"pick":    {job.StepSubsPick, func(e *ingest.Env) ingest.StepFunc { return e.SubsPick }},
	}
	if len(args) == 0 {
		fmt.Fprintln(stdio.Stderr, "usage: openkino subs fetch|convert|pick [flags] [job…]\n       openkino subs export [flags] <video id or folder>\n       openkino subs requests [flags]")
		return reported{ExitFailed}
	}
	switch args[0] {
	case "export":
		return runSubsExport(ctx, stdio, args[1:])
	case "requests":
		return runSubsRequests(ctx, stdio, args[1:])
	}
	s, ok := steps[args[0]]
	if !ok {
		return fmt.Errorf("unknown subs command %q (fetch, convert, pick, export)", args[0])
	}
	return runStep(ctx, stdio, s.step, "subs "+args[0], args[1:], false, s.fn)
}

func runSubsExport(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "subs export", "subs export [flags] <video id or folder>")
	file := f.fs.String("file", "", "only this subtitle (subs/<lang>.<source>-<id>.vtt)")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		f.fs.Usage()
		return reported{ExitFailed}
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	msg, err := env.SubsExport(ctx, pos[0], *file)
	o := ingest.Outcome{Item: pos[0], Step: "subs export", Status: ingest.StatusDone, Message: msg}
	if err != nil {
		o.Status, o.Message = ingest.StatusFailed, err.Error()
	}
	return report(stdio, *f.asJSON, "subs export", ingest.Results{o})
}

func runSubsRequests(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "subs requests", "subs requests [flags]")
	list := f.fs.Bool("list", false, "only list the queued searches")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	if *list {
		reqs, err := env.QueuedRequests(ctx)
		if err != nil {
			return err
		}
		if *f.asJSON {
			return writeJSON(stdio.Stdout, reqs)
		}
		if len(reqs) == 0 {
			fmt.Fprintln(stdio.Stdout, "no subtitle searches queued")
			return nil
		}
		for _, r := range reqs {
			line := fmt.Sprintf("%-22s %-4s queued %s", r.VideoID, r.Language, r.RequestedAt.Local().Format("2006-01-02 15:04"))
			if r.Message != "" {
				line += ": " + r.Message
			}
			fmt.Fprintln(stdio.Stdout, line)
		}
		fmt.Fprintf(stdio.Stdout, "\n%d subtitle search(es) queued: ./subs.sh runs them\n", len(reqs))
		return nil
	}
	return report(stdio, *f.asJSON, "subs requests", env.ProcessRequests(ctx))
}

func runBuild(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "build", "build [flags]")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	rep, err := env.Build(ctx)
	if err != nil {
		return err
	}
	if *f.asJSON {
		return writeJSON(stdio.Stdout, rep)
	}
	for _, p := range rep.Problems {
		fmt.Fprintln(stdio.Stderr, "left out:", p)
	}
	_, err = fmt.Fprintf(stdio.Stdout, "build: %d movies, %d series (%d episodes), %d people, %d companies\n",
		rep.Movies, rep.Series, rep.Episodes, rep.People, rep.Companies)
	return err
}

func runCheck(ctx context.Context, stdio *IO, args []string) error {
	f := newStepFlags(stdio, "check", "check [flags]")
	deep := f.fs.Bool("deep", false, "probe every video file again (slow)")
	pos, err := parse(f.fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := openEnv(stdio, *f.verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	problems, err := env.Check(ctx, *deep)
	if err != nil {
		return err
	}
	if *f.asJSON {
		if problems == nil {
			problems = []ingest.Problem{}
		}
		if err := writeJSON(stdio.Stdout, struct {
			Problems []ingest.Problem `json:"problems"`
		}{problems}); err != nil {
			return err
		}
	} else {
		for _, p := range problems {
			fmt.Fprintf(stdio.Stdout, "%s: %s\n", p.Path, p.Problem)
		}
		fmt.Fprintf(stdio.Stdout, "check: %d problem(s)\n", len(problems))
	}
	if len(problems) > 0 {
		return reported{ExitFailed}
	}
	return nil
}
