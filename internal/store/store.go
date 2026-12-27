// Package store keeps the registered cards in a versioned JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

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

// Save writes the cards to a temporary file, flushes it to disk and renames
// it over the old file, so a crash leaves either the old or the new file.
func Save(path string, cards Cards) error {
	b, err := json.MarshalIndent(file{Version: formatVersion, Cards: cards}, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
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
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
