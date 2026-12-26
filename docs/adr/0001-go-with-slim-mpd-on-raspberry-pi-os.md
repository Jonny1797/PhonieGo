---
status: accepted
---

# Go program with a slim MPD on a trimmed Raspberry Pi OS

PhonieGo must boot fast on a Raspberry Pi 3A+. On the existing Phoniebox, the startup sound comes about 20 s after kernel start: about 6 s of that is Debian's MPD loading 315 MB of libraries, and about 4 s is the Python program. We write one Go program that controls MPD, compile MPD ourselves with only the formats and features we need, and run both on a trimmed Raspberry Pi OS Lite with sound going straight to ALSA. We estimate 8-10 s to the startup sound, while keeping MPD's mature playback and the normal OS updates and tools.

## Considered options

Times are estimates from kernel start to the startup sound, not measurements.

- **Go + slim MPD on Raspberry Pi OS (chosen):** 8-10 s.
- **The same program on our own Buildroot image:** 4-6 s. Fastest, but we would maintain the whole system, including Wi-Fi and updates. It stays possible later.
- **Rust with built-in playback, no MPD:** probably less than 1 s faster on the same system. We would have to build gapless playback, seeking and streaming ourselves.
- **Keep Python, as a fork of Phoniebox:** little left to gain without replacing its main parts, and we would maintain the fork anyway.

## Consequences

- We build and update MPD ourselves. `apt` won't deliver its security fixes, and a new audio format means a rebuild.
- Without PulseAudio there is no easy switching between audio outputs. That is fine because Bluetooth is not needed and the HAT only drives speakers.
- The HAT has no documented hardware volume control, so MPD's software mixer controls the volume.
- The Go program must not depend on Raspberry Pi OS specifics, so that moving to Buildroot stays cheap.
- The estimate is unproven. A throwaway boot test comes first; if it lands far above 10 s, this decision is reopened.
