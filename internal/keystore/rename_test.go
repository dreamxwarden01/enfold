package keystore

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/format"
)

// The tests of RenameSlot (ruled 2026-11-29): a label is inside its record's
// authenticated wrap (§6.1, R14), so a rename is that one record re-wrapped
// under the new label in one commit, the record keeping its identity and
// the vault its key. TestRenameSurvivesACrashAtEachWrite sets commitFault,
// which is package-level, so none of these runs in parallel.

// renameVault is the vault a rename is tried on: a YubiKey and two
// recovery keys, the vault's password on when pass is not empty (a YubiKey
// vault with the switch on, not the C2 state of a standalone password and a
// recovery key, which rename_review_test.go covers) and off otherwise.
type renameVault struct {
	path         string
	u            *Unlocked
	tok          *softToken
	pass         string
	paper, spare RecoverySlot
}

func newRenameVault(t *testing.T, pass string) *renameVault {
	t.Helper()
	v := &renameVault{path: filepath.Join(t.TempDir(), "v.eks"), tok: newToken(t), pass: pass}
	v.paper = RecoverySlot{Key: recoveryKey(t), Label: "Recovery key"}
	v.spare = RecoverySlot{Key: recoveryKey(t), Label: "2"}
	opts := CreateOptions{Slots: []SlotSpec{HardwareSlot{PublicKey: v.tok.PublicKey(), Label: "YubiKey 1234567"}, v.paper, v.spare}}
	if pass != "" {
		opts.Entangle = &Entangle{Password: pass, Argon2: fast}
	}
	v.u = mustCreateWith(t, v.path, opts)
	return v
}

// renameFacts is what a rename must leave as it was: everything but the
// renamed record, the header, the VMK's generation and the escrow records.
type renameFacts struct {
	hdr     format.SlotRegionHeader
	gen     uint64
	records map[[16]byte][]byte
	slots   map[[16]byte]format.SlotRecord
	escrow  map[[16]byte][]byte
	kp      *[32]byte
}

func factsOf(t *testing.T, u *Unlocked) renameFacts {
	t.Helper()
	f := renameFacts{hdr: u.k.hdr, gen: u.k.Generation(), records: map[[16]byte][]byte{}, slots: map[[16]byte]format.SlotRecord{}, escrow: map[[16]byte][]byte{}}
	for _, s := range cloneSlots(u.k.slots) {
		f.records[s.RecipientID] = encRecord(t, s)
		f.slots[s.RecipientID] = s
	}
	for _, s := range u.k.reg.SecretsOfKind(format.SecretRecoveryEscrow) {
		f.escrow[s.ID] = append(append([]byte(nil), s.Nonce[:]...), s.Ciphertext[:]...)
	}
	if kp := u.kp(); kp != nil {
		c := *kp
		f.kp = &c
	}
	return f
}

// requireRenamed checks one landed rename of rid to label against the facts
// before it: one commit, the record re-wrapped with its identity kept, every
// other record and every escrow record byte-identical, the header, the
// generation and K_P as they were.
func requireRenamed(t *testing.T, u *Unlocked, before renameFacts, seq uint64, rid [16]byte, label string) {
	t.Helper()
	if u.k.sb.Seq != seq+1 {
		t.Fatalf("seq %d after %d: not one commit", u.k.sb.Seq, seq)
	}
	after := factsOf(t, u)
	if after.hdr != before.hdr || after.gen != before.gen || u.gen != before.gen {
		t.Fatalf("the header or the generation moved: %+v gen %d, was %+v gen %d", after.hdr, after.gen, before.hdr, before.gen)
	}
	if (after.kp == nil) != (before.kp == nil) || (after.kp != nil && *after.kp != *before.kp) {
		t.Fatal("K_P changed")
	}
	if len(after.records) != len(before.records) || len(after.escrow) != len(before.escrow) {
		t.Fatalf("%d records and %d escrow records, were %d and %d", len(after.records), len(after.escrow), len(before.records), len(before.escrow))
	}
	for id, b := range before.records {
		if id == rid {
			continue
		}
		if !bytes.Equal(after.records[id], b) {
			t.Fatalf("record %x changed", id)
		}
	}
	for id, b := range before.escrow {
		if !bytes.Equal(after.escrow[id], b) {
			t.Fatalf("the escrow record of %x changed", id)
		}
	}
	old := before.slots[rid]
	var now format.SlotRecord
	for _, s := range u.k.slots {
		if s.RecipientID == rid {
			now = s
		}
	}
	if now.Label != label || now.RecipientID != rid || now.CreatedAt != old.CreatedAt || now.State != old.State || now.Type != old.Type ||
		!bytes.Equal(now.SlotPubkey, old.SlotPubkey) || !bytes.Equal(now.MLKEMEK, old.MLKEMEK) || now.KeySource != old.KeySource {
		t.Fatalf("the renamed record lost its identity: %+v, was %+v", now, old)
	}
	if bytes.Equal(now.EPK, old.EPK) || now.WrapNonce == old.WrapNonce || now.WrappedVMK == old.WrappedVMK {
		t.Fatal("the renamed record was not re-wrapped")
	}
}

// requireOpens reopens the file and checks that every credential still opens
// it at the generation it had, the labels being what the file says.
func (v *renameVault) requireOpens(t *testing.T, gen uint64, labels map[string]bool) {
	t.Helper()
	k := mustOpen(t, v.path)
	defer k.Close()
	unlockIs(t, k, HardwareCredential{Token: v.tok, Password: v.pass}, gen, nil, "the YubiKey")
	unlockIs(t, k, RecoveryCredential{Key: v.paper.Key}, gen, nil, "the first recovery key")
	unlockIs(t, k, RecoveryCredential{Key: v.spare.Key}, gen, nil, "the second recovery key")
	got := map[string]bool{}
	for _, s := range k.Slots() {
		got[s.Label] = true
	}
	for l := range labels {
		if !got[l] {
			t.Fatalf("no slot labelled %q after the reopen: %v", l, got)
		}
	}
}

