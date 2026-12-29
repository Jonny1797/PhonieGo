# Boot time

A box should play its startup sound within 7 s of kernel start: the median of at least five cold boots, with the full program and a realistic music library. The [boot test](boot-test.md) measured 5.2 s without either.

## Measuring

From a clone of this repository, with the box's startup sound turned on:

```sh
install/boot-time.sh <user>@<box name>.local
```

It switches the box off five times (add a higher number for more) and asks you to switch it on again each time. Cut the power each time: a restart isn't a cold boot. Then it prints the median and the worst of each milestone, the library's size, the memory use and what PhonieGo waited for. It fails if the median is over 7 s.

"Playing" means that the sound card has processed samples, not that MPD accepted a command. PhonieGo looks at the card's `hw_ptr` in `/proc/asound` and logs one line per start:

```text
startup sound playing 5.22 s after kernel start (program 4.83, MPD 5.14, sound card 5.15)
```

## Trims

`install/install.sh` applies the trims of the boot test: no initramfs, no swap, cloud-init and unused systemd generators and services off, sound and reader drivers loaded early, no serial console and few kernel messages. `--dry-run` lists them. A box that was installed before needs the script run again, because `phoniego update` doesn't change the system.

HDMI, onboard audio, Bluetooth and camera detection are off too. That made booting slower in the boot test, but it helps on the final system (see [Results](#results)). Run the script with `--hardware-on` to leave them on. (The Bluetooth service stays off either way.)

## After the startup sound

Two things wait until the startup sound plays, because they would slow it down:

- **The scan of the music folder.** Music that was copied over SSH shows up a little later. On its very first start, MPD scans at once.
- **The drivers of other hardware**, such as Wi-Fi and video. PhonieGo creates `/run/phoniego-started`, and `systemd-udev-trigger.service` waits for that file, for at most 10 s. The drivers of the sound card and the card reader don't wait: `/etc/modules-load.d/phoniego.conf` loads them. With `--sound-card`, nothing waits, because that card may need one of the other drivers.

## Data partition

`phoniego.service` checks and mounts the data partition itself. With an entry in `/etc/fstab`, systemd waits until udev has reported the partition. On 2026-12-29, in one boot with the other trims, that took 3.7 s after the kernel had handed over, then 0.4 s for the check and 0.8 s for mounting. If the partition can't be repaired, PhonieGo doesn't start, but the box can still be reached over SSH.

## Results

Measured on 2026-12-29 on a Raspberry Pi 3A+ with the Loud HAT, kernel 6.18, 56 files with 140 MB of music, and HDMI, onboard audio, Bluetooth and camera detection off, **before anything waited for the startup sound**. **The median is 6.88 s, within the 7 s, but with only 0.12 s to spare.** Seconds from kernel start, five cold boots:

| Milestone | Median | Worst |
|---|---|---|
| Program starts | 5.86 | 5.87 |
| MPD ready | 6.47 | 6.51 |
| Sound card ready | 6.60 | 6.63 |
| Startup sound playing | 6.88 | 6.94 |

**Memory:** 153 of 414 MB used, 261 MB available, no swap. PhonieGo and MPD take 8 MB each.

What the last steps brought, one boot each, so only roughly:

| Step | Startup sound |
|---|---|
| Trims of the boot test, data partition in `/etc/fstab` (this boot also repaired the system partition after a power cut) | 9.67 s |
| Data partition mounted by the service (system log saved to the SD card) | 8.54 s |
| HDMI, onboard audio, Bluetooth and camera detection off (log in memory again) | 6.87 s |

**Not covered: a large library.** On the running box, MPD was ready within 0.11 s with a database of 5,600 songs and 0.13 s with 11,200, read from memory. At boot, the database (1.8 and 3.6 MB) also has to come from the SD card, which could use up the margin.
