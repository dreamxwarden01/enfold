//go:build windows

package pivcards

import (
	"errors"
	"fmt"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/app"
	"github.com/dreamxwarden01/enfold/internal/piv"
)

// The core's own error, answered by its prompter and carried back by piv
// under a cancel, must reach the core intact: it is what sends a flow
// back to waiting for the key rather than to a cancel.
func TestWrapKeepsTheChain(t *testing.T) {
	err := wrap(fmt.Errorf("%w: %w", piv.ErrCancelled, app.ErrTokenNoCard))
	if !errors.Is(err, app.ErrTokenCancelled) || !errors.Is(err, app.ErrTokenNoCard) {
		t.Fatalf("chain lost: %v", err)
	}
	if wrap(nil) != nil {
		t.Fatal("nil")
	}
	if err := wrap(fmt.Errorf("%w: x", piv.ErrCardReset)); !errors.Is(err, app.ErrTokenReset) {
		t.Fatalf("reset: %v", err)
	}
}

// The three sentinels of FORMAT Revision 3 reach the core as its own, the
// piv error kept in the chain: a card that cannot make the key, a key made
// that reads back unusable, and an agreement answer that is not 48 bytes.
// None of them may become "unsupported", which the screens word as old
// firmware.
func TestWrapMapsTheRevision3Sentinels(t *testing.T) {
	for _, c := range []struct {
		from, to error
	}{
		{piv.ErrCannotGenerate, app.ErrTokenCannotMake},
		{piv.ErrGeneratedUnusable, app.ErrTokenGeneratedUnusable},
		{piv.ErrBadAnswer, app.ErrTokenBadAnswer},
	} {
		err := wrap(fmt.Errorf("%w: detail", c.from))
		if !errors.Is(err, c.to) || !errors.Is(err, c.from) {
			t.Errorf("%v: wrapped as %v", c.from, err)
		}
		if errors.Is(err, app.ErrTokenUnsupported) {
			t.Errorf("%v: wrapped as unsupported", c.from)
		}
	}
}

// A PIN the card cannot hold and a slot Enfold never uses are the core's
// programming errors (ruled 2026-12-10): they reach the core unwrapped, so
// that its classify ends them as its internal failure, and none of them
// becomes "unsupported", which the screens word as old firmware. Only a
// YubiKey older than 5.3 is that.
func TestWrapLeavesTheProgrammingErrorsInternal(t *testing.T) {
	for _, from := range []error{piv.ErrParams, piv.ErrForbiddenSlot} {
		in := fmt.Errorf("%w: detail", from)
		err := wrap(in)
		if err != in {
			t.Errorf("%v: wrapped as %v", from, err)
		}
		if errors.Is(err, app.ErrTokenUnsupported) {
			t.Errorf("%v: wrapped as unsupported", from)
		}
		for _, m := range table {
			if errors.Is(err, m.to) {
				t.Errorf("%v: wrapped as %v", from, m.to)
			}
		}
	}
	if err := wrap(fmt.Errorf("%w: 5.2.7", piv.ErrUnsupported)); !errors.Is(err, app.ErrTokenUnsupported) {
		t.Fatalf("old firmware: %v", err)
	}
}
