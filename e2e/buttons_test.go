package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func press(b *box, name string)   { b.post("/dev/press", "name", name) }
func release(b *box, name string) { b.post("/dev/release", "name", name) }

func tapButton(b *box, name string) { press(b, name); release(b, name) }

func buttonSettings(t *testing.T, data, extra string) {
	t.Helper()
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,`+extra+`}`)
}

// playing starts the Story card and waits until it plays.
func playing(t *testing.T, b *box, ev <-chan state) state {
	t.Helper()
	b.post("/dev/place", "id", "04A1")
	return waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
}

const padButtons = `"buttons":[
  {"name":"a","pin":5,"short":"volume_up"},
  {"name":"b","pin":6,"short":"volume_down"},
  {"name":"pp","pin":13,"short":"play_pause","long":"volume_down"},
  {"name":"off","pin":16,"short":"shutdown"}],
 "combinations":[{"buttons":["a","b"],"short":"play_pause","long":"next"}]`

// A button that isn't part of a combination and has no long-press command acts
// at once.
func TestButtonRunsItsCommand(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	buttonSettings(t, data, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	press(b, "vol")
	waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
	release(b, "vol")
}

func TestShortAndLongPress(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	buttonSettings(t, data, padButtons)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	playing(t, b, ev)

	// Short: acts on release, not before.
	press(b, "pp")
	if s := mpdStatus(t, data); s["state"] != "play" {
		t.Fatalf("a button with a long press acted on press: %v", s)
	}
	release(b, "pp")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })

	// Long: acts when the time is up, and the release does nothing more.
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing again", func(s state) bool { return s.Playback == "play" })
	press(b, "pp")
	advance(b, "900ms")
	if s := mpdStatus(t, data); s["volume"] != "30" {
		t.Fatalf("long press ran after 900 ms: %v", s)
	}
	advance(b, "200ms")
	waitFor(t, ev, "volume 25", func(s state) bool { return s.Volume == 25 })
	release(b, "pp")
	if s := mpdStatus(t, data); s["state"] != "play" || s["volume"] != "25" {
		t.Fatalf("release after a long press ran the short command: %v", s)
	}
}

func TestLongPressTimeIsConfigurable(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"long_press_ms":300,"buttons":[{"name":"x","pin":5,"short":"volume_up","long":"volume_down"}]`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	press(b, "x")
	advance(b, "250ms")
	advance(b, "100ms")
	waitFor(t, ev, "volume 25", func(s state) bool { return s.Volume == 25 })
	release(b, "x")
}

func TestCombinationRunsOnlyItsOwnCommand(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	buttonSettings(t, data, padButtons)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	playing(t, b, ev)

	press(b, "a")
	press(b, "b")
	release(b, "a") // the first one lets go early
	release(b, "b")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	if s := mpdStatus(t, data); s["volume"] != "30" {
		t.Fatalf("the combination also ran a single button: %v", s)
	}

	// A single press of a member acts on release.
	press(b, "a")
	if s := mpdStatus(t, data); s["volume"] != "30" {
		t.Fatalf("a button in a combination acted on press: %v", s)
	}
	release(b, "a")
	waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
}

func TestCombinationLongPress(t *testing.T) {
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	writeCards(t, data, storyCard)
	buttonSettings(t, data, padButtons)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	first := playing(t, b, ev)
	press(b, "a")
	press(b, "b")
	advance(b, "1100ms")
	waitFor(t, ev, "next song", func(s state) bool { return s.Song != nil && s.Song.File != first.Song.File })
	release(b, "a")
	release(b, "b")
	if s := mpdStatus(t, data); s["state"] != "play" || s["volume"] != "30" {
		t.Fatalf("releasing a long combination ran more: %v", s)
	}
}

