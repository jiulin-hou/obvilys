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
