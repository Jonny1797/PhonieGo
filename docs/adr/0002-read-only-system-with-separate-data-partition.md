---
status: accepted
---

# Read-only system with a separate data partition

A box gets switched off without a clean shutdown now and then, and the old one once needed a filesystem repair. We mount the system partition (8 GB) read-only and keep everything PhonieGo writes (music, cards, settings, resume positions) on a separate data partition that fills the rest of the SD card. A power cut can then not damage the system, and the data can be protected on its own.

Raspberry Pi OS expands its system partition to the whole card on first boot, triggered by the word `resize` in `cmdline.txt`. A mounted system partition can grow but not shrink. So `resize` must be deleted after flashing and before the first boot. The install script then grows the system partition to 8 GB and creates the data partition.

## Considered options

- **Read-only system and data partition (chosen).**
- **One writable partition:** simplest and no preparation of the SD card, but every power cut puts the whole system at risk.
- **Read-only system with an overlay in memory:** programs can write anywhere without noticing. Raspberry Pi OS sets this up through the initramfs, which we removed because that saves 1.3 s of boot time.

## Consequences

- Installing takes one manual step, and forgetting it means flashing again. The install script checks for it and stops with a clear message. An SD card image of our own would remove the step.
- Changing the layout later means flashing again.
- Updates must make the system writable first. Wi-Fi logins live on the data partition, so changing them (in the web UI) needs no writable system.
- Logs and other temporary files of the system live in memory and are lost at power-off.
