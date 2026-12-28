// Package box owns the state of the box. Every event (card, web request, MPD
// change) runs on one goroutine, one after the other, so the latest wins.
package box

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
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
	BrokenCard   string `json:"broken_card"` // card whose music no longer exists
	Volume       int    `json:"volume"`
	Song         *Song  `json:"song"`
	// Starting is true while the startup sound plays; a card on the reader
	// waits for its end.
	Starting bool `json:"starting"`
	// ShuttingDown is true from a shutdown command until power-off is requested.
	ShuttingDown bool `json:"shutting_down"`
	// PowerOff is true once the box asked the system to power off.
	PowerOff bool `json:"power_off"`
	// SettingsError says why the settings file wasn't used, if so.
	SettingsError string `json:"settings_error,omitempty"`
}

// startupTimeout ends the startup if the sound doesn't finish.
const startupTimeout = 10 * time.Second

// powerOnWindow is how long after the start a card counts as lying on the
// reader since power-on.
const powerOnWindow = 5 * time.Second

// shutdownSoundTimeout ends the wait for the shutdown sound.
const shutdownSoundTimeout = 10 * time.Second

// volumeStep is what the volume commands change.
const volumeStep = 5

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

	// WaitForSound returns when the sound card can play. The box handles no
	// events before that, but its state can already be read.
	WaitForSound func()

	Settings      settings.Settings
	SettingsError string
	// StartupSound is the absolute path of the startup sound file.
	StartupSound string
	// ShutdownSound is the absolute path of the shutdown sound file.
	ShutdownSound string
}

// Box is the state owner.
type Box struct {
	cfg     Config
	cards   store.Cards
	state   State
	waiting *waitingCard // nil if no card waits for the library scan
	// powerOnUntil ends the time in which placed cards count as present at power-on.
	powerOnUntil time.Time

	events chan func()
	done   chan struct{}

	mu   sync.Mutex
	subs map[chan []byte]struct{}
	cur  []byte // published state as JSON, only written by the event goroutine
}

// waitingCard is a placed card whose music starts when the library scan ends.
type waitingCard struct {
	id       string
	music    store.Music
	commands []string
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
	b.cfg.WaitForSound()
	b.powerOnUntil = b.cfg.Clock.Now().Add(powerOnWindow)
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
		case b.events <- b.endStartup:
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
		b.endStartup()
	}
}

// endStartup ends the startup and removes the startup sound from MPD's queue,
// so that a play command can't repeat it. It does nothing if the startup is
// already over: the queue may hold music by then.
func (b *Box) endStartup() {
	if !b.state.Starting {
		return
	}
	b.state.Starting = false
	if _, err := b.cfg.MPD.Do("clear"); err != nil {
		log.Printf("removing the startup sound: %v", err)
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
	if b.state.PowerOff {
		// Placed during the shutdown, which blocks the event loop.
		log.Printf("card %q: ignored, the box is powering off", ev.ID)
		return
	}
	card, ok := b.cards[ev.ID]
	if !ok {
		log.Printf("unknown card %q", ev.ID)
		return
	}
	if err := card.Validate(); err != nil {
		log.Printf("card %q: %v", ev.ID, err)
		return
	}
	atPowerOn := b.state.Starting || b.cfg.Clock.Now().Before(b.powerOnUntil)
	if card.Music == nil {
		// A command card that lies on the reader at power-on is ignored, so
		// a shutdown card can't keep switching the box off.
		if atPowerOn || len(card.Commands) == 0 {
			log.Printf("card %q: nothing to do now", ev.ID)
			return
		}
		b.runCommands(ev.ID, card.Commands)
		return
	}
	b.waiting = &waitingCard{id: ev.ID, music: *card.Music, commands: card.Commands}
}

func (b *Box) runCommands(id string, cmds []string) {
	for _, c := range cmds {
		if err := b.RunCommand(c); err != nil {
			log.Printf("card %q: command %s: %v", id, c, err)
		}
	}
}

// RunCommand runs one of store.Commands. Call from Do.
func (b *Box) RunCommand(name string) error {
	switch name {
	case "shutdown":
		// Before asking MPD anything: the box must switch off without it, too.
		return b.shutdown()
	case "play_pause", "next", "previous":
		// The startup sound isn't music: pausing it would keep a card on
		// the reader waiting.
		if b.state.Starting {
			return nil
		}
	}
	c := b.cfg.MPD
	st, err := c.Map("status")
	if err != nil {
		return err
	}
	switch name {
	case "play_pause":
		switch st["state"] {
		case "play":
			_, err = c.Do("pause", "1")
		case "pause":
			_, err = c.Do("pause", "0")
		default:
			_, err = c.Do("play")
		}
	case "next":
		pos, ok := atoi(st["song"])
		n, _ := atoi(st["playlistlength"])
		if ok && pos+1 < n {
			_, err = c.Do("next")
		}
	case "previous":
		pos, ok := atoi(st["song"])
		if !ok {
			return nil
		}
		elapsed, _ := strconv.ParseFloat(st["elapsed"], 64)
		if pos == 0 || elapsed > 3 {
			_, err = c.Do("seekcur", "0")
		} else {
			_, err = c.Do("previous")
		}
	case "volume_up", "volume_down":
		v, _ := atoi(st["volume"])
		if name == "volume_down" {
			err = b.SetVolume(v - volumeStep)
		} else {
			err = b.SetVolume(v + volumeStep)
		}
	default:
		return fmt.Errorf("unknown command %q", name)
	}
	return err
}

func atoi(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// shutdown saves all data, plays the shutdown sound and requests power-off.
func (b *Box) shutdown() error {
	// A card that still waits must not start its music after the shutdown.
	b.waiting = nil
	b.endStartup()
	if err := store.Save(b.cfg.CardsFile, b.cards); err != nil {
		log.Printf("shutdown: saving cards: %v", err)
	}
	b.state.ShuttingDown = true
	c := b.cfg.MPD
	if b.cfg.ShutdownSound != "" {
		ok := true
		for _, cmd := range [][]string{{"clear"}, {"add", "file://" + b.cfg.ShutdownSound}, {"play"}} {
			if _, err := c.Do(cmd[0], cmd[1:]...); err != nil {
				log.Printf("shutdown sound: %v", err)
				ok = false
				break
			}
		}
		if ok {
			b.refresh()
			deadline := time.Now().Add(shutdownSoundTimeout)
			for time.Now().Before(deadline) {
				if st, err := c.Map("status"); err != nil || st["state"] == "stop" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	// Leave nothing in the queue that a late play command could start.
	if _, err := c.Do("clear"); err != nil {
		log.Printf("shutdown: clearing the queue: %v", err)
	}
	err := b.cfg.Power.Shutdown()
	if err == nil {
		b.state.PowerOff = true
	}
	b.state.ShuttingDown = false
	return err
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
		var songs []library.Song
		songs, err = b.songsOf(w.music)
		if err == nil && len(songs) == 0 {
			log.Printf("card %q: its music no longer exists", w.id)
			b.state.BrokenCard = w.id
			return
		}
		// Commands run only now: a broken card leaves the current music alone.
		if err == nil {
			b.runCommands(w.id, w.commands)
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
