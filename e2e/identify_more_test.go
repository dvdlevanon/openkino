package e2e

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// TestWrongYearSearchesAgain: a year that finds nothing (an upload's year
// in the folder name) is dropped for a second search, so the person gets
// candidates to choose from.
func TestWrongYearSearchesAgain(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (2022)/Heat.mkv")
	only(t, e.step(0, "scan"), "done")
	a := e.Answer("1\n", "identify", "--json")
	if a.Code != 0 || !strings.Contains(a.Stderr, "1) Heat (1995), movie") || !strings.Contains(a.Stdout, "Heat (1995) tt0113277") {
		t.Fatalf("identify: exit %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
}

// TestLeadingYear: "(1995) Heat …" in a folder ending in "(2022)": the
// year before the title wins, and the film is found without a question.
func TestLeadingYear(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "(1995) Heat 1080p (someone upl) (2022)/(1995) Heat 1080p (someone upl).mp4")
	e.writeRaw("(1995) Heat 1080p (someone upl) (2022)/Cover.jpg", "a cover, met before the video")
	if r := e.step(0, "scan"); len(r.Results) != 1 {
		t.Fatalf("scan: %+v", r.Results) // once, not twice for its folder
	}
	r := only(t, e.step(0, "identify"), "done")
	if !strings.Contains(r.Message, "Heat (1995) tt0113277") {
		t.Errorf("identify: %+v", r)
	}
}

// TestCtrlCAtAQuestion: Ctrl-C while ingest.sh waits for an answer stops
// the whole script at once, with exit 130, and records nothing against the
// job.
func TestCtrlCAtAQuestion(t *testing.T) {
	e := newEnv(t)
	e.installBinary()
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv") // two films called Heat: a question
	cmd := exec.Command("bash", filepath.Join(e.Root, "ingest.sh"))
	cmd.Dir = e.Root
	cmd.Env = append(os.Environ(), offlineEnv...)
	cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a terminal's process group
	stdin, err := cmd.StdinPipe()                         // open, never answered
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	asked := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Split(bufio.ScanRunes)
		once := false
		for sc.Scan() {
			out.WriteString(sc.Text())
			if !once && strings.Contains(out.String(), "choice: ") {
				once = true
				close(asked)
			}
		}
	}()
	select {
	case <-asked:
	case <-time.After(30 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatalf("no question:\n%s", out.String())
	}
	// Ctrl-C on a terminal: SIGINT to the whole foreground process group.
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatalf("ingest.sh did not stop on Ctrl-C:\n%s", out.String())
	}
	pw.Close()
	if cmd.ProcessState.ExitCode() != 130 || strings.Contains(out.String(), "== process") {
		t.Errorf("exit %d (%v); went on after Ctrl-C:\n%s", cmd.ProcessState.ExitCode(), err, out.String())
	}
	if r := e.Run("jobs"); strings.Contains(r.Stdout, "last error") {
		t.Errorf("Ctrl-C was recorded against the job:\n%s", r.Stdout)
	}
}

// TestLooseSearch: a name that finds nothing as it is ("37 Days to War",
// a BBC miniseries called "37 Days") is searched more loosely, as either
// kind and with words dropped, so the person gets candidates; choosing the
// series asks which episode the file is.
func TestLooseSearch(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "37 Days to War (BBC) (2014) (someone upl) (2014)/37 Days to War (BBC) (2014) (someone upl).mp4")
	only(t, e.step(0, "scan"), "done")
	e.TMDB.AllowUnmatched() // the chosen series' details are not recorded: asking is what this tests
	a := e.Answer("1\nnope\n2\n", "identify", "--json")
	if !strings.Contains(a.Stderr, "1) 37 Days (2014), series") ||
		!strings.Contains(a.Stderr, "37 Days is a series. Which episode is this file?") ||
		!strings.Contains(a.Stderr, `"nope" is not an episode`) {
		t.Fatalf("identify: exit %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
}

// TestMediaServerNFO: a media server's .nfo whose title is the file name
// ("48hrs (1982) Nick Nolte, Eddie Murphy 1080p (someone upl)") is cleaned
// like a file name, and "48hrs" is searched as "48 hrs" too: "48 Hrs."
// (1982) is close enough to be taken without a question.
func TestMediaServerNFO(t *testing.T) {
	e := newEnv(t)
	dir := "48hrs (1982) Nick Nolte, Eddie Murphy 1080p (someone upl) (1982)/"
	e.AddRaw(testkit.Media(t, testkit.H264AAC), dir+"48hrs (1982) Nick Nolte, Eddie Murphy 1080p (someone upl).mp4")
	e.writeRaw(dir+"movie.nfo", "<movie><title>48hrs (1982) Nick Nolte, Eddie Murphy 1080p (someone upl)</title><year>1982</year></movie>")
	only(t, e.step(0, "scan"), "done")
	e.TMDB.AllowUnmatched() // the film's IMDb id is not recorded: the match is what this tests
	r := only(t, e.step(0, "identify"), "done")
	if !strings.HasPrefix(r.Message, "48 Hrs. (1982)") || !strings.Contains(r.Message, "(auto,") {
		t.Errorf("identify: %+v", r)
	}
}

// TestPutAside: "f" at the question puts the job in failed/ with its
// reason; the video stays in raw/, a new scan leaves it alone, and resolve
// brings it back.
func TestPutAside(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv") // two films called Heat: a question
	r := only(t, e.step(0, "scan"), "done")
	a := e.Answer("f\n", "identify", "--json")
	if !strings.Contains(a.Stderr, "f) put it aside in failed/") {
		t.Fatalf("identify: exit %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
	reason, err := os.ReadFile(e.Path("failed", r.Item, "reason.txt"))
	if err != nil || !strings.Contains(string(reason), "put aside to look into later") || !strings.Contains(string(reason), "openkino resolve "+r.Item) {
		t.Fatalf("failed/%s/reason.txt: %q %v", r.Item, reason, err)
	}
	if !e.Exists("raw", "Heat.mkv") {
		t.Error("the video left raw/")
	}
	if s := only(t, e.step(0, "scan"), "skipped"); !strings.Contains(s.Message, "failed earlier") {
		t.Errorf("scan again: %+v", s)
	}
	if res := e.Run("resolve", r.Item, "tt0113277"); res.Code != 0 || !e.Exists("work", r.Item, "job.json") {
		t.Errorf("resolve: exit %d\n%s%s", res.Code, res.Stdout, res.Stderr)
	}
}
