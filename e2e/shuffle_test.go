package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// shuffleCards: N plays 8 songs in order, S shuffles them.
const shuffleCards = `{"version":1,"cards":{
"N":{"music":{"type":"folder","path":"Many"}},
"S":{"music":{"type":"folder","path":"Many"},"shuffle":true},
"B":{"music":{"type":"folder","path":"Other"}}}}`

func shuffleBox(t *testing.T, card string) (*box, string, string, <-chan state) {
	t.Helper()
	data, music := setupOptions(t, "hold")
	writeCards(t, data, shuffleCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", card)
	waitFor(t, ev, card+" playing", isPlayingCard(card))
	return b, data, music, ev
}

func setShuffle(b *box, on bool) { b.post("/api/shuffle", "value", strconv.FormatBool(on)) }

func currentFile(t *testing.T, data string) string {
	t.Helper()
	st := mpdStatus(t, data)
	i, err := strconv.Atoi(st["song"])
	if err != nil {
		t.Fatalf("no current song: %v", st)
	}
	return normal[i]
}

var normal = []string{"Many/01.flac", "Many/02.flac", "Many/03.flac", "Many/04.flac", "Many/05.flac", "Many/06.flac", "Many/07.flac", "Many/08.flac"}

func TestShuffleOnKeepsTheCurrentSongAndPutsTheOthersAfterItInRandomOrder(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "N")
	mpdStatus(t, data, "play 3", "seekcur 5")
	waitFor(t, ev, "song 4", func(s state) bool { return s.SongIndex == 3 })
	setShuffle(b, true)
	s := waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	q := queue(b)
	if len(q) != 8 || q[0] != "Many/04.flac" || !slices.Equal(sorted(q), normal) || slices.Equal(q, normal) {
		t.Fatalf("want 04 first, then the other 7 once each in a new order, got %v", q)
	}
	if st := mpdStatus(t, data); st["song"] != "0" || st["state"] != "play" {
		t.Fatalf("the song must go on: %v", st)
	}
	if e := elapsedOf(t, data); e < 4.5 || e > 9 {
		t.Fatalf("the position must not change, got %v", e)
	}
	if s.Playback != "play" {
		t.Fatalf("%+v", s)
	}
	// The state's queue follows.
	s = waitFor(t, ev, "queue in the state", func(s state) bool { return len(s.Queue) == 8 && s.Queue[0].File == q[0] && s.Queue[7].File == q[7] })
	if s.SongIndex != 0 {
		t.Fatalf("song_index %d", s.SongIndex)
	}
}

func TestShuffleOffRestoresTheNormalOrderFromTheCurrentSong(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "S")
	mpdStatus(t, data, "play 2", "seekcur 5")
	cur := queue(b)[2]
	setShuffle(b, false)
	waitFor(t, ev, "not shuffled", func(s state) bool { return !s.Shuffled && s.Playback == "play" })
	waitUntil(t, "normal order", func() bool { return slices.Equal(queue(b), normal) })
	i := slices.Index(normal, cur)
	if st := mpdStatus(t, data); st["song"] != strconv.Itoa(i) || st["state"] != "play" {
		t.Fatalf("want %s at %d: %v", cur, i, st)
	}
	if e := elapsedOf(t, data); e < 4.5 || e > 9 {
		t.Fatalf("the position must not change, got %v", e)
	}
}

func TestShuffleKeepsAPausedSongPaused(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "N")
	mpdStatus(t, data, "play 1", "seekcur 7", "pause 1")
	waitFor(t, ev, "paused", isPaused)
	setShuffle(b, true)
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	if st := mpdStatus(t, data); st["state"] != "pause" || st["song"] != "0" {
		t.Fatalf("%v", st)
	}
}

func TestShuffleStaysWhenPausedAndWhenTheSameCardIsPlacedAgain(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "N")
	setShuffle(b, true)
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	order := queue(b)
	command(b, "play_pause")
	s := waitFor(t, ev, "paused", isPaused)
	if !s.Shuffled {
		t.Fatal("pausing ended shuffle")
	}
	command(b, "play_pause")
	s = waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	if !s.Shuffled || !slices.Equal(queue(b), order) {
		t.Fatalf("resuming changed the order: %v", queue(b))
	}
	_ = data
}

func TestACardWithoutShuffleContinuesInTheOrderShuffledInThePlayer(t *testing.T) {
	for _, restart := range []bool{false, true} {
		name := "after other music"
		if restart {
			name = "after a restart"
		}
		t.Run(name, func(t *testing.T) {
			b, data, music, ev := shuffleBox(t, "N")
			setShuffle(b, true)
			waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
			order := queue(b)
			mpdStatus(t, data, "play 3", "seekcur 5")
			b.post("/dev/place", "id", "B")
			s := waitFor(t, ev, "B playing", isPlayingCard("B"))
			if s.Shuffled {
				t.Fatal("other music starts unshuffled")
			}
			if restart {
				b.stop()
				b = start(t, data, music)
				ev = b.events()
			}
			b.post("/dev/place", "id", "N")
			s = waitFor(t, ev, "N playing", func(s state) bool { return s.Card == "N" && s.Playback == "play" && s.Shuffled })
			if q := queue(b); !slices.Equal(q, order) {
				t.Fatalf("want %v, got %v", order, q)
			}
			if st := mpdStatus(t, data); st["song"] != "3" {
				t.Fatalf("%v", st)
			}
			// The card itself never changed.
			raw, _ := os.ReadFile(filepath.Join(data, "cards.json"))
			if strings.Contains(string(raw), `"shuffle": true`) && strings.Count(string(raw), `"shuffle": true`) != 1 {
				t.Fatalf("the assignment changed: %s", raw)
			}
		})
	}
}

