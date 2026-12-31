package hw

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Connection of the box to a Wi-Fi.
const (
	WifiConnected = "connected"
	// WifiHotspot means the box's own hotspot is open.
	WifiHotspot = "hotspot"
	WifiNone    = "none"
)

// WifiStatus says what the radio is connected to.
type WifiStatus struct {
	// Connection is WifiConnected, WifiHotspot or WifiNone.
	Connection string
	// Network is the name of the Wi-Fi in use, or of the hotspot while it is
	// open, empty without a connection.
	Network string
	// Devices is the number of devices in the hotspot, 0 while it is closed.
	Devices int
}

// KnownWifi is a Wi-Fi that the box has a login for. The login itself never
// leaves the radio.
type KnownWifi struct {
	Name  string `json:"name"`
	InUse bool   `json:"in_use"`
}

// Kinds of protection of a Wi-Fi network. Only the first three can be joined.
const (
	SecurityOpen = "open"
	SecurityWPA2 = "wpa2"
	SecurityWPA3 = "wpa3"
)

// NearbyWifi is a network in range. The radio may report a network several
// times, once for each access point.
type NearbyWifi struct {
	Name string `json:"name"`
	// Signal is the strength from 0 to 100.
	Signal int `json:"signal"`
	// Security is one of the Security constants, or another kind such as "wep"
	// or "enterprise" that can't be joined.
	Security string `json:"security"`
}

// Secured says whether the network needs a password.
func (n NearbyWifi) Secured() bool { return n.Security != SecurityOpen }

// Supported says whether the box can join the network: open, WPA2 or WPA3.
func (n NearbyWifi) Supported() bool {
	return n.Security == SecurityOpen || n.Security == SecurityWPA2 || n.Security == SecurityWPA3
}

// Why a login failed.
const (
	JoinWrongPassword = "wrong_password"
	JoinNotFound      = "not_found"
	JoinNoAddress     = "no_address"
	JoinOther         = "other"
)

// JoinError says why the radio could not join a network.
type JoinError struct{ Kind string }

func (e *JoinError) Error() string { return "wifi: joining failed: " + e.Kind }

// Wifi is the Wi-Fi radio. Its calls may be slow: callers never make the
// box's event goroutine wait for them.
type Wifi interface {
	// Status says what the radio is connected to.
	Status() (WifiStatus, error)
	// Known lists the known networks, the one in use marked.
	Known() ([]KnownWifi, error)
	// Forget removes a known network, which disconnects it if it is in use.
	Forget(name string) error
	// Nearby lists the networks in range, possibly with a name several times.
	Nearby() ([]NearbyWifi, error)
	// Save stores the login of a network, replacing that of a known network of
	// the same name. An empty password is an open network. It doesn't try the
	// login and doesn't touch the current connection.
	Save(name, password string) error
	// Connect looks for a known Wi-Fi and joins it if one is in range. It
	// returns when the attempt is over, and must not be called while the
	// hotspot is open: the radio can't search then.
	Connect() error
	// Join logs in to a network and stores the login if that works, replacing
	// that of a known network of the same name; a failed login stores nothing
	// and leaves a previous login as it was. The hotspot must be closed. It
	// returns when the attempt is over or the context ends, with a *JoinError
	// for the reasons the web UI tells apart.
	Join(ctx context.Context, name, password string) error
	// JoinKnown logs in to a known network with the login stored for it, and
	// otherwise behaves like Join. The hotspot must be closed. Joining another
	// network while connected leaves the old one if it fails: callers go back
	// with JoinKnown.
	JoinKnown(ctx context.Context, name string) error
	// HotspotSupported says whether the radio can open a hotspot at all. If
	// not, the box never tries and Settings doesn't offer its controls.
	HotspotSupported() bool
	// OpenHotspot opens the box's own network, which ends any connection.
	// The password is that of a WPA2 network; the box never opens one without.
	OpenHotspot(name, password string) error
	// CloseHotspot closes the hotspot.
	CloseHotspot() error
	// Changes delivers a value whenever the connection or the known networks
	// may have changed on their own.
	Changes() <-chan struct{}
}

// SimWifi is a radio operated from code or the developer page: it knows
// networks, sees some nearby, and can lose its connection. It holds the
// passwords of its known networks without ever giving them out.
type SimWifi struct {
	mu   sync.Mutex
	cond *sync.Cond
	// known are the names in the order they were set; passwords go with them.
	known     []string
	passwords map[string]string
	nearby    []NearbyWifi
	path      string
	dropped   bool
	busy      bool
	current   string
	changes   chan struct{}

	// manual: the radio joins a known network only when asked to, like
	// NetworkManager after it gave up.
	manual     bool
	connecting bool
	hotspot    bool
	hsName     string
	hsPassword string
	devices    int
	radio      SimRadio
	// joinFail is the kind of failure the next logins have, "hang" for one
	// that never ends by itself, "" for success.
	joinFail string
	// noHotspot: the radio can't open a hotspot, like a real one for now.
	noHotspot bool
	// detached: a login failed while connected, which left the radio without
	// a connection, as NetworkManager does. It stays so until the radio is
	// asked to join a network, to connect or to open the hotspot. lost is the
	// network it was connected to then, and backFail is the kind of failure
	// of the call that goes back to it.
	detached bool
	lost     string
	backFail string
}

