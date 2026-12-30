# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Before 1.0.0, a minor version can contain breaking changes. They are marked with **Breaking:** and cover what an installed box depends on: `settings.json`, the registered cards, the options of `install.sh` and the `phoniego` commands.

## [Unreleased]

### Added

- The log records when a card is no longer read, when it is read again (with how long it was gone, also for losses under 1 second), and when hold mode pauses the music because the card is gone.
- Settings shows which Wi-Fi the box is connected to and which networks it knows, and can remove a known network. Removing the one in use asks first. This works only with a simulated radio for now: a real box says that Wi-Fi can't be managed.
- Settings can add a Wi-Fi while the box is connected, from the networks nearby or by typing its name (also hidden ones), and change the password of a known network. The box saves the login without trying it and keeps its connection. The password can be shown while typing; stored passwords are never shown. Also simulated only for now.
- A box without a known Wi-Fi opens its own hotspot, named like the box: 1 minute after the start, or 5 minutes after losing the connection. It closes after 10 minutes without a device, and the box then looks for a known Wi-Fi at once and every 3 minutes. Whether it is on and its password are read from `hotspot.json` in the data folder; without a password it never opens. Simulated only for now, and Settings only shows that it is open.
- Settings can turn the hotspot off (after a warning) and on, and change its password (8 to 63 characters; an open hotspot restarts, which the page announces first). Without a password Settings asks for one. Stored passwords are never shown. Simulated only for now.
- A phone in the hotspot can choose a Wi-Fi (from the networks found just before the hotspot opened, or typed) and enter its password. The page first says which network to join and where the box will be (`http://<box name>.local`); the box answers, closes the hotspot and joins. If that fails or takes 45 seconds, the hotspot comes back and Settings tells a wrong password, a network not found, no address and other errors apart, until the next attempt or until dismissed. A failed login isn't saved. Simulated only for now.
- On a real box, Settings shows, adds, changes and removes the Wi-Fi networks that NetworkManager knows. Their logins are on the data partition (`/data/network`), and the install script moves the existing ones there, including the one from Raspberry Pi Imager. The hotspot isn't available on a real box yet: it never opens and Settings doesn't show its controls. **Breaking:** boxes installed earlier need the install script once more for this, and it removes `phoniego-wifi.timer`: PhonieGo itself tries to reconnect about every minute. The hint in Settings that Wi-Fi is changed over SSH is gone.
- On a real box, the hotspot works: it has the name of the box, WPA2 on 2.4 GHz and the fixed address `10.42.0.1`, hands out addresses without internet access, and opens only through PhonieGo. Joining a Wi-Fi from it tells a wrong password (reported by wpa_supplicant, not by NetworkManager's `no-secrets` alone), a network that wasn't found and a missing address apart; an attempt waits at most 20 seconds for an address. The install script installs what the hotspot needs, makes a random password of 16 characters and keeps it when run again, prints name, password and address, and warns if no Wi-Fi country is set. The installation guide explains how to connect, including turning off mobile data on phones that otherwise don't open the page. **Breaking:** boxes installed earlier need the install script once more.

### Changed

- "Choose music" in a card's form shows the Music screen (folders and albums with covers, opening them, the same search) instead of plain lists. "Choose" replaces playing, upload, rescan, delete and assign are left out, and the form keeps its entries.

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
