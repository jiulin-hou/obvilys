package chat

import (
	"testing"
	"time"
)

// mockClient creates a client with a buffered send channel and no real WebSocket.
func mockClient(id string, room *Room) *Client {
	return &Client{
		id:   id,
		room: room,
		send: make(chan []byte, 16),
	}
}

func TestGracePeriodStartsOnOwnerLeave(t *testing.T) {
	h := &Hub{
		rooms: make(map[string]*Room),
		codes: make(map[string]string),
	}
	room := newRoom(RoomConfig{
		ID:         "r1",
		Code:       "000001",
		MaxMembers: 5,
	}, h)
	room.gracePeriod = 200 * time.Millisecond // short for testing
	h.rooms["r1"] = room

	owner := mockClient("owner", room)
	member := mockClient("member", room)

	room.join(owner, "")
	room.join(member, "")

	// Owner leaves — should NOT destroy room immediately
	room.leave(owner)

	if room.isClosed() {
		t.Fatal("room should not be closed immediately after owner leaves")
	}
	if room.ownerGoneTimer == nil {
		t.Fatal("ownerGoneTimer should be set after owner leaves")
	}

	// Drain member's send channel and verify owner_away was broadcast
	select {
	case msg := <-member.send:
		if string(msg) == "" {
			t.Fatal("expected owner_away message, got empty")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected owner_away message in member's send channel")
	}
}

func TestGracePeriodDestroysRoom(t *testing.T) {
	h := &Hub{
		rooms: make(map[string]*Room),
		codes: make(map[string]string),
	}
	room := newRoom(RoomConfig{
		ID:         "r2",
		Code:       "000002",
		MaxMembers: 5,
	}, h)
	room.gracePeriod = 100 * time.Millisecond
	h.rooms["r2"] = room
	h.codes["000002"] = "r2"

	owner := mockClient("owner", room)
	member := mockClient("member", room)
	room.join(owner, "")
	room.join(member, "")
	room.leave(owner)

	// Wait for grace period to expire
	time.Sleep(300 * time.Millisecond)

	if !room.isClosed() {
		t.Fatal("room should be destroyed after grace period")
	}
	if h.GetRoom("r2") != nil {
		t.Fatal("hub should no longer hold the room after grace period")
	}
}

func TestOwnerReconnectCancelsTimer(t *testing.T) {
	h := &Hub{
		rooms: make(map[string]*Room),
		codes: make(map[string]string),
	}
	room := newRoom(RoomConfig{
		ID:          "r3",
		Code:        "000003",
		MaxMembers:  5,
		AuthKeyHash: "testhash",
	}, h)
	room.gracePeriod = 500 * time.Millisecond
	h.rooms["r3"] = room
	h.codes["000003"] = "r3"

	owner := mockClient("owner", room)
	member := mockClient("member", room)
	room.join(owner, "testhash")
	room.join(member, "")
	room.leave(owner)

	if room.ownerGoneTimer == nil {
		t.Fatal("expected grace period timer to be running")
	}

	// Owner reconnects with correct auth hash
	newOwner := mockClient("owner2", room)
	ok := room.join(newOwner, "testhash")
	if !ok {
		t.Fatal("owner reconnect should succeed")
	}
	if room.ownerGoneTimer != nil {
		t.Fatal("ownerGoneTimer should be nil after owner reconnects")
	}
	if room.isClosed() {
		t.Fatal("room should not be closed after owner reconnects")
	}

	// Verify grace period no longer fires
	time.Sleep(700 * time.Millisecond)
	if room.isClosed() {
		t.Fatal("room should still be alive after cancelled grace period")
	}
}