// SetHotspotSupported says whether the radio can open a hotspot.
func (w *SimWifi) SetHotspotSupported(ok bool) {
	w.mu.Lock()
	w.noHotspot = !ok
	w.mu.Unlock()
	w.notify()
}

func (w *SimWifi) HotspotSupported() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.noHotspot
}

// SimRadio is what the simulated radio has been asked to do, for tests.
type SimRadio struct {
	// Attempts is the number of Connect calls.
	Attempts int `json:"attempts"`
	// Opens is the number of times the hotspot was opened.
	Opens int `json:"opens"`
	// Unprotected is the number of times opening without a password was asked.
	Unprotected int `json:"unprotected"`
	// SearchesWhileHotspot is the number of searches asked for while the
	// hotspot was open, which a single radio can't do.
	SearchesWhileHotspot int `json:"searches_while_hotspot"`
	// Hotspot says whether it is open, with its name and password.
	Hotspot  bool   `json:"hotspot"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Devices  int    `json:"devices"`
	// Joins is the number of logins tried.
	Joins int `json:"joins"`
}

// Radio says what the radio has been asked to do.
func (w *SimWifi) Radio() SimRadio {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.radio
	r.Hotspot, r.Name, r.Password, r.Devices = w.hotspot, w.hsName, w.hsPassword, w.devices
	return r
}

// SetManual makes the radio join a known network only on Connect.
func (w *SimWifi) SetManual(manual bool) {
	w.mu.Lock()
	w.manual = manual
	w.mu.Unlock()
}

// SetDevices sets the number of devices in the hotspot.
func (w *SimWifi) SetDevices(n int) {
	w.mu.Lock()
	w.devices = n
	w.mu.Unlock()
	w.notify()
}

// NewSimWifi makes a simulated radio. With a path, its known networks are kept
// in that file, so they survive a restart; a real radio keeps them in its own
// storage.
func NewSimWifi(path string) *SimWifi {
	w := &SimWifi{passwords: map[string]string{}, changes: make(chan struct{}, 1), path: path}
	w.cond = sync.NewCond(&w.mu)
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var entries []string
			if err := json.Unmarshal(b, &entries); err != nil {
				log.Printf("wifi: ignoring %s: %v", path, err)
			}
			w.setKnown(entries)
		}
	}
	return w
}

// Known networks as "name=password", in order, for the developer page.
func (w *SimWifi) Entries() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	entries := []string{}
	for _, n := range w.known {
		entries = append(entries, n+"="+w.passwords[n])
	}
	return entries
}

// store writes the known networks. Call with the lock held.
func (w *SimWifi) store() error {
	if w.path == "" {
		return nil
	}
	entries := []string{}
	for _, n := range w.known {
		entries = append(entries, n+"="+w.passwords[n])
	}
	b, _ := json.Marshal(entries)
	tmp := w.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, w.path)
}

func (w *SimWifi) setKnown(entries []string) {
	w.known, w.passwords = nil, map[string]string{}
	for _, e := range entries {
		name, pw, _ := strings.Cut(e, "=")
		if name != "" {
			w.known = append(w.known, name)
			w.passwords[name] = pw
		}
	}
}

// SetKnown replaces the known networks. An entry is "name" or "name=password".
func (w *SimWifi) SetKnown(entries []string) {
	w.mu.Lock()
	w.setKnown(entries)
	w.store()
	w.settle()
	w.mu.Unlock()
	w.notify()
}

// SetNearby replaces the networks that are in range. An entry is "name" or
// "name|signal|security" (default 70 and wpa2).
func (w *SimWifi) SetNearby(entries []string) {
	w.mu.Lock()
	w.nearby = nil
	for _, e := range entries {
		f := strings.Split(e, "|")
		n := NearbyWifi{Name: f[0], Signal: 70, Security: SecurityWPA2}
		if len(f) > 1 {
			if v, err := strconv.Atoi(f[1]); err == nil {
				n.Signal = v
			}
		}
		if len(f) > 2 {
			n.Security = f[2]
		}
		w.nearby = append(w.nearby, n)
	}
	w.settle()
	w.mu.Unlock()
	w.notify()
}

// SetDropped makes the connection drop (true) or come back (false).
func (w *SimWifi) SetDropped(dropped bool) {
	w.mu.Lock()
	w.dropped = dropped
	w.settle()
	w.mu.Unlock()
	w.notify()
}

// SetBusy makes every call that reads the radio wait until it is false again,
// like a radio that is slow.
func (w *SimWifi) SetBusy(busy bool) {
	w.mu.Lock()
	w.busy = busy
	w.mu.Unlock()
	w.cond.Broadcast()
}

// settle picks the network in use: the current one while it still can be, else
// the first known one nearby. Call with the lock held.
func (w *SimWifi) settle() {
	usable := func(n string) bool { return !w.dropped && slices.Contains(w.known, n) && w.isNearby(n) }
	if usable(w.current) {
		return
	}
	w.current = ""
	if w.hotspot || w.detached || (w.manual && !w.connecting) {
		return
	}
	for _, n := range w.known {
		if usable(n) {
			w.current = n
			return
		}
	}
}

func (w *SimWifi) isNearby(name string) bool {
	return slices.ContainsFunc(w.nearby, func(n NearbyWifi) bool { return n.Name == name })
}

func (w *SimWifi) notify() {
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

func (w *SimWifi) wait() {
	for w.busy {
		w.cond.Wait()
	}
}

func (w *SimWifi) Changes() <-chan struct{} { return w.changes }

func (w *SimWifi) Status() (WifiStatus, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wait()
	if w.hotspot {
		return WifiStatus{Connection: WifiHotspot, Network: w.hsName, Devices: w.devices}, nil
	}
	if w.current == "" {
		return WifiStatus{Connection: WifiNone}, nil
	}
	return WifiStatus{Connection: WifiConnected, Network: w.current}, nil
}

func (w *SimWifi) Known() ([]KnownWifi, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wait()
	list := []KnownWifi{}
	for _, n := range w.known {
		list = append(list, KnownWifi{Name: n, InUse: n == w.current})
	}
	return list, nil
}

func (w *SimWifi) Forget(name string) error {
	w.mu.Lock()
	w.wait()
	w.known = slices.DeleteFunc(w.known, func(n string) bool { return n == name })
	delete(w.passwords, name)
	err := w.store()
	w.settle()
	w.mu.Unlock()
	w.notify()
	return err
}

func (w *SimWifi) Nearby() ([]NearbyWifi, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wait()
	if w.hotspot {
		w.radio.SearchesWhileHotspot++
	}
	return slices.Clone(w.nearby), nil
}

func (w *SimWifi) Save(name, password string) error {
	w.mu.Lock()
	w.wait()
	if !slices.Contains(w.known, name) {
		w.known = append(w.known, name)
	}
	w.passwords[name] = password
	err := w.store()
	w.settle()
	w.mu.Unlock()
	w.notify()
	return err
}

func (w *SimWifi) Connect() error {
	w.mu.Lock()
	w.wait()
	w.radio.Attempts++
	if w.hotspot {
		w.radio.SearchesWhileHotspot++
	} else {
		w.detached = false
		w.connecting = true
		w.settle()
		w.connecting = false
	}
	w.mu.Unlock()
	w.notify()
	return nil
}

func (w *SimWifi) OpenHotspot(name, password string) error {
	w.mu.Lock()
	w.wait()
	if password == "" {
		w.radio.Unprotected++
		w.mu.Unlock()
		return errors.New("a hotspot needs a password")
	}
	w.hotspot, w.hsName, w.hsPassword = true, name, password
	w.detached = false
	w.radio.Opens++
	w.settle()
	w.mu.Unlock()
	w.notify()
	return nil
}

func (w *SimWifi) CloseHotspot() error {
	w.mu.Lock()
	w.wait()
	w.hotspot = false
	w.settle()
	w.mu.Unlock()
	w.notify()
	return nil
}

// SetJoinFailure makes logins fail with a kind of failure (the Join
// constants), or hang until their context ends ("hang"), or succeed ("").
func (w *SimWifi) SetJoinFailure(kind string) {
	w.mu.Lock()
	w.joinFail = kind
	w.mu.Unlock()
}

// SetBackFailure makes the call that goes back to the network a failed login
// left, fail with a kind of failure ("hang" too) or succeed ("").
func (w *SimWifi) SetBackFailure(kind string) {
	w.mu.Lock()
	w.backFail = kind
	w.mu.Unlock()
}

func (w *SimWifi) Join(ctx context.Context, name, password string) error {
	return w.join(ctx, name, &password)
}

func (w *SimWifi) JoinKnown(ctx context.Context, name string) error {
	return w.join(ctx, name, nil)
}

// join logs in with a password, or with the stored one if it is nil.
func (w *SimWifi) join(ctx context.Context, name string, password *string) error {
	w.mu.Lock()
	w.wait()
	fail := w.joinFail
	back := password == nil && w.detached && name == w.lost
	if back {
		fail = w.backFail
	}
	known := slices.Contains(w.known, name)
	w.radio.Joins++
	w.mu.Unlock()
	if password == nil && !known {
		return &JoinError{JoinOther}
	}
	if fail != "" {
		if fail == "hang" {
			<-ctx.Done()
			fail = JoinOther
		}
		w.mu.Lock()
		if !back && !w.hotspot && w.current != "" {
			w.lost, w.current, w.detached = w.current, "", true
		}
		w.mu.Unlock()
		w.notify()
		return &JoinError{fail}
	}
	w.mu.Lock()
	if !known {
		w.known = append(w.known, name)
	}
	if password != nil {
		w.passwords[name] = *password
	}
	if !w.isNearby(name) {
		w.nearby = append(w.nearby, NearbyWifi{Name: name, Signal: 70, Security: SecurityWPA2})
	}
	err := w.store()
	w.hotspot, w.detached = false, false
	w.current = name
	w.settle()
	w.mu.Unlock()
	w.notify()
	return err
}
