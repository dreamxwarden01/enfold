package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The tests of the rulings of 2026-11-29 in the core: a recovery key's name
// is optional (V1), a YubiKey and a recovery key can be renamed (V2), and a
// recovery key proves every act on the Vault page (V3), each with the fake
// cards of fakes_test.go.

// proofVault is the vault of the owner's pass: a YubiKey ("Test key"), a
// recovery key named "Recovery key" and one named "2", the vault's password
// on when entangled is not empty; unlocked with the YubiKey. backup is an
// export of it made before the core opened it, for the records inspection.
type proofVault struct {
	h      *harness
	card   *fakeCard
	cards  *fakeCards
	spare  string // the digits of the key named "2"
	backup string
}

func newProofVault(t *testing.T, entangled string) *proofVault {
	t.Helper()
	card, pub := cardWithKey("123456")
	cards := readerWith(card)
	r, digits := newRecoverySpec(t, "Recovery key")
	spare, spareDigits := newRecoverySpec(t, "2")
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.eks")
	writeVault(t, path, entangled, keystore.HardwareSlot{PublicKey: pub, Label: "Test key"}, r, spare)
	backup := filepath.Join(dir, "backup.eks")
	exportBackupWithRecovery(t, path, backup, digits)
	h := harnessOver(t, cards, dir, path, digits, entangled)
	h.unlockWithToken()
	return &proofVault{h: h, card: card, cards: cards, spare: spareDigits, backup: backup}
}

// prove answers an act's proof: the recovery key when rec, else the
// YubiKey's PIN (and the vault's password after it when its switch is on).
func (v *proofVault) prove(rec bool) {
	v.h.t.Helper()
	if rec {
		v.h.answerRecovery(v.h.recovery)
		return
	}
	v.h.answerTokenUnlock("123456")
}

// labels are the vault's unlock methods' names, sorted.
func (h *harness) labels() []string {
	var out []string
	for _, s := range h.c.Slots() {
		out = append(out, s.Label)
	}
	slices.Sort(out)
	return out
}

// V1: an empty name is "Recovery key", at Add as at the vault's creation;
// two recovery keys may share it, their IDs telling them apart.
func TestARecoveryKeyAddedWithNoNameIsRecoveryKey(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	h.rec.reset()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery}); e != nil {
		t.Fatalf("an empty name: %v", e)
	}
	v.prove(false)
	shown := h.rec.waitCeremony(t, StepRecovery, false)
	if shown.RecoveryID == "" || shown.SlotLabel == "" {
		t.Fatalf("the new key was not shown: %+v", shown)
	}
	if _, label, _, ok := h.c.preview.secretValue(secretToken(shown.SlotLabel)); !ok || label != defaultRecoveryLabel {
		t.Fatalf("the key shown is named %q, want %q", label, defaultRecoveryLabel)
	}
	if got := h.labels(); !slices.Equal(got, []string{"2", "Recovery key", "Recovery key", "Test key"}) {
		t.Fatalf("the vault's methods: %v", got)
	}
}

// V2: a recovery key renamed, to a name and back to its default, proved by
// the YubiKey; a YubiKey renamed proved by a recovery key, with no card
// opened. Each is one commit at the same generation, retired after it, the
// record still opening with its own credential.
func TestRenameARecoveryKeyAndAYubiKey(t *testing.T) {
	v := newProofVault(t, "the vault's own words")
	h := v.h
	gen := h.generation()
	spare := h.slot("2").RecipientID

	h.rec.reset()
	if e := h.c.BeginRename(spare, "Paper", false); e != nil {
		t.Fatal(e)
	}
	first := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool { _, ok := x.(CeremonyState); return ok }).(CeremonyState)
	if first.Kind != "rename" || first.InsertLabel != "" {
		t.Fatalf("the rename's first event: %+v", first)
	}
	v.prove(false)
	end := h.done()
	if end.SlotLabel != "Paper" || end.Kind != "rename" || end.Rekey || end.After == nil {
		t.Fatalf("the rename's end: %+v", end)
	}
	if h.slot("Paper").RecipientID != spare || h.generation() != gen || h.owes() {
		t.Fatalf("after the rename: generation %d (was %d), owes %v", h.generation(), gen, h.owes())
	}

	// Back to its default: an empty name.
	h.rec.reset()
	if e := h.c.BeginRename(spare, "", false); e != nil {
		t.Fatal(e)
	}
	v.prove(false)
	if end := h.done(); end.SlotLabel != defaultRecoveryLabel {
		t.Fatalf("the default's end: %+v", end)
	}
	if got := h.labels(); !slices.Equal(got, []string{"Recovery key", "Recovery key", "Test key"}) {
		t.Fatalf("after the default: %v", got)
	}

	// The YubiKey, proved by a recovery key: no card is opened.
	opens := v.cards.openCount()
	yk := h.slot("Test key").RecipientID
	h.rec.reset()
	if e := h.c.BeginRename(yk, "Desk", true); e != nil {
		t.Fatal(e)
	}
	v.prove(true)
	if end := h.done(); end.SlotLabel != "Desk" || end.Method != string(MethodRecovery) {
		t.Fatalf("the YubiKey's rename: %+v", end)
	}
	if n := v.cards.openCount() - opens; n != 0 {
		t.Fatalf("%d card opens for a rename proved by a recovery key", n)
	}
	if h.generation() != gen || h.owes() {
		t.Fatal("a rename moved the generation or left a retirement owed")
	}

	// Every credential still opens the vault, under the new names.
	h.lockAndSettle()
	h.unlockWithRecovery(v.spare)
	h.lockAndSettle()
	h.unlockWithToken()
	if got := h.labels(); !slices.Equal(got, []string{"Desk", "Recovery key", "Recovery key"}) {
		t.Fatalf("after the reopen: %v", got)
	}
}

