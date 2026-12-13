package app

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

type registry = format.Registry

// vaultState is the session of DESIGN §10 as the core keeps it. Guarded
// by Core.mu.
type vaultState struct {
	state       VaultState
	path        string
	displayName string

	// Plaintext facts, cached at lock so the lock screen needs no handle
	// (APP.md §2.1: vault id, modified_at, the entangle switch, the slots).
	vaultID    [16]byte
	modifiedAt int64
	// entangled is the slot region header's switch and canEnable the §6.4
	// verdict for turning it on: both are read from the open handle, which
	// is nil while Locked, so both are cached like removable (FORMAT.md §6).
	// switchReason is keystore.CanTradePassword's verdict as a code, cached
	// the same way: empty when Switch to a YubiKey… could begin
	// (EntangledState).
	entangled     bool
	canEnable     bool
	switchReason  Code
	vaultFileSize uint64
	slots         []keystore.SlotInfo
	stale         error
	// generation is the vault's VMK generation, a plaintext fact cached like
	// the others: the backups card and the import dialog compare a backup's
	// generation with it (APP.md §13).
	generation uint64
	// retireOwed is the file's own answer to FORMAT R41's predicate
	// (keystore.RetireOwed), no secret in it, cached wherever the facts are
	// and refreshed after every keystore write the core makes, so that it
	// survives Locked and Broken: the barrier reads it while no handle is
	// open, or while a ceremony holds the one there is, and the import's
	// confirmation reads it while Locked. retireFailed is that an attempt to
	// finish the retirement failed; neither a lock nor Broken clears it, and
	// a retirement that lands does, whoever lands it. The warning
	// vault.retire_owed stands while both hold (ruled 2026-10-27, R-A).
	retireOwed   bool
	retireFailed bool
	// busyID is the vault ID a Busy open forgot with the rest of the facts.
	// The next open that reads the same ID is not another vault's, so the
	// failed retirement it carries, which neither a lock nor Broken clears,
	// is not cleared by a file another process held for a moment either.
	busyID [16]byte
	// lostID is the vault ID dropFactsLocked forgot with the rest of the
	// facts, when a vault's file could not be opened again. Read only by
	// knownIDLocked: the same vault coming back is not another vault, so its
	// owed receipts and its open archives survive the None between (the
	// selection's races, ruled 2026-12-10, G5).
	lostID [16]byte
	// rev counts the publications of the vault's state: it moves in the hold
	// that writes None, Busy, Locked, Unlocked or Broken. It has one reader,
	// openVaultFileGated, which asks one question of it: was anything
	// published since this open's first hold? Two results depend on the
	// answer, one that carries no handle and one that would move the
	// selection to another path (the selection's races, ruled 2026-12-10,
	// ruling 1). It identifies no vault, no unlock and no session, and a lock
	// does not move it: nothing else is ever to be keyed to it.
	rev uint64

	// Unlocked only.
	ks   *keystore.Keystore
	sess *keystore.Session
	// made is the slot this unlock wrote a key to on a YubiKey and has not
	// enrolled, by the card's serial: an act begun again, or the same
	// YubiKey coming back to the same act, reads that slot again rather
	// than spend another of its slots on a second key (APP.md §3 and §13,
	// ruled 2026-11-07). Since FORMAT Revision 3 (2026-12-07) it is kept by
	// serial and slot and written before GENERATE is sent, so that a key
	// that reads back unusable, or a YubiKey pulled during GENERATE, is
	// found again (madeKey in keys.go); the public half joins it once
	// known. A key leaves it once a commit enrols it (forgetEnrolled), and
	// an answer that proves nothing was written drops it. Slot numbers and
	// public keys only. madeScope is the vault and epoch
	// it belongs to; madeEpoch moves, and made is dropped, at every lock,
	// at Broken and at every open of another vault (a Busy open between two
	// of the same vault is none), so that a generation that returns after
	// any of them records nothing and an act of another vault reuses
	// nothing (madeScope in keys.go; the switch audit of 2026-11-07,
	// finding 2, and its second pass, findings 1 and 4).
	// Unlike the fields around it, it is used while Locked or with no vault
	// too: a first way in records here, under its own scope.
	made      map[uint32]madeKey
	madeScope madeScope
	madeEpoch uint64
	// tampered is why the vault is frozen and tamperedReason which check
	// said so (FORMAT.md §6.2, R25). A generation mismatch is met while
	// unlocking and is the file's verdict, so it outlives the ceremony that
	// met it: the lock screen names it rather than inviting another way in.
	tampered       error
	tamperedReason Code
	idle           time.Duration
	absolute       time.Duration

	lastUnlockedAt time.Time
	locksAt        time.Time
	absoluteAt     time.Time
	idleTimer      Timer
	absTimer       Timer
	// idleGen and absGen retire the timers' callbacks. Every arm bumps its
	// own generation and the callback carries the value it was armed with: a
	// callback that has already fired and waits for the mutex — while
	// Activity renews the idle deadline, or while a lock ends the session —
	// finds its generation gone and does nothing. The two are separate
	// because Activity re-arms only the idle timer.
	idleGen   uint64
	absGen    uint64
	lastGrant time.Time // last accepted activity reset

	// note is the one quiet line the lock screen carries from a ceremony
	// that has already ended — today token.password_deadline, beside the
	// pending touch's own line (APP.md §2.2, §6). The next ceremony clears
	// it.
	note      Code
	warnings  map[Code]bool
	broken    error
	missing   string            // a configured vault that could not be opened at start
	damaged   bool              // the missing file is there and not a keystore: the rebuild of APP.md §2.1 applies
	removable map[[16]byte]bool // the slots the invariant lets go of (keystore.Removable)

	// presence is what the last pass found for a record's last_path and
	// presenceKnown which records were measured at all: a record absent from
	// presenceKnown has an empty Status cell, never "missing" (APP.md §13).
	presence      map[[16]byte]bool
	presenceKnown map[[16]byte]bool
	// incoming are the merge handles a records ceremony left: converted
	// records, held until merged, discarded or dropped by a lock trigger.
	incoming map[string]*incomingSet
}

// LockReason is why a lock trigger fired.
type LockReason string

const (
	ReasonManual      LockReason = "manual"
	ReasonIdle        LockReason = "idle"
	ReasonAbsolute    LockReason = "absolute"
	ReasonWorkstation LockReason = "workstation"
	ReasonDisplayOff  LockReason = "display_off"
	ReasonSuspend     LockReason = "suspend"
	ReasonInactive    LockReason = "inactive"
	ReasonLogoff      LockReason = "logoff"
	ReasonExit        LockReason = "exit"
	ReasonBroken      LockReason = "broken"
	ReasonStale       LockReason = "stale"
	ReasonPanic       LockReason = "panic"
)

// openVaultFile reads a keystore's plaintext facts and leaves it closed;
// the state becomes Locked (or Busy when another process holds it). A
// handle a Broken state still holds is closed first, and a pending lock's
// close is waited for, so the open never fails on this process's own lock.
// It is for the callers that hold the state themselves: the start, before
// any call, and an act's own install or refresh, under its ceremony.
func (c *Core) openVaultFile(path, displayName string) error {
	return c.openVaultFileGated(path, displayName, openHooks{})
}

// openHooks are what a gated open's caller hands in, so that what it writes
// is written in the hold that decides the open's last gate (the selection's
// races, ruled 2026-12-10, site A). The zero value is openVaultFile's.
type openHooks struct {
	// gate is the caller's refusal from the state, decided again under each
	// hold, as before. nil: an ungated open, which nothing can overtake.
	gate func() *Error
	// published runs under the last hold, after a Busy or a Locked
	// publication of path, with the name published.
	published func(name string)
	// failed runs under the last hold, for a failure that is neither Busy
	// nor overtaken.
	failed func(err error)
}

