# Releases

- Pushing a tag `v1.2.3` publishes a release through `.github/workflows/release.yml`.
- A tag with a suffix, such as `v1.2.3-rc.1`, makes a pre-release.
- [`CHANGELOG.md`](../../CHANGELOG.md) follows Keep a Changelog 2.0.0. Add every change that people with a box notice to `Unreleased`, in their words. Leave out refactorings, tests and CI.
- Before tagging a release, rename `Unreleased` to the version with today's date, add an empty `Unreleased` above it, and update the links at the bottom. Pre-releases get no entry of their own.
- The entry becomes the release notes, and without one the release fails. Use full URLs in it, because relative links don't work on the release page.
- `mpd-build/` holds the MPD build. Changing anything in it, even a test, makes CI compile MPD again.
