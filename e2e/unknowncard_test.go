package e2e

import (
	"net/url"
	"testing"
)

func TestRegisteringAnUnknownCardThatWasJustPlaced(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "NEW1")
	waitFor(t, ev, "offer", func(s state) bool { return s.UnknownCard == "NEW1" })
	if code, body := b.form(t, "/api/cards/register", url.Values{"id": {"NEW1"}, "folder": {"Story"}, "name": {"Tale"}}); code != 200 {
		t.Fatalf("register: %d %s", code, body)
	}
	waitFor(t, ev, "offer gone", func(s state) bool { return s.UnknownCard == "" })
	if c, ok := b.cards(t)["NEW1"]; !ok || c.Name != "Tale" || c.Music == nil || c.Music.Path != "Story" {
		t.Fatalf("card: %+v", c)
	}
}

func TestRegisteringRefusesKnownCardsAndMissingMusic(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	if code, _ := b.form(t, "/api/cards/register", url.Values{"id": {"A"}, "folder": {"Story"}}); code != 409 {
		t.Fatalf("known card: %d", code)
	}
	if code, _ := b.form(t, "/api/cards/register", url.Values{"id": {"ZZ"}, "folder": {"Nowhere"}}); code != 400 {
		t.Fatalf("missing folder: %d", code)
	}
	if _, ok := b.cards(t)["ZZ"]; ok {
		t.Fatal("ZZ must not be registered")
	}
}

func TestTheOfferCanBeDismissedAndAnotherCardReplacesIt(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "ONE")
	waitFor(t, ev, "offer", func(s state) bool { return s.UnknownCard == "ONE" })
	b.post("/dev/place", "id", "TWO")
	waitFor(t, ev, "replaced", func(s state) bool { return s.UnknownCard == "TWO" })
	if code, _ := b.form(t, "/api/unknown/dismiss", url.Values{}); code != 200 {
		t.Fatalf("dismiss: %d", code)
	}
	waitFor(t, ev, "dismissed", func(s state) bool { return s.UnknownCard == "" })
}

func TestTheOfferGoesWhenTheCardIsRegisteredElsewhere(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "ONE")
	waitFor(t, ev, "offer", func(s state) bool { return s.UnknownCard == "ONE" })
	b.post("/dev/register", "id", "ONE", "folder", "Story")
	waitFor(t, ev, "offer gone", func(s state) bool { return s.UnknownCard == "" })
}

func TestRegisteringAnotherCardKeepsTheOffer(t *testing.T) {
	data, music := setup(t)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "ONE")
	waitFor(t, ev, "offer", func(s state) bool { return s.UnknownCard == "ONE" })
	b.post("/dev/register", "id", "OTHER", "folder", "Story")
	waitFor(t, ev, "version", func(s state) bool { return s.CardsVersion > 0 })
	if s := next(t, b.events()); s.UnknownCard != "ONE" {
		t.Fatalf("offer: %q", s.UnknownCard)
	}
}

func TestARegisteredCardNeverMakesAnOffer(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	s := waitFor(t, ev, "card on reader", func(s state) bool { return s.CardOnReader == "A" })
	if s.UnknownCard != "" {
		t.Fatalf("offer: %q", s.UnknownCard)
	}
	// A card that starts music clears the offer anyway; a broken card doesn't.
	b.post("/dev/register", "id", "G", "folder", "Gone")
	b.post("/dev/place", "id", "G")
	s = waitFor(t, ev, "broken card", func(s state) bool { return s.BrokenCard == "G" })
	if s.UnknownCard != "" {
		t.Fatalf("offer for a broken card: %q", s.UnknownCard)
	}
}
