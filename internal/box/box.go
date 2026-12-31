// Package box owns the state of the box. Every event (card, web request, MPD
// change) runs on one goroutine, one after the other, so the latest wins.
package box

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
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
	// UnknownCard is the last placed card that isn't registered.
	UnknownCard string `json:"unknown_card"`
	// CardMode is "hold" or "tap".
	CardMode string `json:"card_mode"`
	// StartupVolume, StartupSound and Language are settings the web UI shows.
	// Language is "de", "en" or empty for the browser's language.
	StartupVolume int    `json:"startup_volume"`
	StartupSound  bool   `json:"startup_sound"`
	Language      string `json:"language"`
	// IdleShutdownMinutes is the idle time after which the box shuts down, 0 if never.
	IdleShutdownMinutes int `json:"idle_shutdown_minutes"`
	Volume              int `json:"volume"`
	// Muted is true while the box is silenced. Volume then stays the volume
	// that ending mute returns to.
	Muted bool `json:"muted"`
	// Shuffled is true while the current music plays in random order,
	// whatever its card's play options say.
	Shuffled bool `json:"shuffled"`
	// Repeat is what the current music does at its end: "off", "all" (starts
	// again with the first song) or "one" (repeats the current song).
	Repeat string `json:"repeat"`
	// MaxVolume is the highest volume the box accepts.
	MaxVolume int   `json:"max_volume"`
	Song      *Song `json:"song"`
	// Elapsed and Duration are the seconds of the current song, as of the
	// moment the state was published. The state isn't published again just
	// because time passes: clients count on while Playback is play.
	Elapsed  float64 `json:"elapsed"`
	Duration float64 `json:"duration"`
	// Queue is the music in playing order, SongIndex the place of the current
	// song in it (-1 if nothing plays).
	Queue     []library.Song `json:"queue"`
	SongIndex int            `json:"song_index"`
	// Starting is true while the startup sound plays; a card on the reader
	// waits for its end.
	Starting bool `json:"starting"`
	// ShuttingDown is true from a shutdown command until power-off is requested.
	ShuttingDown bool `json:"shutting_down"`
	// PowerOff is true once the box asked the system to power off.
	PowerOff bool `json:"power_off"`
	// SettingsError says why the settings file wasn't used, if so.
	SettingsError string `json:"settings_error,omitempty"`
	// SettingsIgnored names the unknown fields and commands of the settings
	// file that were ignored. It is separate from SettingsError: saving works.
	SettingsIgnored *settings.Ignored `json:"settings_ignored,omitempty"`
	// Scanning is true while MPD scans the music folder.
	Scanning bool `json:"scanning"`
	// CardsVersion changes whenever the registered cards, or whether their
	// music exists, may have changed: clients then load the cards again.
	CardsVersion int `json:"cards_version"`
	// PinSet is true if a PIN protects the changing functions of the web UI.
	PinSet bool `json:"pin_set"`
	// Assign is set while a card is being assigned from the web UI.
	Assign *AssignState `json:"assign"`
	// Checking is set while placed cards show their assignment and run
	// nothing.
	Checking *CheckingState `json:"checking"`
	// Sleep is the running sleep timer, or null.
	Sleep *SleepState `json:"sleep_timer"`
	// Update is what the web UI shows about the box's software.
	Update UpdateState `json:"update"`
	// Wi-Fi is what the web UI shows about the radio.
	Wifi WifiState `json:"wifi"`
}

// startupTimeout ends the startup if the sound doesn't finish.
const startupTimeout = 10 * time.Second

// powerOnWindow is how long after the start a card counts as lying on the
// reader since power-on.
const powerOnWindow = 5 * time.Second

// liftDelay is how long a card must be gone to count as removed in hold mode,
// so that a brief misread doesn't interrupt the music.
const liftDelay = time.Second

// tickInterval is how often the real clock is checked for a card that counts
// as removed and for the end of the error sound.
const tickInterval = 100 * time.Millisecond

// errorSoundTimeout ends the wait for the error sound.
const errorSoundTimeout = 10 * time.Second

// positionInterval is how often the position of the playing card is saved.
const positionInterval = 30 * time.Second

// shutdownSoundTimeout ends the wait for the shutdown sound.
const shutdownSoundTimeout = 10 * time.Second

// volumeStep is what the volume commands change.
const volumeStep = 5

// Config wires the box to the outside.
type Config struct {
	CardsFile string
	// PositionsFile holds the resume positions. Empty: none are kept.
	PositionsFile string
	MPD           *mpd.Client // for commands
	MPDEvents     *mpd.Client // dedicated to idle
	Reader        hw.Reader
	Buttons       hw.Buttons
	Library       *library.Library
	Clock         hw.Clock
	Power         hw.Power
	// Wifi is the Wi-Fi radio. Nil: the box can't manage Wi-Fi.
	Wifi hw.Wifi
	// HotspotName is the name of the hotspot, the name of the box.
	HotspotName string
	// HotspotFile holds whether the hotspot is on and its password. Empty:
	// there is none.
	HotspotFile string

	// Update is what the state says about the software, and UpdaterRunning,
	// if set, asks whether an updater runs right now, which the state may not
	// say yet.
	Update         UpdateState
	UpdaterRunning func() bool

	// WaitForSound returns when the sound card can play. The box handles no
	// events before that, but its state can already be read.
	WaitForSound func()

	Settings      settings.Settings
	SettingsError string
	// SettingsIgnored is what the settings file had that this version ignores.
	SettingsIgnored settings.Ignored
	// StartupSound is the absolute path of the startup sound file.
	StartupSound string
	// ShutdownSound is the absolute path of the shutdown sound file.
	ShutdownSound string
	// ErrorSound is the absolute path of the error sound file.
	ErrorSound string
	// SettingsFile and LastWorkingSettingsFile are where settings are saved.
	SettingsFile            string
	LastWorkingSettingsFile string
}

// Errors of the changes that clients ask for.
var (
	ErrInvalidCardMode = errors.New("card mode must be hold or tap")
	ErrInvalidSettings = errors.New("invalid settings")
	ErrInvalidIdleTime = errors.New("idle time must be 0 (off) or a number of minutes")
	ErrInvalidSeek     = errors.New("no such time in the current song")
	ErrInvalidSong     = errors.New("no such song in the queue")
	ErrNoMusic         = errors.New("no such music")
	// ErrSettingsFile means that the file on disk is invalid, not the change.
	ErrSettingsFile = errors.New("the settings file is invalid: fix it and restart first")
)

