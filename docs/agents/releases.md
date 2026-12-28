# Releases

- Pushing a tag `v1.2.3` publishes a release through `.github/workflows/release.yml`.
- A tag with a suffix, such as `v1.2.3-rc.1`, makes a pre-release.
- `mpd-build/` holds the MPD build. Changing anything in it, even a test, makes CI compile MPD again.
