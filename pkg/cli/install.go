package cli

import (
	"os"
	"path/filepath"
)

// Filled in when the ready-made packages are built (see packaging/build.sh).
var (
	version = "dev"
	// defaultUI is the interface for someone who opens the program without saying anything. In the
	// ready-made packages it is the window, so that a double click works.
	defaultUI = uiTUI
)

// enterAppDir goes to the program's folder if the current one does not have the songs: a double
// click can open the program anywhere. The recordings/ and exports/ folders then end up next to it.
func enterAppDir() error {
	exe, err := os.Executable()
	if err != nil {
		return nil // without knowing where the program is, stay where we are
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

// localFontName is an optional SoundFont that replaces the built-in instruments without needing a
// flag. The name is Portuguese because people already have the file in place.
const localFontName = "instrumentos.sf2"

// localFont returns the full path of localFontName, in the current folder or the program's, or ""
// if there is none.
func localFont() string {
	return findLocalFont(appDirs())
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
