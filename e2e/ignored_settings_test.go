package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLastWorking(t *testing.T, data, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(data, "settings.last-working.json"), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A newer version's field in both files must not cost the box its settings.
func TestUnknownFieldsInBothFilesAreIgnoredAndTheRestApplies(t *testing.T) {
	data, music := setup(t)
	file := `{"version":1,"startup_volume":25,"max_volume":40,"startup_sound":false,"min_volume":5,"Language":"en",
 "buttons":[{"name":"vol","pin":5,"short":"volume_up","colour":"red"}],
 "combinations":[{"buttons":["vol","vol2"],"short":"play_pause","tint":1}]}`
	file = strings.Replace(file, `"buttons":[{`, `"buttons":[{"name":"vol2","pin":6},{`, 1)
	writeSettings(t, data, file)
	writeLastWorking(t, data, file)
	b := start(t, data, music)
	ev := b.events()
	s := next(t, ev)
	if s.SettingsError != "" || s.MaxVolume != 40 || s.Volume != 25 || s.Language != "en" {
		t.Fatalf("settings not applied: %+v", s)
	}
	if s.SettingsIgnored == nil {
		t.Fatal("no warning")
	}
	var got []string
	for _, f := range s.SettingsIgnored.Fields {
		got = append(got, f.Button+"|"+f.Combination+"|"+f.Name)
	}
	has := func(x string) bool {
		for _, g := range got {
			if g == x {
				return true
			}
		}
		return false
	}
	for _, x := range []string{"||min_volume", "vol||colour", "|vol+vol2|tint"} {
		if !has(x) {
			t.Errorf("%q not named in %v", x, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("fields: %v", got)
	}
	// The known field in other case works and isn't named; the button works.
	tapButton(b, "vol")
	waitFor(t, ev, "volume 30", func(s state) bool { return s.Volume == 30 })
	if got := readSettings(t, data); got != file {
		t.Fatalf("starting changed settings.json:\n%s", got)
	}
}

func TestUnknownFieldsKeepThePinAndTheirNamesAreLoggedWithoutValues(t *testing.T) {
	b, data, owner, _ := pinBox(t)
	b.stop()
	// A typo with a secret-looking value, next to the PIN the box saved.
	file := strings.Replace(readSettings(t, data), "{", `{"max_volum":"hunter2",`, 1)
	writeSettings(t, data, file)
	writeLastWorking(t, data, file)
	b2 := start(t, data, filepath.Join(filepath.Dir(data), "music"))
	s := next(t, b2.events())
	if s.SettingsError != "" || !s.PinSet {
		t.Fatalf("the PIN was lost: %+v", s)
	}
	if s.SettingsIgnored == nil || len(s.SettingsIgnored.Fields) != 1 || s.SettingsIgnored.Fields[0].Name != "max_volum" {
		t.Fatalf("warning: %+v", s.SettingsIgnored)
	}
	// Changes are still refused without the PIN.
	if code, _ := postBody(t, b2, "/api/settings", "max_volume", "70"); code != http.StatusForbidden {
		t.Fatalf("status %d", code)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "hunter2") {
		t.Fatalf("a value is in the state: %s", raw)
	}
	if code, text := owner.get(b2, "/api/log"); code != 200 || !strings.Contains(text, "max_volum") || strings.Contains(text, "hunter2") {
		t.Fatalf("log (%d): %s", code, text)
	}
}

func TestLastWorkingCopyWithAnUnknownFieldIsUsedWhenTheFileIsBroken(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1, oops`)
	writeLastWorking(t, data, `{"version":1,"startup_sound":false,"max_volume":55,"future":1}`)
	b := start(t, data, music)
	s := next(t, b.events())
	if s.MaxVolume != 55 || !strings.Contains(s.SettingsError, "using the last working settings") {
		t.Fatalf("%+v", s)
	}
	if s.SettingsIgnored != nil {
		t.Fatalf("only the error is shown: %+v", s.SettingsIgnored)
	}
}

func TestUnknownCommandsAreIgnoredWithTheirButton(t *testing.T) {
	data, music := setup(t)
	file := `{"version":1,"startup_sound":false,
 "buttons":[{"name":"x","pin":5,"short":"explode","long":"volume_up"},{"name":"y","pin":6,"long":"teleport"}],
 "combinations":[{"buttons":["x","y"],"short":"play_pause","long":"sleep_timer"}]}`
	writeSettings(t, data, file)
	writeLastWorking(t, data, file)
	b := start(t, data, music)
	ev := b.events()
	s := next(t, ev)
	if s.SettingsError != "" || s.SettingsIgnored == nil {
		t.Fatalf("%+v", s)
	}
	var got []string
	for _, c := range s.SettingsIgnored.Commands {
		got = append(got, c.Button+"|"+c.Combination+"|"+c.Press+"|"+c.Command)
	}
	if strings.Join(got, ",") != "x||short|explode,y||long|teleport,|x+y|long|sleep_timer" {
		t.Fatalf("commands: %v", got)
	}
	// The short press of x does nothing, its long press still works.
	tapButton(b, "x")
	press(b, "x")
	b.post("/dev/clock", "advance", "1500ms")
	waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
	release(b, "x")
}

func TestASettingCanBeSavedWhileThereIsAWarningAndTheWarningGoes(t *testing.T) {
	data, music := setup(t)
	file := `{"version":1,"startup_sound":false,"future":true,"buttons":[{"name":"x","pin":5,"short":"explode"}]}`
	writeSettings(t, data, file)
	writeLastWorking(t, data, file)
	b := start(t, data, music)
	ev := b.events()
	if s := next(t, ev); s.SettingsIgnored == nil {
		t.Fatal("no warning")
	}
	b.post("/api/settings", "max_volume", "70")
	waitFor(t, ev, "no warning", func(s state) bool { return s.MaxVolume == 70 && s.SettingsIgnored == nil })
	if got := readSettings(t, data); strings.Contains(got, "future") || strings.Contains(got, "explode") || !strings.Contains(got, `"max_volume": 70`) {
		t.Fatalf("saved file: %s", got)
	}
	b.stop()
	b2 := start(t, data, music)
	if s := next(t, b2.events()); s.SettingsIgnored != nil || s.SettingsError != "" || s.MaxVolume != 70 {
		t.Fatalf("after a restart: %+v", s)
	}
}

func TestFilesWithoutUnknownThingsGiveNoWarningAndMissingFieldsGetDefaults(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_sound":false,"buttons":[{"name":"x","pin":5,"short":"volume_up"}]}`)
	b := start(t, data, music)
	s := next(t, b.events())
	if s.SettingsIgnored != nil || s.SettingsError != "" || s.MaxVolume != 80 || s.Volume != 30 {
		t.Fatalf("%+v", s)
	}
}

func TestOtherInvalidFilesAreStillRefusedEvenWithUnknownFields(t *testing.T) {
	for name, file := range map[string]string{
		"version":     `{"version":2,"future":1}`,
		"bad value":   `{"version":1,"future":1,"max_volume":500}`,
		"text after":  `{"version":1,"future":1} x`,
		"bad command": `{"version":1,"buttons":[{"name":"x","pin":99,"short":"explode"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			data, music := setup(t)
			writeSettings(t, data, file)
			b := start(t, data, music)
			s := next(t, b.events())
			if s.SettingsError == "" || s.SettingsIgnored != nil {
				t.Fatalf("%+v", s)
			}
		})
	}
}

func TestSettingsRequestsStillRefuseUnknownFields(t *testing.T) {
	b, _, _ := idleBox(t, "")
	if code, body := postBody(t, b, "/api/settings", "max_volume", "70", "future", "1"); code != 400 {
		t.Fatalf("status %d (%s)", code, body)
	}
}
