package app

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The tests of the repairs of the rename audit of 2026-11-29: a showing is a
// protector's by two locks (H1), a replacement re-decides its protector from
// the handle (H2), the sweep's other rules re-decided in the body, and a
// typed recovery key erased on every way out (H3). The tests that set a
// package hook (beginHook, escrowOf, recoverySeen) do not run in parallel.

// atBegin runs f once, the first time an act of kind reaches beginAs: after
// its pre-check has released the state mutex and before beginAs takes it,
// the window the audit named.
func atBegin(t *testing.T, kind string, f func()) {
	t.Helper()
	var once sync.Once
	h := func(k string) {
		if k == kind {
			once.Do(f)
		}
	}
	beginHook.Store(&h)
	t.Cleanup(func() { beginHook.Store(nil) })
}

// countEscrow counts the openings of an escrow record (escrowOf).
func countEscrow(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	orig := escrowOf
	escrowOf = func(u *keystore.Unlocked, rid [16]byte) (kdf.RecoveryKey, error) {
		n.Add(1)
		return orig(u, rid)
	}
	t.Cleanup(func() { escrowOf = orig })
	return &n
}

// removeYubiKeyByRecovery removes the proof vault's YubiKey, proved by its
// recovery key, and clears the record, so that what the test waits for next
// is the act it is testing.
func (v *proofVault) removeYubiKeyByRecovery() {
	h := v.h
	h.t.Helper()
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("Test key").RecipientID, false, "", true); e != nil {
		h.t.Fatalf("remove the YubiKey: %v", e)
	}
	h.answerRecovery(h.recovery)
	h.done()
	for _, s := range h.c.Slots() {
		if s.Type != "recovery" {
			h.t.Fatalf("a protector is left after the removal: %+v", h.c.Slots())
		}
	}
	h.rec.reset()
}

// noPromptOf fails the test if an act of kind put a prompt from mark on.
func (h *harness) noPromptOf(mark int, kind, what string) {
	h.t.Helper()
	for _, s := range h.ceremoniesSince(mark) {
		if s.Kind == kind && s.PromptID != "" {
			h.t.Fatalf("%s asked for something: %+v", what, s)
		}
	}
}

// noShowingOf fails the test if an act of kind showed a recovery key, or
// began to keep one, from mark on.
func (h *harness) noShowingOf(mark int, kind, what string) {
	h.t.Helper()
	for _, s := range h.ceremoniesSince(mark) {
		if s.Kind == kind && (s.RecoveryID != "" || s.KeepCount != 0 || len(s.OldIDs) != 0) {
			h.t.Fatalf("%s showed a key: %+v", what, s)
		}
	}
}

// ceremonyGone waits for no ceremony to be installed.
func (h *harness) ceremonyGone() {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.c.mu.Lock()
		gone := h.c.cer == nil
		h.c.mu.Unlock()
		if gone {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatal("the ceremony did not end")
		}
		time.Sleep(time.Millisecond)
	}
}

// H1, the audit's interleaving: the reveal's pre-check sees the YubiKey, the
// YubiKey is removed (by a recovery key) before the reveal begins, and the
// reveal then finds no protector. It ends vault.setup_needed with nothing
// asked and no escrow opened, where the fallback of before asked for a
// recovery key and showed the other key's escrow. The YubiKey's showing
// before it is unchanged.
func TestARevealNeverFallsBackToARecoveryKey(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	escrow := countEscrow(t)
	spare := h.slot("2").RecipientID

	h.rec.reset()
	if e := h.c.RevealRecoveryKey(spare, false); e != nil {
		t.Fatal(e)
	}
	v.prove(false)
	shown := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && (s.Step == StepRecovery && s.PromptID == "" && s.RecoveryID != "" || s.Step == StepFailed)
	}).(CeremonyState)
	h.rec.waitCeremonyEnded(t, shown)
	if shown.Step != StepRecovery || shown.Method != string(MethodToken) || escrow.Load() != 1 {
		t.Fatalf("the YubiKey's showing: %+v, %d escrow openings", shown, escrow.Load())
	}
	if got, _, _, ok := h.c.preview.secretValue(secretToken(shown.SlotLabel)); !ok || got != v.spare {
		t.Fatal("the YubiKey's showing did not show the key asked for")
	}

	mark := 0
	atBegin(t, "reveal", func() { v.removeYubiKeyByRecovery(); mark = h.mark() })
	if e := h.c.RevealRecoveryKey(spare, false); e != nil {
		t.Fatalf("the pre-check saw the YubiKey and admits the reveal: %v", e)
	}
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeSetupNeeded {
		t.Fatalf("the reveal after the last protector went: %+v", end)
	}
	h.noPromptOf(mark, "reveal", "the reveal with no protector")
	h.noShowingOf(mark, "reveal", "the reveal with no protector")
	if escrow.Load() != 1 {
		t.Fatalf("the reveal with no protector opened an escrow: %d openings", escrow.Load())
	}
	// And from the pre-check now, as before.
	if e := h.c.RevealRecoveryKey(spare, false); !isCode(e, CodeSetupNeeded) {
		t.Fatalf("the reveal on recovery keys alone: %v", e)
	}
}

