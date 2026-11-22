#!/bin/sh
# Runs a command with no network but loopback: a new unprivileged user and
# network namespace where only "lo" is up. Proves the tests need no internet.
#
#   scripts/offline.sh go test ./...
set -eu
exec unshare --net --map-root-user sh -c 'ip link set lo up && exec "$@"' offline "$@"
