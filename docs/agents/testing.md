# Testing

- Whole-program tests are in `e2e/`. They need `mpd` and `ffmpeg` installed. `e2e/uploadsync_test.go` also needs `strace` and is skipped without it, except in CI.
- The format check in `mpd-build/` needs `mpd`. Set `MPD_BIN` to check another binary.
- Browser tests of the web UI are in `web/tests`, see [Architecture](architecture.md#web-ui). They need Node, `mpd`, `ffmpeg`, and Chromium (`npx playwright install --with-deps chromium`).
