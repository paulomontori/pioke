O PioKe agora abre karaokê em MIDI, e as músicas começam a tocar quase na hora. É uma versão de teste, pronta para usar sem instalar Go.

| Seu computador | Arquivo |
| :--- | :--- |
| Windows 10 ou 11 | `windows-x64.zip` |
| Linux comum (PC) | `linux-x64.tar.gz` |
| Raspberry Pi 3, 4, 5 ou Zero 2 W, com sistema de 64 bits | `linux-arm64.tar.gz` |

**Para abrir:** extraia o arquivo inteiro. No Windows, abra o `pioke.exe`; no Linux e no Raspberry Pi, rode `./pioke` dentro da pasta. O `LEIA-ME.txt` explica o resto.

**No Windows** pode aparecer o aviso "O Windows protegeu o computador", porque o programa não tem assinatura digital. Clique em "Mais informações" e em "Executar assim mesmo".

## Novidades

- **Karaokê em MIDI (`.kar` e `.mid`):** letra, acompanhamento e nota, com duetos. Arquivos com pedaços danificados tocam com o que se salva.
- **Música quase na hora:** o som continua sendo gerado enquanto ela toca.
- **Listas grandes:** pastas com milhares de músicas abrem bem mais rápido.
- **Mais clareza:** o PioKe avisa antes de gravar quando a música não vale nota, e no terminal a letra aparece em linhas.

A lista completa está no [CHANGELOG](https://github.com/paulomontori/pioke/blob/main/CHANGELOG.md).

## O que tem

- 19 partituras de exemplo em domínio público. Você pode colocar as suas direto na pasta `songs` (subpastas não são lidas).
- Instrumentos reais, com bateria, e melodia guia que pode ser desligada.
- Tom e velocidade ajustáveis.
- Nota para quem canta, com microfone, mesmo parando no meio, e a sua voz desenhada sobre as notas da melodia.
- Busca, recordes por música e preferências salvas.
- Exportação em MP3.

## O que ainda não foi testado

Os pacotes são montados e abertos automaticamente em computadores virtuais. Som, microfone e desempenho em aparelhos de verdade, principalmente no Raspberry Pi, ainda precisam de teste. [Conte o que encontrar](https://github.com/paulomontori/pioke/issues).
