package app

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The review's own tests of the rulings of 2026-11-29 in the core (the core
// review of the same day): what rename_test.go does not show. The fake cards
// of fakes_test.go throughout; no test here runs in parallel.

// cancelAtTouch brings a YubiKey's proof of a re-key to its touch, which
// the card holds, and cancels it there: the touch is left pending.
func (h *harness) cancelAtTouch(card *fakeCard) {
	h.t.Helper()
	card.mu.Lock()
	card.holdTouch = true
	card.mu.Unlock()
	h.rec.reset()
	if e := h.c.RotateNow("", false); e != nil {
		h.t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	h.rec.waitCeremony(h.t, StepTouch, false)
	if e := h.c.CancelUnlock(); e != nil {
		h.t.Fatal(e)
	}
	if st := h.end(); st.Error != CodeCancelled {
		h.t.Fatalf("the cancelled proof: %+v", st)
	}
	h.c.mu.Lock()
	pending := h.c.pending
	h.c.mu.Unlock()
	if pending == nil {
		h.t.Fatal("the cancel left no pending touch")
	}
}

// noPending waits for the pending touch to be over.
func (h *harness) noPending() {
	h.t.Helper()
	for i := 0; i < 500; i++ {
		h.c.mu.Lock()
		p := h.c.pending
		h.c.mu.Unlock()
		if p == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatal("the pending touch did not end")
}

// 1. A YubiKey renamed to its default and the pending touch (V2): the touch
// of ANOTHER YubiKey of the vault is waited out and never adopted, and the
// card then read is No match; the touch of THAT YubiKey is adopted, and the
// name is the serial of its card, read when its attempt began in the
// ceremony that was cancelled. A default that is the name the YubiKey has
// ends Done and writes nothing.
func TestReviewTheDefaultRenameAndThePendingTouch(t *testing.T) {
	cardA, pubA := cardWithKey("123456")
	cardB, pubB := cardWithKey("123456")
	cardA.serial, cardB.serial = 4455667, 7654321
	cards := readerWith(cardB)
	r, digits := newRecoverySpec(t, "Recovery key")
	h := rekeyHarness(t, cards, "", digits, keystore.HardwareSlot{PublicKey: pubA, Label: "Desk"}, keystore.HardwareSlot{PublicKey: pubB, Label: "Spare"}, r)
	h.unlockWithToken() // with B
	a := h.slot("Desk").RecipientID

	// B's touch is pending; A's default rename waits it out.
	h.cancelAtTouch(cardB)
	h.rec.reset()
	if e := h.c.BeginRename(a, "", false); e != nil {
		t.Fatalf("the default rename over another YubiKey's pending touch: %v", e)
	}
	waiting := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Kind == "rename" && s.Error == CodeTokenPending
	}).(CeremonyState)
	if waiting.InsertLabel != "Desk" || waiting.Step == StepTouch {
		t.Fatalf("the wait over the other YubiKey's touch: %+v", waiting)
	}
	if h.logged("ceremony rename: adopted the pending touch") {
		t.Fatal("the default rename adopted another YubiKey's touch")
	}
	cardB.press()
	if nm := h.rec.waitCeremony(t, StepNoMatch, false); nm.Error != CodeTokenNoKey || nm.InsertLabel != "Desk" {
		t.Fatalf("the other YubiKey after its touch ended: %+v", nm)
	}
	if h.logged("ceremony rename: adopted the pending touch") {
		t.Fatal("the default rename adopted another YubiKey's touch")
	}
	h.c.CancelUnlock()
	h.end()
	h.noPending()
	if got := h.labels(); !slices.Equal(got, []string{"Desk", "Recovery key", "Spare"}) {
		t.Fatalf("names after the refused proof: %v", got)
	}
	cardB.mu.Lock()
	cardB.holdTouch = false
	cardB.mu.Unlock()

	// A's own touch is pending; A's default rename adopts it.
	cards.setCard(cardA)
	h.cancelAtTouch(cardA)
	h.rec.reset()
	if e := h.c.BeginRename(a, "", false); e != nil {
		t.Fatalf("the default rename over its own YubiKey's pending touch: %v", e)
	}
	if touch := h.rec.waitCeremony(t, StepTouch, false); touch.Kind != "rename" || touch.SlotLabel != "Desk" {
		t.Fatalf("the adopted touch: %+v", touch)
	}
	if !h.logged("ceremony rename: adopted the pending touch") {
		t.Fatal("the YubiKey's own pending touch was not adopted")
	}
	cardA.press()
	end := h.done()
	if end.SlotLabel != keyName(4455667) || h.slot(keyName(4455667)).RecipientID != a {
		t.Fatalf("the adopted proof's name: %+v", end)
	}
	h.noPending()
	cardA.mu.Lock()
	cardA.holdTouch = false
	cardA.mu.Unlock()

	// The default again: the name it has. Done, and the file is not written.
	before, gen := fileBytes(t, h.vault), h.generation()
	h.rec.reset()
	if e := h.c.BeginRename(a, "", false); e != nil {
		t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	if end := h.done(); end.SlotLabel != keyName(4455667) {
		t.Fatalf("the default that is the name it has: %+v", end)
	}
	if !bytes.Equal(fileBytes(t, h.vault), before) || h.generation() != gen || h.owes() {
		t.Fatal("a rename to the name the YubiKey has wrote the file")
	}
	cardBalanced(t, "the renamed YubiKey", cardA)
	cardBalanced(t, "the other YubiKey", cardB)
}

// 2. Removals proved by a recovery key (V3), the shapes proofActs leaves
// out: the vault's YubiKey removed without a re-key, proved by a recovery
// key and ending as its twin proved by that YubiKey does; and a recovery key
// removed on the proof of that very key, which then opens nothing.
func TestReviewRemovalsProvedByARecoveryKey(t *testing.T) {
	t.Run("the YubiKey, no re-key", func(t *testing.T) {
		var signs [2]endSign
		for i, rec := range []bool{false, true} {
			v := newProofVault(t, "the vault's own words")
			h := v.h
			gen, opens := h.generation(), v.cards.openCount()
			h.rec.reset()
			if e := h.c.RemoveSlot(h.slot("Test key").RecipientID, false, "", rec); e != nil {
				t.Fatalf("begin (recovery proof %v): %v", rec, e)
			}
			v.prove(rec)
			st := h.done()
			if rec && v.cards.openCount() != opens {
				t.Fatal("a card was opened for a removal proved by a recovery key")
			}
			if st.After == nil || !st.After.SetupNeeded {
				t.Fatalf("the vault after its only YubiKey left: %+v", st.After)
			}
			signs[i] = v.signOf(st, gen)
			cardBalanced(t, "the vault's YubiKey", v.card)
		}
		if signs[0] != signs[1] {
			t.Fatalf("the ends differ:\n YubiKey:      %+v\n recovery key: %+v", signs[0], signs[1])
		}
	})
	t.Run("the recovery key that proves", func(t *testing.T) {
		v := newProofVault(t, "the vault's own words")
		h := v.h
		opens := v.cards.openCount()
		own := h.slot("Recovery key").RecipientID
		h.rec.reset()
		if e := h.c.RemoveSlot(own, true, "", true); e != nil {
			t.Fatal(e)
		}
		h.answerRecovery(h.recovery) // the key being removed
		if st := h.done(); !st.Rekey || st.Method != string(MethodRecovery) {
			t.Fatalf("the end: %+v", st)
		}
		if v.cards.openCount() != opens {
			t.Fatal("a card was opened")
		}
		if got := h.labels(); !slices.Equal(got, []string{"2", "Test key"}) {
			t.Fatalf("the methods left: %v", got)
		}
		h.lockAndSettle()
		h.recoveryRefused(h.recovery)
		h.unlockWithRecovery(v.spare)
	})
}

// 3. A recovery key's proof (V3) is asked again in place for digits that
// are not this vault's, lands with the right ones, and nothing of either
// key reaches the log or an event.
func TestReviewARecoveryProofAsksAgainAndSaysNothingOfTheKey(t *testing.T) {
	v := newProofVault(t, "the vault's own words")
	h := v.h
	_, foreign := newRecoverySpec(t, "another vault's")
	gen, opens := h.generation(), v.cards.openCount()
	h.rec.reset()
	if e := h.c.RotateNow("", true); e != nil {
		t.Fatal(e)
	}
	first := h.answerRecovery(foreign)
	again := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Step == StepRecovery && s.PromptID != "" && s.PromptID != first.PromptID
	}).(CeremonyState)
	if again.Error != CodeAuth || again.Method != string(MethodRecovery) {
		t.Fatalf("digits of another vault: %+v", again)
	}
	if h.generation() != gen {
		t.Fatal("the vault was re-keyed on a key that is not its own")
	}
	if e := h.c.SubmitSecret("recovery", again.PromptID, v.spare); e != nil {
		t.Fatal(e)
	}
	if st := h.done(); st.Kind != "rotate" || h.generation() != gen+1 {
		t.Fatalf("the re-key: %+v, generation %d", st, h.generation())
	}
	if v.cards.openCount() != opens {
		t.Fatal("a card was opened")
	}
	// Every run of six digits of either key, in the log and in the events.
	groups := func(digits string) []string {
		return strings.FieldsFunc(digits, func(r rune) bool { return !unicode.IsDigit(r) })
	}
	var secret []string
	for _, g := range append(groups(foreign), groups(v.spare)...) {
		if len(g) >= 6 {
			secret = append(secret, g)
		}
	}
	if len(secret) < 8 {
		t.Fatalf("the digits did not split into groups: %d", len(secret))
	}
	h.logMu.Lock()
	logs := strings.Join(h.logs, "\n")
	h.logMu.Unlock()
	for _, e := range h.rec.snapshot() {
		if s, ok := e.payload.(CeremonyState); ok {
			logs += "\n" + s.SlotLabel + " " + s.RecoveryID + " " + string(s.Error) + " " + s.InsertLabel + " " + s.RemoveLabel
		}
	}
	for _, g := range secret {
		if strings.Contains(logs, g) {
			t.Fatal("a group of a recovery key's digits is in the log or in an event")
		}
	}
}