// openVaultFileGated is openVaultFile for a caller that decided its gate
// and released the state mutex: the gate, its refusal from the state, is
// decided again under each hold here, under the first before a handle is
// closed and under the last before anything is written. An unlock, an
// import or a creation may begin or land in between, and a gate passed once
// would then close a live vault's handle, or write Locked and another path
// under a session or a ceremony (the review of the rename audit's second
// pass of 2026-11-30, the same shape as its K1). A refusal is returned as
// the gate gave it, with nothing written.
//
// A gated open's result is also checked against what was published since
// its first hold (rev; the selection's races, ruled 2026-12-10, site A). A
// Busy, which carries no handle, is refused as overtaken when anything was
// published since: it is older news than what stands. A failure is returned
// as it is, since what it says of the file is true whenever it arrives, and
// only its write (hooks.failed) is skipped. A success is refused as
// overtaken only when it would move the selection to another path: a
// handle on the path selected is the freshest reading of it this process
// can have. An empty displayName is the name as it stands.
func (c *Core) openVaultFileGated(path, displayName string, h openHooks) error {
	refused := func() error {
		if h.gate == nil {
			return nil
		}
		if e := h.gate(); e != nil {
			return e
		}
		return nil
	}
	if h.gate != nil {
		if hk := gateHook.Load(); hk != nil {
			(*hk)("open")
		}
	}
	c.lockWG.Wait()
	if h.gate != nil {
		if hk := gateHook.Load(); hk != nil {
			(*hk)("waited")
		}
	}
	c.mu.Lock()
	if e := refused(); e != nil {
		c.mu.Unlock()
		return e
	}
	if old := c.vault.ks; old != nil {
		c.vault.ks = nil
		old.Close()
	}
	// Captured here, after the wait and under the hold that passed the gate,
	// and not by the caller: a rival that published before this read began
	// does not make it stale.
	rev0 := c.vault.rev
	c.mu.Unlock()
	ks, err := keystore.Open(path)
	if h.gate != nil {
		if hk := gateHook.Load(); hk != nil {
			(*hk)("opened")
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := refused(); e != nil {
		if err == nil {
			ks.Close()
		}
		return e
	}
	// Something was published since this open's first hold. An ungated open
	// is never stale: nothing else can publish beside it.
	stale := h.gate != nil && c.vault.rev != rev0
	name := displayName
	if name == "" {
		// The name as it stands, resolved in the hold that writes it, so that
		// a rename made meanwhile is not put back (member 10).
		if samePath(path, c.vault.path) && c.vault.displayName != "" {
			name = c.vault.displayName
		} else {
			name = mustString(c.settings.DisplayName, defaultDisplayName)
		}
	}
	if err != nil {
		if errors.Is(err, keystore.ErrBusy) {
			if stale {
				// Overtaken: the code reopenRefusalLocked gives "another
				// vault configured since".
				return coded(CodeCeremonyRunning)
			}
			// Busy needs the path, so that "try again" can retry it; the
			// facts are the file's, of which nothing is known yet. The
			// vault ID is kept aside, so that the next open can tell the
			// same vault from another one (busyID).
			if c.vault.vaultID != ([16]byte{}) {
				c.vault.busyID = c.vault.vaultID
			}
			c.vault.path, c.vault.displayName, c.vault.missing, c.vault.damaged = path, name, "", false
			c.vault.vaultID, c.vault.modifiedAt, c.vault.slots, c.vault.stale = [16]byte{}, 0, nil, nil
			c.vault.entangled, c.vault.canEnable, c.vault.switchReason, c.vault.vaultFileSize = false, false, "", 0
			c.vault.tampered, c.vault.tamperedReason = nil, ""
			// Nothing is known of what the file owes either: the next
			// open reads it from the bytes.
			c.vault.generation, c.vault.retireOwed = 0, false
			c.dropMeasurementsLocked()
			delete(c.vault.warnings, CodeVaultStale)
			delete(c.vault.warnings, CodeVaultTampered)
			c.syncRetireWarningLocked()
			c.vault.state = StateBusy
			c.vault.rev++
			c.bump()
			if h.published != nil {
				h.published(name)
			}
			return err
		}
		// A file that does not open does not replace the configured vault:
		// its state, path and facts stand. What the caller writes of the
		// failure is written only when nothing was published since.
		if !stale && h.failed != nil {
			h.failed(err)
		}
		return err
	}
	if stale && !samePath(c.vault.path, path) {
		// An open that would move the selection to another path writes only
		// when nothing was published since it began: a later selection, an
		// install, or an unlock stands. Its handle is closed here, once, by
		// the open that holds it.
		ks.Close()
		return coded(CodeCeremonyRunning)
	}
	other := ks.VaultID() != c.knownIDLocked()
	if other && h.gate != nil && len(c.archives) > 0 {
		// The archive guard, decided again from the handle: another vault's
		// file at a path the gate let pass (the same path, after the vault
		// was lost) is refused while an archive is open, whose commits would
		// land in the wrong registry (APP.md §2.1).
		ks.Close()
		return coded(CodeArchivesOpen)
	}
	if other {
		c.otherVaultLocked()
	}
	known := c.vault.vaultID
	if known == ([16]byte{}) {
		known = c.vault.busyID
	}
	if ks.VaultID() != known {
		// A failed retirement was the previous vault's: this file's bytes
		// say for themselves what it owes. A Busy open in between does not
		// make the same vault another one.
		c.vault.retireFailed = false
		// The keys generated for the previous vault, or for a first way in
		// that did not finish, are no act's of this one (madeScope). A
		// Busy open in between is no lock and no other vault, so the same
		// vault's memory survives it (the switch audit of 2026-11-07,
		// second pass, finding 4).
		c.vault.made = nil
		c.vault.madeEpoch++
	}
	c.vault.busyID, c.vault.lostID = [16]byte{}, [16]byte{}
	c.vault.path, c.vault.displayName, c.vault.missing, c.vault.damaged = path, name, "", false
	c.cacheFactsLocked(ks)
	// Tampering is known only after an unlock, and a generation mismatch is
	// a verdict on the file just closed: a fresh open starts clean.
	c.vault.tampered, c.vault.tamperedReason = nil, ""
	delete(c.vault.warnings, CodeVaultTampered)
	ks.Close()
	c.vault.state = StateLocked
	c.vault.broken = nil
	c.vault.rev++
	c.bump()
	if h.published != nil {
		h.published(name)
	}
	return nil
}

// knownIDLocked is the vault ID that tells the same vault from another: the
// one whose facts are cached, else the one a Busy open set aside, else the
// one a lost file's None forgot (busyID, lostID). Caller holds the state
// mutex.
func (c *Core) knownIDLocked() [16]byte {
	switch {
	case c.vault.vaultID != ([16]byte{}):
		return c.vault.vaultID
	case c.vault.busyID != ([16]byte{}):
		return c.vault.busyID
	}
	return c.vault.lostID
}

// vaultMark names the vault an act began under: its vault ID and the place of
// its file. A lock and an unlock, a re-key, a Busy or a None in between leave
// both as they are; only another file's publication moves either. An act that
// ends with a registry write takes it in its first hold, and the hold that
// writes compares it with the vault selected then (the vault's identity at
// registry writes, ruled 2026-12-11).
type vaultMark struct {
	id   [16]byte
	path string
}

// markLocked is the mark of the vault selected now. Caller holds the state
// mutex.
func (c *Core) markLocked() vaultMark {
	return vaultMark{id: c.knownIDLocked(), path: c.vault.path}
}

// sameVaultLocked reports that the vault selected now, in whatever state, is
// the one m names: the same vault ID, at the same place as samePath compares
// it. The zero mark names none. Caller holds the state mutex.
func (c *Core) sameVaultLocked(m vaultMark) bool {
	return m.id != ([16]byte{}) && m.id == c.knownIDLocked() && samePath(m.path, c.vault.path)
}

// elsewhereRefusalLocked answers an act whose vault is not the one selected:
// the state's own refusal, as sessionLocked words it, and archive.not_found
// while another vault is unlocked. It never reads the handle, which a
// ceremony may hold. Caller holds the state mutex.
func (c *Core) elsewhereRefusalLocked() *Error {
	switch c.vault.state {
	case StateUnlocked:
		return coded(CodeArchiveNotFound)
	case StateBroken:
		return coded(CodeVaultBroken)
	case StateNone:
		return coded(CodeNoVault)
	}
	return coded(CodeNeedsUnlock)
}

// otherVaultLocked is what another vault's file, opened or unlocked, ends of
// the previous one: receipts owed to it do not carry over, its clean
// archives are closed, and what was measured or read for its records is
// another vault's. Caller holds the state mutex.
func (c *Core) otherVaultLocked() {
	c.owed = map[[16]byte]owedReceipt{}
	c.closeCleanArchivesLocked()
	c.dropMeasurementsLocked()
}

// dropMeasurementsLocked forgets what was measured or read about this
// vault's records: the file-presence pass's results and every merge handle.
// Caller holds the state mutex.
func (c *Core) dropMeasurementsLocked() {
	c.vault.presence, c.vault.presenceKnown, c.vault.incoming = nil, nil, nil
}

// closeCleanArchivesLocked closes the open archives that are not busy: an
// archive is clean between operations, and one with an operation running
// keeps its handle until that operation ends. One a preview or an extraction
// is still reading is cut and detached instead, and closed off the mutex when
// that read returns, so the publication never waits for a read (an archive's
// close off the mutex, ruled 2026-12-10). Caller holds the state mutex.
func (c *Core) closeCleanArchivesLocked() {
	for _, oa := range c.archives { // deleting while ranging is defined
		if oa.state == "compacting" || !oa.opMu.TryLock() {
			continue // an operation holds it: left open, as before
		}
		if !c.closeOrDetachLocked(oa) {
			oa.opMu.Unlock()
		}
	}
}

// cacheFactsLocked copies the lock screen's facts from an open handle.
func (c *Core) cacheFactsLocked(ks *keystore.Keystore) {
	c.vault.vaultID = ks.VaultID()
	c.vault.entangled = ks.Entangled()
	c.vault.canEnable = ks.CanEnableEntangled() == nil
	c.vault.switchReason = ""
	if err := ks.CanTradePassword(); err != nil {
		c.vault.switchReason = classify(err).Code
	}
	c.vault.slots = ks.Slots()
	c.vault.removable = make(map[[16]byte]bool, len(c.vault.slots))
	for _, s := range c.vault.slots {
		c.vault.removable[s.RecipientID] = ks.Removable(s.RecipientID)
	}
	c.vault.stale = ks.Stale
	if ks.Stale != nil {
		c.vault.warnings[CodeVaultStale] = true
	} else {
		delete(c.vault.warnings, CodeVaultStale)
	}
	c.vault.generation = ks.Generation()
	c.noteFileLocked(ks, false) // modified_at, the size and what is owed
}

// syncRetireWarningLocked sets the warning vault.retire_owed from the two
// cached facts: a retirement that was attempted and failed, and is still
// owed. One merely owed — a legacy file, or between a change and its
// retirement — warns nothing, since the next unlock or the next held
// mutation finishes it; one that failed warns until it is finished, on the
// lock screen too. Caller holds the state mutex.
func (c *Core) syncRetireWarningLocked() {
	if c.vault.retireFailed && c.vault.retireOwed {
		c.vault.warnings[CodeRetireOwed] = true
	} else {
		delete(c.vault.warnings, CodeRetireOwed)
	}
}

// noteFileLocked brings the cached facts that a keystore write changes onto
// the handle's answers, after every keystore write the core makes, landed or
// not: modified_at and the size, so that the date and the size the Vault page
// shows are the file's (FORMAT R41, rule 8), and what is owed, so that the
// barrier sees it at once. A retirement that landed in full clears a failed
// one (whoever landed it), and failed marks one that was attempted and did
// not land. Caller holds the state mutex, and ks is a handle the caller may
// read: the vault's own while no ceremony holds it, or the one the calling
// ceremony holds.
func (c *Core) noteFileLocked(ks *keystore.Keystore, failed bool) {
	c.vault.modifiedAt = ks.ModifiedAt()
	c.vault.vaultFileSize = ks.FileSize()
	c.vault.retireOwed = ks.RetireOwed()
	switch {
	case !c.vault.retireOwed:
		c.vault.retireFailed = false
	case failed:
		c.vault.retireFailed = true
	}
	c.syncRetireWarningLocked()
}

// retireOutcome is what a call to Retire left, sorted one way for every
// caller: the barrier, an act's own retirement, the unlock's and the setup's.
type retireOutcome int

const (
	// retireLanded: nothing is owed. An error that came with it, such as a
	// scrub's after the reread found nothing left to zero, is logged and
	// never reported, since the file holds nothing the act withdrew.
	retireLanded retireOutcome = iota
	// retireUnknown: ErrIndeterminate or ErrConflict, whatever the handle
	// says, since it no longer knows the file: the vault enters Broken and
	// the reopen settles it.
	retireUnknown
	// retireTampered: a tampered region retired as far as R25 lets it be, a
	// live copy's own tail left. The Tampered banner says what is true and
	// what to do, so no warning promises a retry beside it (R-C, N8).
	retireTampered
	// retireStillOwed: anything else with the file still owed. The warning
	// stands, and what the barrier holds waits for a retry that lands.
	retireStillOwed
)

// errStillOwed stands in for a nil error from a Retire that left the file
// owed, which Retire never returns: a pass that committed is not success
// while anything is still owed.
var errStillOwed = errors.New("the retirement returned with the file still owed")

// settleRetireLocked sorts what a call to Retire on ks left, err being its
// error, and brings the cached facts onto the file (noteFileLocked); on the
// Tampered outcome a failed retirement and its warning are cleared. The error
// returned is the one to log or report: err, or errStillOwed for a nil one
// with the file still owed. Caller holds the state mutex, with the handle
// readable as noteFileLocked requires.
func (c *Core) settleRetireLocked(ks *keystore.Keystore, err error) (retireOutcome, error) {
	var o retireOutcome
	switch {
	case unknownOutcome(err):
		o = retireUnknown
	case !ks.RetireOwed():
		o = retireLanded
	case errors.Is(err, keystore.ErrTampered):
		o = retireTampered
	default:
		o = retireStillOwed
	}
	c.noteFileLocked(ks, o == retireStillOwed)
	switch {
	case o == retireTampered:
		c.vault.retireFailed = false
		c.syncRetireWarningLocked()
	case o == retireStillOwed && err == nil:
		err = errStillOwed
	case o == retireLanded && err != nil:
		c.log("a retirement landed in full, nothing owed; it also reported: %v", err)
	}
	return o, err
}

// openRefusalLocked is everything OpenVaultFile refuses from the state: a
// ceremony, a pending touch, the import's gate (save a Busy vault opened
// again at its own path, the "try again"), and another path while an
// archive is open, in every state: a vault lost while archives were open
// (None) holds them back as a kept one does (the selection's races, ruled
// 2026-12-10, G5). Another vault at the same path is refused from the
// handle (openVaultFileGated). Caller holds the state mutex.
func (c *Core) openRefusalLocked(path string) *Error {
	if c.cer != nil {
		return coded(CodeCeremonyRunning)
	}
	if c.pending != nil {
		// A pending touch holds the file: opened again when it ends.
		return coded(CodeTokenPending)
	}
	if e := c.importGateLocked(false); e != nil && !(c.vault.state == StateBusy && samePath(path, c.vault.path)) {
		return e
	}
	if len(c.archives) > 0 && !samePath(path, c.vault.path) {
		return coded(CodeArchivesOpen)
	}
	return nil
}

// OpenVaultFile configures path as the vault — where it is, copying
// nothing — and reads its facts. Like an import it is refused while an
// archive is open, whose commits would land in the wrong registry. An
// empty displayName keeps the name already given.
func (c *Core) OpenVaultFile(path, displayName string) *Error {
	if reservedName(path) {
		return coded(CodeParams)
	}
	if c.sweptPlace(path) { // on the disk: before the first hold (R4)
		return coded(CodeSweptPlace)
	}
	gate := func() *Error { return c.openRefusalLocked(path) }
	c.mu.Lock()
	e := gate()
	c.mu.Unlock()
	if e != nil {
		return e
	}
	// The gate is decided again under the open's holds, from the state as
	// it is then, and what the open writes is written in its last hold: the
	// selection moves the settings in memory in the hold that publishes it,
	// a Busy one too, and is saved after (the selection's races, ruled
	// 2026-12-10, G4).
	err := c.openVaultFileGated(path, displayName, openHooks{
		gate: gate,
		published: func(name string) {
			c.settings.VaultPath, c.settings.DisplayName = c.overrideFor(path), name
		},
		failed: func(err error) {
			if c.vault.state == StateNone && samePath(path, c.vault.missing) {
				c.noteMissingLocked(path, err) // "try again" judges damage afresh
			}
		},
	})
	if err != nil {
		var refusal *Error
		if errors.As(err, &refusal) {
			return refusal // nothing was written, the overtaken open's included
		}
		if errors.Is(err, keystore.ErrBusy) {
			// Memory names the Busy selection already: the file follows, so
			// that the next start opens it after a "try again" (Reopen),
			// which never writes the settings.
			c.saveSelection("open")
			c.emitState()
			return coded(CodeVaultBusy)
		}
		c.emitState()
		switch {
		case os.IsNotExist(err):
			return coded(CodeVaultNotFound)
		case errors.Is(err, format.ErrInvalid), errors.Is(err, format.ErrTruncated):
			return coded(CodeVaultInvalid)
		}
		return c.fail("open vault", err)
	}
	c.saveSelection("open")
	c.emitState()
	return nil
}

// Status is the whole state, stamped with the current sequence.
func (c *Core) Status() VaultStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.statusLocked()
}

func (c *Core) statusLocked() VaultStatus {
	v := &c.vault
	st := VaultStatus{
		Seq: c.seq, State: v.state, Path: v.path, DisplayName: v.displayName,
		ModifiedAt: v.modifiedAt, Entangled: v.entangled, VaultFileSize: v.vaultFileSize,
		Tampered: v.tampered != nil, TamperedReason: v.tamperedReason,
		Warnings: []Code{}, Ops: []OpView{}, Opened: []ArchiveRef{},
		RetireOwed: v.retireOwed,
	}
	if !v.lastUnlockedAt.IsZero() {
		st.LastUnlockedAt = v.lastUnlockedAt.Unix()
	}
	if v.state == StateUnlocked {
		st.LocksAt, st.AbsoluteAt = v.locksAt.Unix(), v.absoluteAt.Unix()
		// The same timeouts() result the timers were armed with.
		st.IdleEffectiveMinutes, st.AbsoluteEffectiveMinutes = int(v.idle/time.Minute), int(v.absolute/time.Minute)
	}
	for code := range v.warnings {
		st.Warnings = append(st.Warnings, code)
	}
	for _, s := range v.slots {
		switch {
		case s.PublicKey != nil:
			st.HasHardwareSlot = true
		case s.Type == format.SlotStandalonePassword:
			st.HasPasswordSlot = true
		}
	}
	st.SetupNeeded = v.state != StateNone && len(v.slots) > 0 && !st.HasHardwareSlot && !st.HasPasswordSlot
	st.DefaultPath = c.defaultVaultPath()
	st.MissingPath = v.missing
	st.KeptElsewhere = v.state != StateNone && !samePath(v.path, c.defaultVaultPath())
	st.RetiredCopies = len(c.retired)
	if n := len(c.retired); n > 0 {
		st.RetiredPath = c.retired[n-1]
	}
	st.Damaged = v.missing != "" && v.damaged
	if n := len(c.damaged); n > 0 {
		st.DamagedCopyPath = c.damaged[n-1]
	}
	if c.cer != nil {
		cs := c.cer.state
		st.Ceremony = &cs
	}
	st.PendingTouch = c.pending != nil
	st.Note = v.note
	for _, o := range c.ops {
		st.Ops = append(st.Ops, o.view())
	}
	for id, oa := range c.archives {
		st.OpenArchives++
		st.Opened = append(st.Opened, ArchiveRef{ID: hexID(id), Name: oa.name})
	}
	// By name as the Archives list sorts, then by id so that two archives
	// of one name keep their order from one status to the next.
	sort.Slice(st.Opened, func(i, j int) bool {
		a, b := strings.ToLower(st.Opened[i].Name), strings.ToLower(st.Opened[j].Name)
		if a != b {
			return a < b
		}
		return st.Opened[i].ID < st.Opened[j].ID
	})
	return st
}

// emitState publishes the whole state after a change. Callers hold no
// lock.
func (c *Core) emitState() {
	c.mu.Lock()
	c.bump()
	st := c.statusLocked()
	c.mu.Unlock()
	c.emit(EventVaultState, st)
}

// session returns the live Session or the reason there is none. Callers
// hold the state mutex.
func (c *Core) sessionLocked() (*keystore.Session, *Error) {
	v := &c.vault
	switch v.state {
	case StateUnlocked:
	case StateBroken:
		return nil, coded(CodeVaultBroken)
	case StateNone:
		return nil, coded(CodeNoVault)
	default:
		return nil, coded(CodeNeedsUnlock)
	}
	if v.sess == nil {
		return nil, coded(CodeNeedsUnlock)
	}
	if err := v.sess.Live(); err != nil {
		if errors.Is(err, keystore.ErrStale) {
			if c.cer != nil && c.cer.mutation {
				// A rotation has committed and is about to install the
				// re-derived session; nothing writes meanwhile.
				return nil, coded(CodeCeremonyRunning)
			}
			// An invariant violation: the core should have re-derived it.
			// The stale keys are not left in memory behind an Unlocked state.
			c.log("session stale in Unlocked state: %v", err)
			go c.LockNow(ReasonStale)
			return nil, coded(CodeNeedsUnlock)
		}
		if unknownOutcome(err) {
			// The handle went Broken by a path that did not say so to the
			// core: the state follows it, so that the page offers the
			// reopen that settles it, which is refused while Unlocked.
			c.log("the vault's handle is broken: %v", err)
			c.brokenLocked(err)
			go c.emitState()
		}
		return nil, classify(err)
	}
	return v.sess, nil
}

// handleHeldLocked reports that the vault's one handle is not the core's to
// read: a mutation ceremony commits through it from its own goroutine,
// outside the state mutex, and a pending touch of a cancelled slot change or
// reveal is inside keystore.Unlock on it (APP.md §2.2). The Keystore is not
// safe for concurrent use, so a caller that would write the file, or read
// the Session for a write, is refused before it touches the handle. Caller
// holds the state mutex.
func (c *Core) handleHeldLocked() bool {
	return (c.cer != nil && c.cer.mutation) || (c.pending != nil && c.pending.vaultHandle)
}

// updateRegistry runs fn against the registry under the session, holding
// the state mutex across the commit so a software lock cannot land between
// a caller's archive commit and this receipt. Long callers must not use
// it for anything but the registry write itself.
func (c *Core) updateRegistry(fn func(g *registry) error) *Error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.updateRegistryLocked(fn)
}

