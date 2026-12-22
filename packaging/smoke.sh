#!/usr/bin/env bash
# Confere um pacote de dist/ como quem acabou de baixar: extrai em outro lugar e usa o programa de lá.
# Uso: packaging/smoke.sh <versão>
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?informe a versão}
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
	"${run[@]}" "./$exe" -timbre additive -out "$work/teste.wav" "$song" >/dev/null
done
"${run[@]}" "./$exe" -out "$work/teste.mp3" songs/peixe-vivo-baiao.musicxml
test "$(wc -c <"$work/teste.mp3")" -gt 500000

# A janela precisa abrir a partir de qualquer pasta e continuar aberta.
mkdir "$work/outra"
cd "$work/outra"
"${run[@]}" "$app/$exe" >"$work/janela.log" 2>&1 &
pid=$!
sleep 15
if ! kill -0 $pid 2>/dev/null; then
	echo "a janela fechou sozinha:" >&2
	cat "$work/janela.log" >&2
	exit 1
fi
kill $pid
if grep "aviso: \|erro ao \|panic" "$work/janela.log"; then
	exit 1
fi
echo "pacote conferido"
