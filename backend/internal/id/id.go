// Package id generates short, human-readable, prefixed unique identifiers
// (e.g. "c_3kf9..." for a competition). The random suffix is URL-safe base32
// without padding, derived from crypto/rand.
package id

import (
	"crypto/rand"
	"encoding/base32"
)

var enc = base32.StdEncoding.WithPadding(base32.NoPadding)

// Prefixes for each entity type.
const (
	Player      = "p"
	Organizer   = "o"
	Competition = "c"
	Enrollment  = "e"
	Attempt     = "a"
	Prompt      = "t"
	Heat        = "h"
	PracticeRun = "r"
)

// New returns a new id with the given prefix, e.g. New(id.Competition) -> "c_…".
func New(prefix string) string {
	b := make([]byte, 10) // 80 bits of entropy -> 16 base32 chars
	if _, err := rand.Read(b); err != nil {
		panic("id: crypto/rand failed: " + err.Error())
	}
	return prefix + "_" + enc.EncodeToString(b)
}

// JoinCode returns a competition join code formatted ABCD-1234 (upper-case
// letters/digits, ambiguous characters excluded).
func JoinCode() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no I,O,0,1
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("id: crypto/rand failed: " + err.Error())
	}
	out := make([]byte, 9)
	for i, j := 0, 0; i < 8; i++ {
		if i == 4 {
			out[j] = '-'
			j++
		}
		out[j] = alphabet[int(b[i])%len(alphabet)]
		j++
	}
	return string(out)
}
