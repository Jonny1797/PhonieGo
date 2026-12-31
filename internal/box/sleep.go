package box

import (
	"errors"
	"log"
	"math"
	"slices"
	"strconv"
	"time"
)

// sleepFade is how long the music fades out before the sleep timer ends.
const sleepFade = 30 * time.Second

// SleepMinutes are the times the sleep timer can be set to.
var SleepMinutes = []int{15, 30, 45, 60}

// ErrBadSleep is returned for a time that isn't one of SleepMinutes.
var ErrBadSleep = errors.New("minutes must be 15, 30, 45 or 60")

// SleepState is the sleep timer as the clients see it.
type SleepState struct {
	// Left is the number of seconds until the music pauses, as of the moment
	// the state was published: clients count on by themselves.
	Left float64 `json:"left"`
}

type sleepTimer struct {
	end time.Time
	// fading is true once the fade-out began with music playing. songID and
	// elapsed are where the music was then: it continues from there.
	fading  bool
	songID  string
	elapsed string
	// faded is true if the volume is lowered. volume is the volume before the
	// fade-out and lastSet the one set last.
	faded   bool
	volume  int
	lastSet int
}

// StartSleepTimer starts the sleep timer, or starts it again with another
// time. Call from Do.
func (b *Box) StartSleepTimer(minutes int) error {
	if !slices.Contains(SleepMinutes, minutes) {
		return ErrBadSleep
	}
	b.CancelSleepTimer()
	b.sleep = &sleepTimer{end: b.cfg.Clock.Now().Add(time.Duration(minutes) * time.Minute)}
	b.elapsedFresh = true
	return nil
}

// CancelSleepTimer cancels the sleep timer and brings the volume back. Call
// from Do.
func (b *Box) CancelSleepTimer() {
	s := b.sleep
	if s == nil {
		return
	}
	b.sleep = nil
	b.elapsedFresh = true
	if s.faded {
		if err := b.SetVolume(s.volume); err != nil {
			log.Printf("sleep timer: bringing the volume back: %v", err)
		}
	}
}

// sleepUsed cancels the sleep timer if it is in its last 30 seconds: using the
// box then means the music is wanted.
func (b *Box) sleepUsed() {
	if s := b.sleep; s != nil && s.end.Sub(b.cfg.Clock.Now()) <= sleepFade {
		b.CancelSleepTimer()
	}
}

// fadingNow is true while the fade-out holds the volume down and the resume
// position.
func (b *Box) fadingNow() bool { return b.sleep != nil && b.sleep.fading }

// checkSleep fades the music out in the last 30 seconds of the timer and
// pauses it at its end.
func (b *Box) checkSleep() {
	s := b.sleep
	if s == nil || b.errSound != nil || b.state.Starting {
		return
	}
	left := s.end.Sub(b.cfg.Clock.Now())
	if left > sleepFade {
		return
	}
	c := b.cfg.MPD
	st, err := c.Map("status")
	if err != nil {
		return
	}
	playing := st["state"] == "play"
	if !s.fading {
		if !playing {
			if left <= 0 {
				b.sleep = nil
				b.elapsedFresh = true
			}
			return
		}
		b.savePosition() // from where the fade-out begins
		s.fading, s.songID, s.elapsed = true, st["songid"], st["elapsed"]
		if !b.muted {
			s.faded = true
			s.volume, _ = atoi(st["volume"])
			s.lastSet = s.volume
		}
	} else if !playing {
		// Paused or finished meanwhile: nothing left to do.
		b.CancelSleepTimer()
		return
	}
	if left <= 0 {
		if _, err := c.Do("pause", "1"); err != nil {
			log.Printf("sleep timer: pausing: %v", err)
		}
		if s.songID != "" {
			if _, err := c.Do("seekid", s.songID, s.elapsed); err != nil {
				log.Printf("sleep timer: back to where the fade-out began: %v", err)
			}
		}
		b.CancelSleepTimer()
		return
	}
	if s.faded {
		// The maximum may have been lowered since the fade-out began.
		from := min(s.volume, b.cfg.Settings.MaxVolume)
		v := int(math.Round(float64(from) * float64(left) / float64(sleepFade)))
		if v != s.lastSet {
			if _, err := c.Do("setvol", strconv.Itoa(v)); err != nil {
				log.Printf("sleep timer: fading: %v", err)
				return
			}
			s.lastSet = v
		}
	}
}
