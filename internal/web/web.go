// Package web serves the state over SSE and the developer page.
package web

import (
	_ "embed"
	"fmt"
	"net/http"
	"strconv"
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
			if id == "" || folder == "" {
				http.Error(w, "id and folder are required", http.StatusBadRequest)
				return
			}
			var err error
			b.Do(func() {
				err = b.Register(id, store.Card{Music: &store.Music{Type: "folder", Path: folder}})
			})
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
