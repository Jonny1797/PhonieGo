package e2e

import (
	"net/http"
	"os"
	"path/filepath"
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
