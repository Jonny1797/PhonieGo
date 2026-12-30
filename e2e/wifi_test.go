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
	// Saving, also when it is refused, and an attempt to join.
	for _, path := range []string{"/api/wifi/save", "/api/wifi/join"} {
		br.post(b, path, "name", "New", "password", "new-secret")
		br.post(b, path, "name", strings.Repeat("n", 33), "password", "refused-secret")
	}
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

type nearbyWifi struct {
	Name      string `json:"name"`
	Signal    int    `json:"signal"`
	Security  string `json:"security"`
	Secured   bool   `json:"secured"`
	Supported bool   `json:"supported"`
}

func nearbyNetworks(t *testing.T, br *browser, b *box) []nearbyWifi {
	t.Helper()
	code, body := br.get(b, "/api/wifi/nearby")
	if code != 200 {
		t.Fatalf("nearby: %d %s", code, body)
	}
	var list []nearbyWifi
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// simulatedKnown is what the simulated radio holds, passwords included. Only
// the developer page gives them out.
func simulatedKnown(t *testing.T, b *box) []string {
	t.Helper()
	resp, err := http.Get(b.base + "/dev/wifi")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got []string
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestNearbyNetworksAreListedOnceWithSignalAndSecurity(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	b.post("/dev/wifi", "nearby", "Home|40|wpa2,Cafe|90|open,Home|75|wpa2,Office|60|enterprise,Modern|55|wpa3,Old|20|wep")
	want := []nearbyWifi{
		{"Cafe", 90, "open", false, true},
		{"Home", 75, "wpa2", true, true},
		{"Office", 60, "enterprise", true, false},
		{"Modern", 55, "wpa3", true, true},
		{"Old", 20, "wep", true, false},
	}
	if got := nearbyNetworks(t, newBrowser(t), b); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestSavingANetworkKeepsTheCurrentConnection(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	b.post("/dev/wifi", "known", "Home=home-password", "nearby", "Home|80|wpa2,Trip|90|wpa2,Cafe|50|open")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })

	br := newBrowser(t)
	code, body := br.post(b, "/api/wifi/save", "name", "Trip", "password", "trip-password")
	if code != 200 || !strings.Contains(body, `"tried":false`) {
		t.Fatalf("save: %d %s", code, body)
	}
	// An open network and a hidden one that isn't listed.
	if code, body := br.post(b, "/api/wifi/save", "name", "Cafe"); code != 200 {
		t.Fatalf("open: %d %s", code, body)
	}
	if code, body := br.post(b, "/api/wifi/save", "name", "Secret", "password", "secret-password"); code != 200 {
		t.Fatalf("hidden: %d %s", code, body)
	}

	// Several networks are known at once, the connection stays on Home.
	want := []knownWifi{{"Home", true}, {"Trip", false}, {"Cafe", false}, {"Secret", false}}
	if got := knownNetworks(t, br, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	s := rawState(t, b)
	if !strings.Contains(s, `"network":"Home"`) || strings.Contains(s, "-password") {
		t.Fatalf("the connection changed or the state shows a password: %s", s)
	}
}

func TestPasswordOfAKnownNetworkIsReplaced(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	b.post("/dev/wifi", "known", "Home=old-password,Trip=trip-password", "nearby", "Home")
	br := newBrowser(t)
	if code, body := br.post(b, "/api/wifi/save", "name", "Home", "password", "new-password"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	want := []string{"Home=new-password", "Trip=trip-password"}
	if got := simulatedKnown(t, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	if got := knownNetworks(t, br, b); len(got) != 2 {
		t.Fatalf("no new network: %v", got)
	}
}

func TestSavedNetworksSurviveARestart(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	br := newBrowser(t)
	br.post(b, "/api/wifi/save", "name", "Home", "password", "home-password")
	br.post(b, "/api/wifi/save", "name", "Trip", "password", "trip-password")
	br.post(b, "/api/wifi/save", "name", "Home", "password", "changed-password")
	b.stop()

	b = start(t, data, music)
	want := []string{"Home=changed-password", "Trip=trip-password"}
	if got := simulatedKnown(t, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestImpossibleNetworksAreRefused(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	b.post("/dev/wifi", "nearby", "Home|80|wpa2,Office|60|enterprise,Old|20|wep")
	br := newBrowser(t)
	long := strings.Repeat("x", 64)
	for _, c := range []struct {
		name, password, want string
	}{
		{"Home", "short", "password_too_short"},
		{"Home", long, "password_too_long"},
		{"Home", "", "password_required"}, // listed as secured
		{"", "long-enough-password", "name_required"},
		{strings.Repeat("n", 33), "long-enough-password", "name_too_long"},
		{"Office", "long-enough-password", "unsupported_network"},
		{"Old", "long-enough-password", "unsupported_network"},
		{"Elsewhere", "short", "password_too_short"},
	} {
		code, body := br.post(b, "/api/wifi/save", "name", c.name, "password", c.password)
		if code != http.StatusBadRequest || !strings.Contains(body, c.want) {
			t.Errorf("%q/%q: want 400 %s, got %d %s", c.name, c.password, c.want, code, body)
		}
	}
	if got := simulatedKnown(t, b); len(got) != 0 {
		t.Fatalf("refused entries were saved: %v", got)
	}
}

func TestLockedBrowserCannotListOrAddNetworks(t *testing.T) {
	b, _, owner, _ := pinBox(t)
	locked := newBrowser(t)
	if code, _ := locked.get(b, "/api/wifi/nearby"); code != http.StatusForbidden {
		t.Fatalf("nearby: %d", code)
	}
	if code, _ := locked.post(b, "/api/wifi/save", "name", "Trip", "password", "trip-password"); code != http.StatusForbidden {
		t.Fatalf("save: %d", code)
	}
	if got := simulatedKnown(t, b); len(got) != 0 {
		t.Fatalf("a refused request saved something: %v", got)
	}
	if code, _ := owner.post(b, "/api/wifi/save", "name", "Trip", "password", "trip-password"); code != 200 {
		t.Fatalf("the owner: %d", code)
	}
}

func TestBoxWithoutARadioCannotAddNetworks(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music, "-spi", filepath.Join(data, "no-reader"))
	br := newBrowser(t)
	c1, _ := br.get(b, "/api/wifi/nearby")
	c2, _ := br.post(b, "/api/wifi/save", "name", "Trip", "password", "trip-password")
	if c1 != http.StatusNotImplemented || c2 != http.StatusNotImplemented {
		t.Fatalf("%d %d", c1, c2)
	}
}

// With the real radio next to a simulated reader there is no simulated radio to
// operate.
func TestDeveloperPageHasNoRadioToSetNextToARealOne(t *testing.T) {
	data, music := setup(t)
	fakeNmcli(t, data)
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	b := start(t, data, music)
	br := newBrowser(t)
	for _, path := range []string{"/dev/wifi", "/dev/wifi/radio"} {
		if code, body := br.get(b, path); code != http.StatusNotFound {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	if code, body := br.post(b, "/dev/wifi", "known", "Home"); code == http.StatusOK {
		t.Errorf("setting it: %d %s", code, body)
	}
}
