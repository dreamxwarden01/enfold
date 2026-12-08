package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The enrolment of FORMAT Revision 3 (ruled 2026-12-07; APP.md §3 Keys):
// one curve, P-384; the key this unlock made on a YubiKey remembered by
// serial and slot from before GENERATE is sent (3a); the first adoptable
// key in 9d, then 82 to 95, taken before a key is made (3b, the owner's
// ruling 3 a); else a key made in the first empty slot (3c), never with
// Overwrite; WillGenerate on the PIN's step only while a key is about to be
// made; token.cannot_make; and a full YubiKey refused in the words its
// firmware allows, with nothing asked and nothing written (Amendment A). The
// fake cards stand in for the YubiKeys; nothing here opens a real one. None
// runs in parallel.

// testHexKey is a 24-byte management key as the user would type it.
const testHexKey = "0102030405060708090a0b0c0d0e0f101112131415161718"

// foreign9dCard is a YubiKey whose 9d holds a P-256 key, which Enfold
// neither reads nor touches, its management key stored behind its PIN.
func foreign9dCard() *fakeCard {
	card := newFakeCard("123456")
	card.mgmt = make([]byte, 24)
	card.addForeign(0x9d, "P-256")
	return card
}

// addVault is a vault of two recovery keys and a core over it, card in the
// reader, unlocked with the first, the recorder reset; and its digits.
func addVault(t *testing.T, card *fakeCard) (*harness, *fakeCards, string) {
	t.Helper()
	cards := readerWith(card)
	r1, first := newRecoverySpec(t, "paper")
	r2, _ := newRecoverySpec(t, "paper 2")
	h := rekeyHarness(t, cards, "", first, r1, r2)
	h.unlockWithRecovery(first)
	h.rec.reset()
	return h, cards, first
}

// beginAdd begins Add a YubiKey and proves it with digits, and returns the
// mark from before the act.
func (h *harness) beginAdd(digits string) int {
	h.t.Helper()
	mark := h.mark()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollToken, Label: "Desk YubiKey"}); e != nil {
		h.t.Fatalf("begin: %v", e)
	}
	h.answerRecovery(digits)
	return mark
}

// addEnd waits for Add a YubiKey's end, closes a failure parked until the
// page closes it, and waits for the ceremony to be gone.
func (h *harness) addEnd() CeremonyState {
	h.t.Helper()
	st := h.rec.waitFor(h.t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Kind == "enroll" && (s.Step == StepDone || s.Step == StepFailed)
	}).(CeremonyState)
	if st.Step == StepFailed {
		h.c.CancelUnlock()
	}
	h.noCeremony()
	return st
}

// pinPrompt waits for the next PIN prompt and returns its state.
func (h *harness) pinPrompt() CeremonyState {
	h.t.Helper()
	return h.rec.waitCeremony(h.t, StepPIN, true)
}

// submit answers prompt p of kind with value.
func (h *harness) submit(kind string, p CeremonyState, value string) {
	h.t.Helper()
	if e := h.c.SubmitSecret(kind, p.PromptID, value); e != nil {
		h.t.Fatalf("submit %s: %v", kind, e)
	}
}

// slotKey is the public key of the unlock method labelled label.
func (h *harness) slotKey(label string) []byte {
	h.t.Helper()
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	for _, s := range h.c.vault.slots {
		if s.Label == label {
			return s.PublicKey
		}
	}
	h.t.Fatalf("no slot %q", label)
	return nil
}

// pubIn is the public key the card holds in slot (nil when none).
func (f *fakeCard) pubIn(slot Slot) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.keys[slot]; ok {
		return k.PublicKey().Bytes()
	}
	return nil
}

// generated is the slots GENERATE reached, and how many Generate calls
// asked for Overwrite.
func (f *fakeCard) generated() ([]Slot, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.generatedIn), f.overwrites
}

// askedNothing fails the test if, from mark on, a PIN or a management key
// was asked, or a key was said to be about to be made.
func (h *harness) askedNothing(mark int, what string) {
	h.t.Helper()
	for _, s := range h.ceremoniesSince(mark) {
		if s.Step == StepPIN || s.Step == StepManagementKey || s.WillGenerate {
			h.t.Fatalf("%s: %+v", what, s)
		}
	}
}

