package app

// The view structs that cross into the WebView. Nothing here carries a key,
// an offset, a generation or a wrapped blob; ids are hex strings; times are
// Unix seconds (APP.md §3).

// VaultState is the session's state.
type VaultState string

const (
	StateNone      VaultState = "none"      // no vault configured yet
	StateLocked    VaultState = "locked"    // keys not in memory
	StateUnlocking VaultState = "unlocking" // a ceremony is running
	StateReleasing VaultState = "releasing" // a ceremony is ending; the card is being released
	StateUnlocked  VaultState = "unlocked"
	StateBroken    VaultState = "broken" // a commit's outcome is unknown; Reopen
	StateBusy      VaultState = "busy"   // the vault file is open in another process
)

// VaultStatus is the whole state the frontend renders from; every field is
// safe to show.
type VaultStatus struct {
	Seq            uint64     `json:"seq"`
	State          VaultState `json:"state"`
	Path           string     `json:"path"`
	DisplayName    string     `json:"displayName"`
	LastUnlockedAt int64      `json:"lastUnlockedAt"`
	LocksAt        int64      `json:"locksAt"`    // idle deadline, 0 when locked
	AbsoluteAt     int64      `json:"absoluteAt"` // absolute deadline, 0 when locked
	// IdleEffectiveMinutes and AbsoluteEffectiveMinutes are the timeouts
	// the session runs on — the registry's minutes as timeouts() clamps
	// them, not as stored (Settings.IdleMinutes, 0 = default) — so that the
	// foot and the tray say the core's number rather than each re-deriving
	// its rule (ruled 2026-10-17). 0 while not unlocked: only an unlocked
	// vault's registry is read.
	IdleEffectiveMinutes     int   `json:"idleEffectiveMinutes"`
	AbsoluteEffectiveMinutes int   `json:"absoluteEffectiveMinutes"`
	ModifiedAt               int64 `json:"modifiedAt"` // the keystore's own date (R35)
	// Entangled is the slot region header's switch (FORMAT.md §6, §18.1):
	// the vault's password, not a slot's, and a plaintext fact the lock
	// screen has while Locked.
	Entangled bool `json:"entangled"`
	// VaultFileSize is the vault file's own size, for the Archives header
	// line (APP.md §13).
	VaultFileSize uint64 `json:"vaultFileSize"`
	Tampered      bool   `json:"tampered"`
	// TamperedReason names which check said so: vault.tampered_hash (the
	// slot region does not match the registry, R25) or
	// vault.tampered_generation (the slot region and the superblock do not
	// belong together, FORMAT.md §6.2).
	TamperedReason Code           `json:"tamperedReason,omitempty"`
	Warnings       []Code         `json:"warnings"`
	Ceremony       *CeremonyState `json:"ceremony,omitempty"`
	Ops            []OpView       `json:"ops"`
	OpenArchives   int            `json:"openArchives"`
	// Opened names the archives this process holds open, sorted by name
	// (APP.md 2.3): after a lock each is still decrypted and its page
	// still saves, so the lock screen and the banners name them rather
	// than count them (direction 9, 2026-10-18). Never null. OpenArchives
	// stays, the count the foot and the tray already read.
	Opened          []ArchiveRef `json:"opened"`
	HasPasswordSlot bool         `json:"hasPasswordSlot"`
	HasHardwareSlot bool         `json:"hasHardwareSlot"`
	// PendingTouch: a cancelled ceremony's key call is still answering —
	// the key waits for a touch — and an unlock can pick it up (§2.2).
	PendingTouch bool `json:"pendingTouch"`
	// Note is the quiet line the lock screen carries from a ceremony that
	// has already ended: token.password_deadline, the five minutes from
	// the touch running out with the vault's password not given (§2.2).
	// The next ceremony clears it.
	Note            Code   `json:"note,omitempty"`
	SetupNeeded     bool   `json:"setupNeeded"`     // only a recovery slot: FinishSetup is the one action
	DefaultPath     string `json:"defaultPath"`     // where the vault lives unless kept elsewhere
	MissingPath     string `json:"missingPath"`     // a configured vault that could not be opened at start
	KeptElsewhere   bool   `json:"keptElsewhere"`   // the vault is not at DefaultPath (the override is set)
	RetiredCopies   int    `json:"retiredCopies"`   // vault-replaced-*.eks files in the data folder
	RetiredPath     string `json:"retiredPath"`     // the newest of them
	Damaged         bool   `json:"damaged"`         // MissingPath is there and not a keystore: the rebuild of APP.md §2.1 applies
	DamagedCopyPath string `json:"damagedCopyPath"` // the newest vault-damaged-*.eks kept for salvage
	// RetireOwed: the vault file still holds a state, or a piece of one,
	// that a reader of the live state does not need (FORMAT.md R41), read
	// from the file's own bytes and cached, so it is known while Locked. The
	// import's confirmation reads it: the dated copy an import keeps of the
	// vault it replaces then still opens with what the owed change withdrew.
	RetireOwed bool `json:"retireOwed"`
}

