package e2e

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/meta"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
	catalogsqlite "github.com/dvdlevanon/openkino/internal/store/catalog/sqlite"
	"github.com/dvdlevanon/openkino/internal/store/state"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
	"github.com/dvdlevanon/openkino/internal/testkit"
)

const heatRelease = "Heat.1995.1080p.BluRay.x264-AMIABLE"

// stepResult is one line of a step command's --json output.
type stepResult struct {
	Item, Step, Status, Message string
}

type stepOutput struct {
	Command string
	Results []stepResult
	Counts  map[string]int
}

// step runs a command with --json and returns its results; want is the
// exit code it must have.
func (e *env) step(want int, args ...string) stepOutput {
	e.t.Helper()
	r := e.Run(append(args, "--json")...)
	if r.Code != want {
		e.t.Fatalf("openkino %s: exit %d, want %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), r.Code, want, r.Stdout, r.Stderr)
	}
	var out stepOutput
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		e.t.Fatalf("openkino %s: bad JSON: %v\n%s", strings.Join(args, " "), err, r.Stdout)
	}
	return out
}

// only checks that a step did exactly one thing, with that status.
func only(t *testing.T, out stepOutput, status string) stepResult {
	t.Helper()
	if len(out.Results) != 1 || out.Results[0].Status != status {
		t.Fatalf("%s: want one %s result, got %+v", out.Command, status, out.Results)
	}
	return out.Results[0]
}

// addHeat puts the Heat clip in raw/ with an English loose subtitle.
func (e *env) addHeat() {
	e.AddRaw(testkit.Media(e.t, testkit.H264AAC), "Heat (1995)/"+heatRelease+".mkv")
	e.AddRaw(testkit.Testdata(e.t, "subs", "en.utf8-bom-crlf.srt"), "Heat (1995)/"+heatRelease+".en.srt")
	e.AddRaw(testkit.Media(e.t, testkit.H264AAC), "Heat (1995)/Sample/heat-sample.mkv")
}

func TestScan(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	out := e.step(0, "scan")
	r := only(t, out, "done")
	if !strings.HasPrefix(r.Item, "heat-1995-1080p-bluray-x264-amiable-") || !strings.Contains(r.Message, "+1 loose file") {
		t.Errorf("scan: %+v", r)
	}
	// Again: nothing new.
	out = e.step(0, "scan")
	if r := only(t, out, "skipped"); !strings.Contains(r.Message, "exists") {
		t.Errorf("rescan: %+v", r)
	}
	jobs, _ := os.ReadDir(e.Path("work"))
	if len(jobs) != 1 {
		t.Errorf("work/: %v", jobs)
	}
}

