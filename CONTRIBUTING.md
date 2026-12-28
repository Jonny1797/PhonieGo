# Contributing

Bugs, ideas and planned work are [GitHub issues](https://github.com/Jonny1797/PhonieGo/issues). Before a larger change, please open an issue first, so that we can agree on it.

## Set up

You need Linux, the Go version in [`go.mod`](go.mod) or newer, `mpd` and `ffmpeg`. You don't need a box: [Running](docs/agents/running.md) explains how to start PhonieGo on a laptop with simulated cards, and how to try a build on a real box.

## Before you change something

- [Idea](docs/idea.md) describes the intended behaviour.
- [Design decisions](docs/adr/) explain the reasons behind the structure. If your change contradicts one, say so in the issue or pull request.
- [Architecture](docs/agents/architecture.md) explains who owns the box's state, and how commands work.
- Use the terms from the [glossary](GLOSSARY.md) in code, issues and docs.

## Check your change

CI runs these checks on every pull request:

```sh
gofmt -l .                 # must print nothing
go vet ./...
shellcheck install/*.sh
go test ./...
```

Please test new behaviour with a whole-program test in `e2e/`, which runs PhonieGo with a real MPD. See [Testing](docs/agents/testing.md).

You don't need to compile MPD. CI does that when something in `mpd-build/` changes.

## Working with coding agents

If you use a coding agent, we recommend [Matt Pocock's skills](https://www.aihero.dev/skills) and their workflow. They aren't required. The page explains how to install them for Claude Code and other agents.

For a new feature, the main steps are:

1. `/grill-with-docs`: the agent questions you about the plan, and records terms in the glossary and decisions in `docs/adr/`.
2. `/to-spec`: turns the result into a spec, published as a GitHub issue.
3. `/to-tickets`: splits the spec into small issues.
4. `/implement`: builds them, tests first.
5. `/code-review`: compares the change with the project's standards and the spec.

A small fix doesn't need all of them. `/ask-matt` helps you choose.

This repository is already set up for the skills, so you can skip `/setup-matt-pocock-skills`. Agents find the project's rules in [`CLAUDE.md`](CLAUDE.md), so point yours there if it doesn't read that file by itself.

You are responsible for what your agent writes, so read and test it before you open a pull request.

## Open a pull request

- Create a branch from `main` and open the pull request against `main`.
- Write commit messages as [Conventional Commits](https://www.conventionalcommits.org/), such as `fix(app): keep the connection to MPD after a quiet minute`.
- Say what changes, why, and how you tested it. Mention it if you couldn't test on a real box.

Contributions are published under the [MIT license](LICENSE).

Maintainers can find out how to publish a version in [Releases](docs/agents/releases.md).
