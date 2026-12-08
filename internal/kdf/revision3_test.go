package kdf

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"go/scanner"
	"go/token"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/format"
)

// FORMAT Revision 3 (the P-384 hardware slot, ruled 2026-12-07), as the
// crypto-format review of 2026-12-07 first wrote it. The literals below were
// computed by that review from docs/FORMAT.md and testdata/kdf-inputs.json
// alone, in Python with hashlib, hmac and integer arithmetic (P-384,
// AES-256-GCM and Argon2id written out), and are held here as text, so that
// this package answers to them and not only to the vector file its own
// generator wrote.

// literalHKDF is HKDF-SHA256 with the zero-length salt and one output block
// (R1), written from RFC 5869 with crypto/hmac and not with crypto/hkdf.
func literalHKDF(ikm, info []byte) []byte {
	ext := hmac.New(sha256.New, make([]byte, sha256.Size))
	ext.Write(ikm)
	exp := hmac.New(sha256.New, ext.Sum(nil))
	exp.Write(info)
	exp.Write([]byte{1})
	return exp.Sum(nil)
}

func literalInfo(label string, vault, recip [IDSize]byte) []byte {
	return append(append([]byte(label), vault[:]...), recip[:]...)
}

// The chain of §3.1 from literals: the token-only pre, the entangled pre and
// the IK of each, for an H that begins 0x0e and for one that begins 0x00.
func TestChainFromLiterals(t *testing.T) {
	vault := id16(t, "0102030405060708090a0b0c0d0e0f10")
	recip := id16(t, "1112131415161718191a1b1c1d1e1f20")
	kp := key32(t, "0165190a7dd62a4f763a45d4edf7f55cdb08186a3892cb014f629ef46543fa35")
	for _, c := range []struct {
		name, h                      string
		pre, ik, entangledPre, entIK string
	}{
		{
			"hardware_slot",
			"0e4ccecaff81067be8eb2c0c036aeacf22f2434eddde5645313e2a592f9467d860f3055f98d53899ca683f7844c436a9",
			"e339a1de5719f6cd7060ebd57bd1d0a99e0350fd200c1857a75ae5debeec8ea1",
			"7c05e95e5bd973b06c9a45f1397c6c8c818a559121faae5108323a1ac457f101",
			"5db1dcf19832d9612b563fe22eb531c18444c6cd52737b1f4ea318fcf34c0103",
			"6d7b9f6884079239ff1fbf764e0c2728548cfbc7e763061b3b95b9373275281d",
		},
		{
			"hardware_slot_lz",
			"00be53b8672086994f50452e911635c7e3d3030e69959dcac4def25ce4f0c35d414116fe7cdaf2752a5644cc254f6ee2",
			"3e50fa3bc22126bdf91edd93e55082148571d78b429a262c7de731927418ee13",
			"e06df82259a49b071bc6803e691fc3b9feaacb87c10c6607e4c6ed168ee6828c",
			"8ec55beeb0cf12dfd466a24caeeaa882d1d3cac0e94cc5a89e7efe435db708d3",
			"6f26870d5eaed987134c62aca437aea2bea60e2dc5e7679abc36478357b5d6cd",
		},
	} {
		h := mustHex(t, c.h)
		pre, err := HardwarePreToken(h, vault, recip)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		expect(t, c.name+": pre", pre[:], c.pre)
		expect(t, c.name+": IK", DeriveIK(pre, vault, recip), c.ik)
		expect(t, c.name+": pre by RFC 5869", literalHKDF(h, literalInfo("Enfold/v1/p384/token", vault, recip)), c.pre)
		ent, err := HardwarePreEntangled(h, kp, vault, recip)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		expect(t, c.name+": entangled pre", ent[:], c.entangledPre)
		expect(t, c.name+": entangled IK", DeriveIK(ent, vault, recip), c.entIK)
		expect(t, c.name+": entangled pre by RFC 5869",
			literalHKDF(append(append([]byte(nil), h...), kp[:]...), literalInfo("Enfold/v1/p384/entangle", vault, recip)), c.entangledPre)
	}

	// What a reader that strips the leading zero would derive (FORMAT §19.1
	// quotes both): neither is the vector, and this package refuses the 47
	// bytes before it derives anything.
	lz := mustHex(t, "00be53b8672086994f50452e911635c7e3d3030e69959dcac4def25ce4f0c35d414116fe7cdaf2752a5644cc254f6ee2")
	expect(t, "a stripped zero, no password", literalHKDF(lz[1:], literalInfo("Enfold/v1/p384/token", vault, recip)),
		"a468b16cffc52fdc312f2de6780c207898abbc47903e0ae649b2732525d7d33e")
	expect(t, "a stripped zero, the tiny password", literalHKDF(append(append([]byte(nil), lz[1:]...), kp[:]...), literalInfo("Enfold/v1/p384/entangle", vault, recip)),
		"5e715f18a60e8b0e86437772da1bf747b642a0b2a6535907a26df29a05825376")
	if _, err := HardwarePreToken(lz[1:], vault, recip); !errors.Is(err, ErrKeySize) {
		t.Errorf("47 bytes without a password: %v", err)
	}
	if _, err := HardwarePreEntangled(lz[1:], kp, vault, recip); !errors.Is(err, ErrKeySize) {
		t.Errorf("47 bytes with a password: %v", err)
	}
}

