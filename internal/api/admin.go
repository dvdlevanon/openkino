package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/job"
	"github.com/dvdlevanon/openkino/internal/tool/diskspace"
)

// adminView is what the admin page shows, read only: the drive's
// filesystems and folders, the library in numbers, jobs, and the setup.
type adminView struct {
	Build       buildinfo.Info   `json:"build"`
	Root        string           `json:"root"`
	At          time.Time        `json:"at"`
	Filesystems []filesystemView `json:"filesystems"`
	Folders     []folderView     `json:"folders"`
	// SizesAt is when the folders were measured (they are measured in the
	// background: see SizesFresh); zero before the first measure ends.
	SizesAt time.Time `json:"sizes_at,omitzero"`
	// SizesPending: a measure is running; asking again soon gets it.
	SizesPending bool             `json:"sizes_pending,omitempty"`
	Library      *libraryStats    `json:"library,omitempty"` // nil without a catalog
	CatalogErr   string           `json:"catalog_error,omitempty"`
	Jobs         jobStats         `json:"jobs"`
	Config       config.Effective `json:"config"`
}

// filesystemView is one filesystem the drive's folders live on.
type filesystemView struct {
	Device     string   `json:"device"`
	MountPoint string   `json:"mount_point"`
	Source     string   `json:"source,omitempty"`
	Type       string   `json:"type,omitempty"`
	Total      uint64   `json:"total"`
	Free       uint64   `json:"free"`
	Folders    []string `json:"folders"` // the root's folders on it
}

// folderView is one of the root's folders (or databases).
type folderView struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
	Error string `json:"error,omitempty"`
	// PartOf names the folder this one is inside (the databases in db),
	// so totals count it once.
	PartOf string `json:"part_of,omitempty"`
}

// libraryStats is the library in numbers, from catalog.db.
type libraryStats struct {
	Movies     int            `json:"movies"`
	Series     int            `json:"series"`
	Episodes   int            `json:"episodes"`
	Videos     int            `json:"videos"`
	People     int            `json:"people"`
	Companies  int            `json:"companies"`
	DurationMS int64          `json:"duration_ms"`
	VideoBytes int64          `json:"video_bytes"`
	Encoded    int            `json:"encoded"` // AV1 10-bit: done
	Waiting    int            `json:"waiting"` // for their encode
	Codecs     map[string]int `json:"codecs"`
	Containers map[string]int `json:"containers"`
	Heights    map[string]int `json:"resolutions"` // "4K", "1080p", …
	HDR        map[string]int `json:"hdr"`
	Subtitles  map[string]int `json:"subtitles"` // videos with subtitles, per language
	Audio      map[string]int `json:"audio"`     // videos with an audio track, per language
	BuiltAt    time.Time      `json:"built_at,omitzero"`
}

// jobStats counts the ingest jobs.
type jobStats struct {
	Waiting     int    `json:"waiting"`        // in work/, for their next step
	ForYou      int    `json:"for_you"`        // waiting for a person
	Failed      int    `json:"failed"`         // in failed/
	Running     int    `json:"running"`        // a process works on them now
	Queue       int    `json:"encode_queue"`   // library videos waiting for their encode
	SubsQueue   int    `json:"subtitle_queue"` // subtitle searches waiting for subs.sh
	EncodingNow string `json:"encoding_now,omitempty"`
	JobsErr     string `json:"error,omitempty"`
	QueueErr    string `json:"queue_error,omitempty"`
}

