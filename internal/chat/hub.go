package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"sync"
	"time"

	"github.com/jeffding/obvilys/internal/storage"
)

const maxRoomAge = 24 * time.Hour

// Hub manages all active chat rooms.
type Hub struct {
	mu      sync.RWMutex
	rooms   map[string]*Room  // by room ID
	codes   map[string]string // code -> room ID
	storage storage.Storage
}

func NewHub(store storage.Storage) *Hub {
	return &Hub{
		rooms:   make(map[string]*Room),
		codes:   make(map[string]string),
		storage: store,
	}
}

// CreateRoom allocates a new room and returns its config.
func (h *Hub) CreateRoom(maxMembers int, authKeyHash, passwordSalt string) RoomConfig {
	id := generateRoomID()

	cfg := RoomConfig{
		MaxMembers:   maxMembers,
		AuthKeyHash:  authKeyHash,
		PasswordSalt: passwordSalt,
		CreatedAt:    time.Now().UTC(),
	}

	room := newRoom(cfg, h)

	// Generate code and insert atomically under write lock to avoid TOCTOU race
	h.mu.Lock()
	code := h.generateCodeLocked()
	cfg.ID = id
	cfg.Code = code
	room.config = cfg
	h.rooms[id] = room
	h.codes[code] = id
	h.mu.Unlock()

	log.Printf("chat: room %s created (max: %d)", id, maxMembers)
	return cfg
}

// GetRoom returns a room by ID.
func (h *Hub) GetRoom(id string) *Room {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rooms[id]
}

// GetRoomByCode returns a room by its 6-digit join code.
func (h *Hub) GetRoomByCode(code string) *Room {
	h.mu.RLock()
	id, ok := h.codes[code]
	if !ok {
		h.mu.RUnlock()
		return nil
	}
	r := h.rooms[id]
	h.mu.RUnlock()
	return r
}

// destroyRoom removes a room and cleans up its temp files.
func (h *Hub) destroyRoom(id string, filePaths []string) {
	h.mu.Lock()
	room, ok := h.rooms[id]
	if ok {
		delete(h.codes, room.config.Code)
		delete(h.rooms, id)
	}
	h.mu.Unlock()

	for _, p := range filePaths {
		if err := h.storage.Delete(p); err != nil {
			log.Printf("chat: failed to delete temp file %s: %v", p, err)
		}
	}

	log.Printf("chat: room %s destroyed, cleaned %d files", id, len(filePaths))
}

// StartSweep runs a periodic goroutine that destroys empty or expired rooms.
func (h *Hub) StartSweep(ctx context.Context, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.sweep()
			}
		}
	}()
}

func (h *Hub) sweep() {
	h.mu.RLock()
	var stale []string
	for id, r := range h.rooms {
		if r.onlineCount() == 0 || time.Since(r.createdAt()) > maxRoomAge {
			stale = append(stale, id)
		}
	}
	h.mu.RUnlock()

	for _, id := range stale {
		h.mu.Lock()
		r, ok := h.rooms[id]
		if ok && (r.onlineCount() == 0 || time.Since(r.createdAt()) > maxRoomAge) {
			r.mu.Lock()
			r.closed = true
			if r.ownerGoneTimer != nil {
				r.ownerGoneTimer.Stop()
				r.ownerGoneTimer = nil
			}
			filePaths := make([]string, 0, len(r.files))
			for _, p := range r.files {
				filePaths = append(filePaths, p)
			}
			// Notify remaining clients if room expired with people still in it
			if len(r.clients) > 0 {
				evt, _ := json.Marshal(OutMessage{
					Type:   MsgRoomClosed,
					Reason: "expired",
				})
				for _, c := range r.clients {
					select {
					case c.send <- evt:
					default:
					}
					c.close()
				}
				r.clients = make(map[string]*Client)
			}
			r.mu.Unlock()

			delete(h.codes, r.config.Code)
			delete(h.rooms, id)
			h.mu.Unlock()

			for _, p := range filePaths {
				if err := h.storage.Delete(p); err != nil {
					log.Printf("chat: sweep failed to delete %s: %v", p, err)
				}
			}
			log.Printf("chat: sweep destroyed room %s", id)
		} else {
			h.mu.Unlock()
		}
	}
}

func generateRoomID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// generateCodeLocked must be called with h.mu held for writing.
func (h *Hub) generateCodeLocked() string {
	for i := 0; i < 1000; i++ {
		n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
		code := fmt.Sprintf("%06d", n.Int64())
		if _, exists := h.codes[code]; !exists {
			return code
		}
	}
	// Fallback: use hex to guarantee uniqueness
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}