func (c *Core) updateRegistryLocked(fn func(g *registry) error) *Error {
	return c.updateRegistryAtLocked(false, func(g *registry, _ int64) error { return fn(g) })
}

// updateRegistryAtLocked is the one registry write, with the commit's own
// modified_at handed to fn (FORMAT.md §18.2: a decision that depends on it is
// made against the value that lands, never against a second clock reading).
//
// allowForgotten is the intent of APP.md §13's rule "no registry write updates
// a forgotten record": only Restore, a merge tick that restores one, Delete's
// own forget and the purge set it, and every other write is refused if it
// changed a record the registry held as forgotten. The guard is the backstop
// behind the per-call refusals, not a substitute for them. Caller holds the
// state mutex.
func (c *Core) updateRegistryAtLocked(allowForgotten bool, fn func(g *registry, modifiedAt int64) error) *Error {
	// A slot change commits to the same handle from its own goroutine; the
	// Keystore is not safe for concurrent use, so registry writes wait
	// until the ceremony is over (an operation's commit owes its receipt
	// meanwhile). This comes before the Session is asked for, since
	// sessionLocked reads the handle (Session.Live) and the ceremony may be
	// writing it; only while Unlocked, the one state in which sessionLocked
	// reads it, so that every other state keeps its own answer.
	if c.vault.state == StateUnlocked && c.handleHeldLocked() {
		return coded(CodeCeremonyRunning)
	}
	sess, e := c.sessionLocked()
	if e != nil {
		return e
	}
	err := sess.UpdateRegistryAt(func(g *registry, at int64) error {
		var before map[[16]byte]format.ArchiveRecord
		if !allowForgotten {
			before = forgottenRecords(g)
		}
		if err := fn(g, at); err != nil {
			return err
		}
		if !allowForgotten {
			if id, ok := forgottenTouched(before, g); ok {
				return fmt.Errorf("%w: archive %x is forgotten", coded(CodeArchiveForgotten), id)
			}
		}
		return nil
	})
	if errors.Is(err, errNoChange) {
		// fn found nothing to write. The commit is abandoned rather than
		// made, so a write that changed nothing does not restamp the
		// vault's modified_at (FORMAT.md R35, §18.2) — the value the lock
		// screen shows and InspectFile compares.
		return nil
	}
	// The commit carries one retiring pass while a retirement is owed, and
	// one that failed after writing leaves the file owed (FORMAT R41): what
	// the handle now owes is cached at once, failed or not, so that the
	// barrier sees it, and a pass that finished the retirement clears a
	// failed one with its warning. modified_at and the size follow the file
	// with it; a commit that failed left both as they were.
	c.noteFileLocked(c.vault.ks, false)
	if err != nil {
		if unknownOutcome(err) {
			c.brokenLocked(err)
			go c.emitState()
		}
		return classify(err)
	}
	if b := c.vault.ks.Broken(); b != nil {
		// The commit landed and the handle is Broken after it: the scrub
		// after its flip found another writer's commit on disk (FORMAT
		// R41), which the keystore reports as the commit's success and an
		// ErrConflict on the handle. The write stands, so the caller is told
		// it landed (a create whose record is published keeps its file), and
		// the state says Broken, for the reopen to settle.
		c.log("a registry write landed and left the handle broken: %v", b)
		c.brokenLocked(b)
		go c.emitState()
	}
	return nil
}

