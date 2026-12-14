package config

import (
	"regexp"
	"slices"
)

// Effective is the config with defaults applied, as plain data for display.
// Keys mirror openkino.yaml.
type Effective struct {
	Port      int `json:"port"`
	Languages struct {
		Subtitles        []string `json:"subtitles"`
		Metadata         []string `json:"metadata"`
		DefaultSubtitles string   `json:"default_subtitles"`
		DefaultMetadata  string   `json:"default_metadata"`
		UI               []string `json:"ui"`
		DefaultUI        string   `json:"default_ui"`
	} `json:"languages"`
	Encode struct {
		CRF    int `json:"crf"`
		Preset int `json:"preset"`
	} `json:"encode"`
	Providers        map[string][]string `json:"providers"`
	ProviderSettings map[string]any      `json:"provider_settings"`
	GC               struct {
		TrashDays int `json:"trash_days"`
	} `json:"gc"`
	CLI struct {
		Width int `json:"width"`
	} `json:"cli"`
	Drives struct {
		Roots []string `json:"roots"`
	} `json:"drives"`
}

// Masked replaces non-empty secret values in Effective.
const Masked = "********"

var secretKey = regexp.MustCompile(`(?i)(key|password|secret|token)`)

// Effective returns the config for display, with provider settings whose key
// looks secret (key, password, secret, token) masked.
func (c *Config) Effective() Effective {
	var e Effective
	e.Port = c.Port
	e.Languages.Subtitles = slices.Clone(c.SubtitleLangs)
	e.Languages.Metadata = slices.Clone(c.MetadataLangs)
	e.Languages.DefaultSubtitles = c.SubtitleLang
	e.Languages.DefaultMetadata = c.MetadataLangs[0]
	e.Languages.UI = slices.Clone(c.UILangs)
	if len(c.UILangs) > 0 {
		e.Languages.DefaultUI = c.UILangs[0]
	}
	e.Encode.CRF = c.Encode.CRF
	e.Encode.Preset = c.Encode.Preset
	e.GC.TrashDays = c.TrashDays
	e.CLI.Width = c.Width
	e.Drives.Roots = slices.Clone(c.DriveRoots)
	e.Providers = make(map[string][]string, len(c.Providers))
	for k, v := range c.Providers {
		e.Providers[k] = slices.Clone(v)
	}
	e.ProviderSettings = make(map[string]any, len(c.ProviderSettings))
	for name, s := range c.ProviderSettings {
		var v any
		if err := s.Decode(&v); err != nil {
			// Validation already ensured a mapping; this cannot fail in practice.
			v = map[string]any{"error": err.Error()}
		}
		e.ProviderSettings[name] = mask(v)
	}
	return e
}

func mask(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if s, ok := val.(string); ok && s != "" && secretKey.MatchString(k) {
				out[k] = Masked
				continue
			}
			out[k] = mask(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = mask(val)
		}
		return out
	default:
		return v
	}
}
