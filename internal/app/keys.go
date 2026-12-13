package app

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// defaultArgon2 is DESIGN §6's baseline: memory is the lever, t clamped
// low, p fixed at 4 and stored with the slot. 512 MiB.
var defaultArgon2 = kdf.Argon2Params{MemKiB: 512 * 1024, Time: 1, Threads: 4}

// Slots lists the ways to unlock, from the cached facts.
func (c *Core) Slots() []SlotView {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]SlotView, 0, len(c.vault.slots))
	for _, s := range c.vault.slots {
		v := slotView(s)
		v.Removable = c.vault.removable[s.RecipientID]
		out = append(out, v)
	}
	return out
}

// EntangledState is the Keys page's row for the vault's password (APP.md
// §13): the header's switch, and whether §6.4 would let it be turned on —
// the same predicate that greys Remove, evaluated with no ceremony and no
// VMK. Both come from the facts cached at lock, since the handle is closed
// while Locked; CanEnable is false there, where no ceremony can start.
func (c *Core) EntangledState() EntangledState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := EntangledState{On: c.vault.entangled, HasHardware: hasHardware(c.vault.slots), HasStandalone: hasStandalone(c.vault.slots)}
	if c.vault.state != StateUnlocked {
		return st
	}
	st.CanEnable = c.vault.canEnable
	if !st.CanEnable {
		st.Reason = CodeInvariant
	}
	// The switch to a YubiKey, for the password's card: its reason only
	// where there is a standalone password to carry it (the command is not
	// drawn elsewhere), the freeze first, as every pre-check orders it.
	if st.HasStandalone {
		switch {
		case c.vault.tampered != nil:
			st.SwitchReason = CodeVaultTampered
		case c.vault.switchReason != "":
			st.SwitchReason = c.vault.switchReason
		default:
			st.CanSwitch = true
		}
	}
	return st
}

// hasHardware and hasStandalone read the cached slots: an active YubiKey,
// an active standalone password (keystore.Slots lists active slots alone).
func hasHardware(slots []keystore.SlotInfo) bool {
	return slices.ContainsFunc(slots, func(s keystore.SlotInfo) bool { return s.Type == format.SlotExternalECDH })
}

func hasStandalone(slots []keystore.SlotInfo) bool {
	return slices.ContainsFunc(slots, func(s keystore.SlotInfo) bool { return s.Type == format.SlotStandalonePassword })
}

// SetEntangled turns the vault's password on or off (APP.md §13): a
// ceremony for the VMK by any way in, then one offline write that draws a
// fresh entangle_salt, re-wraps every active hardware slot from the kept
// K_P and moves the header's switch (FORMAT.md §6, §18.1). Turning it on
// asks for the new password — the page confirms it in two fields under the
// one prompt — and is refused for the invariant before the ceremony starts
// and before a password is typed; turning it off asks for nothing and is
// never refused. No field asks for the old password in either direction,
// though a YubiKey's proof asks the current one with its PIN: whoever
// reaches the VMK can already enrol a way in of their own. rekey re-keys
// the vault in the same commit as turning it on, and backupPath, when not
// empty, is a backup written after both (ruled 2026-10-27); turning the
// password off takes neither, and is refused with params if given either.
// withRecoveryKey proves with a recovery key in either direction
// (recoveryProofRefusalLocked).
func (c *Core) SetEntangled(on, rekey bool, backupPath string, withRecoveryKey bool) *Error {
	if !on && (rekey || backupPath != "") {
		return coded(CodeParams)
	}
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
	c.mu.Lock()
	unlocked, can := c.vault.state == StateUnlocked, c.vault.canEnable
	frozen := c.vault.tampered != nil
	var e *Error
	switch {
	// R25's freeze is read here as well as in beginAs: a pre-check that
	// answered first would hide the reason behind an invariant the user
	// cannot act on (APP.md §13).
	case on && unlocked && frozen:
		e = coded(CodeVaultTampered)
	case on && unlocked && !can:
		e = coded(CodeInvariant)
	default:
		e = c.backupRefusalLocked(backupPath, [16]byte{})
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	rekeys := on && rekey
	return c.beginAs("entangle", actOpts{rekey: rekeys, recoveryProof: withRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		// The key that unlocked is not needed any more: K_P is reached
		// through the VMK, so it is released before any prompt.
		cer.releaseCard()
		if e := backupRefusalOf(unl.Keystore(), backupPath, [16]byte{}); e != nil {
			return e // before the new password is asked
		}
		var e *keystore.Entangle
		if on {
			pw, err := cer.askNew("password", StepPassword)
			if err != nil {
				return err
			}
			e = &keystore.Entangle{Password: pw, Argon2: defaultArgon2}
		}
		commit := func() error { return unl.SetEntangled(on, e) }
		if rekeys {
			commit = func() error { return unl.SetEntangledAndRotate(*e) }
		}
		if err := c.landChange(cer, unl, rekeys, commit); err != nil {
			return err
		}
		c.backUpAfter(cer, unl, backupPath)
		return nil
	})
}

// ChangeEntangledPassword replaces the vault's password (APP.md §13): the
// same one-write shape as SetEntangled, and the old password is never a
// field. Refused before any prompt while the switch is off, so a salt
// redraw cannot happen by the wrong button. Its own act, kind "password",
// with an end of its own; rekey re-keys the vault in the same commit, and
// backupPath, when not empty, is a backup written after both (ruled
// 2026-10-27); withRecoveryKey proves with a recovery key.
func (c *Core) ChangeEntangledPassword(rekey bool, backupPath string, withRecoveryKey bool) *Error {
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
	c.mu.Lock()
	on, unlocked := c.vault.entangled, c.vault.state == StateUnlocked
	frozen := c.vault.tampered != nil
	var e *Error
	switch {
	// The freeze answers before the switch-off refusal, for the same
	// reason as in SetEntangled: the reason must be the one to act on.
	case unlocked && frozen:
		e = coded(CodeVaultTampered)
	case unlocked && !on:
		e = coded(CodeParams)
	default:
		e = c.backupRefusalLocked(backupPath, [16]byte{})
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("password", actOpts{rekey: rekey, recoveryProof: withRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		cer.releaseCard()
		// An entangled vault keeps a recovery key by the invariant (FORMAT
		// §6.4), but another act may turn the switch off and then remove the
		// last recovery key (two unentangled YubiKeys keep the invariant)
		// after the pre-check. The commit would refuse that vault anyway, its
		// switch off, so nothing would land without this check: it spares the
		// new-password prompt of an act that cannot finish, and keeps every
		// act with a backup deciding the rule the same way (the review of the
		// second pass's repair).
		if e := backupRefusalOf(unl.Keystore(), backupPath, [16]byte{}); e != nil {
			return e // before the new password is asked
		}
		pw, err := cer.askNew("password", StepPassword)
		if err != nil {
			return err
		}
		ent := keystore.Entangle{Password: pw, Argon2: defaultArgon2}
		commit := func() error { return unl.ChangeEntangledPassword(ent) }
		if rekey {
			commit = func() error { return unl.ChangeEntangledPasswordAndRotate(ent) }
		}
		if err := c.landChange(cer, unl, rekey, commit); err != nil {
			return err
		}
		c.backUpAfter(cer, unl, backupPath)
		return nil
	})
}

// SwitchOptions is how Switch to a YubiKey… begins (APP.md §13, ruled
// 2026-11-07). Label names the YubiKey, its serial number when empty.
// KeepPassword carries the vault's password over in the same words, typed
// once as the proof; false, a new password is chosen in the second half.
// Rekey re-keys the vault in the same commit, as Turn on… does on its first
// answer. WithRecoveryKey proves with one of the vault's recovery keys
// instead of the password, and only with a new password: the same words are
// what is carried over, so only typing them proves them.
type SwitchOptions struct {
	Label           string
	KeepPassword    bool
	Rekey           bool
	WithRecoveryKey bool
}

// BeginSwitchToToken switches a password vault to a YubiKey (APP.md §13,
// ruled 2026-11-07): the act of kind toToken. The first half proves it is
// the user — the vault's password, or with a new password a recovery key —
// and the second asks the new password first when one is chosen, then runs
// the enrolment's views for the new YubiKey exactly (its swap, the wait out
// of a YubiKey that already unlocks the vault, its PIN alone, the
// management key where needed, the touch). Then ONE commit removes the
// standalone password and adds the YubiKey with the password as the
// vault's, asked after its PIN (keystore.TradePasswordForToken), re-keying
// when asked, through landChange like every slot change, R41's retirement
// after it. There is no backup step (ruled 2026-11-07).
//
// Everything the vault decides is decided before any card work, so nothing
// is written to a YubiKey for a vault that would refuse it: here, from the
// cached facts (keystore.CanTradePassword: vault.slot_not_found for a vault
// with no standalone password, vault.no_recovery_slot, vault.slot_policy
// for a second password; vault.tampered first), and again after the proof
// from the handle itself, with the label and the slot region's room
// (keystore.CanTradePasswordTo). params for a recovery-key proof with the
// same words, or a label the keystore refuses (keystore.CheckLabel: the
// format's limit and the house's 120 characters); token.no_service with no
// smart-card service.
func (c *Core) BeginSwitchToToken(o SwitchOptions) *Error {
	if o.WithRecoveryKey && o.KeepPassword {
		return coded(CodeParams)
	}
	if keystore.CheckLabel(o.Label) != nil {
		return coded(CodeParams)
	}
	if c.deps.Cards == nil {
		return coded(CodeTokenNoService)
	}
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked {
		switch {
		case c.vault.tampered != nil:
			e = coded(CodeVaultTampered)
		case c.vault.switchReason != "":
			e = coded(c.vault.switchReason)
		}
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("toToken", actOpts{rekey: o.Rekey, recoveryProof: o.WithRecoveryKey, keepProof: o.KeepPassword}, func(cer *ceremony, unl *keystore.Unlocked) error {
		return c.switchToToken(cer, unl, o)
	})
}

// switchToToken is the act after its proof: the vault's own verdict from the
// handle, the password to carry, the new YubiKey, the commit.
func (c *Core) switchToToken(cer *ceremony, unl *keystore.Unlocked, o SwitchOptions) error {
	ks := unl.Keystore()
	// The handle's own answer, before the new password and before anything
	// is asked of a card: the cached facts were the page's, and the
	// keystore's are the authority — CanTradePassword's reasons, then every
	// refusal of the final set the records alone decide, the label and the
	// region's room among them, so that no deterministic refusal comes
	// after a key was made on the YubiKey and Argon2id ran (the switch
	// audit of 2026-11-07, finding 3).
	again, err := tokenAdmitted(o.Label, func(label string) error {
		return ks.CanTradePasswordTo(keystore.HardwareSlot{Label: label})
	})
	if err != nil {
		return err
	}
	cer.nameAdmits = again
	var pwRID [16]byte
	for _, s := range ks.Slots() {
		if s.Type == format.SlotStandalonePassword {
			pwRID = s.RecipientID
		}
	}
	cer.releaseCard() // nothing proved with a card; released all the same, as every act does
	if o.KeepPassword {
		if cer.kept == nil {
			// The proof was not the password: BeginSwitchToToken refuses a
			// recovery key with the same words, so this is not reached.
			return coded(CodeParams)
		}
	} else {
		// The second half's first view, before the card: nothing typed can
		// fail after a key is made on the YubiKey. Typed twice on the page,
		// sent once; kept where the proof's would be, so that it is zeroed
		// the same way.
		pw, err := cer.askNew("password", StepPassword)
		if err != nil {
			return err
		}
		cer.kept = []byte(pw)
		if h := keptSeen.Load(); h != nil {
			(*h)(cer.kept)
		}
	}
	pub, serial, err := cer.enrollTokenOrAnother(o.Label, hardwareRecords(ks))
	if err != nil {
		return err
	}
	hs := keystore.HardwareSlot{PublicKey: pub, Label: mustString(o.Label, keyName(serial))}
	cer.set(func(s *CeremonyState) { s.SlotLabel = hs.Label })
	// The keystore takes the password as a string (keystore.Entangle), so
	// the commit makes one more copy of the kept words, which nothing can
	// zero, as nothing zeroes the strings it came from: the mailbox's
	// answer and the credential's (APP.md §2.2). A byte path is not taken:
	// R4's normaliser (kdf.NormalizePassword) takes a string, and a second
	// normaliser over bytes for this act alone would be one more place where
	// the same words could derive two keys, for one copy fewer of several.
	return c.landChange(cer, unl, o.Rekey, func() error {
		return unl.TradePasswordForToken(pwRID, hs, keystore.Entangle{Password: string(cer.kept), Argon2: defaultArgon2}, o.Rekey)
	})
}

// regionTest, nil in every build but a test's, is asked before the
// keystore's verdict in tokenAdmitted: a test stands in front of it a slot
// region near its 128 KiB, which nothing Enfold writes can make — 32
// records of names of at most 120 characters fill about 124 KB of it — and
// only a file written elsewhere carries.
var regionTest func(label string) error

// tokenAdmitted is the vault's verdict on a YubiKey slot named label
// joining it, asked of admits (the keystore's CanAddSlot, CanAddFirstWayIn
// or CanTradePasswordTo) before any card is opened. A label given is
// measured as it is. An empty one becomes the card's serial's name
// (keyName), unknown until the card is read: it is measured at its
// longest, which only admits — every name fits where the longest does —
// and where the longest does not fit, at its shortest ("YubiKey 0"), which
// only refuses: a region with no room for any name is refused here, before
// any card. Between the two the act is admitted and again is returned, the
// verdict to ask once the serial is known, before anything is asked of the
// card (ceremony.nameAdmits): no default name is refused for the room a
// longer one would take, and none is written to a card for a region that
// would refuse it (the switch audit of 2026-11-07, second pass, finding 2).
func tokenAdmitted(label string, admits func(label string) error) (again func(label string) error, err error) {
	if test := regionTest; test != nil {
		real := admits
		admits = func(label string) error {
			if err := test(label); err != nil {
				return err
			}
			return real(label)
		}
	}
	if label != "" {
		return nil, admits(label)
	}
	err = admits(keyName(math.MaxUint32))
	if err == nil || !errors.Is(err, keystore.ErrFull) {
		return nil, err
	}
	if admits(keyName(0)) != nil {
		return nil, err
	}
	return admits, nil
}

// dropKept zeroes the buffer the act kept the password in — the proof's,
// or the new one chosen — and forgets it. Called on every way out of an act
// (beginAs). The guarantee is that buffer's alone: the strings the password
// arrived and travels as (the mailbox's answer, the credential, the
// commit's keystore.Entangle) cannot be zeroed in Go, today as for every
// password the core handles (APP.md §2.2, the switch audit's finding 5).
func (cer *ceremony) dropKept() {
	kdf.Zero(cer.kept)
	cer.kept = nil
}

// anotherHelps is the second half's refusals of the YubiKey inserted that
// another YubiKey could pass: its PIN blocked, no free slot for a key (either
// firmware's words, Amendment A of FORMAT Revision 3), a key it cannot use,
// a key that does not prove itself, a key it cannot make (FORMAT Revision
// 3, the owner's ruling 4). Switch to a YubiKey… offers Use another YubiKey
// at them, the proof kept (enrollTokenOrAnother).
func anotherHelps(code Code) bool {
	switch code {
	case CodeTokenPINBlocked, CodeTokenFull, CodeTokenFullFixed, CodeTokenNotUsable, CodeTokenProof, CodeTokenCannotMake:
		return true
	}
	return false
}

// enrollTokenOrAnother is enrollToken for the switch to a YubiKey, with no
// YubiKey of the proof to take out (the proof was typed): where the YubiKey
// inserted is refused in a way another YubiKey could pass (anotherHelps),
// the act stands at that refusal — its step and code, as the enrolment
// parks there — with the prompt of kind another, answered through
// SubmitSecret with an empty value as kept and confirm are, beside Cancel.
// Answered, the refused YubiKey is waited out of the reader (the swap, its
// serial's name in RemoveLabel) and the next one inserted is enrolled, the
// proof and the password kept for the act's life (ruled 2026-11-07). A key
// generated on a card that comes back is reused (keyToEnroll).
func (cer *ceremony) enrollTokenOrAnother(label string, vault []keystore.SlotInfo) ([]byte, uint32, error) {
	for {
		pub, serial, err := cer.enrollToken(nil, label, vault)
		var pk *parkAt
		if err == nil || !errors.As(err, &pk) || !anotherHelps(pk.code) {
			return pub, serial, err
		}
		cer.c.log("ceremony %s: the YubiKey inserted was refused (%s); another may be used", cer.kind, pk.code)
		if _, err := cer.askNote("another", pk.step, PINStatus{}, pk.code); err != nil {
			return nil, 0, err
		}
		if err := cer.waitForOtherCard(serial); err != nil {
			return nil, 0, err
		}
	}
}

// waitForOtherCard waits for the YubiKey with this serial, refused for the
// switch, to leave: no reader, two, or the one card present another serial.
// The swap's step names it in RemoveLabel, with no note. The probe never
// parks and reads only the serial (no PIN, no touch): a busy card or a key
// on its way out is a poll that told nothing, and a device that cannot be
// opened ends the wait for the enrolment to meet it. It runs under the
// prompt deadline, as the swap of the enrolment does.
func (cer *ceremony) waitForOtherCard(serial uint32) error {
	cer.set(func(s *CeremonyState) {
		s.Step, s.RemoveLabel, s.InsertLabel, s.Error = StepSwapKey, keyName(serial), "the key to enroll", ""
	})
	deadline := cer.c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("wait_deadline") })
	defer deadline.Stop()
	poll := &readerPoller{cer: cer}
	for {
		names, err := poll.names()
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return nil
		}
		card, err := cer.probeCard(names[0])
		switch {
		case err == nil:
			same := card.Serial() == serial
			cer.closeUnverified(card)
			if !same {
				return nil
			}
		case errors.Is(err, ErrTokenBusy), keyGone(err):
		default:
			cer.c.log("ceremony %s: open %q while waiting for the refused YubiKey to leave: %v; the enrolment meets it", cer.kind, names[0], err)
			return nil
		}
		if err := cer.wait(readerPoll); err != nil {
			return err
		}
	}
}

