package party

import (
	"errors"
	"slices"
)

// Command é um pedido de quem está cantando, pelo celular, sobre a própria música.
type Command string

const (
	Start    Command = "start" // começar já, para quem é o próximo da fila
	Pause    Command = "pause"
	Resume   Command = "resume"
	ToneUp   Command = "tone-up"
	ToneDown Command = "tone-down"
	Faster   Command = "faster"
	Slower   Command = "slower"
	Skip     Command = "skip" // desistir da música e passar para a próxima da fila
)

var songCommands = []Command{Pause, Resume, ToneUp, ToneDown, Faster, Slower, Skip}

const maxCommands = 8 // esperando a tela atender

var (
	ErrNotSinging = errors.New("Só quem está cantando pode mudar a música.")
	ErrNotNext    = errors.New("Ainda não é a sua vez.")
	ErrBadCommand = errors.New("Comando desconhecido.")
)

// Status é como a música do momento está tocando.
type Status struct {
	Paused bool `json:"paused"`
	Tone   int  `json:"tone"`  // em semitons
	Speed  int  `json:"speed"` // em porcentagem da original
}

// SetStatus conta aos celulares como a música está tocando.
func (p *Party) SetStatus(s Status) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing != nil {
		p.playing.Status = s
	}
}

// control guarda um comando, se owner pode dá-lo.
func (p *Party) control(owner guest, c Command) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case c == Start:
		if p.playing != nil || len(p.queue) == 0 || p.queue[0].owner != owner {
			return ErrNotNext
		}
	case !slices.Contains(songCommands, c):
		return ErrBadCommand
	case p.playing == nil || !p.playing.of(owner):
		return ErrNotSinging
	}
	if len(p.commands) >= maxCommands {
		return ErrTooFast
	}
	p.commands = append(p.commands, c)
	return nil
}

// TakeCommands retorna os comandos que chegaram desde a última chamada.
func (p *Party) TakeCommands() []Command {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.commands
	p.commands = nil
	return c
}
