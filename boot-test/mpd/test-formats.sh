#!/bin/bash
# test-formats.sh <variant>: decode one generated file per format under qemu, using the null output.
set -eu
mkdir -p /t/music; cd /t
gen() { ffmpeg -v error -y -f lavfi -i sine=440:duration=2 -ac 2 "$@"; }
gen music/a.mp3; gen -c:a aac music/a.m4a; gen music/a.flac
gen -c:a libvorbis music/a.ogg; gen -c:a libopus music/a.opus
v=$1
  qemu-aarch64 /out/mpd-$v --version | sed -n '1p;/Decoder/,/Filter/p' | tee /out/version-$v.txt
  printf 'music_directory "/t/music"\nbind_to_address "/t/s-%s"\nlog_file "/t/log-%s"\naudio_output {\n type "null"\n name "n"\n}\n' $v $v > conf-$v
  qemu-aarch64 /out/mpd-$v --no-daemon conf-$v & pid=$!
  for i in $(seq 50); do [ -S s-$v ] && break; sleep .2; done
  cmd() { printf '%s\nclose\n' "$1" | timeout 10 perl -MIO::Socket::UNIX -e '$s=IO::Socket::UNIX->new(Peer=>$ARGV[0]) or die; print $s join("",<STDIN>); $s->flush; print while <$s>' "/t/s-$v"; }
  cmd update >/dev/null; sleep 3
  for f in mp3 m4a flac ogg opus; do
    cmd clear >/dev/null; cmd "add a.$f" >/dev/null; cmd play >/dev/null; sleep 1
    st=$(cmd status | grep -E '^(state|elapsed|audio|error)' | tr '\n' ' ')
    echo "$v $f: ${st:-no status}" | tee -a /out/formats-$v.txt
  done
  kill $pid; wait $pid || true
