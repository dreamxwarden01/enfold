package keystore

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// Unlock takes a recovery key by pointer, read in place, so that the caller
// who erases it afterwards erases the one copy it handed in (the rename audit
// of 2026-11-29, H3): it opens as the value does, a nil pointer is params,
// and Erase zeroes it.
func TestUnlockTakesARecoveryKeyByPointer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.eks")
	rk := recoveryKey(t)
	u := mustCreate(t, path, RecoverySlot{Key: rk, Label: "paper"}, RecoverySlot{Key: recoveryKey(t), Label: "spare"})
	rid := u.k.Slots()[0].RecipientID
	u.Close()
	u.k.Close()

	k := mustOpen(t, path)
	defer k.Close()
	cred := &RecoveryCredential{Key: rk}
	u, err := k.Unlock(cred)
	if err != nil {
		t.Fatal(err)
	}
	if u.OpenedBy() != rid {
		t.Error("OpenedBy is not the recovery slot")
	}
	u.Close()
	cred.Erase()
	if cred.Key != (kdf.RecoveryKey{}) {
		t.Fatal("Erase left the key")
	}
	if _, err := k.Unlock(cred); !errors.Is(err, ErrVerifier) {
		t.Fatalf("an erased key: %v", err)
	}
	var none *RecoveryCredential
	if _, err := k.Unlock(none); !errors.Is(err, ErrParams) {
		t.Fatalf("a nil pointer: %v", err)
	}
}
