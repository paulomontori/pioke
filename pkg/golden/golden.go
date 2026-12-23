// Package golden compara o resultado dos testes com retratos guardados em testdata/golden, para
// mostrar o que mudou em cada música. Só é usado por testes.
//
// Para aceitar uma mudança intencional, rode os testes com PIOKE_UPDATE_GOLDEN=1 e revise o diff.
package golden

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const updateEnv = "PIOKE_UPDATE_GOLDEN"

// Songs retorna o caminho de todas as músicas que vêm no repositório.
func Songs(t testing.TB) []string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	var songs []string
	for _, dir := range []string{"songs", "examples"} {
		for _, ext := range []string{"json", "yaml", "musicxml", "mxl", "kar"} {
			found, err := filepath.Glob(filepath.Join(root, dir, "*."+ext))
			if err != nil {
				t.Fatal(err)
			}
			songs = append(songs, found...)
		}
	}
	if len(songs) == 0 {
		t.Fatalf("nenhuma música encontrada em %s", root)
	}
	slices.Sort(songs)
	return songs
}

// Lyric prepara um trecho de letra para o retrato. As músicas em JSON e YAML podem ter direitos
// autorais (ver packaging/build.sh), então delas só fica um código que muda se o texto mudar.
func Lyric(songPath, text string) string {
	if ext := filepath.Ext(songPath); ext == ".json" || ext == ".yaml" {
		return fmt.Sprintf("%.4x", sha256.Sum256([]byte(text)))
	}
	return fmt.Sprintf("%q", text)
}

// Check compara got com o retrato de songPath no pacote em teste.
func Check(t testing.TB, songPath, got string) {
	t.Helper()
	path := snapshotPath(songPath)
	if os.Getenv(updateEnv) != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Compare(t, songPath, got)
}

func snapshotPath(songPath string) string {
	name := filepath.Base(filepath.Dir(songPath)) + "_" + filepath.Base(songPath) + ".txt"
	return filepath.Join("testdata", "golden", name)
}

// Compare é Check sem a opção de atualizar o retrato: para conferir um segundo caminho contra ele.
func Compare(t testing.TB, songPath, got string) {
	t.Helper()
	path := snapshotPath(songPath)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("retrato ausente (rode com %s=1 para criar): %v", updateEnv, err)
	}
	// O git pode trocar as quebras de linha no Windows.
	want := strings.ReplaceAll(string(data), "\r\n", "\n")
	if got == want {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		if a, b := lineAt(g, i), lineAt(w, i); a != b {
			t.Errorf("%s, linha %d:\n  agora: %s\n  antes: %s\n(se a mudança é intencional, rode com %s=1)", path, i+1, a, b, updateEnv)
			return
		}
	}
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(fim)"
}
