#!/usr/bin/env bash
# ingest.sh: turns everything in raw/ into finished library titles.
#
# Two phases, so every question comes first and the long work runs
# unattended (overnight), one job at a time:
#   1. plan:    scan raw/, identify every job; unclear matches and
#               duplicates are asked right away, one after another.
#   2. process: per job, probe, encode, metadata, people, pictures,
#               subtitles, place.
# Then the queued subtitle searches, the catalog, and a summary.
#
# Every step is an openkino subcommand that can also be run alone, and
# running this again only does what is left.
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
# Ctrl-C stops openkino, which exits cleanly; stop here too, not at the next step.
trap 'echo; echo "stopped: the job being processed starts that step over next time"; exit 130' INT

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH
started=$(date -u +%Y-%m-%dT%H:%M:%SZ)

say() { printf '\n== %s\n' "$*"; }

say "plan: scan raw/"
"$ok" scan || exit 1

say "plan: identify (questions now, so the rest runs on its own)"
"$ok" identify # exit 2: some jobs still wait for a person; the rest go on

say "process"
ready=$("$ok" jobs --ready)
total=$(printf '%s\n' "$ready" | grep -c .)
n=0
for job in $ready; do
	n=$((n + 1))
	say "job $n of $total: $job (started $(date +%H:%M); ./openkino jobs shows progress)"
	for step in probe encode meta people images "subs fetch" "subs convert" "subs pick" place; do
		# shellcheck disable=SC2086 # "subs fetch" is two words on purpose
		"$ok" $step "$job" || break # a failed step stops this job, not the run
	done
done

say "subtitle searches queued earlier (quota, find more)"
"$ok" subs requests

say "audio the browser cannot play: a stopgap until the encode"
"$ok" audio

say "catalog"
"$ok" build || exit 1

say "summary"
"$ok" jobs --summary --since "$started"
