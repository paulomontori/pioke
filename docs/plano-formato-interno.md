# Plano: formato interno do PioKe e leitura de .kar

> **Status: implementado.** A leitura de `.kar` foi conferida com 5.198 arquivos reais (ver "Coleção real"). As decisões tomadas estão no fim.

## Objetivo

Tocar arquivos `.kar` direto, sem converter para MusicXML antes. Para isso, cada formato de arquivo passa a ter um tradutor para um tipo único, `model.Karaoke`, e o resto do PioKe só conhece esse tipo.

```
arquivo            leitura              tradução            tipo único

.musicxml .mxl ──► mxScorePartwise ──► fromMusicXML ──┐
.kar .mid ───────► smf.File ─────────► fromKar ───────┼──► model.Karaoke ──► som, tela, nota
.json .yaml ─────► model.Song ───────► fromSong ──────┘
```

Leitura e tradução ficam separadas de propósito. A leitura só entende o arquivo e falha se ele estiver corrompido. A tradução decide o que é melodia, letra e acompanhamento.

## Situação anterior

(Antes deste trabalho.) Já existia um tipo comum, `model.Song`: o parser de MusicXML o preenche, e som, tela e nota leem dele. Ele tem dois papéis, o esquema dos arquivos JSON/YAML e o modelo em memória, e isso atrapalha:

| Limite do `model.Song` | Consequência |
| :--- | :--- |
| Notas presas a um evento, com tempo relativo a ele | O evento é um compasso no MusicXML e um pedaço de palavra em alguns JSON. O `.kar` não tem nada equivalente |
| Um acorde por evento | Num compasso com dois acordes, a tela só mostra um |
| Letra e melodia no mesmo item (`Syllable`) | No `.kar` elas vêm separadas, e pode haver letra sem melodia identificável |
| Sem quebra de linha | O `.kar` traz as quebras certas, que se perderiam |
| Sem faixas nem controles | Volume, pan, pedal e pitch bend do MIDI se perderiam |
| Altura em texto (`"G4"`) | Cada uso converte de novo para frequência ou número |
| Campos repetidos (`Title` e `Metadata.Title`, `ChordStr` e `Chord`, `Lyric` e `Lyrics`) | Cada leitor precisa saber qual vale |

`model.Song` continua existindo, só como esquema dos arquivos JSON/YAML. Nenhum arquivo de música precisa mudar.

## Tipo 1: `model.Karaoke` (novo)

Fica em `pkg/model/karaoke.go`, que é a referência se este documento divergir.

```go
// Karaoke é a música pronta para tocar, cantar e avaliar, igual para qualquer formato de origem.
// Todos os tempos são absolutos, em ms desde o início da música.
type Karaoke struct {
	Title, Artist string
	Key           string // ex: "Am"; vazio se desconhecido
	TimeSig       string // ex: "3/4"; vazio se desconhecido
	DurationMS    int64  // onde a música acaba; cobre todo o resto

	Tempos []Tempo // em ordem; o primeiro vale desde 0. Vazio se desconhecido
	Melody []Note  // o que se canta; vazia = a música não vale nota
	// MelodyProgram é o instrumento General MIDI (1 a 128) que toca a melodia numa música sem letra;
	// 0 = não informado.
	MelodyProgram int
	Lyrics        []Syllable // a letra, com ou sem melodia
	Chords        []Chord
	Sections      []Section // trechos marcados, como a introdução
	Tracks        []Track   // o acompanhamento
}

type Tempo struct {
	StartMS int64
	BPM     float64
}

// Note é uma nota que soa. Ligaduras já chegam unidas em uma nota só.
type Note struct {
	StartMS, DurationMS int64
	Key                 int // número MIDI, 60 = C4; em Track.Drums, a peça de percussão
	Velocity            int // 1 a 127
	Syllable            int // só em Melody: índice em Lyrics, ou -1 se a nota não tem texto
}

// Syllable é um trecho de letra. O espaço entre palavras vem no fim de Text.
type Syllable struct {
	StartMS, DurationMS int64
	Text                string
	Break               Break // quebra antes desta sílaba
}

type Break int

const (
	NoBreak   Break = iota
	LineBreak       // começa uma linha
	PageBreak       // começa uma tela
)

type Chord struct {
	StartMS, DurationMS int64
	Name                string // ex: "D7/F#"
	Sounds              bool   // toca mesmo com a melodia guia ligada: não há outro som no trecho
}

type Section struct {
	StartMS, DurationMS int64
	Name                string // como aparece na tela, ex: "[INTRO]"
}

// Track é uma linha do acompanhamento, com um só instrumento por vez.
type Track struct {
	Name     string
	Program  int // General MIDI, 1 a 128, no início da faixa; 0 em Drums
	Drums    bool
	Notes    []Note    // em ordem de início
	Controls []Control // em ordem; só o timbre "real" usa
}

// Control muda como a faixa soa a partir de um instante.
type Control struct {
	StartMS int64
	Kind    ControlKind
	Value   int
}

type ControlKind int

const (
	ProgramChange ControlKind = iota // 1 a 128
	Volume                           // CC 7, 0 a 127
	Expression                       // CC 11, 0 a 127
	Pan                              // CC 10, 0 a 127, 64 = centro
	Sustain                          // CC 64, 0 a 127
	PitchBend                        // -8192 a 8191
	BendRange                        // semitons, 2 por padrão
)
```

