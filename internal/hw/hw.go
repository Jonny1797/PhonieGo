// Package hw holds the interfaces to the physical world (card reader,
// buttons, clock, system power) and their simulated implementations.
package hw

import (
	"sync"
	"time"
)

// CardEvent says a card was placed on or lifted from the reader.
type CardEvent struct {
	ID      string
	Present bool
}

// Reader is the card reader.
type Reader interface {
	Events() <-chan CardEvent
}

// ButtonEvent says a button was pressed or released.
type ButtonEvent struct {
	Name    string
	Pressed bool
}

// Buttons delivers presses and releases of the buttons.
type Buttons interface {
	Events() <-chan ButtonEvent
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// Power switches the system off.
type Power interface {
	Shutdown() error
}

// SimReader is a reader operated from code or the developer page.
type SimReader struct{ ch chan CardEvent }

func NewSimReader() *SimReader { return &SimReader{ch: make(chan CardEvent, 16)} }

func (r *SimReader) Events() <-chan CardEvent { return r.ch }
func (r *SimReader) Place(id string)          { r.ch <- CardEvent{ID: id, Present: true} }
func (r *SimReader) Lift(id string)           { r.ch <- CardEvent{ID: id, Present: false} }

// SimButtons are operated from code or the developer page. Press and Release
// return once the box has taken the event.
type SimButtons struct{ ch chan ButtonEvent }

func NewSimButtons() *SimButtons { return &SimButtons{ch: make(chan ButtonEvent, 16)} }

func (b *SimButtons) Events() <-chan ButtonEvent { return b.ch }
func (b *SimButtons) Press(name string)          { b.ch <- ButtonEvent{Name: name, Pressed: true} }
func (b *SimButtons) Release(name string)        { b.ch <- ButtonEvent{Name: name} }

// SimClock is a clock that only moves when told to.
type SimClock struct {
	mu  sync.Mutex
	now time.Time
}

func NewSimClock(start time.Time) *SimClock { return &SimClock{now: start} }
func (c *SimClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}
func (c *SimClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// SimPower records that a shutdown was requested.
type SimPower struct {
	mu  sync.Mutex
	req bool
}

func (p *SimPower) Shutdown() error { p.mu.Lock(); p.req = true; p.mu.Unlock(); return nil }
func (p *SimPower) Requested() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.req }
