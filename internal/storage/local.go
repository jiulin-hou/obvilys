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