// retireBarrierLocked holds every mutation that writes a record or a secret
// into the vault file, or a backup of it, behind an owed retirement (FORMAT
// R41; ruled 2026-10-27, R-A): it first finishes the retirement in full —
// every retiring commit the file needs and their scrubs — and refuses while it
// cannot. It never reads a handle a ceremony or a pending touch holds, and
// refuses while one does; otherwise it reads the handle under the state
// mutex, so it is valid in every state. Caller holds the state mutex.
//
// What it holds is a record added to the registry, removed from it or moved
// between current and forgotten, a secret written into the vault file, and a
// backup; never a field of an existing record, a vault setting or a receipt.
// A write into an existing archive is therefore not held: it changes no key,
// and its receipt is neither a record nor a secret.
func (c *Core) retireBarrierLocked() *Error {
	v := &c.vault
	// The handle is the ceremony's while one holds it: the Keystore is not
	// safe for concurrent use, and a ceremony writes its commits and its
	// retirement state from its own goroutine outside the mutex. The write
	// the barrier holds is refused then, whatever the cached fact says: a
	// caller let through would read the Session, and with it the handle,
	// before its registry write met updateRegistryAtLocked's refusal of the
	// same state (CreateArchive's DeviceID, DeleteArchive's record), and a
	// create would make its archive file only to remove it. This is also what
	// keeps Session.Retire from racing a ceremony's own commits.
	if c.handleHeldLocked() {
		return coded(CodeCeremonyRunning)
	}
	owed := v.retireOwed
	if v.ks != nil {
		owed = v.ks.RetireOwed() // the handle is the truth while there is one
	}
	if !owed {
		return nil
	}
	sess, e := c.sessionLocked()
	if e != nil {
		return e
	}
	err := c.seams.fail("retire")
	if err == nil {
		err = sess.Retire()
	}
	o, err := c.settleRetireLocked(v.ks, err)
	switch o {
	case retireLanded:
		// Nothing is owed, whatever came with it: the write it holds goes on.
		c.log("finished a retirement left owed")
		return nil
	case retireUnknown:
		c.brokenLocked(err)
		return classify(err)
	case retireTampered:
		// The mutation is refused until an import establishes a clean
		// state (R-C, finding 4).
		c.log("retirement on a tampered region: %v", err)
		return coded(CodeVaultTampered)
	}
	// A pass that committed is not the barrier's success while anything is
	// still owed: the write it holds waits for the whole retirement.
	c.log("a retirement is owed and could not be finished: %v", err)
	return coded(CodeRetireOwed)
}

