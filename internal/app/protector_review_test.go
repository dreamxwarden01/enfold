package app

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The review's own tests of the repairs of the rename audit of 2026-11-29
// (H1 to H3): the paths protector_test.go does not pin. The fake cards of
// fakes_test.go throughout; no test here runs in parallel, since most set a
// package hook (beginHook, escrowOf, recoverySeen). The last two pin what
// the record says of a recovery key's reach before 2026-11-29 (H4).

// shownOrFailed waits for an act of kind to show a recovery key (the one-time
// URL, no prompt) or to fail, and for its ceremony to end.
func (h *harness) shownOrFailed(kind string) CeremonyState {
	h.t.Helper()
	st := h.rec.waitFor(h.t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Kind == kind && (s.Step == StepRecovery && s.PromptID == "" && s.RecoveryID != "" || s.Step == StepFailed)
	}).(CeremonyState)
	h.rec.waitCeremonyEnded(h.t, st)
	return st
}

// neverAskedARecoveryKey fails the test if an act of kind put the recovery
// key's prompt from mark on.
func (h *harness) neverAskedARecoveryKey(mark int, kind, what string) {
	h.t.Helper()
	for _, s := range h.ceremoniesSince(mark) {
		if s.Kind == kind && (s.Step == StepRecovery && s.PromptID != "" || s.Method == string(MethodRecovery)) {
			h.t.Fatalf("%s asked for a recovery key: %+v", what, s)
		}
	}
}

// H1, another vault between the two holds of the mutex: the reveal's
// pre-check sees an Unlocked vault with its YubiKey; the vault is then locked
// and unlocked again with a recovery key before the reveal begins. The
// session is a recovery key's, the showing is still the YubiKey's: the proof
// asks the PIN, never a recovery key, and the escrow is opened once, for a
// handle the YubiKey opened.
func TestReviewARevealAfterARecoveryKeysUnlockStillAsksTheYubiKey(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	escrow := countEscrow(t)
	spare := h.slot("2").RecipientID
	atBegin(t, "reveal", func() {
		h.lockAndSettle()
		h.unlockWithRecovery(h.recovery)
		h.ceremonyGone()
		h.rec.reset()
	})
	if e := h.c.RevealRecoveryKey(spare, false); e != nil {
		t.Fatalf("the pre-check saw the YubiKey's vault Unlocked: %v", e)
	}
	p := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Kind == "reveal" && s.PromptID != ""
	}).(CeremonyState)
	if p.Step != StepPIN || p.Method != string(MethodToken) {
		t.Fatalf("the showing's proof after a recovery key's unlock: %+v", p)
	}
	if escrow.Load() != 0 {
		t.Fatal("the escrow was opened before the proof")
	}
	if e := h.c.SubmitSecret("pin", p.PromptID, "123456"); e != nil {
		t.Fatal(e)
	}
	shown := h.shownOrFailed("reveal")
	if shown.Step != StepRecovery || shown.Method != string(MethodToken) || escrow.Load() != 1 {
		t.Fatalf("the YubiKey's showing: %+v, %d escrow openings", shown, escrow.Load())
	}
	if got, _, _, ok := h.c.preview.secretValue(secretToken(shown.SlotLabel)); !ok || got != v.spare {
		t.Fatal("the showing did not show the key asked for")
	}
	h.neverAskedARecoveryKey(0, "reveal", "the showing")
}

