package api

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/dvdlevanon/openkino/internal/cli"
)

// Command is "openkino serve", for main to hand to the CLI.
var Command = cli.Command{
	Name:    "serve",
	Summary: "run the server: web UI, API and media on the local network",
	Run:     runServe,
}

func runServe(ctx context.Context, stdio *cli.IO, args []string) error {
	fs, _ := cli.NewFlags(stdio, "serve")
	addr := fs.String("addr", "", "address to listen on (default: all interfaces, the port from openkino.yaml)")
	verbose := fs.Bool("verbose", false, "log every request")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	env, err := cli.OpenEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	st, err := env.State(ctx)
	if err != nil {
		return err
	}
	if *addr == "" {
		*addr = ":" + strconv.Itoa(env.Cfg.Port)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	s := New(env.L, env.Cfg, st, env, env.Log)
	defer s.Close()
	if _, err := s.catalog.get(ctx); err != nil {
		// Serve anyway (profiles, state); the catalog may come with the next build.
		env.Log.Warn("catalog not loaded", "err", err)
	}
	fmt.Fprintf(stdio.Stderr, "openkino: serving %s on http://%s\n", env.L.Root, ln.Addr())
	return s.Serve(ctx, ln)
}
