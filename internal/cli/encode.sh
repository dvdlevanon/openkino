#!/usr/bin/env bash
# encode.sh: encodes the library videos waiting for their AV1 encode, one
# at a time, in the order of the encode queue (people order it in the UI;
# "./openkino queue" shows it). ingest.sh puts titles in the library with
# their source as it came, so they are there at once; this is the slow part.
# Video by video: first, if browsers cannot play its audio, an audio
# stopgap (video copied, AAC, original language first; minutes), so it
# plays with sound while it encodes; then its encode (hours).
#
# Run it by hand when nobody is watching: each video is replaced in place.
# Each encode is verified before the source is deleted (one copy at all
# times, two only while encoding). Ctrl-C keeps the source; the next run
# starts that video over.
#
#   ./encode.sh              until the queue is empty
#   ./encode.sh --limit 3    at most 3 videos
#   ./encode.sh --hours 8    start no new video after 8 hours
#
# managed by openkino init: it rewrites this file when openkino changes.
# Delete this line to keep your own edits.
set -uo pipefail
cd "$(dirname "$0")" || exit 1

ok=./openkino
[ -x "$ok" ] || ok=openkino # the binary next to this script, else on PATH

limit=0
hours=0
while [ $# -gt 0 ]; do
	case "$1" in
	--limit) limit=${2:?--limit needs a number}; shift 2 ;;
	--hours) hours=${2:?--hours needs a number}; shift 2 ;;
	*) echo "usage: $0 [--limit N] [--hours H]" >&2; exit 1 ;;
	esac
done

say() { printf '\n== %s\n' "$*"; }

trap 'echo; echo "stopped: the video being encoded keeps its source"; exit 130' INT
"$ok" queue
done=0
failed=" " # videos that failed this run: not tried again until the next run
busy=" "   # videos an audio stopgap (openkino audio, run by hand) is changing now: tried again later
while :; do
	if [ "$limit" -gt 0 ] && [ "$done" -ge "$limit" ]; then
		say "done: $done encoded (--limit $limit)"
		break
	fi
	if [ "$hours" -gt 0 ] && [ "$SECONDS" -ge $((hours * 3600)) ]; then
		say "done: $done encoded (--hours $hours)"
		break
	fi
	next=""
	for id in $("$ok" queue --ids); do # read again each time: the order may change in the UI
		case "$failed$busy" in *" $id "*) ;; *) next=$id; break ;; esac
	done
	if [ -z "$next" ]; then
		if [ "$busy" != " " ]; then
			say "waiting a minute: the audio stopgap is changing$busy"
			sleep "${OPENKINO_BUSY_WAIT:-60}"
			busy=" "
			continue
		fi
		say "done: $done encoded, nothing left to encode"
		break
	fi
	say "encode $next (started $(date +%H:%M))"
	# The audio first: minutes, and it plays with sound while it encodes.
	if "$ok" audio --dry-run "$next" | grep -q "would make a stopgap"; then
		"$ok" audio "$next" && { "$ok" build >/dev/null || exit 1; }
	fi
	"$ok" encode "$next"
	case $? in
	0)
		done=$((done + 1))
		"$ok" build >/dev/null || exit 1 # the UI shows it encoded
		;;
	3)
		say "stopped: another encode.sh is running (one at a time)"
		exit 1
		;;
	4) busy="$busy$next " ;; # the stopgap has it: the next one first
	*) failed="$failed$next " ;;
	esac
done
[ "$failed" = " " ] || { echo "failed:$failed(see the messages above)"; exit 1; }
