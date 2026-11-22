# Test data

Everything tests need, all offline. Tests reach these files through
`internal/testkit` (`testkit.Testdata`, `testkit.Media`), never by relative path.

| Path | What | How to extend |
| --- | --- | --- |
| `media/sample.mp4` | 5.5 s H.264/AAC clip with real picture content (from the older my-collection fixtures) | Keep committed media under 1 MB |
| `gen-media.sh` → `gen/` | Tiny 2 s clips made with ffmpeg test sources, one per media case (see the constants in `internal/testkit`). Not committed; generated on first use and whenever the script or `subs/` change | Add a function to the script and a constant in `internal/testkit/testkit.go`, then a case in `TestMediaFixtures` |
| `subs/` | Subtitle files: UTF-8, UTF-8 with BOM and CRLF, windows-1255 Hebrew, ASS | Add the file; `.gitattributes` keeps the bytes untouched |
| `nfo/` | `.nfo` files carrying hard hints (IMDb URL, Kodi XML with ids) | Add the file |
| `recorded/<provider>/` | Responses replayed by the fake providers in `internal/testkit/fakes`; the format is documented in that package | Add one JSON file per response. Say in `note` whether it was recorded or hand-written |

Dolby Vision profile 5 cannot be produced with ffmpeg; `Probe` will be tested
against recorded `ffprobe` JSON for it (task 12).
