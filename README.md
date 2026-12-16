# openkino

An offline, Netflix-like home cinema for a family LAN: raw video files go in, a self-contained
library with metadata and subtitles comes out, served by one static Go binary with its web UI.
The design is in [docs/spec.md](docs/spec.md); progress and decisions in
[docs/progress.md](docs/progress.md).

## Build

Needs Go, Node.js 20.19+ (build only) and, on the machine that ingests, `ffmpeg` and `ffprobe`
with SVT-AV1.

    make                         # UI, then bin/openkino (static)
    make check                   # vet, lint, unit, UI and e2e tests
    make install ROOT=/mnt/kino  # copy the binary to a drive root

## Use

    cd /mnt/kino
    ./openkino init --subtitles he,en   # layout, openkino.yaml, ingest.sh, refresh.sh
    $EDITOR openkino.yaml               # TMDB key, OpenSubtitles accounts
    cp -r ~/Downloads/Heat.1995.1080p... raw/
    ./ingest.sh                         # questions first, then the long work
    ./openkino serve                    # http://<this machine>:8080 on the LAN

`ingest.sh` can be run again at any time; it only does what is left. `./openkino jobs` shows
where every file is; `./openkino help` lists the single steps.

After changing `openkino.yaml` (say, adding a metadata or subtitle language), `./refresh.sh`
fills in what the titles already in the library lack, and rebuilds the catalog.
`./refresh.sh --dry-run` lists what it would look up. It never re-encodes; running it again
does nothing, and a search that found nothing waits 30 days.

`./programme.sh` plans the rows simple mode (what every profile opens in) shows in the coming months (`--dry-run` only
shows them); `ingest.sh` runs it too. What is on now never changes by it.
