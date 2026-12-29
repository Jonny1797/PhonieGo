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

Measured on 2026-12-29 on a Raspberry Pi 3A+ with the Loud HAT and kernel 6.18, installed with the default options. The library had 5,056 files (238 MB): 56 real ones and 5,000 short test songs with tags. **The median is 6.48 s, within the 7 s.** Seconds from kernel start, five cold boots:

| Milestone | Median | Worst |
|---|---|---|
| Program starts | 5.83 | 5.84 |
| MPD ready | 6.35 | 6.37 |
| Sound card ready | 6.41 | 6.44 |
| Startup sound playing | 6.48 | 6.50 |

**Memory:** 157 of 414 MB used, 257 MB available, no swap. PhonieGo takes 8 MB and MPD 9 MB.

What the steps brought:

| Step | Startup sound | Measured |
|---|---|---|
| Trims of the boot test, data partition in `/etc/fstab` | 9.67 s | one boot, which also repaired the system partition after a power cut |
| Data partition mounted by the service | 8.54 s | one restart, with the system log saved to the SD card |
| HDMI, onboard audio, Bluetooth and camera detection off | 6.88 s | median of five cold boots, 56 files |
| Scan and other drivers wait for the startup sound | 6.48 s | median of five cold boots, 5,056 files |

Most of the remaining time passes before the program runs: 2.8 s in the kernel, about 1.7 s until systemd starts the service, and about 0.9 s for checking and mounting the data partition.

**With the read-only system**, which mounts three more folders in memory, the same box still starts within the 7 s: on 2026-12-29, the median of five cold boots was 6.30 s and the worst 6.33 s. The library was smaller, with 88 files (279 MB), so the two results can't be compared exactly. 132 of 414 MB of memory were used, with 282 MB available. After a power cut, the data partition is repaired first: three such starts took 6.64 s, 7.03 s and 7.72 s.

Not covered: other boxes and SD cards.
