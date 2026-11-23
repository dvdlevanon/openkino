package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/layout"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
)

// runInit creates the layout under a root (default: the current directory)
// and a default openkino.yaml if there is none, then verifies both. It is the
// only command that does not search upward for the root.
func runInit(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "init")
	subs := fs.String("subtitles", "en", "subtitle languages for a new openkino.yaml, in order of preference (e.g. he,en)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: openkino init [flags] [dir]")
		fs.PrintDefaults()
	}
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("unexpected arguments: %v", pos[1:])
	}
	dir := ""
	if len(pos) > 0 {
		dir = pos[0]
	}
	if dir == "" {
		wd, err := stdio.Getwd()
		if err != nil {
			return err
		}
		dir = wd
	}
	l, err := layout.New(dir)
	if err != nil {
		return err
	}
	if outer, err := config.FindRoot(filepath.Dir(l.Root)); err == nil {
		return fmt.Errorf("%s is inside the openkino root %s; run init there instead", l.Root, outer)
	} else if !errors.Is(err, config.ErrNoRoot) {
		return err
	}

	created, err := l.Init()
	if err != nil {
		return err
	}
	wrote, err := writeDefaultConfig(l.Config(), *subs)
	if err != nil {
		return err
	}
	if wrote {
		created = append(created, l.Config())
	}

	var problems []string
	for _, p := range l.Verify() {
		problems = append(problems, p.Error())
	}
	if _, err := loadConfig(l.Root); err != nil {
		problems = append(problems, err.Error())
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s is not a usable root:\n  - %s", l.Root, strings.Join(problems, "\n  - "))
	}

	// Create the databases, or bring their schemas up to date.
	dbs, err := initDatabases(ctx, l)
	if err != nil {
		return err
	}
	created = append(created, dbs...)
	for _, s := range scripts {
		path := filepath.Join(l.Root, s.name)
		if wrote, err := writeScript(path, s.data); err != nil {
			return err
		} else if wrote {
			created = append(created, path)
		}
	}

	rel := make([]string, 0, len(created))
	for _, c := range created {
		rel = append(rel, l.Rel(c))
	}
	if *asJSON {
		return writeJSON(stdio.Stdout, struct {
			Root    string   `json:"root"`
			Created []string `json:"created"`
		}{l.Root, rel})
	}
	if len(created) == 0 {
		_, err = fmt.Fprintf(stdio.Stdout, "%s is already initialised; nothing to do\n", l.Root)
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "initialised %s\n", l.Root)
	for _, r := range rel {
		fmt.Fprintf(&b, "  created %s\n", r)
	}
	if wrote {
		fmt.Fprintf(&b, "edit %s to add provider API keys and languages\n", l.Config())
	}
	_, err = fmt.Fprint(stdio.Stdout, b.String())
	return err
}

// initDatabases creates missing databases and migrates existing ones,
// returning the paths it created.
func initDatabases(ctx context.Context, l layout.Layout) ([]string, error) {
	var created []string
	existed := fileExists(l.CatalogDB())
	cat, err := catalogsqlite.Open(ctx, l.CatalogDB(), catalogsqlite.Options{InPlace: true}) // a running server may be reading it
	if err != nil {
		return created, err
	}
	if err := cat.Close(); err != nil {
		return created, err
	}
	if !existed {
		created = append(created, l.CatalogDB())
	}

	existed = fileExists(l.StateDB())
	st, err := statesqlite.Open(ctx, l.StateDB(), statesqlite.Options{})
	if err != nil {
		return created, err
	}
	if err := st.Close(); err != nil {
		return created, err
	}
	if !existed {
		created = append(created, l.StateDB())
	}
	return created, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeDefaultConfig writes a default openkino.yaml unless one exists. The
// file is private (0600) because it holds API keys and passwords.
func writeDefaultConfig(path, subtitleLangs string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	var langs []string
	for _, l := range strings.Split(subtitleLangs, ",") {
		if l = strings.TrimSpace(l); l != "" {
			langs = append(langs, l)
		}
	}
	data, err := config.Template(langs)
	if err != nil {
		return false, fmt.Errorf("--subtitles: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return false, err
	}
	return true, f.Close()
}
