package cli

import (
	"os"
	"path/filepath"
)

// Preenchidas na compilação dos pacotes prontos (ver packaging/build.sh).
var (
	version = "dev"
	// defaultUI é a interface de quem abre o programa sem dizer nada. Nos pacotes prontos é a janela,
	// para funcionar com um clique duplo.
	defaultUI = uiTUI
)

// enterAppDir vai para a pasta do programa se a pasta atual não tiver as músicas: um clique duplo pode
// abrir o programa em qualquer lugar. As pastas recordings/ e exports/ ficam então junto dele.
func enterAppDir() error {
	exe, err := os.Executable()
	if err != nil {
		return nil // sem saber onde o programa está, fica onde está
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return enterDirWithSongs(filepath.Dir(exe))
}

func enterDirWithSongs(dir string) error {
	if isDir(songsDir) || !isDir(filepath.Join(dir, songsDir)) {
		return nil
	}
	return os.Chdir(dir)
}

// localFontName é um SoundFont opcional que substitui os instrumentos embutidos sem precisar de flag.
const localFontName = "instrumentos.sf2"

// localFont retorna o caminho completo de localFontName, na pasta atual ou na do programa, ou "" se não
// houver.
func localFont() string {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	return findLocalFont(dirs)
}

func findLocalFont(dirs []string) string {
	for _, dir := range dirs {
		path, err := filepath.Abs(filepath.Join(dir, localFontName))
		if err != nil {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
