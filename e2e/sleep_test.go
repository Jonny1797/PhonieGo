package e2e

import (
	"net/url"
	"strconv"
	"testing"
)

func startSleep(b *box, minutes string) { b.post("/api/sleep-timer", "minutes", minutes) }

func hasTimer(s state) bool { return s.SleepTimer != nil }
func noTimer(s state) bool  { return s.SleepTimer == nil }
func mpdVol(t *testing.T, data string) int {
	t.Helper()
	v, err := strconv.Atoi(mpdStatus(t, data)["volume"])
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// sleepMusic is the music folder of each sleepBox, by its data folder.
var sleepMusic = map[string]string{}

func music(t *testing.T, data string) string { return sleepMusic[data] }

// sleepBox plays card N (8 songs of 20 s) at volume 30, with a button "n"
// for next, a button "pp" for play_pause and no idle shutdown unless extra says.
func sleepBox(t *testing.T, extra string) (*box, string, <-chan state) {
	t.Helper()
	data, musicDir := setupOptions(t, "hold")
	writeCards(t, data, shuffleCards)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false,"card_mode":"hold",
"buttons":[{"name":"n","pin":5,"short":"next"},{"name":"v","pin":6,"short":"volume_up"}],`+extra+`"idle_shutdown_minutes":0}`)
	sleepMusic[data] = musicDir
	b := start(t, data, musicDir)
	ev := b.events()
	b.post("/dev/place", "id", "N")
	waitFor(t, ev, "N playing", isPlayingCard("N"))
	return b, data, ev
}

func TestTheSleepTimerShowsItsTimeCanBeRestartedAndCancelled(t *testing.T) {
	b, _, ev := sleepBox(t, "")
	for _, m := range []string{"15", "30", "45", "60"} {
		startSleep(b, m)
		minutes, _ := strconv.Atoi(m)
		s := waitFor(t, ev, "timer of "+m, func(s state) bool {
			return s.SleepTimer != nil && s.SleepTimer.Left > float64(minutes*60)-5
		})
		if s.SleepTimer.Left > float64(minutes*60) {
			t.Fatalf("%s min: %+v", m, s.SleepTimer)
		}
	}
	advance(b, "10m")
	startSleep(b, "15") // starts again with the new time
	waitFor(t, ev, "15 minutes again", func(s state) bool { return s.SleepTimer != nil && s.SleepTimer.Left > 14*60 })
	b.post("/api/sleep-timer/cancel")
	waitFor(t, ev, "no timer", noTimer)
	advance(b, "16m")
	if s := next(t, b.events()); s.Playback != "play" || s.SleepTimer != nil {
		t.Fatalf("a cancelled timer did something: %+v", s)
	}
}

func TestOnlyFifteenThirtyFortyFiveAndSixtyMinutesAreAccepted(t *testing.T) {
	b, _, _ := sleepBox(t, "")
	for _, v := range []string{"20", "0", "-15", "abc", ""} {
		if code, _ := b.form(t, "/api/sleep-timer", url.Values{"minutes": {v}}); code != 400 {
			t.Fatalf("minutes %q: %d", v, code)
		}
	}
	if s := next(t, b.events()); s.SleepTimer != nil {
		t.Fatalf("%+v", s)
	}
}

func TestPausingOtherMusicAndOtherCardsBeforeTheLastHalfMinuteDoNotStopTheTimer(t *testing.T) {
	b, _, ev := sleepBox(t, "")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	command(b, "play_pause")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	command(b, "play_pause")
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B plays", isPlayingCard("B"))
	b.post("/api/play", "folder", "Many")
	waitFor(t, ev, "web music", func(s state) bool { return s.Playback == "play" && s.Card == "" })
	advance(b, "14m")
	if s := next(t, b.events()); s.SleepTimer == nil || s.Playback != "play" {
		t.Fatalf("the timer stopped: %+v", s)
	}
	advance(b, "1m")
	waitFor(t, ev, "paused at the end", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
}

func TestTheVolumeFallsInTheLastHalfMinuteThenTheMusicPausesAndTheVolumeIsBack(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m")
	if v := mpdVol(t, data); v != 30 {
		t.Fatalf("the volume fell too early: %d", v)
	}
	advance(b, "45s") // 15 s left
	if v := mpdVol(t, data); v < 14 || v > 16 {
		t.Fatalf("want about 15 halfway, got %d", v)
	}
	advance(b, "10s") // 5 s left
	if v := mpdVol(t, data); v < 4 || v > 6 {
		t.Fatalf("want about 5, got %d", v)
	}
	// The Player keeps showing the volume from before the fade-out.
	s := waitFor(t, ev, "timer in the last seconds", func(s state) bool { return s.SleepTimer != nil && s.Volume == 30 })
	if s.Playback != "play" || s.Volume != 30 {
		t.Fatalf("%+v", s)
	}
	advance(b, "5s")
	s = waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
	if s.Volume != 30 || mpdVol(t, data) != 30 {
		t.Fatalf("the volume didn't come back: %+v, MPD %d", s, mpdVol(t, data))
	}
}

func TestACardContinuesFromWhereTheFadeOutBeganAlsoAfterARestartOrASongChange(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	mpdStatus(t, data, "play 1", "seekcur 5")
	waitFor(t, ev, "song 2", func(s state) bool { return s.SongIndex == 1 && s.Elapsed >= 5 })
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m40s")         // the fade-out begins (20 s left)
	mpdStatus(t, data, "play 4") // the song changes during it
	waitFor(t, ev, "song 5", func(s state) bool { return s.SongIndex == 4 })
	advance(b, "10s")
	pos := readPositions(t, data)["positions"].(map[string]any)["N"].(map[string]any)
	if pos["file"] != "Many/02.flac" || pos["elapsed"].(float64) < 5 || pos["elapsed"].(float64) > 8 {
		t.Fatalf("the position moved during the fade-out: %v", pos)
	}
	advance(b, "10s")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
	// The paused music is back at the song where the fade-out began.
	if st := mpdStatus(t, data); st["song"] != "1" || st["state"] != "pause" {
		t.Fatalf("want paused in song 2, got %v", st)
	}
	pos = readPositions(t, data)["positions"].(map[string]any)["N"].(map[string]any)
	if pos["file"] != "Many/02.flac" || pos["elapsed"].(float64) > 8 {
		t.Fatalf("the saved position moved: %v", pos)
	}
	b.stop()
	b = start(t, data, music(t, data))
	ev = b.events()
	b.post("/dev/place", "id", "N")
	waitFor(t, ev, "N plays", isPlayingCard("N"))
	if s := next(t, b.events()); s.SongIndex != 1 {
		t.Fatalf("want song 2 after a restart, got %+v", s)
	}
}

func TestEachUseOfTheBoxInTheLastHalfMinuteCancelsTheTimerAndBringsTheVolumeBack(t *testing.T) {
	cases := map[string]func(t *testing.T, b *box, ev <-chan state){
		"button": func(t *testing.T, b *box, ev <-chan state) { tapButton(b, "n") },
		"placed card": func(t *testing.T, b *box, ev <-chan state) {
			b.post("/dev/place", "id", "B")
			waitFor(t, ev, "B plays", isPlayingCard("B"))
		},
		"lifted card": func(t *testing.T, b *box, ev <-chan state) {
			lift(t, b, ev, "N")
		},
		"playback control": func(t *testing.T, b *box, ev <-chan state) { command(b, "next") },
		"volume control":   func(t *testing.T, b *box, ev <-chan state) { b.post("/api/volume", "value", "40") },
		"seek":             func(t *testing.T, b *box, ev <-chan state) { b.post("/api/seek", "value", "3") },
	}
	for name, use := range cases {
		t.Run(name, func(t *testing.T) {
			b, data, ev := sleepBox(t, "")
			startSleep(b, "15")
			waitFor(t, ev, "timer", hasTimer)
			advance(b, "14m45s") // 15 s left, the volume is about 15
			if v := mpdVol(t, data); v > 20 {
				t.Fatalf("not fading: %d", v)
			}
			use(t, b, ev)
			s := waitFor(t, ev, "no timer", noTimer)
			want := 30
			if name == "volume control" {
				want = 40
			}
			advance(b, "2s") // a lifted card pauses after a second
			if v := mpdVol(t, data); v != want {
				t.Fatalf("want volume %d, got %d (%+v)", want, v, s)
			}
			advance(b, "1m") // the old end passes
			if st := mpdStatus(t, data); name != "lifted card" && st["state"] != "play" {
				t.Fatalf("the cancelled timer paused the music: %v", st)
			}
			if mpdVol(t, data) != want {
				t.Fatalf("the volume changed after the old end")
			}
		})
	}
}

func TestVolumeButtonsCancelTheTimerAndThenChangeTheRestoredVolume(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m45s")
	tapButton(b, "v")
	waitFor(t, ev, "no timer", noTimer)
	if v := mpdVol(t, data); v != 35 {
		t.Fatalf("want 30 + 5, got %d", v)
	}
}

func TestWithNothingPlayingAtTheEndNothingHappens(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	command(b, "play_pause")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" })
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m50s")
	if v := mpdVol(t, data); v != 30 {
		t.Fatalf("the volume fell: %d", v)
	}
	advance(b, "20s")
	s := waitFor(t, ev, "timer over", noTimer)
	if s.Playback != "pause" || s.Volume != 30 || mpdVol(t, data) != 30 {
		t.Fatalf("%+v", s)
	}
}

func TestACardWhoseLastSongEndsDuringTheFadeOutStartsFromTheBeginning(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	mpdStatus(t, data, "play 7", "seekcur 15") // 5 s before the end of the last song
	waitFor(t, ev, "song 8", func(s state) bool { return s.SongIndex == 7 })
	advance(b, "14m40s") // the fade-out begins
	if v := mpdVol(t, data); v >= 30 {
		t.Fatalf("the fade-out didn't begin before the song ended: volume %d", v)
	}
	s := waitFor(t, ev, "finished", func(s state) bool { return s.Playback == "stop" && s.SleepTimer == nil })
	if s.Volume != 30 || mpdVol(t, data) != 30 {
		t.Fatalf("the volume didn't come back: %+v, MPD %d", s, mpdVol(t, data))
	}
	if pos, ok := readPositions(t, data)["positions"].(map[string]any)["N"]; ok {
		t.Fatalf("the finished card kept a position: %v", pos)
	}
	lift(t, b, ev, "N")
	b.post("/dev/place", "id", "N")
	waitFor(t, ev, "N from song 1", func(s state) bool { return isPlayingCard("N")(s) && s.SongIndex == 0 })
}

func TestAMutedBoxStaysMutedAfterTheTimerEndedOrWasCancelledByAButtonOrCard(t *testing.T) {
	// Ended: the music pauses.
	b, data, ev := sleepBox(t, "")
	b.post("/api/mute", "value", "true")
	waitFor(t, ev, "muted", func(s state) bool { return s.Muted })
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m45s")
	if v := mpdVol(t, data); v != 0 {
		t.Fatalf("muted, but MPD volume is %d", v)
	}
	advance(b, "15s")
	s := waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
	if !s.Muted || s.Volume != 30 || mpdVol(t, data) != 0 {
		t.Fatalf("%+v", s)
	}
	// Cancelled by a button and by a card.
	for _, use := range []func(){func() { tapButton(b, "n") }, func() { b.post("/dev/place", "id", "B") }} {
		command(b, "play_pause")
		waitFor(t, ev, "playing", func(s state) bool { return s.Playback == "play" })
		startSleep(b, "15")
		waitFor(t, ev, "timer", hasTimer)
		advance(b, "14m45s")
		use()
		s := waitFor(t, ev, "no timer", noTimer)
		if !s.Muted || mpdVol(t, data) != 0 {
			t.Fatalf("mute ended: %+v", s)
		}
	}
	b.post("/api/mute", "value", "false")
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if v := mpdVol(t, data); v != 30 {
		t.Fatalf("want 30 after mute, got %d", v)
	}
}

func TestTheBoxShutsDownAfterTheIdleTimeFollowingTheEndOfTheTimer(t *testing.T) {
	b, _, ev := sleepBox(t, "")
	b.post("/api/idle-shutdown", "value", "10")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m")
	advance(b, "1m")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
	advance(b, "5m")
	notPoweredOff(t, b, "")
	advance(b, "6m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestTheSleepTimerNeedsNoPINAndEveryWebUIShowsIt(t *testing.T) {
	b, _, _, ev := pinBox(t)
	locked := newBrowser(t)
	other := b.events()
	if code, body := locked.post(b, "/api/sleep-timer", "minutes", "30"); code != 200 {
		t.Fatalf("start: %d %s", code, body)
	}
	waitFor(t, ev, "timer", hasTimer)
	waitFor(t, other, "timer in the second web UI", hasTimer)
	if code, body := locked.post(b, "/api/sleep-timer/cancel"); code != 200 {
		t.Fatalf("cancel: %d %s", code, body)
	}
	waitFor(t, other, "no timer in the second web UI", noTimer)
}

func TestARestartClearsTheTimer(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	b.stop()
	b = start(t, data, music(t, data))
	if s := next(t, b.events()); s.SleepTimer != nil {
		t.Fatalf("%+v", s)
	}
}

func TestAMaximumLoweredDuringTheFadeOutHoldsAtOnce(t *testing.T) {
	b, data, ev := sleepBox(t, "")
	b.post("/api/volume", "value", "80")
	startSleep(b, "15")
	waitFor(t, ev, "timer", hasTimer)
	advance(b, "14m35s") // 25 s left, the volume is about 67
	b.post("/api/settings", "startup_volume", "20", "max_volume", "20")
	waitFor(t, ev, "new maximum", func(s state) bool { return s.MaxVolume == 20 })
	advance(b, "1s")
	if v := mpdVol(t, data); v > 20 {
		t.Fatalf("louder than the maximum of 20: %d", v)
	}
	advance(b, "30s")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.SleepTimer == nil })
	if v := mpdVol(t, data); v != 20 {
		t.Fatalf("want the new maximum after the timer, got %d", v)
	}
}
