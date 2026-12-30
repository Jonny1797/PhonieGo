package box

import (
	"errors"
	"log"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/store"
)

// assignTimeout is how long the box waits for a card to assign, counted on
// the box's clock from the start or from the last recognised card.
const assignTimeout = 60 * time.Second

// Assign statuses in the state.
const (
	AssignWaiting = "waiting" // the box waits for a card
	AssignConfirm = "confirm" // a registered card was recognised, replacing needs confirming
	AssignDone    = "done"    // the card has the assignment
)

// ErrNotAssigning is returned when no assignment is going on.
var ErrNotAssigning = errors.New("the box is not assigning a card")

// AssignState is the assignment as the clients see it.
type AssignState struct {
	Status string `json:"status"`
	// Card is the recognised card, if any.
	Card string `json:"card,omitempty"`
	// Current is the assignment the recognised card had before, if it was
	// registered.
	Current *CardInfo `json:"current,omitempty"`
}

type assignment struct {
	card     store.Card
	deadline time.Time
}

// AssignStart makes the box wait for a card, which then gets the assignment
// instead of playing. A card already on the reader counts. Starting again
// replaces an earlier assignment. Call from Do.
func (b *Box) AssignStart(card store.Card) error {
	if err := b.checkAssignment(card); err != nil {
		return err
	}
	b.waiting = nil
	b.CheckingStop()
	b.assign = &assignment{card: card, deadline: b.cfg.Clock.Now().Add(assignTimeout)}
	b.state.Assign = &AssignState{Status: AssignWaiting}
	if id := b.state.CardOnReader; id != "" && !b.state.PowerOff {
		b.recognise(id)
	}
	return nil
}

// checkAssignment checks that a card can be registered like this.
func (b *Box) checkAssignment(card store.Card) error {
	if err := card.Validate(); err != nil {
		return err
	}
	return b.CheckMusic(card)
}

// CheckMusic returns ErrNoMusic if the card's music doesn't exist. Call from Do.
func (b *Box) CheckMusic(card store.Card) error {
	if card.Music == nil {
		return nil
	}
	songs, err := b.SongsOf(*card.Music)
	if err == nil && len(songs) == 0 {
		err = ErrNoMusic
	}
	return err
}

// AssignUpdate changes name, options and music of the assignment. While the
// box waits, or waits for a confirmation, they are used for the card; once the
// card has them, the change applies at once. Call from Do.
func (b *Box) AssignUpdate(card store.Card) error {
	if b.assign == nil {
		return ErrNotAssigning
	}
	if err := b.checkAssignment(card); err != nil {
		return err
	}
	b.assign.card = card
	if b.state.Assign.Status == AssignDone {
		return b.Register(b.state.Assign.Card, card)
	}
	return nil
}

// AssignConfirm replaces the assignment of the recognised registered card.
// Call from Do.
func (b *Box) AssignConfirm() error {
	if b.assign == nil || b.state.Assign.Status != AssignConfirm {
		return ErrNotAssigning
	}
	id := b.state.Assign.Card
	if err := b.Register(id, b.assign.card); err != nil {
		return err
	}
	b.state.Assign = &AssignState{Status: AssignDone, Card: id}
	return nil
}

// AssignCancel ends the assignment, whatever its status. Call from Do.
func (b *Box) AssignCancel() {
	b.assign = nil
	b.state.Assign = nil
}

// recognise handles a card that was placed or lay on the reader.
func (b *Box) recognise(id string) {
	a := b.assign
	a.deadline = b.cfg.Clock.Now().Add(assignTimeout)
	if old, ok := b.cards[id]; ok {
		info := b.cardInfo(id, old)
		b.state.Assign = &AssignState{Status: AssignConfirm, Card: id, Current: &info}
		return
	}
	if err := b.Register(id, a.card); err != nil {
		log.Printf("assigning card %q: %v", id, err)
		b.AssignCancel()
		return
	}
	b.state.Assign = &AssignState{Status: AssignDone, Card: id}
}

// checkAssign ends the waiting after the timeout. A finished assignment
// stays in the state until a client closes it.
func (b *Box) checkAssign() {
	a := b.assign
	if a == nil || b.state.Assign.Status == AssignDone || b.cfg.Clock.Now().Before(a.deadline) {
		return
	}
	b.AssignCancel()
}

func (b *Box) assigning() bool {
	return b.assign != nil && b.state.Assign.Status != AssignDone
}