// getAdmin is the admin page: everything it shows, gathered now, but the
// folders' sizes, which are measured in the background (see sizes);
// fresh=1 measures them again whatever their age.
func (s *Server) getAdmin(w http.ResponseWriter, r *http.Request) {
	out := adminView{Build: buildinfo.Get(), Root: s.L.Root, At: s.Now().UTC(), Config: s.Cfg.Effective()}

	folders := []rootFolder{
		{"library", s.L.Library()}, {"raw", s.L.Raw()}, {"work", s.L.Work()}, {"failed", s.L.Failed()},
		{"people", s.L.People()}, {"companies", s.L.Companies()}, {"trash", s.L.Trash()}, {"logs", s.L.Logs()},
		{"db", s.L.DB()},
	}
	out.Folders, out.SizesAt, out.SizesPending = s.sizes(r.Context(), folders, r.URL.Query().Get("fresh") == "1")
	if out.Folders == nil {
		out.Folders = []folderView{}
	}
	byDevice := map[string]int{}
	for _, f := range folders {
		if _, err := os.Stat(f.path); err != nil {
			continue
		}
		fs, err := diskspace.FilesystemOf(f.path)
		if err != nil {
			continue
		}
		i, ok := byDevice[fs.Device]
		if !ok {
			i = len(out.Filesystems)
			byDevice[fs.Device] = i
			out.Filesystems = append(out.Filesystems, filesystemView{Device: fs.Device, MountPoint: fs.MountPoint,
				Source: fs.Source, Type: fs.Type, Total: fs.Total, Free: fs.Free})
		}
		out.Filesystems[i].Folders = append(out.Filesystems[i].Folders, f.name)
	}
	for _, db := range []string{s.L.CatalogDB(), s.L.StateDB()} {
		fv := folderView{Name: filepath.Base(db), PartOf: "db"}
		for _, p := range []string{db, db + "-wal", db + "-shm"} {
			if fi, err := os.Stat(p); err == nil {
				fv.Bytes += fi.Size()
				fv.Files++
			}
		}
		out.Folders = append(out.Folders, fv)
	}

	if lib, err := s.catalog.get(r.Context()); err != nil {
		out.CatalogErr = err.Error()
	} else {
		out.Library = statsOf(lib)
		if fi, err := os.Stat(s.L.CatalogDB()); err == nil {
			out.Library.BuiltAt = fi.ModTime().UTC()
		}
	}

	if jobs, err := s.Ingest.ListJobs(); err != nil {
		out.Jobs.JobsErr = err.Error()
	} else {
		for _, j := range jobs {
			switch {
			case j.Running != nil:
				out.Jobs.Running++
			case j.Failed || j.Status == job.StatusFailed:
				out.Jobs.Failed++
			case j.Status == job.StatusNeedsHuman:
				out.Jobs.ForYou++
			default:
				out.Jobs.Waiting++
			}
		}
	}
	if q, err := s.Ingest.EncodeQueue(r.Context()); err != nil {
		out.Jobs.QueueErr = err.Error()
	} else {
		out.Jobs.Queue = len(q)
	}
	if reqs, err := s.Ingest.QueuedRequests(r.Context()); err == nil {
		out.Jobs.SubsQueue = len(reqs)
	}
	if p, ok := s.Ingest.EncodeRunning(); ok {
		out.Jobs.EncodingNow = p.Item
	}
	writeJSON(w, http.StatusOK, out)
}

// statsOf counts what is in the library.
func statsOf(lib *library) *libraryStats {
	st := &libraryStats{
		People: len(lib.people), Companies: len(lib.companies),
		Codecs: map[string]int{}, Containers: map[string]int{}, Heights: map[string]int{}, HDR: map[string]int{},
		Subtitles: map[string]int{}, Audio: map[string]int{},
	}
	for _, t := range lib.titles {
		if t.Kind == "series" {
			st.Series++
			st.Episodes += len(t.Episodes)
		} else {
			st.Movies++
		}
		for _, v := range t.Videos {
			st.Videos++
			st.DurationMS += v.Duration.Milliseconds()
			st.VideoBytes += v.SizeBytes
			if v.Codec == "av1" && v.BitDepth == 10 {
				st.Encoded++
			} else {
				st.Waiting++
			}
			st.Codecs[orUnknown(v.Codec)]++
			st.Containers[orUnknown(v.Container)]++
			st.Heights[resolutionClass(v.Width)]++
			st.HDR[orUnknown(v.HDR)]++
			var subs, audio []string
			for _, s := range v.Subtitles {
				subs = append(subs, s.Language)
			}
			for _, a := range v.AudioTracks {
				audio = append(audio, orUnknown(a.Language))
			}
			slices.Sort(subs)
			for _, l := range slices.Compact(subs) {
				st.Subtitles[l]++
			}
			slices.Sort(audio)
			for _, l := range slices.Compact(audio) {
				st.Audio[l]++
			}
		}
	}
	return st
}

// resolutionClass names a width as people do: a wide 1920 × 800 is 1080p.
func resolutionClass(w int) string {
	switch {
	case w >= 3800:
		return "4K"
	case w >= 2500:
		return "1440p"
	case w >= 1900:
		return "1080p"
	case w >= 1260:
		return "720p"
	case w > 0:
		return "SD"
	}
	return "unknown"
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
