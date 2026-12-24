Agora a plateia participa pelo celular: pede músicas, entra na fila e manda emojis para a tela. É uma versão de teste, pronta para usar sem instalar Go.

| Seu computador | Arquivo |
| :--- | :--- |
| Windows 10 ou 11 | `windows-x64.zip` |
| Linux comum (PC) | `linux-x64.tar.gz` |
| Raspberry Pi 3, 4, 5 ou Zero 2 W, com sistema de 64 bits | `linux-arm64.tar.gz` |

**Para abrir:** extraia o arquivo inteiro. No Windows, abra o `pioke.exe`; no Linux e no Raspberry Pi, rode `./pioke` dentro da pasta. O `LEIA-ME.txt` explica o resto.

**No Windows** pode aparecer o aviso "O Windows protegeu o computador", porque o programa não tem assinatura digital. Clique em "Mais informações" e em "Executar assim mesmo".

## Novidades

- **Pedidos pelo celular:** um QR code no canto da tela abre uma página, sem instalar nada, para quem está no mesmo Wi-Fi buscar músicas e entrar na fila com o próprio nome.
- **Fila automática:** a próxima música começa sozinha depois de 15 segundos, e dá para começar já, segurar ou tirar pedidos.
- **Emojis para quem canta:** sobem na tela com o nome de quem mandou.

Na primeira vez, o Windows pergunta se o PioKe pode usar a rede. Permita, ou os celulares não abrem a página. Ela só responde a aparelhos da rede local e pode ser desligada em "Celulares".

A lista completa está no [CHANGELOG](https://github.com/paulomontori/pioke/blob/main/CHANGELOG.md).

## O que tem

- 19 partituras de exemplo em domínio público. Você pode colocar as suas direto na pasta `songs` (subpastas não são lidas).
- Karaokê em MIDI (`.kar` e `.mid`) e partituras em MusicXML.
- Instrumentos reais, com bateria, e melodia guia que pode ser desligada.
- Tom e velocidade ajustáveis.
- Nota para quem canta, com microfone, mesmo parando no meio, e a sua voz desenhada sobre as notas da melodia.
- Busca, recordes por música e preferências salvas.
- Exportação em MP3.

## O que ainda não foi testado

Os pacotes são montados e abertos automaticamente em computadores virtuais. Som, microfone e desempenho em aparelhos de verdade, principalmente no Raspberry Pi, ainda precisam de teste. [Conte o que encontrar](https://github.com/paulomontori/pioke/issues).
