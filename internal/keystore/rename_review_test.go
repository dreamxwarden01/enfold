package keystore

import (
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// The review's own tests of RenameSlot (the core review of 2026-11-29): what
// the builder's rename_test.go does not show. Each record is opened on its
// own (openSlot), so that "the same credential and no other" is said of the
// renamed record and not of the vault, which another record would open. One
// of them sets commitFault, so none runs in parallel.

// openRecord opens one record of the live set with c, under the K_P the
// registry keeps (nil while the switch is off).
func openRecord(t *testing.T, u *Unlocked, rid [16]byte, c Credential, kp *[32]byte) ([32]byte, uint64, error) {
	t.Helper()
	for i := range u.k.slots {
		if u.k.slots[i].RecipientID == rid {
			return openSlot(&u.k.slots[i], c, kp, u.k.sb.VaultID)
		}
	}
	t.Fatalf("no record %x", rid)
	return [32]byte{}, 0, nil
}

// 1. The renamed record opens with exactly what opened it before: a YubiKey's
// with that token and the vault's K_P while the switch is on, and with
// neither half alone; a recovery key's with its own key and not the other's.
// The old wrap does not open under the new label, nor the new under the old:
// the label is inside the AAD, so nothing but a re-wrap renames.
func TestRenameReviewTheRecordOpensWithItsOwnCredentialAndNoOther(t *testing.T) {
	for name, pass := range map[string]string{"the switch on": "the vault's own words", "the switch off": ""} {
		t.Run(name, func(t *testing.T) {
			v := newRenameVault(t, pass)
			u := v.u
			vaultID := u.k.sb.VaultID
			yk, spare, paper := ridOfLabel(t, u, "YubiKey 1234567"), ridOfLabel(t, u, "2"), ridOfLabel(t, u, "Recovery key")
			oldYK, oldSpare := recordOf(t, u.k, "YubiKey 1234567"), recordOf(t, u.k, "2")
			if err := u.RenameSlot(yk, "Desk"); err != nil {
				t.Fatal(err)
			}
			if err := u.RenameSlot(spare, "Paper in the safe"); err != nil {
				t.Fatal(err)
			}
			kp, err := u.entangleKey()
			if err != nil {
				t.Fatal(err)
			}
			if (kp != nil) != (pass != "") {
				t.Fatalf("K_P held %v with the switch %q", kp != nil, name)
			}
			want := u.vmk()

			// The YubiKey's record.
			vmk, gen, err := openRecord(t, u, yk, HardwareCredential{Token: v.tok}, kp)
			if err != nil || vmk != want || gen != u.gen {
				t.Fatalf("the renamed YubiKey's record with its token: %v, generation %d", err, gen)
			}
			if _, _, err := openRecord(t, u, yk, HardwareCredential{Token: newToken(t)}, kp); !errors.Is(err, ErrNoSlot) {
				t.Fatalf("another token: %v, want ErrNoSlot", err)
			}
			if pass != "" {
				// Wrapped with K_P: the token alone (pre = H) does not open it,
				// and neither does another K_P.
				if _, _, err := openRecord(t, u, yk, HardwareCredential{Token: v.tok}, nil); !errors.Is(err, ErrAuth) {
					t.Fatalf("the token without K_P on a vault whose switch is on: %v, want ErrAuth", err)
				}
				other := *kp
				other[0] ^= 1
				if _, _, err := openRecord(t, u, yk, HardwareCredential{Token: v.tok}, &other); !errors.Is(err, ErrAuth) {
					t.Fatalf("the token with another K_P: %v, want ErrAuth", err)
				}
			} else {
				// Wrapped without K_P: a K_P does not open it.
				var some [32]byte
				some[5] = 9
				if _, _, err := openRecord(t, u, yk, HardwareCredential{Token: v.tok}, &some); !errors.Is(err, ErrAuth) {
					t.Fatalf("the token with a K_P on a vault whose switch is off: %v, want ErrAuth", err)
				}
			}

			// The recovery key's record.
			vmk, gen, err = openRecord(t, u, spare, RecoveryCredential{Key: v.spare.Key}, kp)
			if err != nil || vmk != want || gen != u.gen {
				t.Fatalf("the renamed recovery record with its key: %v", err)
			}
			if _, _, err := openRecord(t, u, spare, RecoveryCredential{Key: v.paper.Key}, kp); !errors.Is(err, ErrVerifier) {
				t.Fatalf("the other recovery key on the renamed record: %v, want ErrVerifier", err)
			}
			if _, _, err := openRecord(t, u, paper, RecoveryCredential{Key: v.spare.Key}, kp); !errors.Is(err, ErrVerifier) {
				t.Fatalf("the renamed key on the other record: %v, want ErrVerifier", err)
			}
			// Each escrow is still its own record's.
			for rid, key := range map[[16]byte]kdf.RecoveryKey{spare: v.spare.Key, paper: v.paper.Key} {
				if got, err := u.RecoveryKey(rid); err != nil || got != key {
					t.Fatalf("the escrow of %x: %v", rid, err)
				}
			}

			// The label is inside the wrap: the old wrap under the new label
			// and the new wrap under the old label both fail to open.
			nowYK, nowSpare := recordOf(t, u.k, "Desk"), recordOf(t, u.k, "Paper in the safe")
			splice := oldYK
			splice.Label = "Desk"
			if _, _, err := openSlot(&splice, HardwareCredential{Token: v.tok}, kp, vaultID); !errors.Is(err, ErrAuth) {
				t.Fatalf("the old wrap under the new label: %v, want ErrAuth", err)
			}
			splice = nowYK
			splice.Label = "YubiKey 1234567"
			if _, _, err := openSlot(&splice, HardwareCredential{Token: v.tok}, kp, vaultID); !errors.Is(err, ErrAuth) {
				t.Fatalf("the new wrap under the old label: %v, want ErrAuth", err)
			}
			splice = oldSpare
			splice.Label = "Paper in the safe"
			if _, _, err := openSlot(&splice, RecoveryCredential{Key: v.spare.Key}, kp, vaultID); !errors.Is(err, ErrAuth) {
				t.Fatalf("the old recovery wrap under the new label: %v, want ErrAuth", err)
			}
			splice = nowSpare
			splice.Label = "2"
			if _, _, err := openSlot(&splice, RecoveryCredential{Key: v.spare.Key}, kp, vaultID); !errors.Is(err, ErrAuth) {
				t.Fatalf("the new recovery wrap under the old label: %v, want ErrAuth", err)
			}
			// The old records, as they were, opened the same VMK: the rename
			// changed no key.
			if vmk, gen, err := openSlot(&oldYK, HardwareCredential{Token: v.tok}, kp, vaultID); err != nil || vmk != want || gen != u.gen {
				t.Fatalf("the record of before no longer opens the same VMK: %v", err)
			}
			if kp != nil {
				kdf.Zero(kp[:])
			}
		})
	}
}

// 2. A rename moves nothing of the registry but the region's hash and the
// date: the whole secrets section (the entangled_key, every vmk_history
// record, both escrows) byte for byte, the identity key, the device, and the
// archive records; an archive key still unwraps.
func TestRenameReviewLeavesTheRegistryAsItWas(t *testing.T) {
	v := newRenameVault(t, "the vault's own words")
	u := v.u
	x, key := addArchive(t, u)
	for i := 0; i < 2; i++ { // two retired generations in the history
		if err := u.Rotate(); err != nil {
			t.Fatal(err)
		}
		if err := u.Retire(); err != nil {
			t.Fatal(err)
		}
	}
	if got := historyGenerations(u.k.reg); !reflect.DeepEqual(got, []uint64{1, 2}) {
		t.Fatalf("the fixture's history: %v", got)
	}
	type regFacts struct {
		secrets  []format.SecretRecord
		identity [format.WrappedKeySize]byte
		nonce    [format.NonceSize]byte
		device   [16]byte
		archives []byte
	}
	facts := func() regFacts {
		g := u.k.reg
		f := regFacts{secrets: append([]format.SecretRecord(nil), g.Secrets...), identity: g.WrappedIdentityKey, nonce: g.IdentityNonce, device: g.DeviceID}
		for i := range g.Archives {
			f.archives = append(f.archives, g.Archives[i].ArchiveID[:]...)
			for _, ver := range g.Archives[i].Versions {
				f.archives = append(f.archives, ver.WrappedArchiveKey[:]...)
				f.archives = append(f.archives, ver.WrapNonce[:]...)
			}
		}
		return f
	}
	before, hash := facts(), u.k.reg.SlotRegionHash
	if len(before.secrets) != 5 { // kind 1 twice, kind 2, kind 3 twice
		t.Fatalf("the fixture's secrets section holds %d records", len(before.secrets))
	}
	for _, r := range []struct {
		from, to string
	}{{"YubiKey 1234567", "Desk"}, {"2", "Recovery key"}, {"Desk", "D"}} {
		if err := u.RenameSlot(ridOfLabel(t, u, r.from), r.to); err != nil {
			t.Fatalf("%s to %s: %v", r.from, r.to, err)
		}
		if !reflect.DeepEqual(facts(), before) {
			t.Fatalf("renaming %s moved something of the registry", r.from)
		}
		if u.k.reg.SlotRegionHash == hash {
			t.Fatal("the region's hash did not follow the rename")
		}
		hash = u.k.reg.SlotRegionHash
		if err := u.k.reg.VerifySlotRegion(u.k.region); err != nil {
			t.Fatalf("the registry does not vouch for the renamed region: %v", err)
		}
		if err := u.Retire(); err != nil {
			t.Fatal(err)
		}
	}
	requireArchiveKey(t, u, x, key)
	gen := u.k.Generation()
	u.Close()
	u.k.Close()
	k := mustOpen(t, v.path)
	if !reflect.DeepEqual(historyGenerations(mustUnlockReg(t, k, v.paper.Key)), []uint64{1, 2}) {
		t.Fatal("the history did not survive the reopen")
	}
	unlockIs(t, k, HardwareCredential{Token: v.tok, Password: v.pass}, gen, nil, "the YubiKey after three renames")
	unlockIs(t, k, RecoveryCredential{Key: v.spare.Key}, gen, nil, "the renamed recovery key")
}

// mustUnlockReg unlocks with a recovery key and returns the registry read.
func mustUnlockReg(t *testing.T, k *Keystore, rk kdf.RecoveryKey) *format.Registry {
	t.Helper()
	u, err := k.Unlock(RecoveryCredential{Key: rk})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	if u.Tampered() != nil {
		t.Fatalf("the reopened file is tampered: %v", u.Tampered())
	}
	return u.Registry()
}

// 3. The C2-style vault: a standalone password and a recovery key with the
// switch on and a K_P kept beside them (trade_test.go's passwordVault). Its
// recovery key is renamed with the header, the entangled_key record and the
// password's record byte for byte; the password's own record is refused.
func TestRenameReviewOnTheC2StyleVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c2.eks")
	u, rk := passwordVault(t, path, "words kept beside the password")
	n := countArgon2(t)
	hdr := u.k.hdr
	if !hdr.Entangle {
		t.Fatal("the fixture's switch is off")
	}
	kpRec := *u.k.reg.Secret(format.SecretEntangledKey, [16]byte{})
	pwRec := encRecord(t, recordOf(t, u.k, "Password"))
	paper := ridOfLabel(t, u, "paper")
	escrow := *u.k.reg.Secret(format.SecretRecoveryEscrow, paper)
	seq := u.k.sb.Seq
	if err := u.RenameSlot(passwordRID(t, u), "Words"); !errors.Is(err, ErrParams) || u.k.sb.Seq != seq {
		t.Fatalf("the password's record: %v", err)
	}
	if err := u.RenameSlot(paper, "Recovery key"); err != nil {
		t.Fatal(err)
	}
	if u.k.sb.Seq != seq+1 || u.k.hdr != hdr {
		t.Fatalf("seq %d after %d, header %+v", u.k.sb.Seq, seq, u.k.hdr)
	}
	if got := *u.k.reg.Secret(format.SecretEntangledKey, [16]byte{}); got != kpRec {
		t.Fatal("the entangled_key record changed")
	}
	if got := *u.k.reg.Secret(format.SecretRecoveryEscrow, paper); got != escrow {
		t.Fatal("the escrow record changed")
	}
	if !bytes.Equal(encRecord(t, recordOf(t, u.k, "Password")), pwRec) {
		t.Fatal("the password's record changed")
	}
	if *n != 0 {
		t.Fatalf("%d Argon2id derivations for a rename on a password vault", *n)
	}
	if err := u.Retire(); err != nil {
		t.Fatal(err)
	}
	gen := u.k.Generation()
	u.Close()
	u.k.Close()
	k := mustOpen(t, path)
	if !k.Entangled() {
		t.Fatal("the switch went off with the rename")
	}
	unlockIs(t, k, PasswordCredential{Password: tradeWords}, gen, nil, "the password")
	unlockIs(t, k, RecoveryCredential{Key: rk}, gen, nil, "the renamed recovery key")
	if recordOf(t, k, "Recovery key").RecipientID != paper {
		t.Fatal("the name went to another record")
	}
}

