package chat

import "time"

// MsgType identifies the kind of WebSocket message.
type MsgType string

const (
	MsgText       MsgType = "text"
	MsgFile       MsgType = "file"
	MsgJoin       MsgType = "join"
	MsgLeave      MsgType = "leave"
	MsgRoomClosed MsgType = "room_closed"
	MsgOwnerAway  MsgType = "owner_away"
	MsgOwnerBack  MsgType = "owner_back"
)

// InMessage is what the client sends over WebSocket.
type InMessage struct {
	Type          MsgType `json:"type"`
	Data          string  `json:"data,omitempty"`
	FileID        string  `json:"file_id,omitempty"`
	EncryptedMeta string  `json:"encrypted_meta,omitempty"`
}

// OutMessage is what the server broadcasts to clients.
type OutMessage struct {
	Type          MsgType `json:"type"`
	Data          string  `json:"data,omitempty"`
	FileID        string  `json:"file_id,omitempty"`
	EncryptedMeta string  `json:"encrypted_meta,omitempty"`
	From          string  `json:"from,omitempty"`
	UserID        string  `json:"user_id,omitempty"`
	Online        int     `json:"online,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	Deadline      int64   `json:"deadline,omitempty"`
	Timestamp     int64   `json:"ts,omitempty"`
}

// RoomConfig holds creation-time parameters.
type RoomConfig struct {
	ID           string
	Code         string // 6-digit join code
	MaxMembers   int
	AuthKeyHash  string // optional password hash
	PasswordSalt string
	CreatedAt    time.Time
}
