#!/bin/bash
# summary.sh [times.log]: runs, median and worst per milestone, in seconds since kernel start
grep -v '^#' "${1:-/opt/boot-test/times.log}" | sort -t$'\t' -k2,2 -k1,1n | awk -F'\t' '
function out() { if (n) { m = n%2 ? v[(n+1)/2] : (v[n/2]+v[n/2+1])/2; printf "%-16s n=%-3d median %6.2f  worst %6.2f\n", k, n, m, v[n] } }
$2 != k { out(); n=0; k=$2 } { v[++n]=$1 } END { out() }'
