package api

import (
	"crypto/subtle"
	"database/sql"
	"io"
	"net/http"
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

	// Check password protection — require auth_key_hash as query param
	if f.AuthKeyHash != "" {
		provided := r.URL.Query().Get("auth")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(f.AuthKeyHash)) != 1 {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
	}

	// Increment download count (atomic check)
	ok, err := s.db.IncrementDownload(id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "download limit reached", http.StatusGone)
		return
	}

	// Stream file
	rc, err := s.storage.Open(f.StoragePath)
	if err != nil {
		http.Error(w, "file not found on storage", http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, rc)
}
