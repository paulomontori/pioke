# PioKe 🎤🎶

> **Interactive Real-Time Karaoke Engine & Chord Synthesizer built in Go.**

PioKe é uma engine de karaokê e sintetizador de acordes em tempo real, leve e multiplataforma, desenvolvida em Go. O projeto foi projetado para rodar com baixíssimo consumo de CPU e memória em computadores de baixo custo, Raspberry Pi, Smart TVs e sistemas embarcados.

---

## 🚀 Funcionalidades Implementadas

* **Parsing de Arquivos de Música:** Suporte para carregamento e validação de arquivos de música em formato **JSON**, **YAML** e **MusicXML** (`.musicxml`, `.xml` e `.mxl`).
* **Motor de Sincronização de Alta Precisão:** Loop de reprodução baseado em `time.Ticker` que acompanha a posição real do áudio, para a letra não se afastar do som.
* **Sintetizador de Áudio Polifônico com Timbre Selecionável:** cálculo de frequências musicais baseado em afinação A4 (440Hz), com envelope de attack/release para evitar picotado entre notas adjacentes. Três timbres, escolhíveis em tempo de execução (flag `-timbre`): **real** (instrumentos gravados, cada parte com o que a partitura pede, inclusive bateria; padrão), **aditivo** (fundamental + harmônicos com peso decrescente) e **Karplus-Strong** (corda dedilhada).
* **Interpretação da Partitura:** nos arquivos MusicXML, dinâmica (p, f, crescendo, acentos), apojaturas, trinados, mordentes, grupetos, trêmulos, arpejos e staccato.
* **Pipeline de Áudio Multiplataforma:** Reprodução de amostras PCM em tempo real via **Oto v3** (`github.com/ebitengine/oto/v3`).
* **Camada de UI Desacoplada:** Interface `Renderer` no pacote `pkg/ui` pronta para suportar interfaces de terminal (TUI) e interfaces gráficas (GUI).
* **Avaliação de Canto (Scoring):** grave o microfone durante a reprodução (`-record`) e avalie depois com o subcomando `score` — detector de pitch **YIN** com gate de vozeamento (energia RMS + confiança), comparação nota-a-nota com a melodia de referência (desvio em cents, com tratamento configurável de erro de oitava), pontuação de ritmo (desvio de onset) e de cobertura, em 3 níveis de dificuldade (`easy`/`medium`/`hard`). Pacote `pkg/scoring`, desacoplado do pipeline de reprodução.
* **Arquitetura Modular:** Separação limpa entre os pacotes `pkg/model`, `pkg/parser`, `pkg/engine`, `pkg/synth`, `pkg/audio`, `pkg/scoring` e `pkg/ui`.

---

## 🛠️ Arquitetura do Sistema

```
                  ┌──────────────────────────────┐
                  │   Song File (.json / .yaml)   │
                  └──────────────┬───────────────┘
                                 │
                                 ▼
                  ┌──────────────────────────────┐
                  │          pkg/parser          │
                  └──────────────┬───────────────┘
                                 │ (pkg/model.Song)
                                 ▼
                  ┌──────────────────────────────┐
                  │          pkg/engine          │◄── Clock / Timer (10ms)
                  └──────┬───────────────┬───────┘
                         │               │
        PlaybackEvents   │               │ PlaybackEvents
                         ▼               ▼
      ┌────────────────────┐          ┌────────────────────┐
      │     pkg/audio      │          │       pkg/ui       │
      │   (Oto v3 Synth)   │          │ (Terminal Renderer)│
      └────────────────────┘          └────────────────────┘
```

---

## 📁 Estrutura do Projeto