// ArchiveRef is an open archive as the lock screen and the banners name
// it: its id and the registry's trusted name (FORMAT.md 7.4) the archive
// was opened under, renames included.
type ArchiveRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BackupStatus is the Vault page's backup line (APP.md 13, direction 9):
// how the vault kept here stands against its last backup. At is
// LastExportAt's answer — 0 for never — and like it is local and
// unauthenticated, so it words the line and gates nothing. The counts are
// read from an unlocked registry alone and are 0 while Locked, Tampered
// or with no vault: Archives is the records not forgotten (hidden ones
// included, since a backup holds their keys too); Missing is those created
// after At, every one when At is 0; Rekeyed is, over the records the
// backup does hold, those with a key version created after At — an
// archive whose current key the backup lacks, counted once however many
// times it was re-keyed since. modified_at is never the measure: every save
// moves it, and a line keyed to it would never be current.
type BackupStatus struct {
	At       int64 `json:"at"`
	Archives int   `json:"archives"`
	Missing  int   `json:"missing"`
	Rekeyed  int   `json:"rekeyed"`
	// VaultRekeyed: the vault was re-keyed after the last backup recorded
	// here (its stamp's generation, when it has one, is below the vault's),
	// so adopting that backup would continue at a key a re-key retired.
	// KeysReplaced: none of the recovery keys that backup holds is still one
	// of this vault's, so it opens only with keys the user was told to
	// destroy. Both read only while Unlocked and not Tampered, as the counts
	// are; a stamp written before the two facts existed claims neither.
	VaultRekeyed bool `json:"vaultRekeyed"`
	KeysReplaced bool `json:"keysReplaced"`
}

// CheckReport is what one presence pass found, which the Archives page's
// *Find missing files* says as its line when the pass ends — "Checked 3
// archives · all files present" (APP.md §13, direction 4). Probed is the
// records whose path the pass measured: only a path on a local fixed volume
// is ever probed, and one that went over its budget was not measured, so
// neither counts. Missing is those of them found absent. A record the pass
// left unmeasured is in neither figure, which is why the line counts
// archives checked and not archives listed.
type CheckReport struct {
	Probed  int `json:"probed"`
	Missing int `json:"missing"`
}

// CeremonyStep is where the unlock or enrollment ceremony is.
type CeremonyStep string

const (
	StepWaitingForKey CeremonyStep = "waiting_for_key"
	StepTwoKeys       CeremonyStep = "two_keys"
	StepProbing       CeremonyStep = "probing"
	StepNoMatch       CeremonyStep = "no_match"
	StepBusy          CeremonyStep = "busy"
	StepPassword      CeremonyStep = "password"
	StepPIN           CeremonyStep = "pin"
	StepTouch         CeremonyStep = "touch"
	StepBlocked       CeremonyStep = "blocked"
	StepDeriving      CeremonyStep = "deriving"
	StepManagementKey CeremonyStep = "management_key"
	StepRecovery      CeremonyStep = "recovery"
	StepRecords       CeremonyStep = "records"
	StepSwapKey       CeremonyStep = "swap_key"
	StepReleasing     CeremonyStep = "releasing"
	StepDone          CeremonyStep = "done"
	StepFailed        CeremonyStep = "failed"
	// StepKeepKey: a replacement shows a new recovery key, its one-time URL
	// in SlotLabel and its ID in RecoveryID, and the prompt of kind kept
	// waits for the user to have kept it (APP.md §13, ruled 2026-10-27).
	StepKeepKey CeremonyStep = "keep_key"
	// StepConfirm: the prompt of kind confirm waits for the replacement's
	// one confirmation before its commit (ruled 2026-10-27, R-B).
	StepConfirm CeremonyStep = "confirm"
)

