package webui

import (
	"encoding/json"
	"net/http"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/originals"
)

// maxTrashItems keeps one request short. The page sends several.
const maxTrashItems = 50

// withOriginals calls fn with a finder that uses the saved minimum quality.
func (s *Server) withOriginals(w http.ResponseWriter, r *http.Request, fn func(f *originals.Finder)) {
	if s.cfg.OnCheckCopy == nil || s.cfg.OnGetConfig == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("the list of originals is unavailable"))
		return
	}
	cfg, err := s.cfg.OnGetConfig()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.withStore(w, r, func(store database.Store) {
		fn(originals.New(store, cfg.MinVMAF, cfg.UsePartialHash, s.cfg.OnCheckCopy))
	})
}

func (s *Server) handleOriginals(w http.ResponseWriter, r *http.Request) {
	s.withOriginals(w, r, func(f *originals.Finder) {
		list, err := f.List(r.Context())
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
}

// handleOriginalsTrash takes IDs from the list, never paths, so that a request
// cannot name any other file.
func (s *Server) handleOriginalsTrash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, i18n.T("POST required"))
		return
	}
	var body struct {
		IDs     []string `json:"ids"`
		Replace bool     `json:"replace"` // also move the copies to the places of the originals
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, i18n.T("invalid JSON"))
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > maxTrashItems {
		writeJSONError(w, http.StatusBadRequest, i18n.T("send between 1 and %d originals at a time", maxTrashItems))
		return
	}
	s.withOriginals(w, r, func(f *originals.Finder) {
		s.trashMu.Lock()
		defer s.trashMu.Unlock()
		action, done := f.Trash, "Original sent to the Recycle Bin"
		if body.Replace {
			action, done = f.Replace, "Original replaced with its converted file"
		}
		results, err := action(r.Context(), body.IDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if s.cfg.Logger != nil {
			for _, res := range results {
				if res.Reason == "" {
					s.cfg.Logger.Infof("%s (asked by %s): %s %s", done, clientIP(r), res.Path, res.Detail)
				} else {
					s.cfg.Logger.Warnf("Original not moved (%s %s): %s", res.Reason, res.Detail, res.Path)
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": results})
	})
}