// H1, the second lock: a handle a recovery key opened, handed to the reveal's
// body by an acquisition that does not say protectorOnly, is refused before
// the escrow is opened: params where a protector remains, vault.setup_needed
// where none does. The first lock refuses a recovery proof with it before
// anything is asked.
func TestARevealsBodyRefusesAHandleARecoveryKeyOpened(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	escrow := countEscrow(t)
	spare := ridOf(t, h.slot("2").RecipientID)

	h.rec.reset()
	mark := h.mark()
	if e := h.c.beginAs("reveal", actOpts{allowTampered: true, reads: true, recoveryProof: true}, h.c.revealAct(spare, "2")); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(h.recovery)
	if end := h.end(); end.Step != StepFailed || end.Error != CodeParams {
		t.Fatalf("a recovery key's handle in the reveal's body, a YubiKey's vault: %+v", end)
	}
	h.noShowingOf(mark, "reveal", "the body's second lock")
	if escrow.Load() != 0 {
		t.Fatal("the body opened the escrow for a handle a recovery key opened")
	}
	h.ceremonyGone()

	h.rec.reset()
	mark = h.mark()
	if e := h.c.beginAs("reveal", actOpts{allowTampered: true, reads: true, recoveryProof: true, protectorOnly: true}, h.c.revealAct(spare, "2")); e != nil {
		t.Fatal(e)
	}
	if end := h.end(); end.Step != StepFailed || end.Error != CodeParams {
		t.Fatalf("the first lock with a recovery proof: %+v", end)
	}
	h.noPromptOf(mark, "reveal", "the first lock")
	h.ceremonyGone()

	// Recovery keys alone, and the fallback of acquireUnlocked.
	r1, d1 := newRecoverySpec(t, "one")
	r2, _ := newRecoverySpec(t, "two")
	only := rekeyHarness(t, nil, "", d1, r1, r2)
	only.unlockWithRecovery(d1)
	two := ridOf(t, only.slot("two").RecipientID)
	only.ceremonyGone()
	only.rec.reset()
	mark = only.mark()
	if e := only.c.beginAs("reveal", actOpts{allowTampered: true, reads: true}, only.c.revealAct(two, "two")); e != nil {
		t.Fatal(e)
	}
	only.answerRecovery(d1)
	if end := only.end(); end.Step != StepFailed || end.Error != CodeSetupNeeded {
		t.Fatalf("a recovery key's handle in the reveal's body, recovery keys alone: %+v", end)
	}
	only.noShowingOf(mark, "reveal", "the body's second lock, recovery keys alone")
	if escrow.Load() != 0 {
		t.Fatal("the body opened the escrow on recovery keys alone")
	}
}

// H2: a replacement begun while the vault is Unlocking skips its pre-check;
// the unlock ends before beginAs, on a vault of recovery keys alone. The act
// is refused vault.setup_needed from its body after the proof, with no key
// drawn, shown or kept and nothing written.
func TestAReplacementBegunWhileUnlockingIsRefusedFromItsBody(t *testing.T) {
	r1, d1 := newRecoverySpec(t, "one")
	r2, _ := newRecoverySpec(t, "two")
	h := rekeyHarness(t, nil, "", d1, r1, r2)
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodRecovery); e != nil {
		t.Fatal(e)
	}
	p := h.rec.waitCeremony(t, StepRecovery, true)
	atBegin(t, "replace", func() {
		if e := h.c.SubmitSecret("recovery", p.PromptID, d1); e != nil {
			t.Fatalf("the unlock's recovery key: %v", e)
		}
		h.rec.waitState(t, StateUnlocked)
		h.ceremonyGone()
		h.rec.reset()
	})
	if e := h.c.ReplaceRecoveryKeys("", true); e != nil {
		t.Fatalf("begun while Unlocking, the pre-check skipped: %v", e)
	}
	gen := h.generation()
	before := h.recoveryViews()
	mark := h.mark()
	h.answerRecovery(d1)
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeSetupNeeded {
		t.Fatalf("the replacement on recovery keys alone: %+v", end)
	}
	h.noShowingOf(mark, "replace", "the refused replacement")
	if h.generation() != gen || !slices.Equal(h.recoveryViews(), before) || h.owes() {
		t.Fatalf("the refused replacement changed the vault: generation %d (was %d), %+v", h.generation(), gen, h.recoveryViews())
	}
	// Unlocked now, the pre-check answers the same.
	if e := h.c.ReplaceRecoveryKeys("", true); !isCode(e, CodeSetupNeeded) {
		t.Fatalf("the pre-check on recovery keys alone: %v", e)
	}
}

