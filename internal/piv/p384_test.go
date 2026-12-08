//go:build windows

package piv

import (
	"bytes"
	"crypto"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"testing"

	pivgo "github.com/go-piv/piv-go/v2/piv"
)

// The tests of FORMAT Revision 3 at the token (ruled 2026-12-07): P-384 is
// the one curve the package uses, generates and exposes; every key carries
// a display-only digest; Adoptable is Usable and generated on the token; and
// the three new sentinels.

func spkiDigest(t *testing.T, pub crypto.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	return sum[:]
}

// A P-256 key (the owner's 9d, Revision 2's shape) and an RSA key expose no
// public key and carry the digest of their SubjectPublicKeyInfo, which
// Usable, Adoptable and Find ignore; an imported, well-policied P-384 key is
// usable and not adoptable; a generated one is both; a certificate alone
// carries no digest.
func TestEveryKeyCarriesADigestAndOnlyP384AKey(t *testing.T) {
	fx := newFixture(t)
	k256 := fx.dev.addKeyOf(0x9d, pivgo.AlgorithmEC256, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways, pivgo.OriginGenerated)
	rsaKey := fx.dev.addRSA(0x82)
	imported := fx.dev.addKeyOf(0x83, pivgo.AlgorithmEC384, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways, pivgo.OriginImported)
	generated := fx.dev.addKey(0x84, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways)
	fx.dev.slots[0x85] = &fakeSlot{cert: true}
	c := open(t)
	defer c.Close()

	for _, tc := range []struct {
		slot      Slot
		alg       Algorithm
		pub       crypto.PublicKey
		exposed   []byte
		usable    bool
		adoptable bool
	}{
		{SlotKeyManagement, AlgorithmP256, &k256.PublicKey, nil, false, false},
		{0x82, AlgorithmRSA2048, &rsaKey.PublicKey, nil, false, false},
		{0x83, AlgorithmP384, &imported.PublicKey, pubBytes(imported), true, false},
		{0x84, AlgorithmP384, &generated.PublicKey, pubBytes(generated), true, true},
	} {
		info, err := c.Inspect(tc.slot)
		if err != nil {
			t.Fatalf("slot %s: %v", tc.slot, err)
		}
		if info.Algorithm != tc.alg || !bytes.Equal(info.PublicKey, tc.exposed) || info.Usable() != tc.usable || info.Adoptable() != tc.adoptable {
			t.Errorf("slot %s: %s, key %x, usable %v, adoptable %v (%s)", tc.slot, info.Algorithm, info.PublicKey, info.Usable(), info.Adoptable(), info.WhyNotUsable())
		}
		if want := spkiDigest(t, tc.pub); !bytes.Equal(info.PublicKeySHA256, want) {
			t.Errorf("slot %s: digest %x, want %x", tc.slot, info.PublicKeySHA256, want)
		}
		// The predicates do not read the digest: taking it away changes
		// nothing, and a digest alone makes no key usable.
		bare := info
		bare.PublicKeySHA256 = nil
		if bare.Usable() != tc.usable || bare.Adoptable() != tc.adoptable {
			t.Errorf("slot %s: the predicates read the digest", tc.slot)
		}
	}
	if info, err := c.Inspect(0x85); err != nil || info.PublicKeySHA256 != nil || info.PublicKey != nil {
		t.Errorf("a certificate alone: %+v %v", info, err)
	}

	// Find wants 97 bytes and matches the exposed key alone: a P-256 key's
	// 65 bytes are an argument it refuses, a digest is too, and the P-256
	// point zero-padded to 97 bytes matches nothing.
	if _, err := c.Find(pubBytes(k256)); !errors.Is(err, ErrParams) {
		t.Errorf("find a P-256 key: %v", err)
	}
	d := spkiDigest(t, &k256.PublicKey)
	if _, err := c.Find(d); !errors.Is(err, ErrParams) {
		t.Errorf("find by digest: %v", err)
	}
	if _, err := c.Find(append(make([]byte, 97-65), pubBytes(k256)...)); !errors.Is(err, ErrNoKey) {
		t.Errorf("find a padded P-256 key: %v", err)
	}
	if k, err := c.Find(pubBytes(imported)); err != nil || k.Slot != 0x83 {
		t.Errorf("find the imported key: %+v %v", k, err)
	}
	// Token asks Usable: the imported key is a key the package may use
	// when a vault already names it; adopting it is the app's question.
	if _, err := c.Token(pubBytes(imported), &testPrompter{}); err != nil {
		t.Errorf("token of the imported key: %v", err)
	}
	if _, err := c.Token(pubBytes(k256), &testPrompter{}); !errors.Is(err, ErrParams) {
		t.Errorf("token of a P-256 key: %v", err)
	}
	if s, err := c.FirstEmptySlot(); err != nil || s != 0x86 {
		t.Errorf("first empty: %v %v", s, err)
	}
	if fx.dev.generates != 0 {
		t.Fatal("the package generated while reading")
	}
}