// EnrollKind is which kind of slot an enrollment adds.
type EnrollKind string

const (
	EnrollToken    EnrollKind = "token"
	EnrollPassword EnrollKind = "password"
	EnrollRecovery EnrollKind = "recovery"
)

// EnrollOptions describes the slot to add. Entangle is the vault's switch
// and belongs to the moments a vault's entanglement is chosen rather than
// inherited — a create, an import's adopted backup, FinishSetup — never to
// BeginEnroll, where an enrolled key takes the vault's setting (APP.md §13).
// WithRecoveryKey is the user's word at BeginEnroll that no YubiKey of the
// vault is at hand: the proof is then a recovery key (ruled 2026-10-27),
// for a YubiKey or a recovery key added to a vault that has a YubiKey and a
// recovery key, and never otherwise.
type EnrollOptions struct {
	Kind            EnrollKind
	Label           string
	Entangle        bool
	WithRecoveryKey bool
}

// recipientSet is the ids a handle's slots hold right now, so that the slot
// a mutation added can be told from the ones that were there.
func recipientSet(slots []keystore.SlotInfo) map[[16]byte]bool {
	m := make(map[[16]byte]bool, len(slots))
	for _, s := range slots {
		m[s.RecipientID] = true
	}
	return m
}

// newRecoveryID is the ID (FORMAT.md §18.4) of the recovery slot in slots
// that before did not hold.
func newRecoveryID(slots []keystore.SlotInfo, before map[[16]byte]bool) string {
	for _, s := range slots {
		if !before[s.RecipientID] && s.Type == format.SlotRecovery {
			return recoveryID(s.RecipientID)
		}
	}
	return ""
}

// actOpts is how an act begins: whether it may run on a tampered vault (the
// reveal), whether it re-keys in the same commit as its change, the YubiKey a
// re-keying removal does not ask for, and whether the proof is a recovery key
// by the user's word (ruled 2026-10-27; for every act on the Vault page,
// ruled 2026-11-29).
type actOpts struct {
	allowTampered bool
	rekey         bool
	without       [16]byte
	recoveryProof bool
	// only: the one YubiKey that may prove the act, every other slot left
	// out of the proof (a YubiKey renamed to its default, whose serial is
	// read from the card that proved: BeginRename). Zero for every other act.
	only [16]byte
	// keepProof: the act keeps the password its proof was typed with
	// (ceremony.kept): the switch to a YubiKey with the same words alone.
	keepProof bool
	// reads: the act writes nothing into the vault file and saves no
	// backup (the reveal), so the barrier does not hold it. The merge's
	// inspection writes nothing either but is the first half of a held act,
	// and does not set it.
	reads bool
	// protectorOnly: the proof is a YubiKey's or a standalone password's and
	// never a recovery key's, decided by acquireUnlocked from the slots it
	// acquires with, not from a pre-check that released the mutex before the
	// act began (the reveal: DESIGN §5; the rename audit of 2026-11-29, H1).
	protectorOnly bool
}

// beginWithVMK runs fn with an Unlocked recovered through a protector, for an
// act that only reads: the reveal of APP.md §3 Keys, the one allowTampered
// admits. Never a recovery key's proof: a showing is a protector's (DESIGN
// §5; RevealRecoveryKey).
func (c *Core) beginWithVMK(kind string, allowTampered bool, fn func(cer *ceremony, unl *keystore.Unlocked) error) *Error {
	return c.beginAs(kind, actOpts{allowTampered: allowTampered, reads: true, protectorOnly: true}, fn)
}

// beginHook, set by a test, runs at the top of beginAs, before its mutex:
// every act's pre-check has released the mutex by then, so the test lands
// another act or an unlock in exactly the window between the two that the
// rename audit of 2026-11-29 named (H1, H2). nil outside tests.
var beginHook atomic.Pointer[func(kind string)]

// beginAs runs fn with an Unlocked recovered through a protector. It holds
// the handle like a slot change whether or not fn writes the file:
// keystore.Unlock is not a read of the shared handle, so a registry write
// waits for it and it waits for one. Under the one hold of the state mutex
// that creates the ceremony it refuses a Delete that holds its claim on a
// record, so that no change and failed retirement land between that delete's
// removal of the file and its forgetting of the record, and, unless the act
// only reads, it meets the barrier (actBarrierLocked): no ceremony that
// writes the file or a backup begins over an owed retirement, and none
// begins between a barrier and its write.
func (c *Core) beginAs(kind string, o actOpts, fn func(cer *ceremony, unl *keystore.Unlocked) error) *Error {
	if h := beginHook.Load(); h != nil {
		(*h)(kind)
	}
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked {
		c.mu.Unlock()
		return coded(CodeNeedsUnlock)
	}
	if !o.allowTampered && v.tampered != nil {
		c.mu.Unlock()
		return coded(CodeVaultTampered)
	}
	if c.cer != nil {
		c.mu.Unlock()
		return coded(CodeCeremonyRunning)
	}
	// An operation about to write the registry would race the ceremony's
	// own use of the one handle: it goes first.
	for _, o := range c.ops {
		if !o.finished && writesRegistry(o.kind) {
			c.mu.Unlock()
			return coded(CodeOpRunning)
		}
	}
	if len(c.deleting) > 0 {
		c.mu.Unlock()
		return coded(CodeOpRunning)
	}
	if !o.reads {
		if e := c.actBarrierLocked(); e != nil {
			c.mu.Unlock()
			if e.Code == CodeIndeterminate || e.Code == CodeConflict {
				c.emitState() // the barrier entered Broken
			}
			return e
		}
	}
	cer := c.newCeremonyLocked(kind)
	cer.mutation = true
	cer.state.Rekey = o.rekey
	cer.without, cer.recoveryProof, cer.only = o.without, o.recoveryProof, o.only
	cer.keepProof, cer.state.KeepPassword = o.keepProof, o.keepProof
	cer.protectorOnly = o.protectorOnly
	if o.without != ([16]byte{}) {
		cer.state.Without = hexID(o.without)
	}
	for _, s := range v.slots {
		if o.only != ([16]byte{}) && s.RecipientID == o.only {
			cer.state.InsertLabel = s.Label // the one YubiKey the proof waits for
		}
	}
	c.mu.Unlock()
	c.emitState()
	go cer.run(func(ctx context.Context) error {
		// A password the proof kept is zeroed however the act ends: after
		// fn, after a lock that landed before it, after a proof that failed.
		defer cer.dropKept()
		unl, card, err := cer.acquireUnlocked()
		if err != nil {
			return err
		}
		c.mu.Lock()
		cer.card = card
		c.mu.Unlock()
		defer cer.releaseCard()
		defer unl.Close()
		if err := cer.check(); err != nil {
			return err // a lock landed while the VMK was being recovered
		}
		return fn(cer, unl)
	})
	return nil
}

// writesRegistry: the operation kinds that end with a registry receipt.
func writesRegistry(kind string) bool {
	switch kind {
	case "save", "verify", "compact", "rotate":
		return true
	}
	return false
}

// acquireUnlocked runs the unlock flow against the open handle and keeps
// the Unlocked (the VMK) for the caller. The method is the one that
// opened the vault's kind of slot: a token when a usable one is enrolled,
// else a password; the recovery key when the vault has nothing else — an
// adopted backup being set up, a vault whose one token is stale, or one
// whose only YubiKey is the one a re-keying removal takes away (without,
// which never counts as a YubiKey to prove with) — and when the user has
// said no YubiKey of the vault is at hand (recoveryProof, ruled
// 2026-10-27). The token flow is still handed every slot: the YubiKey being
// removed, inserted anyway, proves as it does today, rather than parking the
// ceremony on a "no slot matches" that would read as if it were not the
// vault's.
func (cer *ceremony) acquireUnlocked() (*keystore.Unlocked, Card, error) {
	c := cer.c
	c.mu.Lock()
	ks := c.vault.ks
	slots := c.vault.slots
	if cer.only != ([16]byte{}) {
		// The one YubiKey that may prove (actOpts.only): the token flow is
		// handed its slot alone, so that another YubiKey is No match and a
		// pending touch of another is waited out, never adopted.
		slots = slices.DeleteFunc(slices.Clone(slots), func(s keystore.SlotInfo) bool {
			return s.RecipientID != cer.only || s.PublicKey == nil
		})
	}
	entangled := c.vault.entangled
	var hasToken, hasPassword bool
	for _, s := range slots {
		if s.PublicKey != nil && (cer.without == [16]byte{} || s.RecipientID != cer.without) {
			hasToken = true
		}
		if s.Type == format.SlotStandalonePassword {
			hasPassword = true
		}
	}
	c.mu.Unlock()
	if ks == nil {
		return nil, nil, coded(CodeNeedsUnlock)
	}
	if cer.only != ([16]byte{}) && (!hasToken || c.deps.Cards == nil) {
		// Only that YubiKey proves: never a recovery key or a password in
		// its place. BeginRename refused both cases from the same facts.
		return nil, nil, coded(CodeSlotNotFound)
	}
	if cer.protectorOnly {
		// A protector's act (the reveal) is never proved by a recovery key:
		// not by the user's word, and not by the fallback below when the
		// last YubiKey or password went after the act's pre-check, which
		// released the mutex before the act began (the rename audit of
		// 2026-11-29, H1). Refused as the pre-check refuses, before any
		// prompt.
		switch {
		case cer.recoveryProof:
			return nil, nil, coded(CodeParams)
		case !hasToken && !hasPassword:
			return nil, nil, coded(CodeSetupNeeded)
		}
	}
	if cer.recoveryProof || (!hasToken && !hasPassword) {
		// A pending touch of a cancelled slot change is inside
		// keystore.Unlock on this very handle: it ends first (§2.2). The
		// token flow adopts it instead (tokenCredential).
		if err := cer.settlePending(); err != nil {
			return nil, nil, err
		}
		cred, _, _, err := cer.credential(MethodRecovery, nil, false)
		if err != nil {
			return nil, nil, err
		}
		unl, err := cer.unlockFile(ks, cred, nil)
		if err != nil {
			return nil, nil, err
		}
		return unl, nil, nil
	}
	if hasToken && c.deps.Cards != nil {
		// The way in, recorded before the first prompt: on an entangled
		// vault this branch asks for the vault's password too — after the
		// PIN (§2.2) — so nothing else distinguishes it from a
		// standalone-password way in (§5.1).
		cer.setMethod(MethodToken)
		for {
			h, card, slot, err := cer.tokenCredential(slots, entangled)
			if err != nil {
				return nil, nil, err
			}
			c.mu.Lock()
			cer.unlockPub, cer.unlockLabel = slot.PublicKey, slot.Label
			c.mu.Unlock()
			if cer.adopted() == nil {
				// An adopted attempt is at its touch already (unlockFile).
				cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
			}
			// From here the card is the agreement's answer, not the one
			// opened: nil once the attempt gave it back for a wrong
			// password's retry, so that it is neither closed twice nor
			// shown a release step again (attempt.card).
			unl, card, err := cer.agree(ks, false, h)
			if err == nil {
				return unl, card, nil
			}
			if errors.Is(err, errDisowned) {
				return nil, nil, err // the pending touch holds the card now
			}
			if keyGone(err) {
				// Pulled during the PIN or the touch: back to waiting. The
				// plain close is deliberate: the pull took the verified
				// state with it, so there is no reset to report.
				cer.closeGone(card)
				if err := cer.away(err); err != nil {
					return nil, nil, err
				}
				continue
			}
			cer.closeCard(card) // released before any park
			return nil, nil, err
		}
	}
	cer.setMethod(MethodPassword)
	pw, err := cer.ask("password", StepPassword, PINStatus{})
	if err != nil {
		return nil, nil, err
	}
	cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
	if err := cer.settlePending(); err != nil { // the handle a pending touch is inside
		return nil, nil, err
	}
	unl, cred, err := cer.unlockWithCred(ks, keystore.PasswordCredential{Password: pw})
	if err != nil {
		return nil, nil, err
	}
	if pc, ok := cred.(keystore.PasswordCredential); ok && cer.keepProof {
		// The words the standalone slot opened with, kept for the switch to a
		// YubiKey with the same words (ruled 2026-11-07): proved right by the
		// slot itself, so nothing is typed twice. Every other act keeps
		// nothing of the proof.
		cer.kept = []byte(pc.Password)
		if h := keptSeen.Load(); h != nil {
			(*h)(cer.kept)
		}
	}
	return unl, nil, nil
}