// V2: a YubiKey renamed to its default proves with that YubiKey alone: its
// wait names it, another of the vault's YubiKeys is No match, and the name is
// the serial of the card that proved.
func TestAYubiKeyRenamedToItsDefaultProvesWithItself(t *testing.T) {
	cardA, pubA := cardWithKey("123456")
	cardB, pubB := cardWithKey("123456")
	cardB.serial = 7654321
	cards := readerWith(cardB)
	r, digits := newRecoverySpec(t, "Recovery key")
	h := rekeyHarness(t, cards, "", digits, keystore.HardwareSlot{PublicKey: pubA, Label: "Desk"}, keystore.HardwareSlot{PublicKey: pubB, Label: "Spare"}, r)
	h.unlockWithToken() // with B
	a := h.slot("Desk").RecipientID

	if e := h.c.BeginRename(a, "", true); !isCode(e, CodeParams) {
		t.Fatalf("a recovery key for the serial's name: %v", e)
	}
	h.rec.reset()
	if e := h.c.BeginRename(a, "", false); e != nil {
		t.Fatal(e)
	}
	first := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool { _, ok := x.(CeremonyState); return ok }).(CeremonyState)
	if first.InsertLabel != "Desk" {
		t.Fatalf("the wait does not name the YubiKey: %+v", first)
	}
	if nm := h.rec.waitCeremony(t, StepNoMatch, false); nm.Error != CodeTokenNoKey {
		t.Fatalf("the other YubiKey: %+v", nm)
	}
	h.c.CancelUnlock()
	h.end()
	if got := h.labels(); !slices.Equal(got, []string{"Desk", "Recovery key", "Spare"}) {
		t.Fatalf("a cancelled rename changed the names: %v", got)
	}

	cards.setCard(cardA)
	h.rec.reset()
	if e := h.c.BeginRename(a, "", false); e != nil {
		t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	if end := h.done(); end.SlotLabel != keyName(1234567) {
		t.Fatalf("the default's end: %+v", end)
	}
	if h.slot(keyName(1234567)).RecipientID != a {
		t.Fatal("the serial's name went to another record")
	}
	cardBalanced(t, "the renamed YubiKey", cardA)
	cardBalanced(t, "the other YubiKey", cardB)
}