// ErrCannotGenerate is the card refusing the GENERATE itself, with a status
// word that is not about security, after the management key was accepted;
// nothing is made. A security status, a refused management key and a card
// that went away are not it.
func TestGenerateTheCardCannotMake(t *testing.T) {
	fx := newFixture(t)
	c := open(t)
	defer c.Close()
	for _, sw := range []string{"6a80", "6d00", "6a81", "6b00"} {
		fx.dev.refuseGenerate = sw
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: SlotKeyManagement})
		if !errors.Is(err, ErrCannotGenerate) || errors.Is(err, ErrManagementKey) || info.Algorithm != AlgorithmUnknown {
			t.Errorf("status %s: %+v %v", sw, info, err)
		}
	}
	for _, sw := range []string{"6982", "6983", "63c2"} {
		fx.dev.refuseGenerate = sw
		if _, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: SlotKeyManagement}); err == nil || errors.Is(err, ErrCannotGenerate) {
			t.Errorf("security status %s: %v", sw, err)
		}
	}
	fx.dev.refuseGenerate = ""
	if _, err := c.Generate(bytes.Repeat([]byte{9}, 32), GenerateOptions{Slot: SlotKeyManagement}); !errors.Is(err, ErrManagementKey) || errors.Is(err, ErrCannotGenerate) {
		t.Errorf("a refused management key: %v", err)
	}
	fx.dev.failGenerate = errors.New("transmitting request: the smart card has been removed, so further communication is not possible")
	if _, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: SlotKeyManagement}); !errors.Is(err, ErrNoCard) || errors.Is(err, ErrCannotGenerate) {
		t.Errorf("a card pulled under the handshake: %v", err)
	}
	fx.dev.failGenerate = nil
	if _, err := c.Inspect(SlotKeyManagement); !errors.Is(err, ErrEmpty) {
		t.Fatalf("a refused GENERATE left something: %v", err)
	}
	if !securityStatus(0x6982) || !securityStatus(0x6983) || !securityStatus(0x63c0) || securityStatus(0x6a80) || securityStatus(0x9000) {
		t.Error("securityStatus")
	}
}

// A made key that reads back as one the package may not adopt comes back
// WITH ErrGeneratedUnusable and its KeyInfo — it exists and stays — and a
// second Generate into that slot is refused as occupied, never sent.
func TestAGeneratedKeyThatIsNotAdoptable(t *testing.T) {
	for name, made := range map[string]func(*fakeSlot){
		"imported":     func(s *fakeSlot) { s.origin = pivgo.OriginImported },
		"cached touch": func(s *fakeSlot) { s.touchPolicy = pivgo.TouchPolicyCached },
		"no PIN":       func(s *fakeSlot) { s.pinPolicy = pivgo.PINPolicyNever },
	} {
		t.Run(name, func(t *testing.T) {
			fx := newFixture(t)
			fx.dev.madeAs = made
			c := open(t)
			defer c.Close()
			info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
			if !errors.Is(err, ErrGeneratedUnusable) || errors.Is(err, ErrUnsupported) || info.Slot != 0x82 || info.Algorithm != AlgorithmP384 || info.Adoptable() {
				t.Fatalf("%+v %v", info, err)
			}
			if fx.dev.generates != 1 || !fx.dev.slots[0x82].hasKey() {
				t.Fatalf("generates=%d", fx.dev.generates)
			}
			if _, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82}); !errors.Is(err, ErrOccupied) || fx.dev.generates != 1 {
				t.Fatalf("a second Generate over the made key: %v generates=%d", err, fx.dev.generates)
			}
		})
	}
}

