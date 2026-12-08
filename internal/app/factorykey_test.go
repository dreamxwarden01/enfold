package app

import (
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The factory management key (FORMAT Revision 3, the owner's ruling 5 a of
// 2026-12-07; Q8 step 2j): on a YubiKey that stores no PIN-protected
// management key, the GENERATE with the factory key is sent first, and the
// try is the making of the key; a refused key writes nothing and leads to
// the hex prompt as before, with no note, then to the second Generate. When
// the act that enrolled such a YubiKey ends well, the status notice
// token.factory_management_key is raised once and stands until the lock.
// The fake cards stand in for the YubiKeys; nothing here opens a real one.
// None runs in parallel.

// factoryCard is a YubiKey whose 9d holds a P-256 key, with no
// PIN-protected management key and its factory management key unchanged.
func factoryCard() *fakeCard {
	card := newFakeCard("123456")
	card.addForeign(0x9d, "P-256")
	card.factoryKey = true
	return card
}

// factoryWarnings is how many token.factory_management_key warnings were
// emitted from mark on.
func (h *harness) factoryWarnings(mark int) int {
	n := 0
	for _, e := range h.rec.snapshot()[mark:] {
		if w, ok := e.payload.(Warning); ok && e.name == EventVaultWarning && w.Code == CodeTokenFactoryKey {
			n++
		}
	}
	return n
}

// noFactoryKeyAnywhere fails the test if the factory management key, in
// any spelling a log line or an event could carry, is in the log or in an
// event.
func (h *harness) noFactoryKeyAnywhere() {
	h.t.Helper()
	low := hex.EncodeToString(fakeFactoryKey)
	for _, secret := range []string{low, strings.ToUpper(low), string(fakeFactoryKey)} {
		if h.logged(secret) {
			h.t.Fatalf("the log carries the factory management key")
		}
		for _, e := range h.rec.snapshot() {
			b, _ := json.Marshal(e.payload)
			if strings.Contains(string(b), secret) {
				h.t.Fatalf("an event carries the factory management key: %s", b)
			}
		}
	}
	// The JSON of a []byte is base64: looked for too.
	b64, _ := json.Marshal(fakeFactoryKey)
	for _, e := range h.rec.snapshot() {
		b, _ := json.Marshal(e.payload)
		if strings.Contains(string(b), strings.Trim(string(b64), `"`)) {
			h.t.Fatalf("an event carries the factory management key: %s", b)
		}
	}
}

// The factory key works: one try, one GENERATE, one key, no management key
// asked; the notice raised once at the act's end, standing in the status
// until the lock and gone after it; the key in no log line and no event.
func TestTheFactoryManagementKeyWorks(t *testing.T) {
	card := factoryCard()
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	h.answerPIN("123456")
	st := h.addEnd()
	if st.Step != StepDone || !st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if card.factoryTryCount() != 1 || card.generateCount() != 1 || card.keyCount() != 1 {
		t.Fatalf("%d tries, %d GENERATEs, %d keys", card.factoryTryCount(), card.generateCount(), card.keyCount())
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.Step == StepManagementKey {
			t.Fatalf("a management key was asked: %+v", s)
		}
	}
	if string(h.slotKey("Desk YubiKey")) != string(card.pubIn(0x82)) {
		t.Fatal("the key enrolled is not the one made in 82")
	}
	if n := h.factoryWarnings(mark); n != 1 {
		t.Fatalf("the notice was raised %d times", n)
	}
	if !hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatalf("the status does not carry the notice: %+v", h.status().Warnings)
	}
	if !h.logged("accepted the factory management key") {
		t.Fatal("the log does not say the factory key was accepted")
	}
	h.noFactoryKeyAnywhere()

	h.lockAndSettle()
	if hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice outlived the lock")
	}
	h.unlockWithRecovery(digits)
	if hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice came back with the next unlock")
	}
}

