package e2e

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const twoCards = `{"version":1,"cards":{
"A":{"name":"Story","music":{"type":"folder","path":"Story"}},
"B":{"name":"Other","music":{"type":"folder","path":"Other"}}}}`

func advance(b *box, d string) { b.post("/dev/clock", "advance", d) }

// lift lifts the card and waits until the box has noticed, so that a clock
// advance can't overtake the lift.
func lift(t *testing.T, b *box, ev <-chan state, id string) {
	t.Helper()
	b.post("/dev/lift", "id", id)
	waitFor(t, ev, "lifted "+id, func(s state) bool { return s.CardOnReader != id })
}

func isPlayingCard(id string) func(state) bool {
	return func(s state) bool { return s.Playback == "play" && s.Card == id }
}

// stays checks that no pushed state matches bad for a short moment.
func stays(t *testing.T, ev <-chan state, what string, bad func(state) bool) {
	t.Helper()
	timeout := time.After(700 * time.Millisecond)
	for {
		select {
		case s := <-ev:
			if bad(s) {
				t.Fatalf("%s: %+v", what, s)
			}
		case <-timeout:
			return
		}
	}
}

func isPaused(s state) bool { return s.Playback == "pause" }

func TestHoldModeLiftingPausesAndPlacingContinues(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	songID := mpdStatus(t, data)["songid"]

	lift(t, b, ev, "A")
	advance(b, "500ms")
	stays(t, ev, "paused before the card counted as removed", isPaused)
	advance(b, "1s")
	waitFor(t, ev, "paused", isPaused)

	b.post("/dev/place", "id", "A")
	s := waitFor(t, ev, "playing again", isPlayingCard("A"))
	if st := mpdStatus(t, data); st["songid"] != songID || st["playlistlength"] != "1" {
		t.Fatalf("placing the card again must continue, not restart: %v (state %+v)", st, s)
	}
}

func TestHoldModeMisreadDoesNotInterrupt(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))

	lift(t, b, ev, "A")
	advance(b, "900ms")
	b.post("/dev/place", "id", "A")
	advance(b, "5s")
	stays(t, ev, "a misread interrupted the music", func(s state) bool { return s.Playback != "play" })
	if st := mpdStatus(t, data); st["state"] != "play" {
		t.Fatalf("MPD: %v", st)
	}
}

func TestHoldModeLiftingACardThatDidNotStartThePlaybackDoesNothing(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A plays", isPlayingCard("A"))
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B plays", isPlayingCard("B"))

	// A isn't on the reader any more as far as the state shows, so a card
	// placed after it tells that the box has handled the lift.
	queued := mpdStatus(t, data)["playlistlength"]
	b.post("/dev/lift", "id", "A")
	b.post("/dev/place", "id", "FFFF")
	waitFor(t, ev, "lift handled", func(s state) bool { return s.CardOnReader == "FFFF" })
	// The unknown card's error sound must be over first: pausing the sound
	// instead of the music would hide the mistake.
	for i := 0; mpdStatus(t, data)["playlistlength"] != queued; i++ {
		if i > 200 {
			t.Fatal("the error sound doesn't end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	advance(b, "3s")
	stays(t, ev, "lifting A paused B's music", func(s state) bool { return s.Playback != "play" || s.Card != "B" })
}

func TestHoldModePlayWithoutTheCardGoesOnAfterLifting(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	lift(t, b, ev, "A")
	advance(b, "2s")
	waitFor(t, ev, "paused", isPaused)

	command(b, "play_pause")
	waitFor(t, ev, "playing without the card", isPlayingCard("A"))
	advance(b, "5s")
	stays(t, ev, "playback that goes on without the card paused", isPaused)
}

func TestHoldModePlacingTheSameCardWhilePlayingDoesNotRestart(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	id := mpdStatus(t, data)["songid"]
	b.post("/dev/place", "id", "A")
	stays(t, ev, "stopped", func(s state) bool { return s.Playback != "play" })
	if got := mpdStatus(t, data)["songid"]; got != id {
		t.Fatalf("the music restarted: song ID %s, was %s", got, id)
	}
}

func TestTapModeLiftingDoesNothingAndPlacingAgainToggles(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	b.post("/api/card-mode", "value", "tap")
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	lift(t, b, ev, "A")
	advance(b, "5s")
	stays(t, ev, "lifting paused in tap mode", func(s state) bool { return s.Playback != "play" })

	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "paused by placing again", isPaused)
	lift(t, b, ev, "A")
	advance(b, "5s")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "resumed by placing again", isPlayingCard("A"))
	if st := mpdStatus(t, data); st["playlistlength"] != "1" {
		t.Fatalf("the music must continue, not restart: %v", st)
	}
}

func TestTapModeWorksWithoutLiftEvents(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	b.post("/api/card-mode", "value", "tap")
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	// The reader reports the same card again, and never a lift.
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "paused", isPaused)
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
}

