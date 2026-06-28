package id

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewHasPrefix(t *testing.T) {
	got := New(Competition)
	if !strings.HasPrefix(got, "c_") {
		t.Fatalf("New(Competition) = %q, want c_ prefix", got)
	}
}

func TestNewUnique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		v := New(Attempt)
		if seen[v] {
			t.Fatalf("duplicate id generated: %q", v)
		}
		seen[v] = true
	}
}

func TestJoinCodeFormat(t *testing.T) {
	re := regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$`)
	for i := 0; i < 100; i++ {
		code := JoinCode()
		if !re.MatchString(code) {
			t.Fatalf("JoinCode() = %q, does not match ABCD-1234 format", code)
		}
	}
}
