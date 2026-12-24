// Package profile guarda, entre uma execução e outra, as preferências e os recordes de quem usa o PioKe.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FileName é o arquivo do perfil, na pasta do programa.
const FileName = "pioke.json"

// Preferences são as escolhas que valem para a próxima vez. Tom e velocidade ficam de fora: dependem da
// música.
type Preferences struct {
	Timbre      string `json:"timbre"`
	GuideVolume int    `json:"guide_volume"` // 0 = desligada
	Record      bool   `json:"record"`
	Level       string `json:"level"`
	Volume      int    `json:"volume"`
	ByArtist    bool   `json:"by_artist"`   // a lista agrupa as músicas por artista
	LyricsOnly  bool   `json:"lyrics_only"` // a lista só mostra músicas com letra
	PartyOff    bool   `json:"party_off"`   // sem pedidos nem emojis pelo celular, que vêm ligados
	VideosOff   bool   `json:"videos_off"`
	Waves       bool   `json:"waves"`        // a melodia na tela em ondas
	Effect      string `json:"voice_effect"` // vazio = sem retorno da voz
	VoiceVolume int    `json:"voice_volume"` // 0 = o normal
	VoiceOutput string `json:"voice_output"` // vazio = a saída padrão
}

// Profile é o conteúdo do arquivo.
type Profile struct {
	Preferences *Preferences `json:"preferences,omitempty"` // nil até a primeira gravação
	// Records tem a melhor nota de cada música (pelo nome do arquivo) em cada nível.
	Records map[string]map[string]int `json:"records,omitempty"`

	path string
}

// Load lê o perfil em path. Se ele não existe, começa vazio. Um arquivo ilegível é guardado com outro nome,
// para não ser sobrescrito, e o erro vem junto de um perfil vazio, que pode ser usado.
func Load(path string) (*Profile, error) {
	p := &Profile{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		p.path = "" // sem conseguir ler, também não grava por cima
		return p, fmt.Errorf("erro ao ler as preferências: %w", err)
	}
	if err := json.Unmarshal(data, p); err != nil {
		backup := path + ".ilegivel"
		return &Profile{path: path}, errors.Join(fmt.Errorf("preferências ilegíveis, guardadas em %s: %w", backup, err), os.Rename(path, backup))
	}
	return p, nil
}

// Save grava o perfil.
func (p *Profile) Save() error {
	if p.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// Grava ao lado e troca, para uma queda de energia não deixar o arquivo pela metade.
	tmp, err := os.CreateTemp(filepath.Dir(p.path), FileName+".*")
	if err != nil {
		return fmt.Errorf("erro ao salvar as preferências: %w", err)
	}
	_, err = tmp.Write(append(data, '\n'))
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), p.path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("erro ao salvar as preferências: %w", err)
	}
	return nil
}

// Best retorna a melhor nota da música no nível; ok é false se não há nenhuma.
func (p *Profile) Best(songFile, level string) (score int, ok bool) {
	score, ok = p.Records[filepath.Base(songFile)][level]
	return score, ok
}

// Submit registra uma nota e informa se ela é um recorde: maior que a anterior, ou a primeira.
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
