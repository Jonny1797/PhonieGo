#!/bin/bash
# Builds MPD and packs the binary and its source for a release. Heavy: meant for GitHub Actions.
# Usage: build.sh <key> <output folder>   (the key goes into the file names)
set -euo pipefail
key=$1
mkdir -p "$2"
out=$(realpath "$2")
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

docker buildx build --platform linux/arm64 --output "type=local,dest=$tmp" .
version=$(basename "$tmp"/source/mpd-*.tar.xz .tar.xz) # mpd-0.25.3

cp runtime-packages.txt "$tmp/bin/"
tar cJf "$out/${version}-${key}_linux_arm64.tar.xz" -C "$tmp/bin" .
mkdir "$tmp/source/mpd-build"
git archive HEAD . | tar x -C "$tmp/source/mpd-build"
tar cf "$out/${version}-${key}_source.tar" -C "$tmp/source" .
