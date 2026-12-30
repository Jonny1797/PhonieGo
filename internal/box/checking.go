package box

import "time"

// checkingTimeout is how long checking lasts without a placed card, counted
// on the box's clock from the start or from the last placed card.
const checkingTimeout = 5 * time.Minute

// CheckingState is the checking as the clients see it.
type CheckingState struct {
	// Card is the card that was placed last, if any.
	Card string `json:"card,omitempty"`
	// Info is the card's assignment, if it is registered.
	Info *CardInfo `json:"info,omitempty"`
}

type checking struct {
	deadline time.Time
	// version is CardsVersion when Info was made.
	version int
}

// CheckingStart makes placed cards show their assignment instead of running
// it. A card already on the reader is shown at once. An assignment going on
// ends. Call from Do.
func (b *Box) CheckingStart() {
	b.AssignCancel()
	b.waiting = nil
	b.state.UnknownCard, b.state.BrokenCard = "", ""
	b.checking = &checking{deadline: b.cfg.Clock.Now().Add(checkingTimeout)}
	b.state.Checking = &CheckingState{}
	if id := b.state.CardOnReader; id != "" && !b.state.PowerOff {
		b.checkCard(id)
	}
}

// CheckingStop ends checking. Call from Do.
func (b *Box) CheckingStop() {
	b.checking = nil
	b.state.Checking = nil
}

// checkCard shows the card that was placed.
func (b *Box) checkCard(id string) {
	c := b.checking
	c.deadline = b.cfg.Clock.Now().Add(checkingTimeout)
	b.state.Checking = &CheckingState{Card: id}
	c.version = -1
	b.updateChecking()
}

// updateChecking makes the shown assignment follow changes of the cards.
func (b *Box) updateChecking() {
	c, s := b.checking, b.state.Checking
	if c == nil || s.Card == "" || c.version == b.state.CardsVersion {
		return
	}
	c.version = b.state.CardsVersion
	s.Info = nil
	if card, ok := b.cards[s.Card]; ok {
		info := b.cardInfo(s.Card, card)
		s.Info = &info
	}
}

// checkChecking ends checking after the timeout.
func (b *Box) checkChecking() {
	if c := b.checking; c != nil && !b.cfg.Clock.Now().Before(c.deadline) {
		b.CheckingStop()
	}
}
