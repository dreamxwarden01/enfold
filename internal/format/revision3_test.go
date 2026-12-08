package format

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"strings"
	"testing"
)

// FORMAT Revision 3 (the P-384 hardware slot, ruled 2026-12-07), as the
// crypto-format review of 2026-12-07 first wrote it. These tests ask R42,
// R34, R14 and R18 of the decoder with the bytes a hostile file would hold,
// where the builders' tests ask most of them of the struct; and they pin
// §19's sizes to the encoder, so that the text's numbers cannot drift from
// the code.

// p384Prime is the field prime of P-384, p = 2^384 - 2^128 - 2^96 + 2^32 - 1.
func p384Prime() *big.Int {
	one := big.NewInt(1)
	p := new(big.Int).Lsh(one, 384)
	p.Sub(p, new(big.Int).Lsh(one, 128))
	p.Sub(p, new(big.Int).Lsh(one, 96))
	p.Add(p, new(big.Int).Lsh(one, 32))
	return p.Sub(p, one)
}

// p384Negate is -P for a 97-byte P-384 point: the same X, and p - Y. It is
// a valid point, a different encoding, and ECDH against it gives the same H,
// since H is the X coordinate alone (FORMAT §19.1).
func p384Negate(p []byte) []byte {
	y := new(big.Int).SetBytes(p[49:])
	y.Sub(p384Prime(), y)
	out := append([]byte(nil), p[:49]...)
	return append(out, y.FillBytes(make([]byte, 48))...)
}

// wireOf is the record as a hostile file holds it: record_len and the
// body, written through body() so that Validate, which refuses it, is never
// asked on the way out.
func wireOf(t *testing.T, s SlotRecord) []byte {
	t.Helper()
	body, err := s.body()
	if err != nil {
		t.Fatal(err)
	}
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...)
}

