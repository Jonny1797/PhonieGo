package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// elapsedOf is the played seconds that MPD reports.
func elapsedOf(t *testing.T, data string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(mpdStatus(t, data)["elapsed"], 64)
	if err != nil {
		t.Fatalf("no elapsed time: %v", mpdStatus(t, data))
	}
	return f
}

func TestEachCardContinuesWhereItStopped(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()

	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "seekcur 10")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))
	mpdStatus(t, data, "seekcur 5")

	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing again", isPlayingCard("A"))
	if e := elapsedOf(t, data); e < 9.5 || e > 14 {
		t.Fatalf("A should continue at about 10 s, got %v", e)
	}
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing again", isPlayingCard("B"))
	if e := elapsedOf(t, data); e < 4.5 || e > 9 {
		t.Fatalf("B should continue at about 5 s, got %v", e)
	}
}

// crash kills the program and its MPD without any chance to save, like a power cut.
func crash(t *testing.T, b *box) {
	t.Helper()
	lists, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", b.cmd.Process.Pid))
	for _, l := range lists {
		raw, _ := os.ReadFile(l)
		for _, f := range strings.Fields(string(raw)) {
			pid, _ := strconv.Atoi(f)
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	b.cmd.Process.Kill()
	b.cmd.Wait()
}

func TestCardContinuesAfterRestart(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "seekcur 10")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))
	b.stop()

	b = start(t, data, music)
	ev = b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	if e := elapsedOf(t, data); e < 9.5 || e > 14 {
		t.Fatalf("A should continue at about 10 s, got %v", e)
	}
}

func TestPowerCutLosesAtMostAboutThirtySeconds(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "seekcur 10")
	// MPD reports the new position only when its decoder has seeked.
	waitUntil(t, "the seek", func() bool { return elapsedOf(t, data) >= 10 })
	advance(b, "31s")
	mpdStatus(t, data, "seekcur 15") // after the save: lost in the power cut
	crash(t, b)

	b = start(t, data, music)
	ev = b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	if e := elapsedOf(t, data); e < 9.5 || e > 14 {
		t.Fatalf("A should continue at the last saved position of about 10 s, got %v", e)
	}
}

func TestPausingSavesThePosition(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "seekcur 8")
	b.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "paused", isPaused)
	crash(t, b)

	b = start(t, data, music)
	ev = b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	if e := elapsedOf(t, data); e < 7.5 || e > 12 {
		t.Fatalf("A should continue at about 8 s, got %v", e)
	}
}

// savePositionAt15 makes the box save a position of 15 s by pausing there, so
// that starting over can't be mistaken for resuming at a position near 0.
func savePositionAt15(t *testing.T, b *box, ev <-chan state, data string) {
	t.Helper()
	mpdStatus(t, data, "seekcur 15")
	command(b, "play_pause")
	waitFor(t, ev, "paused", isPaused)
	command(b, "play_pause")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
}

func TestFinishedMusicStartsOverWhenPlacedAgain(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	savePositionAt15(t, b, ev, data)
	mpdStatus(t, data, "seekcur 19.5")
	waitFor(t, ev, "finished", func(s state) bool { return s.Playback == "stop" })

	b.post("/dev/lift", "id", "A")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing again", isPlayingCard("A"))
	if e := elapsedOf(t, data); e > 5 {
		t.Fatalf("finished music should start over, got %v", e)
	}
}

func TestFinishedMusicStartsOverWhenPlayIsPressed(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	savePositionAt15(t, b, ev, data)
	mpdStatus(t, data, "seekcur 19.5")
	waitFor(t, ev, "finished", func(s state) bool { return s.Playback == "stop" })

	b.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "A playing again", isPlayingCard("A"))
	if e := elapsedOf(t, data); e > 5 {
		t.Fatalf("finished music should start over, got %v", e)
	}
}

func TestNewSongsAreIncludedAndThePositionIsKept(t *testing.T) {
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "play 1", "seekcur 7")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))

	makeMusic(t, music, "Story/00.flac") // sorts before the song of the position
	mpdStatus(t, data, "update")
	waitUntil(t, "the new song is in the library", func() bool {
		return mpdStatus(t, data)["updating_db"] == ""
	})
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing again", isPlayingCard("A"))
	st := mpdStatus(t, data, "currentsong")
	if st["playlistlength"] != "3" || st["song"] != "2" {
		t.Fatalf("want 3 songs and the second old song, now third: %v", st)
	}
	if e := elapsedOf(t, data); e < 6.5 || e > 11 {
		t.Fatalf("want about 7 s, got %v", e)
	}
}

func TestStartsOverIfThePausedSongWasDeleted(t *testing.T) {
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "play 1", "seekcur 7")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))

	if err := os.Remove(filepath.Join(music, "Story/02.flac")); err != nil {
		t.Fatal(err)
	}
	mpdStatus(t, data, "update")
	waitUntil(t, "the song is gone", func() bool { return mpdStatus(t, data)["updating_db"] == "" })
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing again", isPlayingCard("A"))
	if st := mpdStatus(t, data); st["song"] != "0" || elapsedOf(t, data) > 5 {
		t.Fatalf("want the start of the first song: %v", st)
	}
}

func TestReassigningResetsAndRemovingDeletesThePosition(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	for _, id := range []string{"A", "B"} {
		b.post("/dev/place", "id", id)
		waitFor(t, ev, id+" playing", isPlayingCard(id))
		mpdStatus(t, data, "seekcur 10")
	}

	b.post("/dev/register", "id", "A", "folder", "Other")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	if e := elapsedOf(t, data); e > 5 {
		t.Fatalf("a reassigned card starts over, got %v", e)
	}
	positions := readPositions(t, data)
	if _, ok := positions["positions"].(map[string]any)["B"]; !ok {
		t.Fatalf("B's position should still be kept: %v", positions)
	}

	b.post("/dev/remove", "id", "B")
	if _, ok := readPositions(t, data)["positions"].(map[string]any)["B"]; ok {
		t.Fatal("removing a card should delete its position")
	}
	b.post("/dev/register", "id", "B", "folder", "Other")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))
	if e := elapsedOf(t, data); e > 5 {
		t.Fatalf("a card registered again starts over, got %v", e)
	}
}

func TestPlayAfterPowerOnContinuesTheLastCardsMusic(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	mpdStatus(t, data, "seekcur 10")
	b.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "paused", isPaused)
	crash(t, b)

	b = start(t, data, music)
	ev = b.events()
	b.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	if e := elapsedOf(t, data); e < 9.5 || e > 14 {
		t.Fatalf("play should continue A at about 10 s, got %v", e)
	}
}

func TestPlayWithoutAnyUsedCardDoesNothing(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	b.post("/api/command", "name", "play_pause")
	stays(t, ev, "playing without a card", func(s state) bool { return s.Playback != "stop" })
}

func TestPlaybackNotStartedByACardHasNoPosition(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	mpdStatus(t, data, "add Story/01.flac", "play", "seekcur 10")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	b.post("/api/command", "name", "play_pause")
	waitFor(t, ev, "paused", isPaused)
	advance(b, "31s")
	b.stop()
	if p, ok := readPositions(t, data)["positions"].(map[string]any); ok && len(p) > 0 {
		t.Fatalf("no card started the music, but positions were saved: %v", p)
	}
}

// readPositions reads positions.json; a missing file gives an empty result.
func readPositions(t *testing.T, data string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(data, "positions.json"))
	if os.IsNotExist(err) {
		return map[string]any{}
	}
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
