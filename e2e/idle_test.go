package e2e

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// notPoweredOff fails if the box has asked for power-off. The state is read
// after a command, which the box handles after any earlier idle check.
func notPoweredOff(t *testing.T, b *box, data string) {
	t.Helper()
	ev := b.events()
	if s := next(t, ev); s.PowerOff || s.ShuttingDown {
		t.Fatalf("the box shut down: %+v", s)
	}
}

func idleBox(t *testing.T, extra string) (*box, string, <-chan state) {
	t.Helper()
	data, music := setup(t)
	writeCards(t, data, storyCard)
	if extra != "" {
		extra = "," + extra
	}
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false`+extra+`}`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	return b, data, ev
}

func TestBoxShutsDownAfter30MinutesIdleByDefault(t *testing.T) {
	b, data, ev := idleBox(t, "")
	advance(b, "29m")
	notPoweredOff(t, b, data)
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestPlaybackPreventsShutdownAndIdleTimeStartsWhenItStops(t *testing.T) {
	b, _, ev := idleBox(t, "")
	playing(t, b, ev)
	advance(b, "2h")
	advance(b, "2h")
	notPoweredOff(t, b, "")
	b.post("/api/command", "name", "play_pause") // pause: idle time starts now
	waitFor(t, ev, "pause", func(s state) bool { return s.Playback == "pause" })
	advance(b, "29m")
	notPoweredOff(t, b, "")
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestCardButtonAndAPIActionsRestartTheIdleTime(t *testing.T) {
	buttons := `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`
	var data string
	for name, act := range map[string]func(b *box, ev <-chan state){
		"card": func(b *box, ev <-chan state) {
			b.post("/dev/place", "id", "FFFF")
			waitFor(t, ev, "the unknown card", func(s state) bool { return s.UnknownCard == "FFFF" })
			b.post("/dev/lift", "id", "FFFF")
			// The error sound of the unknown card is playback, too: let it end.
			for i := 0; i < 100 && mpdStatus(t, data)["state"] == "play"; i++ {
				time.Sleep(50 * time.Millisecond)
			}
		},
		"button": func(b *box, _ <-chan state) { tapButton(b, "vol") },
		"api":    func(b *box, _ <-chan state) { b.post("/api/volume", "value", "20") },
	} {
		t.Run(name, func(t *testing.T) {
			b, d, ev := idleBox(t, buttons)
			data = d
			advance(b, "20m")
			act(b, ev)
			advance(b, "20m")
			notPoweredOff(t, b, "")
			advance(b, "10m")
			waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
		})
	}
}

func TestACardOnTheReaderIsNotUse(t *testing.T) {
	b, _, ev := idleBox(t, "")
	b.post("/dev/place", "id", "FFFF") // unknown: plays the error sound only
	advance(b, "30m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestAnOpenWebPageIsNotUse(t *testing.T) {
	b, _, ev := idleBox(t, "")
	b.events() // a second page, also open
	advance(b, "30m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestIdleTimeCanBeChangedWithoutARestart(t *testing.T) {
	b, data, ev := idleBox(t, "")
	b.post("/api/idle-shutdown", "value", "5")
	advance(b, "4m")
	notPoweredOff(t, b, data)
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
	if raw, _ := os.ReadFile(filepath.Join(data, "settings.json")); !strings.Contains(string(raw), `"idle_shutdown_minutes": 5`) {
		t.Fatalf("not saved: %s", raw)
	}
}

func TestIdleShutdownCanBeTurnedOff(t *testing.T) {
	b, _, ev := idleBox(t, `"idle_shutdown_minutes":10`)
	b.post("/api/idle-shutdown", "value", "0")
	advance(b, "24h")
	notPoweredOff(t, b, "")
	// Turning it on again counts from the change.
	b.post("/api/idle-shutdown", "value", "10")
	advance(b, "10m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestIdleTimeFromTheSettingsFile(t *testing.T) {
	b, data, ev := idleBox(t, `"idle_shutdown_minutes":3`)
	advance(b, "2m")
	notPoweredOff(t, b, data)
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestInvalidIdleTimeIsRefused(t *testing.T) {
	b, _, _ := idleBox(t, "")
	for _, v := range []string{"-1", "abc", ""} {
		resp, err := http.PostForm(b.base+"/api/idle-shutdown", url.Values{"value": {v}})
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("value %q: %s", v, resp.Status)
		}
	}
	advance(b, "30m") // still the default
	waitFor(t, b.events(), "power off", func(s state) bool { return s.PowerOff })
}

func TestNegativeIdleTimeInTheSettingsFileIsRefused(t *testing.T) {
	b, _, ev := idleBox(t, `"idle_shutdown_minutes":-5`)
	_ = b
	s := waitFor(t, ev, "settings error", func(s state) bool { return true })
	if !strings.Contains(s.SettingsError, "idle_shutdown_minutes") {
		t.Fatalf("settings error: %q", s.SettingsError)
	}
}
