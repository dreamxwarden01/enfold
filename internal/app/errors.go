package app

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/dreamxwarden01/enfold/internal/archive"
	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// Code is what the frontend sees of an error: a stable identifier it maps
// to copy, and nothing else. The original error — with its offsets,
// generations and file names — goes to the core's log only (APP.md §3).
type Code string

const (
	CodeInternal Code = "internal"

	// Vault and session.
	CodeNoVault       Code = "vault.none"
	CodeVaultLocked   Code = "vault.locked"
	CodeVaultBroken   Code = "vault.broken"
	CodeVaultBusy     Code = "vault.busy"
	CodeVaultTampered Code = "vault.tampered"
	// The two causes, for VaultStatus.TamperedReason and the park a
	// mismatch leaves: the slot region does not match the registry (R25),
	// or it does not belong with the superblock (FORMAT.md §6.2).
	CodeTamperedHash       Code = "vault.tampered_hash"
	CodeTamperedGeneration Code = "vault.tampered_generation"
	CodeVaultStale         Code = "vault.stale"
	CodeVaultNotFound      Code = "vault.not_found"
	CodeVaultInvalid       Code = "vault.invalid"
	CodeVaultExists        Code = "vault.exists"        // a vault is already kept; importing needs replace
	CodeSetupNeeded        Code = "vault.setup_needed"  // the vault has only a recovery slot: finish setup
	CodeArchivesOpen       Code = "vault.archives_open" // close the open archives before replacing the vault
	CodeVaultUnlocked      Code = "vault.unlocked"      // lock the vault first
	CodeSettingsUnsaved    Code = "settings.unsaved"    // warning: the vault's place could not be recorded
	CodeNeedsUnlock        Code = "vault.needs_unlock"
	CodeAuth               Code = "vault.auth"
	CodeNoSlot             Code = "vault.no_slot"
	CodePasswordNeeded     Code = "vault.password_required"
	CodePasswordShort      Code = "vault.password_short" // a chosen password under the minimum
	CodeInvariant          Code = "vault.invariant"
	CodeSlotPolicy         Code = "vault.slot_policy"
	CodeDuplicateSlot      Code = "vault.duplicate_slot"
	CodeNoRecoverySlot     Code = "vault.no_recovery_slot"
	CodeSlotNotFound       Code = "vault.slot_not_found"
	CodeEscrowMissing      Code = "vault.escrow_missing"  // the vault keeps no copy of this recovery key: add a new one, then remove this
	CodeEscrowMismatch     Code = "vault.escrow_mismatch" // the kept recovery key does not open its slot: never shown
	CodeRecoveryPlace      Code = "vault.recovery_place"  // a recovery key is not saved into the data folder, the vault's folder or under a staging name
	CodeVaultKept          Code = "vault.kept"            // a vault is kept: a second one is never made; only a damaged one is rebuilt
	// CodeRetireOwed: a change's retirement failed and the vault file still
	// holds its earlier state (FORMAT.md R41). A standing warning; the
	// refusal of a mutation that writes a record or a secret, or a backup,
	// while it stands (the barrier, retireBarrierLocked); and the act's
	// BackupError when its backup was not taken for that reason. Each of
	// those mutations, and the next unlock, tries to finish it first.
	CodeRetireOwed Code = "vault.retire_owed"
	// CodeSetupPasswordOn: Finish setting up refused before its ceremony on
	// a vault whose password is on, whose first way in AddFirstWayIn cannot
	// write; the vault is unlocked with a recovery key and given a YubiKey
	// on the Vault page instead.
	CodeSetupPasswordOn Code = "vault.setup_password_on"
	// CodeSlotsFull: the vault's slot region has no room for one more unlock
	// method (keystore.ErrFull: FORMAT.md §4's 32 records, or §6's 128 KiB).
	// Refused before any card work and before any derivation, since
	// 2026-11-07 (the switch audit's finding 3); before, a commit met it only
	// at its encoding, where format.ErrInvalid read as archive.invalid.
	CodeSlotsFull Code = "vault.slots_full"
	// CodeNotThisVault: no VMK of this vault and no key given opened the
	// incoming registry — another vault, or a backup from a generation this
	// vault no longer keeps. Never corruption (FORMAT.md §18.2, APP.md §13).
	CodeNotThisVault    Code = "vault.not_this_vault"
	CodeConflict        Code = "vault.conflict"
	CodeIndeterminate   Code = "vault.indeterminate"
	CodeCeremonyRunning Code = "ceremony.in_progress"
	CodeReleasing       Code = "ceremony.releasing"
	CodeNoCeremony      Code = "ceremony.none"
	CodeStalePrompt     Code = "ceremony.stale_prompt"
	CodeCancelled       Code = "ceremony.cancelled"

	// Token.
	CodeTokenNoService  Code = "token.no_service"
	CodeTokenNoReader   Code = "token.no_reader"
	CodeTokenNoCard     Code = "token.no_card"
	CodeTokenBusy       Code = "token.busy"
	CodeTokenNoPIV      Code = "token.no_piv"
	CodeTokenUnsupport  Code = "token.unsupported"
	CodeTokenNoKey      Code = "token.no_key"
	CodeTokenNotUsable  Code = "token.not_usable"
	CodeTokenPIN        Code = "token.pin"
	CodeTokenProof      Code = "token.proof" // the key's agreement does not match its public key: not enrolled
	CodeTokenPINBlocked Code = "token.pin_blocked"
	CodeTokenPINAgain   Code = "token.pin_required"
	CodeTokenTouch      Code = "token.touch"
	CodeTokenPending    Code = "token.pending" // a cancelled ceremony's key call is still answering: the file or the card is held until it does
	// CodePasswordDeadline: the five minutes from the touch ran out with
	// the vault's password not given, so the kept shared secret went and
	// the ceremony ended at the lock screen's first step (APP.md §2.2).
	// "The password was not given within five minutes; unlock again from
	// the key."
	CodePasswordDeadline Code = "token.password_deadline"
	CodeTokenTooMany     Code = "token.too_many_operations"
	CodeTokenReset       Code = "token.reset_failed"
	// CodeTokenFactoryKey is a status warning, never an error: the YubiKey
	// an act just enrolled accepted the factory management key, so anyone
	// who holds it can change what it stores. Raised when that act ends
	// well, it stands among the vault's notices until the lock (FORMAT
	// Revision 3, the owner's ruling 5 a of 2026-12-07; APP.md §2.2).
	CodeTokenFactoryKey Code = "token.factory_management_key"
	CodeTokenOccupied   Code = "token.slot_occupied"
	CodeTokenFull       Code = "token.no_empty_slot"
	// CodeTokenFullFixed is token.no_empty_slot on a YubiKey whose firmware
	// (before 5.7) cannot delete one key from a slot, so its words name no
	// tool to free one (Amendment A of FORMAT Revision 3, ruled 2026-12-07).
	// It behaves as token.no_empty_slot does: nothing asked, nothing written.
	CodeTokenFullFixed Code = "token.no_empty_slot_fixed"
	// CodeTokenCannotMake: the YubiKey refused to make the key Enfold needs,
	// or the key it made reads back as one Enfold may not use (FORMAT
	// Revision 3, the owner's ruling 4 of 2026-12-07).
	CodeTokenCannotMake Code = "token.cannot_make"
	CodeTokenNoMgmtKey  Code = "token.no_protected_management_key"
	CodeTokenMgmtKey    Code = "token.management_key"
	CodeTokenTwoKeys    Code = "token.two_keys"

	// Archives.
	CodeArchiveNotOpen Code = "archive.not_open"
	CodeArchiveOpen    Code = "archive.already_open"
	// archive.dirty is archive.ErrTxOpen alone since 2026-09-09: two
	// transactions on one handle, a bug and not a state (APP.md §2.3 — an
	// archive is clean between operations, so no user can be in this one).
	CodeArchiveDirty        Code = "archive.dirty"
	CodeArchiveBusy         Code = "archive.busy"
	CodeArchiveCompacting   Code = "archive.compacting"
	CodeArchiveNeedsReopen  Code = "archive.needs_reopen"
	CodeArchiveKey          Code = "archive.key"
	CodeArchiveReadOnly     Code = "archive.read_only"
	CodeArchiveNotFound     Code = "archive.not_found"
	CodeArchiveInvalid      Code = "archive.invalid"
	CodeArchiveMissing      Code = "archive.file_missing"
	CodeArchiveCopyMismatch Code = "archive.copy_mismatch"
	// Forget, restore and delete (APP.md §13). A forgotten record still
	// holds its keys, so every other operation on it says so rather than
	// archive.not_found, which stays the answer for a record already purged.
	CodeArchiveForgotten Code = "archive.forgotten"
	// CodeArchiveNotThisOne: the parent folder was opened and the leaf was
	// not in it, or the envelope holds another archive_id. Nothing removed;
	// the page asks once more before forgetting.
	CodeArchiveNotThisOne Code = "archive.not_this_archive"
	// CodeArchiveUnreachable: the volume, share or folder is not there.
	// Nothing removed and nothing forgotten.
	CodeArchiveUnreachable Code = "archive.file_unreachable"
	// CodeArchiveDeleteFailed: the archive_id matched and the removal still
	// failed. The record is kept, since its keys open a file that is there.
	CodeArchiveDeleteFailed Code = "archive.delete_failed"
	// The two refusals of a file opened from Explorer (APP.md §14, decision
	// 4). CodeKeyNotInVault: the envelope decoded and no record in this
	// vault holds that archive_id — the file is an Enfold archive and its
	// keys are somewhere else, so the way in is *Import records…* and the
	// file is not touched. Never archive.not_found, which is a record the
	// page named and this is a file the user did.
	CodeKeyNotInVault Code = "archive.key_not_in_vault"
	// CodeNotAnArchive: the envelope did not decode — the magic is wrong,
	// the checksum failed, the format_version is one this reader refuses —
	// or the file could not be read at all. A toast and nothing more: a
	// double-click of the wrong file is not an error to dwell on.
	CodeNotAnArchive Code = "archive.not_an_archive"
	// CodeOpenElsewhere: the file opened from Explorer is a second copy of
	// an archive this vault already holds open from another path. One
	// handle per archive is the rule (APP.md §2.3), and the handle that
	// exists is on the other file: adopting last_path here would leave the
	// registry naming a file the page is not reading. Nothing is written
	// and nothing is opened; Error.Path names where it is open from.
	CodeOpenElsewhere Code = "archive.open_elsewhere"
	// CodeDescriptionLong: over MaxDescriptionLen bytes, or not UTF-8
	// (FORMAT.md §7.1).
	CodeDescriptionLong Code = "archive.description_long"
	// CodeArchiveName: an empty name, one over 1 024 bytes or one that is
	// not UTF-8. Bounded app-side only: the confirmation for Forget and
	// Delete is the archive's name typed (APP.md §13, FORMAT.md §7.4).
	CodeArchiveName Code = "archive.name_invalid"
	// CodeArchiveExists: the path a create was given already holds a file.
	// The archive layer creates with O_EXCL and Enfold never overwrites a
	// file it did not make (APP.md §6, DESIGN.md trap 28). "A file is
	// already there. Enfold never overwrites; choose another name."
	CodeArchiveExists Code = "archive.exists"
	CodeFileExists    Code = "file.exists"
	CodeFileNotFound  Code = "file.not_found"
	CodeFileName      Code = "file.name"
	// The three per-item codes of the tree (APP.md §3, FORMAT.md R39).
	// CodeKindMismatch: the incoming item and the item in the way are of
	// different kinds, and kinds that differ never replace — replacing a
	// folder with a file would tombstone its subtree in one write, and
	// replacing a file with a folder is not an edit of that file.
	CodeKindMismatch Code = "file.kind_mismatch"
	// CodeMoveIntoSelf: a directory would be moved into itself or into one
	// of its own descendants.
	CodeMoveIntoSelf Code = "file.move_into_self"
	// CodeTreeBounds: the change would stand a directory more than 255
	// parents from the root, or join a record to a path over 4096 bytes.
	// Both bounds are the moved or created subtree's and not the named
	// record's, so they are caught in the pre-flight rather than at the
	// seal.
	CodeTreeBounds    Code = "file.tree_bounds"
	CodeSourceChanged Code = "file.source_changed"
	// CodeSourceIsVault: the call named Enfold's own place (APP.md §3, the
	// outside review of 2026-09-13) — a source of an add or a replace, the
	// destination of an extract, or a drag's staging root that is the data
	// folder, lies inside it, stands above it, or is the vault file kept
	// elsewhere. A page under someone else's control could otherwise have
	// the core copy vault.eks into an archive that page can read and
	// extract, and the keystore's lock leaves the file readable by design
	// (keystore/lock_windows.go), so the refusal is the core's. The whole
	// call is refused, never one item of it: this is not an outcome the
	// rest of a batch is written around. "Enfold's own folder and the vault
	// file are not yours to put in an archive, or to write over."
	CodeSourceIsVault Code = "archive.source_is_vault"
	// The two refusals of an extract's destination (APP.md §3, ruled
	// 2026-09-10). R20 holds Windows' rules on the way in, so the name
	// itself fits a Windows volume; what cannot be known beforehand is the
	// path's whole length and the volume's own limit (an SMB share, an
	// exFAT stick), and only the destination's refusal says so.
	// CodeFileNameRefused: the final name — a file's on placement, or a
	// directory's on its creation, whose subtree is then reported once for
	// its top — was refused: the outcome `name_refused`, and the page
	// offers Shorten, Rename… and Skip. "The destination cannot take a name
	// this long."
	CodeFileNameRefused Code = "file.name_refused"
	// CodeDestinationLink: a directory of the extracted tree would be
	// entered and the thing standing in its place is a reparse point — a
	// junction or a symbolic link — so entering it would write outside the
	// destination the user chose, and possibly into the data folder (APP.md
	// §3, the outside review of 2026-09-13). The item fails and its whole
	// subtree goes with it, reported once for its top, as a refused
	// directory's is. A new code rather than file.kind_mismatch, whose copy
	// is about a file and a folder replacing one another inside the archive
	// and would say nothing true here. "A link stands where this folder
	// would go. An extract never follows one out of its destination."
	CodeDestinationLink Code = "file.destination_link"
	// CodeFilePathRefused: the temporary — a fixed short name in the same
	// folder — was refused, so the path and not the leaf is the problem
	// and no name helps — the outcome `path_refused`, Skip and Skip all
	// like it. "The folder's path is too long for this destination." The
	// destination root's own refusal is the operation's error under this
	// code, before any outcome.
	CodeFilePathRefused Code = "file.path_refused"
	CodeContentHash     Code = "file.content_hash"
	CodeNoSpace         Code = "archive.no_space"
	CodeDictInUse       Code = "archive.dictionary_in_use"
	CodeOpNotFound      Code = "op.not_found"
	CodeOpCancelled     Code = "op.cancelled"
	// CodeOpCommitting: the cancel arrived after the writing was done and
	// the commit had been entered, which runs under a context no cancel
	// reaches. The change is being published and the operation's result will
	// say so, so the cancel is refused rather than answered as if it had
	// worked (the outside audit of 2026-09-09). "The operation is already
	// being saved; it will finish."
	CodeOpCommitting Code = "op.committing"
	CodeOpRunning    Code = "op.in_progress"
	CodeTooSlow      Code = "op.too_slow_for_session"
	// CodeReclaimIncomplete: a move commit of a reclaim failed, the one the
	// core runs after an edit or the user's Reclaim space. What committed
	// stays committed; the reclaim's own operation ends with this. A failure
	// is not a cancel and holds nothing off, but the core takes the run up
	// again by itself only after a later commit whose plan the cheap rule
	// passes (ops.go reclaimRule); a larger run waits for the user's
	// Reclaim space (APP.md §2.3). "Saved. Reclaiming space did not finish."
	CodeReclaimIncomplete Code = "archive.reclaim_incomplete"
	// CodeNothingToReclaim: *Reclaim space* was asked for and the archive's
	// last plan, made at its current state and walked to its end, says no
	// move would give the file system anything back (APP.md §2.3, ops.go
	// ReclaimSpace). Only Compact reaches what unused space there is.
	CodeNothingToReclaim Code = "archive.nothing_to_reclaim"
	// CodeCompactNoSpace: the drive the archive is on has less free space
	// than the compaction's fresh copy needs, about the file's size less its
	// unused space (FORMAT.md R33; ops.go Compact, ruled 2026-11-04). The
	// error carries Needed, Free and Volume, so the page can say "needs
	// about 45 GB free on D:; 12 GB is free".
	CodeCompactNoSpace Code = "archive.compact_no_space"

	// The drag out of the window (APP.md §3, dragout.go). CodeDragUnsupported:
	// OLE could not be initialised on the window's thread, or this is not
	// Windows, so no native drag can run; CodeDragBusy: a drag is already
	// running, and two cannot run at once in one process.
	CodeDragUnsupported Code = "drag.unsupported"
	CodeDragBusy        Code = "drag.busy"

	CodeParams Code = "params"
	CodeIO     Code = "io"
	// CodeSweptPlace: a vault, a backup or an archive was to be kept at a
	// place Enfold clears by itself: the WebView2 profile, the drag-out
	// staging root, or a file Enfold rewrites in its data folder (swept.go;
	// APP.md §3, ruled 2026-12-12). Refused before any gate, and nothing is
	// created. "Enfold clears out that place by itself, so a file kept there
	// would be lost."
	CodeSweptPlace Code = "swept_place"
)

