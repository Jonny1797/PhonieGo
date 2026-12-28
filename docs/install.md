# Installing a box

You need a Raspberry Pi 3A+ with the Loud Raspberry Pi HAT, an MFRC-522 card reader and an SD card with at least 16 GB. The box must reach the internet during the installation.

**Installing on a freshly flashed card erases the data of an earlier installation on it:** music, cards and settings. Copy `/data` to another computer first if you want to keep it.

## 1. Flash the SD card

1. In Raspberry Pi Imager, choose **Raspberry Pi OS Lite (64-bit)**, version Trixie.
2. In the settings, set a user name, the Wi-Fi and SSH. The host name doesn't matter, the install script sets it.
3. Write the card and **don't put it into the box yet**.

## 2. Delete `resize`

1. Put the card into the computer again and open its `bootfs` partition.
2. In `cmdline.txt`, delete the word `resize`. Keep everything else on one line.
3. Eject the card, put it into the box and switch it on.

Without this step, the system takes the whole card on its first boot, and there is no room for the data partition. A partition in use can't shrink, so the only way back is to flash the card again ([ADR 0002](adr/0002-read-only-system-with-separate-data-partition.md)). The install script notices this and stops before it changes anything.

## 3. Run the install script

The first boot takes a few minutes. Then log in with the host name from step 1 and run:

```sh
curl -fsSL https://github.com/Jonny1797/PhonieGo/releases/latest/download/install.sh | sudo bash -s -- --name phoniego
sudo reboot
```

`latest` leaves out pre-releases. To install one, use its tag in both places:

```sh
curl -fsSL https://github.com/Jonny1797/PhonieGo/releases/download/v1.2.3-rc.1/install.sh | sudo bash -s -- --version v1.2.3-rc.1
```

| Option | Default | Meaning |
|---|---|---|
| `--name` | `phoniego` | Box name. Give each box its own. |
| `--amp-pin` | `8` | GPIO that enables the amplifier |
| `--reader-cs-pin` | `7` | GPIO of the reader's chip select (SDA on many readers) |
| `--reader-reset-pin` | `25` | GPIO of the reader's reset |
| `--version` | latest release | Release to install |
| `--files` | | Folder with the files of a release, to use instead of downloading them |

The default pins are those of the box measured in the [boot test](boot-test.md). Check the pins of any other box first.

## PIN

An adult can set a PIN (4 to 8 digits) in the web UI under More. Without it, children can still play music and change the volume, but changing cards, music, settings or shutting down needs the PIN; a browser stays unlocked until it is locked again or the PIN changes.

**Forgotten PIN:** connect over SSH, open `/data/settings.json`, delete the line `"pin_hash": "…"` (and a comma left over before the closing brace), save and run `sudo systemctl restart phoniego`. The box then has no PIN.

## Buttons

Buttons are optional. Connect each between a GPIO pin and ground, then define them in `/data/settings.json` and restart. The pins use the BCM numbering. A pin of the HAT or the card reader is refused, and the web UI shows the error naming the pin.

```json
"long_press_ms": 1000,
"buttons": [
  {"name": "up", "pin": 5, "short": "volume_up"},
  {"name": "down", "pin": 6, "short": "volume_down"},
  {"name": "play", "pin": 13, "short": "play_pause", "long": "next"}
],
"combinations": [
  {"buttons": ["up", "down"], "long": "shutdown"}
]
```

Commands are `play_pause`, `next`, `previous`, `volume_up`, `volume_down` and `shutdown`. A button that has no `long` command and is in no combination acts when pressed, and a volume button then repeats while it is held. Every other button acts when released, or when `long_press_ms` is over. Pressing a combination never runs the commands of its single buttons.

After the restart, the box plays its startup sound and can be reached at `http://<box name>.local`.

## 4. Add music

Until the web UI can upload music, copy it over SSH and restart PhonieGo, which then finds it:

```sh
scp -r "My Album" <user>@<box name>.local:/data/music/
ssh -t <user>@<box name>.local sudo systemctl restart phoniego
```

## 5. Register a card

Until the web UI can do this, cards are registered by hand:

1. Place the card on the reader and find its ID with `journalctl -u phoniego -b | grep "unknown card"`.
2. Add it to `/data/cards.json` with `sudo nano /data/cards.json`. `path` is a folder inside `/data/music`:

   ```json
   {
     "version": 1,
     "cards": {
       "04A1B2C3D4E5F6": { "name": "My Album", "music": { "type": "folder", "path": "My Album" } },
       "1A2B3C4D": { "name": "Good night", "commands": ["shutdown"] }
     }
   }
   ```

3. Run `sudo systemctl restart phoniego`.

## Updating and going back

Connect over SSH and run:

```sh
sudo phoniego update
```

It downloads the latest release, checks its checksums, installs PhonieGo and MPD next to the running version, restarts the box and watches that it starts and keeps running. Nothing is switched if a download is incomplete or a checksum is wrong. If the new version doesn't start properly, the previous one runs again by itself, and the command says so and fails.

To go back by hand, for example to undo an update you don't like:

```sh
sudo phoniego rollback
```

Running it again returns to the newer version. Only the current and the previous version are kept.

| Option of `update` | Meaning |
|---|---|
| `--version v1.2.3` | Install this release instead of the latest (also to install a pre-release) |
| `--os-updates` | Also run `apt-get update` and `apt-get upgrade`. **This can't be undone, not even by `rollback`.** Without it, the operating system isn't touched. |

Music, cards, settings and resume positions are never touched by either command. If the system partition is read-only, the commands make it writable for the time they need and put it back.

A power cut during an update leaves the old or the new version, never half of one: files are written into a folder of their own and switched with one rename. Leftovers are cleaned up by the next update. After an update on a box that was installed before this feature existed, run the install script once more.

## Running the script again

This repairs an installation or changes the name or pins. Music, cards and settings stay. Options you leave out go back to their defaults, so always give all of them. Restart afterwards.

## What is where

| Path | Content |
|---|---|
| `/opt/phoniego` | `releases/<version>` with PhonieGo and MPD of each kept version, `current` and `previous` link to two of them |
| `/data` | the data partition: `music`, `cards.json`, `settings.json` and MPD's database |
| `/etc/systemd/system/phoniego.service` | starts PhonieGo, which starts MPD |
| `/boot/firmware/config.txt` | the pins, between `# PhonieGo begin` and `# PhonieGo end` |

The script also turns off cloud-init, which would otherwise set the name from Raspberry Pi Imager again. Changes to the Imager's files on the SD card therefore have no effect after the installation.

## If something doesn't work

- **Log:** `journalctl -u phoniego -b`
- **No sound:** `cat /proc/asound/cards` must list `MAX98357A`. If not, check `--amp-pin`.
- **Cards aren't read:** the log says `the reader does not answer` if the wiring or pins are wrong. It says `no such file or directory` if SPI is off.

## Trying a local build

On an installed box, from a clone of this repository with Go installed:

```sh
install/deploy.sh <user>@<box name>.local
```

It builds PhonieGo, copies it to the box, restarts it there and says whether it runs. It doesn't replace MPD.
