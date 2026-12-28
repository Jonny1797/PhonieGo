package e2e

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// postBody posts a form and returns the status and body.
func postBody(t *testing.T, b *box, path string, kv ...string) (int, string) {
	t.Helper()
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	resp, err := http.PostForm(b.base+path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func readSettings(t *testing.T, data string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(data, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSettingsCanBeChangedWithoutInterruptingPlayback(t *testing.T) {
	b, data, ev := idleBox(t, "")
	playing(t, b, ev)
	b.post("/api/settings", "card_mode", "tap", "startup_volume", "25", "max_volume", "60",
		"idle_shutdown_minutes", "10", "startup_sound", "true", "language", "de")
	s := waitFor(t, ev, "new settings", func(s state) bool { return s.Language == "de" })
	if s.CardMode != "tap" || s.StartupVolume != 25 || s.MaxVolume != 60 || s.IdleShutdownMinutes != 10 || !s.StartupSound {
		t.Fatalf("state: %+v", s)
	}
	if s.Playback != "play" {
		t.Fatalf("playback was interrupted: %+v", s)
	}
	got := readSettings(t, data)
	for _, want := range []string{`"card_mode": "tap"`, `"startup_volume": 25`, `"max_volume": 60`,
		`"idle_shutdown_minutes": 10`, `"startup_sound": true`, `"language": "de"`} {
		if !strings.Contains(got, want) {
			t.Errorf("settings file lacks %s:\n%s", want, got)
		}
	}
	// The settings survive a restart, and the file is still valid for the box.
	b.stop()
	b2 := start(t, data, filepath.Join(filepath.Dir(data), "music"))
	s = next(t, b2.events())
	if s.SettingsError != "" || s.Language != "de" || s.MaxVolume != 60 {
		t.Fatalf("after restart: %+v", s)
	}
}

func TestChangingOneSettingLeavesTheOthers(t *testing.T) {
	b, data, ev := idleBox(t, `"idle_shutdown_minutes":7`)
	b.post("/api/settings", "max_volume", "70")
	s := waitFor(t, ev, "max volume", func(s state) bool { return s.MaxVolume == 70 })
	if s.IdleShutdownMinutes != 7 || s.StartupVolume != 30 || s.CardMode != "hold" {
		t.Fatalf("state: %+v", s)
	}
	if !strings.Contains(readSettings(t, data), `"idle_shutdown_minutes": 7`) {
		t.Fatal("other settings were lost")
	}
}

func TestLoweringTheMaximumVolumeLowersTheVolume(t *testing.T) {
	b, _, ev := idleBox(t, `"startup_volume":50,"max_volume":80`)
	b.post("/api/settings", "startup_volume", "20", "max_volume", "40")
	waitFor(t, ev, "max 40", func(s state) bool { return s.MaxVolume == 40 && s.Volume == 40 })
}

func TestInvalidSettingsAreRefusedAsAWhole(t *testing.T) {
	b, data, _ := idleBox(t, "")
	before := readSettings(t, data)
	for name, kv := range map[string][]string{
		"max over 100":              {"max_volume", "101"},
		"startup above max":         {"startup_volume", "90"},
		"max below startup":         {"max_volume", "10"},
		"negative idle":             {"idle_shutdown_minutes", "-1"},
		"no number":                 {"startup_volume", "loud"},
		"card mode":                 {"card_mode", "swipe"},
		"language":                  {"language", "fr"},
		"startup sound":             {"startup_sound", "maybe"},
		"one bad value spoils all":  {"card_mode", "tap", "language", "fr"},
		"unknown setting":           {"buttons", "[]"},
		"nothing to change":         {},
		"empty number":              {"max_volume", ""},
		"startup above the new max": {"startup_volume", "30", "max_volume", "20"},
	} {
		if code, body := postBody(t, b, "/api/settings", kv...); code != 400 {
			t.Errorf("%s: status %d (%s)", name, code, body)
		}
	}
	if got := readSettings(t, data); got != before {
		t.Fatalf("the file changed:\n%s", got)
	}
}

func TestLanguageCanBeSetBackToTheBrowsersLanguage(t *testing.T) {
	b, _, _ := idleBox(t, `"language":"en"`)
	ev := b.events()
	if s := next(t, ev); s.Language != "en" {
		t.Fatalf("language %q", s.Language)
	}
	b.post("/api/settings", "language", "")
	waitFor(t, ev, "browser language", func(s state) bool { return s.Language == "" })
}

func TestSettingsAreNotSavedOverAnInvalidHandEditedFile(t *testing.T) {
	data, music := setup(t)
	bad := `{"version":1,"startup_volume":25, oops`
	writeSettings(t, data, bad)
	b := start(t, data, music)
	s := next(t, b.events())
	if s.SettingsError == "" {
		t.Fatalf("no error in the state: %+v", s)
	}
	if code, _ := postBody(t, b, "/api/settings", "max_volume", "70"); code != http.StatusConflict {
		t.Fatalf("status %d", code)
	}
	if got := readSettings(t, data); got != bad {
		t.Fatalf("the edited file changed: %s", got)
	}
}

func TestSettingsFromAnotherWebsiteAreRefused(t *testing.T) {
	b, _, _ := idleBox(t, "")
	req, _ := http.NewRequest("POST", b.base+"/api/settings", strings.NewReader("max_volume=10"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestStartupSoundCanBeSwitchedOff(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":20,"max_volume":50,"startup_sound":true}`)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "startup sound", func(s state) bool { return s.Starting })
	b.post("/api/settings", "startup_sound", "false")
	b.stop()
	b = start(t, data, music)
	s := next(t, b.events())
	if s.Starting || s.StartupSound {
		t.Fatalf("the startup sound played: %+v", s)
	}
}

func logOf(t *testing.T, b *box) (http.Header, string) {
	t.Helper()
	resp, err := http.Get(b.base + "/api/log")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.Header, string(body)
}

func TestTheLogCanBeDownloaded(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_sound":false,"idle_shutdown_minutes":-3}`) // logs a settings problem
	b := start(t, data, music)
	next(t, b.events())
	h, body := logOf(t, b)
	if !strings.Contains(body, "idle_shutdown_minutes") {
		t.Fatalf("the log lacks the settings problem:\n%s", body)
	}
	if !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || !strings.Contains(h.Get("Content-Disposition"), "attachment") {
		t.Fatalf("headers %v", h)
	}
}

func TestTheLogInMemoryHasASizeLimitAndKeepsTheEnd(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_sound":false,"idle_shutdown_minutes":-3}`)
	b := start(t, data, music, "-log-bytes", "40")
	next(t, b.events())
	_, body := logOf(t, b)
	if len(body) == 0 || len(body) > 40 {
		t.Fatalf("log of %d bytes: %q", len(body), body)
	}
}
