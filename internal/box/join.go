package box

import (
	"context"
	"errors"
	"log"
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

// Joining is refused outside the hotspot, or while another attempt runs.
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

// WifiJoin closes the hotspot and logs in to a network, and opens the hotspot
// again if that fails. It answers first, and the phone loses the hotspot
// after. Call it outside Do.
func (b *Box) WifiJoin(name, password string) (JoinInfo, error) {
	if err := b.checkLogin(name, password); err != nil {
		return JoinInfo{}, err
	}
	var err error
	b.Do(func() {
		h, radio := &b.wifi, b.cfg.Wifi
		switch {
		case !h.open:
			err = ErrNotInHotspot
			return
		case h.busy:
			err = ErrJoinBusy
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		h.busy = true
		h.joining = &joinAttempt{cancel: cancel, deadline: b.cfg.Clock.Now().Add(joinLimit)}
		b.setJoin(&JoinState{Network: name, Status: JoinTrying})
		reopen := h.openPassword
		if reopen == "" {
			reopen = h.conf.password
		}
		go func() {
			select {
			case <-time.After(joinDelay):
			case <-ctx.Done():
			}
			jerr := radio.CloseHotspot()
			if jerr == nil {
				jerr = radio.Join(ctx, name, password)
			}
			if jerr != nil {
				if oerr := radio.OpenHotspot(b.cfg.HotspotName, reopen); oerr != nil {
					log.Printf("wifi: opening the hotspot again: %v", oerr)
				}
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
				h.openPassword = reopen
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