// Box is the state owner.
type Box struct {
	cfg   Config
	cards store.Cards
	// positions are the resume positions of the cards, and the last used card.
	positions store.Positions
	// posSaved is the box clock's time of the last save of the position of
	// the playing card, and posSong the song it was saved in.
	posSaved time.Time
	posSong  string
	state    State
	waiting  *waitingCard // nil if no card waits for the library scan
	assign   *assignment  // nil unless a card is being assigned
	checking *checking    // nil unless placed cards are only being shown
	// powerOnUntil ends the time in which placed cards count as present at power-on.
	powerOnUntil time.Time
	// lift is a card that was removed in hold mode and may be placed again.
	lift *liftedCard
	// gone is the card that is no longer read, for the log.
	gone *liftedCard
	// errSound is set while the error sound plays over the music.
	errSound *errorSound
	// muted is true while MPD's volume is 0 on purpose; mutedVolume is the
	// volume that ending mute returns to.
	muted       bool
	mutedVolume int
	// queue is the files of the music a card started, in playing order.
	queue []string
	// music is what the current music stands for, so that its normal order
	// can be brought back. Nil if nothing was started.
	music *store.Music
	// shuffled is true while queue is in random order.
	shuffled bool
	// repeat is the current music's repeat mode. MPD's repeat and single
	// follow it, except while a sound of the box plays.
	repeat string
	// lastStarted is the card whose music was started last since the start of
	// the program, and so the only card a "from the beginning" card continues.
	lastStarted string
	// idleSince is the box clock's time from which the box counts as idle:
	// the last use or the last moment something played.
	idleSince time.Time
	// uploads counts the uploads that are running, and startingUpdate is set
	// while an updater is being started from the web UI.
	uploads        int
	startingUpdate bool
	// sleep is the running sleep timer, nil if none.
	sleep *sleepTimer
	// pad turns the buttons into commands.
	pad *buttonPad

	events chan func()
	// finished are the Do calls whose event has been handled completely.
	finished []chan struct{}
	done     chan struct{}
	// wifiKick asks watchWifi to read the radio again.
	wifiKick chan struct{}
	// hs is what the box decides about the hotspot.
	wifi wifiRules

	mu   sync.Mutex
	subs map[chan []byte]struct{}
	cur  []byte // published state as JSON, only written by the event goroutine

	// curKey is the published state without the elapsed time, to publish only
	// real changes. elapsedFresh asks for a publication that moves the elapsed
	// time: MPD reported a change, or a client connected.
	curKey       []byte
	elapsedFresh bool
	// queueVersion is the version of MPD's queue that state.Queue shows.
	queueVersion string
}

type liftedCard struct {
	id string
	at time.Time
}

// errorSound remembers what played before the error sound, to continue it.
type errorSound struct {
	id       string // MPD's ID of the error sound
	playback string // play, pause or stop before it
	song     *Song
	songID   string
	elapsed  string
	started  time.Time
}

// waitingCard is a placed card whose music starts when the library scan ends.
type waitingCard struct {
	id   string
	card store.Card
}

// New creates a box. Call Run to start handling events.
func New(cfg Config) (*Box, error) {
	cards, err := store.Load(cfg.CardsFile)
	if err != nil {
		return nil, err
	}
	positions := store.Positions{Cards: map[string]store.Position{}}
	if cfg.PositionsFile != "" {
		// A broken positions file only loses the positions: the music matters more.
		if positions, err = store.LoadPositions(cfg.PositionsFile); err != nil {
			log.Printf("resume positions: %v", err)
			positions = store.Positions{Cards: map[string]store.Position{}}
		}
	}
	b := &Box{cfg: cfg, cards: cards, positions: positions, events: make(chan func(), 64), done: make(chan struct{}), wifiKick: make(chan struct{}, 1),
		subs: map[chan []byte]struct{}{}}
	b.pad = newButtonPad(cfg.Settings)
	b.state.Playback = "stop"
	b.repeat, b.state.Repeat = RepeatOff, RepeatOff
	b.state.Queue = []library.Song{}
	b.state.SongIndex = -1
	b.state.MaxVolume = cfg.Settings.MaxVolume
	b.state.SettingsError = cfg.SettingsError
	if !cfg.SettingsIgnored.Empty() {
		ign := cfg.SettingsIgnored
		b.state.SettingsIgnored = &ign
	}
	b.state.CardMode = cfg.Settings.CardMode
	b.state.IdleShutdownMinutes = cfg.Settings.IdleShutdownMinutes
	b.state.StartupVolume = cfg.Settings.StartupVolume
	b.state.StartupSound = cfg.Settings.StartupSound
	b.state.Language = cfg.Settings.Language
	b.state.PinSet = cfg.Settings.PinHash != ""
	b.state.Update = cfg.Update
	b.state.Wifi = WifiState{Manageable: cfg.Wifi != nil, Connection: hw.WifiNone}
	b.idleSince = cfg.Clock.Now()
	b.refresh()
	return b, nil
}

// Do runs fn on the event goroutine and waits for it, and for the box to
// react to what fn changed (saving positions, publishing the state).
func (b *Box) Do(fn func()) {
	fin := make(chan struct{})
	select {
	case b.events <- func() { fn(); b.finished = append(b.finished, fin) }:
		<-fin
	case <-b.done:
	}
}

// Run handles events until Close.
func (b *Box) Run() {
	b.cfg.WaitForSound()
	b.powerOnUntil = b.cfg.Clock.Now().Add(powerOnWindow)
	b.idleSince = b.cfg.Clock.Now()
	go b.watchMPD()
	if b.cfg.Wifi != nil {
		b.wifi.start(b.cfg.Clock.Now(), b.withRadio(loadHotspotConfig(b.cfg.HotspotFile)))
		b.state.Wifi.Hotspot = b.hotspotState()
	}
	go b.watchWifi()
	b.start()
	b.refresh()
	tick := time.NewTicker(tickInterval)
	defer tick.Stop()
	for {
		select {
		case fn := <-b.events:
			fn()
			b.afterEvent()
		case ev := <-b.cfg.Reader.Events():
			b.Used()
			if ev.Present || (b.cfg.Settings.CardMode == settings.HoldMode && ev.ID == b.state.Card) {
				b.sleepUsed()
			}
			b.onCard(ev)
			b.afterEvent()
		case ev := <-b.cfg.Buttons.Events():
			b.Used()
			if ev.Pressed {
				b.sleepUsed()
			}
			b.onButton(ev)
			b.afterEvent()
		case <-tick.C:
			b.checkHotspot()
			if b.lift != nil || b.errSound != nil || b.assigning() || b.checking != nil || b.sleep != nil || b.state.Card != "" || b.buttonsDown() || b.idleDue() {
				b.afterEvent()
			}
		case <-b.done:
			return
		}
	}
}

