package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type radioLog struct {
	Attempts             int    `json:"attempts"`
	Opens                int    `json:"opens"`
	Unprotected          int    `json:"unprotected"`
	SearchesWhileHotspot int    `json:"searches_while_hotspot"`
	Hotspot              bool   `json:"hotspot"`
	Name                 string `json:"name"`
	Password             string `json:"password"`
}

func radio(t *testing.T, b *box) radioLog {
	t.Helper()
	resp, err := http.Get(b.base + "/dev/wifi/radio")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r radioLog
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	return r
}

// radioEventually waits until the radio log satisfies the condition.
func radioEventually(t *testing.T, b *box, what string, ok func(radioLog) bool) radioLog {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if r := radio(t, b); ok(r) {
			return r
		}
	}
	t.Fatalf("timed out waiting for %s: %+v", what, radio(t, b))
	return radioLog{}
}

// quiet gives the box time to do something it shouldn't, as it checks the
// clock ten times a second.
func quiet() { time.Sleep(400 * time.Millisecond) }

func writeHotspot(t *testing.T, data, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(data, "hotspot.json"), []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
}

const hotspotOn = `{"version":1,"enabled":true,"password":"Sunny-Meadow-42"}`

func isHotspot(s state) bool { return s.Wifi.Connection == "hotspot" }

