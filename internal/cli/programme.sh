#!/usr/bin/env bash
# programme.sh: plans what simple mode shows in the coming months.
#
# What is on now stays as it is, and so does its day to leave; only the
# rows still to come are chosen again, from everything in the library
# today. Run it whenever you like: it needs no internet and takes seconds.
# ingest.sh runs it too, after adding titles.
#
# Arguments are passed on: ./programme.sh --dry-run shows a plan without
# keeping it, --weeks 26 plans further, --lang he shows it in Hebrew.
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH

exec "$ok" programme "$@"