// actBarrierLocked is the barrier at the begin of a ceremony that writes the
// file or a backup (beginAs), which no other ceremony can be running beside.
// A pending touch on the vault's handle is the one holder it begins over:
// its own ceremony adopts the touch or waits for it to end (APP.md §2.2)
// before it uses the handle, so the act is refused only while the cached
// fact says owed, the handle not being read until then. Otherwise it is
// retireBarrierLocked. Caller holds the state mutex.
func (c *Core) actBarrierLocked() *Error {
	if c.pending != nil && c.pending.vaultHandle {
		if c.vault.retireOwed {
			return coded(CodeCeremonyRunning)
		}
		return nil
	}
	return c.retireBarrierLocked()
}

// publishRegistryAtLocked is updateRegistryAtLocked for a write the barrier
// holds (a record added, removed or moved between current and forgotten, or a
// secret written): the barrier, then the write, under one hold of the state
// mutex, so that the retirement lands before this write's modified_at is
// computed (the outside review's finding 3). Caller holds the state mutex.
func (c *Core) publishRegistryAtLocked(allowForgotten bool, fn func(g *registry, modifiedAt int64) error) *Error {
	if e := c.retireBarrierLocked(); e != nil {
		return e
	}
	return c.updateRegistryAtLocked(allowForgotten, fn)
}

// publishRegistryLocked is publishRegistryAtLocked for a write that needs
// no modified_at and touches no forgotten record. Caller holds the state
// mutex.
func (c *Core) publishRegistryLocked(fn func(g *registry) error) *Error {
	return c.publishRegistryAtLocked(false, func(g *registry, _ int64) error { return fn(g) })
}

// forgottenRecords copies the forgotten records of g, versions included, so
// that a write can be held to leaving them alone.
func forgottenRecords(g *registry) map[[16]byte]format.ArchiveRecord {
	var m map[[16]byte]format.ArchiveRecord
	for i := range g.Archives {
		a := &g.Archives[i]
		if !a.Forgotten() {
			continue
		}
		if m == nil {
			m = map[[16]byte]format.ArchiveRecord{}
		}
		cp := *a
		cp.Versions = append([]format.VersionRecord(nil), a.Versions...)
		m[a.ArchiveID] = cp
	}
	return m
}