```
.
├── cmd/
│   └── pioke-cli/         # Ponto de entrada oficial da aplicação CLI
├── examples/
│   └── sample.json        # Arquivo de exemplo de música (Evidências)
├── pkg/
│   ├── audio/             # Gerenciamento do dispositivo de áudio (Oto v3)
│   ├── cli/               # Linha de comando compartilhada pelos pontos de entrada
│   ├── engine/            # Motor de reprodução e emissão de eventos
│   ├── model/             # Estruturas de dados (Song, TimelineEvent, Metadata)
│   ├── parser/            # Leitor e validador de arquivos JSON/YAML/MusicXML
│   ├── playback/          # Orquestra a reprodução ao vivo + gravação opcional do microfone
│   ├── scoring/           # Avaliação de canto: detecção de pitch (YIN) e pontuação nota-a-nota
│   ├── soundfont/         # Amostras dos instrumentos do timbre real
│   ├── synth/             # Os três timbres, acordes e mixagem
│   └── ui/                # Abstração da UI, com terminal (tui) e janela gráfica (gui)
├── doc.md                 # Documentação e especificação do projeto
├── tasks.md               # Roadmap de tarefas e implementação
├── go.mod                 # Dependências do Go
└── README.md              # Documentação principal do repositório
```

---

## 📄 Formato de Arquivo de Música (`.json`)

```json
{
  "title": "Evidências",
  "artist": "Chitãozinho & Xororó",
  "bpm": 100,
  "key": "E",
  "time_signature": "4/4",
  "timeline": [
    {
      "time_ms": 12500,
      "duration_ms": 1200,
      "chord": "E",
      "lyric": "Quando eu digo "
    },
    {
      "time_ms": 13700,
      "duration_ms": 2000,
      "chord": "G#m",
      "lyric": "que não quero mais você..."
    }
  ]
}
```

---

## 💻 Como Executar

### Versão pronta

