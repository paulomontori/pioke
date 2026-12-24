# PioKe 🎤🎶

> **Interactive Real-Time Karaoke Engine & Chord Synthesizer built in Go.**

PioKe é uma engine de karaokê e sintetizador de acordes em tempo real, leve e multiplataforma, desenvolvida em Go. O projeto foi projetado para rodar com baixíssimo consumo de CPU e memória em computadores de baixo custo, Raspberry Pi, Smart TVs e sistemas embarcados.

---

## 🚀 Funcionalidades Implementadas

* **Parsing de Arquivos de Música:** Suporte a **MusicXML** (`.musicxml`, `.xml` e `.mxl`), **karaokê MIDI** (`.kar` e `.mid`), **JSON** e **YAML**.
* **Motor de Sincronização de Alta Precisão:** Loop de reprodução de 10 ms que acompanha a posição real do áudio, para a letra não se afastar do som.
* **Sintetizador de Áudio Polifônico com Timbre Selecionável:** cálculo de frequências musicais baseado em afinação A4 (440Hz), com envelope de attack/release para evitar picotado entre notas adjacentes. Três timbres, escolhíveis em tempo de execução (flag `-timbre`): **real** (instrumentos gravados, cada parte com o que a partitura pede, inclusive bateria; padrão), **aditivo** (fundamental + harmônicos com peso decrescente) e **Karplus-Strong** (corda dedilhada).
* **Interpretação da Partitura:** nos arquivos MusicXML, dinâmica (p, f, crescendo, acentos), apojaturas, trinados, mordentes, grupetos, trêmulos, arpejos e staccato.
* **Pipeline de Áudio Multiplataforma:** a música começa a tocar logo, com o som sempre gerado adiantado, e é reproduzida em PCM via **Oto v3** (`github.com/ebitengine/oto/v3`), então o que se ouve é igual ao arquivo exportado.
* **Camada de UI Desacoplada:** interface `Renderer` no pacote `pkg/ui`, com duas implementações: terminal (TUI, com Bubble Tea) e janela gráfica (GUI, com Ebitengine).
* **Avaliação de Canto (Scoring):** com o microfone ligado, a nota aparece ao fim da música, mesmo se ela for interrompida. O detector de pitch **YIN** compara o canto com a melodia, nota a nota, em afinação, ritmo e cobertura, com 3 níveis de dificuldade (`easy`/`medium`/`hard`). Gravações salvas podem ser reavaliadas com o subcomando `score`.
* **Tom e Velocidade Ajustáveis:** som, cifras, letra e nota acompanham a mudança.
* **Pedidos pelo celular:** um QR code na tela abre uma página na rede local, em que a plateia busca músicas, entra na fila manda emojis e vídeos curtos e dá nota para quem está cantando, que controla a própria música pelo celular.
* **Efeitos na voz:** a voz do microfone sai pela caixa de som com Reverb, Chorus, afinação discreta ou Autotune, que puxam o canto para as notas da música.
* **Exportação:** salva a música em MP3 ou WAV.
* **Arquitetura Modular:** Separação limpa entre os pacotes `pkg/model`, `pkg/parser`, `pkg/engine`, `pkg/synth`, `pkg/audio`, `pkg/scoring`, `pkg/playback`, `pkg/song` e `pkg/ui`.

---

## 🛠️ Arquitetura do Sistema

```
      Arquivo de música (.musicxml / .mxl / .kar / .mid / .json / .yaml)
                             │
                             ▼
                 pkg/song + pkg/parser
                             │ model.Song
                             ▼
     pkg/playback (tom, velocidade, pausa, gravação, nota)
          │                  │                    │
          ▼                  ▼                    ▼
      pkg/synth  ──PCM──► pkg/audio           pkg/engine
     (3 timbres)          (Oto v3)  ─posição─► (10 ms)
                             ▲                    │ eventos
                         microfone                ▼
                             │                  pkg/ui
                             ▼               (tui e gui)
                        pkg/scoring
```

