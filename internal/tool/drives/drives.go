// Package drives is the Drives tool: the plugged-in drives (a USB stick)
// titles may be copied to, and their folders. Every path it takes or gives
// stays under the configured roots (drives.roots), symlinks resolved, so
// the web UI's folder picker cannot reach the library or the system.
package drives

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
)

// ErrOutside means a path is not under any root.
var ErrOutside = errors.New("not under a drive root")

// Roots are the folders drives appear under, symlinks resolved; roots
// that do not exist are left out.
type Roots []string

// New resolves the configured roots.
func New(roots []string) Roots {
	var out Roots
	for _, r := range roots {
		real, err := filepath.EvalSymlinks(filepath.Clean(r))
		if err != nil {
			continue // not there (no drive was ever plugged in)
		}
		if fi, err := os.Stat(real); err == nil && fi.IsDir() && !slices.Contains(out, real) {
			out = append(out, real)
		}
	}
	return out
}

// Drive is a mounted filesystem under a root.
type Drive struct {
	Path string // its mount point
	Name string // the mount point's last part: the drive's label
	Type string // "vfat", "exfat", "ntfs3"…
	diskspace.Space
}

// Drives lists the filesystems mounted under the roots, by name.
func (r Roots) Drives() ([]Drive, error) {
	ms, err := diskspace.Mounts()
	if err != nil {
		return nil, err
	}
	var out []Drive
	for _, m := range ms {
		if _, ok := r.root(m.MountPoint); !ok || slices.Contains(r, m.MountPoint) {
			continue
		}
		sp, err := diskspace.Of(m.MountPoint)
		if err != nil {
			continue // unplugged meanwhile, or not readable
		}
		out = append(out, Drive{Path: m.MountPoint, Name: filepath.Base(m.MountPoint), Type: m.Type, Space: sp})
	}
	slices.SortFunc(out, func(a, b Drive) int { return strings.Compare(a.Name, b.Name) })
	return slices.CompactFunc(out, func(a, b Drive) bool { return a.Path == b.Path }), nil
}

// root is the root holding an absolute, resolved path.
func (r Roots) root(p string) (string, bool) {
	for _, root := range r {
		if p == root || strings.HasPrefix(p, root+string(filepath.Separator)) {
			return root, true
		}
	}
	return "", false
}

// Resolve makes p absolute and real (symlinks followed) and checks it is
// under a root.
func (r Roots) Resolve(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%q: %w", p, ErrOutside)
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	if _, ok := r.root(real); !ok {
		return "", fmt.Errorf("%q: %w", p, ErrOutside)
	}
	return real, nil
}

// Folder is a folder under a root: its subfolders and room.
type Folder struct {
	Path     string
	Parent   string   // "" at a root
	Folders  []string // names, sorted; hidden and system folders left out
	Writable bool
	Type     string // its filesystem's type
	diskspace.Space
}

// hidden are system folders drives carry that nobody copies into.
var hidden = []string{"System Volume Information", "$RECYCLE.BIN", "lost+found"}

// Open reads a folder under a root.
func (r Roots) Open(p string) (Folder, error) {
	real, err := r.Resolve(p)
	if err != nil {
		return Folder{}, err
	}
	entries, err := os.ReadDir(real)
	if err != nil {
		return Folder{}, err
	}
	f := Folder{Path: real, Folders: []string{}, Writable: writable(real)}
	if !slices.Contains(r, real) {
		f.Parent = filepath.Dir(real)
	}
	for _, e := range entries {
		// Real folders only: a symlink could lead out of the roots.
		if e.IsDir() && e.Type()&fs.ModeSymlink == 0 && !strings.HasPrefix(e.Name(), ".") && !slices.Contains(hidden, e.Name()) {
			f.Folders = append(f.Folders, e.Name())
		}
	}
	slices.SortFunc(f.Folders, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	if fsys, err := diskspace.FilesystemOf(real); err == nil {
		f.Type, f.Space = fsys.Type, fsys.Space
	} else if sp, err := diskspace.Of(real); err == nil {
		f.Space = sp
	}
	return f, nil
}

// Mkdir makes a folder called name in parent (under a root) and returns
// its path.
func (r Roots) Mkdir(parent, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`+"\x00") {
		return "", fmt.Errorf("%q is not a folder name", name)
	}
	real, err := r.Resolve(parent)
	if err != nil {
		return "", err
	}
	p := filepath.Join(real, name)
	if err := os.Mkdir(p, 0o755); err != nil {
		return "", err
	}
	return p, nil
}
