package job

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/buildinfo"
	"github.com/dvdlevanon/openkino/internal/meta"
)

var heat = Source{
	Path: "raw/Heat (1995)/Heat.1995.1080p.BluRay.x264-AMIABLE.mkv", Extras: []string{"raw/Heat (1995)/Heat.nfo"},
	SizeBytes: 12_884_901_888, OSHash: "8e245d9679d31e12", ReleaseName: "Heat.1995.1080p.BluRay.x264-AMIABLE",
}

// clock ticks one second per call.
func clock() Options {
	t := time.Date(2026, 11, 23, 22, 0, 0, 0, time.UTC)
	return Options{Now: func() time.Time { t = t.Add(time.Second); return t }}
}

func TestCreateAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work", ID(heat.ReleaseName, heat.OSHash))
	j, err := Create(dir, ID(heat.ReleaseName, heat.OSHash), heat, clock())
	if err != nil {
		t.Fatal(err)
	}
	if j.ID != "heat-1995-1080p-bluray-x264-amiable-8e245d96" || !j.Done(StepScan) || j.Status != StatusActive {
		t.Errorf("created %+v", j)
	}
	if next, ok := j.Next(); !ok || next != StepIdentify {
		t.Errorf("Next = %q, %v", next, ok)
	}
	j.Match = &Match{Kind: meta.KindMovie, ID: "tt0113277", IDs: meta.IDs{IMDb: "tt0113277", TMDB: 949},
		Title: "Heat", Year: 1995, Confidence: 1, Reason: "IMDb id in the .nfo", By: "hint"}
	if err := j.Finish(StepIdentify); err != nil {
		t.Fatal(err)
	}

	got, err := Load(dir, clock())
	if err != nil {
		t.Fatal(err)
	}
	if got.Match == nil || *got.Match != *j.Match || !got.Done(StepIdentify) || got.Source.OSHash != heat.OSHash ||
		!slices.Equal(got.Source.Extras, heat.Extras) {
		t.Errorf("loaded %+v", got)
	}

	// Scanning the same file again is a rerun, not a second job.
	if _, err := Create(dir, j.ID, heat, clock()); !errors.Is(err, ErrExists) {
		t.Errorf("Create again: %v", err)
	}
}

