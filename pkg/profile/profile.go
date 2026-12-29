// Package profile keeps, from one run to the next, the preferences and records of whoever uses
// PioKe.
package profile

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"pioke/pkg/i18n"
)

// FileName is the profile file, in the program's folder.
const FileName = "pioke.json"

// Preferences are the choices that carry over to the next time. Key and speed are left out: they
// depend on the song.
type Preferences struct {
	Timbre      string `json:"timbre"`
	GuideVolume int    `json:"guide_volume"` // 0 = off
	Record      bool   `json:"record"`
	Level       string `json:"level"`
	Volume      int    `json:"volume"`
	ByArtist    bool   `json:"by_artist"`   // the list groups the songs by artist
	LyricsOnly  bool   `json:"lyrics_only"` // the list only shows songs with lyrics
	PartyOff    bool   `json:"party_off"`   // no requests or emojis from phones, which are on by default
	VideosOff   bool   `json:"videos_off"`
	Waves       bool   `json:"waves"`              // the on-screen melody as waves
	Effect      string `json:"voice_effect"`       // empty = the voice is not played back
	VoiceVolume int    `json:"voice_volume"`       // 0 = normal
	VoiceOutput string `json:"voice_output"`       // empty = the default output
	Language    string `json:"language,omitempty"` // empty = English
}

// Profile is the content of the file.
type Profile struct {
	Preferences *Preferences `json:"preferences,omitempty"` // nil until the first save
	// Records has the best score of each song (by file name) at each level.
	Records map[string]map[string]int `json:"records,omitempty"`

	path string
}

// Load reads the profile at path. If it does not exist, it starts empty. An unreadable file is kept
// under another name, so it is not overwritten, and the error comes with an empty profile that can
// be used.
func Load(path string) (*Profile, error) {
	p := &Profile{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		p.path = "" // if it can't be read, don't write over it either
		return p, i18n.Errorf("error reading the preferences: %w", err)
	}
	if err := json.Unmarshal(data, p); err != nil {
		backup := path + ".unreadable"
		return &Profile{path: path}, errors.Join(i18n.Errorf("unreadable preferences, kept in %s: %w", backup, err), os.Rename(path, backup))
	}
	return p, nil
}

// Language returns the language saved in the profile at path; ok is false if there is none. It never
// changes the file.
func Language(path string) (lang i18n.Lang, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	var p Profile
	if json.Unmarshal(data, &p) != nil || p.Preferences == nil {
		return "", false
	}
	lang, err = i18n.Parse(p.Preferences.Language)
	return lang, err == nil
}

// Save writes the profile.
func (p *Profile) Save() error {
	if p.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// Write to a file next to it and swap, so that a power cut does not leave the file half
	// written.
	tmp, err := os.CreateTemp(filepath.Dir(p.path), FileName+".*")
	if err != nil {
		return i18n.Errorf("error saving the preferences: %w", err)
	}
	_, err = tmp.Write(append(data, '\n'))
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), p.path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return i18n.Errorf("error saving the preferences: %w", err)
	}
	return nil
}

// Best returns the song's best score at the level; ok is false if there is none.
func (p *Profile) Best(songFile, level string) (score int, ok bool) {
	score, ok = p.Records[filepath.Base(songFile)][level]
	return score, ok
}

// Submit registers a score and reports whether it is a record: higher than the previous one, or the
// first.
func (p *Profile) Submit(songFile, level string, score int) bool {
	if best, ok := p.Best(songFile, level); ok && score <= best {
		return false
	}
	key := filepath.Base(songFile)
	if p.Records == nil {
		p.Records = map[string]map[string]int{}
	}
	if p.Records[key] == nil {
		p.Records[key] = map[string]int{}
	}
	p.Records[key][level] = score
	return true
}
