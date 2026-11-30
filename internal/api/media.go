package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

// Files never change in place (a replaced title gets new files), so they
// can be cached; ServeContent still answers If-Modified-Since and ranges.
const fileCache = "private, max-age=3600"

// serveFile serves a file inside the root with ranges, a validator and
// the given Cache-Control.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, rel, contentType, cache string) {
	f, err := os.Open(filepath.Join(s.L.Root, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s is missing", rel))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s is not a file", rel))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, fi.Size(), fi.ModTime().UnixNano()))
	// When the server stops, a stream stops too, even one blocked writing
	// to a slow (or paused) player.
	rc := http.NewResponseController(w)
	stop := context.AfterFunc(r.Context(), func() { _ = rc.SetWriteDeadline(time.Now()) })
	defer stop()
	http.ServeContent(w, r, path.Base(rel), fi.ModTime(), ctxReader{r.Context(), f})
}

// ctxReader stops reading once ctx is done: a video stream otherwise goes
// on until the browser leaves, and holds up the server's shutdown.
type ctxReader struct {
	ctx context.Context //nolint:containedctx // the request's, checked on every read
	f   *os.File
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.f.Read(p)
}

func (c ctxReader) Seek(offset int64, whence int) (int64, error) { return c.f.Seek(offset, whence) }

// getVideoFile is the MP4, with range requests for seeking.
func (s *Server) getVideoFile(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	s.serveFile(w, r, ref.video.File, videoType(ref.video.File), fileCache)
}

// videoType is a video file's Content-Type: MP4 once encoded, else the
// type of the source as it came (the browser may or may not play it).
func videoType(file string) string {
	switch strings.ToLower(path.Ext(file)) {
	case ".mkv":
		return "video/x-matroska"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts", ".mts":
		return "video/mp2t"
	case ".wmv":
		return "video/x-ms-wmv"
	case ".mpg", ".mpeg":
		return "video/mpeg"
	case ".flv":
		return "video/x-flv"
	}
	return "video/mp4"
}

// getSubtitleFile is one of a video's WebVTT candidates.
func (s *Server) getSubtitleFile(w http.ResponseWriter, r *http.Request) {
	_, ref, ok := s.findVideo(w, r)
	if !ok {
		return
	}
	name := r.PathValue("file")
	i := slices.IndexFunc(ref.video.Subtitles, func(c catalog.Subtitle) bool { return path.Base(c.File) == name })
	if i < 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s has no subtitle %q", ref.video.ID, name))
		return
	}
	// Export changes a subtitle in place: revalidate every time.
	s.serveFile(w, r, path.Join(path.Dir(ref.video.File), ref.video.Subtitles[i].File), "text/vtt; charset=utf-8", "no-cache")
}

// reImage is a picture's name: an original (poster.jpg, or poster.he.jpg
// in a language) or a resized copy (poster-400.jpg, poster.he-400.jpg).
// Nothing else, so no path can leave its folder.
var reImage = regexp.MustCompile(`^(poster|backdrop|still|photo|logo)(\.[a-z]{2})?(-[0-9]{2,4})?\.(jpg|png)$`)

// getImage serves /img/{kind}/{id}/{name}.
func (s *Server) getImage(w http.ResponseWriter, r *http.Request) {
	lib, ok := s.lib(w, r)
	if !ok {
		return
	}
	kind, id, name := r.PathValue("kind"), r.PathValue("id"), r.PathValue("name")
	m := reImage.FindStringSubmatch(name)
	if m == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no picture %q", name))
		return
	}
	var folder string
	switch kind {
	case imgTitle:
		if t, ok := lib.titles[id]; ok {
			folder = t.Folder
		}
	case imgEpisode:
		if ref, ok := lib.videos[id]; ok && ref.episode != nil {
			folder = ref.episode.Folder
		}
	case imgPerson:
		if p, ok := lib.people[id]; ok {
			folder = s.L.Rel(filepath.Join(s.L.People(), p.ID))
		}
	case imgCompany:
		if c, ok := lib.companies[id]; ok {
			folder = s.L.Rel(filepath.Join(s.L.Companies(), c.ID))
		}
	case imgMissing:
		if c, ok := lib.shelves.cards[id]; ok {
			folder = s.L.Rel(filepath.Join(s.L.Missing(), c.CardID))
		}
	}
	if folder == "" {
		writeError(w, http.StatusNotFound, fmt.Errorf("no %s %q", kind, id))
		return
	}
	rel := path.Join(filepath.ToSlash(folder), name)
	if m[3] != "" {
		if _, err := strconv.Atoi(m[3][1:]); err == nil {
			rel = path.Join(filepath.ToSlash(folder), "img", name)
		}
	}
	ct := "image/jpeg"
	if m[4] == "png" {
		ct = "image/png"
	}
	s.serveFile(w, r, rel, ct, fileCache)
}
