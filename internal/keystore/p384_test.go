package keystore

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// The tests of FORMAT Revision 3 at the keystore (ruled 2026-12-07): a
// hardware slot is on P-384 (R42), its token answers 48 bytes (R5), the
// preflight's stand-in is P-384's base point at a real record's size, and a
// Revision 2 region is refused whole.

// p256Point is a valid P-256 public key, 65 bytes: Revision 2's hardware
// curve, which no P-384 check may take for a key of its own.
func p256Point(t testing.TB) []byte {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k.PublicKey().Bytes()
}

// hardwareRecords asserts that every non-empty hardware record of k is on
// P-384 with two 97-byte points on the curve (R42), and returns them.
func hardwareRecords(t *testing.T, k *Keystore) []format.SlotRecord {
	t.Helper()
	var out []format.SlotRecord
	for _, s := range k.slots {
		if s.State == format.SlotEmpty || s.Type != format.SlotExternalECDH {
			continue
		}
		if s.Curve != format.CurveP384 || len(s.EPK) != format.P384PubSize || len(s.SlotPubkey) != format.P384PubSize {
			t.Fatalf("a hardware record on curve %d with keys of %d and %d bytes", s.Curve, len(s.EPK), len(s.SlotPubkey))
		}
		if _, err := ecdh.P384().NewPublicKey(s.EPK); err != nil {
			t.Fatalf("epk: %v", err)
		}
		if _, err := ecdh.P384().NewPublicKey(s.SlotPubkey); err != nil {
			t.Fatalf("slot_pubkey: %v", err)
		}
		out = append(out, s)
	}
	return out
}

