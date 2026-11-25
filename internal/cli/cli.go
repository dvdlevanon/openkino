// Package cli implements the openkino admin subcommands. It sits above the
// primitives and below nothing: the server and UI never import it.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Exit codes shared by every subcommand.
const (
	ExitOK         = 0 // done
	ExitFailed     = 1 // failed, including usage errors
	ExitNeedsHuman = 2 // a person must decide
	// encode on library videos only (what encode.sh reads):
	ExitEncodeRunning = 3 // another encode runs: stop
	ExitVideoBusy     = 4 // another process changes this video now (the audio stopgap): try it later
)

// ErrNeedsHuman marks a failure that needs a person's decision; it maps to ExitNeedsHuman.
var ErrNeedsHuman = errors.New("needs a human")

// IO is what a subcommand may touch of the outside process.
type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Getwd returns the current directory; replaceable in tests.
	Getwd func() (string, error)
	// Getenv reads the environment; nil means os.Getenv.
	Getenv func(string) string
	// Interactive means a person can answer questions on Stdin.
	Interactive bool
}

// command is one subcommand.
type command struct {
	name    string
	summary string
	// run parses its own flags from args and does the job.
	run func(ctx context.Context, io *IO, args []string) error
}

// Command is a subcommand from a higher layer (serve, from the API),
// passed in by main so the CLI never imports it.
type Command struct {
	Name    string
	Summary string
	Run     func(ctx context.Context, io *IO, args []string) error
}

func commands(extra []Command) []command {
	cmds := []command{
		{name: "version", summary: "print the openkino version", run: runVersion},
		{name: "init", summary: "create the openkino layout and a default openkino.yaml", run: runInit},
		{name: "config", summary: "validate openkino.yaml and print the effective settings", run: runConfig},
	}
	cmds = append(cmds, ingestCommands()...)
	cmds = append(cmds, moreCommands()...)
	for _, c := range extra {
		cmds = append(cmds, command{name: c.Name, summary: c.Summary, run: c.Run})
	}
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
	return cmds
}

// Run executes the subcommand named by args[0] and returns the process exit code.
func Run(ctx context.Context, stdio *IO, args []string, extra ...Command) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdio.Stderr, extra)
		if len(args) == 0 {
			return ExitFailed
		}
		return ExitOK
	}
	for _, c := range commands(extra) {
		if c.name != args[0] {
			continue
		}
		err := c.run(ctx, stdio, args[1:])
		var rep reported
		switch {
		case err == nil:
			return ExitOK
		case errors.As(err, &rep):
			return rep.code
		case errors.Is(err, flag.ErrHelp):
			return ExitOK
		case errors.Is(err, ErrNeedsHuman):
			fmt.Fprintf(stdio.Stderr, "openkino %s: %v\n", c.name, err)
			return ExitNeedsHuman
		default:
			fmt.Fprintf(stdio.Stderr, "openkino %s: %v\n", c.name, err)
			return ExitFailed
		}
	}
	fmt.Fprintf(stdio.Stderr, "openkino: unknown command %q\n\n", args[0])
	usage(stdio.Stderr, extra)
	return ExitFailed
}

func usage(w io.Writer, extra []Command) {
	var b strings.Builder
	b.WriteString("usage: openkino <command> [flags]\n\ncommands:\n")
	for _, c := range commands(extra) {
		fmt.Fprintf(&b, "  %-9s %s\n", c.name, c.summary)
	}
	fmt.Fprint(w, b.String())
}

// newFlags returns a flag set that reports errors instead of exiting and
// registers the --json flag every subcommand supports.
func newFlags(stdio *IO, name string) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet("openkino "+name, flag.ContinueOnError)
	fs.SetOutput(stdio.Stderr)
	asJSON := fs.Bool("json", false, "machine-readable JSON output")
	return fs, asJSON
}

// parse parses flags that may come before, between or after the
// positional arguments ("subs export tt0113277 --json"), and returns the
// positional ones. "--" ends the flags.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if len(args) > 0 && len(rest) < len(args) && args[len(args)-len(rest)-1] == "--" {
			return append(pos, rest...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// NewFlags is the flag set every command starts from (it has --json);
// Parse parses it with flags allowed anywhere. For commands from higher
// layers.
func NewFlags(stdio *IO, name string) (*flag.FlagSet, *bool) { return newFlags(stdio, name) }

// Parse parses fs allowing flags anywhere and returns the positional args.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) { return parse(fs, args) }

// writeJSON writes v as indented JSON followed by a newline.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
