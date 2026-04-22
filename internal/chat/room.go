package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"sync"
	"time"

	"nhooyr.io/websocket"
)

// Room is an ephemeral chat room held entirely in memory.
type Room struct {
	config  RoomConfig
	ownerID string

	mu             sync.RWMutex
	clients        map[string]*Client
	files          map[string]string // fileID -> storage path
	ownerGoneTimer *time.Timer       // non-nil during grace period
	gracePeriod    time.Duration     // default 2 minutes; override in tests

	hub    *Hub
	closed bool
}

func newRoom(cfg RoomConfig, hub *Hub) *Room {
	return &Room{
		config:      cfg,
		clients:     make(map[string]*Client),
		files:       make(map[string]string),
		hub:         hub,
		gracePeriod: 2 * time.Minute,
	}
}

func (r *Room) join(c *Client, authHash string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return false
	}
	if len(r.clients) >= r.config.MaxMembers {
		return false
	}

	// Detect owner reconnect: grace period active + auth hash matches
	ownerReturning := r.ownerGoneTimer != nil &&
		r.config.AuthKeyHash != "" &&
		authHash == r.config.AuthKeyHash

	if ownerReturning {
		r.ownerGoneTimer.Stop()
		r.ownerGoneTimer = nil
		r.ownerID = c.id
	} else if len(r.clients) == 0 {
		// First joiner becomes owner
		r.ownerID = c.id
	}

	r.clients[c.id] = c
	online := len(r.clients)

	if ownerReturning {
		evt, _ := json.Marshal(OutMessage{Type: MsgOwnerBack})
		for _, other := range r.clients {
			if other.id != c.id {
				select {
				case other.send <- evt:
				default:
				}
			}
		}
	} else {
		evt, _ := json.Marshal(OutMessage{
			Type:   MsgJoin,
			UserID: c.id,
			Online: online,
		})
		for _, other := range r.clients {
			if other.id != c.id {
				select {
				case other.send <- evt:
				default:
				}
			}
		}
	}
	return true
}

func (r *Room) leave(c *Client) {
	r.mu.Lock()

	if _, ok := r.clients[c.id]; !ok {
		r.mu.Unlock()
		return
	}
	delete(r.clients, c.id)
	c.close()

	isOwner := c.id == r.ownerID
	online := len(r.clients)

	if r.closed {
		// Already closing — finish cleanup
		r.mu.Unlock()
		return
	}

	if isOwner {
		remaining := len(r.clients) // already removed from map above
		if remaining == 0 {
			// Nobody left — destroy immediately
			r.closed = true
			filePaths := make([]string, 0, len(r.files))
			for _, p := range r.files {
				filePaths = append(filePaths, p)
			}
			r.mu.Unlock()
			r.hub.destroyRoom(r.config.ID, filePaths)
			return
		}

		// Start grace period
		deadline := time.Now().Add(r.gracePeriod)
		evt, _ := json.Marshal(OutMessage{
			Type:     MsgOwnerAway,
			Deadline: deadline.Unix(),
		})
		for _, other := range r.clients {
			select {
			case other.send <- evt:
			default:
			}
		}

		r.ownerGoneTimer = time.AfterFunc(r.gracePeriod, func() {
			r.mu.Lock()
			if r.closed || r.ownerGoneTimer == nil {
				r.mu.Unlock()
				return
			}
			r.closed = true
			closeEvt, _ := json.Marshal(OutMessage{
				Type:   MsgRoomClosed,
				Reason: "owner_timeout",
			})
			for _, other := range r.clients {
				select {
				case other.send <- closeEvt:
				default:
				}
				other.close()
			}
			r.clients = make(map[string]*Client)
			filePaths := make([]string, 0, len(r.files))
			for _, p := range r.files {
				filePaths = append(filePaths, p)
			}
			r.ownerGoneTimer = nil
			r.mu.Unlock()
			r.hub.destroyRoom(r.config.ID, filePaths)
		})
		r.mu.Unlock()
		return
	}

	// Normal member left
	evt, _ := json.Marshal(OutMessage{
		Type:   MsgLeave,
		UserID: c.id,
		Online: online,
	})
	for _, other := range r.clients {
		select {
		case other.send <- evt:
		default:
		}
	}
	r.mu.Unlock()
}

func (r *Room) broadcast(msg []byte, sender *Client) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, c := range r.clients {
		if c.id != sender.id {
			select {
			case c.send <- msg:
			default:
				log.Printf("chat: dropping message for slow client %s", c.id)
			}
		}
	}
}

func (r *Room) addFile(fileID, storagePath string) {
	r.mu.Lock()
	r.files[fileID] = storagePath
	r.mu.Unlock()
}

func (r *Room) getFilePath(fileID string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.files[fileID]
	return p, ok
}

func (r *Room) onlineCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.clients)
}

func (r *Room) isClosed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.closed
}

func (r *Room) createdAt() time.Time {
	return r.config.CreatedAt
}

// Config returns the room's configuration (read-only).
func (r *Room) Config() RoomConfig {
	return r.config
}

// OnlineCount returns current member count.
func (r *Room) OnlineCount() int {
	return r.onlineCount()
}

// AddFile registers a file in this room.
func (r *Room) AddFile(fileID, storagePath string) {
	r.addFile(fileID, storagePath)
}

// GetFilePath returns the storage path for a file.
func (r *Room) GetFilePath(fileID string) (string, bool) {
	return r.getFilePath(fileID)
}

// HandleNewConnection accepts a new WebSocket client into the room.
func (r *Room) HandleNewConnection(ctx context.Context, conn *websocket.Conn, authHash string) {
	b := make([]byte, 8)
	rand.Read(b)
	clientID := hex.EncodeToString(b)

	c := newClient(clientID, conn, r)

	if !r.join(c, authHash) {
		conn.Close(websocket.StatusPolicyViolation, "room full or closed")
		return
	}

	ctx, cancel := context.WithCancel(ctx)
	go func() {
		c.writePump(ctx)
		cancel()
	}()
	c.readPump(ctx)
	cancel()
}