// CeremonyState is the ceremony as the panel shows it.
type CeremonyState struct {
	Seq  uint64 `json:"seq"`
	Kind string `json:"kind"` // unlock | create | enroll | remove | rotate | export | import | setup | verify | reveal | records | entangle | password | replace | toToken | rename
	// Method is the way in this ceremony took: token | password | recovery.
	// The lock screen's wording follows the way in chosen, not whether a
	// secret was asked — with the vault's password on, a token unlock asks
	// for one too (APP.md §2.2, §13).
	Method    string       `json:"method,omitempty"`
	Step      CeremonyStep `json:"step"`
	PromptID  string       `json:"promptId,omitempty"`
	Choose    bool         `json:"choose"` // the prompt asks for a new secret (create, enrol), not an existing one
	SlotLabel string       `json:"slotLabel,omitempty"`
	// RecoveryID is the recovery key's ID at StepRecovery, XXXX-XXXX
	// (FORMAT.md §18.4): the sheet the digits belong to.
	RecoveryID   string `json:"recoveryId,omitempty"`
	Retries      int    `json:"retries"`
	RetriesKnown bool   `json:"retriesKnown"`
	Verified     bool   `json:"verified"`
	ReaderCount  int    `json:"readerCount"`
	N            int    `json:"n"` // touch ordinal on this token handle
	PINAsked     bool   `json:"pinAsked"`
	Error        Code   `json:"error,omitempty"`
	// SwapKey: the labels involved. At swap_key, Error is a note and never
	// a failure: vault.duplicate_slot says the YubiKey inserted already
	// unlocks the vault, as the unlock method RemoveLabel names, and is
	// waited out until it leaves (enrollToken, waitOutEnrolled; APP.md §3
	// Keys, ruled 2026-11-06); without it, RemoveLabel is the YubiKey that
	// proved, to be taken out. InsertLabel is also, on every state of a
	// rename to the default, the one YubiKey that may prove it (BeginRename).
	RemoveLabel string `json:"removeLabel,omitempty"`
	InsertLabel string `json:"insertLabel,omitempty"`
	// Verify, at Done: how many archives the backup's registry names.
	Archives int `json:"archives"`
	// Rekey: the act re-keys the vault in the same commit as its own change
	// (a removal, a password change, turning the password on, a replacement,
	// the switch to a YubiKey), from its first event on, so that the panel's
	// end says both. False for kind rotate, which is the re-key itself.
	Rekey bool `json:"rekey"`
	// KeepPassword, kind toToken only, from its first event on: the vault's
	// password goes on with the YubiKey in the same words, typed once as the
	// proof; false, a new password is chosen in the second half's first view
	// (APP.md §13, ruled 2026-11-07). The proof's lead line and the end's
	// first line follow it.
	KeepPassword bool `json:"keepPassword,omitempty"`
	// Generated: the key this act enrols, or was enrolling, is one Enfold
	// generated on the YubiKey in this unlock — in this act, or in an earlier
	// one that ended without enrolling it and whose key this act reused — so
	// every end that follows short of Done, a cancel and a failure included,
	// can say that the key stays on the YubiKey, unused, in one of its slots.
	// A key adopted from the YubiKey (an adoptable key in 9d or 82 to 95,
	// FORMAT Revision 3) otherwise does not set it.
	Generated bool `json:"generated,omitempty"`
	// WillGenerate: Enfold is about to make a key on the YubiKey the act is
	// reading, so the PIN's step carries the line that says so (FORMAT
	// Revision 3, the owner's ruling 4 of 2026-12-07; APP.md §6). Cleared at
	// the top of every card the act reads, since it speaks of one card, and
	// as soon as Generate returns, whatever it returns, so that a PIN asked
	// again later never says a key is about to be made.
	WillGenerate bool `json:"willGenerate,omitempty"`
	// Phase, once the proof has passed: "commit" while the act's change and
	// the commit that retires the losing copy are written, "backup" while
	// the backup it was asked for is (APP.md §13). Empty during the proof.
	Phase string `json:"phase,omitempty"`
	// Without: the hex recipient ID of the YubiKey a re-keying removal takes
	// away, which its proof does not ask for: the wait's line leaves it out,
	// and it does not count as a YubiKey to prove with. Empty for every other
	// act, a password's removal included (the password removed proves it).
	Without string `json:"without,omitempty"`
	// BackedUp: the backup the act was asked for is written, after its
	// change; the page shows the export's done line when the dialog closes.
	BackedUp bool `json:"backedUp"`
	// BackupError: why that backup was not written, the change standing;
	// vault.retire_owed when it was not taken because the act's retirement
	// did not land; the act still ends Done, and its end says so.
	BackupError Code `json:"backupError,omitempty"`
	// RetireError: why the retirement of the file's earlier state did not
	// land, the change standing (FORMAT R41); the act still ends Done, its
	// end says so, vault.retire_owed stands, and nothing that writes a
	// record or a secret, and no backup, lands until it does (the barrier),
	// each such mutation and the next unlock trying to finish it first.
	RetireError Code `json:"retireError,omitempty"`
	// RetireRemnant, with RetireError: what the retirement left is earlier
	// registry ciphertext alone, in space no superblock names (FORMAT R41's
	// fourth clause): no copy of the file opens with the method the act
	// withdrew, and the end's bar says so in its own words.
	RetireRemnant bool `json:"retireRemnant,omitempty"`
	// KeepIndex and KeepCount, at StepKeepKey: which of the new recovery
	// keys a replacement shows (from 1) and how many it makes.
	KeepIndex int `json:"keepIndex"`
	KeepCount int `json:"keepCount"`
	// OldIDs, from a replacement's first StepKeepKey on: the IDs of the
	// recovery keys it replaces, in the order the new ones are shown (the
	// new key at KeepIndex replaces OldIDs[KeepIndex-1]). NewIDs: the new
	// keys' IDs, each from the step that shows it; both stand in the final
	// state, the receipt of the end (FORMAT.md §18.4).
	OldIDs []string `json:"oldIds,omitempty"`
	NewIDs []string `json:"newIds,omitempty"`
	// After, from Done on: what the act left committed, read from the
	// handle's plaintext slots and header once its commits have landed
	// (landChange), so that the end's next step is decided by the vault as
	// it now is and never by a slot list the page read before (the outside
	// review's second reading, finding 7). Nil for the acts that write no
	// slot (the reveal, the inspection, an export).
	After *AfterFacts `json:"after,omitempty"`
}