// A YubiKey whose 9d holds a P-256 key (the owner's main YubiKey's shape):
// Enfold makes its own P-384 key in 82, never targets 9d, never sets
// Overwrite; the PIN's step says a key is about to be made; the key made
// is the one enrolled, and the log says how long GENERATE took.
func TestAP256KeyIn9dGivesAP384KeyIn82(t *testing.T) {
	card := foreign9dCard()
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	p := h.pinPrompt()
	if !p.WillGenerate {
		t.Fatalf("the PIN before a key is made does not say so: %+v", p)
	}
	h.submit("pin", p, "123456")
	st := h.addEnd()
	if st.Step != StepDone || !st.Generated || st.WillGenerate {
		t.Fatalf("the end: %+v", st)
	}
	in, over := card.generated()
	if !slices.Equal(in, []Slot{0x82}) || over != 0 {
		t.Fatalf("GENERATE reached %v, Overwrite asked %d times", in, over)
	}
	card.mu.Lock()
	alg := card.foreign[0x9d]
	card.mu.Unlock()
	if alg != "P-256" {
		t.Fatalf("9d now holds %q", alg)
	}
	pub := h.slotKey("Desk YubiKey")
	if len(pub) != format.P384PubSize || string(pub) != string(card.pubIn(0x82)) {
		t.Fatalf("the enrolled key is not 82's 97-byte key: %x", pub)
	}
	if !h.logged("generated in 82 in ") {
		t.Fatal("the log does not say how long GENERATE took")
	}
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("made lists %d serials after the key was enrolled", n)
	}
}

// An imported P-384 key in 82 is usable but never adopted (somebody else
// may know it): a key is made in 83 and enrolled.
func TestAnImportedKeyIsNotAdopted(t *testing.T) {
	card := foreign9dCard()
	imported := card.addImported(0x82)
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	if p := h.pinPrompt(); !p.WillGenerate {
		t.Fatalf("the PIN: %+v", p)
	} else {
		h.submit("pin", p, "123456")
	}
	if st := h.addEnd(); st.Step != StepDone || !st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if in, over := card.generated(); !slices.Equal(in, []Slot{0x83}) || over != 0 {
		t.Fatalf("GENERATE reached %v, Overwrite %d", in, over)
	}
	pub := h.slotKey("Desk YubiKey")
	if string(pub) == string(imported) || string(pub) != string(card.pubIn(0x83)) {
		t.Fatal("the imported key was adopted, or 83's key was not enrolled")
	}
}

// The order a key is adopted in (the owner's ruling 3 a): the first
// adoptable key in 9d, then 82 to 95, whatever order the card lists its
// keys in; an imported, an unusable, a P-256 key and a certificate alone
// are passed over; a key listed in 9a, 9c or 9e is never Enfold's.
func TestTheFirstAdoptableKeyIsTaken(t *testing.T) {
	k := func(slot Slot, adoptable bool) KeyInfo {
		return KeyInfo{Slot: slot, PublicKey: []byte{byte(slot)}, Usable: adoptable, Adoptable: adoptable}
	}
	for _, c := range []struct {
		name string
		keys []KeyInfo
		want Slot // 0: none
	}{
		{"9d first", []KeyInfo{k(0x82, true), k(0x9d, true)}, 0x9d},
		{"82 before 95", []KeyInfo{k(0x95, true), k(0x82, true)}, 0x82},
		{"past the unusable", []KeyInfo{k(0x9d, false), k(0x82, false), k(0x83, true)}, 0x83},
		{"usable but imported", []KeyInfo{{Slot: 0x82, PublicKey: []byte{1}, Usable: true}}, 0},
		{"P-256: no public key", []KeyInfo{{Slot: 0x9d, Algorithm: "P-256"}}, 0},
		{"not Enfold's slots", []KeyInfo{k(0x9a, true), k(0x9c, true), k(0x9e, true), k(0x81, true), k(0x96, true)}, 0},
		{"nothing", nil, 0},
	} {
		got, ok := firstAdoptable(c.keys)
		if (c.want == 0) == ok || (ok && got.Slot != c.want) {
			t.Errorf("%s: %v, %v", c.name, got.Slot, ok)
		}
	}
	// Through an act: 9d's P-256 key and 82's imported key are passed
	// over, 83's adopted; no PIN is asked before the proof's, no
	// management key, nothing made, not counted as made.
	card := foreign9dCard()
	card.addImported(0x82)
	pub83 := card.addKey(0x83, true)
	card.addKey(0x85, true)
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	p := h.pinPrompt()
	if p.WillGenerate {
		t.Fatalf("the proof's PIN says a key will be made: %+v", p)
	}
	h.submit("pin", p, "123456")
	if st := h.addEnd(); st.Step != StepDone || st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.Step == StepManagementKey || s.WillGenerate {
			t.Fatalf("an adoption asked for a management key or said a key would be made: %+v", s)
		}
	}
	if card.generateCount() != 0 || string(h.slotKey("Desk YubiKey")) != string(pub83) {
		t.Fatal("83's key was not the one adopted, or a key was made")
	}
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("an adoption was remembered as made: %d", n)
	}
}

