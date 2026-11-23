package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runIn(t, t.TempDir(), args...)
}

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no args prints usage", args: nil, wantCode: ExitFailed, wantStderr: "usage: openkino"},
		{name: "help", args: []string{"help"}, wantCode: ExitOK, wantStderr: "version"},
		{name: "unknown command", args: []string{"nope"}, wantCode: ExitFailed, wantStderr: `unknown command "nope"`},
		{name: "version", args: []string{"version"}, wantCode: ExitOK, wantStdout: "openkino dev ("},
		{name: "version extra args", args: []string{"version", "x"}, wantCode: ExitFailed, wantStderr: "unexpected arguments"},
		{name: "version bad flag", args: []string{"version", "--nope"}, wantCode: ExitFailed, wantStderr: "flag provided but not defined"},
		{name: "version -h", args: []string{"version", "-h"}, wantCode: ExitOK, wantStderr: "-json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.args...)
			if code != tt.wantCode {
				t.Errorf("code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr)
			}
			if !strings.Contains(stdout, tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout, tt.wantStdout)
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.wantStderr)
			}
		})
	}
}

func TestVersionJSON(t *testing.T) {
	code, stdout, _ := run(t, "version", "--json")
	if code != ExitOK {
		t.Fatalf("code = %d", code)
	}
	var got struct {
		Version   string `json:"version"`
		GoVersion string `json:"go_version"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("bad JSON %q: %v", stdout, err)
	}
	if got.Version != "dev" || !strings.HasPrefix(got.GoVersion, "go") {
		t.Errorf("got %+v", got)
	}
}

func runIn(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(context.Background(), &IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Getwd:  func() (string, error) { return dir, nil },
	}, args)
	return code, out.String(), errb.String()
}

func TestConfigCommand(t *testing.T) {
	root := t.TempDir()
	cfg := "languages: {subtitles: [he, en]}\nprovider_settings: {tmdb: {api_key: s3cret}}\n"
	if err := os.WriteFile(filepath.Join(root, "openkino.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "raw")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runIn(t, sub, "config")
	if code != ExitOK || !strings.Contains(stdout, "root:       "+root) || !strings.Contains(stdout, "he, en (shown by default: he)") {
		t.Errorf("config: code %d\nstdout %s\nstderr %s", code, stdout, stderr)
	}

	code, stdout, _ = runIn(t, sub, "config", "--json")
	if code != ExitOK || strings.Contains(stdout, "s3cret") || !strings.Contains(stdout, `"api_key": "********"`) {
		t.Errorf("config --json: code %d\n%s", code, stdout)
	}

	code, _, stderr = runIn(t, t.TempDir(), "config")
	if code != ExitFailed || !strings.Contains(stderr, "openkino init") {
		t.Errorf("no root: code %d, stderr %s", code, stderr)
	}
}

func TestParseFlagsAnywhere(t *testing.T) {
	tests := []struct {
		args []string
		pos  []string
		json bool
	}{
		{[]string{"a", "--json", "b"}, []string{"a", "b"}, true},
		{[]string{"--json", "a"}, []string{"a"}, true},
		{[]string{"a"}, []string{"a"}, false},
		{[]string{"a", "--", "--json"}, []string{"a", "--json"}, false},
		{nil, nil, false},
	}
	for _, tt := range tests {
		fs, asJSON := newFlags(&IO{Stderr: io.Discard}, "x")
		pos, err := parse(fs, tt.args)
		if err != nil || !slices.Equal(pos, tt.pos) || *asJSON != tt.json {
			t.Errorf("parse(%q) = %q, json %v, %v", tt.args, pos, *asJSON, err)
		}
	}
	fs, _ := newFlags(&IO{Stderr: io.Discard}, "x")
	if _, err := parse(fs, []string{"a", "--nope"}); err == nil {
		t.Error("unknown flag accepted")
	}
}
