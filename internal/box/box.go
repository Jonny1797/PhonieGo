// Package box owns the state of the box. Every event (card, web request, MPD
// change) runs on one goroutine, one after the other, so the latest wins.
package box

import (
	"bytes"
	"encoding/json"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/mpd"
	"github.com/Jonny1797/PhonieGo/internal/settings"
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
	Volume       int    `json:"volume"`
	Song         *Song  `json:"song"`
	// Starting is true while the startup sound plays; a card on the reader
	// waits for its end.
	Starting bool `json:"starting"`
	// SettingsError says why the settings file wasn't used, if so.
	SettingsError string `json:"settings_error,omitempty"`
}

// startupTimeout ends the startup if the sound doesn't finish.
const startupTimeout = 10 * time.Second

// Config wires the box to the outside.
type Config struct {
	CardsFile string
	MPD       *mpd.Client // for commands
	MPDEvents *mpd.Client // dedicated to idle
	Reader    hw.Reader
	Buttons   hw.Buttons
	Clock     hw.Clock
	Power     hw.Power

	Settings      settings.Settings
	SettingsError string
	// StartupSound is the absolute path of the startup sound file.
	StartupSound string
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
	id   string
	path string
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
	b.state.SettingsError = cfg.SettingsError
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
	b.start()
	b.refresh()
	for {
		select {
		case fn := <-b.events:
			fn()
			b.finishStartup()
			b.playWaiting()
			b.refresh()
		case ev := <-b.cfg.Reader.Events():
			b.onCard(ev)
			b.finishStartup()
			b.playWaiting()
			b.refresh()
		case <-b.done:
			return
		}
	}
}

// Close stops Run.
func (b *Box) Close() { close(b.done) }

// start sets the startup volume and plays the startup sound. It doesn't wait
// for the sound to end: finishStartup notices that.
func (b *Box) start() {
	c := b.cfg.MPD
	if _, err := c.Do("setvol", strconv.Itoa(b.cfg.Settings.StartupVolume)); err != nil {
		log.Printf("startup volume: %v", err)
	}
	if !b.cfg.Settings.StartupSound || b.cfg.StartupSound == "" {
		return
	}
	for _, cmd := range [][]string{{"clear"}, {"add", "file://" + b.cfg.StartupSound}, {"play"}} {
		if _, err := c.Do(cmd[0], cmd[1:]...); err != nil {
			log.Printf("startup sound: %v", err)
			return
		}
	}
	b.state.Starting = true
	time.AfterFunc(startupTimeout, func() {
		select {
		case b.events <- func() { b.state.Starting = false }:
		case <-b.done:
		}
	})
}

// finishStartup ends the startup once the startup sound has stopped playing.
func (b *Box) finishStartup() {
	if !b.state.Starting {
		return
	}
	st, err := b.cfg.MPD.Map("status")
	if err != nil || st["state"] == "stop" {
		b.state.Starting = false
	}
}

// SetVolume sets MPD's volume, limited to the maximum volume. Call from Do.
func (b *Box) SetVolume(v int) error {
	v = max(0, min(v, b.cfg.Settings.MaxVolume))
	_, err := b.cfg.MPD.Do("setvol", strconv.Itoa(v))
	return err
}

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
	b.waiting = &waitingCard{id: ev.ID, path: card.Music.Path}
}

// playWaiting plays the waiting card's music unless a library scan is still
// running. MPD reports the end of a scan as an event, which calls it again.
func (b *Box) playWaiting() {
	if b.waiting == nil || b.state.Starting {
		return
	}
	st, err := b.cfg.MPD.Map("status")
	if _, scanning := st["updating_db"]; err == nil && scanning {
		return
	}
	w := b.waiting
	b.waiting = nil
	if err == nil {
		err = b.playFolder(w.path)
	}
	if err != nil {
		log.Printf("card %q: %v", w.id, err)
		return
	}
	b.state.Card = w.id
}

func (b *Box) playFolder(path string) error {
	c := b.cfg.MPD
	if _, err := c.Do("clear"); err != nil {
		return err
	}
	if _, err := c.Do("add", path); err != nil {
		return err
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