// forgottenTouched reports the first record that was forgotten before the
// write and is not byte-for-byte what it was. A record that went entirely is
// the purge's doing and is checked by its caller's intent, not here.
func forgottenTouched(before map[[16]byte]format.ArchiveRecord, g *registry) ([16]byte, bool) {
	for i := range g.Archives {
		a := &g.Archives[i]
		was, had := before[a.ArchiveID]
		if !had {
			continue
		}
		if !reflect.DeepEqual(was, *a) {
			return a.ArchiveID, true
		}
	}
	return [16]byte{}, false
}

// brokenLocked enters Broken: keys zeroed, timers stopped, archives left
// open. Caller holds the state mutex.
func (c *Core) brokenLocked(err error) {
	v := &c.vault
	v.broken = err
	c.stopTimersLocked()
	if v.sess != nil {
		v.sess.Lock()
		v.sess = nil
	}
	// Broken ends the unlock as a lock does, so the keys generated in it
	// and not enrolled go with it, and the epoch moves so that a generation
	// still finishing records nothing: after Reopen and an unlock, no act
	// reuses the last unlock's key (the switch audit of 2026-11-07, second
	// pass, finding 1).
	v.made = nil
	v.madeEpoch++
	// The factory-key notice stands until the end of the unlock it was
	// raised in (the owner's ruling 5 a of 2026-12-07), and Broken is such
	// an end: Reopen leads to Locked without a lock, so a notice kept here
	// would stand on the lock screen and among the next unlock's notices,
	// of a YubiKey that unlock did not enrol (the token-app review of
	// 2026-12-07, F1). Its caller sends the state.
	delete(v.warnings, CodeTokenFactoryKey)
	v.state = StateBroken
	v.rev++
	c.bump()
}

// reopenRefusalLocked is everything Reopen refuses from the state: an
// unlock begun, held or ending, a ceremony, a pending touch and, once
// Reopen has read the vault's path (path not empty), another vault
// configured since, which Reopen would otherwise put back. Caller holds the
// state mutex.
func (c *Core) reopenRefusalLocked(path string) *Error {
	if c.vault.state == StateUnlocked || c.vault.state == StateUnlocking || c.vault.state == StateReleasing || c.cer != nil {
		return coded(CodeCeremonyRunning)
	}
	if c.pending != nil {
		return coded(CodeTokenPending)
	}
	if path != "" && !samePath(path, c.vault.path) {
		return coded(CodeCeremonyRunning)
	}
	return nil
}

// Reopen leaves Broken (or refreshes a Locked vault's facts): the handle
// is closed and the file reopened.
func (c *Core) Reopen() *Error {
	c.mu.Lock()
	if e := c.reopenRefusalLocked(""); e != nil {
		c.mu.Unlock()
		return e
	}
	if c.vault.ks != nil {
		c.vault.ks.Close()
		c.vault.ks = nil
	}
	path := c.vault.path
	c.mu.Unlock()
	if path == "" {
		return coded(CodeNoVault)
	}
	// Decided again under the open's holds, from the state as it is then:
	// an unlock or a ceremony begun since, or another vault opened, is not
	// written over. The failure is noted in the hold that decided the gate
	// last, and only when nothing was published since the open's first hold
	// (the selection's races, ruled 2026-12-10, G2). The name is the one
	// standing then: a Reopen never changes the selection.
	gate := func() *Error { return c.reopenRefusalLocked(path) }
	err := c.openVaultFileGated(path, "", openHooks{ // waits for a pending lock's close
		gate: gate,
		failed: func(err error) {
			// The vault's file refuses to open: said so, as at start, so
			// that the screen names it — and offers the rebuild when it is
			// damaged rather than absent (APP.md §2.1).
			c.dropFactsLocked(path, c.vault.displayName)
			c.noteMissingLocked(path, err)
		},
	})
	var refusal *Error
	if errors.As(err, &refusal) {
		return refusal // nothing was written, the overtaken open's included
	}
	c.emitState()
	if err != nil {
		if errors.Is(err, keystore.ErrBusy) {
			return coded(CodeVaultBusy)
		}
		return c.fail("reopen", err)
	}
	return nil
}

// Lock is the manual lock.
func (c *Core) Lock() { c.LockNow(ReasonManual) }

// LockNow is the lock trigger, accepted in every state. It zeroes the
// session keys synchronously under the state mutex — a Modern Standby
// machine may freeze the process about two seconds after the display-off
// notification — and hands everything unbounded to a goroutine. Safe to
// call from any thread, including a Win32 message loop.
func (c *Core) LockNow(reason LockReason) {
	c.mu.Lock()
	after := c.lockLocked(reason)
	c.mu.Unlock()
	after()
}

// lockLocked is the whole of a lock that happens under the state mutex; it
// returns the rest — the preview's secrets and the unbounded half — for the
// caller to run once it releases the mutex. A caller that must decide and
// lock under one hold keeps it across both: a timer checks its deadline and
// locks without letting an Activity grant in between (APP.md §2). Caller
// holds the state mutex.
func (c *Core) lockLocked(reason LockReason) func() {
	v := &c.vault
	// A ceremony in any state is latched and cancelled: its VMK, its card
	// and its prompts must not outlive the lock (DESIGN §10).
	cer := c.cer
	if cer != nil {
		cer.latch = true
		if cer.cancelReason == "" {
			cer.cancelReason = string(reason)
		}
		cer.cancel()
	}
	// A pending touch is never adopted after a trigger (§2.2).
	c.dropPendingLocked()
	// A merge's converted records hold this vault's archive keys: dropped in
	// every state, like the recovery key a reveal holds (APP.md §13).
	c.vault.incoming = nil
	// The keys generated and not enrolled belong to the unlock that made
	// them (made); the epoch moves, and the cancel above is made in this same
	// hold, so that a generation not yet past its commit point sends nothing
	// (rememberMadeLocked) and one still finishing on a card records nothing
	// once it returns (notePublicLocked; the outside audit, 2026-12-07).
	c.vault.made = nil
	c.vault.madeEpoch++
	// A failed reset is said once, by its toast; the status carries it only
	// until the next lock, so that a later lock screen never says it hours
	// after it stopped being true (APP.md §2.2). A release this trigger's
	// cancel causes comes after, and is said on this lock screen.
	_, resetWarned := v.warnings[CodeTokenReset]
	delete(v.warnings, CodeTokenReset)
	// The factory-key notice stands among the open vault's notices until
	// the lock (the owner's ruling 5 a of 2026-12-07): the next unlock
	// says nothing of a YubiKey it did not enrol.
	_, factoryWarned := v.warnings[CodeTokenFactoryKey]
	delete(v.warnings, CodeTokenFactoryKey)
	// A recovery key held for a reveal (APP.md §3 Keys) is dropped in every
	// state: nothing decrypted outlives a trigger.
	preview := c.preview
	if v.state != StateUnlocked {
		return func() {
			if preview != nil {
				preview.dropAllSecrets()
			}
			if resetWarned || factoryWarned {
				c.emitState()
			}
		}
	}
	c.stopTimersLocked()
	if v.sess != nil {
		v.sess.Lock() // zeroes the keys; microseconds
	}
	// The path goes with the handle: the refresh afterLock makes is the
	// handle's file's, and is written only while that file is the one
	// selected (afterLock).
	ks, path := v.ks, v.path
	v.sess, v.ks = nil, nil
	v.tampered, v.tamperedReason = nil, ""
	v.state = StateLocked
	c.bump()
	c.lockWG.Add(1)
	return func() {
		if preview != nil {
			preview.dropAllSecrets()
		}
		go c.afterLock(ks, path, cer, reason)
	}
}

