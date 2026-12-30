package hw

import (
	"encoding/json"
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
	WifiNone      = "none"
)

// WifiStatus says what the radio is connected to.
type WifiStatus struct {
	// Connection is WifiConnected or WifiNone.
	Connection string
	// Network is the name of the Wi-Fi in use, empty without a connection.
	Network string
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
