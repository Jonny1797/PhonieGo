# PhonieGo

A music box for home use, written in Go: placing an NFC card on it plays music, and a few buttons and a web UI do the rest.

- Test with `go test ./...`. Write new tests as whole-program tests in `e2e/`, not as unit tests.
- Leave compiling MPD to CI: never run `mpd-build/build.sh` on the laptop.

## Read when needed

- [Running](docs/agents/running.md): starting PhonieGo on the laptop, simulating cards, or trying a build on a real box
- [Testing](docs/agents/testing.md): writing tests, or tests that fail because of `mpd` or `ffmpeg`
- [Architecture](docs/agents/architecture.md): changing the box's state, commands or command cards
- [Releases](docs/agents/releases.md): tagging a version, adding to `CHANGELOG.md`, or changing `mpd-build/` or the release workflow

## Agent skills

- [Issue tracker](docs/agents/issue-tracker.md): reading or writing issues and specs, which are GitHub issues in `Jonny1797/PhonieGo`
- [Triage labels](docs/agents/triage-labels.md): labelling issues
- [Domain docs](docs/agents/domain.md): naming domain concepts (`GLOSSARY.md`) or making design decisions (`docs/adr/`)
