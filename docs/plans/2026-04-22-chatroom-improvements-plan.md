# Chat Room Improvements Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add a 2-minute owner grace period before room destruction, and show live N/max online count in the chat header.

**Architecture:** Grace period uses `time.AfterFunc` stored on `Room`; owner reconnect is detected in `room.join()` by matching the auth hash. Frontend handles two new message types (`owner_away`, `owner_back`) to show/hide a countdown banner. Online count display is a pure frontend change — `max_members` is already returned by `/api/chat/{id}/info`.

**Tech Stack:** Go stdlib `time`, existing `nhooyr.io/websocket`, vanilla JS

**Branch:** `feature/encrypted-chatroom` — all changes go on this branch.

---

### Task 1: New message types in `message.go`

**Files:**
- Modify: `internal/chat/message.go`

**Step 1: Add constants and `Deadline` field**

In `internal/chat/message.go`, add after `MsgRoomClosed`:

```go
MsgOwnerAway  MsgType = "owner_away"
MsgOwnerBack  MsgType = "owner_back"
```

Add `Deadline int64` field to `OutMessage` (after `Reason`):

```go
Deadline int64 `json:"deadline,omitempty"`
```

**Step 2: Build check**

```bash
go build ./...
```

Expected: no errors.

**Step 3: Commit**

```bash
git add internal/chat/message.go
git commit -m "feat(chat): add owner_away and owner_back message types"
```

---

### Task 2: Grace period timer in `room.go` (TDD)

**Files:**
- Modify: `internal/chat/room.go`
- Create: `internal/chat/room_test.go`

**Step 1: Write failing tests** (`internal/chat/room_test.go`)

```go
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
```

**Step 2: Run tests to verify they fail**

```bash
cd /home/jeffding/zhu/Obvilys && git checkout feature/encrypted-chatroom
go test ./internal/chat/... -v -run "TestGracePeriod|TestOwnerReconnect"
```

Expected: compile error — `gracePeriod` field undefined, `join()` wrong signature.

**Step 3: Implement grace period logic in `room.go`**

**3a.** Add `gracePeriod` and `ownerGoneTimer` fields to `Room` struct:

```go
type Room struct {
	config  RoomConfig
	ownerID string

	mu             sync.RWMutex
	clients        map[string]*Client
	files          map[string]string
	ownerGoneTimer *time.Timer   // non-nil during grace period
	gracePeriod    time.Duration // default 2 minutes; override in tests

	hub    *Hub
	closed bool
}
```

**3b.** Set default `gracePeriod` in `newRoom`:

```go
func newRoom(cfg RoomConfig, hub *Hub) *Room {
	return &Room{
		config:      cfg,
		clients:     make(map[string]*Client),
		files:       make(map[string]string),
		hub:         hub,
		gracePeriod: 2 * time.Minute,
	}
}
```

**3c.** Change `join()` signature to accept auth hash and add reconnect detection. Replace the existing `join` function:

```go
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
```

**3d.** Replace the owner-left branch in `leave()`. Find the block:

```go
if isOwner || r.closed {
    // Owner left — close room
    r.closed = true
    // Notify remaining clients
    evt, _ := json.Marshal(OutMessage{
        Type:   MsgRoomClosed,
        Reason: "owner_left",
    })
    for _, other := range r.clients {
        select {
        case other.send <- evt:
        default:
        }
        other.close()
    }
    r.clients = make(map[string]*Client)
    filePaths := make([]string, 0, len(r.files))
    for _, p := range r.files {
        filePaths = append(filePaths, p)
    }
    r.mu.Unlock()

    // Cleanup temp files and remove room from hub
    r.hub.destroyRoom(r.config.ID, filePaths)
    return
}
```

Replace with:

```go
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
```

**3e.** Update `HandleNewConnection` to pass auth hash to `join()`:

```go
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
```

**3f.** Update the call site in `internal/api/chat.go` — `handleChatWS` passes the auth hash:

```go
// In handleChatWS, replace:
room.HandleNewConnection(r.Context(), conn)
// With:
room.HandleNewConnection(r.Context(), conn, r.URL.Query().Get("auth"))
```

