# Architecture

`internal/box` owns the state. Every event runs on its one goroutine, so change state only there: from outside, through `Box.Do`.

## Start

- With `-sound-card`, the scan of the music folder and the file named by `PHONIEGO_STARTED_FILE` wait until the startup sound plays (or can't), see [Boot time](../boot-time.md#after-the-startup-sound). Don't add work before that. Without a sound card, both happen at once.
- Settings for the program that only `install.sh` sets must not be new flags: after `phoniego rollback`, the same service starts an older program, which would refuse them.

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

## Resume positions

- `positions.json` in the data folder holds each card's position (song file and seconds) and `last_card`. A position names the song by its file, so new songs in the folder don't move it, and a deleted song means the music starts over.
- The box saves the playing card's position when playback changes between play and pause, when the song changes, every 30 s on the box's clock, when another card replaces the music and at shutdown. Music that plays to its end deletes the position. `Register` with other music and `RemoveCard` delete it; `POST /dev/remove` exists for tests.
- Only music started by a card has a position. Play with nothing playing starts `last_card`'s music, as if the card was placed.
- A broken `positions.json` is logged and ignored.

## Play options

- A card in `cards.json` has `shuffle`, `from_beginning` and `volume` (0-100, absent leaves the volume alone). `POST /dev/register` takes them as form fields.
- A shuffled card's position also holds `order`, the files in playing order. New songs go to a random place after the current song, gone songs drop out. Music that finished, or a song that is gone, shuffles anew. `Register` resets the position when the music or `shuffle` changes.
- `from_beginning` ignores the position unless that card's music was the last one started since the program started (`lastStarted`). A brief lift is handled by the placed-again shortcut, which never reaches this.
- The card volume is set after the commands and before the music starts, through `SetVolume` (so limited to the maximum). The placed-again shortcut doesn't touch it.

## Buttons

- `buttons`, `combinations` and `long_press_ms` are in `settings.json` (validated in `internal/settings`: names, commands, pins). `internal/box/buttons.go` turns `hw.ButtonEvent`s into commands on the box clock, so tests move time with `/dev/clock`. The box looks at the clock on its tick, so real long presses and repeats run to about 100 ms late.
- Real buttons are read by polling the GPIO character device (`-gpio`, `internal/hw/gpio.go`), not through `gpio-keys`. A button that is down at the start counts only after its first release. Without `-gpio`, `POST /dev/press` and `/dev/release` (`name`) simulate them, and return once the box has handled them.
- Pins that buttons must not use come from `-used-pins` (`PIN=WHAT,...`, set by the install script from its options), default those of the tested box.

## Idle shutdown

- `idle_shutdown_minutes` in `settings.json` (default 30, 0 = off) is the idle time after which the box shuts down like a shutdown command. `POST /api/idle-shutdown` (`value`) changes and saves it; the new time applies at once and counts from the change.
- The box keeps `idleSince` on its clock: any card or button event, any `POST /api/...` request and every moment something plays restart it. Reading the state stream or the library doesn't, nor does `/dev`. Tests that advance the clock by 30 min or more with nothing playing must set `idle_shutdown_minutes` to 0 or expect the shutdown.

## Web UI

- The source is in `web/` (Svelte, TypeScript, Vite), the build in `internal/web/dist`, which is committed and embedded in the program, so Go builds need no Node. After changing `web/`, run `npm run build` there; CI fails if the committed build is stale. Nothing is loaded from the internet; the font Baloo 2 is bundled.
- Texts are in `web/src/i18n/en.json` and `de.json`; the browser's language decides (German, else English).
- The state has `elapsed` and `duration` of the song as of its publication, and the queue with `song_index`. It isn't published again as time passes: the web UI counts on while `playback` is `play`. `GET /api/events` publishes the state once on connecting to give the new client the right time.
- `POST /api/seek` (`value`, seconds) and `POST /api/play-song` (`index` in the queue). Changing requests with an `Origin` or `Sec-Fetch-Site` of another website get 403.
- Browser tests (Playwright, phone size, light/English and dark/German) are in `web/tests` and run in CI (`npm test` in `web/`); they start the whole program with a real MPD.
- Covers: `GET /api/cover?file=` (the song's `file` from the state or library) returns the picture inside the song file (MPD's `readpicture`), else an image such as `cover.jpg` in its folder (`albumart`), else 404. It uses an MPD connection of its own, so loading never delays the box, and answers with an `ETag` and `no-cache`: an unchanged cover comes back as 304.
- The browser (`web/src/box.svelte.ts`) loads the cover when the song changes, takes the main colour from 32x32 pixels and sets the colours `--accent-l/-d` and `--on-l/-d` on the shell (`web/src/colour.ts`, lightness adjusted to a contrast of 4.5:1 with the text colour; purple without a usable colour). The contrast test needs no browser: `web/tests/colour.spec.ts`.

## Music screen

- `GET /api/library/browse?folder=` lists the folders directly in a folder (`path`, `name`, `file`) and its songs. `file` is the first song in it, in natural path order, subfolders included; the web UI takes the cover from it. Albums from `/api/library/albums` have such a `file` too.
- `GET /api/library/search?q=` finds folders (by name), albums (by name or album artist) and songs (by title, artist, album, file name or folder), ignoring case, in one read of MPD's database. A folder and an album of the same name are separate entries. At most 100 songs; an empty query finds nothing.
- `POST /api/play` takes `folder`, or `album` and `album_artist`, and optionally `song` (a file of it) to start from. The whole folder or album is queued. `Box.PlayMusic` keeps the resume position of the card whose music it replaces and leaves `state.card` empty: music from the web UI has no position of its own. A missing folder, album or song gives 400.

## Uploads

- `POST /api/upload` (`internal/upload`) takes a multipart form: first the field `folder` (new or existing folder of the music, empty for the top), then files. A file name may be a relative path such as `Album/01.mp3` (what a browser sends for a whole folder); Go's `Part.FileName` drops the folders, so the raw header is read. A folder that is a symbolic link out of the music folder is refused (400), as when deleting. Files that exist are never overwritten: the whole upload is refused (409 `exists`, with their names in `files`).
- Files are streamed to `<data>/uploads/up-*`, never held in memory, and moved into the music folder only when the whole form has arrived; then `Library.Rescan` runs and the request returns, so the new music is listed at once. Each file is synced before it is moved, and the folders it went into (up to the music folder) before the request returns, so a finished upload survives a power cut. If syncing fails, the files and new folders are removed again. Any failure, including a lost connection, removes the temporary folder, and the box empties `<data>/uploads` at the start (power cut).
- Accepted: mp3, m4a, flac, ogg, opus, and images called `cover.jpg|png|webp`. A file whose name has a `/` came from a whole folder: if it is hidden (a part starts with a dot, such as `.gitkeep`, `.DS_Store` or `.git/x.mp3`) or unsupported (`Thumbs.db`, `.m3u`), it is skipped and the rest is added; 200 answers `{files: <number added>, skipped: [names]}`. If nothing is left, 400 `no_supported_files` and nothing is added. A file picked by itself (no `/`) that is unsupported gives 415 `unsupported_files` with `files` naming all of them, and a hidden one 400 `bad_path`. Unsafe names refuse the whole upload with 400 `bad_path` and the name in `files`, also in a folder with files to skip: absolute, `\`, control characters, and empty, `.` or `..` parts. The target `folder` field keeps `cleanPath`'s stricter rule (no dot-leading parts).
- Refusals are remembered (the last 32, in memory) under the `id` the client puts in the query of the upload, `POST /api/upload?id=<16 to 64 random characters>`. `GET /api/upload/refusal?id=` answers with the upload's own `error`, `files` and `message`, or 404. A browser may get only a lost connection when the box refuses an upload it is still sending (Firefox does); the web UI then asks, and shows that reason, or the lost connection if there is none. The id is random per upload, so one browser can't see another's refusals. The box doesn't read a refused upload to its end.
- `-min-free-mb` (default 200) is the space that stays free on the data partition: 507 `storage_full` up front (from the content length) or while streaming. Tests set it huge to trigger this.
- `Box.UploadStarted` counts running uploads: `idleDue` is false meanwhile, and the idle time restarts when the upload ends. During an update it refuses the upload (409 `update_running`), see [Updates, uploads and idle shutdown](#updates-uploads-and-idle-shutdown).
- The screen (`web/src/Upload.svelte`) opens from Music; progress comes from `XMLHttpRequest`'s upload events (`fetch` has none).

## Deleting and rescanning

- `GET /api/library/impact` (`folder`, `album` + `album_artist`, or `song`) says how many songs a deletion would remove and which cards (`id`, `name`) use any of them: cards for the music itself, a folder around it, or an album or song in it. It deletes nothing. `POST /api/library/delete` takes the same fields, removes the music and rescans before it answers.
- Before the files go, `Box.ReleaseFiles` takes them out of MPD's queue, so playback goes on with the rest or stops. Cards stay registered; a card whose music is gone is a broken card when placed.
- `internal/remove` does the deleting and refuses anything outside the music folder (`..`, absolute paths, `\`, symbolic links that lead out, the music folder itself): 400. A folder is removed with everything in it; for an album or songs only the song files go, and folders left empty.
- `POST /api/rescan` rescans and returns when MPD is done (music copied over SSH). The state's `scanning` is true while MPD scans, so every client can show progress; the web UI shows an indeterminate bar.

## Cards screen

- `GET /api/cards` lists the registered cards (`id`, `name`, `title`, the assignment, `file` of the first song for the cover, `broken`). `title` is the name, or the name of the music (folder name, album, song title) if the card has none. A card is broken when its music has no songs.
- `POST /api/cards/save` (`id`, `name`, `folder`/`album`+`album_artist`/`song`, `shuffle`, `from_beginning`, `volume`, repeated `commands`) replaces the assignment of a registered card: 404 for an unknown card, 400 for invalid values (name over 60 characters, shutdown together with music, music that doesn't exist). New cards aren't registered here. `Register` resets the resume position only if the music or `shuffle` changed. `POST /api/cards/remove` (`id`) calls `RemoveCard`.
- The state's `cards_version` goes up when cards are registered, changed or removed, and when a library scan ends (music may have appeared or gone). Every web UI page then loads `/api/cards` again.

## Checking cards

- `POST /api/checking/start` and `/api/checking/stop` (PIN-protected) switch checking: placed cards only show their assignment, `Box.onCard` runs nothing (no music, commands, resume positions, error sound, unknown-card offer). The state's `checking` is `null`, or `{card, info}`: `card` is the card placed last, `info` its `CardInfo` if registered (`broken` for missing music); `info` follows `cards_version` changes. A card already on the reader is shown at once.
- Music that plays goes on. In hold mode the lift still pauses it, but placing the card again only shows it. Buttons and web playback work as usual.
- Checking ends on stop, 5 min after the start or last placed card (box clock), when assigning starts (and starting checking cancels assigning), or at restart (never saved). The Cards screen of the browser that started it ends it when left (`onDestroy`, `pagehide`). A card still on the reader when it ends doesn't run until placed again. Code: `internal/box/checking.go`, tests `e2e/checking_test.go`.

## Assigning a card

- `POST /api/assign/start` takes the card's form (like `/api/cards/save` without `id`: music, `name`, play options) and makes the box wait for a card, which gets the assignment instead of playing (no sound, no commands). A card already on the reader (`card_on_reader`) counts at once. 400 for invalid values or music that doesn't exist.
- The state's `assign` is `null`, or `status` `waiting`, `confirm` (a registered card was placed: `current` is its present assignment, and `POST /api/assign/confirm` replaces it) or `done`, with `card` once recognised. Waiting is the box's: it ends after 60 s on the box clock (counted from the start or the last recognised card, `/dev/clock` moves it) or on `POST /api/assign/cancel`, whatever the browser does. A `done` assignment stays in the state until cancelled.
- `POST /api/assign/update` replaces name, music and options: while waiting or confirming they are kept for the card, once it is `done` they are saved to the card at once. 409 without an assignment.
- Playing music isn't interrupted. Tests in `e2e/assign_test.go`.

## Registering an unknown card

- The state's `unknown_card` is the offer: the last placed card that isn't registered. Every web UI shows it on every screen (`App.svelte`). It goes when a card with that id is registered by any means, when another unknown card replaces it, when something else starts playing, or on `POST /api/unknown/dismiss` (for all clients).
- `POST /api/cards/register` (`id` and the form of `/api/cards/save`) registers a card that isn't known: 409 if it is registered, 400 for invalid values or music that doesn't exist. Accepting the offer sets `box.registering`, and the Cards screen opens a form of its own for that card, which later unknown cards don't change. Tests in `e2e/unknowncard_test.go`.

## Settings screen

- `POST /api/settings` changes any of `card_mode`, `startup_volume`, `max_volume`, `idle_shutdown_minutes`, `startup_sound` (`true`/`false`) and `language` (`de`, `en` or empty for the browser's) in one go: all are validated together (`Settings.Validate`) or none is saved (400; unknown fields too), 409 while the settings file is invalid. They apply at once; lowering the maximum volume lowers the playing volume. The state shows them (`startup_volume`, `startup_sound`, `language`, …). The older `/api/card-mode` and `/api/idle-shutdown` remain.
- The web UI follows `language` (`web/src/i18n/lang.svelte.ts` is reactive); the tab "More" / "Mehr" opens `Settings.svelte`. With `settings_error` in the state it shows the message and how to fix the file, and disables the controls. Buttons and combinations are not editable there.
- The "Software" section (`web/src/Software.svelte`) is on this screen: the running and the previous version, checking, installing and going back (see [Checking for updates](#checking-for-updates) and [Installing from the web UI](#installing-from-the-web-ui)). It isn't disabled by `settings_error`, as an update may be needed to fix that.
- `GET /api/log` downloads the end of the log. The standard logger writes to stderr and to `internal/logbuf`, which keeps the last `-log-bytes` (default 256 KiB) in memory; nothing is written to the box's storage. MPD's own messages aren't in it.

## PIN

- `pin_hash` in `settings.json` (`pbkdf2-sha256$iterations$salt$hash`, `internal/pin`) is the optional PIN; the state only has `pin_set`. A hash in another form makes the file invalid. Removing the line (over SSH, restart) turns the PIN off; this is in `docs/install.md`.
- `internal/web/pin.go`: the wrapper around the mux refuses requests in `protectedPaths` (cards save/register/remove, assign, checking, upload, delete, rescan, settings, card-mode, idle-shutdown, log, pin set/remove, update check, install and rollback, and `command` with `shutdown`) with 403 `{"error":"pin_required"}` unless the cookie `phoniego_unlock` holds `pin.Token(hash)`, an HMAC derived from the stored hash. So browsers stay unlocked over restarts, and a new PIN (new salt) locks all of them, except that the browser that set it gets the new cookie. Add new changing endpoints to `protectedPaths`; `e2e/pin_test.go` lists them. `POST /api/update/dismiss` is left out on purpose: the spec protects only checking, installing and going back, and dismissing only removes a message.
- `GET /api/pin` (`set`, `unlocked`), `POST /api/pin/unlock|lock|set|remove`. After 3 wrong PINs in a row, no PIN (not even the right one) is accepted for 5 s, doubling with each further wrong one up to 5 min (429, `retry_after`). It counts on the box clock, so tests move it with `/dev/clock`.
- Web: `web/src/pin.svelte.ts` replaces `fetch`: a `pin_required` answer opens the PIN sheet (`PinSheet.svelte`) and repeats the request after unlocking. Upload (XHR) and the log download (fetched, then saved) ask first.

## Read-only system

- On a box, the program can write only to `-data`, and to `/run` and `/tmp`, which are in memory. `install.sh` sets this up through `/etc/fstab` (`new_fstab`); it takes effect with the restart. See [The read-only system](../install.md#the-read-only-system).
- A service with systemd sandboxing, such as NetworkManager, has its own view of the mounts. `mount -o remount,rw /` doesn't reach it while it runs.
- `/var/tmp` is a 64 MB tmpfs. The updater gives apt a `TMPDIR` on the system partition, because building an initramfs needs more.

## Updating and going back

- `phoniego update` and `phoniego rollback` are subcommands of the same binary (`cmd/phoniego/main.go` → `internal/update`), run as root over SSH. `/usr/local/bin/phoniego` links to `/opt/phoniego/current/phoniego`.
- Layout of `/opt/phoniego`: `releases/<version>/{phoniego,mpd}`, and the symlinks `current` (what `phoniego.service` runs: `current/phoniego -mpd current/mpd`) and `previous`. Only those two versions are kept. `install.sh` makes this layout; `deploy.sh` replaces the program inside the current version.
- Update: download `SHA256SUMS` and the two files of the release (`phoniego-<tag>_linux_arm64`, `mpd-*_linux_arm64.tar.xz`) into `download/`, verify sizes and checksums (nothing else is touched if this fails), unpack into `releases/<tag>.new`, rename to `releases/<tag>`, optionally run apt (`--os-updates`, before the switch, so a failure changes nothing), then swap the links (`previous` first, then `current`, each by a rename), restart and check that the service is active and `-health-url` answers 200 for `-stable`. If not, the links go back, the service restarts again and the new folder is deleted. The system partition is remounted read-write if `/proc/mounts` says it is read-only, and back afterwards, `/boot/firmware` only while apt runs. The file `made_writable` in the status folder lists what is writable, so that after a killed updater the next run makes it read-only again. If going back to read-only fails, the update still succeeds and says to restart: files that were deleted while a program has them open cause this. PhonieGo itself never remounts.
- The data folder is never touched. Programs must therefore read the files of the version before them (formats carry a `version`); a format change needs a migration that an older version can still read, or a note here.
- Only one update or rollback runs at a time: it holds a lock on `lock` in the status folder (`-status-dir`, default `/run/phoniego-update`, so it is in memory and outlasts a restart of PhonieGo). A second one ends with an error and changes nothing; if the web UI started it (`-request`), it writes that ID to `refused` in the status folder. The lock is a POSIX record lock, which the system drops however the process ends and which can be asked about (`F_GETLK`) without taking it. Don't replace it with `flock`, where a reader would have to take the lock and could make a starting updater fail.
- Next to the lock: `output.log`, everything the last run printed (its error too), and `status.json`, replaced by a rename: `operation` (`update`, `rollback`), `from`, `to` (empty until known), `request` (the web UI's ID of the run, absent over SSH), `phase` (`downloading`, `installing`, `restarting`, `going_back`; empty when done) and `result` (empty while running): `updated` (only after the `-stable` check), `already_running`, `rolled_back`, `no_connection`, `damaged_download`, `start_failed` (the old version runs again) or `failed`.
- Before each restart the updater waits 1 s, so that the running program (which looks every 500 ms) can tell the web pages the phase, and answer the request that started the run.
- Read them with `update.ReadStatus`: it adds `Running` (the lock is held) and turns a run without a result whose lock is free (the updater was killed) into `failed`.
- Tests are in `e2e/update_test.go` and `e2e/updatestatus_test.go`: a fake `systemctl` script starts the program of `current`; the release is a small HTTP server. The flags `-systemctl`, `-health-url`, `-health-wait`, `-stable`, `-apt`, `-mount`, `-proc-mounts` exist for them. Checked on a real box, except for `--os-updates`.

## Checking for updates

- The box is installed, and so updatable, if the program runs from `releases/<version>/` of a folder with a `current` link (`update.Installation`, symlinks resolved). The folder's name is the running version. The state's `update` has `available`, `version`, `previous`, `operation` and `result` (see [Installing from the web UI](#installing-from-the-web-ui)).
- `POST /api/update/check` answers `status` `up_to_date`, `available` (with `version`, `notes_url`), `no_connection` or `failed`; 409 `update_unavailable` outside an installed box. The answer is only the asker's: it isn't in the state, and the box never checks by itself. It runs in the request's goroutine, not the box's, and ends after 15 s.
- It reads the `SHA256SUMS` of the latest release at `-release-url` (default the GitHub releases, `/latest/download` as in the updater); 404 means there is no finished release. Only a newer semantic version (`vX.Y.Z[-pre]`) is offered; a running version that isn't one is offered any.
- Tests are in `e2e/check_test.go`, with a program copied into a program folder; the browser test is `web/tests/software.spec.ts`.

## Installing from the web UI

- `POST /api/update/install` (`version`) starts `phoniego update -version` outside the service and returns once the updater has recorded its own run (by `-request`; a run over SSH that got in first means 409 `update_running`): 409 `update_unavailable`, `update_running` or `upload_running`, 400 `invalid_version` (not a release tag, or older than the running one), 500 `failed` if no updater appears within 10 s; it is then cancelled, before uploads are allowed again. `POST /api/update/dismiss` removes the result for everyone.
- `update.Manager` (`internal/update/manager.go`) does this. The updater is started through the `update.Starter` interface; `update.SystemdRun` runs `systemd-run` (flag `-systemd-run`, tests replace it with a script that starts a detached process), because restarting the service ends all its processes. The unit has a name of its own, and cancelling is `systemctl stop` of it (flag `-systemctl`, for tests). It passes `-dir`, `-status-dir` and, with `-release-url`, `-url`. Going back is `POST /api/update/rollback` (`Manager.Rollback`): the same, with 409 `no_previous_version` if there is none.
- The manager looks at the status folder every 500 ms, so runs over SSH show up too, and reads `previous` again whenever nothing runs. It tells the box only about changes (`Box.SetUpdateProgress`). In the state, `operation` is the running `update.Status` (`operation`, `from`, `to`, `phase`) and `result` the last ended one (`result`), each `null` if there is none. `Box.Updating` says whether a run is going on: the state has one, or the lock is held (`Manager.Running`), which the state may not show for up to 500 ms.
- Dismissing writes the run's ID (the status file's modification time) to `dismissed` in the status folder. The status file is only ever written by the updater.
- `GET /api/log` appends the last 256 KiB of the updater's `output.log`.
- Web: `UpdateNote.svelte` shows phase and result on every screen; a lost connection reads as the restart only if the last known phase is `restarting` or `going_back`. `box.svelte.ts` reloads the page once the version changed and the run is over. A version from before updating pushes no `update`: the page keeps the last one and reloads only after 10 s of unbroken connection, longer than the updater's check.
- Tests are in `e2e/install_web_test.go`, `e2e/rollback_web_test.go` and `web/tests/install.spec.ts` (and `restart.spec.ts`, with a server in front of the box for older versions and lost connections). Checked on a real box with releases from a local server; the download from GitHub is still open (#55).

## Updates, uploads and idle shutdown

- Whichever of an upload and an update from the web UI starts second is refused. Both decide and claim in one event on the box's goroutine: `Box.UploadStarted` and `Box.ClaimUpdate`. The latter is `Manager.Claim`, asked in `Manager.start`, so it covers going back too (409 `upload_running`). It holds until the run is recorded; from then on the updater's lock keeps uploads out.
- An update over SSH is never refused because of an upload; uploads started during it are refused.
- A killed or failed updater holds no lock, so both work again (once the state shows the end, within 500 ms).
- The box doesn't shut down for idleness during an update, and the idle time restarts when it ends (`Box.SetUpdateProgress`). Shutting down by card, button or web UI works as always.
- The web UI disables uploading while the state has a running operation: the box's refusal of an upload that is still being sent may reach a browser only as a lost connection.
- Tests are in `e2e/updateapart_test.go`.

## Wi-Fi

- `hw.Wifi` is the radio, next to the reader and buttons. Its calls may be slow, so they never run on the box's goroutine: `Box.watchWifi` reads `Status` in its own goroutine and reports with `Do`. It reads again when `Changes()` fires or `Box.WifiRefresh` is called. `Box.WifiKnown` and `Box.WifiForget` also wait for the radio only, so call them outside `Do`.
- `state.wifi` has `manageable`, `connection` (`connected` or `none`) and `network`. It never has a password, and the interface gives none out (`KnownWifi` has a name and `in_use`).
- `GET /api/wifi/known` and `POST /api/wifi/forget` (`name`) need the PIN. Without a radio they answer 501 `wifi_unmanageable`. Only a simulated reader gets the simulated radio; a box gets the real one (`hw.NMWifi`) with `PHONIEGO_WIFI=networkmanager` in the environment (not a flag, so a rolled-back program still starts), else none.
- `GET /api/wifi/nearby` lists the networks in range (`name`, `signal` 0-100, `security`, `secured`, `supported`): each name once with its strongest signal, strongest first. Only `open`, `wpa2` and `wpa3` are `supported`. `POST /api/wifi/save` (`name`, `password`) stores a login without trying it and answers `{"tried":false}`; an empty password means an open network. It replaces the password of a known network of the same name and never touches the current connection. 400 with `error` `name_required`, `name_too_long` (over 32 bytes), `password_too_short` (1 to 7), `password_too_long` (over 63), `password_required` (a nearby network that is secured) or `unsupported_network`. Both need the PIN. The radio's `Save` is the only thing that stores a password, and nothing gives one out.
- The simulated radio keeps its known networks in `wifi-simulated.json` in the data folder (so they survive a restart; a real radio uses its own storage). `GET /dev/wifi` returns them as `name=password` for tests, which is the only way to see a password.
- `POST /dev/wifi` sets the simulated radio: `known` (`name` or `name=password`, separated by commas), `nearby` (`name` or `name|signal|security`; a name may repeat), `drop` (`true`/`false`) and `busy` (calls wait until `false`). The box is connected to the first known network that is nearby, unless dropped.
- The hotspot rules are in `internal/box/hotspot.go`, run on the box's tick and use the box's clock. `Wifi` also has `Connect` (look for a known Wi-Fi and join it), `OpenHotspot` and `CloseHotspot`; `Status` reports `hotspot` with the number of devices. The box starts its own attempts to connect (every minute before the hotspot, every 3 minutes when it is off, can't open or has closed for lack of devices) and never searches while the hotspot is open: `GET /api/wifi/nearby` then gives what the search before opening found. The hotspot is on and has its password in `hotspot.json` in the data folder (`version`, `enabled`, `password`), read at the start and when the connection is lost; without a password it never opens.
- The simulated radio: `POST /dev/wifi` also takes `manual` (it joins a known network only when the box calls `Connect`, like NetworkManager after giving up) and `devices` (in the hotspot). `GET /dev/wifi/radio` shows what it was asked to do (`attempts`, `opens`, `unprotected`, `searches_while_hotspot`, the hotspot's `name` and `password`). The tests are in `e2e/hotspot_test.go`.
- `POST /api/wifi/hotspot` (`enabled` `true`/`false` and/or `password`, 8 to 63 bytes: 400 `password_too_short`/`password_too_long`; 409 `hotspot_file` if the file exists but can't be read, so it isn't overwritten) is PIN-protected. `Box.HotspotChange` writes `hotspot.json` atomically with mode 0600 (`store.WriteFileAtomicPerm`), then changes `wifi.conf` (`wifiRules`) on the event goroutine; the tick does the rest: it closes an open hotspot that can no longer open, restarts one whose password changed (`openPassword`), and `openNow` opens a hotspot just turned on without waiting for the 1 or 5 minutes. The state's `wifi.hotspot` has `enabled` and `password_set`, never the password.
- `POST /api/wifi/join` (`name`, `password`; PIN-protected, same checks as `save`) works only while the hotspot is open (409 `not_in_hotspot`, 409 `busy`). `Box.WifiJoin` answers `{network, address}` (`<host name>.local`) and its goroutine waits 1 s (real time, so the answer arrives), closes the hotspot, calls `Wifi.Join(ctx, ...)` (stores the login only on success; failures are `*hw.JoinError` with `wrong_password`, `not_found`, `no_address`, `other`) and opens the hotspot again on failure. `wifi.busy` blocks the other rules meanwhile; the tick (`checkJoin`) cancels the context after 45 s of the box's clock. `state.wifi.join` (`network`, `status` `trying`/`failed`/`joined`, `error`) is in memory, public, and kept until the next attempt or `POST /api/wifi/join/dismiss` (PIN-protected). The simulated radio takes `join` in `POST /dev/wifi`: a kind of failure, `hang` (until cancelled) or empty. Tests: `e2e/join_test.go`.
- Web: `Wifi.svelte` in Settings. A locked browser doesn't ask for the list, because the PIN sheet would open by itself.
- Tests are in `e2e/wifi_test.go` and `web/tests/wifi.spec.ts`.
- The real radio is `internal/hw/nm.go`, the only code that knows NetworkManager. It writes logins as keyfiles (`<uuid>.nmconnection`, mode 0600) in `<data>/network`, which `install.sh` sets as NetworkManager's `[keyfile] path`, and runs `nmcli connection reload`. A network name that isn't plain ASCII, or has `;` or `\`, is written as a list of bytes (`formatSSID`), because NetworkManager would read some of them differently. A password never appears in the arguments of a program. Everything else (status, search, connecting, `connection delete`) goes through `nmcli`; if NetworkManager isn't running, calls fail and the box carries on. `POST /dev/wifi hotspot=unsupported` makes the simulated radio unable to open a hotspot (`available` false, Settings hides the controls, the rules never open). `e2e/nm_test.go` runs the real radio against a fake `nmcli` on the `PATH`.
- `install.sh` moves Wi-Fi logins in `move_wifi_logins` (tests source it with `PHONIEGO_LIB=1`), and removes `phoniego-wifi.timer` and its service from boxes installed earlier.
- The real hotspot: `OpenHotspot` writes a login of its own (`phoniego-hotspot.nmconnection`, `mode=ap`, `band=bg`, WPA2/CCMP, `ipv4.method=shared` with `10.42.0.1/24`, `autoconnect=false`, so only PhonieGo opens it) in `<data>/network`, reloads and runs `nmcli connection up`; `CloseHotspot` takes it down and deletes the file. It isn't a known network (`logins` skips access points). NetworkManager doesn't report phones joining or leaving, so `Status` counts them with `iw dev <if> station dump` (one is assumed if `iw` fails: it stays open rather than closing under a phone), and a goroutine in `NMWifi` reports a change every 5 s while the hotspot is up.
- `NMWifi.Join` searches, stores the login (the same keyfile as `Save`, `dhcp-timeout=20`, so an attempt waits at most 20 s for an address), runs `nmcli -w 40 connection up`, and on failure puts the old login back or deletes the new one. Failures come from nmcli's message: "could not be found" (`ssid-not-found`) is `not_found`, "IP configuration could not be reserved" (`ip-config-unavailable`) is `no_address`; anything else is `wrong_password` only if `journalctl -u wpa_supplicant --since @<start>` has `reason=WRONG_KEY`, else `other`. `no-secrets` alone isn't a wrong password. `e2e/nm_hotspot_test.go` runs this against a fake `nmcli`, `iw` and `journalctl` that keep state.
- `install.sh` makes `/data/hotspot.json` with a random password (`keep_hotspot`; an existing password and `enabled` stay), prints name, password and address at its end and warns without a Wi-Fi country (`check_wifi_country`).
