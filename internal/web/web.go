// Package web serves the state over SSE and the developer page.
package web

import (
	"crypto/sha256"
	"embed"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
	"github.com/Jonny1797/PhonieGo/internal/logbuf"
	"github.com/Jonny1797/PhonieGo/internal/remove"
	"github.com/Jonny1797/PhonieGo/internal/store"
	"github.com/Jonny1797/PhonieGo/internal/update"
)

// dist is the built web UI (see web/), which is committed so that the program
// builds without Node.
//
//go:embed all:dist
var distFS embed.FS

var app = func() fs.FS {
	f, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return f
}()

//go:embed dev.html
var devPage []byte

// wifiFailed answers for an error of the box's Wi-Fi calls, and says whether
// there was one.
func wifiFailed(w http.ResponseWriter, err error) bool {
	var bad *box.WifiError
	switch {
	case err == nil:
		return false
	case errors.Is(err, box.ErrNoWifi):
		writeError(w, http.StatusNotImplemented, "wifi_unmanageable", 0)
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, bad.Code, 0)
	case errors.Is(err, box.ErrNotInHotspot):
		writeError(w, http.StatusConflict, "not_in_hotspot", 0)
	case errors.Is(err, box.ErrJoinBusy):
		writeError(w, http.StatusConflict, "busy", 0)
	case errors.Is(err, box.ErrHotspotFile):
		writeError(w, http.StatusConflict, "hotspot_file", 0)
	default:
		log.Printf("wifi: a request failed: %v", err)
		http.Error(w, "the Wi-Fi request failed", http.StatusInternalServerError)
	}
	return true
}

