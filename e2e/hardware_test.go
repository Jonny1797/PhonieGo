package e2e

import (
	"io"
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

// The startup time counts from the moment the sound card has processed
// samples, not from MPD accepting the play command.
func TestLogSaysWhenTheStartupSoundReallyPlays(t *testing.T) {
	data, music := setup(t)
	os.Remove(filepath.Join(data, "settings.json")) // defaults: sound on
	root := t.TempDir()
	for _, dir := range []string{"proc/asound/card3/pcm0p/sub0", "dev/snd"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("card3", filepath.Join(root, "proc/asound/Fake")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "dev/snd/pcmC3D0p"), "", 0o644)
	status := filepath.Join(root, "proc/asound/card3/pcm0p/sub0/status")
	writeFile(t, status, "state: RUNNING\nhw_ptr      : 0\nappl_ptr    : 4096\n", 0o644)

	b := start(t, data, music, "-sound-card", "Fake", "-sound-root", root)
	line := regexp.MustCompile(`startup sound playing \d+\.\d\d s after kernel start \(program \d+\.\d\d, MPD \d+\.\d\d, sound card \d+\.\d\d\)`)
	log := func() string {
		resp, err := http.Get(b.base + "/api/log")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		text, _ := io.ReadAll(resp.Body)
		return string(text)
	}
	time.Sleep(time.Second)
	if text := log(); strings.Contains(text, "startup sound playing") {
		t.Fatalf("no sample was played yet:\n%s", text)
	}
	writeFile(t, status, "state: RUNNING\nhw_ptr      : 480\nappl_ptr    : 4096\n", 0o644)
	for end := time.Now().Add(5 * time.Second); !line.MatchString(log()); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the log lacks the startup time:\n%s", log())
		}
	}
}
