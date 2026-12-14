package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const minimal = "languages:\n  subtitles: [he, en]\n"

func TestParseDefaults(t *testing.T) {
	c, err := Parse(FileName, []byte(minimal))
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Port:          DefaultPort,
		SubtitleLangs: []string{"he", "en"},
		MetadataLangs: []string{"en"},
		SubtitleLang:  "he",
		UILangs:       []string{"en"},
		Encode:        Encode{CRF: DefaultCRF, Preset: DefaultPreset},
		Providers: map[string][]string{
			CapMetadata:  {"tmdb"},
			CapArtwork:   {"tmdb"},
			CapPeople:    {"tmdb"},
			CapSubtitles: {"opensubtitles"},
			CapLists:     {"imdb"},
			CapCurated:   {"wikidata"},
			CapTrivia:    {"wikidata"},
			CapBios:      {"wikidata"},
		},
		ProviderSettings: map[string]Settings{},
		TrashDays:        DefaultTrashDays,
		Width:            DefaultWidth,
		DriveRoots:       []string{"/run/media", "/media"},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got  %+v\nwant %+v", c, want)
	}
}

func TestParseFull(t *testing.T) {
	data := `
port: 9000
languages:
  subtitles: [he, en, ar]
  metadata: [en, he]
  default_subtitles: en
  default_metadata: he
  ui: [en, he]
  default_ui: he
encode:
  crf: 30
  preset: 4
providers:
  metadata: [tmdb, other]
  subtitles: [opensubtitles]
provider_settings:
  tmdb:
    api_key: secret
    base_url: http://127.0.0.1:1234
gc:
  trash_days: 7
`
	c, err := Parse(FileName, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9000 || c.SubtitleLang != "en" || c.Encode != (Encode{30, 4}) || c.TrashDays != 7 {
		t.Errorf("scalars: %+v", c)
	}
	if got := c.Providers[CapMetadata]; !reflect.DeepEqual(got, []string{"tmdb", "other"}) {
		t.Errorf("metadata providers = %v", got)
	}
	if got := c.Providers[CapArtwork]; !reflect.DeepEqual(got, []string{"tmdb"}) {
		t.Errorf("artwork providers default = %v", got)
	}
	if !reflect.DeepEqual(c.UILangs, []string{"he", "en"}) { // default_ui first
		t.Errorf("ui: %v", c.UILangs)
	}
	if !reflect.DeepEqual(c.MetadataLangs, []string{"he", "en"}) { // default_metadata first
		t.Errorf("metadata langs = %v", c.MetadataLangs)
	}

	var tmdb struct {
		APIKey  string `yaml:"api_key"`
		BaseURL string `yaml:"base_url"`
	}
	if err := c.ProviderSettingsFor("tmdb").Decode(&tmdb); err != nil {
		t.Fatal(err)
	}
	if tmdb.APIKey != "secret" || tmdb.BaseURL != "http://127.0.0.1:1234" {
		t.Errorf("tmdb settings = %+v", tmdb)
	}

	// Unknown provider keys are rejected by Decode, naming the provider.
	var strict struct {
		APIKey string `yaml:"api_key"`
	}
	err = c.ProviderSettingsFor("tmdb").Decode(&strict)
	if err == nil || !strings.HasPrefix(err.Error(), "provider_settings.tmdb: line ") || !strings.HasSuffix(err.Error(), `unknown key "base_url"`) {
		t.Errorf("strict decode error = %v", err)
	}

	// Missing settings decode to nothing.
	var none struct{ X string }
	if err := c.ProviderSettingsFor("missing").Decode(&none); err != nil || none.X != "" {
		t.Errorf("missing settings: %v %+v", err, none)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []string // each must appear in the error
	}{
		{"empty file", "", []string{"languages.subtitles: required"}},
		{"empty subtitle list", "languages: {subtitles: []}", []string{"languages.subtitles: list at least one language"}},
		{"three-letter code", "languages: {subtitles: [heb]}", []string{`languages.subtitles[0]: "heb" is not an ISO 639-1 language code (did you mean "he"?)`}},
		{"unknown code", "languages: {subtitles: [he, xx]}", []string{`languages.subtitles[1]: "xx" is not an ISO 639-1`}},
		{"duplicate lang", "languages: {subtitles: [he, he]}", []string{`languages.subtitles[1]: "he" is listed twice`}},
		{"bad metadata lang", minimal + "  metadata: [EN]\n", []string{`languages.metadata[0]: "EN"`}},
		{"default subtitles not listed", "languages: {subtitles: [he, en], default_subtitles: fr}\n", []string{`languages.default_subtitles: "fr" must be one of languages.subtitles [he en]`}},
		{"default metadata not listed", "languages: {subtitles: [he], default_metadata: he}\n", []string{`languages.default_metadata: "he" must be one of languages.metadata [en]`}},
		{"interface without a translation", "languages: {subtitles: [he], ui: [en, fr]}\n", []string{`languages.ui: "fr" has no translation; openkino's interface comes in [en he]`}},
		{"default interface not listed", "languages: {subtitles: [he], default_ui: he}\n", []string{`languages.default_ui: "he" must be one of languages.ui [en]`}},
		{"old subtitle_lang", minimal + "subtitle_lang: he\n", []string{"subtitle_lang: moved to languages.default_subtitles (write default_subtitles: he under languages:)"}},
		{"port range", minimal + "port: 70000\n", []string{"port: 70000 is out of range"}},
		{"port type", minimal + "port: abc\n", []string{"line 3: cannot construct !!str `abc` into int"}},
		{"crf range", minimal + "encode: {crf: 64}\n", []string{"encode.crf: 64 is out of range (0-63)"}},
		{"preset range", minimal + "encode: {preset: -1}\n", []string{"encode.preset: -1 is out of range (0-13)"}},
		{"trash days", minimal + "gc: {trash_days: 0}\n", []string{"gc.trash_days: 0 must be at least 1"}},
		{"width", minimal + "cli: {width: 20}\n", []string{"cli.width: 20 must be at least 40"}},
		{"drive roots", minimal + "drives: {roots: [usb, /]}\n", []string{`drives.roots: "usb" must be an absolute folder other than /`, `drives.roots: "/" must be an absolute folder other than /`}},
		{"unknown top key", minimal + "prot: 1\n", []string{`line 3: unknown key "prot"`}},
		{"unknown nested key", minimal + "encode: {crf: 1, speed: 2}\n", []string{`line 3: unknown key "speed"`}},
		{"unknown capability", minimal + "providers: {posters: [tmdb]}\n", []string{`unknown key "posters"`}},
		{"empty providers", minimal + "providers: {metadata: []}\n", []string{"providers.metadata: list at least one provider"}},
		{"bad provider name", minimal + "providers: {metadata: [TMDB]}\n", []string{`providers.metadata[0]: "TMDB" is not a valid provider name`}},
		{"duplicate provider", minimal + "providers: {subtitles: [opensubtitles, opensubtitles]}\n", []string{`providers.subtitles[1]: "opensubtitles" is listed twice`}},
		{"provider settings not a mapping", minimal + "provider_settings: {tmdb: abc}\n", []string{"provider_settings.tmdb: must be a mapping"}},
		{"duplicate key", minimal + "port: 1\nport: 2\n", []string{`mapping key "port" already defined`}},
		{"syntax error", "languages: {subtitles: [he]\n", []string{"line 2, column 1: did not find expected"}},
		{"two documents", minimal + "---\nport: 1\n", []string{"only one YAML document is allowed"}},
		{"comments only", "# nothing\n", []string{"languages.subtitles: required"}},
		{"not a mapping", "- a\n- b\n", []string{"line 1: cannot construct !!seq into a mapping"}},
		{"key error and value errors together", "languages: {subtitles: [heb]}\nencode: {crf: 99, speed: 1}\n", []string{"3 problems", `unknown key "speed"`, `"heb"`, "encode.crf: 99"}},
		{"several problems", "languages: {subtitles: [heb]}\nport: 0\nencode: {crf: 99}\n", []string{"3 problems", "heb", "port: 0", "encode.crf: 99"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(FileName, []byte(tt.data))
			if err == nil {
				t.Fatal("no error")
			}
			if _, ok := errors.AsType[*Error](err); !ok {
				t.Fatalf("error is %T, want *Error: %v", err, err)
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, FileName+": ") {
				t.Errorf("error does not name the file: %q", msg)
			}
			for _, w := range tt.want {
				if !strings.Contains(msg, w) {
					t.Errorf("error %q\ndoes not contain %q", msg, w)
				}
			}
			for _, leak := range []string{"config.file", "*int", "go-yaml", " yaml:"} {
				if strings.Contains(msg, leak) {
					t.Errorf("error leaks %q: %q", leak, msg)
				}
			}
		})
	}
}

func TestFindRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(minimal), 0o644); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "library", "movies", "x")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, deep} {
		got, err := FindRoot(dir)
		if err != nil || got != root {
			t.Errorf("FindRoot(%s) = %q, %v; want %q", dir, got, err, root)
		}
	}

	// No config anywhere up the tree. TempDir lives under /tmp, which has no openkino.yaml.
	_, err := FindRoot(t.TempDir())
	if !errors.Is(err, ErrNoRoot) || !strings.Contains(err.Error(), "openkino init") {
		t.Errorf("FindRoot without config: %v", err)
	}

	// A directory named openkino.yaml is an error, not a root.
	odd := t.TempDir()
	if err := os.Mkdir(filepath.Join(odd, FileName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := FindRoot(odd); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("FindRoot with a directory: %v", err)
	}
}

