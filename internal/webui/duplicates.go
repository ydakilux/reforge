package webui

import (
	"encoding/json"
	"net/http"

	"github.com/ydakilux/reforge/internal/originals"
)

func (s *Server) handleDuplicates(w http.ResponseWriter, r *http.Request) {
	s.withOriginals(w, r, func(f *originals.Finder) {
		list, err := f.Duplicates(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
}

// handleDuplicatesTrash takes IDs from the list, like handleOriginalsTrash. The
// progress of the comparison is at the same address as that of a copy.
func (s *Server) handleDuplicatesTrash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > maxTrashItems {
		writeJSONError(w, http.StatusBadRequest, mismatch("number of duplicates"))
		return
	}
	s.withOriginals(w, r, func(f *originals.Finder) {
		s.trashMu.Lock()
		defer s.trashMu.Unlock()
		f.OnProgress = func(p originals.Progress) { s.copying.Store(&p) }
		defer s.copying.Store(nil)
		results, err := f.TrashDuplicates(r.Context(), body.IDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		if s.cfg.Logger != nil {
			for _, res := range results {
				if res.Reason == "" {
					s.cfg.Logger.Infof("Duplicate sent to the Recycle Bin (asked by %s): %s", clientIP(r), res.Path)
				} else {
					s.cfg.Logger.Warnf("Duplicate not moved (%s %s): %s", res.Reason, res.Detail, res.Path)
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": results})
	})
}