// V2: an act begun with an empty name whose check before the ceremony did
// not run (an unlock ending between that check and beginAs; the review of
// 2026-11-29) decides the default from the handle that proved: a YubiKey's
// is refused without its own narrowed proof, by a recovery key or by any
// YubiKey, and a recovery key's is still "Recovery key".
func TestARenameBegunUncheckedDecidesItsDefaultAfterTheProof(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	ykHex, spareHex := h.slot("Test key").RecipientID, h.slot("2").RecipientID
	yk, _ := parseID(ykHex)
	spare, _ := parseID(spareHex)
	before := h.labels()
	for _, rec := range []bool{true, false} {
		h.rec.reset()
		if e := h.c.beginAs("rename", actOpts{recoveryProof: rec}, h.c.renameAct(yk, "", "", nil)); e != nil {
			t.Fatal(e)
		}
		v.prove(rec)
		if st := h.end(); st.Step != StepFailed || st.Error != CodeParams {
			t.Fatalf("a YubiKey's default with no narrowed proof (recovery %v): %+v", rec, st)
		}
		if got := h.labels(); !slices.Equal(got, before) {
			t.Fatalf("a refused default changed the names: %v", got)
		}
	}
	h.rec.reset()
	if e := h.c.beginAs("rename", actOpts{recoveryProof: true}, h.c.renameAct(spare, "", "", nil)); e != nil {
		t.Fatal(e)
	}
	v.prove(true)
	if end := h.done(); end.SlotLabel != defaultRecoveryLabel {
		t.Fatalf("a recovery key's default: %+v", end)
	}
	if h.slot("Test key").RecipientID != ykHex {
		t.Fatal("the YubiKey's name moved")
	}
}

// V2: the refusals before the ceremony, none opening a card or asking a thing.
func TestRenameRefusals(t *testing.T) {
	v := newProofVault(t, "")
	h := v.h
	spare, yk := h.slot("2").RecipientID, h.slot("Test key").RecipientID
	mark, opens := h.mark(), v.cards.openAttempts()
	for what, c := range map[string]struct {
		e    *Error
		want Code
	}{
		"an ID that does not parse":   {h.c.BeginRename("xyz", "Paper", false), CodeParams},
		"a label over 120 characters": {h.c.BeginRename(spare, strings.Repeat("x", keystore.MaxLabelChars+1), false), CodeParams},
		"a label not UTF-8":           {h.c.BeginRename(spare, "Desk \xff", false), CodeParams},
		"the name it has":             {h.c.BeginRename(spare, "2", false), CodeParams},
		"the YubiKey's name it has":   {h.c.BeginRename(yk, "Test key", true), CodeParams},
		"no such method":              {h.c.BeginRename(hexID([16]byte{9}), "Paper", false), CodeSlotNotFound},
	} {
		if !isCode(c.e, c.want) {
			t.Fatalf("%s: %v, want %s", what, c.e, c.want)
		}
	}
	h.noCeremonySince(mark, "the refused renames")
	if v.cards.openAttempts() != opens {
		t.Fatal("a refused rename opened a card")
	}

	// The standalone password's name is fixed.
	pw := newHarness(t, nil, nil)
	pw.unlockWithPassword()
	if e := pw.c.BeginRename(pw.slot("Password").RecipientID, "Words", false); !isCode(e, CodeParams) {
		t.Fatalf("the password's record: %v", e)
	}
	// A recovery-key proof on a vault with none; and Locked.
	cardA, pubA := cardWithKey("123456")
	_, pubB := cardWithKey("123456")
	two := rekeyHarness(t, readerWith(cardA), "", "", keystore.HardwareSlot{PublicKey: pubA, Label: "A"}, keystore.HardwareSlot{PublicKey: pubB, Label: "B"})
	two.unlockWithToken()
	if e := two.c.BeginRename(two.slot("B").RecipientID, "Spare", true); !isCode(e, CodeNoRecoverySlot) {
		t.Fatalf("a recovery-key proof with no recovery key: %v", e)
	}
	h.lockAndSettle()
	if e := h.c.BeginRename(spare, "Paper", false); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("locked: %v", e)
	}
}

// proofAct is one act of the Vault page begun with either proof, and what
// follows the proof until its end.
type proofAct struct {
	name string
	// off: the vault's password is off (Turn on…); on otherwise.
	off   bool
	begin func(v *proofVault, rec bool) *Error
	after func(v *proofVault)
	// end: the step the act ends at (Done; the reveal's StepRecovery; the
	// inspection's StepRecords).
	end CeremonyStep
}

