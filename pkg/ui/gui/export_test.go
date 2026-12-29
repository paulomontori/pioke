package gui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pioke/pkg/playback"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

func TestExportSong(t *testing.T) {
	const songs = "../../../songs"
	library := song.NewLibrary(songs)
	dir := filepath.Join(t.TempDir(), "exports")
	opts := playback.Options{Timbre: synth.TimbreAdditive}

	path, err := exportSong(library, songs+"/marcha-soldado.musicxml", dir, opts, make(chan struct{}))
	if err != nil || path != filepath.Join(dir, "Marcha Soldado.mp3") {
		t.Fatalf("exported to %q (err %v)", path, err)
	}

	// Giving up leaves no file behind and does not touch the previous one.
	cancelled := make(chan struct{})
	close(cancelled)
	if _, err := exportSong(library, songs+"/marcha-soldado.musicxml", dir, opts, cancelled); !errors.Is(err, errCancelled) {
		t.Errorf("a cancelled export returned %v", err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("expected only the first file, there are %d", len(files))
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}
