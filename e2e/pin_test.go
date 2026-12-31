package e2e

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testPIN = "246813"

// browser is a client with its own cookies, like one browser of the house.
type browser struct {
	t *testing.T
	c *http.Client
}

func newBrowser(t *testing.T) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, c: &http.Client{Jar: jar}}
}

func (br *browser) do(method, base, path string, kv ...string) (int, string) {
	br.t.Helper()
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	var body io.Reader
	if method == "POST" {
		body = strings.NewReader(v.Encode())
	} else if len(kv) > 0 {
		path += "?" + v.Encode()
	}
	req, _ := http.NewRequest(method, base+path, body)
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := br.c.Do(req)
	if err != nil {
		br.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (br *browser) post(b *box, path string, kv ...string) (int, string) {
	br.t.Helper()
	return br.do("POST", b.base, path, kv...)
}

func (br *browser) get(b *box, path string, kv ...string) (int, string) {
	br.t.Helper()
	return br.do("GET", b.base, path, kv...)
}

func (br *browser) unlock(b *box, pin string) {
	br.t.Helper()
	if code, body := br.post(b, "/api/pin/unlock", "pin", pin); code != 200 {
		br.t.Fatalf("unlock: %d %s", code, body)
	}
}

// pinBox starts a box with cards and music and sets the PIN through the
// web API, as the settings screen does. The returned browser is unlocked.
func pinBox(t *testing.T) (*box, string, *browser, <-chan state) {
	t.Helper()
	b, data, ev := idleBox(t, "")
	owner := newBrowser(t)
	if code, body := owner.post(b, "/api/pin/set", "pin", testPIN); code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	waitFor(t, ev, "pin set", func(s state) bool { return s.PinSet })
	return b, data, owner, ev
}

// protectedRequests is every request that needs the PIN. Values only have to
// be well formed enough to get past the PIN check.
var protectedRequests = []struct{ method, path string }{
	{"POST", "/api/cards/save"},
	{"POST", "/api/cards/register"},
	{"POST", "/api/cards/remove"},
	{"POST", "/api/assign/start"},
	{"POST", "/api/assign/update"},
	{"POST", "/api/assign/confirm"},
	{"POST", "/api/assign/cancel"},
	{"POST", "/api/checking/start"},
	{"POST", "/api/checking/stop"},
	{"POST", "/api/upload"},
	{"POST", "/api/library/delete"},
	{"POST", "/api/rescan"},
	{"POST", "/api/settings"},
	{"POST", "/api/card-mode"},
	{"POST", "/api/idle-shutdown"},
	{"GET", "/api/log"},
	{"GET", "/api/wifi/known"},
	{"POST", "/api/wifi/forget"},
	{"GET", "/api/wifi/nearby"},
	{"POST", "/api/wifi/save"},
	{"POST", "/api/wifi/hotspot"},
	{"POST", "/api/wifi/join"},
	{"POST", "/api/wifi/join/dismiss"},
	{"POST", "/api/pin/set"},
	{"POST", "/api/pin/remove"},
	{"POST", "/api/update/check"},
	{"POST", "/api/update/install"},
	{"POST", "/api/update/rollback"},
	{"POST", "/api/command?name=shutdown"},
}

func TestNothingIsProtectedWithoutAPIN(t *testing.T) {
	b, _, _ := idleBox(t, "")
	br := newBrowser(t)
	if code, body := br.get(b, "/api/pin"); code != 200 || !strings.Contains(body, `"unlocked":true`) || !strings.Contains(body, `"set":false`) {
		t.Fatalf("status: %d %s", code, body)
	}
	if code, _ := br.post(b, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("settings: %d", code)
	}
}

func TestEveryProtectedRequestIsRefusedFromALockedBrowser(t *testing.T) {
	b, data, owner, _ := pinBox(t)
	locked := newBrowser(t)
	wrong := newBrowser(t)
	wrong.c.Jar.SetCookies(mustURL(b.base), []*http.Cookie{{Name: "phoniego_unlock", Value: "0123456789abcdef"}})
	for _, r := range protectedRequests {
		for who, br := range map[string]*browser{"locked": locked, "wrong token": wrong} {
			code, body := br.do(r.method, b.base, r.path)
			if code != http.StatusForbidden || !strings.Contains(body, "pin_required") {
				t.Errorf("%s %s (%s): %d %s", r.method, r.path, who, code, body)
			}
		}
		// The unlocked browser gets past the PIN (whatever else the box says).
		if r.path == "/api/pin/set" || r.path == "/api/pin/remove" || strings.Contains(r.path, "shutdown") {
			continue
		}
		if code, _ := owner.do(r.method, b.base, r.path); code == http.StatusForbidden {
			t.Errorf("%s %s refused for the unlocked browser", r.method, r.path)
		}
	}
	// A refused request changed nothing.
	if s := readSettings(t, data); !strings.Contains(s, `"pin_hash"`) {
		t.Fatalf("the PIN is gone: %s", s)
	}
	if code, _ := locked.post(b, "/api/command", "name", "shutdown"); code != http.StatusForbidden {
		t.Fatalf("shutdown: %d", code)
	}
	notPoweredOff(t, b, data)
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func TestRefusedRequestsDoNothing(t *testing.T) {
	b, data, _, ev := pinBox(t)
	locked := newBrowser(t)
	before := readSettings(t, data)
	locked.post(b, "/api/settings", "max_volume", "10")
	locked.post(b, "/api/pin/remove")
	locked.post(b, "/api/cards/remove", "id", "04A1")
	if got := readSettings(t, data); got != before {
		t.Fatalf("settings changed:\n%s", got)
	}
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "the card still plays", func(s state) bool { return s.Playback == "play" && s.MaxVolume == 80 })
}

func TestPlaybackVolumeBrowsingAndSearchNeedNoPIN(t *testing.T) {
	b, _, _, ev := pinBox(t)
	locked := newBrowser(t)
	for _, p := range []string{"/api/library/folders", "/api/library/albums", "/api/library/browse", "/api/library/search?q=story",
		"/api/cards", "/api/pin", "/api/library/songs?folder=Story"} {
		if code, body := locked.get(b, p); code != 200 {
			t.Errorf("GET %s: %d %s", p, code, body)
		}
	}
	if code, body := locked.post(b, "/api/play", "folder", "Story"); code != 200 {
		t.Fatalf("play: %d %s", code, body)
	}
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	for _, c := range []string{"play_pause", "volume_up", "next", "previous", "volume_down"} {
		if code, body := locked.post(b, "/api/command", "name", c); code != 200 {
			t.Errorf("command %s: %d %s", c, code, body)
		}
	}
	if code, body := locked.post(b, "/api/volume", "value", "20"); code != 200 {
		t.Fatalf("volume: %d %s", code, body)
	}
	waitFor(t, ev, "volume 20", func(s state) bool { return s.Volume == 20 })
	if code, _ := locked.post(b, "/api/seek", "value", "3"); code != 200 {
		t.Fatalf("seek: %d", code)
	}
}

func TestUnlockingWithThePIN(t *testing.T) {
	b, _, _, _ := pinBox(t)
	br := newBrowser(t)
	if code, _ := br.post(b, "/api/pin/unlock", "pin", "000000"); code != http.StatusForbidden {
		t.Fatalf("wrong PIN: %d", code)
	}
	if code, _ := br.post(b, "/api/settings", "max_volume", "70"); code != http.StatusForbidden {
		t.Fatalf("still locked: %d", code)
	}
	br.unlock(b, testPIN)
	if code, body := br.get(b, "/api/pin"); !strings.Contains(body, `"unlocked":true`) || code != 200 {
		t.Fatalf("status: %s", body)
	}
	if code, body := br.post(b, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("unlocked: %d %s", code, body)
	}
	br.post(b, "/api/pin/lock")
	if code, _ := br.post(b, "/api/settings", "max_volume", "60"); code != http.StatusForbidden {
		t.Fatalf("after locking: %d", code)
	}
}

func TestABrowserStaysUnlockedAfterARestart(t *testing.T) {
	b, data, owner, _ := pinBox(t)
	other := newBrowser(t)
	other.unlock(b, testPIN)
	b.stop()
	b2 := start(t, data, filepath.Join(filepath.Dir(data), "music"))
	next(t, b2.events())
	for _, br := range []*browser{owner, other} {
		if code, body := br.post(b2, "/api/settings", "max_volume", "70"); code != 200 {
			t.Fatalf("after restart: %d %s", code, body)
		}
	}
	if code, _ := newBrowser(t).post(b2, "/api/settings", "max_volume", "60"); code != http.StatusForbidden {
		t.Fatalf("a new browser is locked: %d", code)
	}
}

func TestChangingThePINLocksTheOtherBrowsers(t *testing.T) {
	b, _, owner, _ := pinBox(t)
	other := newBrowser(t)
	other.unlock(b, testPIN)
	if code, body := owner.post(b, "/api/pin/set", "pin", "9753"); code != 200 {
		t.Fatalf("change: %d %s", code, body)
	}
	if code, _ := other.post(b, "/api/settings", "max_volume", "70"); code != http.StatusForbidden {
		t.Fatalf("the other browser stays unlocked: %d", code)
	}
	if code, _ := other.post(b, "/api/pin/unlock", "pin", testPIN); code != http.StatusForbidden {
		t.Fatalf("the old PIN works: %d", code)
	}
	other.unlock(b, "9753")
	if code, _ := other.post(b, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("new PIN: %d", code)
	}
	if code, _ := owner.post(b, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("the browser that changed it must stay unlocked: %d", code)
	}
}

func TestWrongAttemptsAreSlowedDown(t *testing.T) {
	b, _, _, _ := pinBox(t)
	br := newBrowser(t)
	for i := 0; i < 3; i++ {
		if code, _ := br.post(b, "/api/pin/unlock", "pin", "111111"); code != http.StatusForbidden {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	// Now even the right PIN has to wait.
	code, body := br.post(b, "/api/pin/unlock", "pin", testPIN)
	if code != http.StatusTooManyRequests || !strings.Contains(body, `"retry_after":5`) {
		t.Fatalf("right PIN while slowed down: %d %s", code, body)
	}
	advance(b, "4s")
	if code, _ := br.post(b, "/api/pin/unlock", "pin", testPIN); code != http.StatusTooManyRequests {
		t.Fatalf("too early: %d", code)
	}
	advance(b, "1s")
	// A wrong attempt after the wait doubles it.
	if code, _ := br.post(b, "/api/pin/unlock", "pin", "222222"); code != http.StatusForbidden {
		t.Fatalf("wrong again: %d", code)
	}
	advance(b, "9s")
	if code, _ := br.post(b, "/api/pin/unlock", "pin", testPIN); code != http.StatusTooManyRequests {
		t.Fatalf("the wait doubled to 10 s: %d", code)
	}
	advance(b, "1s")
	br.unlock(b, testPIN)
	// Success starts over.
	for i := 0; i < 2; i++ {
		br.post(b, "/api/pin/unlock", "pin", "333333")
	}
	br.unlock(b, testPIN)
}

func TestWrongAttemptsAtTheSameTimeAreSlowedDownToo(t *testing.T) {
	b, _, _, _ := pinBox(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	wrong := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := newBrowser(t).post(b, "/api/pin/unlock", "pin", fmt.Sprintf("%06d", i))
			if code == http.StatusForbidden {
				mu.Lock()
				wrong++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wrong > 3 {
		t.Fatalf("%d PINs were tried before the wait", wrong)
	}
}

func TestThePINIsStoredHashedAndNeverShown(t *testing.T) {
	b, data, owner, ev := pinBox(t)
	file := readSettings(t, data)
	if strings.Contains(file, testPIN) || !strings.Contains(file, `"pin_hash": "pbkdf2-sha256$`) {
		t.Fatalf("settings file:\n%s", file)
	}
	hash := strings.Split(strings.Split(file, `"pin_hash": "`)[1], `"`)[0]
	_ = ev
	owner.unlock(b, testPIN)
	// Wrong and right attempts, a change, and everything the box tells.
	owner.post(b, "/api/pin/unlock", "pin", "555555")
	owner.post(b, "/api/pin/set", "pin", "7777")
	var seen []string
	for _, p := range []string{"/api/log", "/api/pin", "/api/cards", "/api/library/folders"} {
		_, body := owner.get(b, p)
		seen = append(seen, body)
	}
	_, ownerStatus := owner.post(b, "/api/pin/set", "pin", testPIN)
	seen = append(seen, ownerStatus)
	raw := make(chan string, 1)
	go func() {
		resp, err := http.Get(b.base + "/api/events")
		if err != nil {
			raw <- ""
			return
		}
		defer resp.Body.Close()
		buf := make([]byte, 1<<16)
		n, _ := resp.Body.Read(buf)
		raw <- string(buf[:n])
	}()
	seen = append(seen, <-raw)
	for _, body := range seen {
		for _, secret := range []string{testPIN, "555555", "7777", hash, "pbkdf2"} {
			if strings.Contains(body, secret) {
				t.Errorf("%q appears in:\n%s", secret, body)
			}
		}
	}
	_, logText := owner.get(b, "/api/log")
	if strings.Contains(logText, "555555") {
		t.Errorf("the log has a PIN")
	}
}

func TestPINsHave4To8Digits(t *testing.T) {
	b, data, _ := idleBox(t, "")
	for _, p := range []string{"", "123", "123456789", "12a4", "abcd", "12 34", "-1234"} {
		if code, _ := postBody(t, b, "/api/pin/set", "pin", p); code != http.StatusBadRequest {
			t.Errorf("PIN %q: status %d", p, code)
		}
	}
	if strings.Contains(readSettings(t, data), "pin_hash") {
		t.Fatal("a refused PIN was stored")
	}
	owner := newBrowser(t)
	for _, p := range []string{"1234", "12345678"} {
		if code, _ := owner.post(b, "/api/pin/set", "pin", p); code != 200 {
			t.Errorf("PIN %q: status %d", p, code)
		}
		owner.post(b, "/api/pin/remove")
	}
}

func TestThePINCanBeRemovedInTheSettings(t *testing.T) {
	b, _, owner, ev := pinBox(t)
	if code, _ := newBrowser(t).post(b, "/api/pin/remove"); code != http.StatusForbidden {
		t.Fatalf("locked browser removed the PIN: %d", code)
	}
	if code, body := owner.post(b, "/api/pin/remove"); code != 200 {
		t.Fatalf("remove: %d %s", code, body)
	}
	waitFor(t, ev, "no PIN", func(s state) bool { return !s.PinSet })
	if code, _ := newBrowser(t).post(b, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("open again: %d", code)
	}
}

func TestAForgottenPINCanBeRemovedOverSSH(t *testing.T) {
	b, data, _, _ := pinBox(t)
	b.stop()
	// What the owner does over SSH: delete the line and restart.
	path := filepath.Join(data, "settings.json")
	var kept []string
	for _, l := range strings.Split(readSettings(t, data), "\n") {
		if !strings.Contains(l, "pin_hash") {
			kept = append(kept, l)
		}
	}
	text := strings.Join(kept, "\n")
	// The line before it ended with a comma.
	text = strings.Replace(text, ",\n}", "\n}", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	b2 := start(t, data, filepath.Join(filepath.Dir(data), "music"))
	s := next(t, b2.events())
	if s.SettingsError != "" || s.PinSet {
		t.Fatalf("state: %+v", s)
	}
	if code, _ := newBrowser(t).post(b2, "/api/settings", "max_volume", "70"); code != 200 {
		t.Fatalf("settings: %d", code)
	}
}

func TestAPINHashThatIsNotOneIsRefusedAtStart(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"pin_hash":"1234"}`)
	b := start(t, data, music)
	if s := next(t, b.events()); !strings.Contains(s.SettingsError, "pin_hash") {
		t.Fatalf("state: %+v", s)
	}
}

func TestThePINCantBeSetWhileTheSettingsFileIsInvalid(t *testing.T) {
	data, music := setup(t)
	bad := `{"version":1, oops`
	writeSettings(t, data, bad)
	b := start(t, data, music)
	next(t, b.events())
	if code, _ := postBody(t, b, "/api/pin/set", "pin", "1234"); code != http.StatusConflict {
		t.Fatalf("status %d", code)
	}
	if readSettings(t, data) != bad {
		t.Fatal("the edited file changed")
	}
}