// AfterFacts is what an act left committed, for its end's next step.
type AfterFacts struct {
	RecoveryIDs []string `json:"recoveryIds"` // the active recovery slots' IDs, as the cards show them (recoveryID)
	Entangled   bool     `json:"entangled"`   // the slot region header's switch
	SetupNeeded bool     `json:"setupNeeded"` // every active method a recovery key (setupNeededLocked)
}

// Reader is a PC/SC reader that looks like a YubiKey.
type Reader struct {
	Name string `json:"name"`
}

// TextPreview is a text file's head for the preview pane.
type TextPreview struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// SlotView describes a way to unlock. Whether a hardware slot needs the
// vault's password is not a slot fact since Revision 2 — it is
// VaultStatus.Entangled — and every recovery slot has its kept key from the
// commit that made it (FORMAT R38), so neither is on the view.
type SlotView struct {
	RecipientID string `json:"recipientId"`
	Type        string `json:"type"` // hardware | password | recovery
	Label       string `json:"label"`
	CreatedAt   int64  `json:"createdAt"`
	// RecoveryID is the key's ID, XXXX-XXXX, on recovery slots only
	// (FORMAT.md §18.4): it catches the wrong sheet before a digit is typed.
	RecoveryID string `json:"recoveryId,omitempty"`
	Removable  bool   `json:"removable"` // the invariant would still hold without it (keystore.Removable)
}

// EntangledState is the Keys page's row for the vault's password (APP.md
// §13): whether the switch is on, and whether it could be turned on at all.
type EntangledState struct {
	On        bool `json:"on"`
	CanEnable bool `json:"canEnable"`
	Reason    Code `json:"reason,omitempty"` // vault.invariant when CanEnable is false
	// HasHardware: an active YubiKey is among the vault's unlock methods;
	// HasStandalone: an active standalone password is. The row's words for a
	// vault with no YubiKey, and the greying of Turn on… and Change… there,
	// follow them (APP.md §13, ruled 2026-11-07). Known while Locked too.
	HasHardware   bool `json:"hasHardware,omitempty"`
	HasStandalone bool `json:"hasStandalone,omitempty"`
	// CanSwitch: Switch to a YubiKey… could begin now
	// (keystore.CanTradePassword, from the cached facts, on an unlocked vault
	// that is not tampered); SwitchReason, when it cannot on a vault with a
	// standalone password, the first reason in the order the page ranks them:
	// vault.tampered, vault.no_recovery_slot (add a recovery key first),
	// vault.slot_policy (a second password). Empty on a vault with no standalone
	// password, where the command is not drawn, and while Locked.
	CanSwitch    bool `json:"canSwitch,omitempty"`
	SwitchReason Code `json:"switchReason,omitempty"`
}

// ArchiveSummary is a row of the archives list, from the registry plus
// what the core knows about open archives.
type ArchiveSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	StoredSize    uint64 `json:"storedSize"`
	LastWrittenAt int64  `json:"lastWrittenAt"`
	KeyVersion    int    `json:"keyVersion"`
	Open          bool   `json:"open"`
	ReceiptOwed   bool   `json:"receiptOwed"`
	// Method is how the archive is compressed — store | fastest | normal |
	// better | best — read from the record's policy (FORMAT.md §7.1 bits
	// 2–5) and followed by every writer of it.
	Method     string `json:"method"`
	Hidden     bool   `json:"hidden"`
	HashBehind uint64 `json:"hashBehind"` // commits since the hash was refreshed
	Note       Code   `json:"note,omitempty"`
	// Description is the record's own second line and ForgottenAt is zero
	// unless the record was forgotten, in which case it is the modified_at
	// of the write that forgot it (FORMAT.md §7.1, §18.2; APP.md §13).
	Description string `json:"description,omitempty"`
	ForgottenAt int64  `json:"forgottenAt"`
	// For open archives only.
	Files     int    `json:"files"`
	FreeSpace uint64 `json:"freeSpace"`
	State     string `json:"state,omitempty"` // open | compacting | needs_reopen
	// Reclaim and CompactNeeds are ArchiveStat's (below), for an open
	// archive only: nil and 0 for a closed one, whose figures need the index
	// and so the key, and while it compacts or needs a reopen.
	Reclaim      *ReclaimView `json:"reclaim"`
	CompactNeeds uint64       `json:"compactNeeds"`
}

// ReclaimView is the last dry run of the in-place run (FORMAT.md R40) made
// for an open archive, after the commit that changed it and off that
// commit's own call (APP.md §2.3 "Space comes back"). Back is the bytes the
// whole run would give the file system back and Move the ciphertext it
// would copy to do so. Complete says the dry run walked the run to its end:
// one longer than the walk's bounds is answered for what was walked, which
// is a floor and not an answer, and the page then shows no in-place figure
// rather than a low one. AtSeq is the ArchiveStat.Seq the plan was made at:
// a figure whose AtSeq is behind Seq is from before the last change and is
// pending — a fresh plan is on its way. What only Compact reaches is
// FreeSpace less Back. Nothing of it is kept in the registry.
type ReclaimView struct {
	Back     uint64 `json:"back"`
	Move     uint64 `json:"move"`
	Complete bool   `json:"complete"`
	AtSeq    uint64 `json:"atSeq"`
}