// afterLock is the unbounded half of a lock: it waits for a cancelled
// ceremony to finish with the handle, refreshes the cached facts, and
// closes it. The refresh is written only while path is still the vault
// selected and its cached ID is the handle's: an open that published
// another selection while this waited is not written over with this
// vault's facts (the selection's races, ruled 2026-12-10, G3). No counter is
// needed: while this holds the handle no other reading of path can exist in
// this process, and the vault ID is immutable, so only the path or the ID
// can differ.
func (c *Core) afterLock(ks *keystore.Keystore, path string, cer *ceremony, reason LockReason) {
	defer c.lockWG.Done()
	if cer != nil {
		<-cer.done // its deferred Unlocked.Close and card release run first
	}
	if done := c.pendingDone(); done != nil {
		<-done // a pending touch inside keystore.Unlock on the handle: it ends first
	}
	if ks != nil {
		// Refresh the cached facts from the handle we still hold, then
		// close it: nothing decrypted survives a lock.
		c.mu.Lock()
		if samePath(c.vault.path, path) && c.vault.vaultID == ks.VaultID() {
			c.cacheFactsLocked(ks)
		}
		c.mu.Unlock()
		c.closeKeystore(ks)
	}
	c.log("locked: %s", reason)
	c.emitState()
	c.emitArchivesChanged()
}

// closeKeystore closes a handle through the core's seam, so that a test can
// hold the close open and prove what waits for it; the zero value is the
// keystore's own Close.
func (c *Core) closeKeystore(ks *keystore.Keystore) {
	if c.closeKS != nil {
		c.closeKS(ks)
		return
	}
	ks.Close()
}

// stopTimersLocked stops both session timers and retires their callbacks,
// so that one already past its Stop cannot lock a later session.
func (c *Core) stopTimersLocked() {
	c.vault.idleGen++
	c.vault.absGen++
	if c.vault.idleTimer != nil {
		c.vault.idleTimer.Stop()
		c.vault.idleTimer = nil
	}
	if c.vault.absTimer != nil {
		c.vault.absTimer.Stop()
		c.vault.absTimer = nil
	}
}

// armTimersLocked (re)arms both timers from the registry's values.
func (c *Core) armTimersLocked() {
	v := &c.vault
	if v.state != StateUnlocked || v.sess == nil {
		return
	}
	var idleMin, absMin uint16
	if g := v.sess.Registry(); g != nil {
		idleMin, absMin = g.IdleMinutes, g.AbsoluteMinutes
	}
	idle, abs, clamped := timeouts(idleMin, absMin)
	if clamped {
		v.warnings["vault.timeouts_clamped"] = true
	} else {
		delete(v.warnings, "vault.timeouts_clamped")
	}
	v.idle, v.absolute = idle, abs
	c.stopTimersLocked()
	now := c.now()
	// Re-arming from a non-input path (unlock, rotation, a settings change)
	// never extends a running idle deadline; only Activity does that.
	next := now.Add(idle)
	if v.locksAt.IsZero() || !v.locksAt.After(now) || next.Before(v.locksAt) {
		v.locksAt = next
	}
	v.idleGen++
	idleGen := v.idleGen
	v.idleTimer = c.deps.Clock.AfterFunc(v.locksAt.Sub(now), func() { c.idleExpired(idleGen) })
	// The absolute deadline follows the current setting from the unlock.
	v.absoluteAt = v.lastUnlockedAt.Add(abs)
	remaining := v.absoluteAt.Sub(now)
	if remaining <= 0 {
		remaining = time.Millisecond
	}
	v.absGen++
	absGen := v.absGen
	v.absTimer = c.deps.Clock.AfterFunc(remaining, func() { c.absoluteExpired(absGen) })
}

// idleExpired is the idle timer's callback. It locks only while the vault
// is Unlocked, this timer is still the session's own, and the deadline has
// really passed: a callback that fired while Activity held the mutex finds
// the deadline renewed and returns, and the timer Activity armed locks in
// its place. The check and the lock are one hold of the mutex, so no grant
// lands between them (APP.md §2).
func (c *Core) idleExpired(gen uint64) {
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked || v.idleGen != gen || c.now().Before(v.locksAt) {
		c.mu.Unlock()
		return
	}
	after := c.lockLocked(ReasonIdle)
	c.mu.Unlock()
	after()
}

// absoluteExpired is the absolute timer's callback. The cap applies
// whatever the input did, so nothing but this session's own deadline
// answers for it; the check and the lock are one hold, as the idle timer's
// are.
func (c *Core) absoluteExpired(gen uint64) {
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked || v.absGen != gen || c.now().Before(v.absoluteAt) {
		c.mu.Unlock()
		return
	}
	after := c.lockLocked(ReasonAbsolute)
	c.mu.Unlock()
	after()
}

// Activity is the frontend's heartbeat: a request to reset the idle timer,
// granted only when the session's own input agrees, at most every few
// seconds. Never a proof of presence.
func (c *Core) Activity() {
	c.mu.Lock()
	v := &c.vault
	if v.state != StateUnlocked {
		c.mu.Unlock()
		return
	}
	now := c.now()
	if now.Sub(v.lastGrant) < 2*time.Second {
		c.mu.Unlock()
		return
	}
	if c.deps.Input != nil {
		t, ok := c.deps.Input.LastInput()
		if !ok || !t.After(v.lastGrant) {
			c.mu.Unlock()
			return
		}
	}
	v.lastGrant = now
	if v.idleTimer != nil {
		v.idleTimer.Stop()
	}
	v.locksAt = now.Add(v.idle)
	v.idleGen++
	gen := v.idleGen
	v.idleTimer = c.deps.Clock.AfterFunc(v.idle, func() { c.idleExpired(gen) })
	c.mu.Unlock()
	// Every accepted grant emits the state once; the grant itself is what is
	// rate-limited, to one every two seconds.
	c.emitState()
}

// SetWarning raises or clears a warning the shell discovers (today only one:
// lock-trigger detection unavailable, raised by lockwatch_windows.go) and
// tells the frontend.
func (c *Core) SetWarning(code Code, on bool) {
	c.mu.Lock()
	if on {
		c.vault.warnings[code] = true
	} else {
		delete(c.vault.warnings, code)
	}
	c.mu.Unlock()
	if on {
		c.emit(EventVaultWarning, Warning{Code: code})
	}
	c.emitState()
}

// Readers lists the YubiKey readers.
func (c *Core) Readers() ([]Reader, *Error) {
	if c.deps.Cards == nil {
		return []Reader{}, nil
	}
	names, err := c.deps.Cards.Readers()
	if err != nil {
		if errors.Is(err, ErrTokenNoService) {
			return []Reader{}, nil // the service starts with the first reader
		}
		return nil, c.fail("readers", err)
	}
	out := make([]Reader, 0, len(names))
	for _, n := range names {
		out = append(out, Reader{Name: n})
	}
	return out, nil
}

// finishRetireLocked finishes the retirement a change left owed — its own
// retirement failed, the process stopped between the two commits or during a
// scrub, or the file was written before R41 — before the vault is used
// (FORMAT R41, ruled 2026-10-27). On a tampered region it retires what
// copies nothing forward and leaves only a live copy's own tail owed (R25):
// the vault then opens Tampered and owed, and the barrier refuses what it
// holds. An unknown outcome is returned, for the caller to enter Broken; any
// other failure leaves the vault readable with the warning standing (R-A).
// Caller holds the state mutex.
func (c *Core) finishRetireLocked(unl *keystore.Unlocked) error {
	ks := unl.Keystore()
	if !ks.RetireOwed() {
		return nil
	}
	err := c.seams.fail("retire")
	if err == nil {
		err = unl.Retire()
	}
	o, err := c.settleRetireLocked(ks, err)
	switch o {
	case retireLanded:
		c.log("finished a retirement left owed")
	case retireUnknown:
		return err
	case retireTampered:
		// The Tampered banner is what the user reads, and every held act is
		// refused with vault.tampered.
		c.log("retirement on a tampered region: %v", err)
	default:
		c.log("the retirement left owed could not be finished: %v", err)
	}
	return nil
}

