package box

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/hw"
)

const (
	// joinLimit is how long an attempt to join a Wi-Fi may take before the
	// hotspot comes back.
	joinLimit = 45 * time.Second
	// joinDelay lets the answer to the request reach the phone before the
	// hotspot closes. It is real time: the phone is.
	joinDelay = time.Second
)

// Statuses of a JoinState.
const (
	JoinTrying = "trying"
	JoinFailed = "failed"
	JoinJoined = "joined"
)

// JoinState is the last attempt to join a Wi-Fi from the hotspot. Error is one
// of wrong_password, not_found, no_address or other once it failed. It never
// holds the password.
type JoinState struct {
	Network string `json:"network"`
	Status  string `json:"status"`
	Error   string `json:"error,omitempty"`
}

// JoinInfo is what the phone needs before it loses the hotspot: the network
// to join and where the box can then be found.
type JoinInfo struct {
	Network string `json:"network"`
	Address string `json:"address"`
}

// Joining is refused while another attempt runs. ErrNotInHotspot stays for
// callers that matched it: it is no longer returned.
var (
	ErrNotInHotspot = errors.New("the hotspot is not open")
	ErrJoinBusy     = errors.New("the radio is busy")
)

// joinAttempt is the attempt that runs now.
type joinAttempt struct {
	cancel   context.CancelFunc
	deadline time.Time
}

func (b *Box) setJoin(j *JoinState) {
	b.wifi.join = j
	b.state.Wifi.Join = j
}

// WifiJoin logs in to a network, also while the box is connected to another
// one. An empty password for a known network uses the stored login. If it
// fails, the box goes back to the Wi-Fi it was connected to, and if that fails
// too, or it was in the hotspot, opens the hotspot. It answers first, and the
// phone loses its connection after. Call it outside Do.
func (b *Box) WifiJoin(name, password string) (JoinInfo, error) {
	if b.cfg.Wifi == nil {
		return JoinInfo{}, ErrNoWifi
	}
	stored := false
	if password == "" {
		if list, err := b.cfg.Wifi.Known(); err == nil {
			stored = slices.ContainsFunc(list, func(k hw.KnownWifi) bool { return k.Name == name })
		}
	}
	if err := b.checkLogin(name, password, stored); err != nil {
		return JoinInfo{}, err
	}
	var err error
	b.Do(func() {
		h, radio := &b.wifi, b.cfg.Wifi
		if h.busy {
			err = ErrJoinBusy
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		h.busy = true
		h.joining = &joinAttempt{cancel: cancel, deadline: b.cfg.Clock.Now().Add(joinLimit)}
		b.setJoin(&JoinState{Network: name, Status: JoinTrying})
		wasOpen := h.open
		before := ""
		if b.state.Wifi.Connection == hw.WifiConnected {
			before = b.state.Wifi.Network
		}
		reopen := h.openPassword
		if reopen == "" {
			reopen = h.conf.password
		}
		go func() {
			select {
			case <-time.After(joinDelay):
			case <-ctx.Done():
			}
			var jerr error
			if wasOpen {
				jerr = radio.CloseHotspot()
			}
			if jerr == nil {
				if stored {
					jerr = radio.JoinKnown(ctx, name)
				} else {
					jerr = radio.Join(ctx, name, password)
				}
			}
			reopened := false
			if jerr != nil {
				reopened = b.recover(wasOpen, before, reopen)
			}
			b.Do(func() {
				cancel()
				h.busy, h.joining = false, nil
				if jerr == nil {
					h.open = false
					b.setJoin(&JoinState{Network: name, Status: JoinJoined})
					return
				}
				kind := hw.JoinOther
				var je *hw.JoinError
				if errors.As(jerr, &je) {
					kind = je.Kind
				}
				log.Printf("wifi: joining %q failed: %s", name, kind)
				h.lastActive = b.cfg.Clock.Now()
				if reopened {
					h.openPassword = reopen
				}
				b.setJoin(&JoinState{Network: name, Status: JoinFailed, Error: kind})
			})
			b.WifiRefresh()
		}()
	})
	if err != nil {
		return JoinInfo{}, err
	}
	return JoinInfo{Network: name, Address: b.cfg.HotspotName + ".local"}, nil
}

// recover puts the radio back after a failed login: into the hotspot it came
// from, or into the Wi-Fi it was connected to, and only if that fails too
// into the hotspot. Without either it leaves the radio to the rules. It
// reports whether the hotspot is open.
func (b *Box) recover(wasOpen bool, before, hotspotPassword string) bool {
	radio := b.cfg.Wifi
	if !wasOpen && before != "" {
		ctx, cancel := context.WithTimeout(context.Background(), joinLimit)
		err := radio.JoinKnown(ctx, before)
		cancel()
		if err == nil {
			return false
		}
		log.Printf("wifi: going back to %q: %v", before, err)
	} else if !wasOpen {
		return false
	}
	if hotspotPassword == "" || !radio.HotspotSupported() {
		if err := radio.Connect(); err != nil {
			log.Printf("wifi: connecting: %v", err)
		}
		return false
	}
	if err := radio.OpenHotspot(b.cfg.HotspotName, hotspotPassword); err != nil {
		log.Printf("wifi: opening the hotspot again: %v", err)
		return false
	}
	return true
}

// WifiJoinDismiss forgets the result of the last attempt. An attempt that
// still runs stays. Call it outside Do.
func (b *Box) WifiJoinDismiss() {
	b.Do(func() {
		if j := b.wifi.join; j != nil && j.Status != JoinTrying {
			b.setJoin(nil)
		}
	})
}

// checkJoin ends an attempt that has taken too long; the radio call returns
// and the hotspot comes back.
func (b *Box) checkJoin() {
	if j := b.wifi.joining; j != nil && !b.cfg.Clock.Now().Before(j.deadline) {
		j.cancel()
	}
}
