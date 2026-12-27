# Ralph loop for PhonieGo

Status: approved 2026-12-27

## Intent

Let the shared loop in `../sandcastle-kit` work through PhonieGo's `ready-for-agent` GitHub issues. (The purpose is assumed from the request; the owner approved the design built on it.)

## Goals

- **Upgrade:** `@ai-hero/sandcastle` 0.12.0 to 0.20.0, mainly for the sandbox escape fixes.
- **Tracker:** a `tracker` setting, `forgejo` or `github`. GitHub uses native blockers and sub-issues, not text in the issue body.
- **Language:** test names and code paths come from `config.json` instead of being hardcoded for Python. A repo without matching tests must not crash the tick check.
- **CPU limit:** configurable per project. PhonieGo uses 1 CPU, because the laptop has switched off under load.
- **PhonieGo:** `.sandcastle/` with a config and an image containing Go, MPD, FFmpeg and Node.

## Safety

- PhonieGo is public: agents only see issue comments written by the repo owner.
- The sandbox gets a read-only GitHub token. Pushing and opening the PR happen on the host.

## Non-goals

- Browser tests in the image, until #14.
- Compiling MPD on the laptop. The image uses Debian's package.
- Moving Fritz to the kit.

## Approaches

- **One kit with a tracker setting (chosen):** fixes are made once, and both trackers stay usable.
- **A separate GitHub copy:** quicker, but every fix is made twice.
- **Replacing Forgejo with GitHub:** simplest code, but rules out the Forgejo projects.

## Constraints

- Forgejo is unreachable as of 2026-12-27. Its path can only be checked offline, and kit commits can't be pushed. A live check remains open.
- The owner creates the GitHub token and supplies the Claude token.

## First run

Only #2, as a trial. #3 is `ready-for-human`, because it needs a real tag and GitHub Actions.

## Left to the builder

Names of the config fields, how the tracker code is split up, and how the kit is tested.
