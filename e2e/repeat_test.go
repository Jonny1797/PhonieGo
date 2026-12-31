package e2e

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

func setRepeat(b *box, mode string) { b.post("/api/repeat", "value", mode) }

// repeatBox plays card N (8 songs of 20 s, in order) with the given repeat mode.
func repeatBox(t *testing.T, mode string) (*box, string, string, <-chan state) {
	t.Helper()
	b, data, music, ev := shuffleBox(t, "N")
	if mode != "off" {
		setRepeat(b, mode)
		waitFor(t, ev, "repeat "+mode, func(s state) bool { return s.Repeat == mode })
	}
	return b, data, music, ev
}

func TestRepeatAllGoesOnWithTheFirstSongAfterTheLast(t *testing.T) {
	b, data, _, ev := repeatBox(t, "all")
	mpdStatus(t, data, "play 7", "seekcur 19")
	s := waitFor(t, ev, "first song again", func(s state) bool { return s.SongIndex == 0 && s.Playback == "play" })
	if s.Repeat != "all" || s.Card != "N" {
		t.Fatalf("%+v", s)
	}
	_ = b
}

func TestNextOnTheLastSongGoesToTheFirstWithRepeatAll(t *testing.T) {
	cases := map[string]func(t *testing.T, b *box, data string){
		"web UI": func(t *testing.T, b *box, data string) { command(b, "next") },
		"button": func(t *testing.T, b *box, data string) { tapButton(b, "n") },
		"card": func(t *testing.T, b *box, data string) {
			b.post("/dev/register", "id", "NX", "commands", "next")
			advance(b, "1h") // a command card isn't run just after power-on
			b.post("/dev/place", "id", "NX")
		},
	}
	for name, do := range cases {
		t.Run(name, func(t *testing.T) {
			data, music := setupOptions(t, "hold")
			writeCards(t, data, shuffleCards)
			buttonSettings(t, data, `"buttons":[{"name":"n","pin":5,"short":"next"}]`)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "N")
			waitFor(t, ev, "N playing", isPlayingCard("N"))
			setRepeat(b, "all")
			waitFor(t, ev, "repeat all", func(s state) bool { return s.Repeat == "all" })
			mpdStatus(t, data, "play 7", "seekcur 5")
			waitFor(t, ev, "last song", func(s state) bool { return s.SongIndex == 7 })
			do(t, b, data)
			waitFor(t, ev, "first song", func(s state) bool { return s.SongIndex == 0 && s.Playback == "play" })
		})
	}
}

func TestRepeatOneStartsTheSongAgainAndNextAndPreviousStillChangeIt(t *testing.T) {
	b, data, _, ev := repeatBox(t, "one")
	mpdStatus(t, data, "play 2", "seekcur 19")
	s := waitFor(t, ev, "song 3 again", func(s state) bool { return s.SongIndex == 2 && s.Elapsed < 10 && s.Playback == "play" })
	if s.Repeat != "one" {
		t.Fatalf("%+v", s)
	}
	command(b, "next")
	waitFor(t, ev, "song 4", func(s state) bool { return s.SongIndex == 3 })
	mpdStatus(t, data, "seekcur 19")
	waitFor(t, ev, "song 4 again", func(s state) bool { return s.SongIndex == 3 && s.Elapsed < 10 })
	mpdStatus(t, data, "seekcur 1")
	command(b, "previous")
	waitFor(t, ev, "song 3", func(s state) bool { return s.SongIndex == 2 })
	mpdStatus(t, data, "seekcur 19")
	waitFor(t, ev, "song 3 repeats", func(s state) bool { return s.SongIndex == 2 && s.Elapsed < 10 })
	// The last song has no successor, as without repeat.
	mpdStatus(t, data, "play 7")
	waitFor(t, ev, "last song", func(s state) bool { return s.SongIndex == 7 })
	command(b, "next")
	if st := mpdStatus(t, data); st["song"] != "7" || st["state"] != "play" {
		t.Fatalf("%v", st)
	}
}

func TestWithRepeatOffTheMusicEndsAsBefore(t *testing.T) {
	b, data, _, ev := repeatBox(t, "off")
	mpdStatus(t, data, "play 7")
	waitFor(t, ev, "last song", func(s state) bool { return s.SongIndex == 7 })
	command(b, "next")
	if st := mpdStatus(t, data); st["song"] != "7" || st["state"] != "play" {
		t.Fatalf("next on the last song: %v", st)
	}
	mpdStatus(t, data, "seekcur 19.5")
	s := waitFor(t, ev, "the end", func(s state) bool { return s.Playback == "stop" })
	if s.Repeat != "off" {
		t.Fatalf("%+v", s)
	}
}

func TestAShuffledOrderStaysTheSameInTheSecondRound(t *testing.T) {
	b, data, _, ev := repeatBox(t, "all")
	setShuffle(b, true)
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	order := queue(b)
	mpdStatus(t, data, "play 7", "seekcur 19")
	waitFor(t, ev, "second round", func(s state) bool { return s.SongIndex == 0 && s.Playback == "play" })
	if q := queue(b); !slices.Equal(q, order) {
		t.Fatalf("want %v, got %v", order, q)
	}
	// Shuffling again makes a new order and keeps repeat.
	setShuffle(b, false)
	s := waitFor(t, ev, "not shuffled", func(s state) bool { return !s.Shuffled && s.Playback == "play" })
	if s.Repeat != "all" {
		t.Fatalf("%+v", s)
	}
}