func TestStepsInOrder(t *testing.T) {
	j, err := Create(t.TempDir(), "x", heat, clock())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Steps[1:] {
		next, ok := j.Next()
		if !ok || next != s {
			t.Fatalf("Next = %q, want %q", next, s)
		}
		if err := j.Begin(s); err != nil {
			t.Fatal(err)
		}
		if j.Done(s) || !slices.Equal(j.Interrupted(), []string{s}) {
			t.Errorf("%s: begun but %v", s, j.Interrupted())
		}
		if err := j.Finish(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := j.Next(); ok || j.Status != StatusDone || len(j.Interrupted()) != 0 {
		t.Errorf("after place: %+v", j)
	}
	st := j.Steps[StepEncode]
	if st.Attempts != 1 || !st.DoneAt.After(st.StartedAt) {
		t.Errorf("encode markers %+v", st)
	}
	if err := j.Begin("transcode"); !errors.Is(err, ErrNoStep) {
		t.Errorf("unknown step: %v", err)
	}
}

func TestResetAndFail(t *testing.T) {
	dir := t.TempDir()
	j, _ := Create(dir, "x", heat, clock())
	for _, s := range []string{StepIdentify, StepProbe, StepEncode} {
		_ = j.Finish(s)
	}
	if err := j.Fail(StepMeta, "tmdb: 503 Service Unavailable", false); err != nil {
		t.Fatal(err)
	}
	if j.Status != StatusFailed || !strings.Contains(j.Reason(), "meta: tmdb: 503 Service Unavailable") ||
		!strings.Contains(j.Reason(), "source: raw/Heat (1995)/") {
		t.Errorf("failed job:\n%s", j.Reason())
	}
	// resolve: a person picked the match; identify and everything after run again.
	if err := j.Reset(StepIdentify); err != nil {
		t.Fatal(err)
	}
	if next, _ := j.Next(); next != StepIdentify || j.Done(StepEncode) || j.Status != StatusActive || !j.Done(StepScan) {
		t.Errorf("after reset: %+v", j)
	}
	if err := j.Fail(StepIdentify, "Heat (1995) and Heat (1986) fit about equally", true); err != nil || j.Status != StatusNeedsHuman {
		t.Errorf("needs human: %v %s", err, j.Status)
	}
	// A person answers: finishing the step ends the wait.
	if err := j.Finish(StepIdentify); err != nil || j.Status != StatusActive {
		t.Errorf("after the answer: %v %s", err, j.Status)
	}
	if err := j.Fail(StepIdentify, "asked again", true); err != nil {
		t.Fatal(err)
	}
	// Each error says which openkino recorded it.
	if got := j.DecidedBy(); got != buildinfo.Version || j.Errors[0].Version != buildinfo.Version {
		t.Errorf("decided by %q, want %q", got, buildinfo.Version)
	}
	// All of it is on disk.
	got, err := Load(dir, clock())
	if err != nil || got.Status != StatusNeedsHuman || len(got.Errors) != 3 || got.Done(StepProbe) {
		t.Errorf("loaded %+v, %v", got, err)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"schema": 2, "id": "x"}`)
	if _, err := Load(dir, Options{}); !errors.Is(err, ErrTooNew) {
		t.Errorf("newer: %v", err)
	}
	write(`{"schema": 1, "id": "x", "stepz": {}}`)
	if _, err := Load(dir, Options{}); err == nil || !strings.Contains(err.Error(), `unknown field "stepz"`) {
		t.Errorf("unknown field: %v", err)
	}
	write(`not json`)
	if _, err := Load(dir, Options{}); err == nil {
		t.Error("garbage loaded")
	}
	if _, err := Load(t.TempDir(), Options{}); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	// flock locks are per open file, so a second open in this process conflicts too.
	if _, err := Lock(dir); !errors.Is(err, ErrLocked) {
		t.Errorf("second lock: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	unlock, err = Lock(dir)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	_ = unlock()
}

func TestID(t *testing.T) {
	for _, tt := range []struct{ release, hash, want string }{
		{"Heat.1995.1080p.BluRay.x264-AMIABLE", "8e245d9679d31e12", "heat-1995-1080p-bluray-x264-amiable-8e245d96"},
		{"היט", "8e245d9679d31e12", "8e245d96"},
		{"A.Very.Long.Release.Name.That.Goes.On.And.On.2019.2160p.UHD.BluRay.x265-GROUP", "0123456789abcdef",
			"a-very-long-release-name-that-goes-on-and-on-201-01234567"},
	} {
		if got := ID(tt.release, tt.hash); got != tt.want {
			t.Errorf("ID(%q) = %q, want %q", tt.release, got, tt.want)
		}
	}
}

// crashEnv makes the test binary act as a worker that dies part way.
const crashEnv = "OPENKINO_JOB_CRASH_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(crashEnv); dir != "" {
		crashWorker(dir)
		return
	}
	os.Exit(m.Run())
}

// crashWorker takes the lock, finishes probe, starts encode, writes half an
// output, and is killed.
func crashWorker(dir string) {
	if _, err := Lock(dir); err != nil {
		os.Exit(3)
	}
	j, err := Load(dir, Options{})
	if err != nil {
		os.Exit(4)
	}
	_ = j.Begin(StepProbe)
	_ = j.Finish(StepProbe)
	_ = j.Begin(StepEncode)
	_ = os.WriteFile(filepath.Join(dir, "video.mp4.partial"), []byte("half an encode"), 0o644)
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	time.Sleep(time.Minute)
}

// TestResumeAfterCrash is the task's "done when".
func TestResumeAfterCrash(t *testing.T) {
	dir := t.TempDir()
	j, err := Create(dir, "heat", heat, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Finish(StepIdentify); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), crashEnv+"="+dir)
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("worker did not die by SIGKILL: %v", err)
	}

	// The dead worker's lock is gone.
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatalf("lock after the crash: %v", err)
	}
	defer func() { _ = unlock() }()

	j, err = Load(dir, Options{})
	if err != nil {
		t.Fatalf("job.json after the crash: %v", err)
	}
	if !j.Done(StepProbe) || j.Done(StepEncode) || !slices.Equal(j.Interrupted(), []string{StepEncode}) {
		t.Fatalf("after the crash: steps %+v", j.Steps)
	}
	next, _ := j.Next()
	if next != StepEncode {
		t.Fatalf("resumes at %q, want encode", next)
	}
	// The job's own files are intact; no temporary job files are left over
	// by the atomic writes that completed.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("left behind: %s", e.Name())
		}
	}

	// Resume: encode runs again (a second attempt) and the job carries on.
	if err := j.Begin(StepEncode); err != nil {
		t.Fatal(err)
	}
	if err := j.Finish(StepEncode); err != nil {
		t.Fatal(err)
	}
	if j.Steps[StepEncode].Attempts != 2 || len(j.Interrupted()) != 0 {
		t.Errorf("encode %+v", j.Steps[StepEncode])
	}
	if next, _ := j.Next(); next != StepMeta {
		t.Errorf("next %q", next)
	}
}
