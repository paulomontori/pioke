The singer's voice gets effects, such as Reverb and Autotune, and the audience scores and sends videos from their phones. This is a test version, ready to use without installing Go.

| Your computer | File |
| :--- | :--- |
| Windows 10 or 11 | `windows-x64.zip` |
| Ordinary Linux (PC) | `linux-x64.tar.gz` |
| Raspberry Pi 3, 4, 5 or Zero 2 W, with a 64-bit system | `linux-arm64.tar.gz` |

**To open it:** extract the whole file. On Windows, open `pioke.exe`; on Linux and Raspberry Pi, run `./pioke` inside the folder. `README.txt` explains the rest.

**On Windows** the warning "Windows protected your PC" may appear, because the program has no digital signature. Click "More info" and then "Run anyway".

## What's new

- **English and Portuguese:** PioKe starts in English; to change it, press F1 and choose "Language (Idioma)". It applies to the phones' page too.
- **Voice effects:** the microphone comes out of the speakers with Reverb, Chorus, In tune (pulls the voice to the right note) or Autotune. They come turned off.
- **Audience's score:** the audience votes from 1 to 10 on their phones, and the average appears next to PioKe's score.
- **Audience videos:** up to 4 seconds, without sound. They can be turned off.
- **Controls on the phone:** whoever sings their own request starts, pauses and changes the key and speed.
- **Settings menu:** the options moved from the top of the list. It opens with F1 and, during the song, with M.
- **Melody as waves:** another way of drawing the notes on screen.
- **More distinct levels:** medium is more demanding. Old records on it may be harder to beat.

To use the effects, turn off Windows' "Listen to this device", or the voice comes out twice. If the voice lags on the TV, choose the computer's speakers in "Voice output". If it squeals, turn down the "Voice volume".

For the phones to open the page, allow PioKe on the network when Windows asks. It only answers devices on the local network and can be turned off in "Phones".

The full list is in the [CHANGELOG](https://github.com/paulomontori/pioke/blob/main/CHANGELOG.md).

## What it has

- 19 example scores in the public domain. You can put your own directly in the `songs` folder (subfolders are not read).
- MIDI karaoke (`.kar` and `.mid`) and MusicXML scores.
- Real instruments, with drums, and a guide melody that can be turned off.
- Adjustable key and speed.
- A score for the singer, with a microphone, even when stopping halfway, and your voice drawn over the notes of the melody.
- Search, records per song and saved preferences.
- MP3 export.

## What has not been tested yet

The packages are built and opened automatically on virtual computers. Sound, microphone, voice effects, iPhone videos and performance on real devices, especially on the Raspberry Pi, still need testing. [Tell us what you find](https://github.com/paulomontori/pioke/issues).
