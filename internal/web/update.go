package web

import (
	"net/http"

	"github.com/Jonny1797/PhonieGo/internal/update"
)

// registerUpdate adds the requests about the box's software.
func registerUpdate(mux *http.ServeMux, checker *update.Checker) {
	// check asks for the latest release. It runs beside the box, so that
	// cards, buttons and playback never wait for it.
	mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if !checker.Available {
			writeError(w, http.StatusConflict, "update_unavailable", 0)
			return
		}
		writeJSON(w, checker.Check(r.Context()), nil)
	})
}