func allZeroBytes(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// The preflight's stand-in is P-384's base point, 97 bytes, on CurveP384,
// and its record encodes to exactly the size of the record the commit
// writes for a real token with the same label: 402 bytes at R18's 19-byte
// label, 383 with none.
func TestTheStandInIsAP384RecordOfTheRealSize(t *testing.T) {
	var one [48]byte
	one[47] = 1
	g, err := ecdh.P384().NewPrivateKey(one[:])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(standInPoint, g.PublicKey().Bytes()) || len(standInPoint) != format.P384PubSize {
		t.Fatalf("the stand-in is not P-384's base point: %x", standInPoint)
	}
	for _, c := range []struct {
		label string
		size  int
	}{
		{"YubiKey 5C — desk", 402},
		{"", 383},
	} {
		stand, err := standIn(HardwareSlot{Label: c.label})
		if err != nil {
			t.Fatal(err)
		}
		if stand.Curve != format.CurveP384 {
			t.Fatalf("the stand-in's curve: %d", stand.Curve)
		}
		sb, err := stand.Encode()
		if err != nil {
			t.Fatal(err)
		}
		u := mustCreate(t, filepath.Join(t.TempDir(), "v.eks"), HardwareSlot{PublicKey: newToken(t).PublicKey(), Label: c.label}, RecoverySlot{Key: recoveryKey(t)})
		recs := hardwareRecords(t, u.k)
		if len(recs) != 1 {
			t.Fatalf("%d hardware records", len(recs))
		}
		rb, err := recs[0].Encode()
		if err != nil {
			t.Fatal(err)
		}
		if len(sb) != c.size || len(rb) != c.size {
			t.Fatalf("label %q: the stand-in's record %d bytes, the real one %d, want %d", c.label, len(sb), len(rb), c.size)
		}
	}
}

// A P-256 key, Revision 2's, is refused wherever a token's key enters:
// Create, AddSlot, its preflight and the trade's (TestTradePasswordForToken
// holds the trade itself), each with ErrParams and nothing written.
func TestAP256KeyIsNoToken(t *testing.T) {
	p256 := p256Point(t)
	if _, err := Create(filepath.Join(t.TempDir(), "c.eks"), CreateOptions{Slots: []SlotSpec{HardwareSlot{PublicKey: p256}, RecoverySlot{Key: recoveryKey(t)}}}); !errors.Is(err, ErrParams) {
		t.Fatalf("Create with a P-256 key: %v", err)
	}
	path := filepath.Join(t.TempDir(), "v.eks")
	u := recoveryOnly(t, path, 2)
	before := snapshot(t, path)
	if err := u.k.CanAddSlot(HardwareSlot{PublicKey: p256}); !errors.Is(err, ErrParams) {
		t.Fatalf("CanAddSlot of a P-256 key: %v", err)
	}
	if err := u.AddSlot(HardwareSlot{PublicKey: p256}); !errors.Is(err, ErrParams) {
		t.Fatalf("AddSlot of a P-256 key: %v", err)
	}
	if !bytes.Equal(before, snapshot(t, path)) {
		t.Fatal("a refused P-256 key changed the file")
	}
	pw, _ := passwordVault(t, filepath.Join(t.TempDir(), "p.eks"), "")
	if err := pw.k.CanTradePasswordTo(HardwareSlot{PublicKey: p256}); !errors.Is(err, ErrParams) {
		t.Fatalf("CanTradePasswordTo a P-256 key: %v", err)
	}
}

// A P-384 token end to end, with the vault's password off and on: create,
// lock, unlock, rotate, rename, the password on and off, a second YubiKey,
// the first one removed and the recovery key replaced. After every act the
// hardware records are on P-384, each unlock touches the token once, and
// the 48 bytes it answered are zeroed by the keystore.
func TestAP384TokenEndToEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.eks")
	tok, rk := newToken(t), recoveryKey(t)
	const words = "the vault's own words"
	u, err := Create(path, CreateOptions{Slots: []SlotSpec{HardwareSlot{PublicKey: tok.PublicKey(), Label: "YubiKey 5C — desk"}, RecoverySlot{Key: rk}}})
	if err != nil {
		t.Fatal(err)
	}
	cur := u.k // the one open handle, closed however the test ends
	t.Cleanup(func() { cur.Close() })
	hardwareRecords(t, u.k)

	// lock closes the handle and opens the file again; unlock opens it with
	// the token (and the password when given) and checks the ceremony.
	lock := func(u *Unlocked) *Keystore {
		t.Helper()
		u.Close()
		u.k.Close()
		k, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		cur = k
		hardwareRecords(t, k)
		return k
	}
	unlock := func(k *Keystore, tok *softToken, pw string) *Unlocked {
		t.Helper()
		tok.calls, tok.last = 0, nil
		u, err := k.Unlock(HardwareCredential{Token: tok, Password: pw})
		if err != nil {
			t.Fatal(err)
		}
		if tok.calls != 1 || len(tok.last) != kdf.HardwareHSize || !allZeroBytes(tok.last) {
			t.Fatalf("the token: %d calls, an answer of %d bytes, zeroed %v", tok.calls, len(tok.last), allZeroBytes(tok.last))
		}
		return u
	}

	u = unlock(lock(u), tok, "")
	if err := u.Rotate(); err != nil {
		t.Fatal(err)
	}
	u = unlock(lock(u), tok, "")
	rid := u.k.HardwareRecords()[0].RecipientID
	if err := u.RenameSlot(rid, "Desk"); err != nil {
		t.Fatal(err)
	}
	u = unlock(lock(u), tok, "")

	// The password on: the token-only pre gives way to the entangled one.
	if err := u.SetEntangledAndRotate(Entangle{Password: words, Argon2: fast}); err != nil {
		t.Fatal(err)
	}
	k := lock(u)
	tok.calls = 0
	if _, err := k.Unlock(HardwareCredential{Token: tok}); !errors.Is(err, ErrPasswordRequired) || tok.calls != 0 {
		t.Fatalf("no password: %v, %d calls", err, tok.calls)
	}
	if _, err := k.Unlock(HardwareCredential{Token: tok, Password: "not the words"}); !errors.Is(err, ErrAuth) {
		t.Fatalf("a wrong password: %v", err)
	}
	u = unlock(k, tok, words)

	// And off again: the token alone opens the vault.
	if err := u.SetEntangled(false, nil); err != nil {
		t.Fatal(err)
	}
	u = unlock(lock(u), tok, "")

	// A second YubiKey, the first one removed, the recovery key replaced.
	tok2 := newToken(t)
	if err := u.AddSlot(HardwareSlot{PublicKey: tok2.PublicKey(), Label: "Spare"}); err != nil {
		t.Fatal(err)
	}
	if err := u.RemoveSlotAndRotate(rid); err != nil {
		t.Fatal(err)
	}
	rk2 := recoveryKey(t)
	p, err := u.PrepareRecovery(rk2, "paper 2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := u.ReplaceRecoveryAndRotate([]*PreparedRecovery{p}); err != nil {
		t.Fatal(err)
	}
	p.Zero()
	k = lock(u)
	if _, err := k.Unlock(HardwareCredential{Token: tok}); !errors.Is(err, ErrNoSlot) {
		t.Fatalf("the removed YubiKey: %v", err)
	}
	u = unlock(k, tok2, "")
	u.Close()
	ur, err := k.Unlock(RecoveryCredential{Key: rk2})
	if err != nil {
		t.Fatalf("the new recovery key: %v", err)
	}
	ur.Close()
	if _, err := k.Unlock(RecoveryCredential{Key: rk}); err == nil {
		t.Fatal("the replaced recovery key still opens the vault")
	}
	k.Close()
}

