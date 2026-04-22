# Upload Rate Limiting + Admin API Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add per-IP upload rate limiting to prevent disk abuse, fix a `parseDuration` bug that silently ignores the `"s"` time unit, and add a minimal admin API (list + delete files) protected by a static Bearer token.

**Architecture:** Upload rate limiting reuses the existing `internal/ratelimit.Limiter` with a second instance on `Server`. Admin routes are conditionally registered in `NewServer` only when `cfg.Admin.Token != ""`; a `requireAdmin` middleware enforces the token. Two new DB methods (`List`, `Delete`) support the admin handlers. No new dependencies.

**Tech Stack:** Go 1.25, `golang.org/x/time/rate` (already in go.mod), SQLite via modernc.org/sqlite

---

### Task 1: Fix `parseDuration` — add `"s"` unit + add config tests

**Files:**
- Modify: `config/config.go`
- Create: `config/config_test.go`

**Step 1: Write failing test** (`config/config_test.go`)

```go
package config

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	def := 99 * time.Second
	cases := []struct {
		input string
		want  time.Duration
	}{
		{"30s", 30 * time.Second},
		{"5m", 5 * time.Minute},
		{"2h", 2 * time.Hour},
		{"1d", 24 * time.Hour},
		{"", def},
		{"bad", def},
	}
	for _, c := range cases {
		got := parseDuration(c.input, def)
		if got != c.want {
			t.Errorf("parseDuration(%q) = %v, want %v", c.input, got, c.want)
		}
	}
}
```

**Step 2: Run test to verify it fails**

```bash
cd /home/jeffding/zhu/Obvilys && go test ./config/... -v -run TestParseDuration
```

Expected: `FAIL` — `parseDuration("30s")` returns `99s` (default) instead of `30s`.

**Step 3: Fix `parseDuration` in `config/config.go`**

In the `switch unit` block, add `"s"` before `"m"`:

```go
switch unit {
case "s":
    return time.Duration(num) * time.Second
case "m":
    return time.Duration(num) * time.Minute
case "h":
    return time.Duration(num) * time.Hour
case "d":
    return time.Duration(num) * 24 * time.Hour
default:
    return defaultVal
}
```

**Step 4: Run test to verify it passes**

```bash
go test ./config/... -v
```

Expected: `PASS`

**Step 5: Commit**

```bash
git add config/config.go config/config_test.go
git commit -m "fix: parseDuration now recognises 's' unit; add config tests"
```

---

### Task 2: Add `AdminConfig` to config + update example.toml

**Files:**
- Modify: `config/config.go`
- Modify: `obvilys.example.toml`

**Step 1: Add `AdminConfig` struct to `config/config.go`**

Add after `CleanupConfig`:

```go
type AdminConfig struct {
	Token string `toml:"token"`
}
```

Add field to `Config` struct (after `Cleanup`):

```go
Admin AdminConfig `toml:"admin"`
```

No default value needed — empty string means disabled.

**Step 2: Add `[admin]` section to `obvilys.example.toml`**

Append at the end of the file:

```toml
[admin]
# token = "change-me"   # uncomment and set to enable admin API
                         # GET /api/admin/files  DELETE /api/admin/files/{id}
```

**Step 3: Build check**

```bash
go build ./...
```

Expected: no errors.

**Step 4: Commit**

```bash
git add config/config.go obvilys.example.toml
git commit -m "feat: add AdminConfig struct; document admin token in example.toml"
```

---

### Task 3: DB — add `List()` and `Delete()` methods (TDD)

**Files:**
- Modify: `internal/db/sqlite.go`
- Modify: `internal/db/sqlite_test.go`

**Step 1: Write failing tests** — append to `internal/db/sqlite_test.go`

```go
func TestList(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	now := time.Now().UTC()
	store.Create(&model.File{
		ID: "list1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), StoragePath: "/data/list1",
	})
	store.Create(&model.File{
		ID: "list2", EncryptedMeta: []byte("x"), Size: 200, ChunkSize: 65536,
		CreatedAt: now, ExpiresAt: now.Add(time.Hour), StoragePath: "/data/list2",
	})

	files, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	// ORDER BY created_at DESC → list2 first
	if files[0].ID != "list2" {
		t.Errorf("expected list2 first (newest), got %s", files[0].ID)
	}
}

func TestDelete(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	store.Create(&model.File{
		ID: "del1", EncryptedMeta: []byte("x"), Size: 10, ChunkSize: 65536,
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
		StoragePath: "/data/del1",
	})

	if err := store.Delete("del1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("del1"); err == nil {
		t.Fatal("expected file to be gone after Delete")
	}

	// Deleting a non-existent ID must not error
	if err := store.Delete("nonexistent"); err != nil {
		t.Errorf("Delete of nonexistent ID should not error: %v", err)
	}
}
```

**Step 2: Run tests to verify they fail**

```bash
go test ./internal/db/... -v -run "TestList|TestDelete"
```

Expected: compile error — `List` and `Delete` undefined.

**Step 3: Implement `List` and `Delete` in `internal/db/sqlite.go`**