// 4. A handle that may not write the region renames nothing: tampered,
// stale, closed; and a record that is not an active one is not found, an
// all-zero ID and a retired record included.
func TestRenameReviewRefusesAHandleOrARecordThatCannotBeRenamed(t *testing.T) {
	t.Run("tampered", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "t.eks")
		u, k := tamperedVault(t, path)
		before := snapshot(t, path)
		for _, s := range k.Slots() {
			if s.Type != format.SlotRecovery {
				continue
			}
			if err := u.RenameSlot(s.RecipientID, "renamed"); !errors.Is(err, ErrTampered) {
				t.Fatalf("a rename on a tampered region: %v", err)
			}
			// The equal label too: the freeze answers before anything is compared.
			if err := u.RenameSlot(s.RecipientID, s.Label); !errors.Is(err, ErrTampered) {
				t.Fatalf("the label it has, on a tampered region: %v", err)
			}
		}
		if !bytes.Equal(snapshot(t, path), before) {
			t.Fatal("a refused rename wrote the file")
		}
	})
	t.Run("stale and closed", func(t *testing.T) {
		v := newRenameVault(t, "")
		u2, err := v.u.k.Unlock(RecoveryCredential{Key: v.paper.Key})
		if err != nil {
			t.Fatal(err)
		}
		defer u2.Close()
		yk := ridOfLabel(t, v.u, "YubiKey 1234567")
		if err := v.u.Rotate(); err != nil {
			t.Fatal(err)
		}
		seq := v.u.k.sb.Seq
		if err := u2.RenameSlot(yk, "Desk"); !errors.Is(err, ErrStale) {
			t.Fatalf("a handle a rotation left behind: %v", err)
		}
		u2.Close()
		if err := u2.RenameSlot(yk, "Desk"); !errors.Is(err, ErrClosed) {
			t.Fatalf("a closed handle: %v", err)
		}
		if v.u.k.sb.Seq != seq {
			t.Fatal("a refused rename committed")
		}
	})
	t.Run("not an active record", func(t *testing.T) {
		v := newRenameVault(t, "")
		u := v.u
		before := snapshot(t, v.path)
		if err := u.RenameSlot([16]byte{}, "Desk"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("the all-zero ID: %v", err)
		}
		// A retired record (nothing in Enfold writes one; the reader takes it).
		spare := ridOfLabel(t, u, "2")
		for i := range u.k.slots {
			if u.k.slots[i].RecipientID == spare {
				u.k.slots[i].State = format.SlotRetired
			}
		}
		if err := u.RenameSlot(spare, "Desk"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("a retired record: %v", err)
		}
		if !bytes.Equal(snapshot(t, v.path), before) {
			t.Fatal("a refused rename wrote the file")
		}
	})
}