// The sweep, BeginEnroll: a recovery key's proof by the user's word is for a
// vault with a YubiKey. The pre-check sees the YubiKey; it is removed before
// the act begins; the act is refused params from its body after the proof,
// nothing added.
func TestAnEnrolmentByARecoveryKeyRedecidesItsVaultInTheBody(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	atBegin(t, "enroll", v.removeYubiKeyByRecovery)
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery, Label: "Third", WithRecoveryKey: true}); e != nil {
		t.Fatalf("the pre-check saw the YubiKey: %v", e)
	}
	labels := h.labels()
	mark := h.mark()
	h.answerRecovery(h.recovery)
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeParams {
		t.Fatalf("the enrolment by a recovery key with no YubiKey left: %+v", end)
	}
	h.noShowingOf(mark, "enroll", "the refused enrolment")
	if got := h.labels(); !slices.Equal(got, labels) {
		t.Fatalf("the refused enrolment changed the methods: %v, was %v", got, labels)
	}
}

// The sweep, BeginRename through the public method (the audit's note: the
// earlier test called the act unchecked): a YubiKey renamed to its default
// with a recovery key's proof, begun while the vault is Unlocking, so the
// pre-check is skipped; the unlock ends before beginAs. renameAct refuses it
// params; the name stays.
func TestARenameToAYubiKeysDefaultBegunWhileUnlockingIsRefused(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	yk := h.slot("Test key").RecipientID
	h.lockAndSettle()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodRecovery); e != nil {
		t.Fatal(e)
	}
	p := h.rec.waitCeremony(t, StepRecovery, true)
	atBegin(t, "rename", func() {
		if e := h.c.SubmitSecret("recovery", p.PromptID, h.recovery); e != nil {
			t.Fatalf("the unlock's recovery key: %v", e)
		}
		h.rec.waitState(t, StateUnlocked)
		h.ceremonyGone()
		h.rec.reset()
	})
	if e := h.c.BeginRename(yk, "", true); e != nil {
		t.Fatalf("begun while Unlocking, the pre-check skipped: %v", e)
	}
	h.answerRecovery(h.recovery)
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeParams {
		t.Fatalf("a YubiKey's default proved by a recovery key: %+v", end)
	}
	if h.slot("Test key").RecipientID != yk {
		t.Fatal("the YubiKey's name changed")
	}
}

// watchRecovery collects every buffer a typed recovery key is parsed into
// (recoverySeen), and runs onFill, when set, at each fill: on the ceremony
// goroutine, between the parse and the keystore's unlock.
func watchRecovery(t *testing.T) (bufs func() []*kdf.RecoveryKey, onFill *atomic.Pointer[func()]) {
	t.Helper()
	var mu sync.Mutex
	var seen []*kdf.RecoveryKey
	onFill = new(atomic.Pointer[func()])
	f := func(key *kdf.RecoveryKey) {
		mu.Lock()
		if !slices.Contains(seen, key) {
			seen = append(seen, key)
		}
		mu.Unlock()
		if g := onFill.Load(); g != nil {
			(*g)()
		}
	}
	recoverySeen.Store(&f)
	t.Cleanup(func() { recoverySeen.Store(nil) })
	return func() []*kdf.RecoveryKey {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}, onFill
}

// requireRecoveryZeroed fails the test unless at least one buffer was seen
// and every one is all zeros.
func requireRecoveryZeroed(t *testing.T, bufs []*kdf.RecoveryKey, what string) {
	t.Helper()
	if len(bufs) == 0 {
		t.Fatalf("%s: no recovery key was parsed", what)
	}
	for _, b := range bufs {
		if *b != (kdf.RecoveryKey{}) {
			t.Fatalf("%s: a typed recovery key is still in its buffer", what)
		}
	}
}