// H1, the adopted pending touch: a re-key's proof cancelled at its touch
// leaves the YubiKey's touch pending, and the reveal adopts it. The handle is
// the YubiKey's (the attempt's own keystore.Unlock), so both locks pass and
// the key is shown, with nothing typed and no recovery key asked.
func TestReviewARevealAdoptsTheYubiKeysPendingTouch(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	escrow := countEscrow(t)
	spare := h.slot("2").RecipientID
	h.cancelAtTouch(v.card)
	h.rec.reset()
	if e := h.c.RevealRecoveryKey(spare, false); e != nil {
		t.Fatalf("a reveal over the YubiKey's pending touch: %v", e)
	}
	if touch := h.rec.waitCeremony(t, StepTouch, false); touch.Kind != "reveal" || touch.Method != string(MethodToken) {
		t.Fatalf("the adopted touch: %+v", touch)
	}
	if !h.logged("ceremony reveal: adopted the pending touch") {
		t.Fatal("the pending touch was not adopted")
	}
	if escrow.Load() != 0 {
		t.Fatal("the escrow was opened before the touch")
	}
	v.card.press()
	shown := h.shownOrFailed("reveal")
	if shown.Step != StepRecovery || escrow.Load() != 1 {
		t.Fatalf("the adopted proof's showing: %+v, %d escrow openings", shown, escrow.Load())
	}
	if got, _, _, ok := h.c.preview.secretValue(secretToken(shown.SlotLabel)); !ok || got != v.spare {
		t.Fatal("the adopted proof did not show the key asked for")
	}
	for _, s := range h.ceremoniesSince(0) {
		if s.Kind == "reveal" && s.PromptID != "" {
			t.Fatalf("the adopted proof asked for something: %+v", s)
		}
	}
	h.noPending()
	v.card.mu.Lock()
	v.card.holdTouch = false
	v.card.mu.Unlock()
}

