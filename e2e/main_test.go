// Package e2e runs the real openkino binary end to end, fully offline.
//
// TestMain builds the binary once (CGO_ENABLED=0, like the release build) or
// uses $OPENKINO_BIN when set, e.g. by `make e2e`.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// bin is the path of the openkino binary under test.
var bin string

func TestMain(m *testing.M) {
	os.Exit(mainWithBinary(m))
}

func mainWithBinary(m *testing.M) int {
	if p := os.Getenv("OPENKINO_BIN"); p != "" {
		abs, err := filepath.Abs(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "e2e:", err)
			return 1
		}
		bin = abs
		return m.Run()
	}
	dir, err := os.MkdirTemp("", "openkino-e2e-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	bin = filepath.Join(dir, "openkino")
	build := exec.Command("go", "build", "-trimpath", "-o", bin, "../cmd/openkino")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: building openkino: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// offlineEnv sends any non-loopback HTTP request from the binary to a dead
// proxy, so a call that bypasses the fakes fails fast instead of reaching the
// internet. Go never proxies loopback addresses, so the fakes still work.
// `make check` additionally runs the suite in a namespace with no network.
var offlineEnv = []string{
	"HTTP_PROXY=http://127.0.0.1:9", "HTTPS_PROXY=http://127.0.0.1:9",
	"http_proxy=http://127.0.0.1:9", "https_proxy=http://127.0.0.1:9",
	"NO_PROXY=", "no_proxy=",
}

// result is the outcome of one openkino invocation.
type result struct {
	Code   int
	Stdout string
	Stderr string
}

// openkino runs the binary in dir with args and returns its result.
// It fails the test only if the process could not be run at all.
func openkino(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return openkinoWith(t, dir, "", false, args...)
}

// openkinoWith runs the binary with stdin; interactive makes it ask its
// questions there (OPENKINO_INTERACTIVE=1). Without it, it never asks.
func openkinoWith(t *testing.T, dir, stdin string, interactive bool, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), offlineEnv...)
	cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=0")
	if interactive {
		cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=1")
	}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running openkino %v: %v", args, err)
	}
	return result{Code: cmd.ProcessState.ExitCode(), Stdout: out.String(), Stderr: errb.String()}
}

// openkinoScript runs ingest.sh in root; a non-empty stdin is answered as
// on a terminal.
func openkinoScript(t *testing.T, root, stdin string) result {
	t.Helper()
	return runScript(t, root, "ingest.sh", stdin)
}

// runScript runs one of the root's scripts with args; a non-empty stdin is
// answered as on a terminal.
func runScript(t *testing.T, root, script, stdin string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(root, script)}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), offlineEnv...)
	cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=0")
	if stdin != "" {
		cmd.Env = append(cmd.Env, "OPENKINO_INTERACTIVE=1")
	}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", script, err)
	}
	return result{Code: cmd.ProcessState.ExitCode(), Stdout: out.String(), Stderr: errb.String()}
}
