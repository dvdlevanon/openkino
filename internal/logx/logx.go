// Package logx is openkino's log format: one line per record, in columns,
//
//	2026-11-25 14:03:07.123 INFO  http     GET /api/home status=200 took=12ms size=3.4KB
//
// time, level (colored on a terminal), component (the "component"
// attribute, set with Component), the message, then the other attributes
// as key=value. It is a log/slog handler, so callers use slog as usual.
package logx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ComponentKey is the attribute that fills the component column.
const ComponentKey = "component"

// Component returns log with its component column set to name.
func Component(log *slog.Logger, name string) *slog.Logger {
	return log.With(ComponentKey, name)
}

// Options shape a Handler.
type Options struct {
	Level slog.Leveler // nil: info
	Color bool         // colored levels (a terminal)
}

// Handler writes records in openkino's column format.
type Handler struct {
	opts      Options
	mu        *sync.Mutex
	w         io.Writer
	component string
	attrs     []byte // preformatted " key=value" pairs from WithAttrs
	group     string // key prefix from WithGroup ("a.b.")
}

// NewHandler makes a Handler writing to w.
func NewHandler(w io.Writer, opts Options) *Handler {
	if opts.Level == nil {
		opts.Level = slog.LevelInfo
	}
	return &Handler{opts: opts, mu: &sync.Mutex{}, w: w}
}

// New is a logger writing to w; color when w is a terminal and NO_COLOR is
// not set.
func New(w io.Writer, level slog.Leveler) *slog.Logger {
	return slog.New(NewHandler(w, Options{Level: level, Color: IsTerminal(w) && os.Getenv("NO_COLOR") == ""}))
}

// IsTerminal reports whether w is a terminal.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// ParseLevel reads debug, info, warn or error ("" and anything else: def).
func ParseLevel(s string, def slog.Level) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return def
}

// Enabled implements slog.Handler.
func (h *Handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.opts.Level.Level() }

// WithAttrs implements slog.Handler.
func (h *Handler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.attrs = bytes.Clone(h.attrs)
	for _, a := range as {
		if a.Key == ComponentKey && h.group == "" {
			c.component = a.Value.String()
			continue
		}
		c.attrs = appendAttr(c.attrs, h.group, a)
	}
	return &c
}

// WithGroup implements slog.Handler.
func (h *Handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.group = h.group + name + "."
	return &c
}

const (
	timeFormat     = "2006-01-02 15:04:05.000"
	componentWidth = 8
)

// Handle implements slog.Handler.
func (h *Handler) Handle(_ context.Context, r slog.Record) error {
	b := make([]byte, 0, 256)
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	b = t.AppendFormat(b, timeFormat)
	b = append(b, ' ')
	b = h.appendLevel(b, r.Level)
	b = append(b, ' ')

	component := h.component
	var rest []byte
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == ComponentKey && h.group == "" {
			component = a.Value.String()
			return true
		}
		rest = appendAttr(rest, h.group, a)
		return true
	})
	if component == "" {
		component = "-"
	}
	b = h.paint(b, dim, fmt.Sprintf("%-*s", componentWidth, component))
	b = append(b, ' ')
	b = append(b, oneLine(r.Message)...)
	b = append(b, h.attrs...)
	b = append(b, rest...)
	b = append(b, '\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(b)
	return err
}

const (
	reset  = "\x1b[0m"
	dim    = "\x1b[2m"
	gray   = "\x1b[90m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	red    = "\x1b[1;31m"
)

func (h *Handler) appendLevel(b []byte, l slog.Level) []byte {
	name, color := "INFO ", green
	switch {
	case l >= slog.LevelError:
		name, color = "ERROR", red
	case l >= slog.LevelWarn:
		name, color = "WARN ", yellow
	case l < slog.LevelInfo:
		name, color = "DEBUG", gray
	}
	return h.paint(b, color, name)
}

func (h *Handler) paint(b []byte, color, s string) []byte {
	if !h.opts.Color {
		return append(b, s...)
	}
	b = append(b, color...)
	b = append(b, s...)
	return append(b, reset...)
}

func appendAttr(b []byte, group string, a slog.Attr) []byte {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return b
	}
	if a.Value.Kind() == slog.KindGroup {
		prefix := group
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, g := range a.Value.Group() {
			b = appendAttr(b, prefix, g)
		}
		return b
	}
	b = append(b, ' ')
	b = append(b, group...)
	b = append(b, a.Key...)
	b = append(b, '=')
	return append(b, formatValue(a.Value)...)
}

func formatValue(v slog.Value) string {
	var s string
	switch v.Kind() {
	case slog.KindDuration:
		s = Duration(v.Duration())
	case slog.KindTime:
		s = v.Time().Format(timeFormat)
	default:
		s = v.String()
	}
	if needsQuote(s) {
		return strconv.Quote(s)
	}
	return s
}

func needsQuote(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '"' || r == '=' || !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}

// oneLine keeps a message on its line.
func oneLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

// Duration rounds d for reading: 850µs, 12ms, 1.4s, 2m3s.
func Duration(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return d.Round(time.Microsecond).String()
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

// Size formats a byte count: 512B, 3.4KB, 12.0MB, 1.2GB.
func Size(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + "B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%cB", float64(n)/float64(div), "KMGTP"[exp])
}