// 5. The old name leaves the file with the retirement: after the rename the
// losing copy still holds it (the file is owed), and after Retire neither
// the old label nor the old wrap is anywhere in the file's bytes.
func TestRenameReviewTheOldNameIsRetired(t *testing.T) {
	v := newRenameVault(t, "the vault's own words")
	u := v.u
	const first, second = "Review-name-of-before-9471", "Review-name-of-after-2286"
	yk := ridOfLabel(t, u, "YubiKey 1234567")
	if err := u.RenameSlot(yk, first); err != nil {
		t.Fatal(err)
	}
	if err := u.Retire(); err != nil {
		t.Fatal(err)
	}
	old := recordOf(t, u.k, first)
	if err := u.RenameSlot(yk, second); err != nil {
		t.Fatal(err)
	}
	b := snapshot(t, v.path)
	if !u.k.RetireOwed() || !bytes.Contains(b, []byte(first)) || !bytes.Contains(b, old.WrappedVMK[:]) {
		t.Fatal("before the retirement the losing copy should still hold the old record, and the file be owed")
	}
	if err := u.Retire(); err != nil {
		t.Fatal(err)
	}
	b = snapshot(t, v.path)
	if u.k.RetireOwed() || bytes.Contains(b, []byte(first)) || bytes.Contains(b, old.WrappedVMK[:]) || bytes.Contains(b, old.EPK) {
		t.Fatal("the retired file still holds the old name or the old wrap")
	}
	if n := bytes.Count(b, []byte(second)); n != 2 {
		t.Fatalf("the new name is in the file %d times, want 2 (the two region copies)", n)
	}
	requireClean(t, v.path, "after the rename's retirement")
}

