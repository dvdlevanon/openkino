#!/usr/bin/env bash
# ingest.sh: turns everything in raw/ into finished library titles.
#
# Two phases, so every question comes first and the long work runs
# unattended (overnight), one job at a time:
#   1. plan:    scan raw/, identify every job it can by itself; then
#               the unclear matches and duplicates are asked, one after
#               another, numbered ("question 3 of 9").
#   2. process: per job, probe, encode, metadata, people, pictures,
#               subtitles, place.
# Then the catalog and a summary. The slow work is left to other scripts:
# encode.sh (video encodes, and before them the audio stopgaps) and
# subs.sh (subtitle searches a quota or an outage left queued).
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

say "plan: identify what it can by itself"
"$ok" identify --no-ask # exit 2: some wait for a person, asked next

say "plan: questions (now, so the rest runs on its own)"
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

say "shelves: filmographies and missing titles' cards"
"$ok" shelves # a failure (no internet) leaves the shelves as they were

say "trivia: facts and articles titles lack"
"$ok" trivia # a failure (no internet) leaves them for the next run

say "bios: from Wikipedia, in the languages people lack one in"
"$ok" bios # a failure (no internet) leaves them for the next run

say "catalog"
"$ok" build || exit 1

say "programme: the simple mode's coming weeks"
"$ok" programme --quiet # what is on now stays; new titles may join what comes

say "summary"
"$ok" jobs --summary --since "$started"
