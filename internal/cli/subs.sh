#!/usr/bin/env bash
# subs.sh: runs the queued subtitle searches: languages that ingest.sh or
# refresh.sh left pending when the OpenSubtitles download quota ran out (or
# the site was down), and "find more" requests made in the UI without
# internet. Run it when the quota is back (it resets daily); a search that
# still cannot run stays queued for the next time.
#
#   ./subs.sh            run the queue
#   ./subs.sh --list     only show it
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
trap 'echo; echo "stopped: the rest stays queued"; exit 130' INT

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH

say() { printf '\n== %s\n' "$*"; }

case "${1:-}" in
"") ;;
--list) exec "$ok" subs requests --list ;;
*) echo "usage: $0 [--list]" >&2; exit 1 ;;
esac

say "queued subtitle searches"
"$ok" subs requests
status=$?

say "catalog"
"$ok" build || exit 1
exit "$status"
