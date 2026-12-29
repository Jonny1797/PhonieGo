#!/bin/bash
# Measures how long an installed box takes from kernel start to the startup sound, over several cold boots.
# Usage: install/boot-time.sh [user@]box [boots]    such as: install/boot-time.sh pi@phoniego.local 5
# It switches the box off each time and asks you to switch it on again. See docs/boot-time.md.
# shellcheck disable=SC2016 # the commands in single quotes are for the box
set -euo pipefail
[ $# = 1 ] || [ $# = 2 ] || { sed -n '2,4s/^# //p' "$0" >&2; exit 2; }
box=$1 boots=${2:-5} limit=7
[[ $boots =~ ^[1-9][0-9]*$ ]] && [ "$boots" -ge 5 ] || { echo "measure at least 5 boots, not $boots" >&2; exit 2; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

on_box() { ssh -o ConnectTimeout=5 "$box" "$1"; }
boot_id() { on_box 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null; }

# startup_line prints the times that the program logged first since the box was switched on.
startup_line() {
    on_box 'for try in $(seq 30); do
    line=$(journalctl -u phoniego -b --no-pager -o cat | grep -m 1 "startup sound playing") && { echo "$line"; exit; }
    sleep 1
done; exit 1' || {
        echo "The log has no startup time. Is the startup sound turned on, and this version of PhonieGo installed?" >&2
        exit 1
    }
}

# median_worst prints the median and the highest of the numbers on its input.
median_worst() {
    sort -n | awk '{ v[NR] = $1 } END { printf "%.2f %.2f\n", NR % 2 ? v[(NR + 1) / 2] : (v[NR / 2] + v[NR / 2 + 1]) / 2, v[NR] }'
}

id=$(boot_id) || { echo "can't reach $box" >&2; exit 1; }
for ((n = 1; n <= boots; n++)); do
    echo "== Boot $n of $boots: switching the box off"
    # sudo may ask for a password. The connection can end before the command does: ssh then returns 255.
    ssh -t "$box" 'sudo systemctl poweroff' || [ $? = 255 ] || { echo "can't switch $box off" >&2; exit 1; }
    echo "   When it is off, cut the power for a few seconds and switch it on. Waiting for it ..."
    until new=$(boot_id) && [ "$new" != "$id" ]; do sleep 2; done
    id=$new
    line=$(startup_line)
    echo "   ${line#* startup sound }"
    # "... playing 5.22 s after kernel start (program 4.83, MPD 5.14, sound card 5.15)"
    sed -E 's/.*playing ([0-9.]+) s .*\(program ([0-9.]+), MPD ([0-9.]+), sound card ([0-9.]+)\).*/\2 \3 \4 \1/' \
        <<<"$line" >>"$tmp/times"
done

echo
echo "Seconds from kernel start, $boots cold boots:"
echo
echo "| Milestone | Median | Worst |"
echo "|---|---|---|"
column=0
for name in "Program starts" "MPD ready" "Sound card ready" "Startup sound playing"; do
    column=$((column + 1))
    read -r median worst < <(awk -v c=$column '{ print $c }' "$tmp/times" | median_worst)
    echo "| $name | $median | $worst |"
done
echo
on_box 'echo "Library: $(find /data/music -type f | wc -l) files, $(du -sh /data/music | cut -f 1)"
free -m | awk "/^Mem:/ { print \"Memory: \" \$3 \" of \" \$2 \" MB used, \" \$7 \" MB available\" } /^Swap:/ { print \"Swap: \" \$3 \" of \" \$2 \" MB used\" }"
for p in phoniego mpd; do awk -v p=$p "/^VmRSS:/ { print p \": \" int(\$2 / 1024) \" MB\" }" "/proc/$(pgrep -o -x $p)/status"; done
systemctl is-system-running --wait >/dev/null # systemd-analyze refuses while the system still starts
systemd-analyze | head -n 1
echo
echo "What the program waited for:"
systemd-analyze critical-chain --no-pager phoniego.service | tail -n +4'
echo
if awk -v m="$median" -v l=$limit 'BEGIN { exit !(m <= l) }'; then
    echo "The median of $median s is within $limit s."
else
    echo "The median of $median s is over $limit s."
    exit 1
fi
