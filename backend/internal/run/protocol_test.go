package run

import (
	"testing"

	"github.com/osdc/type/internal/anticheat"
)

func TestValidateKeysRejectsMultiCharacterKey(t *testing.T) {
	msg := ClientMessage{
		RaceID: "a_test",
		Keys:   []anticheat.Keystroke{{K: "whole prompt", T: 100}},
	}
	if code := validateKeysMessage(msg); code != "BAD_KEYS" {
		t.Fatalf("validateKeysMessage code = %q, want BAD_KEYS", code)
	}
}

func TestValidateKeysAllowsSingleRuneAndBackspace(t *testing.T) {
	msg := ClientMessage{
		RaceID: "a_test",
		Keys: []anticheat.Keystroke{
			{K: "a", T: 100},
			{K: " ", T: 150},
			{K: "\b", T: 200},
		},
	}
	if code := validateKeysMessage(msg); code != "" {
		t.Fatalf("validateKeysMessage code = %q, want empty", code)
	}
}
