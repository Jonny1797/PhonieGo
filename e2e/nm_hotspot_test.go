package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hotspotRadio is a fake NetworkManager with state, for the real radio's
// hotspot and joining. The files in its folder are the knobs: "result" is what
// "connection up" does for a Wi-Fi (ok or the reason NetworkManager gives),
// "journal" is what wpa_supplicant logged, "stations" the devices in the
// hotspot. "active" is the connection that is up.
type hotspotRadio struct {
	t       *testing.T
	dir     string
	data    string
	argsLog string
}

func newHotspotRadio(t *testing.T, data string) *hotspotRadio {
	t.Helper()
	dir := t.TempDir()
	r := &hotspotRadio{t: t, dir: dir, data: data, argsLog: filepath.Join(dir, "args.log")}
	r.set("result", "ok")
	r.set("active", "")
	r.set("journal", "")
	r.set("stations", "")
	nmcli := `#!/bin/bash
d="` + dir + `"
echo "$*" >>"$d/args.log"
file_of() { grep -l "uuid=$1" "` + data + `"/network/*.nmconnection | head -n 1; }
value() { sed -n "s/^$2=//p" "$1" | head -n 1; }
case "$*" in
"-t -f DEVICE,TYPE,STATE,CONNECTION device status")
  if [ -s "$d/active" ]; then echo "wlan0:wifi:connected:$(cat $d/active)"; else echo "wlan0:wifi:disconnected:"; fi ;;
"-t -f SSID,SIGNAL,SECURITY device wifi list"*) echo "Home:80:WPA2" ;;
*"connection up uuid "*)
  uuid=${@: -1}
  f=$(file_of $uuid)
  [ -n "$f" ] || { echo "Error: unknown connection" >&2; exit 10; }
  if [ "$(value $f mode)" = ap ]; then value $f id >"$d/active"; exit 0; fi
  case "$(cat $d/result)" in
    ok) value $f id >"$d/active"; exit 0 ;;
    no-secrets) echo "Error: Connection activation failed: Secrets were required, but not provided." >&2 ;;
    ssid-not-found) echo "Error: Connection activation failed: The Wi-Fi network could not be found." >&2 ;;
    ip-config-unavailable) echo "Error: Connection activation failed: IP configuration could not be reserved (no available address, timeout, etc.)." >&2 ;;
    hang) exec sleep 3600 ;;
    *) echo "Error: Connection activation failed: something else." >&2 ;;
  esac
  exit 4 ;;
*"connection down "*) : >"$d/active" ;;
"connection delete uuid "*) rm -f "$(file_of $4)"; : >"$d/active" ;;
monitor) exec sleep 3600 ;;
esac
exit 0
`
	iw := `#!/bin/bash
echo "$*" >>"` + dir + `/args.log"
[ "$*" = "dev wlan0 station dump" ] || exit 1
cat "` + dir + `/stations"
`
	journalctl := `#!/bin/bash
echo "$*" >>"` + dir + `/args.log"
cat "` + dir + `/journal"
`
	for name, script := range map[string]string{"nmcli": nmcli, "iw": iw, "journalctl": journalctl} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	return r
}

func (r *hotspotRadio) set(name, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *hotspotRadio) get(name string) string {
	b, _ := os.ReadFile(filepath.Join(r.dir, name))
	return strings.TrimSpace(string(b))
}

// waitForPolls waits until the box has asked for the devices in the hotspot n
// more times.
func (r *hotspotRadio) waitForPolls(n int) {
	r.t.Helper()
	count := func() int {
		b, _ := os.ReadFile(r.argsLog)
		return strings.Count(string(b), "station dump")
	}
	want := count() + n
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if count() >= want {
			return
		}
	}
	r.t.Fatal("the box doesn't look at the devices in the hotspot")
}

// hotspotLogin is the login file of the hotspot, "" if there is none.
func (r *hotspotRadio) hotspotLogin() string {
	files, _ := filepath.Glob(filepath.Join(r.data, "network", "*.nmconnection"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), "mode=ap") {
			if info, _ := os.Stat(f); info.Mode().Perm() != 0o600 {
				r.t.Errorf("the hotspot's password is in %s, mode %v", f, info.Mode().Perm())
			}
			return string(b)
		}
	}
	return ""
}

