package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/pin"
)

const unlockCookie = "phoniego_unlock"

// protectedPaths are the requests that need an unlocked browser when a PIN is
// set: assigning, editing and removing cards, upload, deletion, settings, listing
// and removing Wi-Fi networks, and
// shutdown, and checking for, installing and undoing updates. Playback, volume, browsing
// and search never need it.
var protectedPaths = map[string]bool{
	"POST /api/cards/save":        true,
	"POST /api/cards/register":    true,
	"POST /api/cards/remove":      true,
	"POST /api/assign/start":      true,
	"POST /api/assign/update":     true,
	"POST /api/assign/confirm":    true,
	"POST /api/assign/cancel":     true,
	"POST /api/checking/start":    true,
	"POST /api/checking/stop":     true,
	"POST /api/upload":            true,
	"POST /api/library/delete":    true,
	"POST /api/rescan":            true,
	"POST /api/settings":          true,
	"POST /api/card-mode":         true,
	"POST /api/idle-shutdown":     true,
	"GET /api/log":                true,
	"GET /api/wifi/known":         true,
	"POST /api/wifi/forget":       true,
	"GET /api/wifi/nearby":        true,
	"POST /api/wifi/save":         true,
	"POST /api/wifi/hotspot":      true,
	"POST /api/wifi/join":         true,
	"POST /api/wifi/join/dismiss": true,
	"POST /api/pin/set":           true,
	"POST /api/pin/remove":        true,
	"POST /api/update/check":      true,
	"POST /api/update/install":    true,
	"POST /api/update/rollback":   true,
}

// pinGate checks the PIN on the box's behalf.
type pinGate struct {
	b       *box.Box
	limiter pin.Limiter
	// tries lets one PIN be checked at a time, so that guesses sent together
	// can't all pass the limiter before the first wrong one counts.
	tries sync.Mutex
}

// state returns the stored hash and the box's time.
func (g *pinGate) state() (hash string, now time.Time) {
	g.b.Do(func() { hash, now = g.b.PinHash(), g.b.Now() })
	return
}

// needsPIN says whether the request may only come from an unlocked browser.
func needsPIN(r *http.Request) bool {
	key := r.Method + " " + r.URL.Path
	if protectedPaths[key] {
		return true
	}
	// Shutting down is protected, the other commands aren't.
	return key == "POST /api/command" && r.FormValue("name") == "shutdown"
}

func (g *pinGate) unlocked(r *http.Request, hash string) bool {
	if hash == "" {
		return true
	}
	c, err := r.Cookie(unlockCookie)
	return err == nil && pin.TokenValid(hash, c.Value)
}

// allow refuses a protected request of a locked browser. It reports whether
// the request may go on.
func (g *pinGate) allow(w http.ResponseWriter, r *http.Request) bool {
	if !needsPIN(r) {
		return true
	}
	hash, _ := g.state()
	if g.unlocked(r, hash) {
		return true
	}
	writeError(w, http.StatusForbidden, "pin_required", 0)
	return false
}

func writeError(w http.ResponseWriter, code int, name string, wait time.Duration) {
	w.Header().Set("Content-Type", "application/json")
	body := map[string]any{"error": name}
	if wait > 0 {
		secs := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		body["retry_after"] = secs
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}

func setCookie(w http.ResponseWriter, hash string) {
	c := &http.Cookie{Name: unlockCookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if hash == "" {
		c.MaxAge = -1
	} else {
		c.Value = pin.Token(hash)
		c.MaxAge = 10 * 365 * 24 * 3600
	}
	http.SetCookie(w, c)
}

// register adds the PIN endpoints. They never return the PIN or its hash.
func (g *pinGate) register(mux *http.ServeMux) {
	// The status tells the browser whether to ask for the PIN.
	mux.HandleFunc("GET /api/pin", func(w http.ResponseWriter, r *http.Request) {
		hash, _ := g.state()
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, map[string]bool{"set": hash != "", "unlocked": g.unlocked(r, hash)}, nil)
	})
	mux.HandleFunc("POST /api/pin/unlock", func(w http.ResponseWriter, r *http.Request) {
		g.tries.Lock()
		defer g.tries.Unlock()
		hash, now := g.state()
		if hash == "" {
			return
		}
		// While guessing is slowed down, not even the right PIN is accepted.
		if wait := g.limiter.Wait(now); wait > 0 {
			writeError(w, http.StatusTooManyRequests, "too_many_attempts", wait)
			return
		}
		if !pin.Check(hash, r.FormValue("pin")) {
			g.limiter.Failed(now)
			writeError(w, http.StatusForbidden, "wrong_pin", g.limiter.Wait(now))
			return
		}
		g.limiter.Succeeded()
		setCookie(w, hash)
	})
	mux.HandleFunc("POST /api/pin/lock", func(w http.ResponseWriter, r *http.Request) {
		setCookie(w, "")
	})
	// set sets or changes the PIN (the request is protected if there is one).
	// Every browser is locked by a new PIN; the one that changed it gets the
	// new token, so it isn't asked at once for what it just typed.
	mux.HandleFunc("POST /api/pin/set", func(w http.ResponseWriter, r *http.Request) {
		p := r.FormValue("pin")
		if err := pin.Valid(p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		hash, err := pin.Hash(p)
		if err == nil {
			g.b.Do(func() { err = g.b.SetPinHash(hash) })
		}
		g.finish(w, err, hash)
	})
	mux.HandleFunc("POST /api/pin/remove", func(w http.ResponseWriter, r *http.Request) {
		var err error
		g.b.Do(func() { err = g.b.SetPinHash("") })
		g.finish(w, err, "")
	})
}

func (g *pinGate) finish(w http.ResponseWriter, err error, hash string) {
	switch {
	case errors.Is(err, box.ErrSettingsFile):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, strings.TrimSpace(err.Error()), 500)
	default:
		g.limiter.Succeeded()
		setCookie(w, hash)
	}
}
