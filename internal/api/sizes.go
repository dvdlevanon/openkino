package api

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
)

// Walking the root's folders for their sizes reads every file's inode:
// on a disk drive with a big library (people/ alone holds tens of
// thousands of pictures) that can take half a minute. So the admin page
// is answered with the last measure, and a new one runs in the background
// when that one is older than SizesFresh.
const (
	SizesFresh = time.Minute
	// SizesWait is how long a request waits for a measure it started
	// before it answers without it.
	SizesWait = 2 * time.Second
)

// folderSizes keeps the last measure of the root's folders.
type folderSizes struct {
	mu      sync.Mutex
	last    []folderView  // nil: never measured
	at      time.Time     // when last was measured
	running chan struct{} // closed when the measure running now ends; nil: none
}

// rootFolder is one of the root's folders the admin page sizes.
type rootFolder struct{ name, path string }

// sizes returns the last measure of folders, when it was taken, and
// whether a newer one is running. A measure older than SizesFresh (or
// none, or any with fresh) starts a new one, waited for up to SizesWait.
func (s *Server) sizes(ctx context.Context, folders []rootFolder, fresh bool) ([]folderView, time.Time, bool) {
	f := &s.folderSizes
	f.mu.Lock()
	if !fresh && f.running == nil && f.last != nil && s.Now().Sub(f.at) < SizesFresh {
		defer f.mu.Unlock()
		return slices.Clone(f.last), f.at, false
	}
	if f.running == nil {
		f.running = make(chan struct{})
		go s.measure(folders, f.running)
	}
	done := f.running
	f.mu.Unlock()

	t := time.NewTimer(SizesWait)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	case <-ctx.Done():
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.last), f.at, f.running != nil
}

// measure walks folders and keeps the result; it stops when the server does.
func (s *Server) measure(folders []rootFolder, done chan struct{}) {
	ctx := s.baseContext()
	start := time.Now()
	at := s.Now().UTC()
	out := make([]folderView, 0, len(folders))
	files := 0
	for _, f := range folders {
		u, err := diskspace.DirSize(ctx, f.path)
		fv := folderView{Name: f.name, Bytes: u.Bytes, Files: u.Files}
		if err != nil {
			fv.Error = err.Error()
		}
		files += u.Files
		out = append(out, fv)
	}
	f := &s.folderSizes
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() == nil {
		f.last, f.at = out, at
		logx.Component(s.Log, "admin").Info("folder sizes measured", "files", files, "took", time.Since(start))
	}
	f.running = nil
	close(done)
}

// baseContext is the context the server runs in (Serve's), for work that
// outlives a request.
func (s *Server) baseContext() context.Context {
	s.baseMu.Lock()
	defer s.baseMu.Unlock()
	if s.base == nil {
		return context.Background()
	}
	return s.base
}
