package ingest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dvdlevanon/openkino/internal/job"
)

// stashDir is the folder in a failed job's folder that holds its source,
// at the path it had under the root: failed/<id>/raw/<release>/….
const stashDir = "raw"

// stashSource moves what is left of a failed job's source in raw/ (see
// rawLeft) into its folder in failed/, dir, so raw/ holds only what is
// still to ingest. resolve puts it back.
func (e *Env) stashSource(j *job.Job, dir string) error {
	paths, err := e.rawLeft(j)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := e.moveInto(p, e.rel(filepath.Join(dir, filepath.FromSlash(p)))); err != nil {
			return err
		}
	}
	return nil
}

// unstashSource moves a failed job's source from its folder dir back into
// raw/, each file where it was.
func (e *Env) unstashSource(dir string) error {
	stash := filepath.Join(dir, stashDir)
	entries, err := os.ReadDir(stash)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, ent := range entries {
		if err := e.moveInto(e.rel(filepath.Join(stash, ent.Name())), e.rel(filepath.Join(e.L.Raw(), ent.Name()))); err != nil {
			return err
		}
	}
	return os.Remove(stash)
}

// moveInto moves src (root-relative) to dst, merging a folder into one
// already there (a move a stop cut short leaves both); a file is never
// replaced.
func (e *Env) moveInto(src, dst string) error {
	fi, err := os.Lstat(e.abs(src))
	if err != nil {
		return err
	}
	if _, err := os.Lstat(e.abs(dst)); errors.Is(err, fs.ErrNotExist) || !fi.IsDir() {
		return e.blob.Move(src, dst)
	}
	entries, err := os.ReadDir(e.abs(src))
	if err != nil {
		return err
	}
	for _, ent := range entries {
		if err := e.moveInto(src+"/"+ent.Name(), dst+"/"+ent.Name()); err != nil {
			return err
		}
	}
	return os.Remove(e.abs(src))
}