// Handler builds the HTTP handler. The /dev endpoints only exist with a
// simulated reader.
func Handler(b *box.Box, lib *library.Library, up http.Handler, rm *remove.Remover, reader *hw.SimReader, buttons *hw.SimButtons, clock *hw.SimClock, wifi *hw.SimWifi, logs *logbuf.Buffer, software *update.Manager) http.Handler {
	mux := http.NewServeMux()
	gate := &pinGate{b: b}
	gate.register(mux)
	registerUpdate(mux, software)
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch, cancel := b.Subscribe()
		defer cancel()
		for {
			select {
			case js := <-ch:
				fmt.Fprintf(w, "event: state\ndata: %s\n\n", js)
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("GET /api/library/folders", func(w http.ResponseWriter, r *http.Request) {
		v, err := lib.Folders()
		writeJSON(w, v, err)
	})
	mux.HandleFunc("GET /api/library/albums", func(w http.ResponseWriter, r *http.Request) {
		v, err := lib.Albums()
		writeJSON(w, v, err)
	})
	mux.HandleFunc("GET /api/library/songs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var v []library.Song
		var err error
		if q.Has("folder") {
			v, err = lib.FolderSongs(q.Get("folder"))
		} else if q.Has("album") {
			v, err = lib.AlbumSongs(q.Get("album"), q.Get("album_artist"))
		} else {
			http.Error(w, "folder or album is required", http.StatusBadRequest)
			return
		}
		if v == nil {
			v = []library.Song{}
		}
		writeJSON(w, v, err)
	})
	mux.HandleFunc("GET /api/library/browse", func(w http.ResponseWriter, r *http.Request) {
		folders, songs, err := lib.Browse(r.URL.Query().Get("folder"))
		writeJSON(w, map[string]any{"folders": folders, "songs": songs}, err)
	})
	mux.HandleFunc("GET /api/library/search", func(w http.ResponseWriter, r *http.Request) {
		v, err := lib.Search(r.URL.Query().Get("q"))
		writeJSON(w, v, err)
	})
	mux.HandleFunc("POST /api/play", func(w http.ResponseWriter, r *http.Request) {
		m, ok := musicOf(r)
		// A song directly in the music folder has no folder of its own: it
		// plays alone. Only here, as an empty folder must never mean all music
		// elsewhere, such as when deleting.
		loose := ok && m.Type == "song" && r.Form.Has("folder")
		if !ok || (m.Type == "song" && !loose) {
			http.Error(w, "folder or album is required", http.StatusBadRequest)
			return
		}
		var err error
		b.Do(func() { err = b.PlayMusic(m, r.FormValue("song")) })
		if errors.Is(err, box.ErrNoMusic) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	// impact says which cards use the music that a deletion would remove.
	mux.HandleFunc("GET /api/library/impact", func(w http.ResponseWriter, r *http.Request) {
		m, ok := musicOf(r)
		if !ok {
			http.Error(w, "folder, album or song is required", http.StatusBadRequest)
			return
		}
		var files []string
		var cards []box.CardRef
		var err error
		b.Do(func() { files, cards, err = b.MusicImpact(m) })
		writeJSON(w, map[string]any{"songs": len(files), "cards": cards}, err)
	})
	mux.HandleFunc("POST /api/library/delete", func(w http.ResponseWriter, r *http.Request) {
		m, ok := musicOf(r)
		if !ok {
			http.Error(w, "folder, album or song is required", http.StatusBadRequest)
			return
		}
		var files []string
		var err error
		b.Do(func() {
			if files, _, err = b.MusicImpact(m); err == nil {
				err = b.ReleaseFiles(files)
			}
		})
		if err == nil {
			switch {
			case m.Type == "folder":
				err = rm.Folder(m.Path)
			case len(files) == 0:
				err = remove.ErrNotFound
			default:
				err = rm.Files(files)
			}
		}
		switch {
		case errors.Is(err, remove.ErrBadPath):
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		case errors.Is(err, remove.ErrNotFound):
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		case err != nil:
			http.Error(w, err.Error(), 500)
			return
		}
		// The library is up to date when the request returns.
		writeJSON(w, map[string]int{"deleted": len(files)}, lib.Rescan())
	})
	mux.HandleFunc("GET /api/cards", func(w http.ResponseWriter, r *http.Request) {
		var cards []box.CardInfo
		b.Do(func() { cards = b.CardList() })
		writeJSON(w, cards, nil)
	})
	// save changes a registered card; registering new cards isn't done here.
	mux.HandleFunc("POST /api/cards/save", func(w http.ResponseWriter, r *http.Request) {
		id := r.FormValue("id")
		card, err := cardOf(r)
		if err == nil {
			err = card.Validate()
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.Do(func() {
			if !b.HasCard(id) {
				err = box.ErrNoCard
			} else if err = b.CheckMusic(card); err == nil {
				err = b.Register(id, card)
			}
		})
		switch {
		case errors.Is(err, box.ErrNoCard):
			http.Error(w, err.Error(), http.StatusNotFound)
		case errors.Is(err, box.ErrNoMusic):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	// register registers a card that isn't known yet, with the form of save.
	mux.HandleFunc("POST /api/cards/register", func(w http.ResponseWriter, r *http.Request) {
		id := r.FormValue("id")
		card, err := cardOf(r)
		if err == nil && id == "" {
			err = errors.New("id is required")
		}
		if err == nil {
			err = card.Validate()
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.Do(func() {
			if b.HasCard(id) {
				err = box.ErrCardKnown
			} else if err = b.CheckMusic(card); err == nil {
				err = b.Register(id, card)
			}
		})
		switch {
		case errors.Is(err, box.ErrCardKnown):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, box.ErrNoMusic):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	// dismiss withdraws the offer to register the last unknown card.
	mux.HandleFunc("POST /api/unknown/dismiss", func(w http.ResponseWriter, r *http.Request) {
		b.Do(b.DismissUnknownCard)
	})
	mux.HandleFunc("POST /api/cards/remove", func(w http.ResponseWriter, r *http.Request) {
		id := r.FormValue("id")
		var err error
		b.Do(func() {
			if !b.HasCard(id) {
				err = box.ErrNoCard
				return
			}
			err = b.RemoveCard(id)
		})
		if errors.Is(err, box.ErrNoCard) {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	// assign makes the box wait for a card, which gets the assignment instead
	// of playing. The form is that of /api/cards/save, without the id.
	assignErr := func(w http.ResponseWriter, err error) {
		switch {
		case err == nil:
		case errors.Is(err, box.ErrNotAssigning):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, box.ErrNoMusic):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}
	mux.HandleFunc("POST /api/assign/start", func(w http.ResponseWriter, r *http.Request) {
		card, err := cardOf(r)
		if err == nil {
			b.Do(func() { err = b.AssignStart(card) })
		}
		assignErr(w, err)
	})
	mux.HandleFunc("POST /api/assign/update", func(w http.ResponseWriter, r *http.Request) {
		card, err := cardOf(r)
		if err == nil {
			b.Do(func() { err = b.AssignUpdate(card) })
		}
		assignErr(w, err)
	})
	mux.HandleFunc("POST /api/assign/confirm", func(w http.ResponseWriter, r *http.Request) {
		var err error
		b.Do(func() { err = b.AssignConfirm() })
		assignErr(w, err)
	})
	mux.HandleFunc("POST /api/assign/cancel", func(w http.ResponseWriter, r *http.Request) {
		b.Do(b.AssignCancel)
	})
	// checking shows placed cards instead of running them.
	mux.HandleFunc("POST /api/checking/start", func(w http.ResponseWriter, r *http.Request) {
		b.Do(b.CheckingStart)
	})
	mux.HandleFunc("POST /api/checking/stop", func(w http.ResponseWriter, r *http.Request) {
		b.Do(b.CheckingStop)
	})
	mux.HandleFunc("POST /api/rescan", func(w http.ResponseWriter, r *http.Request) {
		if err := lib.Rescan(); err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("GET /api/cover", func(w http.ResponseWriter, r *http.Request) {
		c, err := lib.Cover(r.URL.Query().Get("file"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if c == nil {
			http.NotFound(w, r)
			return
		}
		// The browser asks again each time, and gets no data if the picture
		// is the same.
		sum := sha256.Sum256(c.Data)
		tag := `"` + hex.EncodeToString(sum[:8]) + `"`
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", c.MIME)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(c.Data)
	})
	mux.Handle("POST /api/upload", up)
	if r, ok := up.(interface {
		Refusal(http.ResponseWriter, *http.Request)
	}); ok {
		mux.HandleFunc("GET /api/upload/refusal", r.Refusal)
	}
	mux.HandleFunc("POST /api/volume", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.FormValue("value"))
		if err != nil {
			http.Error(w, "value must be a number", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.ChooseVolume(v) })
		if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	// Mute needs no PIN, like the volume.
	mux.HandleFunc("POST /api/mute", func(w http.ResponseWriter, r *http.Request) {
		on, err := strconv.ParseBool(r.FormValue("value"))
		if err != nil {
			http.Error(w, "value must be true or false", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.SetMuted(on) })
		if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	// The sleep timer needs no PIN, like playback and volume.
	mux.HandleFunc("POST /api/sleep-timer", func(w http.ResponseWriter, r *http.Request) {
		minutes, err := strconv.Atoi(r.FormValue("minutes"))
		if err == nil {
			b.Do(func() { err = b.StartSleepTimer(minutes) })
		}
		if err != nil {
			http.Error(w, "minutes must be 15, 30, 45 or 60", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("POST /api/sleep-timer/cancel", func(w http.ResponseWriter, r *http.Request) {
		b.Do(b.CancelSleepTimer)
	})
	// Shuffle needs no PIN, like mute.
	mux.HandleFunc("POST /api/shuffle", func(w http.ResponseWriter, r *http.Request) {
		on, err := strconv.ParseBool(r.FormValue("value"))
		if err != nil {
			http.Error(w, "value must be true or false", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.SetShuffle(on) })
		switch {
		case errors.Is(err, box.ErrNoCurrentSong):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	// Repeat needs no PIN, like shuffle.
	mux.HandleFunc("POST /api/repeat", func(w http.ResponseWriter, r *http.Request) {
		var err error
		b.Do(func() { err = b.SetRepeat(r.FormValue("value")) })
		switch {
		case errors.Is(err, box.ErrBadRepeat):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, box.ErrNoCurrentSong):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("POST /api/card-mode", func(w http.ResponseWriter, r *http.Request) {
		var err error
		b.Do(func() { err = b.SetCardMode(r.FormValue("value")) })
		switch {
		case errors.Is(err, box.ErrInvalidCardMode):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, box.ErrSettingsFile):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("POST /api/idle-shutdown", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.FormValue("value"))
		if err != nil || v < 0 {
			http.Error(w, box.ErrInvalidIdleTime.Error(), http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.SetIdleShutdown(v) })
		if errors.Is(err, box.ErrSettingsFile) {
			http.Error(w, err.Error(), http.StatusConflict)
		} else if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		c, err := settingsChange(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.ChangeSettings(c) })
		switch {
		case errors.Is(err, box.ErrInvalidSettings):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, box.ErrSettingsFile):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, err.Error(), 500)
		}
	})
	// The radio may be slow: these calls wait for it, not the box.
	mux.HandleFunc("GET /api/wifi/known", func(w http.ResponseWriter, r *http.Request) {
		list, err := b.WifiKnown()
		if wifiFailed(w, err) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, list, nil)
	})
	mux.HandleFunc("POST /api/wifi/forget", func(w http.ResponseWriter, r *http.Request) {
		name := r.FormValue("name")
		if name == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}
		wifiFailed(w, b.WifiForget(name))
	})
	mux.HandleFunc("GET /api/wifi/nearby", func(w http.ResponseWriter, r *http.Request) {
		list, err := b.WifiNearby()
		if wifiFailed(w, err) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		type entry struct {
			hw.NearbyWifi
			Secured   bool `json:"secured"`
			Supported bool `json:"supported"`
		}
		out := []entry{}
		for _, n := range list {
			out = append(out, entry{n, n.Secured(), n.Supported()})
		}
		writeJSON(w, out, nil)
	})
	// The login is saved, not tried: the answer says so.
	mux.HandleFunc("POST /api/wifi/save", func(w http.ResponseWriter, r *http.Request) {
		if wifiFailed(w, b.WifiSave(r.FormValue("name"), r.FormValue("password"))) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"tried":false}` + "\n"))

	})
	// Joins a Wi-Fi from the hotspot. The answer comes before the hotspot
	// closes, and says which network to join and where the box will be.
	mux.HandleFunc("POST /api/wifi/join", func(w http.ResponseWriter, r *http.Request) {
		info, err := b.WifiJoin(r.FormValue("name"), r.FormValue("password"))
		if !wifiFailed(w, err) {
			writeJSON(w, info, nil)
		}

	})
	mux.HandleFunc("POST /api/wifi/join/dismiss", func(w http.ResponseWriter, r *http.Request) {
		b.WifiJoinDismiss()
	})
	// Turns the hotspot on or off and sets its password; each only if given.
	mux.HandleFunc("POST /api/wifi/hotspot", func(w http.ResponseWriter, r *http.Request) {
		var enabled *bool
		var password *string
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.PostForm.Has("enabled") {
			switch r.PostForm.Get("enabled") {
			case "true":
				v := true
				enabled = &v
			case "false":
				v := false
				enabled = &v
			default:
				http.Error(w, "enabled must be true or false", http.StatusBadRequest)
				return
			}
		}
		if r.PostForm.Has("password") {
			v := r.PostForm.Get("password")
			password = &v
		}
		if enabled == nil && password == nil {
			http.Error(w, "enabled or password is required", http.StatusBadRequest)
			return
		}
		wifiFailed(w, b.HotspotChange(enabled, password))

	})
	mux.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="phoniego.log"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(logs.Bytes())
		// The restart empties the log, so the updater's output is kept apart.
		if out := software.Output(); out != "" {
			fmt.Fprintf(w, "\n--- Output of the last update or rollback ---\n%s", out)
		}
	})
	mux.HandleFunc("POST /api/seek", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.ParseFloat(r.FormValue("value"), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			http.Error(w, "value must be a number of seconds", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.Seek(v) })
		if errors.Is(err, box.ErrInvalidSeek) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("POST /api/play-song", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.FormValue("index"))
		if err != nil {
			http.Error(w, "index must be a number", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.PlaySong(v) })
		if errors.Is(err, box.ErrInvalidSong) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	mux.HandleFunc("POST /api/command", func(w http.ResponseWriter, r *http.Request) {
		name := r.FormValue("name")
		if !slices.Contains(store.Commands, name) {
			http.Error(w, "unknown command", http.StatusBadRequest)
			return
		}
		var err error
		b.Do(func() { err = b.RunCommand(name) })
		if err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	if reader != nil {
		mux.HandleFunc("GET /dev", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(devPage)
		})
		mux.HandleFunc("POST /dev/place", func(w http.ResponseWriter, r *http.Request) {
			reader.Place(r.FormValue("id"))
		})
		mux.HandleFunc("POST /dev/lift", func(w http.ResponseWriter, r *http.Request) {
			reader.Lift(r.FormValue("id"))
		})
		// The tests check the playing order with this.
		mux.HandleFunc("GET /dev/queue", func(w http.ResponseWriter, r *http.Request) {
			v, err := lib.Queue()
			writeJSON(w, v, err)
		})
		mux.HandleFunc("POST /dev/register", func(w http.ResponseWriter, r *http.Request) {
			id := r.FormValue("id")
			card, err := cardOf(r)
			// Here, one field holds all commands.
			card.Commands = nil
			if c := r.FormValue("commands"); c != "" {
				card.Commands = strings.Split(c, ",")
			}
			switch {
			case err != nil:
			case id == "":
				err = errors.New("id is required")
			case card.Music == nil && len(card.Commands) == 0:
				err = errors.New("folder, album, song or commands is required")
			default:
				err = card.Validate()
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			b.Do(func() { err = b.Register(id, card) })
			if err != nil {
				http.Error(w, err.Error(), 500)
			}
		})
		mux.HandleFunc("POST /dev/remove", func(w http.ResponseWriter, r *http.Request) {
			var err error
			b.Do(func() { err = b.RemoveCard(r.FormValue("id")) })
			if err != nil {
				http.Error(w, err.Error(), 500)
			}
		})
		mux.HandleFunc("POST /dev/press", func(w http.ResponseWriter, r *http.Request) {
			if buttons != nil {
				buttons.Press(r.FormValue("name"))
				// The box has handled it when it handles the next event.
				b.Do(func() {})
			}
		})
		mux.HandleFunc("POST /dev/release", func(w http.ResponseWriter, r *http.Request) {
			if buttons != nil {
				buttons.Release(r.FormValue("name"))
				// The box has handled it when it handles the next event.
				b.Do(func() {})
			}
		})
		if wifi != nil { // the real radio can run with a simulated reader
			// Sets what the simulated radio knows: known ("name" or
			// "name=password", separated by commas), nearby, drop and busy. Only
			// the fields that are present change.
			mux.HandleFunc("GET /dev/wifi", func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, wifi.Entries(), nil)
			})
			mux.HandleFunc("GET /dev/wifi/radio", func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, wifi.Radio(), nil)
			})
			mux.HandleFunc("POST /dev/wifi", func(w http.ResponseWriter, r *http.Request) {
				list := func(v string) []string {
					if v == "" {
						return nil
					}
					return strings.Split(v, ",")
				}
				r.ParseForm()
				if r.PostForm.Has("known") {
					wifi.SetKnown(list(r.PostForm.Get("known")))
				}
				if r.PostForm.Has("nearby") {
					wifi.SetNearby(list(r.PostForm.Get("nearby")))
				}
				if r.PostForm.Has("drop") {
					wifi.SetDropped(r.PostForm.Get("drop") == "true")
				}
				if r.PostForm.Has("manual") {
					wifi.SetManual(r.PostForm.Get("manual") == "true")
				}
				if r.PostForm.Has("devices") {
					n, _ := strconv.Atoi(r.PostForm.Get("devices"))
					wifi.SetDevices(n)
				}
				if r.PostForm.Has("join") {
					wifi.SetJoinFailure(r.PostForm.Get("join"))
				}
				if r.PostForm.Has("join_back") {
					wifi.SetBackFailure(r.PostForm.Get("join_back"))
				}
				if r.PostForm.Has("hotspot") {
					wifi.SetHotspotSupported(r.PostForm.Get("hotspot") != "unsupported")
				}
				if r.PostForm.Has("busy") {
					wifi.SetBusy(r.PostForm.Get("busy") == "true")
				}
			})
		}
		mux.HandleFunc("POST /dev/clock", func(w http.ResponseWriter, r *http.Request) {
			d, err := time.ParseDuration(r.FormValue("advance"))
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			clock.Advance(d)
			// Lets the box notice that time has passed.
			b.Do(func() {})
		})
	}
	mux.Handle("GET /", http.FileServerFS(app))
	// Every changing request of a client counts as use of the box.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other websites mustn't be able to control the box through a
		// browser in the house: browsers tell where a request comes from.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					http.Error(w, "request from another website", http.StatusForbidden)
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "request from another website", http.StatusForbidden)
				return
			}
		}
		if !gate.allow(w, r) {
			return
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/") {
			b.UsedByAPI()
		}
		mux.ServeHTTP(w, r)
	})
}

// cardOf reads a card's assignment from a form: name, music (a folder, an
// album or a song), play options and commands.
func cardOf(r *http.Request) (store.Card, error) {
	card := store.Card{
		Name:          strings.TrimSpace(r.FormValue("name")),
		Shuffle:       r.FormValue("shuffle") == "true",
		FromBeginning: r.FormValue("from_beginning") == "true",
	}
	if err := r.ParseForm(); err != nil {
		return card, err
	}
	for _, c := range r.Form["commands"] {
		if c != "" {
			card.Commands = append(card.Commands, c)
		}
	}
	if v := r.FormValue("volume"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return card, errors.New("volume must be a number")
		}
		card.Volume = &n
	}
	if m, ok := musicOf(r); ok {
		card.Music = &m
	}
	return card, nil
}

// musicOf reads the music a request names: a folder, an album or a song.
func musicOf(r *http.Request) (store.Music, bool) {
	switch {
	case r.FormValue("folder") != "":
		return store.Music{Type: "folder", Path: r.FormValue("folder")}, true
	case r.FormValue("album") != "":
		return store.Music{Type: "album", Album: r.FormValue("album"), AlbumArtist: r.FormValue("album_artist")}, true
	case r.FormValue("song") != "":
		return store.Music{Type: "song", Path: r.FormValue("song")}, true
	}
	return store.Music{}, false
}

func writeJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// settingsChange reads the settings that a request changes. Only the ones
// that are present change; unknown fields are refused.
func settingsChange(r *http.Request) (box.SettingsChange, error) {
	var c box.SettingsChange
	if err := r.ParseForm(); err != nil {
		return c, err
	}
	if len(r.PostForm) == 0 {
		return c, errors.New("no setting to change")
	}
	number := func(key string) (*int, error) {
		n, err := strconv.Atoi(r.PostForm.Get(key))
		if err != nil {
			return nil, fmt.Errorf("%s must be a number", key)
		}
		return &n, nil
	}
	for key, vals := range r.PostForm {
		v := vals[0]
		var err error
		switch key {
		case "card_mode":
			c.CardMode = &v
		case "language":
			c.Language = &v
		case "startup_volume":
			c.StartupVolume, err = number(key)
		case "max_volume":
			c.MaxVolume, err = number(key)
		case "idle_shutdown_minutes":
			c.IdleShutdownMinutes, err = number(key)
		case "startup_sound":
			on, perr := strconv.ParseBool(v)
			if perr != nil || (v != "true" && v != "false") {
				err = errors.New("startup_sound must be true or false")
			}
			c.StartupSound = &on
		default:
			err = fmt.Errorf("unknown setting %q", key)
		}
		if err != nil {
			return c, err
		}
	}
	return c, nil
}