// TestMoviePipeline runs every step on one movie, then reruns them all:
// the second time nothing changes.
func TestMoviePipeline(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	steps := [][]string{
		{"scan"}, {"identify"}, {"probe"}, {"encode"}, {"meta"}, {"people"}, {"images"},
		{"subs", "fetch"}, {"subs", "convert"}, {"subs", "pick"}, {"place"},
	}
	for _, s := range steps {
		r := only(t, e.step(0, s...), "done")
		t.Logf("%-13s %s", strings.Join(s, " "), r.Message)
		if s[0] == "identify" && !strings.Contains(r.Message, "Heat (1995) tt0113277") {
			t.Errorf("identify: %s", r.Message)
		}
	}

	dir := e.Path("library", "movies", "heat-1995-tt0113277")
	m, err := meta.LoadAs[*meta.Movie](filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := meta.Complete(m); err != nil {
		t.Error(err)
	}
	// The encode is left for encode.sh: the source itself is in the library.
	if m.Video.File != "video.mkv" || m.Video.Probe.Video.Codec != "h264" || m.Video.Probe.Container != "matroska" || m.Video.Source.OSHash == "" ||
		m.Video.Source.ReleaseName != heatRelease || len(m.Credits) != 5 || m.Poster != "poster.jpg" {
		t.Errorf("meta.json: %+v %+v", m.TitleInfo, m.Video)
	}
	for _, f := range []string{"video.mkv", "poster.jpg", "backdrop.jpg", "img/poster-200.jpg", "img/backdrop-1280.jpg"} {
		if !e.Exists("library", "movies", "heat-1995-tt0113277", f) {
			t.Errorf("missing %s", f)
		}
	}
	// Subtitles: the loose file covers English, so only Hebrew is
	// downloaded (it is windows-1255 and gets converted).
	var langs []string
	for _, s := range m.Video.Subtitles {
		langs = append(langs, s.Language+":"+s.Source)
		if !e.Exists("library", "movies", "heat-1995-tt0113277", s.File) {
			t.Errorf("missing %s", s.File)
		}
	}
	slices.Sort(langs)
	if !slices.Equal(langs, []string{"en:loose", "he:opensubtitles"}) {
		t.Errorf("subtitles %v", langs)
	}
	he, _ := os.ReadFile(filepath.Join(dir, "subs", "he.opensubtitles-102.vtt"))
	if !strings.Contains(string(he), "אל תיקשר") {
		t.Errorf("Hebrew subtitle:\n%s", he)
	}
	// People and companies.
	for _, p := range []string{"nm0000199", "nm0000134", "nm0000520"} {
		if !e.Exists("people", p, "meta.json") {
			t.Errorf("missing people/%s", p)
		}
	}
	if !e.Exists("people", "nm0000134", "photo.jpg") || !e.Exists("people", "nm0000134", "img", "photo-200.jpg") ||
		!e.Exists("companies", "tmdb-508", "logo.png") || !e.Exists("companies", "tmdb-508", "img", "logo-200.png") ||
		!e.Exists("companies", "tmdb-174", "meta.json") {
		t.Error("people or company files missing")
	}
	// raw/ is empty of the source; work/ holds no job; both went to the trash.
	if e.Exists("raw", "Heat (1995)", heatRelease+".mkv") || e.Exists("raw", "Heat (1995)", heatRelease+".en.srt") {
		t.Error("source still in raw/")
	}
	if jobs, _ := os.ReadDir(e.Path("work")); len(jobs) != 0 {
		t.Errorf("work/: %v", jobs)
	}
	// Nothing left to ingest in its folder: the rest (the sample) went to the trash with it.
	if e.Exists("raw", "Heat (1995)") {
		t.Error("Heat's folder is still in raw/")
	}
	if got, _ := filepath.Glob(e.Path("trash", "*", "raw", "Heat (1995)", "Sample", "heat-sample.mkv")); len(got) != 1 {
		t.Error("the sample is not in the trash")
	}

	// state.db has the suggested subtitles.
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := st.SubtitleChoices(ctx, "tt0113277")
	st.Close()
	if err != nil || len(choices) != 2 {
		t.Fatalf("choices %+v, %v", choices, err)
	}
	for _, c := range choices {
		if c.Confirmed || c.Scope != state.ScopeVideo {
			t.Errorf("choice %+v", c)
		}
	}

	// build and check.
	r := e.Run("build")
	if r.Code != 0 || !strings.Contains(r.Stdout, "1 movies, 0 series (0 episodes), 3 people, 2 companies") {
		t.Fatalf("build: %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	cat, err := catalogsqlite.Open(ctx, e.Path("db", "catalog.db"), catalogsqlite.Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	title, err := cat.Title(ctx, "tt0113277")
	hits, _ := cat.Search(ctx, "de nir", 5)
	cat.Close()
	if err != nil || title.Title != "Heat" || len(title.Videos) != 1 || len(title.Videos[0].Subtitles) != 2 ||
		title.Folder != "library/movies/heat-1995-tt0113277" || len(title.Credits) != 5 {
		t.Errorf("catalog title %+v, %v", title, err)
	}
	if len(hits) != 1 || hits[0].Kind != catalog.HitPerson {
		t.Errorf("search: %+v", hits)
	}
	if r := e.Run("check"); r.Code != 0 {
		t.Errorf("check: %d\n%s", r.Code, r.Stdout)
	}

	// Everything again: nothing to do, nothing changes.
	before := snapshot(t, e.Root)
	for _, s := range steps {
		out := e.step(0, s...)
		for _, res := range out.Results {
			if res.Status == "done" {
				t.Errorf("%s did something on the rerun: %+v", strings.Join(s, " "), res)
			}
		}
	}
	if after := snapshot(t, e.Root); !slices.Equal(before, after) {
		t.Errorf("the rerun changed files:\n%s", diffLists(before, after))
	}

	// The encode: AV1 in video.mp4, the source deleted (not trashed), the rest kept.
	if q := e.Run("queue", "--ids"); q.Stdout != "tt0113277\n" {
		t.Fatalf("queue: %q", q.Stdout)
	}
	enc := only(t, e.step(0, "encode", "tt0113277"), "done")
	if !strings.Contains(enc.Message, "encoded") {
		t.Errorf("encode: %+v", enc)
	}
	m, err = meta.LoadAs[*meta.Movie](filepath.Join(dir, "meta.json"))
	if err != nil || m.Video.File != "video.mp4" || m.Video.Probe.Video.Codec != "av1" || m.Video.Probe.Container != "mp4" ||
		len(m.Video.Subtitles) != 2 || m.Video.Source.OSHash == "" {
		t.Errorf("meta.json after the encode: %+v %v", m.Video, err)
	}
	if e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") || !e.Exists("library", "movies", "heat-1995-tt0113277", "video.mp4") {
		t.Error("after the encode the folder does not hold just video.mp4")
	}
	if trashed, _ := filepath.Glob(e.Path("trash", "*", "library", "movies", "*", "video.mkv")); len(trashed) != 0 {
		t.Errorf("the source went to the trash: %v", trashed)
	}
	if q := e.Run("queue", "--ids"); q.Code != 0 || q.Stdout != "" {
		t.Errorf("queue after the encode: %q", q.Stdout)
	}
	if again := only(t, e.step(0, "encode", "tt0113277"), "done"); again.Message != "already meets the media spec" {
		t.Errorf("encode again: %+v", again)
	}
}

// snapshot lists every file under the library, people and companies with
// its size and time, to see whether anything changed.
func snapshot(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, top := range []string{"library", "people", "companies", "raw", "work"} {
		_ = filepath.Walk(filepath.Join(root, top), func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if fi.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel+" "+fi.ModTime().String())
			return nil
		})
	}
	slices.Sort(out)
	return out
}

