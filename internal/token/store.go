package token

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const defaultTTL = 60 * time.Second

type entry struct {
	fileID    string
	expiresAt time.Time
}

// Store is a thread-safe in-memory store for one-time download tokens.
type Store struct {
	mu     sync.Mutex
	tokens map[string]entry
}

func NewStore() *Store {
	return &Store{tokens: make(map[string]entry)}
}

func (s *Store) Issue(fileID string) string {
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for k, e := range s.tokens {
		if now.After(e.expiresAt) {
			delete(s.tokens, k)
		}
	}

	s.tokens[tok] = entry{fileID: fileID, expiresAt: now.Add(defaultTTL)}
	return tok
}

// issueWithTTL is used only in tests to issue tokens with an arbitrary TTL.
func (s *Store) issueWithTTL(fileID string, ttl time.Duration) string {
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[tok] = entry{fileID: fileID, expiresAt: time.Now().Add(ttl)}
	return tok
}

// Consume validates and removes the token in one atomic operation.
// Returns true only if the token exists, matches fileID, and has not expired.
func (s *Store) Consume(token, fileID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.tokens[token]
	if !ok {
		return false
	}
	delete(s.tokens, token)
	return e.fileID == fileID && time.Now().Before(e.expiresAt)
}