// createWith creates a vault over c with the card in the reader as its
// first YubiKey, answering the PIN prompts with pin, and returns the
// states from the act's start and the act's last state.
func createWith(t *testing.T, c *Core, rec *recorder, path, pin string) ([]CeremonyState, CeremonyState) {
	t.Helper()
	rec.reset()
	if e := c.CreateVault(path, "Mine", EnrollOptions{Kind: EnrollToken, Label: "Desk"}, false); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPIN, true)
	if e := c.SubmitSecret("pin", p.PromptID, pin); e != nil {
		t.Fatal(e)
	}
	rec.waitState(t, StateUnlocked)
	var states []CeremonyState
	for _, e := range rec.snapshot() {
		if s, ok := e.payload.(CeremonyState); ok {
			states = append(states, s)
		}
	}
	return states, states[len(states)-1]
}

// A later vault on the same YubiKey (Enfold keeps one vault, so the first
// was moved away and Enfold started again): the key the first vault's
// creation made is adopted, with no management key and no new key, and the
// made-key line never shows.
func TestALaterVaultOnTheSameYubiKeyAdoptsItsKey(t *testing.T) {
	card := foreign9dCard()
	cards := readerWith(card)
	dir := t.TempDir()
	c1, rec1 := freshCoreWithCards(t, dir+"/data1", cards)
	first, _ := createWith(t, c1, rec1, dir+"/v1.eks", "123456")
	if !slices.ContainsFunc(first, func(s CeremonyState) bool { return s.WillGenerate }) {
		t.Fatal("the first vault's creation never said a key would be made")
	}
	c1.Lock()
	rec1.waitState(t, StateLocked)
	if n := card.generateCount(); n != 1 {
		t.Fatalf("%d GENERATEs for the first vault", n)
	}
	made := card.pubIn(0x82)

	c2, rec2 := freshCoreWithCards(t, dir+"/data2", cards)
	states, _ := createWith(t, c2, rec2, dir+"/v2.eks", "123456")
	for _, s := range states {
		if s.Step == StepManagementKey || s.WillGenerate || s.Generated {
			t.Fatalf("the later vault asked for a management key, or made a key: %+v", s)
		}
	}
	if n := card.generateCount(); n != 1 {
		t.Fatalf("%d GENERATEs: the later vault made a key of its own", n)
	}
	c2.mu.Lock()
	var pub []byte
	for _, s := range c2.vault.slots {
		if s.Label == "Desk" {
			pub = s.PublicKey
		}
	}
	c2.mu.Unlock()
	if string(pub) != string(made) {
		t.Fatal("the later vault does not hold the key the first one made")
	}
}