// 6. K_P comes from the live registry: another handle over the same file
// changed the vault's password since this one opened, at the same
// generation, so this handle is not stale and its own copy of K_P is old.
// A YubiKey renamed through it is wrapped with the new K_P, never the old.
func TestRenameReviewWrapsWithTheKPTheFileKeepsNow(t *testing.T) {
	v := newRenameVault(t, "the old words")
	u := v.u
	u2, err := u.k.Unlock(RecoveryCredential{Key: v.paper.Key})
	if err != nil {
		t.Fatal(err)
	}
	defer u2.Close()
	if err := u2.ChangeEntangledPassword(Entangle{Password: "the new words", Argon2: fast}); err != nil {
		t.Fatal(err)
	}
	if err := u.RenameSlot(ridOfLabel(t, u, "YubiKey 1234567"), "Desk"); err != nil {
		t.Fatal(err)
	}
	gen := u.k.Generation()
	u2.Close()
	u.Close()
	u.k.Close()
	k := mustOpen(t, v.path)
	unlockIs(t, k, HardwareCredential{Token: v.tok, Password: "the new words"}, gen, nil, "the renamed YubiKey with the new words")
	unlockIs(t, k, HardwareCredential{Token: v.tok, Password: "the old words"}, 0, ErrAuth, "the renamed YubiKey with the old words")
}