Os tipos dos arquivos JSON/YAML (`Song`, `Syllable`, `ChordEvent` etc.) ficam em `pkg/songfile`.

### Regras

Todo tradutor entrega, e um `Validate()` confere nos testes:

1. Listas em ordem de `StartMS`, sem tempo negativo nem duração zero.
2. Notas de `Melody` não se sobrepõem.
3. `Note.Syllable` é -1 ou um índice válido de `Lyrics`.
4. `DurationMS` cobre o fim de tudo, e não só do último item.
5. Os tempos são arredondados a partir da posição absoluta, para o erro não acumular.

`Chord.Sounds` preserva uma regra de hoje: o acorde soa em trechos sem melodia nem acompanhamento, mas onde há melodia ele só aparece na tela. Sem melodia guia e sem acompanhamento, todos os acordes soam.

## Tipo 2: MusicXML (existe)

Os tipos `mx*` de `pkg/parser/musicxml.go` ficam como estão. Muda só a última etapa: `timelineBuilder` passa a montar `Karaoke`. A escolha da melodia, a ordem das repetições, as estrofes, os enfeites e a dinâmica continuam iguais.

| MusicXML | `Karaoke` |
| :--- | :--- |
| Voz com mais letra | `Melody` e `Lyrics` |
| Demais vozes | `Tracks`, uma por parte e instrumento |
| Percussão | `Track` com `Drums` |
| `<harmony>` | `Chords`, um item por mudança |
| `<sound tempo>` e metrônomo | `Tempos`, já na ordem em que a música toca |
| Notas ligadas | Uma `Note` só |

O MusicXML lido hoje não informa quebras de linha, então a tela continua quebrando por largura.

## Tipo 3: `.kar` (novo)

Um `.kar` é um arquivo MIDI padrão (SMF) com a letra em eventos de texto. O leitor fica em `pkg/smf` e serve também para `.mid`.

```go
// File é o arquivo MIDI como está escrito: tempos em ticks, sem nenhuma interpretação musical.
type File struct {
	Format   int // 0 ou 1
	Division Division
	Tracks   []Track
}

// Division diz quanto vale um tick: por semínima ou, se FramesPerSecond > 0, por quadro SMPTE.
type Division struct {
	TicksPerQuarter int
	FramesPerSecond float64
	TicksPerFrame   int
}

type Track struct{ Events []Event }

// Event é uma mensagem de canal ou um meta-evento, nunca os dois.
type Event struct {
	Tick    int64 // absoluto
	Status  byte  // 0x80 a 0xEF; 0xFF = meta-evento
	Channel int   // 0 a 15
	Data    [2]byte
	Meta    byte   // tipo do meta-evento
	Payload []byte // bytes crus: a codificação do texto é decidida na tradução
}
```

### Leitura (`pkg/smf`)

* Blocos `MThd` e `MTrk`; blocos desconhecidos são pulados.
* Formatos 0 e 1. O formato 2 (sequências independentes) dá erro claro.
* Números de tamanho variável, *running status* e SysEx (pulado).
* Tamanhos conferidos antes de alocar: um arquivo corrompido dá erro, nunca *panic*. Terá teste de *fuzzing*.

Proposta: escrever o leitor, sem dependência nova. O formato é pequeno e estável, e precisamos dos textos crus para tratar a codificação.

### Tradução (`fromKar`)

