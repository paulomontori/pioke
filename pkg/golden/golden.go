// Package golden compares test results with snapshots kept in testdata/golden, to show what changed
// in each song. Only tests use it.
//
// To accept an intentional change, run the tests with PIOKE_UPDATE_GOLDEN=1 and review the diff.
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

// Songs returns the path of every song that comes with the repository.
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
		t.Fatalf("no songs found in %s", root)
	}
	slices.Sort(songs)
	return songs
}

// Lyric prepares a piece of lyrics for the snapshot. The JSON and YAML songs may be copyrighted
// (see packaging/build.sh), so only a code that changes with the text is kept for them.
func Lyric(songPath, text string) string {
	if ext := filepath.Ext(songPath); ext == ".json" || ext == ".yaml" {
		return fmt.Sprintf("%.4x", sha256.Sum256([]byte(text)))
	}
	return fmt.Sprintf("%q", text)
}

// Check compares got with the snapshot of songPath in the package being tested.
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

// Compare is Check without the option to update the snapshot: for checking a second path against
// it.
func Compare(t testing.TB, songPath, got string) {
	t.Helper()
	path := snapshotPath(songPath)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing snapshot (run with %s=1 to create it): %v", updateEnv, err)
	}
	// Git may change the line endings on Windows.
	want := strings.ReplaceAll(string(data), "\r\n", "\n")
	if got == want {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		if a, b := lineAt(g, i), lineAt(w, i); a != b {
			t.Errorf("%s, line %d:\n  now:    %s\n  before: %s\n(if the change is intentional, run with %s=1)", path, i+1, a, b, updateEnv)
			return
		}
	}
}

func lineAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(end)"
}
