# Obvilys Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a zero-knowledge encrypted file sharing service as a single Go binary with embedded frontend.

**Architecture:** Go monolith serving both API and static frontend via go:embed. Client-side AES-256-GCM chunked encryption with Web Crypto API. SQLite for metadata, local filesystem for encrypted file storage. Cleanup goroutine for expired files.

**Tech Stack:** Go 1.22+, SQLite (modernc.org/sqlite - pure Go), Vanilla JS, Web Crypto API, TOML config (BurntSushi/toml)

**Design doc:** `docs/plans/2026-04-10-obvilys-design.md`

---

## Parallelization Map

```
Task 1 (scaffold)
    │
    ├──► Task 2 (database) ──┐
    │                        ├──► Task 4 (upload API) ──► Task 5 (download API) ──► Task 6 (cleanup)
    ├──► Task 3 (storage)  ──┘
    │
    └──► Task 7 (frontend upload HTML/CSS) ──► Task 8 (crypto.js) ──► Task 9 (download page) ──► Task 10 (QR + polish)
```

Tasks 2+3 can run in parallel. Tasks 7 can start in parallel with 2+3. Task 11 is final integration.

---

### Task 1: Project Scaffolding

**Files:**
- Create: `go.mod`
- Create: `main.go`
- Create: `config/config.go`
- Create: `obvilys.example.toml`
- Create: `web/index.html` (placeholder)

**Step 1: Initialize Go module**

```bash
cd /home/jeffding/zhu/Obvilys
go mod init github.com/jeffding/obvilys
```

**Step 2: Create config/config.go**

```go
package config

import (
	"os"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server  ServerConfig  `toml:"server"`
	Storage StorageConfig `toml:"storage"`
	Limits  LimitsConfig  `toml:"limits"`
	Cleanup CleanupConfig `toml:"cleanup"`
}

type ServerConfig struct {
	Host    string `toml:"host"`
	Port    int    `toml:"port"`
	BaseURL string `toml:"base_url"`
}

type StorageConfig struct {
	Type string   `toml:"type"`
	Path string   `toml:"path"`
	S3   S3Config `toml:"s3"`
}

type S3Config struct {
	Endpoint  string `toml:"endpoint"`
	Bucket    string `toml:"bucket"`
	AccessKey string `toml:"access_key"`
	SecretKey string `toml:"secret_key"`
	Region    string `toml:"region"`
}

type LimitsConfig struct {
	MaxFileSize  string `toml:"max_file_size"`
	MaxExpiry    string `toml:"max_expiry"`
	DefaultExpiry string `toml:"default_expiry"`
}

type CleanupConfig struct {
	Interval string `toml:"interval"`
}

func (c *Config) MaxFileSizeBytes() int64 {
	return parseSize(c.Limits.MaxFileSize, 2*1024*1024*1024) // default 2GB
}

func (c *Config) MaxExpiryDuration() time.Duration {
	return parseDuration(c.Limits.MaxExpiry, 7*24*time.Hour)
}

func (c *Config) DefaultExpiryDuration() time.Duration {
	return parseDuration(c.Limits.DefaultExpiry, 24*time.Hour)
}

func (c *Config) CleanupInterval() time.Duration {
	return parseDuration(c.Cleanup.Interval, 5*time.Minute)
}

func Load(path string) (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Host:    "0.0.0.0",
			Port:    8080,
			BaseURL: "http://localhost:8080",
		},
		Storage: StorageConfig{
			Type: "local",
			Path: "./data/files",
		},
		Limits: LimitsConfig{
			MaxFileSize:  "2GB",
			MaxExpiry:    "7d",
			DefaultExpiry: "24h",
		},
		Cleanup: CleanupConfig{
			Interval: "5m",
		},
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := toml.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

func parseSize(s string, defaultVal int64) int64 {
	if s == "" {
		return defaultVal
	}
	var num int64
	var unit string
	for i, c := range s {
		if c < '0' || c > '9' {
			num = parseInt64(s[:i])
			unit = s[i:]
			break
		}
	}
	if num == 0 {
		return defaultVal
	}
	switch unit {
	case "KB", "kb":
		return num * 1024
	case "MB", "mb":
		return num * 1024 * 1024
	case "GB", "gb":
		return num * 1024 * 1024 * 1024
	default:
		return num
	}
}

func parseDuration(s string, defaultVal time.Duration) time.Duration {
	if s == "" {
		return defaultVal
	}
	var num int64
	var unit string
	for i, c := range s {
		if c < '0' || c > '9' {
			num = parseInt64(s[:i])
			unit = s[i:]
			break
		}
	}
	if num == 0 {
		return defaultVal
	}
	switch unit {
	case "m":
		return time.Duration(num) * time.Minute
	case "h":
		return time.Duration(num) * time.Hour
	case "d":
		return time.Duration(num) * 24 * time.Hour
	default:
		return defaultVal
	}
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		n = n*10 + int64(c-'0')
	}
	return n
}
```

