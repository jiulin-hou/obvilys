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
