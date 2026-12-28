package e2e

import (
	"bufio"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// mpdStatus asks the box's MPD directly: an independent view of what plays.
func mpdStatus(t *testing.T, data string, cmds ...string) map[string]string {
	t.Helper()
	conn, err := net.Dial("unix", filepath.Join(data, "mpd.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	r.ReadString('\n')
	var out map[string]string
	for i, c := range append(cmds, "status") {
		conn.Write([]byte(c + "\n"))
		m := map[string]string{}
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			l = strings.TrimRight(l, "\n")
			if l == "OK" {
				break
			}
			if strings.HasPrefix(l, "ACK") {
				t.Fatalf("%s: %s", cmds, l)
			}
			k, v, _ := strings.Cut(l, ": ")
			m[k] = v
		}
		if i == len(cmds) {
			out = m
		}
	}
	return out
}

func command(b *box, name string) { b.post("/api/command", "name", name) }

func TestUnknownCommandIsRefused(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	resp, err := http.PostForm(b.base+"/api/command", url.Values{"name": {"explode"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %s", resp.Status)
	}
}

func TestShutdownSavesPlaysSoundThenPowersOff(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	// The cards file is lost behind the box's back: a shutdown has to write it again.
	os.Remove(filepath.Join(data, "cards.json"))
	// The command returns once power-off was requested.
	t0 := time.Now()
	command(b, "shutdown")
	// The shutdown sound lasts 0.8 s: power-off has to wait for its end.
	if d := time.Since(t0); d < 500*time.Millisecond {
		t.Fatalf("power off requested %v after the shutdown started", d)
	}

	var sawSound bool
	waitFor(t, ev, "the power-off request", func(s state) bool {
		if s.ShuttingDown && s.Song != nil && strings.HasSuffix(s.Song.File, "shutdown.flac") {
			sawSound = true
			if s.PowerOff {
				t.Fatalf("power off requested while the sound plays: %+v", s)
			}
			if _, err := os.Stat(filepath.Join(data, "cards.json")); err != nil {
				t.Fatalf("data not saved before the shutdown sound: %v", err)
			}
		}
		return s.PowerOff
	})
	if !sawSound {
		t.Fatal("the shutdown sound never played")
	}
}

func TestCardPlacedDuringShutdownDoesNotPlay(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	// The command returns once power-off was requested, so it runs beside the test.
	done := make(chan struct{})
	go func() { defer close(done); command(b, "shutdown") }()
	waitFor(t, ev, "the shutdown sound", func(s state) bool { return s.ShuttingDown })
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "the card after power-off", func(s state) bool { return s.PowerOff && s.CardOnReader == "04A1" })
	<-done
	if st := mpdStatus(t, data); st["state"] != "stop" {
		t.Fatalf("music plays after the shutdown: %v", st)
	}
}

func TestPlayAfterPowerOffDoesNotRepeatTheShutdownSound(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	command(b, "shutdown") // returns once power-off was requested
	command(b, "play_pause")
	if st := mpdStatus(t, data); st["state"] != "stop" || st["playlistlength"] != "0" {
		t.Fatalf("nothing should be left to play, got %v", st)
	}
}

func TestCommandsOnCards(t *testing.T) {
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":false,"idle_shutdown_minutes":0}`)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/register", "id", "S", "folder", "Story")
	b.post("/dev/register", "id", "PP", "commands", "play_pause")
	b.post("/dev/clock", "advance", "1h") // the box has been on for a while
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })

	b.post("/dev/place", "id", "PP")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	b.post("/dev/place", "id", "PP")
	waitFor(t, ev, "playing again", func(s state) bool { return s.Playback == "play" })
}

func TestNextAndPrevious(t *testing.T) {
	data, music := setup(t)
	makeMusic(t, music, "Story/02.flac")
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/register", "id", "S", "folder", "Story")
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "first song", func(s state) bool { return s.Song != nil && s.Song.File == "Story/01.flac" })

	command(b, "next")
	waitFor(t, ev, "second song", func(s state) bool { return s.Song != nil && s.Song.File == "Story/02.flac" })
	command(b, "next") // last song: nothing happens
	command(b, "play_pause")
	s := waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	if s.Song.File != "Story/02.flac" {
		t.Fatalf("next on the last song moved on: %+v", s)
	}
	command(b, "play_pause")

	// Within 3 seconds of the start: back one song.
	command(b, "previous")
	waitFor(t, ev, "first song again", func(s state) bool { return s.Song != nil && s.Song.File == "Story/01.flac" })

	// On the first song, even within 3 seconds: restart it.
	mpdStatus(t, data, "seekcur 2")
	command(b, "previous")
	st := mpdStatus(t, data)
	if e, _ := strconv.ParseFloat(st["elapsed"], 64); e > 1.5 || st["song"] != "0" {
		t.Fatalf("want the first song restarted, got %v", st)
	}

	// More than 3 seconds into the second song: restart it, don't go back.
	command(b, "next")
	waitFor(t, ev, "second song", func(s state) bool { return s.Song != nil && s.Song.File == "Story/02.flac" })
	mpdStatus(t, data, "seekcur 10")
	command(b, "previous")
	st = mpdStatus(t, data)
	if e, _ := strconv.ParseFloat(st["elapsed"], 64); e > 3 || st["song"] != "1" {
		t.Fatalf("want the second song restarted, got %v", st)
	}
}