Append at the end of the file:

```go
func (s *Store) List() ([]*model.File, error) {
	rows, err := s.db.Query(
		`SELECT id, encrypted_meta, size, chunk_size, created_at, expires_at,
		        max_downloads, download_count, auth_key_hash, password_salt, storage_path
		 FROM files ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*model.File
	for rows.Next() {
		f := &model.File{}
		if err := rows.Scan(
			&f.ID, &f.EncryptedMeta, &f.Size, &f.ChunkSize,
			&f.CreatedAt, &f.ExpiresAt, &f.MaxDownloads, &f.DownloadCount,
			&f.AuthKeyHash, &f.PasswordSalt, &f.StoragePath,
		); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func (s *Store) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM files WHERE id = ?`, id)
	return err
}
```

**Step 4: Run all DB tests**

```bash
go test ./internal/db/... -v
```

Expected: all PASS (7 tests total).

**Step 5: Commit**

```bash
git add internal/db/sqlite.go internal/db/sqlite_test.go
git commit -m "feat: db.List (newest first) and db.Delete for admin API"
```

---

### Task 4: Upload rate limiting

**Files:**
- Modify: `internal/api/router.go`
- Modify: `internal/api/upload.go`

**Step 1: Add `uploadLimiter` field to `Server`** (`internal/api/router.go`)

In the `Server` struct, add after `limiter`:

```go
uploadLimiter *ratelimit.Limiter
```

In `NewServer`, add after the existing `limiter` initialisation:

```go
uploadLimiter: ratelimit.New(10.0/60.0, 5), // 10 req/min, burst 5
```

**Step 2: Add rate-limit check to `handleUpload`** (`internal/api/upload.go`)

At the very top of `handleUpload`, before any other logic, insert:

```go
ip := r.RemoteAddr
if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
    ip = fwd
}
if !s.uploadLimiter.Allow(ip) {
    http.Error(w, "too many requests", http.StatusTooManyRequests)
    return
}
```

**Step 3: Build check**

```bash
go build ./...
```

Expected: no errors.

**Step 4: Commit**

```bash
git add internal/api/router.go internal/api/upload.go
git commit -m "feat: per-IP upload rate limiting (10 req/min, burst 5)"
```

---

### Task 5: Admin API handlers + route wiring

**Files:**
- Create: `internal/api/admin.go`
- Modify: `internal/api/router.go`

**Step 1: Create `internal/api/admin.go`**

```go
package api

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// requireAdmin returns a middleware that enforces Bearer token auth.
// Wrong or missing token returns 404 to avoid leaking endpoint existence.
func requireAdmin(token string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				http.NotFound(w, r)
				return
			}
			next(w, r)
		}
	}
}

type fileInfo struct {
	ID            string    `json:"id"`
	Size          int64     `json:"size"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	DownloadCount int       `json:"download_count"`
	MaxDownloads  int       `json:"max_downloads"`
	HasPassword   bool      `json:"has_password"`
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.db.List()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	result := make([]fileInfo, len(files))
	for i, f := range files {
		result[i] = fileInfo{
			ID:            f.ID,
			Size:          f.Size,
			CreatedAt:     f.CreatedAt,
			ExpiresAt:     f.ExpiresAt,
			DownloadCount: f.DownloadCount,
			MaxDownloads:  f.MaxDownloads,
			HasPassword:   f.AuthKeyHash != "",
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	f, err := s.db.Get(id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if err := s.storage.Delete(f.StoragePath); err != nil {
		log.Printf("admin: failed to delete storage file %s: %v", f.StoragePath, err)
	}

	if err := s.db.Delete(id); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
```

**Step 2: Wire admin routes in `NewServer`** (`internal/api/router.go`)

After the existing route registrations, add:

```go
// Admin routes — only active when a token is configured
if cfg.Admin.Token != "" {
    admin := requireAdmin(cfg.Admin.Token)
    s.mux.HandleFunc("GET /api/admin/files", admin(s.handleListFiles))
    s.mux.HandleFunc("DELETE /api/admin/files/{id}", admin(s.handleDeleteFile))
}
```

**Step 3: Build and run all tests**

```bash
go build ./... && go test ./...
```

Expected: build succeeds, all tests PASS.

**Step 4: Commit**

```bash
git add internal/api/admin.go internal/api/router.go
git commit -m "feat: admin API — list and delete files behind Bearer token"
```

---

## Summary of Changes

| Area | What Changed |
|------|-------------|
| `config/config.go` | parseDuration supports `"s"`; AdminConfig struct added |
| `config/config_test.go` | new — parseDuration unit tests |
| `obvilys.example.toml` | [admin] section documented |
| `internal/db/sqlite.go` | List() and Delete(id) methods |
| `internal/db/sqlite_test.go` | TestList, TestDelete |
| `internal/api/router.go` | uploadLimiter field; conditional admin route registration |
| `internal/api/upload.go` | per-IP rate limit at top of handler |
| `internal/api/admin.go` | new — requireAdmin middleware + handleListFiles + handleDeleteFile |
