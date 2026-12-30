package box

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/store"
)

// The times of the hotspot rules, see the spec "Wi-Fi setup and hotspot".
const (
	// openAfterStart is how long a box that never connected waits before it
	// opens the hotspot.
	openAfterStart = time.Minute
	// openAfterLoss is how long a lost connection may stay lost before the
	// hotspot opens.
	openAfterLoss = 5 * time.Minute
	// reconnectEvery is how often PhonieGo itself tries to reconnect while it
	// waits for the hotspot to open.
	reconnectEvery = time.Minute
	// searchEvery is how often the box looks for a known Wi-Fi when the
	// hotspot can't or won't open.
	searchEvery = 3 * time.Minute
	// hotspotIdle is how long an open hotspot without a device stays open.
	hotspotIdle = 10 * time.Minute
)

// hotspotFileVersion is the format of the hotspot file.
const hotspotFileVersion = 1

// hotspotSettings is the content of the hotspot file on the data partition.
// It is not in the settings file, which an older version would refuse.
type hotspotSettings struct {
	Version  int    `json:"version"`
	Enabled  *bool  `json:"enabled"`
	Password string `json:"password"`
}

// hotspotConfig says whether the hotspot may open. Without the file it is on;
// without a password it stays closed, so the box never opens an unprotected
// network.
type hotspotConfig struct {
	enabled  bool
	password string
	// unavailable: the radio can't open a hotspot, so the box never tries,
	// whatever the file says.
	unavailable bool
}

func (c hotspotConfig) canOpen() bool { return !c.unavailable && c.enabled && c.password != "" }

// withRadio marks the settings unavailable if the radio can't open a hotspot.
func (b *Box) withRadio(c hotspotConfig) hotspotConfig {
	c.unavailable = b.cfg.Wifi != nil && !b.cfg.Wifi.HotspotSupported()
	return c
}