// "Already unlocks" with the vault's key in 82 (9d a P-256 key): under a
// recovery key's proof the YubiKey is refused on insertion as a wait and
// asked nothing; under a YubiKey's proof the wait for that YubiKey to leave
// comes first, and put back it meets the same refusal, asked nothing.
func TestAYubiKeyWhoseKeyIn82AlreadyUnlocks(t *testing.T) {
	t.Run("a recovery key's proof", func(t *testing.T) {
		card := foreign9dCard()
		pub82 := card.addKey(0x82, true)
		cards := readerWith(card)
		r, digits := newRecoverySpec(t, "Paper")
		h := rekeyHarness(t, cards, "", digits, keystore.HardwareSlot{PublicKey: pub82, Label: "Spare-slot key"}, r)
		h.unlockWithRecovery(digits)
		h.rec.reset()
		mark := h.mark()
		if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollToken, Label: "again", WithRecoveryKey: true}); e != nil {
			t.Fatal(e)
		}
		h.answerRecovery(digits)
		h.waitSwap("Spare-slot key", CodeDuplicateSlot)
		time.Sleep(2 * readerPoll)
		h.noPINSince(mark, "the YubiKey whose key in 82 already unlocks")
		if card.verifyCount() != 0 || card.ecdhCount() != 0 || card.generateCount() != 0 {
			t.Fatalf("%d VERIFYs, %d agreements, %d GENERATEs", card.verifyCount(), card.ecdhCount(), card.generateCount())
		}
		h.c.CancelUnlock()
		h.end()
	})
	t.Run("a YubiKey's proof", func(t *testing.T) {
		card := foreign9dCard()
		pub82 := card.addKey(0x82, true)
		cards := readerWith(card)
		h := newHarness(t, cards, pub82)
		swap := h.beginTokenEnrolByYubiKey()
		if swap.RemoveLabel != "Test key" || swap.Error != "" {
			t.Fatalf("the first swap is not the proving YubiKey's wait to leave: %+v", swap)
		}
		time.Sleep(3 * readerPoll)
		if st := h.status(); st.Ceremony == nil || st.Ceremony.Step != StepSwapKey || st.Ceremony.Error != "" {
			t.Fatalf("the wait to leave did not hold: %+v", st.Ceremony)
		}
		verifies, gens := card.verifyCount(), card.generateCount()
		cards.setReaders()
		h.rec.waitCeremony(t, StepWaitingForKey, false)
		asked := h.mark()
		cards.setReaders("Yubico A")
		h.waitSwap("Test key", CodeDuplicateSlot)
		h.noPINSince(asked, "the proving YubiKey put back")
		if card.verifyCount() != verifies || card.generateCount() != gens {
			t.Fatal("the proving YubiKey put back was asked for its PIN or given a key")
		}
		h.c.CancelUnlock()
		h.end()
	})
}

// fullCard is a YubiKey with no free slot for Enfold: 9d a P-256 key, and
// 82 to 95 taken by keys and certificates Enfold may not adopt.
func fullCard(fixedFirmware bool) *fakeCard {
	card := foreign9dCard()
	card.fixedFirmware = fixedFirmware
	for s := Slot(0x82); s <= 0x95; s++ {
		switch s % 4 {
		case 0:
			card.addForeign(s, "RSA2048")
		case 1:
			card.addKey(s, false)
		case 2:
			card.addImported(s)
		default:
			card.addCertOnly(s)
		}
	}
	return card
}

