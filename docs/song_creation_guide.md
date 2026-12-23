# Guia de Criação de Músicas para o PioKe

Este manual orienta como criar arquivos de música compatíveis com o **PioKe** nos formatos **JSON** ou **YAML**. Salve os arquivos na pasta `songs/`.

Se você já tem a música em MusicXML (`.musicxml`, `.xml` ou `.mxl`) ou em karaokê MIDI (`.kar` ou `.mid`), não precisa deste guia: basta copiá-la para a mesma pasta.

---

## 📄 Formatos Suportados

Este guia vale para arquivos `.json`, `.yaml` e `.yml`. Você pode organizar a estrutura de forma **plana** (campos na raiz) ou **encapsulada** (com a chave `metadata`).

---

## 🎼 Estrutura Básica

Um arquivo de música é composto por duas partes principais:
1. **Cabeçalho/Metadados**: Informações sobre título, artista, tom e BPM.
2. **Linha do Tempo (`timeline`)**: Lista de eventos sincronizados por tempo contendo letras, acordes e propriedades avançadas de canto.

---

## 🛠️ Campos de Metadados

| Campo | Tipo | Obrigatório | Descrição |
| :--- | :--- | :--- | :--- |
| `title` | `string` | **Sim** | Nome da música |
| `artist` | `string` | Não | Nome do artista/banda |
| `bpm` | `int` | Não | Batidas por minuto. Só é usado para calcular durações ausentes; não muda os tempos informados |
| `key` | `string` | Não | Tom principal da música (ex: `"C"`, `"Am"`, `"E"`) |
| `time_signature` | `string` | Não | Fórmula de compasso (ex: `"4/4"`, `"3/4"`) |

---

## ⏱️ Campos da Linha do Tempo (`timeline`)

Cada item da lista `timeline` representa um evento num determinado momento da música:

| Campo | Tipo | Descrição |
| :--- | :--- | :--- |
| `time_ms` | `int64` | Início do evento, em milissegundos a partir do começo da música (ex: `15000`). |
| `timestamp` | `string` | Alternativa a `time_ms`, em texto (ex: `"00:15.00"`). Só vale se `time_ms` estiver ausente ou for 0. |
| `duration_ms` | `int64` | Duração do evento em milissegundos. |
| `lyric` | `string` | Trecho da letra. Um texto que começa com `[`, como `"[INTRO]"`, é um marcador e não conta como letra. |
| `chord` | `string` | Cifra do acorde (ex: `"C"`, `"Am"`, `"G7"`, `"D7/F#"`). |
| `syllables` | `array` | Sílabas com tempo e nota. É a melodia da música. |
| `accompaniment` | `array` | Notas que soam junto com a melodia, sem letra. Usa os mesmos campos de `syllables`. |
| `velocity` | `int` | Intensidade (0-127). É lido, mas ainda não muda o som. |
| `articulation` | `string` | Articulação (ex: `"legato"`, `"staccato"`). É lido, mas ainda não muda o som. |

### Estrutura de Sílabas (`syllables`)

Para um controle mais preciso do karaokê e avaliação de afinação, você pode detalhar as sílabas dentro de um evento da timeline:

| Campo | Tipo | Descrição |
| :--- | :--- | :--- |
| `text` | `string` | O texto da sílaba. Na última sílaba de cada palavra, inclua o espaço no fim (ex: `"Mar"`, `"cha "`). |
| `offset_ms` | `int64` | Tempo de início da sílaba relativo ao `time_ms` do evento pai. |
| `duration_ms` | `int64` | Duração da sílaba em milissegundos. |
| `pitch` | `string` | Nota da melodia, com a oitava (ex: `"G4"`, `"C#5"`). O Dó central é `"C4"`. |
| `tied` | `bool` | `true` se a sílaba prolonga a nota anterior, sem novo ataque. |

No `accompaniment`, três campos a mais valem no timbre `real`:

| Campo | Tipo | Descrição |
| :--- | :--- | :--- |
| `program` | `int` | Instrumento General MIDI, de 1 a 128 (ex: `25` = violão de náilon). Sem ele, piano. |
| `velocity` | `int` | Intensidade da nota, de 1 a 127. |
| `drum` | `int` | Peça de percussão General MIDI (ex: `38` = caixa), no lugar de `pitch`. |

### O que toca e o que vale nota

* **Só `chord` e `lyric`:** toca os acordes e mostra a letra, mas não dá para avaliar o canto.
* **`syllables` com `pitch`:** toca a melodia guia, e a música vale nota. Nesse evento, o acorde aparece na tela, mas não soa junto com a melodia.
* **Com a melodia guia desligada:** toca o `accompaniment` ou, se a música não tiver nenhum, os acordes.

---

## 💡 Exemplos Completos

Os dois usam o começo de "Marcha Soldado", música tradicional em domínio público.

### 1. Exemplo em YAML (simples)

```yaml
title: "Marcha Soldado"
artist: "Tradicional brasileira"
bpm: 120
key: "C"
time_signature: "2/4"
timeline:
  - time_ms: 0
    duration_ms: 3000
    chord: "C"
    lyric: "Marcha, soldado, cabeça de pa"
  - time_ms: 3000
    duration_ms: 1000
    chord: "G7"
    lyric: "pel"
```

### 2. Exemplo em JSON (com sílabas, vale nota)

```json
{
  "metadata": {
    "title": "Marcha Soldado",
    "artist": "Tradicional brasileira",
    "bpm": 120,
    "key": "C",
    "time_signature": "2/4"
  },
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
    },
    {
      "time_ms": 1000,
      "duration_ms": 1000,
      "chord": "C",
      "lyric": "dado, ca",
      "syllables": [
        { "text": "da", "offset_ms": 0, "duration_ms": 500, "pitch": "C4" },
        { "text": "do, ", "offset_ms": 500, "duration_ms": 250, "pitch": "C4" },
        { "text": "ca", "offset_ms": 750, "duration_ms": 250, "pitch": "E4" }
      ]
    }
  ]
}
```

---

## 🔍 Regras Importantes

1. **Validação do Título**: O campo `title` é obrigatório. Se um arquivo for criado sem título, a biblioteca do PioKe irá ignorá-lo automaticamente ao escanear a pasta.
2. **Nomes de Acordes**: Use cifras comuns, inclusive com extensões e baixo (ex: `C#`, `Dm7`, `C7M`, `E5+`, `D7/F#`). Se a tônica for reconhecida e o resto não, toca o acorde simples, maior ou menor.
3. **Ordenação Temporal**: Certifique-se de que os valores de `time_ms` estão em ordem crescente na lista `timeline`.
4. **Eventos sem Sílabas**: Se o campo `syllables` não for fornecido, o PioKe exibe o campo `lyric` durante todo o evento e toca o acorde de `chord`.
5. **Tempos Ausentes**: Eventos sem `time_ms` nem `timestamp`, ou com `time_ms: 0` depois do primeiro, começam no fim do evento anterior; sem `duration_ms`, a duração é inferida pelo próximo evento, pelo anterior ou por um compasso no BPM da música. Um `timestamp` inválido impede o carregamento.