**Step 3: Create main.go**

```go
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/jeffding/obvilys/config"
)

func main() {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Obvilys starting on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
```

**Step 4: Create placeholder web/index.html**

```html
<!DOCTYPE html>
<html><head><title>Obvilys</title></head>
<body><h1>Obvilys</h1><p>Coming soon.</p></body>
</html>
```

**Step 5: Create obvilys.example.toml**

Copy the config block from design doc.

**Step 6: Install dependencies and verify build**

```bash
go get github.com/BurntSushi/toml
go build -o obvilys .
```

Expected: binary compiles, runs, listens on :8080.

**Step 7: Commit**

```bash
git init
git add .
git commit -m "feat: project scaffolding with config and main entry point"
```

---

### Task 2: Database Layer

**Files:**
- Create: `internal/model/file.go`
- Create: `internal/db/sqlite.go`
- Create: `internal/db/sqlite_test.go`

**Step 1: Write the model**

```go
// internal/model/file.go
package model

import "time"

type File struct {
	ID            string
	EncryptedMeta []byte
	Size          int64
	ChunkSize     int
	CreatedAt     time.Time
	ExpiresAt     time.Time
	MaxDownloads  int
	DownloadCount int
	AuthKeyHash   string // optional
	PasswordSalt  string // optional
	StoragePath   string
}
```

**Step 2: Write failing tests for DB operations**

```go
// internal/db/sqlite_test.go
package db

import (
	"testing"
	"time"

	"github.com/jeffding/obvilys/internal/model"
)

func TestCreateAndGetFile(t *testing.T) {
	store, err := New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	f := &model.File{
		ID:            "test123",
		EncryptedMeta: []byte("encrypted"),
		Size:          1024,
		ChunkSize:     65536,
		CreatedAt:     time.Now().UTC().Truncate(time.Second),
		ExpiresAt:     time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second),
		MaxDownloads:  5,
		DownloadCount: 0,
		StoragePath:   "/data/test123",
	}

	if err := store.Create(f); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get("test123")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != f.ID || got.Size != f.Size || got.MaxDownloads != f.MaxDownloads {
		t.Errorf("got %+v, want %+v", got, f)
	}
}

func TestIncrementDownload(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	f := &model.File{
		ID: "dl1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
		MaxDownloads: 2, StoragePath: "/data/dl1",
	}
	store.Create(f)

	ok, err := store.IncrementDownload("dl1")
	if err != nil || !ok {
		t.Fatal("first download should succeed")
	}

	ok, _ = store.IncrementDownload("dl1")
	if err != nil || !ok {
		t.Fatal("second download should succeed")
	}

	ok, _ = store.IncrementDownload("dl1")
	if ok {
		t.Fatal("third download should fail (max_downloads=2)")
	}
}

func TestDeleteExpired(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	expired := &model.File{
		ID: "exp1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt: time.Now().UTC().Add(-2 * time.Hour),
		ExpiresAt: time.Now().UTC().Add(-1 * time.Hour),
		StoragePath: "/data/exp1",
	}
	active := &model.File{
		ID: "act1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(1 * time.Hour),
		StoragePath: "/data/act1",
	}
	store.Create(expired)
	store.Create(active)

	paths, err := store.DeleteExpired()
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "/data/exp1" {
		t.Errorf("expected [/data/exp1], got %v", paths)
	}

	_, err = store.Get("act1")
	if err != nil {
		t.Fatal("active file should still exist")
	}
}
```

**Step 3: Run tests to verify they fail**

```bash
go test ./internal/db/ -v
```