// Amendment A (ruled 2026-12-07): a YubiKey with no free slot is refused in
// the words its firmware allows — token.no_empty_slot from 5.7, which can
// delete one key; token.no_empty_slot_fixed before — before anything is
// asked of it: no PIN, no management key, no GENERATE, nothing
// remembered, nothing said to be made.
func TestAFullYubiKeyIsRefusedByItsFirmware(t *testing.T) {
	for _, c := range []struct {
		name  string
		fixed bool
		want  Code
	}{
		{"firmware 5.7.4", false, CodeTokenFull},
		{"firmware 5.4.3", true, CodeTokenFullFixed},
	} {
		t.Run(c.name, func(t *testing.T) {
			card := fullCard(c.fixed)
			h, _, digits := addVault(t, card)
			_, epoch := h.madeNow()
			mark := h.beginAdd(digits)
			st := h.addEnd()
			if st.Step != StepFailed || st.Error != c.want || st.Generated {
				t.Fatalf("the end: %+v", st)
			}
			h.askedNothing(mark, "a full YubiKey")
			if card.generateCount() != 0 || card.verifyCount() != 0 || card.ecdhCount() != 0 {
				t.Fatalf("%d GENERATEs, %d VERIFYs, %d agreements", card.generateCount(), card.verifyCount(), card.ecdhCount())
			}
			if n, e := h.madeNow(); n != 0 || e != epoch {
				t.Fatalf("made lists %d serials (epoch %d, was %d)", n, e, epoch)
			}
			if !anotherHelps(c.want) {
				t.Fatalf("%s does not offer another YubiKey", c.want)
			}
		})
	}
}

// Amendment A: 9d a key Enfold may not use and every spare slot full is
// full, as is a card whose only free slot is one Enfold never uses (9a,
// 9c, 9e: the card's interface lists none of them, FirstEmptySlot names
// none, and a key listed there is never adopted, TestTheFirstAdoptableKeyIsTaken).
// In Switch to a YubiKey… both codes stand with Use another YubiKey, and
// the next YubiKey is enrolled.
func TestAFullYubiKeyInTheSwitchOffersAnother(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		card := fullCard(fixed)
		h, cards := switchHarness(t, card)
		mark := h.mark()
		if e := h.c.BeginSwitchToToken(SwitchOptions{KeepPassword: true}); e != nil {
			t.Fatal(e)
		}
		h.proveWithPassword()
		want := CodeTokenFull
		if fixed {
			want = CodeTokenFullFixed
		}
		at := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepFailed && s.PromptID != "" && s.Error == want
		}).(CeremonyState)
		if at.Generated || at.WillGenerate {
			t.Fatalf("the refusal: %+v", at)
		}
		h.askedNothing(mark, "a full YubiKey in the switch")
		if card.generateCount() != 0 {
			t.Fatal("a GENERATE reached the full YubiKey")
		}
		h.submit("another", at, "")
		h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepSwapKey && s.RemoveLabel != ""
		})
		other, _ := cardWithKey("654321")
		other.serial = 7654321
		cards.setCard(other)
		cards.setReaders()
		cards.setReaders("Yubico B")
		h.answerPIN("654321")
		if st := h.ended(); st.Step != StepDone {
			t.Fatalf("firmware fixed %v: the next YubiKey: %+v", fixed, st)
		}
	}
}