// A token whose answer is not 48 bytes is refused, never padded and never
// trimmed (R5), with the vault's password off and on: kdf.ErrKeySize,
// nothing opened, and the answer zeroed. A 48-byte answer that is not the
// agreement is ErrAuth.
func TestATokenAnswerOfTheWrongLengthIsRefused(t *testing.T) {
	for _, pass := range []string{"", "the vault's own words"} {
		path := filepath.Join(t.TempDir(), "v.eks")
		u, tok, _ := tokenVault(t, path, pass)
		u.Close()
		u.k.Close()
		k := mustOpen(t, path)
		for _, n := range []int{0, 32, 47, 49, 64} {
			tok.answer = func(h []byte) []byte { return bytes.Repeat([]byte{0xa5}, n) }
			got, err := k.Unlock(HardwareCredential{Token: tok, Password: pass})
			if !errors.Is(err, kdf.ErrKeySize) || got != nil {
				t.Fatalf("password %q, an answer of %d bytes: %v", pass, n, err)
			}
			if !allZeroBytes(tok.last) {
				t.Fatalf("password %q, an answer of %d bytes left unzeroed", pass, n)
			}
		}
		tok.answer = func(h []byte) []byte { h[0] ^= 1; return h }
		if _, err := k.Unlock(HardwareCredential{Token: tok, Password: pass}); !errors.Is(err, ErrAuth) {
			t.Fatalf("password %q, a 48-byte answer that is not the agreement: %v", pass, err)
		}
		tok.answer = nil
		ok, err := k.Unlock(HardwareCredential{Token: tok, Password: pass})
		if err != nil {
			t.Fatalf("password %q, the right answer: %v", pass, err)
		}
		ok.Close()
	}
}