// keptSeen, set by a test, is shown the buffer a proof's password is kept
// in, so that the test can see it zeroed when the act ends. nil outside
// tests; an atomic pointer, as handoverHook is, so that a test that sets it
// races no other.
var keptSeen atomic.Pointer[func(kept []byte)]

// afterMutation refreshes the cached facts and tells the frontend.
func (c *Core) afterMutation() {
	c.mu.Lock()
	if c.vault.ks != nil {
		c.cacheFactsLocked(c.vault.ks)
	}
	c.dropPendingLocked() // a slot change: whatever was pending is not adopted
	c.mu.Unlock()
	c.emitState()
}

// BeginEnroll adds a slot after a ceremony for the VMK; for a token, the
// token flow follows (APP.md §3, Keys). With WithRecoveryKey the proof is a
// recovery key: refused for a password, which never joins a vault that has
// a YubiKey and so never waits for one; on a vault without a YubiKey, which
// never waits for one either; and on a vault without a recovery key. The
// commit lands through landChange, so that the enrolment, like every act
// that writes the slot region, leaves the file retired.
func (c *Core) BeginEnroll(o EnrollOptions) *Error {
	// An empty label is the kind's default: a YubiKey's serial's name, a
	// password's "Password", a recovery key's defaultRecoveryLabel (ruled
	// 2026-11-29: the key's ID is what tells two recovery keys apart).
	if keystore.CheckLabel(o.Label) != nil {
		return coded(CodeParams) // the format's limit and the house's 120 characters, before any ceremony
	}
	switch o.Kind {
	case EnrollToken:
		if c.deps.Cards == nil {
			return coded(CodeTokenNoService)
		}
	case EnrollPassword, EnrollRecovery:
	default:
		return coded(CodeParams)
	}
	if o.Kind == EnrollToken {
		// A YubiKey never joins beside a standalone password (FORMAT §6.4):
		// refused here, from the cached facts, before the proof and before
		// anything is written to a card, which the keystore's ErrPolicy at
		// AddSlot would otherwise refuse only after a key was generated on it
		// (ruled 2026-11-07). The way there is Switch to a YubiKey… on the
		// password's card (BeginSwitchToToken). The tampered reason first.
		c.mu.Lock()
		var e *Error
		if c.vault.state == StateUnlocked {
			switch {
			case c.vault.tampered != nil:
				e = coded(CodeVaultTampered)
			case hasStandalone(c.vault.slots):
				e = coded(CodeSlotPolicy)
			}
		}
		c.mu.Unlock()
		if e != nil {
			return e
		}
	}
	if o.WithRecoveryKey {
		if o.Kind == EnrollPassword {
			return coded(CodeParams)
		}
		c.mu.Lock()
		var e *Error
		if c.vault.state == StateUnlocked {
			var hardware, recovery bool
			for _, s := range c.vault.slots {
				hardware = hardware || s.PublicKey != nil
				recovery = recovery || s.Type == format.SlotRecovery
			}
			switch {
			case c.vault.tampered != nil:
				e = coded(CodeVaultTampered)
			case !hardware:
				e = coded(CodeParams)
			case !recovery:
				e = coded(CodeNoRecoverySlot)
			}
		}
		c.mu.Unlock()
		if e != nil {
			return e
		}
	}
	return c.beginAs("enroll", actOpts{recoveryProof: o.WithRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		if cer.recoveryProof && !hasHardware(unl.Keystore().Slots()) {
			// The pre-check's rule, decided again from the handle before
			// anything is asked, shown or written: it is skipped while the
			// vault is not yet Unlocked, and the last YubiKey may have gone
			// between it and beginAs (the sweep of the rename audit of
			// 2026-11-29). A recovery key's proof by the user's word is for a
			// vault whose proof would be a YubiKey's.
			return coded(CodeParams)
		}
		var spec keystore.SlotSpec
		switch o.Kind {
		case EnrollPassword:
			// The key that unlocked is not needed any more: released before
			// the prompt, so that a key pulled meanwhile is no event.
			cer.releaseCard()
			pw, err := cer.askNew("password", StepPassword)
			if err != nil {
				return err
			}
			spec = keystore.PasswordSlot{Password: pw, Argon2: defaultArgon2, Label: mustString(o.Label, "Password")}
		case EnrollRecovery:
			rk, err := kdf.NewRecoveryKey()
			if err != nil {
				return err
			}
			label := mustString(o.Label, defaultRecoveryLabel)
			spec = keystore.RecoverySlot{Key: rk, Label: label}
			before := recipientSet(unl.Keystore().Slots())
			if err := c.landChange(cer, unl, false, func() error { return unl.AddSlot(spec) }); err != nil {
				return err
			}
			// Shown over the one-time channel with its ID, and kept once
			// more in the vault (FORMAT R38, §18.4).
			id := newRecoveryID(unl.Keystore().Slots(), before)
			url, err := cer.mint(rk.Digits(), label, id)
			if err != nil {
				// The key is the vault's: a lock that latched the ceremony
				// after the commit dropped what it would show, and the key
				// is shown again from the Vault page through a protector
				// (FORMAT R38). The act is done, as a create's is.
				c.log("ceremony %s: added; a lock landed before the key was shown", cer.kind)
				return nil
			}
			cer.set(func(s *CeremonyState) { s.Step, s.SlotLabel, s.RecoveryID = StepRecovery, url, id })
			return nil
		case EnrollToken:
			// The key that unlocked is released first — a verified card is
			// not held across a prompt. An enrolled key inherits the vault's
			// switch and is wrapped from the kept K_P, so no password is
			// asked here (APP.md §13).
			// The vault's YubiKeys go with it, so that one the keystore
			// would refuse to enrol again is told on insertion and asked
			// nothing (ruled 2026-11-06, APP.md §3 Keys): every hardware
			// record, a retired one too, since AddSlot's duplicate rule
			// counts them all.
			// The handle the proof opened is asked before any card work: the
			// cached facts that let the act begin may be stale — another act
			// may have added a password between the check above and this
			// ceremony — and nothing is written to a YubiKey for a vault
			// that would refuse it (the switch audit of 2026-11-07, findings
			// 1 and 3): vault.slot_policy, vault.slots_full, params.
			again, err := tokenAdmitted(o.Label, func(label string) error {
				return unl.Keystore().CanAddSlot(keystore.HardwareSlot{Label: label})
			})
			if err != nil {
				return err
			}
			cer.nameAdmits = again
			unlockPub := cer.releaseUnlocking()
			hs := keystore.HardwareSlot{Label: o.Label}
			pub, serial, err := cer.enrollToken(unlockPub, o.Label, hardwareRecords(unl.Keystore()))
			if err != nil {
				return err
			}
			hs.PublicKey, hs.Label = pub, mustString(o.Label, keyName(serial))
			spec = hs
		}
		return c.landChange(cer, unl, false, func() error { return unl.AddSlot(spec) })
	})
}

// releaseUnlocking releases the card that unlocked, when the ceremony
// still holds one, and returns the public key it unlocked with (nil when
// the proof was not a YubiKey's): the key enrollToken waits to see leave
// the reader. The card is held exclusively — opening the reader again
// while it is would only report it busy — and a verified card must not
// stay held into a prompt, where the user may pull it and the close would
// then report a reset that never happened. The key is the proof's even
// when the card is no longer held: a wrong vault's password had the
// attempt give it back before the password was asked alone
// (attempt.releaseCardForRetry), and the YubiKey that proved may still be
// in the reader, to be named as the one to take out. unlockPub names the
// slot a YubiKey's proof was matched to: it is set before the agreement
// (acquireUnlocked, adoptPending), overwritten by another YubiKey's try,
// and read here only once an agreement has succeeded — a proof that failed
// never reaches the enrolment — so that what it names is the YubiKey that
// proved. A proof by a typed secret runs in a fresh ceremony and leaves it
// nil.
func (cer *ceremony) releaseUnlocking() []byte {
	cer.c.mu.Lock()
	pub := cer.unlockPub
	cer.c.mu.Unlock()
	cer.releaseCard()
	return pub
}

// hardwareRecords is the keystore's HardwareRecords: the YubiKeys an
// enrolment excludes. It is a variable so that a test can hand the core a
// retired record, which the reader accepts and nothing in Enfold writes:
// only the keystore's own tests can craft one in a file, since the
// registry authenticates the slot region (FORMAT R25), and they pin that
// HardwareRecords lists it and AddSlot refuses it.
var hardwareRecords = (*keystore.Keystore).HardwareRecords

// enrollToken is the token half of an enrollment, after
// releaseUnlocking: wait for the key that unlocked (unlockPub, when one
// did) to be out of the reader and the key to enroll inserted, then take
// the key keyToEnroll chooses: the one this unlock made on that card, an
// adoptable key in 9d or 82 to 95, or one made in the first empty slot
// (FORMAT Revision 3). Waiting for
// the unlocking key to leave is what keeps it from being re-opened and
// enrolled twice by accident. It is also the token half of a first way
// in (firstWayIn): a vault's creation, with no file yet and so no vault
// passed, and an adopted backup's, at an import or FinishSetup.
//
// vault is the file's hardware records (hardwareRecords): its YubiKeys,
// and a retired record's too, since the keystore's duplicate rule refuses
// those as well. A card that holds the public key of any of them, in any
// slot, usable or not, already unlocks the vault as far as the keystore
// is concerned: it is refused on insertion, as a wait, before anything is
// asked of it (ruled 2026-11-06, APP.md §3 Keys). The state is the swap's,
// StepSwapKey, with RemoveLabel naming the unlock method it already is
// and Error carrying vault.duplicate_slot as a note, the way the waits
// carry token.no_card: the page tells it from the proving YubiKey's swap,
// which carries no note, and it is never a failure. The wait ends by
// itself when the card leaves and goes on with the next one inserted. It
// runs under the second half's one deadline, so that however often it
// comes it never lengthens that half. The keystore's ErrDuplicate stays
// the backstop.
func (cer *ceremony) enrollToken(unlockPub []byte, label string, vault []keystore.SlotInfo) ([]byte, uint32, error) {
	cer.c.mu.Lock()
	remove := cer.unlockLabel
	cer.c.mu.Unlock()
	if unlockPub == nil {
		remove = ""
	}
	cer.set(func(s *CeremonyState) {
		s.Step, s.RemoveLabel, s.InsertLabel = StepSwapKey, remove, "the key to enroll"
	})
	if unlockPub != nil {
		if err := cer.waitForOtherKey(unlockPub); err != nil {
			return nil, 0, err
		}
		cer.set(func(s *CeremonyState) { s.Step, s.RemoveLabel = StepSwapKey, "" })
	}
	deadline := cer.c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("wait_deadline") })
	defer deadline.Stop()
	delay := readerPoll
	for {
		pub, serial, err := cer.enrollOnce(label, vault)
		var already *enrolledAlready
		if errors.As(err, &already) {
			if err := cer.waitOutEnrolled(already.slot, vault); err != nil {
				return nil, 0, err
			}
			delay = readerPoll
			continue
		}
		if err == nil || !keyGone(err) {
			return pub, serial, err
		}
		// Pulled during the PIN, the management key or the proof: waited
		// for again.
		if err := cer.awayAndWait(err, delay); err != nil {
			return nil, 0, err
		}
		delay = min(delay*2, awayRetryMax)
	}
}

// keyName is a token's label when the user gave none: its serial number,
// which tells one YubiKey from another.
func keyName(serial uint32) string { return fmt.Sprintf("YubiKey %d", serial) }

// defaultRecoveryLabel is a recovery key's label when the user gave none:
// the vault's first, made at its creation, and every one added or renamed
// with an empty name (ruled 2026-11-29). Two recovery keys may share it,
// since the key's ID (FORMAT.md §18.4), not its name, tells them apart.
const defaultRecoveryLabel = "Recovery key"

// enrolledAlready is enrollOnce's answer for a card that already unlocks
// the vault as slot: enrollToken turns it into a wait, never a
// failure, so it never leaves the token half.
type enrolledAlready struct{ slot keystore.SlotInfo }

func (e *enrolledAlready) Error() string {
	return fmt.Sprintf("the YubiKey already unlocks the vault as %q", e.slot.Label)
}

// enrollOnce is one attempt at the key to enrol: wait for it, open it,
// see that it is not already one of the vault's, reuse or generate, and
// have it prove itself. The serial comes back with the key, to name it.
func (cer *ceremony) enrollOnce(label string, vault []keystore.SlotInfo) ([]byte, uint32, error) {
	reader, err := cer.waitForOneReader()
	if err != nil {
		return nil, 0, err
	}
	card, err := cer.openCard(reader)
	if err != nil {
		return nil, 0, err
	}
	// The card that would be enrolled is read first (Keys: no PIN, no
	// touch) and held from here to the enrolment, so no swap slips between
	// the check and the work: a card swapped meanwhile comes back through
	// the gone-key wait and is checked again. Nothing has asked it for its
	// PIN, so it closes unverified (ruled 2026-11-06).
	if len(vault) > 0 {
		slot, _, _, ok, err := cer.matchSlot(card, vault)
		switch {
		case keyGone(err):
			cer.unhold(card)
			card.Close()
			return nil, 0, err
		case err != nil:
			cer.c.log("ceremony %s: reading the keys: %v", cer.kind, err)
			cer.closeUnverified(card)
			return nil, 0, err
		case ok:
			cer.c.log("ceremony %s: the YubiKey inserted already unlocks the vault as %q; nothing asked of it", cer.kind, slot.Label)
			cer.closeUnverified(card)
			return nil, 0, &enrolledAlready{slot: slot}
		}
	}
	serial := card.Serial()
	if cer.nameAdmits != nil {
		// The default name's room, which the preflight could not decide
		// without the serial (tokenAdmitted), is decided now, before the
		// PIN and before any key is made: the card closes unverified, as
		// nothing was asked of it.
		if err := cer.nameAdmits(mustString(label, keyName(serial))); err != nil {
			cer.c.log("ceremony %s: the vault has no room for %q: %v", cer.kind, keyName(serial), err)
			cer.closeUnverified(card)
			return nil, 0, err
		}
	}
	pub, err := cer.enrollOn(card, mustString(label, keyName(serial)))
	if errors.Is(err, errDisowned) {
		return nil, 0, err // the pending touch holds the card now
	}
	if keyGone(err) {
		// The key is not there to reset: a close that reported it would
		// warn of a verified state the pull took with it.
		cer.unhold(card)
		card.Close()
		return nil, 0, err
	}
	cer.closeCard(card)
	return pub, serial, err
}