func TestVolumeCommandsStayBelowMaximum(t *testing.T) {
	data, music := setup(t)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":false}`)
	b := start(t, data, music)
	ev := b.events()
	b.post("/api/volume", "value", "48")
	waitFor(t, ev, "volume 48", func(s state) bool { return s.Volume == 48 })
	command(b, "volume_up")
	waitFor(t, ev, "the maximum", func(s state) bool { return s.Volume == 50 })
	command(b, "volume_up")
	command(b, "volume_down")
	s := waitFor(t, ev, "lower volume", func(s state) bool { return s.Volume < 50 })
	if s.Volume != 45 {
		t.Fatalf("volume down from the maximum: %+v", s)
	}
	command(b, "volume_up")
	waitFor(t, ev, "the maximum", func(s state) bool { return s.Volume == 50 })
}

func TestCommandsRunBeforeTheMusicStarts(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/register", "id", "S", "folder", "Story")
	b.post("/dev/register", "id", "PO", "commands", "volume_up,play_pause", "folder", "Other")
	b.post("/dev/place", "id", "S")
	waitFor(t, ev, "Story", func(s state) bool { return s.Playback == "play" })
	b.post("/dev/place", "id", "PO")
	// Commands first: Story pauses, then Other plays. In the wrong order Other would end up paused.
	s := waitFor(t, ev, "Other", func(s state) bool { return s.Song != nil && s.Song.File == "Other/01.flac" })
	if s.Playback != "play" {
		t.Fatalf("want Other playing, got %+v", s)
	}
	// The commands ran as well: the volume went up from the startup volume.
	if st := mpdStatus(t, data); st["volume"] != "35" {
		t.Fatalf("want volume 35 from the card's command, got %v", st)
	}
}

func TestShutdownWithMusicIsRefused(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	resp, err := http.PostForm(b.base+"/dev/register", url.Values{"id": {"X"}, "commands": {"shutdown"}, "folder": {"Story"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %s", resp.Status)
	}
	if _, err := os.Stat(filepath.Join(data, "cards.json")); err == nil {
		t.Fatal("the refused card was saved")
	}
}

func TestShutdownCardWorksAfterPowerOn(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/register", "id", "OFF", "commands", "shutdown")
	b.post("/dev/clock", "advance", "1h") // the box has been on for a while
	b.post("/dev/place", "id", "OFF")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestCommandCardsAreIgnoredAtPowerOn(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, `{"version":1,"cards":{"OFF":{"commands":["shutdown"]},"S":{"music":{"type":"folder","path":"Story"}}}}`)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "OFF") // lies on the reader while the box powers on
	waitFor(t, ev, "the card on the reader", func(s state) bool { return s.CardOnReader == "OFF" })
	// A music card placed afterwards still works, and nothing was shut down.
	b.post("/dev/place", "id", "S")
	s := waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
	if s.PowerOff || s.ShuttingDown {
		t.Fatalf("the shutdown card ran at power-on: %+v", s)
	}
}

func TestCommandCardsAreIgnoredDuringTheStartupSound(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, `{"version":1,"cards":{"OFF":{"commands":["shutdown"]}}}`)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":50,"startup_sound":true}`)
	b := start(t, data, music)
	ev := b.events()
	waitFor(t, ev, "the startup sound", func(s state) bool { return s.Starting })
	// Paused, the short sound can't end before the card is placed.
	if st := mpdStatus(t, data, "pause 1"); st["state"] != "pause" {
		t.Fatalf("the startup sound should be paused, got %v", st)
	}
	b.post("/dev/clock", "advance", "1h") // past the power-on window: only the sound counts
	b.post("/dev/place", "id", "OFF")
	s := waitFor(t, ev, "the card on the reader", func(s state) bool { return s.CardOnReader == "OFF" })
	if !s.Starting || s.ShuttingDown || s.PowerOff {
		t.Fatalf("the shutdown card ran during the startup sound: %+v", s)
	}
}
