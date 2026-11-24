#!/usr/bin/env bash
# refresh.sh: brings the titles already in library/ up to date with
# openkino.yaml. Run it after changing the config, e.g. adding a language.
#
# It fills in only what is missing: title and episode texts and people's
# bios in each metadata language, and subtitles in each subtitle language
# that has none. Nothing is fetched or downloaded twice, and a search that
# found nothing waits 30 days before it runs again, so running this again
# does nothing. Videos still waiting for their encode whose audio the
# browser cannot play get a stopgap: the video copied as is, the audio
# made AAC, the original language's track first (minutes, no internet).
# It never re-encodes a video and never changes a title's id.
#
# Arguments are passed on: ./refresh.sh --dry-run, or ./refresh.sh tt0113277
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
# Ctrl-C stops openkino, which exits cleanly; stop here too, not at the next step.
trap 'echo; echo "stopped: run it again to finish; nothing is fetched twice"; exit 130' INT

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH

say() { printf '\n== %s\n' "$*"; }

say "refresh: what the config asks for and the library lacks"
"$ok" refresh "$@"
status=$?

say "audio the browser cannot play: a stopgap until the encode"
"$ok" audio "$@"
a=$?
[ "$a" -gt "$status" ] && status=$a

for a in "$@"; do
	[ "$a" = --dry-run ] && exit "$status"
done

say "catalog"
"$ok" build || exit 1
exit "$status"
