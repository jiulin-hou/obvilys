package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jeffding/obvilys/internal/model"
)

func generateID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	ip := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = fwd
	}
	if !s.uploadLimiter.Allow(ip) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	// Enforce max file size
	maxSize := s.cfg.MaxFileSizeBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+4096) // +4096 for multipart overhead

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "file too large or invalid request", http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Parse parameters
	encryptedMeta := r.FormValue("encrypted_meta")
	chunkSize, _ := strconv.Atoi(r.FormValue("chunk_size"))
	if chunkSize == 0 {
		chunkSize = 65536
	}

	expiryStr := r.FormValue("expiry")
	expiry := s.cfg.DefaultExpiryDuration()
	if expiryStr != "" {
		if d, err := time.ParseDuration(expiryStr); err == nil {
			if d > s.cfg.MaxExpiryDuration() {
				d = s.cfg.MaxExpiryDuration()
			}
			expiry = d
		}
	}

	maxDownloads, _ := strconv.Atoi(r.FormValue("max_downloads"))
	authKeyHash := r.FormValue("auth_key_hash")
	passwordSalt := r.FormValue("password_salt")

	// Generate ID and save file
	id := generateID()
	path, size, err := s.storage.Save(id, file)
	if err != nil {
		http.Error(w, "failed to save file", http.StatusInternalServerError)
		return
	}

	now := time.Now().UTC()
	f := &model.File{
		ID:            id,
		EncryptedMeta: []byte(encryptedMeta),
		Size:          size,
		ChunkSize:     chunkSize,
		CreatedAt:     now,
		ExpiresAt:     now.Add(expiry),
		MaxDownloads:  maxDownloads,
		DownloadCount: 0,
		AuthKeyHash:   authKeyHash,
		PasswordSalt:  passwordSalt,
		StoragePath:   path,
	}

	if err := s.db.Create(f); err != nil {
		s.storage.Delete(path)
		http.Error(w, "failed to save metadata", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"id":  id,
		"url": fmt.Sprintf("%s/d/%s", s.cfg.Server.BaseURL, id),
	})
}
