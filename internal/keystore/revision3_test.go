package keystore

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"math/big"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// FORMAT Revision 3 (the P-384 hardware slot, ruled 2026-12-07), as the
// crypto-format review of 2026-12-07 first wrote it: the leading-zero
// agreement through the keystore's own wrap and unlock, what the AAD binds
// that the agreement does not, the header's switch as no way down, every
// re-wrap as a fresh P-384 wrap, and the preflight's stand-in as a size that
// is never written.

// p384Negate is -P for a 97-byte P-384 point: the same X, and p - Y.
func p384Negate(p []byte) []byte {
	one := big.NewInt(1)
	prime := new(big.Int).Lsh(one, 384)
	prime.Sub(prime, new(big.Int).Lsh(one, 128)).Sub(prime, new(big.Int).Lsh(one, 96)).Add(prime, new(big.Int).Lsh(one, 32)).Sub(prime, one)
	y := new(big.Int).SetBytes(p[49:])
	out := append([]byte(nil), p[:49]...)
	return append(out, y.Sub(prime, y).FillBytes(make([]byte, 48))...)
}

// agreeWith is the agreement the token would answer for epk, computed
// beside it: no ceremony is counted and nothing of the token's moves.
func agreeWith(t *testing.T, tok *softToken, epk []byte) []byte {
	t.Helper()
	pub, err := ecdh.P384().NewPublicKey(epk)
	if err != nil {
		t.Fatal(err)
	}
	h, err := tok.key.ECDH(pub)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func random32(t *testing.T) (b [32]byte) {
	t.Helper()
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return b
}

// hardwareRecordOf is the one active hardware record of u, as the handle
// holds it.
func hardwareRecordOf(t *testing.T, u *Unlocked) format.SlotRecord {
	t.Helper()
	var out []format.SlotRecord
	for _, s := range cloneSlots(u.k.slots) {
		if s.State == format.SlotActive && s.Type == format.SlotExternalECDH {
			out = append(out, s)
		}
	}
	if len(out) != 1 {
		t.Fatalf("%d active hardware records, want 1", len(out))
	}
	return out[0]
}

// An agreement that begins with a zero byte, end to end (R5): the keystore's
// own wrap is repeated, as every rotation repeats it, until the 48-byte H
// begins 0x00; the record then crosses the wire and opens with the token's
// fixed-width answer, with the vault's password off and on. A token that
// trims the zero, or pads one on, is refused with kdf.ErrKeySize and never
// taken for a wrong key: nothing in the keystore pads or trims.
func TestALeadingZeroAgreementEndToEnd(t *testing.T) {
	var vaultID [16]byte
	if _, err := rand.Read(vaultID[:]); err != nil {
		t.Fatal(err)
	}
	vmk, kpOn := random32(t), random32(t)
	const gen = 9
	for _, c := range []struct {
		name string
		kp   *[32]byte
	}{
		{"the password off", nil},
		{"the password on", &kpOn},
	} {
		tok := newToken(t)
		rec, err := newRecord(HardwareSlot{PublicKey: tok.PublicKey(), Label: "YubiKey"}, vaultID, c.kp, vmk, gen)
		if err != nil {
			t.Fatal(err)
		}
		// One wrap in 256 begins with zero; 20,000 tries miss with a chance
		// below 2^-112.
		for tries := 0; agreeWith(t, tok, rec.EPK)[0] != 0; tries++ {
			if tries == 20000 {
				t.Fatalf("%s: no agreement beginning with a zero byte in %d wraps", c.name, tries)
			}
			if err := rewrap(&rec, c.kp, vaultID, vmk, gen); err != nil {
				t.Fatal(err)
			}
		}
		wire, err := rec.Encode()
		if err != nil {
			t.Fatal(err)
		}
		back, err := format.DecodeSlotRecord(wire)
		if err != nil {
			t.Fatal(err)
		}
		var seen []byte
		tok.answer = func(h []byte) []byte { seen = bytes.Clone(h); return h }
		got, g, err := openSlot(back, HardwareCredential{Token: tok}, c.kp, vaultID)
		if err != nil || got != vmk || g != gen {
			t.Fatalf("%s: a leading-zero agreement does not open its own wrap: %v", c.name, err)
		}
		if len(seen) != kdf.HardwareHSize || seen[0] != 0 || !allZeroBytes(tok.last) {
			t.Fatalf("%s: the token answered %d bytes beginning 0x%02x, zeroed afterwards: %v", c.name, len(seen), seen[0], allZeroBytes(tok.last))
		}
		for name, answer := range map[string]func([]byte) []byte{
			"trims the zero":       func(h []byte) []byte { return bytes.TrimLeft(h, "\x00") },
			"pads a zero in front": func(h []byte) []byte { return append([]byte{0}, h...) },
			"pads a zero behind":   func(h []byte) []byte { return append(bytes.Clone(h), 0) },
			"answers 32 bytes":     func(h []byte) []byte { return h[:32] },
		} {
			tok.answer = answer
			if _, _, err := openSlot(back, HardwareCredential{Token: tok}, c.kp, vaultID); !errors.Is(err, kdf.ErrKeySize) || errors.Is(err, ErrAuth) {
				t.Errorf("%s: a token that %s: %v, want kdf.ErrKeySize", c.name, name, err)
			}
			if !allZeroBytes(tok.last) {
				t.Errorf("%s: a token that %s: its answer was left unzeroed", c.name, name)
			}
		}
		// The other branch of §3.1 never opens this wrap: the two pre labels
		// keep a record wrapped with the password from opening without it,
		// and the reverse.
		tok.answer = nil
		other := &kpOn
		if c.kp != nil {
			other = nil
		}
		if _, _, err := openSlot(back, HardwareCredential{Token: tok}, other, vaultID); !errors.Is(err, ErrAuth) {
			t.Errorf("%s: the record opened by the other derivation: %v", c.name, err)
		}
	}
}

// What the AAD binds that the agreement does not (R14, FORMAT §19.1). A
// negated epk gives the token the same H, so the same IK: the record still
// does not open, because its AAD is another. The same holds for the key
// source, the label, the recipient ID and the vault ID.
func TestTheAADBindsWhatTheAgreementDoesNot(t *testing.T) {
	var vaultID [16]byte
	if _, err := rand.Read(vaultID[:]); err != nil {
		t.Fatal(err)
	}
	vmk, kpOn := random32(t), random32(t)
	for _, kp := range []*[32]byte{nil, &kpOn} {
		tok := newToken(t)
		rec, err := newRecord(HardwareSlot{PublicKey: tok.PublicKey(), Label: "YubiKey"}, vaultID, kp, vmk, 3)
		if err != nil {
			t.Fatal(err)
		}
		cred := HardwareCredential{Token: tok}
		if got, g, err := openSlot(&rec, cred, kp, vaultID); err != nil || got != vmk || g != 3 {
			t.Fatalf("the control: %v", err)
		}
		neg := rec
		neg.EPK = p384Negate(rec.EPK)
		if bytes.Equal(neg.EPK, rec.EPK) || !bytes.Equal(agreeWith(t, tok, neg.EPK), agreeWith(t, tok, rec.EPK)) {
			t.Fatal("the fixture: the negated epk is not another encoding with the same agreement")
		}
		if err := neg.Validate(); err != nil {
			t.Fatalf("the negated epk is a valid record: %v", err)
		}
		tok.calls = 0
		if _, _, err := openSlot(&neg, cred, kp, vaultID); !errors.Is(err, ErrAuth) || tok.calls != 1 {
			t.Errorf("a negated epk: %v after %d agreements, want ErrAuth after 1", err, tok.calls)
		}
		for name, mut := range map[string]func(*format.SlotRecord){
			"another key_source": func(s *format.SlotRecord) { s.KeySource = format.KeySourcePhoneNative },
			"another label":      func(s *format.SlotRecord) { s.Label = "Another" },
			"another created_at": func(s *format.SlotRecord) { s.CreatedAt++ },
			"another flag":       func(s *format.SlotRecord) { s.Flags ^= format.FlagUVRequired },
			"another slot_salt":  func(s *format.SlotRecord) { s.SlotSalt[0] ^= 1 },
			"another wrap_nonce": func(s *format.SlotRecord) { s.WrapNonce[0] ^= 1 },
		} {
			edited := rec
			mut(&edited)
			if _, _, err := openSlot(&edited, cred, kp, vaultID); !errors.Is(err, ErrAuth) {
				t.Errorf("%s: %v, want ErrAuth", name, err)
			}
		}
		otherRecipient := rec
		otherRecipient.RecipientID[0] ^= 1
		if _, _, err := openSlot(&otherRecipient, cred, kp, vaultID); !errors.Is(err, ErrAuth) {
			t.Errorf("another recipient_id: %v, want ErrAuth", err)
		}
		otherVault := vaultID
		otherVault[0] ^= 1
		if _, _, err := openSlot(&rec, cred, kp, otherVault); !errors.Is(err, ErrAuth) {
			t.Errorf("another vault_id: %v, want ErrAuth", err)
		}
	}
}

// R42's check (3) again, at the keystore: a record in memory whose epk is
// not a P-384 point never reaches the token, and one whose slot_pubkey is not
// is never wrapped to and is left as it was. A P-256 point, Revision 2's, is
// among the refused, as is any key that is not 97 bytes.
func TestAHostileRecordNeverReachesTheTokenOrAWrap(t *testing.T) {
	var vaultID [16]byte
	if _, err := rand.Read(vaultID[:]); err != nil {
		t.Fatal(err)
	}
	vmk := random32(t)
	tok := newToken(t)
	rec, err := newRecord(HardwareSlot{PublicKey: tok.PublicKey()}, vaultID, nil, vmk, 1)
	if err != nil {
		t.Fatal(err)
	}
	offCurve := bytes.Clone(rec.EPK)
	offCurve[96] ^= 1
	compressed := append([]byte{2}, rec.EPK[1:49]...)
	padded := append(p256Point(t), make([]byte, 32)...)
	for name, bad := range map[string][]byte{
		"a P-256 point":               p256Point(t),
		"a P-256 point padded to 97":  padded,
		"a point off the curve":       offCurve,
		"a compressed point":          compressed,
		"96 bytes without the prefix": bytes.Clone(rec.EPK[1:]),
		"98 bytes":                    append(bytes.Clone(rec.EPK), 0),
		"32 bytes, an X25519 key":     bytes.Repeat([]byte{9}, 32),
		"nothing":                     nil,
		"97 zero bytes":               make([]byte, 97),
		"0x04 and 96 zero bytes":      append([]byte{4}, make([]byte, 96)...),
		"an uncompressed-hybrid 0x06": append([]byte{6}, rec.EPK[1:]...),
		"a prefix of 0x00 on a point": append([]byte{0}, rec.EPK[1:]...),
	} {
		hostile := rec
		hostile.EPK = bad
		tok.calls = 0
		if _, _, err := openSlot(&hostile, HardwareCredential{Token: tok}, nil, vaultID); !errors.Is(err, format.ErrInvalid) || tok.calls != 0 {
			t.Errorf("an epk that is %s: %v after %d agreements, want format.ErrInvalid and none", name, err, tok.calls)
		}
		hostile = rec
		hostile.SlotPubkey = bad
		before := hostile
		if err := rewrap(&hostile, nil, vaultID, vmk, 2); !errors.Is(err, format.ErrInvalid) || !reflect.DeepEqual(hostile, before) {
			t.Errorf("a slot_pubkey that is %s: wrapped to, or the record moved: %v", name, err)
		}
		if _, err := newRecord(HardwareSlot{PublicKey: bad}, vaultID, nil, vmk, 1); !errors.Is(err, ErrParams) {
			t.Errorf("a token key that is %s: %v, want ErrParams", name, err)
		}
	}
}

// The header's switch is no way down, in either direction (§6, §3.1). The
// header is authenticated by no record, so a file's writer can turn the
// vault's password off there, or on with a salt of his own. Since Revision 3
// both branches of the hardware pre are an HKDF under their own label, and a
// wrap made under one never opens under the other: the token is asked, the
// vault does not open, and the recovery key's way in names the tampering.
func TestTheHeaderSwitchIsNoWayDown(t *testing.T) {
	const words = "the vault's own words"
	headerOf := func(path string) (data []byte, off uint64) {
		k := mustOpen(t, path)
		off = k.sb.SlotRegionOff
		k.Close()
		return snapshot(t, path), off
	}

	// On, turned off in the file: entangle and the four fields beside it zero.
	path := filepath.Join(t.TempDir(), "on.eks")
	u, tok, rk := tokenVault(t, path, words)
	u.Close()
	u.k.Close()
	data, off := headerOf(path)
	if data[off+4] != 1 {
		t.Fatalf("the fixture: entangle is %d", data[off+4])
	}
	copy(data[off+4:off+format.MinSlotRegionLen], make([]byte, format.MinSlotRegionLen-4))
	restore(t, path, data)
	k := mustOpen(t, path)
	if k.Entangled() {
		t.Fatal("the edit did not take: the header still says on")
	}
	for _, pw := range []string{"", words} {
		tok.calls = 0
		if got, err := k.Unlock(HardwareCredential{Token: tok, Password: pw}); !errors.Is(err, ErrAuth) || got != nil || tok.calls != 1 {
			t.Fatalf("the password turned off in the file, typed %q: %v after %d agreements, want ErrAuth after 1", pw, err, tok.calls)
		}
	}
	if got, err := k.Unlock(RecoveryCredential{Key: rk}); !errors.Is(err, ErrTampered) || got != nil {
		t.Fatalf("the recovery key over that header: %v, want ErrTampered", err)
	}
	k.Close()

	// Off, turned on in the file with a salt and parameters of the writer's.
	path = filepath.Join(t.TempDir(), "off.eks")
	u, tok, rk = tokenVault(t, path, "")
	u.Close()
	u.k.Close()
	data, off = headerOf(path)
	hdr := data[off : off+format.MinSlotRegionLen]
	if !allZeroBytes(hdr[4:]) {
		t.Fatalf("the fixture: the header of a vault with no password is % x", hdr)
	}
	hdr[4], hdr[5] = 1, fast.Threads // entangle, argon2_p
	hdr[8], hdr[12] = byte(fast.MemKiB), byte(fast.Time)
	copy(hdr[16:], bytes.Repeat([]byte{0x5a}, 16))
	restore(t, path, data)
	k = mustOpen(t, path)
	if !k.Entangled() {
		t.Fatal("the edit did not take: the header still says off")
	}
	tok.calls = 0
	if got, err := k.Unlock(HardwareCredential{Token: tok}); !errors.Is(err, ErrPasswordRequired) || got != nil || tok.calls != 0 {
		t.Fatalf("the password turned on in the file, none typed: %v after %d agreements", err, tok.calls)
	}
	if got, err := k.Unlock(HardwareCredential{Token: tok, Password: words}); !errors.Is(err, ErrAuth) || got != nil || tok.calls != 1 {
		t.Fatalf("the password turned on in the file, one typed: %v after %d agreements, want ErrAuth after 1", err, tok.calls)
	}
	if got, err := k.Unlock(RecoveryCredential{Key: rk}); !errors.Is(err, ErrTampered) || got != nil {
		t.Fatalf("the recovery key over that header: %v, want ErrTampered", err)
	}
	k.Close()
}

// Every re-wrap of a hardware record is a fresh P-384 wrap (§8 step 4,
// §18.1): the password turned on, changed, changed with a rotation, a plain
// rotation, a rename, the password turned off, and on again with a rotation.
// After each the record keeps its token and its recipient ID, carries a new
// valid 97-byte epk, a new nonce and a new wrapped_vmk, opens under the K_P
// the handle then holds and under no other branch; and the trade of a
// password for a YubiKey writes such a record too.
func TestEveryRewrapIsAFreshP384Wrap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.eks")
	u, tok, _ := tokenVault(t, path, "")
	vaultID := u.k.sb.VaultID
	cred := HardwareCredential{Token: tok}
	foreign := random32(t)
	check := func(step string, before format.SlotRecord) format.SlotRecord {
		t.Helper()
		now := hardwareRecordOf(t, u)
		if !bytes.Equal(now.SlotPubkey, before.SlotPubkey) || now.RecipientID != before.RecipientID {
			t.Fatalf("%s: the record is another token's or another slot's", step)
		}
		if now.Curve != format.CurveP384 || len(now.EPK) != format.P384PubSize || len(now.SlotPubkey) != format.P384PubSize {
			t.Fatalf("%s: curve %d with keys of %d and %d bytes", step, now.Curve, len(now.EPK), len(now.SlotPubkey))
		}
		if _, err := ecdh.P384().NewPublicKey(now.EPK); err != nil {
			t.Fatalf("%s: epk: %v", step, err)
		}
		if bytes.Equal(now.EPK, before.EPK) || now.WrapNonce == before.WrapNonce || now.WrappedVMK == before.WrappedVMK {
			t.Fatalf("%s: the epk, the nonce or the wrap is the one before", step)
		}
		got, g, err := openSlot(&now, cred, u.kp(), vaultID)
		if err != nil || got != u.vmk() || g != u.gen || !allZeroBytes(tok.last) {
			t.Fatalf("%s: the record does not open to the handle's VMK and generation: %v", step, err)
		}
		// Not under the other branch, and not under a K_P that is not the vault's.
		other := &foreign
		if u.kp() != nil {
			if _, _, err := openSlot(&now, cred, nil, vaultID); !errors.Is(err, ErrAuth) {
				t.Fatalf("%s: a record wrapped with the password opens without it: %v", step, err)
			}
		}
		if _, _, err := openSlot(&now, cred, other, vaultID); !errors.Is(err, ErrAuth) {
			t.Fatalf("%s: the record opens under a K_P that is not the vault's: %v", step, err)
		}
		return now
	}
	rec := hardwareRecordOf(t, u)
	rid := rec.RecipientID
	steps := []struct {
		name string
		act  func() error
	}{
		{"the password turned on", func() error { return u.SetEntangled(true, &Entangle{Password: "one", Argon2: fast}) }},
		{"the password changed", func() error { return u.ChangeEntangledPassword(Entangle{Password: "two", Argon2: fast}) }},
		{"the password changed with a rotation", func() error { return u.ChangeEntangledPasswordAndRotate(Entangle{Password: "three", Argon2: fast}) }},
		{"a rotation", func() error { return u.Rotate() }},
		{"a rename", func() error { return u.RenameSlot(rid, "Desk") }},
		{"the password turned off", func() error { return u.SetEntangled(false, nil) }},
		{"a rotation with the password off", func() error { return u.Rotate() }},
		{"the password turned on with a rotation", func() error { return u.SetEntangledAndRotate(Entangle{Password: "four", Argon2: fast}) }},
	}
	for _, s := range steps {
		if err := s.act(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		rec = check(s.name, rec)
	}
	// And through the file, as a later unlock reads it.
	u.Close()
	u.k.Close()
	k := mustOpen(t, path)
	tok.calls = 0
	final, err := k.Unlock(HardwareCredential{Token: tok, Password: "four"})
	if err != nil || tok.calls != 1 {
		t.Fatalf("the unlock after every re-wrap: %v after %d agreements", err, tok.calls)
	}
	final.Close()
	for _, old := range []string{"one", "two", "three"} {
		if _, err := k.Unlock(HardwareCredential{Token: tok, Password: old}); !errors.Is(err, ErrAuth) {
			t.Fatalf("the retired password %q: %v, want ErrAuth", old, err)
		}
	}
	k.Close()

	// The trade path: a password vault switched to a YubiKey, with and
	// without its rotation.
	for _, rotate := range []bool{false, true} {
		tpath := filepath.Join(t.TempDir(), "t.eks")
		pu, _ := passwordVault(t, tpath, "")
		ttok := newToken(t)
		if err := pu.TradePasswordForToken(passwordRID(t, pu), HardwareSlot{PublicKey: ttok.PublicKey(), Label: "YubiKey"}, Entangle{Password: tradeWords, Argon2: fast}, rotate); err != nil {
			t.Fatalf("the trade, rotate %v: %v", rotate, err)
		}
		traded := hardwareRecordOf(t, pu)
		if traded.Curve != format.CurveP384 || !bytes.Equal(traded.SlotPubkey, ttok.PublicKey()) {
			t.Fatalf("the trade, rotate %v: curve %d", rotate, traded.Curve)
		}
		if _, err := ecdh.P384().NewPublicKey(traded.EPK); err != nil {
			t.Fatalf("the trade, rotate %v: epk: %v", rotate, err)
		}
		if got, g, err := openSlot(&traded, HardwareCredential{Token: ttok}, pu.kp(), pu.k.sb.VaultID); err != nil || got != pu.vmk() || g != pu.gen {
			t.Fatalf("the trade, rotate %v: the record does not open: %v", rotate, err)
		}
		if _, _, err := openSlot(&traded, HardwareCredential{Token: ttok}, nil, pu.k.sb.VaultID); !errors.Is(err, ErrAuth) {
			t.Fatalf("the trade, rotate %v: the record opens without the password: %v", rotate, err)
		}
	}
}

// The preflight's stand-in is P-384's base point, whose private scalar is 1:
// a record that carried it as slot_pubkey would open to anyone. It is a size
// and nothing else. No verdict asked with it writes anything, a mutation
// handed no key refuses before it wraps, and the stand-in itself holds no
// wrap at all.
func TestTheStandInIsASizeAndIsNeverWritten(t *testing.T) {
	gx := standInPoint[1:49]
	stand, err := standIn(HardwareSlot{Label: "YubiKey"})
	if err != nil {
		t.Fatal(err)
	}
	if stand.WrappedVMK != ([format.WrappedVMKSize]byte{}) || stand.WrapNonce != ([format.NonceSize]byte{}) || stand.RecipientID != ([16]byte{}) {
		t.Fatal("the stand-in carries a wrap, a nonce or a recipient ID")
	}

	path := filepath.Join(t.TempDir(), "v.eks")
	u := recoveryOnly(t, path, 2)
	before := snapshot(t, path)
	if err := u.k.CanAddSlot(HardwareSlot{Label: "YubiKey"}); err != nil {
		t.Fatalf("CanAddSlot with no key: %v", err)
	}
	if err := u.k.CanAddFirstWayIn(HardwareSlot{Label: "YubiKey"}, true); err != nil {
		t.Fatalf("CanAddFirstWayIn with no key: %v", err)
	}
	if err := u.AddSlot(HardwareSlot{Label: "YubiKey"}); !errors.Is(err, ErrParams) {
		t.Fatalf("AddSlot with no key: %v, want ErrParams", err)
	}
	if err := u.AddFirstWayIn(HardwareSlot{Label: "YubiKey"}, nil); !errors.Is(err, ErrParams) {
		t.Fatalf("AddFirstWayIn with no key: %v, want ErrParams", err)
	}
	after := snapshot(t, path)
	if !bytes.Equal(before, after) || bytes.Contains(after, gx) {
		t.Fatal("a verdict or a refused mutation with no key changed the file, or the base point is in it")
	}
	for _, s := range u.k.slots {
		if bytes.Equal(s.SlotPubkey, standInPoint) || bytes.Equal(s.EPK, standInPoint) {
			t.Fatal("the handle holds a record with the stand-in's key")
		}
	}

	ppath := filepath.Join(t.TempDir(), "p.eks")
	pu, _ := passwordVault(t, ppath, "")
	pbefore := snapshot(t, ppath)
	if err := pu.k.CanTradePasswordTo(HardwareSlot{Label: "YubiKey"}); err != nil {
		t.Fatalf("CanTradePasswordTo with no key: %v", err)
	}
	if err := pu.TradePasswordForToken(passwordRID(t, pu), HardwareSlot{Label: "YubiKey"}, Entangle{Password: tradeWords, Argon2: fast}, false); !errors.Is(err, ErrParams) {
		t.Fatalf("the trade with no key: %v, want ErrParams", err)
	}
	if pafter := snapshot(t, ppath); !bytes.Equal(pbefore, pafter) || bytes.Contains(pafter, gx) {
		t.Fatal("the trade's verdict or its refusal changed the file, or the base point is in it")
	}
}
