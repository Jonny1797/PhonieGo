package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestShutdownRunsThePowerOffCommand(t *testing.T) {
	data, music := setup(t)
	off := filepath.Join(t.TempDir(), "off")
	script := off + ".sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+off+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := start(t, data, music, "-power-off", script)
	ev := b.events()
	next(t, ev)
	if _, err := os.Stat(off); err == nil {
		t.Fatal("powered off without a shutdown")
	}
	b.post("/api/command", "name", "shutdown")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
	if _, err := os.Stat(off); err != nil {
		t.Fatalf("the power-off command didn't run: %v", err)
	}
}

// A box whose reader or sound card is broken can still be looked into.
func TestWebServerAnswersWithoutReaderAndSoundCard(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music, "-spi", filepath.Join(data, "no-reader"), "-sound-card", "NoSuchCard")
	began := time.Now()
	next(t, b.events())
	if d := time.Since(began); d > 5*time.Second {
		t.Fatalf("the first state took %s", d)
	}
	resp, err := http.Get(b.base + "/dev")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("the developer page must not exist on a real box: %s", resp.Status)
	}
}

// MPD drops connections that are quiet for a minute unless told otherwise.
func TestCardPlaysAfterAQuietMinute(t *testing.T) {
	t.Parallel()
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	time.Sleep(65 * time.Second)
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing Story", func(s state) bool { return s.Playback == "play" })
}

// fakeSoundCard makes the /proc and /dev of a sound card called Fake in a
// folder of its own. played sets how many samples the card has processed.
func fakeSoundCard(t *testing.T) (root string, played func(samples string)) {
	t.Helper()
	root = t.TempDir()
	for _, dir := range []string{"proc/asound/card3/pcm0p/sub0", "dev/snd"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("card3", filepath.Join(root, "proc/asound/Fake")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "dev/snd/pcmC3D0p"), "", 0o644)
	played = func(samples string) {
		writeFile(t, filepath.Join(root, "proc/asound/card3/pcm0p/sub0/status"),
			"state: RUNNING\nhw_ptr      : "+samples+"\nappl_ptr    : 4096\n", 0o644)
	}
	played("0")
	return root, played
}

// eventually waits until ok returns true.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// The startup time counts from the moment the sound card has processed
// samples, not from MPD accepting the play command.
func TestLogSaysWhenTheStartupSoundReallyPlays(t *testing.T) {
	data, music := setup(t)
	os.Remove(filepath.Join(data, "settings.json")) // defaults: sound on
	root, played := fakeSoundCard(t)
	b := start(t, data, music, "-sound-card", "Fake", "-sound-root", root)
	log := func() string { _, text := logOf(t, b); return text }
	time.Sleep(time.Second)
	if text := log(); strings.Contains(text, "startup sound playing") {
		t.Fatalf("no sample was played yet:\n%s", text)
	}
	played("480")
	line := regexp.MustCompile(`startup sound playing \d+\.\d\d s after kernel start \(program \d+\.\d\d, MPD \d+\.\d\d, sound card \d+\.\d\d\)`)
	eventually(t, "the startup time in the log", func() bool { return line.MatchString(log()) })
}

// Scanning the library and starting the rest of the system would delay the
// startup sound.
func TestTheScanAndTheRestOfTheSystemWaitForTheStartupSound(t *testing.T) {
	for name, soundOn := range map[string]bool{"sound on": true, "sound off": false} {
		t.Run(name, func(t *testing.T) {
			data, music := setup(t) // sound off
			// Without a database, on its very first start, MPD scans by itself.
			first := start(t, data, music)
			folders := func(b *box) (n int) {
				var list []any
				b.getJSON("/api/library/folders", &list)
				return len(list)
			}
			eventually(t, "the first scan", func() bool {
				_, err := os.Stat(filepath.Join(data, "mpd/database"))
				return err == nil && folders(first) == 2
			})
			first.stop()
			makeMusic(t, music, "New/01.flac")
			if soundOn {
				os.Remove(filepath.Join(data, "settings.json"))
			}
			root, played := fakeSoundCard(t)
			started := filepath.Join(t.TempDir(), "started")
			t.Setenv("PHONIEGO_STARTED_FILE", started)
			b := start(t, data, music, "-sound-card", "Fake", "-sound-root", root)
			scanned := func() bool { return folders(b) == 3 }
			told := func() bool { _, err := os.Stat(started); return err == nil }
			next(t, b.events())
			if soundOn {
				time.Sleep(time.Second)
				if scanned() || told() {
					t.Fatalf("before the startup sound: scanned %v, system told %v", scanned(), told())
				}
				played("480")
			}
			eventually(t, "the scan", scanned)
			eventually(t, "the word to the system", told)
		})
	}
}
