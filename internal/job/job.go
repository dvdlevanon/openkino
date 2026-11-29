// Package job keeps the state of one ingest job in work/<job-id>/job.json:
// the source it came from, the match, which steps are done, and errors.
// Each step records its start and its completion, so a job interrupted by a
// crash resumes at the step that did not finish, and running a finished
// step again changes nothing.
//
// job.json is written atomically, and a lock file keeps two processes off
// one job; the kernel releases the lock when a process dies.
package job

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
	"github.com/dvdlevanon/openkino/internal/meta"
)

// Version is the job.json format this build writes and the newest it reads.
const Version = 1

// FileName is the job file in a job's directory.
const FileName = "job.json"

// Steps, in the order a job runs them.
const (
	StepScan        = "scan"
	StepIdentify    = "identify"
	StepProbe       = "probe"
	StepEncode      = "encode"
	StepMeta        = "meta"
	StepPeople      = "people"
	StepImages      = "images"
	StepSubsFetch   = "subs-fetch"
	StepSubsConvert = "subs-convert"
	StepSubsPick    = "subs-pick"
	StepPlace       = "place"
)

// Steps lists every step in order.
var Steps = []string{
	StepScan, StepIdentify, StepProbe, StepEncode, StepMeta, StepPeople, StepImages,
	StepSubsFetch, StepSubsConvert, StepSubsPick, StepPlace,
}

// Statuses.
const (
	StatusActive     = "active"      // steps left to run
	StatusNeedsHuman = "needs-human" // a question only a person can answer (exit 2)
	StatusFailed     = "failed"      // cannot go on; the job moves to failed/
	StatusDone       = "done"        // placed in the library
)

// Errors.
var (
	ErrLocked  = errors.New("another openkino process is working on this job")
	ErrTooNew  = errors.New("written by a newer openkino")
	ErrNoStep  = errors.New("unknown step")
	ErrExists  = errors.New("job already exists")
	errBadFile = errors.New("not a job file")
)

