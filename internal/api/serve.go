package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
	"github.com/dvdlevanon/openkino/internal/cli"
	"github.com/dvdlevanon/openkino/internal/logx"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	"github.com/dvdlevanon/openkino/internal/store/sqlitedb"
)

// Command is "openkino serve" with the web UI in ui (nil: none), for main
// to hand to the CLI. The UI comes from above so this layer never imports it.
func Command(ui fs.FS) cli.Command {
	return cli.Command{
		Name:    "serve",
		Summary: "run the server: web UI, API and media on the local network",
		Run: func(ctx context.Context, stdio *cli.IO, args []string) error {
			return runServe(ctx, stdio, args, ui)
		},
	}
}

// runServe logs to stdout (redirect it for a file) what it does from the
// start until it is ready, then every request; see logx for the format.
func runServe(ctx context.Context, stdio *cli.IO, args []string, ui fs.FS) error {
	start := time.Now()
	fs, _ := cli.NewFlags(stdio, "serve")
	addr := fs.String("addr", "", "address to listen on (default: all interfaces, the port from openkino.yaml)")
	verbose := fs.Bool("verbose", false, "log at debug level too: images and web UI files, not only the API and media")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	log := cli.Logger(stdio, stdio.Stdout, slog.LevelInfo, *verbose)
	sl := logx.Component(log, "server")
	info := buildinfo.Get()
	sl.Info("starting openkino", "version", info.Version, "commit", short(info.Commit, info.Modified), "go", info.GoVersion, "pid", os.Getpid())

	env, err := cli.OpenEnv(stdio, log)
	if err != nil {
		sl.Error("cannot start", "err", err)
		return err
	}
	defer env.Close()
	_, _ = sqlitedb.Preload(env.L.StateDB()) // small, and every page reads it: in memory from the start
	st, err := env.State(ctx)
	if err != nil {
		sl.Error("cannot start: state.db", "err", err)
		return err
	}
	if *addr == "" {
		*addr = ":" + strconv.Itoa(env.Cfg.Port)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		sl.Error("cannot listen", "addr", *addr, "err", err)
		return err
	}
	sl.Info("listening", "addr", ln.Addr().String())
	s := New(env.L, env.Cfg, st, env, log)
	s.UI = ui
	defer s.Close()
	if ui == nil {
		sl.Warn("no web UI in this build: the API only")
	}
	_, err = s.catalog.get(ctx)
	if errors.Is(err, catalogsqlite.ErrStale) {
		// A new openkino reads a newer catalog: make it now from the
		// library (it is derived, so nothing is lost), instead of asking
		// for a build after an upgrade.
		sl.Info("catalog.db is from an older openkino: building it", "err", err)
		if rep, berr := env.Build(ctx); berr != nil {
			sl.Error("cannot build the catalog", "err", berr)
		} else {
			sl.Info("catalog built", "movies", rep.Movies, "series", rep.Series, "problems", len(rep.Problems))
			s.catalog.invalidate()
			_, err = s.catalog.get(ctx)
		}
	}
	if err != nil {
		// Serve anyway (profiles, state); the catalog may come with the next build.
		sl.Warn("catalog not loaded; serving without it until the next build", "err", err)
	}
	go s.warm(ctx)
	if ta, ok := ln.Addr().(*net.TCPAddr); ok && ta.IP.IsUnspecified() {
		for _, u := range lanURLs(ta.Port) {
			sl.Info("open " + u)
		}
	} else {
		sl.Info("open http://" + ln.Addr().String())
	}
	sl.Info("ready", "root", env.L.Root, "took", time.Since(start))
	fmt.Fprintf(stdio.Stderr, "openkino: serving %s on http://%s\n", env.L.Root, ln.Addr())
	err = s.Serve(ctx, ln)
	if err != nil {
		sl.Error("stopped", "err", err)
		return err
	}
	sl.Info("stopped", "up", time.Since(start))
	return nil
}

func short(commit string, modified bool) string {
	if len(commit) > 12 {
		commit = commit[:12]
	}
	if modified {
		commit += "-dirty"
	}
	return commit
}

// lanURLs are the addresses the family can open: one per local-network
// IPv4 address of this machine.
func lanURLs(port int) []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
			continue
		}
		out = append(out, "http://"+net.JoinHostPort(n.IP.String(), strconv.Itoa(port)))
	}
	return out
}

// warm reads, in the background, what the first pages would otherwise
// wait for: every library meta.json, for the encode queue that each
// title page asks for.
func (s *Server) warm(ctx context.Context) {
	start := time.Now()
	q, err := s.Ingest.EncodeQueue(ctx)
	if err != nil {
		logx.Component(s.Log, "server").Warn("encode queue not read ahead", "err", err)
		return
	}
	logx.Component(s.Log, "server").Info("encode queue read ahead", "waiting", len(q), "took", time.Since(start))
}
