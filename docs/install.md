# Installing a box

## What you need

- **A 64-bit Raspberry Pi.** PhonieGo and MPD are only built for 64-bit. The Zero 2 W is the recommended minimum. The first Pi, the first Zero and most Pi 2 boards don't work.
- **A sound card with speakers:** the amplifier of the Loud Raspberry Pi HAT, another sound card, a USB sound card or a Pi's headphone jack.
- **An MFRC-522 card reader** over SPI, the only one supported so far. A reader that keeps noticing the card is recommended, because [hold mode](../GLOSSARY.md) needs it.
- **Buttons:** any number, or none.
- **An SD card** with at least 16 GB. The box must reach the internet during the installation.

**Tested** is only the box from the [boot test](boot-test.md): a Raspberry Pi 3A+ with the Loud HAT (MAX98357A) and an MFRC-522. Everything else is expected to work, but nobody has tried it.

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
| `--sound-card` | | ALSA ID of another sound card, see [Another sound card](#another-sound-card). Without it, the tested box's amplifier is set up. |
| `--sound-overlay` | | Device tree overlay of that sound card, with its parameters. Needs `--sound-card`. |
| `--hardware-on` | | Leave HDMI, onboard audio, Bluetooth and camera detection on, for example to connect a screen. The box then [starts more slowly](boot-time.md). They also stay on with `--sound-card` without `--sound-overlay`. |
| `--version` | latest release | Release to install |
| `--files` | | Folder with the files of a release, to use instead of downloading them |
| `--dry-run` | | Check the options and show what would be configured, changing nothing |

The default pins are those of the box measured in the [boot test](boot-test.md). Check the pins of any other box first. `--amp-pin` belongs to the tested box's amplifier and is refused together with `--sound-card`.

### Another sound card

- **A card that needs an overlay** (most I2S boards): give the overlay with its parameters and the card's ALSA ID, for example `--sound-overlay iqaudio-dacplus,unmute_amp --sound-card IQaudIODAC`. The script writes `dtoverlay=…` into `config.txt` and doesn't set up the MAX98357A.
- **A card that already works** (USB sound card, the headphone jack): give only `--sound-card Headphones`. The script adds no sound overlay and leaves the sound setup of the system alone.

Find the ALSA ID with `cat /proc/asound/cards`: it is the word in square brackets, such as `[Headphones]`. If the card needs an overlay, add it by hand to `/boot/firmware/config.txt` and reboot first, then read the list. On an installed box, [make the boot partition writable](#the-read-only-system) for that. The overlays and their parameters are described in `/boot/firmware/overlays/README`. Then run the script with the overlay and the ID.

Only the pins of the tested box's HAT (GPIO 18 to 21 and the amplifier pin) are refused for the reader. For another sound card, check in its overlay which pins it takes. Running the script again with other sound options replaces the earlier setup. Use `--dry-run` to see the result first.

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

Open `http://<box name>.local`, go to **Music** and choose **Add music**. You can upload single files or a whole folder.

A large collection can also be copied over SSH. Choose **Rescan** on the Music screen afterwards, so that PhonieGo finds it:

```sh
scp -r "My Album" <user>@<box name>.local:/data/music/
```

## 5. Register a card

There are two ways:

- **Start with the card:** place a new card on the reader. The web UI shows that an unknown card was placed. Choose **Register**, then choose its music or commands and save.
- **Start with the music:** open a folder or album on the Music screen, choose **Assign to card** and place the card within 60 seconds.

The Cards screen lists all registered cards, where you can change or remove them. A card that shuts the box down has the command **Shut down** and no music.

## Updating and going back

### In the web UI

Under **More**, **Software** shows the version the box runs. **Check for updates** asks GitHub for the latest release; the box never asks by itself. If there is a newer one, **Install version …** installs it after a confirmation. The music then stops and the box restarts.

Every open page shows the progress, and you can close it or lock the phone meanwhile. After the restart the page says which version runs, or what went wrong: no connection, a damaged download, or a new version that didn't start, in which case the previous one runs again by itself. The message stays until you dismiss it or the box is switched off. The log download contains the details. With a PIN set, checking, installing and going back need it.

**Go back to version …** returns to the version the box ran before, for example to undo an update you don't like. It asks first, because the music stops and the box restarts. The progress and the result are shown as for an update, and if that version doesn't start properly, the box returns to the current one by itself. Going back again returns to the newer version. The button is missing while there is no previous version.

A version older than this feature has no **Software** section. After going back to one, the only way forward is `sudo phoniego update` over SSH.

**A box whose version is older than this feature** needs one last update over SSH (below). The install script doesn't have to run again for it.

### Over SSH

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

Only one of the two runs at a time: a second one says so and changes nothing.

| Option of `update` | Meaning |
|---|---|
| `--version v1.2.3` | Install this release instead of the latest (also to install a pre-release) |
| `--os-updates` | Also run `apt-get update` and `apt-get upgrade`. **This can't be undone, not even by `rollback`.** Without it, the operating system isn't touched. |

Music, cards, settings and resume positions are never touched by either command. Both make the [read-only system](#the-read-only-system) writable for the time they need. If it can't be made read-only again, they say so: restart the box then. This is likely after `--os-updates`, because programs still run with files that were replaced.

A power cut or a lost connection during an update leaves the old or the new version, never half of one: files are written into a folder of their own and switched with one rename. Leftovers are cleaned up by the next update, and the system is read-only again after a restart. After an update on a box that was installed before this feature existed, run the install script once more.

## The read-only system

After the installation, the system partition and the boot partition are mounted read-only, so that a power cut can't damage them. PhonieGo only writes to `/data`. The system keeps its log and temporary files in memory: they are gone after a restart. This includes your home folder's shell history, which isn't saved.

A box that was installed before this existed needs the [script run again](#running-the-script-again), because `phoniego update` doesn't change the system.

To change something in the system by hand, make it writable first and read-only again afterwards:

```sh
sudo mount -o remount,rw /
# ... change something ...
sudo sync
sudo mount -o remount,ro /
```

If the last command says `mount point is busy`, restart the box: `sudo reboot`. A restart always makes the system read-only again. The boot partition is separate: use `/boot/firmware` instead of `/`. For OS updates, use `sudo phoniego update --os-updates`, which takes care of both. If they were interrupted and apt then asks for `dpkg --configure -a`, [run the install script again](#running-the-script-again): it does that with enough space.

### Changing the Wi-Fi

Use **Settings** in the web UI: it lists the known networks, adds one (from the networks nearby or by name, also hidden ones), changes a password and removes a network. A new login is saved without trying it, and the box stays in its current network.

The logins are files in `/data/network` (`*.nmconnection`, readable by root only). NetworkManager keeps its logins there instead of `/etc/NetworkManager/system-connections`, so changing them doesn't need a writable system, and they stay when you update or go back to an older version. The install script moves the Wi-Fi from Raspberry Pi Imager, which netplan manages, and the logins in `/etc/NetworkManager/system-connections` there, and keeps all known networks when you [run it again](#running-the-script-again). If the box loses its Wi-Fi, PhonieGo itself tries the known networks about every minute, so the box also comes back if the router starts later than the box.

**A box installed before this feature** doesn't get it from `phoniego update`, which only replaces PhonieGo and MPD. Run the install script once more (with the same options as before) and restart: until then, Settings says that Wi-Fi can't be managed.

### The hotspot

A box that finds no known Wi-Fi opens its own network, the **hotspot**, so you can reach the web UI and choose a Wi-Fi for the box. It opens 1 minute after the start without a connection (5 minutes after losing one), and closes after 10 minutes without a device. Only PhonieGo opens it; the system never does by itself.

- **Name and password.** The name is the box's name. The install script makes a random password of 16 characters (without easily confused ones such as `0`, `O`, `1`, `l`) and prints name, password and address at its end. It keeps the password when you run it again. To look it up later: `sudo cat /data/hotspot.json` (root only). Settings can change it, and turn the hotspot off.
- **Connecting.** Join the network with a phone (WPA2, 2.4 GHz), then open `http://<box name>.local`, or `http://10.42.0.1`, the fixed address. The hotspot gives the phone an address but no internet access.
- **Mobile data.** Some phones, such as the tested Android phone, keep using mobile data for web pages while the Wi-Fi has no internet, so neither address opens. Turn mobile data off on the phone and try again. iPhones didn't need this.
- **Joining a Wi-Fi.** In Settings, choose the network (the list is from just before the hotspot opened and may be out of date, or type the name) and enter its password. The box closes the hotspot, tries for at most 45 seconds and opens it again if that fails, saying whether the password was wrong, the network wasn't found, no address was given or something else went wrong. On success the page reconnects by itself once the phone is back in the same network.
- **Wi-Fi country.** The install script warns if no country is set (`cfg80211.ieee80211_regdom=` in `/boot/firmware/cmdline.txt`, which Raspberry Pi Imager sets) and goes on. Set it with `sudo raspi-config nonint do_wifi_country DE` (your country's code) and restart.
- **No internet needed.** The script installs `network-manager`, `dnsmasq-base`, `nftables`, `wpasupplicant`, `iw` and `avahi-daemon`, so the hotspot works without any network. A box installed before this needs the install script once more.

## Running the script again

This repairs an installation or changes the name or pins. Music, cards and settings stay. Options you leave out go back to their defaults, so always give all of them. Restart afterwards, also if the script failed: the system stays writable until then.

## What is where

| Path | Content |
|---|---|
| `/opt/phoniego` | `releases/<version>` with PhonieGo and MPD of each kept version, `current` and `previous` link to two of them |
| `/data` | the data partition: `music`, `cards.json`, `settings.json` and MPD's database |
| `/etc/systemd/system/phoniego.service` | mounts the data partition and starts PhonieGo, which starts MPD. The partition isn't in `/etc/fstab`, because [that is slower](boot-time.md#data-partition) |
| `/data/network` | the known Wi-Fi networks with their passwords, one file each, readable by root only. While the hotspot is open, its login is there too |
| `/data/hotspot.json` | whether the hotspot is on and its password, readable by root only |
| `/etc/NetworkManager/conf.d/phoniego.conf` | makes NetworkManager keep its logins in `/data/network`. `NetworkManager.service.d/phoniego.conf` makes it start after `phoniego.service`, which mounts the partition |
| `/boot/firmware/config.txt` | the pins, between `# PhonieGo begin` and `# PhonieGo end` |
| `/etc/fstab` | mounts the system and the boot partition read-only, and `/var/log`, `/var/tmp` and `/var/lib/NetworkManager` in memory |
| `/etc/systemd/journald.conf.d/phoniego.conf` | keeps the system log in memory, at most 16 MB |

The script also makes the box [start faster](boot-time.md): it changes `/boot/firmware/cmdline.txt`, puts `#PhonieGo off#` before lines of `config.txt`, loads drivers through `/etc/modules-load.d/phoniego.conf`, and turns off swap, HDMI, onboard audio, Bluetooth, camera detection, and some systemd generators and services that a box doesn't need. With the tested box's amplifier, the drivers of other hardware, such as Wi-Fi, load only once the startup sound plays, so the web UI can be reached a little later.

It turns off the timers that would write to the read-only system, such as `apt-daily` and `logrotate`, and makes `/etc/resolv.conf` a link to NetworkManager's file in memory.

The script also turns off cloud-init, which would otherwise set the name from Raspberry Pi Imager again. Changes to the Imager's files on the SD card therefore have no effect after the installation.

## If something doesn't work

- **Log:** `journalctl -u phoniego -b`
- **No sound:** `cat /proc/asound/cards` must list the sound card you installed with: `MAX98357A` for the tested box, otherwise the ALSA ID you gave with `--sound-card`. If not, check the overlay (or `--amp-pin` for the tested box). A sound card that is listed under another ID needs the script run again with that ID.
- **Cards aren't read:** the log says `the reader does not answer` if the wiring or pins are wrong. It says `no such file or directory` if SPI is off.

## Trying a local build

On an installed box, from a clone of this repository with Go installed:

```sh
install/deploy.sh <user>@<box name>.local
```

It builds PhonieGo, copies it to the box, restarts it there and says whether it runs. It doesn't replace MPD.
