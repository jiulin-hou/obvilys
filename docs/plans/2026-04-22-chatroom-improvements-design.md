# Chat Room Improvements — Design Document

Date: 2026-04-22

## Scope

Three improvements to the existing `feature/encrypted-chatroom` implementation:

1. **Owner grace period** — 2-minute reconnect window before room destruction
2. **Online count in title bar** — live "N/max 人在线" display
3. **File size** — reuse global `max_file_size` (no code change needed)

Ownership transfer was considered and explicitly excluded.

---

## 1. Owner Grace Period

### Problem

The current design destroys the room the moment the owner's WebSocket disconnects (either immediately on close, or after the 30-second ping timeout). Mobile network switches and brief connectivity drops destroy rooms unnecessarily.

### Design

When the owner disconnects, `room.leave()` detects it is the owner and instead of destroying immediately:

1. Starts `time.AfterFunc(2*time.Minute, r.destroy)` stored as `r.ownerGoneTimer`
2. Broadcasts to remaining members:

```json
{"type": "owner_away", "deadline": <unix_timestamp>}
```

If the owner reconnects within the grace period, `room.join()` detects the reconnecting client's auth hash matches `r.config.AuthKeyHash`, cancels the timer, and broadcasts:

```json
{"type": "owner_back"}
```

If the timer fires, it broadcasts the existing close message then destroys:

```json
{"type": "room_closed", "reason": "owner_timeout"}
```

### Reconnection identification

Owner identity is determined by auth hash comparison in `room.join()`. If `cfg.AuthKeyHash != ""` and the joining client's hash matches, the client is treated as the returning owner and `r.ownerID` is updated to the new client ID.

### State added to `Room`

```go
ownerGoneTimer *time.Timer  // nil when owner is present
```

### Files changed

- `internal/chat/message.go` — add `MsgOwnerAway`, `MsgOwnerBack` constants
- `internal/chat/room.go` — grace period timer logic in `leave()` and `join()`

---

## 2. Online Count in Title Bar

### Design

The `/api/chat/{id}/info` response already includes `max_members`. The WebSocket join/leave events already carry `online` (current count).

Frontend changes:

- On page load, store `maxMembers` from the info response
- On each `join` or `leave` event, update a counter variable `onlineCount`
- Render into the `<title>` and a visible header element: `聊天室 · {onlineCount}/{maxMembers} 人在线`

No backend changes required.

### Files changed

- `web/chat.html` — add header element for online count display
- `web/js/chat.js` — track and update count on join/leave events

---

## Out of Scope

| Feature | Reason excluded |
|---------|----------------|
| Ownership transfer | Adds UI and protocol complexity with marginal benefit given grace period |
| Nicknames | Separate concern, not part of this iteration |
| File size limit (chat-specific) | Global `max_file_size` is sufficient; avoid config proliferation |
| Typing indicators | Not aligned with zero-knowledge design |
| Message history | Intentionally ephemeral |
