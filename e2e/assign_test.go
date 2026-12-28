package e2e

import (
	"net/url"
	"testing"
)

func assignStatus(status string) func(state) bool {
	return func(s state) bool { return s.Assign != nil && s.Assign.Status == status }
}

func assignGone(s state) bool { return s.Assign == nil }

func startAssign(t *testing.T, b *box, v url.Values) {
	t.Helper()
	if code, body := b.form(t, "/api/assign/start", v); code != 200 {
		t.Fatalf("assign start: %d %s", code, body)
	}
}

func TestACardPlacedWhileWaitingGetsTheAssignmentAndDoesNotPlay(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	startAssign(t, b, url.Values{"folder": {"Story"}, "name": {"Bedtime"}, "shuffle": {"true"}, "volume": {"40"}})
	waitFor(t, ev, "waiting", assignStatus("waiting"))
	b.post("/dev/place", "id", "NEW1")
	s := waitFor(t, ev, "done", assignStatus("done"))
	if s.Assign.Card != "NEW1" || s.Playback != "stop" || s.UnknownCard != "" {
		t.Fatalf("state: %+v", s)
	}
	c, ok := b.cards(t)["NEW1"]
	if !ok || c.Name != "Bedtime" || !c.Shuffle || c.Volume == nil || *c.Volume != 40 ||
		c.Music == nil || c.Music.Path != "Story" {
		t.Fatalf("card: %+v", c)
	}
}

func TestACardAlreadyOnTheReaderCounts(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "NEW1")
	waitFor(t, ev, "card on reader", func(s state) bool { return s.CardOnReader == "NEW1" })
	startAssign(t, b, url.Values{"folder": {"Story"}})
	s := waitFor(t, ev, "done", assignStatus("done"))
	if s.Assign.Card != "NEW1" || s.Playback != "stop" {
		t.Fatalf("state: %+v", s)
	}
	if _, ok := b.cards(t)["NEW1"]; !ok {
		t.Fatal("not registered")
	}
}

func TestWaitingEndsAfter60SecondsAndCanStartAgain(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	startAssign(t, b, url.Values{"folder": {"Story"}})
	waitFor(t, ev, "waiting", assignStatus("waiting"))
	advance(b, "59s")
	b.post("/dev/place", "id", "X") // proves the box still waits
	waitFor(t, ev, "done", assignStatus("done"))
	b.post("/api/assign/cancel")
	waitFor(t, ev, "closed", assignGone)
	b.post("/dev/lift", "id", "X")
	waitFor(t, ev, "lifted", func(s state) bool { return s.CardOnReader == "" })

	startAssign(t, b, url.Values{"folder": {"Story"}})
	waitFor(t, ev, "waiting", assignStatus("waiting"))
	advance(b, "60s")
	waitFor(t, ev, "timeout", assignGone)
	b.post("/dev/place", "id", "LATE")
	s := waitFor(t, ev, "unknown card", func(s state) bool { return s.UnknownCard == "LATE" })
	if s.Assign != nil {
		t.Fatalf("assign: %+v", s.Assign)
	}
	if _, ok := b.cards(t)["LATE"]; ok {
		t.Fatal("a card after the timeout was registered")
	}
	startAssign(t, b, url.Values{"folder": {"Story"}}) // again; LATE lies on the reader
	waitFor(t, ev, "done", assignStatus("done"))
}

func TestCancellingEndsWaitingAndCardsPlayAgain(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	startAssign(t, b, url.Values{"folder": {"Other"}})
	waitFor(t, ev, "waiting", assignStatus("waiting"))
	b.post("/dev/place", "id", "04A1") // registered: waits for confirmation, doesn't play
	s := waitFor(t, ev, "confirm", assignStatus("confirm"))
	if s.Playback != "stop" {
		t.Fatalf("playing: %+v", s)
	}
	b.post("/api/assign/cancel")
	waitFor(t, ev, "closed", assignGone)
	b.post("/dev/lift", "id", "04A1")
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", isPlayingCard("04A1"))
	if b.cards(t)["04A1"].Music.Path != "Story" {
		t.Fatal("cancelled assignment changed the card")
	}
}

func TestARegisteredCardShowsItsAssignmentAndIsOnlyReplacedAfterConfirming(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	startAssign(t, b, url.Values{"folder": {"Other"}, "name": {"New name"}})
	b.post("/dev/place", "id", "04A1")
	s := waitFor(t, ev, "confirm", assignStatus("confirm"))
	if s.Assign.Card != "04A1" || s.Assign.Current == nil || s.Assign.Current.Name != "Story" ||
		s.Assign.Current.Music.Path != "Story" {
		t.Fatalf("current assignment: %+v", s.Assign)
	}
	if c := b.cards(t)["04A1"]; c.Music.Path != "Story" {
		t.Fatalf("replaced before confirming: %+v", c)
	}
	// Entries made before confirming are used.
	if code, body := b.form(t, "/api/assign/update", url.Values{"folder": {"Other"}, "name": {"Renamed"}}); code != 200 {
		t.Fatalf("update: %d %s", code, body)
	}
	b.post("/api/assign/confirm")
	waitFor(t, ev, "done", assignStatus("done"))
	if c := b.cards(t)["04A1"]; c.Music.Path != "Other" || c.Name != "Renamed" {
		t.Fatalf("after confirming: %+v", c)
	}
}

func TestChangesAfterTheCardWasRecognisedApplyImmediately(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	startAssign(t, b, url.Values{"folder": {"Story"}})
	b.post("/dev/place", "id", "NEW1")
	waitFor(t, ev, "done", assignStatus("done"))
	if code, body := b.form(t, "/api/assign/update", url.Values{"folder": {"Other"}, "name": {"Later"}, "from_beginning": {"true"}}); code != 200 {
		t.Fatalf("update: %d %s", code, body)
	}
	if c := b.cards(t)["NEW1"]; c.Name != "Later" || !c.FromBeginning || c.Music.Path != "Other" {
		t.Fatalf("card: %+v", c)
	}
}

func TestAssignRefusesMissingMusicAndUpdatesWithoutAssigning(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	if code, _ := b.form(t, "/api/assign/start", url.Values{"folder": {"Nowhere"}}); code != 400 {
		t.Fatalf("missing music: %d", code)
	}
	if code, _ := b.form(t, "/api/assign/update", url.Values{"folder": {"Story"}}); code != 409 {
		t.Fatalf("update without assigning: %d", code)
	}
	if code, _ := b.form(t, "/api/assign/confirm", url.Values{}); code != 409 {
		t.Fatalf("confirm without assigning: %d", code)
	}
}

func TestMusicKeepsPlayingWhileAssigning(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, storyCard)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "04A1")
	waitFor(t, ev, "playing", isPlayingCard("04A1"))
	startAssign(t, b, url.Values{"folder": {"Other"}})
	b.post("/dev/place", "id", "NEW1")
	s := waitFor(t, ev, "done", assignStatus("done"))
	if s.Playback != "play" || s.Card != "04A1" {
		t.Fatalf("the music was interrupted: %+v", s)
	}
}
