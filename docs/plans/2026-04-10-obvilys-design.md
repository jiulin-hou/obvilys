# Obvilys - Encrypted File Sharing Service Design

## Overview

A self-hosted, zero-knowledge encrypted file sharing service inspired by timvisee/send.
Single Go binary with embedded frontend, client-side encryption, no external dependencies.

## Tech Stack

- **Backend**: Go (single binary, go:embed for frontend)
- **Frontend**: Vanilla HTML/JS/CSS (no framework)
- **Database**: SQLite (metadata)
- **Storage**: Local filesystem (default), S3-compatible (optional)
- **Encryption**: Web Crypto API (client-side, AES-256-GCM)

## Architecture

```
Browser (Web Crypto encryption) ──HTTP──► Go monolith
                                          ├── HTTP API (upload/download/metadata)
                                          ├── Static file server (embedded frontend)
                                          ├── SQLite (metadata)
                                          ├── File storage (local / S3)
                                          └── Cleanup goroutine (expired files)
```

## Project Structure

```
Obvilys/
├── main.go
├── go.mod
├── config/
│   └── config.go
├── internal/
│   ├── api/
│   │   ├── router.go
│   │   ├── upload.go
│   │   ├── download.go
│   │   └── metadata.go
│   ├── model/
│   │   └── file.go
│   ├── storage/
│   │   ├── storage.go       # interface
│   │   ├── local.go
│   │   └── s3.go
│   ├── db/
│   │   └── sqlite.go
│   └── cleanup/
│       └── cleanup.go
├── web/
│   ├── index.html
│   ├── css/
│   ├── js/
│   │   ├── crypto.js        # chunked encryption/decryption
│   │   ├── upload.js
│   │   ├── download.js
│   │   └── qrcode.js
│   └── assets/
└── obvilys.example.toml
```

## Encryption Design

### Zero-Knowledge Principle

Server never sees: plaintext files, filenames, decryption keys, passwords.

### Upload Flow

1. User selects file(s). Multi-file → stream-zip then encrypt.
2. Browser generates random 256-bit AES-GCM key via Web Crypto API.
3. File is split into 64KB chunks, each chunk encrypted independently with AES-GCM (unique IV per chunk).
4. File metadata (filename, MIME type, original size) encrypted with the same key → encrypted_meta blob.
5. If password set:
   - Generate random salt
   - auth_key = PBKDF2(password, salt)
   - encryption_key = HKDF(random_secret, auth_key)
   - auth_key_hash = SHA-256(auth_key) → sent to server for password verification
6. If no password:
   - encryption_key = random_secret
7. Stream encrypted chunks to server via POST /api/upload (multipart or chunked transfer).
8. Server returns file_id.
9. Share link: `https://host/d/{file_id}#{base64url(random_secret)}`
   - The `#fragment` is never sent to the server.

### Download Flow

1. Visit `/d/{file_id}`, extract random_secret from URL #fragment.
2. GET `/api/file/{file_id}` → metadata (expires_at, download_count, has_password, password_salt).
3. If password required:
   - User enters password
   - auth_key = PBKDF2(password, salt)
   - POST `/api/file/{file_id}/auth` with auth_key_hash → server verifies
   - encryption_key = HKDF(random_secret, auth_key)
4. If no password:
   - encryption_key = random_secret
5. GET `/api/file/{file_id}/download` → stream encrypted chunks.
6. Browser decrypts each chunk with AES-GCM → reassemble plaintext.
7. Decrypt encrypted_meta → recover filename and MIME type.
8. Trigger browser download with correct filename.

## Data Model

```sql
CREATE TABLE files (
    id              TEXT PRIMARY KEY,   -- nanoid
    encrypted_meta  BLOB NOT NULL,      -- encrypted filename, MIME, original size
    size            INTEGER NOT NULL,   -- ciphertext total size
    chunk_size      INTEGER NOT NULL,   -- encryption chunk size (default 64KB)
    created_at      DATETIME NOT NULL,
    expires_at      DATETIME NOT NULL,
    max_downloads   INTEGER DEFAULT 0,  -- 0 = unlimited
    download_count  INTEGER DEFAULT 0,
    auth_key_hash   TEXT,               -- SHA-256 of PBKDF2-derived auth key (optional)
    password_salt   TEXT,               -- PBKDF2 salt (optional)
    storage_path    TEXT NOT NULL        -- path to encrypted file on disk/S3
);
```

## API Design

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/upload` | Upload encrypted file (streaming) |
| GET | `/api/file/{id}` | File metadata (expiry, download count, has_password, salt) |
| POST | `/api/file/{id}/auth` | Verify password |
| GET | `/api/file/{id}/download` | Download encrypted file (streaming) |
| GET | `/d/{id}` | Download page (frontend) |

## Configuration

```toml
[server]
host = "0.0.0.0"
port = 8080
base_url = "http://localhost:8080"

[storage]
type = "local"           # "local" or "s3"
path = "./data/files"

[storage.s3]
endpoint = ""
bucket = ""
access_key = ""
secret_key = ""

[limits]
max_file_size = "2GB"
max_expiry = "7d"
default_expiry = "24h"

[cleanup]
interval = "5m"
```

## Frontend Features

- Drag-and-drop upload zone + file picker button
- Upload progress bar (XHR progress events)
- Expiry selector: 1h / 1d / 3d / 7d
- Download limit selector: 1 / 5 / 20 / unlimited
- Optional password input
- Share link display + one-click copy + QR code
- Download page: file info → password input (if needed) → decrypt & download
- Multi-file: stream-zip in browser → single encrypted upload

## Key Design Decisions

1. **Chunked encryption** — 64KB chunks with independent AES-GCM to avoid memory explosion on large files.
2. **Streaming I/O** — Both upload and download are streamed; server uses io.Copy, never buffers entire file.
3. **Password participates in key derivation** — HKDF(secret + PBKDF2(password)) so compromised server DB + files still can't be decrypted without password.
4. **Encrypted metadata** — Filename, MIME type stored encrypted; server only sees opaque blob.
5. **go:embed** — Frontend embedded in binary for single-file deployment.
6. **MVP multi-file** — Implement as individual uploads first; stream-zip is a stretch goal.
