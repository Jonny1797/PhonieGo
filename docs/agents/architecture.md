# Architecture

`internal/box` owns the state. Every event runs on its one goroutine, so change state only there: from outside, through `Box.Do`.

## Commands

- `POST /api/command` runs the command given as `name`: `play_pause`, `next`, `previous`, `volume_up`, `volume_down` or `shutdown`.
- Cards list their commands in `commands` in `cards.json`.
- Command cards on the reader within 5 s of the start, or during the startup sound, are ignored, so a shutdown card can't keep switching the box off. The 5 s use the box's clock, so with the simulated clock they only pass through `/dev/clock`.
