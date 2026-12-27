# PhonieGo: idea

Status: starting point for the design, 2026-12-26. Nothing is built yet.
Everything under [Behaviour](#behaviour) and [Scope](#scope) is decided by the owner. Terms are defined in the [glossary](../GLOSSARY.md).

## What and why

A music box for home use: place an NFC card on it and music plays. A few buttons and a web UI do the rest.

It replaces a box running [RPi-Jukebox-RFID](https://github.com/MiczFlor/RPi-Jukebox-RFID) (Phoniebox) 3.6.0. Reasons for a rewrite instead of maintaining a fork:

- Boot is slow: about 20 s from kernel start to the startup sound, after tuning.
- The web UI is very basic.
- A day and a half in the code turned up several simple bugs, and the project moves slowly.

## Goals

1. **Fast boot.** The less the better. Target: startup sound 8-10 s after kernel start (an estimate, see [Boot time](#boot-time)).
2. **A web UI that is good to use**, especially on a phone. This is where most of the UI effort goes.
3. **Reliable basics.** Cards and buttons work without Wi-Fi, and shutdown is quick and clean.

## Hardware

| Part | Notes |
|---|---|
| Raspberry Pi 3A+ | 512 MB RAM. Runs from a power bank, so the battery level can't be read. |
| [Loud Raspberry Pi HAT](https://lectronz.com/products/loud-raspberry-hat) | MAX98357A, I2S, passive speakers only. No hardware volume control documented, so volume is done in software. |
| MFRC-522 reader | SPI, 13.56 MHz. Can detect that a card stays on the reader. |
| Push buttons | GPIO. There are two independent boxes. The number of buttons and their pins can differ, so both are configurable. |

HAT pins: GPIO 18, 19, 21 for I2S, plus one pin for amplifier enable. Sources disagree on that pin: the product page says GPIO 5, the vendor's GitHub page 4 and 8. The box measured in the [boot test](boot-test.md) uses **GPIO 8**, which is also the default SPI chip select, so its reader is moved to GPIO 7: `dtoverlay=max98357a,sdmode-pin=8` and `dtoverlay=spi0-1cs,cs0_pin=7`. The reader's reset is on GPIO 25. The other box has not been checked.

## Behaviour

Children use the cards and buttons, adults use the web UI.

### Cards

- An assignment is optional music (a folder, an album or a song) with play options (shuffle, resume or from the beginning, volume), plus optional commands. It is a form, not a free list of steps: the box runs commands first, then sets the options, then plays. A shutdown card can't also have music.
- Albums come from song metadata and are separate from folders.
- One card mode is active per box, changeable in the web UI:
  - **Hold mode** (default): placing a card plays, removing it pauses, placing the same card again resumes.
  - **Tap mode**: placing a card plays, removing it does nothing. Placing the same card again toggles between pause and resume.
- A card's volume applies when switching to that card or after a restart, not when resuming the card that was just paused. Without a volume option, a card leaves the volume alone.
- A card on the reader at power-on plays right after the startup sound. Command cards are ignored then, so a shutdown card can't keep turning the box off.
- Unknown and broken cards play a short error sound, and current playback continues. The web UI offers to register an unknown card and marks broken ones in the card list.

### Resume

- The resume position belongs to the card and is kept as long as the card is registered, also when other cards are played. Two cards for the same music have separate positions.
- For a shuffled card, the song order is stored too.
- It survives power-off. It is saved periodically, so a power cut loses at most about 30 seconds.
- Resuming is the default. A card can be set to always start from the beginning.
- Reassigning a card or changing its shuffle setting resets the position.
- When the music has finished, playback stops. Placing the card again starts from the beginning, in a new order if shuffled.
- When a folder changes, the card continues with the same song at the same position. New songs are included, at a random later spot if shuffled. If the paused song was deleted, the card starts from the beginning.

### Buttons

- There are no default buttons. The number of buttons, their pins and their commands are all settings. A box without buttons works too.
- A single button or a button combination can have one command for a short press and another for a long press, with a configurable duration. Example: holding two buttons shuts the box down.
- When a combination is pressed, the commands of its individual buttons don't run. A button that is part of a combination therefore acts on release.
- Commands: play/pause, next, previous, volume up, volume down, shutdown. The sleep timer comes later. Cards can use the same commands.
- "Previous" restarts the song if it is more than 3 seconds in.
- Volume buttons repeat while held if they have no long-press command.
- Pins used by the HAT or the card reader are refused with a clear error.
- The first version is configured in the settings file, later also in the web UI.

### Playback and volume

- Formats: MP3, M4A/AAC, FLAC, Ogg Vorbis and Opus. The web UI rejects others at upload with a clear message.
- The latest action wins between cards and the web UI. The web UI can play anything without a card. In hold mode, removing a card pauses only if that card started the current playback. Playback started in the web UI has no resume position.
- A maximum volume applies everywhere: buttons, cards and web UI. The startup volume is fixed. Both are settings.

### Power

- A normal shutdown, then power off, from the web UI, a button or a card.
- The box shuts down when idle, by default after 30 minutes. The time can be changed or turned off.

### Web UI

- Phone-first, with large cover art, big touch targets, and light and dark modes. A prototype settles the details.
- German and English, following the browser's language. Texts are kept in translation files from the start.
- Four screens, plus a small player bar that is always visible:
  1. **Player**: cover, progress, controls, volume, song list
  2. **Music**: browse folders and albums, search, play, upload, delete
  3. **Cards**: list, register, edit, remove
  4. **Settings**: card mode, volume limits, idle time, Wi-Fi, PIN, language, shutdown
- A folder or album can be assigned to a card directly from the Music screen.
- Home network only. With the optional PIN set, playback and volume stay open, while card assignment, upload, deletion, settings and shutdown need it.

### WebDAV sync

- One-way from server to box, into its own folder that the web UI treats as read-only. Uploads are kept separately. The server is assumed to be Nextcloud.
- The folder mirrors the server, including deletions. Nothing is deleted if the server is unreachable or suddenly appears empty, and a song that is playing is deleted only afterwards.
- It runs a few minutes after startup, then every few hours, and on demand with a "Sync now" button. A running sync delays the idle shutdown by at most an hour.
- Upload and sync run in the background and never delay startup or interrupt playback.

### System

- Read-only system partition plus a small writable data partition, introduced after the boot test. One earlier boot needed a filesystem repair, so power does get cut sometimes. PhonieGo only ever writes to the data partition.
- Updates are one command over SSH: it makes the system writable, installs the new PhonieGo and MPD, optionally runs the OS updates, and restarts. The previous PhonieGo version is kept for going back.
- Wi-Fi can be set up in the web UI. A box without a working Wi-Fi connection opens its own hotspot, so that the web UI can be reached.
- No migration of existing cards or settings.

## Scope

**First version:** local music, card reader with both card modes, buttons and combinations, volume limit, resume, per-card play options, idle shutdown, and the web UI.

**Next:** Wi-Fi setup in the web UI with a fallback hotspot, WebDAV sync, sleep timer, defining buttons in the web UI.

**Nice to have:** web radio and podcasts, updates from the web UI.

**Not planned:** Bluetooth, Samba, Spotify, kiosk display, multiple readers, battery level.

## Technical direction

See [ADR 0001](adr/0001-go-with-slim-mpd-on-raspberry-pi-os.md). In short: one Go program controls a slim MPD on a trimmed Raspberry Pi OS Lite.

```
NFC reader ─┐
Buttons ────┼─> phoniego (Go) ──> MPD (slim) ──> ALSA ──> HAT
Web UI ─────┘        │
                     └─> data partition: music, cards, settings, resume positions
```

Details:

- Proposed: the web UI is prebuilt and embedded in the Go program: no Node or nginx on the box. Live updates via WebSocket or SSE.
- The program reads the button pins directly. The kernel's `gpio-keys` overlay would put the pins in the boot configuration, so every change would need a writable boot partition and a restart, which gets in the way of defining buttons in the web UI. Button definitions live with the other settings on the data partition.
- The program doesn't depend on the operating system's setup, so it can move to another image later.

## Boot time

Measured on the current box on 2026-12-24, counted from kernel start. Firmware time before that comes on top.

| Time | What happens |
|---|---|
| 0-9 s | Basic system start |
| 10-16 s | MPD starts and loads 315 MB of libraries |
| 16-20 s | The Python program starts, then plays the startup sound |

Lessons to carry over:

- Don't wait for a user login. Avoiding that saved about 5 s.
- Don't wait for the network. The box sometimes got no IP address for 45 s or more.
- The system `network-online.target` alone took about 7 s to reach. Nothing the player needs may depend on it.

## First step: boot test

Before building features, check the biggest risk with a throwaway version on one box:

1. Build a slim MPD with only the needed formats and measure its start.
2. Start it and a minimal Go program as early as possible, without PulseAudio or a user session.
3. Measure the time to the startup sound and to the first card being read.

If this lands far above 10 s, revisit ADR 0001 before going further.