// enrollOn is enrollOnce's work on the open card: the key this unlock made
// on it, else the first adoptable key in 9d or 82 to 95, else one generated
// in the first empty slot (keyToEnroll) — and then the key
// proves itself, whichever it was (proveKey): enrolling a key is a
// ceremony the user performs, never something a key in the reader
// undergoes by itself.
func (cer *ceremony) enrollOn(card Card, label string) ([]byte, error) {
	cer.set(func(s *CeremonyState) { s.SlotLabel = label }) // the chip names this key, not the one that unlocked
	pub, err := cer.keyToEnroll(card)
	if err != nil {
		return nil, err
	}
	// A cancel or a lock that came during the GENERATE ends the act here,
	// before the proof asks the card for its agreement: nothing more is
	// asked of the card, so it never blinks for a touch nobody will give
	// (ruled 2026-12-10, the security review of the GENERATE's commit
	// point). The key made stays remembered by a cancel, or forgotten by
	// the lock, exactly as generateIn left it; enrollOnce closes the card,
	// once. A cancel that lands after this check lands during the proof,
	// whose attempt ends it as the pending touch, as before.
	if err := cer.check(); err != nil {
		cer.c.log("ceremony %s: cancelled after the key was found or made: nothing more is asked of the YubiKey", cer.kind)
		return nil, err
	}
	if err := cer.proveKey(card, pub, label); err != nil {
		return nil, err
	}
	return pub, nil
}

// proveKey has the key prove itself before the vault depends on it (APP.md
// §3 Keys): its PIN and its touch, and an agreement checked against its
// public key — so a key that does not work is never enrolled, and a key
// is never enrolled without the hand that holds it.
//
// The curve is P-384, the hardware slot's one (FORMAT R42): the YubiKey
// must answer with the 48-byte X coordinate of the agreement, and an answer
// of any other length is a key that did not prove itself (token.proof),
// never "firmware too old" (FORMAT Revision 3).
func (cer *ceremony) proveKey(card Card, pub []byte, label string) error {
	peer, err := ecdh.P384().NewPublicKey(pub)
	if err != nil {
		return fmt.Errorf("%w: the key's public key: %v", ErrTokenUnsupported, err)
	}
	eph, err := ecdh.P384().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	want, err := eph.ECDH(peer)
	if err != nil {
		return err
	}
	p := &ceremonyPrompter{cer: cer, label: label}
	tok, err := card.Token(pub, p)
	if err != nil {
		kdf.Zero(want)
		if errors.Is(err, ErrTokenNotUsable) {
			return &parkAt{StepFailed, CodeTokenNotUsable}
		}
		return err
	}
	// The proof runs as an attempt, like an unlock's agreement (APP.md
	// §2.2): a cancel ends the ceremony at once and the call goes on as
	// the pending touch. Its purpose is its own ephemeral key, so nothing
	// ever adopts it; the attempt owns the expected point and zeroes it.
	epk := eph.PublicKey().Bytes()
	a := &attempt{slot: keystore.SlotInfo{Label: label}, card: card, hc: keystore.HardwareCredential{Token: tok}, prompter: p}
	a.op = func() (*keystore.Unlocked, error) {
		got, err := tok.ECDH(epk)
		if err != nil {
			return nil, err
		}
		same := subtle.ConstantTimeCompare(got, want) == 1
		kdf.Zero(got)
		if !same {
			return nil, errProof
		}
		return nil, nil
	}
	a.cleanup = func() { kdf.Zero(want) }
	cer.startAttempt(a)
	// The proof's attempt carries no password, so it never gives the card
	// back early: the card it answers is enrollOnce's own, which closes it.
	_, _, err = a.await(cer)
	switch {
	case err == nil:
		kdf.Zero(want)
		cer.c.log("ceremony %s: the key proved itself", cer.kind)
		return nil
	case errors.Is(err, errDisowned):
		return err // want is the attempt's to zero
	case errors.Is(err, errProof):
		kdf.Zero(want)
		cer.c.log("ceremony %s: the key's agreement does not match its public key", cer.kind)
		return &parkAt{StepFailed, CodeTokenProof}
	case errors.Is(err, ErrTokenBadAnswer):
		kdf.Zero(want)
		cer.c.log("ceremony %s: the key's agreement is not 48 bytes", cer.kind)
		return &parkAt{StepFailed, CodeTokenProof}
	}
	kdf.Zero(want)
	switch {
	case errors.Is(err, ErrTokenPINBlocked):
		return &parkAt{StepBlocked, CodeTokenPINBlocked}
	case errors.Is(err, ErrTokenTooMany):
		return &parkAt{StepFailed, CodeTokenTooMany}
	}
	return err
}

// keyToEnroll is the key the card will be enrolled with (APP.md §3 Keys,
// FORMAT Revision 3, ruled 2026-12-07): the slot this unlock already wrote
// to on this card (3a), else the first adoptable key in 9d, then 82 to 95
// (3b, the owner's ruling 3 a), else a key made in the first empty slot
// (3c). The card that already unlocks the vault never reaches here
// (enrollOnce, matchSlot). Nothing is written to the card except by the one
// Generate of 3c, into an empty slot, never with Overwrite.
func (cer *ceremony) keyToEnroll(card Card) ([]byte, error) {
	// Step 1: WillGenerate speaks of one card; it is set again below only
	// when this card is about to be given a key, and never outlives this
	// call, so that no later PIN of the act carries the made-key line.
	cer.noteWillGenerate(false)
	defer cer.noteWillGenerate(false)
	// factoryKey speaks of the key this call returns, and so of the one
	// card the act enrols if it ends well (the owner's ruling 5 a).
	cer.c.mu.Lock()
	cer.factoryKey = false
	cer.c.mu.Unlock()
	keys, err := card.Keys()
	if err != nil {
		cer.c.log("ceremony %s: reading the keys: %v", cer.kind, err)
		return nil, err
	}
	cer.c.log("ceremony %s: token holds %s", cer.kind, describeKeys(keys))
	serial := card.Serial()

	// 3a: the slot this unlock wrote to on this card and did not enrol
	// comes first: an act begun again, or the same YubiKey back after
	// another was tried or after it was pulled during GENERATE, spends no
	// second slot on a second key (ruled 2026-11-07; by serial and slot,
	// and written before GENERATE, since FORMAT Revision 3). The rule is
	// every enrolment's and lasts until the key is enrolled (every commit
	// drops it from made) or the vault locks, and only for the act's own
	// vault and unlock (madeScope, APP.md §3). A key found there counts as
	// generated, for the ends that say it stays on the card.
	cer.c.mu.Lock()
	m, ok := cer.c.madeForLocked(cer, serial)
	cer.c.mu.Unlock()
	if ok {
		k, held := keyInSlot(keys, m.slot)
		switch {
		case held && m.pub != nil && string(k.PublicKey) != string(m.pub):
			// Not the key this unlock made: that one is gone from the slot,
			// so the memory speaks of nothing, and the rules that follow
			// decide (a key found there is adopted, not counted as made).
			cer.c.log("ceremony %s: %02x holds another key than the one made in it earlier in this unlock; forgotten", cer.kind, byte(m.slot))
			cer.c.mu.Lock()
			cer.c.forgetMadeLocked(cer, serial, m.slot)
			cer.c.mu.Unlock()
		case held && m.pub == nil && certificateAlone(k):
			// The slot was remembered before its GENERATE was known to have
			// made anything (a pull during GENERATE), and it holds a
			// certificate and no key: nothing of this unlock's making is
			// there, as the piv layer says when it calls such a slot occupied
			// (internal/piv Generate). It is forgotten as an empty one is,
			// and the rules that follow decide; the act never says a key was
			// made (the re-review of FORMAT Revision 3, 2026-12-07, N2).
			cer.c.log("ceremony %s: %02x, written to earlier in this unlock, holds a certificate and no key: nothing was made there", cer.kind, byte(m.slot))
			cer.c.mu.Lock()
			cer.c.forgetMadeLocked(cer, serial, m.slot)
			cer.c.mu.Unlock()
		case held && k.Adoptable:
			cer.c.log("ceremony %s: reusing the key made in %02x earlier in this unlock", cer.kind, byte(m.slot))
			cer.c.mu.Lock()
			cer.c.notePublicLocked(cer, serial, m.slot, k.PublicKey)
			// Made with the factory management key by an earlier act of this
			// unlock: the card still has it, and this act's end says so.
			cer.factoryKey = m.factory
			cer.c.mu.Unlock()
			cer.noteGenerated()
			return k.PublicKey, nil
		case held:
			// The key made there reads back as one Enfold may not use: it
			// stays, it is remembered, and no second key is made on this
			// card in this unlock.
			cer.c.log("ceremony %s: the key made in %02x earlier in this unlock is not usable (%s)", cer.kind, byte(m.slot), k.WhyNot)
			cer.noteGenerated()
			return nil, &parkAt{StepFailed, CodeTokenCannotMake} // parked after the card is released
		default:
			// The GENERATE never reached the card: nothing was made.
			cer.c.log("ceremony %s: %02x, written to earlier in this unlock, is empty: nothing was made there", cer.kind, byte(m.slot))
			cer.c.mu.Lock()
			cer.c.forgetMadeLocked(cer, serial, m.slot)
			cer.c.mu.Unlock()
		}
	}

	// 3b: a key already on the card is adopted before one is made (FORMAT
	// Revision 3, the owner's ruling 3 a): the first adoptable key in 9d,
	// then 82 to 95. No management key, no new key.
	if k, ok := firstAdoptable(keys); ok {
		cer.c.log("ceremony %s: reusing the key in %02x", cer.kind, byte(k.Slot))
		return k.PublicKey, nil
	}

	// 3c: the first empty slot. A full card is refused here, before
	// anything is asked of it and with nothing written, in the words its
	// firmware allows: only from 5.7 can one key be deleted from a slot
	// (Amendment A, ruled 2026-12-07). The firmware is this card's, read
	// when it was opened and asked now, under the hold that acts.
	slot, err := card.FirstEmptySlot()
	if err != nil {
		cer.c.log("ceremony %s: no empty slot: %v", cer.kind, err)
		if errors.Is(err, ErrTokenFull) {
			code := CodeTokenFullFixed
			if card.DeletesKeys() {
				code = CodeTokenFull
			}
			return nil, &parkAt{StepFailed, code} // parked after the card is released
		}
		return nil, err
	}
	cer.c.log("ceremony %s: generating in %02x", cer.kind, byte(slot))
	cer.noteWillGenerate(true) // the PIN's step that follows carries the made-key line
	// The management key: the PIN-protected one first; where the card
	// stores none, the factory one, tried by the GENERATE itself, and only
	// when the card refuses it the one typed as hex (FORMAT Revision 3, the
	// owner's ruling 5 a of 2026-12-07). A refused PIN is said and asked
	// again, in place; only a blocked PIN parks.
	var mgmt []byte
	defer func() { kdf.Zero(mgmt) }()
	var note Code
	factory := false
	for {
		st, err := card.PINState()
		if err != nil {
			cer.c.log("ceremony %s: PIN state: %v", cer.kind, err)
			return nil, err
		}
		if st.Blocked() {
			return nil, &parkAt{StepBlocked, CodeTokenPINBlocked}
		}
		pin, err := cer.askNote("pin", StepPIN, st, note)
		if err != nil {
			return nil, err
		}
		mgmt, err = card.ProtectedManagementKey(pin)
		if err == nil {
			break
		}
		var pe *TokenPINError
		switch {
		case errors.As(err, &pe):
			note = CodeTokenPIN
			continue
		case errors.Is(err, ErrTokenPINBlocked):
			return nil, &parkAt{StepBlocked, CodeTokenPINBlocked}
		case errors.Is(err, ErrTokenNoProtectedKey):
			cer.c.log("ceremony %s: no PIN-protected management key; trying the factory one", cer.kind)
			factory = true
		default:
			cer.c.log("ceremony %s: management key after the PIN: %v", cer.kind, err)
			return nil, err
		}
		break
	}
	cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
	if factory {
		// The try is the making of the key: a refused key wrote nothing
		// (generateIn drops the memory on that answer), so the second
		// Generate below spends no second slot.
		pub, err := cer.generateIn(card, serial, slot, true, func() (KeyInfo, error) {
			return card.GenerateWithFactoryKey(GenerateOptions{Slot: slot})
		})
		if !errors.Is(err, ErrTokenManagementKey) {
			return pub, err
		}
		// The prompt carries no note: the user typed nothing that could
		// have been wrong. A key is still about to be made.
		cer.c.log("ceremony %s: the factory management key was refused; asking for it", cer.kind)
		cer.noteWillGenerate(true)
		hexKey, err := cer.ask("mgmtkey", StepManagementKey, PINStatus{})
		if err != nil {
			return nil, err
		}
		mgmt, err = decodeHexKey(hexKey)
		if err != nil {
			return nil, &parkAt{StepFailed, CodeTokenMgmtKey}
		}
		cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
	}
	return cer.generateIn(card, serial, slot, false, func() (KeyInfo, error) {
		return card.Generate(mgmt, GenerateOptions{Slot: slot})
	})
}

