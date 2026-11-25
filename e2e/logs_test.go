package e2e

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// logLine is openkino's log format: time, level, component, message.
var logLine = regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3} (DEBUG|INFO |WARN |ERROR) \S+\s+\S`)

// TestServerLog: serve logs its start, step by step until ready, then
// every request with its URL as asked, status, time and size, all in one
// format; a request that fails says why.
func TestServerLog(t *testing.T) {
	e := newEnv(t)
	e.addHeat()
	e.step(0, "scan")
	e.runSteps("place")
	if r := e.Run("build"); r.Code != 0 {
		t.Fatal(r.Stderr)
	}
	s := e.serve()
	s.get("/api/profiles", 0, 200, nil)
	s.do("GET", "/api/titles?sort=year&kind=movie", 1, nil, nil)
	s.do("GET", "/api/home", 99, nil, nil)
	s.stop()
	log := s.log()
	for _, want := range []string{
		`INFO  server   starting openkino version=`,
		`INFO  config   config loaded root=`,
		`INFO  db       state.db open `,
		`INFO  server   listening addr=127.0.0.1:`,
		`INFO  catalog  catalog loaded titles=1 videos=1 `,
		`INFO  server   ready `,
		`INFO  http     GET /api/profiles status=200 took=`,
		`INFO  http     GET /api/titles?sort=year&kind=movie status=200 `,
		`WARN  http     GET /api/home status=400 `,
		`profile=99 err="no profile 99"`,
		`INFO  server   stopped up=`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in the log:\n%s", want, log)
		}
	}
	// The order of the start, and every line in the format.
	order := []string{"starting openkino", "config loaded", "state.db open", "listening", "catalog loaded", "ready"}
	last := -1
	for _, w := range order {
		i := strings.Index(log, w)
		if i < last {
			t.Errorf("%q came before what precedes it:\n%s", w, log)
		}
		last = i
	}
	for _, l := range strings.Split(strings.TrimSpace(log), "\n") {
		if !logLine.MatchString(l) && !strings.HasPrefix(l, "openkino: serving") {
			t.Errorf("not in the log format: %q", l)
		}
	}
}

// TestCommandLog: an admin command logs to stderr, warnings by default;
// with --verbose (or OPENKINO_LOG=info) every outside call with its URL,
// secrets taken out, and every job step with its time.
func TestCommandLog(t *testing.T) {
	e := newEnv(t)
	e.AddRaw(testkit.Media(t, testkit.H264AAC), "Heat (1995)/"+heatRelease+".mkv")
	e.step(0, "scan")
	r := e.Run("identify", "--verbose")
	if r.Code != 0 {
		t.Fatalf("identify: %d\n%s", r.Code, r.Stderr)
	}
	if !regexp.MustCompile(`INFO  outbound GET http://127\.0\.0\.1:\d+/3/search/movie\?api_key=REDACTED&\S*query=Heat\S* status=200 took=\S+ size=\S+`).MatchString(r.Stderr) {
		t.Errorf("no outside call in the log:\n%s", r.Stderr)
	}
	if !regexp.MustCompile(`INFO  ingest   identify done job=heat-1995-\S+ took=\S+ msg="Heat \(1995\) tt0113277`).MatchString(r.Stderr) {
		t.Errorf("no step in the log:\n%s", r.Stderr)
	}
	if strings.Contains(r.Stdout, "INFO") {
		t.Errorf("the log went to stdout, which scripts read:\n%s", r.Stdout)
	}
}
