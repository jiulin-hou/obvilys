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