// H1, the second lock's predicate against every handle the keystore gives:
// Create's (OpenedBy zero), a password's, a recovery key's by value and by
// pointer, a recovery key's whose record was since renamed, re-wrapped by a
// rotation or replaced, and a password's whose record another handle
// removed. Only a handle opened by a record that is, now, an active password
// (or YubiKey: the flows above) answers true; a handle a rotation left behind
// still names its record, and the keystore refuses it the escrow.
func TestReviewOpenedByProtectorForEveryHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.eks")
	r1, d1 := newRecoverySpec(t, "one")
	r2, _ := newRecoverySpec(t, "two")
	created, err := keystore.Create(path, keystore.CreateOptions{Slots: []keystore.SlotSpec{
		keystore.PasswordSlot{Password: testPassword, Argon2: fast, Label: "Password"},
		keystore.PasswordSlot{Password: "a second password", Argon2: fast, Label: "Second"},
		r1, r2,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if created.OpenedBy() != ([16]byte{}) || openedByProtector(created) {
		t.Fatal("the handle Create returns counts as a protector's")
	}
	ks := created.Keystore()
	created.Close()
	ks.Close()
	if ks, err = keystore.Open(path); err != nil {
		t.Fatal(err)
	}
	defer ks.Close()
	id := func(label string) [16]byte {
		t.Helper()
		for _, s := range ks.Slots() {
			if s.Label == label {
				return s.RecipientID
			}
		}
		t.Fatalf("no slot %q", label)
		return [16]byte{}
	}
	open := func(c keystore.Credential) *keystore.Unlocked {
		t.Helper()
		u, err := ks.Unlock(c)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(u.Close)
		return u
	}
	rk1, err := kdf.ParseRecoveryDigits(d1)
	if err != nil {
		t.Fatal(err)
	}
	one, two, second := id("one"), id("two"), id("Second")

	byPassword := open(keystore.PasswordCredential{Password: testPassword})
	if !openedByProtector(byPassword) {
		t.Fatal("a password's handle is not a protector's")
	}
	byValue := open(keystore.RecoveryCredential{Key: rk1})
	byPointer := open(&keystore.RecoveryCredential{Key: rk1})
	if byValue.OpenedBy() != one || byPointer.OpenedBy() != one || openedByProtector(byValue) || openedByProtector(byPointer) {
		t.Fatal("a recovery key's handle counts as a protector's")
	}

	// Renamed since: the record keeps its ID and its type.
	if err := byValue.RenameSlot(one, "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := byValue.Retire(); err != nil {
		t.Fatal(err)
	}
	if byValue.OpenedBy() != one || openedByProtector(byValue) || openedByProtector(byPointer) {
		t.Fatal("a recovery key's handle counts as a protector's once its record is renamed")
	}

	// A password's handle whose record another handle removed: the ID it
	// names is no active record, so it is no protector's.
	bySecond := open(keystore.PasswordCredential{Password: "a second password"})
	if bySecond.OpenedBy() != second || !openedByProtector(bySecond) {
		t.Fatal("the second password's handle is not a protector's")
	}
	if err := byPassword.RemoveSlot(second); err != nil {
		t.Fatal(err)
	}
	if err := byPassword.Retire(); err != nil {
		t.Fatal(err)
	}
	if openedByProtector(bySecond) {
		t.Fatal("a handle names a removed record as a protector")
	}

	// Re-wrapped by a rotation: the recovery key's handle is a recovery
	// key's still; the password's handle of before names its record still,
	// and the keystore refuses it the escrow (ErrStale).
	if err := byValue.Rotate(); err != nil {
		t.Fatal(err)
	}
	if err := byValue.Retire(); err != nil {
		t.Fatal(err)
	}
	if openedByProtector(byValue) || openedByProtector(byPointer) {
		t.Fatal("a recovery key's handle counts as a protector's after a rotation")
	}
	if !openedByProtector(byPassword) {
		t.Fatal("the control: the password's handle of before the rotation")
	}
	if _, err := byPassword.RecoveryKey(two); !errors.Is(err, keystore.ErrStale) {
		t.Fatalf("a handle a rotation left behind opened an escrow: %v", err)
	}

	// Replaced: the record that opened the handle is gone, and no record of
	// its ID is a protector.
	fresh := open(&keystore.RecoveryCredential{Key: rk1})
	var preps []*keystore.PreparedRecovery
	for _, label := range []string{"new one", "new two"} {
		nk, err := kdf.NewRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		p, err := fresh.PrepareRecovery(nk, label, preps)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Zero)
		preps = append(preps, p)
	}
	if err := fresh.ReplaceRecoveryAndRotate(preps); err != nil {
		t.Fatal(err)
	}
	if fresh.OpenedBy() != one || openedByProtector(fresh) {
		t.Fatal("a recovery key's handle counts as a protector's after its record was replaced")
	}
	for _, s := range ks.Slots() {
		if s.RecipientID == one {
			t.Fatal("the control: the replaced record is still active")
		}
	}
}

// H2, the other interleaving: the replacement's pre-check sees the YubiKey,
// the YubiKey is removed before the act begins, and the proof is then the
// automatic fallback's recovery key (no word of the user's asked for it). The
// act is refused vault.setup_needed from its body, with no key drawn, shown
// or kept and nothing written.
func TestReviewAReplacementAfterTheLastProtectorWentIsRefusedFromItsBody(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	atBegin(t, "replace", v.removeYubiKeyByRecovery)
	if e := h.c.ReplaceRecoveryKeys("", false); e != nil {
		t.Fatalf("the pre-check saw the YubiKey: %v", e)
	}
	gen, before, mark := h.generation(), h.recoveryViews(), h.mark()
	h.answerRecovery(h.recovery)
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeSetupNeeded {
		t.Fatalf("the replacement on recovery keys alone: %+v", end)
	}
	h.noShowingOf(mark, "replace", "the refused replacement")
	if h.generation() != gen || !slices.Equal(h.recoveryViews(), before) || h.owes() {
		t.Fatalf("the refused replacement changed the vault: generation %d (was %d)", h.generation(), gen)
	}
}

// H3, the flows protector_test.go leaves out, which share the one buffer and
// the one erase: Finish setup (the backup's recovery key, then a prompt that
// can stand for minutes), the verification of a backup, and the records
// import, whose proof and whose incoming file's own key are parsed into the
// same buffer one after the other. All zeros at every retry, at the prompt
// after the key opened, and after the ceremony.
func TestReviewATypedRecoveryKeyIsErasedInEveryOtherFlow(t *testing.T) {
	bufs, _ := watchRecovery(t)
	wrongKey, err := kdf.NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	wrong := wrongKey.Digits()
	// refusedOnce answers the recovery key's prompt first with the wrong key,
	// sees the buffer erased at the prompt that asks again, and answers that
	// with right.
	refusedOnce := func(h *harness, first CeremonyState, right, what string) {
		t.Helper()
		if e := h.c.SubmitSecret("recovery", first.PromptID, wrong); e != nil {
			t.Fatal(e)
		}
		again := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepRecovery && s.PromptID != "" && s.PromptID != first.PromptID
		}).(CeremonyState)
		if again.Error != CodeAuth {
			t.Fatalf("%s: the wrong key was not asked again: %+v", what, again)
		}
		requireRecoveryZeroed(t, bufs(), what+", at the retry")
		if e := h.c.SubmitSecret("recovery", again.PromptID, right); e != nil {
			t.Fatal(e)
		}
	}

	t.Run("finish setup", func(t *testing.T) {
		r, digits := newRecoverySpec(t, "Recovery key")
		dir := t.TempDir()
		src := filepath.Join(dir, "source.eks")
		writeVault(t, src, "", r, keystore.PasswordSlot{Password: testPassword, Argon2: fast, Label: "Password"})
		path := filepath.Join(dir, "vault.eks")
		exportBackup(t, src, path)
		h := harnessOver(t, nil, dir, path, digits, "")
		h.rec.reset()
		if e := h.c.FinishSetup(EnrollOptions{Kind: EnrollPassword, Label: "Password"}); e != nil {
			t.Fatal(e)
		}
		refusedOnce(h, h.rec.waitCeremony(t, StepRecovery, true), digits, "finish setup")
		// The act stands at its next prompt, the key long done with.
		choose := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepPassword && s.PromptID != "" && s.Choose
		}).(CeremonyState)
		requireRecoveryZeroed(t, bufs(), "finish setup, at the password's prompt")
		if e := h.c.CancelUnlock(); e != nil {
			t.Fatal(e)
		}
		h.rec.waitCeremonyEnded(t, choose)
		h.ceremonyGone()
		requireRecoveryZeroed(t, bufs(), "finish setup, after the cancel")
		if !h.status().SetupNeeded {
			t.Fatal("the cancelled setup gave the vault a way in")
		}
	})

	t.Run("verify a backup", func(t *testing.T) {
		v := newProofVault(t, "")
		h := v.h
		h.lockAndSettle()
		h.rec.reset()
		if e := h.c.VerifyBackup(v.backup); e != nil {
			t.Fatal(e)
		}
		refusedOnce(h, h.rec.waitCeremony(t, StepRecovery, true), h.recovery, "the verification")
		h.rec.waitCeremony(t, StepDone, false)
		h.ceremonyGone()
		requireRecoveryZeroed(t, bufs(), "the verification, after Done")
	})

	t.Run("the records import and the file's own key", func(t *testing.T) {
		v := newProofVault(t, "")
		h := v.h
		f := newForeign(t, filepath.Join(h.dir, "other.eks"), true)
		f.commit()
		seen := len(bufs())
		h.rec.reset()
		if e := h.c.InspectRecords(f.path, true); e != nil {
			t.Fatal(e)
		}
		proof := h.answerRecovery(h.recovery)
		// This vault's key opened it; the file's own is asked next, into
		// the buffer the proof was parsed into, erased by now.
		own := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && s.Step == StepRecovery && s.PromptID != "" && s.PromptID != proof.PromptID
		}).(CeremonyState)
		if own.Error != "" {
			t.Fatalf("the file's own key was asked with a note: %+v", own)
		}
		requireRecoveryZeroed(t, bufs(), "the import's proof, at the file's own key")
		refusedOnce(h, own, f.digits, "the file's own key")
		rec := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && (s.Step == StepRecords || s.Step == StepFailed)
		}).(CeremonyState)
		if rec.Step != StepRecords {
			t.Fatalf("the inspection: %+v", rec)
		}
		h.rec.waitCeremonyEnded(t, rec)
		h.ceremonyGone()
		requireRecoveryZeroed(t, bufs(), "the import, after its records")
		if got := len(bufs()) - seen; got != 1 {
			t.Fatalf("the import's proof and the file's own key used %d buffers, want the ceremony's one", got)
		}
	})
}