// 7. What follows a rename finds the renamed records as any others: a
// backup carries the new name and its key opens it; a rotation re-wraps
// them under their names; a removal of the renamed recovery key drops its
// escrow; and a renamed record cannot take another's identity (two records
// may share a name, never an ID or a key).
func TestRenameReviewThenTheOtherChanges(t *testing.T) {
	v := newRenameVault(t, "the vault's own words")
	u := v.u
	yk, spare, paper := ridOfLabel(t, u, "YubiKey 1234567"), ridOfLabel(t, u, "2"), ridOfLabel(t, u, "Recovery key")
	// Both recovery keys under one name, and the YubiKey under it too.
	for _, rid := range [][16]byte{spare, yk} {
		if err := u.RenameSlot(rid, "Recovery key"); err != nil {
			t.Fatal(err)
		}
	}
	ids, pubs := map[[16]byte]bool{}, map[string]bool{}
	for _, s := range u.k.slots {
		if s.Label != "Recovery key" {
			t.Fatalf("a record named %q", s.Label)
		}
		ids[s.RecipientID], pubs[string(s.SlotPubkey)] = true, true
	}
	if len(ids) != 3 || len(pubs) != 3 {
		t.Fatalf("%d IDs and %d keys among 3 records of one name", len(ids), len(pubs))
	}
	if err := u.Retire(); err != nil {
		t.Fatal(err)
	}
	// A backup.
	backup := filepath.Join(t.TempDir(), "backup.eks")
	if err := u.Export(backup); err != nil {
		t.Fatal(err)
	}
	bk := mustOpen(t, backup)
	unlockIs(t, bk, RecoveryCredential{Key: v.spare.Key}, u.gen, nil, "the backup with the renamed key")
	for _, s := range bk.Slots() {
		if s.Label != "Recovery key" || s.Type != format.SlotRecovery {
			t.Fatalf("the backup holds %+v", s)
		}
	}
	// A rotation.
	if err := u.Rotate(); err != nil {
		t.Fatal(err)
	}
	if err := u.Retire(); err != nil {
		t.Fatal(err)
	}
	kp, err := u.entangleKey()
	if err != nil {
		t.Fatal(err)
	}
	defer kdf.Zero(kp[:])
	if _, gen, err := openRecord(t, u, yk, HardwareCredential{Token: v.tok}, kp); err != nil || gen != 2 {
		t.Fatalf("the renamed YubiKey after a rotation: %v, generation %d", err, gen)
	}
	if got, err := u.RecoveryKey(spare); err != nil || got != v.spare.Key {
		t.Fatalf("the renamed key's escrow after a rotation: %v", err)
	}
	// A removal of the renamed recovery key: its escrow goes with it, the
	// other's stays.
	if err := u.RemoveSlot(spare); err != nil {
		t.Fatal(err)
	}
	if u.k.reg.Secret(format.SecretRecoveryEscrow, spare) != nil || u.k.reg.Secret(format.SecretRecoveryEscrow, paper) == nil {
		t.Fatal("the escrow records after the removal")
	}
	// The removed record is not renamed back into being.
	if err := u.RenameSlot(spare, "Again"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed record: %v", err)
	}
	if len(u.k.Slots()) != 2 {
		t.Fatalf("%d records after the removal", len(u.k.Slots()))
	}
}

