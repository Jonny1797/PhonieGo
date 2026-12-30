package e2e

import (
	"net/url"
	"testing"
)

const checkCards = `{"version":1,"cards":{
"A":{"name":"Story","music":{"type":"folder","path":"Story"},"shuffle":true},
"B":{"name":"Other","music":{"type":"folder","path":"Other"}},
"GONE":{"name":"Lost","music":{"type":"folder","path":"Missing"}},
"OFF":{"commands":["shutdown"]}}}`

func checkingCard(id string) func(state) bool {
	return func(s state) bool { return s.Checking != nil && s.Checking.Card == id }
}

func checkingOff(s state) bool { return s.Checking == nil }

func startChecking(t *testing.T, b *box, ev <-chan state) {
	t.Helper()
	b.post("/api/checking/start")
	waitFor(t, ev, "checking", func(s state) bool { return s.Checking != nil })
}

func checkingBox(t *testing.T) (*box, string, <-chan state) {
	t.Helper()
	data, music := setup(t)
	writeCards(t, data, checkCards)
	b := start(t, data, music)
	ev := b.events()
	advance(b, "10s") // past the power-on window
	return b, data, ev
}

func TestCheckingShowsTheAssignmentOfAMusicCardAndPlaysNothing(t *testing.T) {
	b, data, ev := checkingBox(t)
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "A")
	s := waitFor(t, ev, "shown", checkingCard("A"))
	i := s.Checking.Info
	if i == nil || i.Name != "Story" || i.Music == nil || i.Music.Path != "Story" || !i.Shuffle || i.Broken {
		t.Fatalf("info: %+v", i)
	}
	stays(t, ev, "music started", func(s state) bool { return s.Playback != "stop" || s.Card != "" })
	if st := mpdStatus(t, data); st["state"] != "stop" || st["playlistlength"] != "0" {
		t.Fatalf("mpd: %v", st)
	}
}

func TestCheckingAShutdownCardDoesNotShutDown(t *testing.T) {
	b, _, ev := checkingBox(t)
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "OFF")
	s := waitFor(t, ev, "shown", checkingCard("OFF"))
	if len(s.Checking.Info.Commands) != 1 || s.Checking.Info.Commands[0] != "shutdown" {
		t.Fatalf("info: %+v", s.Checking.Info)
	}
	stays(t, ev, "shutdown", func(s state) bool { return s.ShuttingDown || s.PowerOff })
}

func TestCheckingReportsBrokenAndUnregisteredCardsWithoutTheErrorSound(t *testing.T) {
	b, data, ev := checkingBox(t)
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "GONE")
	s := waitFor(t, ev, "broken", checkingCard("GONE"))
	if s.Checking.Info == nil || !s.Checking.Info.Broken || s.Checking.Info.Name != "Lost" {
		t.Fatalf("info: %+v", s.Checking.Info)
	}
	b.post("/dev/place", "id", "NOBODY")
	s = waitFor(t, ev, "unregistered", checkingCard("NOBODY"))
	if s.Checking.Info != nil {
		t.Fatalf("info: %+v", s.Checking.Info)
	}
	stays(t, ev, "offer or error", func(s state) bool { return s.UnknownCard != "" || s.BrokenCard != "" })
	if st := mpdStatus(t, data); st["playlistlength"] != "0" {
		t.Fatalf("the error sound reached MPD: %v", st)
	}
}

func TestCheckingShowsACardThatLiesOnTheReaderAtOnce(t *testing.T) {
	b, _, ev := checkingBox(t)
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "card on reader", func(s state) bool { return s.CardOnReader == "B" })
	waitFor(t, ev, "playing", isPlayingCard("B"))
	b.post("/api/command", "name", "play_pause")
	b.post("/api/checking/start")
	waitFor(t, ev, "shown", checkingCard("B"))
}

func TestCheckingLeavesPlayingMusicAloneAndAPlacedCardDoesNotResumeIt(t *testing.T) {
	b, _, ev := checkingBox(t)
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "B")
	s := waitFor(t, ev, "shown", checkingCard("B"))
	if s.Playback != "play" || s.Card != "A" {
		t.Fatalf("music changed: %+v", s)
	}
	// Hold mode: lifting the card that started the music pauses it.
	b.post("/dev/lift", "id", "A")
	advance(b, "2s")
	waitFor(t, ev, "paused", isPaused)
	b.post("/dev/place", "id", "A") // the card is placed again
	waitFor(t, ev, "shown", checkingCard("A"))
	stays(t, ev, "resumed", func(s state) bool { return s.Playback == "play" })
}

func TestButtonsWorkWhileChecking(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, checkCards)
	buttonSettings(t, data, `"buttons":[{"name":"vol","pin":5,"short":"volume_up"}]`)
	b := start(t, data, music)
	ev := b.events()
	next(t, ev)
	startChecking(t, b, ev)
	press(b, "vol")
	waitFor(t, ev, "volume 35", func(s state) bool { return s.Volume == 35 })
	release(b, "vol")
}

func TestCheckingEndsOnRequestAndACardOnTheReaderDoesNotRun(t *testing.T) {
	b, _, ev := checkingBox(t)
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "shown", checkingCard("A"))
	b.post("/api/checking/stop")
	waitFor(t, ev, "off", checkingOff)
	stays(t, ev, "ran", func(s state) bool { return s.Playback != "stop" })
	lift(t, b, ev, "A")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
}

func TestCheckingEndsFiveMinutesAfterTheLastPlacedCard(t *testing.T) {
	b, _, ev := checkingBox(t)
	startChecking(t, b, ev)
	advance(b, "4m")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "shown", checkingCard("A"))
	advance(b, "4m59s")
	stays(t, ev, "ended early", checkingOff)
	advance(b, "1s")
	waitFor(t, ev, "ended", checkingOff)
	lift(t, b, ev, "A")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
}

func TestAssigningEndsCheckingAndTheOtherWayRound(t *testing.T) {
	b, _, ev := checkingBox(t)
	startChecking(t, b, ev)
	startAssign(t, b, url.Values{"folder": {"Story"}})
	waitFor(t, ev, "assigning", func(s state) bool { return s.Checking == nil && s.Assign != nil })
	b.post("/api/checking/start")
	waitFor(t, ev, "checking", func(s state) bool { return s.Checking != nil && s.Assign == nil })
	b.post("/dev/place", "id", "NEW1")
	waitFor(t, ev, "shown", checkingCard("NEW1"))
	if _, ok := b.cards(t)["NEW1"]; ok {
		t.Fatal("a card was registered while checking")
	}
}

func TestTheShownAssignmentFollowsChangesToTheCard(t *testing.T) {
	b, _, ev := checkingBox(t)
	startChecking(t, b, ev)
	b.post("/dev/place", "id", "NEWC")
	waitFor(t, ev, "shown", checkingCard("NEWC"))
	if code, body := b.form(t, "/api/cards/register", url.Values{"id": {"NEWC"}, "folder": {"Other"}, "name": {"Fresh"}}); code != 200 {
		t.Fatalf("register: %d %s", code, body)
	}
	s := waitFor(t, ev, "registered", func(s state) bool { return s.Checking != nil && s.Checking.Info != nil })
	if s.Checking.Info.Name != "Fresh" || s.Playback != "stop" {
		t.Fatalf("state: %+v", s)
	}
	b.post("/api/cards/remove", "id", "NEWC")
	waitFor(t, ev, "removed", func(s state) bool { return s.Checking != nil && s.Checking.Card == "NEWC" && s.Checking.Info == nil })
}