// R42 from the wire: each hostile record is refused by the check the rule
// puts first, alone and at every position of a region, which is then refused
// whole. The error names the check, so a reordering that still refuses shows.
func TestR42OnTheWire(t *testing.T) {
	const curveCheck, lengthCheck = "(R42)", "public key lengths"
	hw := func(mut func(*SlotRecord)) SlotRecord {
		s := hardwareSlot()
		s.RecipientID = fill16(0xC7) // not a neighbour's (R21)
		s.SlotPubkey = p384Point(0x52)
		mut(&s)
		return s
	}
	sw := func(typ SlotType, mut func(*SlotRecord)) SlotRecord {
		s := softwareSlot(typ)
		s.RecipientID = fill16(0xC8)
		s.SlotPubkey = seq(0x30, 32)
		mut(&s)
		return s
	}
	cases := []struct {
		name string
		rec  SlotRecord
		want string
	}{
		{"a retired hardware record on curve 1 with P-256 keys", hw(func(s *SlotRecord) {
			s.State, s.Curve, s.EPK, s.SlotPubkey = SlotRetired, CurveP256, p256Point(0x10), p256Point(0x52)
		}), curveCheck},
		{"a retired hardware record on curve 1 with P-384 keys", hw(func(s *SlotRecord) { s.State, s.Curve = SlotRetired, CurveP256 }), curveCheck},
		{"curve 1 with ML-KEM material and an unknown key_source: the curve first", hw(func(s *SlotRecord) {
			s.Curve, s.KeySource, s.MLKEMEK = CurveP256, 9, seq(1, 10)
		}), curveCheck},
		{"curve 1 with both keys off the curve: the curve first", hw(func(s *SlotRecord) {
			s.Curve = CurveP256
			s.EPK[96] ^= 1
			s.SlotPubkey[96] ^= 1
		}), curveCheck},
		{"a hardware record on curve 2 with 32-byte keys", hw(func(s *SlotRecord) {
			s.Curve, s.EPK, s.SlotPubkey = CurveX25519, seq(0x60, 32), seq(0x31, 32)
		}), curveCheck},
		{"a hardware record on curve 0xff", hw(func(s *SlotRecord) { s.Curve = 0xff }), curveCheck},
		{"a recovery record on curve 3 with P-384 keys", sw(SlotRecovery, func(s *SlotRecord) {
			s.Curve, s.EPK, s.SlotPubkey = CurveP384, p384Point(0x10), p384Point(0x53)
		}), curveCheck},
		{"a password record on curve 3 with its X25519 keys", sw(SlotStandalonePassword, func(s *SlotRecord) { s.Curve = CurveP384 }), curveCheck},
		{"a non-empty record of slot_type 0 on curve 3", hw(func(s *SlotRecord) { s.Type = 0 }), "slot_type 0 unknown"},
		{"curve 3, a 65-byte slot_pubkey beside an off-curve epk: the lengths first", hw(func(s *SlotRecord) {
			s.EPK[96] ^= 1
			s.SlotPubkey = p256Point(0x52)
		}), lengthCheck},
		{"curve 3, an epk of 65,535 bytes: a length, never a point", hw(func(s *SlotRecord) { s.EPK = make([]byte, 0xFFFF) }), lengthCheck},
		{"curve 3, a slot_pubkey of 1 byte", hw(func(s *SlotRecord) { s.SlotPubkey = []byte{4} }), lengthCheck},
		{"curve 3, two 97-byte keys, the second 0x04 and a counting pattern", hw(func(s *SlotRecord) { s.SlotPubkey = seq(0x04, 97) }), "slot_pubkey is not a valid P-384 point"},
	}
	good1, good2 := hardwareSlot(), softwareSlot(SlotRecovery)
	enc := func(s SlotRecord) []byte {
		t.Helper()
		b, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	regionOf := func(recs ...[]byte) []byte {
		b := make([]byte, MinSlotRegionLen)
		binary.LittleEndian.PutUint32(b, uint32(len(recs)))
		for _, r := range recs {
			b = append(b, r...)
		}
		return b
	}
	if _, err := DecodeSlotRegion(regionOf(enc(good1), enc(good2))); err != nil {
		t.Fatalf("the control region: %v", err)
	}
	for _, c := range cases {
		wire := wireOf(t, c.rec)
		if got, err := DecodeSlotRecord(wire); !errors.Is(err, ErrInvalid) || got != nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: decoded %v, %v; want a refusal naming %q", c.name, got != nil, err, c.want)
			continue
		}
		for pos, recs := range [][][]byte{
			{wire, enc(good1), enc(good2)},
			{enc(good1), wire, enc(good2)},
			{enc(good1), enc(good2), wire},
			{wire},
		} {
			if got, err := DecodeSlotRegion(regionOf(recs...)); !errors.Is(err, ErrInvalid) || got != nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s, in a region (case %d): decoded %v, %v; want the region refused whole by %q", c.name, pos, got != nil, err, c.want)
			}
		}
	}

	// What the rule admits, so that the refusals above are the rule's: a
	// retired P-384 record, a phone's key source on P-384, and an epk that is
	// the negation of another valid one.
	for name, s := range map[string]SlotRecord{
		"a retired P-384 record": hw(func(s *SlotRecord) { s.State = SlotRetired }),
		"key_source 3 on P-384":  hw(func(s *SlotRecord) { s.KeySource = KeySourcePhoneNative }),
		"a negated epk":          hw(func(s *SlotRecord) { s.EPK = p384Negate(s.EPK) }),
	} {
		back, err := DecodeSlotRecord(wireOf(t, s))
		if err != nil {
			t.Errorf("%s refused: %v", name, err)
			continue
		}
		if again, err := back.Encode(); err != nil || !bytes.Equal(again, wireOf(t, s)) {
			t.Errorf("%s: the round trip is not byte-exact: %v", name, err)
		}
	}

	// An empty record is all zero, its curve included: R42 speaks of non-empty
	// records, and an empty one that names a curve is not empty.
	if _, err := DecodeSlotRecord(wireOf(t, SlotRecord{State: SlotEmpty, Curve: CurveP384})); !errors.Is(err, ErrInvalid) {
		t.Errorf("an empty record carrying curve_id 3 decoded: %v", err)
	}
}

