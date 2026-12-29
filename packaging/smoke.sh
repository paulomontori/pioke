#!/usr/bin/env bash
# Checks a package from dist/ like someone who has just downloaded it: extracts it elsewhere and uses the
# program from there.
# Usage: packaging/smoke.sh <version>
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?give the version}
work=$(mktemp -d)
if [ "$(go env GOOS)" = windows ]; then
	7z x -bso0 "-o$work" dist/*.zip
	exe=pioke.exe
	run=()
else
	tar xzf dist/*.tar.gz -C "$work"
	exe=pioke
	run=(xvfb-run -a)
fi
app=$(echo "$work"/pioke-*)

test "$("${run[@]}" "$app/$exe" -version)" = "PioKe $version"

cd "$app"
for song in songs/*.musicxml songs/*.mxl; do
	"${run[@]}" "./$exe" -timbre additive -out "$work/test.wav" "$song" >/dev/null
done
"${run[@]}" "./$exe" -out "$work/test.mp3" songs/peixe-vivo-baiao.musicxml
test "$(wc -c <"$work/test.mp3")" -gt 500000

# The window has to open from any folder and stay open.
mkdir "$work/other"
cd "$work/other"
"${run[@]}" "$app/$exe" >"$work/window.log" 2>&1 &
pid=$!
sleep 15
if ! kill -0 $pid 2>/dev/null; then
	echo "the window closed by itself:" >&2
	cat "$work/window.log" >&2
	exit 1
fi
kill $pid
if grep "warning: \|error [a-z]*ing \|panic" "$work/window.log"; then
	exit 1
fi
echo "package checked"
