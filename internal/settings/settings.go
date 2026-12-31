// Package settings reads the hand-editable settings file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/Jonny1797/PhonieGo/internal/pin"
	"github.com/Jonny1797/PhonieGo/internal/store"
)

const formatVersion = 1

// Settings are the box's settings.
type Settings struct {
	Version       int  `json:"version"`
	StartupVolume int  `json:"startup_volume"`
	MaxVolume     int  `json:"max_volume"`
	StartupSound  bool `json:"startup_sound"`
	// CardMode is "hold" or "tap".
	CardMode string `json:"card_mode"`
	// IdleShutdownMinutes is how long the box may be idle before it shuts
	// down. 0 turns that off.
	IdleShutdownMinutes int `json:"idle_shutdown_minutes"`
	// Language is "de" or "en", or empty for the browser's language.
	Language string `json:"language"`
	// LongPressMS is how long a button is held for a long press.
	LongPressMS int `json:"long_press_ms"`
	// PinHash is the hashed PIN that protects changes in the web UI, empty
	// for none. To remove a forgotten PIN, delete this line and restart.
	PinHash string `json:"pin_hash,omitempty"`
	// Buttons and Combinations may be empty: a box without buttons works.
	Buttons      []Button      `json:"buttons"`
	Combinations []Combination `json:"combinations"`
}

// Button is a physical button on a GPIO pin (BCM numbering), connected between
// the pin and ground. Short and Long are commands, either may be empty.
type Button struct {
	Name  string `json:"name"`
	Pin   int    `json:"pin"`
	Short string `json:"short,omitempty"`
	Long  string `json:"long,omitempty"`
}

// Combination is two or more buttons pressed together.
type Combination struct {
	Buttons []string `json:"buttons"`
	Short   string   `json:"short,omitempty"`
	Long    string   `json:"long,omitempty"`
}

// Card modes.
const (
	HoldMode = "hold"
	TapMode  = "tap"
)

// Defaults are used without a settings file.
func Defaults() Settings {
	return Settings{Version: formatVersion, StartupVolume: 30, MaxVolume: 80, StartupSound: true, CardMode: HoldMode, IdleShutdownMinutes: 30, LongPressMS: 1000}
}

// Ignored lists what a settings file contained that this version doesn't
// know: typos in a hand-edited file, or fields and commands of a newer
// version. They are ignored, and only their names are kept, never values.
type Ignored struct {
	Fields   []IgnoredField   `json:"fields,omitempty"`
	Commands []IgnoredCommand `json:"commands,omitempty"`
}

// IgnoredField is an unknown field. Button or Combination (its buttons joined
// by "+") say where it was found; both are empty for the top level.
type IgnoredField struct {
	Button      string `json:"button,omitempty"`
	Combination string `json:"combination,omitempty"`
	Name        string `json:"name"`
}

// IgnoredCommand is an unknown command of a button or a combination. Press
// is "short" or "long".
type IgnoredCommand struct {
	Button      string `json:"button,omitempty"`
	Combination string `json:"combination,omitempty"`
	Press       string `json:"press"`
	Command     string `json:"command"`
}

// Empty reports whether nothing was ignored.
func (i Ignored) Empty() bool { return len(i.Fields) == 0 && len(i.Commands) == 0 }

// String describes what was ignored, for the log.
func (i Ignored) String() string {
	where := func(b, c string) string {
		switch {
		case b != "":
			return fmt.Sprintf("button %q: ", b)
		case c != "":
			return fmt.Sprintf("combination %q: ", c)
		}
		return ""
	}
	var parts []string
	for _, f := range i.Fields {
		parts = append(parts, where(f.Button, f.Combination)+"field "+f.Name)
	}
	for _, c := range i.Commands {
		parts = append(parts, fmt.Sprintf("%s%s press: command %q", where(c.Button, c.Combination), c.Press, c.Command))
	}
	return strings.Join(parts, "; ")
}

// jsonNames are the JSON names of the fields of t.
func jsonNames(t reflect.Type) []string {
	var names []string
	for i := 0; i < t.NumField(); i++ {
		if n, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); n != "" {
			names = append(names, n)
		}
	}
	return names
}

