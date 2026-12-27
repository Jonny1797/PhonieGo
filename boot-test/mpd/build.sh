#!/bin/bash
# Gentle build: capped CPU and memory, paused while the CPU is hot. Resumable.
set -euo pipefail
cd "$(dirname "$0")"
docker build -q -t boot-test-mpd .
mkdir -p ../out
name=boot-test-build
docker rm -f $name >/dev/null 2>&1 || true
docker run -d --name $name --cpus 1.5 --memory 4g -v boot-test-build:/build -v "$PWD:/work:ro" -v "$PWD/../out:/out" \
  boot-test-mpd sh -c "/work/build-mpd.sh && /work/test-formats.sh m4a && /work/test-formats.sh nom4a; r=\$?; chown -R $(id -u):$(id -g) /out; exit \$r" >/dev/null
zone=$(grep -l x86_pkg_temp /sys/class/thermal/*/type); zone=${zone%type}temp
max=0; paused=0
while [ "$(docker inspect -f '{{.State.Status}}' $name)" != exited ]; do
  t=$(($(cat "$zone") / 1000)); ((t > max)) && max=$t
  if ((t > 75 && !paused)); then docker pause $name >/dev/null; paused=1; echo "paused at $t C"
  elif ((t < 60 && paused)); then docker unpause $name >/dev/null; paused=0; fi
  sleep 2
done
docker logs $name 2>&1 | grep -vE '^\[[0-9]+/[0-9]+\] (Compiling|Linking static)' | tail -60
echo "peak ${max} C, exit $(docker inspect -f '{{.State.ExitCode}}' $name)"
