package cli

import (
	"os"
	"path/filepath"
	"strings"

	"pioke/pkg/i18n"
	"pioke/pkg/profile"
)

// language decides the language before anything else, because the help and the errors of the command line
// itself depend on it: the -lang flag or, without it, the choice saved by the window's settings.
func language(args []string) i18n.Lang {
	for i, arg := range args {
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if name == arg || name != "lang" {
			continue
		}
		if !hasValue && i+1 < len(args) {
			value = args[i+1]
		}
		if lang, err := i18n.Parse(value); err == nil {
			return lang
		}
	}
	return savedLanguage()
}

func savedLanguage() i18n.Lang {
	for _, dir := range appDirs() {
		// Read only what exists: Load moves an unreadable file away, and that is for the window to report.
		if lang, ok := profile.Language(filepath.Join(dir, profile.FileName)); ok {
			return lang
		}
	}
	return i18n.English
}

// appDirs are the folders where the person's files may be: the current one and the program's.
func appDirs() []string {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	return dirs
}
