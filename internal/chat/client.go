package chat

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"nhooyr.io/websocket"
)

const (
	pingInterval = 15 * time.Second
	pongTimeout  = 30 * time.Second
	writeTimeout = 10 * time.Second
)

// Client wraps a single WebSocket connection.
type Client struct {
	id   string
	conn *websocket.Conn
	room *Room
	send chan []byte
	once sync.Once
}

func newClient(id string, conn *websocket.Conn, room *Room) *Client {
	return &Client{
		id:   id,
		conn: conn,
		room: room,
		send: make(chan []byte, 64),
	}
}

// readPump reads messages from the WebSocket and forwards to room.
func (c *Client) readPump(ctx context.Context) {
	defer func() {
		c.room.leave(c)
	}()

	// Limit incoming messages to 64KB (text messages are small; files go via HTTP upload)
	c.conn.SetReadLimit(64 * 1024)

	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}

		var msg InMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		switch msg.Type {
		case MsgText, MsgFile:
			out := OutMessage{
				Type:          msg.Type,
				Data:          msg.Data,
				FileID:        msg.FileID,
				EncryptedMeta: msg.EncryptedMeta,
				From:          c.id,
				Timestamp:     time.Now().Unix(),
			}
			payload, _ := json.Marshal(out)
			c.room.broadcast(payload, c)
		}
	}
}

// writePump sends messages from the send channel to the WebSocket.
func (c *Client) writePump(ctx context.Context) {
	pingTicker := time.NewTicker(pingInterval)
	defer func() {
		pingTicker.Stop()
		c.conn.CloseNow()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			if !ok {
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Write(writeCtx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-pingTicker.C:
			pingCtx, cancel := context.WithTimeout(ctx, pongTimeout)
			err := c.conn.Ping(pingCtx)
			cancel()
			if err != nil {
				log.Printf("chat: client %s ping failed: %v", c.id, err)
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (c *Client) close() {
	c.once.Do(func() {
		close(c.send)
	})
}