func diffLists(a, b []string) string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, "- "+x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			out = append(out, "+ "+x)
		}
	}
	return strings.Join(out, "\n")
}

// runSteps runs every step after scan, up to and including last, on all jobs.
func (e *env) runSteps(last string) {
	e.t.Helper()
	for _, s := range [][]string{
		{"identify"}, {"probe"}, {"encode"}, {"meta"}, {"people"}, {"images"},
		{"subs", "fetch"}, {"subs", "convert"}, {"subs", "pick"}, {"place"},
	} {
		e.step(0, s...)
		if strings.Join(s, " ") == last {
			return
		}
	}
}

func TestEpisodePipeline(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	only(t, e.step(0, "scan"), "done")
	r := only(t, e.step(0, "identify"), "done")
	if !strings.Contains(r.Message, "Breaking Bad S01E04 tt0903747-s01e04") {
		t.Errorf("identify: %s", r.Message)
	}
	e.runSteps("place")

	series := e.Path("library", "series", "breaking-bad-2008-tt0903747")
	s, err := meta.LoadAs[*meta.Series](filepath.Join(series, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	ep, err := meta.LoadAs[*meta.Episode](filepath.Join(series, "s01", "e04", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Text["en"].Title != "Breaking Bad" || s.Poster != "poster.jpg" || ep.ID != "tt0903747-s01e04" ||
		ep.IDs.IMDb != "tt1054726" || ep.Text["en"].Title != "Cancer Man" || ep.Still != "still.jpg" {
		t.Errorf("series %+v\nepisode %+v", s.TitleInfo, ep)
	}
	// Embedded English (tagged) and Hebrew (untagged, its language
	// detected): the release covers both languages, so nothing is downloaded.
	var subs []string
	for _, x := range ep.Video.Subtitles {
		subs = append(subs, x.File)
	}
	slices.Sort(subs)
	if !slices.Equal(subs, []string{"subs/en.embedded-0.vtt", "subs/he.embedded-1.vtt"}) {
		t.Errorf("subtitles %v", subs)
	}
	// Vince Gilligan has no IMDb id: he gets a stable ok- id.
	var gilligan string
	for _, c := range s.Credits {
		if c.Name == "Vince Gilligan" {
			gilligan = c.Person
		}
	}
	if !strings.HasPrefix(gilligan, "ok-") || !e.Exists("people", gilligan, "meta.json") {
		t.Errorf("Vince Gilligan: %q", gilligan)
	}
	if r := e.Run("build"); r.Code != 0 || !strings.Contains(r.Stdout, "0 movies, 1 series (1 episodes)") {
		t.Errorf("build: %s%s", r.Stdout, r.Stderr)
	}
}

func TestUnclearMatch(t *testing.T) {
	e := newEnv(t)
	// No year: the fake TMDB has two films called Heat.
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv")
	only(t, e.step(0, "scan"), "done")

	// Nobody to ask: the job waits for a person, exit 2.
	r := only(t, e.step(2, "identify"), "needs-human")
	if !strings.Contains(r.Message, "Heat (1995) and Heat (1986) fit about equally") {
		t.Errorf("identify: %s", r.Message)
	}
	// The next steps leave it alone.
	if out := e.step(0, "probe"); len(out.Results) != 0 {
		t.Errorf("probe ran on a waiting job: %+v", out.Results)
	}

	// A person answers 1: the first listed, Heat (1995), the more popular.
	a := e.Answer("1\n", "identify", "--json")
	if a.Code != 0 || !strings.Contains(a.Stderr, "Which title is raw/Heat.mkv?") || !strings.Contains(a.Stderr, "1) Heat (1995), movie") {
		t.Fatalf("answered identify: %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
	if !strings.Contains(a.Stdout, "Heat (1995) tt0113277 (human, a person chose it)") {
		t.Errorf("identify: %s", a.Stdout)
	}
}

func TestUnclearMatchAnswers(t *testing.T) {
	tests := []struct {
		name, answer, want string
		code               int
	}{
		{"an IMDb id", "tt0113277\n", "Heat (1995) tt0113277 (human", 0},
		{"an IMDb link", "https://www.imdb.com/title/tt0113277/\n", "Heat (1995) tt0113277 (human", 0},
		{"a sentence with the link", "its https://www.imdb.com/title/tt0113277/?ref_=fn_al_tt_1\n", "Heat (1995) tt0113277 (human", 0},
		{"not on IMDb", "n\n", "Heat (0) ok-", 0},
		{"skip", "s\n", "skipped", 2},
		{"nonsense then an answer", "x\n9\n1\n", "Heat (1995) tt0113277", 0},
		{"end of input", "", "no answer", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv")
			only(t, e.step(0, "scan"), "done")
			a := e.Answer(tt.answer, "identify", "--json")
			if a.Code != tt.code || !strings.Contains(a.Stdout, tt.want) {
				t.Errorf("exit %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
			}
		})
	}
}

func TestUnusableSourceGoesToFailed(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.Truncated), "Heat (1995)/Heat.1995.1080p.mkv")
	only(t, e.step(0, "scan"), "done")
	only(t, e.step(0, "identify"), "done")
	r := only(t, e.step(1, "probe"), "failed")
	if !strings.Contains(r.Message, "the file is cut short") || !strings.Contains(r.Message, "moved to failed/") {
		t.Errorf("probe: %s", r.Message)
	}
	reason, err := os.ReadFile(e.Path("failed", r.Item, "reason.txt"))
	if err != nil || !strings.Contains(string(reason), "probe: the file is cut short") {
		t.Errorf("reason.txt: %s %v", reason, err)
	}
	// The source goes with the job, its folder whole: raw/ is left empty,
	// and scanning again finds nothing.
	if e.Exists("raw", "Heat (1995)") || !e.Exists("failed", r.Item, "raw", "Heat (1995)", "Heat.1995.1080p.mkv") {
		t.Error("the source did not go to failed/ with the job")
	}
	if out := e.step(0, "scan"); len(out.Results) != 0 {
		t.Errorf("rescan: %+v", out.Results)
	}
	// A source left in raw/ (a stop right after failing, or a job failed
	// by an older openkino) is moved by the next scan, not scanned again.
	if err := os.MkdirAll(e.Path("raw", "Heat (1995)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(e.Path("failed", r.Item, "raw", "Heat (1995)", "Heat.1995.1080p.mkv"), e.Path("raw", "Heat (1995)", "Heat.1995.1080p.mkv")); err != nil {
		t.Fatal(err)
	}
	if s := only(t, e.step(0, "scan"), "done"); !strings.Contains(s.Message, "moved out of raw/ to failed/"+r.Item) {
		t.Errorf("rescan with the source back: %+v", s)
	}
	if e.Exists("raw", "Heat (1995)") || !e.Exists("failed", r.Item, "raw", "Heat (1995)", "Heat.1995.1080p.mkv") {
		t.Error("the sweep did not move the source to failed/")
	}
	if c := e.Run("check"); c.Code != 1 || !strings.Contains(c.Stdout, "failed: see reason.txt") {
		t.Errorf("check: %s", c.Stdout)
	}
}

func TestDuplicate(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")

	// The same film again, another release.
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Heat.1995.2160p.WEB-DL/Heat.1995.2160p.WEB-DL.mkv")
	only(t, e.step(0, "scan"), "done")
	r := only(t, e.step(2, "identify"), "needs-human")
	if !strings.Contains(r.Message, "tt0113277 is in the library at library/movies/heat-1995-tt0113277") {
		t.Errorf("identify: %s", r.Message)
	}

	// Asked side by side, keep the old one: the new source goes to the trash.
	a := e.Answer("k\n", "identify", "--json")
	if a.Code != 0 || !strings.Contains(a.Stderr, "in the library: 320x180 h264 sdr") || !strings.Contains(a.Stderr, "this file:      320x180 av1 sdr") {
		t.Fatalf("keep: %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
	if e.Exists("raw", "Heat.1995.2160p.WEB-DL", "Heat.1995.2160p.WEB-DL.mkv") {
		t.Error("the dropped source is still in raw/")
	}
	if jobs, _ := os.ReadDir(e.Path("work")); len(jobs) != 0 {
		t.Errorf("work/: %v", jobs)
	}

	// Again, and replace: the new one takes the folder, the old goes to the trash.
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Heat.1995.2160p.WEB-DL/Heat.1995.2160p.WEB-DL.mkv")
	e.step(0, "scan")
	if a := e.Answer("r\n", "identify", "--json"); a.Code != 0 || !strings.Contains(a.Stdout, "replacing the library's copy") {
		t.Fatalf("replace: %d\n%s\n%s", a.Code, a.Stdout, a.Stderr)
	}
	e.runSteps("place")
	m, err := meta.LoadAs[*meta.Movie](e.Path("library", "movies", "heat-1995-tt0113277", "meta.json"))
	if err != nil || m.Video.Source.ReleaseName != "Heat.1995.2160p.WEB-DL" {
		t.Errorf("library copy: %+v %v", m, err)
	}
	trashed, _ := filepath.Glob(e.Path("trash", "*", "library", "movies", "heat-1995-tt0113277", "meta.json"))
	if len(trashed) != 1 {
		t.Errorf("old copy not in the trash: %v", trashed)
	}
}

// quotaEnv has Heat in the library with its two subtitle languages
// queued: the day's only download was used before it came.
func quotaEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.WriteConfig(strings.Replace(e.Config(), "daily_limit: 20", "daily_limit: 1", 1))
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ReserveDownload(ctx, "user1", 1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	st.Close()
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/"+heatRelease+".mkv")
	e.step(0, "scan")
	e.runSteps("place")
	return e
}

func TestSubtitleQuotaQueuesRequests(t *testing.T) {
	// No daily downloads left: the job still goes in, subtitles pending.
	e := quotaEnv(t)
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	reqs, err := st.SubtitleRequests(ctx, state.RequestQueued)
	st.Close()
	if err != nil || len(reqs) != 2 || reqs[0].VideoID != "tt0113277" {
		t.Fatalf("requests %+v, %v", reqs, err)
	}
	c := e.Run("check")
	if !strings.Contains(c.Stdout, "no he subtitles yet (a search is queued)") {
		t.Errorf("check: %s", c.Stdout)
	}

	// The queue is listed, jobs points at subs.sh, and subs.sh runs it once
	// the quota is back.
	if r := e.Run("subs", "requests", "--list"); !strings.Contains(r.Stdout, "tt0113277") || !strings.Contains(r.Stdout, "2 subtitle search(es) queued") {
		t.Errorf("subs requests --list:\n%s%s", r.Stdout, r.Stderr)
	}
	if r := e.Run("jobs"); !strings.Contains(r.Stdout, "2 subtitle search(es) wait for the quota: ./subs.sh --list, ./subs.sh") {
		t.Errorf("jobs:\n%s", r.Stdout)
	}
	e.installBinary()
	e.WriteConfig(strings.Replace(e.Config(), "daily_limit: 1", "daily_limit: 20", 1))
	if r := runScript(t, e.Root, "subs.sh", ""); r.Code != 0 || !strings.Contains(r.Stdout, "done        tt0113277 he") {
		t.Fatalf("subs.sh: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if r := runScript(t, e.Root, "subs.sh", "", "--list"); !strings.Contains(r.Stdout, "no subtitle searches queued") {
		t.Errorf("subs.sh --list after:\n%s%s", r.Stdout, r.Stderr)
	}
}

func TestSubsExport(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	file := "subs/he.opensubtitles-102.vtt"
	if err := st.SetSyncMap(ctx, "tt0113277", file, []state.Anchor{{At: 0, Offset: 1_500_000_000, Mode: state.Hold}}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	r := only(t, e.step(0, "subs", "export", "tt0113277"), "done")
	if r.Message != "exported "+file {
		t.Errorf("export: %s", r.Message)
	}
	vtt, _ := os.ReadFile(e.Path("library", "movies", "heat-1995-tt0113277", file))
	if !strings.Contains(string(vtt), "00:00:01.700 --> 00:00:02.400") {
		t.Errorf("not shifted by 1.5 s:\n%s", vtt)
	}
	// The map is cleared: exporting again does nothing.
	if r := only(t, e.step(0, "subs", "export", "tt0113277"), "done"); r.Message != "no sync map to export" {
		t.Errorf("second export: %s", r.Message)
	}
	if r := e.Run("subs", "export", "tt9999999"); r.Code != 1 {
		t.Errorf("unknown video: %d", r.Code)
	}
}

func TestCheckFindsProblems(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	dir := e.Path("library", "movies", "heat-1995-tt0113277")
	if err := os.Remove(filepath.Join(dir, "poster.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.Path("library", "movies", "stray-folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := e.Run("check")
	for _, want := range []string{
		"library/movies/heat-1995-tt0113277: poster.jpg is listed in meta.json but missing",
		"library/movies/stray-folder: no meta.json",
	} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("check lacks %q:\n%s", want, r.Stdout)
		}
	}
	if r.Code != 1 {
		t.Errorf("exit %d", r.Code)
	}
}

func TestStepOrder(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	r := only(t, e.step(0, "scan"), "done")
	// Named explicitly, a step whose earlier steps are not done says so.
	if f := only(t, e.step(1, "meta", r.Item), "failed"); f.Message != "run identify first" {
		t.Errorf("meta: %+v", f)
	}
	if f := only(t, e.step(1, "meta", "no-such-job"), "failed"); !strings.Contains(f.Message, "no job") {
		t.Errorf("meta: %+v", f)
	}
}

// TestIngestScript runs ingest.sh as the admin would: raw/ in, library/
// and catalog.db out; then again, and nothing changes.
func TestIngestScript(t *testing.T) {
	e := newEnv(t)
	e.TMDB.AllowUnmatched() // an unknown title gets TMDB's 404
	e.installBinary()
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.AddRaw(testkit.Media(t, testkit.AV1AAC), "Unknown.Thing.2001.mkv")

	r := e.script("")
	if r.Code != 0 {
		t.Fatalf("ingest.sh: exit %d\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}
	for _, want := range []string{
		"== plan: scan raw/", "== plan: identify", "of 2: heat-1995-1080p-bluray-x264-amiable-", "== catalog",
		"added: 2", "library/movies/heat-1995-tt0113277", "library/series/breaking-bad-2008-tt0903747/s01/e04",
		"waiting for you: 1", "unknown-thing-2001-",
	} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("ingest.sh output lacks %q:\n%s", want, r.Stdout)
		}
	}
	if !strings.Contains(r.Stdout, "== job 1 of 2: ") || !strings.Contains(r.Stdout, "== job 2 of 2: ") {
		t.Errorf("ingest.sh does not count the jobs:\n%s", r.Stdout)
	}
	if strings.Contains(r.Stderr, " encode: 100% ") {
		t.Errorf("ingest.sh encoded a video:\n%s", r.Stderr)
	}
	ctx := context.Background()
	cat, err := catalogsqlite.Open(ctx, e.Path("db", "catalog.db"), catalogsqlite.Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err1 := cat.Title(ctx, "tt0113277")
	bb, err2 := cat.Title(ctx, "tt0903747")
	cat.Close()
	if err1 != nil || err2 != nil || len(bb.Episodes) != 1 {
		t.Errorf("catalog: %v %v %+v", err1, err2, bb.Episodes)
	}

	// Again: nothing to do, nothing changes. (A second later, so the
	// summary's "added since" does not count the first run's titles.)
	time.Sleep(time.Second)
	before := snapshot(t, e.Root)
	r = e.script("")
	if r.Code != 0 || !strings.Contains(r.Stdout, "added: 0") || !strings.Contains(r.Stdout, "waiting for you: 1") {
		t.Fatalf("second run: exit %d\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}
	if after := snapshot(t, e.Root); !slices.Equal(before, after) {
		t.Errorf("the second run changed files:\n%s", diffLists(before, after))
	}

	// On a terminal, the waiting job is asked about; "n": not on IMDb.
	r = e.script("n\n")
	if r.Code != 0 || !strings.Contains(r.Stderr, "Which title is raw/Unknown.Thing.2001.mkv?") || !strings.Contains(r.Stdout, "added: 1") {
		t.Fatalf("answered run: exit %d\n%s\n%s", r.Code, r.Stdout, r.Stderr)
	}
	if dirs, _ := filepath.Glob(e.Path("library", "movies", "unknown-thing-2001-ok-*")); len(dirs) != 1 {
		t.Errorf("the ok- title: %v", dirs)
	}
}

// encodeAll encodes every library video waiting for its encode, as
// encode.sh does.
func (e *env) encodeAll() {
	e.t.Helper()
	ids := strings.Fields(e.Run("queue", "--ids").Stdout)
	if len(ids) == 0 {
		return
	}
	for _, r := range e.step(0, append([]string{"encode"}, ids...)...).Results {
		if r.Status != "done" {
			e.t.Fatalf("encode %s: %+v", r.Item, r)
		}
	}
}

// installBinary puts openkino next to ingest.sh, as on a real drive.
func (e *env) installBinary() {
	e.t.Helper()
	testkit.Copy(e.t, bin, e.Path("openkino"))
	if err := os.Chmod(e.Path("openkino"), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

// script runs ingest.sh; a non-empty stdin is answered as on a terminal.
func (e *env) script(stdin string) result {
	e.t.Helper()
	return openkinoScript(e.t, e.Root, stdin)
}

func TestResolve(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat.mkv")
	id := only(t, e.step(0, "scan"), "done").Item
	only(t, e.step(2, "identify"), "needs-human")

	r := only(t, e.step(0, "resolve", id, "tt0113277"), "done")
	if !strings.Contains(r.Message, "Heat (1995) tt0113277 (human, set by hand with resolve)") {
		t.Errorf("resolve: %s", r.Message)
	}
	e.runSteps("place")
	if !e.Exists("library", "movies", "heat-1995-tt0113277", "video.mkv") {
		t.Error("the resolved job did not continue into the library")
	}
	if f := only(t, e.step(1, "resolve", "nope", "tt0113277"), "failed"); !strings.Contains(f.Message, "no job") {
		t.Errorf("resolve unknown: %s", f.Message)
	}
}

func TestResolveFailedJob(t *testing.T) {
	e := newEnv(t)
	e.TMDB.AllowUnmatched()
	// Identified wrongly by its hint, and the source is cut short: probe sends it to failed/.
	e.AddRaw(testkit.Media(t, testkit.Truncated), "Heat (1995)/Heat.1995.mkv")
	id := only(t, e.step(0, "scan"), "done").Item
	e.step(0, "identify")
	only(t, e.step(1, "probe"), "failed")
	if !e.Exists("failed", id, "reason.txt") {
		t.Fatal("not in failed/")
	}
	// resolve brings it back to work/ with the person's match...
	r := only(t, e.step(0, "resolve", id, "none"), "done")
	if !strings.Contains(r.Message, "Heat (1995) ok-") || e.Exists("failed", id) || !e.Exists("work", id, "job.json") {
		t.Errorf("resolve: %s", r.Message)
	}
	// ...but the file is still broken: back to failed/.
	only(t, e.step(1, "probe"), "failed")
}

func TestGC(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	ctx := context.Background()
	dir := e.Path("library", "movies", "heat-1995-tt0113277")

	// The title is old and a person confirmed the Hebrew subtitle... make a
	// second Hebrew candidate to be cleaned up.
	m, err := meta.LoadAs[*meta.Movie](filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.AddedAt = m.AddedAt.AddDate(0, 0, -60)
	extra := meta.Subtitle{File: "subs/he.opensubtitles-999.vtt", Language: "he", Source: "opensubtitles", SourceID: "999"}
	m.Video.Subtitles = append(m.Video.Subtitles, extra)
	if _, err := meta.Save(filepath.Join(dir, "meta.json"), m); err != nil {
		t.Fatal(err)
	}
	testkit.Copy(t, filepath.Join(dir, "subs", "he.opensubtitles-102.vtt"), filepath.Join(dir, extra.File))
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmSubtitle(ctx, state.SubtitleChoice{TargetID: "tt0113277", Scope: state.ScopeVideo, Language: "he", File: "subs/he.opensubtitles-102.vtt"}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// An orphan folder, a person nobody credits, an old temp file.
	if err := os.MkdirAll(e.Path("library", "movies", "stray"), 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.Copy(t, e.Path("people", "nm0000134", "meta.json"), e.Path("people", "nm9999999", "meta.json"))
	tmp := e.Path("library", "movies", "heat-1995-tt0113277", ".meta.json.123.tmp")
	if err := os.WriteFile(tmp, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := m.AddedAt
	if err := os.Chtimes(tmp, old, old); err != nil {
		t.Fatal(err)
	}

	// Dry run: listed, nothing changes.
	before := snapshot(t, e.Root)
	r := e.Run("gc", "--dry-run")
	for _, want := range []string{
		"trash               library/movies/heat-1995-tt0113277/subs/he.opensubtitles-999.vtt: an unchosen he candidate",
		"trash               library/movies/stray: a library folder without meta.json",
		"trash               people/nm9999999: no title credits this person",
		"trash               library/movies/heat-1995-tt0113277/.meta.json.123.tmp: a temporary file left over",
	} {
		if !strings.Contains(r.Stdout, want) {
			t.Errorf("gc --dry-run lacks %q:\n%s", want, r.Stdout)
		}
	}
	if after := snapshot(t, e.Root); !slices.Equal(before, after) {
		t.Errorf("dry run changed files:\n%s", diffLists(before, after))
	}
	if strings.Contains(r.Stdout, "remove empty folder library/series") || strings.Count(r.Stdout, "library/movies/stray") != 1 {
		t.Errorf("gc touches layout folders or lists twice:\n%s", r.Stdout)
	}

	if r := e.Run("gc"); r.Code != 0 {
		t.Fatalf("gc: %d %s %s", r.Code, r.Stdout, r.Stderr)
	}
	m, _ = meta.LoadAs[*meta.Movie](filepath.Join(dir, "meta.json"))
	for _, s := range m.Video.Subtitles {
		if s.File == extra.File {
			t.Error("the trashed candidate is still in meta.json")
		}
	}
	if e.Exists("library", "movies", "stray") || e.Exists("people", "nm9999999") || e.Exists("library", "movies", "heat-1995-tt0113277", "subs", "he.opensubtitles-999.vtt") {
		t.Error("gc left something")
	}
	if trash, _ := filepath.Glob(e.Path("trash", "*", "people", "nm9999999")); len(trash) != 1 {
		t.Errorf("not in the trash: %v", trash)
	}
	if r := e.Run("check"); r.Code != 0 {
		t.Errorf("check after gc: %s", r.Stdout)
	}

	// --purge keeps young trash; --purge --now empties it.
	e.Run("gc", "--purge")
	if trash, _ := os.ReadDir(e.Path("trash")); len(trash) == 0 {
		t.Error("--purge deleted today's trash")
	}
	if r := e.Run("gc", "--purge", "--now"); r.Code != 0 {
		t.Fatal(r.Stderr)
	}
	if trash, _ := os.ReadDir(e.Path("trash")); len(trash) != 0 {
		t.Errorf("trash after --purge --now: %v", trash)
	}
	if r := e.Run("gc", "--now"); r.Code != 1 {
		t.Errorf("--now alone: %d", r.Code)
	}
}

// subtitleSearches counts the searches the fake OpenSubtitles was asked.
func subtitleSearches(e *env) int {
	n := 0
	for _, r := range e.Subs.Requests() {
		if r.Path == "/api/v1/subtitles" {
			n++
		}
	}
	return n
}

// TestSubsRequestsStop: with no download left today, neither the ingest
// nor subs.sh searches at all (the searches stay queued); a search a
// Ctrl-C left "running" is queued again; and a run stops after five
// searches in a row the provider did not answer (throttling).
func TestSubsRequestsStop(t *testing.T) {
	e := quotaEnv(t) // Heat in, its he and en searches queued: the quota is used up
	if n := subtitleSearches(e); n != 0 {
		t.Errorf("the ingest searched %d times with no download left", n)
	}
	r := e.Run("subs", "requests")
	if !strings.Contains(r.Stdout, "2 searches") || !strings.Contains(r.Stdout, "stay queued: no downloads left today") || subtitleSearches(e) != 0 {
		t.Errorf("used up: %d searches\n%s%s", subtitleSearches(e), r.Stdout, r.Stderr)
	}

	// A search cut short long ago, left "running".
	db, err := sql.Open("sqlite", e.Path("db", "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Unix()
	if _, err := db.Exec(`UPDATE subtitle_requests SET status = 'running', updated_at = ? WHERE language = 'he'`, old); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// The quota is back, but OpenSubtitles throttles every search.
	e.WriteConfig(strings.Replace(e.Config(), "daily_limit: 20", "daily_limit: 50", 1))
	e.Subs.Handle(http.MethodGet, "/api/v1/subtitles", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"Throttle limit reached. Retry later."}`))
	})
	ctx := context.Background()
	st, err := statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"fr", "de", "es", "it", "nl"} { // 7 in all
		if _, err := st.AddSubtitleRequest(ctx, "tt0113277", l); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	r = e.Run("subs", "requests")
	if !strings.Contains(r.Stdout, "skipped     tt0113277 he") { // queued again, then tried
		t.Errorf("the cut-short search was not run again:\n%s", r.Stdout)
	}
	if !strings.Contains(r.Stdout, "2 searches") || !strings.Contains(r.Stdout, "did not answer 5 searches in a row") {
		t.Errorf("throttled run did not stop after 5:\n%s%s", r.Stdout, r.Stderr)
	}
	st, err = statesqlite.Open(ctx, e.Path("db", "state.db"), statesqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	queued, _ := st.SubtitleRequests(ctx, state.RequestQueued)
	running, _ := st.SubtitleRequests(ctx, state.RequestRunning)
	if len(queued) != 7 || len(running) != 0 {
		t.Errorf("%d queued, %d running, want 7 and 0", len(queued), len(running))
	}
}
