# PhonieGo: idea

Status: starting point for the design, 2026-12-26. Nothing is built yet.
**Decided** means the owner said so. **Proposed** still needs a yes.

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
| Push buttons | GPIO. There are two boxes and their wiring may differ, so the mapping must be configurable. |

HAT pins per the product page: GPIO 18, 19, 21 for I2S and GPIO 5 for amplifier enable, with `dtoverlay=max98357a,sdmode-pin=5`. The vendor's GitHub page names other enable pins (4 and 8). GPIO 8 is also the default SPI chip select, so check the working box's `config.txt` before relying on either.

## Behaviour

### Decided

- **Cards:** placing a card plays, removing it pauses, placing the same card again resumes.
- **Shuffle is a per-card setting.** Bedtime songs can be random while audiobooks stay in order. A shuffled card also resumes the paused song.
- **Resume** for audiobooks.
- **Getting music onto the box:** web upload and WebDAV sync.
- **Power:** a normal shutdown, then power off.
- **Access:** home network only, with an optional PIN for the web UI.
- **No migration** of existing cards or settings.

### Proposed

- Resume survives power-off. The position is stored per card or folder.
- Resume works the same whether a card plays a folder, an album or a single song. In Phoniebox only one of several play actions resumes, and the web UI doesn't use it.
- A maximum volume and a fixed startup volume.
- Automatic shutdown when idle, with a configurable time.
- Cards can also trigger commands, such as shutdown or a sleep timer.
- Read-only system partition plus a small writable data partition. One earlier boot needed a filesystem repair, so power does get cut sometimes.
- Upload and sync run in the background and never delay startup or interrupt playback.
- The box can be shut down from the web UI, a button or a card.

## Scope

**First version:** local music, card reader, buttons, volume limit, resume, per-card shuffle, idle shutdown, and a web UI for playback, card assignment and upload.

**Next:** WebDAV sync, sleep timer.

**Nice to have:** web radio and podcasts.

**Not planned:** Bluetooth, Samba, Spotify, kiosk display, multiple readers, battery level.

## Technical direction

See [ADR 0001](adr/0001-go-with-slim-mpd-on-raspberry-pi-os.md). In short: one Go program controls a slim MPD on a trimmed Raspberry Pi OS Lite.

```
NFC reader ─┐
Buttons ────┼─> phoniego (Go) ──> MPD (slim) ──> ALSA ──> HAT
Web UI ─────┘        │
                     └─> data partition: music, cards, settings, resume positions
```

Proposed details:

- The web UI is prebuilt and embedded in the Go program: no Node or nginx on the box. Live updates via WebSocket or SSE.
- The kernel handles the buttons (`gpio-keys` overlay). The program reads them as input events.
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

## Open questions

1. Which audio formats are needed (MP3, FLAC, M4A/AAC, Ogg, Opus)? This decides what goes into MPD.
2. What happens when a card's playlist has finished and the card is placed again? Proposed: start from the beginning.
3. What happens to a paused card's position when a different card is placed? Proposed: keep it for every card, so each one resumes.
4. Should music cards resume after power-off too, or only audiobooks?
5. WebDAV: which server, and is the sync one-way from server to box? What happens to music deleted on the server?
6. What does the PIN protect: everything, or only settings, upload and shutdown?
7. How does the box get onto a new Wi-Fi network: fallback hotspot, or set up on the SD card?
8. How are updates installed with a read-only system?
9. Web UI: which screens, which language(s), and what should it look like?