// 4. What is refused before any ceremony, whatever the proof asked for: every
// act while Locked, and every act that writes on a tampered vault, the
// recovery key's proof changing neither; the two that run on a tampered vault
// (the reveal, the records inspection) take the recovery key's proof there.
func TestReviewTheRecoveryProofChangesNoRefusal(t *testing.T) {
	v := newProofVault(t, "the vault's own words")
	h := v.h
	spare, yk := h.slot("2").RecipientID, h.slot("Test key").RecipientID
	out := filepath.Join(h.dir, "out.eks")
	acts := func() map[string]*Error {
		return map[string]*Error{
			"remove":   h.c.RemoveSlot(spare, true, "", true),
			"re-key":   h.c.RotateNow("", true),
			"change":   h.c.ChangeEntangledPassword(false, "", true),
			"turn off": h.c.SetEntangled(false, false, "", true),
			"replace":  h.c.ReplaceRecoveryKeys("", true),
			"export":   h.c.ExportBackup(out, true),
			"rename":   h.c.BeginRename(yk, "Desk", true),
			"add":      h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery, WithRecoveryKey: true}),
		}
	}
	h.c.mu.Lock()
	h.c.vault.tampered, h.c.vault.tamperedReason = keystore.ErrTampered, CodeTamperedHash
	h.c.vault.warnings[CodeVaultTampered] = true
	h.c.mu.Unlock()
	mark, opens := h.mark(), v.cards.openAttempts()
	for what, e := range acts() {
		if !isCode(e, CodeVaultTampered) {
			t.Fatalf("%s on a tampered vault with a recovery key's proof: %v", what, e)
		}
	}
	h.noCeremonySince(mark, "the refused acts")
	// The inspection runs there, proved by a recovery key; the reveal never
	// takes one (a showing is a protector's, ruled 2026-11-29), tampered or not.
	mark = h.mark()
	if e := h.c.RevealRecoveryKey(spare, true); !isCode(e, CodeParams) {
		t.Fatalf("the reveal with a recovery key's proof on a tampered vault: %v", e)
	}
	h.noCeremonySince(mark, "the refused reveal")
	h.rec.reset()
	if e := h.c.InspectRecords(v.backup, true); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(v.spare)
	rec := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && (s.Step == StepRecords || s.Step == StepFailed)
	}).(CeremonyState)
	if rec.Step != StepRecords {
		t.Fatalf("the inspection: %+v", rec)
	}
	h.rec.waitCeremonyEnded(t, rec)
	if v.cards.openAttempts() != opens {
		t.Fatal("a card was opened")
	}

	h.lockAndSettle()
	mark = h.mark()
	for what, e := range acts() {
		if !isCode(e, CodeNeedsUnlock) {
			t.Fatalf("%s while Locked: %v", what, e)
		}
	}
	for what, e := range map[string]*Error{
		"reveal":            h.c.RevealRecoveryKey(spare, false),
		"inspect":           h.c.InspectRecords(v.backup, true),
		"rename to default": h.c.BeginRename(yk, "", false),
	} {
		if !isCode(e, CodeNeedsUnlock) {
			t.Fatalf("%s while Locked: %v", what, e)
		}
	}
	h.noCeremonySince(mark, "the acts refused while Locked")
}

