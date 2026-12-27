# Boot test results

Measured on 2026-12-27 on a Raspberry Pi 3A+ box with the Loud Raspberry Pi HAT, an MFRC-522 reader and a 32 GB SD card. System: 64-bit Raspberry Pi OS Lite (Trixie), kernel 6.18. The code is on the throwaway branch `boot-test`.

**Result: go.** The startup sound comes 5.2 s after kernel start, against an estimate of 8-10 s and an agreed limit of 10 s. [ADR 0001](adr/0001-go-with-slim-mpd-on-raspberry-pi-os.md) stands.

## Cold boots

Ten boots after a clean shutdown and power off, with a card on the reader. Seconds from kernel start:

| Milestone | Median | Worst |
|---|---|---|
| Go program starts | 4.83 | 4.92 |
| MPD ready | 5.14 | 5.19 |
| Card read | 5.20 | 5.31 |
| Startup sound playing | 5.22 | 5.26 |

"Playing" means the sound card has processed samples, not just accepted a command.

**From the power switch to the audible sound: 11.8 s** (median of nine phone recordings, eight of them within 0.1 s of each other; in one, the switch click is ambiguous). So about 6.6 s pass before the kernel's clock starts. This part was not investigated.

## What the trims bring

Restarts, two per step, each step on top of the previous ones:

| Step | Startup sound |
|---|---|
| Untrimmed | 11.5 s |
| cloud-init off | 11.2 s |
| Swap generators off (`rpi-swap-generator` alone took 1.7 s in isolation) | 8.6 s |
| Sound and SPI drivers loaded through `modules-load.d` | 6.8 s |
| HDMI, onboard audio, Bluetooth and camera detection off | 7.8 s |
| Unused systemd generators off | 7.7 s |
| Unneeded services off | 7.7 s |
| `quiet`, no serial console | 6.5 s |
| No initramfs | 5.2 s |

The hardware step made booting slower at that point; the cause is unknown, and it was not measured again on the final system.

## Findings

- **Formats:** the slim MPD 0.25.3 decodes MP3, M4A/AAC, FLAC, Ogg Vorbis and Opus on the Pi.
- **M4A needs FFmpeg.** MPD's `faad` plugin only reads raw `.aac`. A static FFmpeg with just the M4A demuxer and AAC decoder adds 1.4 MB and about 0.05 s.
- **Libraries:** 11 MB instead of 315 MB.
- **Pins on this box:** amplifier enable on GPIO 8, reader chip select on GPIO 7, reader reset on GPIO 25 (`dtoverlay=max98357a,sdmode-pin=8` and `dtoverlay=spi0-1cs,cs0_pin=7`).
- **Wait for the sound card before playing.** Otherwise MPD may find no output and only retry later.

## Not covered

- The real program, a music library and the web UI will need more time and memory. Swap was off, and the Pi has 512 MB.
- The read-only system partition.
- Only one box and one SD card were measured.
