# Changelog

O que mudou em cada versão do PioKe. O histórico completo está nos [commits](https://github.com/paulomontori/pioke/commits/main).

## Próxima versão

- Pular a música e ir direto para a próxima da fila: tecla N no computador ou botão Pular no celular de quem está cantando.
- Lista por artista também na página dos celulares.
- Efeitos na voz mais naturais: a afinação não estala nem deixa a voz anasalada, o Reverb e o Chorus ficaram mais suaves, e a voz alta não sai mais rasgada.

## v0.1.0-beta.4 (2026-12-24)

A voz ganha efeitos, e a plateia dá nota.

- Efeitos na voz: o microfone sai pela caixa de som com Reverb, Chorus, afinação discreta ou Autotune, com volume e saída de som próprios. A nota continua valendo pela voz original.
- Nota do público, dada pelos celulares, ao lado da nota do PioKe.
- Vídeos de até 4 segundos mandados pelos celulares.
- Quem canta um pedido feito pelo celular pode começar, pausar e mudar tom e velocidade por ele.
- As opções saíram do topo da lista para um menu, que também abre durante a música.
- A melodia na tela pode aparecer em ondas.
- Os níveis de dificuldade ficaram mais diferentes entre si: o médio ficou mais exigente, e a cor da voz na tela acompanha o nível. Recordes antigos no médio podem ficar mais difíceis de bater.

## v0.1.0-beta.3 (2026-12-24)

A plateia participa pelo celular.

- Pedidos pelo celular: um QR code no canto da tela abre uma página, na rede local, para buscar músicas, entrar na fila e mandar emojis para a tela. A próxima da fila começa sozinha. Dá para desligar em "Celulares".

## v0.1.0-beta.2 (2026-12-24)

Karaokê em MIDI e músicas que começam a tocar quase na hora.

- Leitura de karaokê em MIDI (`.kar` e `.mid`): letra com as quebras de linha do arquivo, todas as faixas, e volume, pan, pedal e pitch bend no timbre `real`. A melodia que vale nota é encontrada automaticamente.
- Duetos em `.kar`, com um cantor em cada faixa, valem nota nas duas vozes.
- Arquivos `.kar` e `.mid` com pedaços danificados tocam com o que se salva.
- Título e artista de `.kar` combinam as marcas do arquivo com o nome dele, no padrão "Artista - Título".
- A lista abre bem mais rápido em pastas com milhares de músicas.
- A música começa a tocar quase na hora: o resto do som é gerado enquanto ela toca.
- No terminal, a letra aparece em linhas, e não por compasso.
- As cifras mudam na hora certa dentro do compasso.
- Uma nota ligada interrompida no meio não conta mais pela metade na nota parcial.
- Uma música com letra mas sem melodia conhecida avisa que não vale nota antes de gravar.

## v0.1.0-beta.1 (2026-12-22)

Primeira versão com pacotes prontos, para teste.

### Músicas

- Leitura de JSON, YAML e MusicXML (`.musicxml`, `.xml` e `.mxl`).
- Partituras tocadas inteiras: todas as partes, repetições, casas, D.C., D.S., Coda e Fine, com dinâmica, enfeites, instrumentos e percussão.
- 19 partituras de exemplo em domínio público, duas delas com percussão.

### Som

- Três timbres: instrumentos gravados (padrão), sintetizador aditivo e corda Karplus-Strong. Aceita outro SoundFont com `-soundfont`.
- Melodia guia com volume ajustável, ou desligada.
- Tom de -12 a 12 semitons e velocidade de 50 a 150%.
- Exportação em MP3 e WAV, sem precisar tocar a música.
- Letra sincronizada pela posição real do áudio.

### Nota

- Gravação do microfone e avaliação de afinação, ritmo e cobertura, em três níveis.
- Nota mais generosa, sem descontar por oitava, microfone baixo ou atraso do som.
- Nota parcial quando a música é interrompida.
- Aviso quando a gravação parece ter só o som da caixa.
- Subcomando `score` para reavaliar gravações.

### Interface

- Terminal e janela gráfica, com pausa e contagem antes de cantar.
- Na janela: busca, visão por artista, filtro de músicas com letra, uso pelo mouse, afinação ao vivo, recordes e preferências salvas.

### Pacotes

- Windows (x64), Linux (x64) e Raspberry Pi (64 bits), montados e conferidos automaticamente.
