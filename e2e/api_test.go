package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/dvdlevanon/openkino/internal/testkit"
)

// libraryEnv is a root with Heat and Breaking Bad S01E04 in the library,
// encoded, and catalog.db built, as ingest.sh and encode.sh leave it.
func libraryEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.addHeat()
	e.AddRaw(testkit.Media(t, testkit.EmbeddedSubs), "Breaking Bad/Season 01/Breaking.Bad.S01E04.720p.BluRay.x264-DEMAND.mkv")
	e.step(0, "scan")
	e.runSteps("place")
	e.encodeAll()
	if r := e.Run("build"); r.Code != 0 {
		t.Fatalf("build: %s%s", r.Stdout, r.Stderr)
	}
	return e
}

// server is a running "openkino serve".
type server struct {
	t      *testing.T
	URL    string
	cmd    *exec.Cmd
	mu     sync.Mutex
	stderr bytes.Buffer
	done   chan struct{}
}

// serve starts the server on a free loopback port and stops it at the end
// of the test.
func (e *env) serve() *server {
	e.t.Helper()
	cmd := exec.Command(bin, "serve", "--addr", "127.0.0.1:0", "--verbose")
	cmd.Dir = e.Root
	cmd.Env = append(os.Environ(), offlineEnv...)
	cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=0")
	pipe, err := cmd.StderrPipe()
	if err != nil {
		e.t.Fatal(err)
	}
	s := &server{t: e.t, cmd: cmd, done: make(chan struct{})}
	cmd.Stdout = lockedWriter{s} // the log, beside stderr
	if err := cmd.Start(); err != nil {
		e.t.Fatal(err)
	}
	addr := make(chan string, 1)
	go func() {
		defer close(s.done)
		sc := bufio.NewScanner(pipe)
		for sc.Scan() {
			line := sc.Text()
			s.mu.Lock()
			s.stderr.WriteString(line + "\n")
			s.mu.Unlock()
			if i := strings.Index(line, " on http://"); i >= 0 && strings.Contains(line, "serving") {
				addr <- line[i+len(" on "):]
			}
		}
	}()
	select {
	case s.URL = <-addr:
	case <-s.done:
		e.t.Fatalf("serve exited: %s", s.log())
	case <-time.After(20 * time.Second):
		e.t.Fatalf("serve did not start: %s", s.log())
	}
	e.t.Cleanup(s.stop)
	return s
}

// lockedWriter adds the server's stdout (its log) to what log returns.
type lockedWriter struct{ s *server }

func (w lockedWriter) Write(b []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	return w.s.stderr.Write(b)
}

// log is what the server wrote: its log (stdout) and stderr.
func (s *server) log() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stderr.String()
}

// stop ends the server with SIGTERM, as a service manager would.
func (s *server) stop() {
	if s.cmd.ProcessState != nil {
		return
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		_ = s.cmd.Process.Kill()
	}
	_ = s.cmd.Wait()
}

// do sends a request as a profile (0: none) with a JSON body (nil: none),
// decodes a JSON answer into out (nil: ignore; a *string takes the body
// as it is) and returns the status.
func (s *server) do(method, path string, profile int64, body, out any) int {
	s.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, s.URL+path, rd)
	if err != nil {
		s.t.Fatal(err)
	}
	if profile != 0 {
		req.Header.Set("X-Profile", fmt.Sprint(profile))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v\n%s", method, path, err, s.log())
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if text, ok := out.(*string); ok {
		*text = string(data)
	} else if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			s.t.Fatalf("%s %s: %d, bad JSON: %v\n%s", method, path, resp.StatusCode, err, data)
		}
	}
	return resp.StatusCode
}

// get is do("GET") that must answer want.
func (s *server) get(path string, profile int64, want int, out any) {
	s.t.Helper()
	if got := s.do(http.MethodGet, path, profile, nil, out); got != want {
		s.t.Fatalf("GET %s: %d, want %d", path, got, want)
	}
}

// guest is the profile the migration seeds.
const guest = 1

// apiError is the body of every error.
type apiError struct {
	Error string `json:"error"`
}
