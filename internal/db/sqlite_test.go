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
	if !ok {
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
		CreatedAt:   time.Now().UTC().Add(-2 * time.Hour),
		ExpiresAt:   time.Now().UTC().Add(-1 * time.Hour),
		StoragePath: "/data/exp1",
	}
	active := &model.File{
		ID: "act1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt:   time.Now().UTC(),
		ExpiresAt:   time.Now().UTC().Add(1 * time.Hour),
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

func TestVerifyAuthWrongHash(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	f := &model.File{
		ID: "auth1", EncryptedMeta: []byte("x"), Size: 100, ChunkSize: 65536,
		CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
		AuthKeyHash: "correcthash", StoragePath: "/data/auth1",
	}
	store.Create(f)

	ok, err := store.VerifyAuth("auth1", "wronghash")
	if err != nil || ok {
		t.Error("wrong hash should not verify")
	}

	ok, err = store.VerifyAuth("auth1", "correcthash")
	if err != nil || !ok {
		t.Error("correct hash should verify")
	}
}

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

func TestDeleteExpiredAtomic(t *testing.T) {
	store, _ := New(":memory:")
	defer store.Close()

	now := time.Now().UTC()
	store.Create(&model.File{
		ID: "exp2", EncryptedMeta: []byte("x"), Size: 10, ChunkSize: 65536,
		CreatedAt:   now.Add(-2 * time.Hour),
		ExpiresAt:   now.Add(-1 * time.Hour),
		StoragePath: "/data/exp2",
	})
	store.Create(&model.File{
		ID: "act2", EncryptedMeta: []byte("x"), Size: 10, ChunkSize: 65536,
		CreatedAt:   now,
		ExpiresAt:   now.Add(time.Hour),
		StoragePath: "/data/act2",
	})

	paths, err := store.DeleteExpired()
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "/data/exp2" {
		t.Errorf("expected [/data/exp2], got %v", paths)
	}
	if _, err := store.Get("act2"); err != nil {
		t.Fatal("active file should still exist")
	}
	if _, err := store.Get("exp2"); err == nil {
		t.Fatal("expired file should be deleted")
	}
}
