#!/bin/bash
# Proves that a packed MPD decodes every format on a clean Trixie with only its runtime packages.
# Usage: prove.sh <mpd-..._linux_arm64.tar.xz>
set -euo pipefail
archive=$(realpath "$1")
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

tar xf "$archive" -C "$tmp"
cp -R testdata "$tmp/"
CGO_ENABLED=0 go test -c -o "$tmp/formats.test" .
# shellcheck disable=SC2016 # expanded in the container
docker run --rm -v "$tmp:/proof:ro" -w /proof -e MPD_BIN=/proof/mpd debian:trixie-slim sh -euc '
  apt-get update -qq
  apt-get install -y -qq --no-install-recommends $(cat runtime-packages.txt) >/dev/null
  ./formats.test -test.v'