// VersionView is one key version of an archive record (FORMAT.md §7.2), for
// the details modal: a key, never a snapshot, and never the key itself.
type VersionView struct {
	KID       string `json:"kid"`
	CreatedAt int64  `json:"createdAt"`
	RetiredAt int64  `json:"retiredAt"`
	State     string `json:"state"` // current | retired
}

// ArchiveDetails is one registry record read whole (APP.md §13): hex strings
// for ids and hashes, Unix seconds for times, the policy as named booleans.
// It carries no wrapped_archive_key, no nonce and no offset, so §1's boundary
// holds.
type ArchiveDetails struct {
	ArchiveID             string `json:"archiveId"`
	Name                  string `json:"name"`
	Description           string `json:"description"`
	CreatedAt             int64  `json:"createdAt"`
	LastPath              string `json:"lastPath"`
	CurrentKID            string `json:"currentKid"`
	Revision              uint64 `json:"revision"`
	LastWriter            string `json:"lastWriter"`
	LastSeq               uint64 `json:"lastSeq"`
	HashAtSeq             uint64 `json:"hashAtSeq"`
	LastCiphertextHash    string `json:"lastCiphertextHash"`
	LastStoredSize        uint64 `json:"lastStoredSize"`
	LastWrittenAt         int64  `json:"lastWrittenAt"`
	ForgottenAt           int64  `json:"forgottenAt"`
	AlwaysRequireFullAuth bool   `json:"alwaysRequireFullAuth"`
	Hidden                bool   `json:"hidden"`
	// Method is the compression the archive was created with — store |
	// fastest | normal | better | best (FORMAT.md §7.1 bits 2–5).
	Method   string        `json:"method"`
	Versions []VersionView `json:"versions"`
}

// Difference is one field an incoming record holds differently: the local
// value is kept and the row says what the other vault had (APP.md §13).
type Difference struct {
	Field  string `json:"field"`  // name | description | policy
	Theirs string `json:"theirs"` // rendered for display only
}

// IncomingRecord is one row of a merge's checklist (APP.md §13). Action is
// what ticking it would do; Ticked is the default.
type IncomingRecord struct {
	ArchiveID   string       `json:"archiveId"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	CreatedAt   int64        `json:"createdAt"`
	Versions    int          `json:"versions"` // key versions the incoming record holds
	Action      string       `json:"action"`   // skip | version | add | forgotten
	ForgottenAt int64        `json:"forgottenAt"`
	Differs     []Difference `json:"differs"`
	Ticked      bool         `json:"ticked"`
}

// IncomingFile is what a merge handle offers (APP.md §13): the checklist's
// rows and one fact about the file they came from, which belongs to the set
// rather than to any row. Tampered is that file's own R25 verdict — its slot
// region does not match the hash its authenticated registry carries
// (FORMAT.md R25). The rows stand: every field of them comes from that
// registry, which its own AEAD vouched for, and what R25 guards — the slot
// records' public keys, which a rotation wraps the next VMK to — is nothing a
// merge uses (a recovery slot the file is opened through by its own key is
// checked by its own AAD). The file itself is not fit to be kept or trusted
// as a backup, and the dialog says so above the list.
type IncomingFile struct {
	Records  []IncomingRecord `json:"records"`
	Tampered bool             `json:"tampered"`
}

// ArchivesChanged is the payload of EventArchivesChanged: the names the
// purge dropped, empty on every other change (APP.md §13).
type ArchivesChanged struct {
	Purged []string `json:"purged"`
}

// ArchiveStat is the open archive's status strip. There is no Dirty, no
// CapAt and no SessionAlive since 2026-09-09 — every operation is its own
// transaction, so the archive is clean between them — and no ExpiresAt since
// 2026-09-10: an open archive has no timeout of its own, so there is no
// deadline to show (APP.md §2.3, DESIGN.md §10).
type ArchiveStat struct {
	Seq   uint64 `json:"seq"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  uint64 `json:"size"`
	Files int    `json:"files"`
	// Records counts live files and directories together, which is what
	// Extract all is greyed on: the file count alone cannot say whether the
	// tree holds anything (APP.md §3).
	Records      int    `json:"records"`
	FreeSpace    uint64 `json:"freeSpace"`
	KeyVersion   int    `json:"keyVersion"`
	LastSavedAt  int64  `json:"lastSavedAt"`
	State        string `json:"state"`
	ReceiptOwed  bool   `json:"receiptOwed"`
	CopyMismatch bool   `json:"copyMismatch"` // the file is not the copy the vault last saw
	// Reclaim is the in-place run's last dry run (ReclaimView), nil until
	// the first plan of this handle lands and while the archive compacts or
	// needs a reopen. A plan lands after the commit that called for it, so
	// the figure follows the change by a moment: archives.changed says when.
	Reclaim *ReclaimView `json:"reclaim"`
	// CompactNeeds is what a whole-file Compact needs free on the archive's
	// drive for its fresh copy: about Size less FreeSpace, the live data,
	// the index and the header (FORMAT.md R33). Compact is refused when the
	// drive has less (archive.compact_no_space); the page says the figure
	// beside the command before it is pressed. 0 while the archive compacts
	// or needs a reopen.
	CompactNeeds uint64 `json:"compactNeeds"`
}

