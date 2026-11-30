package kdf

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// RecoveryKey is the 128-bit recovery key R (§3.1). Its user-facing form is 48
// digits in 8 groups of 6 (R11).
type RecoveryKey [RecoveryKeySize]byte

// RecoveryKeySize is the recovery key's length: 128 bits (DESIGN.md §5).
const RecoveryKeySize = 16

const (
	recoveryGroups   = 8
	recoveryGroupLen = 6
	recoveryMul      = 11
	recoveryMax      = 65536 * recoveryMul // exclusive bound on a group's value
)

// ErrRecoveryDigits is returned for a string that is not a well-formed
// recovery key: wrong group count, non-digits, a group not divisible by 11 or
// out of range.
var ErrRecoveryDigits = errors.New("kdf: malformed recovery key")

// NewRecoveryKey draws a fresh random R.
func NewRecoveryKey() (RecoveryKey, error) {
	var r RecoveryKey
	if _, err := rand.Read(r[:]); err != nil {
		return RecoveryKey{}, err
	}
	return r, nil
}

// Digits renders R for display (R11): 8 little-endian u16 values, each ×11,
// zero-padded to 6 digits, joined by '-'. The ×11 gives every group a checksum
// property: a single-digit typo is never a multiple of 11.
func (r RecoveryKey) Digits() string {
	var b strings.Builder
	b.Grow(recoveryGroups*recoveryGroupLen + recoveryGroups - 1)
	for i := 0; i < recoveryGroups; i++ {
		if i > 0 {
			b.WriteByte('-')
		}
		v := binary.LittleEndian.Uint16(r[2*i:])
		fmt.Fprintf(&b, "%06d", uint32(v)*recoveryMul)
	}
	return b.String()
}

// ParseRecoveryDigits decodes what the user typed (R23). Any Unicode
// whitespace and any dash — including the en and em dashes that word
// processors substitute for '-' — is ignored, so groups may be separated or
// run together; what is checked is exactly 48 ASCII digits, each group of 6
// below 720896 and divisible by 11. It is ParseRecoveryDigitsInto into a
// value the caller then holds; a caller that erases the key after use parses
// into storage of its own instead.
func ParseRecoveryDigits(s string) (RecoveryKey, error) {
	var r RecoveryKey
	err := ParseRecoveryDigitsInto(&r, s)
	return r, err
}

// ParseRecoveryDigitsInto is ParseRecoveryDigits into dst, storage the caller
// owns and erases when it is done with it (SCOPE.md: every secret buffer the
// application owns is zeroed best-effort). The digits are gathered in a fixed
// array zeroed before it returns, never in a growing buffer the runtime may
// have copied as it grew, and dst is all zeros after a refusal, so that no
// half-decoded key is left behind. The string s itself cannot be erased in
// Go (APP.md §2.2).
func ParseRecoveryDigitsInto(dst *RecoveryKey, s string) error {
	var digits [recoveryGroups * recoveryGroupLen]byte
	defer Zero(digits[:])
	n := 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			if n < len(digits) {
				digits[n] = byte(c)
			}
			n++
		case unicode.IsSpace(c) || c == '-' || c == '‐' || c == '‑' || c == '‒' || c == '–' || c == '—' || c == '−':
		default:
			// Position only: the string is key material, and errors reach logs.
			Zero(dst[:])
			return fmt.Errorf("%w: unexpected character at position %d", ErrRecoveryDigits, n)
		}
	}
	if n != len(digits) {
		Zero(dst[:])
		return fmt.Errorf("%w: %d digits, want %d", ErrRecoveryDigits, n, len(digits))
	}
	for i := 0; i < recoveryGroups; i++ {
		var v uint32
		for _, c := range digits[i*recoveryGroupLen : (i+1)*recoveryGroupLen] {
			v = v*10 + uint32(c-'0')
		}
		if v >= recoveryMax || v%recoveryMul != 0 {
			// Never echo the group: five of its six digits are correct key material.
			Zero(dst[:])
			return fmt.Errorf("%w: group %d fails its check", ErrRecoveryDigits, i+1)
		}
		binary.LittleEndian.PutUint16(dst[2*i:], uint16(v/recoveryMul))
	}
	return nil
}

// Padded is R ‖ sixteen zero bytes: the 32-byte plaintext of a
// recovery_escrow record (§7.6), ready for WrapKey under KWK_secrets.
func (r RecoveryKey) Padded() [KeySize]byte {
	var pt [KeySize]byte
	copy(pt[:], r[:])
	return pt
}

// RecoveryKeyFromPadded is the inverse: a reader takes the first sixteen bytes
// and rejects the record when the tail is not zero (§7.6), which is
// ErrSecretPadding. The tail is compared in constant time — the plaintext is
// key material, and a record that fails this check has already authenticated.
func RecoveryKeyFromPadded(pt [KeySize]byte) (RecoveryKey, error) {
	var r RecoveryKey
	var zero [KeySize - RecoveryKeySize]byte
	if subtle.ConstantTimeCompare(pt[RecoveryKeySize:], zero[:]) != 1 {
		return r, ErrSecretPadding
	}
	copy(r[:], pt[:RecoveryKeySize])
	return r, nil
}
