package box

import (
	"errors"
	"log"

	"github.com/Jonny1797/PhonieGo/internal/hw"
)

// WifiState is the part of the state about the Wi-Fi. It never holds a
// password.
type WifiState struct {
	// Manageable is false on a box without a radio implementation.
	Manageable bool `json:"manageable"`
	// Connection is "connected" or "none".
	Connection string `json:"connection"`
	// Network is the Wi-Fi in use, empty without a connection.
	Network string `json:"network"`
}

// ErrNoWifi means the box has no radio implementation.
var ErrNoWifi = errors.New("this box can't manage Wi-Fi")

// WifiKnown lists the known networks. It waits for the radio, not for the
// event goroutine: call it outside Do.
func (b *Box) WifiKnown() ([]hw.KnownWifi, error) {
	if b.cfg.Wifi == nil {
		return nil, ErrNoWifi
	}
	return b.cfg.Wifi.Known()
}

// WifiForget removes a known network. Call it outside Do.
func (b *Box) WifiForget(name string) error {
	if b.cfg.Wifi == nil {
		return ErrNoWifi
	}
	err := b.cfg.Wifi.Forget(name)
	b.WifiRefresh()
	return err
}

// WifiManageable says whether the box has a radio.
func (b *Box) WifiManageable() bool { return b.cfg.Wifi != nil }

// WifiRefresh asks for the Wi-Fi state to be read again, after the radio was
// changed. It doesn't wait.
func (b *Box) WifiRefresh() {
	select {
	case b.wifiKick <- struct{}{}:
	default:
	}
}

// watchWifi keeps the state's Wi-Fi up to date. Reading the radio may be slow,
// so it happens here, and only the result goes through the event goroutine.
func (b *Box) watchWifi() {
	radio := b.cfg.Wifi
	if radio == nil {
		return
	}
	for {
		st, err := radio.Status()
		if err != nil {
			log.Printf("wifi: %v", err)
			st = hw.WifiStatus{Connection: hw.WifiNone}
		}
		b.Do(func() { b.state.Wifi = WifiState{Manageable: true, Connection: st.Connection, Network: st.Network} })
		select {
		case <-radio.Changes():
		case <-b.wifiKick:
		case <-b.done:
			return
		}
	}
}
