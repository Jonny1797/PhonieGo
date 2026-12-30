#!/bin/bash
# run-ui.sh <worktree>: the web UI with hot reload on http://127.0.0.1:5173, against a simulated box on 8080.
# Runs in one capped container (no mpd or node_modules needed on the laptop). Stop: docker rm -f phoniego-ui
set -e
wt=$(realpath "${1:?worktree}")
m=(-v "$wt:/src:ro")
for f in src index.html vite.config.ts tsconfig.json package.json; do m+=(-v "$wt/web/$f:/app/web/$f:ro"); done
exec docker run --rm --name phoniego-ui --cpus 1 -p 127.0.0.1:5173:5173 -p 127.0.0.1:8080:8080 \
  -e GOFLAGS=-p=1 -e GOTOOLCHAIN=local -e GOCACHE=/tmp/gocache \
  -v "$(go env GOMODCACHE):/home/agent/go/pkg/mod:ro" "${m[@]}" --user root pr78-test bash -c '
export GOMODCACHE=/home/agent/go/pkg/mod
ln -s /opt/web/node_modules /app/web/node_modules
mkdir -p /tmp/data /tmp/music && cd /src && go build -buildvcs=false -o /tmp/phoniego ./cmd/phoniego
/tmp/phoniego -data /tmp/data -music /tmp/music -listen 0.0.0.0:8080 &
cd /app/web && exec npx vite --port 5173 --strictPort'
