# PhonieGo

A music box for home use: place an NFC card on it and music plays. A few buttons and a web UI do the rest.

![Design of a box: a purple cube with four coloured buttons on top, a music note on the front and a speaker on the side](docs/images/box.jpg)

*Picture by [MisterMirko](https://github.com/MisterMirko)*

PhonieGo is a new program for boxes like the [Phoniebox](https://github.com/MiczFlor/RPi-Jukebox-RFID). It aims to start fast, with the startup sound within 7 seconds of kernel start, and to have a web UI that is good to use on a phone.

## Web UI

The web UI is made for phones, in English and German, with a light and a dark mode.

| Player | Music | Cards |
|---|---|---|
| ![Player screen: a large cover, the song title, a progress bar, playback buttons and the volume](docs/images/web-ui-player.png) | ![Music screen: search, buttons to add music and rescan, and folders shown as covers](docs/images/web-ui-music.png) | ![Cards screen in dark mode: the registered cards with their names and covers](docs/images/web-ui-cards.png) |

## Status

PhonieGo is in early development, and there are only [pre-releases](https://github.com/Jonny1797/PhonieGo/releases) so far.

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