var proofActs = []proofAct{
	{name: "remove a recovery key", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.RemoveSlot(v.h.slot("2").RecipientID, true, "", rec)
	}},
	{name: "re-key", begin: func(v *proofVault, rec bool) *Error { return v.h.c.RotateNow("", rec) }},
	{name: "change the password", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.ChangeEntangledPassword(false, "", rec)
	}, after: func(v *proofVault) { v.h.chooseNew("new words for the vault") }},
	{name: "turn the password off", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.SetEntangled(false, false, "", rec)
	}},
	{name: "turn the password on", off: true, begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.SetEntangled(true, true, "", rec)
	}, after: func(v *proofVault) { v.h.chooseNew("new words for the vault") }},
	{name: "replace the recovery keys", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.ReplaceRecoveryKeys("", rec)
	}, after: func(v *proofVault) { v.h.keepAll(); v.h.confirmReplacement() }},
	{name: "export a backup", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.ExportBackup(filepath.Join(v.h.dir, "exported.eks"), rec)
	}},
	{name: "inspect records", end: StepRecords, begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.InspectRecords(v.backup, rec)
	}},
	{name: "rename", begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.BeginRename(v.h.slot("2").RecipientID, "Paper", rec)
	}},
	{name: "add a recovery key", end: StepRecovery, begin: func(v *proofVault, rec bool) *Error {
		return v.h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery, WithRecoveryKey: rec})
	}},
}

// endOf waits for the act's final event and the ceremony's end.
func (v *proofVault) endOf(a proofAct) CeremonyState {
	v.h.t.Helper()
	switch a.end {
	case StepRecovery:
		st := v.h.rec.waitFor(v.h.t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && (s.Step == StepRecovery && s.PromptID == "" && s.RecoveryID != "" || s.Step == StepFailed)
		}).(CeremonyState)
		v.h.rec.waitCeremonyEnded(v.h.t, st)
		return st
	case StepRecords:
		st := v.h.rec.waitFor(v.h.t, EventVaultCeremony, func(x any) bool {
			s, ok := x.(CeremonyState)
			return ok && (s.Step == StepRecords || s.Step == StepFailed)
		}).(CeremonyState)
		v.h.rec.waitCeremonyEnded(v.h.t, st)
		return st
	}
	return v.h.end()
}

// endSign is what an act's end must share with its twin of the other proof.
type endSign struct {
	Kind, Phase              string
	Step                     CeremonyStep
	Rekey, BackedUp          bool
	Error, RetireError       Code
	Old, New, Recovery, Gen  int
	Entangled, SetupNeeded   bool
	After, Labels, Recovered string
}

func (v *proofVault) signOf(st CeremonyState, gen uint64) endSign {
	s := endSign{Kind: st.Kind, Phase: st.Phase, Step: st.Step, Rekey: st.Rekey, BackedUp: st.BackedUp, Error: st.Error,
		RetireError: st.RetireError, Old: len(st.OldIDs), New: len(st.NewIDs), Gen: int(v.h.generation() - gen)}
	if st.After != nil {
		s.After = "after"
		s.Recovery, s.Entangled, s.SetupNeeded = len(st.After.RecoveryIDs), st.After.Entangled, st.After.SetupNeeded
	}
	// The labels, with every recovery key's name the same whichever proof
	// made it (a replacement's keys take their old keys' names).
	s.Labels = strings.Join(v.h.labels(), "|")
	return s
}

// V3: every act of the Vault page begun with a recovery key's proof lands
// with no card opened, and ends as its twin proved by the YubiKey does.
func TestEveryActTakesARecoveryKeysProof(t *testing.T) {
	for _, a := range proofActs {
		t.Run(a.name, func(t *testing.T) {
			var signs [2]endSign
			for i, rec := range []bool{false, true} {
				pass := "the vault's own words"
				if a.off {
					pass = ""
				}
				v := newProofVault(t, pass)
				gen := v.h.generation()
				opens := v.cards.openCount()
				v.h.rec.reset()
				if e := a.begin(v, rec); e != nil {
					t.Fatalf("begin (recovery proof %v): %v", rec, e)
				}
				v.prove(rec)
				if a.after != nil {
					a.after(v)
				}
				st := v.endOf(a)
				if st.Step == StepFailed {
					t.Fatalf("the act failed (recovery proof %v): %+v", rec, st)
				}
				if rec {
					if n := v.cards.openCount() - opens; n != 0 {
						t.Fatalf("%d card opens for an act proved by a recovery key", n)
					}
				} else if v.cards.openCount() == opens {
					t.Fatal("the YubiKey's twin opened no card")
				}
				signs[i] = v.signOf(st, gen)
				cardBalanced(t, "the vault's YubiKey", v.card)
			}
			if signs[0] != signs[1] {
				t.Fatalf("the ends differ:\n YubiKey:      %+v\n recovery key: %+v", signs[0], signs[1])
			}
		})
	}
}

