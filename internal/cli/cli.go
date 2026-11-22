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
}

// command is one subcommand.
type command struct {
	name    string
	summary string
	// run parses its own flags from args and does the job.
	run func(ctx context.Context, io *IO, args []string) error
}

func commands() []command {
	cmds := []command{
		{name: "version", summary: "print the openkino version", run: runVersion},
		{name: "init", summary: "create the openkino layout and a default openkino.yaml", run: runInit},
		{name: "config", summary: "validate openkino.yaml and print the effective settings", run: runConfig},
	}
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
	return cmds
}

// Run executes the subcommand named by args[0] and returns the process exit code.
func Run(ctx context.Context, stdio *IO, args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdio.Stderr)
		if len(args) == 0 {
			return ExitFailed
		}
		return ExitOK
	}
	for _, c := range commands() {
		if c.name != args[0] {
			continue
		}
		err := c.run(ctx, stdio, args[1:])
		switch {
		case err == nil:
			return ExitOK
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
	usage(stdio.Stderr)
	return ExitFailed
}

func usage(w io.Writer) {
	var b strings.Builder
	b.WriteString("usage: openkino <command> [flags]\n\ncommands:\n")
	for _, c := range commands() {
		fmt.Fprintf(&b, "  %-10s %s\n", c.name, c.summary)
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

// writeJSON writes v as indented JSON followed by a newline.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