// Job is one video (a movie or an episode) on its way into the library.
type Job struct {
	Schema    int                  `json:"schema"`
	ID        string               `json:"id"`
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`
	Status    string               `json:"status"`
	Source    Source               `json:"source"`
	Match     *Match               `json:"match,omitempty"`
	Steps     map[string]StepState `json:"steps,omitempty"`
	Errors    []Error              `json:"errors,omitempty"`

	dir string
	now func() time.Time
}

// Source is the file the job came from.
type Source struct {
	Path        string   `json:"path"`             // relative to the drive root, e.g. raw/Heat/Heat.mkv
	Extras      []string `json:"extras,omitempty"` // loose subtitles and .nfo files that came with it
	SizeBytes   int64    `json:"size_bytes"`
	OSHash      string   `json:"oshash"`
	ReleaseName string   `json:"release_name"`
	// Siblings is how many videos shared its folder when it was scanned.
	Siblings int `json:"siblings,omitempty"`
}

// Match is what the job was identified as.
type Match struct {
	Kind       string   `json:"kind"` // meta.KindMovie or meta.KindSeries
	ID         string   `json:"id"`   // the title's id (tt… or ok-…)
	IDs        meta.IDs `json:"ids,omitzero"`
	Title      string   `json:"title"`
	Year       int      `json:"year,omitempty"`
	Season     int      `json:"season,omitempty"`
	Episode    int      `json:"episode,omitempty"`
	Confidence float64  `json:"confidence"`
	Reason     string   `json:"reason"`
	By         string   `json:"by"` // "hint", "auto" or "human"
	// Replace means the title is already in the library and this job
	// replaces it (a person said so); place trashes the old one first.
	Replace bool `json:"replace,omitempty"`
}

// StepState is one step's markers.
type StepState struct {
	StartedAt time.Time `json:"started_at,omitzero"`
	DoneAt    time.Time `json:"done_at,omitzero"`
	Attempts  int       `json:"attempts,omitempty"`
}

// Error is a step's failure.
type Error struct {
	Step    string    `json:"step"`
	At      time.Time `json:"at"`
	Message string    `json:"message"`
	// Version is the openkino that recorded it; "" in jobs older than
	// the field. A newer one may judge the job better.
	Version string `json:"version,omitempty"`
}

// Options for Create and Load.
type Options struct {
	// Now returns the current time; nil means time.Now. Times are UTC.
	Now func() time.Time
}

func (o Options) clock() func() time.Time {
	if o.Now == nil {
		return func() time.Time { return time.Now().UTC().Truncate(time.Second) }
	}
	return func() time.Time { return o.Now().UTC() }
}

// Create starts a job in dir (work/<id>) with scan done. It fails with
// ErrExists if the job is already there, so callers can tell a rerun.
func Create(dir, id string, src Source, opts Options) (*Job, error) {
	if _, err := os.Stat(filepath.Join(dir, FileName)); err == nil {
		return nil, fmt.Errorf("%s: %w", id, ErrExists)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	now := opts.clock()
	t := now()
	j := &Job{
		Schema: Version, ID: id, CreatedAt: t, UpdatedAt: t, Status: StatusActive, Source: src,
		Steps: map[string]StepState{StepScan: {StartedAt: t, DoneAt: t, Attempts: 1}},
		dir:   dir, now: now,
	}
	return j, j.Save()
}

// Load reads the job in dir.
func Load(dir string, opts Options) (*Job, error) {
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil || head.Schema < 1 {
		return nil, fmt.Errorf("%s: %w", path, errBadFile)
	}
	if head.Schema > Version {
		return nil, fmt.Errorf("%s: schema %d is %w (this one reads up to %d)", path, head.Schema, ErrTooNew, Version)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	j := &Job{}
	if err := dec.Decode(j); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if j.Steps == nil {
		j.Steps = map[string]StepState{}
	}
	j.dir, j.now = dir, opts.clock()
	return j, nil
}

// Dir is the job's directory.
func (j *Job) Dir() string { return j.dir }

// Save writes job.json atomically.
func (j *Job) Save() error {
	j.UpdatedAt = j.now()
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.CreateTemp(j.dir, "."+FileName+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after the rename
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(j.dir, FileName)); err != nil {
		return err
	}
	d, err := os.Open(j.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func checkStep(step string) error {
	if !slices.Contains(Steps, step) {
		return fmt.Errorf("%q: %w", step, ErrNoStep)
	}
	return nil
}

// Done reports whether step has finished.
func (j *Job) Done(step string) bool { return !j.Steps[step].DoneAt.IsZero() }

// Begin records that step is starting (again, after a crash) and saves.
func (j *Job) Begin(step string) error {
	if err := checkStep(step); err != nil {
		return err
	}
	s := j.Steps[step]
	s.StartedAt, s.DoneAt = j.now(), time.Time{}
	s.Attempts++
	j.Steps[step] = s
	return j.Save()
}

// Finish records that step is done and saves. A job that waited for a
// person is active again; after place, it is done.
func (j *Job) Finish(step string) error {
	if err := checkStep(step); err != nil {
		return err
	}
	s := j.Steps[step]
	if s.StartedAt.IsZero() {
		s.StartedAt = j.now()
		s.Attempts++
	}
	s.DoneAt = j.now()
	j.Steps[step] = s
	if j.Status == StatusNeedsHuman {
		j.Status = StatusActive
	}
	if step == StepPlace {
		j.Status = StatusDone
	}
	return j.Save()
}

// Next returns the first step not yet done, or false when all are.
func (j *Job) Next() (string, bool) {
	for _, s := range Steps {
		if !j.Done(s) {
			return s, true
		}
	}
	return "", false
}

// Interrupted lists steps that started but never finished: a crash, or a
// step that failed.
func (j *Job) Interrupted() []string {
	var out []string
	for _, s := range Steps {
		st := j.Steps[s]
		if !st.StartedAt.IsZero() && st.DoneAt.IsZero() {
			out = append(out, s)
		}
	}
	return out
}

// Reset forgets from step onwards, so they run again (resolve resets
// identify after a person picks the match). The job becomes active.
func (j *Job) Reset(from string) error {
	if err := checkStep(from); err != nil {
		return err
	}
	for _, s := range Steps[slices.Index(Steps, from):] {
		delete(j.Steps, s)
	}
	j.Status = StatusActive
	return j.Save()
}

// Fail records why step failed and saves. needsHuman marks a question for a
// person (identify with no clear match) rather than a dead end.
func (j *Job) Fail(step, message string, needsHuman bool) error {
	if err := checkStep(step); err != nil {
		return err
	}
	j.Errors = append(j.Errors, Error{Step: step, At: j.now(), Message: message, Version: buildinfo.Version})
	j.Status = StatusFailed
	if needsHuman {
		j.Status = StatusNeedsHuman
	}
	return j.Save()
}

// DecidedBy is the openkino version that recorded the job's last error
// (the question a waiting job waits on), "" if none or unknown.
func (j *Job) DecidedBy() string {
	if n := len(j.Errors); n > 0 {
		return j.Errors[n-1].Version
	}
	return ""
}

// Reason is the text for failed/<job>/reason.txt.
func (j *Job) Reason() string {
	var b strings.Builder
	fmt.Fprintf(&b, "job %s: %s\nsource: %s\n", j.ID, j.Status, j.Source.Path)
	if j.Match != nil {
		fmt.Fprintf(&b, "match: %s %s (%s)\n", j.Match.ID, j.Match.Title, j.Match.Reason)
	}
	for _, e := range j.Errors {
		fmt.Fprintf(&b, "%s  %s: %s\n", e.At.Format(time.RFC3339), e.Step, e.Message)
	}
	return b.String()
}

// Lock takes the job's lock (work/<id>/.lock) for this process. It fails
// with ErrLocked if another process holds it. The lock goes away with the
// process, crash or not.
func Lock(dir string) (unlock func() error, err error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s: %w", dir, ErrLocked)
		}
		return nil, err
	}
	return func() error {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return f.Close()
	}, nil
}

// Held reports whether some process holds the job's lock now, that is,
// whether a step of it is running.
func Held(dir string) bool {
	unlock, err := Lock(dir)
	if err != nil {
		return errors.Is(err, ErrLocked)
	}
	_ = unlock()
	return false
}

// ID makes a job id from the source's release name and hash: readable, and
// the same every time scan sees the same file.
func ID(releaseName, oshash string) string {
	slug := meta.Slug(releaseName)
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	short := oshash
	if len(short) > 8 {
		short = short[:8]
	}
	if slug == "" {
		return short
	}
	return slug + "-" + short
}