Expected: FAIL (package doesn't exist yet).

**Step 4: Implement sqlite.go**

```go
// internal/db/sqlite.go
package db

import (
	"database/sql"
	"time"

	"github.com/jeffding/obvilys/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func New(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	db.Exec("PRAGMA journal_mode=WAL")
	db.Exec("PRAGMA busy_timeout=5000")

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS files (
		id              TEXT PRIMARY KEY,
		encrypted_meta  BLOB NOT NULL,
		size            INTEGER NOT NULL,
		chunk_size      INTEGER NOT NULL,
		created_at      DATETIME NOT NULL,
		expires_at      DATETIME NOT NULL,
		max_downloads   INTEGER DEFAULT 0,
		download_count  INTEGER DEFAULT 0,
		auth_key_hash   TEXT DEFAULT '',
		password_salt   TEXT DEFAULT '',
		storage_path    TEXT NOT NULL
	)`)
	if err != nil {
		return nil, err
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Create(f *model.File) error {
	_, err := s.db.Exec(
		`INSERT INTO files (id, encrypted_meta, size, chunk_size, created_at, expires_at, max_downloads, download_count, auth_key_hash, password_salt, storage_path)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.EncryptedMeta, f.Size, f.ChunkSize,
		f.CreatedAt, f.ExpiresAt, f.MaxDownloads, f.DownloadCount,
		f.AuthKeyHash, f.PasswordSalt, f.StoragePath,
	)
	return err
}

func (s *Store) Get(id string) (*model.File, error) {
	f := &model.File{}
	err := s.db.QueryRow(
		`SELECT id, encrypted_meta, size, chunk_size, created_at, expires_at, max_downloads, download_count, auth_key_hash, password_salt, storage_path
		 FROM files WHERE id = ?`, id,
	).Scan(&f.ID, &f.EncryptedMeta, &f.Size, &f.ChunkSize,
		&f.CreatedAt, &f.ExpiresAt, &f.MaxDownloads, &f.DownloadCount,
		&f.AuthKeyHash, &f.PasswordSalt, &f.StoragePath)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (s *Store) IncrementDownload(id string) (bool, error) {
	result, err := s.db.Exec(
		`UPDATE files SET download_count = download_count + 1
		 WHERE id = ? AND (max_downloads = 0 OR download_count < max_downloads)`, id,
	)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

func (s *Store) DeleteExpired() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT storage_path FROM files WHERE expires_at < ?`, time.Now().UTC(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var p string
		rows.Scan(&p)
		paths = append(paths, p)
	}

	_, err = s.db.Exec(`DELETE FROM files WHERE expires_at < ?`, time.Now().UTC())
	return paths, err
}

func (s *Store) VerifyAuth(id, authKeyHash string) (bool, error) {
	var stored string
	err := s.db.QueryRow(`SELECT auth_key_hash FROM files WHERE id = ?`, id).Scan(&stored)
	if err != nil {
		return false, err
	}
	return stored != "" && stored == authKeyHash, nil
}
```

**Step 5: Run tests**

```bash
go get modernc.org/sqlite
go test ./internal/db/ -v
```

Expected: ALL PASS.

**Step 6: Commit**

```bash
git add internal/model/ internal/db/ go.mod go.sum
git commit -m "feat: database layer with SQLite — create, get, download counting, expiry cleanup"
```

---

### Task 3: Storage Layer

**Files:**
- Create: `internal/storage/storage.go`
- Create: `internal/storage/local.go`
- Create: `internal/storage/local_test.go`

**Step 1: Write storage interface**

```go
// internal/storage/storage.go
package storage

import "io"

type Storage interface {
	Save(id string, r io.Reader) (path string, err error)
	Open(path string) (io.ReadCloser, error)
	Delete(path string) error
}
```

**Step 2: Write failing tests**

```go
// internal/storage/local_test.go
package storage

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestLocalSaveAndOpen(t *testing.T) {
	dir, _ := os.MkdirTemp("", "obvilys-test-*")
	defer os.RemoveAll(dir)

	s := NewLocal(dir)
	data := []byte("hello encrypted world")

	path, err := s.Save("abc123", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	rc, err := s.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()

	got, _ := io.ReadAll(rc)
	if !bytes.Equal(got, data) {
		t.Errorf("got %q, want %q", got, data)
	}
}

func TestLocalDelete(t *testing.T) {
	dir, _ := os.MkdirTemp("", "obvilys-test-*")
	defer os.RemoveAll(dir)

	s := NewLocal(dir)
	path, _ := s.Save("del1", bytes.NewReader([]byte("data")))

	if err := s.Delete(path); err != nil {
		t.Fatal(err)
	}

	_, err := s.Open(path)
	if err == nil {
		t.Fatal("expected error opening deleted file")
	}
}
```

**Step 3: Run tests to verify failure**

```bash
go test ./internal/storage/ -v
```

**Step 4: Implement local.go**

```go
// internal/storage/local.go
package storage

import (
	"io"
	"os"
	"path/filepath"
)

type Local struct {
	basePath string
}

func NewLocal(basePath string) *Local {
	os.MkdirAll(basePath, 0750)
	return &Local{basePath: basePath}
}

func (l *Local) Save(id string, r io.Reader) (string, error) {
	// Use first 2 chars as subdirectory to avoid too many files in one dir
	subdir := id[:2]
	dir := filepath.Join(l.basePath, subdir)
	os.MkdirAll(dir, 0750)

	path := filepath.Join(dir, id)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	if _, err := io.Copy(f, r); err != nil {
		os.Remove(path)
		return "", err
	}

	return path, nil
}

func (l *Local) Open(path string) (io.ReadCloser, error) {
	return os.Open(path)
}

func (l *Local) Delete(path string) error {
	return os.Remove(path)
}
```

**Step 5: Run tests**

```bash
go test ./internal/storage/ -v
```

Expected: ALL PASS.

**Step 6: Commit**

```bash
git add internal/storage/
git commit -m "feat: storage layer with local filesystem implementation"
```

---

### Task 4: Upload API

**Files:**
- Create: `internal/api/router.go`
- Create: `internal/api/upload.go`
- Modify: `main.go` — wire up router, db, storage, embed

**Step 1: Create router.go**

```go
// internal/api/router.go
package api

import (
	"embed"
	"io/fs"
	"net/http"

	"github.com/jeffding/obvilys/config"
	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/storage"
)

type Server struct {
	cfg     *config.Config
	db      *db.Store
	storage storage.Storage
	mux     *http.ServeMux
}

func NewServer(cfg *config.Config, database *db.Store, store storage.Storage, webFS embed.FS) *Server {
	s := &Server{
		cfg:     cfg,
		db:      database,
		storage: store,
		mux:     http.NewServeMux(),
	}

	// API routes
	s.mux.HandleFunc("POST /api/upload", s.handleUpload)
	s.mux.HandleFunc("GET /api/file/{id}", s.handleGetMeta)
	s.mux.HandleFunc("POST /api/file/{id}/auth", s.handleAuth)
	s.mux.HandleFunc("GET /api/file/{id}/download", s.handleDownload)

	// Frontend — serve from embedded FS
	webSub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(webSub))
	s.mux.HandleFunc("GET /d/{id}", func(w http.ResponseWriter, r *http.Request) {
		// Serve index.html for download page (SPA-style)
		r.URL.Path = "/download.html"
		fileServer.ServeHTTP(w, r)
	})
	s.mux.Handle("GET /", fileServer)

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
```

**Step 2: Create upload.go**

```go
// internal/api/upload.go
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
	path, err := s.storage.Save(id, file)
	if err != nil {
		http.Error(w, "failed to save file", http.StatusInternalServerError)
		return
	}

	// Get file size from storage
	file.Seek(0, 0)
	size, _ := strconv.ParseInt(r.FormValue("size"), 10, 64)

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
```

**Step 3: Create metadata.go and download.go**

```go
// internal/api/metadata.go
package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

func (s *Server) handleGetMeta(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, err := s.db.Get(id)
	if err == sql.ErrNoRows {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":             f.ID,
		"size":           f.Size,
		"chunk_size":     f.ChunkSize,
		"expires_at":     f.ExpiresAt,
		"max_downloads":  f.MaxDownloads,
		"download_count": f.DownloadCount,
		"has_password":   f.AuthKeyHash != "",
		"password_salt":  f.PasswordSalt,
		"encrypted_meta": string(f.EncryptedMeta),
	})
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var req struct {
		AuthKeyHash string `json:"auth_key_hash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	ok, err := s.db.VerifyAuth(id, req.AuthKeyHash)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !ok {
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}
```

```go
// internal/api/download.go
package api

import (
	"database/sql"
	"io"
	"net/http"
	"strconv"
)

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	f, err := s.db.Get(id)
	if err == sql.ErrNoRows {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Check password protection — require auth_key_hash as query param
	if f.AuthKeyHash != "" {
		provided := r.URL.Query().Get("auth")
		if provided != f.AuthKeyHash {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
	}

	// Increment download count (atomic check)
	ok, err := s.db.IncrementDownload(id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "download limit reached", http.StatusGone)
		return
	}

	// Stream file
	rc, err := s.storage.Open(f.StoragePath)
	if err != nil {
		http.Error(w, "file not found on storage", http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	io.Copy(w, rc)
}
```

**Step 4: Update main.go to wire everything together**

```go
package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/jeffding/obvilys/config"
	"github.com/jeffding/obvilys/internal/api"
	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/storage"
)

//go:embed web/*
var webFS embed.FS

func main() {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Init database
	os.MkdirAll("./data", 0750)
	database, err := db.New("./data/obvilys.db")
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	// Init storage
	store := storage.NewLocal(cfg.Storage.Path)

	// Init server
	srv := api.NewServer(cfg, database, store, webFS)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Obvilys starting on %s", addr)
	log.Fatal(http.ListenAndServe(addr, srv))
}
```

**Step 5: Build and verify**

```bash
go build -o obvilys .
```

Expected: compiles successfully.

**Step 6: Commit**

```bash
git add .
git commit -m "feat: upload/download/metadata API with streaming I/O"
```

---

### Task 5: Cleanup Goroutine

**Files:**
- Create: `internal/cleanup/cleanup.go`
- Modify: `main.go` — start cleanup goroutine

**Step 1: Implement cleanup.go**

```go
// internal/cleanup/cleanup.go
package cleanup

import (
	"log"
	"time"

	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/storage"
)

func Start(interval time.Duration, database *db.Store, store storage.Storage) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			paths, err := database.DeleteExpired()
			if err != nil {
				log.Printf("cleanup error: %v", err)
				continue
			}
			for _, p := range paths {
				if err := store.Delete(p); err != nil {
					log.Printf("failed to delete file %s: %v", p, err)
				}
			}
			if len(paths) > 0 {
				log.Printf("cleanup: removed %d expired files", len(paths))
			}
		}
	}()
}
```

**Step 2: Wire into main.go**

Add after storage init:

```go
cleanup.Start(cfg.CleanupInterval(), database, store)
```

**Step 3: Build and verify**

```bash
go build -o obvilys .
```

**Step 4: Commit**

```bash
git add .
git commit -m "feat: cleanup goroutine for expired files"
```

---

### Task 6: Frontend — Upload Page

**Files:**
- Create: `web/index.html`
- Create: `web/css/style.css`
- Create: `web/js/upload.js`

**Step 1: Create index.html**

Full upload page with drag-and-drop zone, expiry/download-limit selectors, password field, progress bar, and result display (share link + QR + copy button). Clean minimal design.

**Step 2: Create style.css**

Modern, responsive CSS. Dark/light theme. Centered card layout. Animated progress bar. Drag-over state highlight.

**Step 3: Create upload.js**

- File selection via drag-drop and file picker
- Read expiry, max_downloads, password from UI
- Call crypto.js to encrypt file + metadata
- POST to /api/upload with multipart form data
- XHR with progress event for progress bar
- On success, display share link (URL#key), QR code, copy button

**Step 4: Manual test**

```bash
go build -o obvilys . && ./obvilys
```

Open http://localhost:8080, verify UI renders correctly.

**Step 5: Commit**

```bash
git add web/
git commit -m "feat: frontend upload page with drag-and-drop UI"
```

---

### Task 7: Frontend — Crypto Module

**Files:**
- Create: `web/js/crypto.js`

**Step 1: Implement crypto.js**

Core functions:
- `generateKey()` — generate random 256-bit AES key
- `encryptChunked(file, key, chunkSize)` — split file into chunks, encrypt each with AES-GCM + unique IV, return concatenated blob
- `decryptChunked(blob, key, chunkSize)` — reverse of encrypt
- `encryptMeta(meta, key)` — encrypt JSON metadata (filename, MIME, size)
- `decryptMeta(blob, key)` — decrypt metadata
- `deriveKey(secret, password, salt)` — HKDF(secret + PBKDF2(password, salt))
- `hashAuthKey(authKey)` — SHA-256 for server-side password verification
- `exportKey(key)` / `importKey(encoded)` — base64url encode/decode

Chunk format: `[12-byte IV][ciphertext][16-byte GCM tag]` per chunk.

**Step 2: Manual test in browser console**

```js
const key = await generateKey();
const data = new Blob(["hello world"]);
const encrypted = await encryptChunked(data, key, 65536);
const decrypted = await decryptChunked(encrypted, key, 65536);
// verify decrypted content matches original
```

**Step 3: Commit**

```bash
git add web/js/crypto.js
git commit -m "feat: client-side chunked AES-256-GCM encryption with Web Crypto API"
```

---

### Task 8: Frontend — Download Page

**Files:**
- Create: `web/download.html`
- Create: `web/js/download.js`

**Step 1: Create download.html**

Download page showing: file status, password input (if needed), download button, progress/decryption indicator.

**Step 2: Create download.js**

- Extract file_id from URL path, secret from #fragment
- GET /api/file/{id} to get metadata
- If has_password: show password input, on submit: PBKDF2 → verify via POST /api/file/{id}/auth
- Derive encryption_key (with or without password)
- GET /api/file/{id}/download?auth=... → receive encrypted blob
- Decrypt with crypto.js
- Decrypt metadata → get filename
- Trigger browser download via blob URL

**Step 3: Manual test**

Upload a file, copy the share link, open in new tab, verify download works.

**Step 4: Commit**

```bash
git add web/download.html web/js/download.js
git commit -m "feat: download page with decryption and password support"
```

---

### Task 9: Frontend — QR Code + Polish

**Files:**
- Create: `web/js/qrcode.min.js` (vendor QR code library — qrcode-generator or similar, ~8KB)
- Modify: `web/js/upload.js` — add QR code generation after upload
- Modify: `web/index.html` — QR display area
- Modify: `web/css/style.css` — QR styling, final polish

**Step 1: Add QR code library**

Use a minimal, dependency-free QR code generator (e.g., `qr-creator` or generate inline SVG).

**Step 2: Wire QR generation into upload result**

After upload success, generate QR from share link and display alongside the link.

**Step 3: Polish**

- Copy-to-clipboard button with feedback
- File size display (human-readable)
- Expiry countdown on download page
- Error states (file expired, download limit reached, wrong password)
- Mobile responsive

**Step 4: Full end-to-end manual test**

1. Upload a file with password, 1-day expiry, 5 downloads
2. Copy share link → open in new tab
3. Enter password → download → verify file is intact
4. Verify QR code works (scan with phone)
5. Download 5 times → verify 6th is rejected
6. Wait for expiry or manually test cleanup

**Step 5: Commit**

```bash
git add .
git commit -m "feat: QR code generation, copy-to-clipboard, UI polish"
```

---

### Task 10: S3 Storage Backend (Optional/Stretch)

**Files:**
- Create: `internal/storage/s3.go`
- Modify: `main.go` — select storage backend based on config

**Step 1: Implement s3.go**

```go
// Uses aws-sdk-go-v2 with S3-compatible endpoint support
type S3Storage struct {
	client *s3.Client
	bucket string
}
```

Implement Save (PutObject with streaming body), Open (GetObject), Delete (DeleteObject).

**Step 2: Wire into main.go**

```go
var store storage.Storage
switch cfg.Storage.Type {
case "s3":
    store = storage.NewS3(cfg.Storage.S3)
default:
    store = storage.NewLocal(cfg.Storage.Path)
}
```

**Step 3: Commit**

```bash
git add .
git commit -m "feat: S3-compatible storage backend"
```

---

### Task 11: Integration Verification

**Step 1: Build final binary**

```bash
go build -o obvilys .
```

**Step 2: Run full end-to-end test**

- Start server
- Upload file (small + large)
- Download via share link
- Test password protection
- Test download limit enforcement
- Verify cleanup removes expired files
- Test with different browsers

**Step 3: Final commit**

```bash
git add .
git commit -m "chore: integration verification complete"
```
