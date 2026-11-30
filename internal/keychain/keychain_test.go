package keychain

import (
	"errors"
	"testing"
)

// These tests use Memory only. Nothing here reaches the real Keychain.
func TestMemoryStore(t *testing.T) {
	var s Store = &Memory{}
	if _, err := s.Get(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty store: %v", err)
	}
	if err := s.Set("one"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("two"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(); err != nil || got != "two" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Fatalf("deleting twice: %v", err)
	}
	if _, err := s.Get(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestItemName(t *testing.T) {
	if Service != "PatchWire" || Account != "nexus-api-key" {
		t.Fatalf("keychain item is %s / %s", Service, Account)
	}
}