// revision2Record is a hardware slot record exactly as Revision 2 wrote one,
// laid out by hand from literal bytes in §6's order (not through format, which
// refuses to encode it): curve_id 1 and two 65-byte P-256 points — the
// curve's base point as slot_pubkey and twice it as epk — with an arbitrary
// wrapped_vmk. Revision 3 refuses it on read (R42, §19).
func revision2Record(t *testing.T) []byte {
	t.Helper()
	g, err := hex.DecodeString("04" +
		"6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296" +
		"4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := hex.DecodeString("04" +
		"7cf27b188d034f7e8a52380304b51ac3c08969e277f21b35a60b48fc47669978" +
		"07775510db8ed040293d9ac69f7430dbba7dade63ce982299e04b79d227873d1")
	if err != nil {
		t.Fatal(err)
	}
	// The literals are what they claim to be: points on P-256.
	for _, p := range [][]byte{g, g2} {
		if _, err := ecdh.P256().NewPublicKey(p); err != nil {
			t.Fatalf("the fixture's P-256 point: %v", err)
		}
	}
	le16 := func(b []byte, v int) []byte { return binary.LittleEndian.AppendUint16(b, uint16(v)) }
	label := []byte("YubiKey")
	var body []byte
	body = append(body, 1, 1, 1, 1) // slot_state active, slot_type hardware, key_source PIV, curve_id 1 (P-256)
	body = append(body, bytes.Repeat([]byte{0x77}, 16)...)
	body = binary.LittleEndian.AppendUint32(body, 0) // flags
	body = append(le16(body, len(label)), label...)
	body = binary.LittleEndian.AppendUint64(body, 1756000000) // created_at
	body = append(le16(body, len(g2)), g2...)                 // epk
	body = append(le16(body, len(g)), g...)                   // slot_pubkey
	body = append(body, make([]byte, 32)...)                  // salt
	body = append(body, make([]byte, 4+4+1)...)               // argon2_m, argon2_t, argon2_p
	body = append(body, make([]byte, 32)...)                  // slot_salt
	body = le16(le16(le16(body, 0), 0), 0)                    // mlkem_ek, mlkem_ct, credential_id: empty
	body = append(body, bytes.Repeat([]byte{0xb1}, format.NonceSize)...)
	body = append(body, bytes.Repeat([]byte{0x5a}, format.WrappedVMKSize)...)
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...)
}

// A Revision 2 region — its YubiKey record on curve_id 1, beside a recovery
// slot Revision 3 would open — is refused whole by Open (FORMAT §19, R42):
// format.ErrInvalid, and the recovery key never gets the chance. The same
// splice with the record as this revision wrote it opens, so the refusal is
// the record's, not the splice's.
func TestARevision2RegionIsRefusedWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.eks")
	tok, rk := newToken(t), recoveryKey(t)
	u := mustCreate(t, path, HardwareSlot{PublicKey: tok.PublicKey(), Label: "YubiKey"}, RecoverySlot{Key: rk})
	u.Close()
	u.k.Close()
	k := mustOpen(t, path)
	sb, live, off := *k.sb, k.live, k.sb.SlotRegionOff
	region := bytes.Clone(k.region)
	idx, start := -1, format.MinSlotRegionLen
	var current []byte
	for i := range k.slots {
		rec, err := k.slots[i].Encode()
		if err != nil {
			t.Fatal(err)
		}
		if k.slots[i].Type == format.SlotExternalECDH {
			idx, current = i, rec
			break
		}
		start += len(rec)
	}
	k.Close()
	if idx < 0 || !bytes.Equal(region[start:start+len(current)], current) {
		t.Fatal("the fixture: no hardware record where the region was read")
	}
	file := snapshot(t, path)

	// splice writes region with rec in place of the hardware record, and the
	// live superblock (same seq) naming the new length.
	splice := func(rec []byte) {
		t.Helper()
		next := append(append(append([]byte(nil), region[:start]...), rec...), region[start+len(current):]...)
		b := bytes.Clone(file)
		copy(b[off:], next)
		s := sb
		s.SlotRegionLen = uint64(len(next))
		enc, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		copy(b[live.KeystoreSuperblockOff():], enc)
		restore(t, path, b)
	}

	splice(current)
	k2, err := Open(path)
	if err != nil {
		t.Fatalf("the control splice: %v", err)
	}
	u2, err := k2.Unlock(RecoveryCredential{Key: rk})
	if err != nil {
		t.Fatalf("the control splice's recovery key: %v", err)
	}
	u2.Close()
	k2.Close()

	splice(revision2Record(t))
	if k3, err := Open(path); !errors.Is(err, format.ErrInvalid) || !strings.Contains(err.Error(), "curve_id 1") {
		if k3 != nil {
			k3.Close()
		}
		t.Fatalf("a Revision 2 region opened: %v", err)
	}
}
