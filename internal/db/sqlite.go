package db

import (
	"crypto/subtle"
	"database/sql"
	"log"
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

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		log.Printf("db: PRAGMA journal_mode=WAL: %v", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		log.Printf("db: PRAGMA busy_timeout=5000: %v", err)
	}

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

	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_expires_at ON files(expires_at)`); err != nil {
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
	now := time.Now().UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT storage_path FROM files WHERE expires_at < ?`, now)
	if err != nil {
		return nil, err
	}
	var paths []string
	for rows.Next() {
		var p string
		rows.Scan(&p)
		paths = append(paths, p)
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM files WHERE expires_at < ?`, now); err != nil {
		return nil, err
	}
	return paths, tx.Commit()
}

func (s *Store) VerifyAuth(id, authKeyHash string) (bool, error) {
	var stored string
	err := s.db.QueryRow(`SELECT auth_key_hash FROM files WHERE id = ?`, id).Scan(&stored)
	if err != nil {
		return false, err
	}
	return stored != "" &&
		subtle.ConstantTimeCompare([]byte(stored), []byte(authKeyHash)) == 1, nil
}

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
