// Package web is the built web UI (a Svelte app in src/, built by `make`
// into dist/), embedded in the binary. It is the top layer: nothing below
// imports it; main hands it to the server.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist is the built UI, or nil when this binary was built without it.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