// Every length of H but 48 is refused by both derivations, with nothing
// derived: the array that comes back is zero (R5: never padded, never
// trimmed). 80 is H ‖ K_P handed in where H belongs, 96 two coordinates, 97 a
// whole point.
func TestWrongHLengths(t *testing.T) {
	vault, recip, kp := randomID(t), randomID(t), random32(t)
	var zero [KeySize]byte
	for _, n := range []int{0, 1, 31, 32, 33, 47, 49, 64, 80, 96, 97} {
		h := bytes.Repeat([]byte{0xa5}, n)
		if pre, err := HardwarePreToken(h, vault, recip); !errors.Is(err, ErrKeySize) || pre != zero {
			t.Errorf("HardwarePreToken took %d bytes: %v", n, err)
		}
		if pre, err := HardwarePreEntangled(h, kp, vault, recip); !errors.Is(err, ErrKeySize) || pre != zero {
			t.Errorf("HardwarePreEntangled took %d bytes: %v", n, err)
		}
	}
	if pre, err := HardwarePreToken(nil, vault, recip); !errors.Is(err, ErrKeySize) || pre != zero {
		t.Errorf("HardwarePreToken took a nil H: %v", err)
	}
}

// The record vector has teeth. Each deviation the review was asked about — a
// wrong label, an H used raw or cut short, another curve_id, the two keys
// exchanged, a negated epk — is made here by hand, beside the vector, and
// each fails to open hardware_record's wrapped_vmk or is refused before it
// could: so an implementation with any of them cannot reproduce the vector,
// and TestVectors, which rebuilds it through format.SlotRecord and this
// package, would fail on each.
func TestTheRecordVectorHasTeeth(t *testing.T) {
	v := loadVectors(t)
	vault, recip := id16(t, v.Inputs.VaultID), id16(t, v.Inputs.RecipientID)
	vmk := key32(t, v.Inputs.VMK)
	h := mustHex(t, v.Hardware.H)
	raw := mustHex(t, v.HardwareRecord.Record)
	rec, err := format.DecodeSlotRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	aad, err := rec.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	opens := func(ik, aad []byte) bool {
		got, gen, err := UnwrapVMK(ik, rec.WrappedVMK, rec.WrapNonce, aad)
		if err != nil {
			if !errors.Is(err, ErrAuth) {
				t.Fatalf("unwrap: %v", err)
			}
			return false
		}
		return got == vmk && gen == v.Inputs.VMKGen
	}
	ikOf := func(pre []byte) []byte {
		var p [KeySize]byte
		copy(p[:], pre)
		return DeriveIK(p, vault, recip)
	}
	pre, err := HardwarePreToken(h, vault, recip)
	if err != nil {
		t.Fatal(err)
	}
	ik := DeriveIK(pre, vault, recip)
	if !opens(ik, aad) {
		t.Fatal("the control: the record does not open under the IK this package derives from H")
	}

	// A wrong label, or H without the HKDF.
	for name, wrong := range map[string][]byte{
		"the retired label Enfold/v1/entangle over H":  literalHKDF(h, literalInfo("Enfold/v1/entangle", vault, recip)),
		"the entangle label over H alone":              literalHKDF(h, literalInfo(InfoHWEntangle, vault, recip)),
		"the token label with no IDs":                  literalHKDF(h, []byte(InfoHWToken)),
		"the token label with the IDs exchanged":       literalHKDF(h, literalInfo(InfoHWToken, recip, vault)),
		"H's first 32 bytes as pre (Revision 2's way)": h[:KeySize],
		"H's last 32 bytes as pre":                     h[HardwareHSize-KeySize:],
		"SHA-256 of H as pre":                          func() []byte { s := sha256.Sum256(h); return s[:] }(),
		"H cut to 47 bytes through the same HKDF":      literalHKDF(h[1:], literalInfo(InfoHWToken, vault, recip)),
		"H cut to 32 bytes through the same HKDF":      literalHKDF(h[:KeySize], literalInfo(InfoHWToken, vault, recip)),
	} {
		if bytes.Equal(wrong, pre[:]) || opens(ikOf(wrong), aad) {
			t.Errorf("%s still opens the record vector", name)
		}
	}

	// Another curve_id: refused on decode, and where it is forced into the
	// AAD, the wrap does not open. curve_id is byte 7 of the record (after
	// record_len, slot_state, slot_type and key_source) and byte 3 of the AAD.
	if raw[7] != 3 || aad[3] != 3 {
		t.Fatalf("curve_id is not where §6 puts it: record byte 7 is %d, AAD byte 3 is %d", raw[7], aad[3])
	}
	for _, curve := range []byte{0, 1, 2, 4} {
		swapped := append([]byte(nil), raw...)
		swapped[7] = curve
		if _, err := format.DecodeSlotRecord(swapped); !errors.Is(err, format.ErrInvalid) {
			t.Errorf("the record vector with curve_id %d decoded: %v", curve, err)
		}
		forced := append([]byte(nil), aad...)
		forced[3] = curve
		if opens(ik, forced) {
			t.Errorf("the record vector opens under an AAD that says curve_id %d", curve)
		}
	}
	// Every byte of the AAD is bound, the two keys among them.
	for i := range aad {
		flipped := append([]byte(nil), aad...)
		flipped[i] ^= 1
		if opens(ik, flipped) {
			t.Fatalf("the record vector opens with AAD byte %d changed", i)
		}
	}

	// The two keys exchanged: both are valid points, so the record is one
	// format admits; its AAD is another, and the wrap does not open.
	exchanged := *rec
	exchanged.EPK, exchanged.SlotPubkey = rec.SlotPubkey, rec.EPK
	exAAD, err := exchanged.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	if opens(ik, exAAD) {
		t.Error("the record vector opens with epk and slot_pubkey exchanged")
	}

	// A negated epk: the token answers the same H, so the same IK; only the
	// AAD tells the two records apart (FORMAT §19.1).
	one := big.NewInt(1)
	p := new(big.Int).Lsh(one, 384)
	p.Sub(p, new(big.Int).Lsh(one, 128)).Sub(p, new(big.Int).Lsh(one, 96)).Add(p, new(big.Int).Lsh(one, 32)).Sub(p, one)
	y := new(big.Int).SetBytes(rec.EPK[49:])
	negEPK := append(append([]byte(nil), rec.EPK[:49]...), y.Sub(p, y).FillBytes(make([]byte, 48))...)
	sk, err := ecdh.P384().NewPrivateKey(mustHex(t, v.Inputs.HwSK))
	if err != nil {
		t.Fatal(err)
	}
	negPub, err := ecdh.P384().NewPublicKey(negEPK)
	if err != nil {
		t.Fatalf("the negated epk is not a point: %v", err)
	}
	if negH, err := sk.ECDH(negPub); err != nil || !bytes.Equal(negH, h) || bytes.Equal(negEPK, rec.EPK) {
		t.Fatalf("the negated epk does not give the same H: %v", err)
	}
	negated := *rec
	negated.EPK = negEPK
	negAAD, err := negated.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	if opens(ik, negAAD) {
		t.Error("the record vector opens with its epk negated: nothing binds the stored epk")
	}
}

