// Package config loads and validates openkino.yaml and finds the drive root.
//
// The YAML library stays inside this package: callers see only plain Go types,
// and provider-specific settings are exposed as Settings, which a provider
// decodes into its own struct.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/dvdlevanon/openkino/internal/lang"
)

// FileName is the config file that marks the drive root.
const FileName = "openkino.yaml"

// Defaults for keys left out of openkino.yaml.
const (
	DefaultPort         = 8080
	DefaultCRF          = 28
	DefaultPreset       = 5
	DefaultTrashDays    = 30
	DefaultWidth        = 150
	minWidth            = 40
	defaultMetadataLang = "en"
)

// UILangs are the interface languages openkino ships translations for
// (web/src/lib/messages/<lang>.js); languages.ui chooses among them.
var UILangs = []string{"en", "he"}

// Provider capabilities, in the order they appear in openkino.yaml.
const (
	CapMetadata  = "metadata"
	CapArtwork   = "artwork"
	CapPeople    = "people"
	CapSubtitles = "subtitles"
	CapLists     = "lists"
	CapCurated   = "curated"
	CapTrivia    = "trivia"
	CapBios      = "bios"
)

// Config is a validated openkino.yaml with defaults applied.
type Config struct {
	// Port the server listens on.
	Port int
	// SubtitleLangs are the subtitle languages to prepare, in order of preference (ISO 639-1).
	SubtitleLangs []string
	// MetadataLangs are the languages metadata is fetched in, in order of
	// preference: the default (languages.default_metadata) first, then the
	// rest as listed.
	MetadataLangs []string
	// SubtitleLang is the subtitle language shown by default
	// (languages.default_subtitles); one of SubtitleLangs.
	SubtitleLang string
	// UILangs are the interface languages profiles choose among
	// (languages.ui), the default (languages.default_ui) first.
	UILangs []string
	// Encode holds the SVT-AV1 settings.
	Encode Encode
	// Providers lists provider names per capability, in priority order:
	// the first is preferred, each next one is the fallback.
	Providers map[string][]string
	// ProviderSettings holds each provider's own settings, by provider name.
	ProviderSettings map[string]Settings
	// TrashDays is how long gc keeps trash before --purge deletes it.
	TrashDays int
	// Width is how many characters wide the admin commands' tables are.
	Width int
	// DriveRoots are the folders where plugged-in drives appear
	// (drives.roots): the only places the UI may copy titles to.
	DriveRoots []string
}

// Encode holds the SVT-AV1 encoder settings.
type Encode struct {
	CRF    int
	Preset int
}

// Settings is one provider's raw settings block, decoded by the provider itself.
type Settings struct {
	name string
	node *yaml.Node
}

// Decode decodes the settings into v, rejecting unknown keys.
// Missing settings decode to nothing and leave v unchanged.
func (s Settings) Decode(v any) error {
	if s.node == nil {
		return nil
	}
	if err := s.node.Load(v, yaml.WithKnownFields()); err != nil {
		return fmt.Errorf("provider_settings.%s: %s", s.name, strings.Join(yamlProblems(err), "; "))
	}
	return nil
}

// DefaultDriveRoots are where desktops and udisks mount plugged-in drives.
var DefaultDriveRoots = []string{"/run/media", "/media"}

