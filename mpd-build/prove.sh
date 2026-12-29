#!/bin/bash
# Proves a packed MPD on a clean Trixie: it decodes every format with only its runtime packages,
# and PhonieGo passes its whole-program tests with it.
# Usage: prove.sh <mpd-..._linux_arm64.tar.xz>
set -euo pipefail
archive=$(realpath "$1")
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

tar xf "$archive" -C "$tmp"
cp -R testdata "$tmp/"
CGO_ENABLED=0 go test -c -o "$tmp/formats.test" .
CGO_ENABLED=0 go test -c -o "$tmp/e2e.test" ../e2e
CGO_ENABLED=0 go build -o "$tmp/phoniego" ../cmd/phoniego
# shellcheck disable=SC2016 # expanded in the container
docker run --rm -v "$tmp:/proof:ro" -v "$(realpath ../install):/install:ro" -w /proof -e MPD_BIN=/proof/mpd debian:trixie-slim sh -euc '
  apt-get update -qq
  apt-get install -y -qq --no-install-recommends $(cat runtime-packages.txt) >/dev/null
  ./formats.test -test.v
  # Only now, because ffmpeg brings libraries that would hide a missing runtime package.
  # The tests of the updates need xz and ps, and those of the installation run ../install.
  apt-get install -y -qq --no-install-recommends ffmpeg xz-utils procps >/dev/null
  PATH=/proof:$PATH PHONIEGO_BIN=/proof/phoniego ./e2e.test -test.v'
