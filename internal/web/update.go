package web

import (
	"errors"
	"log"
	"net/http"

	"github.com/Jonny1797/PhonieGo/internal/update"
)

// registerUpdate adds the requests about the box's software.
func registerUpdate(mux *http.ServeMux, software *update.Manager) {
	checker := software.Checker()
	// check asks for the latest release. It runs beside the box, so that
	// cards, buttons and playback never wait for it.
	mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if !checker.Available {
			writeError(w, http.StatusConflict, "update_unavailable", 0)
			return
		}
		writeJSON(w, checker.Check(r.Context()), nil)
	})
	mux.HandleFunc("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) {
		updateError(w, software.Install(r.FormValue("version")))
	})
	mux.HandleFunc("POST /api/update/rollback", func(w http.ResponseWriter, r *http.Request) {
		updateError(w, software.Rollback())
	})
	mux.HandleFunc("POST /api/update/dismiss", func(w http.ResponseWriter, r *http.Request) {
		updateError(w, software.Dismiss())
	})
}

// updateError answers a request about the software that ended with err.
func updateError(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
	case errors.Is(err, update.ErrUnavailable):
		writeError(w, http.StatusConflict, "update_unavailable", 0)
	case errors.Is(err, update.ErrRunning):
		writeError(w, http.StatusConflict, "update_running", 0)
	case errors.Is(err, update.ErrUploading):
		writeError(w, http.StatusConflict, "upload_running", 0)
	case errors.Is(err, update.ErrInvalidVersion):
		writeError(w, http.StatusBadRequest, "invalid_version", 0)
	case errors.Is(err, update.ErrNoPrevious):
		writeError(w, http.StatusConflict, "no_previous_version", 0)
	default:
		log.Printf("update: %v", err)
		writeError(w, http.StatusInternalServerError, "failed", 0)
	}
}
