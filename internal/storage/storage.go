package storage

import "io"

type Storage interface {
	Save(id string, r io.Reader) (path string, size int64, err error)
	Open(path string) (io.ReadCloser, error)
	Delete(path string) error
}