Os detalhes de cada pacote estão em [`doc.md`](doc.md).

---

## 📁 Estrutura do Projeto

```
.
├── main.go                # Ponto de entrada (o mesmo programa de cmd/pioke-cli)
├── cmd/
│   ├── pioke-cli/         # Ponto de entrada alternativo
│   └── _debug_mxl/        # Ferramenta de desenvolvimento para inspecionar partituras
├── docs/
│   └── song_creation_guide.md  # Como escrever músicas em JSON/YAML
├── examples/              # Arquivos de exemplo dos formatos
├── packaging/             # Montagem e conferência dos pacotes prontos
├── pkg/
│   ├── audio/             # Saída de áudio, microfone e arquivos WAV/MP3
│   ├── cli/               # Linha de comando compartilhada pelos pontos de entrada
│   ├── cliflags/          # Leitura de flags em qualquer posição
│   ├── engine/            # Motor de reprodução e emissão de eventos
│   ├── golden/            # Retratos das músicas, usados pelos testes
│   ├── model/             # Formato interno da música (Karaoke) e eventos de reprodução
│   ├── parser/            # Traduz MusicXML, .kar/.mid e JSON/YAML para o formato interno
│   ├── party/             # Página dos celulares: fila de músicas, votos, vídeos e comandos
│   ├── playback/          # Orquestra reprodução, tom, velocidade, gravação e exportação
│   ├── profile/           # Preferências e recordes salvos em pioke.json
│   ├── scoring/           # Avaliação de canto: detecção de pitch (YIN) e pontuação nota a nota
│   ├── smf/               # Leitor de arquivos MIDI
│   ├── song/              # Biblioteca: varre a pasta de músicas e carrega cada formato
│   ├── songfile/          # Estrutura dos arquivos JSON/YAML
│   ├── soundfont/         # Amostras dos instrumentos do timbre real
│   ├── voice/             # Efeitos na voz ao vivo: afinação, chorus e reverb
│   ├── synth/             # Os três timbres, acordes, transposição e mixagem
│   └── ui/                # Abstração da UI, com terminal (tui) e janela gráfica (gui)
├── songs/                 # Músicas de exemplo e seus créditos
├── CHANGELOG.md           # O que mudou em cada versão
├── doc.md                 # Arquitetura do projeto (em inglês)
├── tasks.md               # Especificação, já concluída, do formato com sílabas
├── go.mod                 # Dependências do Go
└── README.md              # Documentação principal do repositório
```

---

## 📄 Formato de Arquivo de Música

O caminho mais simples é usar uma partitura MusicXML ou um arquivo `.kar`. Também dá para escrever a música em JSON ou YAML:

```json
{
  "title": "Marcha Soldado",
  "artist": "Tradicional brasileira",
  "bpm": 120,
  "key": "C",
  "time_signature": "2/4",
  "timeline": [
    {
      "time_ms": 0,
      "duration_ms": 1000,
      "chord": "C",
      "lyric": "Marcha, sol",
      "syllables": [
        { "text": "Mar", "offset_ms": 0, "duration_ms": 500, "pitch": "G4" },
        { "text": "cha, ", "offset_ms": 500, "duration_ms": 250, "pitch": "G4" },
        { "text": "sol", "offset_ms": 750, "duration_ms": 250, "pitch": "E4" }
      ]
    }
  ]
}
```

Só o `title` é obrigatório. Sem `syllables` com `pitch`, a música toca os acordes e mostra a letra, mas não vale nota. Todos os campos estão no [guia de criação de músicas](docs/song_creation_guide.md).

---

## 💻 Como Executar

### Versão pronta

