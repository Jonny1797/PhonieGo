# PhonieGo: idea

Status, 2026-12-28: the first version is being built, following the [spec](https://github.com/Jonny1797/PhonieGo/issues/1) and its tickets. This document gives the reasons and describes the later features.
Everything under [Behaviour](#behaviour), [Scope](#scope) and [Technical direction](#technical-direction) is decided by the owner. Terms are defined in the [glossary](../GLOSSARY.md).

## What and why

A music box for home use: place an NFC card on it and music plays. A few buttons and a web UI do the rest.

It replaces a box running [RPi-Jukebox-RFID](https://github.com/MiczFlor/RPi-Jukebox-RFID) (Phoniebox) 3.6.0. Reasons for a rewrite instead of maintaining a fork:

- Boot is slow: about 20 s from kernel start to the startup sound, after tuning.
- The web UI is very basic.
- A day and a half in the code turned up several simple bugs, and the project moves slowly.

## Goals

1. **Fast boot.** The less the better. Target: startup sound within 7 s of kernel start. The [boot test](boot-test.md) reached 5.2 s without the real program.
2. **A web UI that is good to use**, especially on a phone. This is where most of the UI effort goes.
3. **Reliable basics.** Cards and buttons work without Wi-Fi, and shutdown is quick and clean.

## Hardware

| Part | Notes |
|---|---|
| Raspberry Pi 3A+ (tested) | 512 MB RAM. Runs from a power bank, so the battery level can't be read. **Required:** a 64-bit Raspberry Pi, because PhonieGo and MPD are only built for 64-bit. **Recommended minimum:** the Zero 2 W. The first Pi, the first Zero and most Pi 2 boards don't work. |
| Sound card with speakers | Any, with or without an overlay: the install script takes its overlay and ALSA ID. **Tested:** the [Loud Raspberry Pi HAT](https://lectronz.com/products/loud-raspberry-hat), MAX98357A, I2S, passive speakers only. No hardware volume control documented, so volume is done in software. |
| MFRC-522 reader (tested) | SPI, 13.56 MHz. Can detect that a card stays on the reader. Only this reader is supported so far; a reader that keeps noticing the card is recommended, because hold mode needs it. |
| Push buttons | Any number, or none. GPIO. There are two independent boxes. The number of buttons and their pins can differ, so both are configurable. |

HAT pins: GPIO 18, 19, 21 for I2S, plus one pin for amplifier enable. Sources disagree on that pin: the product page says GPIO 5, the vendor's GitHub page 4 and 8. The box measured in the [boot test](boot-test.md) uses **GPIO 8**, which is also the default SPI chip select, so its reader is moved to GPIO 7: `dtoverlay=max98357a,sdmode-pin=8` and `dtoverlay=spi0-1cs,cs0_pin=7`. The reader's reset is on GPIO 25. The other box has not been checked, so the pins are options of the install script, with these as the default.

## Behaviour

Children use the cards and buttons, adults use the web UI.

### Cards

- An assignment is optional music (a folder, an album or a song) with play options (shuffle, resume or from the beginning, volume), plus optional commands. It is a form, not a free list of steps: the box runs commands first, then sets the options, then plays. A shutdown card can't also have music.
- A card has a name, which can be changed. If left empty, the card is named after its music.
- Albums come from song metadata and are separate from folders.
- A folder includes its subfolders. Unshuffled, folders play in file name order ("2" before "10") and albums by disc and track number.
- A card remembers its folder or song by path, and its album by name and album artist. Moving or renaming the music breaks the card until it is reassigned.
- One card mode is active per box, changeable in the web UI:
  - **Hold mode** (default): placing a card plays, removing it pauses, placing the same card again resumes. The card must be gone for about a second, so that a brief misread doesn't pause. Play on a button or in the web UI continues without the card.
  - **Tap mode**: placing a card plays, removing it does nothing. Placing the same card again toggles between pause and resume.
  - Changing the mode doesn't interrupt what is playing.
- A card's volume applies when switching to that card or after a restart, not when resuming the card that was just paused. Without a volume option, a card leaves the volume alone.
- A card volume above the maximum is lowered to the maximum.
- A card on the reader at power-on plays right after the startup sound. Command cards are ignored then, so a shutdown card can't keep turning the box off.
- Unknown and broken cards play a short error sound, and current playback continues. The web UI offers to register an unknown card and marks broken ones in the card list.
- A card can be registered in two ways: place an unknown card and accept the web UI's offer, or choose "Assign to card" on some music and then place a card. In the second case the card doesn't play, a card already on the reader counts, and waiting ends after 60 seconds or on cancel. If the card is already registered, the web UI shows its assignment and asks before replacing it.
- While the web UI waits for the card, the name and play options can already be set. The 60 seconds keep running meanwhile. After a timeout the entries stay, and waiting can be started again. Changes made after the card was recognised apply immediately.

### Resume

- The resume position belongs to the card and is kept as long as the card is registered, also when other cards are played. Two cards for the same music have separate positions.
- For a shuffled card, the song order is stored too.
- It survives power-off. It is saved periodically, so a power cut loses at most about 30 seconds.
- Resuming is the default. A card can be set to always start from the beginning. In both card modes, placing such a card again still continues if nothing else was played and the box wasn't restarted in between.
- Reassigning a card or changing its shuffle setting resets the position.
- When the music has finished, playback stops. Placing the card again or pressing play starts from the beginning, in a new order if shuffled.
- When a folder changes, the card continues with the same song at the same position. New songs are included, at a random later spot if shuffled. If the paused song was deleted, the card starts from the beginning.
- Pressing play after power-on without a card on the reader continues the last used card's music as that card would. If no card was used yet, nothing happens.

### Buttons

- There are no default buttons. The number of buttons, their pins and their commands are all settings. A box without buttons works too.
- A single button or a button combination can have one command for a short press and another for a long press, with a configurable duration. Example: holding two buttons shuts the box down.
- When a combination is pressed, the commands of its individual buttons don't run. A button that is part of a combination therefore acts on release.
- Commands: play/pause, next, previous, volume up, volume down, shutdown. The [sleep timer](#sleep-timer) comes later. Cards can use the same commands.
- "Previous" restarts the song if it is more than 3 seconds in or the first one. "Next" on the last song does nothing.
- Volume buttons repeat while held if they have no long-press command.
- Pins used by the HAT or the card reader are refused with a clear error.
- The first version is configured in the settings file.
- Later, buttons can also be defined in the web UI: tap "Add button" and press the real button, and the box detects its pin. The pin can also be typed by hand. Changes apply immediately, without a restart.

### Playback and volume

- Formats: MP3, M4A/AAC, FLAC, Ogg Vorbis and Opus. The web UI rejects others at upload with a clear message.
- The latest action wins between cards and the web UI. The web UI can play anything without a card. In hold mode, removing a card pauses only if that card started the current playback. Playback started in the web UI has no resume position.
- Tapping a song in the web UI plays its folder or album from that song on.
- A maximum volume applies everywhere: buttons, cards and web UI. The box always starts at the startup volume, not at the last one used. Both are settings.
- Mute is a button of the Player. It silences every sound of the box (also the shutdown sound and the sound for unknown and broken cards) while the music goes on. Only the mute button, the volume slider in the web UI or a restart ends it: cards and volume buttons can't, because mute may be a parent's decision. A card's own volume applies once mute ends. Muted music counts as idle. It needs no PIN.
- Shuffle is a button of the Player, for the music that plays: the current song goes on, only the order around it changes. It lasts until other music starts or the box restarts, and never changes a card's assignment; the card's resume position keeps the order that really played, until its music finishes or starts over. It needs no PIN.
- Repeat is a button of the Player that steps through off, all and one song. All starts the music again after its last song, one song repeats the current song; "next" and "previous" still change it, and a shuffled order stays the same in every round. It lasts until other music starts or the box restarts and isn't part of a card. Only music repeats: the box's own sounds play once. It needs no PIN.
- One built-in startup sound plays at the startup volume. It can be turned off.

### Power

- A normal shutdown, then power off, from the web UI, a button or a card. A short sound confirms it, also when the box shuts down because it is idle.
- The box shuts down when idle, by default after 30 minutes. The time can be changed or turned off. Every card, button or web UI action restarts it, and a running upload prevents the shutdown. An open web UI page alone doesn't count.

### Sleep timer

- The player in the web UI offers 15, 30, 45 and 60 minutes, shows the remaining time and can cancel the timer. This works without the PIN, like playback and volume.
- Buttons and cards can use a "start sleep timer" command with its own duration. Using it again while the timer runs cancels the timer.
- Pausing or changing cards doesn't stop the timer. Switching the box off clears it.
- The music fades out over the last 30 seconds of the timer and then pauses. The volume then returns to its previous level. The box shuts down through the normal idle shutdown.
- The card's resume position is saved from where the fade-out began. If the last song ends by itself during the fade-out, the music has finished: the card starts from the beginning next time.
- Using the box in the last 30 seconds (a button, a placed or lifted card, a playback or volume control in the web UI) brings the volume back and cancels the timer. Only looking at the web UI doesn't. A muted box stays muted: the music still pauses at the end.
- The Player's volume slider keeps showing the volume from before the fade-out.

### Web UI

- Phone-first, with large cover art, big touch targets, and light and dark modes. The look is settled, see [UI prototype](#ui-prototype).
- German and English, following the browser's language. Texts are kept in translation files from the start.
- Four screens, plus a small player bar that is always visible, except where the full player controls are:
  1. **Player**: cover, progress, controls, volume, song list
  2. **Music**: browse folders and albums, search, play, upload, delete
  3. **Cards**: list, register, edit, remove
  4. **Settings**: card mode, volume limits, idle time, Wi-Fi, PIN, language, shutdown
- A folder or album can be assigned to a card directly from the Music screen.
- Home network only. With the optional PIN set, playback and volume stay open, while card assignment, upload, deletion, settings and shutdown need it.
- After entering the PIN, a browser stays unlocked until it is locked again or the PIN changes. Repeated wrong attempts are slowed down. A forgotten PIN is removed in the settings file over SSH.
- Each box has its own address, such as `http://phoniego.local`, over plain HTTP. The name is set during installation.
- Upload takes several files, or a whole folder where the browser supports it, into a new or existing folder. No ZIP files. It is refused when the data partition is nearly full, so that cards and resume positions can always be saved.
- The library rescans after an upload or deletion. A "Rescan" button covers music copied over SSH.
- Deleting music that a card uses shows a warning naming the card.
- Cover art comes from the song file, or from an image such as `cover.jpg` in its folder.

### WebDAV sync

- One-way from server to box, into its own folder that the web UI treats as read-only. Uploads are kept separately. The server is assumed to be Nextcloud.
- The folder mirrors the server, including deletions. Nothing is deleted if the server is unreachable or suddenly appears empty, and a song that is playing is deleted only afterwards.
- It runs a few minutes after startup, then every few hours, and on demand with a "Sync now" button. A running sync delays the idle shutdown by at most an hour.
- Upload and sync run in the background and never delay startup or interrupt playback.
- It is off by default. The Nextcloud address, folder, user name and an app password are entered in the web UI settings, behind the PIN if one is set.
- The app password is stored readable on the SD card, because the box has to use it on its own. The web UI never shows it again. A separate Nextcloud user who can only read the music folder is recommended.
- The sync waits until the time is set over the network. The Pi doesn't know the time after power-on, and HTTPS certificates could be rejected.
- When storage is nearly full, the sync stops before the same limit as uploads and keeps what it has already copied. The web UI shows a message.
- Unsupported files are skipped, and the web UI shows how many. Cover images are copied.
- A song only appears in the library once it is completely downloaded.
- If the server deletes music that a card uses, the card is marked as broken.
- The settings show the last successful sync and any error.

### Wi-Fi setup and hotspot

- By default, a box opens its own hotspot when no known Wi-Fi is nearby, so that the web UI can be reached. The hotspot can be turned off in the settings.
- It opens if no known Wi-Fi is found within about a minute of startup, or if the connection is lost for several minutes. It never delays startup, cards or buttons.
- Each box gets its own random hotspot password during installation. The install script shows it, and it can be changed in the settings.
- The hotspot closes after 10 minutes with no device connected, to save the power bank. It opens again at the next start.
- The box looks for a known Wi-Fi when the hotspot closes, and then every few minutes. It doesn't look while the hotspot is open, because the Pi has only one Wi-Fi radio and searching could interrupt the hotspot.
- If a newly entered Wi-Fi doesn't work, the hotspot opens again and the web UI shows the error.
- Wi-Fi logins are kept on the data partition, so that the system can stay read-only.

### Home Assistant

- The box connects to an MQTT broker and announces itself through MQTT discovery, so Home Assistant adds it automatically. There is no separate Home Assistant integration to maintain.
- It appears as individual controls, not as one media player: playback buttons, volume, current song, sleep timer and shutdown. They show as unavailable when the box is off or has no Wi-Fi.
- It is off by default. The broker's address, user name and password are entered in the web UI settings, behind the PIN if one is set.
- The maximum volume applies here too.
- An action from Home Assistant restarts the idle time, like one from the web UI. Being connected alone doesn't count.
- The box never waits for the broker. Startup, cards and buttons work without it.
- Home Assistant can't start particular music at first. Choosing a folder or album could come later.

### System

- Read-only system partition (8 GB), and a writable data partition on the rest of the SD card, see [ADR 0002](adr/0002-read-only-system-with-separate-data-partition.md). PhonieGo only ever writes to the data partition.
- Installation: flash Raspberry Pi OS Lite with Wi-Fi and SSH set in Raspberry Pi Imager, delete the word `resize` from `cmdline.txt`, boot, and run one install script. The script is not interactive, so that it can also build an SD card image later.
- Updates are one command over SSH, `phoniego update`: it downloads and checks the latest GitHub release, makes the system writable, installs the new PhonieGo and MPD, optionally runs the OS updates, and restarts. The web UI can check for a new release and install it the same way, without the OS updates. If the new version doesn't start properly, it goes back to the previous one. Going back by hand is a separate command. OS updates can't be undone.
- If the settings file is invalid after a hand edit, the box starts with the last working settings and shows the error in the web UI. The edited file is kept.
- Logs are kept in memory only. The web UI can download the current log.
- Wi-Fi can be set up in the web UI, see [Wi-Fi setup and hotspot](#wi-fi-setup-and-hotspot). Until this exists, Wi-Fi is changed over SSH.
- No migration of existing cards or settings.

## Scope

**First version:** local music, card reader with both card modes, buttons and combinations, volume limit, resume, per-card play options, idle shutdown, the web UI with PIN and in German and English, the install script, the update command, and the read-only system. The switch to read-only comes late, because it slows down development on the box.

**Later:**

- Sleep timer
- Defining buttons in the web UI
- [Wi-Fi setup](#wi-fi-setup-and-hotspot) in the web UI with a fallback hotspot
- [WebDAV sync](#webdav-sync)
- Controlling the box from [Home Assistant](#home-assistant)
- Web radio and podcasts
- Our own ready-to-flash SD card image
- USB card readers that act like a keyboard, see [#33](https://github.com/Jonny1797/PhonieGo/issues/33)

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

- The web UI uses Svelte, TypeScript and Vite. It is prebuilt and embedded in the Go program: no Node or nginx on the box.
- The box pushes its state to the web UI via SSE. The web UI sends actions as normal HTTP requests.
- Settings, cards and resume positions are separate JSON files, replaced atomically on save. Hand edits take effect after a restart.
- MPD's database is the only index of folders, songs and metadata.
- PhonieGo also runs on a laptop with a real MPD and a simulated reader and buttons, which automated tests and a small developer page control. Only the reader, pins, sound, boot and shutdown need a real box.
- GitHub Actions builds PhonieGo and MPD and publishes them as a GitHub release. A separate development command copies a local build to a box.
- PhonieGo uses the MIT license. Releases contain MPD (GPL), so its exact source and our build scripts are published alongside.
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

## UI prototype

The [prototype](https://github.com/Jonny1797/PhonieGo/tree/prototype/web-ui/prototype/web-ui) on the branch `prototype/web-ui` compared several designs at phone size. The owner chose **variant D** on 2026-12-27; the other variants are only kept for comparison.

- Navigation: text tabs at the top. The player bar floats at the bottom.
- Player: full-width cover, and the screen takes its colour from the cover. The controls are below it, the song list opens in a sheet.
- Music: folders and albums as a grid of covers, two across, filling the width. Search results can show a folder and an album with the same name; both stay.
- "Assign to card": one page that shows the card with its name and play options while the box waits for it.
- Cards and Settings follow this style. They are not designed yet.

## Next step

Finish the open tickets of the [spec](https://github.com/Jonny1797/PhonieGo/issues/1), ending with the [release check on both boxes](https://github.com/Jonny1797/PhonieGo/issues/26). The later features get their own specs after that.
