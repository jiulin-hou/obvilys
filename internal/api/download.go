package api

import (
	"database/sql"
	"io"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	f, err := s.db.Get(id)
	if err == sql.ErrNoRows {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if time.Now().UTC().After(f.ExpiresAt) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	if f.AuthKeyHash != "" {
		tok := r.Header.Get("X-Download-Token")
		if !s.tokens.Consume(tok, id) {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
	}

	ok, err := s.db.IncrementDownload(id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "download limit reached", http.StatusGone)
		return
	}

	rc, err := s.storage.Open(f.StoragePath)
	if err != nil {
		http.Error(w, "file not found on storage", http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	io.Copy(w, rc)
}
