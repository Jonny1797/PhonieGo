#!/bin/bash
# Builds PhonieGo from this folder, copies it to an installed box and restarts it there.
# Usage: install/deploy.sh [user@]box    such as: install/deploy.sh pi@phoniego.local
set -euo pipefail
[ $# = 1 ] || { sed -n '2,3s/^# //p' "$0" >&2; exit 2; }
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$tmp/phoniego" ./cmd/phoniego
scp "$tmp/phoniego" "$1:/tmp/phoniego.new" # in memory: the home folder may be read-only
# -t: sudo may ask for a password. The program is replaced in one step, so it can run meanwhile.
ssh -t "$1" 'set -e
dir=$(readlink -f /opt/phoniego/current)
if findmnt -nO ro / >/dev/null; then
    # At the end, because the old program has to stop first.
    trap "sudo sync; sudo mount -o remount,ro / || echo \"The system is still writable, restart the box: sudo reboot\"" EXIT
    sudo mount -o remount,rw /
fi
sudo install -m 755 /tmp/phoniego.new "$dir/phoniego.new"
rm /tmp/phoniego.new
sudo sync "$dir/phoniego.new"
sudo mv "$dir/phoniego.new" "$dir/phoniego"
sudo systemctl restart phoniego
sleep 3
systemctl is-active --quiet phoniego && [ "$(systemctl show -p NRestarts --value phoniego)" = 0 ] && echo "PhonieGo is running." ||
    { journalctl -u phoniego -n 20 --no-pager; echo "PhonieGo does not run."; exit 1; }'