// file mirrors openkino.yaml. Pointers and nil slices tell "missing" from "empty".
type file struct {
	Port      *int `yaml:"port"`
	Languages struct {
		Subtitles        []string `yaml:"subtitles"`
		Metadata         []string `yaml:"metadata"`
		DefaultSubtitles *string  `yaml:"default_subtitles"`
		DefaultMetadata  *string  `yaml:"default_metadata"`
		UI               []string `yaml:"ui"`
		DefaultUI        *string  `yaml:"default_ui"`
	} `yaml:"languages"`
	SubtitleLang *string `yaml:"subtitle_lang"` // moved to languages.default_subtitles
	Encode       struct {
		CRF    *int `yaml:"crf"`
		Preset *int `yaml:"preset"`
	} `yaml:"encode"`
	Providers struct {
		Metadata  []string `yaml:"metadata"`
		Artwork   []string `yaml:"artwork"`
		People    []string `yaml:"people"`
		Subtitles []string `yaml:"subtitles"`
		Lists     []string `yaml:"lists"`
		Curated   []string `yaml:"curated"`
		Trivia    []string `yaml:"trivia"`
		Bios      []string `yaml:"bios"`
	} `yaml:"providers"`
	ProviderSettings map[string]yaml.Node `yaml:"provider_settings"`
	GC               struct {
		TrashDays *int `yaml:"trash_days"`
	} `yaml:"gc"`
	CLI struct {
		Width *int `yaml:"width"`
	} `yaml:"cli"`
	Drives struct {
		Roots []string `yaml:"roots"`
	} `yaml:"drives"`
}

// Error lists every problem found in a config file.
type Error struct {
	File     string
	Problems []string
}

func (e *Error) Error() string {
	if len(e.Problems) == 1 {
		return e.File + ": " + e.Problems[0]
	}
	return fmt.Sprintf("%s: %d problems:\n  - %s", e.File, len(e.Problems), strings.Join(e.Problems, "\n  - "))
}

// ErrNoRoot means no openkino.yaml was found in a directory or any parent.
var ErrNoRoot = errors.New("no " + FileName + " found")

// FindRoot walks up from dir to the first directory holding openkino.yaml.
func FindRoot(dir string) (string, error) {
	start, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := start; ; {
		fi, err := os.Stat(filepath.Join(d, FileName))
		switch {
		case err == nil && fi.Mode().IsRegular():
			return d, nil
		case err == nil:
			return "", fmt.Errorf("%s is not a regular file", filepath.Join(d, FileName))
		case !errors.Is(err, os.ErrNotExist):
			return "", err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("%w in %s or any parent directory (run \"openkino init\" to create one)", ErrNoRoot, start)
		}
		d = parent
	}
}