func (b *Box) afterEvent() {
	b.checkButtons()
	b.checkLift()
	b.checkAssign()
	b.checkChecking()
	b.updateChecking()
	b.checkErrorSound()
	b.checkSleep()
	b.finishStartup()
	b.playWaiting()
	b.refresh()
	b.checkIdle()
	for _, fin := range b.finished {
		close(fin)
	}
	b.finished = b.finished[:0]
}

// Used restarts the idle time. Call from the event goroutine; the web
// server uses UsedByAPI.
func (b *Box) Used() { b.idleSince = b.cfg.Clock.Now() }

// UsedByAPI restarts the idle time for an action of a web client.
func (b *Box) UsedByAPI() { b.Do(b.Used) }

// UploadStarted tells the box that an upload runs, which keeps it from
// shutting down as idle. It is refused (false) during an update. The returned
// function ends it and restarts the idle time.
func (b *Box) UploadStarted() (done func(), ok bool) {
	// Looking and claiming in one event: an update can't start in between.
	b.Do(func() {
		if ok = !b.startingUpdate && !b.Updating(); ok {
			b.uploads++
		}
	})
	return func() {
		b.Do(func() {
			b.uploads--
			b.Used()
		})
	}, ok
}

// idleDue says whether the box has been idle for the configured time.
func (b *Box) idleDue() bool {
	m := b.cfg.Settings.IdleShutdownMinutes
	// Updating comes last: it may have to look at the updater's lock.
	return m > 0 && b.uploads == 0 && !b.state.PowerOff && !b.state.ShuttingDown && !b.state.Starting &&
		!b.cfg.Clock.Now().Before(b.idleSince.Add(time.Duration(m)*time.Minute)) && !b.Updating()
}

