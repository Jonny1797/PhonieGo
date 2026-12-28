// Package settings reads the hand-editable settings file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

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
}

// Card modes.
const (
	HoldMode = "hold"
	TapMode  = "tap"
)

// Defaults are used without a settings file.
func Defaults() Settings {
	return Settings{Version: formatVersion, StartupVolume: 30, MaxVolume: 80, StartupSound: true, CardMode: HoldMode}
}

func parse(path string) (Settings, error) {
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
	switch {
	case s.Version != formatVersion:
		return Settings{}, fmt.Errorf("%s: unsupported format version %d", path, s.Version)
	case s.MaxVolume < 0 || s.MaxVolume > 100:
		return Settings{}, fmt.Errorf("%s: max_volume must be between 0 and 100", path)
	case s.CardMode != HoldMode && s.CardMode != TapMode:
		return Settings{}, fmt.Errorf("%s: card_mode must be %q or %q", path, HoldMode, TapMode)
	case s.StartupVolume < 0 || s.StartupVolume > s.MaxVolume:
		return Settings{}, fmt.Errorf("%s: startup_volume must be between 0 and max_volume", path)
	}
	return s, nil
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
// defaults. A valid file is also copied to lastWorking. An invalid file is
// kept as it is: the last working copy (or the defaults) is used and the
// problem is returned as msg, which is empty if all is fine.
func Load(path, lastWorking string) (s Settings, msg string) {
	s, err := parse(path)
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
	if last, lerr := parse(lastWorking); lerr == nil {
		return last, err.Error() + " (using the last working settings)"
	}
	return Defaults(), err.Error() + " (using the defaults)"
}
