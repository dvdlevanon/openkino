package e2e

import (
	"net/http"
	"testing"
)

// TestAPIAdmin: the admin view adds up the drive's folders, names the
// filesystem they are on, and counts the library and the jobs.
func TestAPIAdmin(t *testing.T) {
	e := waitingEnv(t) // Heat and Breaking Bad S01E04, waiting for their encode
	e.AddRaw(e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"), "Some Release/notes.txt")
	s := e.serve()
	var a struct {
		Root        string `json:"root"`
		Filesystems []struct {
			MountPoint string   `json:"mount_point"`
			Total      uint64   `json:"total"`
			Free       uint64   `json:"free"`
			Folders    []string `json:"folders"`
		} `json:"filesystems"`
		Folders []struct {
			Name   string `json:"name"`
			Bytes  int64  `json:"bytes"`
			Files  int    `json:"files"`
			PartOf string `json:"part_of"`
		} `json:"folders"`
		Library *struct {
			Movies, Series, Episodes, Videos, Waiting, Encoded int
			Codecs                                             map[string]int `json:"codecs"`
			Subtitles                                          map[string]int `json:"subtitles"`
		} `json:"library"`
		Jobs struct {
			Queue int `json:"encode_queue"`
		} `json:"jobs"`
		SizesAt      string `json:"sizes_at"`
		SizesPending bool   `json:"sizes_pending"`
		Config       struct {
			Encode struct {
				Preset int `json:"preset"`
			} `json:"encode"`
			ProviderSettings map[string]map[string]any `json:"provider_settings"`
		} `json:"config"`
	}
	s.get("/api/admin", guest, http.StatusOK, &a)
	if a.Root != e.Root || len(a.Filesystems) != 1 || a.Filesystems[0].Total == 0 || len(a.Filesystems[0].Folders) < 8 {
		t.Errorf("filesystems: %+v", a.Filesystems)
	}
	size := map[string]int{}
	for _, f := range a.Folders {
		size[f.Name] = f.Files
		if f.Files > 0 && f.Bytes == 0 {
			t.Errorf("%s: %d files, 0 bytes", f.Name, f.Files)
		}
	}
	for _, f := range a.Folders {
		if (f.Name == "catalog.db" || f.Name == "state.db") != (f.PartOf == "db") {
			t.Errorf("%s is part of %q", f.Name, f.PartOf)
		}
	}
	if size["library"] == 0 || size["raw"] != 1 || size["catalog.db"] == 0 || size["state.db"] == 0 {
		t.Errorf("folders: %+v", a.Folders)
	}
	l := a.Library
	if l == nil || l.Movies != 1 || l.Series != 1 || l.Episodes != 1 || l.Videos != 2 || l.Waiting != 2 || l.Codecs["h264"] != 2 {
		t.Errorf("library: %+v", l)
	}
	if a.Jobs.Queue != 2 || a.Config.Encode.Preset != 12 {
		t.Errorf("jobs %+v, config %+v", a.Jobs, a.Config.Encode)
	}
	if k := a.Config.ProviderSettings["tmdb"]["api_key"]; k != "********" {
		t.Errorf("the TMDB key is shown: %v", k)
	}

	// The sizes are measured in the background and kept a while: a new
	// file shows once asked for fresh ones.
	if a.SizesAt == "" || a.SizesPending {
		t.Errorf("sizes at %q, pending %v", a.SizesAt, a.SizesPending)
	}
	e.AddRaw(e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"), "Other Release/notes.txt")
	raw := func(path string) int {
		a.Folders = nil
		s.get(path, guest, http.StatusOK, &a)
		for _, f := range a.Folders {
			if f.Name == "raw" {
				return f.Files
			}
		}
		return -1
	}
	at := a.SizesAt
	if n := raw("/api/admin"); n != 1 || a.SizesAt != at {
		t.Errorf("kept sizes: raw has %d files, measured %s (was %s)", n, a.SizesAt, at)
	}
	if n := raw("/api/admin?fresh=1"); n != 2 || a.SizesPending {
		t.Errorf("fresh sizes: raw has %d files, pending %v", n, a.SizesPending)
	}
}

// TestUIAdmin: the admin page, from the top bar, shows storage, the
// library and the setup.
func TestUIAdmin(t *testing.T) {
	e := waitingEnv(t)
	s := e.serve()
	b := s.browser(desktop)
	b.as("Guest")
	b.click(`header a[aria-label="Admin"]`)
	b.wait(`location.pathname === "/admin"`)
	b.see("Storage")
	b.see("free")
	b.see("0 of 2 videos encoded")
	b.see("H.264 (AVC)")
	b.see("CRF 50")
}