// 8. A crash at each write of a recovery record's rename, the trim's and
// the scrub's included: the file opens old before the flip and new after
// it, with every credential either way, and the escrow reveals the renamed
// record's own key in both.
func TestRenameReviewARecoveryKeysRenameSurvivesACrash(t *testing.T) {
	for _, step := range []string{"region", "registry", "sync", "superblock", "flipsync", "trim", "scrub", "scrubsync"} {
		t.Run(step, func(t *testing.T) {
			quietLog(t)
			v := newRenameVault(t, "the vault's own words")
			spare := ridOfLabel(t, v.u, "2")
			gen := v.u.k.Generation()
			restore := SetCommitFault(func(s string) error {
				if s == step {
					return errors.New("power lost")
				}
				return nil
			})
			err := v.u.RenameSlot(spare, "Paper")
			restore()
			landed := step == "flipsync" || step == "trim" || step == "scrub" || step == "scrubsync"
			if (step == "trim" || step == "scrub" || step == "scrubsync") != (err == nil) {
				t.Fatalf("the fault at %s: %v", step, err)
			}
			v.u.Close()
			v.u.k.Close()
			want := "2"
			if landed {
				want = "Paper"
			}
			v.requireOpens(t, gen, map[string]bool{want: true, "YubiKey 1234567": true, "Recovery key": true})
			k := mustOpen(t, v.path)
			u, err := k.Unlock(HardwareCredential{Token: v.tok, Password: v.pass})
			if err != nil {
				t.Fatal(err)
			}
			defer u.Close()
			if u.Tampered() != nil {
				t.Fatalf("the file after the crash is tampered: %v", u.Tampered())
			}
			if recordOf(t, k, want).RecipientID != spare {
				t.Fatal("the name is on another record")
			}
			if got, err := u.RecoveryKey(spare); err != nil || got != v.spare.Key {
				t.Fatalf("the escrow after the crash: %v", err)
			}
			// The file can be written again and retired, whichever state won.
			if err := u.RenameSlot(spare, "After the crash"); err != nil {
				t.Fatal(err)
			}
			if err := u.Retire(); err != nil {
				t.Fatal(err)
			}
			if k.RetireOwed() {
				t.Fatal("the file is still owed")
			}
		})
	}
}

// 9. The label's bound is the house's 120 characters whatever their width,
// and the order of the refusals is the one the record gives: the handle,
// the record, the password's record, the label, the room, and only then the
// equal label.
func TestRenameReviewTheLabelsBoundAndTheOrder(t *testing.T) {
	v := newRenameVault(t, "")
	u := v.u
	yk := ridOfLabel(t, u, "YubiKey 1234567")
	wide := strings.Repeat("\U0001F511", MaxLabelChars) // 120 characters of four bytes
	if err := u.RenameSlot(yk, wide); err != nil {
		t.Fatalf("120 four-byte characters: %v", err)
	}
	if err := u.RenameSlot(yk, wide+"x"); !errors.Is(err, ErrParams) {
		t.Fatalf("121 characters: %v", err)
	}
	if err := u.RenameSlot(yk, ""); err != nil {
		t.Fatalf("an empty label is the keystore's to take (the core names the default): %v", err)
	}
	if recordOf(t, u.k, "").RecipientID != yk {
		t.Fatal("the empty label went to another record")
	}
	// An unknown ID with a bad label: the record first.
	if err := u.RenameSlot([16]byte{7}, wide+"x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown ID and a bad label: %v, want ErrNotFound first", err)
	}
}
