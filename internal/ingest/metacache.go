package ingest

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
)

// metaCache keeps parsed meta.json files while they stay as they were on
// disk (same inode, size and time; meta.Save renames a new file in), so
// the server's encode queue, asked by every title page, reads only the
// files that changed instead of every one in the library. Callers must
// not change the documents it returns.
type metaCache struct {
	walk  sync.Mutex // one walk of the library at a time
	mu    sync.Mutex
	docs  map[string]cachedDoc
	alive map[string]bool // seen in the walk now running: the rest are dropped after it
}

type cachedDoc struct {
	ino   uint64
	size  int64
	mtime time.Time
	doc   meta.Doc
}

// load is path's document, from the cache when the file is unchanged.
func (c *metaCache) load(path string) (meta.Doc, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	var ino uint64
	if sys, ok := fi.Sys().(*syscall.Stat_t); ok {
		ino = sys.Ino
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.alive != nil {
		c.alive[path] = true
	}
	if d, ok := c.docs[path]; ok && d.ino == ino && d.size == fi.Size() && d.mtime.Equal(fi.ModTime()) {
		return d.doc, nil
	}
	doc, err := meta.Load(path)
	if err != nil {
		delete(c.docs, path)
		return nil, err
	}
	if c.docs == nil {
		c.docs = map[string]cachedDoc{}
	}
	c.docs[path] = cachedDoc{ino: ino, size: fi.Size(), mtime: fi.ModTime(), doc: doc}
	return doc, nil
}

// begin and end bracket a walk of the whole library, so documents of
// folders gone since the last walk are let go.
func (c *metaCache) begin() {
	c.walk.Lock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.alive = map[string]bool{}
}

func (c *metaCache) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for p := range c.docs {
		if !c.alive[p] {
			delete(c.docs, p)
		}
	}
	c.alive = nil
	c.walk.Unlock()
}

// loadAs is load for a document that must be of kind T.
func loadAs[T meta.Doc](c *metaCache, path string) (T, error) {
	var zero T
	if c == nil {
		return meta.LoadAs[T](path)
	}
	d, err := c.load(path)
	if err != nil {
		return zero, err
	}
	t, ok := d.(T)
	if !ok {
		return zero, fmt.Errorf("%s: not the kind of meta.json expected here", path)
	}
	return t, nil
}
