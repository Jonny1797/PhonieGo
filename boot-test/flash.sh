#!/bin/bash
# Erases and flashes the checked spare card, then writes its first-boot settings.
# Refuses any disk that isn't that card. Asks for sudo and for the Wi-Fi password.
set -euo pipefail
cd "$(dirname "$0")"
img=out/2026-12-24-raspios-trixie-arm64-lite.img.xz
key=$HOME/.ssh/id_ed25519.pub
dev=${1:-/dev/sda}; name=$(basename "$dev")

[ "$(cat "/sys/block/$name/removable")" = 1 ] && [ "$(cat "/sys/block/$name/size")" = 62333952 ] \
  || { echo "$dev is not the 32 GB card, stopping."; exit 1; }
id=$(lsblk -dno PTUUID "$dev")
[ "$id" = 94a5fc24 ] || [ "${REFLASH:-}" = 1 ] \
  || { echo "$dev is not the card that was checked (id $id), stopping."; exit 1; }
[ -r "$key" ]
(cd out && sha256sum -c "$(basename "$img").sha256")

current=$(LC_ALL=C nmcli -t -f ACTIVE,SSID dev wifi list --rescan no | sed -n 's/^yes://p' | head -1)
read -rp "Wi-Fi name [$current]: " ssid; ssid=${ssid:-$current}
read -rsp "Wi-Fi password (not shown): " pass; echo
[ -n "$ssid" ] && [ ${#pass} -ge 8 ] || { echo "Wi-Fi name or password missing or too short."; exit 1; }

for p in "$dev"?*; do
  if findmnt "$p" >/dev/null; then udisksctl unmount -b "$p"; fi
done
echo "Erasing and writing $dev ..."
xz -dc "$img" | sudo dd of="$dev" bs=4M iflag=fullblock conv=fsync status=progress
echo "Verifying ..."
bytes=$(xz --robot -l "$img" | awk '/^totals/ {print $5}')
xz -dc "$img" | sudo cmp -n "$bytes" - "$dev"
sudo blockdev --rereadpt "$dev" || true
udevadm settle; sleep 2

boot=$(findmnt -no TARGET "${dev}1" || true)
if [ -z "$boot" ]; then udisksctl mount -b "${dev}1"; boot=$(findmnt -no TARGET "${dev}1"); fi
[ -f "$boot/config.txt" ]
export ssid pass key boot
python3 - <<'P'
import json, os, time
e = os.environ
q = json.dumps  # JSON strings are valid YAML
pub = open(e["key"]).read().strip()
open(e["boot"] + "/user-data", "w").write(f"""#cloud-config
hostname: phoniego-test
manage_etc_hosts: true
packages:
- avahi-daemon
timezone: Europe/Berlin
users:
- name: pi
  groups: users,adm,dialout,audio,netdev,video,plugdev,input,gpio,spi,i2c,render,sudo
  shell: /bin/bash
  lock_passwd: true
  sudo: ALL=(ALL) NOPASSWD:ALL
  ssh_authorized_keys:
  - {q(pub)}
enable_ssh: true
ssh_pwauth: false
""")
open(e["boot"] + "/network-config", "w").write(f"""network:
  version: 2
  wifis:
    wlan0:
      dhcp4: true
      regulatory-domain: "DE"
      access-points:
        {q(e["ssid"])}:
          password: {q(e["pass"])}
      optional: true
""")
open(e["boot"] + "/meta-data", "w").write(f"instance-id: phoniego-test-{int(time.time())}\n")
P
sync
for p in "$dev"?*; do
  if findmnt "$p" >/dev/null; then udisksctl unmount -b "$p"; fi
done
echo "Done. Take the card out, put it into the box and switch it on."
