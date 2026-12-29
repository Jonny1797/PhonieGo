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

Turning off HDMI, onboard audio, Bluetooth and camera detection made booting slower in the boot test, so it is off by default. To measure it on the final system, run the install script with `--hardware-off` in addition to your other options, restart, and measure. Running it again without the option undoes this. (The Bluetooth service stays off either way.)

## Data partition

`phoniego.service` checks and mounts the data partition itself. With an entry in `/etc/fstab`, systemd waits until udev has reported the partition. On 2026-12-29, in one boot with the other trims, that took 3.7 s after the kernel had handed over, then 0.4 s for the check and 0.8 s for mounting. If the partition can't be repaired, PhonieGo doesn't start, but the box can still be reached over SSH.

## Results

**Not measured yet with the trims.**

Before the trims, one boot of a Raspberry Pi 3A+ (kernel 6.18, 56 files with 140 MB of music) on 2026-12-29, not measured as described above: systemd started PhonieGo at 12.2 s, and MPD had played the startup sound to its end at 14.9 s. 157 of 415 MB of memory were used.
