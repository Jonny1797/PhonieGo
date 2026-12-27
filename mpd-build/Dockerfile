# Slim MPD for 64-bit Raspberry Pi OS Lite (Trixie). Needs an arm64 machine: run build.sh in GitHub Actions.
FROM scratch AS sources
ADD --checksum=sha256:3903a4e4f10e2026a29ce120bdb2ecd55a8318f435387131faea54e5deeda95c \
    https://www.musicpd.org/download/mpd/0.25/mpd-0.25.3.tar.xz /
ADD --checksum=sha256:d1406dea139dba8b99409d78222272fe25fe30cc5dad7e11c70874f45e4ed17f \
    https://ffmpeg.org/releases/ffmpeg-7.1.6.tar.xz /

FROM debian:trixie AS build
RUN apt-get update && apt-get install -y --no-install-recommends \
    xz-utils make gcc g++ libc6-dev pkgconf meson ninja-build \
    libfmt-dev libasound2-dev libmad0-dev libid3tag0-dev libflac-dev libvorbis-dev libogg-dev libopus-dev
WORKDIR /src
COPY --from=sources / /src/
RUN mkdir mpd ffmpeg \
 && tar xf mpd-*.tar.xz -C mpd --strip-components=1 \
 && tar xf ffmpeg-*.tar.xz -C ffmpeg --strip-components=1

# Static FFmpeg with just the M4A demuxer and AAC decoder: MPD's own faad plugin only reads raw .aac.
RUN cd ffmpeg && ./configure --prefix=/opt/ffmpeg --disable-everything --disable-autodetect --disable-programs --disable-doc \
    --disable-network --disable-avdevice --disable-avfilter --disable-swscale --disable-swresample \
    --enable-static --disable-shared --enable-pic --enable-demuxer=mov --enable-decoder=aac --enable-parser=aac \
    --enable-protocol=file && make -j"$(nproc)" && make install

RUN cd mpd && meson setup /build --buildtype=release -Db_ndebug=true \
    --wrap-mode=nofallback --prefix=/usr/local --sysconfdir=/etc -Dauto_features=disabled \
    -Dpkg_config_path=/opt/ffmpeg/lib/pkgconfig -Dffmpeg=enabled \
    -Dalsa=enabled -Dmad=enabled -Dflac=enabled -Dvorbis=enabled -Dopus=enabled -Did3tag=enabled \
    -Dhtml_manual=false -Dmanpages=false -Dneighbor=false -Dcue=false -Ddsd=false -Dupnp=disabled -Dzeroconf=disabled \
    -Dwave_encoder=false -Dfifo=false -Dhttpd=false -Dpipe=false -Drecorder=false -Dsnapcast=false \
 && ninja -C /build mpd && mkdir /out && strip -o /out/mpd /build/mpd && cp COPYING /out/

FROM scratch
COPY --from=build /out/ /bin/
COPY --from=sources / /source/