// A new vault whose first YubiKey takes the factory key: the creation ends
// in the open vault, and the notice stands there.
func TestANewVaultWithTheFactoryKeyRaisesTheNotice(t *testing.T) {
	card := factoryCard()
	cards := readerWith(card)
	dir := t.TempDir()
	c, rec := freshCoreWithCards(t, dir+"/data", cards)
	states, _ := createWith(t, c, rec, dir+"/v.eks", "123456")
	for _, s := range states {
		if s.Step == StepManagementKey {
			t.Fatalf("a management key was asked: %+v", s)
		}
	}
	if card.factoryTryCount() != 1 || card.generateCount() != 1 {
		t.Fatalf("%d tries, %d GENERATEs", card.factoryTryCount(), card.generateCount())
	}
	rec.waitFor(t, EventVaultWarning, func(x any) bool {
		w, ok := x.(Warning)
		return ok && w.Code == CodeTokenFactoryKey
	})
	if !hasWarning(c.Status(), CodeTokenFactoryKey) {
		t.Fatalf("the open vault's status does not carry the notice: %+v", c.Status().Warnings)
	}
	c.Lock()
	rec.waitState(t, StateLocked)
	if hasWarning(c.Status(), CodeTokenFactoryKey) {
		t.Fatal("the notice outlived the lock")
	}
}

// The factory key refused: nothing written by that try and nothing
// remembered of it; the hex prompt follows with no note, still saying a key
// is about to be made; then the second Generate with the key typed. A wrong
// or malformed key ends at token.management_key, Cancel at the prompt ends
// the act; neither writes anything nor leaves anything remembered. No
// notice in any of them.
func TestARefusedFactoryKeyLeadsToTheHexPrompt(t *testing.T) {
	type answer int
	const (
		typed answer = iota
		cancel
	)
	for _, c := range []struct {
		name string
		how  answer
		text string
		want Code // "" for Done
	}{
		{"hex accepted", typed, testHexKey, ""},
		{"hex refused", typed, strings.Repeat("ab", 24), CodeTokenMgmtKey},
		{"text that is not hex", typed, "not a key at all", CodeTokenMgmtKey},
		{"cancel at the prompt", cancel, "", CodeCancelled},
	} {
		t.Run(c.name, func(t *testing.T) {
			card := newFakeCard("123456")
			card.addForeign(0x9d, "P-256")
			card.cardMgmt = mustHex(testHexKey) // changed from the factory one, stored nowhere
			h, _, digits := addVault(t, card)
			mark := h.beginAdd(digits)
			h.answerPIN("123456")
			m := h.rec.waitCeremony(t, StepManagementKey, true)
			if !m.WillGenerate || m.Error != "" {
				t.Fatalf("the management key's prompt: %+v", m)
			}
			if card.factoryTryCount() != 1 || card.generateCount() != 0 || card.keyCount() != 0 {
				t.Fatalf("the refused try: %d tries, %d GENERATEs, %d keys", card.factoryTryCount(), card.generateCount(), card.keyCount())
			}
			if n, _ := h.madeNow(); n != 0 {
				t.Fatalf("the refused try is remembered: made %d", n)
			}
			if c.how == cancel {
				h.c.CancelUnlock()
			} else {
				h.submit("mgmtkey", m, c.text)
			}
			st := h.addEnd()
			n, _ := h.madeNow()
			switch {
			case c.want == "":
				if st.Step != StepDone || !st.Generated || n != 0 {
					t.Fatalf("the end: %+v, made %d", st, n)
				}
				if in, over := card.generated(); !slices.Equal(in, []Slot{0x82}) || over != 0 {
					t.Fatalf("GENERATE reached %v, Overwrite %d", in, over)
				}
			default:
				if st.Step != StepFailed || st.Error != c.want || st.Generated {
					t.Fatalf("the end: %+v", st)
				}
				if card.generateCount() != 0 || card.keyCount() != 0 || n != 0 {
					t.Fatalf("%d GENERATEs, %d keys, made %d", card.generateCount(), card.keyCount(), n)
				}
			}
			if card.factoryTryCount() != 1 {
				t.Fatalf("the factory key was tried %d times", card.factoryTryCount())
			}
			if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
				t.Fatal("the notice was raised for a refused factory key")
			}
			for _, secret := range []string{testHexKey, c.text} {
				if secret != "" && h.logged(secret) {
					t.Fatalf("the log carries a secret: %q", secret)
				}
			}
			h.noFactoryKeyAnywhere()
		})
	}
}

