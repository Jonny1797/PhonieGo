// Package settings reads the hand-editable settings file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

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

func parse(path string, reserved map[int]string) (Settings, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	s := Defaults()
	s.Version = 0
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Settings{}, fmt.Errorf("%s: unexpected text after the settings", path)
	}
	if err := s.Validate(); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := validateButtons(s, reserved); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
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
func Load(path, lastWorking string, reserved map[int]string) (s Settings, msg string) {
	s, err := parse(path, reserved)
	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), ""
	}
	if err == nil {
		b, _ := json.MarshalIndent(s, "", "  ")
		if werr := store.WriteFileAtomic(lastWorking, b); werr != nil {
			return s, "could not save the last working settings: " + werr.Error()
		}
		return s, ""
	}
	if last, lerr := parse(lastWorking, reserved); lerr == nil {
		return last, err.Error() + " (using the last working settings)"
	}
	return Defaults(), err.Error() + " (using the defaults)"
}