// One test per management-key outcome (Q3 step 5; ruled 2026-12-07 that
// its ends stay as they were). Each refusal ends the act with nothing
// written to the card and nothing remembered; the key accepted makes one
// key, remembered until it is enrolled. The typed key never reaches a log
// line or an event.
func TestEveryManagementKeyOutcome(t *testing.T) {
	type answer int
	const (
		stored answer = iota // the PIN-protected key, nothing typed
		typed
		cancel
	)
	for _, c := range []struct {
		name     string
		mgmt     []byte // stored behind the PIN
		cardMgmt []byte // the card's own, when not the stored one
		how      answer
		text     string
		want     Code // "" for Done
	}{
		{"PIN-protected key accepted", make([]byte, 24), nil, stored, "", ""},
		{"PIN-protected key refused", make([]byte, 24), []byte("a key the card holds now."), stored, "", CodeTokenMgmtKey},
		{"hex accepted", nil, mustHex(testHexKey), typed, testHexKey, ""},
		{"text that is not hex", nil, mustHex(testHexKey), typed, "not a key at all", CodeTokenMgmtKey},
		{"hex refused", nil, mustHex(testHexKey), typed, strings.Repeat("ab", 24), CodeTokenMgmtKey},
		{"cancel at the prompt", nil, mustHex(testHexKey), cancel, "", CodeCancelled},
	} {
		t.Run(c.name, func(t *testing.T) {
			card := newFakeCard("735190")
			card.addForeign(0x9d, "P-256")
			card.mgmt, card.cardMgmt = c.mgmt, c.cardMgmt
			h, _, digits := addVault(t, card)
			h.beginAdd(digits)
			p := h.pinPrompt()
			h.submit("pin", p, "735190")
			if c.how != stored {
				m := h.rec.waitCeremony(t, StepManagementKey, true)
				if !m.WillGenerate {
					t.Fatalf("the management key's prompt: %+v", m)
				}
				if c.how == cancel {
					h.c.CancelUnlock()
				} else {
					h.submit("mgmtkey", m, c.text)
				}
			}
			st := h.addEnd()
			n, _ := h.madeNow()
			switch {
			case c.want == "":
				if st.Step != StepDone || !st.Generated || card.generateCount() != 1 || n != 0 {
					t.Fatalf("the end: %+v, %d GENERATEs, made %d", st, card.generateCount(), n)
				}
			default:
				if st.Step != StepFailed || st.Error != c.want || st.Generated {
					t.Fatalf("the end: %+v", st)
				}
				if card.generateCount() != 0 || card.keyCount() != 0 || n != 0 {
					t.Fatalf("%d GENERATEs, %d keys, made %d", card.generateCount(), card.keyCount(), n)
				}
			}
			for _, secret := range []string{"735190", testHexKey, c.text} {
				if secret == "" {
					continue
				}
				if h.logged(secret) {
					t.Fatalf("the log carries a secret: %q", secret)
				}
				for _, e := range h.rec.snapshot() {
					b, _ := json.Marshal(e.payload)
					if strings.Contains(string(b), secret) {
						t.Fatalf("an event carries a secret: %s", b)
					}
				}
			}
		})
	}
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// A key made that reads back as one Enfold may not use: the act ends at
// token.cannot_make, Generated set (the YubiKey keeps a key Enfold made);
// begun again in the same unlock it ends there again at the slot's read,
// with no PIN asked and no second GENERATE. After a lock the memory is gone
// (the stated limit, Q3 step 7, pinned so it cannot change unnoticed): a
// new try makes one more key, in the next empty slot.
func TestAKeyMadeUnusableIsNeverMadeTwiceInOneUnlock(t *testing.T) {
	card := foreign9dCard()
	card.madeUnusable = true
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeTokenCannotMake || !st.Generated {
		t.Fatalf("the first try: %+v", st)
	}
	if n, _ := h.madeNow(); n != 1 || card.generateCount() != 1 {
		t.Fatalf("made %d, %d GENERATEs", n, card.generateCount())
	}

	mark := h.beginAdd(digits)
	if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeTokenCannotMake || !st.Generated {
		t.Fatalf("begun again: %+v", st)
	}
	h.askedNothing(mark, "begun again over the unusable key made")
	if card.generateCount() != 1 {
		t.Fatalf("%d GENERATEs: a second key was made in the same unlock", card.generateCount())
	}

	h.lockAndSettle()
	h.unlockWithRecovery(digits)
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("the lock left made with %d serials", n)
	}
	card.mu.Lock()
	card.madeUnusable = false
	card.mu.Unlock()
	h.rec.reset()
	h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Step != StepDone || !st.Generated {
		t.Fatalf("after the lock: %+v", st)
	}
	if in, _ := card.generated(); !slices.Equal(in, []Slot{0x82, 0x83}) {
		t.Fatalf("GENERATE reached %v: the stated limit after a lock moved", in)
	}
}

// A YubiKey that refuses GENERATE itself (a firmware without P-384, say):
// token.cannot_make, nothing on the card, nothing remembered, not counted
// as made; in the switch it offers another YubiKey.
func TestAYubiKeyThatCannotMakeTheKey(t *testing.T) {
	card := foreign9dCard()
	card.refuseGenerate = true
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	st := h.addEnd()
	if st.Step != StepFailed || st.Error != CodeTokenCannotMake || st.Generated || st.WillGenerate {
		t.Fatalf("the end: %+v", st)
	}
	if n, _ := h.madeNow(); n != 0 || card.keyCount() != 0 {
		t.Fatalf("made %d, %d keys", n, card.keyCount())
	}
	if !anotherHelps(CodeTokenCannotMake) {
		t.Fatal("token.cannot_make does not offer another YubiKey")
	}
	if !h.logged("in 82: token: the card cannot make the key") {
		t.Fatal("the refusal is not in the log")
	}
}

