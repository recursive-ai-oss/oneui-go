#!/bin/bash
# Runs the benchmark group three times and records the machine around it:
# CPU, cores and load before, sampled every 5 s during, and after. Output goes
# to $OUT (default .cache/results next to this file): bench.txt for benchstat,
# machine.txt for the record.
set -u
cd "$(dirname "$0")"
OUT=${OUT:-$PWD/.cache/results}
COUNT=${COUNT:-3}
FILTER=${FILTER:-.}
export GOTOOLCHAIN=local GOWORK=$PWD/go.work CGO_ENABLED=0
export GOCACHE=${GOCACHE:-$PWD/.cache/gocache} GOMODCACHE=${GOMODCACHE:-$PWD/.cache/gomod} TMPDIR=${TMPDIR:-$PWD/.cache/tmp}
mkdir -p "$OUT" "$GOCACHE" "$GOMODCACHE" "$TMPDIR"
snap() {
	echo "== $1 $(date -u +%FT%TZ)"
	echo "loadavg: $(cat /proc/loadavg)"
	echo "running tasks: $(ps -eo stat= | grep -c '^R')"
}
{
	echo "go: $(go version)"
	echo "cpu: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2- | sed 's/^ //')"
	echo "logical cores: $(nproc)"
	echo "governor: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null || echo unknown)"
	echo "kernel: $(uname -sr)"
	snap before
} >"$OUT/machine.txt"
go test -c -o "$TMPDIR/bench.test" . || exit 1
"$TMPDIR/bench.test" -test.run '^TestOutputsAgree$' -test.v >"$OUT/correctness.txt" 2>&1 || { cat "$OUT/correctness.txt"; exit 1; }
(
	while :; do
		sleep 5
		snap during >>"$OUT/machine.txt"
	done
) &
sampler=$!
"$TMPDIR/bench.test" -test.run '^$' -test.bench "$FILTER" -test.benchmem -test.count "$COUNT" >"$OUT/bench.txt" 2>&1
rc=$?
kill $sampler 2>/dev/null
snap after >>"$OUT/machine.txt"
tail -3 "$OUT/bench.txt"
exit $rc
