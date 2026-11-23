package cli

import (
	"context"
	"fmt"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
)

func runVersion(_ context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "version")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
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
	_, err = fmt.Fprintf(stdio.Stdout, "openkino %s (%s, %s)\n", info.Version, commit, info.GoVersion)
	return err
}
