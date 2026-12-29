# PhonieGo

A music box for home use: place an NFC card on it and music plays. A few buttons and a web UI do the rest.

![Design of a box: a purple cube with four coloured buttons on top, a speaker on the front and a music note on the side](docs/images/box.jpg)

*Box design and picture by [MisterMirko](https://github.com/MisterMirko)*

PhonieGo is a new program for boxes like the [Phoniebox](https://github.com/MiczFlor/RPi-Jukebox-RFID). It aims to start fast, with the startup sound within 7 seconds of kernel start, and to have a web UI that is good to use on a phone.

## Features

- **Fast start:** on the tested box, the startup sound plays 6.5 s after kernel start. Five cold boots with 5,000 songs differed by only a few hundredths of a second from the median, see [Boot time](docs/boot-time.md).
- **Reliable shutdown:** from a card, a button, the web UI or when idle, and a short sound confirms it. The tested box switched itself off in all ten measured shutdowns. Two earlier *restarts* hung, which is [still open](https://github.com/Jonny1797/PhonieGo/issues/59).
- **Cards** play a folder, an album or a song, or run commands. Lifting a card pauses the music, or the box keeps playing, as you prefer.
- **Every card remembers its position**, also after the box was switched off.
- **Buttons** are optional, with short and long presses and combinations.
- **Web UI for the phone:** play, search and upload music, register cards and change settings.
- **Made for children:** a maximum volume, and an optional PIN for everything except playing and volume.
- **Easy updates:** update from the web UI or with one command. If the new version doesn't start, the box goes back to the previous one.

### Compared with Phoniebox 3

PhonieGo does fewer things than [Phoniebox 3](https://github.com/MiczFlor/RPi-Jukebox-RFID/tree/future3/main) (future3) and concentrates on starting fast and on the web UI. As of December 2026:

| | PhonieGo | Phoniebox 3 |
|---|---|---|
| Kernel start to startup sound¹ | 6.5 s | about 20 s, after tuning (version 3.6.0) |
| Shutdown by card, button, web UI or when idle | yes | yes |
| Resume position per card | yes | [not yet](https://github.com/MiczFlor/RPi-Jukebox-RFID/blob/future3/main/documentation/developers/status.md) |
| Upload music in the web UI | yes | [not yet](https://github.com/MiczFlor/RPi-Jukebox-RFID/issues/2138) |
| Update an installed box | web UI or one command | [new installation](https://github.com/MiczFlor/RPi-Jukebox-RFID/blob/future3/main/documentation/builders/update.md) |
| Podcasts and web radio | no | yes |
| Bluetooth speakers, MQTT | no | yes |
| Sleep timer, Wi-Fi hotspot | planned | yes |
| Card readers | MFRC-522 | several, also over USB |
| Raspberry Pi | 64-bit models | all models |

¹ Measured on our hardware: a Raspberry Pi 3A+ with the [Loud Raspberry Pi HAT](https://lectronz.com/products/loud-raspberry-hat) and an MFRC-522 card reader, running Raspberry Pi OS. These are our own measurements, not a test under identical conditions, and other hardware may start faster or slower.

We haven't compared how reliably the two shut down.

## Web UI

The web UI is made for phones, in English and German, with a light and a dark mode.

| Player | Music | Cards |
|---|---|---|
| ![Player screen: a large cover, the song title, a progress bar, playback buttons and the volume](docs/images/web-ui-player.png) | ![Music screen: search, buttons to add music and rescan, and folders shown as covers](docs/images/web-ui-music.png) | ![Cards screen in dark mode: the registered cards with their names and covers](docs/images/web-ui-cards.png) |

## Status

PhonieGo is in early development. The [changelog](CHANGELOG.md) lists what is in each [release](https://github.com/Jonny1797/PhonieGo/releases).

- **Works:** cards that play a folder, an album or a song, cards that run commands such as shutting down, resuming where a card left off, buttons, the startup sound, a maximum volume, and the web UI for playing, uploading music, registering cards and changing settings
- **Not built yet:** setting up Wi-Fi in the web UI, a sleep timer, and syncing music from a server

The [open issues](https://github.com/Jonny1797/PhonieGo/issues) show what comes next.

## Hardware

- A 64-bit Raspberry Pi; the Zero 2 W is the recommended minimum
- A sound card with speakers, such as the [Loud Raspberry Pi HAT](https://lectronz.com/products/loud-raspberry-hat), another I2S card, a USB sound card or the headphone jack
- MFRC-522 card reader, connected through SPI
- Any number of buttons, or none
- SD card with at least 16 GB

Only a Raspberry Pi 3A+ with the Loud HAT and an MFRC-522 is tested; the rest is expected to work. See [Installing a box](docs/install.md).

## Getting started

- **Set up a box:** follow [Installing a box](docs/install.md).
- **Try it without a box, or change the code:** see [Contributing](CONTRIBUTING.md). PhonieGo also runs on a Linux laptop with simulated cards.

## More documentation

- [Idea](docs/idea.md): how PhonieGo should behave, and what is planned
- [Glossary](GLOSSARY.md): what the terms mean
- [Design decisions](docs/adr/): why it is built this way
- [Boot test](docs/boot-test.md): how fast a box can start

## License

PhonieGo uses the [MIT license](LICENSE). Releases also contain [MPD](https://www.musicpd.org/), which uses the GPL. Its source is published with each release.

## Thanks

A big thank you to [MisterMirko](https://github.com/MisterMirko) for his patience and dedication in designing and printing this lovely box.
