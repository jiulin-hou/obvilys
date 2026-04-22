package token

import (
	"testing"
	"time"
)

func TestIssueAndConsume(t *testing.T) {
	s := NewStore()
	tok := s.Issue("file1")
	if tok == "" {
		t.Fatal("expected non-empty token")
	}
	if !s.Consume(tok, "file1") {
		t.Fatal("first consume should succeed")
	}
}

func TestConsumeOnlyOnce(t *testing.T) {
	s := NewStore()
	tok := s.Issue("file1")
	s.Consume(tok, "file1")
	if s.Consume(tok, "file1") {
		t.Fatal("second consume should fail")
	}
}

func TestConsumeWrongFile(t *testing.T) {
	s := NewStore()
	tok := s.Issue("file1")
	if s.Consume(tok, "file2") {
		t.Fatal("wrong fileID should fail")
	}
}

func TestConsumeExpired(t *testing.T) {
	s := NewStore()
	tok := s.issueWithTTL("file1", -time.Second)
	if s.Consume(tok, "file1") {
		t.Fatal("expired token should fail")
	}
}

func TestConsumeUnknown(t *testing.T) {
	s := NewStore()
	if s.Consume("nonexistent", "file1") {
		t.Fatal("unknown token should fail")
	}
}

func TestLazyCleanup(t *testing.T) {
	s := NewStore()
	// Issue 3 expired tokens
	for i := 0; i < 3; i++ {
		s.issueWithTTL("file1", -time.Second)
	}
	s.mu.Lock()
	before := len(s.tokens)
	s.mu.Unlock()

	// Issuing a new token triggers cleanup
	s.Issue("file1")

	s.mu.Lock()
	after := len(s.tokens)
	s.mu.Unlock()

	if after >= before {
		t.Errorf("expected cleanup to reduce map size: before=%d after=%d", before, after)
	}
}
