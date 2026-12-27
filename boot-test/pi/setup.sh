#!/bin/bash
# Run as root on the TEST card's system, from the copied directory:
#   ./setup.sh [m4a|nom4a]
set -euo pipefail
cd "$(dirname "$0")"
variant=${1:-m4a}
# Pins as on the working box: GPIO 8 enables the amp, so the reader's chip select moves to GPIO 7.
amp=8 cs=7 rst=25
apt-get update
apt-get install -y --no-install-recommends libfmt10 libasound2t64 libmad0 libid3tag0 \
    libflac14 libvorbis0a libvorbisfile3 libogg0 libopus0
install -d /opt/boot-test
install -m755 "mpd-$variant" /opt/boot-test/mpd
install -m755 boottest cold.sh /opt/boot-test/
install -m644 mpd.conf startup.mp3 /opt/boot-test/
install -m644 boot-test-*.service /etc/systemd/system/
cfg=/boot/firmware/config.txt
if ! grep -q '# boot-test' $cfg; then
    cp $cfg $cfg.orig
    printf '\n[all]\n# boot-test\ndtparam=spi=on\ndtoverlay=max98357a,sdmode-pin=%s\ndtoverlay=spi0-1cs,cs0_pin=%s\ngpio=%s=op,dh\n' "$amp" "$cs" "$rst" >> $cfg
fi
systemctl daemon-reload
systemctl enable boot-test-mpd boot-test-player boot-test-cold
if ldd /opt/boot-test/mpd | grep 'not found'; then exit 1; fi
echo "Done. Reboot to measure; times land in /opt/boot-test/times.log"
