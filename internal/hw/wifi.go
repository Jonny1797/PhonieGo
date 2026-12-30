package hw

import (
	"slices"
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

// Wifi is the Wi-Fi radio. Its calls may be slow: callers never make the
// box's event goroutine wait for them.
type Wifi interface {
	// Status says what the radio is connected to.
	Status() (WifiStatus, error)
	// Known lists the known networks, the one in use marked.
	Known() ([]KnownWifi, error)
	// Forget removes a known network, which disconnects it if it is in use.
	Forget(name string) error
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
	nearby    []string
	dropped   bool
	busy      bool
	current   string
	changes   chan struct{}
}

func NewSimWifi() *SimWifi {
	w := &SimWifi{passwords: map[string]string{}, changes: make(chan struct{}, 1)}
	w.cond = sync.NewCond(&w.mu)
	return w
}

// SetKnown replaces the known networks. An entry is "name" or "name=password".
func (w *SimWifi) SetKnown(entries []string) {
	w.mu.Lock()
	w.known, w.passwords = nil, map[string]string{}
	for _, e := range entries {
		name, pw, _ := strings.Cut(e, "=")
		if name != "" {
			w.known = append(w.known, name)
			w.passwords[name] = pw
		}
	}
	w.settle()
	w.mu.Unlock()
	w.notify()
}

// SetNearby replaces the networks that are in range.
func (w *SimWifi) SetNearby(names []string) {
	w.mu.Lock()
	w.nearby = slices.Clone(names)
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
	usable := func(n string) bool { return !w.dropped && slices.Contains(w.known, n) && slices.Contains(w.nearby, n) }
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
	w.settle()
	w.mu.Unlock()
	w.notify()
	return nil
}