// checkIdle shuts the box down once it was idle long enough. Playing, and
// the moment playback stops, count as not idle.
func (b *Box) checkIdle() {
	// Muted music counts as idle.
	if b.state.Playback == "play" && !b.muted {
		b.Used()
		return
	}
	if b.idleDue() {
		log.Printf("idle for %d minutes: shutting down", b.cfg.Settings.IdleShutdownMinutes)
		if err := b.shutdown(); err != nil {
			log.Printf("idle shutdown: %v", err)
			b.Used() // try again after another idle time
		}
		b.refresh()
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
	// MPD may remember a repeat mode: the sounds and music start without it.
	b.setMPDRepeat(RepeatOff)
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

// SetVolume sets MPD's volume, limited to the maximum volume. While the box
// is muted it only changes the volume that mute returns to: cards, buttons and
// changed limits don't end mute. Call from Do.
func (b *Box) SetVolume(v int) error {
	v = max(0, min(v, b.cfg.Settings.MaxVolume))
	if b.muted {
		b.mutedVolume = v
		return nil
	}
	_, err := b.cfg.MPD.Do("setvol", strconv.Itoa(v))
	return err
}

// ChooseVolume is SetVolume for the volume slider of the web UI: it also ends
// mute. Call from Do.
func (b *Box) ChooseVolume(v int) error {
	b.sleepUsed()
	if b.muted {
		b.muted = false
		b.state.Muted = false
	}
	return b.SetVolume(v)
}

// SetMuted silences the box without pausing, or brings the volume from before
// back (within the limits of today). Call from Do.
func (b *Box) SetMuted(on bool) error {
	b.sleepUsed()
	if on == b.muted {
		return nil
	}
	if on {
		st, err := b.cfg.MPD.Map("status")
		if err != nil {
			return err
		}
		v, _ := atoi(st["volume"])
		if _, err := b.cfg.MPD.Do("setvol", "0"); err != nil {
			return err
		}
		b.muted, b.mutedVolume = true, v
		b.state.Muted, b.state.Volume = true, v
		return nil
	}
	b.muted = false
	b.state.Muted = false
	return b.SetVolume(b.mutedVolume)
}

func (b *Box) watchMPD() {
	for {
		if _, err := b.cfg.MPDEvents.Do("idle", "player", "mixer", "playlist", "update"); err != nil {
			return
		}
		select {
		case b.events <- func() { b.elapsedFresh = true }:
		case <-b.done:
			return
		}
	}
}

// Seek jumps to second sec of the current song. Call from Do.
func (b *Box) Seek(sec float64) error {
	b.sleepUsed()
	if b.state.Song == nil || sec < 0 || sec > b.state.Duration {
		return ErrInvalidSeek
	}
	_, err := b.cfg.MPD.Do("seekcur", strconv.FormatFloat(sec, 'f', 3, 64))
	return err
}

// PlaySong plays the song at index of the queue. Call from Do.
func (b *Box) PlaySong(index int) error {
	if index < 0 || index >= len(b.state.Queue) || b.state.Starting {
		return ErrInvalidSong
	}
	b.sleepUsed()
	b.endErrorSound()
	_, err := b.cfg.MPD.Do("play", strconv.Itoa(index))
	return err
}

// PlayMusic plays a folder or album chosen in the web UI, from the song file
// from (the beginning if empty). It replaces the music of a card, whose
// resume position is kept, and has no card of its own. Call from Do.
func (b *Box) PlayMusic(m store.Music, from string) error {
	if b.state.Starting {
		return ErrNoMusic
	}
	songs, err := b.SongsOf(m)
	if err != nil {
		return err
	}
	var pos *playPosition
	if from != "" {
		i := slices.IndexFunc(songs, func(s library.Song) bool { return s.File == from })
		if i < 0 {
			return ErrNoMusic
		}
		pos = &playPosition{index: i}
	}
	if len(songs) == 0 {
		return ErrNoMusic
	}
	// The latest action wins: a card that waited for the scan doesn't start.
	b.waiting = nil
	b.sleepUsed()
	b.savePosition() // of the card whose music this replaces
	b.endErrorSound()
	if err := b.play(songs, pos); err != nil {
		return err
	}
	b.setOrder(&m, false)
	b.state.Card = ""
	b.state.BrokenCard, b.state.UnknownCard = "", ""
	return nil
}

// setOrder notes what the music that was just started stands for and whether
// it plays in random order.
func (b *Box) setOrder(m *store.Music, shuffled bool) {
	b.music, b.shuffled, b.state.Shuffled = m, shuffled, shuffled
}

// The repeat modes.
const (
	RepeatOff = "off"
	RepeatAll = "all"
	RepeatOne = "one"
)

// ErrBadRepeat is returned for a repeat mode that doesn't exist.
var ErrBadRepeat = errors.New("repeat must be off, all or one")

// setMPDRepeat sets MPD's repeat and single for a mode.
func (b *Box) setMPDRepeat(mode string) {
	repeat, single := "1", "1"
	switch mode {
	case RepeatOff:
		repeat, single = "0", "0"
	case RepeatAll:
		single = "0"
	}
	for _, cmd := range [][]string{{"repeat", repeat}, {"single", single}} {
		if _, err := b.cfg.MPD.Do(cmd[0], cmd[1]); err != nil {
			log.Printf("repeat: %v", err)
		}
	}
}

// applyRepeat makes MPD follow the repeat mode. While a sound of the box
// plays, MPD doesn't repeat, so that the sound plays once.
func (b *Box) applyRepeat() {
	if b.errSound != nil || b.state.ShuttingDown {
		b.setMPDRepeat(RepeatOff)
		return
	}
	b.setMPDRepeat(b.repeat)
}

// resetRepeat switches repeat off, as for music that just started.
func (b *Box) resetRepeat() {
	b.repeat, b.state.Repeat = RepeatOff, RepeatOff
	b.applyRepeat()
}

// SetRepeat sets what the current music does at its end: RepeatOff, RepeatAll
// or RepeatOne. It lasts until other music starts. Call from Do.
func (b *Box) SetRepeat(mode string) error {
	if mode != RepeatOff && mode != RepeatAll && mode != RepeatOne {
		return ErrBadRepeat
	}
	if b.state.Starting || b.music == nil {
		return ErrNoCurrentSong
	}
	b.sleepUsed()
	if b.errSound == nil {
		st, err := b.cfg.MPD.Map("status")
		if err != nil {
			return err
		}
		if st["state"] != "play" && st["state"] != "pause" {
			return ErrNoCurrentSong
		}
	}
	b.repeat, b.state.Repeat = mode, mode
	b.applyRepeat()
	return nil
}

// ErrNoCurrentSong is returned when the order can't change because no song
// is current.
var ErrNoCurrentSong = errors.New("no song is playing")

// SetShuffle plays the current music in random order, or puts it back in
// order. The current song goes on without a break, playing or paused: turning
// shuffle on puts all other songs after it in a new order, turning it off
// continues the normal order from it. A card's assignment doesn't change, but
// its resume position remembers the order. Call from Do.
func (b *Box) SetShuffle(on bool) error {
	if b.state.Starting || b.music == nil {
		return ErrNoCurrentSong
	}
	b.sleepUsed()
	c := b.cfg.MPD
	var curID, curFile string
	if e := b.errSound; e != nil {
		// The sound plays over the music: its song is the current one.
		if e.songID == "" || e.song == nil {
			return ErrNoCurrentSong
		}
		curID, curFile = e.songID, e.song.File
	} else {
		st, err := c.Map("status")
		if err != nil {
			return err
		}
		if st["state"] != "play" && st["state"] != "pause" {
			return ErrNoCurrentSong
		}
		cs, err := c.Map("currentsong")
		if err != nil {
			return err
		}
		curID, curFile = cs["Id"], cs["file"]
	}
	if on == b.shuffled {
		return nil
	}
	all, err := b.SongsOf(*b.music)
	if err != nil {
		return err
	}
	var others []library.Song
	before := 0 // songs before the current one in the normal order
	for _, s := range all {
		if s.File == curFile {
			before = len(others)
			continue
		}
		others = append(others, s)
	}
	if !slices.ContainsFunc(all, func(s library.Song) bool { return s.File == curFile }) {
		return ErrNoCurrentSong
	}
	// Everything but the current song (and the sound) leaves MPD's queue.
	entries, err := c.Do("playlistinfo")
	if err != nil {
		return err
	}
	var ids []string
	for _, p := range entries {
		if p.Key == "Id" && p.Value != curID && (b.errSound == nil || p.Value != b.errSound.id) {
			ids = append(ids, p.Value)
		}
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if _, err := c.Do("deleteid", ids[i]); err != nil {
			return err
		}
	}
	var order []string
	if on {
		order = append([]string{curFile}, files(shuffled(others))...)
		for _, s := range order[1:] {
			if _, err := c.Do("addid", s); err != nil {
				return err
			}
		}
	} else {
		fs := files(others)
		order = slices.Insert(slices.Clone(fs), before, curFile)
		for i, f := range fs {
			var err error
			if i < before {
				_, err = c.Do("addid", f, strconv.Itoa(i))
			} else {
				_, err = c.Do("addid", f)
			}
			if err != nil {
				return err
			}
		}
	}
	b.queue, b.shuffled, b.state.Shuffled = order, on, on
	b.savePosition()
	return nil
}

func files(songs []library.Song) []string {
	out := make([]string, len(songs))
	for i, s := range songs {
		out[i] = s.File
	}
	return out
}

// CardRef names a card.
type CardRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MusicImpact returns the files that music stands for and the cards whose
// music contains any of them: cards for the music itself, for a folder
// around it, or for an album or song in it. Call from Do.
func (b *Box) MusicImpact(m store.Music) (files []string, cards []CardRef, err error) {
	songs, err := b.SongsOf(m)
	if err != nil {
		return nil, nil, err
	}
	gone := map[string]bool{}
	for _, s := range songs {
		files = append(files, s.File)
		gone[s.File] = true
	}
	cards = []CardRef{}
	for id, c := range b.cards {
		if c.Music == nil {
			continue
		}
		cs, err := b.SongsOf(*c.Music)
		if err != nil {
			return nil, nil, err
		}
		if slices.ContainsFunc(cs, func(s library.Song) bool { return gone[s.File] }) {
			cards = append(cards, CardRef{ID: id, Name: c.Name})
		}
	}
	slices.SortFunc(cards, func(a, b CardRef) int { return strings.Compare(a.ID, b.ID) })
	return files, cards, nil
}

// ReleaseFiles takes files out of the play queue before they are deleted, so
// that the player carries on with the rest (or stops if nothing is left).
// Call from Do.
func (b *Box) ReleaseFiles(files []string) error {
	b.endErrorSound()
	c := b.cfg.MPD
	q, err := b.cfg.Library.Queue()
	if err != nil {
		return err
	}
	for i := len(q) - 1; i >= 0; i-- {
		if slices.Contains(files, q[i].File) {
			if _, err := c.Do("delete", strconv.Itoa(i)); err != nil {
				return err
			}
		}
	}
	b.queue = slices.DeleteFunc(b.queue, func(f string) bool { return slices.Contains(files, f) })
	return nil
}

func (b *Box) onCard(ev hw.CardEvent) {
	if !ev.Present {
		if b.state.CardOnReader == ev.ID {
			b.state.CardOnReader = ""
			now := b.cfg.Clock.Now()
			b.gone = &liftedCard{id: ev.ID, at: now}
			log.Printf("card %q: no longer read", ev.ID)
		}
		// Hold mode: the card counts as removed after liftDelay.
		if b.cfg.Settings.CardMode == settings.HoldMode && b.state.Card == ev.ID {
			b.lift = &liftedCard{id: ev.ID, at: b.cfg.Clock.Now()}
		}
		return
	}
	if b.lift != nil && b.lift.id == ev.ID {
		b.lift = nil // a misread
	}
	if g := b.gone; g != nil {
		if g.id == ev.ID {
			log.Printf("card %q: read again after %s", ev.ID, b.cfg.Clock.Now().Sub(g.at).Round(time.Millisecond))
		}
		b.gone = nil
	}
	b.state.CardOnReader = ev.ID
	if b.state.PowerOff {
		// Placed during the shutdown, which blocks the event loop.
		log.Printf("card %q: ignored, the box is powering off", ev.ID)
		return
	}
	if b.assigning() {
		// The card gets the assignment instead of playing.
		b.recognise(ev.ID)
		return
	}
	if b.checking != nil {
		b.checkCard(ev.ID)
		return
	}
	card, ok := b.cards[ev.ID]
	if !ok {
		log.Printf("unknown card %q", ev.ID)
		b.state.UnknownCard = ev.ID
		b.playErrorSound()
		return
	}
	if err := card.Validate(); err != nil {
		log.Printf("card %q: %v", ev.ID, err)
		b.playErrorSound()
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
	if ev.ID == b.state.Card && !b.state.Starting && b.placedAgain() {
		return
	}
	b.waiting = &waitingCard{id: ev.ID, card: card}
}

// placedAgain handles the card that started the current music being placed
// again. In tap mode that toggles between pause and resume, in hold mode it
// continues a pause. It returns false if nothing plays, so that the card
// starts its music.
func (b *Box) placedAgain() bool {
	c := b.cfg.MPD
	b.endErrorSound()
	st, err := c.Map("status")
	if err != nil || (st["state"] != "play" && st["state"] != "pause") {
		return false
	}
	// The latest action wins: a card that waited for the scan doesn't start.
	b.waiting = nil
	b.state.BrokenCard, b.state.UnknownCard = "", ""
	switch {
	case st["state"] == "pause":
		_, err = c.Do("pause", "0")
	case b.cfg.Settings.CardMode == settings.TapMode:
		_, err = c.Do("pause", "1")
	}
	if err != nil {
		log.Printf("card %q placed again: %v", b.state.Card, err)
	}
	return true
}

// checkLift pauses the music of a card that has been gone for liftDelay.
func (b *Box) checkLift() {
	l := b.lift
	if l == nil || b.cfg.Clock.Now().Before(l.at.Add(liftDelay)) {
		return
	}
	b.lift = nil
	// Only music that this card started stops with it.
	if b.cfg.Settings.CardMode != settings.HoldMode || b.state.Card != l.id || b.state.Starting {
		return
	}
	if e := b.errSound; e != nil {
		// The error sound of another card plays over the music: it ends, and
		// the music then stays paused.
		if e.playback == "play" {
			e.playback = "pause"
		}
		return
	}
	if st, err := b.cfg.MPD.Map("status"); err == nil && st["state"] == "play" {
		if _, err := b.cfg.MPD.Do("pause", "1"); err != nil {
			log.Printf("pausing after card %q was removed: %v", l.id, err)
		} else {
			log.Printf("card %q: music paused, the card is gone", l.id)
		}
	}
}

// playErrorSound plays the error sound over the music, which continues
// afterwards from where it was.
func (b *Box) playErrorSound() {
	if b.cfg.ErrorSound == "" || b.state.Starting || b.state.PowerOff || b.errSound != nil {
		return
	}
	c := b.cfg.MPD
	st, err := c.Map("status")
	if err != nil {
		return
	}
	e := &errorSound{playback: st["state"], started: time.Now()}
	args := []string{"file://" + b.cfg.ErrorSound}
	if e.playback == "play" || e.playback == "pause" {
		cs, err := c.Map("currentsong")
		if err != nil || cs["Id"] == "" {
			return
		}
		e.songID, e.elapsed = cs["Id"], st["elapsed"]
		e.song = &Song{File: cs["file"], Title: cs["Title"]}
		// Before the current song: it goes on when the error sound ends.
		args = append(args, cs["Pos"])
	} else {
		e.playback = "stop"
		if _, err := c.Do("clear"); err != nil {
			return
		}
	}
	ps, err := c.Do("addid", args...)
	if err != nil {
		log.Printf("error sound: %v", err)
		return
	}
	for _, p := range ps {
		if p.Key == "Id" {
			e.id = p.Value
		}
	}
	b.setMPDRepeat(RepeatOff) // the sound plays once
	if _, err := c.Do("playid", e.id); err != nil {
		log.Printf("error sound: %v", err)
		c.Do("deleteid", e.id)
		b.applyRepeat()
		return
	}
	b.errSound = e
}

// checkErrorSound continues the music once the error sound has ended.
func (b *Box) checkErrorSound() {
	e := b.errSound
	if e == nil {
		return
	}
	st, err := b.cfg.MPD.Map("status")
	if err == nil && st["state"] == "play" && st["songid"] == e.id && time.Since(e.started) < errorSoundTimeout {
		return
	}
	b.endErrorSound()
}

// endErrorSound stops the error sound if it still plays and continues the
// music where it was.
func (b *Box) endErrorSound() {
	e := b.errSound
	if e == nil {
		return
	}
	b.errSound = nil
	c := b.cfg.MPD
	defer b.applyRepeat()
	// If the sound still plays, MPD goes on with the music after removing it.
	c.Do("deleteid", e.id)
	if e.playback == "stop" {
		c.Do("clear")
		return
	}
	if e.playback == "pause" {
		c.Do("pause", "1")
	}
	if _, err := c.Do("seekid", e.songID, e.elapsed); err != nil {
		log.Printf("continuing after the error sound: %v", err)
	}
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
	b.sleepUsed()
	switch name {
	case "shutdown":
		// Before asking MPD anything: the box must switch off without it, too.
		return b.shutdown()
	case "play_pause", "next", "previous":
		b.endErrorSound()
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
			// After power-on, play continues the last used card's music.
			if !b.playLastCard() {
				_, err = c.Do("play")
			}
		}
	case "next":
		pos, ok := atoi(st["song"])
		n, _ := atoi(st["playlistlength"])
		// With repeat "all", MPD goes on with the first song after the last.
		if ok && (pos+1 < n || b.repeat == RepeatAll) {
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
		if b.muted {
			return nil
		}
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
	b.CancelSleepTimer() // the shutdown sound at the volume from before
	// A card that still waits must not start its music after the shutdown.
	b.waiting = nil
	b.endErrorSound()
	b.savePosition()
	b.state.Card = "" // its music is replaced by the shutdown sound
	b.endStartup()
	if err := store.Save(b.cfg.CardsFile, b.cards); err != nil {
		log.Printf("shutdown: saving cards: %v", err)
	}
	b.state.ShuttingDown = true
	c := b.cfg.MPD
	b.resetRepeat() // the sound must end, and so must MPD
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
		songs, err = b.SongsOf(*w.card.Music)
		if err == nil && len(songs) == 0 {
			log.Printf("card %q: its music no longer exists", w.id)
			b.state.BrokenCard = w.id
			b.playErrorSound()
			return
		}
		// Commands run only now: a broken card leaves the current music alone.
		if err == nil {
			b.runCommands(w.id, w.card.Commands)
			err = b.startMusic(w.id, w.card, songs)
		}
	}
	if err != nil {
		log.Printf("card %q: %v", w.id, err)
		return
	}
	b.state.Card = w.id
	b.state.BrokenCard, b.state.UnknownCard = "", ""
	b.positions.LastCard = w.id
	b.writePositions()
}

// playLastCard starts the music of the card used last, as if it was placed
// again. It returns false if there is no such card or it has no music.
func (b *Box) playLastCard() bool {
	id := b.positions.LastCard
	card, ok := b.cards[id]
	if !ok || card.Music == nil {
		return false
	}
	songs, err := b.SongsOf(*card.Music)
	if err != nil || len(songs) == 0 {
		return false
	}
	if err := b.startMusic(id, card, songs); err != nil {
		log.Printf("last card %q: %v", id, err)
		return false
	}
	b.state.Card = id
	return true
}

// startMusic plays the card's songs with its play options: the volume is set
// first, then the music starts where the card's resume position is.
func (b *Box) startMusic(id string, card store.Card, songs []library.Song) error {
	b.savePosition() // of the card whose music this replaces
	resume := !card.FromBeginning || b.lastStarted == id
	songs, pos, shuffle := b.arrange(id, card.Shuffle, songs, resume)
	if card.Volume != nil {
		if err := b.SetVolume(*card.Volume); err != nil {
			log.Printf("card %q: volume: %v", id, err)
		}
	}
	if err := b.play(songs, pos); err != nil {
		return err
	}
	b.setOrder(card.Music, shuffle)
	b.lastStarted = id
	return nil
}

// arrange puts songs in the order they play and finds the resume position in
// it. The position is nil if the music starts over: the card has none, it
// shouldn't resume or its song is gone. The last result is true if the order
// is random: the card's option, unless its position remembers an order that
// was chosen in the Player.
func (b *Box) arrange(id string, shuffle bool, songs []library.Song, resume bool) ([]library.Song, *playPosition, bool) {
	p, ok := b.positions.Cards[id]
	if !ok || !resume {
		if shuffle {
			songs = shuffled(songs)
		}
		return songs, nil, shuffle
	}
	ordered := songs
	random := shuffle
	if p.Shuffle != nil {
		random = *p.Shuffle
	}
	if random {
		ordered = continueOrder(p.Order, p.File, songs)
	}
	for i, s := range ordered {
		if s.File == p.File {
			return ordered, &playPosition{index: i, elapsed: p.Elapsed}, random
		}
	}
	// Starting over: the card's own option applies again.
	if shuffle {
		songs = shuffled(songs)
	}
	return songs, nil, shuffle
}

func shuffled(songs []library.Song) []library.Song {
	out := slices.Clone(songs)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// continueOrder returns songs in the saved order, without the songs that are
// gone. Songs that are new go at a random place after the current song.
func continueOrder(order []string, current string, songs []library.Song) []library.Song {
	byFile := map[string]library.Song{}
	for _, s := range songs {
		byFile[s.File] = s
	}
	var out []library.Song
	seen := map[string]bool{}
	for _, f := range order {
		if s, ok := byFile[f]; ok && !seen[f] {
			out = append(out, s)
			seen[f] = true
		}
	}
	cur := slices.IndexFunc(out, func(s library.Song) bool { return s.File == current })
	for _, s := range songs {
		if seen[s.File] {
			continue
		}
		at := len(out)
		if cur >= 0 {
			at = cur + 1 + rand.IntN(len(out)-cur)
		} else if len(out) > 0 {
			at = rand.IntN(len(out) + 1)
		}
		out = slices.Insert(out, at, s)
	}
	return out
}

// SongsOf returns the songs a card's music stands for, in playing order.
func (b *Box) SongsOf(m store.Music) ([]library.Song, error) {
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

// play replaces the queue with songs and plays them, from pos if it isn't nil.
func (b *Box) play(songs []library.Song, pos *playPosition) error {
	c := b.cfg.MPD
	b.errSound = nil // the queue is cleared
	b.resetRepeat()  // other music starts without repeat
	if _, err := c.Do("clear"); err != nil {
		return err
	}
	b.queue = b.queue[:0]
	for _, s := range songs {
		if _, err := c.Do("add", s.File); err != nil {
			return err
		}
		b.queue = append(b.queue, s.File)
	}
	if pos != nil {
		// Seek starts playing from a stopped queue. A play command after it
		// can restart the song from its beginning.
		_, err := c.Do("seek", strconv.Itoa(pos.index), strconv.FormatFloat(pos.elapsed, 'f', 3, 64))
		if err == nil {
			return nil
		}
		log.Printf("continuing at the resume position: %v", err)
	}
	_, err := c.Do("play")
	return err
}

// playPosition is a place in a queue.
type playPosition struct {
	index   int
	elapsed float64
}

// savePosition stores where the card that started the current music is, if
// the music plays or is paused. It saves on pause, on a song change, and every
// positionInterval, so that a power cut loses little.
func (b *Box) savePosition() {
	if b.state.Card == "" || b.errSound != nil || b.state.Starting || b.state.ShuttingDown || b.fadingNow() {
		return
	}
	c := b.cfg.MPD
	st, err := c.Map("status")
	if err != nil || (st["state"] != "play" && st["state"] != "pause") {
		return
	}
	cs, err := c.Map("currentsong")
	if err != nil || cs["file"] == "" {
		return
	}
	elapsed, _ := strconv.ParseFloat(st["elapsed"], 64)
	pos := store.Position{File: cs["file"], Elapsed: elapsed}
	if b.shuffled {
		pos.Order = slices.Clone(b.queue)
	}
	if card := b.cards[b.state.Card]; b.shuffled != card.Shuffle {
		// An order chosen in the Player: the card's option doesn't apply.
		shuffled := b.shuffled
		pos.Shuffle = &shuffled
	}
	b.positions.Cards[b.state.Card] = pos
	b.posSaved, b.posSong = b.cfg.Clock.Now(), cs["Id"]
	b.writePositions()
}

func (b *Box) writePositions() {
	if b.cfg.PositionsFile == "" {
		return
	}
	if err := store.SavePositions(b.cfg.PositionsFile, b.positions); err != nil {
		log.Printf("saving resume positions: %v", err)
	}
}

// forgetPosition deletes the resume position of a card.
func (b *Box) forgetPosition(id string) {
	if _, ok := b.positions.Cards[id]; !ok {
		return
	}
	delete(b.positions.Cards, id)
	b.writePositions()
}

// Register stores a card and saves the cards file. Call from Do.
func (b *Box) Register(id string, c store.Card) error {
	next := store.Cards{}
	for k, v := range b.cards {
		next[k] = v
	}
	old, existed := b.cards[id]
	next[id] = c
	if err := store.Save(b.cfg.CardsFile, next); err != nil {
		return err
	}
	b.cards = next
	b.state.CardsVersion++
	if b.state.UnknownCard == id {
		// The offer to register this card is taken.
		b.state.UnknownCard = ""
	}
	if !existed || !reflect.DeepEqual(old.Music, c.Music) || old.Shuffle != c.Shuffle {
		// A card with other music or another song order doesn't continue the
		// old position.
		b.forgetPosition(id)
		if b.state.Card == id {
			// The music that plays isn't the card's music any more.
			b.state.Card = ""
		}
	}
	return nil
}

// DismissUnknownCard withdraws the offer to register the card that was last
// placed. Call from Do.
func (b *Box) DismissUnknownCard() { b.state.UnknownCard = "" }

// ErrCardKnown is returned when registering a card that is registered already.
var ErrCardKnown = errors.New("the card is registered already")

// ErrNoCard is returned for a card that isn't registered.
var ErrNoCard = errors.New("no such card")

// CardInfo is a registered card as the web UI shows it.
type CardInfo struct {
	ID string `json:"id"`
	store.Card
	// Title is the name, or the name of the music if the card has none.
	Title string `json:"title"`
	// File is the first song of the music, for its cover.
	File string `json:"file,omitempty"`
	// Broken is true if the card's music no longer exists.
	Broken bool `json:"broken"`
}

// CardList returns the registered cards sorted by title. Call from Do.
func (b *Box) CardList() []CardInfo {
	out := []CardInfo{}
	for id, c := range b.cards {
		out = append(out, b.cardInfo(id, c))
	}
	slices.SortFunc(out, func(a, b CardInfo) int {
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// cardInfo describes a registered card for the web UI.
func (b *Box) cardInfo(id string, c store.Card) CardInfo {
	info := CardInfo{ID: id, Card: c, Title: c.Name}
	if c.Music != nil {
		songs, err := b.SongsOf(*c.Music)
		if len(songs) > 0 {
			info.File = songs[0].File
		} else {
			// Like placing the card: only music that is gone, not a failed read.
			info.Broken = err == nil
		}
		if info.Title == "" {
			info.Title = musicName(*c.Music, songs)
		}
	}
	if info.Title == "" {
		info.Title = id
	}
	return info
}

// musicName names a card after its music.
func musicName(m store.Music, songs []library.Song) string {
	switch m.Type {
	case "album":
		return m.Album
	case "song":
		if len(songs) > 0 && songs[0].Title != "" {
			return songs[0].Title
		}
	}
	return path.Base(m.Path)
}

// HasCard says whether a card is registered. Call from Do.
func (b *Box) HasCard(id string) bool { _, ok := b.cards[id]; return ok }

// RemoveCard unregisters a card, together with its resume position. Call from Do.
func (b *Box) RemoveCard(id string) error {
	next := store.Cards{}
	for k, v := range b.cards {
		if k != id {
			next[k] = v
		}
	}
	if err := store.Save(b.cfg.CardsFile, next); err != nil {
		return err
	}
	b.cards = next
	b.state.CardsVersion++
	b.forgetPosition(id)
	if b.positions.LastCard == id {
		b.positions.LastCard = ""
		b.writePositions()
	}
	if b.state.Card == id {
		b.state.Card = ""
	}
	return nil
}

// saveSettings saves changed settings and uses them from now on. A file that
// the owner edited by hand and that is invalid must not be overwritten.
func (b *Box) saveSettings(s settings.Settings) error {
	if b.cfg.SettingsError != "" {
		return ErrSettingsFile
	}
	if err := settings.Save(b.cfg.SettingsFile, b.cfg.LastWorkingSettingsFile, s); err != nil {
		return err
	}
	b.cfg.Settings = s
	// The file now has only what this version knows.
	b.state.SettingsIgnored = nil
	return nil
}

// SetCardMode changes the card mode and saves it. Playback goes on. Call from Do.
func (b *Box) SetCardMode(mode string) error {
	if mode != settings.HoldMode && mode != settings.TapMode {
		return ErrInvalidCardMode
	}
	s := b.cfg.Settings
	s.CardMode = mode
	if err := b.saveSettings(s); err != nil {
		return err
	}
	b.state.CardMode = mode
	b.lift = nil
	return nil
}

// PinHash is the stored hash of the PIN, empty if there is none. Call from Do.
func (b *Box) PinHash() string { return b.cfg.Settings.PinHash }

// Now is the box's clock. Call from Do.
func (b *Box) Now() time.Time { return b.cfg.Clock.Now() }

// SetPinHash stores the hash of a new PIN, or removes the PIN if it is
// empty. Call from Do.
func (b *Box) SetPinHash(hash string) error {
	s := b.cfg.Settings
	s.PinHash = hash
	if err := b.saveSettings(s); err != nil {
		return err
	}
	b.state.PinSet = hash != ""
	b.Used()
	return nil
}

// SetIdleShutdown changes the idle time in minutes (0 turns the shutdown off)
// and saves it. Call from Do.
func (b *Box) SetIdleShutdown(minutes int) error {
	if minutes < 0 {
		return ErrInvalidIdleTime
	}
	s := b.cfg.Settings
	s.IdleShutdownMinutes = minutes
	if err := b.saveSettings(s); err != nil {
		return err
	}
	b.state.IdleShutdownMinutes = minutes
	b.Used()
	return nil
}

// SettingsChange holds the settings to change: nil leaves one as it is.
type SettingsChange struct {
	CardMode            *string
	StartupVolume       *int
	MaxVolume           *int
	IdleShutdownMinutes *int
	StartupSound        *bool
	Language            *string
}

// ChangeSettings validates the changes as a whole, saves them and applies
// them at once, without interrupting playback. A volume above a lowered
// maximum is lowered too. Call from Do.
func (b *Box) ChangeSettings(c SettingsChange) error {
	if b.cfg.SettingsError != "" {
		return ErrSettingsFile
	}
	s := b.cfg.Settings
	if c.CardMode != nil {
		s.CardMode = *c.CardMode
	}
	if c.StartupVolume != nil {
		s.StartupVolume = *c.StartupVolume
	}
	if c.MaxVolume != nil {
		s.MaxVolume = *c.MaxVolume
	}
	if c.IdleShutdownMinutes != nil {
		s.IdleShutdownMinutes = *c.IdleShutdownMinutes
	}
	if c.StartupSound != nil {
		s.StartupSound = *c.StartupSound
	}
	if c.Language != nil {
		s.Language = *c.Language
	}
	if err := s.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	if err := b.saveSettings(s); err != nil {
		return err
	}
	b.state.CardMode = s.CardMode
	b.state.StartupVolume = s.StartupVolume
	b.state.MaxVolume = s.MaxVolume
	b.state.IdleShutdownMinutes = s.IdleShutdownMinutes
	b.state.StartupSound = s.StartupSound
	b.state.Language = s.Language
	if c.CardMode != nil {
		b.lift = nil
	}
	if b.state.Volume > s.MaxVolume {
		if err := b.SetVolume(s.MaxVolume); err != nil {
			log.Printf("lowering the volume: %v", err)
		}
	}
	b.Used()
	return nil
}

// refresh reads MPD's status and publishes the state when it changed.
func (b *Box) refresh() {
	if st, err := b.cfg.MPD.Map("status"); err == nil {
		prev := b.state.Playback
		switch st["state"] {
		case "play", "pause":
			b.state.Playback = st["state"]
		default:
			b.state.Playback = "stop"
		}
		if b.muted {
			b.state.Volume = b.mutedVolume
		} else if b.sleep != nil && b.sleep.faded {
			// The fade-out isn't shown: the volume from before.
			b.state.Volume = b.sleep.volume
		} else if v, err := strconv.Atoi(st["volume"]); err == nil {
			b.state.Volume = v
		}
		if b.sleep != nil {
			b.state.Sleep = &SleepState{Left: max(0, b.sleep.end.Sub(b.cfg.Clock.Now()).Seconds())}
		} else {
			b.state.Sleep = nil
		}
		wasScanning := b.state.Scanning
		_, b.state.Scanning = st["updating_db"]
		if wasScanning && !b.state.Scanning {
			// The music may have changed, so cards may have become broken or whole.
			b.state.CardsVersion++
		}
		b.state.Song = nil
		if b.errSound == nil {
			b.refreshQueue(st)
		}
		if b.state.Playback != "stop" {
			if cs, err := b.cfg.MPD.Map("currentsong"); err == nil && cs["file"] != "" {
				b.state.Song = &Song{File: cs["file"], Title: cs["Title"]}
			}
		}
		if b.errSound != nil {
			// The music goes on after the error sound: show it as playing.
			b.state.Playback, b.state.Song = b.errSound.playback, b.errSound.song
		} else if b.state.Playback == "stop" {
			if prev == "play" && b.state.Card != "" && !b.state.Starting {
				// The music played to its end: next time it starts over.
				b.forgetPosition(b.state.Card)
			}
			b.state.Card = ""
			b.music, b.shuffled, b.state.Shuffled = nil, false, false
			if b.repeat != RepeatOff {
				b.resetRepeat()
			}
		} else if b.state.Card != "" && !b.state.Starting &&
			(prev != b.state.Playback || st["songid"] != b.posSong || b.cfg.Clock.Now().Sub(b.posSaved) >= positionInterval) {
			b.savePosition()
		}
	}
	js, err := json.Marshal(b.state)
	if err != nil {
		return
	}
	// Time passing alone isn't a change.
	elapsed, sleep := b.state.Elapsed, b.state.Sleep
	b.state.Elapsed = 0
	if sleep != nil {
		b.state.Sleep = &SleepState{}
	}
	key, err := json.Marshal(b.state)
	b.state.Elapsed, b.state.Sleep = elapsed, sleep
	if err != nil || (bytes.Equal(key, b.curKey) && !b.elapsedFresh) {
		return
	}
	b.elapsedFresh = false
	b.curKey = key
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

// MarkFresh makes the next refresh publish the state with the current elapsed
// time, so that a client that just connected starts with the right time. Call
// from Do.
func (b *Box) MarkFresh() { b.elapsedFresh = true }

// refreshQueue takes the queue, the song's place in it and the time of the
// current song from MPD's status. The sounds of the box aren't music: while
// one plays, the state keeps what it showed.
func (b *Box) refreshQueue(st map[string]string) {
	if b.state.Starting {
		return
	}
	if v := st["playlist"]; v != b.queueVersion {
		if q, err := b.cfg.Library.Queue(); err == nil {
			b.state.Queue, b.queueVersion = q, v
		}
	}
	b.state.SongIndex = -1
	b.state.Elapsed, b.state.Duration = 0, 0
	if b.state.Playback == "stop" {
		return
	}
	if n, ok := atoi(st["song"]); ok {
		b.state.SongIndex = n
	}
	b.state.Elapsed, _ = strconv.ParseFloat(st["elapsed"], 64)
	b.state.Duration, _ = strconv.ParseFloat(st["duration"], 64)
	if _, d, ok := strings.Cut(st["time"], ":"); ok && b.state.Duration == 0 {
		b.state.Duration, _ = strconv.ParseFloat(d, 64)
	}
}
