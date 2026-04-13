package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"

	"nhooyr.io/websocket"
)

// POST /api/chat/create
func (s *Server) handleChatCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MaxMembers   int    `json:"max_members"`
		AuthKeyHash  string `json:"auth_key_hash"`
		PasswordSalt string `json:"password_salt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	if req.MaxMembers < 2 {
		req.MaxMembers = 2
	}
	if req.MaxMembers > 50 {
		req.MaxMembers = 50
	}

	cfg := s.hub.CreateRoom(req.MaxMembers, req.AuthKeyHash, req.PasswordSalt)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"id":   cfg.ID,
		"code": cfg.Code,
		"url":  s.cfg.Server.BaseURL + "/c/" + cfg.ID,
	})
}

// GET /api/chat/{id}/info
func (s *Server) handleChatInfo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	room := s.hub.GetRoom(id)
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":            room.Config().ID,
		"code":          room.Config().Code,
		"max_members":   room.Config().MaxMembers,
		"online":        room.OnlineCount(),
		"has_password":  room.Config().AuthKeyHash != "",
		"password_salt": room.Config().PasswordSalt,
	})
}

// GET /ws/chat/{id}
func (s *Server) handleChatWS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	room := s.hub.GetRoom(id)
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}

	// Verify auth if room has password
	if room.Config().AuthKeyHash != "" {
		auth := r.URL.Query().Get("auth")
		if subtle.ConstantTimeCompare([]byte(auth), []byte(room.Config().AuthKeyHash)) != 1 {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // allow any origin for dev
	})
	if err != nil {
		return
	}

	room.HandleNewConnection(r.Context(), conn)
}

// POST /api/chat/{id}/upload
func (s *Server) handleChatUpload(w http.ResponseWriter, r *http.Request) {
	roomID := r.PathValue("id")
	room := s.hub.GetRoom(roomID)
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}

	maxSize := s.cfg.MaxFileSizeBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+4096)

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

	// Generate file ID and save to temp storage
	fileID := generateChatFileID()
	path, _, err := s.storage.Save("chat-"+roomID+"-"+fileID, file)
	if err != nil {
		http.Error(w, "failed to save file", http.StatusInternalServerError)
		return
	}

	room.AddFile(fileID, path)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"file_id": fileID,
	})
}

// GET /api/chat/{id}/file/{fid}
func (s *Server) handleChatFileDownload(w http.ResponseWriter, r *http.Request) {
	roomID := r.PathValue("id")
	fileID := r.PathValue("fid")

	room := s.hub.GetRoom(roomID)
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}

	path, ok := room.GetFilePath(fileID)
	if !ok {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}

	rc, err := s.storage.Open(path)
	if err != nil {
		http.Error(w, "file read error", http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, rc)
}

// GET /api/chat/code/{code}
func (s *Server) handleChatCodeLookup(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	room := s.hub.GetRoomByCode(code)
	if room == nil {
		http.Error(w, "room not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":            room.Config().ID,
		"has_password":  room.Config().AuthKeyHash != "",
		"password_salt": room.Config().PasswordSalt,
	})
}

func generateChatFileID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
