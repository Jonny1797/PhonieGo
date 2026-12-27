// Package web serves the state over SSE and the developer page.
package web

import (
	_ "embed"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/store"
)

//go:embed dev.html
var devPage []byte

// Handler builds the HTTP handler. The /dev endpoints only exist with a
// simulated reader.
func Handler(b *box.Box, reader *hw.SimReader, clock *hw.SimClock) http.Handler {
	mux := http.NewServeMux()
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
	mux.HandleFunc("POST /api/volume", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.FormValue("value"))
		if err != nil {
			http.Error(w, "value must be a number", http.StatusBadRequest)
			return
		}
		b.Do(func() { err = b.SetVolume(v) })
		if err != nil {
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
		mux.HandleFunc("POST /dev/register", func(w http.ResponseWriter, r *http.Request) {
			id, folder := r.FormValue("id"), r.FormValue("folder")
			var cmds []string
			if c := r.FormValue("commands"); c != "" {
				cmds = strings.Split(c, ",")
			}
			if id == "" || (folder == "" && len(cmds) == 0) {
				http.Error(w, "id and a folder or commands are required", http.StatusBadRequest)
				return
			}
			card := store.Card{Commands: cmds}
			if folder != "" {
				card.Music = &store.Music{Type: "folder", Path: folder}
			}
			if err := card.Validate(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var err error
			b.Do(func() { err = b.Register(id, card) })
			if err != nil {
				http.Error(w, err.Error(), 500)
			}
		})
		mux.HandleFunc("POST /dev/clock", func(w http.ResponseWriter, r *http.Request) {
			d, err := time.ParseDuration(r.FormValue("advance"))
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			clock.Advance(d)
		})
	}
	return mux
}
