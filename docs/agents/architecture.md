# Architecture

`internal/box` owns the state. Every event runs on its one goroutine, so change state only there: from outside, through `Box.Do`.

## Commands

- `POST /api/command` runs the command given as `name`: `play_pause`, `next`, `previous`, `volume_up`, `volume_down` or `shutdown`.
- Cards list their commands in `commands` in `cards.json`.
- Command cards on the reader within 5 s of the start, or during the startup sound, are ignored, so a shutdown card can't keep switching the box off. The 5 s use the box's clock, so with the simulated clock they only pass through `/dev/clock`.

## Card modes

- `card_mode` in `settings.json` is `hold` (default) or `tap`. `POST /api/card-mode` with `value` changes and saves it without touching playback. It is refused (409) while the settings file is invalid, so a hand-edited file isn't overwritten.
- In hold mode a lifted card counts as removed after 1 s on the box's clock (`/dev/clock` moves it; the real clock is checked every 100 ms). A placed card ignores earlier lifts shorter than that. Only the card in `state.card` pauses the music.
- Placing `state.card` again continues a pause in hold mode and toggles in tap mode, also without a lift in between.
- Unknown cards set `unknown_card` and broken cards `broken_card` in the state. Both play `error.flac` over the music, which continues afterwards (the state shows it playing throughout).
- Tests that lift a card and then advance the clock must wait until the state shows the lift: the reader is asynchronous.
