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
	"pioke/pkg/scoring"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

// maxRecordings é o número máximo de gravações mantidas em recordings/ — a cada nova gravação
// salva, as mais antigas (por data de modificação) são apagadas até respeitar esse limite, pra
// gravações de teste não acumularem indefinidamente em disco.
const maxRecordings = 10

// RecordingMeta descreve uma gravação de microfone salva junto de uma sessão de reprodução —
// suficiente pra, depois, alinhar o áudio cantado com a timeline esperada da música (offset entre
// o início da gravação e o início real da reprodução) e reproduzi-lo com o contexto certo (qual
// música, qual timbre estava tocando).
type RecordingMeta struct {
	SongFile   string `json:"song_file"`
	SongTitle  string `json:"song_title,omitempty"`
	SongArtist string `json:"song_artist,omitempty"`
	Timbre     string `json:"timbre"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
	// NoGuide indica que a melodia guia estava desligada. Com o timbre, permite refazer o áudio que
	// tocou.
	NoGuide bool `json:"no_guide,omitempty"`
	// GuideVolume é o volume da melodia guia (ver Options).
	GuideVolume int `json:"guide_volume,omitempty"`
	// Transpose e Speed são o tom e a velocidade em que a música tocou (ver Options).
	Transpose int `json:"transpose,omitempty"`
	Speed     int `json:"speed,omitempty"`

	// RecordingStartedAt é o instante (RFC3339) em que a captura do microfone começou de fato.
	RecordingStartedAt string `json:"recording_started_at"`

	// PlaybackOffsetMS é quantos milissegundos depois do início da gravação a reprodução da
	// música realmente começou a tocar — o instante 0 da timeline da música corresponde a este
	// offset dentro do WAV gravado, não ao início do arquivo.
	PlaybackOffsetMS int64 `json:"playback_offset_ms"`

	// StoppedAtMS é o ponto da música em que ela foi interrompida; 0 se tocou até o fim.
	StoppedAtMS int64 `json:"stopped_at_ms,omitempty"`
}

// startRecording inicia a captura do microfone, se solicitada; retorna nil sem erro quando record
// é false. Falhas ao iniciar a captura (ex: sem microfone disponível) são reportadas mas não
// interrompem a reprodução — cantar sem gravar ainda é melhor que não tocar a música.
func startRecording(record bool) (*audio.MicRecorder, time.Time) {
	if !record {
		return nil, time.Time{}
	}
	rec, err := audio.NewMicRecorder(synth.SampleRate)
	if err != nil {
		fmt.Printf("\n[gravação] aviso: não foi possível captar o microfone (%v) — a música vai tocar normalmente, sem gravar.\n", err)
		return nil, time.Time{}
	}
	return rec, time.Now()
}

// Recording é o canto gravado durante uma música, pronto para ser avaliado.
type Recording struct {
	Song     *songfile.Song
	PCM      []byte // mono, 16 bits, synth.SampleRate
	OffsetMS int64  // ver RecordingMeta.PlaybackOffsetMS
	Playback []byte // o áudio que tocou durante a gravação, PCM estéreo

	StoppedAtMS int64 // ver RecordingMeta.StoppedAtMS
}

// Score avalia a gravação no nível de dificuldade informado, até onde a música tocou. Pode levar alguns segundos: não chame
// no loop de uma interface gráfica.
func (r *Recording) Score(preset scoring.ScoringPreset) scoring.Result {
	return scoring.Score(Until(r.Song, r.StoppedAtMS), r.PCM, synth.SampleRate, r.OffsetMS, preset, r.Playback)
}

// finishRecording para a captura, salva o WAV + metadados em recordings/ e retorna a gravação, ou
// nil se nada foi gravado. Um erro ao salvar não impede a avaliação.
func finishRecording(rec *audio.MicRecorder, recordStart time.Time, offsetMS, stoppedAtMS int64, s *songfile.Song, playback []byte, opts Options) *Recording {
	if rec == nil {
		return nil
	}
	pcm := rec.Stop()
	if len(pcm) == 0 {
		fmt.Println("\n[gravação] nenhum áudio foi captado do microfone.")
		return nil
	}
	saveRecording(pcm, recordStart, offsetMS, stoppedAtMS, s, opts)
	return &Recording{Song: s, PCM: pcm, OffsetMS: offsetMS, Playback: playback, StoppedAtMS: stoppedAtMS}
}

// saveRecording salva o WAV + metadados. opts.SongFile vai nos metadados pra permitir recarregar a
// timeline esperada depois.
func saveRecording(pcm []byte, recordStart time.Time, offsetMS, stoppedAtMS int64, s *songfile.Song, opts Options) {
	if err := os.MkdirAll("recordings", 0o755); err != nil {
		fmt.Printf("\n[gravação] erro ao criar diretório recordings/: %v\n", err)
		return
	}

	slug := slugify(s.Title)
	if slug == "" {
		slug = "musica"
	}
	base := fmt.Sprintf("recordings/%s_%s", slug, recordStart.Format("20060102-150405"))

	wavPath := base + ".wav"
	if err := audio.WriteWAV(wavPath, pcm, synth.SampleRate, 1); err != nil {
		fmt.Printf("\n[gravação] erro ao salvar WAV: %v\n", err)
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
		fmt.Printf("\n[gravação] erro ao serializar metadados: %v\n", err)
		return
	}
	metaPath := base + ".json"
	if err := os.WriteFile(metaPath, metaBytes, 0o644); err != nil {
		fmt.Printf("\n[gravação] erro ao salvar metadados: %v\n", err)
		return
	}

	fmt.Printf("\nGravação salva em %s (metadados em %s)\n", wavPath, metaPath)

	enforceRecordingLimit("recordings")
}

// enforceRecordingLimit mantém no máximo maxRecordings gravações no diretório dir, apagando as
// mais antigas (por data de modificação do .wav) quando o limite é excedido. Cada gravação é um
// par <base>.wav + <base>.json com o mesmo nome base (ver saveRecording); os dois arquivos do
// par são sempre removidos juntos.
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
	fmt.Printf("[gravação] limite de %d gravações atingido: %d gravação(ões) mais antiga(s) removida(s) de %s/\n", maxRecordings, excess, dir)
}

// slugify converte um título de música em um nome de arquivo seguro e legível: acentos viram a
// letra base (ex: "Parabéns" -> "parabens", não "parab-ns"), minúsculas, apenas
// letras/números/hífen.
func slugify(title string) string {
	ascii, _, err := transform.String(
		transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC),
		title,
	)
	if err != nil {
		ascii = title
	}

	var b strings.Builder
	lastDash := true // evita hífen duplicado/inicial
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
