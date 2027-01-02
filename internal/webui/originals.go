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
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	cfg, err := s.cfg.OnGetConfig()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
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
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		writeJSON(w, http.StatusOK, list)
	})
}

// handleOriginalsProgress tells how far the copy to another drive is. The ID is
// empty when there is none.
func (s *Server) handleOriginalsProgress(w http.ResponseWriter, _ *http.Request) {
	var p originals.Progress
	if now := s.copying.Load(); now != nil {
		p = *now
	}
	writeJSON(w, http.StatusOK, p)
}

// handleOriginalsTrash takes IDs from the list, never paths, so that a request
// cannot name any other file.
func (s *Server) handleOriginalsTrash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var body struct {
		IDs     []string `json:"ids"`
		Replace bool     `json:"replace"` // also move the copies to the places of the originals
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > maxTrashItems {
		writeJSONError(w, http.StatusBadRequest, mismatch("number of originals"))
		return
	}
	s.withOriginals(w, r, func(f *originals.Finder) {
		s.trashMu.Lock()
		defer s.trashMu.Unlock()
		f.OnProgress = func(p originals.Progress) { s.copying.Store(&p) }
		defer s.copying.Store(nil)
		action, done := f.Trash, "Original sent to the Recycle Bin"
		if body.Replace {
			action, done = f.Replace, "Original replaced with its converted file"
		}
		results, err := action(r.Context(), body.IDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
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
