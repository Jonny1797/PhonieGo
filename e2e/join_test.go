package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

// joinBox starts a box whose hotspot is open, with networks in range that it
// saw before it opened.
func joinBox(t *testing.T) (*box, <-chan state, *browser) {
	t.Helper()
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "nearby", "Home|80|wpa2,Cafe|50|open")
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	return b, ev, newBrowser(t)
}

type joinAnswer struct {
	Network string `json:"network"`
	Address string `json:"address"`
}

func TestJoiningAWifiFromTheHotspotAnswersBeforeClosingIt(t *testing.T) {
	b, ev, br := joinBox(t)
	code, body := br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	if code != 200 {
		t.Fatalf("join: %d %s", code, body)
	}
	var a joinAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatal(err)
	}
	host, _ := os.Hostname()
	if a.Network != "Home" || a.Address != host+".local" {
		t.Fatalf("the page needs the network and the address: %s", body)
	}
	// The answer came first: the hotspot is still open.
	if r := radio(t, b); !r.Hotspot {
		t.Fatalf("the hotspot closed before the answer: %+v", r)
	}
	s := waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" })
	if s.Wifi.Network != "Home" {
		t.Fatalf("%+v", s.Wifi)
	}
	if got, want := simulatedKnown(t, b), []string{"Home=home-password"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	if r := radio(t, b); r.Hotspot || r.SearchesWhileHotspot != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestEachKindOfFailureReopensTheHotspotAndIsShown(t *testing.T) {
	for _, kind := range []string{"wrong_password", "not_found", "no_address", "other"} {
		t.Run(kind, func(t *testing.T) {
			b, ev, br := joinBox(t)
			b.post("/dev/wifi", "join", kind)
			if code, body := br.post(b, "/api/wifi/join", "name", "Home", "password", "wrong-password"); code != 200 {
				t.Fatalf("join: %d %s", code, body)
			}
			s := waitFor(t, ev, "failed with the hotspot back", func(s state) bool {
				return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" && isHotspot(s)
			})
			if s.Wifi.Join.Error != kind || s.Wifi.Join.Network != "Home" {
				t.Fatalf("%+v", s.Wifi.Join)
			}
			if r := radio(t, b); !r.Hotspot || r.Password != "Sunny-Meadow-42" {
				t.Fatalf("%+v", r)
			}
			if got := simulatedKnown(t, b); len(got) != 0 {
				t.Fatalf("a failed login was saved: %v", got)
			}
			if strings.Contains(rawState(t, b), "wrong-password") {
				t.Fatal("the state shows the password")
			}
		})
	}
}

func TestFailedLoginKeepsThePreviousLoginOfAKnownNetwork(t *testing.T) {
	b, ev, br := joinBox(t)
	b.post("/dev/wifi", "known", "Home=old-password", "join", "wrong_password")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "new-password")
	waitFor(t, ev, "failed", func(s state) bool { return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" })
	if got, want := simulatedKnown(t, b), []string{"Home=old-password"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestAttemptEndsAfter45SecondsAndTheHotspotComesBack(t *testing.T) {
	b, ev, br := joinBox(t)
	b.post("/dev/wifi", "join", "hang")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	radioEventually(t, b, "attempt", func(r radioLog) bool { return r.Joins == 1 })
	advance(b, "44s")
	quiet()
	if s := rawState(t, b); !strings.Contains(s, `"status":"trying"`) {
		t.Fatalf("ended too early: %s", s)
	}
	advance(b, "1s")
	s := waitFor(t, ev, "failed with the hotspot back", func(s state) bool {
		return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" && isHotspot(s)
	})
	if s.Wifi.Join.Error != "other" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
}

func TestResultIsKeptUntilTheNextAttemptOrDismissed(t *testing.T) {
	b, ev, br := joinBox(t)
	b.post("/dev/wifi", "join", "not_found")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	waitFor(t, ev, "failed", func(s state) bool { return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" })
	b.post("/dev/wifi", "devices", "1") // the phone stays, so the hotspot does
	advance(b, "30m")                   // nothing forgets it
	quiet()
	if s := rawState(t, b); !strings.Contains(s, `"error":"not_found"`) {
		t.Fatalf("%s", s)
	}
	// A success keeps the network name, and is dismissed like an error.
	b.post("/dev/wifi", "join", "")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	s := waitFor(t, ev, "joined", func(s state) bool { return s.Wifi.Join != nil && s.Wifi.Join.Status == "joined" })
	if s.Wifi.Join.Error != "" || s.Wifi.Join.Network != "Home" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
	if code, _ := br.post(b, "/api/wifi/join/dismiss"); code != 200 {
		t.Fatalf("dismiss: %d", code)
	}
	waitFor(t, ev, "dismissed", func(s state) bool { return s.Wifi.Join == nil })
}

// connectedBox starts a box that is connected to Home, with Home's login
// known, Office known too, and Cafe (open) in range.
func connectedBox(t *testing.T) (*box, <-chan state, *browser) {
	t.Helper()
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "known", "Home=home-password,Office=office-password", "nearby", "Home|80|wpa2,Office|40|wpa2,Cafe|50|open")
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" && s.Wifi.Network == "Home" })
	return b, ev, newBrowser(t)
}

func connectedTo(network string) func(state) bool {
	return func(s state) bool { return s.Wifi.Connection == "connected" && s.Wifi.Network == network }
}

func TestJoiningAnotherWifiWhileConnectedSavesItAndSwitches(t *testing.T) {
	b, ev, br := connectedBox(t)
	if code, body := br.post(b, "/api/wifi/join", "name", "Cafe"); code != 200 || !strings.Contains(body, `"network":"Cafe"`) {
		t.Fatalf("join: %d %s", code, body)
	}
	s := waitFor(t, ev, "connected to Cafe", connectedTo("Cafe"))
	if s.Wifi.Join == nil || s.Wifi.Join.Status != "joined" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
	if got, want := simulatedKnown(t, b), []string{"Home=home-password", "Office=office-password", "Cafe="}; !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	if r := radio(t, b); r.Opens != 0 {
		t.Fatalf("the hotspot opened: %+v", r)
	}
}

func TestTappingAKnownWifiUsesItsStoredPassword(t *testing.T) {
	b, ev, br := connectedBox(t)
	if code, body := br.post(b, "/api/wifi/join", "name", "Office"); code != 200 {
		t.Fatalf("join: %d %s", code, body)
	}
	waitFor(t, ev, "connected to Office", connectedTo("Office"))
	if got, want := simulatedKnown(t, b), []string{"Home=home-password", "Office=office-password"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the stored password changed: %v", got)
	}
}

func TestAFailedJoinGoesBackToTheWifiBeforeAndDoesNotSaveTheLogin(t *testing.T) {
	for _, kind := range []string{"wrong_password", "not_found", "no_address", "other"} {
		t.Run(kind, func(t *testing.T) {
			b, ev, br := connectedBox(t)
			b.post("/dev/wifi", "join", kind)
			br.post(b, "/api/wifi/join", "name", "Cafe")
			s := waitFor(t, ev, "failed and back at Home", func(s state) bool {
				return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" && connectedTo("Home")(s)
			})
			if s.Wifi.Join.Error != kind || s.Wifi.Join.Network != "Cafe" {
				t.Fatalf("%+v", s.Wifi.Join)
			}
			if got := simulatedKnown(t, b); len(got) != 2 {
				t.Fatalf("a failed login was saved: %v", got)
			}
			if r := radio(t, b); r.Opens != 0 {
				t.Fatalf("the hotspot opened although Home came back: %+v", r)
			}
		})
	}
}

func TestAFailedJoinOpensTheHotspotIfTheWifiBeforeCannotBeReached(t *testing.T) {
	b, ev, br := connectedBox(t)
	b.post("/dev/wifi", "join", "wrong_password", "join_back", "not_found")
	br.post(b, "/api/wifi/join", "name", "Cafe")
	s := waitFor(t, ev, "failed with the hotspot open", func(s state) bool {
		return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" && isHotspot(s)
	})
	if s.Wifi.Join.Error != "wrong_password" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
	if r := radio(t, b); !r.Hotspot || r.Password != "Sunny-Meadow-42" {
		t.Fatalf("%+v", r)
	}
}

func TestFailingToJoinAKnownWifiGoesBackToo(t *testing.T) {
	b, ev, br := connectedBox(t)
	b.post("/dev/wifi", "join", "other")
	br.post(b, "/api/wifi/join", "name", "Office")
	waitFor(t, ev, "failed and back at Home", func(s state) bool {
		return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" && connectedTo("Home")(s)
	})
	if got, want := simulatedKnown(t, b), []string{"Home=home-password", "Office=office-password"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestJoiningWithoutAWifiWorksAndAFailureLeavesTheRulesToDecide(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	br := newBrowser(t)
	b.post("/dev/wifi", "nearby", "Home|80|wpa2", "manual", "true")
	b.post("/dev/wifi", "join", "wrong_password")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "wrong-password")
	s := waitFor(t, ev, "failed", func(s state) bool { return s.Wifi.Join != nil && s.Wifi.Join.Status == "failed" })
	if s.Wifi.Connection != "none" || len(simulatedKnown(t, b)) != 0 {
		t.Fatalf("%+v", s.Wifi)
	}
	if r := radio(t, b); r.Opens != 0 {
		t.Fatalf("the hotspot opens by its own rules, not at once: %+v", r)
	}
	b.post("/dev/wifi", "join", "")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	waitFor(t, ev, "connected", connectedTo("Home"))
}

func TestAJoinOfASecuredNetworkThatIsNotKnownNeedsAPassword(t *testing.T) {
	b, _, br := connectedBox(t)
	b.post("/dev/wifi", "nearby", "Home|80|wpa2,Neighbour|60|wpa2")
	if code, body := br.post(b, "/api/wifi/join", "name", "Neighbour"); code != http.StatusBadRequest || !strings.Contains(body, "password_required") {
		t.Fatalf("%d %s", code, body)
	}
	quiet()
	if r := radio(t, b); r.Joins != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestOnlyOneJoinRunsAtATime(t *testing.T) {
	b, _, br := connectedBox(t)
	b.post("/dev/wifi", "join", "hang")
	br.post(b, "/api/wifi/join", "name", "Cafe")
	radioEventually(t, b, "attempt", func(r radioLog) bool { return r.Joins == 1 })
	if code, body := br.post(b, "/api/wifi/join", "name", "Office"); code != http.StatusConflict || !strings.Contains(body, "busy") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestImpossibleLoginsAreRefusedBeforeLeavingTheHotspot(t *testing.T) {
	b, _, br := joinBox(t)
	if code, body := br.post(b, "/api/wifi/join", "name", "Home", "password", "short"); code != http.StatusBadRequest || !strings.Contains(body, "password_too_short") {
		t.Fatalf("%d %s", code, body)
	}
	quiet()
	if r := radio(t, b); !r.Hotspot || r.Joins != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestLockedBrowserCannotJoinButSeesTheLastError(t *testing.T) {
	b, _, owner, ev := pinBox(t)
	b.post("/dev/wifi", "nearby", "Home", "join", "wrong_password")
	if code, body := owner.post(b, "/api/wifi/hotspot", "password", "Sunny-Meadow-42"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	locked := newBrowser(t)
	if code, _ := locked.post(b, "/api/wifi/join", "name", "Home", "password", "home-password"); code != http.StatusForbidden {
		t.Fatalf("join: %d", code)
	}
	if r := radio(t, b); r.Joins != 0 || !r.Hotspot {
		t.Fatalf("a refused request did something: %+v", r)
	}
	owner.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	waitFor(t, ev, "failed", func(s state) bool { return s.Wifi.Join != nil && s.Wifi.Join.Error == "wrong_password" })
	// The state is public, so the locked browser sees the error.
	if s := rawState(t, b); !strings.Contains(s, `"error":"wrong_password"`) {
		t.Fatalf("%s", s)
	}
	if code, _ := locked.post(b, "/api/wifi/join/dismiss"); code != http.StatusForbidden {
		t.Fatalf("dismiss: %d", code)
	}
}

func TestCardPlaysAtOnceWhileAnAttemptRuns(t *testing.T) {
	b, ev, br := joinBox(t)
	b.post("/dev/wifi", "join", "hang")
	br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	radioEventually(t, b, "attempt", func(r radioLog) bool { return r.Joins == 1 })
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" && s.Card == "04A1" })
}

func TestMusicAndButtonsKeepWorkingWhileAnAttemptRuns(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	buttonSettings(t, data, `"idle_shutdown_minutes":0,"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	writeHotspot(t, data, hotspotOn)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	playing(t, b, ev)
	b.post("/dev/wifi", "nearby", "Home", "join", "hang")
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	newBrowser(t).post(b, "/api/wifi/join", "name", "Home", "password", "home-password")
	radioEventually(t, b, "attempt", func(r radioLog) bool { return r.Joins == 1 })
	tapButton(b, "vol")
	s := waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
	if s.Playback != "play" || s.Wifi.Join == nil || s.Wifi.Join.Status != "trying" {
		t.Fatalf("the music should play on during the attempt: %+v", s)
	}
}
