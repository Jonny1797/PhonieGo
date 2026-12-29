package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSettings(t *testing.T, data, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(data, "settings.json"), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStartupSoundPlaysAtStartupVolume(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":true}`)
	ev := start(t, data, music).events()

	s := waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	if s.Playback != "play" || s.Volume != 20 || s.Song == nil || !strings.HasSuffix(s.Song.File, "startup.flac") {
		t.Fatalf("unexpected state %+v (song %+v)", s, s.Song)
	}
	waitFor(t, ev, "the end of the startup", func(s state) bool { return !s.Starting })
}

func TestStartupSoundCanBeTurnedOff(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":false}`)
	ev := start(t, data, music).events()
	s := waitFor(t, ev, "startup volume", func(s state) bool { return s.Volume == 20 })
	if s.Starting || s.Playback != "stop" {
		t.Fatalf("nothing should play: %+v", s)
	}
}

func TestBoxStartsAtStartupVolumeNotTheLastOne(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":false}`)
	b := start(t, data, music)
	b.post("/api/volume", "value", "45")
	waitFor(t, b.events(), "volume 45", func(s state) bool { return s.Volume == 45 })
	b.stop()

	b = start(t, data, music)
	// The first state may still show MPD's volume from before the box set it.
	waitFor(t, b.events(), "startup volume 20", func(s state) bool { return s.Volume == 20 })
}

func TestNoVolumeRequestGetsAboveMaximum(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":false}`)
	b := start(t, data, music)
	ev := b.events()
	b.post("/api/volume", "value", "100")
	waitFor(t, ev, "volume at the maximum", func(s state) bool { return s.Volume == 50 })
	b.post("/api/volume", "value", "51")
	b.post("/api/volume", "value", "30")
	s := waitFor(t, ev, "volume 30", func(s state) bool { return s.Volume == 30 })
	if s.Volume > 50 {
		t.Fatalf("volume above the maximum: %+v", s)
	}
}

func TestStartupVolumeAboveMaximumIsInvalid(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":60,"max_volume":50,"startup_sound":false}`)
	s := next(t, start(t, data, music).events())
	if s.SettingsError == "" {
		t.Fatalf("settings error expected: %+v", s)
	}
}

func TestCardOnReaderAtPowerOnPlaysAfterStartupSound(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	os.Remove(filepath.Join(data, "settings.json")) // defaults: sound on
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1") // the card lies on the reader while the sound plays

	var sawSound bool
	s := waitFor(t, ev, "the story", func(s state) bool {
		if s.Starting {
			sawSound = true
			if s.Card != "" {
				t.Fatalf("the card must wait for the startup sound: %+v", s)
			}
		}
		return s.Card == "04A1" && s.Playback == "play"
	})
	if !sawSound || s.Starting || s.Song == nil || s.Song.File != "Story/01.flac" {
		t.Fatalf("sawSound=%v state %+v", sawSound, s)
	}
}

func TestPauseDuringStartupSoundDoesNotDelayTheCard(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":true}`)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	t0 := time.Now()
	b.post("/dev/place", "id", "04A1")
	command(b, "play_pause")
	waitFor(t, ev, "the story", func(s state) bool {
		return s.Playback == "play" && s.Song != nil && s.Song.File == "Story/01.flac"
	})
	// The startup sound lasts about a second; the startup's timeout is 10 s.
	if d := time.Since(t0); d > 5*time.Second {
		t.Fatalf("the story started %v after the card was placed", d)
	}
}

func TestPlayAfterStartupDoesNotRepeatTheStartupSound(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":true}`)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	waitFor(t, ev, "the end of the startup", func(s state) bool { return !s.Starting })
	command(b, "play_pause")
	if st := mpdStatus(t, data); st["state"] != "stop" || st["playlistlength"] != "0" {
		t.Fatalf("nothing should be left to play, got %v", st)
	}
}

func TestWaitingCardDoesNotPlayAfterShutdown(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":true}`)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	// Paused, it doesn't end before the box has seen the card, however busy
	// the machine is.
	mpdStatus(t, data, "pause 1")
	b.post("/dev/place", "id", "04A1")
	s := waitFor(t, ev, "the card on the reader", func(s state) bool { return s.CardOnReader == "04A1" })
	if !s.Starting {
		t.Fatalf("the card should wait for the startup sound: %+v", s)
	}
	command(b, "shutdown")
	waitFor(t, ev, "the power-off request", func(s state) bool { return s.PowerOff })
	if st := mpdStatus(t, data); st["state"] != "stop" {
		t.Fatalf("music plays after the shutdown: %v", st)
	}
}

func TestInvalidSettingsUseLastWorkingCopy(t *testing.T) {
	data, music := setup(t)
	good := `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":false}`
	writeSettings(t, data, good)
	b := start(t, data, music)
	if s := next(t, b.events()); s.SettingsError != "" {
		t.Fatalf("unexpected error %q", s.SettingsError)
	}
	b.stop()

	bad := `{"version":1,"startup_volume":25, oops`
	writeSettings(t, data, bad)
	b = start(t, data, music)
	s := waitFor(t, b.events(), "startup volume", func(s state) bool { return s.Volume == 20 })
	if s.SettingsError == "" {
		t.Fatalf("the error should be in the state: %+v", s)
	}
	if got, _ := os.ReadFile(filepath.Join(data, "settings.json")); string(got) != bad {
		t.Fatalf("the edited file must be kept, got %q", got)
	}
}

func TestSettingsWithTextAfterTheEndAreInvalid(t *testing.T) {
	data, music := setup(t)
	// A "}" too early: the startup volume would be dropped without a word.
	writeSettings(t, data, `{"version":1,"startup_sound":false}, "startup_volume":10}`)
	s := next(t, start(t, data, music).events())
	if s.SettingsError == "" {
		t.Fatalf("the error should be in the state: %+v", s)
	}
}

func TestInvalidSettingsWithoutLastWorkingCopyUseDefaults(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `not json`)
	s := waitFor(t, start(t, data, music).events(), "default volume", func(s state) bool { return s.Volume == 30 })
	if s.SettingsError == "" {
		t.Fatalf("the error should be in the state: %+v", s)
	}
}

func TestWithoutSettingsFileDefaultsApply(t *testing.T) {
	data, music := setup(t)
	os.Remove(filepath.Join(data, "settings.json"))
	ev := start(t, data, music).events()
	s := waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	if s.Volume != 30 || s.SettingsError != "" {
		t.Fatalf("unexpected state %+v", s)
	}
}
