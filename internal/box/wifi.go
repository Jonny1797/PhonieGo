package box

import (
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/Jonny1797/PhonieGo/internal/hw"
)

// WifiState is the part of the state about the Wi-Fi. It never holds a
// password.
type WifiState struct {
	// Manageable is false on a box without a radio implementation.
	Manageable bool `json:"manageable"`
	// Connection is "connected", "hotspot" (the box's own network is open) or
	// "none".
	Connection string `json:"connection"`
	// Network is the Wi-Fi in use, empty without a connection.
	Network string `json:"network"`
	// Hotspot says whether the hotspot is on and has a password, never the
	// password itself.
	Hotspot HotspotState `json:"hotspot"`
	// Join is the last attempt to join a Wi-Fi from the hotspot, kept until the
	// next attempt or until it is dismissed.
	Join *JoinState `json:"join,omitempty"`
}

// HotspotState is what the web UI may know about the hotspot's settings.
type HotspotState struct {
	// Available is false if the radio can't open a hotspot: the box never
	// tries, and Settings doesn't offer its controls.
	Available   bool `json:"available"`
	Enabled     bool `json:"enabled"`
	PasswordSet bool `json:"password_set"`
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

// WifiError is a login that can't be saved. Code is what the web UI shows:
// name_required, name_too_long, password_required, password_too_short,
// password_too_long or unsupported_network.
type WifiError struct{ Code string }

func (e *WifiError) Error() string { return "wifi: " + e.Code }

// WifiNearby lists the networks in range, each name once with its strongest
// signal, strongest first. Call it outside Do.
func (b *Box) WifiNearby() ([]hw.NearbyWifi, error) {
	if b.cfg.Wifi == nil {
		return nil, ErrNoWifi
	}
	all, err := b.nearbyRaw()
	if err != nil {
		return nil, err
	}
	var list []hw.NearbyWifi
	for _, n := range all {
		if n.Name == "" {
			continue // hidden networks announce no name
		}
		if i := slices.IndexFunc(list, func(o hw.NearbyWifi) bool { return o.Name == n.Name }); i >= 0 {
			if n.Signal > list[i].Signal {
				list[i] = n
			}
			continue
		}
		list = append(list, n)
	}
	slices.SortStableFunc(list, func(a, c hw.NearbyWifi) int { return c.Signal - a.Signal })
	if list == nil {
		list = []hw.NearbyWifi{}
	}
	return list, nil
}

// nearbyRaw searches, unless the hotspot is open: the single radio can't
// search then, so the result of the search before it opened is all there is.
func (b *Box) nearbyRaw() ([]hw.NearbyWifi, error) {
	var cached []hw.NearbyWifi
	var open bool
	b.Do(func() { open, cached = b.hs.open, b.hs.nearby })
	if open {
		return cached, nil
	}
	return b.cfg.Wifi.Nearby()
}

// WifiSave stores the login of a network without trying it, so the current
// connection stays. An empty password is an open network. Call it outside Do.
func (b *Box) WifiSave(name, password string) error {
	if err := b.checkLogin(name, password); err != nil {
		return err
	}
	err := b.cfg.Wifi.Save(name, password)
	b.WifiRefresh()
	return err
}

// checkLogin refuses a login that can't work, with a *WifiError, or with
// ErrNoWifi on a box without a radio.
func (b *Box) checkLogin(name, password string) error {
	if b.cfg.Wifi == nil {
		return ErrNoWifi
	}
	switch {
	case strings.TrimSpace(name) == "":
		return &WifiError{"name_required"}
	case len(name) > 32: // the longest name a network can have
		return &WifiError{"name_too_long"}
	case password != "" && len(password) < 8:
		return &WifiError{"password_too_short"}
	case len(password) > 63:
		return &WifiError{"password_too_long"}
	}
	if nearby, err := b.WifiNearby(); err == nil {
		if i := slices.IndexFunc(nearby, func(n hw.NearbyWifi) bool { return n.Name == name }); i >= 0 {
			switch n := nearby[i]; {
			case !n.Supported():
				return &WifiError{"unsupported_network"}
			case n.Secured() && password == "":
				return &WifiError{"password_required"}
			}
		}
	}
	return nil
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
		b.Do(func() {
			b.observeWifi(st)
			b.state.Wifi = WifiState{Manageable: true, Connection: st.Connection, Network: st.Network, Hotspot: b.hotspotState(), Join: b.hs.join}
		})
		select {
		case <-radio.Changes():
		case <-b.wifiKick:
		case <-b.done:
			return
		}
	}
}

// hotspotState is the hotspot's settings as far as the state shows them.
func (b *Box) hotspotState() HotspotState {
	return HotspotState{Available: b.cfg.Wifi.HotspotSupported(), Enabled: b.hs.conf.enabled, PasswordSet: b.hs.conf.password != ""}
}

// ErrHotspotFile means the hotspot file exists but can't be read, so it isn't
// overwritten.
var ErrHotspotFile = errors.New("the hotspot file can't be read")

// HotspotError is a hotspot setting that can't be saved. Code is
// password_too_short or password_too_long.
type HotspotError struct{ Code string }

func (e *HotspotError) Error() string { return "hotspot: " + e.Code }

// HotspotChange turns the hotspot on or off (enabled) and sets its password
// (password), each only if given. The file is written before the state
// changes, and the open hotspot follows on the next tick. Call it outside Do.
func (b *Box) HotspotChange(enabled *bool, password *string) error {
	if b.cfg.Wifi == nil {
		return ErrNoWifi
	}
	if password != nil {
		switch {
		case len(*password) < 8:
			return &HotspotError{"password_too_short"}
		case len(*password) > 63:
			return &HotspotError{"password_too_long"}
		}
	}
	var err error
	b.Do(func() {
		conf, rerr := readHotspotConfig(b.cfg.HotspotFile)
		if rerr != nil {
			err = ErrHotspotFile
			return
		}
		if enabled != nil {
			conf.enabled = *enabled
		}
		if password != nil {
			conf.password = *password
		}
		if b.cfg.HotspotFile != "" {
			if err = writeHotspotConfig(b.cfg.HotspotFile, conf); err != nil {
				log.Printf("wifi: saving the hotspot settings: %v", err)
				return
			}
		}
		h := &b.hs
		wasOn := h.conf.enabled
		h.conf = b.withRadio(conf)
		b.state.Wifi.Hotspot = b.hotspotState()
		if enabled != nil && *enabled && !wasOn {
			// Turned on without a Wi-Fi: it opens at once.
			h.closedIdle, h.openNow = false, h.offline
		}
		if h.offline && !h.open {
			h.schedule(b.cfg.Clock.Now())
		}
	})
	return err
}
