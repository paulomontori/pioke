#!/usr/bin/env bash
# Monta em dist/ o pacote pronto do PioKe para o sistema em que roda: programa, músicas e licenças.
# Uso: packaging/build.sh <versão>   (ex: packaging/build.sh v1.0.0)
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?informe a versão}
goos=$(go env GOOS)
arch=$(go env GOARCH)
[ "$arch" = amd64 ] && arch=x64
name="pioke-$version-$goos-$arch"
dir="dist/$name"
rm -rf "$dir"
mkdir -p "$dir/songs" "$dir/licencas"

exe=pioke
flags="-s -w -X pioke/pkg/cli.version=$version -X pioke/pkg/cli.defaultUI=gui"
if [ "$goos" = windows ]; then
	exe=pioke.exe
	flags="$flags -extldflags=-static" # sem depender das DLLs do compilador
fi
CGO_ENABLED=1 go build -trimpath -ldflags "$flags" -o "$dir/$exe" .

# Só as partituras listadas em CREDITOS.md, todas em domínio público. Os arquivos .json e .yaml de
# songs/ são exemplos do formato e têm letras ainda protegidas.
cp songs/*.musicxml songs/*.mxl songs/CREDITOS.md "$dir/songs/"

cp packaging/LEIA-ME.txt "$dir/"
cp LICENSE "$dir/licencas/PioKe.txt"
cp pkg/soundfont/LICENSE-FluidR3.txt pkg/ui/gui/assets/emoji/LICENSE-NotoEmoji.txt "$dir/licencas/"
cp "$(go env GOROOT)/LICENSE" "$dir/licencas/Go.txt"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' . | sort -u | tr '\\' '/' |
	while IFS='|' read -r module path; do
		[ -n "$module" ] || continue
		files=$(find "$path" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \))
		# Declara a licença MIT só no README.
		[ "$module" = github.com/mattn/go-localereader ] && files="$path/README.md"
		if [ -z "$files" ]; then
			echo "sem licença: $module" >&2
			exit 1
		fi
		while IFS= read -r file; do
			cp "$file" "$dir/licencas/${module//\//_}-$(basename "$file")"
		done <<<"$files"
	done

cd dist
if [ "$goos" = windows ]; then
	sed -i 's/$/\r/' "$name/LEIA-ME.txt"
	7z a -bso0 "$name.zip" "$name"
else
	tar czf "$name.tar.gz" "$name"
fi
rm -rf "$name"
ls -l
