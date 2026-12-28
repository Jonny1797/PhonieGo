## Agent skills

### Issue tracker

Issues and specs live as GitHub issues in `Jonny1797/PhonieGo`, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Running and testing

- Run on a laptop (needs `mpd`; uses a simulated reader and a silent MPD): `go run ./cmd/phoniego -data ./data -music ./music`, then open the printed address plus `/dev` to place and lift simulated cards.
- Tests: `go test ./...`. Whole-program tests are in `e2e/` and need `mpd` and `ffmpeg` installed. The format check in `mpd-build/` needs `mpd`; set `MPD_BIN` to check another binary. Pure `go test` unit tests aren't used by default.
- Layout: `internal/hw` (reader, buttons, clock, power interfaces and simulations), `internal/box` (state owner, one event goroutine), `internal/store` (cards file, atomic file writes), `internal/settings` (settings file: `settings.json` in the data folder, last working copy in `settings.last-working.json`), `internal/mpd` (client), `internal/library` (folders, albums, songs from MPD's database), `internal/web` (SSE + dev page), `internal/app` (starts MPD and wires everything).
- Commands: `POST /api/command` with `name` (`play_pause`, `next`, `previous`, `volume_up`, `volume_down`, `shutdown`); cards list them in `commands` in `cards.json`. Command cards lying on the reader within 5 s of the start (by the box's clock; the simulated clock only moves with `/dev/clock`) or during the startup sound are ignored. Shutdown sound is embedded (`internal/app/shutdown.flac`).
- On a box: `install/install.sh` sets it up (see `docs/install.md`), `install/deploy.sh <user>@<box>` copies a local build there. The flags `-spi`, `-sound-card` and `-power-off` turn on the real hardware; without `-spi`, the reader and clock are simulated and `/dev` exists.
- Releases: pushing a tag `v1.2.3` runs `.github/workflows/release.yml`, which publishes PhonieGo, the slim MPD, its source, the install script and `SHA256SUMS`; `v1.2.3-rc.1` makes a pre-release. `mpd-build/` holds the MPD build; changing anything in it compiles MPD again. Never run `mpd-build/build.sh` on the laptop.
