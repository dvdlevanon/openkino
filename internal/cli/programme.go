package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/dvdlevanon/openkino/internal/ingest"
)

// runProgramme plans the simple mode's coming weeks and shows them.
func runProgramme(ctx context.Context, stdio *IO, args []string) error {
	fs, asJSON := newFlags(stdio, "programme")
	dry := fs.Bool("dry-run", false, "show the plan, keep nothing")
	weeks := fs.Int("weeks", ingest.ProgrammeWeeks, "how many weeks ahead to plan")
	lang := fs.String("lang", "", "the language to show it in (default: languages.default_ui)")
	quiet := fs.Bool("quiet", false, "only a line saying what was planned (for ingest.sh)")
	verbose := fs.Bool("verbose", false, "log progress to stderr")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	if *weeks < 1 || *weeks > 104 {
		return fmt.Errorf("--weeks %d: 1 to 104", *weeks)
	}
	env, err := openEnv(stdio, *verbose)
	if err != nil {
		return err
	}
	defer env.Close()
	if *lang == "" {
		*lang = env.Cfg.UILangs[0]
	}
	rep, err := env.Programme(ctx, *weeks, *lang, *dry)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(stdio.Stdout, rep)
	}
	if !*quiet {
		printProgramme(stdio.Stdout, rep, *lang)
	}
	last := "nothing to come: the library has too few titles for a row"
	if n := len(rep.Coming); n > 0 {
		last = fmt.Sprintf("%d to come, the last on %s", n, day(rep.Coming[n-1].From))
	}
	note := ""
	if *dry {
		note = " (dry run: nothing kept)"
	}
	fmt.Fprintf(stdio.Stdout, "programme: %d rows on now, %s%s\n", len(rep.On), last, note)
	return nil
}

func day(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("Mon 2 Jan 2006")
}

func printProgramme(w io.Writer, rep ingest.ProgrammeReport, lang string) {
	in := func(words map[string]string) string {
		if s := words[lang]; s != "" {
			return s
		}
		return words["en"]
	}
	row := func(r ingest.ProgrammeRowInfo) {
		fmt.Fprintf(w, "%s\n%s\n", in(r.Name), in(r.Line))
		for _, t := range r.Titles {
			fmt.Fprintf(w, "  - %s", t.Title)
			if t.Year > 0 {
				fmt.Fprintf(w, " (%d)", t.Year)
			}
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w)
	}
	fmt.Fprint(w, "== On now\n\n")
	for _, r := range rep.On {
		row(r)
	}
	for _, r := range rep.Coming {
		fmt.Fprintf(w, "== From %s\n\n", day(r.From))
		row(r)
	}
}
