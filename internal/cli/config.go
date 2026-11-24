package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/provider/all"
)

// loadRoot finds the drive root from the current directory and loads its config.
func loadRoot(stdio *IO) (string, *config.Config, error) {
	wd, err := stdio.Getwd()
	if err != nil {
		return "", nil, err
	}
	root, err := config.FindRoot(wd)
	if err != nil {
		return "", nil, err
	}
	cfg, err := loadConfig(root)
	if err != nil {
		return "", nil, err
	}
	return root, cfg, nil
}

// loadConfig loads and validates openkino.yaml, including that every provider
// it names is compiled into this build and has the capability it is listed for.
func loadConfig(root string) (*config.Config, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	if problems := all.Registry().Check(cfg.Providers); len(problems) > 0 {
		return nil, &config.Error{File: filepath.Join(root, config.FileName), Problems: problems}
	}
	return cfg, nil
}

func runConfig(_ context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "config")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	root, cfg, err := loadRoot(stdio)
	if err != nil {
		return err
	}
	e := cfg.Effective()
	if *asJSON {
		return writeJSON(stdio.Stdout, struct {
			Root   string           `json:"root"`
			Config config.Effective `json:"config"`
		}{root, e})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "root:       %s\n", root)
	fmt.Fprintf(&b, "config:     %s is valid\n", config.FileName)
	fmt.Fprintf(&b, "subtitles:  %s (shown by default: %s)\n", strings.Join(e.Languages.Subtitles, ", "), e.Languages.DefaultSubtitles)
	fmt.Fprintf(&b, "metadata:   %s (shown by default: %s)\n", strings.Join(e.Languages.Metadata, ", "), e.Languages.DefaultMetadata)
	fmt.Fprintf(&b, "interface:  %s (shown by default: %s)\n", strings.Join(e.Languages.UI, ", "), e.Languages.DefaultUI)
	for _, c := range []string{config.CapMetadata, config.CapArtwork, config.CapPeople, config.CapSubtitles} {
		fmt.Fprintf(&b, "providers:  %-10s %s\n", c, strings.Join(e.Providers[c], " → "))
	}
	fmt.Fprintf(&b, "encode:     crf %d, preset %d\n", e.Encode.CRF, e.Encode.Preset)
	fmt.Fprintf(&b, "port:       %d\n", e.Port)
	fmt.Fprintf(&b, "gc:         trash kept %d days\n", e.GC.TrashDays)
	fmt.Fprintf(&b, "cli:        %d characters wide\n", e.CLI.Width)
	_, err = fmt.Fprint(stdio.Stdout, b.String())
	return err
}