func TestUndefinedCombinationDoesNothing(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"buttons":[
	  {"name":"a","pin":5,"short":"volume_up"},{"name":"b","pin":6,"short":"volume_down"},{"name":"c","pin":13,"short":"volume_up"},{"name":"d","pin":16}],
	  "combinations":[{"buttons":["a","b"],"short":"play_pause"},{"buttons":["c","d"],"short":"play_pause"}]`)
	b := start(t, data, music)
	next(t, b.events())
	press(b, "a")
	press(b, "c")
	release(b, "a")
	release(b, "c")
	if s := mpdStatus(t, data); s["volume"] != "30" {
		t.Fatalf("an undefined combination ran commands: %v", s)
	}
}

func TestVolumeButtonRepeatsWhileHeld(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	press(b, "vol")
	waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
	advance(b, "400ms")
	if s := mpdStatus(t, data); s["volume"] != "35" {
		t.Fatalf("repeated before the delay: %v", s)
	}
	advance(b, "1s")
	waitFor(t, ev, "repeats", func(s state) bool { return s.Volume >= 50 })
	release(b, "vol")
	held := mpdStatus(t, data)["volume"]
	advance(b, "2s")
	if got := mpdStatus(t, data); got["volume"] != held {
		t.Fatalf("volume kept changing after the release: %s, then %s", held, got["volume"])
	}
}

func TestRepeatStopsAtTheMaximumVolume(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	press(b, "vol")
	advance(b, "30s")
	waitFor(t, ev, "maximum", func(s state) bool { return s.Volume == 80 })
	release(b, "vol")
}

func TestButtonCanShutDown(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, padButtons)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	press(b, "off")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestUnknownButtonIsIgnored(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	tapButton(b, "nothing")
	b.post("/dev/clock", "advance", "1s")
}

func TestButtonsCannotUseThePinsOfTheHatOrReader(t *testing.T) {
	for pin, what := range map[string]string{"25": "reset", "9": "SPI", "18": "HAT", "8": "amplifier", "7": "chip select"} {
		t.Run(pin, func(t *testing.T) {
			data, music := setup(t)
			buttonSettings(t, data, `"buttons":[{"name":"x","pin":`+pin+`,"short":"volume_up"}]`)
			b := start(t, data, music)
			s := next(t, b.events())
			if !strings.Contains(s.SettingsError, "GPIO "+pin) || !strings.Contains(s.SettingsError, what) {
				t.Fatalf("the error should name the pin and what uses it: %q", s.SettingsError)
			}
			// The button doesn't work, and the invalid file is kept.
			tapButton(b, "x")
			if s := mpdStatus(t, data); s["volume"] != "30" {
				t.Fatalf("a refused button worked: %v", s)
			}
		})
	}
}

func TestUsedPinsFlagReplacesTheTestedBoxPins(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"buttons":[{"name":"x","pin":25,"short":"volume_up"},{"name":"y","pin":24,"short":"volume_up"}]`)
	b := start(t, data, music, "-used-pins", "24=the reader's reset")
	s := next(t, b.events())
	if !strings.Contains(s.SettingsError, "GPIO 24") || strings.Contains(s.SettingsError, "GPIO 25") {
		t.Fatalf("want an error for pin 24 only: %q", s.SettingsError)
	}
}

func TestInvalidButtonSettingsAreRefused(t *testing.T) {
	for name, extra := range map[string]string{
		"unknown command":  `"buttons":[{"name":"x","pin":5,"short":"explode"}]`,
		"same pin twice":   `"buttons":[{"name":"x","pin":5},{"name":"y","pin":5}]`,
		"same name twice":  `"buttons":[{"name":"x","pin":5},{"name":"x","pin":6}]`,
		"unknown in combo": `"buttons":[{"name":"x","pin":5}],"combinations":[{"buttons":["x","y"],"short":"play_pause"}]`,
		"single combo":     `"buttons":[{"name":"x","pin":5}],"combinations":[{"buttons":["x"],"short":"play_pause"}]`,
		"no such pin":      `"buttons":[{"name":"x","pin":40}]`,
		"short long press": `"long_press_ms":10`,
	} {
		t.Run(name, func(t *testing.T) {
			data, music := setup(t)
			buttonSettings(t, data, extra)
			b := start(t, data, music)
			if s := next(t, b.events()); s.SettingsError == "" {
				t.Fatal("no settings error")
			}
		})
	}
}

func TestSettingsWithButtonsKeepThemWhenSaved(t *testing.T) {
	data, music := setup(t)
	buttonSettings(t, data, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	b := start(t, data, music)
	next(t, b.events())
	b.post("/api/card-mode", "value", "tap")
	got, _ := os.ReadFile(filepath.Join(data, "settings.json"))
	if !strings.Contains(string(got), `"vol"`) {
		t.Fatalf("saving settings lost the buttons: %s", got)
	}
}