| `.kar` | `Karaoke` |
| :--- | :--- |
| *Set Tempo* (`FF 51`) de todas as faixas | `Tempos` e a conversão de ticks para ms. Sem nenhum, 120 BPM |
| *Time Signature* (`FF 58`), *Key Signature* (`FF 59`) | `TimeSig`, `Key` |
| Texto `@T` | 1º é `Title`, 2º é `Artist`. Sem ele, título pelo nome do arquivo |
| Outros textos com `@` (`@K`, `@L`, `@I`...) | Ignorados |
| Texto (`FF 01`) ou *Lyric* (`FF 05`) | `Lyrics` |
| `\` no início do texto | `PageBreak` |
| `/` no início do texto, ou CR/LF | `LineBreak` |
| Canal 10 | `Track` com `Drums` |
| Outros canais | Uma `Track` por par faixa e canal |
| *Program Change*, CC 7, 10, 11 e 64, *Pitch Bend* | `Controls` |
| Nota escolhida como melodia | `Melody`, fora de `Tracks` para não soar dobrada |

`@T` é convenção, não norma, e alguns arquivos trocam título e artista. O PioKe tira enfeites como `>>> <<<`, ignora créditos de autoria e usa o nome do arquivo, quase sempre "Artista - Título", para decidir a ordem e completar o que falta. Sem ele, um título `A - B` é lido como título e artista, a ordem mais comum.

**Letra.** Se houver letra em `FF 01` e `FF 05`, ou em várias faixas, vale a sequência com mais sílabas, para nada aparecer duplicado. Num `.mid` sem as marcas `@`, poucos textos `FF 01` são créditos, e não letra. Arquivos sem espaços usam o hífen no fim da sílaba para dizer que a palavra continua.

**Codificação.** O arquivo não informa qual usa. Regra: UTF-8 se todos os textos forem válidos, senão Windows-1252, que cobre o português. `golang.org/x/text` já é dependência.

**Duração da sílaba.** Até o fim da última nota ligada a ela. Sem melodia, até a próxima sílaba, com um teto para não ficar acesa num trecho instrumental.

### Como achar a melodia

É a parte mais difícil: o MIDI não diz qual faixa é a cantada. Cada par faixa e canal, fora a percussão, ganha uma pontuação:

| Sinal | Peso |
| :--- | :--- |
| Sílabas com uma nota começando junto (tolerância curta) | Alto |
| Notas com uma sílaba começando junto | Alto |
| Uma nota por vez | Médio |
| Nome da faixa sugestivo (voz, vocal, melodia, lead) | Médio |
| Altura média na região da voz | Baixo |

Os dois primeiros se completam: um chimbal ou arpejo acompanha todas as sílabas, mas tem notas demais; um baixo tem poucas notas, mas não acompanha a letra.

Se nenhuma faixa passar do mínimo, a música toca e mostra a letra, mas **não vale nota**. Avaliar o canto contra a faixa errada seria pior. As frases que a faixa escolhida toca longe da letra, como introduções, também ficam fora da nota e voltam para o acompanhamento. Os valores estão em `pkg/parser/kar_melody.go`. Nas partituras do repositório escritas em `.kar`, sem nome nas faixas e com a letra até 60 ms fora do tempo, a escolha acerta todas; para arquivos reais, ver "Coleção real".

## JSON/YAML

`fromSong` recebe o resultado da validação de hoje:

* `syllables` viram `Lyrics` e, se tiverem `pitch`, `Melody`.
* Sílabas sem `pitch` ficam só em `Lyrics`, e o acorde do trecho recebe `Sounds`, porque hoje é ele que toca ali.
* `lyric` sem `syllables` vira uma `Syllable` com a duração do evento.
* `"[INTRO]"` vira `Section`, e repetições seguidas viram uma só.
* `accompaniment` vira `Tracks`, uma por instrumento.
* `tied` une as notas.
* O que está fora das regras é acertado: itens fora de ordem são ordenados, notas sem duração ou sem altura conhecida saem, e uma nota da melodia acaba onde a seguinte começa.

## O que muda em cada pacote

| Pacote | Mudança |
| :--- | :--- |
| `pkg/model` | Ganha `Karaoke`; `PlaybackEvent` perde `ActiveEvent` e leva só posição e estado |
| `pkg/songfile` (novo) | Recebe `Song` e os tipos de JSON/YAML |
| `pkg/smf` (novo) | Leitor de MIDI |
| `pkg/parser` | Tradutores; `ParseMusicXML` devolve `Karaoke` |
| `pkg/song` | Uma tabela única de extensão para leitor, usada também por `Scan`. Hoje a lista se repete em três lugares |
| `pkg/synth` | Lê `Melody`, `Tracks` e `Chords`; o timbre `real` aplica `Controls` |
| `pkg/scoring` | `ExtractReferenceNotes` lê `Melody` quase direto |
| `pkg/playback` | `Arrange` fica mais simples: soma semitons e escala tempos. Percussão não muda de tom. `Until` corta `Melody`. `Scorable` passa a exigir letra **e** melodia: hoje basta ter letra |
| `pkg/engine` | Só controla o tempo; quem precisa do acorde ou da sílaba atual consulta `Karaoke` pela posição |
| `pkg/ui` | A GUI respeita `Break` e ainda quebra por largura. A TUI passa a mostrar linhas, e não compassos |

**Não muda:** arquivos existentes, opções da linha de comando, critérios da nota, `pioke.json` e gravações antigas, que guardam o caminho da música e podem ser reavaliadas.

## Etapas

Cada etapa é um PR com os testes passando. As etapas 1 a 4 não mudam o que a pessoa ouve, fora o que está indicado.

1. **Rede de segurança.** Para cada música de `songs/` e `examples/`, guardar um retrato das notas que vão ao sintetizador, das notas de referência e da letra com seus tempos. As etapas seguintes comparam com ele. **Pronta:** `pkg/golden` e os testes `TestGolden*`; `PIOKE_UPDATE_GOLDEN=1` aceita uma mudança intencional.
2. **Tipo novo.** Mover `Song` para `pkg/songfile`, criar `Karaoke`, `Validate` e `fromSong`. O MusicXML passa por `fromSong` provisoriamente. **Pronta:** `parser.FromSong`; os testes `*Karaoke*` conferem que melodia, letra, cifras e acompanhamento das músicas do repositório saem iguais pelos dois tipos.
3. **Consumidores.** Migrar `scoring`, `synth`, `playback`, `engine` e `ui` para `Karaoke`. **Pronta.**
4. **MusicXML direto.** `timelineBuilder` monta `Karaoke`. Diferença esperada: todos os acordes do compasso aparecem na tela. **Pronta.**
5. **Leitor de MIDI.** `pkg/smf`, com testes de arquivo corrompido e *fuzzing*. **Pronta.**
6. **Tradutor de `.kar`.** Letra, andamento, faixas e escolha da melodia. No fim desta etapa o `.kar` toca e vale nota. **Pronta.**
7. **Controles.** Volume, pan, pedal e pitch bend no timbre `real`. **Pronta.** Com mais de 15 instrumentos, o PioKe usa um segundo sintetizador.
8. **Acabamento.** README, `doc.md`, CHANGELOG e um `.kar` de exemplo em domínio público. **Pronta.** O exemplo ficou em `examples/`, para não repetir uma música na lista do pacote.

## Testes do `.kar`

Os arquivos de teste serão gerados por código a partir de músicas em domínio público, para o repositório não receber material com direitos autorais. Casos:

* Formatos 0 e 1, *running status*, mudança de andamento no meio.
* Letra em `FF 01`, em `FF 05` e nos dois.
* Acentos em UTF-8 e Windows-1252.
* Melodia óbvia, melodia sem nome de faixa e arquivo sem melodia.
* Uma música do `songs/` escrita em `.kar`, que deve dar as mesmas notas de referência que o MusicXML.

## Coleção real

A leitura foi medida em 5.198 arquivos `.kar` sem repetição, 4.331 em inglês e 867 em português, que não estão no repositório.

| | Antes | Depois |
| :--- | ---: | ---: |
| Arquivos lidos | 5.162 | 5.198 |
| Valem nota | 4.991 | 4.974 |
| Título e artista iguais aos do nome do arquivo | 2.645 | 4.906 |

* Valem nota menos músicas de propósito: 47 em que a faixa escolhida era quase sempre um piano, violão ou baixo deixaram de valer. Em 30 a melodia passou a ser encontrada.
* Em 1.861 músicas em inglês, uma única faixa tem nome de voz ou melodia. A escolha coincide com ela em 1.804 (97%). Nas outras, o nome costuma ser de um efeito de teclado, como "SpaceVox", ou da segunda voz.
* Em 93 músicas a melodia passou a cobrir mais sílabas, quase sempre por juntar as vozes de um dueto.
* Alguns arquivos têm, depois da última faixa, sobras de outra música. Vale a contagem de faixas do cabeçalho.

## Riscos

| Risco | Resposta |
| :--- | :--- |
| Melodia errada | Mínimo de confiança e, se preciso, escolha manual (ver decisão 2) |
| Regressão no que já funciona | Retratos da etapa 1 |
| O SoundFont embutido é reduzido e troca instrumentos por parecidos | Já ocorre no MusicXML, e `-soundfont` resolve. Pode ser mais perceptível no `.kar`, que usa mais instrumentos |
| Arquivos com muitas notas passarem do limite de 160 vozes | Medir com arquivos reais, inclusive no Raspberry Pi |
| Notas da melodia adiantadas ou atrasadas em relação à letra | Tolerância na associação; o tempo da nota manda |

## Decisões

Tomadas em 23/12/2026:

1. **O formato interno fica só em memória.** O JSON/YAML já cumpre o papel de arquivo, e um formato novo teria que ser mantido compatível.
2. **A escolha da melodia começa só automática.** Depois de medir os erros com arquivos reais, decidimos se vale uma opção como `-melody-track`.
3. **`.mid` também é aceito.** O leitor é o mesmo, e sem letra o arquivo toca como instrumental.
4. **O conversor de `.kar` para MusicXML fica fora do PioKe**, como ferramenta para quem quer editar a partitura. Se ele já escolhe bem a melodia, vale aproveitar essa lógica na etapa 6.