// A YubiKey that stores a PIN-protected management key is never tried with
// the factory one, even when its own key is still the factory value: the
// stored key is what Generate is sent, and no notice is raised.
func TestAPINProtectedKeyComesBeforeTheFactoryOne(t *testing.T) {
	card := foreign9dCard()
	card.factoryKey = true
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Step != StepDone || !st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if card.factoryTryCount() != 0 || card.generateCount() != 1 {
		t.Fatalf("%d tries of the factory key, %d GENERATEs", card.factoryTryCount(), card.generateCount())
	}
	if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice was raised for a PIN-protected management key")
	}
}

// The notice is the end's, and only a good end's: the key made with the
// factory key and then the act failed (the proof) or cancelled raises
// nothing. Begun again in the same unlock, the key made is taken at 3a with
// nothing asked of the management key and no second GENERATE, and that
// act's good end raises the notice: the YubiKey enrolled still has the
// factory key.
func TestTheFactoryKeyNoticeOnlyAtAGoodEnd(t *testing.T) {
	t.Run("the proof fails, then 3a", func(t *testing.T) {
		card := factoryCard()
		card.proofLies = true
		h, _, digits := addVault(t, card)
		mark := h.beginAdd(digits)
		h.answerPIN("123456")
		if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeTokenProof || !st.Generated {
			t.Fatalf("the first try: %+v", st)
		}
		if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
			t.Fatal("the notice was raised by an act that failed")
		}
		lyingProof(card, false)
		card.mu.Lock()
		card.verified = false
		card.mu.Unlock()
		mark = h.beginAdd(digits)
		h.answerPIN("123456")
		if st := h.addEnd(); st.Step != StepDone || !st.Generated {
			t.Fatalf("begun again: %+v", st)
		}
		for _, s := range h.ceremoniesSince(mark) {
			if s.Step == StepManagementKey || s.WillGenerate {
				t.Fatalf("begun again over the key made: %+v", s)
			}
		}
		if card.factoryTryCount() != 1 || card.generateCount() != 1 {
			t.Fatalf("%d tries, %d GENERATEs", card.factoryTryCount(), card.generateCount())
		}
		if h.factoryWarnings(mark) != 1 || !hasWarning(h.status(), CodeTokenFactoryKey) {
			t.Fatal("the good end over the key made with the factory key raised no notice")
		}
	})
	t.Run("cancelled after the key was made", func(t *testing.T) {
		card := factoryCard()
		h, _, digits := addVault(t, card)
		card.onGenerate = func() { h.c.CancelUnlock() }
		mark := h.beginAdd(digits)
		h.answerPIN("123456")
		st := h.addEnd()
		if st.Step != StepFailed || st.Error != CodeCancelled {
			t.Fatalf("the end: %+v", st)
		}
		if card.generateCount() != 1 || card.keyCount() != 1 {
			t.Fatalf("%d GENERATEs, %d keys", card.generateCount(), card.keyCount())
		}
		if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
			t.Fatal("the notice was raised by a cancelled act")
		}
	})
}

// Broken ends the unlock as a lock does (brokenLocked), and so drops the
// factory-key notice with it: after Reopen the lock screen's status does not
// carry it, and the next unlock, which enrols no YubiKey, does not say it of
// a YubiKey it did not enrol (the token-app review of 2026-12-07, F1).
func TestBrokenDropsTheFactoryKeyNotice(t *testing.T) {
	card := factoryCard()
	h, cards, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Step != StepDone {
		t.Fatalf("the first YubiKey: %+v", st)
	}
	if !hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice was not raised")
	}

	// A second YubiKey, whose commit's outcome is unknown: Broken.
	other, _ := cardWithKey("654321")
	other.serial = 7654321
	cards.setCard(other)
	h.c.seams.failAt = func(point string) error {
		if point == "commit" {
			return keystore.ErrIndeterminate
		}
		return nil
	}
	h.rec.reset()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollToken, Label: "Second", WithRecoveryKey: true}); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(digits)
	h.answerPIN("654321")
	if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeIndeterminate {
		t.Fatalf("the enrolment whose commit is unknown: %+v", st)
	}
	if s := h.status().State; s != StateBroken {
		t.Fatalf("state %s", s)
	}
	if hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Error("the notice outlived Broken")
	}
	h.c.seams.failAt = nil
	if e := h.c.Reopen(); e != nil {
		t.Fatal(e)
	}
	if hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Error("the notice outlived Broken and Reopen: the lock screen's status carries it")
	}
	h.unlockWithRecovery(digits)
	if hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Error("the notice came back with the next unlock, which enrolled no YubiKey")
	}
}
