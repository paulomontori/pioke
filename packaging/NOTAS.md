A voz de quem canta ganha efeitos, como Reverb e Autotune, e a plateia dá nota e manda vídeos pelo celular. É uma versão de teste, pronta para usar sem instalar Go.

| Seu computador | Arquivo |
| :--- | :--- |
| Windows 10 ou 11 | `windows-x64.zip` |
| Linux comum (PC) | `linux-x64.tar.gz` |
| Raspberry Pi 3, 4, 5 ou Zero 2 W, com sistema de 64 bits | `linux-arm64.tar.gz` |

**Para abrir:** extraia o arquivo inteiro. No Windows, abra o `pioke.exe`; no Linux e no Raspberry Pi, rode `./pioke` dentro da pasta. O `LEIA-ME.txt` explica o resto.

**No Windows** pode aparecer o aviso "O Windows protegeu o computador", porque o programa não tem assinatura digital. Clique em "Mais informações" e em "Executar assim mesmo".

## Novidades

- **Efeitos na voz:** o microfone sai pela caixa de som com Reverb, Chorus, Afinada (puxa a voz para a nota certa) ou Autotune. Vêm desligados.
- **Nota do público:** a plateia vota de 1 a 10 pelo celular, e a média aparece ao lado da nota do PioKe.
- **Vídeos da plateia:** até 4 segundos, sem som. Dá para desligar.
- **Comandos pelo celular:** quem canta o próprio pedido começa, pausa e muda o tom e a velocidade.
- **Menu de configurações:** as opções saíram do topo da lista. Abre com F1 e, durante a música, com M.
- **Melodia em ondas:** outra opção de desenho das notas na tela.
- **Níveis mais diferentes:** o médio ficou mais exigente. Recordes antigos nele podem ficar mais difíceis de bater.

Para usar os efeitos, desligue o "Escutar este dispositivo" do Windows, ou a voz sai duas vezes. Se a voz atrasar na TV, escolha a caixa do computador em "Saída da voz". Se apitar, abaixe o "Volume da voz".

Para os celulares abrirem a página, permita o PioKe na rede quando o Windows perguntar. Ela só responde a aparelhos da rede local e pode ser desligada em "Celulares".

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

Os pacotes são montados e abertos automaticamente em computadores virtuais. Som, microfone, efeitos na voz, vídeos de iPhone e desempenho em aparelhos de verdade, principalmente no Raspberry Pi, ainda precisam de teste. [Conte o que encontrar](https://github.com/paulomontori/pioke/issues).
