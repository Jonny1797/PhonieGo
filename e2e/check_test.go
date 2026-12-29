package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// installed puts the program into a program folder as an installed box has
// it and returns its path. previous may be empty.
func installed(t *testing.T, version, previous string) string {
	t.Helper()
	root := t.TempDir()
	exe, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	for link, v := range map[string]string{"current": version, "previous": previous} {
		if v == "" {
			continue
		}
		writeFile(t, filepath.Join(root, "releases", v, "phoniego"), string(exe), 0o755)
		if err := os.Symlink("releases/"+v, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	// What the service runs.
	return filepath.Join(root, "current", "phoniego")
}

func TestAnInstalledBoxShowsItsVersionsAlsoWithoutThePIN(t *testing.T) {
	data, music := setup(t)
	exe := installed(t, "v1.2.0", "v1.1.0")
	b := startProgram(t, exe, data, music)
	owner := newBrowser(t)
	if code, body := owner.post(b, "/api/pin/set", "pin", testPIN); code != 200 {
		t.Fatalf("set: %d %s", code, body)
	}
	// A new client has no cookie: it is a locked browser.
	u := next(t, b.events()).Update
	if u == nil || !u.Available || u.Version != "v1.2.0" || u.Previous != "v1.1.0" || u.Operation != nil || u.Result != nil {
		t.Fatalf("update: %+v", u)
	}
}

func TestABoxWithoutAPreviousVersionShowsNone(t *testing.T) {
	data, music := setup(t)
	b := startProgram(t, installed(t, "v1.2.0", ""), data, music)
	u := next(t, b.events()).Update
	if u == nil || !u.Available || u.Version != "v1.2.0" || u.Previous != "" {
		t.Fatalf("update: %+v", u)
	}
}

func TestUpdatingIsUnavailableOutsideAnInstalledBox(t *testing.T) {
	data, music := setup(t)
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer srv.Close()
	b := start(t, data, music, "-release-url", srv.URL+"/releases")
	if u := next(t, b.events()).Update; u == nil || u.Available || u.Version != "" || u.Previous != "" {
		t.Fatalf("update: %+v", u)
	}
	if code, body := newBrowser(t).post(b, "/api/update/check"); code != http.StatusConflict {
		t.Fatalf("check: %d %s", code, body)
	}
	if asked {
		t.Fatal("the box asked for the latest release")
	}
}

// latestRelease serves the checksums of the latest finished release, as
// GitHub does, and counts how often it is asked. An empty version means that
// there is no finished release yet.
func latestRelease(t *testing.T, version string) (url string, asked *atomic.Int32) {
	t.Helper()
	asked = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if version == "" || r.URL.Path != "/releases/latest/download/SHA256SUMS" {
			http.NotFound(w, r)
			return
		}
		sum := strings.Repeat("0", 64)
		fmt.Fprintf(w, "%s  mpd-0.24-abc123_linux_arm64.tar.xz\n%s  phoniego-%s_linux_arm64\n", sum, sum, version)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/releases", asked
}

type checkAnswer struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	NotesURL string `json:"notes_url"`
}

// check asks the box for a newer release, as the settings screen does.
func check(t *testing.T, br *browser, b *box) checkAnswer {
	t.Helper()
	code, body := br.post(b, "/api/update/check")
	var a checkAnswer
	if err := json.Unmarshal([]byte(body), &a); code != 200 || err != nil {
		t.Fatalf("check: %d %s", code, body)
	}
	return a
}

// checkBox is an installed box whose releases are at url.
func checkBox(t *testing.T, running, url string) *box {
	t.Helper()
	data, music := setup(t)
	writeCards(t, data, storyCard)
	return startProgram(t, installed(t, running, ""), data, music, "-release-url", url)
}

func TestCheckingOffersOnlyANewerRelease(t *testing.T) {
	for _, c := range []struct {
		running, latest string
		offered         bool
	}{
		{"v1.2.0", "v1.3.0", true},
		{"v1.9.0", "v1.10.0", true},
		{"v1.2.0", "v2.0.0", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.2.0", "v1.1.9", false},
		{"v1.2.0", "", false},
		// A finished release is newer than its own pre-releases.
		{"v1.2.0-rc.1", "v1.2.0", true},
		{"v1.2.0-rc.1", "v1.1.0", false},
		{"v1.2.0-rc.10", "v1.2.0-rc.9", false},
		// Not a version, such as a local build.
		{"dev", "v0.1.0", true},
		{"v1", "v0.1.0", true},
		{"dev", "", false},
	} {
		t.Run(c.running+" "+c.latest, func(t *testing.T) {
			url, _ := latestRelease(t, c.latest)
			b := checkBox(t, c.running, url)
			want := checkAnswer{Status: "up_to_date"}
			if c.offered {
				want = checkAnswer{Status: "available", Version: c.latest, NotesURL: url + "/tag/" + c.latest}
			}
			if got := check(t, newBrowser(t), b); got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			// Nothing is installed by a check.
			if u := next(t, b.events()).Update; u.Version != c.running {
				t.Fatalf("update: %+v", u)
			}
		})
	}
}

func TestTheBoxAsksForTheLatestReleaseOnlyWhenAsked(t *testing.T) {
	url, asked := latestRelease(t, "v1.3.0")
	b := checkBox(t, "v1.2.0", url)
	br := newBrowser(t)
	// What a client does that opens the web UI and its settings.
	next(t, b.events())
	for _, p := range []string{"/", "/api/pin", "/api/cards"} {
		br.get(b, p)
	}
	advance(b, "25h")
	if n := asked.Load(); n != 0 {
		t.Fatalf("asked %d times by itself", n)
	}
	check(t, br, b)
	if n := asked.Load(); n != 1 {
		t.Fatalf("asked %d times", n)
	}
}

func TestCheckingWithoutAConnectionSaysSo(t *testing.T) {
	b := checkBox(t, "v1.2.0", fmt.Sprintf("http://127.0.0.1:%d/releases", freePort(t)))
	if got := check(t, newBrowser(t), b); got != (checkAnswer{Status: "no_connection"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestACheckThatGetsAnErrorFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limit", http.StatusForbidden)
	}))
	defer srv.Close()
	b := checkBox(t, "v1.2.0", srv.URL+"/releases")
	if got := check(t, newBrowser(t), b); got != (checkAnswer{Status: "failed"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCardsAndButtonsWorkWhileACheckRunsWhichEndsAfter15Seconds(t *testing.T) {
	asked := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-release // never answers
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) }) // runs first
	data, music := setup(t)
	writeCards(t, data, storyCard)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"buttons":[{"name":"pp","pin":13,"short":"play_pause"}]}`)
	b := startProgram(t, installed(t, "v1.2.0", ""), data, music, "-release-url", srv.URL+"/releases")
	ev := b.events()
	start := time.Now()
	answer := make(chan string, 1)
	go func() {
		resp, err := http.Post(b.base+"/api/update/check", "", nil)
		if err != nil {
			answer <- err.Error()
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		answer <- string(body)
	}()
	<-asked
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	b.post("/dev/press", "name", "pp")
	b.post("/dev/release", "name", "pp")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	select {
	case a := <-answer:
		t.Fatalf("the check ended early: %s", a)
	default:
	}
	select {
	case a := <-answer:
		if !strings.Contains(a, `"no_connection"`) || time.Since(start) > 17*time.Second {
			t.Fatalf("after %v: %s", time.Since(start), a)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the check doesn't end")
	}
}

func TestCheckingWorksWhileTheSettingsFileIsInvalid(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1, oops`)
	url, _ := latestRelease(t, "v1.3.0")
	b := startProgram(t, installed(t, "v1.2.0", ""), data, music, "-release-url", url)
	if s := next(t, b.events()); s.SettingsError == "" || s.Update == nil || !s.Update.Available {
		t.Fatalf("state: %+v", s)
	}
	if got := check(t, newBrowser(t), b); got.Status != "available" || got.Version != "v1.3.0" {
		t.Fatalf("got %+v", got)
	}
}

func TestOtherWebsitesCantCheckOrInstall(t *testing.T) {
	url, asked := latestRelease(t, "v1.3.0")
	b := checkBox(t, "v1.2.0", url)
	for _, c := range [][3]string{
		{"/api/update/check", "Origin", "http://evil.example"}, {"/api/update/check", "Sec-Fetch-Site", "cross-site"},
		{"/api/update/install", "Origin", "http://evil.example"}, {"/api/update/install", "Sec-Fetch-Site", "cross-site"},
		{"/api/update/dismiss", "Sec-Fetch-Site", "cross-site"},
		{"/api/update/rollback", "Origin", "http://evil.example"}, {"/api/update/rollback", "Sec-Fetch-Site", "cross-site"},
	} {
		path, header, value := c[0], c[1], c[2]
		req, _ := http.NewRequest("POST", b.base+path, strings.NewReader("version=v1.3.0"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set(header, value)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s: %d", path, header, resp.StatusCode)
		}
	}
	if n := asked.Load(); n != 0 {
		t.Fatalf("asked %d times", n)
	}
}
