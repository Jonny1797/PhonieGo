#!/bin/bash
# trim.sh <step>: apply one boot-time trim on the TEST card (as root). Steps are cumulative.
set -eu
cfg=/boot/firmware/config.txt; cmd=/boot/firmware/cmdline.txt; gen=/etc/systemd/system-generators
mkdir -p $gen
case $1 in
  cloud-init) touch /etc/cloud/cloud-init.disabled; ln -sf /dev/null $gen/cloud-init-generator ;;
  swap) ln -sf /dev/null $gen/rpi-swap-generator; ln -sf /dev/null $gen/zram-generator ;;
  sound-modules) printf 'snd_soc_bcm2835_i2s\nsnd_soc_max98357a\nsnd_soc_simple_card\nspi_bcm2835\nspidev\n' > /etc/modules-load.d/boot-test.conf ;;
  hardware)
    sed -i -E 's/^(dtparam=audio=on|camera_auto_detect=1|display_auto_detect=1|dtoverlay=vc4-kms-v3d|max_framebuffers=2)$/#trim \1/' $cfg
    printf 'dtoverlay=disable-bt\ndisable_splash=1\nboot_delay=0\n' >> $cfg ;;
  generators) for g in systemd-hibernate-resume-generator systemd-gpt-auto-generator systemd-sysv-generator \
      systemd-debug-generator systemd-cryptsetup-generator systemd-veritysetup-generator systemd-integritysetup-generator; do
      ln -sf /dev/null $gen/$g; done ;;
  services) systemctl disable NetworkManager-wait-online keyboard-setup console-setup e2scrub_reap bluetooth \
      rpi-eeprom-update udisks2 systemd-pstore ;;
  quiet) cp $cmd $cmd.orig; sed -i -E 's/console=serial0,115200 ?//; s/ ?resize( |$)/\1/; s/$/ quiet loglevel=3/' $cmd ;;
  initramfs) sed -i 's/^auto_initramfs=1/auto_initramfs=0/' $cfg ;;
  *) echo "unknown step $1"; exit 1 ;;
esac
sync
