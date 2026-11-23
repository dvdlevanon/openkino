package api

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// uiHandler serves the web UI from ui (the built Svelte app): its files
// as they are, hashed assets cached for good, and index.html for every
// other path, since the app routes on the client. With no built UI it
// says how to build one.
func uiHandler(ui fs.FS) http.Handler {
	var index []byte
	if ui != nil {
		index, _ = fs.ReadFile(ui, "index.html")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if index == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>openkino</title>` +
				`<p>openkino is running, but this binary was built without the web UI (run <code>make</code>). The API is under <code>/api/</code>.`))
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		// Media, pictures and the API are never the app's pages.
		for _, prefix := range []string{"api/", "media/", "img/"} {
			if strings.HasPrefix(name+"/", prefix) {
				http.NotFound(w, r)
				return
			}
		}
		if name != "" && name != "index.html" {
			if data, err := fs.ReadFile(ui, name); err == nil {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
				return
			}
			if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	})
}
