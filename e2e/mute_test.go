package e2e

import (
	"net/url"
	"strings"
	"testing"
)

// mutedBox starts a box with the story card playing at volume 30 and mutes it.
func mutedBox(t *testing.T, extra string) (*box, string, <-chan state) {
	t.Helper()
	b, data, ev := idleBox(t, extra)
	playing(t, b, ev)
	b.post("/api/mute", "value", "true")
	waitFor(t, ev, "muted", func(s state) bool { return s.Muted })
	return b, data, ev
}

func TestMuteSilencesWithoutPausingAndUnmuteBringsTheVolumeBack(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	st := mpdStatus(t, data)
	if st["volume"] != "0" || st["state"] != "play" {
		t.Fatalf("want silent but playing, got %v", st)
	}
	// The state keeps the volume that mute returns to.
	if s := next(t, ev); s.Volume != 30 || !s.Muted || s.Playback != "play" {
		t.Fatalf("state while muted: %+v", s)
	}
	b.post("/api/mute", "value", "false")
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if st := mpdStatus(t, data); st["volume"] != "30" || st["state"] != "play" {
		t.Fatalf("want volume 30 and playing, got %v", st)
	}
}

func TestMovingTheSliderEndsMuteAtTheChosenVolume(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	b.post("/api/volume", "value", "55")
	s := waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if s.Volume != 55 || mpdStatus(t, data)["volume"] != "55" {
		t.Fatalf("want 55, got %+v", s)
	}
}

func TestPlacingACardLeavesTheBoxMutedAndItsVolumeAppliesAfterMute(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	b.post("/dev/register", "id", "LOUD", "folder", "Other", "volume", "50")
	b.post("/dev/register", "id", "PLAIN", "folder", "Story")
	b.post("/dev/place", "id", "LOUD")
	s := waitFor(t, ev, "Other plays", func(s state) bool { return s.Card == "LOUD" && s.Playback == "play" })
	if !s.Muted || s.Volume != 50 || mpdStatus(t, data)["volume"] != "0" {
		t.Fatalf("want muted with 50 to return to, got %+v", s)
	}
	b.post("/dev/place", "id", "PLAIN")
	s = waitFor(t, ev, "Story plays", func(s state) bool { return s.Card == "PLAIN" && s.Playback == "play" })
	if !s.Muted || s.Volume != 50 || mpdStatus(t, data)["volume"] != "0" {
		t.Fatalf("a card without a volume changes nothing: %+v", s)
	}
	b.post("/api/mute", "value", "false")
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if v := mpdStatus(t, data)["volume"]; v != "50" {
		t.Fatalf("want the card's volume after mute, got %s", v)
	}
}

func TestVolumeButtonsAndCommandsChangeNothingWhileMuted(t *testing.T) {
	b, data, ev := mutedBox(t, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	tapButton(b, "vol")
	command(b, "volume_down")
	command(b, "volume_up")
	s := next(t, ev)
	if !s.Muted || s.Volume != 30 || mpdStatus(t, data)["volume"] != "0" {
		t.Fatalf("muted box changed: %+v", s)
	}
	b.post("/api/mute", "value", "false")
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if v := mpdStatus(t, data)["volume"]; v != "30" {
		t.Fatalf("the buttons must not count after mute, got volume %s", v)
	}
}

func TestTheUnknownCardSoundIsSilentWhileMuted(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	b.post("/dev/place", "id", "FFFF")
	waitFor(t, ev, "the unknown card", func(s state) bool { return s.UnknownCard == "FFFF" })
	if st := mpdStatus(t, data); st["volume"] != "0" {
		t.Fatalf("the error sound is audible: %v", st)
	}
}

func TestTheShutdownSoundIsSilentWhileMuted(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	done := make(chan struct{})
	go func() { command(b, "shutdown"); close(done) }()
	s := waitFor(t, ev, "the shutdown sound", func(s state) bool {
		return s.ShuttingDown && s.Song != nil && strings.HasSuffix(s.Song.File, "shutdown.flac")
	})
	if st := mpdStatus(t, data); st["volume"] != "0" || !s.Muted {
		t.Fatalf("the shutdown sound is audible: %v %+v", st, s)
	}
	<-done
}

func TestChangingTheMaximumDoesNotEndMuteAndLimitsTheVolumeAfterMute(t *testing.T) {
	b, data, ev := mutedBox(t, "")
	b.post("/api/settings", "startup_volume", "20", "max_volume", "20")
	s := waitFor(t, ev, "new maximum", func(s state) bool { return s.MaxVolume == 20 })
	if !s.Muted || s.Volume != 20 || mpdStatus(t, data)["volume"] != "0" {
		t.Fatalf("want still muted with 20 to return to: %+v", s)
	}
	b.post("/api/mute", "value", "false")
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
	if v := mpdStatus(t, data)["volume"]; v != "20" {
		t.Fatalf("want 20, got %s", v)
	}
}

func TestMutedMusicCountsAsIdle(t *testing.T) {
	b, _, ev := mutedBox(t, "")
	advance(b, "29m")
	notPoweredOff(t, b, "")
	advance(b, "1m")
	waitFor(t, ev, "power off", func(s state) bool { return s.PowerOff })
}

func TestAfterARestartTheBoxIsNotMuted(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	writeSettings(t, data, `{"version":1,"startup_volume":30,"max_volume":80,"startup_sound":false}`)
	b := start(t, data, music)
	ev := b.events()
	playing(t, b, ev)
	b.post("/api/mute", "value", "true")
	waitFor(t, ev, "muted", func(s state) bool { return s.Muted })
	b.stop()

	b = start(t, data, music)
	s := waitFor(t, b.events(), "startup volume", func(s state) bool { return s.Volume == 30 })
	if s.Muted || mpdStatus(t, data)["volume"] != "30" {
		t.Fatalf("still muted: %+v", s)
	}
}

func TestMuteNeedsNoPINAndEveryWebUIShowsIt(t *testing.T) {
	b, _, _, ev := pinBox(t)
	locked := newBrowser(t)
	other := b.events()
	if code, body := locked.post(b, "/api/mute", "value", "true"); code != 200 {
		t.Fatalf("mute: %d %s", code, body)
	}
	waitFor(t, ev, "muted", func(s state) bool { return s.Muted })
	waitFor(t, other, "muted in the second web UI", func(s state) bool { return s.Muted })
	if code, body := locked.post(b, "/api/mute", "value", "false"); code != 200 {
		t.Fatalf("unmute: %d %s", code, body)
	}
	waitFor(t, ev, "unmuted", func(s state) bool { return !s.Muted })
}

func TestMuteRefusesAnythingButTrueOrFalse(t *testing.T) {
	b, _, _ := mutedBox(t, "")
	if code, _ := b.form(t, "/api/mute", url.Values{"value": {"maybe"}}); code != 400 {
		t.Fatalf("want 400, got %d", code)
	}
}
