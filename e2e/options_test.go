package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// optionCards: S shuffles 8 songs, F plays from the beginning, V and L set a
// volume (L above the maximum of 80), A and B have no options.
const optionCards = `{"version":1,"cards":{
"S":{"music":{"type":"folder","path":"Many"},"shuffle":true},
"F":{"music":{"type":"folder","path":"Story"},"from_beginning":true},
"V":{"music":{"type":"folder","path":"Story"},"volume":50},
"L":{"music":{"type":"folder","path":"Story"},"volume":95},
"A":{"music":{"type":"folder","path":"Story"}},
"B":{"music":{"type":"folder","path":"Other"}}}}`

var modes = []string{"hold", "tap"}

func setupOptions(t *testing.T, mode string) (data, music string) {
	t.Helper()
	data, music = setup(t)
	for i := 1; i <= 8; i++ {
		makeMusic(t, music, fmt.Sprintf("Many/%02d.flac", i))
	}
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"card_mode":"`+mode+`"}`)
	writeCards(t, data, optionCards)
	return
}

// queue returns the files in MPD's play queue.
func queue(b *box) []string {
	b.t.Helper()
	var songs []struct {
		File string `json:"file"`
	}
	b.getJSON("/dev/queue", &songs)
	var files []string
	for _, s := range songs {
		files = append(files, s.File)
	}
	return files
}

func sorted(files []string) []string {
	s := slices.Clone(files)
	slices.Sort(s)
	return s
}

func TestShuffledCardContinuesInTheSameOrder(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "S")
			waitFor(t, ev, "S playing", isPlayingCard("S"))
			order := queue(b)
			if len(order) != 8 || slices.Equal(order, sorted(order)) {
				t.Fatalf("want 8 shuffled songs, got %v", order)
			}
			mpdStatus(t, data, "play 3", "seekcur 5")
			b.post("/dev/place", "id", "B")
			waitFor(t, ev, "B playing", isPlayingCard("B"))

			check := func(b *box, ev <-chan state, when string) {
				t.Helper()
				b.post("/dev/place", "id", "S")
				waitFor(t, ev, "S playing "+when, isPlayingCard("S"))
				if q := queue(b); !slices.Equal(q, order) {
					t.Fatalf("%s: want the order %v, got %v", when, order, q)
				}
				if st := mpdStatus(t, data); st["song"] != "3" {
					t.Fatalf("%s: want the fourth song: %v", when, st)
				}
				if e := elapsedOf(t, data); e < 4.5 || e > 9 {
					t.Fatalf("%s: want about 5 s, got %v", when, e)
				}
			}
			check(b, ev, "after another card")
			b.post("/dev/place", "id", "B")
			waitFor(t, ev, "B playing", isPlayingCard("B"))
			b.stop()
			b = start(t, data, music)
			check(b, b.events(), "after a restart")
		})
	}
}

func TestFinishedShuffledMusicStartsAgainInANewOrder(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing", isPlayingCard("S"))
	order := queue(b)
	mpdStatus(t, data, "play 7", "seekcur 19.5")
	waitFor(t, ev, "finished", func(s state) bool { return s.Playback == "stop" })

	b.post("/dev/lift", "id", "S")
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing again", isPlayingCard("S"))
	q := queue(b)
	if slices.Equal(q, order) || !slices.Equal(sorted(q), sorted(order)) {
		t.Fatalf("want the same songs in a new order, got %v after %v", q, order)
	}
	if st := mpdStatus(t, data); st["song"] != "0" || elapsedOf(t, data) > 5 {
		t.Fatalf("want the start of the first song: %v", st)
	}
}

func TestNewSongsInAShuffledFolderComeLater(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing", isPlayingCard("S"))
	order := queue(b)
	mpdStatus(t, data, "play 2", "seekcur 5")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))

	makeMusic(t, music, "Many/09.flac")
	mpdStatus(t, data, "update")
	waitUntil(t, "the new song is in the library", func() bool { return mpdStatus(t, data)["updating_db"] == "" })
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing again", isPlayingCard("S"))
	q := queue(b)
	i := slices.Index(q, "Many/09.flac")
	if i < 3 {
		t.Fatalf("the new song must come after the song that plays (index 2), got %d in %v", i, q)
	}
	if rest := slices.Delete(slices.Clone(q), i, i+1); !slices.Equal(rest, order) {
		t.Fatalf("the old songs keep their order %v, got %v", order, rest)
	}
	if st := mpdStatus(t, data); st["song"] != "2" {
		t.Fatalf("want the third song: %v", st)
	}
	if e := elapsedOf(t, data); e < 4.5 || e > 9 {
		t.Fatalf("want about 5 s, got %v: %v %v", e, mpdStatus(t, data), readPositions(t, data))
	}
}

func TestChangingShuffleResetsThePosition(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing", isPlayingCard("S"))
	mpdStatus(t, data, "play 3", "seekcur 5")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))

	b.post("/dev/register", "id", "S", "folder", "Many") // not shuffled any more
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "S playing", isPlayingCard("S"))
	want := []string{"Many/01.flac", "Many/02.flac", "Many/03.flac", "Many/04.flac", "Many/05.flac", "Many/06.flac", "Many/07.flac", "Many/08.flac"}
	if q := queue(b); !slices.Equal(q, want) {
		t.Fatalf("want the songs in order, got %v", q)
	}
	if st := mpdStatus(t, data); st["song"] != "0" || elapsedOf(t, data) > 5 {
		t.Fatalf("want the start: %v", st)
	}
}

func TestFromBeginningCardContinuesAfterABriefLift(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			mpdStatus(t, data, "seekcur 10")
			lift(t, b, ev, "F")
			advance(b, "500ms")
			b.post("/dev/place", "id", "F")
			if mode == "tap" {
				// Placing the card again pauses in tap mode, and again resumes.
				waitFor(t, ev, "paused", isPaused)
				b.post("/dev/lift", "id", "F")
				b.post("/dev/place", "id", "F")
			}
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			if e := elapsedOf(t, data); e < 9.5 || e > 14 {
				t.Fatalf("want about 10 s, got %v", e)
			}
		})
	}
}

func TestFromBeginningCardStartsOverAfterOtherMusic(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			mpdStatus(t, data, "seekcur 10")
			b.post("/dev/place", "id", "B")
			waitFor(t, ev, "B playing", isPlayingCard("B"))
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing again", isPlayingCard("F"))
			if e := elapsedOf(t, data); e > 5 {
				t.Fatalf("want the start, got %v", e)
			}
		})
	}
}

func TestFromBeginningCardStartsOverAfterARestart(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			mpdStatus(t, data, "seekcur 10")
			b.post("/api/command", "name", "play_pause")
			waitFor(t, ev, "paused", isPaused)
			b.stop()

			b = start(t, data, music)
			ev = b.events()
			b.post("/dev/place", "id", "F")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			if e := elapsedOf(t, data); e > 5 {
				t.Fatalf("want the start, got %v", e)
			}
			// Play after a restart starts over, too.
			mpdStatus(t, data, "seekcur 10")
			b.post("/api/command", "name", "play_pause")
			waitFor(t, ev, "paused", isPaused)
			b.stop()
			b = start(t, data, music)
			ev = b.events()
			b.post("/api/command", "name", "play_pause")
			waitFor(t, ev, "F playing", isPlayingCard("F"))
			if e := elapsedOf(t, data); e > 5 {
				t.Fatalf("play after a restart should start over, got %v", e)
			}
		})
	}
}

func volumeOf(t *testing.T, data string) string { return mpdStatus(t, data)["volume"] }

func TestCardVolumeAppliesWhenSwitchingToTheCard(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "V")
			waitFor(t, ev, "V playing", isPlayingCard("V"))
			if v := volumeOf(t, data); v != "50" {
				t.Fatalf("want the card volume 50, got %s", v)
			}
			// A card without a volume leaves it alone.
			mpdStatus(t, data, "setvol 20")
			b.post("/dev/place", "id", "A")
			waitFor(t, ev, "A playing", isPlayingCard("A"))
			if v := volumeOf(t, data); v != "20" {
				t.Fatalf("a card without a volume leaves it alone, got %s", v)
			}
			b.post("/dev/place", "id", "V")
			waitFor(t, ev, "V playing again", isPlayingCard("V"))
			if v := volumeOf(t, data); v != "50" {
				t.Fatalf("switching to V sets 50, got %s", v)
			}
		})
	}
}

func TestCardVolumeAboveTheMaximumIsLowered(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "L")
	waitFor(t, ev, "L playing", isPlayingCard("L"))
	if v := volumeOf(t, data); v != "80" {
		t.Fatalf("want the maximum 80, got %s", v)
	}
}

func TestCardVolumeAppliesAfterARestartButNotWhenResumingAPause(t *testing.T) {
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			data, music := setupOptions(t, mode)
			b := start(t, data, music)
			ev := b.events()
			b.post("/dev/place", "id", "V")
			waitFor(t, ev, "V playing", isPlayingCard("V"))
			// Pause with the card, change the volume, and resume with it.
			if mode == "hold" {
				lift(t, b, ev, "V")
				advance(b, "1100ms")
			} else {
				b.post("/dev/lift", "id", "V")
			}
			if mode == "tap" {
				b.post("/dev/place", "id", "V")
			}
			waitFor(t, ev, "paused", isPaused)
			mpdStatus(t, data, "setvol 20")
			if mode == "tap" {
				b.post("/dev/lift", "id", "V")
			}
			b.post("/dev/place", "id", "V")
			waitFor(t, ev, "V playing", isPlayingCard("V"))
			if v := volumeOf(t, data); v != "20" {
				t.Fatalf("resuming the paused card leaves the volume alone, got %s", v)
			}

			b.stop()
			b = start(t, data, music)
			ev = b.events()
			if v := volumeOf(t, data); v != "30" {
				t.Fatalf("the box starts at the startup volume, got %s", v)
			}
			b.post("/dev/place", "id", "V")
			waitFor(t, ev, "V playing after the restart", isPlayingCard("V"))
			if v := volumeOf(t, data); v != "50" {
				t.Fatalf("after a restart the card volume applies, got %s", v)
			}
		})
	}
}

func TestInvalidCardVolumeIsRefused(t *testing.T) {
	data, music := setupOptions(t, "hold")
	b := start(t, data, music)
	b.post("/dev/register", "id", "X", "folder", "Story", "volume", "50", "shuffle", "true", "from_beginning", "true")
	resp := postStatus(b, "/dev/register", "id", "Y", "folder", "Story", "volume", "101")
	if resp != 400 {
		t.Fatalf("want 400 for a volume of 101, got %d", resp)
	}
}

func postStatus(b *box, path string, kv ...string) int {
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	resp, err := http.PostForm(b.base+path, v)
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}
