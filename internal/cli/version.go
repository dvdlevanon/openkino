package cli

import (
	"context"
	"fmt"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
)

func runVersion(_ context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "version")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	info := buildinfo.Get()
	if *asJSON {
		return writeJSON(stdio.Stdout, info)
	}
	commit := info.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	if info.Modified {
		commit += "-dirty"
	}
	_, err := fmt.Fprintf(stdio.Stdout, "openkino %s (%s, %s)\n", info.Version, commit, info.GoVersion)
	return err
}