// V3: the refusals of a recovery key's proof, before any ceremony: a vault
// that holds no recovery key, and the switch with the same words.
func TestARecoveryKeysProofIsRefusedWithNoRecoveryKey(t *testing.T) {
	cardA, pubA := cardWithKey("123456")
	_, pubB := cardWithKey("123456")
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.eks")
	// Two YubiKeys, the switch off: with it on, the two would share the
	// vault's password and the invariant refuses the vault (FORMAT.md §6.4),
	// so the password's own acts are refused there before any proof.
	writeVault(t, path, "", keystore.HardwareSlot{PublicKey: pubA, Label: "A"}, keystore.HardwareSlot{PublicKey: pubB, Label: "B"})
	h := harnessOver(t, readerWith(cardA), dir, path, "", "")
	h.unlockWithToken()
	b := h.slot("B").RecipientID
	mark := h.mark()
	for what, e := range map[string]*Error{
		"re-key":         h.c.RotateNow("", true),
		"turn off":       h.c.SetEntangled(false, false, "", true),
		"inspect":        h.c.InspectRecords(path, true),
		"rename":         h.c.BeginRename(b, "Spare", true),
		"add a YubiKey":  h.c.BeginEnroll(EnrollOptions{Kind: EnrollToken, WithRecoveryKey: true}),
		"add a recovery": h.c.BeginEnroll(EnrollOptions{Kind: EnrollRecovery, WithRecoveryKey: true}),
	} {
		if !isCode(e, CodeNoRecoverySlot) {
			t.Fatalf("%s: %v, want %s", what, e, CodeNoRecoverySlot)
		}
	}
	h.noCeremonySince(mark, "the refused proofs")
	sw := newHarness(t, nil, nil)
	sw.unlockWithPassword()
	if e := sw.c.BeginSwitchToToken(SwitchOptions{KeepPassword: true, WithRecoveryKey: true}); !isCode(e, CodeParams) {
		t.Fatalf("the switch with the same words: %v", e)
	}
}

// sameActOnCancel is the page's switch for any act: the first ceremony of
// kind that ends cancelled begins again, inside its own failed event, with
// the recovery key's proof.
func (h *harness) sameActOnCancel(kind string, again func() *Error) *switched {
	s := &switched{done: make(chan struct{})}
	h.rec.onEvent(func(name string, p any) {
		st, ok := p.(CeremonyState)
		if !ok || name != EventVaultCeremony || st.Kind != kind || st.Step != StepFailed || st.Error != CodeCancelled {
			return
		}
		if !s.fired.CompareAndSwap(false, true) {
			return
		}
		s.err = again()
		close(s.done)
	})
	return s
}

// V3: a YubiKey's proof cancelled at its touch leaves the touch pending; the
// same act begun at once with a recovery key's proof (the page's switch) is
// never refused as ceremony.in_progress, waits the touch out, and lands —
// for three acts of different shapes.
func TestTheSwitchToARecoveryKeyAfterAPendingTouch(t *testing.T) {
	for _, a := range []proofAct{proofActs[0], proofActs[2], proofActs[5]} {
		t.Run(a.name, func(t *testing.T) {
			v := newProofVault(t, "the vault's own words")
			h := v.h
			v.card.mu.Lock()
			v.card.holdTouch = true
			v.card.mu.Unlock()
			h.rec.reset()
			if e := a.begin(v, false); e != nil {
				t.Fatal(e)
			}
			v.prove(false)
			touch := h.rec.waitCeremony(t, StepTouch, false)
			s := h.sameActOnCancel(touch.Kind, func() *Error { return a.begin(v, true) })
			if e := h.c.CancelUnlock(); e != nil {
				t.Fatal(e)
			}
			select {
			case <-s.done:
			case <-time.After(5 * time.Second):
				t.Fatal("the cancelled act sent no failed event")
			}
			h.rec.onEvent(nil)
			if s.err != nil {
				t.Fatalf("the act begun again with a recovery key was refused: %v", s.err)
			}
			if !h.logged("the touch is pending") {
				t.Fatal("the cancel left no pending touch")
			}
			go v.card.press() // the key answers the pending touch, which nobody owns
			v.prove(true)
			if a.after != nil {
				a.after(v)
			}
			if st := v.endOf(a); st.Step != StepDone {
				t.Fatalf("the act did not land: %+v", st)
			}
			h.c.mu.Lock()
			pending := h.c.pending
			h.c.mu.Unlock()
			if pending != nil {
				t.Fatal("a pending touch was left behind")
			}
			cardBalanced(t, "the vault's YubiKey", v.card)
		})
	}
}

var _ = format.SlotRecovery
