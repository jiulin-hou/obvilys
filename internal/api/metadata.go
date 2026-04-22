package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

func (s *Server) handleGetMeta(w http.ResponseWriter, r *http.Request) {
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

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":             f.ID,
		"size":           f.Size,
		"chunk_size":     f.ChunkSize,
		"expires_at":     f.ExpiresAt,
		"max_downloads":  f.MaxDownloads,
		"download_count": f.DownloadCount,
		"has_password":   f.AuthKeyHash != "",
		"password_salt":  f.PasswordSalt,
		"encrypted_meta": string(f.EncryptedMeta),
	})
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	ip := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = fwd
	}
	if !s.limiter.Allow(ip) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	id := r.PathValue("id")
	var req struct {
		AuthKeyHash string `json:"auth_key_hash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	ok, err := s.db.VerifyAuth(id, req.AuthKeyHash)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !ok {
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}

	tok := s.tokens.Issue(id)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"token":      tok,
		"expires_in": 60,
	})
}