// A reset during GENERATE never leads to two GENERATE commands over a key
// the card made: the made key is read back, adoptable or not, with exactly
// one GENERATE; a GENERATE the reset swallowed is sent once more into the
// slot it left empty. Under Overwrite (a package option the app never sets)
// a P-256 key that was there is told from the key made by its
// SubjectPublicKeyInfo, whatever its algorithm.
func TestAResetDuringGenerateNeverMakesTwoKeys(t *testing.T) {
	t.Run("made, adoptable", func(t *testing.T) {
		fx := newFixture(t)
		c := open(t)
		defer c.Close()
		fx.dev.resetAfterGenerate = true
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
		if err != nil || !info.Adoptable() || fx.dev.generates != 1 || fx.dev.reopens != 1 {
			t.Fatalf("%+v %v generates=%d reopens=%d", info, err, fx.dev.generates, fx.dev.reopens)
		}
	})
	t.Run("made, not adoptable", func(t *testing.T) {
		fx := newFixture(t)
		c := open(t)
		defer c.Close()
		fx.dev.resetAfterGenerate = true
		fx.dev.madeAs = func(s *fakeSlot) { s.origin = pivgo.OriginImported }
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
		if !errors.Is(err, ErrGeneratedUnusable) || info.Slot != 0x82 || len(info.PublicKey) != 97 || fx.dev.generates != 1 {
			t.Fatalf("%+v %v generates=%d", info, err, fx.dev.generates)
		}
	})
	t.Run("swallowed", func(t *testing.T) {
		fx := newFixture(t)
		c := open(t)
		defer c.Close()
		fx.dev.resetBeforeGenerate = true
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
		if err != nil || !info.Adoptable() || fx.dev.generates != 1 || fx.dev.reopens != 1 {
			t.Fatalf("%+v %v generates=%d reopens=%d", info, err, fx.dev.generates, fx.dev.reopens)
		}
	})
	t.Run("overwrite, a P-256 key there, made", func(t *testing.T) {
		fx := newFixture(t)
		fx.dev.addKeyOf(0x9d, pivgo.AlgorithmEC256, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways, pivgo.OriginGenerated)
		c := open(t)
		defer c.Close()
		fx.dev.resetAfterGenerate = true
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: SlotKeyManagement, Overwrite: true})
		if err != nil || info.Algorithm != AlgorithmP384 || fx.dev.generates != 1 {
			t.Fatalf("%+v %v generates=%d", info, err, fx.dev.generates)
		}
	})
	t.Run("overwrite, a P-256 key there, swallowed", func(t *testing.T) {
		fx := newFixture(t)
		fx.dev.addKeyOf(0x9d, pivgo.AlgorithmEC256, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways, pivgo.OriginGenerated)
		c := open(t)
		defer c.Close()
		fx.dev.resetBeforeGenerate = true
		info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: SlotKeyManagement, Overwrite: true})
		if err != nil || info.Algorithm != AlgorithmP384 || fx.dev.generates != 1 || fx.dev.reopens != 1 {
			t.Fatalf("%+v %v generates=%d reopens=%d", info, err, fx.dev.generates, fx.dev.reopens)
		}
	})
	// madeHere itself: a key whose public half cannot be compared counts as
	// made, so doubt never leads to a second GENERATE.
	key := KeyInfo{Algorithm: AlgorithmP384, spki: []byte{1}}
	for _, tc := range []struct {
		name         string
		after, prior KeyInfo
		want         bool
	}{
		{"empty after", KeyInfo{}, KeyInfo{}, false},
		{"a certificate alone after", KeyInfo{Certificate: true}, KeyInfo{}, false},
		{"a key into an empty slot", key, KeyInfo{}, true},
		{"the same key", key, key, false},
		{"another key", key, KeyInfo{Algorithm: AlgorithmP256, spki: []byte{2}}, true},
		{"cannot compare", KeyInfo{Algorithm: AlgorithmRSA2048}, KeyInfo{Algorithm: AlgorithmRSA2048}, true},
	} {
		if got := madeHere(tc.after, tc.prior); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

// A token answer that is not 48 bytes is ErrBadAnswer, zeroed, never padded
// or trimmed (FORMAT R5); 48 bytes pass. An epk that is a P-256 point never
// reaches the card.
func TestATokenAnswerOfTheWrongLength(t *testing.T) {
	fx := newFixture(t)
	k := fx.dev.addKey(0x9d, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways)
	c := open(t)
	defer c.Close()
	tok, err := c.Token(pubBytes(k), &testPrompter{pins: []string{"123456"}})
	if err != nil {
		t.Fatal(err)
	}
	eph, _ := ecdh.P384().GenerateKey(rand.Reader)
	p256, _ := ecdh.P256().GenerateKey(rand.Reader)
	if _, err := tok.ECDH(p256.PublicKey().Bytes()); !errors.Is(err, ErrParams) || fx.dev.ecdhCalls != 0 {
		t.Fatalf("a P-256 epk: %v calls=%d", err, fx.dev.ecdhCalls)
	}
	var handed []byte
	for _, n := range []int{0, 32, 47, 49, 96} {
		fx.dev.answer = func(h []byte) []byte {
			handed = bytes.Repeat([]byte{0xa5}, n)
			return handed
		}
		got, err := tok.ECDH(eph.PublicKey().Bytes())
		if !errors.Is(err, ErrBadAnswer) || errors.Is(err, ErrUnsupported) || got != nil {
			t.Fatalf("an answer of %d bytes: %x %v", n, got, err)
		}
		if !bytes.Equal(handed, make([]byte, n)) {
			t.Fatalf("an answer of %d bytes was not zeroed", n)
		}
	}
	fx.dev.answer = nil
	want, _ := eph.ECDH(mustECDH(k))
	if got, err := tok.ECDH(eph.PublicKey().Bytes()); err != nil || len(got) != 48 || !bytes.Equal(got, want) {
		t.Fatalf("48 bytes: %x %v", got, err)
	}
}

// The three sentinels keep their identity through mapErr, and each names
// itself.
func TestTheNewSentinels(t *testing.T) {
	for _, s := range []error{ErrCannotGenerate, ErrGeneratedUnusable, ErrBadAnswer} {
		if got := mapErr(fmt.Errorf("%w: detail", s)); !errors.Is(got, s) {
			t.Errorf("%v lost through mapErr: %v", s, got)
		}
		for _, other := range []error{ErrUnsupported, ErrParams, ErrManagementKey} {
			if errors.Is(s, other) {
				t.Errorf("%v is %v", s, other)
			}
		}
	}
}

// A YubiKey can delete one key from a PIV slot from firmware 5.7 on
// (Amendment A, ruled 2026-12-07): the app words a full card's refusal by it.
func TestVersionDeletesKeys(t *testing.T) {
	for v, want := range map[Version]bool{
		{5, 7, 0}: true, {5, 7, 4}: true, {5, 8, 1}: true, {6, 0, 0}: true,
		{5, 6, 9}: false, {5, 4, 3}: false, {5, 3, 0}: false, {4, 9, 9}: false,
	} {
		if v.DeletesKeys() != want {
			t.Errorf("%s: %v", v, !want)
		}
	}
}

// A YubiKey whose 9d holds another program's P-256 key and whose 82 to 95
// are all taken is full, though 9a, 9c and 9e may be empty: the package
// never looks there (Amendment A, ruled 2026-12-07). Nothing is generated,
// and the firmware says which refusal the app words.
func TestAFullCard(t *testing.T) {
	for _, v := range []pivgo.Version{{Major: 5, Minor: 7, Patch: 4}, {Major: 5, Minor: 4, Patch: 3}} {
		fx := newFixture(t)
		fx.dev.version = v
		fx.dev.addKeyOf(0x9d, pivgo.AlgorithmEC256, pivgo.PINPolicyOnce, pivgo.TouchPolicyAlways, pivgo.OriginGenerated)
		for _, s := range AllSlots()[1:] {
			if s%2 == 0 {
				fx.dev.slots[uint32(s)] = &fakeSlot{cert: true}
			} else {
				fx.dev.addKey(uint32(s), pivgo.PINPolicyOnce, pivgo.TouchPolicyCached)
			}
		}
		c := open(t)
		if _, err := c.FirstEmptySlot(); !errors.Is(err, ErrFull) {
			t.Fatalf("firmware %v: %v", v, err)
		}
		if got, want := c.Version().DeletesKeys(), v.Minor >= 7; got != want {
			t.Fatalf("firmware %v: DeletesKeys %v", v, got)
		}
		if fx.dev.generates != 0 || len(fx.dev.namedOutsideAllowlist()) != 0 {
			t.Fatalf("firmware %v: generates=%d, named %x", v, fx.dev.generates, fx.dev.namedOutsideAllowlist())
		}
		c.Close()
	}
}