// Every "Enfold/v1/" string the core's own source holds, read as Go tokens
// from the files and not from a list kept by hand: the two Revision 3 labels
// are among them with their exact bytes, the retired label is in no string
// (a comment may tell its history), and no label is a prefix of another, so
// no info string or AAD of one domain can open as another's (R3). A label
// added later anywhere under internal/ is held to the same rule by this test.
func TestNoLabelIsAPrefixOfAnother(t *testing.T) {
	if hex.EncodeToString([]byte(InfoHWToken)) != "456e666f6c642f76312f703338342f746f6b656e" ||
		hex.EncodeToString([]byte(InfoHWEntangle)) != "456e666f6c642f76312f703338342f656e74616e676c65" {
		t.Fatalf("the hardware labels are not FORMAT §3.1's bytes: %q, %q", InfoHWToken, InfoHWEntangle)
	}
	labels := map[string]string{} // label -> where it was first seen
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		var s scanner.Scanner
		s.Init(fset.AddFile(path, -1, len(src)), src, nil, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok != token.STRING {
				continue
			}
			text, err := strconv.Unquote(lit)
			if err != nil || !strings.HasPrefix(text, "Enfold/v1") {
				continue
			}
			if _, seen := labels[text]; !seen {
				labels[text] = fset.Position(pos).String()
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The 14 HKDF labels of R3 that Revision 3 kept, its two new ones, and
	// the 4 AAD labels of internal/format/aad.go.
	if len(labels) < 20 {
		t.Fatalf("only %d labels read under internal/: the test is not reading the core", len(labels))
	}
	t.Logf("%d labels read from the core's source", len(labels))
	for _, want := range []string{InfoHWToken, InfoHWEntangle, InfoIK, "Enfold/v1/aad/secret"} {
		if _, ok := labels[want]; !ok {
			t.Errorf("%q is in no string of the core's source", want)
		}
	}
	if at, ok := labels["Enfold/v1/entangle"]; ok {
		t.Errorf("the retired label Enfold/v1/entangle is still a string in the core: %s", at)
	}
	for a, at := range labels {
		for b := range labels {
			if a != b && strings.HasPrefix(b, a) {
				t.Errorf("%q (%s) is a prefix of %q", a, at, b)
			}
		}
	}
}