// unknownKeys returns the keys of obj that no known name matches. Go
// matches names regardless of case, so this does too.
func unknownKeys(obj map[string]json.RawMessage, known []string) []string {
	var out []string
	for k := range obj {
		if !slices.ContainsFunc(known, func(n string) bool { return strings.EqualFold(n, k) }) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// listAt returns the elements of the array under key (matched like Go does)
// that are objects, with their index, or nil if there is no such array.
func listAt(top map[string]json.RawMessage, key string) map[int]map[string]json.RawMessage {
	for k, raw := range top {
		if !strings.EqualFold(k, key) {
			continue
		}
		var items []map[string]json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return nil
		}
		out := map[int]map[string]json.RawMessage{}
		for i, it := range items {
			if it != nil {
				out[i] = it
			}
		}
		return out
	}
	return nil
}

// findIgnored names the unknown fields in b, which decoded into s.
func findIgnored(b []byte, s Settings) []IgnoredField {
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return nil
	}
	var out []IgnoredField
	for _, k := range unknownKeys(top, jsonNames(reflect.TypeOf(Settings{}))) {
		out = append(out, IgnoredField{Name: k})
	}
	for i, obj := range listAt(top, "buttons") {
		if i >= len(s.Buttons) {
			continue
		}
		for _, k := range unknownKeys(obj, jsonNames(reflect.TypeOf(Button{}))) {
			out = append(out, IgnoredField{Button: s.Buttons[i].Name, Name: k})
		}
	}
	for i, obj := range listAt(top, "combinations") {
		if i >= len(s.Combinations) {
			continue
		}
		for _, k := range unknownKeys(obj, jsonNames(reflect.TypeOf(Combination{}))) {
			out = append(out, IgnoredField{Combination: strings.Join(s.Combinations[i].Buttons, "+"), Name: k})
		}
	}
	slices.SortStableFunc(out, func(a, b IgnoredField) int {
		return strings.Compare(a.Button+"\x00"+a.Combination, b.Button+"\x00"+b.Combination)
	})
	return out
}

// dropUnknownCommands empties the commands of buttons and combinations that
// this version doesn't know, so that press does nothing.
func dropUnknownCommands(s *Settings) []IgnoredCommand {
	var out []IgnoredCommand
	drop := func(cmd *string, press, button, combination string) {
		if *cmd != "" && !slices.Contains(store.Commands, *cmd) {
			out = append(out, IgnoredCommand{Button: button, Combination: combination, Press: press, Command: *cmd})
			*cmd = ""
		}
	}
	for i := range s.Buttons {
		b := &s.Buttons[i]
		drop(&b.Short, "short", b.Name, "")
		drop(&b.Long, "long", b.Name, "")
	}
	for i := range s.Combinations {
		c := &s.Combinations[i]
		name := strings.Join(c.Buttons, "+")
		drop(&c.Short, "short", "", name)
		drop(&c.Long, "long", "", name)
	}
	return out
}