func TestACardWithShuffleContinuesInOrderWhenPutInOrderInThePlayer(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "S")
	setShuffle(b, false)
	waitFor(t, ev, "not shuffled", func(s state) bool { return !s.Shuffled })
	waitUntil(t, "normal order", func() bool { return slices.Equal(queue(b), normal) })
	mpdStatus(t, data, "play 4", "seekcur 5")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))
	b.post("/dev/place", "id", "S")
	s := waitFor(t, ev, "S playing", isPlayingCard("S"))
	if s.Shuffled || !slices.Equal(queue(b), normal) {
		t.Fatalf("want normal order, got %v", queue(b))
	}
	if st := mpdStatus(t, data); st["song"] != "4" {
		t.Fatalf("%v", st)
	}
}

// ownOption checks that a card plays by its own option again, although shuffle
// was switched in the Player, and that its assignment is the same as before.
func ownOption(t *testing.T, b *box, data string, s state, shuffle bool, cards string) {
	t.Helper()
	if q := queue(b); s.Shuffled != shuffle || slices.Equal(q, normal) == shuffle || !slices.Equal(sorted(q), normal) {
		t.Errorf("want the card's own option (shuffle %v), got shuffled %v: %v", shuffle, s.Shuffled, q)
	}
	if now := mustRead(t, filepath.Join(data, "cards.json")); now != cards {
		t.Errorf("the assignment changed: %s", now)
	}
}

func TestAfterFinishingEachCardUsesItsOwnOptionAgain(t *testing.T) {
	for card, shuffle := range map[string]bool{"N": false, "S": true} {
		t.Run(card, func(t *testing.T) {
			b, data, _, ev := shuffleBox(t, card)
			cards := mustRead(t, filepath.Join(data, "cards.json"))
			setShuffle(b, !shuffle)
			waitFor(t, ev, "switched", func(s state) bool { return s.Shuffled == !shuffle })
			mpdStatus(t, data, "play 7", "seekcur 19.5")
			waitFor(t, ev, "finished", func(s state) bool { return s.Playback == "stop" })
			lift(t, b, ev, card)
			b.post("/dev/place", "id", card)
			ownOption(t, b, data, waitFor(t, ev, card+" again", isPlayingCard(card)), shuffle, cards)
		})
	}
}

func TestACardThatStartsOverUsesItsOwnOptionAgain(t *testing.T) {
	for name, shuffle := range map[string]bool{"in order": false, "shuffled": true} {
		t.Run(name, func(t *testing.T) {
			data, music := setupOptions(t, "hold")
			writeCards(t, data, `{"version":1,"cards":{
"F":{"music":{"type":"folder","path":"Many"},"from_beginning":true,"shuffle":`+strconv.FormatBool(shuffle)+`},
"B":{"music":{"type":"folder","path":"Other"}}}}`)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			cards := mustRead(t, filepath.Join(data, "cards.json"))
			setShuffle(b, !shuffle)
			waitFor(t, ev, "switched", func(s state) bool { return s.Shuffled == !shuffle })
			mpdStatus(t, data, "play 3", "seekcur 5")
			// After other music, the card starts over.
			b.post("/dev/place", "id", "B")
			waitFor(t, ev, "B playing", isPlayingCard("B"))
			b.post("/dev/place", "id", "F")
			s := waitFor(t, ev, "F again", isPlayingCard("F"))
			if s.SongIndex != 0 {
				t.Errorf("want the first song, got %d", s.SongIndex)
			}
			ownOption(t, b, data, s, shuffle, cards)
		})
	}
}

func TestMusicFromTheWebUIStartsUnshuffled(t *testing.T) {
	b, _, _, ev := shuffleBox(t, "S")
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	b.post("/api/play", "folder", "Many")
	s := waitFor(t, ev, "web music", func(s state) bool { return s.Playback == "play" && s.Card == "" })
	if s.Shuffled || !slices.Equal(queue(b), normal) {
		t.Fatalf("got %v", queue(b))
	}
	// It can be shuffled, but there is no position to keep.
	setShuffle(b, true)
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
}

func TestShuffleNeedsNoPINAndEveryWebUIShowsIt(t *testing.T) {
	b, _, _, ev := pinBox(t)
	playing(t, b, ev)
	locked := newBrowser(t)
	other := b.events()
	if code, body := locked.post(b, "/api/shuffle", "value", "true"); code != 200 {
		t.Fatalf("shuffle: %d %s", code, body)
	}
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	waitFor(t, other, "shuffled in the second web UI", func(s state) bool { return s.Shuffled })
	if code, _ := locked.post(b, "/api/shuffle", "value", "maybe"); code != 400 {
		t.Fatalf("want 400, got %d", code)
	}
}

func TestShufflingWhileTheUnknownCardSoundPlaysKeepsTheMusic(t *testing.T) {
	b, data, _, ev := shuffleBox(t, "N")
	mpdStatus(t, data, "play 3", "seekcur 5")
	b.post("/dev/place", "id", "FFFF")
	setShuffle(b, true)
	waitFor(t, ev, "shuffled", func(s state) bool { return s.Shuffled })
	waitUntil(t, "the sound is over", func() bool { return mpdStatus(t, data)["playlistlength"] == "8" })
	time.Sleep(200 * time.Millisecond)
	q := queue(b)
	st := mpdStatus(t, data)
	if len(q) != 8 || q[0] != "Many/04.flac" || !slices.Equal(sorted(q), normal) || st["song"] != "0" || st["state"] != "play" {
		t.Fatalf("queue %v, %v", q, st)
	}
	setShuffle(b, false)
	waitUntil(t, "normal order", func() bool { return slices.Equal(queue(b), normal) })
}
