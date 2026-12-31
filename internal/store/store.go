// Package store keeps the registered cards in a versioned JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

// MaxNameLength is the number of characters a card's name may have.
const MaxNameLength = 60

const formatVersion = 1

// Music is what a card plays.
type Music struct {
	Type        string `json:"type"`                   // "folder", "album" or "song"
	Path        string `json:"path,omitempty"`         // folder or song, relative to the music folder
	Album       string `json:"album,omitempty"`        // album
	AlbumArtist string `json:"album_artist,omitempty"` // album; empty means songs without an album artist
}

// Card is one registered card.
type Card struct {
	Name  string `json:"name,omitempty"`
	Music *Music `json:"music,omitempty"`
	// Play options of the music.
	Shuffle bool `json:"shuffle,omitempty"`
	// FromBeginning starts the music over, unless nothing else was played
	// and the box wasn't restarted since.
	FromBeginning bool `json:"from_beginning,omitempty"`
	// Volume is set when the music starts, limited to the maximum volume.
	// Nil leaves the volume alone.
	Volume *int `json:"volume,omitempty"`
	// Commands run when the card is placed, before the music starts.
	Commands []string `json:"commands,omitempty"`
}

// Commands a card can run.
var Commands = []string{"play_pause", "next", "previous", "volume_up", "volume_down", "shutdown"}

// Validate says why an assignment is refused, if it is.
func (c Card) Validate() error {
	if utf8.RuneCountInString(c.Name) > MaxNameLength {
		return fmt.Errorf("the name can have up to %d characters", MaxNameLength)
	}
	if c.Volume != nil && (*c.Volume < 0 || *c.Volume > 100) {
		return errors.New("the volume must be between 0 and 100")
	}
	for _, cmd := range c.Commands {
		if !slices.Contains(Commands, cmd) {
			return fmt.Errorf("unknown command %q", cmd)
		}
		if cmd == "shutdown" && c.Music != nil {
			return errors.New("a card can't combine shutdown with music")
		}
	}
	return nil
}

// Cards maps card IDs to cards.
type Cards map[string]Card

type file struct {
	Version int   `json:"version"`
	Cards   Cards `json:"cards"`
}

// Load reads the cards file; a missing file means no cards.
// A stale temporary file from an interrupted save is ignored.
func Load(path string) (Cards, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Cards{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Version != formatVersion {
		return nil, fmt.Errorf("%s: unsupported format version %d", path, f.Version)
	}
	if f.Cards == nil {
		f.Cards = Cards{}
	}
	return f.Cards, nil
}

// Save writes the cards atomically, see WriteFileAtomic.
func Save(path string, cards Cards) error {
	b, err := json.MarshalIndent(file{Version: formatVersion, Cards: cards}, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// WriteFileAtomic writes to a temporary file, flushes it to disk and renames
// it over the old file, so a crash leaves either the old or the new file.
func WriteFileAtomic(path string, b []byte) error {
	return WriteFileAtomicPerm(path, b, 0o644)
}

// WriteFileAtomicPerm is WriteFileAtomic for a file with the given
// permissions, such as 0o600 for one that holds a password.
func WriteFileAtomicPerm(path string, b []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(path))
}

// SyncDir flushes a folder to disk: the names of the files and folders
// directly in it, not their content.
func SyncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Position is where a card's music continues.
type Position struct {
	// File is the song that was playing, relative to the music folder. It
	// stays valid when the songs of the card's music change.
	File string `json:"file"`
	// Elapsed is the number of seconds played of File.
	Elapsed float64 `json:"elapsed"`
	// Order is the song order of a shuffled card, as files.
	Order []string `json:"order,omitempty"`
	// Shuffle is set if the order that played differs from the card's
	// option, because it was changed in the Player: true for a random order
	// (then Order holds it), false for the normal one. Older versions ignore
	// it.
	Shuffle *bool `json:"shuffle,omitempty"`
}

// Positions are the resume positions of the registered cards and the card
// that was used last.
type Positions struct {
	LastCard string              `json:"last_card,omitempty"`
	Cards    map[string]Position `json:"positions"`
}

type positionsFile struct {
	Version int `json:"version"`
	Positions
}

// LoadPositions reads the positions file; a missing file means no positions.
func LoadPositions(path string) (Positions, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Positions{Cards: map[string]Position{}}, nil
	}
	if err != nil {
		return Positions{}, err
	}
	var f positionsFile
	if err := json.Unmarshal(b, &f); err != nil {
		return Positions{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.Version != formatVersion {
		return Positions{}, fmt.Errorf("%s: unsupported format version %d", path, f.Version)
	}
	if f.Cards == nil {
		f.Cards = map[string]Position{}
	}
	return f.Positions, nil
}

// SavePositions writes the positions atomically, see WriteFileAtomic.
func SavePositions(path string, p Positions) error {
	b, err := json.MarshalIndent(positionsFile{Version: formatVersion, Positions: p}, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}