func parse(path string, reserved map[int]string) (Settings, Ignored, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, Ignored{}, err
	}
	s := Defaults()
	s.Version = 0
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&s); err != nil {
		return Settings{}, Ignored{}, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Settings{}, Ignored{}, fmt.Errorf("%s: unexpected text after the settings", path)
	}
	ign := Ignored{Fields: findIgnored(b, s), Commands: dropUnknownCommands(&s)}
	if err := s.Validate(); err != nil {
		return Settings{}, Ignored{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := validateButtons(s, reserved); err != nil {
		return Settings{}, Ignored{}, fmt.Errorf("%s: %w", path, err)
	}
	return s, ign, nil
}

// Validate checks the values apart from the buttons and combinations.
func (s Settings) Validate() error {
	switch {
	case s.Version != formatVersion:
		return fmt.Errorf("unsupported format version %d", s.Version)
	case s.MaxVolume < 0 || s.MaxVolume > 100:
		return errors.New("max_volume must be between 0 and 100")
	case s.CardMode != HoldMode && s.CardMode != TapMode:
		return fmt.Errorf("card_mode must be %q or %q", HoldMode, TapMode)
	case s.StartupVolume < 0 || s.StartupVolume > s.MaxVolume:
		return errors.New("startup_volume must be between 0 and max_volume")
	case s.IdleShutdownMinutes < 0:
		return errors.New("idle_shutdown_minutes must be 0 (off) or more")
	case s.LongPressMS < 100:
		return errors.New("long_press_ms must be at least 100")
	case s.Language != "" && s.Language != "de" && s.Language != "en":
		return errors.New(`language must be "de", "en" or empty`)
	case s.PinHash != "" && pin.ValidHash(s.PinHash) != nil:
		return errors.New("pin_hash is not a PIN hash made by the box: remove the line to turn the PIN off")
	}
	return nil
}

func checkCommand(what, cmd string) error {
	if cmd != "" && !slices.Contains(store.Commands, cmd) {
		return fmt.Errorf("%s: unknown command %q", what, cmd)
	}
	return nil
}

func validateButtons(s Settings, reserved map[int]string) error {
	names := map[string]bool{}
	pins := map[int]string{}
	for _, b := range s.Buttons {
		what := fmt.Sprintf("button %q", b.Name)
		switch {
		case b.Name == "":
			return errors.New("a button needs a name")
		case names[b.Name]:
			return fmt.Errorf("%s is defined twice", what)
		case b.Pin < 0 || b.Pin > 27:
			return fmt.Errorf("%s: GPIO %d is not a GPIO number (0 to 27)", what, b.Pin)
		case reserved[b.Pin] != "":
			return fmt.Errorf("%s: GPIO %d is used by %s", what, b.Pin, reserved[b.Pin])
		case pins[b.Pin] != "":
			return fmt.Errorf("%s: GPIO %d is already used by button %q", what, b.Pin, pins[b.Pin])
		}
		names[b.Name], pins[b.Pin] = true, b.Name
		for _, c := range []string{b.Short, b.Long} {
			if err := checkCommand(what, c); err != nil {
				return err
			}
		}
	}
	var seen [][]string
	for _, c := range s.Combinations {
		what := fmt.Sprintf("combination %q", c.Buttons)
		if len(c.Buttons) < 2 {
			return fmt.Errorf("%s needs at least two buttons", what)
		}
		sorted := slices.Clone(c.Buttons)
		slices.Sort(sorted)
		for i, n := range sorted {
			if !names[n] {
				return fmt.Errorf("%s: no button named %q", what, n)
			}
			if i > 0 && sorted[i-1] == n {
				return fmt.Errorf("%s names button %q twice", what, n)
			}
		}
		for _, o := range seen {
			if slices.Equal(o, sorted) {
				return fmt.Errorf("%s is defined twice", what)
			}
		}
		seen = append(seen, sorted)
		for _, cmd := range []string{c.Short, c.Long} {
			if err := checkCommand(what, cmd); err != nil {
				return err
			}
		}
	}
	return nil
}

// Save writes s to path and also as the last working copy.
func Save(path, lastWorking string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := store.WriteFileAtomic(path, b); err != nil {
		return err
	}
	return store.WriteFileAtomic(lastWorking, b)
}

// Load reads and validates the settings at path. A missing file gives the
// defaults. reserved maps GPIO pins that buttons must not use to what uses
// them. A valid file is also copied to lastWorking. An invalid file is
// kept as it is: the last working copy (or the defaults) is used and the
// problem is returned as msg, which is empty if all is fine.
//
// Unknown fields and commands don't make a file invalid: they are ignored and
// returned as ignored. That is only reported for a valid settings file.
func Load(path, lastWorking string, reserved map[int]string) (s Settings, msg string, ignored Ignored) {
	s, ignored, err := parse(path, reserved)
	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), "", Ignored{}
	}
	if err == nil {
		b, _ := json.MarshalIndent(s, "", "  ")
		if werr := store.WriteFileAtomic(lastWorking, b); werr != nil {
			return s, "could not save the last working settings: " + werr.Error(), ignored
		}
		return s, "", ignored
	}
	if last, _, lerr := parse(lastWorking, reserved); lerr == nil {
		return last, err.Error() + " (using the last working settings)", Ignored{}
	}
	return Defaults(), err.Error() + " (using the defaults)", Ignored{}
}
