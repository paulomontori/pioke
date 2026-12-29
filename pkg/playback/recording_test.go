package playback

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makeFakeRecording creates a <base>.wav + <base>.json pair in dir, with the modification date set
// explicitly (instead of depending on the resolution of the system clock between successive files,
// which may not be fine enough to guarantee the order).
func makeFakeRecording(t *testing.T, dir, base string, modTime time.Time) {
	t.Helper()
	for _, ext := range []string{".wav", ".json"} {
		path := filepath.Join(dir, base+ext)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("error creating %s: %v", path, err)
		}
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatalf("error setting the mtime of %s: %v", path, err)
		}
	}
}

func TestEnforceRecordingLimit_KeepsNewestUpToMax(t *testing.T) {
	dir := t.TempDir()

	base := time.Now()
	const total = maxRecordings + 3
	for i := range total {
		makeFakeRecording(t, dir, fmt.Sprintf("song_%02d", i), base.Add(time.Duration(i)*time.Minute))
	}

	enforceRecordingLimit(dir)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("error reading dir: %v", err)
	}

	var wavCount int
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".wav" {
			wavCount++
		}
	}
	if wavCount != maxRecordings {
		t.Fatalf("want %d recordings left, got %d", maxRecordings, wavCount)
	}

	// the 3 oldest (i=0,1,2) must have been removed, and each .json must have been removed along
	// with its .wav (no orphan files).
	for i := range 3 {
		name := fmt.Sprintf("song_%02d", i)
		if _, err := os.Stat(filepath.Join(dir, name+".wav")); !os.IsNotExist(err) {
			t.Errorf("old recording %s.wav should have been removed", name)
		}
		if _, err := os.Stat(filepath.Join(dir, name+".json")); !os.IsNotExist(err) {
			t.Errorf("orphan metadata: %s.json should have been removed along with the .wav", name)
		}
	}
}

func TestEnforceRecordingLimit_NoOpBelowLimit(t *testing.T) {
	dir := t.TempDir()
	base := time.Now()
	for i := range 3 {
		makeFakeRecording(t, dir, fmt.Sprintf("song_%02d", i), base.Add(time.Duration(i)*time.Minute))
	}

	enforceRecordingLimit(dir)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("error reading dir: %v", err)
	}
	if len(entries) != 6 { // 3 .wav+.json pairs
		t.Fatalf("want 6 files (none removed below the limit), got %d", len(entries))
	}
}