// Load reads and validates openkino.yaml in root.
func Load(root string) (*Config, error) {
	path := filepath.Join(root, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse validates config data; name is used in error messages.
func Parse(name string, data []byte) (*Config, error) {
	f, err := decode(data)
	var problems []string
	if err != nil {
		problems = yamlProblems(err)
	}
	// After key or type errors the rest of the file is still decoded, so
	// validate it too and report every problem at once. Syntax errors leave
	// nothing to validate.
	if f == nil {
		return nil, &Error{File: name, Problems: problems}
	}
	c, more := f.validate()
	problems = append(problems, more...)
	if len(problems) > 0 {
		return nil, &Error{File: name, Problems: problems}
	}
	return c, nil
}

// decode reads exactly one YAML document; an empty file is an empty config.
// On key or type errors (*yaml.LoadErrors) it returns the partly decoded file
// with the error; on syntax errors the file is nil.
func decode(data []byte) (*file, error) {
	var f file
	l, err := yaml.NewLoader(bytes.NewReader(data), yaml.WithKnownFields())
	if err != nil {
		return nil, err
	}
	switch err := l.Load(&f); {
	case errors.Is(err, io.EOF):
		return &f, nil
	case err != nil:
		if _, ok := errors.AsType[*yaml.LoadErrors](err); ok {
			return &f, err
		}
		return nil, err
	}
	var extra yaml.Node
	if err := l.Load(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("only one YAML document is allowed")
	}
	return &f, nil
}

var providerName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

func (f *file) validate() (*Config, []string) {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	c := &Config{
		Port:          intOr(f.Port, DefaultPort),
		SubtitleLangs: f.Languages.Subtitles,
		MetadataLangs: f.Languages.Metadata,
		Encode: Encode{
			CRF:    intOr(f.Encode.CRF, DefaultCRF),
			Preset: intOr(f.Encode.Preset, DefaultPreset),
		},
		TrashDays:  intOr(f.GC.TrashDays, DefaultTrashDays),
		Width:      intOr(f.CLI.Width, DefaultWidth),
		DriveRoots: slices.Clone(listOr(f.Drives.Roots, DefaultDriveRoots...)),
		Providers: map[string][]string{
			CapMetadata:  listOr(f.Providers.Metadata, "tmdb"),
			CapArtwork:   listOr(f.Providers.Artwork, "tmdb"),
			CapPeople:    listOr(f.Providers.People, "tmdb"),
			CapSubtitles: listOr(f.Providers.Subtitles, "opensubtitles"),
			CapLists:     listOr(f.Providers.Lists, "imdb"),
			CapCurated:   listOr(f.Providers.Curated, "wikidata"),
			CapTrivia:    listOr(f.Providers.Trivia, "wikidata"),
			CapBios:      listOr(f.Providers.Bios, "wikidata"),
		},
		ProviderSettings: map[string]Settings{},
	}

	if c.Port < 1 || c.Port > 65535 {
		add("port: %d is out of range (1-65535)", c.Port)
	}

	if c.SubtitleLangs == nil {
		add(`languages.subtitles: required; list subtitle languages in order of preference, e.g. [he, en]`)
	}
	problems = append(problems, checkLangs("languages.subtitles", c.SubtitleLangs)...)
	if c.MetadataLangs == nil {
		c.MetadataLangs = []string{defaultMetadataLang}
	}
	problems = append(problems, checkLangs("languages.metadata", c.MetadataLangs)...)

	if f.SubtitleLang != nil {
		add("subtitle_lang: moved to languages.default_subtitles (write default_subtitles: %s under languages:)", *f.SubtitleLang)
	}
	switch {
	case f.Languages.DefaultSubtitles != nil:
		c.SubtitleLang = *f.Languages.DefaultSubtitles
		if !slices.Contains(c.SubtitleLangs, c.SubtitleLang) {
			add("languages.default_subtitles: %q must be one of languages.subtitles %v", c.SubtitleLang, c.SubtitleLangs)
		}
	case len(c.SubtitleLangs) > 0:
		c.SubtitleLang = c.SubtitleLangs[0]
	}
	if d := f.Languages.DefaultMetadata; d != nil {
		if !slices.Contains(c.MetadataLangs, *d) {
			add("languages.default_metadata: %q must be one of languages.metadata %v", *d, c.MetadataLangs)
		} else {
			c.MetadataLangs = append([]string{*d}, slices.DeleteFunc(slices.Clone(c.MetadataLangs), func(l string) bool { return l == *d })...)
		}
	}

	c.UILangs = f.Languages.UI
	if c.UILangs == nil {
		c.UILangs = []string{UILangs[0]}
	}
	if len(c.UILangs) == 0 {
		add("languages.ui: at least one language")
	}
	for _, l := range c.UILangs {
		if !slices.Contains(UILangs, l) {
			add("languages.ui: %q has no translation; openkino's interface comes in %v", l, UILangs)
		}
	}
	if d := f.Languages.DefaultUI; d != nil {
		if !slices.Contains(c.UILangs, *d) {
			add("languages.default_ui: %q must be one of languages.ui %v", *d, c.UILangs)
		} else {
			c.UILangs = append([]string{*d}, slices.DeleteFunc(slices.Clone(c.UILangs), func(l string) bool { return l == *d })...)
		}
	}

	if c.Encode.CRF < 0 || c.Encode.CRF > 63 {
		add("encode.crf: %d is out of range (0-63)", c.Encode.CRF)
	}
	if c.Encode.Preset < 0 || c.Encode.Preset > 13 {
		add("encode.preset: %d is out of range (0-13)", c.Encode.Preset)
	}
	if c.TrashDays < 1 {
		add("gc.trash_days: %d must be at least 1", c.TrashDays)
	}
	if c.Width < minWidth {
		add("cli.width: %d must be at least %d", c.Width, minWidth)
	}
	for _, r := range c.DriveRoots {
		if !filepath.IsAbs(r) || filepath.Clean(r) == "/" {
			add("drives.roots: %q must be an absolute folder other than /", r)
		}
	}

	for _, capability := range []string{CapMetadata, CapArtwork, CapPeople, CapSubtitles, CapLists, CapCurated, CapTrivia, CapBios} {
		names := c.Providers[capability]
		key := "providers." + capability
		if len(names) == 0 {
			add("%s: list at least one provider", key)
		}
		for i, n := range names {
			switch {
			case !providerName.MatchString(n):
				add("%s[%d]: %q is not a valid provider name (lower case letters, digits, - and _)", key, i, n)
			case slices.Index(names, n) < i:
				add("%s[%d]: %q is listed twice", key, i, n)
			}
		}
	}

	for _, n := range sortedKeys(f.ProviderSettings) {
		if !providerName.MatchString(n) {
			add("provider_settings: %q is not a valid provider name", n)
			continue
		}
		node := f.ProviderSettings[n]
		if node.Kind != yaml.MappingNode {
			add("provider_settings.%s: must be a mapping of settings", n)
			continue
		}
		c.ProviderSettings[n] = Settings{name: n, node: &node}
	}
	return c, problems
}

// ProviderSettingsFor returns a provider's settings; missing settings decode to nothing.
func (c *Config) ProviderSettingsFor(name string) Settings {
	if s, ok := c.ProviderSettings[name]; ok {
		return s
	}
	return Settings{name: name}
}

func checkLangs(key string, codes []string) []string {
	var problems []string
	if codes != nil && len(codes) == 0 {
		problems = append(problems, key+": list at least one language")
	}
	for i, code := range codes {
		switch {
		case !lang.Valid(code):
			hint := ""
			if c, ok := lang.FromAlpha3(code); ok {
				hint = fmt.Sprintf(" (did you mean %q?)", c)
			}
			problems = append(problems, fmt.Sprintf("%s[%d]: %q is not an ISO 639-1 language code%s", key, i, code, hint))
		case slices.Index(codes, code) < i:
			problems = append(problems, fmt.Sprintf("%s[%d]: %q is listed twice", key, i, code))
		}
	}
	return problems
}

// yamlProblems turns a YAML load error into one line per problem, without
// the library's prefixes or Go type names.
func yamlProblems(err error) []string {
	if many, ok := errors.AsType[*yaml.LoadErrors](err); ok {
		problems := make([]string, 0, len(many.Errors))
		for _, e := range many.Errors {
			problems = append(problems, fmt.Sprintf("line %d: %s", e.Mark.Line, cleanYAMLMessage(e.Message)))
		}
		return problems
	}
	if one, ok := errors.AsType[*yaml.LoadError](err); ok {
		msg := cleanYAMLMessage(one.Message)
		if one.ContextMsg != "" {
			msg += " (" + one.ContextMsg + ")"
		}
		return []string{fmt.Sprintf("line %d, column %d: %s", one.Mark.Line, one.Mark.Column, msg)}
	}
	return []string{strings.TrimPrefix(err.Error(), "yaml: ")}
}

var (
	reUnknownField = regexp.MustCompile(`^field (\S+) not found.*$`)
	reGoType       = regexp.MustCompile(` into (config\.file|\S*\{.*\}|\*?[a-z]+\.[A-Za-z]+)$`)
)

func cleanYAMLMessage(msg string) string {
	if m := reUnknownField.FindStringSubmatch(msg); m != nil {
		return fmt.Sprintf("unknown key %q", m[1])
	}
	return reGoType.ReplaceAllString(msg, " into a mapping")
}

func intOr(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

func listOr(l []string, def ...string) []string {
	if l == nil {
		return def
	}
	return l
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