// Error is the one error type a service returns. Error() is the code and
// nothing else, so no prose from a lower layer reaches the WebView
// (Wails ships Error() before any marshaller runs).
type Error struct {
	Code    Code   `json:"code"`
	Retries *int   `json:"retries,omitempty"` // token.pin: attempts left
	Slot    string `json:"slot,omitempty"`    // token.slot_occupied: the slot, as text
	// Path: archive.open_elsewhere, the file the archive is already open
	// from. The one datum that code's copy needs, carried the way Retries
	// and Slot are — a path the user themselves named a copy of, never a
	// path of Enfold's own.
	Path string `json:"path,omitempty"`
	// Needed, Free and Volume: archive.compact_no_space, the bytes the
	// compaction's fresh copy needs, the bytes free on the drive, and the
	// drive as Windows names it ("D:"), measured as the refusal was made.
	// Free is a pointer, as Retries is, so a drive with nothing free — the
	// very case the refusal is for — still sends "free": 0 while every other
	// code sends no such field.
	Needed uint64  `json:"needed,omitempty"`
	Free   *uint64 `json:"free,omitempty"`
	Volume string  `json:"volume,omitempty"`
}

func (e *Error) Error() string { return string(e.Code) }

// Is lets errors.Is(err, &Error{Code: c}) match on the code alone.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