// R34 on 97-byte keys: the whole encoding is compared, across states. A
// retired record counts, an epk is not a slot_pubkey, and the negated point is
// another key (its private scalar is n - d, which no token that answers to P
// holds), so it is let be.
func TestR34On97ByteKeys(t *testing.T) {
	a := hardwareSlot()
	b := hardwareSlot()
	b.RecipientID = fill16(0xA9)
	b.State = SlotRetired
	if _, err := DecodeSlotRegion(encodeRegion(t, region(a, b))); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "repeats slot_pubkey") {
		t.Fatalf("an active and a retired record with one 97-byte slot_pubkey: %v", err)
	}
	if _, err := DecodeSlotRegion(encodeRegion(t, region(a, SlotRecord{}, b))); !errors.Is(err, ErrInvalid) {
		t.Fatalf("the same, an empty record between them: %v", err)
	}
	b.SlotPubkey = append([]byte(nil), a.EPK...) // another token, whose key happens to be a's epk
	if _, err := DecodeSlotRegion(encodeRegion(t, region(a, b))); err != nil {
		t.Fatalf("a slot_pubkey equal to another record's epk refused: %v", err)
	}
	b.SlotPubkey = p384Negate(a.SlotPubkey)
	if bytes.Equal(b.SlotPubkey, a.SlotPubkey) || !bytes.Equal(b.SlotPubkey[:49], a.SlotPubkey[:49]) {
		t.Fatal("the fixture: the negated key is not the same X with another Y")
	}
	if _, err := DecodeSlotRegion(encodeRegion(t, region(a, b))); err != nil {
		t.Fatalf("a key and its negation refused as one token: %v", err)
	}
}