func ridOfLabel(t *testing.T, u *Unlocked, label string) [16]byte {
	t.Helper()
	return recordOf(t, u.k, label).RecipientID
}

func TestRenameSlotRewrapsTheOneRecord(t *testing.T) {
	for name, pass := range map[string]string{"the switch on": "the vault's own words", "the switch off": ""} {
		t.Run(name, func(t *testing.T) {
			v := newRenameVault(t, pass)
			u := v.u
			n := countArgon2(t)
			calls := v.tok.calls

			// The YubiKey, re-wrapped offline: no token, no password.
			yk := ridOfLabel(t, u, "YubiKey 1234567")
			before, seq := factsOf(t, u), u.k.sb.Seq
			if err := u.RenameSlot(yk, "Desk"); err != nil {
				t.Fatal(err)
			}
			requireRenamed(t, u, before, seq, yk, "Desk")

			// A recovery key, from its stored public halves: the escrow
			// still reveals the very key, and the key still opens its slot.
			spare := ridOfLabel(t, u, "2")
			before, seq = factsOf(t, u), u.k.sb.Seq
			if err := u.RenameSlot(spare, "Recovery key"); err != nil {
				t.Fatal(err)
			}
			requireRenamed(t, u, before, seq, spare, "Recovery key")
			rk, err := u.RecoveryKey(spare)
			if err != nil || rk != v.spare.Key {
				t.Fatalf("the escrow after the rename: %v", err)
			}
			if *n != 0 || v.tok.calls != calls {
				t.Fatalf("%d Argon2id derivations and %d token calls for two renames", *n, v.tok.calls-calls)
			}
			if !u.k.RetireOwed() {
				t.Fatal("a rename owes no retirement: the losing copy holds the old label")
			}
			if err := u.Retire(); err != nil {
				t.Fatal(err)
			}
			gen := u.k.Generation()
			u.Close()
			u.k.Close()
			v.requireOpens(t, gen, map[string]bool{"Desk": true, "Recovery key": true})
		})
	}
}

func TestRenameSlotRefusesBeforeAnything(t *testing.T) {
	v := newRenameVault(t, "the vault's own words")
	u := v.u
	pw, _ := passwordVault(t, filepath.Join(t.TempDir(), "p.eks"), "")
	before, pwBefore := snapshot(t, v.path), snapshot(t, pw.k.path)
	n := countArgon2(t)
	yk := ridOfLabel(t, u, "YubiKey 1234567")
	if err := u.RenameSlot([16]byte{9}, "Desk"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown ID: %v", err)
	}
	if err := pw.RenameSlot(passwordRID(t, pw), "Words"); !errors.Is(err, ErrParams) {
		t.Fatalf("the standalone password: %v", err)
	}
	for what, label := range longLabels {
		if err := u.RenameSlot(yk, label); !errors.Is(err, ErrParams) {
			t.Fatalf("a label %s: %v", what, err)
		}
	}
	seq := u.k.sb.Seq
	if err := u.RenameSlot(yk, "YubiKey 1234567"); err != nil || u.k.sb.Seq != seq {
		t.Fatalf("the label it has: %v, seq %d after %d", err, u.k.sb.Seq, seq)
	}
	// A region filled by long labels, as a file written elsewhere may carry
	// within the format's 65,535 bytes: no room for one byte more.
	used := format.MinSlotRegionLen
	for i := range u.k.slots {
		used += len(encRecord(t, u.k.slots[i]))
	}
	extra := format.SlotRegionSize - used
	for i := range u.k.slots {
		if u.k.slots[i].RecipientID == yk {
			continue
		}
		add := min(extra, format.MaxLabelBytes-len(u.k.slots[i].Label))
		u.k.slots[i].Label += strings.Repeat("y", add)
		extra -= add
	}
	if extra != 0 {
		t.Fatalf("%d bytes left over", extra)
	}
	if err := u.RenameSlot(yk, "YubiKey 12345678"); !errors.Is(err, ErrFull) {
		t.Fatalf("one byte more than the region holds: %v", err)
	}
	if err := admitRename(u.k.slots, 0, "YubiKey 123456"); err != nil {
		t.Fatalf("one byte fewer: %v", err)
	}
	if *n != 0 || !bytes.Equal(snapshot(t, v.path), before) || !bytes.Equal(snapshot(t, pw.k.path), pwBefore) {
		t.Fatalf("%d Argon2id derivations; a refused rename changed a file", *n)
	}
}

// A crash before each write of the rename's commit leaves the file as it
// was, and one after the flip leaves it renamed: whichever it opens to, it
// opens with every credential, the YubiKey's included.
func TestRenameSurvivesACrashAtEachWrite(t *testing.T) {
	for _, step := range []string{"region", "registry", "sync", "superblock", "flipsync"} {
		t.Run(step, func(t *testing.T) {
			v := newRenameVault(t, "the vault's own words")
			yk := ridOfLabel(t, v.u, "YubiKey 1234567")
			gen := v.u.k.Generation()
			restore := SetCommitFault(func(s string) error {
				if s == step {
					return errors.New("power lost")
				}
				return nil
			})
			err := v.u.RenameSlot(yk, "Desk")
			restore()
			if err == nil {
				t.Fatal("the fault did not fail the commit")
			}
			v.u.Close()
			v.u.k.Close()
			want := "YubiKey 1234567"
			if step == "flipsync" {
				want = "Desk" // the superblock reached the file before the fault
			}
			v.requireOpens(t, gen, map[string]bool{want: true})
		})
	}
}
