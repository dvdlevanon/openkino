package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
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
	// The job still waits with its question (ingest.sh asks after a first
	// pass that asks nothing); the Ctrl-C itself is not recorded.
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "no clear match") || strings.Contains(r.Stdout, "cancel") || strings.Contains(r.Stdout, "stopped") {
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

// TestSeriesAskedOnce: the series a person chooses for one episode goes to
// the show's other episodes waiting in raw/ (same name, same folder), so
// it is asked once per show; an episode in another folder is still asked.
// The count of questions shrinks with it.
func TestSeriesAskedOnce(t *testing.T) {
	e := newEnv(t)
	for i, kind := range []string{testkit.H264AAC, testkit.AV1AAC, testkit.AV1Opus} {
		e.AddRaw(testkit.Media(t, kind), fmt.Sprintf("After Life/Season 01/After.Life.S01E0%d.WEB.X264-INFLATE.mkv", i+1))
	}
	e.AddRaw(testkit.Media(t, testkit.MultiAudio), "Elsewhere/After.Life.S02E01.WEB.X264-INFLATE.mkv")
	if out := e.step(0, "scan"); len(out.Results) != 4 {
		t.Fatalf("scan: %+v", out.Results)
	}
	e.TMDB.AllowUnmatched() // the loose searches and the series' details: asking is what this tests
	a := e.Answer("1\n1\n", "identify", "--json")
	if n := strings.Count(a.Stderr, "Which title is"); n != 2 {
		t.Fatalf("asked %d times, want 2 (once per folder):\n%s", n, a.Stderr)
	}
	for _, q := range []string{"── question 1 of 4 ──", "── question 2 of 2 ──"} {
		if !strings.Contains(a.Stderr, q) {
			t.Errorf("no %q in:\n%s", q, a.Stderr)
		}
	}
	if !strings.Contains(a.Stderr, "Which title is raw/Elsewhere/After.Life.S02E01") {
		t.Errorf("the episode in another folder was not asked:\n%s", a.Stderr)
	}
	var out struct {
		Results []struct{ Status, Message string }
	}
	if err := json.Unmarshal([]byte(a.Stdout), &out); err != nil {
		t.Fatalf("%v: %s", err, a.Stdout)
	}
	var done []string
	for _, r := range out.Results {
		if r.Status == "done" {
			done = append(done, r.Message)
		}
	}
	joined := strings.Join(done, "\n")
	for _, want := range []string{"After Life S01E01", "After Life S01E02", "After Life S01E03", "After Life S02E01",
		"the same series for 2 more episode(s)", "a person chose the series for raw/After Life/Season 01/After.Life.S01E01"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no %q in the results:\n%s", want, joined)
		}
	}
	if len(done) != 4 {
		t.Errorf("%d of 4 identified:\n%s", len(done), a.Stdout)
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
// reason and takes the video out of raw/ with it; resolve brings both back.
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
	if e.Exists("raw", "Heat.mkv") || !e.Exists("failed", r.Item, "raw", "Heat.mkv") {
		t.Error("the video did not go to failed/ with the job")
	}
	if out := e.step(0, "scan"); len(out.Results) != 0 {
		t.Errorf("scan again: %+v", out.Results)
	}
	if res := e.Run("resolve", r.Item, "tt0113277"); res.Code != 0 || !e.Exists("work", r.Item, "job.json") {
		t.Errorf("resolve: exit %d\n%s%s", res.Code, res.Stdout, res.Stderr)
	}
	if !e.Exists("raw", "Heat.mkv") || e.Exists("work", r.Item, "raw") {
		t.Error("resolve did not put the video back in raw/")
	}
	// It goes on from there to the library, raw/ left empty.
	e.runSteps("place")
	if !e.Exists("library", "movies", "heat-1995-tt0113277", "meta.json") || e.Exists("raw", "Heat.mkv") {
		t.Error("the resolved job did not reach the library")
	}
}

// TestJellyfinFolder: a folder as Jellyfin leaves it, the IMDb id in its
// name and a movie.nfo with both ids (and a title in another language),
// is matched by the ids at once.
func TestJellyfinFolder(t *testing.T) {
	e := newEnv(t)
	dir := "Heat (1995) [imdbid-tt0113277]/"
	e.AddRaw(testkit.Media(t, testkit.H264AAC), dir+"Heat (1995) 1080p Surround.mp4")
	e.writeRaw(dir+"movie.nfo", "<movie><title>היט</title><year>1995</year><imdbid>tt0113277</imdbid><tmdbid>949</tmdbid></movie>")
	only(t, e.step(0, "scan"), "done")
	r := only(t, e.step(0, "identify"), "done")
	if !strings.HasPrefix(r.Message, "Heat (1995) tt0113277 (hint,") {
		t.Errorf("identify: %+v", r)
	}
}

// TestScanSweepsLeftovers: a run stopped between placing a title and
// cleaning its raw/ folder leaves the rest there; the next scan moves a
// folder with no job and no video to trash/, a big archive and all, and
// leaves a folder with a job alone.
func TestScanSweepsLeftovers(t *testing.T) {
	e := newEnv(t)
	e.writeRaw("(500) Days of Summer (2009) [imdbid-tt1022603]/500 Days of Summer (2009).log", "an encoder's log")
	e.writeRaw("(500) Days of Summer (2009) [imdbid-tt1022603]/title", "")
	e.writeRaw("12 Angry Men (1957)/.online-subs/1/x.srt", "1\n00:00:01,000 --> 00:00:02,000\nhi\n")
	big := e.Path("raw", "12 Angry Men (1957)", "12-angry-men.tar.gz")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(600 << 20); err != nil { // sparse: big, but no disk
		t.Fatal(err)
	}
	f.Close()
	e.addHeat() // a folder with a video: a job, left alone

	out := e.step(0, "scan")
	msgs := map[string]stepResult{}
	for _, r := range out.Results {
		msgs[r.Item] = r
	}
	if r := msgs["raw/(500) Days of Summer (2009) [imdbid-tt1022603]"]; r.Status != "done" || !strings.Contains(r.Message, "moved to trash/") {
		t.Errorf("leftovers: %+v", out.Results)
	}
	if r := msgs["raw/12 Angry Men (1957)"]; r.Status != "done" || !strings.Contains(r.Message, "moved to trash/") {
		t.Errorf("big archive: %+v", out.Results)
	}
	if e.Exists("raw", "(500) Days of Summer (2009) [imdbid-tt1022603]") || e.Exists("raw", "12 Angry Men (1957)") ||
		!e.Exists("raw", "Heat (1995)", heatRelease+".mkv") {
		t.Error("raw/ after the scan is not as it should be")
	}
	days, _ := os.ReadDir(e.Path("trash"))
	if len(days) != 1 || !e.Exists("trash", days[0].Name(), "raw", "(500) Days of Summer (2009) [imdbid-tt1022603]", "title") ||
		!e.Exists("trash", days[0].Name(), "raw", "12 Angry Men (1957)", "12-angry-men.tar.gz") {
		t.Errorf("not in trash/: %v", days)
	}
}

// TestIdentifyByEpisode: what a name says about its episode settles a
// series no year tells apart, with no question: the episode's title
// ("Yes Minister S01E01 Open Government", one of two "Yes Minister"
// series), or how many episodes it says there are ("2of3", one of two
// "Battle of the Atlantic" series, the one with three). A BBC miniseries
// numbered "1of6" is an episode, its title without the "BBC".
func TestIdentifyByEpisode(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Yes, Prime Minister/Season 01/Yes Minister S01E01 Open Government.mkv")
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "History of World War II/Season 01/05. BBC Battle Of The Atlantic/BBC.The.Battle.of.the.Atlantic.2of3.XviD.AC3.EaGlE.avi")
	e.AddRaw(testkit.Media(t, testkit.AV1Opus), "History of World War II/Season 01/10. BBC.Auschwitz.The.Nazis.and.the.Final.Solution/BBC.Auschwitz.The.Nazis.and.the.Final.Solution.1of6.XviD.AC3-moviebox2006.avi")
	if r := e.step(0, "scan"); len(r.Results) != 3 {
		t.Fatalf("scan: %+v", r.Results)
	}
	e.TMDB.AllowUnmatched() // the loose searches an unclear name makes before its episode settles it
	r := e.step(0, "identify")
	want := map[string][]string{
		"Yes Minister":           {"Yes Minister S01E01 tt0080306-s01e01", `its S01E01 is "Open Government", as the name says`},
		"Battle of the Atlantic": {"Battle of the Atlantic S01E02 ok-", `its season 1 has 3 episodes, as the name's "2 of 3" says`},
		"Auschwitz: The Nazis":   {"S01E01 tt0446610-s01e01"},
	}
	if len(r.Results) != 3 {
		t.Fatalf("identify: %+v", r.Results)
	}
	for _, res := range r.Results {
		if res.Status != "done" {
			t.Errorf("not identified: %+v", res)
			continue
		}
		for title, parts := range want {
			if strings.Contains(res.Message, title) {
				for _, p := range parts {
					if !strings.Contains(res.Message, p) {
						t.Errorf("%s: no %q in %q", title, p, res.Message)
					}
				}
				delete(want, title)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("not found: %v in %+v", want, r.Results)
	}
}

// TestWaitingJobTriedByNewBinary: identify --no-ask leaves alone a job the
// same openkino already found it cannot decide; one an older openkino (a
// binary since replaced) left waiting is tried again, so ingest.sh's plan
// takes what the new binary decides alone before it asks anything.
func TestWaitingJobTriedByNewBinary(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv") // two films called Heat: it waits
	only(t, e.step(0, "scan"), "done")
	only(t, e.step(2, "identify", "--no-ask"), "needs-human")
	searched := len(e.TMDB.Requests())
	if searched == 0 {
		t.Fatal("identify searched nothing")
	}

	// The same openkino again: nothing new to judge it with.
	only(t, e.step(2, "identify", "--no-ask"), "needs-human")
	if n := len(e.TMDB.Requests()); n != searched {
		t.Errorf("the same binary searched again: %d requests, then %d", searched, n)
	}

	// Left waiting by an older openkino (no version, as before the field):
	// tried again, once.
	files, _ := filepath.Glob(e.Path("work", "*", "job.json"))
	if len(files) != 1 {
		t.Fatalf("jobs: %v", files)
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, x := range doc["errors"].([]any) {
		delete(x.(map[string]any), "version")
	}
	if b, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0], b, 0o644); err != nil {
		t.Fatal(err)
	}
	only(t, e.step(2, "identify", "--no-ask"), "needs-human")
	again := len(e.TMDB.Requests())
	if again == searched {
		t.Error("a job an older openkino left waiting was not tried again")
	}
	only(t, e.step(2, "identify", "--no-ask"), "needs-human")
	if n := len(e.TMDB.Requests()); n != again {
		t.Errorf("tried again a second time: %d requests, then %d", again, n)
	}
}

// TestSeasonZeroFolder: a "Season 00" folder of bare numbers is season 1
// when the series chosen has no specials, for every file of it (one
// question); a series with specials keeps it as season 0.
func TestSeasonZeroFolder(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "hebrew-series/Sisters/Season 00/2.mp4")
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "hebrew-series/Sisters/Season 00/3.mp4")
	e.AddRaw(testkit.Media(t, testkit.AV1Opus), "Breaking Bad/Season 00/1.mkv")
	if r := e.step(0, "scan"); len(r.Results) != 3 {
		t.Fatalf("scan: %+v", r.Results)
	}
	e.TMDB.AllowUnmatched() // the loose searches of an unclear name
	a := e.Answer("1\n", "identify", "--json")
	if n := strings.Count(a.Stderr, "Which title is"); n != 1 {
		t.Fatalf("asked %d times, want 1:\n%s", n, a.Stderr)
	}
	var out struct {
		Results []struct{ Status, Message string }
	}
	if err := json.Unmarshal([]byte(a.Stdout), &out); err != nil {
		t.Fatalf("%v: %s", err, a.Stdout)
	}
	joined := ""
	for _, r := range out.Results {
		if r.Status != "done" {
			t.Errorf("not identified: %+v", r)
		}
		joined += r.Message + "\n"
	}
	for _, want := range []string{"Sisters S01E02 tt6674356-s01e02", "Sisters S01E03 tt6674356-s01e03",
		"the series has no specials, so the Season 00 folder is season 1", "Breaking Bad S00E01"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no %q in:\n%s", want, joined)
		}
	}
}
