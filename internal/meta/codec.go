package meta

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// ErrTooNew means a file was written by a newer openkino.
var ErrTooNew = errors.New("written by a newer openkino")

// Error lists every problem found in a document.
type Error struct {
	File     string // "" when there is no file
	Problems []string
	err      error // ErrTooNew, for errors.Is
}

func (e *Error) Error() string {
	prefix := ""
	if e.File != "" {
		prefix = e.File + ": "
	}
	if len(e.Problems) == 1 {
		return prefix + e.Problems[0]
	}
	return fmt.Sprintf("%s%d problems:\n  - %s", prefix, len(e.Problems), strings.Join(e.Problems, "\n  - "))
}

func (e *Error) Unwrap() error { return e.err }

// Marshal validates d, sets its schema and kind, and encodes it the way
// every meta.json is written: two-space indent, fields in a fixed order, a
// trailing newline. The same document always gives the same bytes.
func Marshal(d Doc) ([]byte, error) {
	h := d.header()
	h.Schema, h.Kind = Version, d.kind()
	if err := Validate(d); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Unmarshal decodes and validates a document of any kind.
func Unmarshal(data []byte) (Doc, error) {
	var h struct {
		Schema any `json:"schema"`
		Kind   any `json:"kind"`
	}
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, &Error{Problems: []string{jsonProblem(data, err)}}
	}
	schema, ok := h.Schema.(float64)
	switch {
	case h.Schema == nil:
		return nil, problem("schema: missing")
	case !ok || schema != float64(int(schema)) || schema < 1:
		return nil, problem(fmt.Sprintf("schema: must be a version number, got %s", jsonText(h.Schema)))
	case schema > Version:
		return nil, &Error{
			Problems: []string{fmt.Sprintf("schema %d is %s (this one reads up to %d); upgrade openkino", int(schema), ErrTooNew, Version)},
			err:      ErrTooNew,
		}
	}
	kind, _ := h.Kind.(string)
	d := newDoc(kind)
	if d == nil {
		if h.Kind == nil {
			return nil, problem("kind: missing")
		}
		return nil, problem(fmt.Sprintf("kind: unknown kind %s", jsonText(h.Kind)))
	}
	// The first json.Unmarshal already refused anything after the document.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(d); err != nil {
		return nil, &Error{Problems: []string{jsonProblem(data, err)}}
	}
	if err := Validate(d); err != nil {
		return nil, err
	}
	return d, nil
}

// Load reads and validates a meta.json of any kind.
func Load(path string) (Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d, err := Unmarshal(data)
	if err != nil {
		return nil, withFile(err, path)
	}
	return d, nil
}

// LoadAs reads a meta.json that must be of the kind T (*Movie, *Series, …).
func LoadAs[T Doc](path string) (T, error) {
	var zero T
	d, err := Load(path)
	if err != nil {
		return zero, err
	}
	t, ok := d.(T)
	if !ok {
		want := reflect.New(reflect.TypeFor[T]().Elem()).Interface().(Doc).kind()
		return zero, &Error{File: path, Problems: []string{fmt.Sprintf("kind: want %q, got %q", want, d.kind())}}
	}
	return t, nil
}

// Save writes d to path atomically (a temporary file in the same directory,
// synced, then renamed over path). It reports whether anything changed: if
// the file already holds exactly these bytes it is left alone.
func Save(path string, d Doc) (bool, error) {
	data, err := Marshal(d)
	if err != nil {
		return false, withFile(err, path)
	}
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return false, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after the rename
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return false, err
	}
	return true, syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

func problem(p string) *Error { return &Error{Problems: []string{p}} }

func withFile(err error, path string) error {
	if e, ok := errors.AsType[*Error](err); ok {
		e.File = path
	}
	return err
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// jsonProblem turns an encoding/json error into a message without Go type
// names, with a line and column where there is an offset.
func jsonProblem(data []byte, err error) string {
	if e, ok := errors.AsType[*json.SyntaxError](err); ok {
		line, col := position(data, e.Offset)
		return fmt.Sprintf("line %d, column %d: not valid JSON: %s", line, col, strings.TrimPrefix(e.Error(), "json: "))
	}
	if e, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		field := e.Field
		if field == "" {
			field = "document"
		}
		return fmt.Sprintf("%s: must be %s, got %s", field, jsonKind(e.Type), e.Value)
	}
	if e, ok := errors.AsType[*time.ParseError](err); ok {
		return fmt.Sprintf("times must be RFC 3339 like 2026-11-23T10:00:00Z, got %s", jsonText(e.Value))
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return "not valid JSON: unexpected end of file"
	}
	return strings.TrimPrefix(err.Error(), "json: ")
}

func jsonKind(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "a whole number"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Slice, reflect.Array:
		return "a list"
	case reflect.Struct:
		if t.String() == "time.Time" {
			return "a time (RFC 3339)"
		}
		return "an object"
	case reflect.Map, reflect.Pointer:
		return "an object"
	}
	return t.Kind().String()
}

// position returns the line and column of the byte at offset-1, which is
// where encoding/json reports a syntax error.
func position(data []byte, offset int64) (line, col int) {
	i := int(min(max(offset-1, 0), int64(len(data))))
	before := data[:i]
	line = bytes.Count(before, []byte("\n")) + 1
	col = i - bytes.LastIndexByte(before, '\n')
	return line, col
}