// readHotspotConfig reads the file. Without one the hotspot is on and has no
// password. The error never holds the content: it has the password.
func readHotspotConfig(path string) (hotspotConfig, error) {
	c := hotspotConfig{enabled: true}
	if path == "" {
		return c, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	var f hotspotSettings
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err == nil && f.Version != hotspotFileVersion {
		err = errors.New("unknown version")
	}
	if err != nil {
		return c, errors.New("the hotspot file can't be read")
	}
	if f.Enabled != nil {
		c.enabled = *f.Enabled
	}
	c.password = f.Password
	return c, nil
}

func loadHotspotConfig(path string) hotspotConfig {
	c, err := readHotspotConfig(path)
	if err != nil {
		log.Printf("hotspot file ignored: it can't be read")
	}
	return c
}

// writeHotspotConfig replaces the file atomically, readable by its owner only.
func writeHotspotConfig(path string, c hotspotConfig) error {
	data, err := json.MarshalIndent(hotspotSettings{Version: hotspotFileVersion, Enabled: &c.enabled, Password: c.password}, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomicPerm(path, data, 0o600)
}

// hotspotRules decides when the box opens and closes its hotspot and when it
// looks for a known Wi-Fi. It lives on the event goroutine; the radio's slow
// calls run in the background.
type hotspotRules struct {
	conf hotspotConfig
	// offline: the box has no connection, and offlineSince is when that began.
	offline      bool
	offlineSince time.Time
	// everConnected: the box has had a connection since the start, so a loss
	// gets the longer wait.
	everConnected bool
	// closedIdle: the hotspot closed for lack of devices, and stays closed
	// until the box has connected and lost the connection again.
	closedIdle bool
	// next is when the next attempt to connect is due, every apart.
	next  time.Time
	every time.Duration
	// busy: a slow radio call runs in the background.
	busy bool
	// open: the hotspot is open, devices of them are in it, and lastActive is
	// when it opened or when a device was last seen.
	open       bool
	devices    int
	lastActive time.Time
	// nearby is what the search just before opening the hotspot found.
	nearby []hw.NearbyWifi
	// openPassword is the password the open hotspot was opened with.
	openPassword string
	// openNow: the hotspot was turned on, so it opens without waiting.
	openNow bool
	// joining is the attempt to join a Wi-Fi that runs now; join is the last
	// one, which the state shows.
	joining *joinAttempt
	join    *JoinState
}

// start is called when the box starts running.
func (h *hotspotRules) start(now time.Time, conf hotspotConfig) {
	h.conf = conf
	h.offline, h.offlineSince = true, now
	h.schedule(now)
}

// schedule plans the attempts to connect of an offline box from 'from' on.
func (h *hotspotRules) schedule(from time.Time) {
	if h.conf.canOpen() && !h.closedIdle {
		h.every = reconnectEvery
	} else {
		h.every = searchEvery
	}
	h.next = from.Add(h.every)
}

// openAfter is how long the box waits offline before it opens the hotspot.
func (h *hotspotRules) openAfter() time.Duration {
	if h.everConnected {
		return openAfterLoss
	}
	return openAfterStart
}

// observeWifi takes in what the radio reports. Call it on the event goroutine.
func (b *Box) observeWifi(st hw.WifiStatus) {
	h, now := &b.hs, b.cfg.Clock.Now()
	wasOpen := h.open
	h.open = st.Connection == hw.WifiHotspot
	switch st.Connection {
	case hw.WifiConnected:
		h.everConnected, h.offline, h.closedIdle, h.openNow = true, false, false, false
	case hw.WifiHotspot:
		// Counted from opening, or from the last device leaving.
		if !wasOpen || st.Devices > 0 || h.devices > 0 {
			h.lastActive = now
		}
	default:
		if !h.offline {
			h.offline, h.offlineSince = true, now
			h.conf = b.withRadio(loadHotspotConfig(b.cfg.HotspotFile))
			h.schedule(now)
		}
	}
	h.devices = st.Devices
}

// checkHotspot runs on every tick, on the event goroutine.
func (b *Box) checkHotspot() {
	radio, h := b.cfg.Wifi, &b.hs
	if radio == nil {
		return
	}
	h.conf = b.withRadio(h.conf)
	b.checkJoin()
	if h.busy {
		return
	}
	now := b.cfg.Clock.Now()
	switch {
	case h.open && !h.conf.canOpen():
		// Turned off, or its password is gone.
		h.busy = true
		go func() {
			if err := radio.CloseHotspot(); err != nil {
				log.Printf("wifi: closing the hotspot: %v", err)
			}
			b.Do(func() {
				h.busy = false
				h.schedule(b.cfg.Clock.Now())
				h.next = b.cfg.Clock.Now() // look for a known Wi-Fi at once
			})
			b.WifiRefresh()
		}()
	case h.open && h.openPassword != "" && h.openPassword != h.conf.password:
		// A new password: the phone has to connect again.
		h.busy = true
		name, password := b.cfg.HotspotName, h.conf.password
		go func() {
			err := radio.CloseHotspot()
			if err == nil {
				err = radio.OpenHotspot(name, password)
			}
			if err != nil {
				log.Printf("wifi: restarting the hotspot: %v", err)
			}
			b.Do(func() {
				h.busy = false
				if err == nil {
					h.openPassword = password
				}
			})
			b.WifiRefresh()
		}()
	case h.open:
		if h.devices > 0 {
			h.lastActive = now
		}
		if now.Before(h.lastActive.Add(hotspotIdle)) {
			return
		}
		h.busy = true
		go func() {
			if err := radio.CloseHotspot(); err != nil {
				log.Printf("wifi: closing the hotspot: %v", err)
			}
			b.Do(func() {
				h.busy = false
				h.closedIdle = true
				// Look for a known Wi-Fi at once, then every 3 minutes.
				h.every, h.next = searchEvery, b.cfg.Clock.Now()
			})
			b.WifiRefresh()
		}()
	case h.offline && b.state.Wifi.Connection == hw.WifiNone:
		if h.conf.canOpen() && (h.openNow || !h.closedIdle && !now.Before(h.offlineSince.Add(h.openAfter()))) {
			b.openHotspot()
		} else if !now.Before(h.next) {
			h.busy = true
			h.next = now.Add(h.every)
			go func() {
				if err := radio.Connect(); err != nil {
					log.Printf("wifi: connecting: %v", err)
				}
				b.Do(func() { h.busy = false })
				b.WifiRefresh()
			}()
		}
	}
}

// openHotspot searches once, then opens the hotspot, unless the box has
// connected meanwhile.
func (b *Box) openHotspot() {
	radio, h := b.cfg.Wifi, &b.hs
	h.busy = true
	password := h.conf.password
	h.openNow = false
	go func() {
		found, err := radio.Nearby()
		if err != nil {
			log.Printf("wifi: searching: %v", err)
		}
		var still bool
		b.Do(func() {
			h.nearby = found
			still = h.offline && b.state.Wifi.Connection == hw.WifiNone && h.conf.canOpen()
			if !still {
				h.busy = false
			}
		})
		if !still {
			return
		}
		err = radio.OpenHotspot(b.cfg.HotspotName, password)
		if err != nil {
			log.Printf("wifi: opening the hotspot: %v", err)
		}
		b.Do(func() {
			h.busy = false
			h.next = b.cfg.Clock.Now().Add(searchEvery) // not before it closed
			if err == nil {
				h.openPassword = password
			}
		})
		b.WifiRefresh()
	}()
}
