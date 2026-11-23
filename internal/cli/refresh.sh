#!/usr/bin/env bash
# refresh.sh: brings the titles already in library/ up to date with
# openkino.yaml. Run it after changing the config, e.g. adding a language.
#
# It fills in only what is missing: title and episode texts and people's
# bios in each metadata language, and subtitles in each subtitle language
# that has none. Nothing is fetched or downloaded twice, and a search that
# found nothing waits 30 days before it runs again, so running this again
# does nothing. It never re-encodes and never changes a title's id.
#
# Arguments are passed on: ./refresh.sh --dry-run, or ./refresh.sh tt0113277
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH

say() { printf '\n== %s\n' "$*"; }

say "refresh: what the config asks for and the library lacks"
"$ok" refresh "$@"
status=$?

for a in "$@"; do
	[ "$a" = --dry-run ] && exit "$status"
done

say "catalog"
"$ok" build || exit 1
exit "$status"
