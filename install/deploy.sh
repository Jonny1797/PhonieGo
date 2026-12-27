#!/bin/bash
# Builds PhonieGo from this folder, copies it to an installed box and restarts it there.
# Usage: install/deploy.sh [user@]box    such as: install/deploy.sh pi@phoniego.local
set -euo pipefail
[ $# = 1 ] || { sed -n '2,3s/^# //p' "$0" >&2; exit 2; }
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$tmp/phoniego" ./cmd/phoniego
scp "$tmp/phoniego" "$1:phoniego.new"
# -t: sudo may ask for a password. The program is replaced in one step, so it can run meanwhile.
ssh -t "$1" 'set -e
sudo install -m 755 phoniego.new /opt/phoniego/phoniego.new
rm phoniego.new
sudo sync /opt/phoniego/phoniego.new
sudo mv /opt/phoniego/phoniego.new /opt/phoniego/phoniego
sudo systemctl restart phoniego
sleep 3
systemctl is-active --quiet phoniego && [ "$(systemctl show -p NRestarts --value phoniego)" = 0 ] && echo "PhonieGo is running." ||
    { journalctl -u phoniego -n 20 --no-pager; echo "PhonieGo does not run."; exit 1; }'
