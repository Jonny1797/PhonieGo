// Package box owns the state of the box. Every event (card, web request, MPD
// change) runs on one goroutine, one after the other, so the latest wins.
package box

import (
	"bytes"
	"encoding/json"
	"log"
	"strconv"
	"sync"

	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
	"github.com/Jonny1797/PhonieGo/internal/mpd"
	"github.com/Jonny1797/PhonieGo/internal/store"
)

// Song is the current song.
type Song struct {
	File  string `json:"file"`
	Title string `json:"title,omitempty"`
}

// State is what the box pushes to every connected client.
type State struct {
	Playback     string `json:"playback"` // play, pause or stop
	Card         string `json:"card"`     // card that started the current music
	CardOnReader string `json:"card_on_reader"`
	BrokenCard   string `json:"broken_card"` // card whose music no longer exists
	Volume       int    `json:"volume"`
	Song         *Song  `json:"song"`
}

// Config wires the box to the outside.
type Config struct {
	CardsFile string
	MPD       *mpd.Client // for commands
	MPDEvents *mpd.Client // dedicated to idle
	Reader    hw.Reader
	Buttons   hw.Buttons
	Library   *library.Library
	Clock     hw.Clock
	Power     hw.Power
}

// Box is the state owner.
type Box struct {
	cfg     Config
	cards   store.Cards
	state   State
	waiting *waitingCard // nil if no card waits for the library scan

	events chan func()
	done   chan struct{}

	mu   sync.Mutex
	subs map[chan []byte]struct{}
	cur  []byte // published state as JSON, only written by the event goroutine
}

// waitingCard is a placed card whose music starts when the library scan ends.
type waitingCard struct {
	id    string
	music store.Music
}

// New creates a box. Call Run to start handling events.
func New(cfg Config) (*Box, error) {
	cards, err := store.Load(cfg.CardsFile)
	if err != nil {
		return nil, err
	}
	b := &Box{cfg: cfg, cards: cards, events: make(chan func(), 64), done: make(chan struct{}),
		subs: map[chan []byte]struct{}{}}
	b.state.Playback = "stop"
	b.refresh()
	return b, nil
}

// Do runs fn on the event goroutine and waits for it.
func (b *Box) Do(fn func()) {
	fin := make(chan struct{})
	select {
	case b.events <- func() { fn(); close(fin) }:
		<-fin
	case <-b.done:
	}
}

// Run handles events until Close.
func (b *Box) Run() {
	go b.watchMPD()
	for {
		select {
		case fn := <-b.events:
			fn()
			b.playWaiting()
			b.refresh()
		case ev := <-b.cfg.Reader.Events():
			b.onCard(ev)
			b.playWaiting()
			b.refresh()
		case <-b.done:
			return
		}
	}
}

// Close stops Run.
func (b *Box) Close() { close(b.done) }

func (b *Box) watchMPD() {
	for {
		if _, err := b.cfg.MPDEvents.Do("idle", "player", "mixer", "playlist", "update"); err != nil {
			return
		}
		select {
		case b.events <- func() {}:
		case <-b.done:
			return
		}
	}
}

func (b *Box) onCard(ev hw.CardEvent) {
	if !ev.Present {
		if b.state.CardOnReader == ev.ID {
			b.state.CardOnReader = ""
		}
		return
	}
	b.state.CardOnReader = ev.ID
	card, ok := b.cards[ev.ID]
	if !ok {
		log.Printf("unknown card %q", ev.ID)
		return
	}
	if card.Music == nil {
		log.Printf("card %q has no music", ev.ID)
		return
	}
	b.waiting = &waitingCard{id: ev.ID, music: *card.Music}
}

// playWaiting plays the waiting card's music unless a library scan is still
// running. MPD reports the end of a scan as an event, which calls it again.
func (b *Box) playWaiting() {
	if b.waiting == nil {
		return
	}
	st, err := b.cfg.MPD.Map("status")
	if _, scanning := st["updating_db"]; err == nil && scanning {
		return
	}
	w := b.waiting
	b.waiting = nil
	if err == nil {
		var songs []library.Song
		songs, err = b.songsOf(w.music)
		if err == nil && len(songs) == 0 {
			log.Printf("card %q: its music no longer exists", w.id)
			b.state.BrokenCard = w.id
			return
		}
		if err == nil {
			err = b.play(songs)
		}
	}
	if err != nil {
		log.Printf("card %q: %v", w.id, err)
		return
	}
	b.state.Card = w.id
	b.state.BrokenCard = ""
}

// songsOf returns the songs a card's music stands for, in playing order.
func (b *Box) songsOf(m store.Music) ([]library.Song, error) {
	lib := b.cfg.Library
	switch m.Type {
	case "album":
		return lib.AlbumSongs(m.Album, m.AlbumArtist)
	case "song":
		s, err := lib.Song(m.Path)
		if s == nil {
			return nil, err
		}
		return []library.Song{*s}, nil
	default:
		return lib.FolderSongs(m.Path)
	}
}

func (b *Box) play(songs []library.Song) error {
	c := b.cfg.MPD
	if _, err := c.Do("clear"); err != nil {
		return err
	}
	for _, s := range songs {
		if _, err := c.Do("add", s.File); err != nil {
			return err
		}
	}
	_, err := c.Do("play")
	return err
}

// Register stores a card and saves the cards file. Call from Do.
func (b *Box) Register(id string, c store.Card) error {
	next := store.Cards{}
	for k, v := range b.cards {
		next[k] = v
	}
	next[id] = c
	if err := store.Save(b.cfg.CardsFile, next); err != nil {
		return err
	}
	b.cards = next
	return nil
}

// refresh reads MPD's status and publishes the state when it changed.
func (b *Box) refresh() {
	if st, err := b.cfg.MPD.Map("status"); err == nil {
		switch st["state"] {
		case "play", "pause":
			b.state.Playback = st["state"]
		default:
			b.state.Playback = "stop"
		}
		if v, err := strconv.Atoi(st["volume"]); err == nil {
			b.state.Volume = v
		}
		b.state.Song = nil
		if b.state.Playback != "stop" {
			if cs, err := b.cfg.MPD.Map("currentsong"); err == nil && cs["file"] != "" {
				b.state.Song = &Song{File: cs["file"], Title: cs["Title"]}
			}
		}
		if b.state.Playback == "stop" {
			b.state.Card = ""
		}
	}
	js, err := json.Marshal(b.state)
	if err != nil || bytes.Equal(js, b.cur) {
		return
	}
	b.mu.Lock()
	b.cur = js
	for ch := range b.subs {
		select {
		case <-ch: // drop the stale state: the newest is always complete
		default:
		}
		ch <- js
	}
	b.mu.Unlock()
}

// Subscribe returns a channel that first yields the full state, then every
// change (older unread states are replaced by newer ones).
func (b *Box) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 1)
	b.mu.Lock()
	ch <- b.cur
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() { b.mu.Lock(); delete(b.subs, ch); b.mu.Unlock() }
}
