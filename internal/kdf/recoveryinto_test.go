package kdf

import (
	"errors"
	"strings"
	"testing"
)

// ParseRecoveryDigitsInto parses into the caller's storage what
// ParseRecoveryDigits answers, and leaves that storage all zeros after every
// refusal, a half-decoded group included (the rename audit of 2026-11-29,
// H3: a typed key is erased by the one who owns its buffer).
func TestParseRecoveryDigitsInto(t *testing.T) {
	r, err := NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	d := r.Digits()
	var dst RecoveryKey
	if err := ParseRecoveryDigitsInto(&dst, strings.ReplaceAll(d, "-", " ")); err != nil || dst != r {
		t.Fatalf("parsed into the buffer: %v", err)
	}
	last := d[:len(d)-1] + string('0'+(d[len(d)-1]-'0'+1)%10) // the last group fails its check
	for _, bad := range []string{"", d[:54], d + "1", strings.ReplaceAll(d, "-", "x"), last} {
		dst = r // a buffer holding a key from before
		err := ParseRecoveryDigitsInto(&dst, bad)
		if !errors.Is(err, ErrRecoveryDigits) {
			t.Fatalf("%q accepted", bad)
		}
		if dst != (RecoveryKey{}) {
			t.Fatalf("a refusal left key material in the buffer (%v)", err)
		}
		if _, werr := ParseRecoveryDigits(bad); werr == nil || werr.Error() != err.Error() {
			t.Fatalf("the two forms disagree: %v, %v", werr, err)
		}
	}
}
