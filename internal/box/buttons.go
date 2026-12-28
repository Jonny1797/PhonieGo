package box

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/settings"
)

const (
	// repeatDelay is how long a volume button is held before it repeats.
	repeatDelay = 500 * time.Millisecond
	// repeatEvery is the pause between two repeats.
	repeatEvery = 200 * time.Millisecond
)

// buttonPad turns presses and releases into commands, with the box's clock.
//
// A button that has no long-press command and is part of no combination is
// immediate: its command runs on press, and a volume command repeats while the
// button is held. All other buttons form a gesture: everything pressed from
// the first press until all are released. The gesture is the button or
// combination of all buttons it contained, and runs that one's command. So a
// combination never runs the commands of its single buttons.
type buttonPad struct {
	byName    map[string]settings.Button
	immediate map[string]bool
	combos    map[string]settings.Combination // by key
	longPress time.Duration

	down    map[string]bool
	repeat  map[string]time.Time // immediate buttons that are down: next repeat
	gesture []string             // the buttons of the gesture so far
	pressed int                  // how many of them are down
	last    time.Time            // the latest press in the gesture
	fired   bool                 // the long press of the gesture has run
}

func comboKey(names []string) string {
	s := slices.Clone(names)
	slices.Sort(s)
	return strings.Join(s, "\x00")
}

func newButtonPad(s settings.Settings) *buttonPad {
	p := &buttonPad{byName: map[string]settings.Button{}, immediate: map[string]bool{},
		combos: map[string]settings.Combination{}, down: map[string]bool{}, repeat: map[string]time.Time{},
		longPress: time.Duration(s.LongPressMS) * time.Millisecond}
	inCombo := map[string]bool{}
	for _, c := range s.Combinations {
		p.combos[comboKey(c.Buttons)] = c
		for _, n := range c.Buttons {
			inCombo[n] = true
		}
	}
	for _, btn := range s.Buttons {
		p.byName[btn.Name] = btn
		p.immediate[btn.Name] = btn.Long == "" && !inCombo[btn.Name]
	}
	return p
}

// commands returns the short and long command of the gesture.
func (p *buttonPad) commands() (short, long string) {
	if len(p.gesture) == 1 {
		btn := p.byName[p.gesture[0]]
		return btn.Short, btn.Long
	}
	c := p.combos[comboKey(p.gesture)]
	return c.Short, c.Long
}

func (b *Box) runButtonCommand(name, cmd string) {
	if cmd == "" || b.state.PowerOff {
		return
	}
	if err := b.RunCommand(cmd); err != nil {
		log.Printf("button %q: command %s: %v", name, cmd, err)
	}
}

func (b *Box) onButton(ev hw.ButtonEvent) {
	p := b.pad
	// What the time since the last event did comes first.
	b.checkButtons()
	if _, ok := p.byName[ev.Name]; !ok || p.down[ev.Name] == ev.Pressed {
		return
	}
	p.down[ev.Name] = ev.Pressed
	now := b.cfg.Clock.Now()
	if p.immediate[ev.Name] {
		if !ev.Pressed {
			delete(p.repeat, ev.Name)
			return
		}
		cmd := p.byName[ev.Name].Short
		b.runButtonCommand(ev.Name, cmd)
		if cmd == "volume_up" || cmd == "volume_down" {
			p.repeat[ev.Name] = now.Add(repeatDelay)
		}
		return
	}
	if ev.Pressed {
		if p.pressed == 0 {
			p.gesture, p.fired = nil, false
		}
		if !slices.Contains(p.gesture, ev.Name) {
			p.gesture = append(p.gesture, ev.Name)
		}
		p.pressed++
		p.last = now
		return
	}
	if p.pressed--; p.pressed > 0 {
		return
	}
	if !p.fired {
		short, _ := p.commands()
		b.runButtonCommand(strings.Join(p.gesture, "+"), short)
	}
	p.gesture = nil
}

// checkButtons runs long presses that were reached and repeats of volume
// buttons that are held.
func (b *Box) checkButtons() {
	p := b.pad
	if len(p.down) == 0 {
		return
	}
	now := b.cfg.Clock.Now()
	for name, at := range p.repeat {
		for !at.After(now) && p.down[name] {
			b.runButtonCommand(name, p.byName[name].Short)
			at = at.Add(repeatEvery)
		}
		p.repeat[name] = at
	}
	if p.pressed > 0 && !p.fired && now.Sub(p.last) >= p.longPress {
		if _, long := p.commands(); long != "" {
			p.fired = true
			b.runButtonCommand(strings.Join(p.gesture, "+"), long)
		}
	}
}

// buttonsDown tells whether a button is held, which needs the box to look at
// the clock.
func (b *Box) buttonsDown() bool {
	for _, d := range b.pad.down {
		if d {
			return true
		}
	}
	return false
}