// H3: the buffer a typed recovery key is parsed into is all zeros after a
// wrong key's retry, after a success, after a cancel and after a lock that
// came between the parse and the unlock, on the lock screen's unlock and on
// an act's proof.
func TestATypedRecoveryKeyIsErasedOnEveryWayOut(t *testing.T) {
	bufs, onFill := watchRecovery(t)
	v := newProofVault(t, "")
	h := v.h
	wrong, err := kdf.NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	cancel := func() { h.c.CancelUnlock() }
	lock := func() {
		h.c.mu.Lock()
		after := h.c.lockLocked(ReasonManual)
		h.c.mu.Unlock()
		go after()
	}
	// At the moments a proof has succeeded and the flow goes on (the lock
	// screen's Done, which the flow sets itself; an act's commit), seen on
	// the goroutine that sets them: the key is erased there already, right
	// after the keystore answered, and not only when the ceremony ends.
	var early atomic.Value // the first such moment a key was still there
	h.rec.onEvent(func(name string, payload any) {
		s, ok := payload.(CeremonyState)
		if !ok || !(s.Kind == "unlock" && s.Step == StepDone || s.Phase == "commit") {
			return
		}
		for _, b := range bufs() {
			if *b != (kdf.RecoveryKey{}) {
				early.CompareAndSwap(nil, s.Kind+"/"+string(s.Step))
			}
		}
	})
	t.Cleanup(func() { h.rec.onEvent(nil) })
	t.Cleanup(func() {
		if at := early.Load(); at != nil {
			t.Errorf("a typed recovery key was still in its buffer at %v", at)
		}
	})
	// retried answers a wrong key, sees the buffer erased at the prompt that
	// asks again, then answers the right one.
	retried := func(what string) {
		t.Helper()
		first := h.answerRecovery(wrong.Digits())
		again := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepRecovery && s.PromptID != "" && s.PromptID != first.PromptID
		}).(CeremonyState)
		if again.Error != CodeAuth {
			t.Fatalf("%s: the wrong key was not asked again: %+v", what, again)
		}
		requireRecoveryZeroed(t, bufs(), what+", at the retry")
		if e := h.c.SubmitSecret("recovery", again.PromptID, h.recovery); e != nil {
			t.Fatal(e)
		}
	}

	// The lock screen.
	h.lockAndSettle()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodRecovery); e != nil {
		t.Fatal(e)
	}
	retried("the lock screen")
	h.rec.waitState(t, StateUnlocked)
	h.ceremonyGone()
	requireRecoveryZeroed(t, bufs(), "the lock screen, after the unlock")

	for _, way := range []struct {
		name string
		f    func()
	}{{"a cancel", cancel}, {"a lock", lock}} {
		h.lockAndSettle()
		onFill.Store(&way.f)
		h.rec.reset()
		if e := h.c.BeginUnlock(MethodRecovery); e != nil {
			t.Fatal(e)
		}
		h.answerRecovery(h.recovery)
		h.ceremonyGone()
		onFill.Store(nil)
		if h.status().State == StateUnlocked {
			t.Fatalf("the lock screen, %s: the vault unlocked", way.name)
		}
		requireRecoveryZeroed(t, bufs(), "the lock screen, after "+way.name)
	}

	// An act's proof.
	h.unlockWithRecovery(h.recovery)
	h.ceremonyGone()
	h.rec.reset()
	if e := h.c.RotateNow("", true); e != nil {
		t.Fatal(e)
	}
	retried("an act's proof")
	h.done()
	requireRecoveryZeroed(t, bufs(), "an act's proof, after Done")

	for _, way := range []struct {
		name string
		f    func()
	}{{"a cancel", cancel}, {"a lock", lock}} {
		if h.status().State != StateUnlocked {
			h.unlockWithRecovery(h.recovery)
			h.ceremonyGone()
		}
		gen := h.generation()
		onFill.Store(&way.f)
		h.rec.reset()
		if e := h.c.RotateNow("", true); e != nil {
			t.Fatal(e)
		}
		h.answerRecovery(h.recovery)
		h.ceremonyGone()
		onFill.Store(nil)
		requireRecoveryZeroed(t, bufs(), "an act's proof, after "+way.name)
		if way.name == "a cancel" && h.generation() != gen {
			t.Fatal("a cancelled re-key re-keyed")
		}
	}
}