func TestTapModeDifferentCardSwitchesAtOnce(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	b.post("/api/card-mode", "value", "tap")
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A", isPlayingCard("A"))
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B", isPlayingCard("B"))
}

func TestCardModeIsSavedAndDoesNotInterruptPlayback(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	if s := next(t, ev); s.CardMode != "hold" {
		t.Fatalf("hold mode is the default: %+v", s)
	}
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	id := mpdStatus(t, data)["songid"]

	b.post("/api/card-mode", "value", "tap")
	waitFor(t, ev, "tap mode", func(s state) bool { return s.CardMode == "tap" })
	stays(t, ev, "changing the mode interrupted playback", func(s state) bool { return s.Playback != "play" })
	if got := mpdStatus(t, data)["songid"]; got != id {
		t.Fatalf("song changed from %s to %s", id, got)
	}

	b.stop()
	b2 := start(t, data, music)
	if s := next(t, b2.events()); s.CardMode != "tap" {
		t.Fatalf("the mode should survive a restart: %+v", s)
	}
}

func TestInvalidCardModeIsRefused(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	resp, err := http.PostForm(b.base+"/api/card-mode", url.Values{"value": {"swipe"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %s", resp.Status)
	}
	if s := next(t, b.events()); s.CardMode != "hold" {
		t.Fatalf("%+v", s)
	}
}

func TestHandEditedInvalidSettingsAreNotOverwrittenByTheCardMode(t *testing.T) {
	data, music := setup(t)
	bad := `{"version":1,"max_volume":500}`
	writeSettings(t, data, bad)
	b := start(t, data, music)
	resp, err := http.PostForm(b.base+"/api/card-mode", url.Values{"value": {"tap"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status %s", resp.Status)
	}
	got, _ := os.ReadFile(filepath.Join(data, "settings.json"))
	if string(got) != bad {
		t.Fatalf("the edited file changed: %s", got)
	}
}

func TestInvalidCardModeInSettingsFile(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"card_mode":"swipe"}`)
	b := start(t, data, music)
	s := next(t, b.events())
	if s.SettingsError == "" || !strings.Contains(s.SettingsError, "card_mode") {
		t.Fatalf("%+v", s)
	}
}

func TestUnknownCardPlaysErrorSoundOverTheMusic(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	time.Sleep(300 * time.Millisecond)
	before := mpdStatus(t, data)
	elapsed0, _ := strconv.ParseFloat(before["elapsed"], 64)

	b.post("/dev/place", "id", "FFFF")
	sawSound := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mpdStatus(t, data)["playlistlength"] == "2" {
			sawSound = true
		} else if sawSound {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !sawSound {
		t.Fatal("the error sound never reached MPD's queue")
	}
	after := mpdStatus(t, data)
	elapsed1, _ := strconv.ParseFloat(after["elapsed"], 64)
	if after["state"] != "play" || after["playlistlength"] != "1" || after["songid"] != before["songid"] || elapsed1 < elapsed0 {
		t.Fatalf("the music must go on where it was:\n before %v\n after %v", before, after)
	}
	s := waitFor(t, ev, "unknown card", func(s state) bool { return s.UnknownCard == "FFFF" })
	if s.Playback != "play" || s.Card != "A" {
		t.Fatalf("the state should show the music going on: %+v", s)
	}
}

func TestUnknownCardPlaysErrorSoundWithoutMusic(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "FFFF")
	s := waitFor(t, ev, "unknown card", func(s state) bool { return s.UnknownCard == "FFFF" })
	if s.Playback != "stop" {
		t.Fatalf("%+v", s)
	}
	deadline := time.Now().Add(5 * time.Second)
	for mpdStatus(t, data)["playlistlength"] != "0" {
		if time.Now().After(deadline) {
			t.Fatal("the error sound stays in the queue")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestErrorSoundKeepsPausedMusicPaused(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	command(b, "play_pause")
	waitFor(t, ev, "paused", isPaused)
	b.post("/dev/place", "id", "FFFF")
	// The sound is over when the queue holds the song alone again.
	deadline := time.Now().Add(5 * time.Second)
	sawSound := false
	for {
		st := mpdStatus(t, data)
		if st["playlistlength"] == "2" {
			sawSound = true
		} else if sawSound {
			if st["state"] != "pause" || st["playlistlength"] != "1" {
				t.Fatalf("paused music should stay paused: %v", st)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no error sound seen: %v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The error sound of another card must not swallow the pause that lifting the
// playing card causes.
func TestHoldModeLiftingPausesEvenIfTheErrorSoundPlays(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	lift(t, b, ev, "A")
	b.post("/dev/place", "id", "FFFF")
	waitFor(t, ev, "unknown card", func(s state) bool { return s.UnknownCard == "FFFF" })
	if n := mpdStatus(t, data)["playlistlength"]; n != "2" {
		t.Fatalf("the error sound doesn't play: %s songs in the queue", n)
	}
	advance(b, "2s")
	for i := 0; mpdStatus(t, data)["playlistlength"] != "1"; i++ {
		if i > 200 {
			t.Fatal("the error sound doesn't end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if st := mpdStatus(t, data); st["state"] != "pause" {
		t.Fatalf("the music plays on without its card: %v", st)
	}

	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing again", isPlayingCard("A"))
}

func TestTheLatestOfCloseActionsWins(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B, the latest card", isPlayingCard("B"))
	stays(t, ev, "an earlier card took over", func(s state) bool { return s.Card != "B" })

	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A on the reader", func(s state) bool { return s.CardOnReader == "A" })
	b.post("/api/play", "folder", "Other")
	waitFor(t, ev, "the music of the web UI", func(s state) bool {
		return s.Playback == "play" && s.Card == "" && s.Song != nil && s.Song.File == "Other/01.flac"
	})
	stays(t, ev, "the earlier card took over", func(s state) bool { return s.Card != "" })
}

func TestMusicChosenAfterACardThatWaitsForTheScanWins(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "an idle library", func(s state) bool { return !s.Scanning })
	// Many names for one file make a long scan without making many songs.
	if err := os.Mkdir(filepath.Join(music, "Many"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 4000 {
		if err := os.Link(filepath.Join(music, "Story/01.flac"), filepath.Join(music, "Many", strconv.Itoa(i)+".flac")); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() { b.post("/api/rescan"); close(done) }()
	waitFor(t, ev, "the scan", func(s state) bool { return s.Scanning })
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "the card on the reader", func(s state) bool { return s.CardOnReader == "A" })
	b.post("/api/play", "folder", "Other")
	if _, scanning := mpdStatus(t, data)["updating_db"]; !scanning {
		t.Fatal("the scan ended too early for this test")
	}
	<-done
	waitFor(t, ev, "the end of the scan", func(s state) bool { return !s.Scanning })
	stays(t, ev, "the card that waited took over", func(s state) bool { return s.Card != "" })
	if q := b.queue(); len(q) != 1 || q[0] != "Other/01.flac" {
		t.Fatalf("queue: %q", q)
	}
}