// The record (H4), the case its history leaves out, pinned by the paths that
// stood before 2026-11-29 (no withRecoveryKey anywhere below): on a vault
// whose password with every YubiKey is on and which has ONE YubiKey, a
// recovery key's holder could already remove that YubiKey with a re-keying
// removal (ruled 2026-10-27: the YubiKey removed is not asked for, so a
// recovery key proves it), and on the vault of recovery keys alone that
// leaves, turn the password off by the fallback's proof, the password's
// current words never typed and no card opened.
func TestReviewTheOnlyYubiKeysRemovalAlreadyReachedThePassword(t *testing.T) {
	v := newProofVault(t, "the vault's own words")
	h := v.h
	h.lockAndSettle()
	h.unlockWithRecovery(h.recovery)
	h.ceremonyGone()
	opens := v.cards.openAttempts()
	gen := h.generation()

	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("Test key").RecipientID, true, "", false); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(h.recovery)
	h.done()
	if !h.c.EntangledState().On || h.generation() == gen {
		t.Fatalf("after the only YubiKey's re-keying removal: %+v, generation %d (was %d)", h.c.EntangledState(), h.generation(), gen)
	}

	h.rec.reset()
	if e := h.c.SetEntangled(false, false, "", false); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(h.recovery)
	h.done()
	if h.c.EntangledState().On {
		t.Fatal("the password is still on")
	}
	if v.cards.openAttempts() != opens {
		t.Fatal("a card was opened")
	}
}