// FileRow is one row of a page: one committed record, file or directory
// alike (APP.md §3). ID and ParentID are the record's own ids — 32 lowercase
// hex digits, the all-zero id being the root — Name is the record's own name
// and Path the joined one (FORMAT.md R20, R39). A directory's Size is the
// sum beneath it and its ModifiedAt the record's own. A row is committed or
// it is not listed: there is no pending word since 2026-09-09.
type FileRow struct {
	ID           string `json:"id"`
	ParentID     string `json:"parentId"`
	IsDir        bool   `json:"isDir"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Size         uint64 `json:"size"`
	Storage      string `json:"storage"` // raw | zstd | zstd+dict
	SavedPercent int    `json:"savedPercent"`
	ModifiedAt   int64  `json:"modifiedAt"`
}

// Crumb is one step of the breadcrumb: a directory's id and its name, the
// root's being the archive's own name (APP.md §3).
type Crumb struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Page is one screenful of one directory. Total counts that directory's
// children, not its subtree, and Crumbs is the chain from the root down to
// the folder shown, inclusive and never empty — the page draws the whole
// breadcrumb from it and takes no name from Stat.
type Page struct {
	Seq    uint64    `json:"seq"`
	Rows   []FileRow `json:"rows"`
	Total  int       `json:"total"`
	Crumbs []Crumb   `json:"crumbs"`
}

// ChildRef is one child of a directory as Children answers it (APP.md §3):
// the record's id and its kind, nothing else — enough for the header's
// tick and Ctrl+A to select the folder, and for a Delete's question to
// count files and folders apart when the selection reaches past the rows
// loaded, without a row rendered for each.
type ChildRef struct {
	ID    string `json:"id"`
	IsDir bool   `json:"isDir"`
}

// Collision is what CheckNames reports: the kind on both sides — what is
// being offered and what is in the way — so the dialog can say "Photos is a
// file here" and grey Replace whenever the two differ (APP.md §3).
type Collision struct {
	Name          string `json:"name"`  // the name as it was offered
	IsDir         bool   `json:"isDir"` // the kind offered: a name given with a trailing "/"
	Existing      string `json:"existing"`
	ExistingIsDir bool   `json:"existingIsDir"`
}

// FileOutcome is one record's result inside a batch operation. IsDir tells a
// directory's outcome from a file's: created (a directory record made) and
// entered (an existing one descended into) are a directory's, added and
// replaced a file's (APP.md §3). name_refused and path_refused are an
// extract's (ruled 2026-09-10): the destination would not take the final
// name — a file's or a directory's, whose subtree is then reported once,
// for its top — or the temporary's path, and the rest of the batch was
// written; Path is then the name that was refused.
//
// ID, Size and ModifiedAt are the archive copy's — the record's id as every
// other view spells it (32 lowercase hex digits), its plaintext size and its
// modified_at — set on every extract outcome, where the record is known
// before the first byte, and on an add's or a replace's where they are known
// as the item is written; zero where they are not. They are what lets the
// page re-issue an extract for the conflicts it was told about, and draw the
// compare list's archive side, without walking the tree (APP.md §3).
type FileOutcome struct {
	// Path is the file on disk — an add's source, an extract's destination,
	// the path actually written when a `names` entry renamed the record
	// for that extract — and Name the record's joined archive path.
	Path    string `json:"path"`
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Outcome string `json:"outcome"` // added | replaced | created | entered | skipped | extracted | conflict | name_refused | path_refused | failed
	Code    Code   `json:"code,omitempty"`
	// ID is the record's id, empty where the outcome has none yet (a source
	// an add refused or skipped, a folder it could not make).
	ID         string `json:"id,omitempty"`
	Size       uint64 `json:"size"`       // the archive copy's plaintext size; 0 for a directory
	ModifiedAt int64  `json:"modifiedAt"` // the archive copy's modified_at
	// Existing is the file that was in the way, on the conflict outcome of an
	// extract with the ask policy and on nothing else (APP.md §3, ruled
	// 2026-09-10): what the page shows in its Replace / Skip / Compare
	// dialogs before it re-issues the extract for the ids the user chose.
	Existing *ExistingFile `json:"existing,omitempty"`
}

// ExistingFile is the file already in the destination, as a stat taken after
// the collision was seen — by the cheap pre-check or by the exclusive
// create's refusal — says it. The stat decides nothing: nothing is ever
// placed over a file on a stat's word (APP.md §3).
type ExistingFile struct {
	Size       uint64 `json:"size"`
	ModifiedAt int64  `json:"modifiedAt"`
}

// OpView is a running or finished long operation. Kind is add | replace |
// extract | compact | reclaim | verify | rotate | dragout; reclaim is the in-place
// compaction the core runs itself after a commit, or after the last reader
// closes, when the plan would give the file system enough of the tail back
// (APP.md §2.3, FORMAT.md R40), and the strip shows it as Reclaiming space.
type OpView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	ArchiveID string `json:"archiveId,omitempty"`
	Done      uint64 `json:"done"`
	Total     uint64 `json:"total"`
	// Items is what the operation plans: the files an add, a replace or an
	// extract will write, known once the plan is made and zero before that
	// and for every operation without a count. It is what lets the strip say
	// "Adding 3 files" rather than a phase word — and "Adding 1 file", since
	// a count of one is singular wherever the page counts (APP.md §3).
	Items int `json:"items"`
	// DragItems is what a drag out carries: the records the gesture names,
	// files and folders alike, which is what the strip counts for it —
	// "Extracting 3 items" through all three of its phases (APP.md §3,
	// ruled 2026-09-11 after the first real drag). It is not Items: a
	// folder dragged out is one item and however many files the extraction
	// writes beneath it, and the strip's bar is still those files' bytes.
	// Zero for every other kind.
	DragItems int           `json:"dragItems"`
	Phase     string        `json:"phase"`
	StartedAt int64         `json:"startedAt"`
	Finished  bool          `json:"finished"`
	Error     Code          `json:"error,omitempty"`
	Results   []FileOutcome `json:"results,omitempty"`
	// Policy and Destination are an extract's — replace | skip | rename | ask,
	// and the folder it writes under — and empty for every other kind, so
	// that the conflict question is derived from the operation itself in the
	// store: it survives the page's remount across the lock scene and cannot
	// be lost to a race between the call's return and the operation's end
	// (APP.md §3).
	Policy      string `json:"policy,omitempty"`
	Destination string `json:"destination,omitempty"`
	// Returned is what a reclaim or a compaction gave the file system back
	// once it ended: the file's size before the run less its size after,
	// which is what the page says — "Reclaimed 1.2 GB", "Compacted Photos
	// 2024: 2.9 GB given back" — and is never the bytes it moved or wrote
	// (APP.md §2.3, direction 4). Zero for every other kind, for a run that
	// ended before its first commit, for a compaction that failed and for one
	// whose file did not come out smaller.
	Returned uint64 `json:"returned"`
	// Requested, Moved and Ended are a reclaim's, and zero for every other
	// kind (APP.md §2.3). Requested is true for the run the user started
	// (ReclaimSpace) and false for the one the core started itself after a
	// commit, so that the foot and the busy rule can tell them apart. Moved
	// is the ciphertext the run's commits have moved so far — Done is the
	// same figure with the copy in progress counted — and Returned is kept
	// current after every commit while the run goes on, so the foot can say
	// "1.1 GB back so far". Ended is why a run that was not cancelled and did
	// not fail stopped: finished — nothing more can move lower; guard — the
	// fresh plan no longer promised enough for what the moves cost (or a
	// quarantined hole stayed in the way); bound — the user's run moved
	// half again what its figure said it would. Empty while the run goes
	// on, and for a cancel or a failure, which Error says.
	Requested bool   `json:"requested"`
	Moved     uint64 `json:"moved"`
	Ended     string `json:"ended,omitempty"`
	// DragResult is how a drag out ended, on a finished dragout and nothing
	// else (APP.md §3, dragout.go). The drop is synchronous — the data
	// object offers no IDataObjectAsyncCapability, so the target must finish
	// inside Drop — and DoDragDrop's return says which of six it was:
	// self_drop, the button came up over Enfold's own window, nothing was
	// extracted and the page performs the Move of the ids it kept in flight;
	// moved, the effect was move and the staged items are gone; copied, the
	// effect was copy; cancelled, no effect at all — Escape, a release over
	// nothing, Explorer's Skip or its dialog cancelled, all of them a drop
	// that is over; refused, the target never asked for the paths; failed,
	// the extraction or the drag itself. A dragout's Phase is dragging
	// during the hover, preparing while the drop's request runs the
	// extraction — Items and Total say what it writes — and awaiting, with
	// Done at Total, from the extraction's end until DoDragDrop returns.
	DragResult string `json:"dragResult,omitempty"`
}

// DragOutResult is what Shell.DragOut answers once the native drag's
// DoDragDrop has returned (APP.md §3): whether the release was a self-drop —
// the page then performs a Move of the ids in flight — whether the
// extraction had run by then, DoDragDrop's own effect (DROPEFFECT_NONE for
// an asynchronous drop whatever the target did), the staging folder the
// drop's paths lie under, and the id of the dragout operation the strip
// follows.
type DragOutResult struct {
	SelfDrop  bool   `json:"selfDrop"`
	Extracted bool   `json:"extracted"`
	Effect    uint32 `json:"effect"`
	Folder    string `json:"folder"`
	OpID      string `json:"opId"`
}

// OpenPathResult is what Archives.OpenPath answers for a file opened from
// Explorer (APP.md §14): the archive the envelope said it is, so the page
// goes to it as a double-click of its row would, and whether the record's
// last_path was moved to this file on the way — the write *Locate…* makes,
// the file having just proved where it is.
type OpenPathResult struct {
	ArchiveID string `json:"archiveId"`
	Relocated bool   `json:"relocated"`
}

// OpenRequest is one "open this from Explorer" the shell hands the page
// (APP.md §14): the launch's own argument, which waits in the shell until
// the page asks for it at boot, and a second launch's, which arrives as
// `shell.open`. Seq numbers them from one so that the page opens each
// request once however it reached it; Rest names the paths a launch gave
// beyond the first, which are not opened and are counted in a toast.
type OpenRequest struct {
	Seq  int      `json:"seq"`
	Path string   `json:"path"`
	Rest []string `json:"rest"`
}

// SlotBrief names one recovery slot of an incoming file, so that a dialog
// can say which key it will want before the button is pressed (APP.md §13).
type SlotBrief struct {
	RecipientID string `json:"recipientId"`
	Label       string `json:"label"`
	CreatedAt   int64  `json:"createdAt"`
}

// FileInfo is what a backup file says about itself before any unlock.
type FileInfo struct {
	Path         string `json:"path"`
	Kind         string `json:"kind"` // vault | backup (recovery slots only, R28)
	ModifiedAt   int64  `json:"modifiedAt"`
	VaultMatches bool   `json:"vaultMatches"` // the same vault as the one kept (plaintext; proven only by an unlock)
	SlotCount    int    `json:"slotCount"`
	Hardware     int    `json:"hardware"` // slots by kind, so a confirmation can say what is traded away
	Password     int    `json:"password"`
	Recovery     int    `json:"recovery"`
	Newer        bool   `json:"newer"` // than the vault kept (plaintext, R35: dated, not authenticated)
	// RecoverySlots names the file's recovery slots and Generation is its
	// plaintext vmk_generation (FORMAT.md §5): both inform a dialog and
	// decide nothing (APP.md §13, FORMAT.md §18.2).
	RecoverySlots []SlotBrief `json:"recoverySlots"`
	Generation    uint64      `json:"generation"`
	// Rekeyed: a file of this vault (VaultMatches) at a generation below the
	// vault's own, so the vault was re-keyed after it was made. Plaintext,
	// like Newer: it informs the import dialog and decides nothing.
	Rekeyed bool `json:"rekeyed"`
}

const (
	FileKindVault  = "vault"
	FileKindBackup = "backup"
)

// Settings is the machine-local settings file plus the registry's timeouts.
// The timeouts travel with TimeoutsFromVault: GetSettings sets it, with the
// registry's values, only while Unlocked, and SetSettings writes the
// timeouts back only from a struct that carries it true, so a struct read
// while Locked — false, zeros — never puts the defaults over the vault's
// own lock times (APP.md §3, Settings; ruled 2026-10-19).
type Settings struct {
	VaultPath         string `json:"vaultPath"`
	DisplayName       string `json:"displayName"`
	CloseAction       string `json:"closeAction"` // ask | tray | quit
	Theme             string `json:"theme"`       // system | light | dark
	Look              string `json:"look"`        // native
	RecoveryRecordPct int    `json:"recoveryRecordPct"`
	DictionaryBelow   int64  `json:"dictionaryBelow"`
	// LastArchiveFolder is where the last archive was created, for the New
	// archive dialog (APP.md §6): read-only, since only a create writes it.
	// An extract's destination is not remembered — the page prefills it from
	// the archive's own folder (§3, ruled 2026-09-10).
	LastArchiveFolder string `json:"lastArchiveFolder"`
	// PreviewPane is the Archive page's View ▾ › Preview pane choice (APP.md
	// §6, direction 3): machine-local, applied the moment it is made and
	// written through Set like Theme; true by default.
	PreviewPane        bool `json:"previewPane"`
	IdleMinutes        int  `json:"idleMinutes"`     // from the registry; 0 = default
	AbsoluteMinutes    int  `json:"absoluteMinutes"` // from the registry; 0 = default
	TimeoutsFromVault  bool `json:"timeoutsFromVault"`
	TimeoutsAdjustable bool `json:"timeoutsAdjustable"` // only while unlocked
}

// What Settings.CloseAction may be (APP.md §2.4, ruled 2026-09-13): the
// close button never means "to the tray" until the user has said so, so
// the first close asks, and the answer — remembered or not — is one of
// these three.
const (
	CloseAsk  = "ask"
	CloseTray = "tray"
	CloseQuit = "quit"
)

// Events the core emits. There is no archive.expiring since 2026-09-09 — an
// archive is clean between operations, so nothing was ever asked before a
// close — and nothing to expire at all since 2026-09-10: an open archive has
// no timeout of its own, and archives.changed is what says one has closed
// (APP.md §2.3, DESIGN.md §10). settings.changed, the Theme alone after a written
// save, is EventSettingsChanged beside SetSettings in settings.go.
const (
	EventVaultState      = "vault.state"
	EventVaultCeremony   = "vault.ceremony"
	EventVaultWarning    = "vault.warning"
	EventArchivesChanged = "archives.changed"
	EventArchiveChanged  = "archive.changed"
	EventOpProgress      = "op.progress"
	EventOpDone          = "op.done"
)

// ArchiveChanged is the payload of EventArchiveChanged.
type ArchiveChanged struct {
	ID  string `json:"id"`
	Seq uint64 `json:"seq"`
}

// Warning is the payload of EventVaultWarning.
type Warning struct {
	Code Code `json:"code"`
}