// R14 over a P-384 record, by offsets counted by hand from §6: the AAD holds
// curve_id at byte 3 and both 97-byte keys whole, each behind its u16 length,
// and ends with vault_id. A negated epk, which gives the token the same H,
// moves the AAD in its Y coordinate and nowhere else: the AAD is what binds
// the stored epk (FORMAT §19.1).
func TestAADBindsCurveAndBothKeys(t *testing.T) {
	s := hardwareSlot()
	vault := fill16(0x55)
	aad, err := s.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	// slot_state, slot_type, key_source, curve_id (4) ‖ recipient_id (16) ‖
	// flags (4) ‖ u16 + label (2 + 19) ‖ created_at (8) = 53.
	const epkLen, epkAt, pubLen, pubAt = 53, 55, 152, 154
	if len(aad) != 358 || len(s.Label) != 19 {
		t.Fatalf("AAD %d bytes over a %d-byte label, want 358 over 19", len(aad), len(s.Label))
	}
	if aad[0] != 1 || aad[1] != 1 || aad[2] != 1 || aad[3] != 3 {
		t.Fatalf("AAD opens % x, want state 1, type 1, key_source 1, curve_id 3", aad[:4])
	}
	if binary.LittleEndian.Uint16(aad[epkLen:]) != 97 || !bytes.Equal(aad[epkAt:epkAt+97], s.EPK) {
		t.Fatal("the AAD does not hold epk whole behind its length")
	}
	if binary.LittleEndian.Uint16(aad[pubLen:]) != 97 || !bytes.Equal(aad[pubAt:pubAt+97], s.SlotPubkey) {
		t.Fatal("the AAD does not hold slot_pubkey whole behind its length")
	}
	if !bytes.Equal(aad[len(aad)-16:], vault[:]) || !bytes.Equal(aad[len(aad)-28:len(aad)-16], s.WrapNonce[:]) {
		t.Fatal("the AAD does not end with wrap_nonce and vault_id")
	}
	differs := func(other []byte) (first, last int) {
		first = -1
		for i := range aad {
			if aad[i] != other[i] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		return first, last
	}
	neg := s
	neg.EPK = p384Negate(s.EPK)
	negAAD, err := neg.AAD(vault)
	if err != nil {
		t.Fatalf("a negated epk is a valid point: %v", err)
	}
	if first, last := differs(negAAD); first < epkAt+49 || last >= epkAt+97 {
		t.Fatalf("a negated epk moves AAD bytes %d to %d, want only its Y at [%d, %d)", first, last, epkAt+49, epkAt+97)
	}
	phone := s
	phone.KeySource = KeySourcePhoneNative
	phoneAAD, err := phone.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	if first, last := differs(phoneAAD); first != 2 || last != 2 {
		t.Fatalf("key_source moves AAD bytes %d to %d, want byte 2 alone", first, last)
	}
	swapped := s
	swapped.EPK, swapped.SlotPubkey = s.SlotPubkey, s.EPK
	swappedAAD, err := swapped.AAD(vault)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(swappedAAD, aad) {
		t.Fatal("epk and slot_pubkey exchanged leave the AAD as it was")
	}
}

// §19's sizes, each from the encoder: a hardware record with a label of 0, 19
// and 480 bytes, its record_len and its AAD; and the three regions the text
// counts at the keystore's 480-byte label bound, each of which still decodes.
func TestSizesOfRevision3(t *testing.T) {
	vault := fill16(0x55)
	for _, c := range []struct{ label, record, recordLen, aad int }{
		{0, 383, 379, 339},
		{19, 402, 398, 358},
		{480, 863, 859, 819},
	} {
		s := hardwareSlot()
		s.Label = strings.Repeat("y", c.label)
		b, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		aad, err := s.AAD(vault)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) != c.record || int(binary.LittleEndian.Uint32(b)) != c.recordLen || len(aad) != c.aad {
			t.Errorf("a %d-byte label: record %d, record_len %d, AAD %d; want %d, %d, %d (FORMAT §19)",
				c.label, len(b), binary.LittleEndian.Uint32(b), len(aad), c.record, c.recordLen, c.aad)
		}
	}
	label := strings.Repeat("y", 480)
	hard := func(i int) SlotRecord {
		s := hardwareSlot()
		s.RecipientID = idN(1000 + i)
		s.SlotPubkey, s.EPK = p384Point(byte(1+i)), p384Point(byte(0x80+i))
		s.Label = label
		return s
	}
	soft := func(i int) SlotRecord {
		s := softwareSlot(SlotRecovery)
		s.RecipientID = idN(2000 + i)
		s.SlotPubkey = seq(byte(i), 32)
		s.Label = label
		return s
	}
	build := func(softN, hardN int) *SlotRegion {
		r := &SlotRegion{}
		for i := 0; i < softN; i++ {
			r.Slots = append(r.Slots, soft(i))
		}
		for i := 0; i < hardN; i++ {
			r.Slots = append(r.Slots, hard(i))
		}
		return r
	}
	for _, c := range []struct {
		name         string
		softN, hardN int
		want         int
	}{
		{"32 hardware slots", 0, 32, 27_648},
		{"32 software slots, the worst case", 32, 0, 123_840},
		{"31 software slots and one hardware slot", 31, 1, 120_834},
	} {
		b := encodeRegion(t, build(c.softN, c.hardN))
		if len(b) != c.want || len(b) > SlotRegionSize {
			t.Errorf("%s: %d bytes, want %d within %d (FORMAT §19)", c.name, len(b), c.want, SlotRegionSize)
		}
		if d, err := DecodeSlotRegion(b); err != nil || len(d.Slots) != c.softN+c.hardN {
			t.Errorf("%s does not decode: %v", c.name, err)
		}
	}
}