func coded(c Code) *Error { return &Error{Code: c} }

// ErrOpCommitting is what a cancel meets once the operation has entered its
// commit (ops.go CancelOp); classify maps it to CodeOpCommitting.
var ErrOpCommitting = errors.New("app: the operation is already being saved")

// classify turns any error of the lower layers into an *Error. It is the
// only path an error takes to a service's return value or an event.
func classify(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	var pe *TokenPINError
	if errors.As(err, &pe) {
		n := pe.Retries
		return &Error{Code: CodeTokenPIN, Retries: &n}
	}
	var oe *TokenOccupiedError
	if errors.As(err, &oe) {
		return &Error{Code: CodeTokenOccupied, Slot: oe.Slot.String()}
	}
	for _, m := range classifyTable {
		if errors.Is(err, m.err) {
			return coded(m.code)
		}
	}
	// A volume's refusal of a path reaching here bare — the destination
	// root of an extract, which is the operation's error before any outcome
	// (APP.md §3) — is the path's, since nothing marked it as a name's.
	if refusedByVolume(err) {
		return coded(CodeFilePathRefused)
	}
	return coded(CodeInternal)
}

// classifyTable is checked in order: the more specific sentinel first
// where two can match the same chain.
var classifyTable = []struct {
	err  error
	code Code
}{
	// Token (app-side sentinels; the piv adapter wraps into these).
	{ErrTokenNoService, CodeTokenNoService},
	{ErrTokenNoReader, CodeTokenNoReader},
	{ErrTokenNoCard, CodeTokenNoCard},
	{ErrTokenReset, CodeTokenNoCard}, // a reset the flow could not heal: the key is as good as gone
	{ErrTokenBusy, CodeTokenBusy},
	{ErrTokenNoPIV, CodeTokenNoPIV},
	{ErrTokenUnsupported, CodeTokenUnsupport},
	{ErrTokenNoKey, CodeTokenNoKey},
	{ErrTokenNotUsable, CodeTokenNotUsable},
	{ErrTokenPINBlocked, CodeTokenPINBlocked},
	{ErrTokenPINRequired, CodeTokenPINAgain},
	{ErrTokenTouch, CodeTokenTouch},
	{ErrTokenTooMany, CodeTokenTooMany},
	{ErrTokenResetFailed, CodeTokenReset},
	{ErrTokenFull, CodeTokenFull},
	{ErrTokenNoProtectedKey, CodeTokenNoMgmtKey},
	{ErrTokenManagementKey, CodeTokenMgmtKey},
	{ErrTokenCancelled, CodeCancelled},
	{ErrTokenCannotMake, CodeTokenCannotMake},
	{ErrTokenGeneratedUnusable, CodeTokenCannotMake},
	// An answer that is not 48 bytes did not open the vault, as a wrong
	// answer does not (keystore.ErrAuth); it is never "firmware too old"
	// (FORMAT Revision 3). The proof words it as token.proof (proveKey).
	{ErrTokenBadAnswer, CodeAuth},

	// Operations. The reclaim's wrap stands before the archive's sentinels
	// it carries inside: the outcome is the run's, the cause is the log's.
	// The two refusals of an extract are wraps the same way: extractFile
	// marks which step the volume refused, and the code is the mark's.
	{ErrOpCommitting, CodeOpCommitting},
	{errReclaimIncomplete, CodeReclaimIncomplete},
	{errNameRefused, CodeFileNameRefused},
	{errPathRefused, CodeFilePathRefused},

	// Keystore.
	{keystore.ErrIndeterminate, CodeIndeterminate},
	{keystore.ErrConflict, CodeConflict},
	{keystore.ErrBusy, CodeVaultBusy},
	{keystore.ErrTampered, CodeVaultTampered},
	{keystore.ErrStale, CodeVaultStale},
	{keystore.ErrPasswordRequired, CodePasswordNeeded},
	{keystore.ErrNoSlot, CodeNoSlot},
	{keystore.ErrVerifier, CodeAuth},
	{keystore.ErrAuth, CodeAuth},
	{keystore.ErrInvariant, CodeInvariant},
	{keystore.ErrPolicy, CodeSlotPolicy},
	{keystore.ErrFull, CodeSlotsFull},
	{keystore.ErrDuplicate, CodeDuplicateSlot},
	{keystore.ErrNoRecoverySlot, CodeNoRecoverySlot},
	{keystore.ErrNotFound, CodeSlotNotFound},
	{keystore.ErrForeign, CodeNotThisVault},
	{keystore.ErrEscrowMissing, CodeEscrowMissing},
	{keystore.ErrEscrowMismatch, CodeEscrowMismatch},
	{keystore.ErrClosed, CodeVaultLocked},
	{keystore.ErrParams, CodeParams},

	// Archive.
	{archive.ErrIndeterminate, CodeIndeterminate},
	{archive.ErrKey, CodeArchiveKey},
	{archive.ErrReadOnly, CodeArchiveReadOnly},
	{archive.ErrBusy, CodeArchiveBusy},
	{archive.ErrTxOpen, CodeArchiveDirty},
	{archive.ErrExists, CodeFileExists},
	{archive.ErrNotFound, CodeFileNotFound},
	{archive.ErrMoveIntoSelf, CodeMoveIntoSelf},
	{archive.ErrTreeBounds, CodeTreeBounds},
	{archive.ErrKindMismatch, CodeKindMismatch},
	{archive.ErrSourceChanged, CodeSourceChanged},
	{archive.ErrContentHash, CodeContentHash},
	{archive.ErrDictInUse, CodeDictInUse},
	{archive.ErrNoSpace, CodeNoSpace},
	{archive.ErrClosed, CodeArchiveNotOpen},
	{archive.ErrParams, CodeParams},
	{archive.ErrInternal, CodeInternal},

	// Format and kdf.
	{format.ErrInvalid, CodeArchiveInvalid},
	{format.ErrTruncated, CodeArchiveInvalid},
	{kdf.ErrParams, CodeParams},

	// The file system, when a path the user gave is the problem. An
	// O_EXCL refusal reaches here only from a create (archive.ErrExists,
	// a file inside an archive, is matched above).
	{fs.ErrExist, CodeArchiveExists},
	{fs.ErrNotExist, CodeFileNotFound},
	{fs.ErrPermission, CodeIO},
}

// internalf logs the original and returns the internal code.
func (c *Core) internalf(op string, err error) *Error {
	c.log("%s: %v", op, err)
	return coded(CodeInternal)
}

// fail classifies and logs.
func (c *Core) fail(op string, err error) *Error {
	if err == nil {
		return nil
	}
	e := classify(err)
	if e.Code == CodeInternal {
		c.log("%s: %v", op, err)
	}
	return e
}

func paramsf(format string, a ...any) *Error {
	_ = fmt.Sprintf(format, a...) // the text stays core-side; only the code travels
	return coded(CodeParams)
}