// hotspotBox starts a box without a known Wi-Fi and a hotspot password.
func hotspotBox(t *testing.T, file string, idle ...bool) (*box, string, <-chan state) {
	t.Helper()
	data, music := setup(t)
	writeCards(t, data, storyCard)
	if len(idle) == 0 { // the tests move the clock by hours
		writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"idle_shutdown_minutes":0}`)
	}
	if file != "" {
		writeHotspot(t, data, file)
	}
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	return b, data, ev
}

func TestHotspotOpensAMinuteAfterStartWithTheNameOfTheBox(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	advance(b, "59s")
	quiet()
	if r := radio(t, b); r.Opens != 0 {
		t.Fatalf("opened too early: %+v", r)
	}
	advance(b, "1s")
	s := waitFor(t, ev, "hotspot", isHotspot)
	host, _ := os.Hostname()
	r := radio(t, b)
	if r.Name != host || r.Password != "Sunny-Meadow-42" || s.Wifi.Network != host {
		t.Fatalf("radio %+v, state %+v, host %q", r, s.Wifi, host)
	}
}

func TestHotspotNeverOpensWithoutAPassword(t *testing.T) {
	for name, file := range map[string]string{
		"no file":         "",
		"no password":     `{"version":1,"enabled":true}`,
		"empty password":  `{"version":1,"enabled":true,"password":""}`,
		"unreadable file": `{"version":`,
	} {
		t.Run(name, func(t *testing.T) {
			b, _, _ := hotspotBox(t, file)
			advance(b, "1h")
			quiet()
			if r := radio(t, b); r.Opens != 0 || r.Unprotected != 0 || r.Hotspot {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestShortInterruptionDoesNotOpenTheHotspotButALongOneDoes(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "known", "Home", "nearby", "Home")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	advance(b, "1h") // a connected box never opens it

	b.post("/dev/wifi", "drop", "true")
	waitFor(t, ev, "lost", func(s state) bool { return s.Wifi.Connection == "none" })
	advance(b, "4m59s")
	quiet()
	b.post("/dev/wifi", "drop", "false")
	waitFor(t, ev, "back", func(s state) bool { return s.Wifi.Connection == "connected" })
	advance(b, "20m")
	quiet()
	if r := radio(t, b); r.Opens != 0 {
		t.Fatalf("a short interruption opened it: %+v", r)
	}

	b.post("/dev/wifi", "drop", "true")
	waitFor(t, ev, "lost again", func(s state) bool { return s.Wifi.Connection == "none" })
	advance(b, "4m59s")
	quiet()
	if r := radio(t, b); r.Opens != 0 {
		t.Fatalf("opened too early: %+v", r)
	}
	advance(b, "1s")
	waitFor(t, ev, "hotspot", isHotspot)
}

func TestBoxStartsReconnectingEveryMinuteUntilTheHotspotOpens(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "known", "Home", "nearby", "Home")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	// The radio gives up on its own: it only joins when PhonieGo asks.
	b.post("/dev/wifi", "manual", "true", "drop", "true")
	waitFor(t, ev, "lost", func(s state) bool { return s.Wifi.Connection == "none" })
	b.post("/dev/wifi", "drop", "false")

	advance(b, "30s")
	quiet()
	if r := radio(t, b); r.Attempts != 0 {
		t.Fatalf("too early: %+v", r)
	}
	advance(b, "30s")
	waitFor(t, ev, "reconnected by PhonieGo", func(s state) bool { return s.Wifi.Connection == "connected" })
	if r := radio(t, b); r.Attempts != 1 {
		t.Fatalf("%+v", r)
	}

	// Without a way back, it tries once a minute and opens the hotspot at 5.
	b.post("/dev/wifi", "known", "Other")
	waitFor(t, ev, "lost again", func(s state) bool { return s.Wifi.Connection == "none" })
	for i := 2; i <= 5; i++ { // 1, 2, 3 and 4 minutes after the loss
		advance(b, "1m")
		radioEventually(t, b, "an attempt", func(r radioLog) bool { return r.Attempts == i })
		quiet()
	}
	if r := radio(t, b); r.Attempts != 5 || r.Opens != 0 {
		t.Fatalf("%+v", r)
	}
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
}

func TestHotspotClosesAfter10MinutesWithoutADevice(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	advance(b, "9m59s")
	quiet()
	if r := radio(t, b); !r.Hotspot {
		t.Fatal("closed too early")
	}
	advance(b, "1s")
	waitFor(t, ev, "closed", func(s state) bool { return s.Wifi.Connection == "none" })
}

func TestHotspotStaysOpenWhileADeviceIsInItAndCountsFromTheLastOneLeaving(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	b.post("/dev/wifi", "devices", "1")
	advance(b, "5m")
	advance(b, "2h")
	quiet()
	if r := radio(t, b); !r.Hotspot {
		t.Fatal("closed with a device in it")
	}
	b.post("/dev/wifi", "devices", "0")
	radioEventually(t, b, "no devices", func(r radioLog) bool { return r.Hotspot })
	quiet()
	advance(b, "9m59s")
	quiet()
	if r := radio(t, b); !r.Hotspot {
		t.Fatal("closed less than 10 minutes after the last device left")
	}
	advance(b, "1s")
	waitFor(t, ev, "closed", func(s state) bool { return s.Wifi.Connection == "none" })
}

func TestAfterClosingTheBoxLooksAtOnceThenEvery3MinutesAndOpensAgainOnlyAfterALoss(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	advance(b, "10m")
	waitFor(t, ev, "closed", func(s state) bool { return s.Wifi.Connection == "none" })
	radioEventually(t, b, "a search at once", func(r radioLog) bool { return r.Attempts == 1 })

	advance(b, "2m59s")
	quiet()
	if r := radio(t, b); r.Attempts != 1 {
		t.Fatalf("%+v", r)
	}
	advance(b, "1s")
	radioEventually(t, b, "a search after 3 minutes", func(r radioLog) bool { return r.Attempts == 2 })

	advance(b, "1h") // no Wi-Fi in sight: it stays closed
	quiet()
	if r := radio(t, b); r.Opens != 1 || r.Hotspot {
		t.Fatalf("%+v", r)
	}

	// A known Wi-Fi comes in range, joined by one of the searches.
	b.post("/dev/wifi", "manual", "true", "known", "Home", "nearby", "Home")
	advance(b, "3m")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	b.post("/dev/wifi", "drop", "true")
	waitFor(t, ev, "lost", func(s state) bool { return s.Wifi.Connection == "none" })
	advance(b, "5m")
	waitFor(t, ev, "hotspot again", isHotspot)
	if r := radio(t, b); r.Opens != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestBoxNeverSearchesWhileTheHotspotIsOpen(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "nearby", "Grandma|60|wpa2")
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	b.post("/dev/wifi", "devices", "1")
	for range 6 {
		advance(b, "20m")
	}
	// The list for the web UI is the one from before the hotspot opened.
	code, body := newBrowser(t).get(b, "/api/wifi/nearby")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var list []nearbyWifi
	json.Unmarshal([]byte(body), &list)
	if len(list) != 1 || list[0].Name != "Grandma" {
		t.Fatalf("the search before opening is what is listed: %s", body)
	}
	if r := radio(t, b); r.SearchesWhileHotspot != 0 {
		t.Fatalf("searched while the hotspot was open: %+v", r)
	}
}

func TestHotspotTurnedOffNeverOpensAndTheBoxLooksEvery3Minutes(t *testing.T) {
	b, _, _ := hotspotBox(t, `{"version":1,"enabled":false,"password":"Sunny-Meadow-42"}`)
	advance(b, "2m59s")
	quiet()
	if r := radio(t, b); r.Attempts != 0 {
		t.Fatalf("%+v", r)
	}
	advance(b, "1s")
	radioEventually(t, b, "the first search", func(r radioLog) bool { return r.Attempts == 1 })
	advance(b, "3m")
	radioEventually(t, b, "the second search", func(r radioLog) bool { return r.Attempts == 2 })
	advance(b, "1h")
	quiet()
	if r := radio(t, b); r.Opens != 0 || r.Hotspot {
		t.Fatalf("%+v", r)
	}
}

func TestIdleShutdownAlsoHappensWithTheHotspotOpen(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn, true)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	b.post("/dev/wifi", "devices", "2")
	advance(b, "28m")
	notPoweredOff(t, b, "")
	advance(b, "1m") // 30 minutes since the start: the device didn't count as use
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestCardPlaysAtOnceWhileTheHotspotOpens(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "busy", "true") // the search before opening doesn't answer
	advance(b, "1m")
	quiet()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" && s.Card == "04A1" })
	b.post("/dev/wifi", "busy", "false")
	waitFor(t, ev, "hotspot", isHotspot)
}
