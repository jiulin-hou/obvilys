package api

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// requireAdmin returns a middleware that enforces Bearer token auth.
// Wrong or missing token returns 404 to avoid leaking endpoint existence.
func requireAdmin(token string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				http.NotFound(w, r)
				return
			}
			next(w, r)
		}
	}
}

type fileInfo struct {
	ID            string    `json:"id"`
	Size          int64     `json:"size"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	DownloadCount int       `json:"download_count"`
	MaxDownloads  int       `json:"max_downloads"`
	HasPassword   bool      `json:"has_password"`
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.db.List()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	result := make([]fileInfo, len(files))
	for i, f := range files {
		result[i] = fileInfo{
			ID:            f.ID,
			Size:          f.Size,
			CreatedAt:     f.CreatedAt,
			ExpiresAt:     f.ExpiresAt,
			DownloadCount: f.DownloadCount,
			MaxDownloads:  f.MaxDownloads,
			HasPassword:   f.AuthKeyHash != "",
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	f, err := s.db.Get(id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if err := s.storage.Delete(f.StoragePath); err != nil {
		log.Printf("admin: failed to delete storage file %s: %v", f.StoragePath, err)
	}

	if err := s.db.Delete(id); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
