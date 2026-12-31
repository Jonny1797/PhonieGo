# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Before 1.0.0, a minor version can contain breaking changes. They are marked with **Breaking:** and cover what an installed box depends on: `settings.json`, the registered cards, the options of `install.sh` and the `phoniego` commands.

## [Unreleased]

### Added

- The Player has a mute button: it silences the box at once, also the shutdown sound and the sound for unknown and broken cards, while the music goes on unheard. The button or the volume slider ends it, and so does a restart; cards and volume buttons and commands can't. A card's own volume applies after mute. Muted music counts as idle, so the box shuts down after the idle time. It needs no PIN, and every open web UI shows it.
- The Player has a shuffle button: it shuffles the music that plays, or puts it back in order, without interrupting the current song. The choice lasts until other music starts or the box restarts, and never changes the card; the card's resume position remembers the order that played, so the card continues in it later, also after a restart. It needs no PIN, and every open web UI shows it.
- The Player has a repeat button that steps through off, all songs and one song. With all songs, the first song follows the last one (also with "next"); with one song, the current song starts again when it ends, and "next" and "previous" still change it. A shuffled order stays the same in every round. It lasts until other music starts or the box restarts, and isn't part of a card. Repeated music that can be heard keeps the box from shutting down; the startup, shutdown and unknown card sounds still play once. It needs no PIN, and every open web UI shows it.
- The Player has a sleep timer for 15, 30, 45 or 60 minutes. It shows the time left, can be cancelled or restarted with another time, and needs no PIN. Pausing or other music doesn't stop it. Over the last 30 seconds the music fades out and pauses, and the volume goes back to what it was; a card resumes from where the fade-out began. In those last 30 seconds a button, a card or a playback or volume control cancels the timer and brings the volume back. The box shuts down afterwards through the idle shutdown. A restart clears the timer.
- Every volume slider shows its volume as a number: the Player (also when the volume is changed by a button, a card or another browser) and the "Set the volume" play option when editing a card or assigning music.

- The Cards screen can check cards: while checking is on, a placed card shows its name, music, play options and commands (or that its music is missing, or that it isn't registered, with a button to edit or register it) and nothing is played or run, not even a shutdown card. Music that plays goes on, and buttons work. Checking ends on request, when the screen is left, after 5 minutes without a card or when assigning starts. With a PIN set, it needs an unlocked browser.
- The log records when a card is no longer read, when it is read again (with how long it was gone, also for losses under 1 second), and when hold mode pauses the music because the card is gone.
- Settings shows which Wi-Fi the box is connected to and which networks it knows. It can add a network (from those nearby or by typing its name, also hidden ones), change a password and remove a network; removing the one in use asks first. The box saves a login without trying it and keeps its connection. Stored passwords are never shown. The hint that Wi-Fi is changed over SSH is gone.
- A box without a known Wi-Fi opens its own hotspot, named like the box, 1 minute after the start or 5 minutes after losing the connection. It uses WPA2 on 2.4 GHz and the fixed address `10.42.0.1`, and gives phones no internet access. It closes after 10 minutes without a device, and the box then looks for a known Wi-Fi at once and every 3 minutes. Settings can turn it off and on and change its password.
- A phone in the hotspot can choose a Wi-Fi for the box and enter its password. The page says which network to join and where the box will be (`http://<box name>.local`), and goes there by itself. If joining fails or takes 45 seconds, the hotspot comes back, and Settings tells a wrong password, a network that wasn't found, a missing address and other errors apart. A failed login isn't saved.
- **Breaking:** boxes installed earlier need the install script once more for all this. It moves the known networks to the data partition (`/data/network`), including the one from Raspberry Pi Imager, makes a random hotspot password and prints it, warns if no Wi-Fi country is set, and removes `phoniego-wifi.timer`: PhonieGo itself tries to reconnect now.

### Changed

- A settings file with a field or a button command that the box doesn't know is used anyway instead of being rejected: the unknown things are ignored, everything else applies, and Settings shows a warning that names them (never their values; they are in the log too). So undoing an update no longer costs a box its PIN, buttons and volume limits. Saving a setting removes them from the file. Broken JSON, bad values and an unsupported `version` still make a file invalid. This helps only versions that contain it: v0.1.0 still rejects such files.
- Settings is split into five sections with a heading and a border each: Playback, Wi-Fi, PIN, Software (with the log) and Other. The button to set or change the PIN is on the row of its field.
- The Wi-Fi section has a new layout: cards for the connection, the known networks, the networks nearby (with signal strength and a lock) and the hotspot. Tapping a known or nearby Wi-Fi connects to it, also while the box is connected to another one, after a warning that the page may lose the connection. If connecting fails, the box goes back to the Wi-Fi before and says so, and only if that fails too it opens the hotspot. "Other network …" saves a login without connecting. A button searches for nearby networks again (not while the hotspot is open). Removing any known network asks first and says that its password is lost.
- Uploading a whole folder skips hidden files (such as `.gitkeep` and `.DS_Store`), hidden folders and files the box can't use (such as `Thumbs.db`) instead of refusing everything, adds the rest, and lists what was left out. A folder without any supported file says so. Files picked one by one are still refused if they are unsupported or hidden. The web UI names a refused file, and shows the box's reason when a refused upload only looks like a lost connection (as in Firefox).
- "Choose music" in a card's form shows the Music screen (folders and albums with covers, opening them, the same search) instead of plain lists. "Choose" replaces playing, upload, rescan, delete and assign are left out, and the form keeps its entries.

### Fixed

- Changes made in the web UI served by `npm run dev` are no longer refused as "request from another website".
- After an upgrade with the install script, `phoniego rollback` and the web UI's way back return to the version that ran before it, as after `phoniego update`. Running the script again with the running version keeps the previous version. Boxes that were already upgraded keep their old previous version.

## [0.1.0] - 2026-12-29

The first release. It is tested on one box: a Raspberry Pi 3A+ with the Loud Raspberry Pi HAT and an MFRC-522 card reader. Early in testing, that box twice didn't come back after a restart until its power was cut, and the cause is unknown ([#59](https://github.com/Jonny1797/PhonieGo/issues/59)).

### Added

- Cards that play a folder, an album or a song, run commands such as shutting down, or do both.
- Playback of MP3, M4A/AAC, FLAC, Ogg Vorbis and Opus files.
- Hold mode, in which lifting a card pauses the music, and tap mode, in which placing it again does.
- A resume position for every card, kept when the box is switched off.
- Play options per card: shuffle, start from the beginning, and volume.
- Optional buttons with short and long presses and combinations.
- Sounds for startup, shutdown, and unknown or broken cards.
- Shutdown from a card, a button or the web UI, and by itself when the box is idle.
- A web UI for phones, in English and German, to play, search, upload and delete music, register and edit cards, and change settings.
- A maximum volume, and an optional PIN for everything except playing and volume.
- An install script for Raspberry Pi OS Lite (64-bit), with options for other sound cards and reader pins. See [Installing a box](https://github.com/Jonny1797/PhonieGo/blob/main/docs/install.md).
- A fast start: the startup sound plays about 6.5 s after kernel start on the tested box.
- A read-only system with a separate partition for music, cards and settings, which protects the box from power cuts.
- Updating and going back to the previous version, from the web UI or with `phoniego update` and `phoniego rollback`. If a new version doesn't start, the box goes back by itself.

[unreleased]: https://github.com/Jonny1797/PhonieGo/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/Jonny1797/PhonieGo/releases/tag/v0.1.0