func realHotspotBox(t *testing.T) (*box, *hotspotRadio, <-chan state) {
	t.Helper()
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"idle_shutdown_minutes":0}`)
	writeHotspot(t, data, hotspotOn)
	radio := newHotspotRadio(t, data)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	return b, radio, ev
}

func TestRealHotspotOpensWithTheNameOfTheBoxAndNoInternet(t *testing.T) {
	b, r, ev := realHotspotBox(t)
	if st := rawState(t, b); !strings.Contains(st, `"available":true`) {
		t.Fatalf("a real box offers the hotspot: %s", st)
	}
	advance(b, "1m")
	s := waitFor(t, ev, "hotspot", isHotspot)
	host, _ := os.Hostname()
	login := r.hotspotLogin()
	for what, want := range map[string]string{
		"the name of the box":    "ssid=" + host + "\n",
		"an access point":        "mode=ap\n",
		"2.4 GHz":                "band=bg\n",
		"WPA2":                   "key-mgmt=wpa-psk\n",
		"only WPA2":              "proto=rsn;\n",
		"AES":                    "pairwise=ccmp;\n",
		"the password":           "psk=Sunny-Meadow-42\n",
		"a fixed address":        "address1=10.42.0.1/24\n",
		"addresses for phones":   "method=shared\n",
		"no start by the system": "autoconnect=false\n",
		"no IPv6 on the hotspot": "[ipv6]\nmethod=disabled\n",
	} {
		if !strings.Contains(login, want) {
			t.Errorf("%s: %q is missing in\n%s", what, want, login)
		}
	}
	if strings.Contains(login, "gateway") || strings.Contains(login, "dns") {
		t.Errorf("a phone gets no route to the internet from the box:\n%s", login)
	}
	if args, _ := os.ReadFile(r.argsLog); strings.Contains(string(args), "Sunny-Meadow-42") {
		t.Errorf("the password is an argument:\n%s", args)
	}
	if s.Wifi.Network != host {
		t.Fatalf("%+v", s.Wifi)
	}
	// The login of the hotspot isn't a known network.
	br := newBrowser(t)
	if got := knownNetworks(t, br, b); len(got) != 0 {
		t.Fatalf("the hotspot is no known Wi-Fi: %v", got)
	}
}

func TestRealHotspotClosesAfterTenMinutesWithoutADeviceAndCountsDevices(t *testing.T) {
	b, r, ev := realHotspotBox(t)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	r.set("stations", "Station aa:bb:cc:dd:ee:01 (on wlan0)\n\tinactive time: 10 ms\nStation aa:bb:cc:dd:ee:02 (on wlan0)\n\tinactive time: 20 ms\n")
	r.waitForPolls(2) // the box has seen them
	advance(b, "1h")
	quiet()
	if r.get("active") == "" {
		t.Fatal("the hotspot closed while devices were in it")
	}
	r.set("stations", "")
	r.waitForPolls(2) // the box has seen them leave
	advance(b, "10m")
	waitFor(t, ev, "closed", func(s state) bool { return !isHotspot(s) })
	if r.get("active") != "" {
		t.Fatal("still up")
	}
	if r.hotspotLogin() != "" {
		t.Fatal("the login of the hotspot stays, with its password, on the data partition")
	}
}

func joinFrom(t *testing.T, b *box, r *hotspotRadio, ev <-chan state) (*browser, state) {
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	br := newBrowser(t)
	if code, body := br.post(b, "/api/wifi/join", "name", "Home", "password", "home-password-1"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	return br, waitFor(t, ev, "an end", func(s state) bool {
		return s.Wifi.Join != nil && s.Wifi.Join.Status != "trying"
	})
}

func TestRealJoinFromTheHotspotStoresTheLoginAndConnects(t *testing.T) {
	b, r, ev := realHotspotBox(t)
	_, s := joinFrom(t, b, r, ev)
	if s.Wifi.Join.Status != "joined" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
	if r.get("active") != "Home" {
		t.Fatalf("active: %q", r.get("active"))
	}
	logins := readLogins(t, r.data)
	if !strings.Contains(logins["Home"], "psk=home-password-1") || !strings.Contains(logins["Home"], "dhcp-timeout=20") {
		t.Fatalf("%v", logins)
	}
	if r.hotspotLogin() != "" {
		t.Fatal("the hotspot should be closed")
	}
	if args, _ := os.ReadFile(r.argsLog); strings.Contains(string(args), "home-password-1") {
		t.Fatalf("the password is an argument:\n%s", args)
	}
}

func TestRealJoinTellsTheKindsOfFailureApart(t *testing.T) {
	for name, tc := range map[string]struct{ result, journal, kind string }{
		"wrong password": {"no-secrets", "wpa_supplicant[1]: wlan0: CTRL-EVENT-SSID-TEMP-DISABLED id=0 ssid=\"Home\" auth_failures=1 duration=10 reason=WRONG_KEY\n", "wrong_password"},
		"wrong password with WPA3": {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=3 auth_transaction=2 status_code=15\n" +
			"wlan0: CTRL-EVENT-ASSOC-REJECT bssid=aa status_code=16\n" +
			"wlan0: CTRL-EVENT-SSID-TEMP-DISABLED id=0 ssid=\"Home\" auth_failures=1 duration=10 reason=CONN_FAILED\n", "wrong_password"},
		"WPA3 refused for another reason":   {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=3 auth_transaction=2 status_code=1\n", "other"},
		"WPA3 refused with a longer status": {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=3 auth_transaction=2 status_code=150\n", "other"},
		"refused in the first WPA3 message": {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=3 auth_transaction=1 status_code=15\n", "other"},
		"refused without WPA3":              {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=0 auth_transaction=2 status_code=15\n", "other"},
		"WPA3 values on different lines": {"no-secrets", "wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=3 auth_transaction=1 status_code=1\n" +
			"wlan0: CTRL-EVENT-AUTH-REJECT aa auth_type=0 auth_transaction=2 status_code=1\n" +
			"wlan0: CTRL-EVENT-ASSOC-REJECT bssid=aa status_code=15\n", "other"},
		"no-secrets alone":              {"no-secrets", "wlan0: CTRL-EVENT-ASSOC-REJECT bssid=aa status_code=16\nwlan0: CTRL-EVENT-SSID-TEMP-DISABLED id=0 reason=CONN_FAILED\n", "other"},
		"no-secrets without any report": {"no-secrets", "", "other"},
		"not found":                     {"ssid-not-found", "", "not_found"},
		"no address":                    {"ip-config-unavailable", "", "no_address"},
		"something else":                {"strange", "", "other"},
	} {
		t.Run(name, func(t *testing.T) {
			b, r, ev := realHotspotBox(t)
			r.set("result", tc.result)
			r.set("journal", tc.journal)
			_, s := joinFrom(t, b, r, ev)
			if s.Wifi.Join.Status != "failed" || s.Wifi.Join.Error != tc.kind {
				t.Fatalf("want %s, got %+v", tc.kind, s.Wifi.Join)
			}
			waitFor(t, ev, "the hotspot is back", isHotspot)
			if _, ok := readLogins(t, r.data)["Home"]; ok {
				t.Fatal("a failed login was stored")
			}
		})
	}
}

func TestRealFailedJoinKeepsThePreviousLoginOfAKnownNetwork(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"idle_shutdown_minutes":0}`)
	writeHotspot(t, data, hotspotOn)
	if err := os.MkdirAll(filepath.Join(data, "network"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "network", "home.nmconnection"), []byte(homeLogin), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newHotspotRadio(t, data)
	r.set("result", "ssid-not-found")
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	_, s := joinFrom(t, b, r, ev)
	if s.Wifi.Join.Status != "failed" {
		t.Fatalf("%+v", s.Wifi.Join)
	}
	got, _ := os.ReadFile(filepath.Join(data, "network", "home.nmconnection"))
	if string(got) != homeLogin {
		t.Fatalf("the login changed:\n%s", got)
	}
}

func TestRealJoinOfAKnownNetworkUsesItsStoredLoginAndNeverTheArguments(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"idle_shutdown_minutes":0}`)
	writeHotspot(t, data, hotspotOn)
	if err := os.MkdirAll(filepath.Join(data, "network"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "network", "home.nmconnection"), []byte(homeLogin), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newHotspotRadio(t, data)
	r.set("result", "ssid-not-found") // the box's own attempts fail, so the hotspot opens
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	advance(b, "1m")
	waitFor(t, ev, "hotspot", isHotspot)
	r.set("result", "ok")
	if code, body := newBrowser(t).post(b, "/api/wifi/join", "name", "Home"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	waitFor(t, ev, "connected", func(s state) bool { return s.Wifi.Connection == "connected" && s.Wifi.Network == "Home" })
	got, _ := os.ReadFile(filepath.Join(data, "network", "home.nmconnection"))
	if string(got) != homeLogin {
		t.Fatalf("the login changed:\n%s", got)
	}
	if args, _ := os.ReadFile(r.argsLog); strings.Contains(string(args), "old-home-password") {
		t.Fatalf("the password is an argument:\n%s", args)
	}
}
