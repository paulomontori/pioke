package playback

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"pioke/pkg/audio"
	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

// maxRecordings is the maximum number of recordings kept in recordings/. When a new one is saved,
// the oldest (by modification date) are deleted until the limit is met, so that test recordings do
// not pile up on disk.
const maxRecordings = 10

// RecordingMeta describes a microphone recording saved along with a playback session. It is enough
// to later align the singing with the song's expected timeline (offset between the start of the
// recording and the actual start of the playback) and to reproduce it with the right context (which
// song and which timbre were playing).
type RecordingMeta struct {
	SongFile   string `json:"song_file"`
	SongTitle  string `json:"song_title,omitempty"`
	SongArtist string `json:"song_artist,omitempty"`
	Timbre     string `json:"timbre"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
	// NoGuide says that the guide melody was off. With the timbre, it allows rebuilding the audio
	// that played.
	NoGuide bool `json:"no_guide,omitempty"`
	// GuideVolume is the volume of the guide melody (see Options).
	GuideVolume int `json:"guide_volume,omitempty"`
	// Transpose and Speed are the key and speed the song was played at (see Options).
	Transpose int `json:"transpose,omitempty"`
	Speed     int `json:"speed,omitempty"`

	// RecordingStartedAt is the moment (RFC3339) when the microphone capture actually started.
	RecordingStartedAt string `json:"recording_started_at"`

	// PlaybackOffsetMS is how many milliseconds after the start of the recording the song actually
	// began to play: moment 0 of the song's timeline corresponds to this offset within the recorded
	// WAV, not to the start of the file.
	PlaybackOffsetMS int64 `json:"playback_offset_ms"`

	// StoppedAtMS is the point of the song where it was interrupted; 0 if it played to the end.
	StoppedAtMS int64 `json:"stopped_at_ms,omitempty"`
}

// startRecording starts the microphone capture, if requested; it returns nil without an error when
// record is false. Failures to start the capture (e.g. no microphone available) are reported but do
// not interrupt the playback: singing without recording is still better than not playing the song.
func startRecording(record bool) (*audio.MicRecorder, time.Time) {
	if !record {
		return nil, time.Time{}
	}
	rec, err := audio.NewMicRecorder(synth.SampleRate)
	if err != nil {
		fmt.Printf(i18n.T("\n[recording] warning: could not use the microphone (%v). The song will play normally, without recording.\n"), err)
		return nil, time.Time{}
	}
	return rec, time.Now()
}

// Recording is the singing recorded during a song, ready to be scored.
type Recording struct {
	Song     *model.Karaoke
	PCM      []byte // mono, 16 bits, synth.SampleRate
	OffsetMS int64  // see RecordingMeta.PlaybackOffsetMS
	Playback []byte // the audio that played during the recording, stereo PCM

	StoppedAtMS int64 // see RecordingMeta.StoppedAtMS
}

// Score rates the recording at the given difficulty, up to where the song played. It may take a few
// seconds: do not call it in the loop of a graphical interface.
func (r *Recording) Score(preset scoring.ScoringPreset) scoring.Result {
	return scoring.Score(Until(r.Song, r.StoppedAtMS), r.PCM, synth.SampleRate, r.OffsetMS, preset, r.Playback)
}

// finishRecording stops the capture, saves the WAV + metadata in recordings/ and returns the
// recording, or nil if nothing was recorded. An error while saving does not prevent the scoring.
func finishRecording(rec *audio.MicRecorder, recordStart time.Time, offsetMS, stoppedAtMS int64, s *model.Karaoke, playback []byte, opts Options) *Recording {
	if rec == nil {
		return nil
	}
	pcm := rec.Stop()
	if len(pcm) == 0 {
		fmt.Println(i18n.T("\n[recording] no audio was picked up from the microphone."))
		return nil
	}
	saveRecording(pcm, recordStart, offsetMS, stoppedAtMS, s, opts)
	return &Recording{Song: s, PCM: pcm, OffsetMS: offsetMS, Playback: playback, StoppedAtMS: stoppedAtMS}
}

// saveRecording saves the WAV + metadata. opts.SongFile goes in the metadata so that the expected
// timeline can be reloaded later.
func saveRecording(pcm []byte, recordStart time.Time, offsetMS, stoppedAtMS int64, s *model.Karaoke, opts Options) {
	if err := os.MkdirAll("recordings", 0o755); err != nil {
		fmt.Printf(i18n.T("\n[recording] error creating the recordings/ folder: %v\n"), err)
		return
	}

	slug := slugify(s.Title)
	if slug == "" {
		slug = "song"
	}
	base := fmt.Sprintf("recordings/%s_%s", slug, recordStart.Format("20060102-150405"))

	wavPath := base + ".wav"
	if err := audio.WriteWAV(wavPath, pcm, synth.SampleRate, 1); err != nil {
		fmt.Printf(i18n.T("\n[recording] error saving the WAV: %v\n"), err)
		return
	}

	meta := RecordingMeta{
		SongFile:           opts.SongFile,
		SongTitle:          s.Title,
		SongArtist:         s.Artist,
		Timbre:             string(opts.Timbre),
		SampleRate:         synth.SampleRate,
		Channels:           1,
		NoGuide:            opts.NoGuide,
		GuideVolume:        opts.GuideVolume,
		Transpose:          opts.Transpose,
		Speed:              opts.Speed,
		RecordingStartedAt: recordStart.Format(time.RFC3339),
		PlaybackOffsetMS:   offsetMS,
		StoppedAtMS:        stoppedAtMS,
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		fmt.Printf(i18n.T("\n[recording] error encoding the metadata: %v\n"), err)
		return
	}
	metaPath := base + ".json"
	if err := os.WriteFile(metaPath, metaBytes, 0o644); err != nil {
		fmt.Printf(i18n.T("\n[recording] error saving the metadata: %v\n"), err)
		return
	}

	fmt.Printf(i18n.T("\nRecording saved to %s (metadata in %s)\n"), wavPath, metaPath)

	enforceRecordingLimit("recordings")
}

// enforceRecordingLimit keeps at most maxRecordings recordings in dir, deleting the oldest ones (by
// the modification date of the .wav) when the limit is exceeded. Each recording is a <base>.wav +
// <base>.json pair with the same base name (see saveRecording); the two files of the pair are
// always removed together.
func enforceRecordingLimit(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	type recording struct {
		base    string
		modTime time.Time
	}
	var recs []recording
	for _, e := range entries {
		if e.IsDir() || strings.ToLower(filepath.Ext(e.Name())) != ".wav" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		recs = append(recs, recording{
			base:    strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())),
			modTime: info.ModTime(),
		})
	}

	if len(recs) <= maxRecordings {
		return
	}

	sort.Slice(recs, func(i, j int) bool { return recs[i].modTime.Before(recs[j].modTime) })

	excess := len(recs) - maxRecordings
	for _, r := range recs[:excess] {
		_ = os.Remove(filepath.Join(dir, r.base+".wav"))
		_ = os.Remove(filepath.Join(dir, r.base+".json"))
	}
	fmt.Printf(i18n.T("[recording] limit of %d recordings reached: %d of the oldest removed from %s/\n"), maxRecordings, excess, dir)
}

// slugify turns a song title into a safe and readable file name: accented letters become the base
// letter (e.g. "Parabéns" -> "parabens", not "parab-ns"), lower case, only letters/digits/hyphens.
func slugify(title string) string {
	ascii, _, err := transform.String(
		transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC),
		title,
	)
	if err != nil {
		ascii = title
	}

	var b strings.Builder
	lastDash := true // avoids a duplicated/leading hyphen
	for _, r := range strings.ToLower(ascii) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
