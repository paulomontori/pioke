package parser

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pioke/pkg/songfile"

	"gopkg.in/yaml.v3"
)

// ParseSong lê um arquivo (.json ou .yaml), valida sua estrutura, converte marcas de tempo e carrega para a memória.
func ParseSong(filePath string) (*songfile.Song, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler arquivo de música: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	var s songfile.Song

	switch ext {
	case ".json":
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("erro ao decodificar JSON: %w", err)
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("erro ao decodificar YAML: %w", err)
		}
	default:
		return nil, fmt.Errorf("formato de arquivo não suportado: %s", ext)
	}

	if err := validateAndProcessSong(&s); err != nil {
		return nil, fmt.Errorf("falha na validação e processamento da música: %w", err)
	}

	return &s, nil
}

// validateAndProcessSong valida campos obrigatórios e converte timestamps para time.Duration
func validateAndProcessSong(s *songfile.Song) error {
	if s.Title == "" && s.Metadata.Title != "" {
		s.Title = s.Metadata.Title
	}
	if s.Artist == "" && s.Metadata.Artist != "" {
		s.Artist = s.Metadata.Artist
	}

	if s.Title == "" && s.Metadata.Title == "" {
		return fmt.Errorf("metadado obrigatório 'title' está ausente")
	}

	// Promove os demais metadados aninhados para a raiz, que é onde o resto do app os lê
	if s.BPM == 0 {
		s.BPM = s.Metadata.BPM
	}
	if s.Key == "" {
		s.Key = s.Metadata.Key
	}
	if s.TimeSig == "" {
		s.TimeSig = s.Metadata.TimeSig
	}
	bpm := s.BPM
	timeSig := s.TimeSig

	// Define batidas por compasso padrão (4/4)
	beatsPerMeasure := 4
	if timeSig != "" {
		parts := strings.Split(timeSig, "/")
		if len(parts) >= 1 {
			if b, err := strconv.Atoi(parts[0]); err == nil && b > 0 {
				beatsPerMeasure = b
			}
		}
	}

	// Calcula a duração padrão de 1 compasso (beatsPerMeasure batidas) baseado no BPM
	var defaultDurationMS int64 = 2000
	if bpm > 0 {
		beatDurationMS := 60000.0 / float64(bpm)
		defaultDurationMS = int64(math.Round(beatDurationMS * float64(beatsPerMeasure)))
	}

	// Passo 1: Converter todos os Timestamps explícitos em TimeMS
	for i := range s.Timeline {
		event := &s.Timeline[i]
		if event.TimeMS == 0 && event.Timestamp != "" {
			d, err := parseTimestamp(event.Timestamp)
			if err != nil {
				return fmt.Errorf("evento %d: timestamp %q: %w", i+1, event.Timestamp, err)
			}
			event.TimeMS = d.Milliseconds()
		}
	}

	// Passo 2: Calcular TimeMS e DurationMS ausentes
	var accumulatedTimeMS int64 = 0
	for i := range s.Timeline {
		event := &s.Timeline[i]

		// Se TimeMS é 0 e não é o primeiro evento, significa que não havia timestamp.
		// Assumimos que ele começa logo após o evento anterior.
		if event.TimeMS == 0 && i > 0 {
			event.TimeMS = accumulatedTimeMS
		}

		// Se a duração não foi definida, tentamos inferir
		if event.DurationMS <= 0 {
			// 1. Tenta inferir pelo início do próximo evento (se ele já tiver TimeMS definido explicitamente)
			if i+1 < len(s.Timeline) {
				nextEvent := &s.Timeline[i+1]
				if nextEvent.TimeMS > event.TimeMS {
					event.DurationMS = nextEvent.TimeMS - event.TimeMS
				}
			}

			// 2. Se ainda não tem, herda a duração do evento anterior (comportamento comum em sequenciadores)
			if event.DurationMS <= 0 && i > 0 {
				event.DurationMS = s.Timeline[i-1].DurationMS
			}

			// 3. Se ainda assim não temos duração (ex: primeiro evento sem nada), usamos o padrão do BPM
			if event.DurationMS <= 0 {
				event.DurationMS = defaultDurationMS
			}
		}

		// Preenche Duration (time.Duration) com o TimeMS (usado como start time no sistema)
		event.Duration = time.Duration(event.TimeMS) * time.Millisecond

		// Preenche o Timestamp em string caso esteja vazio (útil para UI)
		if event.Timestamp == "" {
			totalSeconds := event.TimeMS / 1000
			mins := totalSeconds / 60
			secs := float64(event.TimeMS%60000) / 1000.0
			event.Timestamp = fmt.Sprintf("%02d:%05.3f", mins, secs)
		}

		// Garante que o objeto Chord esteja preenchido para o sintetizador
		if event.ChordStr != "" && event.Chord == nil {
			event.Chord = &songfile.ChordEvent{
				Name:     event.ChordStr,
				Duration: fmt.Sprintf("%dms", event.DurationMS),
			}
		}

		// Atualiza o tempo acumulado para o próximo evento
		accumulatedTimeMS = event.TimeMS + event.DurationMS
	}

	return nil
}

// parseTimestamp converte formatos de tempo como "01:23.45" ou "12.34" em time.Duration
func parseTimestamp(ts string) (time.Duration, error) {
	parts := strings.Split(ts, ":")
	var minutes float64
	var seconds float64
	var err error

	if len(parts) == 2 {
		minutes, err = strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0, fmt.Errorf("minutos inválidos: %w", err)
		}
		seconds, err = strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return 0, fmt.Errorf("segundos inválidos: %w", err)
		}
	} else if len(parts) == 1 {
		seconds, err = strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0, fmt.Errorf("segundos inválidos: %w", err)
		}
	} else {
		return 0, fmt.Errorf("formato de timestamp desconhecido")
	}

	totalSeconds := (minutes * 60) + seconds
	return time.Duration(totalSeconds * float64(time.Second)), nil
}
