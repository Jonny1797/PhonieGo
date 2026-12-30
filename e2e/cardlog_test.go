package e2e

import (
	"strings"
	"testing"
)

func logLines(t *testing.T, b *box, sub string) []string {
	t.Helper()
	_, text := logOf(t, b)
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return out
}

func TestLiftingAndPlacingACardIsLoggedWithTheTimeItWasGone(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))
	// Staying on the reader adds nothing.
	advance(b, "30s")
	if got := logLines(t, b, `card "A"`); len(got) != 0 {
		t.Fatalf("lines for a card that stays: %q", got)
	}

	lift(t, b, ev, "A")
	advance(b, "10s")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "placed", func(s state) bool { return s.CardOnReader == "A" })
	got := strings.Join(logLines(t, b, `card "A"`), "\n")
	for _, want := range []string{`card "A": no longer read`, `card "A": read again after 10s`, `card "A": music paused, the card is gone`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestAShortLossIsLoggedAndTheMusicPlaysOn(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "playing", isPlayingCard("A"))

	lift(t, b, ev, "A")
	advance(b, "400ms")
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "placed", func(s state) bool { return s.CardOnReader == "A" })
	advance(b, "5s")
	stays(t, ev, "the music stopped", func(s state) bool { return s.Playback != "play" })
	got := strings.Join(logLines(t, b, `card "A"`), "\n")
	if !strings.Contains(got, `card "A": no longer read`) || !strings.Contains(got, `card "A": read again after 400ms`) {
		t.Fatalf("log:\n%s", got)
	}
	if strings.Contains(got, "paused") {
		t.Fatalf("paused: %s", got)
	}
}