Baixe o pacote do seu sistema na página de [versões](https://github.com/paulomontori/pioke/releases), extraia e abra o `pioke`. Há pacotes para Windows, Linux e Raspberry Pi (64 bits), e nenhum precisa do Go. Para montar um pacote no seu computador, use `packaging/build.sh v1.0.0`; uma tag `v*` no GitHub monta, confere e publica todos.

O restante desta seção é para quem roda a partir do código.

### Pré-requisitos
* **Go 1.25** ou superior instalado.
* Compilador C (`gcc`) com CGO habilitado. No Linux, também os pacotes de desenvolvimento de áudio e vídeo: `sudo apt install libasound2-dev libgl1-mesa-dev libxrandr-dev libxcursor-dev libxinerama-dev libxi-dev libxxf86vm-dev`.
* Dispositivo de saída de áudio configurado.

### Executando a Aplicação
Para rodar o projeto com a música de exemplo padrão:

```bash
go run main.go
```

Ou passar um arquivo de música customizado:

```bash
go run main.go caminho/para/sua_musica.json
```

Você também pode compilar e rodar a CLI diretamente:

```bash
go run ./cmd/pioke-cli
```

Para abrir a interface gráfica, com seleção de músicas:

```bash
go run main.go -ui gui
```

### Músicas

A pasta `songs/` traz exemplos brasileiros e internacionais em domínio público, com letra, melodia e acompanhamento, duas delas com percussão (créditos em [`songs/CREDITOS.md`](songs/CREDITOS.md)). Para acrescentar outras, copie para lá arquivos `.mxl`, `.musicxml` ou `.xml`, ou escreva a música em JSON/YAML ([guia](docs/song_creation_guide.md)).

Onde encontrar partituras em MusicXML:

* [MuseScore.com](https://musescore.com): o maior acervo. As de domínio público são gratuitas; muitas outras exigem assinatura.
* [OpenScore Lieder](https://github.com/OpenScore/Lieder): mais de mil canções com voz e piano, todas CC0.
* [CPDL](https://www.cpdl.org): música vocal e coral.

Partituras no formato `.mscz` podem ser exportadas para MusicXML pelo [MuseScore Studio](https://musescore.org), que é gratuito. Para funcionar bem no karaokê, prefira partituras com a letra escrita sob a melodia. Desconfie de coleções automáticas: algumas têm a melodia errada.

### Durante a música

* Se a letra começa nos 3 primeiros segundos, a música espera uma contagem de 3, 2, 1, já com a letra na tela. Cada número tem uma batida de baqueta, também na volta da pausa.
* **Espaço** (ou `P`): pausa. Ao apertar de novo, uma contagem de 3 segundos aparece na tela e a música continua do mesmo ponto; apertar durante a contagem cancela a volta. Na janela gráfica, **Enter** também funciona, para controles remotos. A gravação do microfone pausa junto e segue alinhada com a música.
* **← →** na janela gráfica: tom. **- +**: velocidade. A música recomeça do início com a mudança.
* **↑ ↓** na janela gráfica: volume.
* **q** no terminal ou **Esc** na janela gráfica: encerra a música. Com "Dar nota" ligada, mostra a nota do que foi cantado até ali.

### Flags

* `-timbre real|additive|karplus`: escolhe o som. `real` (padrão) usa instrumentos gravados; `additive` é um sintetizador e `karplus` uma corda dedilhada simples. Os dois últimos preparam a música bem mais rápido, o que ajuda em computadores fracos. Ex: `go run main.go -timbre additive musica.mxl`.
* `-soundfont arquivo.sf2`: troca os instrumentos embutidos, que são uma versão reduzida, por outro SoundFont General MIDI, como o [FluidR3 completo](https://packages.debian.org/stable/fluid-soundfont-gm).
* Para trocar os instrumentos sem usar a flag, ponha o SoundFont na pasta do programa com o nome `instrumentos.sf2`: ele é usado sempre que existir. Boa opção: [MuseScore_General.sf2](https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/) (206 MB, licença MIT).
* `-out musica.mp3`: em vez de tocar, salva a música em um arquivo, em poucos segundos, com o timbre escolhido e com ou sem a melodia guia. A extensão escolhe o formato: `.mp3` (256 kbps, com título e artista) para ouvir e compartilhar, ou `.wav` (sem compressão, cerca de 5 vezes maior) para editar. Sem extensão, sai em MP3.
* `-record` — grava o microfone durante a reprodução (quem estiver cantando junto), salvando em `recordings/<música>_<data-hora>.wav` mais um `.json` com metadados (música, timbre, e o offset em ms entre o início da gravação e o início real da reprodução, pra alinhar com a timeline da música depois). Requer um microfone disponível no sistema; se a captura falhar, a música toca normalmente mesmo assim, só sem gravar. Avalie a gravação depois com o subcomando `score` (abaixo). No máximo 10 gravações são mantidas em `recordings/` — ao salvar uma nova além do limite, as mais antigas (por data de modificação) são apagadas automaticamente.

  > **Cantando com caixa de som?** O microfone também capta a música, e ela pode atrapalhar a nota. Use fone de ouvido ou cante perto do microfone. O PioKe avisa quando a gravação parece ter só o som da caixa, sem ninguém cantando, mas não separa a caixa de uma voz cantando junto.

  > **Build com CGO:** a captura de microfone usa [`malgo`](https://github.com/gen2brain/malgo), que depende de CGO — é preciso ter um compilador C instalado (`gcc`) e `CGO_ENABLED=1` (padrão do Go quando há compilador disponível) para compilar o projeto. No Windows, uma forma simples de instalar: `winget install -e --id BrechtSanders.WinLibs.POSIX.UCRT` (adicione a pasta `mingw64\bin` da instalação ao PATH). No Raspberry Pi/Linux, o `gcc` costuma já estar disponível ou é um `apt install build-essential`.

* `-transpose -2`: muda o tom, em semitons, de -12 a 12. Som, cifras e nota acompanham.
* `-speed 80`: muda a velocidade, em porcentagem da original, de 50 a 150, sem mudar o tom.
* `-guide-volume 35`: volume da melodia guia, de 1 a 100.
* `-guide=false`: toca só o acompanhamento (ou os acordes, se a música não tiver acompanhamento), sem a melodia guia.

As flags podem vir em qualquer posição em relação ao caminho da música.

### Sua nota

Na janela gráfica, as opções ficam no topo da tela de músicas: quais músicas mostrar, tom, velocidade, timbre, melodia guia, dar nota e nível. Suba a partir da primeira música para chegar nelas, use ← → para escolher e Enter para mudar (ou `-` para voltar ao valor anterior), ou clique (o botão direito volta). Tom e velocidade valem para todas as músicas até você mudar de novo. As flags definem só os valores iniciais.

O timbre, a guia, a nota, o nível e o volume ficam salvos para a próxima vez, em `pioke.json`. A lista mostra seu recorde em cada música, no nível escolhido; não contam músicas interrompidas nem mais lentas que a original.

Com "Dar nota" ligada, a tela mostra as notas da melodia passando e a sua voz sobre elas: verde quando está afinada, laranja quando não.

A opção **MÚSICAS** alterna entre todas e só as que têm letra, e também fica salva.

**Ver por** (ou Tab) alterna entre a lista por música e a agrupada por artista.

Com o mouse, role a lista pela roda, pela barra lateral ou segurando os botões ↑ ↓ dela, que vão acelerando e param na última música. Segurar a seta do teclado faz o mesmo. Durante a música, os comandos do rodapé são clicáveis e a roda muda o volume.

Para achar uma música, digite parte do título ou do artista; acentos não fazem diferença e Esc limpa a busca.

Para salvar uma música em MP3, use o botão **Exportar MP3** da linha dela (→ e Enter, ou clique). O arquivo vai para a pasta `exports/`, com o tom, a velocidade, o timbre e a melodia guia que estiverem escolhidos: com a guia desligada, sai só o acompanhamento.

Com "Dar nota" ligada (ou `-record`), a nota aparece quando a música termina: na janela gráfica, uma tela com a pontuação e os melhores e piores trechos; no terminal, o relatório completo. Se você parar no meio, a nota vale só para o que já tinha tocado, e a tela diz até onde. Parar antes da primeira nota cantada volta direto para a lista. Músicas sem letra são gravadas, mas não valem nota.

* `-level easy|medium|hard`: nível de dificuldade da nota (padrão `medium`).

```bash
go run main.go -ui gui -record -level easy
```

### Subcomando `score`

Avalia uma gravação feita com `-record` contra a melodia de referência da música original: pontuação de afinação (com detecção de pitch YIN), ritmo e cobertura, além do detalhamento nota-a-nota.

```bash
go run ./cmd/pioke-cli score recordings/minha-musica_20260812-140750.wav -level medium
```

* `<gravacao.wav>` (posicional, obrigatório) — caminho do `.wav` salvo por `-record`. O `.json` de metadados correspondente (mesmo nome base) precisa estar ao lado.
* **Começo mais tolerante:** nos 3 primeiros segundos de canto, contados da primeira nota da melodia, os erros de afinação e de ritmo descontam 20% menos pontos, em todos os níveis. Notas não cantadas não ganham pontos. No detalhamento, essas notas aparecem com `*`.
* `-level easy|medium|hard` — nível de dificuldade (padrão `medium`). Controla a tolerância de afinação e de ritmo e a generosidade da nota. No fácil, cantar mal fica perto de 50, cantar razoavelmente chega a 90, e só cantando muito bem se passa de 95. Cantar em outra oitava, usar um microfone de volume baixo ou ter atraso no som não tira pontos. A tabela completa está em `pkg/scoring/preset.go`.
* `-song caminho` — sobrescreve a música de referência; por padrão usa a música gravada nos metadados da gravação.

---

## 📜 Licença

Este projeto está sob a licença **GNU General Public License v3.0 (GPLv3)**. Veja o arquivo `LICENSE` para mais detalhes.

Os instrumentos embutidos são uma seleção do SoundFont **Fluid R3 GM**, de Frank Wen, sob a licença MIT (ver [`pkg/soundfont/LICENSE-FluidR3.txt`](pkg/soundfont/LICENSE-FluidR3.txt)), tocados com a biblioteca [go-meltysynth](https://github.com/sinshu/go-meltysynth) (MIT). A exportação em MP3 usa a [shine-mp3](https://github.com/braheezy/shine-mp3) (LGPL).
