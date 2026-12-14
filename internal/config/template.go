package config

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"github.com/dvdlevanon/openkino/internal/lang"
)

var tmpl = template.Must(template.New(FileName).Parse(`# openkino configuration. Only languages.subtitles is required;
# every other key shows its default and can be left out.

languages:
  # Subtitle languages to prepare for every title, in order of preference (ISO 639-1).
  subtitles: [{{.Subtitles}}]
  # Languages to fetch titles, overviews and bios in, in order of preference.
  metadata: [en]
  # Shown unless a profile chooses otherwise; each must be in its list.
  # Left out, each is the first of its list.
  default_subtitles: {{.Default}}
  default_metadata: en
  # The interface's languages (openkino ships en and he); the default first
  # unless default_ui says otherwise. Each profile can choose among them.
  ui: [en]
  default_ui: en

# Port the server listens on (LAN only).
port: {{.Port}}

# SVT-AV1 settings: crf 0-63 (lower = better and bigger), preset 0-13 (lower = slower and better).
encode:
  crf: {{.CRF}}
  preset: {{.Preset}}

# Providers per capability, in priority order: each one is the fallback for the one before.
providers:
  metadata: [tmdb]
  artwork: [tmdb]
  people: [tmdb]
  subtitles: [opensubtitles]

# Each provider's own settings.
provider_settings:
  tmdb:
    api_key: ""
  opensubtitles:
    # Downloads use the account with the most quota left today. An account
    # with a username downloads logged in, on that user's quota; one with
    # only an API key downloads without logging in, on the key's own quota
    # (a subscription bought for an API key counts only so).
    accounts: []
    #  - api_key: ""
    #    username: ""
    #    password: ""
    #    daily_limit: 20
    #  - api_key: ""
    #    daily_limit: 2000

gc:
  # Days trash is kept before "openkino gc --purge" deletes it.
  trash_days: {{.TrashDays}}

cli:
  # How many characters wide "openkino jobs" is (--width overrides it).
  width: {{.Width}}

drives:
  # Where plugged-in drives (a USB stick) appear. The web UI copies titles
  # only to folders under these, and its folder picker shows nothing else.
  roots: [/run/media, /media]
`))

// Template returns a commented default openkino.yaml with the given subtitle
// languages (ISO 639-1, order of preference; the first is shown by default).
func Template(subtitleLangs []string) ([]byte, error) {
	if len(subtitleLangs) == 0 {
		return nil, fmt.Errorf("at least one subtitle language is required")
	}
	for _, l := range subtitleLangs {
		if !lang.Valid(l) {
			return nil, fmt.Errorf("%q is not an ISO 639-1 language code", l)
		}
	}
	var b bytes.Buffer
	err := tmpl.Execute(&b, map[string]any{
		"Subtitles": strings.Join(subtitleLangs, ", "),
		"Default":   subtitleLangs[0],
		"Port":      DefaultPort,
		"CRF":       DefaultCRF,
		"Preset":    DefaultPreset,
		"TrashDays": DefaultTrashDays,
		"Width":     DefaultWidth,
	})
	return b.Bytes(), err
}
