PioKe - open source karaoke
https://github.com/paulomontori/pioke

PARA USAR EM PORTUGUÊS: abra o PioKe, aperte F1 e mude "Language (Idioma)".

HOW TO OPEN IT

Windows
  Extract the whole .zip file (right-click, "Extract All") and open pioke.exe.
  The program has no digital signature, so Windows may show the warning
  "Windows protected your PC". Click "More info" and then "Run anyway".

Linux and Raspberry Pi
  Extract the file and, in the terminal, inside the extracted folder:

      ./pioke

  You need a graphical desktop. If some library is missing
  (Debian, Ubuntu and Raspberry Pi OS):

      sudo apt install libasound2 libgl1 libgles2 libx11-6 libxrandr2 libxcursor1 libxinerama1 libxi6 libxxf86vm1

  On newer versions, replace libasound2 with libasound2t64.
  If the song takes long to start, change Timbre, in Settings, to "Synthesizer".

HOW TO USE IT

  Arrows         choose the song; going up from the first one leads to Settings
  Enter          play
  F1             settings (during the song, M)
  Type           search by title or artist
  Tab            view by song or by artist
  Mouse          click to play; the wheel scrolls the list and, during the song,
                 changes the volume
  Space          pause
  During the song:
    Up, down           volume
    Left, right        key (the song restarts)
    - and +            speed (the song restarts)
    V                  voice effect
    N                  skip to the next one in the queue
  Esc            stop or go back
  F11            full screen

  To get a score, turn on "Score my singing" in Settings, use a microphone and,
  preferably, headphones.

LANGUAGE

  PioKe starts in English. In Settings, "Language (Idioma)" changes it to
  Portuguese, on the phones' page too.

VOICE EFFECTS

  In Settings, "Voice effect" makes the microphone come out of the speakers with
  Reverb, Chorus, In tune (pulls the voice to the right note) or Autotune.
  First turn off Windows' "Listen to this device", or the voice comes out twice.
  If the voice lags on the TV, choose the computer's speakers in "Voice output".
  If it squeals, turn down the "Voice volume" or move the microphone away from
  the speakers.

REQUESTS FROM PHONES

  Point the phone's camera at the code in the corner of the screen. Anyone on
  the same Wi-Fi can search for songs, join the queue, send emojis and videos of
  up to 4 seconds and score whoever is singing. The singer can pause, skip
  and change the key and speed from their own phone. Delete removes a video from
  the screen.
  The first time, Windows asks whether PioKe may use the network: allow it on
  private networks. To turn this off, change "Phones" to "No".

SONGS

  Put your songs in the songs folder: scores (.mxl, .musicxml or .xml) with
  lyrics and melody, or karaoke files (.kar or .mid). Exported songs go to the
  exports folder, and the recordings of your voice to the recordings folder,
  which stay only on your computer.

LICENSE

  PioKe is free software, under the AGPL-3.0 license. The source code of each
  version is at the address above. The licenses of everything that comes with it
  are in the licenses folder.
