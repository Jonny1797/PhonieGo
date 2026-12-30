package e2e

import (
	"bufio"
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStateShowsTheWifiConnectionAndItsChanges(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	first := next(t, ev)
	if first.Wifi == nil || !first.Wifi.Manageable || first.Wifi.Connection != "none" || first.Wifi.Network != "" {
		t.Fatalf("a box without known Wi-Fi: %+v", first.Wifi)
	}

	b.post("/dev/wifi", "known", "Home,Grandma", "nearby", "Grandma,Neighbour")
	s := waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	if s.Wifi.Network != "Grandma" {
		t.Fatalf("want Grandma, got %+v", s.Wifi)
	}
	b.post("/dev/wifi", "drop", "true")
	s = waitFor(t, ev, "dropped", func(s state) bool { return s.Wifi.Connection == "none" })
	if s.Wifi.Network != "" {
		t.Fatalf("a dropped connection has no network: %+v", s.Wifi)
	}
	b.post("/dev/wifi", "drop", "false")
	waitFor(t, ev, "back", func(s state) bool { return s.Wifi.Connection == "connected" && s.Wifi.Network == "Grandma" })
}

type knownWifi struct {
	Name  string `json:"name"`
	InUse bool   `json:"in_use"`
}

func knownNetworks(t *testing.T, br *browser, b *box) []knownWifi {
	t.Helper()
	code, body := br.get(b, "/api/wifi/known")
	if code != 200 {
		t.Fatalf("known networks: %d %s", code, body)
	}
	var list []knownWifi
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestKnownNetworksAreListedAndCanBeRemoved(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	b.post("/dev/wifi", "known", "Home,Grandma", "nearby", "Grandma")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })

	br := newBrowser(t)
	want := []knownWifi{{"Home", false}, {"Grandma", true}}
	if got := knownNetworks(t, br, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}

	if code, body := br.post(b, "/api/wifi/forget", "name", "Home"); code != 200 {
		t.Fatalf("forget: %d %s", code, body)
	}
	if got := knownNetworks(t, br, b); !reflect.DeepEqual(got, []knownWifi{{"Grandma", true}}) {
		t.Fatalf("Home should be gone: %v", got)
	}

	// Removing the one in use ends the connection.
	br.post(b, "/api/wifi/forget", "name", "Grandma")
	s := waitFor(t, ev, "disconnected", func(s state) bool { return s.Wifi.Connection == "none" })
	if s.Wifi.Network != "" {
		t.Fatalf("%+v", s.Wifi)
	}
	if got := knownNetworks(t, br, b); len(got) != 0 {
		t.Fatalf("want none, got %v", got)
	}
}

func TestLockedBrowserSeesTheConnectionButNoNetworks(t *testing.T) {
	b, _, owner, ev := pinBox(t)
	b.post("/dev/wifi", "known", "Home", "nearby", "Home")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	locked := newBrowser(t)
	if code, _ := locked.get(b, "/api/wifi/known"); code != http.StatusForbidden {
		t.Fatalf("listing: %d", code)
	}
	if code, _ := locked.post(b, "/api/wifi/forget", "name", "Home"); code != http.StatusForbidden {
		t.Fatalf("removing: %d", code)
	}
	s := next(t, b.events()) // the state needs no PIN
	if s.Wifi.Connection != "connected" || s.Wifi.Network != "Home" {
		t.Fatalf("%+v", s.Wifi)
	}
	if got := knownNetworks(t, owner, b); len(got) != 1 {
		t.Fatalf("a refused removal changed something: %v", got)
	}
}

func TestPasswordsAreNeverShown(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	const secret = "hunter2-secret"
	b.post("/dev/wifi", "known", "Home="+secret+",Old=old-secret", "nearby", "Home")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	br := newBrowser(t)
	br.post(b, "/api/wifi/forget", "name", "Old")
	_, known := br.get(b, "/api/wifi/known")
	_, logs := br.get(b, "/api/log")
	_, events := br.get(b, "/api/cards")
	raw := rawState(t, b)
	for what, text := range map[string]string{"known": known, "log": logs, "cards": events, "state": raw} {
		if strings.Contains(text, "secret") {
			t.Errorf("%s shows a password: %s", what, text)
		}
	}
}

// rawState reads the first state of the event stream as the server sends it.
func rawState(t *testing.T, b *box) string {
	t.Helper()
	resp, err := http.Get(b.base + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			return d
		}
	}
	t.Fatal("no state")
	return ""
}

func TestCardPlaysAtOnceWhileTheRadioIsBusy(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	b.post("/dev/wifi", "known", "Home", "nearby", "Home", "busy", "true")
	b.post("/dev/wifi", "drop", "true") // the box now wants to read the radio, which doesn't answer
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" && s.Card == "04A1" })
	b.post("/dev/lift", "id", "04A1")
	b.post("/dev/wifi", "busy", "false")
	waitFor(t, ev, "the radio answered", func(s state) bool { return s.Wifi.Connection == "none" })
}

func TestBoxWithoutARadioSaysWifiCantBeManaged(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music, "-spi", filepath.Join(data, "no-reader"))
	s := next(t, b.events())
	if s.Wifi == nil || s.Wifi.Manageable || s.Wifi.Connection != "none" || s.Wifi.Network != "" {
		t.Fatalf("%+v", s.Wifi)
	}
	code, body := newBrowser(t).get(b, "/api/wifi/known")
	if code != http.StatusNotImplemented || !strings.Contains(body, "wifi_unmanageable") {
		t.Fatalf("%d %s", code, body)
	}
}