// The record (H4), the other case: APP.md section 3 says of a password vault
// that its recovery key "could already give that vault a YubiKey through
// Switch to a YubiKey…, so no reach is added". On a vault with a second
// standalone password that way was closed: the switch is refused
// (vault.slot_policy), a YubiKey cannot join (vault.slot_policy), and an
// enrolment by a recovery key is params, so before 2026-11-29 its recovery
// key proved no act of that vault. With withRecoveryKey it removes the second
// password, and the switch is open to it from then on.
func TestReviewARecoveryKeysProofOnAVaultOfTwoPasswords(t *testing.T) {
	card, _ := cardWithKey("123456")
	cards := readerWith(card)
	r, digits := newRecoverySpec(t, "Recovery key")
	h := rekeyHarness(t, cards, "", digits, r,
		keystore.PasswordSlot{Password: testPassword, Argon2: fast, Label: "Password"},
		keystore.PasswordSlot{Password: "a second password", Argon2: fast, Label: "Second"})
	h.unlockWithRecovery(digits)
	h.ceremonyGone()

	// The ways that stood before 2026-11-29.
	mark := h.mark()
	if e := h.c.BeginSwitchToToken(SwitchOptions{WithRecoveryKey: true}); !isCode(e, CodeSlotPolicy) {
		t.Fatalf("the switch to a YubiKey beside a second password: %v", e)
	}
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollToken, WithRecoveryKey: true}); !isCode(e, CodeSlotPolicy) {
		t.Fatalf("a YubiKey added beside the passwords: %v", e)
	}
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery, WithRecoveryKey: true}); !isCode(e, CodeParams) {
		t.Fatalf("a recovery key added by a recovery key's proof on a password vault: %v", e)
	}
	h.noCeremonySince(mark, "the refused acts")
	if st := h.c.EntangledState(); st.CanSwitch || st.SwitchReason != CodeSlotPolicy {
		t.Fatalf("the switch on a vault of two passwords: %+v", st)
	}

	// Since 2026-11-29: the second password removed on the recovery key's
	// proof, neither password typed.
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("Second").RecipientID, false, "", true); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(digits)
	h.done()
	if got := h.labels(); !slices.Equal(got, []string{"Password", "Recovery key"}) {
		t.Fatalf("the methods after the removal: %v", got)
	}
	if st := h.c.EntangledState(); !st.CanSwitch {
		t.Fatalf("the switch after the removal: %+v", st)
	}
	if cards.openAttempts() != 0 {
		t.Fatal("a card was opened")
	}
}
