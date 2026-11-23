#!/bin/sh
# Prints the directory of the first node on PATH that is new enough for the
# web UI's build (Vite needs 20.19 or later), so an older one earlier on PATH
# is skipped. Fails with a message when there is none.
set -eu
seen=""
IFS=:
for dir in $PATH; do
	n="$dir/node"
	[ -x "$n" ] || continue
	real=$(readlink -f "$n")
	case " $seen " in *" $real "*) continue ;; esac
	seen="$seen $real"
	if "$n" -e 'const [a, b] = process.versions.node.split(".").map(Number); process.exit(a > 20 || (a === 20 && b >= 19) ? 0 : 1)' 2>/dev/null; then
		echo "$dir"
		exit 0
	fi
done
echo "node-dir.sh: no Node.js 20.19 or later on PATH (needed to build the web UI)" >&2
exit 1
