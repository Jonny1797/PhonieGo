# Throwaway: toolchain, sources and mini FFmpeg for the arm64 Trixie build. Use build.sh.
FROM debian:trixie AS base
RUN dpkg --add-architecture arm64 && apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl xz-utils make file crossbuild-essential-arm64 pkgconf meson ninja-build ffmpeg qemu-user \
    libfmt-dev:arm64 libasound2-dev:arm64 libmad0-dev:arm64 libid3tag0-dev:arm64 \
    libflac-dev:arm64 libvorbis-dev:arm64 libogg-dev:arm64 libopus-dev:arm64
# FFmpeg's configure and MPD's code generator need compilers for the build machine too
RUN apt-get install -y --no-install-recommends gcc g++ libc6-dev
WORKDIR /src
RUN curl -sfLO https://www.musicpd.org/download/mpd/0.25/mpd-0.25.3.tar.xz \
 && curl -sfLO https://ffmpeg.org/releases/ffmpeg-7.1.6.tar.xz \
 && echo "3903a4e4f10e2026a29ce120bdb2ecd55a8318f435387131faea54e5deeda95c  mpd-0.25.3.tar.xz" | sha256sum -c \
 && echo "d1406dea139dba8b99409d78222272fe25fe30cc5dad7e11c70874f45e4ed17f  ffmpeg-7.1.6.tar.xz" | sha256sum -c \
 && tar xf mpd-0.25.3.tar.xz && mkdir ffmpeg && tar xf ffmpeg-7.1.6.tar.xz -C ffmpeg --strip-components=1

RUN cd ffmpeg && ./configure --prefix=/opt/ffmpeg --enable-cross-compile --arch=aarch64 --target-os=linux \
    --cross-prefix=aarch64-linux-gnu- --disable-everything --disable-autodetect --disable-programs --disable-doc \
    --disable-network --disable-avdevice --disable-avfilter --disable-swscale --disable-swresample \
    --enable-static --disable-shared --enable-pic --enable-demuxer=mov --enable-decoder=aac --enable-parser=aac \
    --enable-protocol=file && make -j$(nproc) && make install
