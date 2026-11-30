// Package layout is the fixed openkino directory layout under the drive root.
// Every tool finds everything by convention, so there are no paths to configure.
package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dvdlevanon/openkino/internal/config"
)

// Layout resolves the fixed paths under one drive root.
type Layout struct {
	Root string
}

// New returns the layout for root, made absolute.
func New(root string) (Layout, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Layout{}, err
	}
	return Layout{Root: abs}, nil
}

// Config is the config file that marks the root.
func (l Layout) Config() string { return filepath.Join(l.Root, config.FileName) }

// Raw is the drop zone for new files.
func (l Layout) Raw() string { return filepath.Join(l.Root, "raw") }

// Work holds in-progress jobs, one directory each.
func (l Layout) Work() string { return filepath.Join(l.Root, "work") }

// Failed holds jobs that need a human.
func (l Layout) Failed() string { return filepath.Join(l.Root, "failed") }

// Library holds the finished titles.
func (l Layout) Library() string { return filepath.Join(l.Root, "library") }

// Movies holds one directory per movie.
func (l Layout) Movies() string { return filepath.Join(l.Root, "library", "movies") }

// Series holds one directory per series.
func (l Layout) Series() string { return filepath.Join(l.Root, "library", "series") }

// People holds one directory per person, shared by all titles.
func (l Layout) People() string { return filepath.Join(l.Root, "people") }

// Companies holds one directory per company, shared by all titles.
func (l Layout) Companies() string { return filepath.Join(l.Root, "companies") }

// Missing holds a card per title a shelf lacks (not a library title).
// Made when first needed, so it is not one of Dirs.
func (l Layout) Missing() string { return filepath.Join(l.Root, "missing") }

// Lists holds the outside lists Shelves use, one file each. Made when
// first needed.
func (l Layout) Lists() string { return filepath.Join(l.Root, "lists") }

// DB holds both databases.
func (l Layout) DB() string { return filepath.Join(l.Root, "db") }

// CatalogDB is the catalog database, rebuilt from the library at any time.
func (l Layout) CatalogDB() string { return filepath.Join(l.Root, "db", "catalog.db") }

// StateDB is the state database: everything people did. Never rebuilt.
func (l Layout) StateDB() string { return filepath.Join(l.Root, "db", "state.db") }

// Trash holds removed files, one directory per date, until purged.
func (l Layout) Trash() string { return filepath.Join(l.Root, "trash") }

// Logs holds log files.
func (l Layout) Logs() string { return filepath.Join(l.Root, "logs") }

// Dirs returns every directory the layout requires, parents before children.
func (l Layout) Dirs() []string {
	return []string{
		l.Raw(), l.Work(), l.Failed(),
		l.Library(), l.Movies(), l.Series(),
		l.People(), l.Companies(), l.DB(), l.Trash(), l.Logs(),
	}
}

// Rel returns p relative to the root, for messages.
func (l Layout) Rel(p string) string {
	if r, err := filepath.Rel(l.Root, p); err == nil {
		return r
	}
	return p
}

// Init creates every missing directory and returns the ones it created.
// Existing directories, including symlinks to directories, are left alone.
func (l Layout) Init() ([]string, error) {
	if err := os.MkdirAll(l.Root, 0o755); err != nil {
		return nil, err
	}
	var created []string
	for _, d := range l.Dirs() {
		fi, err := os.Stat(d) // follows symlinks
		switch {
		case err == nil && fi.IsDir():
			continue
		case err == nil:
			return created, fmt.Errorf("%s exists but is not a directory", l.Rel(d))
		case !errors.Is(err, fs.ErrNotExist):
			return created, err
		}
		if err := os.Mkdir(d, 0o755); err != nil {
			return created, err
		}
		created = append(created, d)
	}
	return created, nil
}

// Verify checks that every required directory exists, is a directory
// (symlinks are followed) and is writable. It returns one problem per bad path.
func (l Layout) Verify() []error {
	var problems []error
	for _, d := range l.Dirs() {
		fi, err := os.Stat(d)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			problems = append(problems, fmt.Errorf("%s: missing (run \"openkino init\")", l.Rel(d)))
		case err != nil:
			problems = append(problems, fmt.Errorf("%s: %w", l.Rel(d), err))
		case !fi.IsDir():
			problems = append(problems, fmt.Errorf("%s: not a directory", l.Rel(d)))
		default:
			if err := checkWritable(d); err != nil {
				problems = append(problems, fmt.Errorf("%s: not writable: %w", l.Rel(d), err))
			}
		}
	}
	return problems
}

// checkWritable creates and removes a temp file in dir.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".openkino-write-check-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		return err
	}
	return os.Remove(name)
}
