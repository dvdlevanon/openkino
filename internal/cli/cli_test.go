package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(context.Background(), &IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Getwd:  func() (string, error) { return t.TempDir(), nil },
	}, args)
	return code, out.String(), errb.String()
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