// The YubiKey pulled during GENERATE is a wait, not an end; the card that
// comes back is read again at the slot remembered: with the key made, that
// key is used (Generated) and the card saw exactly one GENERATE; with
// nothing made, the slot is empty, and exactly one key is made in the end.
func TestAYubiKeyPulledDuringGenerate(t *testing.T) {
	for _, c := range []struct {
		name string
		mode pullMode
		pins int // PIN prompts after the card is back
	}{
		{"the key made", pullAfterMade, 1},  // the proof's
		{"nothing made", pullBeforeMade, 1}, // the management key's; the proof finds it verified
	} {
		t.Run(c.name, func(t *testing.T) {
			card := foreign9dCard()
			card.pullInGenerate = c.mode
			h, _, digits := addVault(t, card)
			h.beginAdd(digits)
			h.answerPIN("123456")
			w := h.rec.waitCeremony(t, StepWaitingForKey, false)
			if w.WillGenerate {
				t.Fatalf("the wait after GENERATE says a key will be made: %+v", w)
			}
			if n, _ := h.madeNow(); n != 1 {
				t.Fatalf("the slot written to is not remembered across the pull: %d", n)
			}
			card.setRemoved(false)
			for i := 0; i < c.pins; i++ {
				h.answerPIN("123456")
			}
			st := h.addEnd()
			if st.Step != StepDone || !st.Generated {
				t.Fatalf("the end: %+v", st)
			}
			if in, over := card.generated(); !slices.Equal(in, []Slot{0x82}) || over != 0 {
				t.Fatalf("GENERATE reached %v, Overwrite %d", in, over)
			}
			if card.keyCount() != 1 || string(h.slotKey("Desk YubiKey")) != string(card.pubIn(0x82)) {
				t.Fatalf("%d keys; the enrolled key is not 82's", card.keyCount())
			}
		})
	}
}

