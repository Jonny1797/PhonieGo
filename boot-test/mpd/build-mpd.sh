#!/bin/sh
# Runs in the container. Builds both variants one after the other in one build
# directory, so the second only recompiles what FFmpeg support changes.
set -eu
cd /src/mpd-0.25.3
[ -f /build/mpd/build.ninja ] || meson setup /build/mpd --cross-file /work/arm64.ini --buildtype=release -Db_ndebug=true \
  --wrap-mode=nofallback --prefix=/usr/local --sysconfdir=/etc -Dauto_features=disabled \
  -Dpkg_config_path=/opt/ffmpeg/lib/pkgconfig -Dffmpeg=enabled \
  -Dalsa=enabled -Dmad=enabled -Dflac=enabled -Dvorbis=enabled -Dopus=enabled -Did3tag=enabled \
  -Dhtml_manual=false -Dmanpages=false -Dneighbor=false -Dcue=false -Ddsd=false -Dupnp=disabled -Dzeroconf=disabled \
  -Dwave_encoder=false -Dfifo=false -Dhttpd=false -Dpipe=false -Drecorder=false -Dsnapcast=false
for v in m4a:enabled nom4a:disabled; do
  name=${v%:*}
  [ -f "/out/mpd-$name" ] && continue
  meson configure /build/mpd -Dffmpeg="${v#*:}"
  ninja -j2 -C /build/mpd mpd
  aarch64-linux-gnu-strip -o "/out/mpd-$name.tmp" /build/mpd/mpd
  mv "/out/mpd-$name.tmp" "/out/mpd-$name"
  ls -l "/out/mpd-$name"
  aarch64-linux-gnu-readelf -d "/out/mpd-$name" | grep NEEDED
done
