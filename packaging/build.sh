#!/usr/bin/env bash
# Builds in dist/ the ready-made PioKe package for the system it runs on: program, songs and licenses.
# Usage: packaging/build.sh <version>   (e.g. packaging/build.sh v1.0.0)
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?give the version}
goos=$(go env GOOS)
arch=$(go env GOARCH)
[ "$arch" = amd64 ] && arch=x64
name="pioke-$version-$goos-$arch"
dir="dist/$name"
rm -rf "$dir"
mkdir -p "$dir/songs" "$dir/licenses"

exe=pioke
flags="-s -w -X pioke/pkg/cli.version=$version -X pioke/pkg/cli.defaultUI=gui"
if [ "$goos" = windows ]; then
	exe=pioke.exe
	flags="$flags -extldflags=-static" # without depending on the compiler's DLLs
fi
CGO_ENABLED=1 go build -trimpath -ldflags "$flags" -o "$dir/$exe" .

# Only the scores listed in CREDITOS.md, all in the public domain. The .json and .yaml files in songs/
# are examples of the format and have lyrics that are still protected.
cp songs/*.musicxml songs/*.mxl songs/CREDITOS.md "$dir/songs/"

cp packaging/README.txt "$dir/"
cp LICENSE "$dir/licenses/PioKe.txt"
cp pkg/soundfont/LICENSE-FluidR3.txt pkg/ui/gui/assets/emoji/LICENSE-NotoEmoji.txt "$dir/licenses/"
cp "$(go env GOROOT)/LICENSE" "$dir/licenses/Go.txt"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' . | sort -u | tr '\\' '/' |
	while IFS='|' read -r module path; do
		[ -n "$module" ] || continue
		files=$(find "$path" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \))
		# It states the MIT license only in the README.
		[ "$module" = github.com/mattn/go-localereader ] && files="$path/README.md"
		if [ -z "$files" ]; then
			echo "no license: $module" >&2
			exit 1
		fi
		while IFS= read -r file; do
			cp "$file" "$dir/licenses/${module//\//_}-$(basename "$file")"
		done <<<"$files"
	done

cd dist
if [ "$goos" = windows ]; then
	sed -i 's/$/\r/' "$name/README.txt"
	7z a -bso0 "$name.zip" "$name"
else
	tar czf "$name.tar.gz" "$name"
fi
rm -rf "$name"
ls -l
