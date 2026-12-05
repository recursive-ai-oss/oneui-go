#!/bin/bash
# Runs the library's fuzz targets two at a time, each with four workers, for
# $1 (default 3m) per target. The fuzz corpus lives in the Go build cache, so
# keep GOCACHE the same between runs to resume, and copy $GOCACHE/fuzz back
# to carry it to another machine. Crashers are written under the package's
# testdata/fuzz and listed at the end.
set -u
cd "$(dirname "$0")/.."
T=${1:-3m}
export GOTOOLCHAIN=local GOWORK=off CGO_ENABLED=0
export GOCACHE=${GOCACHE:-$PWD/.cache/gocache} GOMODCACHE=${GOMODCACHE:-$PWD/.cache/gomod} TMPDIR=${TMPDIR:-$PWD/.cache/tmp}
touch .cache/start 2>/dev/null || { mkdir -p .cache; touch .cache/start; }
mkdir -p "$GOCACHE" "$GOMODCACHE" "$TMPDIR" .cache/fuzzlogs
targets=(
	"./template FuzzParse" "./template FuzzParseCSS"
	"./changeset FuzzDecodeBinary" "./changeset FuzzDecodeJSON"
	"./dom FuzzCompile" "./dom FuzzApply"
	"./browser FuzzDecodeEvent" "./ui FuzzStyleSheetRule"
	"./ui FuzzParseLength" "./ui FuzzParseEasing"
	"./ui FuzzHex" "./ui/kit FuzzGraphemeBreaks"
)
run() {
	set -- $1
	local start end
	start=$(date +%s)
	go test "$1" -run '^$' -fuzz "^$2\$" -fuzztime "$T" -parallel 4 >".cache/fuzzlogs/$2.log" 2>&1
	local rc=$?
	end=$(date +%s)
	echo "$2 exit=$rc wall=$((end - start))s $(grep -c 'fuzz: elapsed' ".cache/fuzzlogs/$2.log") progress lines; last: $(grep 'fuzz: elapsed' ".cache/fuzzlogs/$2.log" | tail -1)"
}
for ((i = 0; i < ${#targets[@]}; i += 2)); do
	run "${targets[i]}" &
	run "${targets[i + 1]}" &
	wait
done
echo "--- crashers"
find . -path '*/testdata/fuzz/*' -newer .cache/start -type f 2>/dev/null
echo "--- failures"
grep -l 'FAIL\|panic' .cache/fuzzlogs/*.log 2>/dev/null
exit 0