Baixe o pacote do seu sistema na página de [versões](https://github.com/paulomontori/pioke/releases), extraia e abra o `pioke`. Há pacotes para Windows, Linux e Raspberry Pi (64 bits), e nenhum precisa do Go. A versão atual, `v0.1.0-beta.4`, é de teste. Para montar um pacote no seu computador, use `packaging/build.sh v1.0.0`; uma tag `v*` no GitHub monta, confere e publica todos.

O restante desta seção é para quem roda a partir do código.

### Pré-requisitos
* **Go 1.25** ou superior instalado.
* Compilador C (`gcc`) com CGO habilitado. No Linux, também os pacotes de desenvolvimento de áudio e vídeo: `sudo apt install libasound2-dev libgl1-mesa-dev libxrandr-dev libxcursor-dev libxinerama-dev libxi-dev libxxf86vm-dev`.
* Dispositivo de saída de áudio configurado.

### Executando a Aplicação
Para tocar a música de exemplo padrão no terminal:

```bash
go run main.go
```

Ou passar um arquivo de música customizado:

```bash
go run main.go caminho/para/sua_musica.mxl
```

O `cmd/pioke-cli` é o mesmo programa:

```bash
go run ./cmd/pioke-cli
```

Para abrir a interface gráfica, com seleção de músicas:

```bash
go run main.go -ui gui
```

Sem `-ui`, quem roda a partir do código abre o terminal, e os pacotes prontos abrem a janela. Informar uma música ou `-out` sempre usa o terminal.

### Músicas

A pasta `songs/` traz exemplos brasileiros e internacionais em domínio público, com letra, melodia e acompanhamento, duas delas com percussão (créditos em [`songs/CREDITOS.md`](songs/CREDITOS.md)). Para acrescentar outras, copie para lá arquivos `.mxl`, `.musicxml`, `.xml`, `.kar` ou `.mid`, ou escreva a música em JSON/YAML ([guia](docs/song_creation_guide.md)).

Onde encontrar partituras em MusicXML:

* [MuseScore.com](https://musescore.com): o maior acervo. As de domínio público são gratuitas; muitas outras exigem assinatura.
* [OpenScore Lieder](https://github.com/OpenScore/Lieder): mais de mil canções com voz e piano, todas CC0.
* [CPDL](https://www.cpdl.org): música vocal e coral.

Partituras no formato `.mscz` podem ser exportadas para MusicXML pelo [MuseScore Studio](https://musescore.org), que é gratuito. Para funcionar bem no karaokê, prefira partituras com a letra escrita sob a melodia. Desconfie de coleções automáticas: algumas têm a melodia errada.

Num `.kar` ou `.mid`, o arquivo não diz qual faixa é a cantada. O PioKe escolhe a que mais acompanha a letra e, se nenhuma convence, toca a música e mostra a letra, mas ela não vale nota. Os instrumentos embutidos são uma seleção: os que faltam tocam com o mais parecido, e `-soundfont` aceita um conjunto completo.

### Durante a música

* Se a letra começa nos 3 primeiros segundos, a música espera uma contagem de 3, 2, 1, já com a letra na tela. Cada número tem uma batida de baqueta, também na volta da pausa.
* **Espaço** (ou `P`): pausa. Ao apertar de novo, uma contagem de 3 segundos aparece na tela e a música continua do mesmo ponto; apertar durante a contagem cancela a volta. Na janela gráfica, **Enter** também funciona, para controles remotos. A gravação do microfone pausa junto e segue alinhada com a música.
* **← →** na janela gráfica: tom, até 6 semitons para cada lado. **- +**: velocidade, de 10 em 10%. A música recomeça do início com a mudança.
* **↑ ↓** na janela gráfica: volume.
* **F11** na janela gráfica: tela cheia.
* **N** na janela gráfica: pula a música, sem nota, e começa a próxima da fila dos celulares.
* **q** no terminal ou **Esc** na janela gráfica: encerra a música. Com "Dar nota" ligada, mostra a nota do que foi cantado até ali.

### Pedidos pelo celular

Com a janela gráfica aberta, há um QR code no canto da tela. Quem está no mesmo Wi-Fi aponta a câmera e, sem instalar nada, busca músicas, entra na fila com o próprio nome e manda emojis, que sobem na tela com o nome de quem mandou.

* O primeiro pedido abre a tela da fila, com o código grande. A próxima música começa sozinha depois de 15 segundos: **Enter** começa já, **Espaço** segura, **Delete** tira a música escolhida e **Esc** vai para a lista. Da lista, **Esc** ou um clique no código volta para a fila.
* A lista pode ser vista por música ou por artista.
* Cada celular pode ter até 3 músicas esperando e só tira da fila as suas.
* Quem está cantando um pedido seu pode começar, pausar, pular e mudar o tom e a velocidade pelo celular. Cada pedido começa no tom original.
* A plateia dá notas de 1 a 10, durante a música e no resultado. A nota do público é a média delas, de 0 a 100, e aparece ao lado da do PioKe, ou sozinha com "Dar nota" desligada. Quem canta não vota em si mesmo.
* O botão 🎬 manda um vídeo de até 4 segundos, sem som, que passa duas vezes na tela. O próprio celular corta e converte. **Delete** no computador tira o vídeo da tela, e "Vídeos da plateia" os desliga.
* Na primeira vez, o Windows pergunta se o PioKe pode usar a rede: permita em **redes privadas**. Se o celular não abrir a página, confira se ele está no mesmo Wi-Fi: redes de visitante costumam separar os aparelhos.
* A página só responde a aparelhos da rede local e não usa a internet. Qualquer um nessa rede pode participar; para desligar, mude **Celulares** para "Não".

### Flags

* `-ui tui|gui`: interface no terminal ou em janela gráfica. Com `gui`, a música é escolhida na tela, então não informe um arquivo nem use `-out`.
* `-timbre real|additive|karplus`: escolhe o som. `real` (padrão) usa instrumentos gravados; `additive` é um sintetizador e `karplus` uma corda dedilhada simples. Os dois últimos preparam a música bem mais rápido, o que ajuda em computadores fracos. Ex: `go run main.go -timbre additive musica.mxl`.
* `-soundfont arquivo.sf2`: troca os instrumentos embutidos, que são uma versão reduzida, por outro SoundFont General MIDI, como o [FluidR3 completo](https://packages.debian.org/stable/fluid-soundfont-gm).
* Para trocar os instrumentos sem usar a flag, ponha o SoundFont na pasta do programa com o nome `instrumentos.sf2`: ele é usado sempre que existir. Boa opção: [MuseScore_General.sf2](https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/) (206 MB, licença MIT).
* `-out musica.mp3`: em vez de tocar, salva a música em um arquivo, em poucos segundos, com o timbre escolhido e com ou sem a melodia guia. A extensão escolhe o formato: `.mp3` (256 kbps, com título e artista) para ouvir e compartilhar, ou `.wav` (sem compressão, cerca de 5 vezes maior) para editar. Sem extensão, sai em MP3.
* `-record`: grava o microfone durante a música e mostra a nota no fim. A gravação fica em `recordings/<música>_<data-hora>.wav`, com um `.json` de metadados ao lado (música, timbre, tom, velocidade e alinhamento com a música), e pode ser reavaliada com o subcomando `score` (abaixo). Se não houver microfone, a música toca normalmente, só sem gravar. Só as 10 gravações mais recentes são mantidas; as mais antigas são apagadas. Não funciona junto com `-out`.

  > **Cantando com caixa de som?** O microfone também capta a música, e ela pode atrapalhar a nota. Use fone de ouvido ou cante perto do microfone. O PioKe avisa quando a gravação parece ter só o som da caixa, sem ninguém cantando, mas não separa a caixa de uma voz cantando junto.

  > **Build com CGO:** a captura de microfone usa [`malgo`](https://github.com/gen2brain/malgo), que depende de CGO: é preciso ter um compilador C instalado (`gcc`) e `CGO_ENABLED=1` (padrão do Go quando há compilador disponível) para compilar o projeto. No Windows, uma forma simples de instalar: `winget install -e --id BrechtSanders.WinLibs.POSIX.UCRT` (adicione a pasta `mingw64\bin` da instalação ao PATH). No Raspberry Pi/Linux, o `gcc` costuma já estar disponível ou é um `apt install build-essential`.

* `-transpose -2`: muda o tom, em semitons, de -12 a 12. Som, cifras e nota acompanham.
* `-speed 80`: muda a velocidade, em porcentagem da original, de 50 a 150, sem mudar o tom.
* `-guide-volume 35`: volume da melodia guia, de 1 a 100.
* `-guide=false`: toca só o acompanhamento (ou os acordes, se a música não tiver acompanhamento), sem a melodia guia.

* `-version`: mostra a versão. Use sozinha.

As flags podem vir em qualquer posição em relação ao caminho da música.

### Sua nota

Na janela gráfica, as opções ficam no menu **Configurações**: **F1** ou o botão no alto da lista (suba a partir da primeira música para chegar nele) e, durante a música, **M**. Use ↑ ↓ para escolher e ← → para mudar, ou o mouse. A música continua com o menu aberto e só recomeça, ao fechar, se a mudança precisar disso.

"Efeito na voz" faz o microfone sair pela caixa de som, com **Reverb**, **Chorus**, **Afinada** (puxa a voz para a nota certa) ou **Autotune** (o mesmo, com som robótico); durante a música, **V** alterna entre eles. A nota continua sendo dada pela voz original. Para funcionar bem:

* Desligue o "Escutar este dispositivo" do Windows, se estiver ligado, ou a voz sai duas vezes.
* TVs costumam atrasar o som. Se a voz voltar atrasada, escolha a caixa do computador em "Saída da voz" ou use o modo jogo da TV.
* Se apitar, abaixe o "Volume da voz" ou afaste o microfone da caixa.

 Tom e velocidade valem para todas as músicas até você mudar de novo. As flags definem só os valores iniciais.

O timbre, a guia, a nota, o nível e o volume ficam salvos para a próxima vez, em `pioke.json`. Uma flag passada na linha de comando vale mais que o valor salvo. A lista mostra seu recorde em cada música, no nível escolhido; não contam músicas interrompidas nem mais lentas que a original.

Com "Dar nota" ligada, a tela mostra as notas da melodia passando e a sua voz sobre elas: verde quando está afinada, laranja quando não. A tolerância depende do nível. "Melodia na tela" troca o desenho entre barras e ondas.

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

* `<gravacao.wav>` (posicional, obrigatório): caminho do `.wav` salvo por `-record`. O `.json` de metadados correspondente (mesmo nome base) precisa estar ao lado.
* **Começo mais tolerante:** nos 3 primeiros segundos de canto, contados da primeira nota da melodia, os erros de afinação e de ritmo descontam 20% menos pontos, em todos os níveis. Notas não cantadas não ganham pontos. No detalhamento, essas notas aparecem com `*`.
* `-level easy|medium|hard`: nível de dificuldade (padrão `medium`). Controla a tolerância de afinação e de ritmo e a generosidade da nota. No fácil, cantar mal fica perto de 50, cantar razoavelmente chega a 90, e só cantando muito bem se passa de 95. No médio, quem canta razoavelmente fica perto de 80, e no difícil, de 65. Cantar em outra oitava, usar um microfone de volume baixo ou ter atraso no som não tira pontos. A tabela completa está em `pkg/scoring/preset.go`.
* `-song caminho`: sobrescreve a música de referência; por padrão usa a música gravada nos metadados da gravação.

---

## 📜 Licença

Este projeto está sob a licença **GNU Affero General Public License v3.0 (AGPL-3.0)**. Veja o arquivo `LICENSE` para mais detalhes.

Os instrumentos embutidos são uma seleção do SoundFont **Fluid R3 GM**, de Frank Wen, sob a licença MIT (ver [`pkg/soundfont/LICENSE-FluidR3.txt`](pkg/soundfont/LICENSE-FluidR3.txt)), tocados com a biblioteca [go-meltysynth](https://github.com/sinshu/go-meltysynth) (MIT). A exportação em MP3 usa a [shine-mp3](https://github.com/braheezy/shine-mp3) (LGPL).