// generateIn is the one GENERATE of 3c into slot on the card with this
// serial, sent by gen, and every end of it (FORMAT Revision 3, Q3 step 6):
// the memory of 3a written before the call and dropped only by an answer
// that proves nothing was written, WillGenerate cleared as soon as the
// call returns, whatever it returns. factory says gen sends the factory
// management key: the memory keeps it, and the act is told when the key
// is made (ceremony.factoryKey), so that its end can raise the notice
// (the owner's ruling 5 a). ErrTokenManagementKey comes back as it is, for
// keyToEnroll to ask for the key after a refused factory one.
func (cer *ceremony) generateIn(card Card, serial uint32, slot Slot, factory bool, gen func() (KeyInfo, error)) ([]byte, error) {
	// The memory of 3a is written BEFORE GENERATE is sent (FORMAT Revision
	// 3): whatever the call answers, a pull, a reset or a key that reads
	// back unusable included, the slot's next read decides, and no second
	// key is made on this card in this unlock.
	//
	// This hold is the one commit point of the GENERATE (the outside audit,
	// 2026-12-07: cancellation and lock meet the dispatch at one shared
	// gate, not at a detached check). CancelUnlock, lockLocked, cancelWith and
	// the shutdown end the act under this same mutex, so each lands wholly before it or
	// wholly after it. Before it, a cancel or a lock means nothing is sent,
	// nothing is remembered and WillGenerate is cleared, here, in the hold
	// that refuses. The entry it writes in made is the mark that a GENERATE
	// is in flight: a cancel or a lock that comes after it came during the
	// GENERATE, and ends as one does (the key may exist; a lock forgets it,
	// and the next unlock adopts it under ruling 3 a; nothing is asked of
	// the card again). The mutex is released before gen(), so no lock ever
	// waits for a card.
	if cer.c.seams.committing != nil {
		cer.c.seams.committing() // a test, the management key in hand and the commit point still to come
	}
	cer.c.mu.Lock()
	kept := cer.c.rememberMadeLocked(cer, serial, slot, factory)
	if !kept {
		cer.state.WillGenerate = false
	}
	cer.c.mu.Unlock()
	if !kept {
		cer.c.log("ceremony %s: a cancel, a lock or another vault came before the key was made: nothing is made", cer.kind)
		return nil, ErrTokenCancelled
	}
	began := cer.c.now()
	info, err := gen()
	took := cer.c.now().Sub(began)
	cer.noteWillGenerate(false) // whatever Generate answered
	switch {
	case err == nil:
	case errors.Is(err, ErrTokenGeneratedUnusable):
		// The key exists and stays in its slot; the memory keeps it, so
		// that a second try in this unlock stops at 3a.
		cer.c.log("ceremony %s: generated in %02x in %s, and the key reads back as not usable (%s): %v", cer.kind, byte(slot), took.Round(time.Millisecond), info.WhyNot, err)
		cer.c.mu.Lock()
		cer.c.notePublicLocked(cer, serial, slot, info.PublicKey)
		cer.c.mu.Unlock()
		cer.noteGenerated()
		return nil, &parkAt{StepFailed, CodeTokenCannotMake} // parked after the card is released
	case nothingWritten(err):
		// An answer that proves nothing was written drops the memory: the
		// slot found occupied after all, the management key refused, the
		// card refusing GENERATE itself.
		cer.c.log("ceremony %s: generate in %02x: %v; nothing was written", cer.kind, byte(slot), err)
		cer.c.mu.Lock()
		cer.c.forgetMadeLocked(cer, serial, slot)
		cer.c.mu.Unlock()
		if errors.Is(err, ErrTokenCannotMake) {
			return nil, &parkAt{StepFailed, CodeTokenCannotMake} // parked after the card is released
		}
		return nil, err
	default:
		// Anything else, a card pulled or reset during GENERATE included,
		// keeps the memory: the slot's next read decides (3a).
		cer.c.log("ceremony %s: generate in %02x: %v; the slot is read again before any other key is made", cer.kind, byte(slot), err)
		return nil, err
	}
	cer.c.log("ceremony %s: generated in %02x in %s", cer.kind, byte(slot), took.Round(time.Millisecond))
	if factory {
		cer.c.log("ceremony %s: the YubiKey accepted the factory management key", cer.kind)
	}
	cer.c.mu.Lock()
	kept = cer.c.notePublicLocked(cer, serial, slot, info.PublicKey)
	cer.factoryKey = factory
	cer.c.mu.Unlock()
	if !kept {
		cer.c.log("ceremony %s: a lock or another vault came while the key was made: it is not remembered", cer.kind)
	}
	cer.noteGenerated()
	return info.PublicKey, nil
}

// nothingWritten is an answer of Generate that proves the card was not
// written to: the slot occupied after all, the management key refused, the
// card refusing GENERATE itself.
func nothingWritten(err error) bool {
	var oe *TokenOccupiedError
	return errors.As(err, &oe) || errors.Is(err, ErrTokenManagementKey) || errors.Is(err, ErrTokenCannotMake)
}

// enrolSlotRank is a slot's place in the order an enrolment adopts a key in
// (FORMAT Revision 3, the owner's ruling 3 a): 9d first, then 82 to 95; -1
// for every other slot, which Enfold never uses.
func enrolSlotRank(s Slot) int {
	switch {
	case s == 0x9d:
		return 0
	case s >= 0x82 && s <= 0x95:
		return int(s) - 0x81
	}
	return -1
}

// firstAdoptable is the adoptable key in the lowest slot of enrolSlotRank's
// order, whatever order the card listed its keys in.
func firstAdoptable(keys []KeyInfo) (KeyInfo, bool) {
	best, found := KeyInfo{}, false
	for _, k := range keys {
		r := enrolSlotRank(k.Slot)
		if r < 0 || !k.Adoptable || k.PublicKey == nil {
			continue
		}
		if !found || r < enrolSlotRank(best.Slot) {
			best, found = k, true
		}
	}
	return best, found
}

// certificateAlone is a slot the card listed for a certificate it holds with
// no key: the piv layer reports such a slot with no algorithm and the
// certificate flag (piv.KeyInfo), and so exposes no public key. A GENERATE
// of Enfold's always leaves a P-384 key, never this.
func certificateAlone(k KeyInfo) bool {
	return k.Certificate && k.PublicKey == nil && k.Algorithm == "unknown"
}

// keyInSlot is what the card listed in slot, if anything.
func keyInSlot(keys []KeyInfo, slot Slot) (KeyInfo, bool) {
	for _, k := range keys {
		if k.Slot == slot {
			return k, true
		}
	}
	return KeyInfo{}, false
}

// noteWillGenerate sets the act's WillGenerate (CeremonyState) without an
// event of its own, as noteGenerated does: the next step the act shows
// carries it.
func (cer *ceremony) noteWillGenerate(on bool) {
	cer.c.mu.Lock()
	cer.state.WillGenerate = on
	cer.c.mu.Unlock()
}

// noteGenerated marks the act's state Generated (CeremonyState) without an
// event of its own: the next step the act shows, the key's PIN or touch or
// any end, carries it, so the panel sees no state that differs from the one
// before it by this alone.
func (cer *ceremony) noteGenerated() {
	cer.c.mu.Lock()
	cer.state.Generated = true
	cer.c.mu.Unlock()
}

// RevealRecoveryKey shows a recovery slot's key again (APP.md §3 Keys):
// the VMK is recovered through a protector, a YubiKey or the password, never
// a recovery key (DESIGN §5, the owner's ruling of 2026-09-07), and the
// slot's escrow record (FORMAT R38) opened and checked against the slot; the
// digits go to the page over the one-time URL, as at creation, and stay
// behind its handle for a save. What can be refused before any prompt is: a
// recovery key's proof asked, no such recovery slot, no record for it, no
// protector to ask. The last is held twice more inside the act, since that
// check releases the mutex before the act begins (the rename audit of
// 2026-11-29, H1): the proof is a protector's alone (actOpts.protectorOnly)
// and the body opens the escrow only for a handle a protector opened
// (revealAct). It writes nothing, and runs on a tampered vault.
//
// withRecoveryKey is refused params before anything else, on every vault: a
// showing is the third exception to "a recovery key proves every act"
// (ruled 2026-11-29, beside the switch to a YubiKey with the same words and
// a YubiKey renamed to its default), since one paper key would otherwise
// show every other. The argument stays so that the page's asRecoveryProof,
// which every bound wrapper reads, meets a refusal and not a silent
// protector's proof.
func (c *Core) RevealRecoveryKey(recipientID string, withRecoveryKey bool) *Error {
	if withRecoveryKey {
		return coded(CodeParams)
	}
	rid, ok := parseID(recipientID)
	if !ok {
		return coded(CodeParams)
	}
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked {
		c.mu.Unlock()
		return coded(CodeNeedsUnlock)
	}
	var label string
	found, protector := false, false
	for _, s := range v.slots {
		if s.RecipientID == rid && s.Type == format.SlotRecovery {
			found, label = true, s.Label
		}
		if s.PublicKey != nil || s.Type == format.SlotStandalonePassword {
			protector = true
		}
	}
	c.mu.Unlock()
	switch {
	case !found:
		return coded(CodeSlotNotFound)
	case !protector:
		return coded(CodeSetupNeeded)
	}
	return c.beginWithVMK("reveal", true, c.revealAct(rid, label))
}

// escrowOf is the keystore's RecoveryKey, the opening of a recovery slot's
// escrow record: a variable so that a test counts the openings, as
// hardwareRecords is one.
var escrowOf = (*keystore.Unlocked).RecoveryKey

// revealAct is RevealRecoveryKey's act after the proof. Its first step is
// the second lock of the rule that a showing is a protector's (the rename
// audit of 2026-11-29, H1): the handle must have been opened by an active
// YubiKey or standalone password record of its own slots, whatever the
// acquisition did (actOpts.protectorOnly is the first lock). A handle a
// recovery key opened is refused before the escrow is opened:
// vault.setup_needed where the vault has no protector left, as the
// pre-check says, params otherwise.
func (c *Core) revealAct(rid [16]byte, label string) func(cer *ceremony, unl *keystore.Unlocked) error {
	return func(cer *ceremony, unl *keystore.Unlocked) error {
		cer.releaseCard() // nothing further needs the key
		if !openedByProtector(unl) {
			c.log("ceremony %s: refused: the vault was not opened by a YubiKey or a password", cer.kind)
			if !hasProtector(unl.Keystore().Slots()) {
				return coded(CodeSetupNeeded)
			}
			return coded(CodeParams)
		}
		if err := cer.check(); err != nil {
			return err
		}
		rk, err := escrowOf(unl, rid)
		if err != nil {
			if errors.Is(err, keystore.ErrEscrowMissing) {
				// Bookkeeping, not damage: there is nothing to repair, since
				// the key exists only on paper. Said after the unlock, which
				// is never refused over it (FORMAT R38).
				return &parkAt{StepFailed, CodeEscrowMissing}
			}
			if errors.Is(err, format.ErrInvalid) {
				// The record does not open: the vault's problem, not an archive's.
				return &parkAt{StepFailed, CodeVaultInvalid}
			}
			return err
		}
		id := recoveryID(rid)
		url, err := cer.mint(rk.Digits(), label, id)
		kdf.Zero(rk[:])
		if err != nil {
			return err
		}
		cer.set(func(s *CeremonyState) { s.Step, s.SlotLabel, s.RecoveryID = StepRecovery, url, id })
		return nil
	}
}

// openedByProtector reports that unl was opened by an active YubiKey or
// standalone password record among its own keystore's slots: never by a
// recovery key, and never a handle Create returned (OpenedBy zero).
func openedByProtector(unl *keystore.Unlocked) bool {
	by := unl.OpenedBy()
	for _, s := range unl.Keystore().Slots() {
		if s.RecipientID == by && (s.Type == format.SlotExternalECDH || s.Type == format.SlotStandalonePassword) {
			return true
		}
	}
	return false
}

// hasProtector reports a YubiKey or a standalone password among slots.
func hasProtector(slots []keystore.SlotInfo) bool {
	return slices.ContainsFunc(slots, func(s keystore.SlotInfo) bool {
		return s.Type == format.SlotExternalECDH || s.Type == format.SlotStandalonePassword
	})
}

// SaveRecoveryKey writes the recovery key behind handle — the token of the
// one-time URL a reveal minted — to path, a text file the user chose, so
// that the digits never ride a bound call (APP.md §1). Not into the data
// folder or beneath it, not into the folder of a vault kept elsewhere, not
// under a staging name (vault.recovery_place); a handle that is unknown,
// dropped or expired is ceremony.stale_prompt. An existing regular file is
// replaced — the Save dialog asked — and anything else at the path
// refused; the file is synced before this returns. The folder the user
// chose is the file's protection: the mode is asked for where it means
// something.
func (c *Core) SaveRecoveryKey(handle, path string) *Error {
	if path == "" || !filepath.IsAbs(path) {
		return coded(CodeParams)
	}
	c.mu.Lock()
	name, vaultPath := c.vault.displayName, c.vault.path
	c.mu.Unlock()
	if reservedName(path) || insideDir(c.deps.DataDir, path) || (vaultPath != "" && samePath(filepath.Dir(path), filepath.Dir(vaultPath))) {
		return coded(CodeRecoveryPlace)
	}
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return coded(CodeRecoveryPlace)
	}
	digits, label, id, ok := c.preview.secretValue(handle)
	if !ok {
		return coded(CodeStalePrompt)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return c.fail("save recovery key", err)
	}
	_, err = f.WriteString(recoveryKeyText(name, label, id, c.now(), digits))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return c.fail("save recovery key", err)
	}
	c.log("recovery key saved to %s", path)
	return nil
}