// WillGenerate: set on the PIN's step when a key is about to be made, clear
// on the proof's PIN when the key is adopted (3b) or was made earlier in
// this unlock (3a), clear once Generate has returned (a PIN the proof asks
// again carries no made-key line), and clear for the next card read.
func TestWillGenerateSpeaksOfOneCardAndOneMoment(t *testing.T) {
	t.Run("the proof's PIN after the key is made", func(t *testing.T) {
		card := foreign9dCard()
		card.onGenerate = func() {
			card.mu.Lock()
			card.verified = false // the card asks for its PIN again at the proof
			card.mu.Unlock()
		}
		h, _, digits := addVault(t, card)
		h.beginAdd(digits)
		p := h.pinPrompt()
		if !p.WillGenerate {
			t.Fatalf("the management key's PIN: %+v", p)
		}
		h.submit("pin", p, "123456")
		again := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepPIN && s.PromptID != "" && s.PromptID != p.PromptID
		}).(CeremonyState)
		if again.WillGenerate || !again.Generated {
			t.Fatalf("the proof's PIN: %+v", again)
		}
		h.submit("pin", again, "123456")
		if st := h.addEnd(); st.Step != StepDone {
			t.Fatalf("the end: %+v", st)
		}
	})
	t.Run("3a: the key made earlier in this unlock", func(t *testing.T) {
		card := foreign9dCard()
		card.proofLies = true
		h, _, digits := addVault(t, card)
		h.beginAdd(digits)
		h.answerPIN("123456")
		if st := h.addEnd(); st.Error != CodeTokenProof || !st.Generated {
			t.Fatalf("the first try: %+v", st)
		}
		lyingProof(card, false)
		card.mu.Lock()
		card.verified = false
		card.mu.Unlock()
		h.beginAdd(digits)
		p := h.pinPrompt()
		if p.WillGenerate || !p.Generated {
			t.Fatalf("the proof's PIN over the key made earlier: %+v", p)
		}
		h.submit("pin", p, "123456")
		if st := h.addEnd(); st.Step != StepDone || !st.Generated || card.generateCount() != 1 {
			t.Fatalf("the end: %+v, %d GENERATEs", st, card.generateCount())
		}
	})
	t.Run("the next card of a switch", func(t *testing.T) {
		card := foreign9dCard()
		card.proofLies = true
		h, cards := switchHarness(t, card)
		if e := h.c.BeginSwitchToToken(SwitchOptions{KeepPassword: true}); e != nil {
			t.Fatal(e)
		}
		h.proveWithPassword()
		p := h.pinPrompt()
		if !p.WillGenerate {
			t.Fatalf("the first card's PIN: %+v", p)
		}
		h.submit("pin", p, "123456")
		at := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepFailed && s.PromptID != "" && s.Error == CodeTokenProof
		}).(CeremonyState)
		if at.WillGenerate || !at.Generated {
			t.Fatalf("the refusal: %+v", at)
		}
		h.submit("another", at, "")
		other, _ := cardWithKey("654321")
		other.serial = 7654321
		cards.setCard(other)
		next := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepPIN && s.PromptID != "" && s.PromptID != p.PromptID
		}).(CeremonyState)
		if next.WillGenerate {
			t.Fatalf("the next card's PIN says a key will be made: %+v", next)
		}
		h.submit("pin", next, "654321")
		if st := h.ended(); st.Step != StepDone || card.generateCount() != 1 || other.generateCount() != 0 {
			t.Fatalf("the end: %+v", st)
		}
	})
	t.Run("the next card", func(t *testing.T) {
		old := keepAliveEvery
		keepAliveEvery = 30 * time.Millisecond
		defer func() { keepAliveEvery = old }()
		card := foreign9dCard()
		h, cards, digits := addVault(t, card)
		h.beginAdd(digits)
		p := h.pinPrompt()
		if !p.WillGenerate {
			t.Fatalf("the first card's PIN: %+v", p)
		}
		// Pulled at its PIN, before anything was made; another YubiKey,
		// with a key to adopt, comes in its place.
		card.setRemoved(true)
		h.rec.waitCeremony(t, StepWaitingForKey, false)
		other, _ := cardWithKey("654321")
		other.serial = 7654321
		cards.setCard(other)
		next := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepPIN && s.PromptID != "" && s.PromptID != p.PromptID
		}).(CeremonyState)
		if next.WillGenerate {
			t.Fatalf("the next card's PIN says a key will be made: %+v", next)
		}
		h.submit("pin", next, "654321")
		if st := h.addEnd(); st.Step != StepDone || st.Generated || card.generateCount() != 0 {
			t.Fatalf("the end: %+v", st)
		}
	})
}

// A card whose agreement answer is not 48 bytes: at the proof it is a key
// that did not prove itself (token.proof), never "firmware too old"; at an
// unlock it did not open the vault (vault.auth). token.cannot_make is the
// code of both new token sentinels.
func TestABadAnswerIsNeverOldFirmware(t *testing.T) {
	card, _ := cardWithKey("123456")
	card.badAnswer = true
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeTokenProof {
		t.Fatalf("the proof: %+v", st)
	}
	for _, c := range []struct {
		err  error
		want Code
	}{
		{fmt.Errorf("%w: 47 bytes", ErrTokenBadAnswer), CodeAuth},
		{fmt.Errorf("%w: status 6a80", ErrTokenCannotMake), CodeTokenCannotMake},
		{fmt.Errorf("%w: imported", ErrTokenGeneratedUnusable), CodeTokenCannotMake},
	} {
		if got := classify(c.err).Code; got != c.want {
			t.Errorf("%v: %s, want %s", c.err, got, c.want)
		}
	}
	if errors.Is(fmt.Errorf("%w", ErrTokenBadAnswer), ErrTokenUnsupported) {
		t.Fatal("a bad answer is unsupported")
	}
}
