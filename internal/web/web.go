// Package web serves the state over SSE and the developer page.
package web

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/box"
	"github.com/Jonny1797/PhonieGo/internal/hw"
	"github.com/Jonny1797/PhonieGo/internal/library"
	"github.com/Jonny1797/PhonieGo/internal/store"
)

//go:embed dev.html
var devPage []byte

// Handler builds the HTTP handler. The /dev endpoints only exist with a
// simulated reader.
func Handler(b *box.Box, lib *library.Library, reader *hw.SimReader, clock *hw.SimClock) http.Handler {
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
	mux.HandleFunc("GET /api/queue", func(w http.ResponseWriter, r *http.Request) {
		v, err := lib.Queue()
		writeJSON(w, v, err)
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
			music := store.Music{Type: "folder", Path: folder}
			if t := r.FormValue("type"); t != "" {
				music.Type = t
			}
			switch music.Type {
			case "folder", "song":
				if folder == "" {
					http.Error(w, "folder is required", http.StatusBadRequest)
					return
				}
			case "album":
				music = store.Music{Type: "album", Album: r.FormValue("album"), AlbumArtist: r.FormValue("album_artist")}
				if music.Album == "" {
					http.Error(w, "album is required", http.StatusBadRequest)
					return
				}
			default:
				http.Error(w, "unknown type", http.StatusBadRequest)
				return
			}
			if id == "" {
				http.Error(w, "id is required", http.StatusBadRequest)
				return
			}
			var err error
			b.Do(func() {
				err = b.Register(id, store.Card{Music: &music})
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

func writeJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