// 5. A lock during a rename's proof ends the act with nothing changed (V7),
// at the recovery key's prompt and at the YubiKey's touch.
func TestReviewALockEndsARenameWithNothingChanged(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	spare, yk := h.slot("2").RecipientID, h.slot("Test key").RecipientID
	before := fileBytes(t, h.vault)

	h.rec.reset()
	if e := h.c.BeginRename(spare, "Paper", true); e != nil {
		t.Fatal(e)
	}
	h.rec.waitCeremony(t, StepRecovery, true)
	h.c.Lock()
	if st := h.end(); st.Step != StepFailed || st.Error != CodeCancelled {
		t.Fatalf("the rename a lock ended: %+v", st)
	}
	h.settleLock()
	if !bytes.Equal(fileBytes(t, h.vault), before) {
		t.Fatal("a rename a lock ended wrote the file")
	}

	h.unlockWithToken()
	v.card.mu.Lock()
	v.card.holdTouch = true
	v.card.mu.Unlock()
	h.rec.reset()
	if e := h.c.BeginRename(yk, "", false); e != nil {
		t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	h.rec.waitCeremony(t, StepTouch, false)
	h.c.Lock()
	if st := h.end(); st.Step != StepFailed || st.Error != CodeCancelled {
		t.Fatalf("the default rename a lock ended: %+v", st)
	}
	v.card.press() // the key answers the touch nobody owns
	h.settleLock()
	h.noPending()
	if !bytes.Equal(fileBytes(t, h.vault), before) {
		t.Fatal("a rename a lock ended at its touch wrote the file")
	}
	v.card.mu.Lock()
	v.card.holdTouch = false
	v.card.mu.Unlock()
	h.unlockWithToken()
	if got := h.labels(); !slices.Equal(got, []string{"2", "Recovery key", "Test key"}) {
		t.Fatalf("names after the two locks: %v", got)
	}
	cardBalanced(t, "the vault's YubiKey", v.card)
}

// 6. A rename's commit that fails leaves the name as it was and the act
// Failed; one whose retirement fails has landed, and says so as every act
// does (RetireError), the barrier then holding the next act.
func TestReviewARenameThatFailsAtItsCommitOrItsRetirement(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	spare := h.slot("2").RecipientID
	h.c.seams.failAt = func(p string) error {
		if p == "commit" {
			return errInjected
		}
		return nil
	}
	h.rec.reset()
	if e := h.c.BeginRename(spare, "Paper", true); e != nil {
		t.Fatal(e)
	}
	v.prove(true)
	if st := h.end(); st.Step != StepFailed {
		t.Fatalf("a rename whose commit failed: %+v", st)
	}
	if got := h.labels(); !slices.Equal(got, []string{"2", "Recovery key", "Test key"}) {
		t.Fatalf("names after the failed commit: %v", got)
	}
	h.c.seams.failAt = func(p string) error {
		if p == "retire" {
			return errInjected
		}
		return nil
	}
	h.rec.reset()
	if e := h.c.BeginRename(spare, "Paper", true); e != nil {
		t.Fatal(e)
	}
	v.prove(true)
	st := h.done()
	if st.RetireError == "" || st.SlotLabel != "Paper" {
		t.Fatalf("a rename whose retirement failed: %+v", st)
	}
	if h.slot("Paper").RecipientID != spare || !h.owes() {
		t.Fatal("the rename did not stand, or the file is not owed")
	}
	h.c.seams.failAt = nil
}
