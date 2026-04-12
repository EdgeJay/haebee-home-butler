package utils

import (
	"encoding/hex"
	"testing"
)

func TestRandomHex32_Length(t *testing.T) {
	s, err := RandomHex32()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := len(s), 64; got != want {
		t.Errorf("length: got %d, want %d", got, want)
	}
}

func TestRandomHex32_ValidHex(t *testing.T) {
	s, err := RandomHex32()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := hex.DecodeString(s); err != nil {
		t.Errorf("not valid hex: %v", err)
	}
}

func TestRandomHex32_LowercaseOnly(t *testing.T) {
	s, err := RandomHex32()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, c := range s {
		if c >= 'A' && c <= 'F' {
			t.Errorf("uppercase hex digit %q at position %d", c, i)
		}
	}
}

func TestRandomHex32_Unique(t *testing.T) {
	const iterations = 100
	seen := make(map[string]struct{}, iterations)
	for i := range iterations {
		s, err := RandomHex32()
		if err != nil {
			t.Fatalf("iteration %d: unexpected error: %v", i, err)
		}
		if _, dup := seen[s]; dup {
			t.Fatalf("duplicate value produced at iteration %d: %s", i, s)
		}
		seen[s] = struct{}{}
	}
}
