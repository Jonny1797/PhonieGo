#!/bin/bash
# Counts down /opt/boot-test/cold-left. The last run stays on, so the box is reachable again.
set -eu
f=/opt/boot-test/cold-left
sleep 10
left=$(($(cat $f) - 1))
if [ "$left" -gt 0 ]; then echo $left > $f; sync; systemctl poweroff; else rm $f; fi