// insideDir reports whether path is dir or lies beneath it.
func insideDir(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel == "." || !(rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// DropRecoveryKey ends a reveal's handle: the dialog closed.
func (c *Core) DropRecoveryKey(handle string) *Error {
	c.preview.dropSecret(handle)
	return nil
}

// recoveryKeyText is the saved file: the digits, what they are for, and
// what they are not. Windows line endings, for Notepad.
//
// The heading is recoveryKeyTitle — the same string the page uses as the
// suggested file name and as the print's document.title, so the sheet, the
// file and the page all say which key this is (APP.md §6, DECISIONS
// 2026-09-09, BitLocker's own shape).
func recoveryKeyText(name, label, id string, at time.Time, digits string) string {
	lines := []string{
		recoveryKeyTitle(id),
		"Vault: " + name,
		"Way in: " + label,
		"Saved: " + at.Format("2006-01-02 15:04"),
		"",
		digits,
		"",
		"This key opens the vault without a YubiKey or a password: anyone who has it",
		"can open every archive the vault holds the keys to. Keep it secret, and keep",
		"it where you can reach it when you need it.",
		"",
		"It does not replace the vault file itself: without that file, no key opens",
		"the archives. Keep a backup of the vault as well (Keys > Export a backup).",
		"",
	}
	return strings.Join(lines, "\r\n")
}

// recoveryKeyTitle names one recovery key: the key's ID and never the
// vault's name, which says nothing about which sheet this is (FORMAT.md
// §18.4). It heads the saved file and the printed sheet; the page adds
// ".txt" for the Save dialog's suggested name and sets document.title to it
// for the print, so Print to PDF offers the same name. The core imposes
// nothing on the name the user then chooses (SaveRecoveryKey judges the
// place, never the name).
// The trim is what the page does (frontend/src/lib/print.ts): an empty ID
// leaves the bare "Enfold Keystore Recovery Key" rather than a trailing
// space, so the two strings §6 requires to be the same are the same.
func recoveryKeyTitle(id string) string {
	return strings.TrimSpace("Enfold Keystore Recovery Key " + id)
}

// RemoveSlot removes a way in after a ceremony (APP.md §13). rekey re-keys
// the vault in the same commit, so that the method removed opens nothing the
// vault holds from now on (FORMAT §8), and backupPath, when not empty, is a
// backup written after both (ruled 2026-10-27). What the invariant refuses
// is refused before the proof, from the cached facts, the tampered reason
// first; the keystore's checks inside the ceremony stay the authority. A
// re-keying removal of a YubiKey does not ask for that YubiKey: where it was
// the vault's last, a recovery key proves it (ruled 2026-10-27).
// withRecoveryKey proves with a recovery key whatever is removed, the one
// removed included, as a password's removal is proved by that password
// (ruled 2026-11-29).
func (c *Core) RemoveSlot(recipientID string, rekey bool, backupPath string, withRecoveryKey bool) *Error {
	rid, ok := parseID(recipientID)
	if !ok {
		return coded(CodeParams)
	}
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
	o := actOpts{rekey: rekey, recoveryProof: withRecoveryKey}
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked {
		var slot *keystore.SlotInfo
		for i := range c.vault.slots {
			if c.vault.slots[i].RecipientID == rid {
				slot = &c.vault.slots[i]
			}
		}
		switch {
		case c.vault.tampered != nil:
			e = coded(CodeVaultTampered)
		case slot == nil:
			e = coded(CodeSlotNotFound)
		case !c.vault.removable[rid]:
			e = coded(CodeInvariant)
		}
		if e == nil && rekey && slot.PublicKey != nil {
			o.without = rid
		}
	}
	if e == nil {
		e = c.backupRefusalLocked(backupPath, rid)
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("remove", o, func(cer *ceremony, unl *keystore.Unlocked) error {
		if e := backupRefusalOf(unl.Keystore(), backupPath, rid); e != nil {
			return e
		}
		commit := func() error { return unl.RemoveSlot(rid) }
		if rekey {
			commit = func() error { return unl.RemoveSlotAndRotate(rid) }
		}
		if err := c.landChange(cer, unl, rekey, commit); err != nil {
			return err
		}
		c.backUpAfter(cer, unl, backupPath)
		return nil
	})
}

// BeginRename gives a YubiKey or a recovery key a new name (APP.md §13,
// ruled 2026-11-29): the act of kind rename. The name is inside the slot
// record's authenticated wrap (FORMAT.md §6.1, R14), so the act proves
// first, as every act does, then lands one commit that re-wraps that record
// alone under the new name (keystore.RenameSlot), R41's retirement after it
// through landChange. An empty label is the default: defaultRecoveryLabel
// for a recovery key; for a YubiKey the name its serial gives it (keyName),
// which only the card can tell, so that act proves with THAT YubiKey alone
// (actOpts.only: its wait names it in InsertLabel, another YubiKey is No
// match, and a recovery key cannot stand in, having no serial to give: params
// with withRecoveryKey), the serial read from the card that proved. At Done
// SlotLabel is the name the record now carries, for the foot's line.
//
// Refused before the ceremony: params for an ID that does not parse, a
// label the keystore refuses (keystore.CheckLabel) and a name equal to the
// one the record has, where nothing would change (a YubiKey's default is
// known only after its proof, and an equal one then writes nothing);
// vault.tampered; vault.slot_not_found; params for the standalone
// password's record, whose name is fixed; token.no_service for a YubiKey's
// default with no smart-card service; vault.no_recovery_slot for a
// recovery-key proof on a vault with none.
func (c *Core) BeginRename(recipientID, label string, withRecoveryKey bool) *Error {
	rid, ok := parseID(recipientID)
	if !ok || keystore.CheckLabel(label) != nil {
		return coded(CodeParams)
	}
	o := actOpts{recoveryProof: withRecoveryKey}
	name := label
	var pub []byte // the YubiKey renamed to its default, which alone proves
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked {
		var slot *keystore.SlotInfo
		for i := range c.vault.slots {
			if c.vault.slots[i].RecipientID == rid {
				slot = &c.vault.slots[i]
			}
		}
		switch {
		case c.vault.tampered != nil:
			e = coded(CodeVaultTampered)
		case slot == nil:
			e = coded(CodeSlotNotFound)
		case slot.Type != format.SlotRecovery && slot.Type != format.SlotExternalECDH:
			e = coded(CodeParams)
		case slot.Type == format.SlotRecovery && name == "":
			name = defaultRecoveryLabel
		case slot.Type == format.SlotExternalECDH && name == "":
			o.only, pub = rid, slices.Clone(slot.PublicKey)
			switch {
			case withRecoveryKey:
				e = coded(CodeParams)
			case c.deps.Cards == nil:
				e = coded(CodeTokenNoService)
			}
		}
		if e == nil && name != "" && name == slot.Label {
			e = coded(CodeParams)
		}
		if e == nil {
			e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
		}
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("rename", o, c.renameAct(rid, label, name, pub))
}

// renameAct is BeginRename's act after the proof: label as asked, name as
// the check before the ceremony decided it (empty when that check did not
// run or left it to the card), pub the YubiKey that alone may prove a
// default (nil otherwise).
func (c *Core) renameAct(rid [16]byte, label, name string, pub []byte) func(cer *ceremony, unl *keystore.Unlocked) error {
	return func(cer *ceremony, unl *keystore.Unlocked) error {
		if label == "" {
			// The default is decided again here, from the handle that proved:
			// the check above is skipped while the vault is not Unlocked, and an
			// unlock may end between it and beginAs, so the act may have begun
			// with no name decided and no only (the review of 2026-11-29).
			var slot *keystore.SlotInfo
			for _, s := range unl.Keystore().Slots() {
				if s.RecipientID == rid {
					slot = &s
				}
			}
			switch {
			case slot == nil:
				return coded(CodeSlotNotFound)
			case slot.Type == format.SlotRecovery:
				name = defaultRecoveryLabel
			case slot.Type != format.SlotExternalECDH:
				return coded(CodeParams)
			default:
				// The YubiKey that proved is the one renamed (only, which a
				// recovery key never answers), its serial recorded with the
				// agreement's answer while it was held.
				c.mu.Lock()
				serial, proved := cer.provedSerial, string(cer.unlockPub)
				c.mu.Unlock()
				if cer.only != rid || cer.recoveryProof || pub == nil ||
					proved != string(slot.PublicKey) || proved != string(pub) {
					return coded(CodeParams)
				}
				name = keyName(serial)
			}
		}
		cer.releaseCard() // the re-wrap is offline: nothing after the proof needs the card
		if err := c.landChange(cer, unl, false, func() error { return unl.RenameSlot(rid, name) }); err != nil {
			return err
		}
		cer.set(func(s *CeremonyState) { s.SlotLabel = name })
		return nil
	}
}

// RotateNow rotates the VMK and re-derives the session (APP.md §2.1);
// backupPath, when not empty, is a backup written after the re-key and its
// retirement, at the new key (ruled 2026-10-27); withRecoveryKey proves with
// a recovery key.
func (c *Core) RotateNow(backupPath string, withRecoveryKey bool) *Error {
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked && c.vault.tampered != nil {
		e = coded(CodeVaultTampered)
	} else {
		e = c.backupRefusalLocked(backupPath, [16]byte{})
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("rotate", actOpts{recoveryProof: withRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		if e := backupRefusalOf(unl.Keystore(), backupPath, [16]byte{}); e != nil {
			return e
		}
		if err := c.landChange(cer, unl, true, unl.Rotate); err != nil {
			return err
		}
		c.backUpAfter(cer, unl, backupPath)
		return nil
	})
}

// unknownOutcome reports the two keystore errors that leave the handle
// Broken: a commit whose outcome this handle cannot know, and another
// writer's commit met on disk.
func unknownOutcome(err error) bool {
	return errors.Is(err, keystore.ErrIndeterminate) || errors.Is(err, keystore.ErrConflict)
}

// landChange runs an act's commit, then R41's retirement in full, then brings
// the core onto what was committed: the next Session after a commit that
// advanced the generation (APP.md §2.1), the cached facts otherwise. A lock
// that lands after the commit leaves the act done: the change is on disk, its
// retirement still runs, and new keys are zeroed rather than installed behind
// a Locked state.
//
// Once commit has returned nil it returns nil or one of the two errors that
// enter Broken, from the retirement: never an ordinary error, which the page
// reads as "Nothing was changed." and, for a replacement, as keys never
// added, which would tell the user to destroy the vault's own recovery keys.
// A commit that failed after writing is retired at once, inside the act, so
// that what it wrote is not left in the file for a later mutation or the
// next unlock to find.
func (c *Core) landChange(cer *ceremony, unl *keystore.Unlocked, rekeys bool, commit func() error) error {
	if err := cer.check(); err != nil {
		return err // the last point at which a cancel or a lock changes nothing
	}
	cer.set(func(s *CeremonyState) { s.Step, s.Phase = StepDeriving, "commit" })
	ks := unl.Keystore()
	err := c.seams.fail("commit")
	if err == nil {
		err = commit()
	}
	if err != nil {
		return c.retireFailedCommit(cer, unl, err)
	}
	// A key the act generated is enrolled now: it leaves made, which holds
	// the slots written to and not enrolled, so that a YubiKey removed later
	// in this unlock and enrolled again is met by the rules that follow it
	// (an adoptable key in 9d or 82 to 95, else a fresh key; FORMAT
	// Revision 3), never by the memory of its old key (APP.md §3).
	c.forgetEnrolled(ks)
	if c.seams.committed != nil {
		c.seams.committed() // a test, between the change and its retirement
	}
	// Every retiring commit the file needs and their scrubs, not one pass.
	// It runs whether or not a lock landed after the commit: the handle is
	// still the ceremony's, since the lock's close waits for it.
	rerr := c.seams.fail("retire")
	if rerr == nil {
		rerr = unl.Retire()
	}
	c.mu.Lock()
	o, rerr := c.settleRetireLocked(ks, rerr)
	c.mu.Unlock()
	switch o {
	case retireUnknown:
		return rerr
	case retireTampered, retireStillOwed:
		// The change stands, and the vault stays open for reading and for
		// the files inside its archives; every mutation that writes a record
		// or a secret, and every backup, waits behind the barrier. The bar
		// is set only while something is owed: an error that came with a
		// retirement that left nothing owed says nothing the file still
		// holds (retireLanded).
		c.log("ceremony %s: the change landed; its retirement did not: %v", cer.kind, rerr)
		code, remnant := classify(rerr).Code, ks.RetireRemnantOnly()
		cer.set(func(s *CeremonyState) { s.RetireError, s.RetireRemnant = code, remnant })
	}
	if rekeys {
		c.installNext(cer, unl)
	} else {
		c.afterMutation()
	}
	// The end's next step reads what the act left on disk, never the
	// page's slot list of before (the outside review's second reading,
	// finding 7).
	after := afterFactsOf(ks)
	cer.set(func(s *CeremonyState) { s.After = after })
	return nil
}

// madeScope is whose keys made lists: the vault the act writes (its ID; a
// creation's is zero, as there is no file yet) and the epoch it began in. The
// epoch moves at every lock and every open of another vault (session.go), so
// a key a generation returns after either is never remembered, and an act
// of another vault never reuses a key (the switch audit of 2026-11-07,
// finding 2: a lock that landed while a key was being made, then the next
// unlock reusing it; an import of backup B after a setup of backup A).
type madeScope struct {
	vault [16]byte
	epoch uint64
}

// madeKey is what made remembers of one card (FORMAT Revision 3,
// 2026-12-07): the slot this unlock wrote a key to, written before
// GENERATE is sent, and the key's public half once it is known (nil until
// then, and for a key that exposes none); factory, that the GENERATE sent
// to it carried the factory management key (the owner's ruling 5 a), so
// that an act of this unlock that takes the key at 3a still raises the
// notice. Nothing secret.
type madeKey struct {
	slot    Slot
	pub     []byte
	factory bool
}

// madeForLocked is the slot this unlock wrote to on the card with this
// serial, which the act reads again first (keyToEnroll, 3a): made's, when
// made belongs to the act's scope and the epoch has not moved since the
// act began; none otherwise. Caller holds the state mutex.
func (c *Core) madeForLocked(cer *ceremony, serial uint32) (madeKey, bool) {
	v := &c.vault
	if cer.scope.epoch != v.madeEpoch || v.madeScope != cer.scope {
		return madeKey{}, false
	}
	m, ok := v.made[serial]
	if !ok {
		return madeKey{}, false
	}
	return madeKey{slot: m.slot, pub: slices.Clone(m.pub), factory: m.factory}, true
}

// rememberMadeLocked is the GENERATE's commit point (generateIn): it
// records, before GENERATE is sent, the slot the act is about to write to
// on the card with this serial, and whether the GENERATE carries the factory
// management key, under the mutex a lock and a cancel take to end the act.
// It is refused, false, when anything has ended the act: the epoch moved
// since the act began (a lock, Broken, or another vault opened, which
// already emptied made, so the act belongs to no unlock that will come), or
// the ceremony was cancelled (its context, the one notion of cancelled the
// ceremony has: the user's Cancel, a deadline, a lock). A cancel that lands
// while the management key is fetched is therefore met here and nothing
// reaches the card (the outside audit, 2026-12-07). A made of another scope
// is replaced. Caller holds the state mutex.
func (c *Core) rememberMadeLocked(cer *ceremony, serial uint32, slot Slot, factory bool) bool {
	v := &c.vault
	if cer.scope.epoch != v.madeEpoch || cer.ctx.Err() != nil {
		return false
	}
	if v.made == nil || v.madeScope != cer.scope {
		v.made, v.madeScope = make(map[uint32]madeKey), cer.scope
	}
	v.made[serial] = madeKey{slot: slot, factory: factory}
	return true
}

// notePublicLocked gives the entry of this serial and slot the public half
// of the key found or made there: false, and nothing changed, when the
// epoch or the scope moved since the act began or the entry is gone, since
// the check made before the call is made again under the hold that acts.
// Caller holds the state mutex.
func (c *Core) notePublicLocked(cer *ceremony, serial uint32, slot Slot, pub []byte) bool {
	v := &c.vault
	if cer.scope.epoch != v.madeEpoch || v.madeScope != cer.scope {
		return false
	}
	m, ok := v.made[serial]
	if !ok || m.slot != slot {
		return false
	}
	if pub != nil {
		m.pub = slices.Clone(pub)
		v.made[serial] = m
	}
	return true
}

// forgetMadeLocked drops the entry of this serial and slot: an answer
// proved nothing was written there, or the slot was found empty. It only
// removes, and only within the act's scope and epoch. Caller holds the
// state mutex.
func (c *Core) forgetMadeLocked(cer *ceremony, serial uint32, slot Slot) {
	v := &c.vault
	if cer.scope.epoch != v.madeEpoch || v.madeScope != cer.scope {
		return
	}
	if m, ok := v.made[serial]; ok && m.slot == slot {
		delete(v.made, serial)
	}
}

// forgetEnrolled drops from made every entry whose public key the file now
// holds in a hardware record (keystore.HardwareRecords), after a commit
// that landed. It only removes, so a lock that emptied made meanwhile is
// harmless. Every commit that can enrol a key calls it: landChange, a first
// way in (adoptBackup) and a creation.
func (c *Core) forgetEnrolled(ks *keystore.Keystore) {
	recs := ks.HardwareRecords()
	c.mu.Lock()
	defer c.mu.Unlock()
	for serial, m := range c.vault.made {
		if m.pub == nil {
			continue
		}
		if slices.ContainsFunc(recs, func(r keystore.SlotInfo) bool { return string(r.PublicKey) == string(m.pub) }) {
			delete(c.vault.made, serial)
		}
	}
}

// retireFailedCommit ends an act whose commit through unl failed, err being
// its error: a commit that wrote anything before it failed left the file
// owed (FORMAT R41), and the ceremony still holds the handle, so what it
// wrote — a replacement's new slots wrapping the VMK it drew, a failed
// enrolment's record or a setup's first way in wrapping the current one — is
// retired now rather than left for a later gated mutation or the next
// unlock. The retirement changes no state, so "Nothing was changed." stays
// true. The cached facts follow the file either way, so that the barrier
// sees at once what is still owed, and the Vault page and the lock screen
// the date and the size the file has. It returns the error the act ends
// with: an unknown outcome of the retirement, which enters Broken, in place
// of the commit's, else the commit's own.
func (c *Core) retireFailedCommit(cer *ceremony, unl *keystore.Unlocked, err error) error {
	ks := unl.Keystore()
	if !unknownOutcome(err) && ks.RetireOwed() {
		rerr := c.seams.fail("retire")
		if rerr == nil {
			rerr = unl.Retire()
		}
		c.mu.Lock()
		o, rerr := c.settleRetireLocked(ks, rerr)
		c.mu.Unlock()
		switch o {
		case retireUnknown:
			return rerr
		case retireTampered, retireStillOwed:
			c.log("ceremony %s: a failed commit's bytes could not be retired: %v", cer.kind, rerr)
		}
		return vaultErr(err)
	}
	c.mu.Lock()
	c.noteFileLocked(ks, false)
	c.mu.Unlock()
	return vaultErr(err)
}

// installNext brings the core onto the generation a re-keying act committed:
// the next Session is derived and installed, the old one zeroed. A Session
// that cannot be derived — reachable only through a handle no longer
// current, and not expected after the handle's own commit — locks the vault
// as a stale Session reaching a service does, the act still done; a lock
// that landed first gets the new keys zeroed rather than installed behind a
// Locked state, the next unlock opening at the new generation.
func (c *Core) installNext(cer *ceremony, unl *keystore.Unlocked) {
	if c.seams.rekeyed != nil {
		c.seams.rekeyed() // a test, the commits landed and the Session not yet installed
	}
	ks := unl.Keystore()
	err := c.seams.fail("session")
	var next *keystore.Session
	if err == nil {
		next, err = unl.Session()
	}
	if err != nil {
		c.log("ceremony %s: re-keyed; the next Session could not be derived: %v", cer.kind, err)
		go c.LockNow(ReasonStale) // its close waits for this ceremony
		return
	}
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked || v.ks != ks {
		c.mu.Unlock()
		next.Lock()
		c.log("ceremony %s: re-keyed; a lock landed before the session was installed", cer.kind)
		return
	}
	old := v.sess
	v.sess = next
	if old != nil {
		old.Lock()
	}
	// The merge handles hold archive keys wrapped under the KWK just
	// replaced: merged now, they would publish keys no Session of this
	// vault unwraps. They are dropped with the old Session, and the dialog's
	// merge answers ceremony.stale_prompt (the outside review of the diff,
	// finding 4).
	v.incoming = nil
	c.cacheFactsLocked(v.ks)
	c.dropPendingLocked() // a slot change: whatever was pending is not adopted
	c.armTimersLocked()   // never extends a running idle deadline
	c.mu.Unlock()
	c.emitState()
}

// afterFactsOf is what an act left committed, read from the handle's
// plaintext slots and header, which the ceremony still owns whether or not
// a lock landed: the end's next step is decided by them (CeremonyState.After).
func afterFactsOf(ks *keystore.Keystore) *AfterFacts {
	slots := ks.Slots()
	f := &AfterFacts{RecoveryIDs: []string{}, Entangled: ks.Entangled(), SetupNeeded: setupNeeded(slots)}
	for _, s := range slots {
		if s.Type == format.SlotRecovery {
			f.RecoveryIDs = append(f.RecoveryIDs, recoveryID(s.RecipientID))
		}
	}
	return f
}

// vaultErr: a record of the vault file that does not open (format.ErrInvalid,
// which keystore's corrupt wraps) is the vault's problem, not an archive's,
// as the reveal and the merge already say. The cause rides along for the
// log; the code is vault.invalid.
func vaultErr(err error) error {
	if errors.Is(err, format.ErrInvalid) {
		return fmt.Errorf("%w: %v", coded(CodeVaultInvalid), err)
	}
	return err
}

// recoveryHex is the hex recipient IDs of the active recovery slots, the
// recovery keys a backup made now holds (keystore.Export copies the active
// recovery slots and no other).
func recoveryHex(slots []keystore.SlotInfo) []string {
	var out []string
	for _, s := range slots {
		if s.Type == format.SlotRecovery {
			out = append(out, hexID(s.RecipientID))
		}
	}
	return out
}

// backupPlaceOK is where a backup may be written: not under a staging name,
// and nowhere in the data folder, which is Enfold's own. A place Enfold
// clears is refused before this, with its own code (swept.go). Textual, as
// SaveRecoveryKey compares the same folder: it reads no disk, so it stays
// sound under the hold backupRefusalLocked calls it in.
func (c *Core) backupPlaceOK(path string) bool {
	return !reservedName(path) && !insideDir(c.deps.DataDir, path)
}

// backupRefusalLocked is what every act with a backup refuses before its
// ceremony (APP.md §13): a place a backup never goes, and, while Unlocked, a
// vault that would keep no recovery key after the act, since a backup holds
// the recovery slots alone. removed is the slot the act takes away, zero
// for none. "" is no backup and refuses nothing. Caller holds the state
// mutex.
func (c *Core) backupRefusalLocked(path string, removed [16]byte) *Error {
	if path == "" {
		return nil
	}
	if !c.backupPlaceOK(path) {
		return coded(CodeParams)
	}
	if c.vault.state != StateUnlocked {
		return nil // beginAs answers vault.needs_unlock
	}
	if !keepsRecovery(c.vault.slots, removed) {
		return coded(CodeNoRecoverySlot)
	}
	return nil
}

// backupRefusalOf is backupRefusalLocked's "a recovery key stays for the
// backup" decided again inside the act, from the slots of the handle that
// proved, first in the body of every act that takes a backup and before
// anything is asked, shown or written: another act may have removed a
// recovery key between the pre-check and the ceremony, and the keystore
// refuses only the export, after the act's own change has landed (the
// rename audit's second pass of 2026-11-30, K2). The same code as the
// pre-check's. "" is no backup and refuses nothing.
func backupRefusalOf(ks *keystore.Keystore, path string, removed [16]byte) *Error {
	if path == "" || keepsRecovery(ks.Slots(), removed) {
		return nil
	}
	return coded(CodeNoRecoverySlot)
}

// keepsRecovery reports an active recovery slot among slots other than
// removed (zero for none): what a backup made after the act would hold.
func keepsRecovery(slots []keystore.SlotInfo, removed [16]byte) bool {
	for _, s := range slots {
		if s.Type == format.SlotRecovery && s.RecipientID != removed {
			return true
		}
	}
	return false
}

// backUpAfter writes the backup an act was asked for (APP.md §13), from the
// Unlocked the act proved, AFTER its change and its retirement, and only once
// the retirement has landed in full (ruled 2026-10-27, R-C): the export of
// FORMAT §15 at the vault's new generation, then lastExportAt with that
// generation and the recovery keys it holds. The change stands whatever
// happens here, so a failure is the act's BackupError, not its error, and the
// act still ends Done. "" takes no backup; a lock that landed before it is
// admitted skips it; a retirement still owed skips it with BackupError
// vault.retire_owed, the stamp unchanged; once admitted it runs to its end.
func (c *Core) backUpAfter(cer *ceremony, unl *keystore.Unlocked, path string) {
	if path == "" {
		return
	}
	ks := unl.Keystore()
	// The admission, under the state mutex and released before anything
	// else: cer.set and recordExport take it themselves.
	c.mu.Lock()
	if c.vault.state != StateUnlocked || c.vault.ks != ks {
		c.mu.Unlock()
		// The user is gone: nothing is written behind a Locked state, and
		// the backups card asks again at the next unlock.
		c.log("ceremony %s: backup skipped: a lock landed after the change", cer.kind)
		return
	}
	if ks.RetireOwed() {
		c.mu.Unlock()
		// The order is the change, its retirement, then the backup, kept
		// where the retirement fails: a backup taken now would stamp a
		// vault that still holds what the act withdrew.
		c.log("ceremony %s: backup skipped: the retirement did not land", cer.kind)
		cer.set(func(s *CeremonyState) { s.BackupError = CodeRetireOwed })
		return
	}
	c.mu.Unlock()
	cer.set(func(s *CeremonyState) { s.Phase = "backup" })
	if err := unl.Export(path); err != nil {
		code := classify(err).Code
		c.log("ceremony %s: the backup was not written: %s: %v", cer.kind, code, err)
		cer.set(func(s *CeremonyState) { s.BackupError = code })
		return
	}
	c.recordExport(ks.Generation(), recoveryHex(ks.Slots()))
	cer.set(func(s *CeremonyState) { s.BackedUp = true })
}

// ExportBackup writes a keystore file of registry plus recovery slots.
// Not into the data folder, which is Enfold's to sweep. Held by the barrier
// like every act that writes a record or a secret: a backup of a vault that
// still owes a retirement would carry what the owed change withdrew.
// withRecoveryKey proves with a recovery key.
func (c *Core) ExportBackup(path string, withRecoveryKey bool) *Error {
	if c.sweptPlace(path) { // on the disk: before the first hold (R4)
		return coded(CodeSweptPlace)
	}
	if !c.backupPlaceOK(path) {
		return coded(CodeParams)
	}
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked && c.vault.tampered != nil {
		e = coded(CodeVaultTampered)
	} else {
		e = c.backupRefusalLocked(path, [16]byte{})
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("export", actOpts{recoveryProof: withRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		if err := cer.check(); err != nil {
			return err
		}
		cer.set(func(s *CeremonyState) { s.Phase = "backup" })
		if err := unl.Export(path); err != nil {
			return err
		}
		ks := unl.Keystore()
		c.recordExport(ks.Generation(), recoveryHex(ks.Slots()))
		return nil
	})
}

// recordExport stamps the settings file with this vault's last backup
// (APP.md §13): a local, unauthenticated convenience that words the
// confirmations of Forget and Delete, pre-selects the rotate dialog's
// backup checkbox and, by gen and recovery, lets the backups card say when
// the vault was re-keyed or its recovery keys replaced since. It gates
// nothing cryptographic, so a failed write is logged and nothing else.
func (c *Core) recordExport(gen uint64, recovery []string) {
	c.mu.Lock()
	c.settings.LastExport = &lastExport{VaultID: hexID(c.vault.vaultID), At: c.now().Unix(), Gen: gen, Recovery: recovery}
	c.mu.Unlock()
	if err := c.persistSettings(); err != nil {
		c.log("settings: %v", err)
	}
}

// ReplaceRecoveryKeys makes as many new recovery keys as the vault has, shows
// each to be kept, and on the user's one confirmation replaces every old one
// and re-keys the vault in one commit (ruled 2026-10-27; FORMAT §8, R38), so
// that no new key is ever escrowed under a state an old one still opens.
// Refused before the proof on a tampered vault, on one whose methods are all
// recovery keys (no protector would remain to show a new key again) and
// on one with no
// recovery key. backupPath, when not empty, is a backup written after the
// replacement and its retirement. withRecoveryKey proves with one of the
// keys being replaced, as the lock screen takes one (ruled 2026-11-29); the
// protector that shows each new key again is still required, and replaceWith
// decides it again from the handle, with the freeze, before any key is drawn.
func (c *Core) ReplaceRecoveryKeys(backupPath string, withRecoveryKey bool) *Error {
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
	c.mu.Lock()
	var e *Error
	if c.vault.state == StateUnlocked {
		switch {
		case c.vault.tampered != nil:
			e = coded(CodeVaultTampered)
		case c.setupNeededLocked():
			e = coded(CodeSetupNeeded)
		case !c.hasRecoveryLocked():
			e = coded(CodeNoRecoverySlot)
		}
	}
	if e == nil {
		e = c.backupRefusalLocked(backupPath, [16]byte{})
	}
	if e == nil {
		e = c.recoveryProofRefusalLocked(withRecoveryKey, false)
	}
	c.mu.Unlock()
	if e != nil {
		return e
	}
	return c.beginAs("replace", actOpts{rekey: true, recoveryProof: withRecoveryKey}, func(cer *ceremony, unl *keystore.Unlocked) error {
		return c.replaceWith(cer, unl, backupPath)
	})
}

// recoveryProofRefusalLocked is what an act asked to prove with a recovery
// key refuses before its ceremony (ruled 2026-11-29: every act on the Vault
// page whose proof would be a YubiKey's takes one, as the lock screen always
// has; the showing of a recovery key never does, and refuses it itself): the
// freeze first, unless the act runs on a tampered vault (allowTampered: the
// records inspection), then a vault that holds no recovery key,
// vault.no_recovery_slot. Nil when not asked, and while not Unlocked, where
// beginAs answers. acquireUnlocked's recovery path is the one proof. Caller
// holds the state mutex.
func (c *Core) recoveryProofRefusalLocked(asked, allowTampered bool) *Error {
	if !asked || c.vault.state != StateUnlocked {
		return nil
	}
	if !allowTampered && c.vault.tampered != nil {
		return coded(CodeVaultTampered)
	}
	if !c.hasRecoveryLocked() {
		return coded(CodeNoRecoverySlot)
	}
	return nil
}

// hasRecoveryLocked reports an active recovery slot among the cached facts.
// Caller holds the state mutex.
func (c *Core) hasRecoveryLocked() bool {
	for _, s := range c.vault.slots {
		if s.Type == format.SlotRecovery {
			return true
		}
	}
	return false
}

// replaceWith is the replacement's ceremony after its proof: the old keys in
// the order the Vault page lists them, then for each a new key made, shown and
// kept, one at a time, so that the second is not drawn until the first is
// kept; then the one confirmation, then the one transaction, then the backup.
// A cancel, a lock or a prompt's deadline before the commit ends it with
// nothing written: no key drawn so far has a slot. Whatever the outcome,
// every handle it minted is dropped and every prepared key zeroed: finish
// drops no secret, and the page's Cancel calls only CancelUnlock.
func (c *Core) replaceWith(cer *ceremony, unl *keystore.Unlocked, backupPath string) error {
	cer.releaseCard() // nothing after the proof needs the YubiKey: step 4 of §8 wraps from public keys
	var preps []*keystore.PreparedRecovery
	var minted []string
	defer func() {
		for _, p := range preps {
			p.Zero()
		}
		for _, tok := range minted {
			c.preview.dropSecret(tok)
		}
	}()
	// Decided again from the handle that proved, before any key is drawn or
	// shown: the pre-check is skipped while the vault is not yet Unlocked,
	// and an unlock may end between it and beginAs (the rename audit of
	// 2026-11-29, H2). A vault of recovery keys alone would keep no
	// protector to show a new key again, which the keystore does not refuse;
	// a tampered region would refuse only the commit, after every new key
	// was shown. The tampered check is a backstop that no test reaches:
	// beginAs already refuses a tampered vault under the hold that creates
	// the ceremony, from this same handle's verdict.
	if unl.Tampered() != nil {
		return coded(CodeVaultTampered)
	}
	if setupNeeded(unl.Keystore().Slots()) {
		return coded(CodeSetupNeeded)
	}
	var olds []keystore.SlotInfo
	for _, s := range unl.Keystore().Slots() {
		if s.Type == format.SlotRecovery {
			olds = append(olds, s)
		}
	}
	n := len(olds)
	if n == 0 {
		return coded(CodeNoRecoverySlot) // the pre-check's backstop
	}
	oldIDs := make([]string, n)
	for i, s := range olds {
		oldIDs[i] = recoveryID(s.RecipientID)
	}
	cer.set(func(s *CeremonyState) { s.OldIDs, s.KeepCount = oldIDs, n })
	for i := 1; i <= n; i++ {
		// The new slot takes the old one's label, which is where the user
		// keeps that sheet, so the new sheet goes where the old one was.
		label := olds[i-1].Label
		err := func() error {
			rk, err := kdf.NewRecoveryKey()
			if err != nil {
				return err
			}
			defer kdf.Zero(rk[:]) // the prepared slot holds its own copy, in a locked page
			prep, err := unl.PrepareRecovery(rk, label, preps)
			if err != nil {
				return err
			}
			preps = append(preps, prep)
			id := recoveryID(prep.RecipientID())
			url, err := cer.mint(rk.Digits(), label, id)
			// The prepared slot and the minted secret hold what is needed from
			// here on: this ordinary-memory copy is erased now, before the
			// keep prompt, which can wait minutes, and not by the deferred
			// Zero after it (SCOPE.md: a replacement's new keys live in locked
			// pages until it ends).
			kdf.Zero(rk[:])
			if err != nil {
				return err
			}
			minted = append(minted, secretToken(url))
			return cer.keep(i, n, url, id)
		}()
		if err != nil {
			return err
		}
	}
	if err := cer.confirm(); err != nil {
		return err
	}
	if err := c.landChange(cer, unl, true, func() error { return unl.ReplaceRecoveryAndRotate(preps) }); err != nil {
		return err
	}
	c.backUpAfter(cer, unl, backupPath)
	return nil
}

// secretToken is the handle a one-time URL carries, its last segment
// (mintSecret's "/s/<token>").
func secretToken(url string) string {
	return url[strings.LastIndex(url, "/")+1:]
}

// keep shows the i-th of a replacement's n new recovery keys — its one-time
// URL and its ID — and waits for the user to have kept it: the prompt of kind
// kept, answered through SubmitSecret with an empty value, the one mailbox a
// ceremony is answered by. No second confirmation follows, whichever way the
// key was kept (ruled 2026-09-09; R-B).
func (cer *ceremony) keep(i, n int, url, id string) error {
	c := cer.c
	c.mu.Lock()
	cer.state.SlotLabel, cer.state.RecoveryID = url, id
	cer.state.KeepIndex, cer.state.KeepCount = i, n
	// A fresh slice, so that a state already emitted keeps the list it had.
	cer.state.NewIDs = append(append([]string(nil), cer.state.NewIDs...), id)
	c.mu.Unlock()
	_, err := cer.ask("kept", StepKeepKey, PINStatus{})
	return err
}

// confirm asks the replacement's one confirmation before its commit: the
// page draws each new key beside the one it replaces, and the press that
// answers it is the user's last word (ruled 2026-10-27, R-B). The last key's
// URL is not carried into it: every key is kept by now.
func (cer *ceremony) confirm() error {
	c := cer.c
	c.mu.Lock()
	cer.state.SlotLabel, cer.state.RecoveryID = "", ""
	c.mu.Unlock()
	_, err := cer.ask("confirm", StepConfirm, PINStatus{})
	return err
}

// LastExportAt is when a backup of the vault kept here was last written,
// in Unix seconds, and 0 for never (APP.md §13). The four checks are made
// here rather than on the page: absent, zero, another vault's id, or a
// stamp ahead of this clock all read as never, so no page ever holds
// another vault's id or compares clocks for a value that words a
// destructive confirmation.
func (c *Core) LastExportAt() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastExportAtLocked()
}

// lastExportAtLocked is LastExportAt under the state mutex.
func (c *Core) lastExportAtLocked() int64 {
	le := c.settings.LastExport
	switch {
	case le == nil || le.At <= 0:
		return 0
	case c.vault.state == StateNone || le.VaultID != hexID(c.vault.vaultID):
		return 0
	case le.At > c.now().Unix():
		return 0
	}
	return le.At
}

// BackupStatus is how the vault kept here stands against its last backup
// (APP.md 13, direction 9): At is LastExportAt's answer, and the counts are
// the archives the last backup lacks and those it holds with an older key
// — each record's created_at and each version's against At, never
// modified_at, which every save moves. Only an unlocked registry is read, as for the effective
// timeouts, so Locked, no vault and Tampered answer the counts as 0: a
// Tampered registry may not be the vault's own, and the page's danger
// banner, not a backup count, is what it owes the user then. One known
// gap: a record or a version merged in from another file keeps the
// created_at it was made with (merge.go), so one made before At and merged
// after it reads as in the backup when it is not. The line words and gates
// nothing (lastExportAt is unauthenticated), so the gap is a wording one.
func (c *Core) BackupStatus() BackupStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	bs := BackupStatus{At: c.lastExportAtLocked()}
	sess, e := c.sessionLocked()
	if e != nil || c.vault.tampered != nil {
		return bs
	}
	if bs.At != 0 {
		// A backup at a retired key continues at that key when adopted, and
		// one whose recovery keys were all replaced opens only with keys the
		// user was told to destroy: the card asks for a new one in both.
		le := c.settings.LastExport
		bs.VaultRekeyed = le.Gen != 0 && le.Gen < c.vault.generation
		if len(le.Recovery) > 0 {
			bs.KeysReplaced = true
			active := recoveryHex(c.vault.slots)
			for _, id := range le.Recovery {
				if slices.Contains(active, id) {
					bs.KeysReplaced = false
					break
				}
			}
		}
	}
	g := sess.Registry()
	for i := range g.Archives {
		a := &g.Archives[i]
		if a.Forgotten() {
			continue
		}
		bs.Archives++
		if bs.At == 0 || a.CreatedAt > bs.At {
			bs.Missing++
			continue
		}
		// One count per archive, however many re-keys it had since: the
		// card says "<n> archives re-keyed since", a count of archives.
		for _, v := range a.Versions {
			if v.CreatedAt > bs.At {
				bs.Rekeyed++
				break
			}
		}
	}
	return bs
}

// CreateVault makes a new keystore with a recovery slot and a first slot
// of the given kind, both needed for the invariant. The recovery key is
// handed to the frontend over the one-time channel, as the URL in the
// ceremony state — and kept once more in the vault, to be shown again
// from the Keys page (FORMAT R38). path is where the vault lives: empty
// for the one place (APP.md §2.1), else a vault kept elsewhere. The
// keystore is built as the incoming file beside its destination and
// installed only after the ceremony's latch and cancel are checked — a
// create cut short leaves nothing behind — so every create ends Locked.
// With a vault kept there is no second one (vault.kept); the one create
// with a vault configured is the rebuild over the damaged file at its
// own place (§2.1); anything already at the chosen place needs replace.
func (c *Core) CreateVault(path, displayName string, first EnrollOptions, replace bool) *Error {
	if path == "" {
		path = c.defaultVaultPath()
	}
	if reservedName(path) || first.Kind != EnrollToken && first.Kind != EnrollPassword || keystore.CheckLabel(first.Label) != nil {
		return coded(CodeParams)
	}
	if c.sweptPlace(path) { // on the disk: before the first hold (R4)
		return coded(CodeSweptPlace)
	}
	if first.Kind == EnrollToken && c.deps.Cards == nil {
		return coded(CodeTokenNoService)
	}
	c.mu.Lock()
	e := c.createRefusalLocked(path)
	c.mu.Unlock()
	if e != nil {
		return e
	}
	if !replace {
		// Anything at the destination — a damaged vault, a file, something
		// that cannot even be looked at — is replaced only knowingly.
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			return coded(CodeVaultExists)
		}
	}
	if h := gateHook.Load(); h != nil {
		(*h)("create")
	}
	c.mu.Lock()
	// Decided again under the hold that creates the ceremony, from the state
	// as it is now: a vault may have been installed, found damaged, or an
	// archive opened since the first gate (the rename audit's second pass of
	// 2026-11-30, K1). The absent destination is decided again by install.
	if e := c.createRefusalLocked(path); e != nil {
		c.mu.Unlock()
		return e
	}
	cer := c.newCeremonyLocked("create")
	cer.commits = true // installs at the vault's place: shutdown waits for it
	// No file yet: a key made here is no other vault's (madeScope).
	cer.scope.vault = [16]byte{}
	c.vault.state = StateUnlocking
	// The previous vault's path and facts stand until the new one exists.
	c.mu.Unlock()
	c.emitState()
	staged := filepath.Join(filepath.Dir(path), stagingName(incomingPrefix)) // beside its destination: one rename
	go cer.run(func(ctx context.Context) error {
		installed := false
		defer func() {
			if !installed {
				os.Remove(staged)
			}
		}()
		rk, err := kdf.NewRecoveryKey()
		if err != nil {
			return err
		}
		spec, ent, err := cer.firstWayIn(first, nil) // no file yet: no YubiKey to refuse
		if err != nil {
			return err
		}
		if err := cer.check(); err != nil {
			return err
		}
		cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
		unl, err := keystore.Create(staged, keystore.CreateOptions{
			Slots:    []keystore.SlotSpec{keystore.RecoverySlot{Key: rk, Label: defaultRecoveryLabel}, spec},
			Entangle: ent, // the one moment a vault's switch is chosen (APP.md §13)
		})
		if err != nil {
			return err
		}
		ks := unl.Keystore()
		c.forgetEnrolled(ks) // the key is the new vault's now (madeScope)
		rid := newRecoveryID(ks.Slots(), nil)
		unl.Close()
		ks.Close()
		// Built; installed only if nothing cut the ceremony short meanwhile.
		c.mu.Lock()
		cut := cer.latch || cer.ctx.Err() != nil
		c.mu.Unlock()
		if cut {
			return ErrTokenCancelled
		}
		if err := c.install(staged, path, displayName, replace); err != nil {
			return err
		}
		installed = true
		// Installed: the key is shown now — unless a lock trigger landed
		// meanwhile, which drops every held key; then it is shown from
		// the Keys page (FORMAT R38), and the create still succeeded.
		url, err := cer.mint(rk.Digits(), defaultRecoveryLabel, rid)
		if err != nil {
			c.log("ceremony %s: installed; a lock landed before the key was shown", cer.kind)
			cer.set(func(s *CeremonyState) { s.Step = StepDone })
			return nil
		}
		// And the vault opens now, with the key just made: the user is in
		// without unlocking again, and the key is shown over the vault.
		cer.enterCreated(path, rk)
		cer.set(func(s *CeremonyState) { s.Step, s.SlotLabel, s.RecoveryID = StepRecovery, url, rid })
		return nil
	})
	return nil
}

// createRefusalLocked is everything a creation refuses from the state: the
// gate; with a vault kept, a second one (vault.kept), and with one damaged,
// a rebuild anywhere but at its own place (APP.md §2.1); and an open
// archive, a save from which would land in the wrong registry. CreateVault
// decides it at its first gate and again under the hold that creates its
// ceremony, since an import, a Reopen or an unlock may have changed each in
// between (the rename audit's second pass of 2026-11-30, K1). Caller holds
// the state mutex.
func (c *Core) createRefusalLocked(path string) *Error {
	if e := c.importGateLocked(false); e != nil {
		return e
	}
	if c.vault.state != StateNone || (c.vault.missing != "" && c.vault.damaged && !samePath(path, c.vault.missing)) {
		return coded(CodeVaultKept)
	}
	if len(c.archives) > 0 {
		return coded(CodeArchivesOpen)
	}
	return nil
}

// enterCreated opens the vault just installed with the recovery key just
// made and publishes the session, so that a create ends Unlocked with the
// key shown over the vault (APP.md §2.1) — no second unlock for a way in
// the user chose a minute ago. A lock trigger that landed meanwhile, or a
// file that will not open, leaves it Locked with the key still shown: the
// vault is in place either way, and the lock screen says so.
func (cer *ceremony) enterCreated(path string, rk kdf.RecoveryKey) {
	c := cer.c
	ks, err := keystore.Open(path)
	if err != nil {
		c.log("ceremony %s: created; opening it: %v", cer.kind, err)
		return
	}
	unl, err := ks.Unlock(keystore.RecoveryCredential{Key: rk})
	if err != nil {
		c.log("ceremony %s: created; unlocking it: %v", cer.kind, err)
		ks.Close()
		return
	}
	c.mu.Lock()
	if cer.latch || cer.ctx.Err() != nil || c.vault.state != StateLocked || !samePath(c.vault.path, path) {
		c.mu.Unlock()
		unl.Close()
		ks.Close()
		return
	}
	if err := c.publishUnlockedLocked(ks, unl); err != nil { // settles the owed receipts
		// A new file owes nothing, so this is not expected; Broken says it.
		c.log("ceremony %s: created; publishing it: %v", cer.kind, err)
	}
	c.mu.Unlock()
	c.emitState()
}

// maxManagementKey is the longest management key a YubiKey takes: 32 bytes,
// an AES-256 key (16 and 24 are the others).
const maxManagementKey = 32

// decodeHexKey parses a typed management key into one buffer of
// maxManagementKey bytes, which is the result and which the caller zeroes
// (keyToEnroll does, on every return). Nothing else holds the key: no
// buffer of nibbles, no copy of a decoded key of the wrong length, since
// decodeHexInto clears what it wrote on every error (the outside audit,
// 2026-12-07).
func decodeHexKey(s string) ([]byte, error) {
	out := make([]byte, maxManagementKey)
	n, err := decodeHexInto(out, s)
	if err != nil {
		return nil, err // out is zero again
	}
	return out[:n], nil
}

// decodeHexInto decodes the hex digits of s, blanks between them allowed,
// into dst (maxManagementKey bytes) two digits at a time, and answers how
// many bytes it wrote: 16, 24 or 32. On every error dst is zeroed before
// the return, whatever was written to it, and the error names the reason
// and never the text.
func decodeHexInto(dst []byte, s string) (int, error) {
	n, high, half := 0, byte(0), false
	fail := func(why string) (int, error) {
		kdf.Zero(dst)
		high = 0
		return 0, errors.New(why)
	}
	for _, r := range s {
		var v byte
		switch {
		case r >= '0' && r <= '9':
			v = byte(r - '0')
		case r >= 'a' && r <= 'f':
			v = byte(r - 'a' + 10)
		case r >= 'A' && r <= 'F':
			v = byte(r - 'A' + 10)
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			continue
		default:
			return fail("not hex")
		}
		if !half {
			high, half = v, true
			continue
		}
		if n == len(dst) {
			return fail("length")
		}
		dst[n] = high<<4 | v
		n, high, half = n+1, 0, false
	}
	if half {
		return fail("odd length")
	}
	switch n {
	case 16, 24, 32:
		return n, nil
	}
	return fail("length")
}

var _ = format.SlotRecovery
