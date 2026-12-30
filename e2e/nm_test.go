package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// With a radio that can't open a hotspot, the box never tries, also with a
// hotspot password, and Settings is told so.
func TestBoxNeverOpensAHotspotThatTheRadioCannotOpen(t *testing.T) {
	b, _, ev := hotspotBox(t, hotspotOn)
	b.post("/dev/wifi", "hotspot", "unsupported")
	s := waitFor(t, ev, "no hotspot offered", func(s state) bool { return !s.Wifi.Hotspot.Available })
	if !s.Wifi.Hotspot.PasswordSet {
		t.Fatalf("the password exists in this test: %+v", s.Wifi)
	}
	advance(b, "1m")
	quiet()
	advance(b, "1h")
	quiet()
	r := radio(t, b)
	if r.Opens != 0 || r.Unprotected != 0 || r.Hotspot {
		t.Fatalf("the box tried to open a hotspot: %+v", r)
	}
	if r.Attempts == 0 {
		t.Fatalf("the box should keep looking for a known Wi-Fi: %+v", r)
	}
}

func TestHotspotIsAvailableOnARadioThatCanOpenIt(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	if s := next(t, b.events()); !s.Wifi.Hotspot.Available {
		t.Fatalf("%+v", s.Wifi)
	}
}

// fakeNmcli puts a program called nmcli first in the PATH. It logs its
// arguments to the returned file and answers like NetworkManager would for a
// box connected to Home, with Cafe and Strong:Net in range. "connection
// delete" removes the login with that uuid.
func fakeNmcli(t *testing.T, data string) (argsLog string) {
	t.Helper()
	dir := t.TempDir()
	argsLog = filepath.Join(dir, "args.log")
	script := `#!/bin/bash
echo "$*" >>"` + argsLog + `"
case "$*" in
"-t -f DEVICE,TYPE,STATE,CONNECTION device status") echo "lo:loopback:unmanaged:"; echo "wlan0:wifi:connected:Home" ;;
"-t -f SSID,SIGNAL,SECURITY device wifi list"*) echo "Home:80:WPA2"; echo "Cafe:60:"; echo 'Strong\:Net:50:WPA2 WPA3'; echo "Old:30:WEP"; echo ":20:WPA2" ;;
"connection delete uuid "*) rm -f $(grep -l "uuid=$4" "` + data + `"/network/*.nmconnection) ;;
monitor) exec sleep 3600 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "nmcli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsLog
}

const homeLogin = `[connection]
id=Home
uuid=11111111-2222-4333-8444-555555555555
type=wifi

[wifi]
mode=infrastructure
ssid=Home

[wifi-security]
key-mgmt=wpa-psk
psk=old-home-password
`

func readLogins(t *testing.T, data string) map[string]string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(data, "network", "*.nmconnection"))
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(f); info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v: only the owner may read a login", f, info.Mode().Perm())
		}
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, "ssid="); ok {
				out[v] = string(b)
			}
		}
	}
	return out
}

func TestRealRadioListsAddsChangesAndRemovesNetworksWithoutPasswordsInArguments(t *testing.T) {
	data, music := setup(t)
	argsLog := fakeNmcli(t, data)
	if err := os.MkdirAll(filepath.Join(data, "network"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "network", "home.nmconnection"), []byte(homeLogin), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	writeHotspot(t, data, hotspotOn)
	b := start(t, data, music)
	ev := b.events()
	first := waitFor(t, ev, "connected", func(s state) bool { return s.Wifi != nil && s.Wifi.Connection == "connected" })
	if !first.Wifi.Manageable || first.Wifi.Network != "Home" {
		t.Fatalf("%+v", first.Wifi)
	}
	if !first.Wifi.Hotspot.Available {
		t.Fatalf("the real radio opens a hotspot: %+v", first.Wifi.Hotspot)
	}

	br := newBrowser(t)
	if got, want := knownNetworks(t, br, b), []knownWifi{{"Home", true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}

	// Adding: a network that is in range, a hidden one, one with a WPA3 password.
	for _, n := range [][2]string{{"Cafe", ""}, {"Secret", "Secret-Pass-1"}, {`Strong:Net`, "Strong-Pass-2"}} {
		if code, body := br.post(b, "/api/wifi/save", "name", n[0], "password", n[1]); code != 200 {
			t.Fatalf("saving %s: %d %s", n[0], code, body)
		}
	}
	logins := readLogins(t, data)
	if len(logins) != 4 {
		t.Fatalf("want 4 logins, got %d", len(logins))
	}
	if cafe := logins["Cafe"]; strings.Contains(cafe, "wifi-security") || strings.Contains(cafe, "hidden") {
		t.Fatalf("Cafe is open and visible:\n%s", cafe)
	}
	if secret := logins["Secret"]; !strings.Contains(secret, "psk=Secret-Pass-1") || !strings.Contains(secret, "hidden=true") {
		t.Fatalf("Secret is hidden and has a password:\n%s", secret)
	}
	if got, want := knownNetworks(t, br, b), 4; len(got) != want {
		t.Fatalf("%v", got)
	}

	// Changing: the same login, a new password.
	if code, body := br.post(b, "/api/wifi/save", "name", "Home", "password", "new-home-password"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	logins = readLogins(t, data)
	if len(logins) != 4 || !strings.Contains(logins["Home"], "psk=new-home-password") || strings.Contains(logins["Home"], "old-home-password") ||
		!strings.Contains(logins["Home"], "uuid=11111111-2222-4333-8444-555555555555") {
		t.Fatalf("Home should keep its login and have the new password:\n%s", logins["Home"])
	}

	// Removing.
	if code, body := br.post(b, "/api/wifi/forget", "name", "Cafe"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if _, ok := readLogins(t, data)["Cafe"]; ok {
		t.Fatal("Cafe should be gone")
	}

	// No password in the arguments of any program, the log or the state.
	args, _ := os.ReadFile(argsLog)
	_, logs := br.get(b, "/api/log")
	_, state := br.get(b, "/api/state")
	for _, secret := range []string{"Secret-Pass-1", "Strong-Pass-2", "new-home-password", "old-home-password"} {
		for what, text := range map[string]string{"arguments": string(args), "log": logs, "state": state} {
			if strings.Contains(text, secret) {
				t.Errorf("%q is in the %s", secret, what)
			}
		}
	}
	if !strings.Contains(string(args), "connection reload") {
		t.Errorf("NetworkManager was never told to read the logins:\n%s", args)
	}
}

// The box starts, lists, adds and removes networks when NetworkManager isn't
// there at all.
func TestRealRadioWithoutNetworkManagerDoesNotHoldUpTheBox(t *testing.T) {
	data, music := setup(t)
	bin := t.TempDir() // MPD, but no nmcli
	mpd, err := exec.LookPath("mpd")
	if err != nil {
		t.Skip("needs mpd")
	}
	if err := os.Symlink(mpd, filepath.Join(bin, "mpd")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	b := start(t, data, music)
	ev := b.events()
	s := next(t, ev)
	if s.Wifi == nil || !s.Wifi.Manageable || s.Wifi.Connection != "none" {
		t.Fatalf("%+v", s.Wifi)
	}
	br := newBrowser(t)
	if code, body := br.post(b, "/api/wifi/save", "name", "Home", "password", "home-password-1"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if got, want := knownNetworks(t, br, b), []knownWifi{{"Home", false}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	br.post(b, "/api/wifi/forget", "name", "Home")
	if got := knownNetworks(t, br, b); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

// The values are what NetworkManager 1.52.1 writes and reads for these names and
// passwords ("nmcli --offline connection add"): a name that isn't plain is a list
// of bytes, and a space at the beginning of a password is "\s".
func TestRealRadioStoresUnusualNamesAndPasswordsAsNetworkManagerReadsThem(t *testing.T) {
	data, music := setup(t)
	fakeNmcli(t, data)
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	if err := os.MkdirAll(filepath.Join(data, "network"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Written by NetworkManager, in both of its forms.
	for file, ssid := range map[string]string{"a": "77;195;188;108;108;101;114;", "b": `semi\\;colon`} {
		login := strings.Replace(homeLogin, "ssid=Home", "ssid="+ssid, 1)
		if err := os.WriteFile(filepath.Join(data, "network", file+".nmconnection"), []byte(login), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b := start(t, data, music)
	br := newBrowser(t)
	want := map[string]bool{"Müller": true, "semi;colon": true}
	for _, n := range []struct{ name, password, ssid, psk string }{
		{"Plain Net!", "plain;pass#1=", "Plain Net!", "plain;pass#1="},
		{" lead", "  two spaces ", "32;108;101;97;100;", `\s two spaces `},
		{"65;66;", `back\slash`, "54;53;59;54;54;59;", `back\\slash`},
		{"Käse", "Käsebrot", "75;195;164;115;101;", "Käsebrot"},
	} {
		if code, body := br.post(b, "/api/wifi/save", "name", n.name, "password", n.password); code != 200 {
			t.Fatalf("saving %q: %d %s", n.name, code, body)
		}
		if login := readLogins(t, data)[n.ssid]; !strings.Contains(login, "\npsk="+n.psk+"\n") {
			t.Errorf("%q: want ssid=%s and psk=%s in\n%v", n.name, n.ssid, n.psk, readLogins(t, data))
		}
		want[n.name] = true
	}
	got := map[string]bool{}
	for _, k := range knownNetworks(t, br, b) {
		got[k.Name] = true
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	// Known by its name: a new password doesn't add a second login.
	if code, body := br.post(b, "/api/wifi/save", "name", "Müller", "password", "new-password"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if n := len(knownNetworks(t, br, b)); n != len(want) {
		t.Fatalf("%d logins", n)
	}
}

func TestLoginsOfTheRealRadioSurviveARestart(t *testing.T) {
	data, music := setup(t)
	fakeNmcli(t, data)
	t.Setenv("PHONIEGO_WIFI", "networkmanager")
	b := start(t, data, music)
	if code, body := newBrowser(t).post(b, "/api/wifi/save", "name", "Cafe", "password", "cafe-password"); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	before := readLogins(t, data)
	b.stop()

	b = start(t, data, music)
	if got := knownNetworks(t, newBrowser(t), b); len(got) != 1 || got[0].Name != "Cafe" {
		t.Fatalf("%v", got)
	}
	if after := readLogins(t, data); !reflect.DeepEqual(after, before) {
		t.Fatalf("before %v, after %v", before, after)
	}
}