func TestOtherMusicStartsWithoutRepeatAndTheSameCardKeepsIt(t *testing.T) {
	for _, other := range []string{"card", "web"} {
		t.Run(other, func(t *testing.T) {
			b, data, _, ev := repeatBox(t, "all")
			// Lifting and placing the same card again keeps it, also while paused.
			lift(t, b, ev, "N")
			advance(b, "5s")
			waitFor(t, ev, "paused", isPaused)
			b.post("/dev/place", "id", "N")
			s := waitFor(t, ev, "playing again", isPlayingCard("N"))
			if s.Repeat != "all" {
				t.Fatalf("repeat lost: %+v", s)
			}
			if other == "card" {
				b.post("/dev/place", "id", "B")
				waitFor(t, ev, "B", isPlayingCard("B"))
			} else {
				b.post("/api/play", "folder", "Many")
			}
			s = waitFor(t, ev, "other music", func(s state) bool { return s.Playback == "play" && s.Repeat == "off" })
			if st := mpdStatus(t, data); st["repeat"] != "0" || st["single"] != "0" {
				t.Fatalf("MPD still repeats: %v", st)
			}
		})
	}
}

func TestTheUnknownCardSoundPlaysOnceInEveryRepeatModeAndTheMusicGoesOn(t *testing.T) {
	for _, mode := range []string{"off", "all", "one"} {
		t.Run(mode, func(t *testing.T) {
			b, data, _, ev := repeatBox(t, mode)
			mpdStatus(t, data, "play 3", "seekcur 5")
			b.post("/dev/place", "id", "FFFF")
			waitUntil(t, "the sound is over", func() bool {
				st := mpdStatus(t, data)
				return st["playlistlength"] == "8" && st["song"] == "3" && st["state"] == "play"
			})
			time.Sleep(500 * time.Millisecond)
			st := mpdStatus(t, data)
			if st["playlistlength"] != "8" || st["song"] != "3" || st["state"] != "play" {
				t.Fatalf("the sound repeated or the music was lost: %v", st)
			}
			if e := elapsedOf(t, data); e < 4.5 {
				t.Fatalf("the music must go on where it was, got %v", e)
			}
			wantRepeat, wantSingle := map[string]string{"off": "0", "all": "1", "one": "1"}[mode], map[string]string{"off": "0", "all": "0", "one": "1"}[mode]
			if st["repeat"] != wantRepeat || st["single"] != wantSingle {
				t.Fatalf("repeat after the sound: %v", st)
			}
			waitFor(t, ev, "repeat in the state", func(s state) bool { return s.Repeat == mode })
		})
	}
}

func TestShuttingDownWithRepeatOnTakesNoLongerThanWithout(t *testing.T) {
	took := map[string]time.Duration{}
	for _, mode := range []string{"off", "one", "all"} {
		b, _, _, ev := repeatBox(t, mode)
		start := time.Now()
		command(b, "shutdown") // returns once power-off was requested
		waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
		took[mode] = time.Since(start)
		b.stop()
	}
	for _, mode := range []string{"one", "all"} {
		if took[mode] > took["off"]+2*time.Second {
			t.Fatalf("shutdown with repeat %s took %v, without %v", mode, took[mode], took["off"])
		}
	}
}

func TestAfterARestartRepeatIsOffAndTheStartupSoundPlaysOnce(t *testing.T) {
	data, music := setupOptions(t, "hold")
	writeCards(t, data, shuffleCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "N")
	waitFor(t, ev, "N playing", isPlayingCard("N"))
	setRepeat(b, "one")
	waitFor(t, ev, "repeat one", func(s state) bool { return s.Repeat == "one" })
	b.stop()
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":true}`)
	b = start(t, data, music)
	ev = b.events()
	s := waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	if s.Repeat != "off" {
		t.Fatalf("%+v", s)
	}
	waitFor(t, ev, "the end of the startup", func(s state) bool { return !s.Starting })
	if st := mpdStatus(t, data); st["repeat"] != "0" || st["single"] != "0" || st["state"] != "stop" {
		t.Fatalf("the startup sound repeated or MPD kept repeat: %v", st)
	}
}

func TestRepeatNeedsNoPINAndEveryWebUIShowsIt(t *testing.T) {
	b, _, _, ev := pinBox(t)
	playing(t, b, ev)
	locked := newBrowser(t)
	other := b.events()
	for _, mode := range []string{"all", "one"} {
		if code, body := locked.post(b, "/api/repeat", "value", mode); code != 200 {
			t.Fatalf("repeat %s: %d %s", mode, code, body)
		}
		waitFor(t, ev, mode, func(s state) bool { return s.Repeat == mode })
		waitFor(t, other, mode+" in the second web UI", func(s state) bool { return s.Repeat == mode })
	}
	if code, _ := locked.post(b, "/api/repeat", "value", "twice"); code != 400 {
		t.Fatalf("want 400, got %d", code)
	}
}

func TestRepeatWithoutMusicIsRefused(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	if code, _ := b.form(t, "/api/repeat", url.Values{"value": {"all"}}); code != 409 {
		t.Fatalf("want 409, got %d", code)
	}
}

func TestRepeatedMusicThatCanBeHeardKeepsTheBoxFromBeingIdle(t *testing.T) {
	b, _, _, ev := repeatBox(t, "one")
	for i := 0; i < 4; i++ {
		advance(b, "2h")
	}
	notPoweredOff(t, b, "")
	b.post("/api/mute", "value", "true")
	waitFor(t, ev, "muted", func(s state) bool { return s.Muted })
	advance(b, "30m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}