// publishUnlocked installs a freshly derived session. Caller holds the
// state mutex; the ceremony's latch has been checked by the caller. First it
// finishes the retirement the file owes, before the Session is installed and
// before any receipt or purge is written (finishRetireLocked): an unknown
// outcome there enters Broken, the handle kept so that Reopen closes it, and
// is returned, so that the unlock ends Failed over the Broken state.
func (c *Core) publishUnlockedLocked(ks *keystore.Keystore, unl *keystore.Unlocked) error {
	v := &c.vault
	// An unlock that finds another vault at the unchanged path resets as an
	// open of another vault does, before its retirement and its receipts
	// (the selection's races, ruled 2026-12-10, member 7). It never refuses:
	// FinishSetup reaches this after its own commit has landed, and an error
	// here would be read as "nothing was changed".
	if ks.VaultID() != c.knownIDLocked() {
		c.otherVaultLocked()
	}
	if err := c.finishRetireLocked(unl); err != nil {
		c.log("unlock: the retirement could not be confirmed: %v", err)
		unl.Close()
		if v.ks != nil && v.ks != ks {
			v.ks.Close()
		}
		v.ks = ks
		c.brokenLocked(err)
		return err
	}
	sess, err := unl.Session()
	if err != nil {
		// Cannot happen right after an Unlock; treat as broken.
		c.log("session after unlock: %v", err)
		unl.Close()
		ks.Close()
		v.state = StateLocked
		v.rev++
		c.bump()
		return nil
	}
	v.tampered = unl.Tampered()
	if v.tampered != nil {
		v.tamperedReason = CodeTamperedHash
	} else {
		v.tamperedReason = ""
	}
	unl.Close()
	if v.ks != nil && v.ks != ks {
		v.ks.Close()
	}
	if v.sess != nil {
		v.sess.Lock() // never replaced without being zeroed
	}
	v.ks, v.sess = ks, sess
	c.cacheFactsLocked(ks)
	now := c.now()
	v.lastUnlockedAt = now
	v.absoluteAt = time.Time{}
	v.locksAt = time.Time{}
	v.lastGrant = now
	v.state = StateUnlocked
	v.rev++
	if v.tampered != nil {
		v.warnings[CodeVaultTampered] = true
	} else {
		delete(v.warnings, CodeVaultTampered)
	}
	c.armTimersLocked()
	c.settleAfterUnlockLocked()
	c.bump()
	return nil
}

// settleAfterUnlockLocked is everything a successful unlock of the vault
// kept here settles before any archive is opened (APP.md §13): the receipts
// a lock stranded, then the purge of forgotten records whose retention has
// run out, then the file-presence pass. One site, reached from the one place
// that publishes the vault, so the ordering is structural rather than
// remembered — and the unlock of a staged copy (VerifyBackup, InspectFile,
// InspectRecords) never publishes, so it never purges. Caller holds the
// state mutex.
func (c *Core) settleAfterUnlockLocked() {
	c.applyOwedLocked()
	c.purgeForgottenLocked()
	if run := c.presenceRowsLocked(); run != nil {
		go c.runPresencePass(run)
	}
}

// purgeForgottenLocked drops the forgotten records whose retention has run
// out, in one registry write whose own modified_at decides (FORMAT.md §18.2),
// and announces what went. It is skipped entirely while the vault is
// Tampered — every record is left to the next unlock — and while a
// retirement is owed, since removing records waits behind it (FORMAT R41):
// the unlock's own finishRetireLocked has just tried, so the purge is
// deferred rather than attempted. A write refused because a mutation
// ceremony holds the handle loses nothing either: the records stand and the
// next unlock purges them. Caller holds the state mutex.
func (c *Core) purgeForgottenLocked() {
	if c.vault.tampered != nil {
		return
	}
	if c.vault.ks != nil && c.vault.ks.RetireOwed() {
		c.log("purge deferred: a retirement is owed")
		return
	}
	sess, e := c.sessionLocked()
	if e != nil {
		return
	}
	any := false
	for i := range sess.Registry().Archives {
		if sess.Registry().Archives[i].Forgotten() {
			any = true
			break
		}
	}
	if !any {
		return
	}
	var purged []string
	e = c.updateRegistryAtLocked(true, func(g *registry, modifiedAt int64) error {
		for _, a := range g.PurgeForgotten(modifiedAt) {
			purged = append(purged, a.Name)
		}
		if len(purged) == 0 {
			// Nothing is due: the write is abandoned rather than committed,
			// so a vault that opens every day does not restamp its
			// modified_at for a purge that dropped nothing (R35).
			return errNoChange
		}
		return nil
	})
	switch {
	case len(purged) == 0:
		return
	case e != nil:
		c.log("purge of forgotten records: %s", e.Code)
		return
	}
	c.log("purge: %d forgotten record(s) dropped", len(purged))
	go c.emit(EventArchivesChanged, ArchivesChanged{Purged: purged})
}

// errNoChange abandons a registry write that would change nothing, so the
// commit — and with it modified_at — never records a write that wrote
// nothing (FORMAT.md R35, §18.2). updateRegistryAtLocked answers the caller
// with success. One view of the rule for the purge, a second Forget, a
// Restore of a record that is not forgotten, and a rename or a description
// set to the value already held.
var errNoChange = errors.New("app: the registry write changes nothing")

// applyOwedLocked writes receipts stranded by a lock before any archive is
// opened under the new session. Only the receipts owed to the vault selected,
// at its place, are paid: one owed to the same vault at another place (a copy
// of its file selected elsewhere) stays owed, untouched, until that vault is
// selected there again or a newer receipt of the archive is written
// (recordReceiptLocked; the vault's identity at registry writes, ruled
// 2026-12-11). Caller holds the state mutex.
func (c *Core) applyOwedLocked() {
	if len(c.owed) == 0 {
		return
	}
	owed := map[[16]byte]owedReceipt{}
	for id, r := range c.owed { // deleting while ranging is defined
		if c.sameVaultLocked(r.vault) {
			owed[id] = r
			delete(c.owed, id)
		}
	}
	if len(owed) == 0 {
		return
	}
	// paid holds the entries a record took. One whose record is gone, whose
	// kid moved or which was forgotten is dropped and never counted as paid
	// (its handle still shows it pending), and a batch no record took makes
	// no commit, so modified_at stands (FORMAT.md R35; the vault's identity
	// at registry writes, ruled 2026-12-11).
	paid := map[[16]byte]bool{}
	e := c.updateRegistryLocked(func(g *registry) error {
		clear(paid) // the function may be run again on a fresh registry
		for id, r := range owed {
			for i := range g.Archives {
				a := &g.Archives[i]
				if a.ArchiveID != id || a.CurrentKID != r.kid {
					continue
				}
				if a.Forgotten() {
					// The record was forgotten while the receipt was owed:
					// its bookkeeping is moot, and no write but Restore's
					// updates a forgotten record (APP.md §13).
					continue
				}
				a.LastStoredSize, a.LastWrittenAt, a.LastSeq = r.size, r.writtenAt, r.seq
				a.Revision++
				a.LastWriter = g.DeviceID
				if r.hash != nil {
					a.LastCiphertextHash, a.HashAtSeq = *r.hash, r.seq
				}
				paid[id] = true
			}
		}
		if len(paid) == 0 {
			return errNoChange // nothing written: no commit, no restamp
		}
		return nil
	})
	if e != nil {
		c.log("owed receipts: %v", e)
		for id, r := range owed {
			c.owed[id] = r
		}
		return
	}
	for id := range owed {
		if oa := c.archives[id]; oa != nil && paid[id] && c.sameVaultLocked(oa.vault) {
			oa.receiptOwed = false
		}
	}
}

// vaultIDLocked is the id the lock screen knows.
func (c *Core) vaultIDLocked() [16]byte { return c.vault.vaultID }

// mustString is a small helper for building labels.
func mustString(s string, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

var _ = fmt.Sprintf