func TestLoad(t *testing.T) {
	root := t.TempDir()
	if _, err := Load(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load without file: %v", err)
	}
	path := filepath.Join(root, FileName)
	if err := os.WriteFile(path, []byte("port: 0\n"+minimal), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root)
	if err == nil || !strings.HasPrefix(err.Error(), path+": port: 0") {
		t.Errorf("Load bad file: %v", err)
	}
}

func TestEffectiveMasksSecrets(t *testing.T) {
	data := minimal + `
provider_settings:
  tmdb:
    api_key: abc
    base_url: http://x
  opensubtitles:
    accounts:
      - {api_key: k1, username: u1, password: p1, daily_limit: 20}
      - {api_key: "", username: u2, password: p2, daily_limit: 5}
`
	c, err := Parse(FileName, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	e := c.Effective()
	tmdb := e.ProviderSettings["tmdb"].(map[string]any)
	if tmdb["api_key"] != Masked || tmdb["base_url"] != "http://x" {
		t.Errorf("tmdb = %v", tmdb)
	}
	accounts := e.ProviderSettings["opensubtitles"].(map[string]any)["accounts"].([]any)
	first := accounts[0].(map[string]any)
	if first["api_key"] != Masked || first["password"] != Masked || first["username"] != "u1" || first["daily_limit"] != 20 {
		t.Errorf("account 0 = %v", first)
	}
	if second := accounts[1].(map[string]any); second["api_key"] != "" {
		t.Errorf("empty secret should stay empty: %v", second)
	}
	if e.Languages.DefaultSubtitles != "he" || e.Languages.DefaultMetadata != "en" || e.Port != DefaultPort || e.Providers[CapSubtitles][0] != "opensubtitles" {
		t.Errorf("effective = %+v", e)
	}
}

func TestTemplateParses(t *testing.T) {
	data, err := Template([]string{"he", "en"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(FileName, data)
	if err != nil {
		t.Fatalf("template does not parse: %v\n%s", err, data)
	}
	def, _ := Parse(FileName, []byte(minimal))
	// The template spells out the defaults, plus empty provider settings.
	c.ProviderSettings, def.ProviderSettings = nil, nil
	if !reflect.DeepEqual(c, def) {
		t.Errorf("template config %+v\ndiffers from defaults %+v", c, def)
	}

	for _, bad := range [][]string{nil, {"heb"}} {
		if _, err := Template(bad); err == nil {
			t.Errorf("Template(%v) succeeded", bad)
		}
	}
}
