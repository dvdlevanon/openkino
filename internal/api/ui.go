package api

import "net/http"

// uiHandler serves the web UI. Until the Svelte UI lands (phase 4) it is a
// page saying the server runs.
func uiHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>openkino</title>` +
			`<p>openkino is running. The web UI comes in phase 4; the API is under <code>/api/</code>.`))
	})
}
