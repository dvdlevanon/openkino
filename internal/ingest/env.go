// Package ingest is the work behind the admin subcommands: one function per
// step of turning raw/ into library/, plus build, check and gc. The CLI is
// a thin layer over it, and the server reuses its subtitle steps for
// "find more", so both edit the library the same way.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dvdlevanon/openkino/internal/config"
	"github.com/dvdlevanon/openkino/internal/layout"
	"github.com/dvdlevanon/openkino/internal/logx"
	"github.com/dvdlevanon/openkino/internal/provider"
	"github.com/dvdlevanon/openkino/internal/store/blob/local"
	"github.com/dvdlevanon/openkino/internal/store/state"
	statesqlite "github.com/dvdlevanon/openkino/internal/store/state/sqlite"
	"github.com/dvdlevanon/openkino/internal/tool/encode"
	"github.com/dvdlevanon/openkino/internal/tool/probe"
)

// Errors steps return to say what should happen to a job.
var (
	// ErrNeedsHuman: a question only a person can answer (an unclear match
	// with nobody to ask). The job waits in work/; exit code 2.
	ErrNeedsHuman = errors.New("needs a human")
	// ErrFatal: the job cannot go on as it is (a Dolby Vision 5 source, a
	// broken file). It moves to failed/ with reason.txt; resolve or a new
	// source fixes it.
	ErrFatal = errors.New("cannot continue")
)

// Asker asks a person a question on the terminal.
type Asker interface {
	// Ask shows lines, then prompt, and returns the trimmed answer; it
	// gives up with ctx's error when ctx is done (Ctrl-C).
	Ask(ctx context.Context, lines []string, prompt string) (string, error)
}

// Env is everything the steps share.
type Env struct {
	L        layout.Layout
	Cfg      *config.Config
	Registry *provider.Registry
	Log      *slog.Logger
	HTTP     *http.Client
	// Ask is nil when nobody can answer (not a terminal).
	Ask    Asker
	Now    func() time.Time
	Prober probe.Prober
	// OnProgress, if set, hears a long step's progress as it happens (the
	// CLI draws it).
	OnProgress func(jobID string, p StepProgress)

	blob *local.Store
	// partsWaiting are the parts of films in raw/ still waiting for their
	// other parts (see joinParts): scan makes no job of them.
	partsWaiting map[string]bool
	metas        metaCache // meta.json files read for the encode queue

	mu        sync.Mutex
	state     *statesqlite.Store
	providers map[string]*provider.Set // by capability
	people    map[int64]string         // TMDB person id → openkino person id, from people/
}

// NewEnv makes an Env for a root and its config.
func NewEnv(l layout.Layout, cfg *config.Config, reg *provider.Registry, log *slog.Logger) (*Env, error) {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	blob, err := local.New(l.Root, local.Options{})
	if err != nil {
		return nil, err
	}
	return &Env{
		L: l, Cfg: cfg, Registry: reg, Log: log,
		HTTP: &http.Client{Timeout: 60 * time.Second, Transport: logx.Transport(nil, logx.Component(log, "outbound"))},
		Now:  func() time.Time { return time.Now().UTC().Truncate(time.Second) },
		blob: blob, providers: map[string]*provider.Set{},
	}, nil
}

// DBLog is the logger for the databases (slow queries, migrations).
func (e *Env) DBLog() *slog.Logger { return logx.Component(e.Log, "db") }

// Close closes what the Env opened.
func (e *Env) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != nil {
		err := e.state.Close()
		e.state = nil
		return err
	}
	return nil
}

// State opens state.db on first use.
func (e *Env) State(ctx context.Context) (state.Store, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stateLocked(ctx)
}

func (e *Env) stateLocked(ctx context.Context) (*statesqlite.Store, error) {
	if e.state == nil {
		start := time.Now()
		st, err := statesqlite.Open(ctx, e.L.StateDB(), statesqlite.Options{Log: e.DBLog()})
		if err != nil {
			return nil, err
		}
		e.DBLog().Info("state.db open", "path", e.L.StateDB(), "took", time.Since(start))
		e.state = st
	}
	return e.state, nil
}

// Providers builds the providers of one capability on first use, so a
// missing subtitle account never stops the metadata steps.
func (e *Env) Providers(ctx context.Context, capability string) (*provider.Set, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s, ok := e.providers[capability]; ok {
		return s, nil
	}
	var usage state.AccountUsage
	if capability == provider.CapSubtitles {
		st, err := e.stateLocked(ctx)
		if err != nil {
			return nil, err
		}
		usage = st
	}
	set, err := e.Registry.Build(map[string][]string{capability: e.Cfg.Providers[capability]},
		func(name string) provider.Deps {
			return provider.Deps{Settings: e.Cfg.ProviderSettingsFor(name), HTTP: e.HTTP, Usage: usage, Logger: logx.Component(e.Log, "provider")}
		}, logx.Component(e.Log, "provider"))
	if err != nil {
		// Not set up (no key, no account): the same as none configured.
		return nil, fmt.Errorf("%s providers: %w: %w", capability, err, provider.ErrNoProviders)
	}
	e.providers[capability] = set
	return set, nil
}

// Encoder is the encoder with the configured settings.
func (e *Env) Encoder() encode.Encoder {
	return encode.Encoder{
		Options:  encode.Options{CRF: e.Cfg.Encode.CRF, Preset: e.Cfg.Encode.Preset},
		Progress: progressLogger(e.Log),
	}
}

func progressLogger(log *slog.Logger) func(encode.Progress) {
	last := -1
	return func(p encode.Progress) {
		if p.Total <= 0 {
			return
		}
		pct := int(p.Done * 100 / p.Total)
		if pct/10 != last/10 {
			last = pct
			log.Info("encoding", "done", fmt.Sprintf("%d%%", pct))
		}
	}
}

// Outcome is what a step did to one item.
type Outcome struct {
	Item    string `json:"item"` // job id or path
	Step    string `json:"step"`
	Status  string `json:"status"` // see the Status… constants
	Message string `json:"message,omitempty"`
}

// Outcome statuses.
const (
	StatusDone       = "done"
	StatusSkipped    = "skipped"
	StatusFailed     = "failed"
	StatusNeedsHuman = "needs-human"
)

// Results are the outcomes of one command.
type Results []Outcome

// Worst returns the most serious status: failed, then needs-human.
func (r Results) Worst() string {
	worst := StatusDone
	for _, o := range r {
		switch o.Status {
		case StatusFailed:
			return StatusFailed
		case StatusNeedsHuman:
			worst = StatusNeedsHuman
		}
	}
	return worst
}

// Count returns how many outcomes have each status.
func (r Results) Count() map[string]int {
	m := map[string]int{}
	for _, o := range r {
		m[o.Status]++
	}
	return m
}

// Summary is a one-line count: "2 done, 1 skipped".
func (r Results) Summary() string {
	c := r.Count()
	var parts []string
	for _, s := range []string{StatusDone, StatusSkipped, StatusNeedsHuman, StatusFailed} {
		if c[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c[s], s))
		}
	}
	if len(parts) == 0 {
		return "nothing to do"
	}
	return strings.Join(parts, ", ")
}
