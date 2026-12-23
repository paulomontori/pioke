package ui

import (
	"pioke/pkg/songfile"
)

// PlaybackEvent representa o estado transmitido para a UI a cada tique ou evento
type PlaybackEvent struct {
	Song     *songfile.Song
	Current  *songfile.TimelineEvent
	Position int64 // Tempo decorrido em milissegundos
	Paused   bool
	// Countdown é quantos segundos faltam para a música voltar da pausa (3, 2, 1), ou 0 fora da
	// contagem. Durante ela, Paused continua true.
	Countdown int
}

// Renderer define a interface genérica para exibições de UI (TUI, GUI, Web)
type Renderer interface {
	Init() error
	DisplayHeader(s *songfile.Song)
	RenderTick(event PlaybackEvent) error
	Close() error
}