**Step 4: Run all tests**

```bash
go test ./internal/chat/... -v
go test ./... 
```

Expected: all PASS.

**Step 5: Commit**

```bash
git add internal/chat/room.go internal/chat/room_test.go internal/api/chat.go
git commit -m "feat(chat): 2-minute owner grace period with reconnect detection"
```

---

### Task 3: Frontend — handle `owner_away` and `owner_back`

**Files:**
- Modify: `web/chat.html`
- Modify: `web/js/chat.js`

**Step 1: Add banner element to `chat.html`**

Inside `<div class="chat-container" id="stateChat">`, after `<div class="chat-header">...</div>`, add:

```html
<div class="chat-owner-away" id="ownerAwayBanner" style="display:none">
  房主已断线，<span id="ownerAwayCountdown"></span> 秒后关闭聊天室
</div>
```

**Step 2: Handle new message types in `chat.js`**

After the existing `case 'room_closed':` block, add two new cases:

```js
case 'owner_away': {
  const banner = document.getElementById('ownerAwayBanner');
  const countdownEl = document.getElementById('ownerAwayCountdown');
  banner.style.display = '';
  const deadline = msg.deadline * 1000; // convert to ms
  const tick = () => {
    const secs = Math.max(0, Math.round((deadline - Date.now()) / 1000));
    countdownEl.textContent = secs;
    if (secs > 0) setTimeout(tick, 1000);
  };
  tick();
  break;
}
case 'owner_back':
  document.getElementById('ownerAwayBanner').style.display = 'none';
  addSystemMsg('房主已重新连接');
  break;
```

Also update the `room_closed` case to handle the new reason:

```js
case 'room_closed':
  addSystemMsg('聊天室已关闭: ' + (
    msg.reason === 'owner_left'    ? '房主已离开' :
    msg.reason === 'owner_timeout' ? '房主未能重新连接' :
    '房间已被关闭'
  ));
  ws.close();
  break;
```

**Step 3: Add banner CSS** (`web/css/chat.css`)

Append at the end of the file:

```css
.chat-owner-away {
  background: var(--warning, #f59e0b);
  color: #fff;
  text-align: center;
  padding: 0.4rem 1rem;
  font-size: 0.85rem;
}
```

**Step 4: Build check**

```bash
go build ./...
```

Expected: no errors (frontend files are embedded, no compile step needed).

**Step 5: Commit**

```bash
git add web/chat.html web/js/chat.js web/css/chat.css
git commit -m "feat(chat): show owner_away countdown banner and owner_back recovery"
```

---

### Task 4: Frontend — N/max online count in title bar

**Files:**
- Modify: `web/js/chat.js`

**Step 1: Store `maxMembers` and update `updateOnline`**

Find the line:

```js
const onlineCountEl = document.getElementById('onlineCount');
```

Add after it:

```js
const maxMembers = roomInfo.max_members;
```

Find the `updateOnline` function:

```js
function updateOnline(n) {
  onlineCountEl.textContent = n + ' 人在线';
}
```

Replace with:

```js
function updateOnline(n) {
  onlineCountEl.textContent = n + '/' + maxMembers + ' 人在线';
}
```

**Step 2: Build check**

```bash
go build ./...
```

Expected: no errors.

**Step 3: Commit**

```bash
git add web/js/chat.js
git commit -m "feat(chat): show N/max online count in chat header"
```

---

## Summary of Changes

| File | Change |
|------|--------|
| `internal/chat/message.go` | Add `MsgOwnerAway`, `MsgOwnerBack`; add `Deadline` field |
| `internal/chat/room.go` | `gracePeriod` field; timer in `leave()`; reconnect in `join()`; `HandleNewConnection` takes auth hash |
| `internal/chat/room_test.go` | New — 3 TDD tests for grace period behaviour |
| `internal/api/chat.go` | Pass auth hash to `HandleNewConnection` |
| `web/chat.html` | Add `ownerAwayBanner` element |
| `web/js/chat.js` | Handle `owner_away`/`owner_back`; show N/max count |
| `web/css/chat.css` | Style for owner-away banner |
