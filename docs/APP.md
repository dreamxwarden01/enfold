# Enfold — the application layer

The layer that turns the four libraries — `internal/keystore`, `internal/archive`, `internal/piv`
and `internal/format` — into a Windows program: the Go core (`internal/app`), the Wails v3 shell
(`main_windows.go` and its companions at the repository root, as Wails requires) and the frontend
(`frontend/`, Svelte 5 + TypeScript, the Native look of `docs/ui/native.html`). It is the
implementation of `DESIGN.md` §10 (session model) and §14 (toolchain) and of the Application
bullets of `SCOPE.md`. Where this document and the code disagree, this document is wrong until
it is corrected, and the correction goes through `DECISIONS.md`.

The design was critiqued before any code was written (three lenses, 48 confirmed findings;
`DECISIONS.md` 2026-09-06). The rules below that begin with a bold phrase are the ones that came
out of that critique; the reasoning is in the DECISIONS entry, not repeated here.

## 1. Shape and the one boundary

One process. The **core** owns every decision and every secret: the keystore handle, the session
(`keystore.Session` — the KWK, DB and Metadata keys of DESIGN §10), the timers and lock
triggers, the unlock ceremony, open archives with their staged changes, the preview server, the
settings, the registry. It exposes **services** — methods on view structs, returning coded
errors — and emits **events**. It has no notion of a window; it runs with zero windows in the
tray. The **shell** is the Wails wiring: services registered, tray, the one window created and
destroyed on demand, file drops forwarded, the hidden Win32 window that receives lock triggers,
the shutdown hook. The **frontend** renders what the core reports and reports what the user did;
it holds no rule beyond presentation, and it can be destroyed and recreated at any moment — on
creation it subscribes to events first, then asks for the full state.

**The API the frontend can call is the exported method set of each registered service type as
reflection sees it, promoted methods included, reachable by name whether or not TypeScript
bindings were generated.** So: every type passed to `application.NewService` lives in
`internal/app/api`, is a struct with only unexported fields, embeds nothing, and holds the core
behind an unexported pointer; nothing from `keystore`, `archive`, `format` or `piv` appears in
any bound signature — services return view structs built by the core. A test enumerates the
exported methods of every registered service (skipping Wails' own `ServiceName`, `ServiceStartup`,
`ServiceShutdown`, `ServeHTTP`) against an allowlist of names *and* signatures, and the generated
TypeScript bindings are committed so that a new method or a new field on a view struct shows up
as a diff.

What crosses the boundary: the vault's state and display name, archive summaries, one page of a
file listing, slot descriptions, operation progress, coded errors. Keys, the whole decrypted
index, the registry as a whole, wrapped keys, file offsets and generations never cross. The
recovery key is the one exception, at a human's request only: shown at generation, shown again
after a *reveal* ceremony that a YubiKey or a password authorised (§3 Keys; FORMAT R38), typed
once at entry, because there is no other channel to a human (DESIGN §10 records the exception).
A copy saved to a text file is written by the core, addressed by the reveal's handle, never
carried by the page.

**Secrets across the bridge.** Four secrets cross from the frontend: the PIN, the entangled or
standalone password, the recovery key's digits, and the PIV management key typed as hex. None of
them is a bound-method argument: bound calls are marshalled and stringified by Wails before any
log-level check, and would be logged at debug level. They go through the raw message channel
(`Options.RawMessageHandler`), which Wails does not log, as `secret <kind> <promptID> <value>` messages (the kind is `pin`, `password`, `recovery` or `mgmtkey`; the shell accepts them from the main frame of the page's own origin only)
the core parses and hands to the waiting prompt. Even so a JS string cannot be zeroed and the Go
side keeps at least the copies the transport makes; the frontend clears its input on submit and
the ceremony dialogs are unmounted when they finish, and the design claims nothing more. The
shell ships with `-tags production`, never sets `Options.Logger`, leaves `LogLevel` at its
default, and a test fails if the shell mentions `slog.LevelDebug` or `application.DefaultLogger`.
`wails3 dev` builds have debug logging, DevTools and the native context menu forced on, so a dev
build may only ever be pointed at a throwaway vault.

## 2. The core's state

### 2.1 Session

```
Locked ──BeginUnlock──▶ Unlocking ──VMK derived──▶ Unlocked ──lock trigger──▶ Locked
   ▲  ▲                    │ cancel / failure / lock trigger      │
   │  └────── Releasing ◀──┘                                      │ ErrIndeterminate
   └─────────────────────────────────────────────── Broken ◀───────┘
```

**Locked.** No keystore keys in memory and no decrypted registry: the lock path is (a) cancel
or await any in-flight VMK mutation and `Unlocked.Close()`, (b) `Session.Lock()`, (c)
`Keystore.Close()` — the only call that ends the decrypted registry's life, (d) then the event
and the tray. The four plaintext facts the lock screen needs — `VaultID`, `ModifiedAt`,
`Entangled` (the slot region header's switch, FORMAT §6), `Slots()` — are cached at lock and refreshed by a fresh `keystore.Open` on
demand; a reopened file whose `VaultID` differs from the cached one is refused. The keystore
file is held open only while Unlocked.

**Unlocking.** One ceremony at a time (§2.2), on its own goroutine with a top-level `recover`
that routes to "lock and report". `BeginUnlock` while Unlocking or Releasing returns
`ceremony.in_progress` / `ceremony.releasing`, and never reaches `piv.Open`. A cancel returns
the vault to Locked at once, even while the key is still answering the ceremony's last card
call: that call outlives the ceremony as a *pending touch* (§2.2), and the status says so
(`pendingTouch`) until the card answers.

**Unlocked.** Holds `*keystore.Unlocked` only for the duration of a mutation that needs the VMK
(enroll, remove, rotate, the entangled password's switch and change, replacing the recovery
keys, export, backup restore, inspecting records) and otherwise only `*keystore.Session`;
the `Unlocked` is closed — VMK destroyed — the moment the Session exists (DESIGN §10). Slot
mutations therefore re-run the ceremony; the one exception is vault creation, whose `Unlocked`
enrolls the first slots. **Rotation re-derives the Session:** `Rotate`, and the calls that
rotate in the same commit as a removal, a password change, turning the password on or replacing
the recovery keys (`RemoveSlotAndRotate`, `ChangeEntangledPasswordAndRotate`,
`SetEntangledAndRotate`, `ReplaceRecoveryAndRotate`, §13), are the only ones that advance the
generation, so after any of them, and after the commit that retires the file's earlier state
(FORMAT R41), the core derives the next Session from the rotating `Unlocked`, installs it, locks
the old one, then closes the `Unlocked`; a lock that lands after the commit and before the
install leaves the act done, the change being on disk, and zeroes the new Session instead of
installing it behind a Locked state. The core's Session accessor returns an error rather than a
Session whose `Live()` fails, and an `ErrStale` reaching a service is an internal invariant
violation that forces Locked; a next Session that cannot be derived after a landed commit locks
the vault the same way, the act still done. **A retirement left owed is finished at the next
unlock** (ruled 2026-10-27): when a change's retiring commit failed, or the process stopped
between the two commits, the vault file still holds the state before the change (FORMAT R41);
the unlock finishes it from the `Unlocked` before the Session is derived and before any receipt
or purge is written, and *Finish setting up* finishes it before it writes its first unlock
method. A failure there whose outcome is unknown is Broken. Any other that leaves the file owed,
there or in the act itself, leaves the vault open and readable under the warning
`vault.retire_owed`, and until the retirement has landed in full — every commit and every
zero-fill of FORMAT R41 it needs and the fsync after the trim and the zero-fill, two retiring
commits where a writer before that rule left a tail in the live slot region copy — every change
that writes a slot, an archive record or a secret into the vault file, and every backup, waits: a
change to the unlock methods or the password, a re-key, replacing the recovery keys, creating,
re-keying, forgetting, restoring, deleting or importing an archive (the import's inspection
included, so that it is refused before its proof), the purge of forgotten records, an export.
Each first tries to finish the retirement and is refused with `vault.retire_owed` while it
cannot; the purge waits for the next unlock. A retirement that reports an error and leaves
nothing owed has landed: the error is logged and refuses nothing. A trim or a zero-fill whose
fsync failed leaves it owed, however the file's bytes read back, until a retry makes that fsync.
The files inside an existing archive are not held: adding, replacing, renaming, moving or
deleting them writes only the archive's receipt, no record and no secret, and the archive's key,
which no re-key of the vault changes, already reaches whatever is written there.
A registry write that is not held — a receipt, a verify's hash, an archive's name, description,
hidden flag or path, the vault's lock times — carries a retiring pass in its own flip while a
slot region copy or the losing superblock copy still holds the earlier state and the live region
verifies (FORMAT R25), is made without one where that pass cannot be written, and zero-fills, as
every commit does, the registry ciphertext no superblock names. Whether a retirement is owed is
read from the vault file's own bytes, and from the fsync the keystore still owes after a trim
or a zero-fill of its own, and kept with the facts the lock screen shows, `RetireOwed` among
them, so it holds across a lock and a Broken state; a failed attempt is remembered until a
retirement lands or another vault is opened, and an open refused as busy knows nothing and so
says nothing is owed. On a Tampered vault the retirement is finished as far as it can be without
copying the slot region forward (FORMAT R25, R41); only a live copy's own tail, which a writer
before 2026-10-27 could leave, is beyond it, and while that remains those changes are refused
with `vault.tampered` until a good copy is imported, the Tampered banner standing in place of
the warning (ruled 2026-10-27). A Tampered vault that owes nothing behaves as it always has: the
changes to the unlock methods and the password, the re-key, the replacement of the recovery keys
and the export are refused with `vault.tampered` before any ceremony, as on any Tampered vault,
while the archive changes the barrier holds are admitted by the core and greyed by the page (§6,
*The Tampered banner*), and the purge leaves every record to the next unlock (§13).

**Timers.** Idle (default 10 min) and absolute (default 60 min from unlock). **The idle timer
is reset only by corroborated user input:** `Activity()` from the frontend is a *request*,
granted only when `GetLastInputInfo` reports session input newer than the last granted reset
(32-bit tick arithmetic, a backwards step counts as no input); core operations do **not** reset it — background work keeps its archive alive, never the session.
A timer that fires checks, under the lock, that its generation is still the armed one and that
its deadline has come before it locks: a callback that lost the race to an accepted reset, or
one left over from a session since locked, does nothing (ruled 2026-09-12 — `Stop` on a timer
that has already fired is no stop). The absolute cap applies regardless of activity. Both values come from the registry (§3 Settings) and are clamped in the
core before the timers are armed (idle ≤ 30 min, absolute ≤ 8 h; absent, zero, unparsable or
out of range → the default, never "off"), with a warning code when a stored value was replaced.

**Lock triggers** (DESIGN §10) are one input, `lockTrigger{reason}`, accepted in every state —
and in every state a trigger drops every recovery key held for a reveal (§3 Keys), so a save
after it is refused and the page says the key can be shown again:
workstation lock / session change (`WM_WTSSESSION_CHANGE`: lock, logoff, console and remote
disconnect, remote control), display off (`GUID_SESSION_DISPLAY_STATUS` → `PowerMonitorOff`,
the primary sleep trigger on Modern Standby machines), classic suspend (Wails'
`events.Windows.APMSuspend` for `PBT_APMSUSPEND`), user inactivity (`GUID_SESSION_USER_PRESENCE`
→ `PowerUserInactive`, optional, one direction only), idle, absolute, manual (tray and
`Vault.Lock()`), exit (§5). In Unlocked the trigger locks; in Unlocking it cancels the ceremony
and sets a latch the ceremony checks at its publish point, so a ceremony that completes after
the trigger does not publish; in Locked it is a no-op. A pending touch (§2.2) is left
unadoptable by every trigger and its answer is closed unused when it comes; the lock's close of
the handle waits for it, as it waits for a cancelled ceremony. **Zeroing is synchronous on the
message thread:** the trigger handler calls the core's `lockNow`, which takes a short mutex that no
long operation ever holds, zeroes the keys (`Session.Lock()`), and hands everything unbounded —
the keystore close, the event, the tray, disk writes — to a goroutine. A logoff or shutdown
trigger runs `resolveForShutdown` (§5) instead of a bare lock.

**Broken.** Any `ErrIndeterminate` from the keystore — a slot mutation, or the registry write
that is the second half of every Save — locks the keys, stops the timers, leaves open archives
open, and shows no vault facts; the one action is `Reopen`, which closes and reopens the file
(the A/B superblocks make that succeed almost always) and lands in Locked. An `ErrConflict` —
another writer's commit met on disk — is Broken the same way, the one the zero-fill after a
landed registry write finds included: that write stands and is reported as made, and the state
says Broken. `Stale` on a reopened file is a transient warning — the next commit repairs the
damaged copy — not a verdict.

**Two processes.** The shell uses Wails' single-instance guard (`UniqueID`, second launch shows
the window and exits; the callback only enqueues "show window", acts on no path, unlocks
nothing). The guard is per logon session, so the keystore also takes an exclusive OS lock on
open (`keystore.ErrBusy`, shown as "this vault is open in another Enfold"), and `keystore.commit`
re-reads the live superblock's `seq` before writing and refuses when it moved. Nothing in the
core opens the keystore or starts a goroutine before `application.New` returns.

**One vault.** Enfold keeps one keystore per Windows user, at `vault.eks` in the data folder
(`%LOCALAPPDATA%\Enfold`, or `ENFOLD_DATA_DIR`); `VaultStatus.DefaultPath` names it. The one
override is `settings.vaultPath` — a vault kept elsewhere, chosen through "keep it elsewhere" when
creating or "use it where it is" when importing — and it is empty in the normal case; at start an
empty override with a `vault.eks` present adopts that file, so a copy put there by hand works
(accepted, not recommended; an override set wins over such a file, which then lies shadowed).
Neither a vault created elsewhere nor one used where it is may lie in a place Enfold clears by
itself: `CreateVault` and `OpenVaultFile` refuse it with `swept_place` before any gate (§3, *A
place Enfold clears*; ruled 2026-12-12). A
configured vault that cannot be opened at start is `MissingPath` on the status and the first-run
screen names it, never "no vault yet": nothing invites a second vault over a mislaid one.

With a vault kept here there is no second one: *create* is a first-run action (ruling
2026-09-07), and the core owns the rule — `CreateVault` with a vault configured is `vault.kept`,
whatever the path and whatever `replace` says. What a vault that exists can be is **rebuilt**,
and only when its file is present and refused as not a keystore — `keystore.Open` answering
`format.ErrInvalid` or `ErrTruncated`, judged at start and on every open of the configured
path (try again, `Reopen`) — which is `Damaged` on the status beside `MissingPath`; a
permission or I/O failure is only "could not be opened, try again". The rebuild is `CreateVault`
at the damaged file's own place with `replace` (any other path is `vault.kept` too): the install
retires the file as `vault-damaged-<unix>-<n>.eks` in the data folder before the new vault takes
its place, deleting nothing, so that whatever a later tool can salvage from it is still there
(`DamagedCopyPath` names the newest; the Vault page shows it; the lock screen offers it for
nothing, since it does not open). A file that is simply absent is not damage — the first-run
card offers import and create as before — and neither is tampered: that file opens, its cure is
importing a copy (§2.2), and a rebuild over a vault that opens would lose the keys it holds.

Everything else arrives by **import**, and **nothing replaces the vault kept here until the
incoming file has proved itself.** `Vault.InspectFile` reads a file's plaintext facts through a
staged copy in the data folder (so read-only media and a file another process holds work, and the
vault's own path answers from the cached facts) — `FileInfo{Kind, ModifiedAt, VaultMatches, Newer,
SlotCount, Hardware, Password, Recovery, RecoverySlots []SlotBrief{RecipientID, Label, CreatedAt},
Generation, Rekeyed}` (`RecoverySlots` and `Generation` since §13, so the merge dialog can name
which sheet it will want; `Rekeyed` since 2026-10-27, a file of this vault from a generation
before the vault's own, so the confirmation can say it predates a re-key),
where a *backup* has only recovery slots active (R28's
export) and a *vault* has at least one other — and every one of those is a plaintext claim (R25,
R35): they inform the dialog, they decide nothing. `Vault.ImportFile` stages the file as
`vault.incoming.eks` (read raw, never opened in place), inspects that copy, and runs the **import
ceremony** (`kind: import`) on it: a vault must unlock with one of its own ways in (`method`), a
backup opens with its recovery key and then takes the first way in exactly as at creation (`kind`,
`label`, `entangle`; `Choose` on the new secret). Only then is the vault kept here retired and the
staged file installed: retirement is a *copy* to `vault-replaced-<unix>-<n>.eks` (a name taken with
`O_EXCL`, so two retirements in one second get two names), then one rename of the staged file over
`vault.eks` — the place is never empty for an instant — after the previous handle is closed and a
pending lock's close waited for, as `openVaultFile` does. The ceremony ends **Locked**, since the
install needs the handle closed; the credential spent on proving is not reused to publish a
session. The status counts the retired copies (`RetiredCopies`, `RetiredPath`), the Vault page shows
them, and the first-run screen offers the newest one when no vault is kept — a crash between the two
steps leaves a vault under a name the app knows. Retired copies are never read by Enfold again
and are the user's to delete; their ways in stay valid for them, which the confirmation says. A
vault that still owes a retirement (FORMAT R41; `RetireOwed` on the status, read from its bytes
and kept while Locked) is copied whole, so its dated copy also opens with any unlock method its
last change removed, and with the vault's key a re-key retired: the confirmation then says that
too, and that the copy is best deleted once the new vault opens, as it says of the file *Use the
file where it is* leaves where it lies (ruled 2026-10-27).

With a vault kept here, *every* replacement needs `replace` — "same vault, newer" included, since
both are attacker-writable plaintext — and the page sets it only after a confirmation that names
the vault being replaced, its date and, for a backup, that archives registered after the
backup's date are not in it, and, for a file that predates a re-key (`Rekeyed`), that unlock
methods removed since may still open it and whatever is added to it later; without `replace` the
call is `vault.exists`. An import is refused while any archive is open (`vault.archives_open`),
whose saves would land in the wrong registry, and from any state but None and Locked (Broken
needs `Reopen` first; Busy is another process). **Every create is built as the incoming file**
beside its destination and installed only after the ceremony's latch and cancel are checked — a
create cut short (Cancel, a lock trigger, a crash) leaves nothing at the vault's place, so
nothing is ever adopted whose recovery key was not shown. Installed, the
vault **opens at once** with the recovery key just made (the user chose the way in a minute ago
and proved it; a second unlock would be ceremony for its own sake): the create ends Unlocked with
the key shown over the vault, and only a lock trigger that landed meanwhile, or a file that will
not open, leaves it Locked with the key still shown. A create happens only with no vault kept
(§2.1: first run, an absent configured
file, or the rebuild over a damaged one), where `replace` covers whatever already sits at the
chosen place — a file there that could not be opened is retired rather than fought over — and
no archive may be open. The placement is exclusive (ruled 2026-12-10): the file system decides
in one step whether the name is taken, so a file another process puts at the place after the
last look is never replaced without `replace` (`vault.exists`, the file left as it is) and,
with it, is kept as a copy before it is replaced. **Up to the rename nothing has happened; from the
rename on the install has happened whatever follows:** the settings name the file first (a save
that fails is the `settings.unsaved` warning), a reopen that fails keeps the file's path and
name with the facts dropped and `MissingPath` set for "try again" (`Reopen` works too), and the
ceremony reports success — so a create always shows its recovery key and an import never reports
a failure for a vault that is in place. A rename that fails (retried briefly: a scanner may hold
a fresh file) removes the copy just retired, so no phantom "replaced copy" is counted, and is
reported as `vault.busy` when the file is in use; a file at the place that cannot even be looked
at is never overwritten. What is retired is inspected: a keystore becomes
`vault-replaced-…eks`; a file at the vault's own place that does not open becomes
`vault-damaged-…eks` (`DamagedCopyPath`, offered for nothing); anything else `file-replaced-…bin`,
which the status does not count.
Import and create are *committing* ceremonies (`commits`): shutdown waits for them within its
budget, as for a slot change, so an install is never half done; a quit that lands inside the
install itself still completes it, and the recovery key of a create then goes to a page that may
already be gone — the one window left, documented rather than closed. Every staged file has a
fresh name (`vault.incoming-<id>.eks` beside its destination, `vault.inspect-<id>.eks` in the
data folder), so stagings may overlap and nothing of the user's is ever removed to make room;
those names can never be the vault or an export (`OpenVaultFile`, `CreateVault` and
`ExportBackup` refuse them, and an export anywhere in the data folder; a place Enfold clears by
itself is refused apart, with `swept_place`, §3, ruled 2026-12-12), a staged copy is bounded (64
MiB, regular files only) by the copy itself, and start sweeps what an interrupted one left in
the data folder. A fresh open of a file clears the tampered warning, which only an unlock can
raise. "Use it where it is" (`OpenVaultFile`)
copies and retires nothing, follows the open-archives rule and the ceremony gate all the same,
and with an empty name keeps the name already given. The open-archives rule is decided again
from the opened file (ruled 2026-12-10): while an archive is open, another vault's file found
at the path already selected — the vault was lost and another stands in its place — is refused
`vault.archives_open` by `OpenVaultFile` and by `Reopen` alike, and the same vault coming back
keeps its archives and what it owes them. A mutation on a vault that has neither a
usable token nor a password — an adopted backup being set up from a recovery-key session —
proves itself with the recovery key.

**A backup is adopted, not restored** (FORMAT §15, R28: open it, unlock with the recovery key,
enrol new slots). A backup placed by hand, or an import interrupted after the copy, is a vault with
only its recovery slot: `SetupNeeded` on the status, `BeginUnlock` with a token or a password
refused with `vault.setup_needed` (the recovery key still unlocks it — the archives stay
reachable), and the lock screen's one action is *Finish setting up* (`Vault.FinishSetup`, `kind:
setup`): the recovery key, then the first way in, ending Unlocked; a cancel or a lock trigger after
the slot committed changes nothing of it, and the act ends done over the Locked state, the file
retired (FORMAT R41) and the facts refreshed; a first way in whose commit failed after writing is
retired at once, as a failed change is (§13). The recovery key that opened the backup stays
valid; no new one is shown. The display name is machine-local (settings), so an import asks for
one, defaulting to the current name for the same vault and to the file's name otherwise. Setup
is a mutation ceremony (`AddSlot` commits to the vault kept here): shutdown waits for it and an
unknown outcome is Broken, as for any slot change.

While the vault's password is on, *Finish setting up* is refused before its ceremony
(`vault.setup_password_on`, ruled 2026-10-27): `AddFirstWayIn` writes a first header and cannot
take one whose switch is on, which a vault left with its recovery keys alone by a removal has;
such a vault is unlocked with a recovery key and given a YubiKey with *Add an unlock method…* on
the Vault page, which proves with that recovery key. Once its recovery key has opened the file,
*Finish setting up* first finishes a retirement the file owes (FORMAT R41), and is refused with
`vault.retire_owed`, nothing of it written, while it cannot.

**A backup is verifiable without touching anything** (FORMAT §15: an untested backup is a belief):
`Keys.VerifyBackup` stages a copy, opens it with the recovery key (`kind: verify`), reports how many
archives its registry names (`CeremonyState.Archives`) and removes the copy. It runs from the lock
screen — the one screen a ceremony runs on while the vault is locked, first run included — as
*Test that a backup opens…* (ruled 2026-10-17; it was "Check that a backup opens…"); the Vault
page's *Inspect a backup…* reads a backup's label and points there. The outcome of an
import, a check or a create is kept by the page apart from the ceremony (`store.outcome`), so it
stays on the lock screen after the reveal is dismissed and on the first-run card when nothing is
kept. It is never kept while the vault is unlocked, in either order of the status and the
ceremony's events (ruled 2026-12-10, from the owner's window; `lib/outcome.ts` `outcomeAfter`):
a creation's recovery key and its final event arrive after the status that says Unlocked
(keys.go `enterCreated`'s status, then the `StepRecovery` event, then `finish`'s), and the drop
at the Unlocked transition alone, the rule until then, let the creation's line stand at the
first lock of a vault that had opened. An import and a check run only while the vault is not
unlocked (`importGateLocked`), so their lines are drawn Locked as before and go at the next
unlock.

### 2.2 Ceremony

```
WaitingForKey ──1 reader──▶ Probing ──match, password slot──▶ Password ──▶ PIN ──accepted──▶ Touch ──▶ Deriving ──▶ Unlocked
      │ >1 readers               │ match, no password ─────────────────────▶ PIN               │ 6982 touch      │ ErrAuth (password)
      ▼                          │ no enrolled key      wrong PIN ◀───────────┘                 └──▶ Touch once more, then ends failed (token.touch)  └──▶ Password
   TwoKeys                       ▼                      blocked ──▶ Blocked                ErrTooManyOperations ──▶ WaitingForKey
   (remove one)              NoMatch                    ErrBusy at Open ──▶ Busy (terminal until the user acts)
   any exit ──▶ Releasing (Card.Close in the ceremony goroutine) ──▶ Locked
```

- The driver polls `Readers()` every 500 ms while waiting; one reader → `Open`; more → `TwoKeys`
  ("more than one YubiKey is inserted; leave just one in" — the count is not said).
  A stopped Smart Card service while waiting is the empty reader set, not a failure: Windows
  starts the service when a reader arrives and stops it when the last one leaves; it is logged
  once per wait, and after ten seconds of it the waiting state carries `token.no_service` as a
  note, so a service that stays down is said on the screen, not an hour of silence. Every
  ceremony's end that is not a success is logged with its step, code and underlying error, and
  an enrolment logs what the token holds and what it decided; the log is appended across runs.
  A failed `Open` is never fed back into the poll (DESIGN trap 24): `ErrBusy` parks the ceremony
  in `Busy` until the user cancels or retries.
- Probing: `Card.Keys()` (no PIN, no touch) matched by public key against the keystore's
  hardware slots; R34 makes the match unique. No match → `NoMatch`. **PIN first, verified at
  the card before anything else** (ruled 2026-09-08): the ceremony asks the PIN and calls
  `Card.VerifyPIN` — a VERIFY, no touch — so a wrong PIN is asked again with the retries and
  nothing else moves; then, on an entangled vault (`Entangled`, FORMAT §6), it asks the password,
  which the page answers at once from the field the user filled beside the PIN, in whatever state
  that field is in at that moment; then it assembles the credential and calls `keystore.Unlock`,
  whose `ECDH` finds the card verified and waits for the touch only. One order on every vault:
  with the switch off the password step is simply absent, and the PIN prompt inside `ECDH` is a
  fallback that fires only if the card lost its verification between the two calls.
- **The card is never left idle.** The host resets an exclusive connection that carries nothing
  for about five seconds (DESIGN §11 trap 25), so while any prompt stands with a card open — the
  entangled password, the PIN inside `ECDH`, an enrolment's PIN or management key — the ceremony
  probes the card every 3 s; the probe keeps the connection alive, heals a reset it meets
  (`piv` reconnects and repeats), and notices a key pulled during the prompt: the prompt ends,
  the panel goes back to *WaitingForKey* with `token.no_card` as a note ("insert it again"), and
  the flow — unlock, import's proof, enrolment, and the unlock half of every slot change — waits
  for the key again instead of failing. The prober is joined before a prompt returns, so no
  probe is on the card when the operation resumes; a key gone while its reader is still listed
  (a removal in progress, a card that answers nothing) is tried again after a pause that doubles
  from the poll interval to two seconds, never in a spin; and a reset the probe could not heal
  (`token.reset`) is the key gone. A password enrolment releases the key that unlocked before
  asking for the password: it is not needed any more. An open that finds the card in use is
  retried for two seconds before the ceremony parks in Busy.
- Prompts (PIN, password, recovery digits, management key) are **mailboxes with an identity**:
  each `Prompter.PIN`/password call mints a `PromptID`, carried on `vault.ceremony`; a
  submission names the id, is accepted once under a mutex (a duplicate gets
  `ceremony.stale_prompt`), and never blocks a bound method; the prompt clears its slot on return.
  Cancellation is a per-ceremony `context.CancelFunc` (idempotent), never a channel close; the
  prompter selects on the context and returns an error, which `piv` turns into `ErrCancelled`
  at no cost in retries. The deadline is on the *prompt wait* and on `WaitingForKey` — the
  session's absolute default — never on the card call itself, which cannot be interrupted:
  measured, no PC/SC call cuts a touch wait short (DESIGN trap 23), and a YubiKey gives up on
  its own after about 14 s. **A cancel is immediate for the page in every step**, the touch
  included: the ceremony ends `cancelled` at once and is gone from the page — nothing to read,
  nothing to close — and the card call it was waiting on goes on without it, as a pending touch
  (next). Nothing on the page ever says "cancelling".
- **The pending touch outlives its ceremony.** A token's agreement — the card call that waits
  for the touch — runs on its own goroutine, the *attempt*, which owns what the call needs: the
  open Card (the exclusive connection, PIN-verified by this process), the token, the entangled
  password when the vault has one, the keystore handle when the ceremony opened one (an unlock
  from Locked; a slot change or a reveal uses the vault's open handle), and its *purpose*: the
  kind it was started for, the vault file, the slot. The ceremony waits for the attempt's answer
  or its own cancellation, whichever comes first. Cancelled, the ceremony *disowns* the attempt
  and ends; the attempt stands as the **pending touch**, the key still blinking, until the card
  answers: the core holds it (`pending`, beside `cer`) and the vault status says so
  (`pendingTouch`). Then:
  - **The same VMK adopts.** A ceremony that begins while a pending touch stands **adopts** it
    when the touch is the agreement it would have asked for itself: this vault's VMK, through
    one of its hardware slots — an unlock from Locked, or the unlock half of a slot change, an
    export or a reveal on the open vault, whichever kind was cancelled (the state keeps them
    apart: a Locked vault runs only unlocks, an Unlocked one only the rest). The adopter's panel
    opens at the Touch step, the key still waiting, with the touch's ordinal and whether its PIN
    was asked taken from the attempt, and a prompt the attempt needs after that — an entangled
    password refused; the PIN, when the key's policy asks for it on every operation — goes to
    the adopter's panel. An import's or a verification's agreement is another file's, and a
    proof's is its own ephemeral key: none of them is ever adopted, and none of them adopts.
    Adoption is refused after a lock trigger (§2.1: the trigger leaves the pending touch
    unadoptable) and after any slot change, and never crosses a process, since the exclusive
    connection cannot — measured (DESIGN trap 27): no other program connects to the card in any
    share mode while this one holds it, the release resets it on the exclusive handle itself
    so that no moment exists in which the card is verified and unowned, and a killed process's
    card is reset by Windows at the cleanup of its connection. **What remains is the user's
    ruling** (DECISIONS
    2026-09-07, "The same VMK adopts"): within the key's own window — at most two of its
    timeouts — whoever is at the keyboard can finish a cancelled touch for another purpose on
    the same vault without the PIN typed seconds earlier: cancel *Add an unlock method*, press the blinking
    key under *Show recovery key*. The person is at the keyboard of a vault that is already
    Unlocked (or was, seconds ago, the one who typed the PIN), the PIN was that person's, every
    lock trigger closes the window, and the boundary that matters is the process.
  - **Two rounds, then a failure.** A *round* is one GENERAL AUTHENTICATE the key gives up on
    (`ErrTouch`; about 14 s on a 5.7.4). An attempt with an owner asks once more the moment its
    first round ends — the PIN is still verified on the exclusive connection, so the light is
    back within a fraction of a second and to the user the wait simply continues; a key whose
    PIN policy is *always* asks for its PIN first, on the owner's panel, as that policy means —
    and never a third time: the second round's end **ends** the ceremony, failed with
    `token.touch` — a finish, not a park: the core forgets the ceremony, the card is released,
    the panel's Close is right — and the user starts again. The rounds belong to the attempt,
    not to its owner: a pending touch adopted with two seconds left gets its one continuation,
    no more. An attempt without an owner never asks again and never prompts: when the card
    answers it is over — the agreement, if a touch came, is closed unused — and what it holds is
    released (the handle, then the card with its reset), exactly once, by whichever side ends
    last.
  - **A pending touch holds what its ceremony held.** To every guard in the core a pending
    touch is the ceremony it came from, still running. One born of a slot change or a reveal is
    inside `keystore.Unlock` on the vault's one handle: while it stands a registry write is
    refused with `ceremony.in_progress` and the Save owes its receipt (§3), the receipts owed —
    those the cancelled ceremony would have paid at its end included — are paid when the
    attempt ends, no slot change or reveal begins before it (their ceremonies wait, below), and
    the lock's close of the handle waits for it (§2.1). One born of an unlock from Locked holds
    the file's exclusive lock: `OpenVaultFile`, `Reopen`, an install and a rebuild answer
    `token.pending` while it stands — never `vault.busy`, which says "another Enfold", and never
    the Busy state. Exit waits for it (§5).
  - A ceremony that cannot adopt — an import, a verification, a proof; any ceremony while the
    pending touch is one of those, or left unadoptable by a trigger — and a typed credential
    that needs the handle the attempt holds *wait* for the pending touch to end, with `token.pending`
    as the note on the step they wait in (WaitingForKey; Deriving, after the password): "the YubiKey
    is still answering the cancelled request — touch it, or pull it out, to end that now". Then
    they go on as if it had never been there: the card opened afresh, the PIN asked again.
    An act begun again with a recovery key's proof after its YubiKey's proof was cancelled (the
    page's switch, every act of the Vault page since 2026-11-29) is such a typed credential: it
    begins at once, never `ceremony.in_progress`, and waits the touch out before it asks.
- **A pulled key answers with Win32 codes first** (DESIGN trap 26). For a moment after the key
  is pulled — before the resource manager has noticed the reader go — the CCID driver fails the
  request on the wire with a Win32 device error, `ERROR_GEN_FAILURE` (0x1f) or
  `ERROR_BAD_COMMAND` (0x16), rather than an `SCARD_` code: the VERIFY that a PIN typed just
  before the pull lands in, the agreement waiting for the touch, the open's own preflight. A
  return code outside the `SCARD_` facility from a call that addresses a card or a card handle
  is the key gone (`ErrNoCard`), in both PC/SC layers, and takes the removal's path: the PIN
  never reached the card (no retry spent), the panel goes back to *WaitingForKey* with "insert
  it again" — or the cancel wins — and never to "something went wrong"; the same code from the
  context or the reader list is the service or the session (`ErrNoService`: a remote session
  without smart-card redirection answers `ERROR_BROKEN_PIPE`), which the waiting state already
  treats as no reader. The release of a key that is gone reports nothing: a card without power
  holds no verified state, so a reset that fails because the card, the reader or the service is
  not there is not `token.reset`.
- Touch: `Prompter.Touch` fires `vault.ceremony {Step: touch, N}`; the panel takes over.
- **A wrong secret is said, in place.** A refused PIN makes the next PIN prompt carry
  `token.pin` as its note beside the count; a wrong password or mistyped recovery digits
  (`keystore.ErrVerifier`/`ErrAuth` under a typed credential) are asked for again under a fresh
  prompt id with `vault.auth` as the note — the page marks the field, says why, and keeps the
  recovery digits for correction — never a failure the user has to start over from; the
  derivation shows again after the corrected answer. A note describes its prompt only: taken,
  gone or cancelled, the prompt clears it. The management-key PIN of an enrolment follows the
  same rule. Only a token's refusal (a damaged record) parks.
- Wrong password (`ErrAuth` from Deriving): the attempt keeps the shared secret `H` the touch
  produced — one per `epk`, in the token wrapper the attempt hands the keystore — releases the
  card, and asks the password again (the page empties and marks the password field; the PIN is
  not asked); the retry re-derives from the cached `H` with no PIN and no touch, however many
  times the password is wrong. **The cache lives five minutes from the touch
  that produced it**, whatever happens in between: it is zeroed at success, at cancel, at lock, at
  the attempt's end and at the deadline, and a deadline that passes ends the ceremony at the lock
  screen's first step with the note "the password was not given within 5 minutes; unlock again
  from the key" — carried as `VaultStatus.Note` (`token.password_deadline`), beside
  `PendingTouch`, because the ceremony is gone as a cancel leaves it and no ceremony event
  survives that; the next ceremony clears it. The clock is armed only when the attempt carries a
  password: with the switch off there is nothing to wait for, and the memo is zeroed when the
  attempt ends, milliseconds after the touch. The cache is not a defence against a read of memory — five minutes is a window
  nothing stops — it bounds how long a hardware-verified state can be used without the password
  (ruled 2026-09-08). `MaxOperations` exhausted → "remove and reinsert the key" (WaitingForKey).
- Deriving: `keystore.Unlock(HardwareCredential{Token, Password})` → `Unlocked` → `Session()` →
  `Unlocked.Close()`. Then the ceremony goroutine's deferred `Card.Close()` runs (Releasing) —
  unless a wrong password had the attempt give the card back already (above): that release was
  the card's one, and whatever ends the ceremony afterwards — the right password, a cancel, a
  lock, the deadline — closes nothing more and shows no Releasing;
  `ErrResetFailed` from every release of a card the PIN step touched — this one, or an early
  exit from the PIN prompt on — is a warning event, never a failure, and a moment rather than a
  standing state (ruled 2026-10-13): the toast says it once, and `VaultStatus.Warnings` carries
  `token.reset_failed` only until the next successful open of a card — which resets it — or the
  next lock trigger, whichever comes first, so the lock screen shows it only when the failed
  release just happened there. A release before the PIN step only logs it: nothing has asked
  that card for its PIN or sent it a VERIFY, so it cannot have been left verified, and the
  warning says the key may still be PIN-verified. A key pulled meanwhile has nothing to reset
  and reports nothing. The publish point checks the lock latch.
- `token.factory_management_key` (FORMAT Revision 3, ruled 2026-12-07, the owner's ruling 5 a)
  is the second status warning of a card. It is raised when an act that makes a key on a
  YubiKey with no PIN-protected management key finds that YubiKey still taking the factory one
  (the key was made with it, §3 *Keys*, the enrolment's token flow), when the act that enrolled
  such a YubiKey ends well with the vault open; an act that failed or was cancelled raises
  nothing, since it enrolled no YubiKey (a new vault whose creation failed has no open vault to
  show it), and a later act of the same unlock that takes that key raises it at its own good end
  (a departure from the study's "whatever that end is", recorded 2026-12-07). After a lock
  nothing says it, as for every adopted key: the lock drops the memory of the key made (§3), so
  a later unlock adopts that key (3b) and enrols the YubiKey without the notice. It is raised the
  way a release raises `token.reset_failed`: the session's warnings entry, the `vault.warning`
  event, the state sent again. Unlike `token.reset_failed` no open of a card clears it; the next
  lock drops it, beside that code, and so does Broken, since either ends the unlock it stood in
  (Broken drops this notice alone). Its tier is attention (§6, *Notices and their tiers*), and
  it is never put on a closing screen: it shows as a notice when it arrives and then stands among the open vault's
  notices until the lock. Its sentence (§6) says what the setting is and names the way out:
  "This YubiKey still has its factory management key, so anyone who holds this YubiKey can
  change what it stores. Set your own with Yubico's software." (25 words, 2 sentences; the
  owner's words, `codeCopy`, which `warningCopy` says it through). It does not say or hint that
  the YubiKey or its cryptography is broken.
- Recovery key and standalone password skip the token states. `Vault.SubmitPassword` serves
  both the standalone slot and the entangled password; there is one submit per secret kind.
- The password a slot change's proof is typed with opens the standalone slot and is dropped with
  the unlock, save in one act: *Switch to a YubiKey…* with the vault's password in the same words
  (§13, ruled 2026-11-07) keeps the words the slot opened with — proved right by the slot itself,
  so nothing is typed twice — from the proof to its commit, where they derive the vault's `K_P`,
  and a new password chosen there is kept the same way. Either lives on the ceremony goroutine
  alone, in ordinary memory (the locked pages are for the VMK, the KWK and `K_P`, SCOPE), is
  never logged and never in a state, and the buffer it is kept in is zeroed on every way out of
  the act: Done, a failure, a cancel, a lock, a proof that failed. The guarantee is that buffer's
  alone: the strings the password arrives and travels as — the mailbox's answer, the credential,
  and the copy the commit hands the keystore — cannot be zeroed in Go, as for every password the
  core handles today (a byte path into the keystore was weighed and not taken: R4's normaliser
  takes a string, and a second one for this act would be one more place the same words could
  derive two keys). A recovery key's proof keeps nothing.
- A recovery key typed — at the lock screen, for an act's proof, for an import or an incoming
  file's own key — is parsed into one buffer the ceremony owns (`kdf.ParseRecoveryDigitsInto`,
  the digits gathered in a fixed array zeroed as the parse returns) and handed to
  `keystore.Unlock` by pointer, read in place and never copied into the credential: the buffer is
  erased before every ask, right after every unlock it was handed to, whether the key opened or
  was refused and asked again, and when the ceremony's flow returns, which covers a cancel or a
  lock between the parse and the unlock (the rename audit of 2026-11-29, H3). As for a password,
  the string the digits arrive as cannot be zeroed in Go.
- No rotation is deferred (FORMAT §8), so there is no rewrap loop and no `SwapKey` between
  tokens at the lock screen. A recovered generation that is not the superblock's is reported
  through the vault's `Tampered` state with the tampering reason (FORMAT §6.2, R25) — a spliced
  or rolled-back slot region — never as a key that is behind.

### 2.3 Archive

```
Closed ──Open──▶ Open ──operation──▶ Busy ──commit / abort──▶ Open     Open ──Compact──▶ Compacting ──▶ Closed → reopen
   ▲               │ idle (no readers, no ops)                            Open ──RotateKey──▶ Rotating ──▶ Open
   └───────────────┘                                                      any ErrIndeterminate ──▶ NeedsReopen
```

- **Open**: keys for every version of the registry record unwrapped through
  `Session.UnwrapArchiveKey`, handed to `archive.Open` as candidates, zeroed after. The core keeps
  per archive: the committed **snapshot** — `Files()` and `Dirs()`, taken once per open and
  re-taken after every commit — from which the breadcrumb and the rows come (FORMAT R39; never a
  prefix projection); there is no overlay and no pending vocabulary since 2026-09-09: a row is
  committed or it is not listed, and the running operation's progress is the only in-between —
  a preview **token** (32 random bytes, minted at Open, forgotten at
  Close), a reader count and a last-served time, and two clocks.
- **An operation is a transaction** (ruled 2026-09-09: the staged model — a pending bar, *Save
  changes* and *Discard*, a dirty state with clocks of its own — is gone, as it is from every
  archiver the user compared; WinRAR's practice). Each Add, Replace, Delete, Rename, Move and
  CreateFolder calls `Begin()`, does its work, and ends in `Commit` → receipt → one
  `Session.UpdateRegistry` (`LastStoredSize`, `LastWrittenAt`, `LastSeq`, `Revision`) →
  `archive.changed`; nothing is staged between operations. **An add commits as it goes** (ruled
  2026-11-03, the user's: "add and replace should be atomic per file, as Explorer does: a file
  shows in the list as soon as it is added; cancel drops only the queued files and the one being
  added, and keeps what was added"): `AddFiles` and `AddFolder` commit at **checkpoints** — once
  a file has been written whole and at least one second has passed since the last commit, or at
  least 256 MiB of source were written since it, the next file finds the ones before it
  committed — and at the end as before. A file is never split across two commits; the folders
  made along the way go with the next commit. Each checkpoint is a commit like any other — the
  index sealed, the superblock flipped, the snapshot taken again, the receipt (or a receipt
  owed), `archive.changed` — and a fresh `Begin()` follows on the same operation, which keeps the
  archive's turn throughout, so the plan made before the first write stays valid. What a commit
  keeps is bounded — the superblock is two fixed copies that alternate, and the previous index
  and map are freed into R31's quarantine for one commit, so metadata never builds up past two
  generations — but its work is not: `Commit` validates, encodes, seals and writes the whole
  index, and the `Begin()` after it clones the index whole again (an encode and a decode), so a
  checkpoint's cost grows with the index, two syncs besides (the outside audit of 2026-11-03,
  finding 5, corrected the earlier "costs the same whatever the archive holds"). That is why
  checkpoints are rate-limited. A `Replace` replaces one file in one transaction and commits
  once, at its end; it has no checkpoint. *Cancel* on a running Replace, and on a running Add for
  the transaction open since its last commit, is `Abort`: nothing more is published, and the
  bytes it wrote lie in extents the committed free map still holds free, so nothing is lost and
  nothing leaks; what an add's checkpoints committed stays. An add that fails part way keeps what
  its checkpoints committed as a cancel does: the open transaction is aborted, the operation ends
  with its error and the outcomes of the committed files, the error line stands as before, and
  the list shows what landed. A Delete asks first, on the page —
  "Permanently delete 3 files and 1 folder from ECON 280? A folder takes everything beneath it.
  This cannot be undone." — and then commits; a deleted file is unreachable from then on — no
  live index carries its key — and its bytes leave the file at the next compaction (FORMAT R32,
  narrowed 2026-09-13: unreachable, not erased).
  Rename, Move and CreateFolder commit at once, with no question. **Space comes back** (ruled 2026-09-09, after an emptied archive stood at 8 GB; the in-place form
  ruled 2026-09-10): a cancelled add's appended bytes are truncated at `Abort` (the archive
  layer's rule); a commit that frees the tail of the file is followed at once by a second, empty
  commit that truncates it — R31's quarantine lasts one commit, and that commit is this one, so
  the losing superblock never points past the end of the file; and after any commit — and when the last reader holding an extent closes (or any reader, while the figure is a zero made with readers holding extents on an archive with unused space: that zero may be the reader's doing; the outside audit of 2026-11-04), when an operation ends and when the archive is opened — the core plans a
  *Reclaiming space* run, FORMAT R40's in-place compaction. The plan is made **off the commit's own call**
  (ruled 2026-11-03; it ran on the edit's path under the handle's turn until then, and a delete on a fragmented archive stalled for
  seconds behind it): the snapshot is copied under the archive's own mutex as before and the dry run walks on a goroutine of
  its own, one plan at a time per archive, a newer trigger superseding the plan in hand, which is dropped and made again. Its
  figures are kept on the open archive, never in the registry, and shown: `ArchiveStat.Reclaim` and `ArchiveSummary.Reclaim`
  (§3) — what the whole run would give back, what it would move, whether the dry run walked it to its end (a run longer than the
  walk's bounds is answered for what was walked, which is a floor, and the page then shows no in-place figure rather than a low
  one), and the change it was made at — announced by `archives.changed`. A closed archive has none; what only *Compact* reaches
  is `FreeSpace` less what the run gives back. An add's checkpoints are the
  exception: the add still runs and holds the archive's turn, so the run is planned by its final
  commit, or by the operation's end when nothing was left to commit after the last checkpoint. The plan is made on the free map in
  memory first: live extents in offset order, each into the earliest published hole wholly
  before it that holds it, a file no hole before it holds skipped, an extent a reader holds left
  where it lies for this run. The core starts the run by itself only when the whole run — the plan dry-run commit by commit in memory, a
  source one commit frees becoming a hole for the commits after the next (R31's quarantine), so
  that deleting the first of three equal files counts the two moves it takes and not the one
  the first commit can make — was walked to its end, would give the file system back **64 MiB or more** of the tail, is at least a quarter
  of what it would have to move, and moves **256 MiB at most** (the owner's softening, 2026-11-03: under a second on an SSD,
  half a minute on a slow disk at worst; the quarter is then implied, and kept); a free tail with nothing to move stays
  automatic. A larger run waits for the user's **Reclaim space** (`ReclaimSpace`, §3), which the page offers beside the figures:
  the same operation with `Requested` set, for an archive that is open — it opens nothing by itself — refused only when the
  last whole plan at the archive's current state says nothing comes back (`archive.nothing_to_reclaim`), with no worth gate,
  a budget per commit of 64 MiB or eight times the sealed index when that is more (so the reseal each commit makes stays at or
  under an eighth of the work), its guard's share the rule's or the ratio its first whole plan promised, whichever is larger,
  and a stop once it has moved half again what that plan said it would (a whole first plan that promised a tail and no move bounds the run at
  nothing moved: it gives the tail back and stops before any move, the outside audit of 2026-11-04); a first plan cut short sets neither, and the run goes
  on until no more space comes back or the user cancels. Both runs grey the commands as before (ruled for 1.0, 2026-11-04);
  the operation keeps `Requested` so a later ruling can let the core's own run yield. The dry run takes the same budgeted steps the run will, since a
  budget changes which holes coalesce and so which files move, and the run itself stops, as a
  run cut short and not as a failure, if what it has moved ever exceeds four times what has come
  back and what the fresh plan still promises (the outside review of the implementation) — the floor measures bytes returned, not the size of any hole, since a hole filled
  behind a file that cannot move returns nothing, and a 64 MiB hole at the head of a 100 GB
  archive is not worth moving 100 GB for (that is what *Compact* is for, on request). Each commit moves as many extents as fit in a budget of **64 MiB** of ciphertext — an extent
  larger than the budget moves alone, in a commit of its own, since it cannot be split and would
  otherwise never move — so an archive of many small files does not pay one index rewrite per
  file, and each is planned afresh — the commit's own index takes a hole and the sources just moved are in quarantine,
  so one plan is never worked through across commits; when the hole the plan wants is
  still under R31's quarantine — freed by the commit just made, with no tail follow-up to
  publish it — the run's first commit is the empty one that does; the tail is cut by the follow-up commit as it comes free — and a move commit, like the
  publishing one, places its own index outside the run that follow-up will cut, appending it
  if no other hole holds it, so what comes back is never less than the plan promised (the
  adversarial proof of 2026-09-10). Progress is by bytes moved, and what came back is said
  separately, as `OpView.Returned` (§3) in the foot's done line ("Reclaimed 1.2 GB in Photos 2024"; a run of the core's own that
  gave nothing back says nothing — §6, *The foot*; it was a
  toast until 2026-10-18 — while the user's run always says what came back, nothing included: "Reclaimed no space in Photos
  2024: the files that remain cannot move lower"); `Returned` and `Moved` are kept current after every commit, so the foot can
  say what has come back so far, and `Ended` says why a run stopped that was neither cancelled nor failed; a cancel is honoured at any chunk of the copy — an aborted
  commit leaves the originals live and its copies in free space — and *Force close* (the kill
  switch, below) cancels it too, the archive consistent and simply less compacted, and **nothing takes the run up
  by itself** (ruled 2026-11-03; the next qualifying commit resumed it until then): on that handle the next commit only makes
  the figures again, until the user asks for *Reclaim space* or the archive is opened again; a run the guard stopped is not
  held, and the next qualifying commit may start one. A reclaim that fails after the user's own edit committed reports the edit
  saved and the reclaim incomplete, never the edit failed; a move commit's own metadata may
  leave the file larger for a moment (the free map is always appended), which the follow-up
  commit takes back. The whole-file *Compact* stays on the Archives page for what a move cannot
  serve (a file larger than every hole before it) and for a full defragmentation on request.
  The floor, the quarter and the budget are constants for now. **Compact and RotateKey are
  gated on `Session.Live()`** before they start (`NeedsUnlock`); an operation's own commit is
  not — the archive key is in memory — and the receipt it owes waits for the session. The
  commit — index seal, free map, two syncs — runs under the archive's own mutex only, so the
  state mutex stays short and a lock trigger is never held up by I/O; the receipt is written
  under the state mutex right after. A lock that lands between the two, a hardware trigger
  inside the ~2 s suspend budget, or a slot-change ceremony holding the handle leaves a
  **receipt owed**, held in memory, applied when the ceremony ends or at the next unlock before
  any archive is opened (dropped if the record's kid moved), shown as "saved; vault record
  pending". A receipt is its vault's (ruled 2026-12-11): the handle carries the vault it was
  opened under, its vault ID at its path; a receipt that comes due while another vault is
  selected, or a copy of that vault's file at another path, is written nowhere and owed to no
  one, the handle shows it pending, and the file is the receipt, adopted at the archive's next
  open under its own vault; a receipt owed is paid only into the vault at the place it was owed
  to, and a newer receipt of the archive written first supersedes it, so that the record never
  moves back; and a record the registry does not hold is never counted as paid.
  On reopen a file whose `last_seq` is **behind** the record's is reported as an older copy
  restored, never adopted silently; one **ahead** of it is a receipt that was lost (a crash before
  the next unlock) and is adopted, the next registry write recording it; the file's size is not
  compared — an aborted transaction's tail leaves the file larger at the same `seq`, and the
  archive layer reclaims it.
- **What a cancel means, by kind** (ruled 2026-10-18, phase 3 of the design review's direction
  4). The core can stop any operation through `CancelOp` (a context the work checks), and a
  commit is never cancelled (`op.committing`, §3); which ones the page offers to stop is the
  page's rule, `lib/ops.ts` `cancellable`. It read, until this ruling: "A compaction they did ask
  for, a rotation and a verify are not the user's to abort halfway, and an extract has already
  written files on disk" — so *Cancel* was withheld from a verify and an extract by choice,
  though the core stops both. *Cancel* is now offered for an add, a replace, a reclaim, a
  *Refresh fingerprint* and an extract, and for a drag out while it stages (§3):
  - a replace is `Abort`: nothing is published (above); an add aborts the transaction open
    since its last checkpoint — the file being written and the queue — and keeps what its
    checkpoints committed (above); it ends `op.cancelled` with the outcomes of the committed
    files in its `Results` (added, replaced, skipped and failed as they were) and none for the
    rest, and the done line counts the files added or replaced among them against the files the
    add set out to write — the plan's adds and replaces (`Items`), as a stopped extract's second
    number is its plan, so a skip never counts toward either number and stays in *Details* (the
    owner's ruling on the outside audit of 2026-11-03): "Stopped. 6 of 20 files were added to
    Photos 2024", with *Details* when one of the committed was skipped or failed, or "Stopped.
    Nothing was added to Photos 2024" when no file was committed (§6, *The foot*). A cancel that lands while a checkpoint commits is taken: the
    commit lands and the add stops after it;
  - a reclaim stops at the next chunk, the archive consistent and less compacted (above);
  - a *Refresh fingerprint* (`Verify`) stops at the next MiB its hash reads, and records nothing:
    `LastCiphertextHash`, `HashAtSeq`, `LastSeq` and `LastStoredSize` stay as they were, so the
    fingerprint is the one there was before;
  - an extract stops between files, each file being all-or-nothing, so no half-written file is
    left; it ends `op.cancelled` with the outcomes of the files written before the cancel in its
    `Results`, nothing after the cancel is attempted, and what it wrote stays where it is, since
    those are the ordinary files the user asked for — the done line counts them: "Stopped. 6 of
    15 files were written to D:\Archives\Photos 2024" with *Show in Explorer*, or "Stopped.
    Nothing was written" (§6, *The foot*).
  A compaction the user asked for and a re-key run to the end — the rule's own words, kept for
  these two: they "are not theirs to abort halfway". A compaction rewrites the whole file and a
  re-key is two registry writes around a file write (R33, below), and an end halfway serves no
  one. The core can still cancel one for reasons of its own — a kill switch, the shutdown (§5) —
  and a compaction or a re-key that ends `op.cancelled` so is said as a stop, "Stopped. Photos
  2024 is as it was". The two dialogs say so before they start
  — *Compact* "… It runs to the end once started.", *Re-key archive* the same second sentence —
  the foot shows no *Cancel* while one runs, and the operations' flyout says *Runs to the end*
  where its *Cancel* would stand (§6, *The foot*). A user's *Cancel* ends in a neutral line in the
  foot, never a toast (ruled 2026-10-18; it was the neutral "Adding 3 files: Stopped." toast of
  2026-10-14).
- **An open archive has no timeout of its own** (ruled 2026-09-10; DESIGN §10 amended). It stays
  open — its keys in memory — until it is closed, whether or not the vault is locked: a lock
  locks the keystore, not an archive already open, and a timer that closed the archive under the
  user's eyes was found to cut work off for no reason.
- **Leaving is explicit** (ruled 2026-10-18, phase 4a of the design review's direction 3; it
  replaces 2026-09-10's "leaving the page closes it", whose aim — no timer and no stray click cuts
  work off, and an archive is open only while the user keeps it so — this keeps). An archive
  closes only by an act that names it: the × on its row in the rail (§6, *Rail*), the Archive
  page's *Close* — in its head, and in its locked line and its `archive.needs_reopen` bar, by the
  same word — the Archives page's *Close* in its two *More* menus, its locked line's *Close
  archive* / *Close all* and the lock screen's *Close it* / *Close them* (one meaning for *Close*,
  app-wide; ruled 2026-10-19), opening another archive (the
  page holds one at a time, and the one it held is left as its × leaves it), *Delete archive…*
  (§13, which leaves it on consent), and the window closing (`LeaveAll`, below, unchanged). A
  route change — the rail's *Archives*, *Vault* or *Settings*, Alt+Left — keeps it open and
  mounted in the core, its rail row standing, and the page comes back to the same folder, sort
  and selection: the store keeps them while another page is up (`store.page`, the sort,
  `store.sel`), and the core is asked for that folder again on the way back, so what changed
  meanwhile lands and the selection keeps the ids that still exist. Each of these acts but the
  window's is `Archives.Leave`, the graceful leave, and it closes the archive at once and destroys
  its DEKs — or, when one of its own operations is still running, when that operation ends,
  since closing the handle under an add the user started is the cut-off this rule exists to
  avoid — unless a body is still being served over the preview transport, in which case the
  archive is **draining**: the token admits no new request, every bound method but `Close`
  answers `archive.not_open`, the bodies in flight finish, and the archive closes itself after
  the last (§4). That is all a page's own preview needs; the external player that will need
  more — new range requests after the archive's *Close* — gets a file-scoped lease with a deadline of
  its own, bound to the playback the user started and never renewed by a request, decided when it
  exists. **An archive left while something still holds it** — its own operation, or a preview
  body — stays named by `VaultStatus.Opened` until it lets go. Its page, when it is the one shown,
  stands with *Add*, *Extract…*, *Rename…* and *Delete…* greyed — "This archive is closing.
  Nothing more can be done in it." — a caption line in the head saying why it still stands,
  "Closes when its operation ends" while an operation on it runs and "Closes when the preview
  ends" otherwise, and the head's *Close* turned into ***Force close***; its rail row loses its ×,
  since a second leave would do nothing, and the Archives page's *More* offers *Force close* for
  it, as for any archive a *Close* left that is still held; so do the buttons that left it — the
  `archive.needs_reopen` bar's *Close*, the Archives page's locked line and the lock screen's
  notice each read *Force close* (*Force close all*, *Force close them* for several) once every
  archive they name is still held after their leave (`lib/leave.ts`; ruled 2026-10-19). *Force
  close* is the kill switch,
  `Archives.Close`, titled with what still holds the archive ("An operation is still running on
  this archive. Force close cancels it and closes the archive now.", or the same of a preview):
  it closes now, readers or not, dropping every in-flight body (§4) and cancelling an operation of
  its own that is running — it never waits behind an add or a verify: the token dies and the
  bodies fail first, and the handle closes as soon as the cancelled operation has let go. It is
  greyed with `archive.compacting`'s words while the archive compacts, since the core refuses a
  close then rather than cancel a compaction. The page and its rail row go as soon as the core
  says the archive closed, whatever closed it — the Archives list's `Open` false, read after the
  last open landed, or a status that stops naming an archive it had named — save the one a
  *Delete archive…* dialog has let go of, which stays under the dialog until it ends; and an open
  of an archive the list says is closed always asks the core (`Archives.Open`, which joins a
  handle the core still holds or mounts a new one), never just shows the page the store kept.
  The Archives page's locked line and the lock screen's archives-open notice leave as every
  *Close* does, under *Close archive* / *Close all* and *Close it* / *Close them* (§6, *Archives
  open while the vault is locked*; ruled 2026-10-19 — they were the kill switch under those
  words): the kill switch stands there only as their *Force close*, above.
  **Closing the window closes, or drains, every open archive** (`LeaveAll`; ruled 2026-09-10, the user's own rule: "closing
the window should exit the archive; minimising to the taskbar is not that") — and **the close
button never means "to the tray" until the user has said so** (ruled 2026-09-13: "we must not
default to going to the tray"): the first close — the button, Alt+F4, the taskbar's close —
is cancelled and the page asks, in its own dialog, *Quit* or *Keep running in the tray* —
*Quit* the accent and the default, first in the foot band, with the focus on it as the dialog
opens and Enter pressing it, and *Keep running in the tray* the standard button beside it, with
no third (ruled 2026-10-17, the user's: the default is Quit, so the close still never defaults
to the tray) — with *Remember my choice* unticked, kept for whichever of the two is pressed.
While an operation runs the question says so under its line, naming it and what each answer
does (ruled 2026-11-03, the user's) — "Adding 20 files to Photos 2024 is still running. Quit
stops it; in the tray it goes on.", the latest begun with "… and 1 other operation are still
running. Quit stops them; in the tray they go on." for more — and once up it stays until it is
answered: an operation that ends meanwhile neither takes it down nor quits anything, and the
sentence then says "Adding 20 files to Photos 2024 has finished." (`lib/closing.ts`; a polite
live region, so the change is read out too).
The close button in the dialog's top-right corner and Esc cancel the question: the dialog
closes, the window stays, and nothing is remembered; a click on the backdrop is nothing.
The answer, remembered or not, is `Settings.CloseAction` — `ask` (the default) · `tray` ·
`quit` — and the Settings page shows it as *When the window closes*, three radios, *Ask each
time · Keep running in the tray · Quit*, each applied the moment it is chosen (§6, *Settings*),
so the remembering is undone there too. *Quit* is the shell's Quit
(§3: `ResolveForShutdown`, `app.Quit()`) with no second question: the close question named
what runs and said that *Quit* stops it, so its answer is the quit's confirmation (ruled
2026-11-03; a native "N operation(s) are still running. Cancel them and quit?" used to follow
it). With *quit* the close never asks this question, but a quit while an operation runs asks
its own (§2.4, *The quit question*); a close the shell performs itself (a lock trigger's,
Quit's own) never asks. With *tray* the window's close —
which takes it to the tray and destroys it, §2.4 — calls `LeaveAll` in the shell, so an
  archive whose window was closed closes, or drains, exactly like one its *Close* left, and a
  window recreated from the tray starts at the list. Minimising to the taskbar is not a close:
  the page stays mounted and the archive open. When the external player exists (§4), closing the
  window while something is still being served to it **asks once** before the archive goes —
  the words and the shape decided then; marked here so the close path is built with the
  question in mind. An archive nobody is looking at is still open: one left open on an
  unattended, unlocked desktop — the window open or minimised, its page shown or another — stays
  open, past the vault's own lock, until someone closes it or closes the window — an accepted
  concession, written into DESIGN §2 and §10, chosen over a timer that cut work off; since
  2026-10-18 a visit to another page no longer closes it either, and the rail's row names it from
  every page, so it is never open out of sight.
- **What stays usable after a lock** (DESIGN §10): `Page`, `Stat`, `PreviewText`, `Extract`,
  `PreviewURL`, in-flight readers, and the operations — `CreateFolder`/`AddFiles`/`AddFolder`/
  `Delete`/`Rename`/`Move` — each committing the archive and owing its receipt; Compact,
  RotateKey, Open and Create need the session — `Open` included when the handle already exists:
  a handle the core opened for an Archives-page operation is never mounted by a page while the
  vault is locked (`vault.needs_unlock`), so a lock never hands a page an archive it did not
  have. The frontend keeps an open archive's view mounted across a lock (its locked banner, §6
  *Notices and their tiers*, names the archive and says it is still decrypted and its changes
  still saved — ruled 2026-10-18; it read "The vault is locked. This archive stays open while
  you are here.", which said neither; nothing new can be opened). `VaultStatus.Opened` (§3) names
  every archive so held, and a lock does not empty it.
- **The Archives page's operations never ask for the archive to be opened first.** While the
  vault is unlocked, *Refresh fingerprint* (the core's `Verify`, below), *Compact…*, *Re-key archive…* (*Rotate key…* until 2026-10-17) and every other record-level operation on
  an archive whose page is not open unwrap the archive key with the session's `KWK`, open the
  file for the operation, and close it — the key destroyed — when the operation ends; an archive
  whose page *is* open uses that handle. The one-handle-per-path rule of the archive layer is
  kept by the core: an operation on a closed archive opens it as the core's own handle, and a
  page opening it meanwhile joins that handle rather than opening a second. The temporary
  unlock of a later version has its own rules and is not this.
- **Compacting**: refused unless Open and clean; previews for the archive are quiesced by
  draining (stop minting URLs, refuse new requests, wait for in-flight handlers, with a timeout
  that aborts the compaction); every core entry point answers `archive.compacting` from core
  state without touching the handle; progress is coalesced to ~10 Hz; any return from `Compact`
  means the handle is finished: `Close`, reopen the path, decide from the file (the new hash and
  size go to the registry with `HashAtSeq = LastSeq`). Compact is refused when the estimate
  (live bytes over measured throughput) does not fit before the absolute cap, and — before it writes a byte (ruled 2026-11-04)
  — when the drive the archive is on has less free than the fresh copy needs, about `Size − FreeSpace`
  (`ArchiveStat.CompactNeeds`): `archive.compact_no_space`, the error carrying `Needed`, `Free` and `Volume` so the dialog can
  say "Only 12 GB is free on D: and Compact needs about 45 GB". The drive is measured again, against the committed size, once the
  operation has the handle and before the fresh file is created, since an add that held the handle meanwhile can have grown the
  archive past the room (the outside audit of 2026-11-04): that refusal is the operation's outcome (`OpView.Error`
  `archive.compact_no_space`, the archive left open as it was). A drive that cannot be measured is not refused on a guess. **A compaction
  says what it gave back** (ruled 2026-10-18; only a reclaim did): its `OpView.Returned` (§3) is
  the file's size as the compaction started less the fresh file's, recorded once the fresh
  file's receipt is and before the reopen, so a reopen that fails does not lose it — 0 for a
  compaction that failed or whose file did not come out smaller — and the done line says it,
  "Compacted Photos 2024: 2.9 GB given back", or "Compacted Photos 2024" at 0 (§6, *The foot*).
- **RotateKey** is registry-first (FORMAT R33, DESIGN trap 21): gate (open, writable, clean,
  readers drained); new key and kid; registry write #1 — append the current version, retire the
  old with `RetiredAt`, move `CurrentKID`, in one update, made only while the handle is still the
  installed one (`archive.not_open`) and only into the vault the archive was opened under
  (`archive.not_found` while another vault is unlocked; ruled 2026-12-11), so that the file is
  re-sealed only after its own vault holds the version; `archive.RotateKey`; registry write #2
  — the receipt, performed even when the rotation returns a receipt with `EnvelopeStale`, which
  is then reported with `RepairEnvelope` offered. Rule A: content and layout publish to the file
  first and the registry records the receipt after. Rule B: key changes publish to the registry
  first and the archive adopts them after.
- **NeedsReopen**: `ErrIndeterminate` from any commit closes the archive and says what happened;
  Reopen shows which state won. **Verify** is an explicit op that re-hashes the file and refreshes
  `LastCiphertextHash` with `HashAtSeq`; Save never hashes. Verify is also where a torn or
  unrewritten envelope is made good (FORMAT R33): an archive that opened with `EnvelopeStale` is
  rewritten with `RepairEnvelope` **before** the hash is taken, so the file goes back to
  describing itself and the hash recorded is of the file as it now stands. A compaction heals it
  the same way, since it writes a fresh envelope and records the new hash; an open never writes.
- **Refresh fingerprint** is the page's name for `Verify` (ruled 2026-10-18; it was *Verify*, its
  strip said *Verifying* and the pane "Last verified N saves ago"). The call keeps the core's
  name; the command is named for what it does — SHA-256 over the file's raw bytes, recorded with
  `HashAtSeq`, `LastSeq` and `LastStoredSize` — since it authenticates no chunk and checks nothing
  inside the file, and "verified" promised a check that never ran. The hash is the archive's
  *fingerprint*: it tells this file from another copy of it, such as a restored backup; it is
  shown in *Details…* (§13) and used nowhere else. Verify also clears the open
  archive's `CopyMismatch`, since the registry then names this copy, as the next commit does; the
  `archive.copy_mismatch` note says so in its second sentence — "This is not the copy the vault
  saved last; maybe an older backup. Your next save, or Refresh fingerprint, makes it the current
  one." — and on the Archive page carries a small standard *Refresh fingerprint* at the bar's end
  that runs `Verify` on that archive, the layer's foot showing it (§6, *The foot*), greyed while Locked
  (`vault.locked`'s sentence as its title) or Tampered (the Tampered banner's title, §6) as the
  Archives page's command is. Only Verify and Compact take a fingerprint: a create records
  `LastSeq` 1 with `HashAtSeq` 0 and an ordinary save moves `LastSeq` alone, so most records have
  none. The Archives page's details pane ends its facts with a *Fingerprint* row
  (`lib/archlist.ts` `fingerprintOf`), drawn only from the record read whole (`Archives.Details`)
  and so never while Locked — the summary of an archive a lock left open carries `HashBehind` 0
  for want of a registry, which would claim a match nobody measured. It says one of four things:
  "Not taken yet", in the third ink, when no hash was ever taken (`HashAtSeq` 0 and an all-zero
  hash); "From before the last save" when a hash exists and the row's receipt is owed, since the
  file then has saves the registry has not counted; "Matches the last save", after the check in
  the accent's ink — the only one of the four with the check — when `HashBehind` is 0; and "From N saves
  ago" otherwise. The record is read again whenever the row's `HashBehind` or `ReceiptOwed`
  changes or the vault unlocks, so the fact never stands on an older record for longer than one
  `Details` call; and since `HashAtSeq` only moves forward, a summary whose `HashBehind` has fallen
  below a stale record's `LastSeq` proves a hash was taken since and is believed over that record.
  The command has no ellipsis and no icon, and is greyed while Locked, while Tampered (it is a
  registry write), and on a forgotten record or one being compacted (§6).

### 2.4 Window and tray

`None ⇄ Open`. The window is destroyed on close (`DisableQuitOnLastWindowClosed`; decided by use
on 2026-09-13 — destroy, not hide: a reopened window shows nothing worth ~130 MB resident — and
the close reaches the tray only when the close question of §2.3 says so; the `closeToTray`
destroy/hide setting is gone) — its destruction closing, or draining, every open archive, `Core.LeaveAll`
(§2.3) — and recreated from the tray or a second launch through one
`ensureWindow()` in the shell (`app.Window.GetByName` then `NewWithOptions`); the tray's
`AttachWindow`/`ShowWindow`/`ToggleWindow` helpers are not used — they assume a window that
exists at tray creation and that close only hides. Tray: three states — Locked, Locked with
archives open, Unlocked — each with a light and a dark icon set together, drawn by
`internal/brand` at the system's small-icon size (`SM_CXSMICON`, 20 px at 125 %), the size Wails
makes the tray's icon at, so that nothing scales them (they were drawn at 32 and scaled down,
which blurred them); the figure is still a ring for Locked, the ring round an accent dot while
archives are open, and an accent disc with an ink dot for Unlocked, not the mark (the mark's
tray states, fork C, are left open). The tray names the vault (ruled 2026-10-14; the name is
`VaultStatus.DisplayName`, which follows a *Rename…* at once, §3): one line — the display name,
its state and, while unlocked, the nearer deadline in the foot's words that never tick (§6):
"Personal vault — Unlocked · locks after 10 min idle", "… · session ends 16:42", "Personal
vault — Locked" — is the menu's first item, greyed, and the tooltip's start. **The running
line** (ruled 2026-10-18, direction 10) is a second greyed item under it, there only while an
operation runs — removed from the menu, never left blank, when nothing does (`tray_windows.go`
`runningLine`): the latest operation started (a tie in `StartedAt`, whole seconds, goes to the
greater id, so the pick does not flicker), as its verb and the archive's name — *Adding to*,
*Replacing in*, *Extracting from*, *Refreshing the fingerprint of*, *Compacting*, *Reclaiming
space in*, *Re-keying*, *Dragging out from*, and *Working on* for a kind it does not know — the
name taken from `VaultStatus.Opened` and the bare verb (*Adding*, *Extracting*, … *Working*)
when the operation's archive is not among them; then " · 58%", done over total floored, 100 only
when it is done and absent while the total is unknown; then " · +2 more" when others run:
"Extracting from Photos 2024 · 58% · +1 more". A label's `&` is doubled. So that the figure
moves while an operation runs, the tray follows `op.progress` and `op.done` as well as
`vault.state` (the shell's `Emit` hands it each `OpView`; the core emits no status as an
operation starts or runs), and an operation it has seen end is never brought back by a late
event. The words are set by one goroutine of the tray's own, and only when they change, since
setting a tooltip waits on the main thread and an operation's goroutine must not. The tooltip
is the header's line, then " · 1 archive open" (" · N archives open"), then " · " and the
running line (it said "N operations running"); Windows cuts a tooltip at 127 UTF-16 units.
The menu reads *header* / *running line* / Open / Lock now / Quit,
where Open reads *Unlock…* while the vault is locked — with archives open or not (ruled
2026-10-17; it used to stay Open while archives were open, since the window shows their page
and a ceremony begun under it would run unseen) — and begins the ceremony — the YubiKey where
the vault has one, the password otherwise, as the lock screen's first button does — before it
shows the window and emits `shell.unlock` (no payload), which the page answers as the locked
banner's own Unlock does, with the lock scene over whatever page it holds, so the ceremony is
seen running; the page ignores it with no vault configured or the vault already unlocked, and a
refusal of the begin (setup needed, the Smart Card service missing) is the lock screen's to
say (*Close all
archives* went 2026-09-13: the window's close already closes, or drains, every open archive (`LeaveAll`), and while the window
is up the page closes archives; a tray item that changed the core under a page that did not
refresh was worse than none). The menu's *Quit* with an operation running shows the window
first and asks there (below).

**The quit question** (ruled 2026-11-03, the user's; it was a native Yes/No message box, "N
operation(s) are still running. Cancel them and quit?"). A quit asked for while an operation
runs is asked by the page, in its own dialog: *Quit Enfold?*, the close question's sentence
with "Quit stops it." alone — "Adding 20 files to Photos 2024 is still running. Quit stops
it." — and *Quit*, the accent and the default, first in the foot band, with the focus on it as
the dialog opens and Enter pressing it, and *Keep running* the standard button beside it, with
no tray and nothing to remember; Esc and the corner's close are *Keep running*, and a click on
the backdrop is nothing. It has three ways in. The close with no preset (*Ask each time*) asks
the close question (§2.3), which names the operation itself, and its *Quit* is the
confirmation: the shell does not ask again. The close under the preset *Quit*, which never asks
and never goes to the tray: the shell cancels the close, shows the window (a minimised one
included) and asks the page, `shell.quit` carrying the operations that run. The tray's *Quit*:
the shell shows the window first — making it again, as *Open* does, when it went to the tray —
and asks the same question on it. The answer comes back as `Shell.QuitDecided(proceed)` (§3):
*Quit* runs the rest of the quit — out of sight, `ResolveForShutdown`, `app.Quit()` — whatever
runs by then; *Keep running* changes nothing, and the next quit asks again. Once up the
question stays until it is answered: an operation that ends meanwhile does not take it down and
nothing quits by itself — the sentence then says "Adding 20 files to Photos 2024 has
finished." and *Quit* simply quits — and while it is up the window's close, under any setting,
and the tray's *Quit* again show the same question again rather than asking anew, going to the
tray or closing under it (`main_windows.go` `closeGate`, `quitGate`). The shell reads the
operations after it has shown the window, so that an end it emits from then on reaches the page
that asks; a window made again names them from the event before its own first status has
answered, and one that ended between the shell's two reads is named finished. With nothing
running a quit ends at once, as before. An unlock in progress with nothing else running keeps
the native question, "An unlock is in progress. Cancel it and quit?": the page's question is
about operations, and the ceremony has the lock stage; with an operation running as well, the
page's question is the one asked, and its *Quit* stops both.

**The window's theme** (ruled 2026-11-01, phase 5). The window is made in the theme the setting
resolves to at that moment — *Light*, *Dark*, or for *Follow Windows* Windows' own app mode —
and never in Wails' `SystemDefault`, whose own listener would put the caption back on Windows'
theme at its next flip, over an explicit choice; every change after that is the shell's.
Windows' own app mode is read from the registry itself (`AppsUseLightTheme`, Wails'
`w32.IsCurrentlyDarkMode`): Wails' `Env.IsDarkMode` answers false until the application runs,
and the first window is made before it does. A saved theme reaches the caption at once:
`SetSettings`, once the file is written, emits `settings.changed {Theme}` (the theme alone,
nothing of the registry), and the shell sets the window's dark mode
(`DWMWA_USE_IMMERSIVE_DARK_MODE`, 20, through Wails' `w32.SetTheme`) and the caption's colour
(below), has DWM redraw the frame (`SetWindowPos` with `SWP_FRAMECHANGED`, since that call
repaints only the client area) and moves the window's background colour with it — the ground
shown before the page paints and where a resize uncovers the window, the painted ground's first
row (§6, *Controls*), the stylesheet's `--ground-paint`, #D5D3D5 light and #262526 dark. The
window is Solid and opened at the app's root (Mica and its switch went with the painted ground,
ruled 2026-11-02). **The caption's colour** is that same first row (`DWMWA_CAPTION_COLOR`, 35,
through Wails' `w32.SetTitleBarColour`), so that the caption and the page's top row meet with no
line (ruled 2026-11-02). **While the touch's green is up** (§6, *Lock screen*) the caption takes
the green instead, the touch's plain top — the stylesheet's `--touch-top`, #0D695E light and
#0B4B43 dark — with its text white (`DWMWA_TEXT_COLOR`, 36, through Wails'
`w32.SetTitleTextColour`), so that caption and page are one surface as the demo drew the touch
(ruled 2026-11-03; the caption stayed the ground's grey over the green). The page says when the
green comes and goes (`Shell.StageGreen`: as the lock stage mounts, as its own change begins —
the wash's fade in or out, the scene's lift after Done, or the scene's entrance where the stage
arrives already green — and as the stage leaves), with how long that change takes and the curve
it runs on, both read off what the browser runs, since only the page knows; the shell sets the
green and the white under the same guards as the ground, below, and as the green goes gives the
caption the ground's colour again and its text back to DWM (`DWMWA_COLOR_DEFAULT`), which picks
it against the caption's colour. **The caption changes as the page does** (ruled 2026-11-03; it
changed in one frame while the page dissolved over 220 ms): the shell eases its colour and its
text's from what the caption shows at that moment to the look the page now shows, over the
duration the page says and on its curve, mixed in sRGB as Chromium composites the wash's
opacity, or the scene's, over the ground, so that the caption is the page's first row at every
frame — the text from the ink DWM draws on the ground to white and back, its last frame giving
it to DWM: black in light, and on an inactive window the grey DWM dims it to, #7F7E7F, both as
probed on build 26300; white in dark, not probed, so that an inactive window there may step at
a fade's first and last frames — in frames every 8 ms on the main thread, each setting the two
colour attributes alone, with the frame re-read at the first and the last (`fadeFrameChanged`
adds it to every frame, should a caption be seen to hold still until a fade ends). A change
the page draws at once is the caption's at once: 0 ms under reduced motion and for a stage
loaded again mid-touch, which no entrance brings in; and so are a theme, a guard and a backstop
below, each of which stops a fade running, while a word from the page during a fade starts the
next from where the caption is. A stage that arrives already green as its scene flies in (a
pending touch adopted by an unlock begun over an open archive, §2.2) says so as the scene's
entrance begins, after its gap, with the entrance's length and the curve of the window's first
row through it: the scene's opacity times the share of that row its top edge covers, which is
none until the edge, 8 px down at first, reaches the row, past half the entrance (2026-11-03;
said as the stage mounted, it turned the caption green some 200 ms before the row). Where no
page says so the shell restores the caption itself: the green is held for
the window it was said in, so a window made again from the tray wears none until its own page
says so; and a vault state with no ceremony on the stage while the green is up takes it down
after two seconds — longer than an unlock's Done stands on the green, the settle and the scene's
leave — unless the page has spoken since or a ceremony has come back. The window is made with
the ground's colour, never the green, as Wails' `CustomTheme`, which Wails applies only as it
makes a window, so the caption is never DWM's own while the page loads; the shell sets it again
with each theme it sets. DWM draws its own caption in three cases: on
Windows 10 (before build 22000), which ignores the attribute, so there a line shows where the
caption meets the page; under a contrast theme; and where the user has asked for the accent
colour on title bars (`ColorPrevalence` 1 under `HKCU\SOFTWARE\Microsoft\Windows\DWM`, a missing
value read as 0), so that choice stands. In all three the touch's green stays off the caption
too, and in the last two the shell gives a caption it had painted, its colour and its text's,
back to DWM (`DWMWA_COLOR_DEFAULT`), and it reads both afresh whenever Windows says its
colours may have changed (`WM_SETTINGCHANGE`, `WM_SYSCOLORCHANGE` or
`WM_DWMCOLORIZATIONCOLORCHANGED`, seen through Wails' `WndProcInterceptor`), since Wails' own
`SystemThemeChanged` comes only when the light or dark mode moves. The window's border
(`DWMWA_BORDER_COLOR`, 34) stays DWM's: it is the window's edge against the desktop and the
windows beside it, and it carries the accent setting too. While
the setting is *Follow Windows*, a flip of Windows' own mode (`SystemThemeChanged`) is followed
the same way, the page following it through `prefers-color-scheme`; *Light* and *Dark* stand
through it. A change that comes while the window is being made waits for its page to load
(`WebViewNavigationCompleted`, its listener attached as Wails adds the window) and is applied
then — the touch's green, which a page can say before that load lands, included — never while
WebView2 is still being created: Wails pumps the main thread's messages
meanwhile, and a background colour set from there reaches a WebView2 that is not ready, which
stops the main thread or ends the process. A save that leaves the resolved theme, the
caption's colour and its text's as they were repaints nothing, as does the green said again; and
under a contrast theme the caption is Windows' own: its dark mode is left alone, as Wails leaves
it, and its colour is DWM's (above).
(It was set only when the window was made, so a saved theme left the caption stale until the
window was made again.)

**Boot order in the frontend:** subscribe to every event at module scope, before the first
`await`; then `Vault.Status()`. `VaultStatus` and every `vault.*` payload carry one `Seq`
incremented under the state mutex; the frontend applies a payload only when its `Seq` is
greater than the last applied. `archive.changed {ID, Seq}` and the per-archive `Page`/`Stat`
replies carry a per-archive seq that says how fresh the tree is: a reply is applied when its
`Seq` is not older than the last applied *and* it answers the page's newest request (a request
token — a later `Page` for another folder, sort or offset at the same `Seq` is not stale; an
older request's reply is); a `Page` whose `Seq` is newer than the pages the list already holds
restarts the listing from offset zero, since rows may have moved between offsets — ids
survive it: the selection keeps the ids that still exist, the anchor its row if it still
exists, and the header's tick is recomputed against the new `Total` (rows a commit added are
not selected). `Status()` includes `Ops []OpView` so a window
recreated mid-operation recovers progress; operation events are deltas over that snapshot —
and a status carried by an event (`vault.state`, emitted for every accepted `Activity` among
other things) only fills in operations the page does not know: it never overwrites one the
page tracks, since the snapshot is taken under the core's lock and emitted after it, and a
newer `op.progress` may already have landed (a status the page asked for — its own `Status()`
— replaces them; ruled 2026-09-12).
Until that first `Status()` call has answered — a reply or a failure; an event that lands
first is applied but does not open the gate — the page draws **nothing of the vault's**: the
lock stage's mark alone, at the lock stage's place, over the app's name (ruled 2026-11-01, so
the lock scene arrives under a mark that does not move; it was the 20 px mark and the name,
centred), not the lock scene, not the list; and then the scene the newest accepted
status names, with no crossfade out of a scene that was never
right: a window opened from the tray while the vault is unlocked shows the list at once (ruled 2026-09-10, after the lock scene flashed there). A first
`Status()` that fails draws **the boot failure's page**, never the lock scene (ruled 2026-10-18;
it was one plain line with *Retry*): a panel where the lock screen's stands, under the
same mark — `min(440px, 100%)` wide, its top 172 px down, 28 px in, the lock panel's
floating card (§6) — holding "Enfold could not start" as its title (ruled 2026-11-01:
the brand it began with went with fork D, the window's caption naming the app),
the code's sentence (§7) in the second ink, and three buttons on a row that wraps:
*Retry* (accent, focused as it arrives, its ring drawn only once the keyboard is used), which asks
`Status()` again; *Open the data folder*, `Shell.OpenDataFolder` (§3) — the log the sentence
points to is there — whose failure is the code's toast; and *Copy details*, which puts "Enfold
could not start · <code> · <the failure's time in ISO 8601>" on the clipboard and toasts "Details
copied". Nothing of the vault is drawn, as before. An event that arrives before the reply is
applied by its `Seq` as any other, so the first scene drawn is the newest status accepted.
One that arrives after the first call failed is the evidence the gate waited for, and opens it on
that status: the failure's panel gives way to the scene the status names (ruled 2026-10-18; the
failure was cleared and the gate stayed shut, which left the bare splash with no Retry).

## 3. Services

Methods are synchronous from the frontend's side and return quickly; long work runs in the core
under an operation id and reports through events. **Ids are hex strings**: 32 lowercase hex digits, and the all-zero id
`00000000000000000000000000000000` is the archive's root directory — the same value the format
writes as a top-level record's `parent_id` (FORMAT R39), so nothing is special-cased at this
boundary and the core, the page, the generated bindings and `tools/uimock/server.py` all spell it
one way. The root is a directory only where a directory is *named* — `Page`'s `dirID`, the
`parentID` of `CreateFolder`, `AddFiles`, `AddFolder`, `CheckNames` and `Move`, and among
`Extract`'s `recordIDs`, where it means the whole archive; where a record is *acted on* —
`Delete`, `Rename`, `Move`'s `recordIDs`, `Replace`, `PreviewURL`, `PreviewText` — it is
`params`, so the root is never renamed, moved, previewed or tombstoned. An id that is not 32 hex
digits is `params`. A well-formed id that names nothing live in the merged view, or names a file
where a directory is wanted, is `file.not_found`, and no call ever falls back to the root when an
id does not resolve. Times are Unix seconds; sizes are `uint64`. **Every service method returns `*app.Error`** — `{Code, Retries?, Slot?, Path?, Needed?, Free?, Volume?}` (`Path` only with `archive.open_elsewhere`, §14: the file the archive is open from; `Needed`, `Free` and `Volume` only with `archive.compact_no_space`, §2.3: the bytes the fresh copy needs, the bytes free on the drive — sent even when 0 — and the drive as Windows names it)
whose `Error()` is the code and nothing else, produced by one `classify(err)` over every
sentinel of every package with a catch-all `internal` — and services are registered with a
`MarshalError` that emits only that shape; the original error goes to the core-side log.
`CeremonyState.Error` and `op.done.Error` use the same codes.

**Vault**
- `Status() VaultStatus{Seq, State, Path, DisplayName, LastUnlockedAt, LocksAt, AbsoluteAt,
  Entangled, VaultFileSize, Tampered, TamperedReason Code, Note Code, Warnings []Code, Ceremony *CeremonyState, Ops []OpView,
  OpenArchives int, Opened []ArchiveRef{ID, Name}}` plus the one-vault facts of §2.1 (`SetupNeeded`, `DefaultPath`,
  `MissingPath`, `Damaged`, `DamagedCopyPath`, `KeptElsewhere`, `RetiredCopies`, `RetiredPath`,
  and since 2026-10-27 `RetireOwed`, the vault file still owing a retirement, FORMAT R41, §2.1)
  and, while unlocked, `IdleEffectiveMinutes` and `AbsoluteEffectiveMinutes` — the timeouts the
  timers were armed with, the registry's minutes after the clamp of §2.1, zero while not
  unlocked — so that the foot and the tray say the core's number and keep no copy of its rule
  (one truth; ruled 2026-10-17). `Opened` (ruled 2026-10-18) names the archives this process
  holds open — the id and the registry's trusted name each was opened under, renames included (a
  rename of an open archive emits `vault.state` as well as `archives.changed`) — sorted by name
  ignoring case, then by id, and never null; a lock does not empty it, since an archive left open
  stays open (§2.3), and the lock screen and the locked banners say them from it (§6, *Notices
  and their tiers*); `OpenArchives` stays the count the foot and the tray read;
  `Readers() []Reader{Name}`.
- `BeginUnlock()`, `CancelUnlock()`, `Lock()`, `Reopen()`, `Activity()`. Secret submissions
  arrive on the raw channel: `pin`, `password`, `recovery`, `mgmtkey`, each with its `PromptID`,
  and a replacement's two answers, `kept` and `confirm`, with no value (since 2026-10-27, §13),
  and *Switch to a YubiKey…*'s *Use another YubiKey*, `another`, with no value (since
  2026-11-07, §13).
- `CreateVault(path, displayName, kind, label, entangle, replace)` (`path` empty = the one place,
  §2.1; the first way in's ceremony, then the keystore built as the incoming file and installed,
  the recovery key shown, ending Unlocked — the installed file opened with that key — with a
  vault kept, `vault.kept` — the one create with a
  vault configured is the rebuild of §2.1, over the damaged file at its own place, with
  `replace`; over any other file already at the chosen place, `replace` too),
  `InspectFile(path) FileInfo`, `ImportFile(path, displayName, method, kind, label, entangle,
  replace)` (`method` proves a vault; `kind`/`label`/`entangle` are the first way in of a backup),
  `FinishSetup(kind, label, entangle)`, `OpenVaultFile(path, displayName)` (the advanced "use it
  where it is": sets the override, copies nothing, retires nothing). **A chosen secret comes before
  the key**: with the entangled password chosen, a create — and the first way in of an adopted
  backup — asks for the password first, and only then waits for the key, inspects it and
  generates — a cancel at the password leaves nothing on the token; enrolling into an existing
  vault never asks, the key inheriting the vault's setting (§13). Such prompts carry `Choose: true` on the ceremony state (the
  page says "choose a password", never the same words as an existing one); a password typed to
  prove a current way in never does. The first way in's is typed in the dialog that starts the
  ceremony and sent by the page at that prompt (§6, ruled 2026-10-17); the core is unchanged.
- `LastExportAt() int64` (§13: the delete dialog's backup sentence and the backup block of every
  dialog that re-keys read it, and keep reading it) and `BackupStatus() BackupStatus{At,
  Archives, Missing, Rekeyed, VaultRekeyed, KeysReplaced}` (ruled 2026-10-18, for the Vault
  page's backups card, §6). `At` is `LastExportAt`'s answer, zero for *never*. The counts are
  read from the registry only while Unlocked and not Tampered, and are 0 otherwise, `At` still
  given: `Archives` counts the records not forgotten, hidden ones included, since a backup holds
  their keys too; `Missing` those created after `At` — every one when `At` is 0; `Rekeyed`, over
  the records the backup does hold, those with a key version created after `At`, each archive
  counted once however many times it was re-keyed. The predicate is `created_at`, of a record
  and of its versions, never `modified_at`: every save moves that, and a line keyed to it would
  never read current. Like `lastExportAt` it is local and unauthenticated — it words the line
  and suggests the export, and gates nothing — and it is not exact at its edges, so nothing
  calls it exact: the export snapshots the registry before `At` is stamped, both in whole
  seconds, so a record created in that moment reads as in the backup; and a merge keeps the
  incoming record's and versions' `created_at` (§13, Merge records), so a record older than the
  last backup and merged in after it reads as in it. `VaultRekeyed` (since 2026-10-27) says the
  vault was re-keyed after the last backup recorded here — the generation `lastExportAt`
  recorded (§13) is below the vault's own — and `KeysReplaced` that none of the recovery keys
  that backup holds is still one of this vault's. Such a backup is at the vault's key the re-key
  retired, which an unlock method removed since may have reached through an earlier copy, or it
  opens only with recovery keys the user was told to destroy; adopting it would continue at that
  key, so the card asks for a new one (§6). A stamp written before the generation and the
  recovery keys were recorded makes no such claim.
- Events: `vault.state` (the whole status), `vault.ceremony {Seq, Step, PromptID, SlotLabel,
  Retries, RetriesKnown, ReaderCount, N, Error, Method, RecoveryID, Rekey, Phase, Without,
  BackedUp, BackupError, RetireError, RetireRemnant, KeepIndex, KeepCount, OldIDs, NewIDs,
  After}` (`Method` — token · password · recovery — is what the lock screen's wording follows,
  since an adopted pending touch carries no argument on the page; `RecoveryID` rides
  `StepRecovery` and `StepKeepKey` beside the one-time URL in `SlotLabel`, §13; `Rekey` says
  from the first event that the act re-keys the vault in the same commit as its own change, and
  is false for the re-key itself, `Phase` what is being written once the proof has passed —
  `commit` or `backup` — `Without` the YubiKey a re-keying removal does not ask for, `BackedUp`
  or `BackupError` how the backup the act was asked to take after its change went, `RetireError`
  why the retirement of the file's earlier state did not land and `RetireRemnant` whether only
  earlier registry ciphertext was left; `KeepIndex` and `KeepCount` which new recovery key a
  replacement shows, `OldIDs`, from its proof on, the IDs it replaces and `NewIDs` those it
  adds; `After`, at the end of an act of the Vault page that writes the slot region,
  what it left committed — its recovery keys' IDs, the switch, whether the vault
  now needs setting up — which the end's next step reads (§13); `StepKeepKey` and
  `StepConfirm` are a replacement's steps, each with a prompt of kind `kept` or
  `confirm`, answered with no value on the raw channel, §13; `KeepPassword`, kind `toToken`
  only, from its first event on, the same words carried over rather than a new password chosen;
  `Generated`, the key the act enrols or was enrolling is one Enfold generated on the YubiKey in
  this unlock, so that an end short of Done can say it stays there, unused; `WillGenerate`
  (FORMAT Revision 3, 2026-12-07), Enfold is about to make a key on the YubiKey it is reading,
  so the PIN's step carries the made-key line (§6, *The PIN's step*) — cleared at the top of
  every card the act reads, since it speaks of one card, and as soon as `Generate` returns,
  whatever it returns, so that a PIN asked again later never says a key is about to be made),
  `vault.warning`,
  and from the shell `secret.refused {Code}`. A ceremony whose last step is the
  recovery key's reveal ends with that step in its final event, so the page shows the one-time
  URL above whatever view it is on.

**Archives**
- `List(showHidden) []ArchiveSummary{ID, Name, Description, Path, StoredSize, LastWrittenAt,
  KeyVersion, Open, Dirty, ReceiptOwed, NoCompression, ForgottenAt, Note Code}` — hidden and
  forgotten records are filtered unless `showHidden`. `Open(id)`, `Leave(id)` (the graceful leave — *Close*, the rail's ×, another archive opened: close, or wait for its own operation, or drain while a body is in flight, §2.3), `Close(id)` (the kill switch, *Force close*), `Create(path,
  name, noCompression)`, `Hide(id)`, `Unhide(id)`, `Locate(id, newPath)`, `Compact(id) opID` (§2.3: `archive.compact_no_space`, with `Needed`, `Free` and `Volume`, when the drive has less free than the fresh copy needs), `ReclaimSpace(id) opID` (§2.3:
  the user's in-place run for an open archive — `archive.not_open` when it is not, `archive.nothing_to_reclaim` when its last
  whole plan says nothing comes back, `archive.busy` while a reclaim of it is registered),
  `RotateKey(id) opID`, `Verify(id) opID`, `CloseAll()`, `OpenPath(path) OpenPathResult{ArchiveID, Relocated}` (§14: the archive whose envelope's `archive_id` names a record is opened as a double-click would, its `last_path` moved to this path when it differs — the same write as `Locate` — with `archive.key_not_in_vault` when no record has the id, `archive.not_an_archive` when the file is not one or is not there, `needs_unlock` while the vault is Locked;
  the move is written only while the vault the call began under is the one selected, its vault
  ID at its path, and a call overtaken by another selection answers `needs_unlock` (a vault
  then lost or broken answers its own state), on which the page asks once more, ruled
  2026-12-11) — `Create(path, name, method)` takes the
  compression method, `store` · `fastest` · `normal` · `better` · `best`, written into the
  record's policy (FORMAT §7.1 bits 2–5) and applied to every later open of the archive on any
  machine; `ArchiveSummary.Method` and `ArchiveDetails.Method` carry it back (they replace
  `NoCompression`); a path where a file already exists is refused with `archive.exists` — the
  archive layer creates with `O_EXCL`, Enfold never overwrites a file it did not make (DESIGN
  trap 28); a path in a place Enfold clears by itself is refused with `swept_place` before
  anything is created, and `Locate` refuses one the same way, so an `OpenPath` whose move of
  `last_path` would put the record there answers `swept_place` and opens nothing (§3, *A place
  Enfold clears*, ruled 2026-12-12); the new archive is registered in the vault the creation
  began under, while it is
  the one selected, or its file is removed (ruled 2026-12-11) — and the inspector's `Rename`,
  `SetDescription`, `Details`, `Forget`, `Restore`, `Delete` and `CheckFiles() CheckReport{Probed,
  Missing}` of §13 (it answered only an error until 2026-10-18; it now answers once its pass has
  ended, with what the pass measured and what it found), where
  Forget and Delete — the registry record holds the only copy of the archive keys, so dropping
  it destroys the archive — are specified with their brakes.
  `ArchiveSummary` carries, for an open archive only, `Reclaim *ReclaimView{Back, Move, Complete, AtSeq}` — the last dry run
  of the in-place run (§2.3), nil until one has landed and for a closed archive — and `CompactNeeds`, what a *Compact* needs
  free on the drive.
- Events: `archives.changed` (also when a plan's figures land, §2.3), `op.progress {OpID, Done, Total, Phase}`, `op.done {OpID, Error,
  Results []FileOutcome}`.

**Archive** (an open one)
- `Page(id, dirID, sort, offset, limit) Page{Seq, Rows []FileRow{ID, ParentID, IsDir, Name,
  Path, Size, Storage, SavedPercent, ModifiedAt, Pending}, Total, Crumbs []Crumb{ID, Name}}` —
  the live children of `dirID` (the all-zero id is the root, §3's ids) in the merged view,
  directories and files in one list, in the order `sort` names (ruled 2026-09-10): one or two signed keys, comma-separated — the
  column, `name`, `size`, `type` or `modified`, with a leading `-` for descending, then `name`
  or `-name`, the tie-breaker's direction (the Name column's own state, which the page keeps
  while another column sorts); the empty string means `name`; **directories come before files under every key and both directions**, then the key,
  then the name as the tie-breaker in the name key's direction. `name` is a general collation — the core's `x/text/collate` on the root locale with `Numeric`
  and `IgnoreCase` (checked 2026-09-10): runs of digits compared by value so *2* sorts before
  *10*, accents secondary (*resume* before *résumé*), case ignored and two names equal under it
  ordered by code point so the order is total, scripts in the Unicode collation's order (Latin,
  then Hangul, then Han and kana) and Han ideographs in the collation's implicit order — the unified block first, the
  extension blocks after it, by code point within each — not a locale's pinyin or
  stroke order, which would differ by machine — so every page of a long directory comes in one
  order; `size` is the file's plaintext size (directories, which show none, stay first in both
  directions, ordered by name among themselves); `type` is the extension, case-folded, files with
  none first; `modified` is the record's `ModifiedAt`. The sort is the core's so that paging
  stays consistent; the page keeps the choice while the archive is open and opens on `name`. `Children(id, dirID, sort) []ChildRef{ID, IsDir}` answers every live child of `dirID` in the
  same order, cheaply — ids and kinds only — what the header's tick and Ctrl+A select, the
  folder and not the rows loaded so far (a long folder pages in as the list scrolls), and what
  a Delete's question counts, files and folders apart, when the selection reaches past the
  rows loaded; `Name` is the record's own, `Path` the joined one (R20, R39,
  bounded as R39 bounds it), and `Total` counts that directory's children, not its subtree.
  `Crumbs` is the chain from the root down to `dirID` **inclusive** and is never empty: its first
  entry is the root, `{ID: <the all-zero id>, Name: <the archive's name, the same string as
  ArchiveStat.Name>}`, its last is `dirID` itself, — so the page draws its head, the path from `Crumbs[0]` (the archive's name, the root) down to
  `dirID`, from `Crumbs` alone, takes no name from `Stat`, and walks `Crumbs` upwards when the
  folder it stood in went (below); since 2026-10-18 every crumb is drawn, folded as §6 says
  (`lib/crumbs.ts`). A directory row's `Size` is the sum beneath it and its `ModifiedAt` the record's own.
  The page holds a `dirID` across events and can hold one that is gone — a `Delete` took a subtree the page was standing in — so an id that no longer names a live directory of the merged view answers `file.not_found`, never an
  empty listing under a breadcrumb that still names the place: the page walks the `Crumbs` it
  last held upwards, retrying until one answers (the root always does), and says which folder
  went. A live directory with nothing in it is not that case — it answers zero rows with `Total`
  zero, which is what an empty folder is. `Compact` and `RotateKey` change no id (FORMAT R33),
  so a reopen leaves the page where it was.
  `Stat(id) ArchiveStat`. `ArchiveStat.Reclaim` is the same `ReclaimView` as the list's: `Back` the bytes the whole run would
  give the file system back, `Move` the ciphertext it would copy, `Complete` whether the dry run walked it to its end, `AtSeq`
  the `Seq` the plan was made at — a figure behind `Seq` is pending, and the page keeps the last whole one meanwhile;
  `ArchiveStat.CompactNeeds` is `Size − FreeSpace`, what *Compact*'s fresh copy needs free beside the archive (§2.3).
- `CreateFolder(id, parentID, name) recordID` commits a directory record at once (empty is fine —
  it is a record, FORMAT R39, its name validated and matched like any other's); `AddFiles(id, parentID,
  paths, policy) opID`, `AddFolder(id, parentID, path, policy) opID` — every directory the walk
  **creates** becomes a record with its own time, so an empty subfolder and every folder's
  modified time survive; every name is one element, validated with `format.ValidateName` and
  matched case folded against the live children of its parent in the merged view (R39, which is
  where the rule is kept: the archive layer refuses a folded collision again at every staged add,
  rename and move, against the transaction's own index). A source name `format.ValidateName`
  refuses is one `FileOutcome` of `failed` with `file.name`, named in the results and never
  silently skipped; when the refused name is a directory's, the walk reports that one outcome
  against the folder, adds nothing beneath it, and goes on with the folder's siblings. A
  tombstone is not a live sibling, so a deleted folder's name is free and the walk makes a new
  record. Everything the walk found is pre-flighted — names, kinds, the folded matches, and
  R39's depth and joined-path bounds over the deepest record the walk would create — **before**
  the first `Tx.Add`, so the user is asked once for the whole batch; a source that changed
  underneath between the walk and the add is one `FileOutcome`, not a failed operation. The
  files land as the add goes: it commits at checkpoints (§2.3, ruled 2026-11-03), each with its
  `archive.changed`, so the page lists them while the operation still runs.
  `policy` — `skip | replace | keep-both` — decides what happens when the incoming item and the
  item in the way are the **same kind**. Two files: `skip`, `replace` (`Tx.Replace` on that
  record, never Delete + Add) or `keep-both`. Two directories: the incoming one is **entered**
  whatever the policy — the walk descends into the existing record, which keeps its `dir_id` and
  its own `modified_at`, and `policy` goes on applying to what the walk carries inside — so one
  source folder is never split across two records and no policy ever tombstones a subtree the
  user was never shown. **Kinds that differ never replace**, in either direction: `skip` leaves
  the item out, a directory's whole subtree with it; `keep-both` takes the next free name —
  `name (2)`, `name (3)`, …, before the extension for a file and at the end of the whole name for
  a directory, the first that no live sibling holds under case folding — and everything under a
  directory goes there; `replace` fails that one item with `file.kind_mismatch` while the rest of
  the batch runs, because replacing a folder with a file would tombstone its subtree in one write
  (R39) and replacing a file with a folder is not an edit of that file. `FileOutcome` carries
  `IsDir` and, beside `added`, the outcomes `created` (a directory record made) and `entered` (an
  existing directory descended into); a subtree left out is one `skipped` entry, for its top.
  `CheckNames(id, parentID, names) []Collision` lets the UI ask once; `Collision` carries the
  kind on both sides — what is being offered and what is in the way, `Existing` being the record
  id it collides with — and nothing else: no size and no date, so the dialog shows none (the
  research's mock drew each pair's size and date; a collision cannot say them, and nothing is
  invented). A folder's `Name` comes back with the trailing `/` it was offered with, which the
  page never shows. **The dialog** (ruled 2026-10-18, in the shape of the extract's conflict
  question below, Explorer's "Replace or Skip Files"; it read "*Photos* is a file here" over
  *Cancel*, *Skip those*, *Keep both* and *Replace*, all standard since 2026-10-14). A folder that
  meets a folder is a **merge**, not a clash to answer: the add enters it and merges the two
  whatever the policy, which reaches only the files inside (above). The title counts every name
  already there, by its kind, and names the folder shown or the folder a drop landed on — "2 files
  with the same names are already in Photos 2024", "A folder named 2024 is already in Photos
  2024", *items* when the kinds are mixed. The first 6 names follow, each with its type's icon and
  its kind: "File"; "Folder; the two are merged"; or, where a file meets a folder, "A folder here;
  a file is being added" or "A file here; a folder is being added", in the attention ink — then
  "and N more". When a merge is among them, a caption under the names says what it does: beside
  clashes, "The folder of the same name is merged with the one already here, and the choice below
  also applies to the files inside it."; alone, "The folder is merged with the one already here.
  The choice below is for any file inside it with the same name as one already there." (each with
  its plural). Then three command rows of equal weight — full-width standard buttons, each a
  strong line over its consequence in caption, the accent on none — counting the clashes alone:
  *Replace the 2 files in Photos 2024* / "The copies already in the archive are overwritten.",
  greyed, with "A file and a folder never replace one another." in place of its consequence and as
  its title, while any clash is a file meeting a folder; *Keep both* / "The new ones get a number in
  their names."; *Skip these files* / "The 2 files already here stay; the rest are added." ("…;
  nothing is added." when every name offered clashes). When every name is a merge the dialog still
  asks, since `CheckNames` sees the top level only and a policy chosen silently could overwrite
  or skip a file inside unasked; its rows then speak of the files inside: *Replace files with the
  same names* / "Those copies already in the archive are overwritten."; *Keep both* / "The new
  ones get a number in their names."; *Skip files with the same names* / "Those copies already in
  the archive stay; the other files are added.". *Cancel* stays in the foot band and adds nothing,
  and Esc is *Cancel*. The policy each row sends is unchanged: `replace`, `keep-both`, `skip`. `Replace(id, fileID, path)
  opID` is the in-place edit (never Delete + Add). `Delete(id, recordIDs)` — a directory takes its subtree as the index has it, tombstoned in the
  same commit (FORMAT R39, R32); the page asks first, naming files and folders apart and saying a
  folder takes everything beneath it and that this cannot be undone, and the operation then runs
  at once: there is no undo, a deleted file being unreachable (FORMAT R32) — `Rename(id, recordID, newName)` (one record, file or directory; a `/` is refused, and a name that
  folds onto a live sibling of the record's own parent is `file.exists` — a change of case alone
  is not one, since a record is not its own sibling), `Move(id, recordIDs, parentID)` re-parents
  each record, one record written per item whatever subtree hangs beneath it. Both, like
  `CreateFolder` and the adds, are pre-flighted against R39 **before anything is written**, and a move batch is refused whole
  and in place, so nothing the encoder would reject is ever written and the user retries with a
  name rather than finding half a selection moved: a destination that is not the root or a live
  directory is `file.not_found`, as is
  a `recordID` that is not live; a directory moved into itself or into one of its descendants is
  `file.move_into_self`; a name a live child of the destination already holds under case
  folding, or that two records of the same batch would both take, is `file.exists`, naming the
  record; and a moved or created subtree whose deepest live directory would then stand more than
  255 parents from the root, or any of whose records would then join to a path over 4096 bytes,
  is `file.tree_bounds` — those two bounds are the subtree's and not the named record's, so they
  are caught here rather than at the seal (FORMAT R39, which binds the encoder as well). A record
  whose own ancestor is in the same batch travels with that ancestor and is dropped from the
  batch; a record already under `parentID` is a no-op. A rename writes `name`, a move writes
  `parent_id`, both advance `revision` and `last_writer`, and neither writes `modified_at` — a
  folder's time is the folder's own (FORMAT §11). `file.kind_mismatch`, `file.move_into_self` and
  `file.tree_bounds` are per-item codes in the `file.*` namespace, declared here where they are
  used. `Extract(id, recordIDs, dir, policy, names) opID` — `names`, usually empty, maps a record id
  to the one path element to write it under *in this extract only* (what *Use this name* and
  *Rename…* send after a `name_refused`, below): the record is untouched, a name that breaks
  R20 is `params`, a directory's new name carries its subtree under it, a collision under the
  new name follows `policy`, and the outcome carries the path actually written — the plan is a
  **set** of records live in the
  merged view: each selected record, every live record beneath a selected directory, and the
  ancestor directories of all of them up to the root (the all-zero id among `recordIDs` is the
  root and extracts everything — the extract dialog's *Everything in <archive>* — which makes any other id in the call
  redundant; an empty `recordIDs` is `params`, never everything). A record reached twice is planned once. The plan is ordered **parents before
  anything under them**, and a directory is in it because its record is live, never because a
  file needed a parent (DESIGN trap 31): an empty folder extracts as an empty folder, and no path
  is ever inferred into existence. Every target is `filepath.Join(dir, FromSlash(path))`, all of
  them resolved before the first byte, case-folded destinations de-duplicated there, each
  asserted after `filepath.Clean` to lie under `dir` — every record satisfying R20 and R39 does,
  so a failure means the index is not the one the reader validated and the whole operation fails
  with `file.name` before anything is written (§1, fail closed): a plan-time invariant, not an
  item's outcome. `dir` itself is `MkdirAll`ed once; below it each directory is created into the
  parent the order has already made, and an existing folder is used as it stands — never renamed
  (which would fork its whole subtree), never pre-`Lstat`ed, never emptied; a directory that
  cannot be created takes its subtree with it, each record beneath it failing in turn. A file is
  written all-or-nothing into its already-created parent, `skip | rename` on `os.ErrExist` —
  never pre-`Lstat`, never overwrite by unlinking. Each directory **this extraction created**
  then takes its `modified_at` through `os.Chtimes`, deepest first and only once everything
  beneath it has landed; a folder that was already there keeps its own time (DESIGN trap 28 —
  Enfold does not alter what it did not make), and a time that will not set leaves the folder
  `created` with `io` in its `Code`. Directories appear in `Results` as `created | skipped |
  failed` and add no bytes to the progress `Total`, which counts file plaintext only, so a plan
  of folders alone runs with `Total` 0; each file is all-or-nothing, the batch not). **The extract dialog** is one dialog for one command (ruled 2026-10-18, phase 3 of the
  design review's direction 7: the toolbar's *Extract all…* took the whole archive whatever was
  selected, and the selection's *Extract…* stood at the foot of the preview pane): the toolbar's
  *Extract…*, Ctrl+E and the pane's *Extract…* all open it (§6). It is a form, so Enter in the
  destination extracts and the field has the focus as it opens; it is titled with the archive by
  name — "Extract from Photos 2024" — and its field's hint is in sentence case, "Created if it is
  not there yet" (ruled 2026-10-17); and on every extract one info line stands under the
  policies and above the band, with no box — the info icon and "The extracted copies are ordinary
  files, outside Enfold's protection." in the second ink — ruled 2026-10-18: true of any
  destination, where a check of the drive's type would miss a folder that syncs; a sentence, not
  a gate, and *Extract* stays the accent. **The scope line** comes first, *What to extract*, two
  radios: *The 4 selected items* ("The selected item" for one; files and folders counted as the
  pane counts them) and *Everything in Photos 2024*. It opens on the selection when there is one;
  with nothing selected it opens on *Everything*, the first radio greyed with "Select what to
  extract" as its reason. *Everything* sends the all-zero id alone, so the page walks nothing;
  the selection sends the ids selected as the dialog opened. The dialog holds an editable
  destination prefilled by one rule per scope (ruled 2026-09-10): for *Everything*, the archive's
  own folder plus a folder named after the archive — `D:\Archives\ECON 280\` for
  `D:\Archives\ECON 280.efd` — created when the extract starts; for a selection, the archive's own
  folder, with no extra level. A change of scope moves the field to the new scope's prefill only
  while it still holds the old scope's: once the user has typed, browsed or emptied it, the field
  is theirs and stays (`lib/extract.ts` `followScope`). *Browse…* opens the native folder picker
  into it; the destination is created if it does not exist. **The policy for a file already there is
  `ask` by default** (ruled 2026-10-14, reversing 2026-09-10's `replace`, "the wizard default of
  every archiver": WinRAR's own help marks *Ask before overwrite* as its default, and Explorer's
  Extract All asks per conflict), offered first, with `replace`, `skip` and `rename` (keep both,
  the incoming one numbered) beside it in that order; the dialog opens on the policy last chosen
  while Enfold runs — kept in memory only, never in the vault or `settings.json`, and the
  destination is still never kept. `replace` writes through the temporary and
  places it over the existing file in one move (never by unlinking first, so a failure leaves the
  old file); `ask` extracts everything that collides with nothing first and reports each
  collision as a `conflict` outcome carrying the record's `ID`, the archive copy's `Size` and
  `ModifiedAt`, and `Existing{Size, ModifiedAt}` for the file in the way — a stat taken after the
  collision was seen, by the cheap pre-check or by the exclusive create's refusal, and never one
  that decides a write: nothing is ever placed over a file on a stat's word — so the page has
  everything the compare list shows and every id the re-issue needs without walking the tree;
  and the page then asks. **The conflict question** (ruled 2026-10-18, in the shape of
  Explorer's own "Replace or Skip Files"; it was a title over *Replace all*, *Skip all* and *Let
  me decide for each file* — *Replace*, *Skip* and *Compare both files* for one — in the foot
  band): the title counts and names the destination, "3 files with the same names are already in
  D:\Archives\Photos 2024", or for one, "A file named itinerary.pdf is already in
  D:\Archives\Photos 2024"; then three command rows of equal weight in the body — full-width
  standard buttons, each a strong line over its consequence in caption, none of them the accent,
  so the button that looks like the default is never the overwrite (ruled 2026-10-14, kept):
  *Replace the files in the destination* / "The 3 files already there are overwritten." (*Replace
  the file in the destination* / "The file already there is overwritten." for one); *Skip these
  files* / "The 3 files stay as they are in the destination; the rest were extracted." — the
  clause after the semicolon said only when the extract wrote other files and refused or failed
  none, so it never speaks of a rest that is not there; and *Let me decide for each file* /
  "Compare the two copies side by side." (*Compare both files* / "See their dates and sizes side
  by side." for one). There is no foot band and no *Cancel*: Esc and the corner close button are
  *Skip*, which re-issues nothing, and the backdrop is nothing. *Replace* re-issues `Extract`
  for every conflicting id with `replace`. While the question stands the foot says nothing of an
  extract that wrote nothing, since the question is its news; one that wrote some says so,
  "Extracted 9 of 13 files to …", and each re-issue has its own line (§6, *The foot*).
  **The compare list** — *Compare both files* and *Let me decide* are one dialog after Windows
  Explorer's: a row per file with the type's icon, *Files from the archive* on the left and *Files
  already in the destination* on the right, each side's date and size, a tick on either or both,
  the ticks' rule said once in a caption under the two heads, "Tick both to keep both copies"
  (`rename`, the archive's copy numbered), and "Skip N files with the same date and size" at the
  foot, pre-ticked. The rows whose date or size differs start on replace (ruled 2026-10-17, after
  the extract dialog's own default became `ask`: the list is entered by choosing to decide, and
  extracting into a folder is usually updating it). *Continue*, the accent, reads what it will do
  with the ticks as they stand — "Extract 2, skip 1", "Extract 3", "Skip 3", a copy kept beside
  the one there counted as extracted — and re-issues `Extract` for the ids the ticks chose with
  `replace` or `rename` (ruled 2026-10-18; this replaces 2026-10-17's count beside the foot's
  tick, "3 will be replaced · 2 skipped", and the note under the list). *Cancel* skips them all,
  and so does Esc. **A name the
  destination refuses** (ruled 2026-09-10) is the same shape: a name is checked on the way *in*
  against R20 — Windows' own rules, 255 code units, no reserved name, no forbidden character —
  so what went in can come out on any Windows volume as far as the name itself goes, but the
  path's whole length and the volume's own limits (an SMB share, an exFAT stick) are the
  destination's to know and only its refusal says so; so an extract that meets `ERROR_FILENAME_EXCED_RANGE`, `ERROR_INVALID_NAME` or
  `ENAMETOOLONG` on a name it is placing reports that record as a `name_refused` outcome
  (`file.name_refused`) — a file, or a directory, whose subtree is then not attempted and is
  reported once, for its top, as a skipped subtree is — with the rest of the batch written,
  never a failed batch, never a hang; the destination itself refusing (the root the call was
  given) is the operation's error, before any outcome, as today. The page then asks per refused
  record, titled "The destination cannot take a name this long", and **shows the name it would
  write** (ruled 2026-10-18; it explained the rule in a paragraph — "Shorten halves it, keeping
  the extension…" — under *Shorten*, *Rename…* and *Skip*): "<name> was not written." and "Write
  it as <the shorter name>?", the shorter name strong and free to break anywhere, a name too long
  for the destination being long in the dialog too; then *Use this name* (the old *Shorten*),
  *Rename…* and *Skip*, all standard buttons in the band, and the page re-issues `Extract` for
  the chosen ids with `names`. *Use this name* writes the name shown: the extension kept whole
  (the part after the last dot; none when the dot is the first character or there is none) and
  the stem halved at rune boundaries — never inside a surrogate pair — a name that then collides
  following `policy`; it is greyed, with "The name is down to 1 character and cannot be shortened
  further." in place of the question and as its title, when nothing is left to halve. How a name
  is shortened stands behind a disclosure, *How names are shortened*. With more refused names
  waiting, the dialog counts where it is ("2 of 4") and a tick above the band, "Do the same for
  the other 3", gives the answer pressed — *Use this name*, each record under its own shorter
  name, or *Skip* — to every refused name still waiting; *Rename…* is one record's and is never
  given to others, and a record already answered keeps its answer. The tick is off each time a
  question opens, the one after a *Rename…* included, so every name is asked about unless the
  user says otherwise; with it on, Esc is *Skip* and so skips them all too (ruled, not an
  accident). When what was refused is the temporary the extract writes through (a fixed short
  name in the same folder), the path and not the leaf is what the volume refuses and no name helps — the outcome is then
  `path_refused` (`file.path_refused`) — so no name is offered and the dialog says so — "The folder's path is too long
  for this destination" — with *Skip* and *Skip all like it*; a name refused again after
  *Use this name* or *Rename…* is asked about again, as a new question, *Skip* always there. No loop over names runs unbounded anywhere: keep-both numbering already stops at a bounded
  count — and when every name to `(999)` is taken the outcome is `failed` with `file.exists`,
  not `skipped` — and at the first refusal that is not "already exists" (checked 2026-09-10),
  and *Use this name* stops at one rune. **A drag out of the window** onto the desktop or an Explorer folder (ruled 2026-09-10, late,
  after three research passes and two real drops — DECISIONS has them): **the staged route**,
  7-Zip's and WinRAR's, with what their authors and users learnt folded in. **One gesture serves
  the list's own moves and the drag out** (ruled 2026-09-11): rows are not HTML5-draggable —
  a press-and-move over selected rows calls `Shell.DragOut(archiveID, recordIDs)` and the
  native drag runs from there, since a page's own drag cannot become one and two drags cannot
  run at once; the page keeps the ids in flight. A release over Enfold's own window — the
  drop source's `QueryContinueDrag` sees where the button came up — is a **self-drop**: the
  data object answers the drop's `CF_HDROP` request with the future paths and extracts
  nothing, the folder is deleted at once, and the page, receiving the WebView's drop on a
  folder row, the `..` row or an ancestor's crumb in the head (the root's is the root) with paths under the staging root, performs `Move`
  of the ids in flight to that target instead of an add (a drop elsewhere on the page is
  nothing); real files dropped in from Explorer are told apart by their paths and go on being
  the add of §3. A release anywhere else is the drag out proper: the shell starts one native OLE drag on **a thread of its own** (ruled 2026-09-11 on the
  measurements in `docs/research/drag-out.md`): a locked OS thread that calls
  `OleInitialize` itself, owns a message-only window for its queue, attaches its input to the
  window thread's (`AttachThreadInput`, the drag thread attached to the window's — Chromium's
  direction, the one that worked) for the cursor and the button state, runs `DoDragDrop`
  there and posts the result back; the main thread never waits on it, so the WebView's queue
  stays alive through the whole drag — measured: posted messages reach the window within
  10 ms during the hover *and* during the extraction — where, with the main thread as the drag
  thread, Wails' dispatcher runs every pending callback in one batch (a `DoDragDrop` in it
  starves the page's events for the drag's length) and the outgoing `Drop` call into Explorer
  pumps only a handful of special messages (nothing posted during the extraction arrived before
  it ended). The data object is a pure-Go, cgo-free one, agile (the free-threaded marshaler
  aggregated, `IAgileObject` answered) so a call from Explorer's RPC thread runs there rather
  than being marshalled to the drag thread. It offers `CF_HDROP` by **delayed rendering** and, beside it, `CFSTR_PREFERREDDROPEFFECT` =
  *move* with both *copy* and *move* allowed — and **not** `IDataObjectAsyncCapability` (ruled
  2026-09-11 after the first real drag, WinRAR's model): without it Windows requires the target to answer the drop *inside* `Drop` — Explorer's
  conflict dialog, its *Replace*, *Skip* or cancel, and a same-volume move all happen before
  `DoDragDrop` returns, and the return carries the real effect (a cross-volume copy, measured,
  is handed to Explorer's own engine and runs on after the return); with it Explorer had copied in the background, never called `EndOperation`,
  and after a *Skip* neither read, nor moved, nor let the object go, so nothing could say the
  drop was over. Nothing of Enfold's is held while `DoDragDrop` runs: it runs on its own thread, the page is
  alive, and the running line in the layer's foot is the only sign (§6, *The foot*) — there is no moment to hold the window for,
  because (measured) Explorer's `Drop` hands a cross-volume copy to its own engine and returns
  before the bytes have moved (a staged file was still being read eighteen seconds after the
  return), while a same-volume drop is one rename inside `Drop`; what WinRAR holds its window
  for is its own extraction dialog, which for Enfold is the foot's line with its *Cancel*: the staged copy is
  disposable, so a drop on the same volume — the desktop, from `%LOCALAPPDATA%` — is one rename,
  no second pass over the bytes and nothing left to clean, and a drop on another volume is
  Explorer's copy followed by Explorer's own deletion of the staging; **a move never touches the
  record** (7-Zip's ruling, for the same reasons: deleting a member is a rewrite and a risk).
  **The staging folder** is one per drag, `%TEMP%\Enfold\drag\<id>` (ruled 2026-09-11, moving
  it from `%LOCALAPPDATA%\Enfold\drag`: the conventional home of an application's transient
  files — WinRAR's `Rar$DIa…` lives there — where Storage Sense and Disk Cleanup will sweep
  what is left, an incidental backstop never relied on; where a user's own `TEMP`
  redirection is honoured, a RAM disk keeping the plaintext off persistent storage for free
  and another volume costing only that a desktop drop becomes a copy; and where the later
  open-and-edit workflow's `%TEMP%\Enfold\open\<id>` will sit beside it under the same manifest
  and the same scavenge), made atomically before the drag, its small manifest — created-at, state, the owning process —
  at the folder's top and the files themselves under an `items` folder beneath it, so that no
  dragged name can collide with the manifest (a record may be called `manifest.json`) and a
  scavenge can tell an abandoned folder from a live one; a delete that fails half-way leaves
  the manifest in place (rewritten if it was taken), since a folder without it is one the
  scavenge may never touch. **When the files
  are written**: a `CF_HDROP` request that arrives during the hover — targets do ask, Raymond
  Chen and 7-Zip's comments are the witness — is answered with the *final* paths (never a
  placeholder: Edge caches the early names, 7-Zip found); the files themselves are written by the first request after the button's release — the
  core's `Extract` with `replace` into the folder, **without the `fsync` a real extract pays
  per file** (ruled 2026-09-11 after the bar was seen to stall for seconds at each file's end:
  the staged copy is disposable and Explorer's own copy is what lands; durability is the
  destination's) — **and that phase is visible** (ruled
  2026-09-11 after the measured 5 GiB drop: Explorer shows nothing until the request returns,
  and a user who sees nothing move thinks the program is dead — the reason WinRAR and 7-Zip
  put a progress window on the screen at that moment): the drag's running line is in the layer's foot from the moment the drag starts (ruled 2026-09-11, after
  a first real drag whose staging was over before the strip appeared; the foot since 2026-10-18, when the operation strip above the list was retired, §6 *The foot*): the hover shows the label alone, **Dragging N items**, since nothing is chosen yet — the user may still drop it back or press Escape (ruled 2026-10-14, refining 2026-09-11's one label throughout: "Extracting" over the hover stated an outcome nobody had chosen) — and from the drop on the label is **Extracting N items**: the staging shows a bar that moves by bytes with *Cancel*, and when the staging is done the bar
  simply stays full and *Cancel* stays where it is, greyed and unclickable (ruled 2026-09-11:
  a button that vanishes reflows the strip; a greyed one keeps its shape — restated for the foot on 2026-10-18: its slot never
  reflows at all, and nothing above it moves, since the foot is 34 px whatever it says), with no new words: from then on Explorer's own window is in front
  and the only control there is — so a fast staging is a change inside a line already on the
  screen, never a line that flashes; the window never freezes, since the request runs on Explorer's thread (the object being agile)
  and the WebView's stays free; a cancel fails the request and Explorer abandons the drop.
  When the request has returned and Explorer has the paths, the line stays at its full bar
  exactly as long as `DoDragDrop` has not returned — usually a moment — and is taken down when
  it does (ruled 2026-09-11: "the bar is ours — the staging; whatever the user does after, they
  do in Explorer's window"); a copy Explorer still has to make shows in Explorer's own dialog: the drop is then over for Enfold, whatever the user answered Explorer — *Replace*, *Skip*, a
  cancel half-way — and the result says which: *moved* (the effect was *move* and the items
  are gone), *copied* (*copy*), *cancelled* (no effect: Escape, a release over nothing, *Skip*,
  Explorer's cancel), *refused* (the target never asked for the paths), *self-drop*, or *failed*
  (the extraction); a *moved* or *copied* drag out ends in the foot's done line, "4 items left
  Enfold as ordinary files", a failed one in its error toast, and the rest say nothing, since
  nothing was chosen or nothing left (§6, *The foot*). The folder's fate: deleted at the return only when a *move* took every
  item, when it was a self-drop, or when nothing was written; **never by the target's window
  class** — the return says nothing about a copy still running in Explorer's engine (measured
  across volumes) — so every other folder stays manifested for the scavenge, which is the
  mechanism, not the exception. No watch, no idle clock (and, since 2026-09-13, an owner: a manifest records the process that wrote it — its id and
  creation time — and a folder whose manifest says the drag is live is swept only when that
  process is gone, the id dead or reused by a process of another creation time; a process that
  exists but cannot be queried counts as alive, and a manifest with no owner recorded is never
  swept while it says live) — and a request that cannot be honoured (the extraction failed or was cancelled) **fails `GetData`**
  rather than hand out half-written files, which 7-Zip's does not. A target that needs the
  files to exist at hover time (Sticky Notes refuses a path that is not there) is the
  measurement the prototype makes before the rule is final; if such targets matter, a small
  selection may be written at the first request. **When the folder goes**: at once when the drag ends with nothing written (Escape, a
  refused drop, a failed extraction), at `DoDragDrop`'s return when it was a self-drop or a
  move took every item (above); otherwise the folder outlives the drop and even the process, because consumers open the paths late (a browser reads a dropped file when the
  upload starts, a configuration dialog kept 7-Zip's paths for minutes, FileZilla and VMware
  broke on early deletion) — and the **scavenge** removes what is ours: at launch, every ten minutes while running, and
  once more at a normal exit (one pass, no backoff waits — the shutdown budget is three
  seconds; a folder still in use is left for the next launch), every manifested folder whose
  state is not live and whose age is past **one hour** (WinRAR's threshold; a longer one lingers plaintext for nothing), a folder
  still in use (a sharing violation on an exclusive open) retried with bounded backoff — 1 s,
  10 s, 60 s — and left for the next sweep, never traversing a reparse point, never touching a
  folder without our manifest. Delete-at-reboot (`MOVEFILE_DELAY_UNTIL_REBOOT`) is not relied
  on: it needs an administrator, and Chromium's use of it is an attempt, not a guarantee. The
  explicit *Extract…* stays for what staging serves badly — a large transfer to a network
  share, the whole archive (*Extract…* with *Everything*). Everything is logged per drag: the formats asked
  for and when, the extraction's start, end, result and bytes, `DoDragDrop`'s result and effect, the class of the window under the release (logged, deciding
  nothing), every deletion attempt with the Windows error, never a file name. `Extract` with the all-zero id extracts everything from the root straight into the
  destination, and the toolbar's *Extract…* is greyed, "This archive holds nothing yet", while
  `ArchiveStat.Records` is zero (live files and folders together; the file count alone cannot
  say whether the tree holds anything). `PreviewURL(id,
  fileID)`, `PreviewText(id, fileID, maxBytes) {Text, Truncated}` (over
  `OpenReader` + `LimitReader`; no cross-origin fetch exists; decided again once its read has
  returned, its reader is closed and its count released, with nothing left to wait for before
  the answer: an archive closed, left or let go meanwhile answers `archive.not_open` and
  hands on nothing of what was read — ruled 2026-12-10). `Stat` carries `CopyMismatch` and the
  list a `Note` of `archive.copy_mismatch` when the file's seq is not the one the registry last
  saw (an older copy restored): shown, never adopted silently; the next commit records this copy. The archive layer's transaction takes the tree with it: `Tx.Add` and
  `Tx.Replace` carry the record's `parent_id`, a delete collects the subtree from the index rather
  than from the caller, sibling checks are per parent and case folded against the transaction's
  own index (FORMAT R39), and nothing is looked up by a path — there is no whole-name lookup any
  more.
- Events: `archive.changed {ID, Seq}` and progress as above. `OpView` carries `Items`, the files an
  add, a replace or an extract plans, known once the plan is made, so the foot can say *Adding 3
  files* rather than the phase word, and, for an extract, its `Policy` and `Destination`, so the
  conflict question is derived from the operation itself in the store — it survives the page's
  remount across the lock scene and cannot be lost to a race between the call's return and the
  operation's end — and so the done line can name where the files went; a count of one is
  singular everywhere the page counts. `Returned` is what a reclaim or, since 2026-10-18, a
  compaction gave the file system back once it ended: the file's size before less its size
  after, never the bytes moved or written; 0 for every other kind, for a run that ended before
  its first commit, for a compaction that failed and for one whose file did not come out smaller
  (§2.3). The done line says it ("Reclaimed 1.2 GB in Photos 2024", "Compacted Photos 2024: 2.9 GB given
  back"). A reclaim's `Returned` is kept current after each of its commits, and it carries `Requested` (the user's
  `ReclaimSpace` run, false for the core's own), `Moved` (the ciphertext its commits have moved) and `Ended` — `finished`,
  nothing more can move lower; `guard`, the fresh plan no longer promised enough for what the moves cost; `bound`, the user's
  run moved half again what its plan said — empty for a cancel or a failure, which `Error` says: the inputs of "Reclaimed 2.9 GB
  in Photos 2024", "Stopped reclaiming space in Photos 2024 · 1.1 GB given back" and "Reclaimed no space in Photos 2024: the
  files that remain cannot move lower".
  Progress is by **bytes**, not by file: an add, a replace and an extract count the bytes read of the file in hand, so a single
  large file moves the bar (at most ten events a second, as before); `Done`/`Total` are plaintext
  bytes. `ArchiveStat` loses `Dirty`, `CapAt` and `SessionAlive` and gains `Records` (live files
  and directories); `Save`, `Discard` and `KeepOpen` are gone; `CancelOp` on a running Replace
  aborts its transaction, on a running Add aborts the transaction open since its last checkpoint
  and keeps what the checkpoints committed, and on a Verify, an Extract or a reclaim stops the
  work at its next check (§2.3, *What a cancel means, by kind*; the page offers none for a
  Compact or a RotateKey) — and a cancel that arrives once the operation has entered its
  final commit is refused with `op.committing` ("The operation is already being saved; it will
  finish."), the operation's own result then being the committed one. The two are one decision
  under the core's state mutex: either the cancel lands first and nothing more is published, or
  the commit is entered first and the cancel is refused. There is no answer in between. An add's
  checkpoint is not the final commit: a cancel that lands during one is taken, the checkpoint
  lands, and the add stops after it, keeping it. `archive.changed` comes once per commit, so an
  add sends one per checkpoint and one at its end.

**Keys**
- `Slots() []SlotView{RecipientID, Type, Label, CreatedAt, Removable}` — `Removable` says the
  invariant would still hold without the slot (`keystore.Removable`, which reads the vault's
  entangled switch as well as the records, FORMAT §6.4), so the page greys *Remove* before any
  ceremony is run for it. The entangled password is the vault's, not a slot's: its row is
  `EntangledState()` (§13), `{On, CanEnable, Reason, HasHardware, HasStandalone, CanSwitch,
  SwitchReason}` since 2026-11-07: whether the vault has an active YubiKey and an active
  standalone password (known while Locked), and whether *Switch to a YubiKey…* could begin, with
  the first reason it cannot on a vault with a standalone password, in the page's order:
  `vault.tampered`, `vault.no_recovery_slot`, `vault.slot_policy` (a second password).
- `BeginSwitchToToken(label, keepPassword, rekey, withRecoveryKey)` (since 2026-11-07, §13) is
  the act of kind `toToken`: it switches a password vault to a YubiKey, the password going on as
  the vault's, asked after the YubiKey's PIN. Refused before its ceremony, from the cached facts
  and before anything is asked of a card: `params` for `withRecoveryKey` with `keepPassword` (the
  same words are what is carried over, so only typing them proves them), `token.no_service`,
  `vault.needs_unlock`, then `vault.tampered`, `vault.slot_not_found` (no standalone password),
  `vault.no_recovery_slot`, `vault.slot_policy` (a second password) — `keystore.CanTradePassword`,
  asked again of the handle after the proof with the label and the vault file's room
  (`keystore.CanTradePasswordTo`: `params`, `vault.slots_full`), before the new password and any
  card; a label that is not valid UTF-8 of at most 120 characters (`keystore.CheckLabel`) is
  `params` before the ceremony. Its first half proves with the vault's password
  (`Password`, kept for the commit with `keepPassword`) or, with `withRecoveryKey`, a recovery key
  (`Recovery`); its second half asks the new password first when one is chosen (`Password` with
  `Choose`, typed twice on the page), then runs the enrolment's token flow exactly — `SwapKey`
  with no YubiKey to take out, the wait out of a YubiKey that already unlocks the vault, the new
  YubiKey's PIN alone, `ManagementKey` where needed, the touch — and ends in one commit,
  `keystore.TradePasswordForToken`, through the act's retirement (R41). Where the YubiKey
  inserted is refused in a way another could pass — its PIN blocked (`Blocked`,
  `token.pin_blocked`), no free slot (`Failed`, `token.no_empty_slot` or
  `token.no_empty_slot_fixed` by the YubiKey's firmware, FORMAT Revision 3), a key it cannot use
  (`token.not_usable`), a key that does not prove itself (`token.proof`), a YubiKey that cannot
  make the key Enfold needs (`token.cannot_make`, FORMAT Revision 3) — the act stands at that
  step and code with the prompt of kind `another`; answered, `SwapKey` names that YubiKey by its
  serial (`RemoveLabel`) until it leaves, and the next one inserted is enrolled, the proof kept. A
  key generated on a card that comes back, in this act or in one begun again in this unlock, is
  reused rather than a second one made (`Generated`; since FORMAT Revision 3 by the YubiKey's
  serial and the slot, below). A refused management key is not in that list: it ends the act at
  `token.management_key`, nothing written, as everywhere. It saves no backup.
- `BeginEnroll(kind, label, withRecoveryKey)` runs the ceremony for the VMK — proved with a
  recovery key instead of a YubiKey when `withRecoveryKey` says no YubiKey of the vault is at
  hand, for a YubiKey or a recovery key added to a vault that has a YubiKey and a recovery key
  (§13, *The recovery-key proof*; `params` for a password or on a vault with no YubiKey,
  `vault.no_recovery_slot` on one with no recovery key; a YubiKey on a vault with a standalone
  password is refused before the proof and before any card is opened with `vault.slot_policy`,
  since 2026-11-07, the way there being `BeginSwitchToToken`; a label that is not valid UTF-8 of at
  most 120 characters is `params` before the ceremony) — and, for a YubiKey, asks the handle the
  proof opened before any card work (`keystore.CanAddSlot`: `vault.slot_policy` from a stale cache,
  `vault.slots_full` for a vault file with no room for one more unlock method; the switch audit of
  2026-11-07), as an adopted backup's first way in asks the file the recovery key opened
  (`keystore.CanAddFirstWayIn`, and `vault.setup_password_on` for a header whose switch is on);
  a YubiKey with no name given is measured at the longest name its serial could give, which only
  admits, and at the shortest, which only refuses, and where only a shorter name than the longest
  fits, with its own serial's once the card is read, before its PIN or any key
  (`vault.slots_full`; the audit's second pass, the same day) —
  and releases the key that unlocked —
  an enrolled hardware key inherits the vault's entangled password and is wrapped from the kept
  `K_P` offline, so no password is asked (§13); a `kind = password` slot asks for its own
  (`Choose`) — and then, for a YubiKey, the token flow: `SwapKey` waits for the unlocking key to be *out* of the reader
  — the one card present is probed for that key's public key (no PIN, no touch), because the
  swap may already have happened during the prompt and a swap in the same port shows the same
  reader name throughout — then for the key to enrol. **A YubiKey that already unlocks this
  vault is refused on insertion, as a wait** (ruled 2026-11-06): the card opened to be enrolled
  is read first (`Keys()`, no PIN, no touch), and when any key on it, in any slot, usable or
  not, is the public key of any of the file's hardware records (the vault's YubiKeys, and a
  retired record's too, which the keystore's duplicate rule counts: `HardwareRecords`, beside
  `Slots`, after an outside audit the same day), nothing is asked of it — no PIN, no management
  key, no key generated, no touch: `SwapKey` names that unlock method (`RemoveLabel`) with
  `vault.duplicate_slot` as a note (`Error`), waits for it to leave, and carries on by itself
  with the next YubiKey inserted, under the second half's one deadline. Its probe of the reader
  never parks: a card another program holds is a poll that told nothing, the note standing,
  never a park at `Busy`, which only *Cancel* would leave, and a device that cannot be read,
  without PIV say, ends the wait and is met by the enrolment as any device inserted is. The
  proving YubiKey left in is the first case of the rule and keeps its own swap, with no note;
  the same YubiKey put back, another YubiKey of the vault, one in the reader under a recovery
  key's proof, and one whose key in a retired slot is already enrolled (once given a second key
  and enrolled twice) are the others. The check is made on the very card that would be
  enrolled, held from the check to the enrolment, so no swap slips between them, and the
  keystore's `ErrDuplicate` (`vault.duplicate_slot`) stays the backstop. An adopted backup's
  first way in, at an import or *Finish setting up*, excludes its file's hardware records the
  same way (its active slots are recovery keys alone, but a retired record may be there); a
  creation has no file, so nothing. The refusal is never a failure and never offers *Start
  again* (it was the failure, after the PIN and the touch). Then, first (since 2026-11-07; by
  serial and slot since FORMAT Revision 3, 2026-12-07), **the slot this unlock already wrote to
  on this very YubiKey**: Enfold remembers it by the YubiKey's serial and the slot number,
  written *before* `Generate` sends GENERATE (until Revision 3 the memory was by public key and
  written after, so a key that read back unusable, or a YubiKey pulled during GENERATE, was
  never found again), and reads that slot again. An `Adoptable` key there is reused — an act
  begun again, or the same YubiKey back after another was tried, spends no second slot on a
  second key; a key there that is not `Adoptable` ends the act at `token.cannot_make`, no second
  key made; an empty slot (the GENERATE never reached the card) drops the entry and the rules
  that follow decide, and so does a slot remembered with no public half yet (a pull during
  GENERATE) that now holds a certificate and no key: nothing of this unlock's making is there
  (the re-review of 2026-12-07, N2). The act counts a key found there as generated
  (`Generated`). The entry is
  dropped only by an answer that proves nothing was written — the slot found occupied after all,
  the management key refused, the card refusing GENERATE — and kept through every other error, a
  YubiKey pulled or reset during GENERATE included, so that the slot's next read decides; once
  the key is made the entry gains its public half. The entry is written at the GENERATE's one
  commit point, under the state mutex that a Cancel, a deadline and a lock take to end the act:
  an act cancelled or locked before it (while the management key was fetched, say) sends no
  GENERATE to the YubiKey, remembers nothing and clears `WillGenerate`; one cancelled or locked after it
  was so during the GENERATE, and the key may exist (the outside audit, 2026-12-07); it ends
  there, before the proof, with nothing more asked of the YubiKey — no agreement, so no touch
  left pending for nobody (ruled 2026-12-10, the security review of the commit point: `enrollOn`
  looks at the ceremony's cancellation between the key and its proof, on every road, a key
  adopted included). No lock waits for the YubiKey there. The rule is every enrolment's. A key leaves
  the memory once a commit enrols it — any enrolment's, a first way in's and a creation's
  too — and a lock or Broken empties it, so a YubiKey removed and enrolled again in the same
  unlock meets the rules that follow, never its old key; the stated limit: after a lock, a
  YubiKey whose made key read back not `Adoptable` is no longer remembered, and a new try on it
  makes one more key in its next empty slot. It belongs to one vault and one unlock:
  an act reuses and records keys only for the vault it writes (an import's or a setup's own file,
  a creation's none) and only while no lock, no Broken and no open of another vault has come since
  it began, so a key a generation returns after a lock is never remembered, one made before Broken
  is not reused after Reopen, and one made for a backup's first way in is never another vault's;
  an open refused as busy between two opens of the same vault is none of these (the switch audit
  of 2026-11-07, finding 2, and its second pass, findings 1 and 4). Then **a key already on the
  YubiKey is adopted before one is made** (FORMAT Revision 3, the owner's ruling 3 a of
  2026-12-07): the card's keys are read with no PIN (9d and 82 to 95, metadata and
  certificates), and the first `Adoptable` key in the order 9d, 82, 83, … 95 is reused, with no
  management key and no new key. `Adoptable` (`piv.KeyInfo.Adoptable`) is `Usable` — P-384, a
  97-byte public key on the curve, touch *always*, PIN *once* or *always* — and generated on the
  YubiKey by its own report, so an imported key, which somebody else may know, is passed over;
  a P-256 key, in 9d or anywhere, is like an RSA key: never used, never adopted, never
  overwritten, never named on a screen. Else `FirstEmptySlot`: 9d when it is empty, else the
  first empty one of 82 to 95 (a slot holding a key or only a certificate is occupied), and
  `WillGenerate` is set, so the PIN's step carries the made-key line (§6, *The PIN's step*).
  **With none empty the act ends there**, before anything is asked — no PIN, no management key,
  nothing written, nothing remembered — at `token.no_empty_slot` on a YubiKey of firmware 5.7 or
  later, whose keys Yubico Authenticator can delete one slot at a time, and at
  `token.no_empty_slot_fixed` on an older one, whose keys can only be overwritten or the whole
  PIV application reset, neither of which a screen ever suggests (Amendment A, ruled
  2026-12-07, the owner's words: "when it is full, only tell the user and suggest Yubico
  Authenticator; no option to delete"). Enfold never deletes or overwrites a key, with or
  without a warning: it cannot know what a key in a slot protects, and the spare slots exist to
  hold old decryption keys. A free 9a, 9c or 9e does not count: Enfold uses 9d and 82 to 95
  alone, and the sentence names them. The two sentences (§6), the lead's proposal fitted to the
  on-screen rules (a bar holds at most 2 sentences, rule 2; and "This YubiKey has no", its
  opening, is a run of four words the management key's step also says, which can follow in the
  same *Switch to a YubiKey…*, rule 4): "Every slot Enfold can use on this YubiKey is taken,
  and Enfold overwrites nothing. Use another YubiKey, or free slot 9d or one of 82 to 95 with
  Yubico Authenticator." (30 words, 2 sentences) and "Every slot Enfold can use on this
  YubiKey is taken, and Enfold overwrites nothing. Use another YubiKey." (17 words, 2
  sentences). They replace "Every slot on the YubiKey is occupied. Nothing is overwritten.",
  and stay the owner's to reword. Both behave as `token.no_empty_slot` did: the
  act parks at the refusal, and in *Switch to a YubiKey…* both offer *Use another YubiKey*.
  Then the management key: `ProtectedManagementKey(pin)` after `PINState`; where the YubiKey
  stores none, **the factory management key is tried by `Generate` itself** (the owner's ruling
  5 a, 2026-12-07: a YubiKey has no way to test a management key alone, and a refused one has
  written nothing), and, accepted, the key is made and `token.factory_management_key` is raised
  at the act's end (§2.2); refused, the hex prompt follows as before, with no note, since the
  user typed nothing that could have been wrong. A management key that is malformed, or that the
  card refuses, typed or PIN-protected, ends the act at `token.management_key` ("The management
  key was refused."), nothing written; it is never asked again in place. Then `Generate`:
  P-384, PIN *once*, touch *always*, and never `Overwrite`; `WillGenerate` is cleared as soon as
  it returns, whatever it returns, and how long it took is logged (a number, no secret). A slot
  found occupied after all is `token.slot_occupied`; a card that refuses GENERATE with a status
  that is not a security status is `token.cannot_make`; a key made that reads back not
  `Adoptable` keeps the memory's entry, counts as generated (so in *Switch to a YubiKey…*, §13,
  the line that the YubiKey keeps a key Enfold made shows at its end; in *Add a YubiKey* and at
  a first way in no end draws that line, and the made-key line of the PIN's step, shown before
  the key was made, is what told the user, recorded 2026-12-07) and ends at `token.cannot_make`
  too, whose sentence is
  "This YubiKey cannot make the key Enfold needs. Use another YubiKey." (11 words, 2 sentences;
  the owner's ruling 4, 2026-12-07; "the key Enfold needs" is the one phrase the test that no
  YubiKey is called a bare key lets through, since it names Enfold's key, not the YubiKey) — and then,
  adopted or generated, **the key proves itself before it is enrolled**: its PIN (not asked again
  when the management key's VERIFY still stands) and its touch, over an agreement with an
  ephemeral key checked against its public key (`token.proof` when it does not match) — so a
  vault never depends on a key that does not work, and a key in the reader is never enrolled by
  merely being there (ruling 2026-09-07, third hardware test) →
  `AddSlot`. A key's label left empty is its serial number ("YubiKey 12345678"), which tells one
  from another; a password's is "Password"; a recovery key's is "Recovery key" (since
  2026-11-29, as the vault's first is: the key's ID, not its name, tells two apart).
  Sub-states mirror §2.2 plus `ManagementKey`, and `SwapKey` in two senses: the proving YubiKey
  to come out (no note), and a YubiKey that already unlocks the vault to come out
  (`vault.duplicate_slot` as the note, above). `BeginEnroll(recovery, label)` adds a recovery
  slot and shows its digits: the reveal, below.
- **The reveal.** Every showing of a recovery key — after a create, after enrolling one, and
  `RevealRecoveryKey(recipientID, withRecoveryKey)` from the Vault page — ends its ceremony at
  `StepRecovery` (a replacement's new recovery keys, shown before its commit, stand
  at `StepKeepKey` instead, §13) with the one-time URL in `SlotLabel` (§4) and the
  same dialog on the page, whichever view it is on. `RevealRecoveryKey` is a ceremony
  (`kind: reveal`; the dialog's title "Show the recovery key") that recovers the VMK
  through a protector exactly as a slot change does — the YubiKey's PIN and touch,
  or the password, never a recovery key (DESIGN §5, the ruling of 2026-09-07, kept on
  2026-11-29 as the third exception to *A recovery key proves every act*, below) — then unwraps
  the slot's escrow record (FORMAT R38), checks it against the slot's own public key, and mints
  the URL. What can be refused before any prompt is: `params` for `withRecoveryKey` true, before
  anything else and on every vault, as any bad request is; `vault.slot_not_found` (not an active recovery slot), `vault.setup_needed` (a vault with
  no protector — the reveal would have to ask the recovery key). That check releases the state
  mutex before the act begins, so the rule is held twice more inside it (the rename audit of
  2026-11-29, H1): the reveal's proof is a protector's alone (`actOpts.protectorOnly`), so a
  vault whose last YubiKey or password went in between ends the act `vault.setup_needed` before
  anything is asked, never with the recovery key the fallback of a vault with no protector would
  ask; and before the escrow record is opened the act requires that the handle was opened by an
  active YubiKey or standalone password record (`OpenedBy`), refusing any other. After the unlock,
  `vault.escrow_mismatch` (the kept key does not open its slot: refused, never shown). It writes
  nothing, but it holds the handle while the VMK is recovered (`keystore.Unlock` is not a read of
  the file's shared handle), so — as for a slot change — it waits for a running save, verify,
  compact or rotation, and a registry write during it owes its receipt; unlike a slot change it
  runs on a tampered vault (the record is in the authenticated registry, and the key it shows may
  be the way out). The dialog offers three ways out, and the page holds the digits no longer than
  the dialog: **save as a text file** — the native Save dialog at once, its caution already in
  the dialog's body (a text file is plain text: off this PC and out of any folder that syncs; §6,
  ruled 2026-10-18 — a dialog of its own, *Where to keep it*, came first), then
  `SaveRecoveryKey(handle, path)`, and the core writes the file
  itself: the vault's name, the way in's label, the date, the 48 digits, what the key is for and
  what it is not; an existing regular file at the path is replaced — the Save dialog asked —
  and anything else there refused; refused as a place are the data folder and everything beneath
  it and, for a vault kept elsewhere, the vault's own folder (`vault.recovery_place`); the file
  is synced before the call returns, and the folder the user chose is its protection (the mode
  is asked for where it means something; Windows gives the folder's ACL); **print** —
  `window.print()` over a print stylesheet that shows the digits, the vault's name, the date and
  what the key is for — and nothing of the app around it, and no page margin, so that the browser
  prints no header or footer of its own — the one browser-provided output the page invokes (§4:
  previews are
  decrypted content and stay without one; a recovery key is meant to leave the machine) — the
  page does not try to tell a print from a cancelled one (ruled 2026-09-09: the WebView's own print
  dialog offers *Save as PDF*, which never touches the print spooler, so a spooler watch missed the
  likeliest path — built, measured at a two-second lag on a cancel, and retired): pressing
  *Print…* counts as done. So does **written down**: one click, no second confirmation — a user
  set on leaving is not stopped by one, the key can be shown again from the Vault page, and at the
  moment it is first shown the vault holds nothing yet. After a save the core acknowledged the
  dialog closes on *Done*. The handle is the URL's token: the one-time GET consumes the URL,
  not the value, which the core keeps for the reveal's life — until `DropRecoveryKey(handle)`
  when the dialog closes, ten minutes, or a lock trigger, which drops every held key (§2.1) — so
  a save after the digits were shown does not need the ceremony again; a token in a bound call
  is a capability to a value the page already fetched, not the value. Every recovery slot has
  its record from the commit that made it (FORMAT R38, registry version 3 only).
- **A recovery key proves every act** (ruled 2026-11-29) whose proof would be a YubiKey's. Each
  act of the Vault page ends its call with `withRecoveryKey`: `RemoveSlot`, `RotateNow`,
  `SetEntangled`, `ChangeEntangledPassword`, `ReplaceRecoveryKeys`, `RevealRecoveryKey`,
  `ExportBackup`, `Vault.InspectRecords` and `BeginRename`, as `BeginEnroll` and
  `BeginSwitchToToken` already did; true proves with one of the vault's recovery keys through
  the one recovery path of the proof (`acquireUnlocked`), no card opened, and is refused before
  the ceremony with `vault.no_recovery_slot` on a vault that holds none (after `vault.tampered`
  where the act refuses a tampered vault) and with `params` at the three exceptions: the switch
  with the same words, a YubiKey renamed to its default, and the reveal, a showing being a
  protector's alone (DESIGN §5); the reveal keeps the argument so that a page asking it is
  refused aloud rather than proved by a protector in silence. The core takes it on a vault with no YubiKey as
  well (a password vault), where `BeginEnroll` answers `params`. With one standalone password no
  reach is added: such a recovery key could already give that vault a YubiKey through *Switch to
  a YubiKey…*. With a second standalone password the switch is refused (`vault.slot_policy`), so
  there the removal of a password, the re-key, the replacement, the backup and *Rename…* by a
  recovery key are authority the core gives since 2026-11-29 (§13); the page offers none of it,
  its switch wanting a YubiKey. The checks before an act's ceremony on the vault's state release
  the state mutex before the act begins, and most are skipped while the vault is not yet
  Unlocked (the reveal refuses `vault.needs_unlock` itself; the arguments' checks are never
  skipped); those that guard a rule the keystore would not itself refuse are
  decided again inside the act from the handle that proved, before anything is asked of a card,
  shown or written (the sweep of the rename audit of 2026-11-29): the reveal's protector (above),
  the replacement's protector and freeze (§13), a YubiKey's default name and its one YubiKey
  (`BeginRename`, below) and `BeginEnroll`'s refusal of a recovery key's proof on a vault with no
  YubiKey. The rest spare a doomed prompt, the keystore refusing the same thing at the commit.
  Two older gaps the audit's second pass named (2026-11-30) are closed. An import's and a
  creation's "a vault is already here" was decided before the hold that creates the ceremony
  and not under it: each act now decides all of its refusals from the state at its first gate
  and again under that hold (an import's gate and its `vault.exists` without `replace`; a
  creation's gate, `vault.kept` with the damaged file's own place, and `vault.archives_open`),
  the ceremony then holding the state until the install against every act that decides its
  gate under the hold that writes. A creation's install itself refuses `vault.exists` without
  `replace`, before anything is closed or retired, for a file put at its place since the gates
  by the app or another process, and the placement itself is exclusive, so a file that arrives
  after that look is refused by the file system and never replaced (ruled 2026-12-10); an
  import's final hold leaves its install nothing to refuse,
  since with a vault configured it passed only with `replace`, and with none, what is at the one
  place is retired as at first run. `OpenVaultFile` and `Reopen` had the same shape, their gate
  decided under one hold and the path, the facts and Locked written under a later one (the
  review of this repair): each now decides its gate again under each hold of the open, before
  the old handle is closed and before anything is written, so an unlock or a ceremony begun
  in between is refused (`vault.unlocked`, `ceremony.in_progress`) with nothing written. An open
  that failed or found its file busy is not written over anything published since it began, and
  a selection that ends late is not written over a later one, a vault installed meanwhile at the
  same path included: an open that failed answers its own error with nothing written, and one
  that found its file busy and a selection that ends late are refused `ceremony.in_progress`
  with nothing written, while an open of the path still selected lands (ruled 2026-12-10, the
  selection's races). And a removal's
  "another recovery key stays for the backup asked for" was decided before the proof alone: every
  act that takes a backup (the removal, the re-key, turning the vault's password on and
  changing it) now decides it again from the handle that proved, first in its body, before
  anything is asked or written, with the pre-check's `vault.no_recovery_slot`; the replacement
  of the recovery keys always leaves one, and the switch takes no backup. `FinishSetup` decides
  its own under the one hold that creates its ceremony, and what another process changed in
  the file since is refused from the file (`vault.slot_policy`, `vault.setup_password_on`).
- `BeginRename(recipientID, label, withRecoveryKey)` (since 2026-11-29) is the act of kind
  `rename`: a YubiKey's or a recovery key's new name. The name is inside the record's
  authenticated wrap (FORMAT §6.1, R14), so the act proves first and then lands one commit that
  re-wraps that record alone under the name, offline, its recipient ID, date, public keys and
  escrow kept and the vault's key and generation untouched (`keystore.RenameSlot`), R41's
  retirement after it; a name equal to the record's writes nothing. An empty `label` is the
  default: "Recovery key" for a recovery key; for a YubiKey its serial's name, which only the
  card can tell, so that act proves with that YubiKey alone — its slot the proof's only one,
  named from the first event in `InsertLabel`, another YubiKey `NoMatch` (`token.no_key`) — and
  the serial is read from the card that proved. Refused before any ceremony: `params` for an ID
  that does not parse, a label `keystore.CheckLabel` refuses, the name the record has, the
  standalone password's record (its name is fixed) and `withRecoveryKey` with a YubiKey's
  default; `vault.tampered`, `vault.slot_not_found`, `token.no_service` (a YubiKey's default),
  `vault.no_recovery_slot`. The default is decided again inside the act from the handle that
  proved, so an unlock that ends between the check and the act cannot pass the exception by.
  At `Done`, `SlotLabel` is the name the record now has.
- `RemoveSlot(recipientID, rekey, backupPath, withRecoveryKey)` (refused before any ceremony, from the cached
  facts that grey *Remove*, with `vault.tampered`, `vault.slot_not_found` or the invariant's
  reason; `rekey` re-keys the vault in the same commit, §13), `RotateNow(backupPath, withRecoveryKey)`,
  `ReplaceRecoveryKeys(backupPath, withRecoveryKey)` (every recovery slot replaced and the vault re-keyed in one
  ceremony and one commit, §13), `ExportBackup(path, withRecoveryKey)` (which records `lastExportAt`, §13; the
  "Export" of earlier drafts) — a `backupPath` that is not empty exports a backup inside the
  act's own ceremony after its change and its retiring commit, skipped while that retirement is
  still owed (§2.1), and the act still ends done when that export fails or is skipped; every
  backup, the export's own included, is refused before any ceremony with `swept_place` for a
  place Enfold clears by itself (ruled 2026-12-12), with `params` for any other place in the
  data folder, at any depth, or under a staging name, and with `vault.no_recovery_slot` where
  the vault
  would keep no recovery key after the act — and `VerifyBackup(path)` (§2.1: a staged copy
  opened with the recovery key, nothing kept). What a backup is and whether it is this vault is
  `Vault.InspectFile`; restoring archive records from a backup — the `RestoreArchiveRecord` of
  earlier drafts, re-wrap under the current KWK — is *Import archives from a backup…*:
  `Vault.InspectRecords`, `MergeRecords` and `DiscardRecords` (§13, "Merge records").
- **Slot changes and registry writes never share the handle.** While a slot-change ceremony
  runs, a registry write is refused with `ceremony.in_progress` — a Save still commits its
  archive and owes the receipt, paid when the ceremony ends; a change §2.1's barrier holds is
  refused before it reads anything of the vault, so a create makes no archive file, a forget
  closes nothing and an archive re-key opens nothing — and a slot change does not start while a
  save, verify, compact or rotation is running (`op.in_progress`); nor, since 2026-10-27, does
  any act of the Vault page, the reveal included, while *Delete archive…* is between removing an
  archive's file and forgetting its record (`op.in_progress` too), so that no change and failed
  retirement land between the two. A pending touch left
  by a cancelled slot change or reveal (§2.2) is that ceremony still running, to this rule and
  to every other guard, until the card answers. A lock trigger in any state latches and cancels
  the ceremony, and the lock's close of the handle waits for it — and for the pending touch.
- **Tampered is a state, not a banner**: every mutating call and Export is disabled with the
  reason; the one action is importing a copy of this vault (§2.1); it is never cleared silently
  (R25). The reveal stays: it changes nothing, and the way out of a tampered vault may be the
  key it shows. It is still a state (ruled 2026-10-18): the core's refusals are what disable,
  and the banner that says it — its words, *Replace with a copy…* and *Why?* — is §6's
  (*Notices and their tiers*), drawn wherever the page meets the state. The freeze is the vault
  file's: an archive's own saves still commit to the archive file and owe their receipts (§2.3),
  which is why the banner ends "Your archive files are not affected." A lock of an unlocked
  vault clears `VaultStatus.Tampered` and `TamperedReason` with the session but keeps the
  `vault.tampered` warning, which only a clean unlock or a fresh open of a vault file (a replace,
  another vault) removes; the page shows the banner while either says Tampered (§6, *The Tampered banner*).

**Settings** — `Get()`, `Set()`. Machine-local, in `%LOCALAPPDATA%\Enfold\settings.json`
(temp-then-rename, the temporary flushed first, and one writer at a time, so once every writer
has finished the file is memory as it stands if the last write landed, the vault selected
included; a write that fails leaves the file as the write before it left it, a selection it
would have recorded stands in memory with `settings.unsaved` raised, and the next write that
lands, whoever makes it, records that selection, clears the warning and says so in a status —
ruled 2026-12-10): the vault's path when kept elsewhere (empty: `vault.eks` in the data folder)
and its display name, the close question's answer (`CloseAction`: ask · tray · quit; the older
`closeToTray` destroy/hide choice is gone — destroy is the behaviour, decided 2026-09-13, and
an old file's value is ignored), theme, look, recovery record percentage, dictionary threshold, the last export (`lastExportAt`, §13), the folder of
the last archive created (`lastArchiveFolder`) and `previewPane`. **`PreviewPane`** (ruled
2026-10-18, phase 4a of the design review's direction 3) is the Archive page's *View › Preview
pane* (§6): true by default, and a file without the key, or with it null, reads true, so only an
explicit false hides the pane; `SetCloseAction` leaves it alone. The display name is the one
the Vault page's *Rename…* writes (§6); the core writes it with the path when it opens a vault
file anew (a switch, an import, a create). `VaultStatus.DisplayName` — the tray's name for
the vault among others — follows a rename at once: `SetSettings`, once the file is written,
moves the open vault's name with the setting and emits `vault.state` (one status when the lock
times change in the same save), so the tray's header and tooltip never name the vault
otherwise than the window does. The page reads the setting first and the status after, which
covers only the moment between the write and that status. Every written save also emits
`settings.changed {Theme}`, which the window's caption follows (§2.4): it carries the theme
alone, and a refused save emits nothing. Nothing of the registry — an archive's name or id —
is ever written here: the archive opened last is remembered in the page's memory alone (§6, the
Archives page). **Every choice is one ordered write.** `Set` takes the whole struct, so a choice
the page applies at once (§6, *Settings*, the Vault page's lock times and name, *Preview pane*)
reads the settings, changes only its own fields and writes them back, the writes queued one
after another on one chain (`store.applySettings`), so two quick choices — on one control or on
two pages — land in their order and neither puts the other's field back; the read after each
write lays the choices still queued over what it reads, so a refusal puts the old value back
and no later choice flickers, and a refresh of the settings for any other reason (an unlock, a
new vault file) does the same.
**Security-relevant values live in the authenticated
registry, not the file:** the idle and absolute minutes (`Registry.IdleMinutes`,
`AbsoluteMinutes`, zero = default) and the per-archive compression choice
(`ArchiveRecord.Policy` bit `no_compression`); `Compress.Padding` rides with it. `Get` carries
the minutes, with `TimeoutsFromVault` true, only while Unlocked — 0, 0 and false otherwise — and
`Set` writes them to the registry only from a struct carrying `TimeoutsFromVault` true (ruled
2026-10-19): the page echoes the struct it read, so a struct read while Locked and saved after an
unlock — a theme, a name — leaves the vault's lock times as they are, and nothing is written to
the registry for it. A save that begins while the vault is unlocked, whose lock times differ
from the vault's, and that finds that vault locked, or another one unlocked, by the time it
would write them answers `vault.needs_unlock`: the machine-local part is saved, the lock times
are not, and they are never written to another vault (ruled 2026-12-10, the selection's
races). One that begins after the lock writes no lock times and answers as a save without them
does, as before.

**A source that is the vault.** `AddFiles` and `Replace` refuse a source path inside the data
folder (`%LOCALAPPDATA%\Enfold`, or the vault's own path when kept elsewhere) with
`archive.source_is_vault` — an outside review (2026-09-13) noted that a page under someone
else's control could otherwise copy `vault.eks` into an archive it can read and extract it; the
keystore's lock leaves the file readable by design (`lock_windows.go`), so the refusal is the
core's. The same for `Extract`'s destination — never inside the data folder, nor above it, since a
tree written there could reach down onto `vault.eks` — and, the other way round, `AddFolder`
of a folder above the data folder is refused too: it would walk the vault in without naming
it. A drag-out's staging root may not be the data folder itself nor stand above it (the shell
names `%TEMP%\Enfold\drag`; the core's own fallback is a `drag` folder of its own inside the
data folder, two levels above anything staged, which is fine). The name is checked first and
the file second (an outside review's finding, 2026-09-13): every spelling is canonicalised before the comparison — on Windows by opening the path and
asking the file system for its final name (`GetFinalPathNameByHandle`: links, junctions, 8.3
names, `\\?\`, volume spelling and case settled in one answer; `EvalSymlinks` was found to
leave a junction as it was), elsewhere by `EvalSymlinks` — and after a source
is opened the handle itself answers — its identity against the vault file's (`SameFile`, which
sees a hard link the name never can) and its final path against the data folder — so a link
swapped in between the check and the open is refused at the open. An extraction never
descends into a reparse point below its destination: an existing directory it would enter is
read for the reparse attribute first, and a junction there is refused (`file.destination_link`,
the item and its subtree, reported once at its top), since a junction named
`Enfold` in an allowed destination would carry an archive's `Enfold\vault.eks` straight into
the data folder.

**A place Enfold clears.** Nothing the user keeps through Enfold — a vault, a vault backup, an
archive — is created at, selected at or moved to a place Enfold clears by itself (ruled
2026-12-12): the WebView2 profile, which is emptied at every start and at exit and removed by
the uninstaller; the installed application's own profile, when `ENFOLD_DATA_DIR` has moved
this run's; the drag-out staging root; and four files of the data folder that Enfold removes or
writes over, `settings.json`, `settings.json.tmp`, `enfold.log` and `enfold.log.1`. The shell
names its own of these to the core (`Deps.Swept`). `CreateVault`, `OpenVaultFile`,
`ExportBackup`, every act's `backupPath`, `Archives.Create` and `Locate` answer `swept_place`
for such a path, before any gate and any ceremony, with nothing created and nothing recorded.
The path is judged part by part, from itself up to its volume: each part as the file system
reaches it, against each place resolved the same way, and each part that exists by its
identity (`SameFile`) against the place's, so that a link, a junction in either direction, a
short name, a prefix, a share or a volume name that spells the same disk, and a stream of a
swept folder are all the place itself. It is decided outside the state mutex, from nothing but
the path. A source that is only read is not refused — importing a file out of such a place is
the way out of it — and neither is anything that takes no path: `Start`, `Reopen`, `Open(id)`.
Not closed: a folder turned into a link into such a place after the check; a share's spelling
that passes a junction into a folder inside such a place, or names one of the four files while
it is not there.

**Shell** — `ShowWindow`, `CloseWindow`, `CloseDecided(action, remember)` (the close question's
answer: `tray` or `quit`; with `remember` the setting is written first; the shell then closes
to the tray without asking again, or quits, the answer being the quit's confirmation, §2.3),
`QuitDecided(proceed)` (the quit question's answer, §2.4, ruled 2026-11-03: *Quit* goes on
whatever runs by then, *Keep running* changes nothing; an answer with no question up does
nothing), `PickFiles`, `PickFolder`, `SaveFile(title, filename, dir)` (`dir` empty leaves the folder to the shell; the archive create passes `lastArchiveFolder`),
`Reveal`, `OpenDataFolder()` (ruled 2026-10-18, for the boot failure's page, §2.4: opens the
shell's own data folder — the settings, the WebView profile and the log — as a folder in
Explorer, not selected in its parent as `Reveal` shows a path; it takes no path from the page,
answers `io` when Explorer cannot be started and `internal` when the shell lent no folder, and
the page says either as the code's toast), `ClipboardFiles()` (ruled 2026-10-26, the user's,
for the Archive page's *Paste*, §6: files copied in Explorer could not be pasted, since the
WebView's clipboard holds text and never files — answers `{files: [{path, isDir}], move}`, the
list Explorer leaves on the clipboard as `CF_HDROP`, read by the shell on a pinned thread under
`OpenClipboard`, tried 3 times 50 ms apart and answering `io` when another process still holds
the clipboard (`internal` when the shell lent no reader, never on Windows); the block is parsed
by `app.ParseHDrop`, bounded by the block's own size so a malformed list is refused rather than
read past, a narrow (ANSI) list read through `DragQueryFileW` instead; `move` is the
*Preferred DropEffect* format's `DROPEFFECT_MOVE` bit, a cut in Explorer, and only words the
menu's caption: **a cut is added as copied, and nothing is ever deleted from the user's disk by
a paste**; the paths are stat'ed after the clipboard is closed, a path that is gone left out and
one whose stat fails otherwise offered as a file, so the add reports it as a drop's does; `files`
is `[]`, never null, when the clipboard holds no files — text, an image, nothing, or only paths
that are gone — and `move` is then false; it takes nothing from the page and reads only on the
page's ask, a menu opened or a key pressed; nothing of the archive is ever written to the
clipboard as files, the drag out staying the one way out, *A drag out of the window* above), `Quit`
(with an operation running, shows the window and asks the page's quit question, `shell.quit`
with the operations that run, §2.4; with an unlock in progress and nothing running, a native
Yes/No question — the only buttons a Windows message box has; then `ResolveForShutdown`, then
`app.Quit()`; never asked twice). A cancelled native file
dialog is "nothing chosen", never an error; a submitted secret that found no prompt is reported
back as the `secret.refused {Code}` event. Tray and menu callbacks run on the Wails main thread
and leave it (a goroutine) before touching the window or a dialog. The service lives in `internal/app/api` like the others and holds the Wails
calls behind an unexported `Hooks` value the shell supplies, so nothing of Wails is reflected. File
drop: the window is created with `EnableFileDrop`, and Wails delivers a drop only over an element
marked `data-file-drop-target` — the Archive page's file list, while no operation runs on its
archive (ruled 2026-11-03, §6, *The busy archive*: a busy list is no target, so Windows' no-drop
pointer stands over it and a release drops nothing, nothing queued behind the operation; while files
are held over it the list says the drop's two answers in colour, the accent's wash under the dashed
accent ring where it takes them and the danger's wash under a solid danger border where it is busy,
and a release over the busy list says so in the foot's callout, as a paste does), and the Archives page's body,
which carries no ids and makes a drop with no `data-archive-id` that the page opens as §14 says
(ruled 2026-10-14); the shell re-emits the dropped paths and the drop target's `data-archive-id` / `data-dir-id` —
the id the page is showing, from `Page`'s `dirID` and `Crumbs`, never a path — to the frontend,
which calls `AddFiles(id, parentID, …)` for the dropped files and `AddFolder` for each dropped
directory; the core validates that the archive is open and that the id is the root or a
directory live in the merged view (a folder staged by *Create folder* counts, one staged for
deletion does not), answering `file.not_found` otherwise, and refuses loudly. The target carries
an id and never a name for that reason: a stale id is refused, where a stale path would resolve
to whatever folder now happens to carry that name (FORMAT R39, DESIGN trap 31). Dropped paths carry no authority beyond what a file dialog would.
A paste (§6, *Paste*; ruled 2026-10-26) is the same add by another gesture: the paths come from
`ClipboardFiles` instead of the drop event and go to the id of the folder shown at the press,
validated as a drop's target is, and they carry no more authority than a drop's.

## 4. The preview server

A loopback `net/http` server on `127.0.0.1:<port>`, **bound once for the process lifetime**
(the CSP names the port and is fixed at document load), serving
`GET /p/<archive-token>/<fileID>` with `http.ServeContent` over one `archive.Reader` per request,
`Cache-Control: no-store`, `Content-Security-Policy: sandbox` (a preview is never a document
that runs), `Content-Type` from the name, multi-range refused (single range or
none, so the handler may `Close` its Reader on return). **The preview transport outlives the
session; it dies with the last open archive, and a live reader is archive activity.** The token
is per archive (an unknown token is a 404 with no archive id in the URL); closing the archive drops the token and `Archive.Close` fails every in-flight body; leaving
the page with a body in flight puts the archive in §2.3's draining state — the token admits no
new request, the bodies finish, the archive closes itself after the last. A lock changes nothing
here.
Justification: it serves only archives whose keys are in this process's memory, which a same-user
process reads regardless (DESIGN §2); the unguessable path is the access control. **A later
version may hand this URL to an external player** so a video plays in place without extraction;
when it does, the server stays bound to `127.0.0.1` and nothing else — never `0.0.0.0`, never a
LAN address — and an archive kept open for such a player after its *Close* gets a file-scoped lease
with a deadline of its own, bound to the playback the user started and never renewed by a
request (§2.3), decided then — as is the one question the window's close asks while such a
player is still being served (§2.3).

**The page's CSP is a response header from the asset middleware** (production only; in
`wails3 dev` Vite's HMR needs its own origin):
`default-src 'self'; img-src 'self' http://127.0.0.1:<port>; media-src 'self'
http://127.0.0.1:<port>; connect-src 'self' http://127.0.0.1:<port>; script-src 'self'; style-src 'self'; object-src
'none'; base-uri 'none'; form-action 'none'; frame-src 'none'`, — `connect-src` names the loopback because the recovery key's one-time URL (§1) is fetched from the page, and a CORS preflight on that URL must not consume the secret — plus
`Permissions-Policy` denying camera, microphone, geolocation, sensors, display-capture,
clipboard, midi, local-fonts, window-management. The secret route serves the reveal's handle
too (§3 Keys): the URL and the value live ten minutes; the one GET consumes the URL, and the
value stays behind it for `SaveRecoveryKey` until it is dropped, a lock trigger, or the ten
minutes pass — a second, a foreign or a late fetch ends it as well, since the page fetches
once. **No preview surface may expose a
browser-provided save or print affordance** — the recovery key's dialog is not a preview surface,
and its `window.print()` over a stylesheet that prints the key's sheet and nothing of the app
around it is the one browser output the page invokes (§3 Keys): the window is created with
`DefaultContextMenuDisabled`, every WebView2 permission kind is set to Deny
(`WindowsWindow.Permissions`, autoplay excepted if it breaks click-to-play), and the `<iframe>`
PDF viewer is not used (its toolbar cannot be hidden and there is no download hook — measured on
beta.16; beta.20, pinned since 2026-09-13, exposes no toolbar setting either): PDFs offer
Extract only in 1.0. No PDF renderer comes into the window later either — ruled 2026-09-13:
pdf.js in the page would inherit every bound service — and the later route is a temporary copy
opened in a browser (§12; DECISIONS "Before the phone").

**WebView2 disk cache (DESIGN trap 13), honestly:** Wails exposes no cache-disable or
in-private option (measured on beta.16; still so on beta.20, pinned since 2026-09-13), and
Chromium flags are not supported in production, so `no-store` on every response — the preview's
and the page's own — is the whole defence. The user-data folder is `%LOCALAPPDATA%\Enfold\WebView2`,
swept and recreated at startup before the first window and deleted best-effort at exit;
nothing clears it at lock. Nothing Enfold keeps for the user can be put there through Enfold
(`swept_place`, §3, ruled 2026-12-12). Inspecting that directory after a preview is a release
gate.

## 5. Lock triggers on a zero-window process

The shell creates one **message-only** window of its own on an OS-thread-locked goroutine with
its own message loop (`golang.org/x/sys/windows` + `syscall.NewCallback`, with a top-level
`recover`): `WTSRegisterSessionNotification(NOTIFY_FOR_THIS_SESSION)` — checked; on failure a
bounded backoff retry, a warning code "workstation-lock detection unavailable", and a ~5 s poll
of `WTSQuerySessionInformation(WTSSessionInfoEx).SessionFlags` as the substitute —
`RegisterPowerSettingNotification` for `GUID_SESSION_DISPLAY_STATUS` and
`GUID_SESSION_USER_PRESENCE` (unregistered at shutdown), `WM_WTSSESSION_CHANGE` handled for
lock, logoff, console/remote disconnect and remote control; `PBT_APMSUSPEND` comes from Wails'
own application event. A message-only window receives only what is addressed to it — the
registered WTS and power-setting notifications; broadcasts such as `PBT_APMSUSPEND` and
`WM_QUERYENDSESSION` never reach it, which is why suspend comes from Wails and logoff from WTS.
When WTS registration fails the poll reads `WTSINFOEXW.Data.WTSInfoExLevel1.SessionFlags` (at
offset 16: the union is 8-byte aligned) and treats the unknown state as no answer. Every handler
calls `LockNow` synchronously.

**Shutdown.** `Options.ShouldQuit` never shows UI. `Options.OnShutdown` runs
`resolveForShutdown()`: a running operation is cancelled — its transaction aborted, nothing
published, which the format tolerates — each owed receipt is written (a keystore write, milliseconds on a healthy disk — it takes no
context, so a stalled disk is the one thing that can hold the lock past the budget),
the archives are closed — one a preview or an extraction is still reading is cut and detached
instead — then the lock, then the wait for the handles that were detached, each closed when
its read returns or left to the end of the process when the budget runs out first (ruled
2026-12-10) — bounded to ~3 s in all. The tray's Quit asks the user first, then takes the
window and the tray away, runs the same function, and waits — unseen — for a pending touch
(§2.2) to end (`AwaitPendingTouch`: the card's own answer, about 15 s, then its release), so
the card is released and reset by this process; only then does the process end. The wait was
once inside the shutdown hook, with the window still up: fifteen frozen seconds, which is what
the hiding is for. `WTS_SESSION_LOGOFF` runs the resolution without asking and does not wait
for a touch: the OS gives a process seconds at logoff, and Windows resets a dead client's card
at the cleanup of its connection (DESIGN trap 27) — after the in-flight command has run out,
during which no program can reach the card anyway.

## 6. Screens (the Native look)

**Identity** (fork D of the design review, ruled 2026-11-01) is drawn only where Enfold is
waiting for the user or has nothing yet to show. The lock stage carries the mark — the folded
sheet, `internal/brand`'s one geometry, 96 px wide in a box cropped to the figure's 72 px of
height — above its panel in every view but the touch's green, where it gives
way; the first run carries it at 128 px, and so does a ceremony begun there on its grey
steps, its green ones standing under the 96 px mark's room as an unlock's do (ruled 2026-12-10);
the splash and the boot failure carry the lock stage's, at its place; a
vault with no archives carries a 72 px line drawing of the open box, the archive's own glyph,
above its sentence. Every working surface stays plain — a list with rows, an empty folder among
them, the preview pane, the viewer, the Vault page, Settings, every dialog (the first unlock
method's cards too), menu, InfoBar and bar, the foot and the rail — and no state that reports a
problem gains a drawing of its own: the stage's mark stays above one only because it is the
stage's. The drawings are line art in the tokens: the outline and the folds in the accent at 1.6
px, two whole device pixels at 125 %; the crease in the accent and the lines of writing (and the
box's inside corner) in the third ink, at 1.2; the body in the accent's wash and the sheet's
flap in `--mark-flap`; no gradient (the lock panel's wash band went with the painted ground,
2026-11-02), no motion of their own and no binary — `Art.svelte` holds them as markup that
`internal/brand`'s tests hold to the geometry.
In a contrast theme their outline, folds and crease are CanvasText, the lines of writing and the
box's inside corner GrayText, and their fills the Canvas. No scene draws a brand row: the
window's caption names the app (ruled 2026-11-01; the rail, the lock stage's header and the
compact rail each drew one, and the boot failure's panel began with one).

**The application's icon** (phase 5, ruled 2026-11-01) is the mark outside the window — the
caption, the taskbar, Alt+Tab, Start, the installer and an `.efd` file in Explorer — drawn by
`internal/brand` from the same geometry, the folded sheet, in solid facets and with no tile, as
Windows 11's icons are unplated. The light falls from the top left: the face it falls on is a
lighter tint of the accent, the front the accent, the face beside the flap a darker tint, and
the flap the sheet's white back with its outer edge in the accent; a fold is drawn only as the
edge where two facets meet. An `.ico` cannot follow the theme, so the one drawing stands on both
taskbars, with at least two facets above 3:1 on each. Every size the `.ico` holds — 16, 20, 24,
30, 32, 40, 48, 64, 128 and 256 px — is drawn for its own pixels, never scaled from a larger
one, with both sides and the top fold on whole pixels and, below 48 px, the two points placed in
their rows so that no row is a smear; from 48 px the corners are eased (the icon it replaces, a
box on a light tile scaled down from 1024 px, was a blur at 16). `tools/appicon` writes
`build/windows/icon.ico`, every entry a PNG, and `build/appicon.png` before every build, and
neither file is in the repository: the icon is code, as the drawings are.

Lock screen (**one panel changing in place**, ruled 2026-10-17: the ruling of 2026-09-06 — "the
ceremony is one panel changing in place … the touch moment is a full-surface takeover" — built
at last; the three full-height cards side by side, two of them dim placeholders, which the build
had taken from the mockup's storyboard and the rulings of 2026-09-07/08 then described, are
gone, and so is their wording). One centred panel, `min(440px, 100%)` wide, 28 px in, the
card's radius, and **a card of the layer's paint** (the phase-5 aurora study, ruled 2026-11-02,
replacing fork D's floating frosted card and its wash band, ruled 2026-11-01): white at 50 % in
light and #3A3A3A at 30 % in dark over the painted ground (*Controls*, below), so that the card
belongs to the ground, 1.24:1 from it in light, where the frosted card stood at 1.4 and read as
a white card on it, and the ground's hues show through it faintly; no backdrop blur, which would
draw its text in greyscale, and no wash band; a hairline 1 px stroke; and a soft shadow, tight
at its edge and wide below, a little stronger in dark, at half the frosted card's alphas. It is
opaque (the surface) and unshadowed where Windows asks for less transparency
(`prefers-reduced-transparency`), and Canvas in a CanvasText stroke in a contrast theme; the
boot failure's panel is made the same. **The stage's mark**
stands first in the stage's column (*Identity*, above): the 96 px sheet in its 72 px box, 64
px down under the header's line (which keeps its 20 px whatever it holds, so nothing above the
panel moves) and 8 px clear of what follows; then the InfoBars, the notices and the step line's
28 px, so the panel's top stands 172 px down in every state and window height (228 at first run
and on the grey steps of a ceremony begun there, under the 128 px mark; that ceremony's green
views stand at 172, ruled 2026-12-10, *First run*, below) and a notice arriving moves the
panel, never the mark (ruled 2026-11-01; the panel's top was at 14vh, under the brand row the
header drew until the window's caption named the app). A window too short for the column
scrolls the stage, and the column stays centred on the window, not on the scroller, so that the
scroller's bar, when it shows, moves neither the mark nor the panel: at the smallest window
(880 × 560) the last try scrolls it by 47 px, a touch still pending at rest by 16 and a refused
recovery key by 13, and so does any notice over the PIN's, the touch's or the recovery key's
step, and one more than about 100 px tall over the YubiKey's step or 112 px over the rest panel
(the Tampered notice is 114); under the first run's 128 px mark (*First run*, below), its
own panel scrolls it by 17 px when a failure is said on it, and a ceremony begun there by 48
at a chosen password asked on the panel, by 27 at its last try and by 4 at a backup's test's
recovery key (32 refused), and so does one notice over any of its grey steps but the blocked
PIN's, a failure said where it happened and the neutral panel's derivation and Done, which hold
one, while in a 1086 × 694 window two notices over its last try, a chosen password or a
backup's test's refused recovery key scroll it by 22 to 43 px. Its touch and the green after
it scroll nothing since they stand under the 96's room (ruled 2026-12-10; they scrolled by 40
at the smallest window): one notice over them scrolls the smallest window by 53 px, as over an
unlock's touch, and two in a 1086 × 694 window scroll nothing (measured 2026-12-10 at 100, 125
and 150 %, light and dark). The header's
state word stands at the top right, and beside it, at rest and at first run, a gear that opens
Settings, which needs no vault — the lock scene steps aside for the Settings page until the
route moves on or the vault's state changes (ruled 2026-10-17); the notices — the warnings, the
"workstation-lock detection unavailable" one among them (the BitLocker warnings went with §9's
checks, 2026-09-13) — above the panel at its width, never below its
buttons, ranked by tier, danger first (*Notices and their tiers*, below; ruled 2026-10-18), and
above them the InfoBars, in flow (*InfoBars*, below; ruled 2026-10-26); under them, over the step
line, the quiet line for the archives the lock left open (*Archives open while the vault is
locked*, below; ruled 2026-11-03). **The step line** draws the states of §2.2 that an unlock passes through: a YubiKey's
three steps, *YubiKey · PIN and password · Touch* (*PIN* alone on a vault that asks for no
password; the PIN's step is named in its fields' order, ruled 2026-10-17, it read *Password and
PIN* live and *PIN* at rest), or the recovery key's two, *Recovery key · Unlock*. It is a caption
above the panel and only while an unlock runs: a passed step's 16 px disc fills with the accent
and a check and its name takes the second ink, the live one is ink at 600, those to come the
third ink. A vault's password asked again after the touch (a wrong one is known only then,
§2.2) makes the PIN's step live again while the touch keeps its check, and its button reads
*Unlock*, since nothing follows it but the opening (ruled 2026-10-17). At rest, at first run
and for a password's way in (one step), the create, the setup, the import and the backup test
(no fixed steps: a one-step line would say nothing; ruled 2026-10-17), it is
absent and its 16 px line is kept, so the panel never moves when it appears. Each state of §2.2 has its place on the panel — TwoKeys, NoMatch and Busy on the
YubiKey's step, Blocked on the PIN's (`SwapKey` is the enrolment's alone since §13) — and the
rest panel's heading is never borrowed by them. A view that replaces the one holding the focus
gives the focus to its first button, its ring drawn only once the keyboard is used, so the
keyboard keeps its place: the YubiKey's step its *Cancel*, No match's and Blocked's *Use recovery
key* (their *Cancel* where nothing offers the recovery key), a failure its *Start again* or *Close* (ruled
2026-10-17; the edge states left it on the document). A ceremony with no step line heads its PIN's
step with its own instruction, "Type your YubiKey's PIN", as its YubiKey's and its touch's steps
are headed, never with the act's name the header already says (ruled 2026-10-17; a create's PIN
step alone read *Creating the vault*). Every wait for a YubiKey draws the key art,
whatever the ceremony: an unlock's by the YubiKey, and a create's, a setup's or a backup's
import's for the YubiKey it adds — `SwapKey` with nothing to remove, and any `WaitingForKey`
after another step of the same ceremony, whatever method the core has named — captioned "Waiting
for the YubiKey to add to this vault." Only the opening instant of a typed way in, which the core
leaves at once, keeps what the panel showed (ruled 2026-10-17).

**At rest**: the vault's name (the sub size; the padlock over it went with
fork D, ruled 2026-11-01, since the mark above the panel, the header's
padlock and the caption say it), "Locked · last unlocked yesterday,
03:24" (relative — "today, 03:24", "22 days ago" — since recency is the point), *Unlock with
YubiKey* (accent, the panel's width, focused as it arrives so Enter begins, its ring drawn only
once the keyboard is used) and *Unlock with recovery key* (standard, the panel's width); the
button reads *Unlock with YubiKey* whatever the switch — the PIN's step says which secrets it
asks for. **An explicit Unlock starts the ceremony at once** (ruled 2026-10-17): the locked
banner's, the foot's and the Vault page's *Unlock*, a file opened from Explorer while the vault
is locked, and the tray's *Unlock…* (which begins it in the shell, §2.4) all bring the lock scene
with the unlock already begun by the vault's everyday way in — the YubiKey where it has one, else
its password — so the panel opens on the YubiKey's step, never on a button to press first. Only
a vault at rest is begun: one that needs setting up, is open in another Enfold, is broken or is
not there shows its own panel first, and an idle lock or a Windows lock never begins anything.
**A file waiting for the unlock is said** (ruled 2026-10-18, phase 4a of direction 3): while a
file opened from Explorer waits for it (`store.openWhenUnlocked`, §14), one info line stands
above the buttons on the rest panel and on the unlock's views — the YubiKey's, the PIN's or the
password's, the recovery key's (ruled 2026-10-19) — not a notice, since it is about this unlock and not the vault —
the file icon, "Unlock to open **photos-2024.efd**" (the file's name in the strong weight) and a
20 px × titled "Do not open photos-2024.efd", which forgets the request and nothing more: the
unlock, begun or not, is the user's to finish or cancel. Such an open begins the unlock at once
(above), so the line stands on the unlock's views from the first, the same line with the same ×,
and at rest once that unlock is cancelled (on the rest panel alone it was seen only after a
cancel). A vault whose one everyday way in is a password reads "Unlock <vault>" over *Unlock with
password*, and pressing it, or Enter, turns the panel into the password's field in place: one
step, no step line, the lead where it was, *Unlock* with *Cancel* beside it and
*Unlock with recovery key* beneath, under the form rule. The maintenance commands leave the daily
unlock (ruled 2026-10-17): one quiet subtle button, *Backups and copies…*, opens them as a menu —
*Test that a backup opens…* and *Replace this vault with a copy…* — never a second vault. A test
the Vault page asked for (§6, the Vault page) arrives with its file already picked: the panel
at rest takes it once and starts `Keys.VerifyBackup` on it, and a route away before rest
withdraws the ask. A test names its file in the panel's lead, "Testing backup-2026-10-13.eks",
the header saying *Testing a backup* (ruled 2026-10-18). Quiet
lines under the name carry what the status says: while it says `pendingTouch` from a cancelled
unlock, the key art stands over the name with its LED breathing — the YubiKey really is
still waiting — the line says "The YubiKey is still blinking from the unlock you cancelled.
Continue, or touch it or pull it out to end it.", and the primary reads *Continue unlocking*,
since pressing it picks that touch up (§2.2; ruled 2026-10-17); that line is the lock screen's
only: on the Vault page
the pending touch left by a cancelled change of unlock methods or reveal is said by the next
ceremony's own `token.pending` note while it waits, and on the first-run panel a create or an
import begun while a cancelled create's touch stands is answered with `token.pending`, a toast;
and the status's note when the five minutes from the touch ran out (§2.2). The states that are
not a way in say their own lead, never the rest panel's (ruled 2026-10-17): *Open elsewhere* (the
header's word; it read *Open in another Enfold*, which the lead now says) reads "<vault> is open in
another Enfold" and "Close it there, then try again." over *Try again* (accent); a broken vault
(§2.1) keeps the name with the caption naming the header's state, "Needs attention ·
last unlocked yesterday, 17:10" — never the rest's *Locked* — then the code's sentence on an
attention line (the icon and the words in the attention ink, no box) over *Reopen the vault*
(accent) (ruled 2026-10-17); a vault that needs setting up — an adopted backup's first way in,
or a vault a removal left with its recovery keys alone — takes first run's shape, with no
padlock: "Finish setting up <vault>" and its line over *Finish setting up…* (accent) and *Unlock
with recovery key* (ruled 2026-10-17); while the vault's password is on, its line is the reason
instead, "This vault's password is on, so its setup cannot be finished here. Unlock with a
recovery key, then add a YubiKey on the Vault page.", *Finish setting up…* is greyed with the
same sentence as its title, and the accent and the focus pass to *Unlock with recovery key*
(ruled 2026-10-27).

**The YubiKey's step**: the key art — a port, the plug, the YubiKey and its LED in a ring — with
the LED breathing while the app listens, "Insert your YubiKey" and "Waiting for a YubiKey that
unlocks <vault>.", *Cancel* and the subtle "Use recovery key instead"; under reduced motion the
LED stands still and the lead reads "Waiting for your YubiKey…". With the Smart Card service not
running (`token.no_service`, said after ten seconds at this step) the LED stops breathing and
holds dim, since nothing is heard from the reader, and the code's sentence stands on an
attention line under the lead — the icon and the words in the attention ink, with no box, as the
broken vault's; the boxed attention bar is kept for the last try and the damaged vault's kept copy
(ruled 2026-10-17; it was a bar). The art stays for the YubiKey
being read, its LED solid once it answered. Two YubiKeys in draw two, the second fading, under
"Two YubiKeys are in" and "Remove one; Enfold carries on by itself.", with *Cancel* alone — the
core carries on by itself once one is out. On a YubiKey that is not one of the vault's unlock
methods the LED goes dark and the dashes between port and plug go, so the screen shows which
object is wrong; the lead names the vault ("This YubiKey is not one of <vault>'s unlock
methods"), and an unlock offers *Use recovery key* beside *Cancel* (ruled 2026-10-17) (only an
unlock can turn to the recovery key: an import's proof or a create says *Try another YubiKey.*,
and a ceremony in a dialog says the same, its foot band holding *Cancel* alone — save one, since
2026-10-27: the proof of *Add an unlock method…* adding a YubiKey or a recovery key, begun
without the recovery key on a vault that has a YubiKey and a recovery key, draws the step's own
line and *Use recovery key* (accent) before *Cancel*, as an unlock does, §13 *The recovery-key
proof*, which since 2026-11-06 offers it through the whole proof, a blocked PIN's foot included).

**The PIN's step**: the YubiKey's name as a chip, then, on a vault whose entangled password is
on, the PIN and the password as two fields under one *Continue* (the ruling of 2026-09-08).
When Enfold is about to make a key on that YubiKey (the ceremony's `WillGenerate`, §3 *Vault*;
the token flow, §3 *Keys*), one line stands under the step's lead (`lockCopy.madeKey`, by the
one rule `lib/lockscreen.ts` `madeKeyShown`): "Enfold adds its own key to this YubiKey, and it
stays there. Nothing else on it changes." (17 words, 2 sentences; the owner's ruling 4, 2026-12-07, with
FORMAT Revision 3: a dated exception to 2026-10-17's PIN step, headed by its instruction with no
line of its own, because a key Enfold makes stays on the YubiKey for good, and what cannot be
undone stands open every time, *On-screen words* rule 2). Both places that draw the step draw
it: the lock screen's panel (`Lock.svelte`, for a create and a first way in) and a dialog's
ceremony panel (`CeremonyPanel.svelte`). A PIN asked again after `Generate` has returned, or for
a key already on the YubiKey that Enfold adopts, carries no such line. The
PIN goes first and is verified at the card before anything else (§2.2): a wrong PIN marks only
the PIN field, with the retries, and nothing else moves — the password field keeps whatever was
typed, as an ordinary masked field the user may still edit, and is sent only once the PIN is
right, in the state it is in at that moment, by the page and with no further click. A wrong
password, known only after the touch, comes back with the password field emptied and marked and
the PIN not asked again (§2.2's cached `H`); in the proof of *Add an unlock method…* that form
alone has "Use recovery key instead" under it, as the PIN's has, and the prompt the merged form
answers by itself never does (ruled 2026-11-06). Each field has one reserved 16 px line under it,
where its rule ("Up to 8 characters.") and what is wrong ("Wrong PIN.") cross-fade, so an error
never pushes the fields and buttons below it; the retries stand in the PIN's label row — "3 tries
left" in the second ink, attention at two, danger at one — and on the last try an attention bar
above the field says "Last try. A wrong PIN now blocks this YubiKey's PIN; then only the recovery
key opens the vault." with *Use recovery key* in it (ruled 2026-10-17: "1 attempt left — the last
one" was the grey of three, and "The key counts wrong tries, not Enfold." is gone from here). The
button reads *Continue*, since a touch still follows, its label centred in the width it grows to,
with *Cancel* a standard button beside it and "Use recovery key instead" a subtle one beneath
(ruled 2026-10-17; *Cancel* was an underlined link far below) — except on the last try, where the
bar's *Use recovery key* is the one way out and the subtle one goes. Every two-button row of the
panel is drawn so, the accent grown and *Cancel* at its own width beside it — No match's and
Blocked's *Use recovery key*, a timeout's *Start again* — and a *Cancel* that stands alone, on a
step that asks nothing here, is the same standard button, never a subtle one (ruled 2026-10-17;
No match's and Blocked's accent stood at its own width, and the quiet steps' *Cancel* was
subtle); the recovery key's cells alone keep *Unlock* at its width, the count at the row's end.
The same two-field form serves the proof of every token ceremony on the Vault page, never an
enrolment's second half, where the new YubiKey is asked for its PIN alone under "Type the new
YubiKey's PIN", its own label on the chip (ruled 2026-11-06: the vault's password is not asked
there, §3 Keys, and the form drew its field whenever the reader had been seen empty between the
halves). The last try's bar there says its consequence alone — "Last try. A wrong PIN now blocks
this YubiKey's PIN until it is reset." — save where §13's *The recovery-key proof* offers the
recovery key (every act's proof on a vault with a YubiKey and a recovery key, ruled 2026-11-29;
an enrolment's alone before): there the bar names the way out, "Last try. A
wrong PIN now blocks this YubiKey's PIN; your recovery key can prove it is you instead.", with
*Use recovery key*, a small standard button, inside it as on the lock screen, and the button under
the form goes (ruled 2026-11-06, overturning 2026-10-27's "neither of them a PIN's"). Blocked
stands on this step, under the
YubiKey's chip, with its own lead that says whose PIN, "This YubiKey's PIN is blocked", then one
sentence on a danger bar, what it means and, in an unlock, the way out — "It will not accept a
PIN until it is reset; your recovery key still opens the vault." — and *Use recovery key*
(accent) beside *Cancel* (ruled 2026-10-17; it was a title over a grey line, then a bar alone,
then a lead that named no YubiKey over a caption and a bar that split one sentence). A dialog's
Blocked is the same, save where the way out is offered: in the proof of any act that offers it
(§13 *The recovery-key proof*) the bar reads "It will not accept a PIN until it is reset; your
recovery key can prove it is you instead." over *Use recovery key* (accent) beside *Cancel*, as
on the lock screen; wherever the switch is not offered (an enrolment's second half, a vault
without a recovery key, an act already begun with the switch, a YubiKey renamed to its default,
*Show recovery key…*) it says its
meaning alone, "It will not accept a PIN until it is reset.", over *Cancel* alone (ruled
2026-11-06; a dialog offered no recovery key at a blocked PIN before). Where the dialog's
Blocked or No match offers the way out and replaces the view that held the focus, the focus
goes to *Use recovery key*, its ring drawn only once the keyboard is used, as on the lock
screen; a dialog's Blocked is also said in its panel's polite live region, its lead and its
bar's sentence, since its view crosses in without a role of its own (2026-11-06; the focus fell
to the document before).

**The recovery key's step** (ruled 2026-10-17): the vault's name and "Type the 48 digits from
your recovery key's sheet." (the plain-words ruling, 2026-11-29; which sheet is said where it
bites, in the refusal), the vault's recovery keys by ID
alone — no date, no name — as an inline list in the mono face, several IDs to a line, each ID one
run that never breaks inside itself (`white-space: nowrap`), so a long list wraps between IDs
only (five IDs take two lines at 1086 × 694 and at 866 × 554), and Narrator reads them as a list,
"This vault's recovery key IDs" (ruled 2026-11-29; from 2026-10-17 each line was the ID and the
name's own words, the date said for a key named by its kind alone) — and the eight cells (Forms,
below), drawn at the sub size in mono, unspaced, 40 px tall, four to a row — the six digits
72 px wide in a cell of about 90, so its corners stay clear: a finished group that checks out
wears a small accent tick in its top-right corner, 2 px in, one that fails a 2 px danger
underline (not a frame),
and the line under the cells names it — "Group 3 does not check out. Compare its six digits with
the sheet." Then *Unlock* at its natural width (the backup test's *Test*), *Cancel* beside it, and
"5 of 8 groups" in the second ink at the row's end once the typing has begun and while it is not
done. A paste fills all eight. A key the vault refuses keeps its digits for retyping, and each
cell keeps its own judgement — its tick when its group checks out, which is still true — while
the refusal, the key's and no group's, is said once, by the line under the cells: "These digits
do not open <vault>. Check the key ID at the top of the sheet." (ruled 2026-10-17, worded by the
plain-words ruling of 2026-11-29; every
cell underlined in danger read as eight wrong groups, and the ticks had gone with it). The step line
reads *Recovery key · Unlock*. Finishing setup asks the same cells first, with no step line and
*Continue*, since its first way in follows.

**The touch takes the stage**: the touch's green over the whole scene — however far a short
window scrolls — and over the window's caption with it, the panel's fill, stroke and shadow
fading into it,
the stage's mark giving way (its opacity to 0 with the wash, its room kept, so
nothing moves; ruled 2026-11-01), the header's state in the touch's soft ink in
both themes, the 160 px rings pulsing, the hero "Touch your YubiKey now", "Touch it
while it blinks. If it stops blinking, start again." in the touch's soft ink (no number: DESIGN.md
trap 23) and the receipt "PIN accepted · <the YubiKey's name>". **The caption joins the
takeover** (ruled 2026-11-03; it stayed the ground's grey, a strip over the green): the green's
top is plain, as the painted ground's is (*Controls*, below) — one flat green, #0D695E in light
and #0B4B43 in dark, the gradient's own colour at the middle of its top edge, held for the first
px and fading into the gradient 96 px down, so that the window's first row is one colour across
its width — and on Windows 11, where the caption is the shell's (§2.4), the caption takes that
green with white text as the green comes and the ground's colour and Windows' own text again as
it goes, following the page's first row frame for frame through each change; where Windows
draws its own caption it keeps it. The derivation and the release
keep the green, the caption's with it, and the layout — the rings held still at half, "Opening the vault…", "Touched ·
<the YubiKey's name>" — and Done pops its check on the same green. **The green holds through
whatever follows a touch in the same ceremony** (ruled 2026-10-17), whatever the act and
whatever way the core named: a create's or a setup's YubiKey proves itself by its touch, and the
derivation after it stays on the green, as an unlock's does — it was drawn neutral under
"Opening the vault…", the wash leaving mid-ceremony for a vault that did not exist yet. A
derivation says what it does: an unlock's "Opening the vault…", a create's "Creating the
vault…", a setup's or an import's after the one that opened the vault or the backup "Adding the
unlock method…". Only something asked after the touch — a prompt — takes the green away, and
a password or a recovery key, which nothing touches, derives and ends on the neutral panel.
**A failure stays where it
happened**: a touch that timed out (the core's two rounds) says "The YubiKey stopped waiting" and
"It waits only a short while for a touch." on the touch's step, in neutral ink with *Start again*
and *Cancel* — red is kept for refusals — and the header says *Not unlocked*; any other failure
of an unlock says its code on a danger bar on the step it stopped at; *Start again* begins the
same unlock method again. The header names the state — *Locked*, *Unlocking*, *Not unlocked*,
*Unlocked*, *Open elsewhere*, *Damaged*, *Not found*, *No vault yet*, *Replacing the
vault* (*Restoring a vault* at first run, where there is none to replace), *Creating the vault*,
*Setting up*, *Testing a backup*, *Needs attention*, *Needs setting up* — and its padlock agrees
with its word: open on arrival, shut at rest, open again with *Unlocked* (ruled 2026-10-17). First run, an absent and
a damaged vault use the same panel, with no step line, sized to its content (ruled 2026-10-17).
**First run** reads, under the stage's mark at 128 px, "Create your vault"
and the one sentence — "A vault is one file: the keys to
your archives, opened by a YubiKey, a password or a recovery key." — over *Create a vault…*,
*Restore from a vault or backup…* and the subtle *Test that a backup opens…*; a ceremony
begun from one runs under the same 128 px mark in every grey step (ruled 2026-11-02: the first
run is one scene from its first card to the unlocked app), so neither the mark nor the
panel's top moves as it begins or as it ends back at the first run, cancelled or failed.
Its green views — the touch, and the derivation, the release and Done after it, which are
the touch's view — stand exactly where an unlock's do, under the 96 px mark's room (ruled
2026-12-10, the owner: "it is the overall position that is low"; it replaces 2026-11-02's
128 through those views too, under which a first-run create's or restore's touch stood 56 px
lower than an unlock's, its rings' centre at 337 against 281): the mark is not drawn on the
green, so it is away, with no fade, from the frame the green comes, its box the 96's, and is
back at 128 in its box in the frame the grey returns, before it fades in (`lib/lockscreen.ts`
`markRoom`): the 96 is never drawn on that ceremony's grey and the 128 never seen to shrink.
The turn into or out of that green moves the panel 56 px in one frame, and that frame is a
cut: the view leaving goes at once rather than fading where it no longer stands, and into the
green the panel's fill and stroke go at once with it, so nothing is seen to jump and the
green's content is never drawn at the 128's height; what arrives arrives as any view does,
save that its height applies at once rather than easing from the old view's (review
2026-12-10: eased down from the touch's on the way back to grey, the panel already under the
128 overhung the smallest window and scrolled it by 40 px for the 220 ms of the move).
A creation still draws no step line (only an unlock has fixed steps, ruled 2026-10-17). The
mark becomes the stage's 96 px one on the grey, the panel rising 56 px with it, only when the
stage next shows a view that is neither that ceremony's nor the first run's: the rest view
of the vault a restore has landed, or of a created vault that never opened (a
create otherwise ends in the unlocked app, and the stage gives way to it as after an
unlock), or the card of a vault installed but not reopened (§2.1) — a restore given a
YubiKey ends on the green, so its rest view arrives with the panel at 172 already and nothing
moves; what a restore needs
(a backup's recovery key) is said in the restore dialog, where it applies. **An absent vault**
reads "<vault> is not where Enfold left it" over its path in mono, then *Try again*, *Find it…* —
a picker, then the import dialog with "use the file where it is" already taken, the route that
already says what the file is — *Restore from a vault or backup…* and last the subtle *Create a
new vault instead…*. **A damaged vault** reads "<vault> could not be opened" over its path, then
its best remedy first: when Enfold kept a vault a replacement retired, an attention bar "Enfold
kept the vault it replaced on <date>." (the date from the copy's name) with *Use that copy…*,
which opens it in the import dialog; then *Try again* (the accent when there is no copy) and
*Restore from another file…* side by side; *Rebuild the vault…* last, a subtle button in danger
ink, with what it costs on its own line held under it at the lead's gap: "Rebuilding starts a new, empty vault and keeps
the damaged file beside it. Archives locked to this vault then open only from a backup or a copy
of it." Archives (list with details; the page's shape — its title, its command bar, its rows,
its one selection, the pane's content and the vault's summary — is §13's, *The Archives page is
the vault's inspector*, and here are the details' two forms — **the details pane is a side pane
of 300 px while the page's body is at least 872 px wide** (re-measured 2026-10-18 for phase 4a's
three columns: the pane and its 16 px gap, Size's 88 px and Last saved's 136 leave the Name
column 330 px there — its insets, the archive glyph, a name no shorter than the Last saved
column and the widest chip a row carries, *Refreshing fingerprint*, beside it — so a 1280 px
window has the pane; it was 1120 px with the old six columns), **a fixed threshold rather than
a proportion (ruled 2026-09-11: the width below which the side pane would squeeze the Name
column shorter than *Last saved*); below it the details become a bottom panel** (refined 2026-09-12 after the first
build, and again after the first measured drags of it — the frame budget at 240 Hz is
4.17 ms): one element at the foot of the page, a **card** whose **header** is the whole of it
when collapsed — a single line of 44 px, the eyebrow *Selected* (a caption in sentence case, ruled 2026-10-17) and the archive's name on the
left, a chevron on the right that is a sign and not a button; with nothing selected the line
is the vault's summary instead (§13), its head on the left and, while unlocked, the backup row with *Export…* at
its right, the missing files left to their rows' *Missing* chips (ruled 2026-10-18: the line
was an empty *Selected*, and below the threshold the summary was nowhere) — and stays fixed at its top
when expanded, two lines then (the eyebrow over the name, as the wide pane's heading). What the
card holds never changes size in a motion: its inner — the header at a fixed 64 px whose top
44 px are the collapsed line, its two shapes cross-fading by opacity, and under it the body,
name, description, facts and actions, scrolling under the header only where the list's first
slot stops the card short of them (below) — is laid out once at the panel's open height, and the
collapse is the card's height alone going down to 44 px over that
inner, clipping it; the card and its inner are each their own compositor layer, so a frame of
the motion is one height on a flat surface and one scroll offset, never a layout of the
body's fields nor a repaint of its text. The list sits above the collapsed card and is never
resized by it: the expansion grows the card upwards **over** the list and **pushes the
selected row up ahead of its top edge** — the row stays where it is until the rising edge
reaches its foot, then rides it, the list scrolling exactly as far as the edge has come, at most
to the list's first slot under the header row. **The open height is the panel's own content's**
— the 64 px header, the body's own height (its facts, its file, its name and description and
their insets), measured with the rest, and the card's 1 px frame above and below them (ruled
2026-11-01: the panel opened to the cap whatever it held, and one archive's facts filled the
whole card) — **and the cap is the most it opens to**: the first slot's foot to the card's own,
where the card stops at the row's foot and, only there, the body scrolls under the header. A row
the rising edge never reaches is not moved at all; one under the card ends just above its edge,
and one hidden above the first slot comes down into it. The
push is not stopped by the list's own end: a row the list could not scroll as far as the push
takes it (the last rows of a long list, and any row of a short one that the rising edge reaches)
is carried there past the end — a spacer after the table gives exactly the room that push needs,
and none when the list's own end allows it, and the list's viewport is held at its height while
the panel is up so that a short list scrolls rather than grows — and the spacer never shrinks
while the panel is up (a resize, which measures everything anew, is the one exception). The collapse is a spring let go: the edge goes down and the row rides
it back until the list stands where it stood before the opening (a list that does not stand
where the spring would start — scrolled by hand while the panel was up, or brought down by the
push to a row that stood above the first slot — or a row the ride could not carry all the way
home — one sorted far down the list while the panel was up, whose foot would still be below the
collapsed card's edge with the list at home — eases from where it is to there instead), never
past the list's natural end, the spacer and the held viewport taken away when the motion ends.
Nothing about
the motion is guessed: the arithmetic (`lib/archbar.ts`) works on numbers read from the
page, read all together before anything is written, and every per-frame value is written to
the element's own style — never through an inherited custom property, which restyles the
whole subtree each frame, and never beside a read that forces a layout inside the handler.
**The whole header is the control**: a click anywhere on the collapsed line expands, a click
anywhere on the expanded header collapses, Enter and Space on it do the same, Esc collapses,
and a different row clicked while expanded keeps the panel up, at that row's own open height,
and brings the row to where an opening would leave it — up to just above the edge from under the
card, down into the first slot from above it, nowhere if it is already in view between them;
nothing is selected → the line is the vault's summary, the chevron dim, and a
click does nothing: the panel opens only on a selected row, its motion being built around one.
The panel's header row carries the row's two actions, [Details…] [More ▾], and its
body is two columns — the facts; the file with the name and description — and one column under
520 px of body. For an open archive the facts carry *Unused space* under *Size*, the Archive
page's row (*Unused space*, below) with its *Reclaim space* link; a closed archive has no figure
there, since the figure needs the index, and says nothing of it, never "0 B". The collapsed line
says after the name, in the caption type and the second ink, "2.9 GB reclaimable" when the last
whole plan gives back 64 MiB or more in place, "Reclaiming space" while a reclaim of it runs, and
nothing otherwise — no bar there, where a 6 % share would be a dot (the reclaim study's ruling of
2026-11-03). The body is `inert` from the first frame of a collapse, and a focus inside it goes to
the header. The list is reconciled, not left behind: a sort, a filter or a refresh that moves
the selected row while the panel is up brings it clear of the edge again, as a click does (a row
the filter took out of the list leaves the panel open at its height, nothing to push); a resize
measures the open height again, the body's own height with it, holds the viewport at its new
height and places the row without a second push — up to just above the edge if the edge has
risen over it, down into the first slot if it stands above it, left where it is otherwise — a
running motion cancelled and placed at its targets; the body's own height changing while the
panel is up (the pencil's fields opened or folded, the fingerprint arriving with the record read
whole, the save bar) moves the card to its new open height: a rising edge carries a row in view
between the first slot and the edge as at the opening, a row the user scrolled above the first
slot or under the card eases clear of the edge as a pick does, a falling edge carries a list in
contact back down as at the collapse and leaves any other where it is, and a running motion is
overtaken from where it stands; the layout going
wide cancels the motion and clears the card's height, the spacer, the held viewport and the
panel's state, and coming back narrow starts collapsed. The card, its inner and the body's scroller carry `will-change: transform` below the
threshold and only there (measured: the list's own scroller gains nothing from a layer and
keeps none; the write to the element's own style was the win). The header's cross-fade, the
card's growth and the list's scroll all animate over the motion tokens' duration on one frame
clock, and none of it changes the wide window's side pane. **One archive is selected at a
time** (ruled 2026-10-18, phase 4a of the design review's direction 6; it reopens, for this list
only, 2026-09-10's one list idiom, under which its rows and header carried the file list's
checkboxes and rules: every action here takes one archive, so a second tick only greyed them,
and the pane said "3 archives selected" in place of the archive it could describe — the file
list, whose commands take many, keeps its boxes): no checkbox and no header tick; a row leads
with the archive glyph and its name 8 px after it, the header's *Name* standing over the names,
as on the file list (ruled 2026-10-26; it stood over the glyph); a click selects the row, the
arrows move the selection (*The lists' keys*, below), and Shift, Ctrl,
Ctrl+Space and Ctrl+A add nothing; a right-click selects the row and opens its menu, and one on
the blank area clears the selection and opens the blank area's (§13, *The row's menu*; ruled
2026-10-26); a selected row is the wash and the pill, the sort glyph the
one 10 px chevron (ruled 2026-10-17); a click on the list's blank area clears the selection;
the details follow the selected row, and with none the pane is the vault's summary (§13) — the
commands Open / New archive… / Open file… / Refresh fingerprint (*Verify* until 2026-10-18,
§2.3) / Compact… / Re-key archive… / Close / Hide and the inspector's of
§13 (ruled 2026-10-14: each command that opens a dialog or a picker ends with an ellipsis; ruled
2026-10-17: every command is named from the verb table in `strings.ts`, `commandCopy` — *Re-key
archive…* was *Rotate key…*, *Forget archive…* was *Forget key…*; Open,
Compact…, Re-key archive… and Refresh fingerprint are greyed, with the core's own words as the reason, on a
forgotten record and on an archive being compacted — a running Compact of it, or its handle's
`compacting` state — and Hide on a forgotten one, and a double-click or Enter on such a row
does nothing; on an archive being compacted Close, Forget archive… and Delete archive… are greyed
too, with the same words, since the close they need is refused while a compaction runs; a
menu says each reason in a few words under its item (§6, *Menus*); *Compact…* is greyed too while
a reclaim of the archive runs, the user's or the core's own, "Reclaiming space… wait for it to
end" on the bar and "Wait until reclaiming space ends" under the menu's item — both runs grey the
commands in 1.0 (ruled 2026-11-04) — while *Delete archive…* stays live and stops the run first;
*Compact…*'s confirm says, for an open archive, what the fresh copy needs ("It needs about 45 GB
free on D: while it runs.", `ArchiveStat.CompactNeeds` and the path's drive) and stays up through
the call, so a refusal for room (`archive.compact_no_space`) is said in it with both figures, in
the need's place so that it is said once — "Only 12 GB is free on D: and Compact needs about
45 GB. Make room on the drive, then try again." — nothing written, and the dialog left for a
second try; the bar's Open is the one
accent and the pane has no second Open (ruled 2026-10-18);
a vault with no records at all, hidden and forgotten ones included, shows the 72 px open box
(*Identity*, above; ruled 2026-11-01, it was the 20 px Archives glyph) over "No archives in
this vault yet" with *New archive…* (the accent) and *Open file…* under it and a small subtle
*Import archives from a backup…* under them, in place of the empty table, the last a command,
not a link (ruled 2026-10-17), and no command bar, no filter and no pane (ruled 2026-10-18:
greyed verbs over an empty line said nothing) — the title's caption then gives only the vault
file and its date) — *New archive* asks the name and the compression method, a five-segment control (Store ·
Fast · Normal · Better · Best, Normal preselected; *Store* keeps every file as is, and at every
other level already-compressed media is detected by sampling and stored raw by itself, DESIGN
§9), and on *Create archive…* (ruled 2026-10-17: the primary repeats the command's verb and
object; the name field has no invented placeholder) opens the native Save dialog with `<name>.efd` prefilled in the folder last
used (`settings.json`, `lastArchiveFolder`); a chosen path where a file already exists is refused
in place — "A file is already there. Enfold never overwrites; choose another name." — whatever
the dialog's own replace prompt said; a cancelled dialog creates nothing, and a created archive
is opened at once, on its empty root with the Add button focused, rather than left as a ticked row (ruled 2026-10-14):
Enter, Space or the Down arrow opens its menu on its first item, and nothing opens by itself —
the 2026-10-14 ruling's "with the Add menu ready" is read as the focused button (ruled
2026-10-26, the user's: the menu popped open at the top left without a click); the ask is spent
once, so a later visit to the archive focuses nothing (`store.addAsked`, `takeAddAsked`);
*Open file…* (Ctrl+O) picks a file from anywhere — the picker is §3's `PickFiles`, unfiltered, and
a file that is not an archive is the core's `archive.not_an_archive` — and opens it by §14's path, and an `.efd`
dropped on the page opens the same way — the first of several, the rest named in an InfoBar — while
a drop of anything else there does nothing (ruled 2026-10-14) — **the archive opened last** is
remembered (ruled 2026-10-18, phase 4a of direction 3), by its id and the vault's path, in the
page's memory alone for the life of the process — never written to any file, and dropped by a
status that names another vault — so that after an unlock with nothing open, no file from
Explorer waiting and the list showing, its row is selected and focused, once, and Enter opens
it; the foot's note reads "Enter opens Photos 2024" while that row is the one selected, "Photos
2024 selected" for another, and the count of rows shown with none — the Tampered state, the
layer's foot with the countdown and Lock). Archive (**the head is the path** (ruled
2026-10-18, phase 4a of the design review's direction 3, with the user's rulings of 2026-10-14
on the crumbs; it replaces 2026-09-10's "the heading is the archive's name alone", a button to
the root with no folder crumbs after it and an *Archives* button before it): the crumbs are
`Page`'s `Crumbs`, at the title's 20/28 — never `Stat`'s. There is no leading *Archives* crumb,
since the rail carries the list and the open archive; **the root is the archive's name and
never folds**. The folder shown is last, in the ink (`aria-current`); its ancestors are buttons
in the second ink with the rail item's hover fill, 12 px chevrons in the third ink between
them. An ancestor goes to its folder, and the folder it came through is selected and focused
once its row is on screen, as going up by `..` does; each is also a `Move` drop target (below),
refused whole and in place, the reason said in a line under the head. **The fold rule** (ruled
2026-10-18, closing what the user's ruling left open): each crumb is cut at 240 px — the root
at 320 — with an end ellipsis and the app's tooltip (*Controls*, below) holding its whole name;
when the path still does not fit the head, the root and the folder shown always stand, and the
parents are added back from the folder shown outward while they fit, so what folds is always
one run just under the root (`lib/crumbs.ts` `fold`). That run stands behind a 28 px subtle ⋯
button after the root, its tooltip counting it ("3 folders in between"), whose menu lists the
folded folders in path order, each cut at 240 px with its whole name in the app's tooltip; the
menu shows a list of up to 10 whole, and a longer one shows 8½ rows and scrolls, the half row
saying there is more (`menuRows`). The crumbs are measured as drawn — an unseen copy of them,
each at its cap, with a separator and the ⋯ — against the head's own width, again once per
resize (a `ResizeObserver`, one frame at most), on a new path and when the fonts land. **One
way out stands at the head's right**: *Close*, a standard 32 px button, the graceful leave of
§2.3 — the same act as the rail row's ×; while the archive drains after it, the caption line
saying why ("Closes when its operation ends") and *Force close* stand there instead, and the
crumbs give way to them, cut and never they;
**the list**: in a folder its first row is `..`, up one level, pinned at the top under every
sort, with no checkbox, never selected — it takes the arrows like any row but is never
selected by them, Enter or Space on it goes up, and after going up the folder just left is
selected and focused (*The lists' keys*, below); in an empty folder it is the only row — not
counted by Ctrl+A, absent at the root — and under it, once the listing has landed, **an empty
folder's block** stands centred in the list's height (ruled 2026-10-18, direction 3; it was one
line, "Trips is empty. Drop files here, or use Add."): "Trips is empty" at the section size (the
root by the archive's name), *Add files…* and *Add a folder…* as standard buttons under it —
greyed while the archive drains, and while an operation runs on it with that operation's reason
(*The busy archive*, below) — and "or drop files here" in the caption, which an add running on
the archive turns into "The files appear here once they are added" and any other operation
hides (ruled 2026-11-03); the whole list stays the drop target while the archive is idle, and its
entrance, the slide of a change of folder, shows no sideways bar along the card's foot (Motion,
*Lists*; it flashed one, the user, 2026-11-03); then the
rows in `sort`'s order (§3), directories first; **four columns — Name, Size, Type, Modified**
(*Stored as* is gone from the list; the preview's facts keep it as *Compressed*, "71% smaller"
or "No, stored as is", never the method — ruled 2026-10-17): a folder shows no size and the type
*Folder*, a file its plaintext size — right-aligned, header and cells, so the magnitudes line up
(ruled 2026-10-14) — and a type drawn from its extension — the part after the last dot;
none when the dot is the first character (`.env`) or there is no dot; `gz` for `a.tar.gz` — in
`strings.ts` —
*JPEG image*, *MP4 video*, *Text document*, *ZIP archive*, … — "*PDF file*" for an extension
without a name of its own and *File* for none; when the list is narrow the columns give way
from the right, Modified first and then Type, Name and Size always — measured on the list
itself (ruled 2026-10-18; it was measured on the page's body): with the preview pane shown at the
widths they always folded at, Modified below 840 px of body and Type below 700, and with the pane
hidden at the same width of list, 560 and 420, so a 900 px window with the compact rail and the
pane hidden keeps Modified — a hidden column's sort stays in force and
the Name cell then carries that key's chevron and name; a header cell sorts by its
column — Name and Type ascending on the first click, Modified descending (newest first), Size
ascending, the second click the other way, the cell wearing the one sort glyph of both lists,
a 10 px chevron in the third ink, turned for ascending (ruled 2026-10-17; it was an arrow
character here and a chevron on the Archives list) — and the choice stays while the
archive is open; **a checkbox heads every row** and the header row — a row's, 16 px, on one
square with the row's 16 px type icon, whose 16 px slot it shares (ruled 2026-11-01 with the
phase-5 glyphs, which draw the icon at 16; earlier that day the box had been made 14, the
icon's size then), 16 px in from the card's edge
with the header's 16 px box over it, the name starting 8 px after the slot and the header's
*Name* over the names, as on
the Archives list (ruled 2026-10-26; the icon stood in the name's cell after the box's column,
and the header's *Name* over the icons): at rest the slot holds the icon in the third ink, and
the icon gives way to the box, the two cross-fading in place, on the row under the pointer, the
row with the keyboard's focus and a selected row, and while the box has its own focus or tick,
so a slot shows one of the two, never both and never neither;
while something is selected the other rows keep their icons (ruled 2026-10-26, reversing
2026-10-17's "on every row once anything is selected"), so the folder rows a drag can land on,
which it never carries, keep theirs; the picking stays in the header, whose tick-all box shows
with the header under the pointer, with its own focus or tick, and while anything is selected;
`..` has no box, so its slot always holds the folder icon — and the list is a list, not a
spreadsheet: the header in
caption type on the card's ground with the one stroke under it, no rule under any row, a
row's hover a subtle fill with 4 px rounded ends inset 4 px from the card, and its selection
the accent wash with a 3 px pill at its left edge, never bold; a click on a row's checkbox toggles that
row alone and makes it the anchor (the row click's own rules do not run); the header's ticks
the whole folder — every id `Children` answers, loaded or not — and shows ticked exactly when
the selection holds every one of the folder's `Total` ids, never a third state and never for an
empty folder; ticks are the selection and the selection is the ticks — a click on the list's blank area, entering a
folder or going up clears both, nothing persists; **Ctrl+A** selects the whole folder but `..` (through `Children`) when the focus is in the list
or on the page's body — an input keeps its own select-all, and while a dialog is up the page
behind it is inert and takes no shortcut; the rest of the keys are *The lists' keys*, below; **Shift+click** extends from the anchor — the last row clicked without Shift — and with
nothing selected there is no anchor, so it selects the clicked row alone; the list always keeps
one row's height of empty space under its last row, also when it scrolls, so the last row can be
brought clear of the pane's edge; **the list moves only in its body** — a change of folder fades
the rows in from the side they came from, a row an operation added wears a fading wash, a row a
Delete takes fades out first (Motion, *Lists*; ruled 2026-10-26, phase 4b of direction 4) — and
**a Delete leaves nothing selected** (ruled 2026-11-03, the user's, from the real window: the row
after the last one deleted, else the nearest before, took the selection, which after a run of files
was the folder above them and read as the delete choosing it; `store.deleted`): once it is done the
selection and its anchor are empty and no row waits to select itself, and the keyboard focus stays
in the list — on the folder's first row once the listing lands, a focus and not a selection, or with
no row left on the empty folder's first command — and never on `..`, where Enter would go up (the
focus had fallen to the page's body before 2026-10-26); **the preview pane** (264 px) **describes where you are**
(ruled 2026-10-18, phase 4a of direction 3; at rest it was a grey "Select a file" over a greyed
accent slab, and a file it could not show said "Extract…" as if that were the cure) — shown or
hidden by *View › Preview pane* (Alt+P), `Settings.PreviewPane` (§3), true by default, a choice
applied the moment it is made with no save bar and, refused, an error InfoBar with the old value back;
hidden, the list takes the whole width. **At rest**, nothing selected: the folder's name at the
section size (the root by the archive's name) and its count, "3 items · 9.3 KB" — the bytes
only once every row of the folder is loaded, the count alone while it pages, "0 items" for an
empty folder (`lib/archpane.ts`); under a stroke the archive's facts as a label · value list,
*Size*, *Last saved*, *Unused space* and *Compression* (the method's word). **Unused space** (the
reclaim study's ruling of 2026-11-03, its placement P1; `SpaceBar.svelte` `spaceRow`) is the
figure with its share of the file at the right in the caption type and the second ink ("6 %",
"<1 %" below one percent), the 4 px bar under them (`SpaceBar`, below), then one line: the hyperlink
button *Reclaim space*, titled "Moves about 11 GB inside the file", when the last whole plan
gives back 64 MiB or more in place; today's "(Compact to reclaim)" when only Compact reaches the
unused space; "Reclaiming · 1.1 GB back so far" while a reclaim of the archive runs; and, while
the figure is pending or the plan was cut short (`ArchiveStat.Reclaim` nil, or not `Complete`),
*Reclaim space* titled "Moves files inside the archive until no more space comes back", as the
Details dialog offers it, over a bar that draws the unused space as plain track rather than the
accent fill — the row has no legend, and the page shows no in-place figure rather than a low one
(the judge's P1 table and risk 1). The link is greyed with the busy reason while another
operation holds the archive, and by nothing of the vault's: changes off freezes the vault file,
and a reclaim commits to the archive's file alone, as an add or a delete does (§2.3, *Tampered
is a state*), so neither this row, the Archives page's panel nor the Details dialog greys it then. Below the floor (64 MiB, `lib/status.ts`
`freeWorthShowing`) the row is the figure alone, as before: no bar and no link, the control hidden
there and never greyed, so the pane's frame looks the same whenever nothing can be given back
(the owner's ruling of 2026-11-04). The figure is the list row's (`ArchiveSummary.Reclaim`, which
`archives.changed` refreshes as a plan lands) when it is fresher than the Stat's, and a plan made
before the last change is kept until the next lands, so nothing flickers. Then a standard
*Extract…* that opens the extract dialog on *Everything*, greyed as the toolbar's while the
archive holds no record. **Several selected**: "4 items · 830 MB" (the bytes only when every
selected id is a loaded row) and the pane's one accent, *Extract 4 items…*, the dialog on the
selection. **One selected**: the art box takes the pane's height (flex 1 1 auto, at least
186 px) — image, video and audio through the loopback URL, text through `PreviewText`; the kind
comes from the name at once, and while its URL or text is on its way the art box keeps its size
and says nothing — a 14 px ring, 2 px of the accent turning once a second, appears only once
the wait passes 300 ms. A folder, a file of a kind the pane cannot show, or a preview whose call
failed (its InfoBar said so as well) gets a centred block instead — its type's icon at 48 px in
the third ink, the name, and "Folder · 15 MB inside", "No preview for PDF documents" (the
type's plural, `strings.ts` `typePlural`; "No preview for this file" for a plain file) or "The
preview could not be loaded" — said as a fact of the type: extracting is offered below as an
action and never as the cure (ruled 2026-10-14 and 2026-10-18). The art is never a drag source
(*The viewer*, below: a dragged picture would land on the desktop decrypted). Then the facts and the path, as
before, and a standard *Extract…* on the selection. The foot's note is the folder and its count,
"Trips · 3 items" (the archive's own figures moved to the pane at rest) — the running operation and how it
ended are said in the layer's foot, the window's status bar, so an operation never moves the
list (*The foot*, below; the 42 px operation strip that stood above the list is retired, ruled
2026-10-18); no pending bar, no Save, no Discard: every operation commits at its end, §2.3), **the
toolbar** (ruled 2026-10-18, direction 3): [+ Add ▾] [Extract…] [Rename…] [Delete…], then at
the right an icon-only [⋯ More] and [View ▾] — while the archive drains, Add, Extract…, Rename…
and Delete… are greyed (§2.3), and while an operation runs on it, with that operation's reason
(*The busy archive*, below). *Add* is one menu: *Add files…* and *Add a folder…* (it read *Add
folder…*), each with its icon, then a separator and *Create folder…* with Ctrl+Shift+N at its
right (a directory record, made at once whether or not a file is added into it — FORMAT R39).
*More* holds *Move to…* with Ctrl+Shift+M at its right, greyed while nothing is selected, with
no reason under its label — the list itself shows nothing picked, and the line read as clutter
in the real window (ruled 2026-10-27; 2026-10-26 had it say "Select what to move") — then a
separator and *Delete
archive…*, in the danger ink, greyed with its reason while the vault is locked or Tampered — it
stood at the toolbar's right beside the file-level *Delete…*; the Archives list's row menu offers
it too (§13). While an operation runs on the archive *Delete archive…* stays live, here and on
the Archives page's row (ruled 2026-11-03, the user's): it is the one command that breaks the
archive's one-thing-at-a-time on purpose, because the user has chosen to destroy the archive.
Its dialog says so in its body, above the name to type — "Adding 20 files to Photos 2024 is
still running. Deleting stops it first." (with "and 1 other operation are still running.
Deleting stops them first." for more) — and on its consent the page cancels what runs, by the
foot's own *Cancel* (`CancelOp`), waits for each operation's end, and only then lets the archive
go and deletes it, the dialog standing in its pending state through the wait; a refusal the core
still answers the dialog says as it says any. `archive.busy` after the stop is such a race on the
archive's turn — the stopped add's end can start the core's reclaim before the delete's own check
— so there it is said as any error is, "The archive is busy with another operation." in the
dialog's danger bar under "Nothing was deleted", and never as a file that could not be read, its
meaning when nothing was stopped (`lib/archcmds.ts` `deleteOutcome`; the page review of
2026-11-03). A compaction and a re-key run to the end (§2.3), so behind one *Delete archive…* is
greyed with its reason instead — "Compacting… wait for it to end" here, on one line as every busy
reason (*Menus*), "Wait until its compaction ends" or "Wait until its re-key ends" on the Archives
page. *View* holds *Preview pane*, a setting
with its tick while the pane shows and Alt+P at its right. Then
*Extract…* (one command for the selection or the whole archive, the extract dialog's scope line
asking which, §3; titled *Extract… (Ctrl+E)*, greyed with "This archive holds nothing yet"
while the archive holds no record; ruled 2026-10-18, retiring *Extract all…*, which took the
whole archive whatever was selected, and the rule that the pane's *Extract…* was the
selection's), *Rename…* (a form: the field opens on the name with its stem — the part before
the last dot; the whole name when there is no dot, the dot is first, or it is a folder —
selected, judged as *Create folder*'s is against every name here but its own; ruled
2026-10-14; titled with the name it renames — "Rename trip-notes.md" — over a quiet line
under the field, "Enter renames. A name already in 2024 is refused here, not after.", the
field's label kept, ruled 2026-10-17), *Delete…* (a dialog first — "Permanently delete 3 files and 1 folder from ECON 280? A
folder takes everything beneath it. This cannot be undone." — whose *Delete* is a filled red
button, the danger colour as ground and white ink, never the accent's green under red text —
then the operation), the pane's
*Extract…* — on *Everything* at rest, on the selection otherwise, and the pane's accent only as
*Extract 4 items…* — opening the same extract dialog as the toolbar's and Ctrl+E (§3;
its one info line, on every extract, says the copies are ordinary files outside Enfold's
protection) — every command
here that opens a dialog or a picker ends with an ellipsis (ruled 2026-10-14), one whose key
exists says it in its title (*The lists' keys*, below), and one that is
greyed says why in its title instead — "Select what to extract", "Select one item to rename",
"Select what to delete" (ruled 2026-10-17); a drag of the
selection onto a folder row, onto the `..` row (up one level) or onto an ancestor's crumb in
the head (to that folder; the root's is the root) is `Move`,
refused in place with the reason (§3) and never a half-moved selection — the reason sits under
the target row, or under the head for a crumb or for the blank area of a folder a spring
entered, until the next click; **spring-loaded folders** (ruled 2026-10-26, phase 4b of
direction 7, Explorer's habit; `lib/springload.ts`): during the list's own drag of its
selection, a hover resting 700 ms on a folder row the drag does not carry enters that folder,
and on the `..` row goes up — even into the folder the drag came from, since the drag may be on
its way further up — and the drag goes on, its drop landing where the pointer is in the folder
now shown: a folder row, `..`, or, in a folder a spring entered, the list's blank area, which is
then that folder and is washed as a folder row is under the drag (in the folder the drag came
from the blank area is no target, as before). A hover counts as resting while its dragovers keep
coming at least every 600 ms. After a spring nothing springs again until the pointer has moved
more than 4 px (the drag threshold) from where it stood, so the row that comes under a still
pointer — the `..` that takes the first folder's place — is neither climbed nor entered. A file
row and a crumb never spring, and a drag from outside the window never does: it is an add (§3);
an op of the open archive that reports a failed
item opens the results dialog at once (one whose only leftovers are skips does not: ruled
2026-11-03, *The results dialog*, below), and an op of another archive says it in the foot's done
line, whose *Details* opens the same dialog from any page (*The foot*, below; ruled 2026-10-18 —
it was a *What happened* dialog here and the summary as a toast elsewhere); a folder the page stood in that went (a Discard dropped it, a Delete took an ancestor)
is said by an InfoBar naming it, the page having walked its crumbs upwards; the name column takes the width the others do not need — Size, Type and Modified are fixed;
drag-and-drop in (§3's drop; refused in place while the archive is busy, *The busy archive*,
below) and out (§3's drag out — the staged route; the same native drag
serves the list's own moves, a self-drop being a `Move`); the extract dialog and the conflict dialogs of §3; the
locked banner — one 40 px attention line naming this archive as decrypted and still saving, with
*Close* — the head's graceful leave by the same word, absent while the archive drains — and
*Unlock* (*Notices and their tiers*, below; ruled 2026-10-18) — and
no timeout of the archive's own (§2.3); **a file opened from Explorer whose key is not in the
vault** and that the user then brought in through the key-not-in-vault dialog's *Import
archives from a backup…* is opened once a merge succeeds and its dialog closes (ruled
2026-10-18, direction 3; it was left unopened), and forgotten by a picker or a merge dialog
closed without a merge, a lock, or any newer open).

**Unused space** (the reclaim study's ruling of 2026-11-03, its placements D and P1 and the
Archives panel; the owner's rulings of 2026-11-04; `SpaceBar.svelte`). One bar for the three
places: a flex row of one segment per kind with a 1 px gap of the surface it stands on and
rounded ends — the archive's data in the strong stroke (`--stroke-strong`), what *Reclaim space*
gives back in the accent (at least 3 px), and what only a whole-file *Compact* reaches
(`FreeSpace` less `Back`, drawn from 64 MiB, a smaller remainder folded into the accent) in
accent stripes at 135° — 1.5 px on, 2.5 px off inside a 1 px accent edge — where the bar is 8 px
tall (the Details dialog), plain track at 4 px elsewhere, where stripes blur. A plan cut short or
not made yet draws its unused space unsplit. Never red, and no width animation: it is redrawn
when the status refreshes. It is `aria-hidden`, since the words beside it say it; in a contrast
theme it alone opts out of forcing — an empty Canvas track inside a CanvasText frame, what comes
back in Highlight, the stripes Highlight over the Canvas (14.37:1 and 15.13:1). The share is
`FreeSpace` over the size in whole percent, "<1 %" below one, and every figure goes through
`bytes()`; the space inside the file is never "free", which names the disk's alone. **The Details
dialog's block** *Unused space* stands under the description and above the IDs, a surface-alt
card that is the first thing the dialog's scroll shows at 866 × 554: the head with the share at
its right ("6 % unused"), the 8 px bar, one line, a legend of the segments drawn (*Archive data*
· *Reclaim gives back* · *Only Compact reaches*, or *Unused* for an unsplit one), then two rows,
each a standard button with its hint beside it linked by `aria-describedby` — *Reclaim space*
(the user's run, `ReclaimSpace`) and *Compact…*, which opens the Archives page's own confirm over
the dialog. Close keeps the dialog's accent and Enter (the owner's ruling of 2026-11-04), so
Enter never starts a run that moves gigabytes. Its states: a closed archive, "Open the archive to
see its unused space." and *Compact…* alone, "Rewrites the whole file; needs up to 48 GB free on
D:" (the file's size bounds it); under the floor, "No unused space worth reclaiming · 48 GB" and
*Reclaim space* greyed, "Nothing to reclaim"; reclaimable, "**2.9 GB** unused of 48 GB · Reclaim
space gives all of it back", or, split, "**3.1 GB** unused of 8.3 GB · Reclaim space gives back
1.2 GB; only Compact reaches the rest", the hint "Moves about 11 GB inside the file. Adding and
extracting wait until it ends; you can cancel it."; only Compact's, "**2.9 GB** unused of 48 GB ·
only Compact reaches it" and *Reclaim space* greyed, "Moving files would give nothing back"; a
plan cut short or not made yet, "**2.9 GB** unused of 48 GB" with no in-place figure and
*Reclaim space* live, "Moves files inside the archive until no more space comes back. You can
cancel it."; a reclaim running, the user's or the core's own, *Cancel* in *Reclaim space*'s place
with a progress line (`.fprog`) and "Reclaiming space · 4.5 GB of 11 GB moved · 1.1 GB back so
far", *Compact…* greyed with "Reclaiming space… wait for it to end"; after a cancel, reclaimable
again, nothing taking the run up by itself; a compaction running, both greyed with "Compacting…
wait for it to end" and the last figures kept until the reopen refreshes them (opened while
one already runs, with no figure kept, the block says nothing of a closed archive: no bar, no
line, *Compact…* greyed with that reason); another
operation, both greyed with its reason. *Compact…*'s hint is "Rewrites the whole file; needs
about 45 GB free on D:", the core's figure (`ArchiveStat.CompactNeeds`, about `Size − FreeSpace`)
and the drive the path names ("its drive" when it names none). The bar's accent stands beside
the surface's accent button, Close here and *Extract…* in the pane, as `.fprog`'s does.

**The Archive page's menus** (ruled 2026-10-26, phase 4b of the design review's direction 7,
Explorer's habits; `lib/filemenu.ts`; the menu is the app's own, §6 *Menus*). A right-click on
a row that is not selected selects it alone first, as a click does; on a selected row it keeps
the selection; either way the row takes the focus. Shift+F10 and the Menu key open the focused
row's (*The lists' keys*, below). A file's menu: *Open* (the default, bold and first, Enter:
the viewer, never *Extract*) · *Extract…* Ctrl+E · ─ · *Rename…* F2 · *Move to…* Ctrl+Shift+M ·
─ · *Delete…* Del, in the danger ink · ─ · *Copy name*. A folder's: the same without *Copy
name*, its *Open* entering the folder. The `..` row has none. *Extract…*, *Move to…* and
*Delete…* act on the whole selection, as their toolbar buttons and keys do; *Rename…* and *Copy
name* on the row the menu was opened on, so *Rename…* is offered on a multi-selection there while
the toolbar's stays greyed with "Select one item to rename"; *Copy name* writes the name through
the runtime's clipboard (`Clipboard.SetText`, as the dialogs' *Copy* and *Copy details* do). The list's blank area — a
right-click there clears the selection, as a click does; a header cell is not blank — offers what
brings or makes something here: *Paste* Ctrl+V first, as Explorer has it (ruled 2026-10-26,
below) · ─ · *Create folder…* Ctrl+Shift+N · ─ · *Add files…* · *Add a folder…*. While
the archive drains after its *Close* every item but *Copy name* is greyed with "This archive is
closing", *Paste* included; while an operation runs on it, *Extract…*, *Rename…*, *Move to…* and
*Delete…* and the blank area's four items are greyed with that operation's reason, *Open* and
*Copy name* staying live, and the reason keeps to one line (*The busy archive*, below; *Menus*). Three commands are not offered: "Extract here" — Enfold has no "here" on disk, and
*Extract…* with its prefilled destination is the one command — *Properties*, the pane being
the facts, and a *Copy* of archive files to the clipboard, which would be an extraction by
another name, the drag out staying the one way out (§3). Each item carries its icon (*Paste*'s
a clipboard); *Open* is the open glyph on every menu, the eye being *Hide*'s and *Unhide*'s alone.

**Paste** (ruled 2026-10-26, the user's: files copied in Explorer could not be pasted, the menu
having no *Paste* and Ctrl+V doing nothing; `lib/paste.ts`, `lib/filemenu.ts`) adds the files
the clipboard names to the folder shown — Explorer's `CF_HDROP` list, read by the core
(`Shell.ClipboardFiles`, §3), never the WebView's clipboard, which holds no files. It is a
drop's add by another gesture: the files and folders it names go through the add a drop takes
(§3's file drop) — `CheckNames`, the collisions dialog when a name is taken, `AddFiles` for the
files and `AddFolder` for each folder, the operation on the foot and its done line — aimed at the
folder shown at the press, not one navigated to while the read was on its way. *Paste* is first
in the blank area's menu, with Ctrl+V at its right and no ellipsis, nothing being asked first as
with a drop; Ctrl+V is the same command from anywhere on the page but a text field, which keeps
its own Ctrl+V, a dialog, a menu or the viewer (*The lists' keys*, below) — a page command like
*Create folder…*, acting on the folder and not on a row. Each open of the blank area's menu, by
a right-click or by Shift+F10 or the Menu key with no row, reads the clipboard once, and so does
each Ctrl+V; only the newest answer paints the menu. The item: enabled while the read is on its
way, a press waiting for the answer; greyed with "Nothing to paste" when the clipboard names no
files; enabled when it names files copied; **enabled with "The originals stay where they are"
under it when they were cut** (`move`): a cut is added exactly as a copy is, the collisions
dialog and the done line unchanged, and **nothing is ever deleted from the user's disk by a
paste**; enabled after a read that failed (a clipboard another program held for a moment), a
press then reading again and saying the code's own line if it fails again. A Ctrl+V with no
files on the clipboard says so in an info InfoBar, "Nothing to paste. Copy files in Explorer
first."; while the archive drains it does nothing; and while an operation runs on it (*The busy
archive*, below) the press still reads the clipboard and the answer decides (ruled 2026-11-03):
no files, the same InfoBar; files, **the busy callout**, and nothing is added; files, and the
operation ended meanwhile, the paste runs. The callout (the user's ruling of 2026-11-03, in place
of an InfoBar) points at what the paste waits for: WinUI's TeachingTip over the foot's running
line of this archive's operation, its tail on the line's name, a box of the surface with the
flyout's stroke and shadow at the card's radius, one line of body ink, "Paste again when it
ends." — "Drop again when it ends." for a drop that still arrived and for **a release over the busy
list** (the user's ruling of 2026-11-03: a drop not taken says so, as a paste does), which never
arrives as a drop: the runtime ends it with a dragleave, which in the real window carries no point
(0,0, Chromium forwarding OLE's leave without one), so a leave from the list is that release when
the last dragover's point, or the leave's own, stands inside the list's box by 12 px from every edge
and no dragover comes anywhere in the window within 150 ms (`lib/ops.ts` `releasedInside`,
`RELEASE_MS`), while a leave through the edge, whose last dragover stands near it, or onto another
part of the window says nothing; an Esc mid-drag ends it the same way, and a fast flick out of the
window from deep inside the list may too, so both raise it, which is accepted, its words being as
true then — while the running line
itself takes the info tier's fill, the InfoBars' own, so the eye lands on it. It rises over the
enter duration and goes over the exit one (at once under reduced motion), after 5 s, on Esc,
which it spends — an Esc the newest error InfoBar took first leaves it standing, one Esc closing
one thing — on any other key or pointer press, or when the operation ends; it never takes the
focus, never stacks (a second one restarts its clock) and says itself as a status. When the
foot shows no running line of this archive — an add not yet heard from, a done line holding its
time — it stands at the foot's left edge with the same words; the foot never shows another
archive's operation on this page (*The foot*, ruled 2026-11-03). A
paste runs while the vault is locked, as a
drop does — an add commits the archive and owes its receipt (§2.3). The menu is placed again
when its items change, so the caption that arrives after it stands never leaves it hanging off
the window (§6, *Menus*).

**The busy archive** (ruled 2026-11-03: the busy-archive study's choice, the page saying it where
the pointer is and nowhere else at rest, with the user's rulings on the callout, the plate and
*Delete archive…*; `lib/ops.ts` `busyOp`, `busyReason`). One archive does one thing at a time
(§2.3): an operation holds it for its whole run and the short calls — *Create folder*, *Delete*,
*Rename*, *Move* — wait behind it, so a *Rename* pressed during a long add waited for the add,
and a second batch dropped during one started behind it, found the first one's files there and
skipped every one. An archive is **busy** while any operation of its own has not ended — of any
kind, the core's own reclaim included — but a drag out still in its hover (§3), which no one has
chosen yet; and from the moment `AddFiles` or `AddFolder` answers until that operation first says
anything, since the core emits nothing for an add until its plan is made (`store.starting`).
With several, the page names the latest begun on this archive, as the foot's running line does,
which since 2026-11-03 is this archive's alone (*The foot*). **At rest** nothing stands over the
page — no veil, no banner — and the foot's running line, the rail's mark and the spinner on the
archive's own row in the rail (*Rail*) say it. During an add the open folder's list fills as the
add's checkpoints commit (§2.3): the page re-reads it on each `archive.changed`, its own running
add's included, the selection, the scroll and the current row kept — a listing scrolled past
its first page is read again to as many rows before it replaces the old (`loadPage`'s refill;
the outside audit of 2026-11-03, finding 3), the rows keyed by id — the greyed commands and the
running line unchanged. Greyed, with the reason as the control's title:
the toolbar's *Add* (the whole button), *Extract…*, *Rename…* and *Delete…*, the pane's
*Extract…* in its three forms and the viewer's *Extract…*, and an empty folder's two buttons;
greyed, with the reason as the item's second line: *More*'s *Move to…*, the row menu's
*Extract…*, *Rename…*, *Move to…* and *Delete…*, and the blank area's *Paste* (no clipboard is
read), *Create folder…*, *Add files…* and *Add a folder…*. The reason is the operation's name
without the archive, then the wait: "Adding 20 files… wait for it to end", "Extracting 13 files…
wait for it to end", "Compacting… wait for it to end", "Reclaiming space… wait for it to end"; an
add that has not counted its files yet is "Adding files… wait for it to end", never a bare verb.
*Open*, *Copy name*, browsing, the selection, the pane and the viewer stay live, since reads
never wait. The keys of the greyed commands do nothing, as a greyed command's key does; a row
does not lift for a drag out, an extract by another gesture; and a self-drop's *Move* is refused
in place. **The drop**: while the archive is busy the list is no drop target (§3), so Windows'
no-drop pointer stands over it and a release drops nothing. While files from outside are held
over the list — from the drag's first hover until it leaves the list, is let go or ends — **the
list says the drop's two answers in colour** (the user's ruling of 2026-11-03, after a real
Explorer drag during an add): the list's card alone, never the pane or the page, takes **a veil**
1 px inside its stroke, over the move duration (at once under reduced motion), steady across the
rows. **Taken**, the archive idle: the accent's wash (`--accent-wash`) at 70 % over the rows and the
dashed accent ring, 2 px, with no words and the copy pointer. **Refused**, the archive busy: the
danger's wash (`--danger-wash`, the error InfoBar's fill) at 80 % and a solid 2 px border in the
danger ink, and **a plate**, a small card of the surface at 96 % with the card's stroke and radius,
holding two lines, the operation's name with the archive in the strong weight, "Adding 20 files to
Photos 2024", over "Drop here when it ends" in the body weight, both in the plain ink: the colours
say refused and the words say why. The plate stands **centred in the list's card**, both ways, and
never moves (the user's ruling of 2026-11-03, which retired the halves it once took to keep clear of
the pointer); Explorer's drag image, a thumbnail the size of a card under the pointer, may cover it,
which the user accepts. The words stand on the plate so
they never meet what is under them — the rows, the header, an empty folder's heading and buttons —
and keep 4.5:1 and more there in both themes (measured at worst 17:1 light and 12.3:1 dark); the
rows still show through either veil, dimmed (a name through the taken veil 2.0:1 light and 2.5:1
dark, through the refused one 1.6:1 and 1.8:1). It is a status. It goes with the drag; a release
over the busy list raises the foot's callout (*Paste*, above); and if the operation ends while the
files are held the list takes the drop again under the hand and the veil turns from refused to
taken. Under a contrast theme the veil is a plain Canvas at its alpha with its border in Highlight
for taken and in CanvasText for refused, and the plate the Canvas, opaque, in CanvasText with a
CanvasText stroke.

**The viewer** (ruled 2026-10-26, phase 4b of direction 7; `Viewer.svelte`, `lib/viewer.ts`) is
a file looked at large inside the window — the long look, where the pane is the quick one —
opened on a file by Enter, a double-click or the row menu's *Open*, never while the archive
drains. It stands over the page's area of the layer, the head, the commands, the banners, the
list and the pane, which are inert behind it; the rail and the foot stay live beside it, and a
dialog it opens stands over it. It is dark in both themes (`--viewer-*`), as a photo viewer is.
Its 40 px bar holds the name (strong, cut with the app's tooltip), "4 of 13", the file's size,
type and date in one caption line, then *Extract…* with "Ctrl+E" after its label in the caption
ink — the extract dialog on the file shown, greyed with the closing reason while the archive
drains, and with the operation's while one runs on it — and a 28 px × titled *Close (Esc)*. Under it the stage, a 32 px round *Previous (←)*
and *Next (→)* at its sides, greyed at the ends. **It shows exactly what the pane can show,
larger** (`previewKind`): a picture at its own size, only ever shrunk to fit and never enlarged; a
video with its controls, no download, no playback rate and no picture-in-picture window; a sound
with its controls under its type's icon; text in the mono at 13/20 on a panel 100 characters
wide, or the stage's width when that is less, whatever the lines' lengths, scrolling inside itself, read under the pane's 64 KB cap, a cut text
ending in "…" over the line "Only the first 64 KB are shown here." (the viewer's own; the pane
shows the "…" alone). A kind the WebView cannot show — a PDF, a HEIC, anything `previewKind`
calls *none* — opens on its type's icon at 96 px and the pane's words, "No preview for PDF
documents", with *Extract…* in the bar as an action of its own and never as the cure: no
renderer is ever put in the window (2026-09-13). A preview the core refused says the code's line
there; a wait shows the pending ring after 300 ms, as the pane's. **"4 of 13" counts the
folder's files the viewer can show**, in the list's order, among the rows loaded; its total does
not change with where the viewer was opened, and a file outside it — a *none* kind opened by
Enter, unless every file of the folder is one — shows no counter. ← and → step through those files and the file it was opened on, so a
PDF opened by Enter can be stepped from and back to; a folder whose files are all *none* kinds
steps through all of them. The steps stop at the ends, as the list's do, and a long folder pages
in once the viewer stands within 3 files of the last file it can step to among the rows loaded. The selection follows it: the
file shown is the row selected. **Its keys**: ← → step, Home and End go to the first and the
last, Esc and Enter close it, Ctrl+E is its *Extract…* — only while the focus is in the viewer or
on the page's body; a button in its bar keeps its own Enter and Space, a player with the focus
its arrows, Home, End and Space, the text panel with the focus its Home and End (its arrows still
step), a dialog over it every key, and the rail and the foot theirs. **Nothing is written**: it
reads what the pane reads, from the same pipeline — the no-store loopback URL (§4) and
`PreviewText` — one read per file shown, a reply for a file stepped past dropped; while it is up
the pane asks for nothing, one body being served at a time, and reads again when it closes; on
closing the URL is dropped and every player's source cleared, so a stream stops at once. **A
preview is never a drag source**, here or in the pane: an `<img>` is draggable by default, and
WebView2 turns a page's drag into a native OLE drag, so a picture dropped on the desktop would be
written there decrypted; every preview's picture and player says `draggable="false"`, and the
viewer and the pane's box cancel any `dragstart` inside them (`lib/dragout.ts` `noDrag`). The
one drag out of Enfold is the rows' own, through `Shell.DragOut` (ruled 2026-10-26). It
closes by itself when the file shown leaves the folder. Closed, it puts the focus on the row it
showed, brought into view the nearest way.

**Move to…** (ruled 2026-10-26, phase 4b of direction 7; `MoveToDialog.svelte`,
`lib/movetree.ts`) moves the selection into a folder chosen in a tree — the keyboard's way to
what a drag does, and past the one level a drag reaches without a spring. Ctrl+Shift+M, the row
menu's *Move to…* and the toolbar's *More* open it on the selection as it stands, never while the
archive drains. It is a dialog titled for what moves — "Move beach.jpg to…", "Move 3 items to…".
**The tree** is the archive's folders, folders only, read a folder at a time as it is first
opened (`Archive.Page(id, dir, "name", 0, 500)`, directories first in name order, the folders
kept): the root is the archive, by its name and its glyph, open; the folders down to the one shown
are opened as the dialog opens, so where the items are now is in view and selected. A folder
that cannot take the move is greyed and says why at its right — the folder the items are in now,
"Already here", and a moved folder and every folder beneath it, "A folder cannot move into
itself" — and can still be selected, so a folder can be made inside it. A folder whose first 500
items are all folders, with more after them — directories coming first, only then can a folder
be missing — says "More than 500 items: some folders are not shown" where its last folders would
be (`movetree.ts` `cut`); a folder of more than 500 items whose first 500 end on a file has every
folder in the tree and shows no note; a refused read says the code's line there, and opening the folder again tries again.
Rows are 28 px, 18 px a level, in a 264 px box that scrolls, so the dialog does not grow as
folders open; the selected row wears the accent wash. Its keys are the tree's, Explorer's: ↑ ↓,
Home and End move the selection; → opens a closed folder or steps into an open one's first
folder; ← closes an open one or steps out to its parent; Enter opens a closed folder that can
open, and on any other row presses *Move*; a character typed is type-ahead, as in the lists. Under
the tree a subtle *Create folder…* turns into a field, "New folder in 2024", with *Create* beside
it — judged as *Create folder*'s is against every name in that folder, files included (§6,
*Forms*), Enter creating and Esc putting the button back with the dialog still up — and the new
folder is selected, so *Move* goes into it, the page's listing read again. Then one caption line:
where the move goes, "To Photos 2024 › 2024", or why it cannot. The foot band holds *Move*, the
accent, greyed with that reason while the folder selected cannot take it and showing the
pending ring while the move runs, and *Cancel*. A refusal — a name already there (`file.exists`),
as a drag's *Move* is refused — is said in that line in the danger ink, the code's own words, and
the dialog stays. A move that lands clears the selection, which went with the items, and reads
the folder shown again; *Cancel* or Esc moves nothing and puts the focus back on the selection's
anchor row. It calls `Archive.Move` with the ids as they stood when it opened, as a drag moves its
flight's.

**Vault** — the rail item and the page title (ruled
2026-10-17: they read *Keystore*, a format word, while every sentence said "vault"; the spec's
"Keys page", in older rulings, is this page, and the spec now calls it the Vault page throughout)
— is everything about the one vault in one column, at most 760 px, its banners (Tampered,
setup, locked) and its InfoBars in the notice slot first in the column (*Notices and their
tiers*, below; ruled 2026-10-26; since 2026-10-28 a refusal of the page's own press brings the
slot into view, *InfoBars*), and no save bar (ruled 2026-10-18, phase 4a of the design
review's direction 10: the vault's name and its lock times stood on Settings under the save bar,
the name shown here read-only). One accent per surface: *Add an unlock method…* while the vault
is unlocked, not Tampered and no backup is owed; *Export backup…* while one is owed; the locked
line's *Unlock* while locked. Three sections, in the order they are read:
- **Unlock methods**, with their count, "4 unlock methods" — the spec's slots and ways in. The
  section's head holds the vault-wide acts, apart from the cards so that none reads as a card's:
  *Add an unlock method…*, *Re-key vault…* (was *Rotate now…*; its dialog, *Re-key the vault?*,
  says every unlock method gets the vault's new key and what earlier copies keep, and offers
  a backup taken afterwards, §13) and *Replace recovery keys…* (§13; greyed with the way as
  its title, the vault locked or Tampered as for the others, "Add a recovery key first." where
  it has none, and "Add a YubiKey or a password first." where its unlock methods are all
  recovery keys; a greyed title names what to do first, never the rule's reason, *On-screen
  words*, rule 8), the three
  wrapping under the title where the column is narrow. The cards are not a selection (they were:
  *Show recovery key…* showed only while a recovery card was selected); each carries its own
  small buttons at its right — *Show recovery key…* on a recovery key's card, *Switch to a
  YubiKey…* on a password's card on a vault with no YubiKey (§13; ruled 2026-11-07), with no
  title while it can be pressed (the command names itself) and greyed with the house's reasons
  first, then "Add a recovery key first." and "Remove the other password first.", in that
  order, *Remove…* on every card (its dialog asks why the method is removed and re-keys the
  vault on its first, pre-selected answer, §13), greyed with the way as its title (the vault
  locked, changes off while Tampered, "Replace the vault from the banner first.", or the
  invariant: "Add another YubiKey or a recovery key first." on a YubiKey's card, "Add another
  recovery key first." on the only recovery key's, "Add another unlock method first." on any
  other; ruled 2026-11-07, worded by the plain-words ruling of 2026-11-29), and *Rename…* before it on a
  YubiKey's card and a recovery key's (never on a password's, whose name is fixed; §13 *Rename…*,
  ruled 2026-11-29) — shown on hover and focus, fading in over 160 ms and out over 220 ms on a
  linear curve, a ruled exception to *Motion*'s "entering eases out" (ruled 2026-11-29: the
  120 ms fade on the entering curve they had since phase 4a read as abrupt, that curve putting
  most of an opacity change in its first frames; nothing under reduced motion, both durations
  being zeroed there), still reachable by Tab, staying while that card's dialog is up,
  and always shown where nothing hovers. Then the rule line, "The vault always keeps 2 unlock
  methods, one without the password." (open, so a mouse user who never hovers reads why a
  *Remove…* is greyed; not on a vault of one unlock method, where it would be false and the
  setup bar says what to add), then the *Password with every YubiKey* row (§13; it read *Entangled
  password*), its label with an 'i' (*On-screen words*) and its line the state alone (§13).
- **This vault**: *Name*, with *Rename…* beside it, a hyperlink button — the only place the name
  is edited — opening *Rename the vault*, a one-field form whose line reads "The name this PC
  gives the vault. The file keeps its own name." and which writes `Settings.DisplayName` (§3).
  The form leaves the form rule by the user's call (ruled 2026-11-02; under the rule its
  *Rename* stayed enabled, and an unchanged name, left or pressed, was marked "This is the
  vault's name already."): *Rename* is greyed until the name, compared trimmed, is changed and
  can be saved, so Enter sends nothing until then; the name the vault has is never said to be
  wrong; and an empty or over-60-character name is said under the field ("This field is
  required.", "Up to 60 characters.") once the field is left or Enter is pressed in it, and from
  then on while the typing keeps it wrong — never as the dialog opens. A refused write is the
  code's line under the dialog's line in the danger ink, and the dialog stays. Then *Last
  changed* and *File*, read only; **the lock times**, *Lock when idle* and *Always lock after*,
  a 220 px select each that applies the moment a value is chosen, one write per choice (§3) —
  the pending ring on the select while it saves and, refused, the code's line under it in the
  danger ink with the old value back — greyed with "Unlock to change" while the vault is locked
  or the times are not adjustable; while it is locked each select holds one disabled
  placeholder, "Unlock to see", never "10 minutes (default)", since the core reads the times
  from the vault and answers 0 while Locked (ruled 2026-10-19); then the replaced and the
  damaged copies' rows when there are any.
- **Backups and copies** (was *Backups*; its head has an 'i', *About backups*, saying what a
  backup is for, *On-screen words*): the backups card's status and consequence (*The
  backups card*, below), then one wrapping row of its five commands — *Export backup…* (the
  accent while a backup is owed), *Inspect a backup…* (was *Check a backup…*), *Test that a
  backup opens…*, *Import archives from a backup…* and *Replace this vault with a copy…* — with
  "Keep backups on a drive apart from this PC." in the caption under it (the import pointer is
  gone: the command is here). *Test that a backup opens…* picks the file first, then locks the
  vault and hands the lock screen its ask (§6, the lock screen); *Replace this vault with a
  copy…* locks and hands it over as the Tampered banner's does; *Import archives from a
  backup…* opens the merge dialog, which stands above every route and closes on a lock. Last,
  the files line and the sixth command: "Archive files:" and one of — "N missing" in the
  attention ink (the `archive.file_missing` notes over the whole registry, hidden records
  included and forgotten ones apart), "all present" (only when a *Find missing files* pass of
  this unlock measured every record), "none missing of the N checked" (when it measured fewer),
  "none could be checked from this PC" (when it measured none), "not checked yet" (no note and
  no pass yet), "not known while the vault is locked" (whenever it is not Unlocked, when the core
  lists no registry) (`lib/vaultfiles.ts` `filesLine`) — then *Find missing files*, a hyperlink
  button with the pending ring, whose result is also the foot's done line (§13).

The vault's name is read the same way wherever it is shown — the rail's head and the compact
padlock, the lock screen, this page, the Archives page's summary, the recovery key's reveal —
the setting first, then the status (§3), and a status that names another file or another name
makes the page read the settings again.

**Settings is this PC only** (ruled 2026-10-18, phase 4a of the design review's direction 10;
it held the lock times and the vault's name under the save bar, beside this PC's own choices,
"These settings are this PC's; the lock times travel with the vault"). One column, at most
760 px, its notice slot first (*Notices and their tiers*, below; ruled 2026-10-26: the Tampered
banner, then the InfoBars in flow), then four sections: **Window** — *When the window closes* as three radios, *Ask each time*,
*Keep running in the tray*, *Quit* (§2.3; it was a select), under the line "In the tray the
vault stays unlocked until it locks. Open archives close with the window."; **Appearance** —
*Theme*, *Follow Windows* · *Light* · *Dark*, which the window's caption takes with the page, at
once, and under *Follow Windows* at each flip of Windows' own mode (§2.4); **Compression** —
*Dictionary for small files* (the section is named for it while the recovery record's row is
hidden, its setting still stored, until volume exports ship and it returns as *Repair data*;
ruled 2026-10-17, it was *Exports*);
**About** — the version and the data folder, a path under its label. Every control stands in a
220 px column and every description is at most 52 characters wide; the *Look* row is gone until
a second look exists. **Every choice applies the moment it is made**, as Windows applies one
(§3, one ordered write): the pending ring on a select while it saves (the close action's radios
have none) and, refused, the
code's line under the control in the danger ink with the old value back; no save bar, and no
InfoBar on success, a choice that applied being its own confirmation (2026-09-07's rule for a
saved setting, kept). The foot reads "These settings are this PC's." The page opens from the
lock screen's gear too, needing no vault.

First run (*Create a
vault…*, or *Restore from a vault or backup…*, the import of a vault or a backup (ruled
2026-10-17); a file that is only a backup leads into *Finish setting up*, and so
does a vault left half set up; a vault whose file is present and refused offers *Try again*,
the import and *Rebuild the vault…* — the create dialog in its rebuild form). Dialogs: new archive (path, name,
compression), enrollment, the recovery key's (below), remove slot, rotate, progress, extract
destination and policy, collisions, errors, import.

**The lists' keys** (ruled 2026-10-18, phase 3 of the design review's direction 7, Explorer's
habits; one pure keymap, `lib/listkeys.ts`, from a key and where it was pressed to what it
means, so vitest covers the whole table). **Arrows move the selection**, Explorer's way — this
reverses 2026-09-10's "Space selects, arrows move the focus", a checkbox list's habit that left
the preview behind every arrow. Both lists:
- ArrowUp and ArrowDown, Home, End, PgUp and PgDn make the row arrived at the one selected row
  and the anchor; the focus moves with it, the row is brought into view clear of the sticky
  header, and the pane follows. PgUp and PgDn move by the rows that fit under the header, less
  one, so the row left stays in view (at least one); End reaches the last row loaded. A step
  starts from the focused row; with the focus on the page's body, from the anchor in the file
  list and from the pane's row in the Archives list; with neither, every step lands on the first
  row but End, which lands on the last.
- Type-ahead: characters typed within 700 ms of each other build a prefix, case-folded, which
  selects the first name starting with it. One character, or the same one typed again and again,
  steps through the names starting with it from the focused row on, wrapping; a longer prefix
  searches from the focused row itself, so the row found stays found as the name is typed on.
  While a name is being typed, Space belongs to it; a character typed with AltGr (Ctrl+Alt on
  Windows) counts as one.
- Shift+F10 and the Menu key (Shift allowed with it, Ctrl and Alt not; `opensMenu`, the intent
  *menu*) open the focused row's menu — the one a right-click opens — selecting the row first as
  a right-click does, and with no row to act on the blank area's menu at the list's top left,
  under its header (ruled 2026-10-26, phase 4b of direction 7; §6, *Menus*). The `..` row has no
  menu. In a text field the same keys open the field's own menu.
- Ctrl+L is *Lock now* on every page while unlocked (*The foot*, below).
The file list:
- Selection: Shift with an arrow, Home, End, PgUp or PgDn extends from the anchor by the click's
  Shift rule; Ctrl with them moves the focus alone; Space selects the focused row alone, as a
  click does; Ctrl+Space toggles it; Ctrl+A selects the folder (above); Esc clears the selection.
- The `..` row takes the arrows like a row and is never selected: ArrowUp or PgUp from the first
  row reaches it and leaves nothing selected; Home and End go to the first and last rows that can
  be selected; Enter or Space on it goes up.
- Opening: Enter on a folder opens it, and a second Enter or double-click while a folder is still
  opening is ignored. Enter on a file — and a double-click, and the row menu's *Open* — selects it
  and opens the viewer on it (*The viewer*, above; ruled 2026-10-26, phase 4b of direction 7,
  replacing "selects it and does nothing more until the viewer"), and while the archive drains it
  selects it and does nothing more; it is never *Extract*, which is always a named command (ruled
  2026-10-17). Space keeps selecting, as Explorer's does. Going up —
  Backspace, Alt+Up or `..`, by key or by mouse — focuses the folder just left once its row is
  on screen, and selects it unless something else has been selected by then (in a long parent the row
  may arrive a page later, and a choice made meanwhile is not taken away).
- Commands: Backspace or Alt+Up goes to the parent; Alt+Left goes back to the Archives list,
  the archive staying open as it does for the rail (§2.3, ruled 2026-10-18); Ctrl+E opens
  *Extract…* (on the selection, or on *Everything* when nothing is selected, §3); Del opens
  *Delete…* for the selection; F2 opens *Rename…* for one selected row; Ctrl+Shift+M opens *Move
  to…* for the selection, and does nothing with none (ruled 2026-10-26); Ctrl+Shift+N opens
  *Create folder…*; Ctrl+V pastes the files the clipboard names into the folder shown (*Paste*,
  above; ruled 2026-10-26), Ctrl alone — Ctrl+Shift+V and Alt+V do nothing, and a plain v stays
  type-ahead; F5 reads the archive again; Alt+P shows or hides the preview pane, as in
  Explorer (plain Alt, not AltGr; *View › Preview pane*, ruled 2026-10-18). Alt+Enter does
  nothing here: there is no *Properties*, the pane being the facts (ruled 2026-10-26; it waited
  for phase 4).
- While the viewer is up the page behind takes no key, as under a dialog, and the viewer's keys
  are its own (*The viewer*, above); Ctrl+L still locks.
The Archives list is single-select (ruled 2026-10-18, direction 6, its checkboxes gone): Shift
or Ctrl with the arrows, Ctrl+Space and Ctrl+A do nothing there. Enter opens the
row; Ctrl+N opens *New archive…*; Ctrl+O opens *Open file…* from anywhere on the page, the Filter
included (2026-10-14, a named exception to "a field keeps its keys"); Del opens *Delete archive…*
for the selected row, greyed by the command bar's rule; F2 opens the pane's *Name and
description* behind its pencil and puts the focus in the Name field with the name selected,
raising the narrow panel first when it is down; Ctrl+F focuses the
Filter; Alt+Enter opens *Details…* for the selected row; F5 reads the list again; Esc
collapses the panel when it is up (ruled 2026-09-11) and is otherwise left alone, so the Filter's
own Esc still clears it. On either list an error InfoBar takes Esc first while one stands and the
focus is not in a field (*InfoBars*, below).
**Where a key acts**: a list's own keys — the moves, select, toggle, select-all, open and
type-ahead — act while the focus is in the list or on the page's body; a page's commands act
from anywhere in the window but a text field, which keeps its own keys, Esc and the Archives
page's Ctrl+O excepted — the rail and the foot included, since the page reads its keys on the
window. A control of its own inside the list's region — a column's sort button, the file
list's tick-all box, the empty vault's *New archive…*, *Open file…* and *Import archives from a
backup…*, the empty folder's *Add files…* and *Add a folder…*, the Forgotten view's *Restore* and
*Delete archive…*, the Missing chip — keeps its own Enter and Space, so the headers sort and the boxes tick from the
keyboard; a row's own tick box (outside the Tab order, reached by a click) is part of its row,
so Space there selects as on the row. While a dialog or the viewer is up, or from an open menu or
popover, no list key acts. The focus ring is `:focus-visible`'s (*The focus ring on a selectable row*,
Motion). **A command whose key exists says it in its title** as "Label (Key)" (`strings.ts`
`keyHint`, `keyTitles`): *Extract… (Ctrl+E)*, *Delete… (Del)*, *Rename… (F2)*, *New archive…
(Ctrl+N)*, *Open file… (Ctrl+O)*, *Delete archive… (Del)*, *Details… (Alt+Enter)*,
*Filter (Ctrl+F)*, *Lock now (Ctrl+L)* and the pane's pencil, *Edit name and description (F2)*;
a greyed command keeps its reason as its title instead. A menu item says its key at its right
instead, in the same words without the parentheses (§6, *Menus*): *Paste* Ctrl+V, *Create folder…*
Ctrl+Shift+N, *Preview pane* Alt+P, *Move to…* Ctrl+Shift+M, the Archives page's *Delete
archive…* Del, and every row menu's keys.

**The foot: the window's status bar** (ruled 2026-10-18, phase 3 of the design review's
direction 4, "status gets a home and an ending"). The layer's foot (`LayerFoot`; Motion, *Pages*)
is 34 px and always there, and it is where status lives, so an operation never moves the list:
the 42 px operation strip that stood above the list, and pushed it down as an operation began,
is retired. 2026-09-11's rule for the drag out's strip, "a button that vanishes reflows the
strip; a greyed one keeps its shape", is kept by a slot that never reflows at all.
- **The left slot** says the page's note at rest; the running operation while one runs on the
  archive whose page is up; then how it ended, the done line; then the note again — one at a time, by the house crossfade: the old
  line leaves over 100 ms fast first and the new one comes in over 140 ms a gap (60 ms) later, so
  two lines are never drawn over each other (ruled 2026-10-26; they crossed at once, and a drag's
  line and the note under it were caught both half drawn). A done line holds its time even while another operation still runs, and the slot's
  *Cancel* and *+N* wait behind it; a flyout already open keeps the running operations' *Cancel*
  meanwhile.
- **The running line**: the operation's name with its count and its archive (`lib/ops.ts`
  `opLabel`) — *Adding 3 files to Photos 2024*, *Adding 1 file to …*, *Refreshing the
  fingerprint of Photos 2024* (*Verifying …* until 2026-10-18, §2.3), *Reclaiming space in
  Photos 2024*, *Re-keying Photos 2024* (ruled 2026-10-17: the button's verb), *Compacting
  Family videos*, *Extracting 13 files from Photos 2024* (ruled 2026-10-14: the verb alone did
  not say whose it was). It shows only while the page up is the busy archive's own — the route
  an archive's page, and that archive the one it holds (ruled 2026-11-03, the user's; it showed
  every running operation on whichever page was up): on the Archives page, *Vault*, *Settings*
  and another archive's page the foot draws no running line for it, the archive's row in the
  rail wearing the spinner in its ×'s place (*Rail*, below) and *Archives* its mark (`lib/foot.ts`
  `latestOp`, `pageOps`); the foot still follows every operation's bytes and its *Cancelling…*,
  so the line comes back as it was. Then a 160 × 3 px progress line, the accent filling
  `--fill-2` by bytes, a moving 40 px segment while the total is not known and a still pale line
  under reduced motion; then "9.4 MB of 28 MB · about 2 min left" or "· less than a minute
  left". The rate is the bytes the last 5 s moved over those 5 s; it is said only after 3 s and
  only while more than 10 s remain, and the minutes round up, so "about 2 min" is never a
  promise kept late. Then a 24 px subtle *Cancel* where a cancel means something (§2.3, *What a
  cancel means*), which reads *Cancelling…*, greyed, from the press until the operation ends
  (ruled 2026-10-14) — a refusal (`op.committing`) gives it back, with its error InfoBar. A compaction
  and a re-key show no *Cancel*. When the foot is narrow the extras give way so the name stays
  whole: first the time left, then the line's length (160 px down to 64), and only then does the
  name take an ellipsis (measured whole at a 1024 px window).
- **The drag out** in the foot keeps its three phases (§3): the hover, *Dragging 4 items from
  Photos 2024*, the label alone; the staging, *Extracting 4 items*, with the line by bytes and *Cancel*; Explorer's
  wait, the line full and *Cancel* greyed in place, until `DoDragDrop` returns.
- **Two or more running** on the archive whose page is up: the latest begun of them shows, with
  a subtle *+1* (*+N*) after it, counting only that archive's (ruled 2026-11-03), which
  opens the operations' flyout — a 360 px popover over the foot at its left, the menu's surface,
  stroke and shadow — one 40 px row per operation, ruled off from the next: its name, under it
  the bytes and its own time left, under both its line across the text's width, and at the right
  its *Cancel*, or *Runs to the end* for a compaction or a re-key. Esc, a press outside, or fewer
  than two running closes it.
- **The done line**: how an operation ended, said in the foot on whichever page is up — an
  accent check (it went as asked) or the info circle in the second ink (a stop, or an ending that
  left something out), one sentence with no closing full stop, as a status bar says it, and at
  most one hyperlink button: *Show in Explorer* (`Shell.Reveal`) or *Details*. It holds 6 s, or
  until the next press in a page's body; an ending that arrives while another is up waits its
  turn and is said when that one's time is up or a press moves past it, at most 3 waiting (past
  that the oldest waiting goes unsaid); a new operation's start clears the line and everything
  waiting, so the press that started it is answered by it, never by an old ending. An operation
  the core starts itself — the reclaim a commit's ending can set off at once — does not clear the
  line or the queue (`lib/foot.ts` `clearsDone`); it shows once their turn is over. The
  sentences are `lib/foot.ts` `doneLine` and `strings.ts` `doneCopy`: "Extracted 15 files to
  D:\Archives\Photos 2024" [*Show in Explorer*]; "Extracted 12 of 15 files to …" [*Details*] when
  some were left out; "Added 2 files to Photos 2024", "Added 2 of 4 files to Photos 2024"
  [*Details*], "Added 1 folder to …" when only folders were made (folders made along the way are
  never counted as files), "Replaced 1 file in …"; "Compacted Photos 2024: 2.9 GB given back"
  (§2.3); "Reclaimed 2.9 GB in Photos 2024", said for the core's own run only when something came
  back, and for the user's *Reclaim space* always — "Reclaimed no space in Photos 2024: the files
  that remain cannot move lower" when nothing did; "Fingerprint refreshed for
  Photos 2024"; "Re-keyed Photos 2024"; "4 items left Enfold as ordinary files" for a drag out
  that moved or copied. A user's stop, neutral: "Stopped. 6 of 15 files were written to …"
  [*Show in Explorer*] or "Stopped. Nothing was written"; "Stopped. 6 of 20 files were added to
  Photos 2024" for an add whose checkpoints committed some, the first number the files added or
  replaced and the second the files the add set out to write (`Items`, its plan's adds and
  replaces; a skip is in neither and stays in [*Details*], shown when one of the committed was
  skipped or failed; §2.3), "Stopped. Nothing was added to Photos 2024" for one that committed
  no file;
  "Stopped. Nothing was replaced in …"; "Stopped. The fingerprint of Photos 2024 was not
  refreshed"; "Stopped reclaiming space in Photos 2024 · 1.1 GB given back", since every commit
  the run made stands (the bare "Stopped reclaiming space in Photos 2024" when none gave anything
  back); "Stopped. Photos 2024
  is as it was" for a compaction or a re-key the core stopped. This retires 2026-10-14's neutral
  "Adding 3 files: Stopped." toast; a reclaim's figure moves from its toast to the line; another
  archive's trouble, a toast until now, is the line with *Details*. A failure is an error
  InfoBar and gets no line (*InfoBars*, below; ruled 2026-10-26). An extract under *Ask* that wrote nothing and
  comes back with a question — a conflict, a refused name or path — says nothing, the question
  being its news; one that wrote some says "Extracted 9 of 13 files to …" [*Show in Explorer*]
  under its question, and each re-issue its answer makes has a line of its own. Endings of the
  page's own also take the line: *Find missing files* (§13); a backup export, "Backup saved to
  E:\backup-2026-10-18.eks" [*Show in Explorer*], said once the export's dialog is closed on its
  Done; and, since 2026-10-27, the same line for an act that took a backup after its change —
  *Re-key vault…*, *Remove…*, the password's *Change…* and *Turn on…*, *Replace recovery keys…*
  — once its dialog is closed on a Done that wrote it, by its *Close* or by the button of its
  next step (a backup taken before a re-key, as until then, said none). The line carries no
  other command: the next step an act's end offers, such as *Replace recovery keys…*, stands in
  that end, beside its reason (§13).
- **The results dialog** (`ResultsDialog`; §3, `FileOutcome`) says what a batch left out. It
  stands above every route: it opens at once on the archive's page where the batch ran when
  something in it failed, and from the done line's *Details* on any page. A batch whose only
  leftovers are skips does not open it by itself (ruled 2026-11-03, the user's finding: after
  *Skip* in an add's conflict question it opened at once to say the file was skipped, a second
  prompt for the choice just made). A skip is the user's own answer (the conflict question's
  *Skip*, a *Skip* policy); or the add's own skip of a name that came to stand in the folder
  after the page asked `CheckNames`, which sees only what is committed (a second drop of a file
  still being added, whose add waits for the first and then finds it there; an earlier item of
  the same drop whose name folds onto it); or an extract's folder already in the destination,
  used as it stands. None of them is a write that went wrong, which is what the dialog opening
  at once is for: the done line still counts the skip, "Added 2 of 3 files to Photos 2024"
  [*Details*] — or, when the skip is a folder's and every file was written (a folder offered
  where a file of its name stands, answered *Skip*), says what was added or that nothing was,
  "Nothing was added to Photos 2024" [*Details*], never a count of nothing — and its *Details*
  opens the dialog with the skipped rows and their reason, while a batch with a failure opens it
  at once with every row, the skips among them (`lib/results.ts` `opensAtOnce`; the done line's
  *Details* is still `hasTrouble`'s, a failure or a skip).
  Its title is the outcome, counted — "2 files were not
  added", "1 file was skipped", "2 files were not added and 1 was skipped", the verb the kind's
  (added, replaced, extracted), *folders* when every row is a folder and *items* when they mix —
  with the summary line under it as a caption ("2 files added · 1 folder created · 1 skipped").
  Each row reads the name strong, then a colon and the code's copy ("thumbs.db: …"), a folder as
  "Trips (folder)", an unknown code's fallback with the code in mono, and *Show in Explorer*
  where the item is a file on disk this machine can open — an add's or a replace's source, or an
  extract's skipped file, which is the one already in the destination; never an archive path. The
  first 12 rows and a count of the rest. *Copy details* and *Close* are equal standard buttons,
  nothing here being the suggested act; *Copy details* writes the title, the summary and every row
  through the runtime's clipboard (`Clipboard.SetText`) and raises "Details
  copied", a success InfoBar, in the dialog (*InfoBars*, below). It closes on the backdrop as well, its one act being *Close* (ruled 2026-10-18: it was
  *What happened*, the count first, rows as "name — reason", with *Close* the accent).
- **The rail's mark**: while anything runs, the rail's *Archives* item wears **the rail's
  spinner** at its right edge, centred 14 px in, on the line of the busy rows' spinners, and in its 36 px row, seen from every page — a
  48 GB extract started before going to the Vault page stays in sight. The spinner is a plain
  turning ring (ruled 2026-11-04, the user's: the ring filled to a percentage read as a broken
  circle, a C with uneven ends whose stroke track all but vanished on the rail's ground; a
  spinner, no progress, turning slowly): 14 px across, the whole circle drawn in a pale tint
  of the accent (a quarter of it) under an arc of the accent 2 px wide with round ends,
  about a quarter of the circle, turning at a steady pace once every 1.4 s (`--loop-spin`), its
  length never changing (Motion, *Rail*). It says that work runs, not how far — the foot's line on the
  archive's page says that — so there is no percentage, and the 8 px dot it wore for several
  operations or an unknown total is gone with it: one spinner while anything runs (`lib/foot.ts`
  `railMark`). On the compact rail (Motion, *Rail*) it
  sits just off the Archives icon's top-right corner, clear of the glyph, 10 px across and
  1.5 px wide (ruled 2026-10-18; a 14 px mark over the glyph's lid read as a clipped icon). The
  busy archive's own row on the expanded rail wears the same spinner in its ×'s place (*Rail*;
  ruled 2026-11-03).
- **The pending ring**: a wait the user started marks the control that started it only once it
  has lasted 300 ms, so a quick answer never flashes anything (`lib/pending.ts`, one primitive):
  the 14 px ring — 2 px of the accent on its pale line, one turn a second, still under reduced
  motion, in the ink of a filled button over one — standing where the button's icon was, and
  `aria-busy`. The label changes only where the verb adds something, and only to the one verb set
  (`strings.ts` `pendingCopy`): *Opening…* (the Archives page's *Open*), *Checking…*
  (*Find missing files*), *Deleting…* (*Delete archive*'s primary), *Merging…* (the import's
  merge, which read *Working…*) and *Saving…* (the save bar's *Save changes*, greyed from the
  press). A control whose label changes is as wide as the wider of its two labels from the
  start, so nothing beside it moves. *Forget archive*'s primary and *New archive*'s *Create
  archive…* keep their labels and show the ring alone. *Open* from the list — a double-click or
  Enter on a row — puts the ring among the row's chips and ignores repeats while one is in
  flight. The preview pane's wait is the same ring under the same 300 ms (above).
- **The right slot** is the lock state, as Motion's *Pages* says, with two additions. In the
  last 60 s of the idle deadline only — when it is the nearer one, the count in the attention
  ink — a subtle *Stay unlocked* stands before *Lock now* and sends `Vault.Activity()` at once,
  which moves the idle deadline and nothing else; the absolute cap's last minute offers nothing,
  since nothing extends it, and the too-slow refusal (`op.too_slow_for_session`) says the way
  out: "This would not finish before the session ends. Lock and unlock to start a fresh
  session, then try again." (it said "Extend the session first", which nothing can). And while
  unlocked, the **standing notices** — the status's warnings, the Tampered ones left out, since
  their banner is the page's own — gather behind a subtle *1 notice* / *2 notices* button with a
  6 px attention dot, before the lock chip; it opens the same popover at the foot's right, one row
  per warning ranked by tier (*Notices and their tiers*, below), each with its tier's icon in its
  tier's colour and its words. An InfoBar still marks the moment one arrives
  (`vault.warning`; ruled 2026-10-13, an InfoBar since 2026-10-26 — *InfoBars*, below), and the
  lock screen keeps its list. One popover at a time. Ctrl+L presses
  *Lock now* on every page while unlocked: the key is read by the foot, the one place on every
  page, through the lists' keymap (`lib/listkeys.ts` `locksNow`), so a text field, a dialog, a
  menu or a popover keeps it, and the button is titled *Lock now (Ctrl+L)*.

**The import dialog** (lock screen and first run; titled *Replace this vault with a copy* on the
lock screen and *Restore from a vault or backup* at first run, after the commands that open it —
ruled 2026-10-17) picks the file, shows what it is — vault or
backup, its date, its ways in by kind (the fact reads *Unlock methods*), whether it claims to be this vault and newer — and says
what will happen before the button is pressed: a vault is copied in and must unlock with one of
its own ways in (chosen here: "prove it with"); a backup is copied in and opened with its recovery
key, then takes the first way in chosen on the same cards as the create dialog's (below; headed
*How you will unlock it*, with no line of its own for the recovery key (the plain-words ruling,
2026-11-29, cut it; it was a card, then a caption, ruled 2026-10-17), since a backup keeps its own
and no new one is made, and its line under the cards naming the backup's recovery key first) — the password, standalone or with every YubiKey, chosen afresh
(FORMAT R28) and typed there, answering the Choose prompt the ceremony asks after the recovery
key (ruled 2026-10-17); with a vault kept
here, one attention bar says what the replacement costs (the plain-words ruling, 2026-11-29):
for a backup, "Archives added since <date> are not in this backup; they stay in <name>, kept in
Enfold's folder." ("left where it is" for a vault kept elsewhere or a file used where it is), and
for a backup of another vault (`FileInfo.vaultMatches` false, the fact reading *This vault: No*)
"None of <name>'s archives are in this backup; they stay in <name>, kept in Enfold's folder."
(the same "left where it is"),
for a full vault "<name> is kept in Enfold's folder; archives only it holds open only with it."
("<name> stays where it is; …" when it is left where it is), and, only for a file that predates
a re-key (`FileInfo.rekeyed`), "It predates a re-key: recovery keys removed since may still open
it." after it ("unlock methods" for a full vault). Under the bar the consent tick, "Replace this
vault (<name>)", and under the tick, while the vault being replaced still owes a retirement
(`RetireOwed`, §2.1), its hint: "<name> may still open with what its last change removed:
delete it once this vault opens." ("may": a retirement is also owed after a change that
removed nothing and for a remnant alone, which the page cannot tell apart from a removal's) —
the consequence and its way out stand open, never behind an 'i'
(*On-screen words*, rule 2; ruled 2026-10-27, worded 2026-11-29) — and the button stays disabled
until it is ticked. The fact *This vault* reads "Yes, older than this one" (or newer, or as old).
"Use the file where it is" is an advanced link for a vault, with the warning that removable
media and network shares are outside Enfold's protection; choosing it turns the tick into
"Switch to this file (<name>)". With archives open, both dialogs
say so and their buttons stay disabled. The import dialog is 520 px wide, and its body reads in
this order (since 2026-10-28): the file, its facts and the name; what the file does to this
vault, with the line for a copy that predates a re-key; the confirmation and its tick, or the
bar that archives are open; then a backup's cards, or a vault's "Prove it with" and its advanced
link. A backup's dialog still scrolls in a 1086 × 694 window (821 px of content in a 654 px box
for a backup made before a re-key; it was 861), but the bar and the tick that *Replace vault*
waits for stand in view with the box, where before they stood after the cards, below the fold;
and a press that the cards refuse brings them and their marks into view (`FirstWayIn`'s
`reveal`: smoothly, at once under reduced motion). The create dialog shows where the vault will
live on one caption line 4 px under the name — *Kept in*, the path in mono, then the button
(ruled 2026-10-17) — and offers *Keep it elsewhere…* (once a place is chosen, *Use
the usual place*) as a hyperlink button in the line's caption, not a field. The line never wraps
(ruled 2026-10-17: the full path pushed the button to a row of its own): the path is cut in the
middle to what the row holds beside the button — the drive and the file name kept whole, the
folders nearest each put back as they fit, "…" for the rest (`lib/paths.ts` `middlePath`) — and
the full path is its title; in its rebuild
form (§2.1) the place is pinned to the damaged file's — no button — and the tick "keep a copy of
the damaged file and start a new vault" is the one consent (cleared each time the dialog opens);
over a file that is simply absent it shows no replacement bar and no tick, since nothing is
retired; over some other file already at a chosen place it names the dated copy that keeps it.
A create ends in the vault with the recovery key's dialog over it, and the lock screen at rest
draws no line for it at any later lock, the first included (ruled 2026-12-10, from the owner's
window: "Created, but it did not open on its own. …" stood at the first lock after a creation
that had opened, since the creation's last events came after the status that said Unlocked; no
outcome is kept while the vault is unlocked now, §2.1). Only a creation that ended with the vault
never opened — a lock that landed before the vault opened, or its opening failing (keys.go
`CreateVault` and `enterCreated`) — leaves the lock screen at rest saying "Vault created. Unlock
it with the unlock method you chose." (ruled 2026-12-10; it read "Created, but it did not open
on its own. Unlock it with the unlock method you chose.", ruled 2026-10-17, *unlock method*
being the screen's word for a way in), and a reopen after the install that failed says its own
"Created, but the file could not be opened afterwards. Try again." on the first-run card; a
ceremony that fails without parking is shown on the first-run card as well. The
first-run
screen says to have the recovery key ready before importing a backup, because a backup opens
with nothing else; when a configured vault could not be opened it names the file and offers
"try again" and import before "create" (the file is absent) or "rebuild" (the file is present
and refused: the dialog is titled *Rebuild the vault*, says the file is kept beside the new
vault as a dated damaged copy and that the archives it held the keys to open only with it, and
its tick reads "keep a copy of the damaged file and start a new vault"); when a replaced copy
exists and no vault is kept, it names the copy and offers to restore it (*Restore it…*). With a
vault kept here the lock screen offers *Replace this vault with a copy…* and *Test that a backup
opens…* (ruled 2026-10-17; they were *Import a backup or a copy of this vault…* and *Check that a
backup opens…*), behind its *Backups and copies…* menu (ruled 2026-10-17), never a second vault.
A vault with only its recovery keys shows *Finish setting up…* (accent) and *Unlock with
recovery key*; while the vault's password is on, the first is greyed and the accent and the
focus pass to the second (*At rest*, above). Precedence on the lock screen: Busy, then Broken,
then setup needed, then the ways in; Tampered is a banner over any (the danger notice, *Notices
and their tiers*, below).

**The backups card** (ruled 2026-10-18, direction 9 of the design review; it was a line on what
a backup is, the buttons, and a *Last backup* fact — "<date>; recorded here, not proof the file is
still there" or "None recorded here" — which dated a backup and said nothing of what it holds) is
a receipt: the status, then under a date its caveat, then the consequence, then the buttons of
*Backups and copies* (the Vault page, above; the import pointer that followed them went
2026-10-18, its command now among them). The status compares the last backup with what the vault holds now, by
`Vault.BackupStatus` (§3) — archives created since and archives re-keyed since, never the vault's
last change — and `lib/backup.ts` chooses one of four, <since> being `sinceText`'s relative date,
since recency is the point:
- *never* — no backup recorded, archives in the vault: the attention bar with the backup icon,
  "**No backup is recorded here.** All <n> archives are only in this vault file." ("Your 1
  archive is only in this vault file." for one);
- *behind* — a backup that lacks archives, or one the vault has left behind: the same bar,
  "**Backed up <since>.** <n> archives created since are not in it.", or "<k> archives re-keyed
  since are not in it.", or "<n> archives created since and <k> re-keyed since are not in it.",
  the verb singular for one, or, when the vault was re-keyed after the backup (`VaultRekeyed`,
  §3), "**Backed up <since>.** It was made before the vault was re-keyed.", or, when none of its
  recovery keys is still the vault's (`KeysReplaced`), "**Backed up <since>.** It opens only
  with recovery keys this vault no longer has.", which wins over the re-key's; either stands for
  the counts;
- *current*: a plain line, no box, the check in the accent's ink before "Backed up <since>. It
  holds every archive key.";
- *none* — no archives and no backup: no status.
Under a dated status, and only there, since it is about a recorded backup, stands the caption
"Recorded here, not proof the file is still there." The consequence follows in the body: "Your
archives open only with this vault file or a backup of it. The recovery key opens either one; it
cannot replace them." *Export backup…* is the accent while the status is a counted *never* or
*behind* and standard otherwise; *Inspect a backup…* is standard. The counts are believed only
from a read made while Unlocked and not Tampered: while Locked or Tampered, and from a change of
state until the new state's read lands (the store drops its read on every change of state), the
status is the plain line with the quiet backup icon and no check — "Backed up <since>." or "No
backup is recorded here." — claiming nothing about what a backup holds, and the export is not
suggested. The status is read at boot, on unlock, after an export, at the Done of every act that
may take a backup or re-key the vault — a removal, the password's change, turning it on or off,
a re-key, a replacement — and on `archives.changed`. Like `lastExportAt`, it words and suggests
and gates nothing.

**The recovery key's dialog** — after a create, after enrolling a recovery key, and after *Show
recovery key…* on the Vault page — is 520 px wide (ruled 2026-10-18, between the default 460 and
the wide 640: the eight groups at the sub size and the readback's two fields want the room) and
titled "Your recovery key" at its first showing and "Recovery key" when shown again, with the
key's ID once beside the title as the heading's label, in mono at the section size and the
second ink (ruled 2026-10-18; it stood on a line of its own above the digits) — the groups'
checksum catches a mistyped group, the ID the wrong sheet (FORMAT §18.4). Its lead is the two
risks, one paragraph each (ruled 2026-10-18, worded by the plain-words ruling of 2026-11-29):
"This key opens the vault file or a backup by itself. Keep it from others." and "Without the
vault file or a backup, this key opens nothing. Keep those too." Then the eight groups; under them, on one row at their own width,
*Print…* and *Save as a text file…* — the two ways that leave the machine, beside the digits they
act on — and *Check what I wrote*, a small subtle button that opens the readback (ruled
2026-10-18, the user's, after seeing the build: the band had held all three ways, equal and
wide); then the text file's caution as a caption beside *Save as a text file…*, before the
folder is chosen, "Keep a text file off this PC and out of synced folders."; then how to show it
again, with its condition, "Show recovery key… shows it again, after a YubiKey or a password."
("…once a YubiKey or a password is added." on a vault of recovery keys alone; the plain-words
ruling, 2026-11-29, which cut the digits' caption: the groups count themselves). It offers three ways out (§3 Keys), and *Print…* is
the suggested one — a sheet on paper, away from this PC: before any is taken *Print…* wears the
accent and the document icon in the row, and the band holds one button, *I have written it
down*, standard.
*Save as a text file…* opens the native Save dialog at once (ruled 2026-10-18; a dialog of its
own, *Where to keep it*, came first, its caution now the caption above), and the core still
refuses Enfold's folder and the vault's (`vault.recovery_place`). None asks a second time (ruled
2026-09-09): after a save the core acknowledged, a print, or *I have written it down*, the band's
one button is *Done* (accent; one click closes) and the row's two are standard, each worded
*Print again…* or *Save again…* only once that way was actually taken (`lib/reveal.ts` `ways`,
`band`). **No bars on this screen** (ruled 2026-12-10, in the real window, the owner's own idea:
the two green bars arrived with no transition and the three pushed one another; they read
"Saved to <path>.", "Sent to print as “<title>”." and "Written down.", accent bars with their
check in the body since 2026-10-18). The band's one button carries the confirmation: when a way is
taken — *I have written it down* pressed, a save completed, *Print…* pressed and its dialog gone —
its label fades out (*leave*), a tick in a circle fades in at its centre in the accent's ink
(*fast*), stands for the one deliberate pause (*settle*), and goes (*fast*) as *Done*, the accent
button, arrives a *gap* later (*fast*): 760 ms in all (`lib/reveal.ts` `BAND_STEPS`). While it plays
the button takes no press, and the second click of a double click never counts at any stage
(`bandTakes`, the click's count; review 2026-12-10: under reduced motion no play stands between
the two clicks), so a double click on *I have written it down* never closes the dialog; its
width and height never change, its three faces standing in one cell; the focus stays on it, and
Enter presses *Done* once it stands; its name is the label's until *Done* arrives, then "Done", so
Narrator hears the change once and never the play. A way taken when *Done* already stands plays
nothing. Under reduced motion the label changes at once; under forced colours the tick is the
system's ink. The one fact a bar carried that the user needs, where the file went, is said after a
save by the quiet line under the ways, in the caution's place, cross-fading with it: "Saved to
<path>. Keep it off this PC and out of synced folders." — the path cut in the middle past 60
characters as the house cuts a path (`lib/paths.ts` `middlePath`: its drive and its file kept), the
whole path its title, so the line keeps to two lines at the dialog's measure (one line more than
the caution's whenever the path does not fit beside the words; measured 2026-12-10, 16 px then 32
px). A print gets no line, its own dialog having just stood in front of the user, and *I have
written it down* none. **Nothing else lands on this screen**: an InfoBar raised while it is up —
the factory management key's warning arrives exactly then, at the end of a new vault — is held,
shown nowhere and its time not running, and shown on the page once the screen closes, in the order
it came (*InfoBars*, below; `lib/infobar.ts` `holds`, `release`; `Dialog` `holdNotices`, the one
dialog that says so); an error of the screen's own acts, a save that failed, still shows in the
dialog over its foot band. The saved file and the print's
suggested name are both `Enfold Keystore Recovery Key <ID>.txt` — BitLocker's own shape,
"BitLocker Recovery Key <id>", with the key's ID (FORMAT §18.4) and never the vault's name, which
says nothing about which sheet this is; the same string heads the text file and the sheet, and
the page sets `document.title` to it for the print, which is what Print to PDF offers as the file
name. **The readback** (ruled 2026-10-18) is optional and never a gate: *Check what I wrote*
shows two of the groups, "Group N" and "Group M", distinct and drawn at random once per dialog,
each a field of six digits (whatever else is typed or pasted is dropped); nothing is marked
before six digits, a match gets the accent tick and a mismatch the danger underline with "Compare
it with what you wrote."; the caption "Only a check: nothing here is required." stands under the
two fields. It
compares in the page's memory only — the digits never ride a bound call — its fields are cleared
with the dialog, and nothing in the band waits on it, so 2026-09-09's "nothing asked twice"
holds. When the fetch of the one-time URL fails (a window recreated after the one fetch), the
dialog says the key could not be shown here and can be shown again from the Vault page, with
*Done* as the one way out. It is not dismissed by Escape or the backdrop, and it closes when a
lock trigger locks the vault it was shown on.

**In a replacement** (*Replace recovery keys…*, §13; ruled 2026-10-27) the same dialog shows
each new recovery key before it is the vault's, in keep mode: titled "New recovery key 1 of 2"
("Your new recovery key" for one), the new recovery key's ID beside the title; first the caption
"Replaces <label> · <old ID>.", in the second ink, so the new sheet goes where the old one is;
its lead "Once you confirm, it opens this vault by itself. Keep it from others." alone (that it
opens nothing without the vault file was said at the first key the user was shown, and is not
said again at each new one; the plain-words ruling, 2026-11-29), and no caption under the
digits; the three ways, the quiet line under them, the readback and the held bars as above. Its band holds *I have written it down* and *Cancel* until a way is taken; each way
counts at once, *I have written it down* included, with no second confirmation, as above (ruled
2026-09-09, and held for the replacement on 2026-10-27). Once a way is taken the band holds
*Next recovery key* (accent) — *Continue* for the last — and *Cancel*, its act button playing the
same tick into it as the one button does above (ruled 2026-12-10), and *Print…* gives up the
accent; the press answers the ceremony's `kept` prompt, clears the readback and drops the
handle. A new recovery key that cannot be shown (its one-time link failed, or its handle is no
longer held) keeps its caption and its lead, and says in a danger bar, in the digits' place,
"This recovery key could not be shown here. Nothing has changed: cancel, and start the
replacement again." over *Cancel* alone: before the commit it cannot be shown again. In the idle
deadline's last minute the band carries the subtle *Stay unlocked*, the status bar's own, which
the dialog covers, between the act and *Cancel*. It is not dismissed by Escape or the backdrop,
as above: *Cancel* is its one way out, so that an Escape pressed in the readback's fields never
costs the sheets already written, and *Cancel* cancels the ceremony: nothing has been written,
and the recovery key on screen never becomes the vault's. After the last one the act's dialog
returns for its one confirmation, "Ready to replace": one row per recovery key, its label and
"<new ID> replaces <old ID>", then "The replaced keys stop unlocking this vault, and every new
one works from now on. Check that you can read each new recovery key before you go on." (in the
singular for one), over *Replace recovery keys* (*Replace recovery key* for one; accent) and
*Cancel*, Escape being *Cancel* there as in every ceremony dialog: here the vault is not empty,
a new recovery key cannot be shown again before the commit, and the old ones stop opening it at
the commit.

**The create dialog's first way in is a group of cards** (ruled 2026-10-17, the user's, for
direction 1), headed *How you will unlock this vault*, in this order: *YubiKey* ("PIN and touch.
Recommended."), *Password* ("At least 8 characters."). The recovery key is not a choice and so not
a card (ruled 2026-10-17; it was a third card, and with a card open the dialog outgrew an 820 px
window), and it has no caption of its own under the cards either: the Next line says it (the
plain-words ruling, 2026-11-29, cut "Recovery key — always made…"). The
cards are compact (ruled 2026-10-17): 4 px apart, their inset 12, a strip's, and 8 between the
parts of an open card. Its two password fields stand on two rows, each the card's full width under
its own label, 12 apart, the rule "At least 8 characters." under the first as the form rule has it
and what is wrong under each; one layout in both cards (ruled 2026-12-10, in the real window: "two
password boxes in one row is too cramped", even if the dialog scrolls; from 2026-12-06 they stood
side by side, two equal columns 12 apart, each over one reserved 16 px line, which went with that
layout). **The eye** (ruled 2026-12-10, in the real window): a small button inside each field at
its right end — a 16 px glyph in a 24 × 24 target, 4 px inside the 32 px field, the field's right
padding keeping that room so typed text never runs under it — in the second ink, the accent's
while the password is shown; an eye while it is hidden, the same eye struck through while it is
shown (`Icons.svelte` `i-peek`, `i-peek-off`). It is a real toggle (`aria-pressed`), named by what
a press does to its own row, with the key that does the same: "Show password (Alt+F8)" or "Hide
password (Alt+F8)", the app's own tooltip saying the same and never a native title; pressed with
the mouse it never takes the focus from the field, and the caret stays where it was. **Each field
has its own state** (ruled 2026-12-10, the second hardware pass: "the eye should show the row it
is clicked on"; one state for the pair, either eye showing or hiding both, was ruled earlier the
same day): a press on a row's eye turns that row and no other. **The eye takes no Tab stop**
(ruled 2026-12-10, the second hardware pass: "Tab in one field should go straight to the next";
it was reached by Tab after its field until then): `tabindex="-1"`, still in the accessibility
tree with its name and its pressed state. **Alt+F8 is the keyboard's way** (ruled the same
day): with the caret in a field that has an eye, it turns that field's eye, as a press does (the
field carries `aria-keyshortcuts="Alt+F8"`). It is Microsoft Edge's own key for its password
reveal (learn.microsoft.com, *microsoft-edge/web-platform/password-reveal*), so there is one
state, ours: Edge's own reveal button is hidden on every secret field (`::-ms-reveal`, none),
and Alt+F8 is taken by the page on every secret field — on one without an eye (a PIN, an
unlock's password, a management key, the recovery key's cells and its readback) it is swallowed
and shows nothing, so a PIN is never shown by a shortcut, whatever the WebView would do with the
key (`lib/firstwayin.ts` `peekKey`; measured 2026-12-10 in headless Edge: its own reveal drew
nothing and the key reached the page unprevented before this; what WebView2's own Alt+F8 does is
for the real window to show). Alt+F8 does nothing else anywhere; the dialog's Escape and Enter
and the app's keys are as they were. Shown, the field stays a password field, its characters
drawn over its bullets (ruled 2026-12-11, *A secret field stays a password field*, below; shown
was the same input as `type="text"` until then), with everything else as it is (`data-secret`,
autocomplete and spellcheck off, no menu); the value is never copied anywhere. Each row opens hidden every time, and goes back to hidden by itself when
the form is sent, when the card or the dialog closes, when the tick comes off, when the window
loses the focus or is hidden and when the vault locks: each such event hides each row
(`lib/firstwayin.ts` `peekAfter`). It belongs
wherever a new password is chosen and typed twice — these cards, and the ceremony's chosen password
(*Turn on…*, *Change…*, an enrolled password, the switch to a YubiKey's new password, in a dialog
or on the lock screen) — through SecretField's opt-in `peek`, so that no other secret field
changes: a PIN, a management key, an unlock's password and the recovery key's cells have none
(measured 2026-12-10: every other use of SecretField the same box, padding and pixels as before). The two choices are
a radio group whose cards are labels round real radios: the arrow keys move the choice and the
card follows, the card's whole head is the click target, and the focus ring is the card's. Until
one is chosen — nothing is, as the dialog opens — every card shows only its icon, title and line;
the chosen card opens on its fields as the other closes, its row growing from nothing over 220 ms
on the entering curve (none under reduced motion). The YubiKey's card holds no name field
(ruled 2026-12-10, the owner: the naming can wait until the user needs it and renames, which
is mostly never; *Name this YubiKey*, optional, stood above the tick until then): the core
names the YubiKey by its serial, "YubiKey 12345678" (keys.go `keyName`, taken for the empty
label the dialog sends), and *Rename…* on the Vault page gives it another, while the Vault
page's own *Add an unlock method* keeps its name field, where a second YubiKey is told apart by
it. After the YubiKey's radio the Tab order is the tick, *Password*, *Type it again*, then the
dialog's foot (ruled 2026-12-10, the second hardware pass: the eyes take no Tab stop; each eye
stood after its field until then); after the Password card's radio, *Password*, *Type it again*;
in a ceremony's chosen password (SecretInput), the first field, the second, then what followed.
The card holds the tick "Password with every YubiKey (recommended)", the setting's own name as
the Vault page's row says it, on one line, **ticked as every dialog that shows the cards opens**
(the owner's ruling, ruled 2026-12-06; it was unticked and read "Also require a password with
every YubiKey in this vault", then "Also require a password with every YubiKey (recommended)"),
so the YubiKey's card opens on *Password* and *Type it again* under the tick; it stays as the user leaves it while the card is changed and changed
back, and only the user's own press in that dialog takes it off, one press with nothing asked
(`lib/firstwayin.ts` `ENTANGLE_DEFAULT`; the fields still clear when the tick comes off or the
card closes). Under the tick, in a caption and described by it, one line in each state: while
ticked, "A recovery key never asks for it." (ruled 2026-12-06; it read "Every YubiKey added later
will ask for it too; the recovery key never does.", whose first half the tick's words "every
YubiKey" now say); while unticked, in its place, "Without it, a YubiKey and its PIN alone open
this vault." (ruled 2026-12-06), open and never behind an 'i', since it says what opens the vault
(rule 2). The card's line ranks the cards with "Recommended." while it is closed; open, it folds
away as the Password card's does, hidden from Narrator and no longer describing the radio, and
the tick carries the card's one "recommended" (ruled 2026-12-06: the word never stands twice in
one card; open, it read "PIN and touch."). The Password card
holds the same two fields, and its line folds away as they open (ruled 2026-10-17): the
requirement it states is the rule under the first field, said once, in the one place the form
rule turns red — the YubiKey's tick opens the same two fields with no such line above them; a
password unlock method has no name field — it is "Password". **The chosen password is typed in
the dialog**, never in a later step: the core asks it first, before the YubiKey is set up (§3),
so the dialog's *Create vault* judges the cards under the form rule (below: no choice made, the
minimum of 8, the two copies the same — each refusing part marked on the press), starts the
ceremony with the kind, the name (empty for a YubiKey, "Password" for a password) and the tick alone, and the page answers the ceremony's first
prompt, the `Choose` password prompt, at once with the typed password — on the raw channel under
that prompt's id, never as an argument of the bound call (§1) — and forgets it. The store holds it
from the press until that prompt and nowhere else, and drops it unsent at every other end: the
call refused, the ceremony failed, blocked or cancelled first, the panel dismissed for another
ceremony; a dialog closed without its button takes it nowhere. So the panel never asks the `Choose`
prompt of a create in the normal case — it says "Using the password you chose." for the moment
the answer is in flight — and asks it as before, two fields under one *Continue*, only when the
core refuses the answer all the same (`vault.password_short`, which the dialog's judge makes
unreachable). A card or a tick that closes empties its fields. Under the cards one
line says what comes next and follows the choice — "Next: the YubiKey's PIN and a touch, then
your recovery key, shown once." (ruled 2026-12-06, one line in the adopted backup's grammar; it
read "Next: insert the YubiKey, enter its PIN and touch it. Then your recovery key is shown
once.", on two) or "Next: your recovery key is shown once." — a caption, empty until a choice is
made and one caption line tall then (ruled 2026-10-17; it was two lines of body either way, which
left 40 px empty under the shorter lines). Enter in the name
or a password field presses *Create vault*, and the dialog opens with the focus in the name (the
form dialogs, below). The create dialog's tallest state, the YubiKey's card ticked, fits an 820 px
window whole (775 px), and so does the import dialog's backup with the Password card open (779);
the import dialog's backup with the YubiKey's card ticked does not — its file row, facts and name
above the cards make a body of 864 px against the 705 an 820 px window leaves it, so that body
scrolls — and at 1024 × 768 the create dialog ticked and the import dialog's Password card scroll
by about 50 px (measured 2026-10-17, when the import dialog was 460 px wide; it is 520 px since
2026-10-28, the order of its body changed with it, above). At the window's first size (1100 ×
700, a 1086 × 694 viewport, which leaves the body 579 px) the create dialog with the YubiKey's
card open and ticked takes 551 px and *Finish setting up* 511, an error showing or not; the
rebuild (673) and the import's backup (715) still scroll there (measured 2026-12-06 at 100, 125
and 150 %). With the pair on two rows again (ruled 2026-12-10) the body there is 580 px (579 at
100 %): the create dialog ticked takes 631 and scrolls by 51, an error under each field 659 (by
79), what stands below the fold being the Password card's head, cut, and the Next line, both
password fields standing in view as it opens; the tick off (467) and the Password card (519) still
fit; *Finish setting up* ticked takes 591, its body's last 11 px below the fold, and with the
Password card 479; the rebuild ticked takes 754, from *Type it again* down below the fold
(measured 2026-12-10 at 100, 125 and 150 %, within 2 px). With the name field gone from the
cards (ruled 2026-12-10, above) every state is 68 px shorter, and the create dialog fits the
first size again: ticked it takes 564 px (563 at 125 and 150 %), 15 px to spare (16.8, 17.3),
the tick off 400, the Password card 520 and with an error under each of its fields 576 (3 to
spare); ticked, one error (*Type it again* empty) scrolls it by 13 (11 at 125 and 150 %), the
body's last inset and no more, and an error under each field by 41 (39), the Next line then
below the fold. *Finish setting up* fits in every state but one at 100 %: ticked with an error under each
field it takes 580 in 579, 1 px of its last inset below the fold (at 125 and 150 % it fits,
0.8 and 1.3 px to spare). The rebuild (ticked 687, by 108:
the Password card's head and the Next line below; its Password card 643, by 64) and the
import's backup (ticked 728, by 149, from *Type it again* down; its Password card 684, by 105)
still scroll there, each tick off fitting (523, 564) (measured 2026-12-10 at 100, 125 and 150 %,
light and dark the same, within 2 px). *Finish setting up* uses
the same cards, its recovery line and its next line those of an adopted backup (the import
dialog, above). The enrol dialog names the YubiKey, never the secret: a YubiKey gets "Name this
YubiKey" (the label shown in the list of unlock methods; it read "Name this key" until
2026-11-06, a bare "key"), and a password is chosen in the ceremony that follows, because the
vault must first check an unlock method. The enrol dialog is *Add an unlock method*, its kind
field *Unlock method* (ruled 2026-10-17; it was *Add a key*, *Kind* and "ways in"). Under the
select stands only what the kind chosen costs or asks (the plain-words ruling, 2026-11-29: the
body that said who is asked in what order went), then the Next line by the kind and the proof
the vault has (keys.go `acquireUnlocked`: a YubiKey where it has one, else its password, else a
recovery key) — "Next: a recovery key, then insert the YubiKey, enter its PIN and touch it.",
"Next: type a recovery key, then the new password twice.", "Next: one unlock method; the new
recovery key is then shown once.", and, where the proof is not a recovery key, "Next: type this
vault's password, then the new password twice." (a password on a password vault) or "Next: a
YubiKey of this vault, then the new YubiKey, its PIN and a touch." (a YubiKey on a vault with
one). On a vault with a YubiKey
its *Unlock method* list has no *Password*: a standalone password never joins a vault with a
YubiKey (DESIGN §5), so the choice is not offered rather than offered greyed, and a remembered
choice of *Password* falls back to *YubiKey (PIN and touch)* (ruled 2026-11-06; it read "Password
(not in a vault with a YubiKey)", greyed and unpressable). On a vault with a standalone password,
*YubiKey* chosen draws the line "This vault opens with a password: switch to a YubiKey instead."
and no name field and no Next line, and the accent primary becomes *Switch to a YubiKey…*, which
closes the dialog and opens §13's form (ruled 2026-11-07; the plain-words ruling of 2026-11-29
gave this state no name field, so no name is carried over). On a vault of recovery keys alone,
*Password* chosen draws an attention bar, "This password opens the vault by itself: anyone with
a copy of the vault file can try to guess it. Choose YubiKey above for a stronger vault.", and,
while the password with every YubiKey is on, the line "Password with every YubiKey turns off."
(ruled 2026-11-07, option A; the core ends the switch in the same commit, §13). *YubiKey* chosen
while the switch is on adds the line "It will also ask for the vault's password." On a vault
with no YubiKey whose switch is off and could be turned on (`canEnable`, and the row's *Turn on…*
not greyed: `lib/rekey.ts` `firstKeyAlone` by `passwordRow`), *YubiKey* chosen adds in that line's
place "This YubiKey and its PIN alone will open the vault. To ask for a password too, turn on
Password with every YubiKey first." — the core takes the switch at a create, an adopted backup
and a finished setup, never at an enrolment, so this YubiKey would open the vault with its PIN
alone and the Vault page's row would say so only afterwards; a consequence for what opens the
vault, it stands open and is in the never-hidden table; no button and no dialog are added, and it
is absent with the switch on, on a vault that has a YubiKey, and for a password or a recovery key
(ruled 2026-12-10). *Add an unlock method…* always opens on the list's
first entry, the YubiKey, never on the kind chosen the last time; a command that presets a kind
(*Add a recovery key*, an end's next step) opens on that one (ruled 2026-11-29). A YubiKey's name
is optional in the enrol dialog (the create dialog asks none since 2026-12-10, above), and its empty field says what an
empty field produces — "Named after its serial number", the core's "YubiKey 12345678" — never an
invented name that reads as a default already filled in (ruled 2026-10-14). A recovery key's name
is optional too, its field read as the YubiKey's — the hint "Optional", the placeholder "Recovery
key", the core's default — and the primary never greyed for an empty name: the key's ID tells
recovery keys apart (ruled 2026-11-29; it had to be named, its field with no placeholder).

**On-screen words** (the plain-words ruling, 2026-11-29, after the owner's pass in the real
window: the explanations were too long; the study is the record, its words ruled verbatim). Ten
rules hold every dialog, page row and end the Vault page's acts, the import, the rebuild, the
lock screen's recovery step and the recovery key's dialog draw, each with its test
(`frontend/src/components/plainwords.*.test.ts`, which count with the study's own counter, a
word being any token with a letter or a digit):
1. *Shape.* A dialog is a title, a body of at most 2 sentences and 32 words saying what changes
   for the user, at most one bar, the choices, at most one Next line, and the buttons.
2. *Never hidden.* A consequence of this press or this answer that costs access, weakens the
   vault, cannot be undone, or leaves a copy that still opens stands open every time, in every
   state: in the body, in the one bar (at most 2 sentences and 35 words, naming the way out), on
   the answer's second line, or in the hint under the tick that consents to it; its way out stands
   open beside it. An 'i', a title or *Why?* may add to it, never hold it alone.
3. *The answer carries its follow-up.* Every option of a re-key question has a second line. The
   cautious answer's says the re-key and the follow-up in at most 15 words, chosen per state as
   `lib/rekey.ts` `followUp` chooses (`cautiousLineOf`); the other's is "The vault keeps its
   key." At Done the same follow-up stands as the Next line with its button, and only after the
   cautious answer.
4. *Once per act.* No clause is said twice across a form, its ceremony, its Done view and the
   greyed titles of its page (no shared run of 4 words; a command's name, and the way "add a
   YubiKey or a password" that rules 2, 3 and 8 each ask for in their own place, excepted).
5. *Mechanism goes, advice waits.* Who proves it, in what order, which write, why no old password
   is asked: not on the screens (this spec keeps them). Re-keying's limits and when to act stand
   behind an 'i', never open, unless rule 2 claims the sentence.
6. *The next step stands open*, in the body or a line beginning "Next:" of at most 20 words,
   never in an 'i'.
7. *One way to tuck.* On a dialog only the 'i' tucks: at most 2 per dialog and 1 per control,
   each one paragraph of at most 50 words with no link or control. *How this works* is gone from
   the seven Vault forms; *Re-key archive…* and the refused-name dialog keep theirs; the Tampered
   bar and the Done bar keep *Why?*.
8. *A greyed title is the way*: one sentence of at most 10 words naming what to do first ("Add a
   recovery key first."), never the rule's reason.
9. *Second lines and repeats.* In a group of options every option has a second line or none
   does, at most 12 words (rule 3's cautious line excepted), never restating the legend or
   another option; no line restates the line above it, and a card's meta never repeats its name.
10. *Budgets.* Open words, labels and buttons counted: at most 60 on a dialog without a question,
    100 with one, plus 30 for each further question or field group (the backup tick with its hint
    is one); at most 50 on a Done view; at most 14 on a page's row line.

**The 'i'** (`InfoTip.svelte`; the plain-words ruling, 2026-11-29, its glyph by the owner's
words of 2026-11-30) is the one control that tucks words away. It is a real button in the Tab
order right after what it explains — the legend of a re-key question, the backup tick's label,
the body of a dialog that has no question, a page's section head or row label — standing outside
the legend and outside the label in the DOM (the fieldset is named by `aria-labelledby` on the
legend's own words, so Narrator does not repeat the 'i' at every radio, and pressing it never
toggles the tick), set on their line by CSS. Its glyph is drawn at the size of the text beside
it: 14 px beside the 13 px body (the symbol `i-info-14` in `Icons.svelte`, drawn on a 14-unit
grid, a ring of radius 6.5 and stroke 1 so its edges fill whole pixels at 100 %, a stem and dot
2 px wide), 4 px after the last word, its centre on the centre of that text's line box (`line`,
20 px beside the body, a label or a legend, 22 px beside a section head: the span stands from
the line's top by half of what the line has to spare), so the line with an 'i' is exactly as
tall as without it. Its 24 × 24 px target is drawn around the glyph by `::before`, from the
last word's edge (4 + 14 + 6 px), taking no room of the line, with the subtle fill under the
pointer and the press and the house focus ring drawn inside its edge; the 16 px info glyph stays
only for an info line that leads a paragraph (the Vault page's rule line). It is in the second
ink, the accent's ink while its flyout is shown.
It is a tooltip (ruled 2026-12-06, in the real window, after the owner used the toggletip it
was: "pointing at the i shows the tooltip directly, no click needed; it needs a fade-in /
fade-out effect; when the mouse moves away the tooltip disappears"; this replaced "A click,
Enter or Space opens it, never hover", its native title and the toggletip for Narrator of
2026-11-29). The flyout shows at once, with no delay, while a mouse pointer is on the target,
and goes when the pointer leaves it; it takes no pointer, as the app's own tooltip takes none
(*Controls*), so moving onto the flyout is leaving. A mouse press on the 'i' does nothing: it
neither hides the flyout nor pins it, and the focus it gives keeps nothing up. Tab to the 'i'
shows it at once (keyboard focus alone, `:focus-visible`) and blur hides it; Esc hides it and
is spent there while the 'i' holds the focus (a second Esc closes the dialog; the flyout carries
`data-popover` only while shown with the focus on the 'i', so App's own Esc, taken first, leaves
the notices alone and one Esc never does both), and Enter or Space shows it again. With the
focus elsewhere and the flyout up by the pointer, Esc hides it and goes on, as it does past the
app's own tooltip: in a dialog that Esc closes the dialog too, and on the Vault page it closes
the newest error notice. A touch or a pen, which has no hover, shows it with a tap and hides it with a second
tap or a tap anywhere else. A dialog that opens under a resting pointer shows no flyout until
the pointer moves (Chromium sends the enter with no move; measured in headless Edge). It fades,
opacity only, on the card commands' linear curve, 160 ms in and 220 ms out (*Motion*), none
under reduced motion; while it fades out it is drawn but no longer shown (no Esc of its own,
the glyph back in the second ink), a pointer back on the 'i' fades it in from where it stands,
and once the fade ends it leaves the popover layer. A scroll of any box around it, a resize, its
anchor out of view, its dialog closing and the window losing focus take it down, the last with
its fade. The flyout has no title, button or link: one paragraph in the body type and the second
ink, at most 320 px wide, on the surface with its stroke and the pop shadow and a tail on the
glyph, below it or flipped above where the window has no room, placed before its first painted
frame, fixed in the dialog's popover layer so the dialog never changes height. One shows at a
time, and never with the app's own tooltip (`lib/tip.ts`, `claimScreen`). For Narrator it is a
real tooltip: the paragraph stands in an element with `role="tooltip"`, always in the document
and never drawn, which the button's `aria-describedby` names; the button is named "About" and a
subject of at most 4 words from `strings.ts`, with no `aria-expanded`, no live region and no
native title (the system's tooltip would stand over this one), so Narrator reads the paragraph
once with the button on focus, and the drawn flyout is hidden from it, so never twice. It
remembers nothing. Under a contrast theme the glyph is `ButtonText`, `Highlight` while shown,
and the flyout `Canvas` and `CanvasText` with an edge in the text's ink. It is never on a radio
option, a button, a title, a bar, a tooltip, the lock screen, a reveal, a Done view or a step that waits
for a PIN or a touch, and it never holds a never-hidden consequence or its way out, the next
step, the reason a primary is greyed, text that changes with the answers, digits or a link.
Seven paragraphs stand behind it: *About re-keying* on the re-key question of the switch, the
YubiKey's and the password's removals, *Change…* and *Turn on…* (one string); *About re-keying*
on a recovery key's removal (its own); *About backing up* on the backup tick wherever a re-key
happens; *About when to replace* on *Replace recovery keys?*'s body; *About re-keying* on *Re-key
the vault?*'s body; *About this setting* on the *Password with every YubiKey* row; and *About
backups* on the *Backups and copies* head.

**What is never hidden** (rule 2's list; each item is checked open, outside every 'i', title
and *Why?*, in every state of its surface, by `plainwords.hidden.test.ts`, the study's 111
rows, the 2 added on 2026-12-06 and the 14 of FORMAT Revision 3, added on 2026-12-07): a lost YubiKey leaves only the recovery keys (the switch's bar, its tick and the tick's
hint, the way out); the password stops opening the vault by itself, and earlier copies still
open with it alone (the switch's body); removing the last YubiKey or password leaves only the
recovery keys (the removal's bar); a removed unlock method still opens earlier copies, and may
open the replaced copies in Enfold's folder until they are deleted (the body of the switch and of
every removal, and the Vault page's *Replaced copies* row, "yours to delete"); earlier copies
still open with a YubiKey and the old password, or with a YubiKey alone (*Change…*'s and *Turn
on…*'s bodies); removing a recovery key that may be lost leaves the others exposed, the way out
*Replace recovery keys…* (the cautious answer's line); re-keying does not shut out what an earlier
copy or backup already holds (*Re-key the vault?*'s body, each cautious line, Done's Next line);
replaced recovery keys still open earlier copies and backups, so keep the old sheets until a
backup holds the new keys, then destroy them (*Replace recovery keys?*'s body, its Done bar); a
password on its own can be guessed against any copy of the vault file, the way out a YubiKey,
and adding one turns *Password with every YubiKey* off (*Add an unlock method*'s bar and note);
replacing the vault with an older backup leaves out later archives, one made before a re-key may
still open with recovery keys removed since, and the kept vault still opens with what its last
change removed until deleted (the import's bar and the consent tick's hint); a recovery key opens
the vault by itself, opens nothing without the vault file or a backup, and a text file of it
belongs off this PC (the reveals); after a rebuild the archives open only from a backup or a copy
(the rebuild's bar); without the password with every YubiKey, a YubiKey and its PIN alone open
the vault (the line under the first unlock method's tick while it is off; ruled 2026-12-06); no backup is recorded and every archive is only in this vault file (the
Vault page's bar); the clearing did not finish and a copy taken now still opens with the removed
unlock method (the Done bar); the backup asked for was not saved, or waits (the Done bar with
*Export backup…*, the retire Done's note); a wrong PIN on the last try blocks the YubiKey's PIN
(the PIN step's bar); a key Enfold is about to make stays on the YubiKey for good (the PIN
step's line while `WillGenerate` is set, *The PIN's step*; ruled 2026-12-07 with FORMAT
Revision 3).

**Notices and their tiers** (ruled 2026-10-18, direction 9 of the design review: every notice
was one amber bar, so a possible attack, a weakened guarantee and a repair that heals itself
looked alike). A notice has one of three tiers, fixed by its code (`lib/notices.ts`). The tier
sets its colour, and sets its icon (`tierIcon`: the error circle, the warning triangle, the info
circle) unless the notice carries its own: the locked lines carry the closed padlock, and the
backups card's bar carries the backup icon (the lock screen's archives-open line is no tier
notice; it carries the padlock as its own glyph, *Archives open while the vault is locked*
below). It sets nothing else:
- *danger* — the danger wash and line, the error circle: the vault file may have been changed
  outside Enfold. `vault.tampered` and its two reasons, `vault.tampered_hash` and
  `vault.tampered_generation`.
- *attention* — the attention wash, the warning triangle: a guarantee is weaker than it should
  be. The YubiKey that may still be PIN-verified (`token.reset_failed`), the YubiKey that still
  has its factory management key (`token.factory_management_key`, §2.2; FORMAT Revision 3,
  2026-12-07, classified by this rule, so `lib/notices.ts` needs no entry), workstation-lock
  detection unavailable (`shell.lock_detection_unavailable`), the settings not written
  (`settings.unsaved`), Enfold not having finished clearing the vault file's earlier state
  (`vault.retire_owed`, §2.1), a backup missing or behind (*The backups card*, above), archives
  open while the vault is locked (below), and every code no one has classified — a warning is
  worth a look until someone has said it is not.
- *info* — the plain bar (`--surface-alt`, the second ink) and the info circle, never amber: it
  heals itself or only informs. `vault.stale` (the next write repairs the other superblock copy)
  and `vault.timeouts_clamped`.
Two things have no tier: the *Locked* chip on the Archives and Vault pages' heads — it was
amber; locked is the safe state, so it is the plain chip in the second ink with the closed
padlock — and the touch's timeout, which was never a bar and stays the neutral message of Motion.
A failure that stops a ceremony or a dialog — a refused unlock, a blocked PIN, an import that could
not read its file, a delete the core refused — is a moment, not a standing notice, so it is outside
the table; its bar wears the danger wash and the error circle all the same (ruled 2026-10-18; it
wore the warning triangle), and so does the import dialog's line over a file that fails its own
slot-region hash (§13, `IncomingFile.Tampered`; it was attention), for the reason the Tampered
banner is danger. The recovery key's dialog, told that its one-time link was already used, says so
on the plain bar: it only informs.
The state sets the place. On the lock screen the notices stand above the panel at its width in
one ranked list — danger, then attention, then info, the core's order kept within a tier; the
archives still open are not among them but a quiet line under them (ruled 2026-11-03; they ranked
among them as attention, under the Tampered banner and above an info line). **On a page they stand in its notice slot** (ruled 2026-10-26, phase 4b of the design
review's direction 4; `NoticeSlot`): one place for what a page has to say, between its commands
and its list on the Archives and Archive pages, and first in the column on the Vault page and
Settings (the Settings page's banners and bars now stand in its 760 px column, as the Vault
page's do). The slot holds the page's stateful banners — the ones that change what the page can
do — in direction 9's fixed order, danger, then attention, then info, so a banner that appears
takes its tier's place rather than pushing in at the top: on the Archives page the Tampered
banner, then the locked line; on an archive's page the Tampered banner, then the locked line,
`archive.needs_reopen` and `archive.copy_mismatch`; on the Vault page the Tampered banner, the
setup line, then the plain locked line; on Settings the Tampered banner. Each banner opens and
closes its height (Motion, *Lists*), so the list slides when the page's state changes and moves
for nothing else — never for an InfoBar, an operation or the countdown. An empty slot adds no
space: it gives back the gap its container would put after it, so the commands and the list
stand one gap apart (`--slot-gap`, the layer body's 12 px, the page column's 24, 0 on the lock
screen's stage). The Archive page's line under the head for a refused *Move* stays where it is.
The status's standing warnings, the Tampered ones aside, are gathered behind the foot's *1
notice* button, whose popover lists them in this ranked order with each tier's icon and colour
(*The foot*, above; ruled 2026-10-18, direction 4 — it was "later" here), while a warning that
arrives meanwhile is marked by an InfoBar (below). The notices
that carry a lead open with their first sentence in the strong weight (600, the ink), the rest
following in the body weight: the Tampered banner, the locked lines of the Archives page and an
archive's page and the backups card's bar; the lock screen's archives-open line sets the name,
or the count, alone in it. The split is written into
their copy (`strings.ts` `Lead`) and never found by searching for a full stop, since an archive's
name may hold one. Every other notice is drawn unsplit in the body weight, whatever its length:
the lock screen's warnings other than the Tampered one (`vault.stale`, `settings.unsaved`,
`token.reset_failed` and the rest) and an archive's page's `archive.copy_mismatch` and
`archive.needs_reopen` bars.

**InfoBars** (ruled 2026-10-26, phase 4b of the design review's direction 4; `lib/infobar.ts`,
`InfoBars.svelte`) are what the page cannot say in place — an error a call came back with and
whose own surface is gone, the moment a status warning arrives (`vault.warning`), and the few
facts no surface holds: a copy made ("Details copied"), a folder the page stood in that went, the
`.efd` files a drop did not open, the archives a purge made unopenable. Never a confirmation of
something the page already shows — a saved setting is the bar leaving, a choice that applied is
its own confirmation — and never how an operation ended, which is the foot's done line (*The
foot*). They replace the toasts (§6, *Controls*): wherever an older ruling in this spec says a
toast, it is now an InfoBar of the kind its words take. The store raises one by
`store.notice(text, kind)`, a kind of three: *info*, *success* (a copy that worked) and *error*
(a failure); a warning's arrival takes its tier's — *info* for the info tier, *error* for every
other. A bar raised while a dialog is up is that dialog's, over its foot band, and the page's once
the last dialog closes; the one exception is the recovery key's screen (ruled 2026-12-10, in the
real window), on which nothing else lands: a bar raised while it is up, other than one its own acts
raise, is held — shown nowhere, its time not running — and shown on the page once it closes, in
the order it came (`lib/infobar.ts` `holds`, `release`; *The recovery key's dialog*, above). A bar is a card on the surface with the stroke, 12 px in: the kind's icon from the tiers'
set (`noticeIcon`: the info circle in the second ink, the accent check for a success, the error
circle in the danger ink on the danger wash and line for an error), its sentence left-aligned in
the body type (the unknown code's fallback with its code in muted mono, §7), and a 28 px subtle
× titled *Close*; one line is 40 px, as the locked banner is, and a longer sentence wraps.
- **How long**: info and success go by themselves after 3 s plus 50 ms a character, at most 8 s;
  an error stays until its × is pressed. A bar's time stops while the pointer is over any bar,
  while the window has lost the focus or is hidden (told by the window's focus, blur and
  visibility events, never read once at start), and, for a page's bar, while a dialog covers the
  page — so no bar is gone before it could be read.
- **How many**: at most three are shown, newest on top; the rest wait, their time stopped, and
  come in as shown ones go. The same words of the same kind are never shown twice: a repeat takes
  the top with a whole lifetime and the earlier one goes.
- **Esc** closes the newest error, and its × is titled *Close (Esc)*, only when no dialog, menu,
  open popover (the compact rail's flyout, the foot's operations and notices flyouts) or viewer
  is up and the focus is not in a text field. One Esc closes one thing, in one order: a dialog,
  a menu, a popover, the viewer, the newest error, then the list — so with the flyout open and
  an error up, the first Esc closes the flyout and the second the error (`lib/infobar.ts`
  `escCloses`, `lib/dialogs.ts` `ESC_OWNERS`: a popover's toggle carries `data-owns-esc` beside
  its `aria-expanded`). An open popover takes its Esc wherever the focus is, so an error is
  never held behind a flyout the key cannot reach. It is read before the page's own keys, so a list's Esc clears its
  selection once no error is left to close, and otherwise the key goes on to the list
  untouched.
- **Where they stand**: in the page's notice slot, after its banners. On the Archives and Archive
  pages they float with `--shadow-pop` at the slot's bottom edge, which is the list's top — 8 px
  into the list, 12 px in from its left edge, stopping 12 px short of its column's right edge —
  so they never move the list and never cover the side pane (the details or the preview); with
  the pane off, or under the Archives page's threshold where it is the bottom panel, they take
  the list's width. Everywhere there is no list to hold still they stand in flow, flat, each
  opening and closing its height (Motion, *Lists*), so what is under them slides down rather than
  being covered while an error stays: on the Vault page and Settings at the top of the column,
  under the banners, at the cards' width and 24 px apart; on the lock screen above the panel's
  notices, at the panel's width; on the boot failure's panel, above it. A bar raised while a
  dialog is up is that dialog's: it stands in flow in the topmost dialog, between its body and its
  foot band, while the page's own bars wait under the dim, their time stopped; once the last
  dialog closes every bar is the page's, with the time it had left. On the Vault page a bar
  raised by a refusal of the page's own press brings the notice slot into view (since
  2026-10-28): the press may be made far below it, at the backups card, which a short window
  reaches only by scrolling, so the page scrolls just enough to show the slot, smoothly, at once
  under reduced motion, and a slot already in view moves nothing; a bar that arrives without a
  press never scrolls the page.

**The Tampered banner** (danger) stands first among the lock screen's notices and first in every
page's notice slot while the vault is Tampered — the Archives page and an archive's page (under
their commands, ruled 2026-10-26 with the slot; it stood above the commands it greys, 2026-10-18),
the Vault page and Settings (first in the column), Settings opened from the lock screen's gear
included — so a vault file that may have been changed outside Enfold is never news to the lock
screen alone (ruled 2026-10-18; it was an amber bar on the lock screen, the Archives page and the
Vault page). Every one of these surfaces draws it from one predicate, `VaultStatus.Tampered` or a
`vault.tampered` warning (the store's `tampered`, `lib/notices.ts`), since the two disagree after
a lock: the lock clears `Tampered` and `TamperedReason` and keeps the warning until a clean
unlock, a replace or another vault (§3), so the lock screen and Settings opened beside it never
disagree. After a lock the reason is empty, and *Why?* says the general sentence. It reads the
same for either reason: "**This vault file does not match itself, so it may have been changed
outside Enfold.** Changes to the vault are off until you replace it with a
copy you trust. Your archive files are not affected." — the last sentence answering the fear the
first raises, since the freeze is the vault file's and the archives keep saving (§2.3, §3
*Tampered is a state*). Under it, on one row, *Replace with a copy…* (a small standard button)
and *Why?* (a hyperlink button). On the lock screen *Replace with a copy…* opens the import
dialog; on a page it locks the vault first if it is unlocked (`Vault.Lock`) and goes to the lock
screen, which at rest opens the import dialog once, on a copy, since the import runs only there. A
vault already Locked — Settings opened from the gear, or a page left open after a lock — is not
locked again, since a lock in any state still drops the `token.reset_failed` notice, a pending
touch and a merge's records; the route alone ends the visit. A route that leaves the lock screen
before it reaches rest withdraws the ask. *Why?* opens *Why
changes are off*, a dialog whose one action is *Close* (so the backdrop closes it too), holding
`technicalCopy`'s sentence for `TamperedReason` — which check failed, in the second register.
The Vault page's acts, the Archives page's *Compact…*, *Re-key archive…* and *Refresh
fingerprint*, and the *Refresh fingerprint* in an archive's page's `archive.copy_mismatch` note
are greyed while Tampered with the title "Replace the vault from the banner first."
(`vaultCopy.changesOff`; the way alone, the plain-words ruling of 2026-11-29, rule 8). The title
names no side (ruled 2026-10-26): the banner stands under the commands on the Archives and
Archive pages and over the acts on the Vault page, so "the banner above", its earlier words, was
false once the banner moved into the notice slot. The other changes the state
greys are not titled so: an archive's page's *Delete archive…* keeps its own title, "This vault
file does not match itself, so changes to it are off." (`archivePageCopy.deleteTampered`), and the
Archives page's *New archive…* (in the command bar and in the empty list), *Import archives from a
backup…*, *Forget archive…*, *Delete archive…* and *Restore* carry no title for it (*Forget
archive…* and *Delete archive…* show the compaction's title while one runs; the others none).

**Archives open while the vault is locked** (attention, with the closed padlock, on the Archives
and Archive pages; on the lock screen a quiet line in the ground's second ink, with the closed
padlock) are named from
`VaultStatus.Opened` (§3) and said for what they are — decrypted, and still saving, since every
operation on an open archive commits to its file and owes the vault its receipt (§2.3, *What
stays usable after a lock*; ruled 2026-10-18: the lock screen said "browsing works, saving needs
the vault", the Archives page "Open archives can still be browsed; everything else needs the
vault" and the Archive page "This archive stays open while you are here", each understating what
an open archive still does). One archive is named, several are counted, in three places:
- the lock screen, as one quiet line (ruled 2026-11-03, the user in the real window: the
  attention bar that said it stood above the ceremony's card through the PIN and over the touch's
  green; the fact stays, since an archive decrypted behind a locked vault is what a user locking
  it must know): no bar and no box, one caption line on the painted ground in its second ink
  (`--ink-2-ground`, 6.0:1 on the ground in light and 7.0:1 in dark, measured), centred at the
  card's width, 32 px tall, 24 px under the mark and 16 over the step line (under a notice, the
  notices' 12): the closed padlock at 16 px, "**<name>** is still open, decrypted" or "**<n>
  archives** are still open, decrypted" (the name in the strong weight and the ink, and cut with
  an ellipsis before anything else is), then on the same line *Show* (to the archive's page when
  one is shown, else to the Archives page) and *Close it* or *Close them* (the graceful leave,
  `Archives.Leave` of the one or of each; once every archive it names is still held after that
  leave, *Force close* or *Force close them*, `Archives.Close` of the one, `Archives.CloseAll` of
  several — §2.3, ruled 2026-10-19), both text buttons in the accent ink with a 32 px hit height.
  The whole notice, "<name> is still open in Enfold, decrypted. Changes to it are still saved."
  (*them* for several), is the line's tooltip (the app's) and its name for a reader, so the
  sentence the line drops is not lost. It stands at rest and through the unlock's first step
  (the YubiKey's, or the opening of any way in), and from the second step on — the PIN and
  password, the recovery key — through the touch, the derivation and Done it fades out over the
  exit duration (160 ms, the exit's curve) and leaves the tab order, and from the same moment its
  room folds over the move duration (220 ms, the entering curve, as every height moves), so the
  card rises by the line's 64 px to where it stands without an open archive; the room clips
  what it holds while it folds, and both happen at once under reduced motion (the owner,
  2026-11-03: the room had been kept so the card never moved, which left 64 empty px between
  the mark and the step line through the PIN and the touch and scrolled the smallest window's
  PIN step by 62 px and its touch by 48). A YubiKey pulled after its PIN or a failure does not
  bring it back; the rest view a cancel returns to does, the room opening over the same 220 ms
  as the line fades in over 160, clipped until it has opened. It is never drawn on the touch's
  green. Its room also opens and closes when the archives come or go, at once while it is
  folded. With it the card's top stands at 236 px at rest and through the first step, and from
  the PIN's step on at 172, where it stands without it, so neither the PIN's step nor the touch
  scrolls the smallest window (measured at 1086 × 694 and 866 × 554, light and dark);
- the Archives page, its 40 px locked line: "**The vault is locked.** <name> is still open:
  decrypted, and changes to it are still saved." or "**The vault is locked.** <n> archives are
  still open: decrypted, and changes to them are still saved.", with *Close archive* or *Close
  all* (small standard; the graceful leave, and *Force close* or *Force close all* — the kill
  switch, `Archives.Close` or `CloseAll` — once what it names is still held after it, §2.3) and *Unlock* (small
  accent) — the page stands while Locked only with an archive open, the lock screen otherwise;
- an archive's page, its 40 px locked line: the one-archive sentence for this archive, with
  *Close* — the head's own graceful leave by the same word and the same act (ruled 2026-10-18,
  §2.3: it was *Close archive*, the kill switch under another name, beside the head's graceful
  *Close*), absent while the archive drains, when the head's *Force close* is the way — and
  *Unlock*.
A close from these that closes the archive whose page is shown drops that page as closed, and an
archive `CloseAll` kept — one being compacted holds its handle — is said with
`archive.compacting`'s error InfoBar. The Vault page's locked line ("Unlock the vault to change its
unlock methods." with *Unlock*) names no archive and stays the plain bar.

**Forms and their errors.** A field that holds something wrong is marked once the user leaves it
— the underline turns red, and nothing else about the field does (no frame and no ring, whether
the field is marked by its class or by `aria-invalid` alone; ruled 2026-10-14), and, beneath it,
either the requirement already shown there turns red
("At least 8 characters.") or a line says what is missing — and the mark goes the moment the
value is right, to return only after the field is left again with something wrong. Typing never
marks in a form with a button (the recovery key's checksum, below, is judged as each group is
finished; the save bar's fields, below, as they are edited), so a field left right and then
emptied says nothing until it is left again; and leaving is focus moving to something else in
the page — the window losing focus (a switch to a password manager, a click on another window) is
not, so an untouched field focused for a prompt comes back unmarked, and neither is a field taken
out of the page from under the focus (the merged card turning into the password alone once the
PIN is right). Pressing the form's button marks every field that would refuse, an empty required
one with "This field is required.", and only those. A new prompt clears every mark the form made
itself, even where a field keeps its value (the merged card's password across a refused PIN);
the core's refusal under the new prompt ("Wrong PIN.", a wrong password) is said as before, and
a password the page would refuse when the accepted PIN would send it is marked as if the button
had been pressed, and waits for *Continue* (ruled 2026-10-13). The button is never disabled for
an empty field, only for a consent not yet given (a replacement's tick) or a state that forbids
the action (archives open) — except in *Rename the vault*, which leaves this rule by the user's
call (ruled 2026-11-02; *This vault*, above): its *Rename* is greyed while the name is
unchanged, empty or over 60 characters, Enter in its field is still the press and marks an empty
or too long name, and the name the vault has is never said to be wrong. The lines fade in and
out like everything else. Every typed secret is judged before it is sent — a chosen password's
minimum of 8 characters (BitLocker's rule; the core refuses a shorter one at submit with
`vault.password_short` and keeps the prompt), the recovery key's 48 digits with any whitespace or
dash between them (the set the core ignores), the management key's hex with the whitespace the
core ignores — and an existing secret is never measured: it is what it is, so a PIN is refused
only for what the card itself refuses (more than 8 bytes), never for being short. Nothing that
cannot be a PIN reaches the card (ruled 2026-12-10): every PIN field — the lock screen's, the
ceremony dialog's, the merged card's — is judged at the press, Enter and a paste included, and
its own rule "Up to 8 characters." turns red; the field takes a ninth byte rather than drop it,
since no masked field limits input and a PIN cut short behind the dots would spend a try on a PIN
that was not the one typed. What slips past the page is refused by the PIV layer before the card
(`checkPIN`) and reaches the core as its internal failure, never as "firmware too old", which is
the one road of a YubiKey older than 5.3 (`pivcards`: `piv.ErrParams` and `piv.ErrForbiddenSlot`
have no row). A name inside
an archive — *Rename…*, *Create folder…*, a refused name's *Rename…* — is judged trimmed, as it
is sent, by R20 itself, the core's own rule mirrored exactly (`fileNameProblem`, ruled
2026-10-14; it checked only the slash, and the rest came back as the generic "That name cannot
be stored."), and the line says which part it breaks, in the core's order: "At most 255
characters." (UTF-16 code units, as the core counts them — an emoji is two), "A name cannot
contain `< > : " / \ | ? *`", "A name cannot contain a tab or another control character." (C0,
DEL and C1), "A name cannot end in a dot or a space." (`.` and `..` among them), "That name is
reserved by Windows." (CON, PRN, AUX, NUL, COM1–9, LPT1–9, with or without an extension); then,
for a new name, "There is already something with that name here." **The
recovery key is typed into eight cells**, plain digits — they are read back against paper, not
hidden — each moving on when its six are in; a paste fills them all with the dashes stripped; a
click lands on the first cell still to be typed, or, once all eight are in, where it was aimed
with the group selected for retyping; the cells are one tab stop; a finished group is judged
against BitLocker's checksum (divisible by 11, below 720 896) at once, before anything is sent —
a tick when it passes, a 2 px danger underline and its number in the line under the cells when
it fails (ruled 2026-10-17; the whole cell turned red, and the line explained the checksum
without saying which group); and when the core says the key did not open the vault, the digits come back for
correction — the store keeps them across the derivation step, which unmounts the field.

**A secret field stays a password field** (ruled 2026-12-11; the owner, that day: "A paste may be
allowed, but a Chinese, Japanese or Korean input method should not be"; the owner then saw, in the
real window, that the engine turns an input method away from a password input but took Chinese in
the field the eye had turned to `type="text"`, and, told that only the process that owns the
window can truly disable an input method and that Chromium does so for a password input, ruled
"Fine, go in that direction"). Every secret field (`SecretField`: the PIN, an unlock's password,
the new password typed twice with its eye, the management key) is `type="password"` in every
state: hidden, shown by its eye, and the management key, which is always shown; nothing sets it to
text again (until then the eye turned the input to `type="text"` at its turn's midpoint, and the
management key was one, `text`). Shown means that the browser's bullets lose their ink
(`data-shown`, app.css: their ink transparent, the caret and the app's own selection ground kept,
the bullets' ink transparent there too) and `lib/secretMotion` draws the characters in one
`aria-hidden` layer over the input that takes no pointer, each in the cell of its own bullet.
Chromium draws one bullet per grapheme cluster (a combining mark, a ZWJ sequence, a flag and a
variation selector join the character before them), each one advance wide, and stands its caret
and its selection only between them (measured in headless Edge at 100, 125 and 150 %), so the
browser's caret and selection stand right on the drawn characters: each cell within a quarter
pixel of its bullet's ink, each selection edge and caret within the device pixel the browser
snaps them to. The layer takes the input's face, size, spacing and ink, follows the input's scroll
in the same frame (the row's step included) and is clipped as the input's content is, its line
the face's normal line centred in the content box as the input centres its own text; a character
the face has is drawn as the input drew it as `type="text"` (measured against HEAD's shown state
at 100, 125 and 150 %, light and dark, the pair's field and the management key's: no glyph moved
horizontally or vertically, and the pixels the same but for the top of a glyph that rises above
the line, the ring of Å, which the input clipped and the row draws whole, at most 23 pixels of a
field's 26,000; the hidden state at rest is HEAD's to the pixel). The layer moves with its
input by layout, not by the script alone (ruled 2026-12-11, found in the review: placed only at a
paint, the management key's drawn row stayed where the field had been when a block was put above
it, over the label, while the field looked empty): a row with an eye is held on the eye's box,
which is the input's own, by the stylesheet (`.peekbox > .secret-text`: its whole area; found in
the security re-review, 2026-12-12: placed by the script alone, a shown row that was not focused
kept the width its field had when the dialog's scroll bar arrived, one more character against the
eye), and the management key's layer is tied to its input by an anchor scoped to the field's
own box, which is not positioned (a positioned box changed how the drawn key was antialiased under
a selection, against HEAD's `type="text"` key); the script also puts the layer on the input's box
again at every paint, which stands alone where the anchor is not known (measured in headless Edge
at 100, 125 and 150 %: with a block put above its form, the key's row stood on its field to a
hundredth of a pixel; the management key at rest, focused and with a selection, is HEAD's to the
pixel, light and dark). A character the
face lacks (an emoji, a mathematical letter, Arabic, Devanagari) is centred in its bullet's box
and scaled down to fit it less half a pixel each side, so that nothing stands where the caret is
not (`fitCell`); Arabic is drawn letter by letter, left to right, as its bullets stand. A secret
field is left to right by an author rule (`.input.secret { direction: ltr }`, which outranks a
`dir` attribute's hint, and the layer with it; found in the security re-review, 2026-12-12: given
`dir="rtl"`, as Chromium's Ctrl+Right Shift sets it where a right-to-left layout is installed, the
caret and the selection stood at the right and the row at the left). **It fails safe**: whenever
the layer cannot be drawn exactly (no advance measured, a script error, a row longer than the
field whose scroll width does not agree with its cells, a computed direction other than left to
right, a composition under way, whose updates the gate holds from the motion), the field shows its
bullets and the layer holds nothing, the eye still pressed; every draw of the layer is guarded so,
the row's placing in a frame included; the next edit, focus or measure tries again. A layer with
text holds exactly its input's value: it is drawn again at every write of the value, the app's own
included, whatever the motion was waiting for (found in the security re-review, 2026-12-12: a
`beforeinput` that no `input` follows, Enter in a single-line field or a Delete at the end, left
the motion waiting for an edit, and the management key, sent by Enter, stayed drawn over its
emptied field until the next key; a composition the gate refused left it waiting for an end). A field made inert (a dialog fading out, a card closing over it, a dialog standing over its
own) holds nothing either, and is drawn again if it comes back. Under a contrast theme the shown
field takes the theme's colours itself (Canvas, CanvasText, Highlight, as the theme gives a field,
its hover's Highlight border included, which the review found missing),
its bullets and their selection without ink, the drawn characters in CanvasText, HighlightText
where selected, with no backplate (the theme's plate behind forced text covered the selection).
**What this changes on purpose**: an input method is never active in a secret field, shown or
not, the engine's own rule for a password input; the browser allows no copy and no cut from a
password input, so a shown password cannot be copied either; assistive technology meets a
password field in both states and is not given its characters (the drawn layer is `aria-hidden`);
and Windows and the input method do not learn what is typed there. **The one exception to the
secrets rule** (§1, *Secrets across the bridge*: the frontend holds a secret in its input and
nowhere else): while a row is shown, its characters stand in that one layer besides the input's
value, as its text. They are on the screen there by the owner's own act; nowhere else (no
attribute, no dataset, no style, no log, no canvas), and not a turn longer: the layer is emptied
in the same turn its row is hidden, by the eye and by every reset (sent, closed, the tick off, the
window left or hidden, locked, a new prompt), and as the field is destroyed, first, before what
runs is settled, so that nothing the motion's own drawing throws can stop it (found in the
security re-review, 2026-12-12, with the layer's measure broken by hand: settled first, a throw
left the row drawn and the eye pressed). A field with no eye
and no `text` never has any (measured in headless Edge: a marker typed into a shown field stands in
`input.value` always, in the layer only while shown, and in no other text node, attribute, style
or style sheet; and a page-wide watch over every change of the page found no layer holding text
whose row was hidden, through each reset).

**No Chinese, Japanese or Korean in a secret** (ruled 2026-12-11; the owner: "Do not let Chinese,
Japanese and Korean text and punctuation be pasted in either, whether the eye is on or off", then
"Refuse those curly quotes, the ellipsis and the dash too"). No secret field takes one by any
road, in either state, the PIN included: a character of the scripts Han, Hiragana, Katakana,
Hangul or Bopomofo (the Script property; its extensions reach marks Vietnamese types, U+0323); of
the blocks U+2E80-2FDF, U+2FF0-2FFF, U+3000-303F (the ideographic space among them), U+3040-30FF
whole (the kana's voiced marks, U+30FB and the prolonged sound mark belong to no script of the
five, and a Japanese input method types them), U+31C0-31EF, U+FE10-FE1F, U+FE30-FE4F, U+FE50-FE6F
and U+FF00-FFEF (fullwidth letters and digits, the fullwidth yen sign), and the ideographs' own
blocks besides the Han script, U+3400-4DBF, U+4E00-9FFF, U+F900-FAFF and U+20000-3FFFF (planes 2
and 3 hold nothing but ideographs; the Script property is only as new as the engine's Unicode
data, and until the review of 2026-12-11 an ideograph of Extension J, Unicode 17, passed where the
engine's data was older); five blocks more, whole, ruled by the orchestrator under the owner's
ruling on 2026-12-12 from the security re-review, since what stands in them is such text however
it is named: U+3190-319F (Kanbun), U+3200-32FF (the enclosed CJK letters and months),
U+3300-33FF (CJK compatibility: squared katakana words, the ideographic units), U+1F200-1F2FF (the
enclosed ideographic supplement: squared Han and katakana, some of them emoji) and U+1D360-1D37F
(the counting rod numerals); a lone surrogate half, which no encoding holds (the re-review found
the high half of an astral ideograph landing alone by script; a character outside the BMP that
Windows types as its two halves, an emoji of the on-screen keyboard, is paired by the gate: the
high half is held from the bound state until its low half lands, and the pair is taken or refused
whole); and the marks a Chinese
punctuation mode types that live elsewhere: U+2018, U+2019, U+201C, U+201D, U+2026, U+2014 and
U+00B7 (`lib/secretChars.ts` `refusedChar`, with its table test; ASCII, accented Latin, Cyrillic,
Greek, an emoji and U+00A5 pass). Nothing is normalised and nothing is stripped: one refused
character refuses the whole insertion, and the field keeps exactly what it held. A paste and a
drop are looked at before they land and prevented, the text about to be inserted tested at once
and kept nowhere, the one place the page reads inserted text (`lib/secretMotion` still never reads
`InputEvent.data`); `beforeinput` is refused where it is cancelable; at `input` an acceptance gate
stands for everything else (an autofill, a replacement, a commit that could not be cancelled, an
undo that brings a refused character back) and puts the input back to the last accepted value,
which is the field's bound value and nothing else, with its selection (kept at every key,
`beforeinput`, `select` and `selectionchange` outside a composition, so a road with no key and no
`beforeinput`, an `execCommand` or an autofill's shape, puts the caret back where it stood; found
in the security re-review, 2026-12-12); and a composition is held from the form until it ends and
judged then (the browser sends no input after its end): a refused one is put back and its end let
through to the typing motion, marked refused so that it traces nothing. The
gate's listeners run before Svelte's binding, the typing motion and the form (capture listeners
at the input), so the bound value never takes a refused character and the form hears nothing of a
refused edit; and each send decides again (`SecretInput`'s press, merged card and the prompt an
accepted PIN brings; `FirstWayIn` `take`): a secret that holds one is never sent. One line under
the field, where its other lines stand (first in the lock screen's reserved line, which it does
not grow), says "No Chinese, Japanese, Korean text or marks. Nothing changed." (until the review of
2026-12-11 it said "text here", which did not describe a refused curly quote or dash; `strings.ts`
`secretFieldCopy.charsRefused`; one line under the narrowest secret field, Create a vault's cards),
red as the field's other refusals and named by the field's `aria-describedby` while it stands; it
goes at the next accepted edit, any write of the value, a new prompt (a prompt that finds its
field empty writes nothing; found in the security re-review, 2026-12-12) or the focus leaving the
field (ruled 2026-12-12: "it can go at the next accepted character or when the user clicks away;
it need not stay hanging there"). The recovery key's cells
(`RecoveryInput`, the reveal's readback) are another component, `type="text"` with digits only,
and keep their own rule (ruled 2026-12-12): what is not a digit is dropped, not refused — a pasted
key often brings a few spaces or a line break, and the vault decides whether the key is right —
and a fullwidth digit, which an input method's fullwidth mode types there, is taken as the plain
digit it is (`lib/validate.ts` `plainDigits`; until then it was dropped, and the key press showed
nothing). Nothing else is converted.

**Motion.** One vocabulary, in `lib/motion.ts` and the stylesheet's `--dur-*` tokens, kept
equal by hand: *tap* 90 ms (press feedback), *hover* 120 ms in and 160 ms out (a control
answers at once and settles when left), *leave* 100 ms, *fast* 140 ms (enter), *move* 220 ms
(the only long one: a change of scene), *settle* 320 ms (the one deliberate pause, below),
*gap* 60 ms (what arrives waits this long for what leaves), and *wash* 1200 ms (`--dur-wash`,
the fade of a row an operation added, *Lists* below; ruled 2026-10-26). Entering eases out
(`cubic-bezier(0.2, 0, 0, 1)`), save the Vault page's cards' commands and the 'i''s flyout,
which fade on a linear curve, 160 ms in and 220 ms out (ruled 2026-11-29, *Vault page*: on the
entering curve the fade read as none at all in the real window; the 'i' ruled 2026-12-06, *The
'i'* under *On-screen words*); a thing that travels away eases in; a crossfade's exit eases
*out* — fast first, 80 ms for a page — so that no two texts share a spot at readable opacity,
which is what a ghost is. Nothing travels more than 12 px; one thing moves at a time, staggered
by at most 40 ms; nothing loops but the touch rings, the 14 px waiting ring of a preview on
its way (ruled 2026-10-14) and of every other wait the user started (the pending ring, *The
foot*, ruled 2026-10-18), the foot's moving segment while an operation's total is not known, the
rail's spinner while anything runs (*Rail*, below; ruled 2026-11-04), and the YubiKey's LED on the lock screen while it listens (ruled
2026-10-17: there the motion is the state), each standing still under reduced motion.
`prefers-reduced-motion` zeroes every duration — the script reads the media query when a
transition starts, the tokens collapse to 0 — and the settle with them.
- *The recovery key's band* (ruled 2026-12-10, in the real window): a way taken plays on the
  band's one button, the label out over *leave*, a tick in a circle in over *fast*, the *settle*,
  the tick out over *fast* as *Done* arrives a *gap* later over *fast* — 760 ms, the button's size
  fixed and the focus on it, no press taken meanwhile; at once under reduced motion, where the
  second click of a double click is still refused.
- *Typing a secret* (the typing motion, ruled 2026-12-11). The owner asked, 2026-12-10: "Can we
  add a motion when the user types a password? Design the visible and the hidden state
  separately. Typing should become smoother, and especially when the field is already full the
  user should feel that they are typing or backspacing, instead of almost no visible change once
  the text has run up against the right edge." After typing into a page that compared three
  designs, the owner ruled: "Choose C. Strength: Plain. Keep the fade. Keep the fade-out and
  fade-in at the switch but it can be faster. And the ground of selected text is the light green
  of the Dots design, not the default blue." So, on every secret field (`SecretField`: the PIN,
  an unlock's password, the new password typed twice with its eye in the four dialogs and in
  `SecretInput`'s prompts, the management key; the recovery key's cells are another component and
  have none), design C, *step and trace*, at its plain strength (`lib/secretMotion.ts`):
  - *The trace.* Every edit leaves a trace under exactly the characters it changed, in both
    states: a character added, a cell of the accent at a 22 % wash with a 2 px bar at its foot
    (whole device pixels) that rises 2.5 px into place over the first half of *move* and fades
    on the exit's curve; a character removed, a cell of the removal ink that narrows into the
    caret, sinks and fades over the same *move*. The removal ink is the third ink at 22 % in
    light and the second at 36 % in dark (`--trace-out`, `--trace-out-wash`), where the third at
    22 % all but vanished: a Backspace reads as clearly as a key. In both states the cell is
    placed cell by cell, one per grapheme cluster as Chromium draws its bullets, so it sits under
    the right bullet after an astral character, a combining mark or a ZWJ sequence (ruled
    2026-12-11, with the field that stays a password field; until then the hidden state counted
    code points, a cell off after a combining mark, and the shown state measured a prefix on a
    detached canvas; that measuring is gone, and the canvas measures the constant "0" alone). A trace whose cell is outside the view (an undo in a full
    field) is not drawn.
  - *The step.* When the text is wider than the field, the row itself steps one character's
    advance at the end, carried by holding the browser's scroll and easing to the new one, and
    for a Backspace at the end by a padding allowance of that advance, so a new character comes
    in from the edge and a removed one leaves. It lasts *fast*, cut to three quarters of the last
    gap between keys (`motion.ts` `RHYTHM`), so under a held key each step ends before the next
    key comes; a longer jump (a paste, Home) steps its last advance, the rest at once; an edit in
    the middle is left to the browser. The shown row's layer moves with the bullets in the same
    frame, its clip following the padding allowance (measured: never a frame behind by a thousandth
    of a pixel). Nothing queues: a key, a press or a blur brings the last state at once.
  - *The left edge.* The focused field's surface fades over the first 20 px of glyphs while its
    text runs out of sight on the left, growing over the first advance of scroll and standing
    back while the caret is within its reach; it covers the shown row's layer as it covers the
    bullets. It is a state, not a motion: it stays under reduced motion.
  - *The eye's turn* keeps its fade-out and fade-in, faster: *fast* in all, half out and half in
    (`motion.ts` `TURN_OUT`; the study took *leave* then *fast*, 240 ms). To shown, the bullets'
    ink fades out and the drawn characters' fades in; to hidden, the characters go at the press (a
    hidden row holds none a turn longer) and the bullets' ink comes in over the in share. Nothing
    of the input changes (ruled 2026-12-11: it never leaves `type="password"`; the type turned at
    the midpoint until then, and the caret, the selection and the scroll were put back), so the
    caret, the selection with its direction and the scroll are untouched by construction. The
    row's state turns at the press, as it always did, and the eye's name and pressed state with
    it; the press is counted, so the motion turns for the eye's own press and at once for any other
    change: a reset during the turn (the window left, a lock, a new prompt, a send) is the last
    word, the layer emptied at once whatever the fade was doing and the bullets' ink back. At once
    under reduced motion and under a contrast theme.
  - *A selection* is the app's own on every secret field, in both states (`::selection`, the
    accent's line under the ink, ruled 2026-10-17; the prototypes had not copied the rule): while
    text is selected the layer draws nothing, neither trace nor edge, so nothing covers it.
  - What it reads. For the motion, nothing but the value's length, the selection and the scroll
    leaves the input, and a prefix's cells are counted, used at once and dropped, in both states;
    `InputEvent.data`, which carries the typed characters even in a password field, is never read;
    the detached canvas is given the constant "0" alone. The shown row's characters are the one
    exception (*A secret field stays a password field*, above). The motion's layer is one
    `aria-hidden` span after the input and the shown row's layer, taking no pointer and holding no
    text, displayed only while it draws and placed on the input's box by the script (a positioned box around the input changed
    how the field was painted beside a running animation, measured the same day): the input keeps the
    browser's own editing, caret, selection, clipboard rules, undo and accessible name, and a
    screen reader hears nothing new. The app's own writes of the value (a refused PIN cleared)
    fire no input event; the motion follows them quietly, ending what runs and drawing nothing,
    and a shown row is drawn again from the value at every one of them, whatever the motion was
    waiting for (*A secret field stays a password field*, above; the security re-review, 2026-12-12).
    At rest the field is what it was, pixel for pixel. Under reduced motion there is no trace and
    no step; under a contrast theme the trace is drawn in Highlight and GrayText and the edge in
    the Canvas.
- *Unlock.* One panel changing in place (ruled 2026-10-17, in place of the three cards' motion;
  every duration is a token of the vocabulary above, and reduced motion zeroes it):
  - *Listening for the YubiKey*: the LED on the key art breathes, its opacity 0.35 to 1 and back,
    a 1.6 s loop eased in and out; still under reduced motion, where the lead says "Waiting for
    your YubiKey…".
  - *The YubiKey found*: the LED holds solid for 200 ms while the step's disc pops its check
    (180 ms, the pop curve); then the panel cross-fades to the PIN's step, the old content leaving
    over 140 ms fast first and the new arriving over 140 ms a gap (60 ms) later — every view of
    the panel crosses so, its views sharing one place. The leaving view leaves as it was: it never
    redraws with the next step's facts (the PIN's fields stay as the touch arrives, the touch's
    words as it times out). The panel's height eases from the old view's to the new one's over
    the same 220 ms as a scene change, on the entering curve, what overhangs it clipped at its
    stroke meanwhile; between crossings it is the view's own, so a line arriving inside a view
    moves nothing late (ruled 2026-10-17; the bottom edge jumped at once to the taller view).
    With an archive the lock left open, its line fades as the PIN's step comes in and its room
    folds, the card rising 64 px over the same 220 ms (*Archives open while the vault is locked*).
  - *A wrong PIN*: "Wrong PIN." cross-fades into the field's reserved line, 140 ms; nothing below
    moves.
  - *The PIN accepted, the touch*: an overlay with the touch's gradient fades in over the whole
    stage, 220 ms on the entering curve — its opacity moves, since a gradient cannot transition —
    the panel's fill, stroke and shadow and the stage's mark fade out with it, the
    mark's room kept, and the rings start their 2.4 s pulse. The caption follows the page's row
    frame for frame: the shell brings it to the same green, and its text to white, over the
    same 220 ms on the same curve (§2.4). A touch already up as the lock scene arrives — a
    pending touch adopted by an unlock begun over an open archive — comes in with the scene,
    and the caption with the window's first row, which turns green only as the rising scene's
    top edge reaches it, past half the scene's 220 ms.
  - *Touched, opening*: the rings stop and hold at half; the lead and the receipt cross-fade,
    140 ms. No colour changes: the green stays through the derivation and the release.
  - *Done*: the check disc pops where the rings' core was (from 60% with a little overshoot,
    240 ms on the pop curve), the word — *Unlocked* — in the middle and the vault's name under the
    open padlock, and it stays for the settle (320 ms), so the ceremony has a full stop. Then the
    lock screen lifts (8 px up, fading fast-first, 160 ms), the caption following the page's
    row frame for frame back to the ground as the green goes with the scene, and, a gap later,
    the shell arrives:
    the rail slides in 12 px from the left and the layer rises 8 px, 220 ms, the layer 40 ms
    behind. The store holds `settling` for the settle after the state says Unlocked, and the
    lock screen keeps rendering the ceremony meanwhile — the state's event can land a few
    milliseconds before the ceremony's Done, and without the hold the screen fell back to rest
    for that instant and the check was never seen.
  - *The touch timed out*: the rings stop, the overlay fades out over 160 ms on the exit's curve,
    the stage's ink and its mark returning with it over the same 160 ms — dark words never stand
    on the green — and the neutral message arrives on the panel, on the touch's step. The caption
    follows the page's row frame for frame back to the ground over the same 160 ms, its text
    Windows' own at the end; a lock or a cancel mid-touch fades the same way, and a timeout
    that comes while the green is still arriving turns the fade back from where it is, over the
    shorter time the browser gives the reversed one.
  - *In a dialog* the same beats play inside the box (Controls, below): the found LED's hold, the
    views crossing in one place, and the touch's wash filling the body with the box's stroke
    fading — in over 220 ms, out over 160 — while the foot band stays (ruled 2026-10-17).
- *Lock.* The reverse: the shell sinks 6 px and fades fast-first (120 ms) and, a gap later,
  the lock screen rises in (220 ms); the lock screen's header shows the open padlock and closes it over the first 160 ms.
  While unlocked the status chips show the open padlock. Neither scene draws the brand: the
  window's caption names the app (ruled 2026-11-01; until then the mark and "Enfold" rested at
  the same point in both scenes, the rail's top-left corner, so it travelled only with its
  scene's own entrance).
- *Pages.* The outgoing page fades in place, fast first (80 ms); a gap later the incoming
  fades and travels 160 ms — from the right 10 px going into an archive, from the left 10 px
  coming back, up 6 px for a rail switch — in the old one's place, the layer being a grid so
  nothing jumps. The layer's foot is not part of the page and does not travel with it: one bar
  below the pages (`LayerFoot`), 34 px and the window's status bar (*The foot*, above; ruled
  2026-10-18), the page's note on the left at rest — set by the page
  (`store.footNote`), faded in when the page changes and updated in place otherwise — giving its
  place to the running operation and the done line in turn, and the
  lock state on the right, always: the open padlock, the nearer of the idle
  and the absolute deadline, since the absolute cap locks regardless of activity (ruled
  2026-09-12 after a review found the foot reading the idle deadline alone), said quietly
  (ruled 2026-10-14, refining 2026-09-12's countdown that ticked every second all day): with
  the idle deadline nearer, the rule — *Locks after 10 min idle* — since any input resets it;
  with the cap nearer (or equal: no input moves it), the clock time — *Session ends 16:42*;
  and only in the last 60 seconds a count, *Locks in 0:42* or *Session ends in 0:42*, in the
  attention colour (`lib/format.ts` `lockLine`; the minutes are the status's
  `IdleEffectiveMinutes`, ruled 2026-10-17; the page's clock still moves once a second,
  the text only when its form or the count changes), *Stay unlocked* in the idle deadline's last
  minute — and *Lock now*
  while unlocked, the standing notices' button before them; the closed padlock, *Locked* and *Unlock* while locked with archives still
  open (ruled 2026-10-17: it read *Keystore locked*).
- *Lists.* (ruled 2026-10-26, phase 4b of the design review's direction 4, "status gets a home
  and an ending"; `lib/motion.ts`). Of a list only its body moves — never its header, the
  commands or the pane; the banners above it open and close their height (below), and the body
  slides for them without moving itself — and the keyboard focus stays where it was, since the rows are moved
  in place and never remounted:
  - *A change of folder* fades the file list's body in over the fast duration (140 ms) on the
    entering curve while it travels 8 px: from the right going deeper, from the left going up or
    across — judged on the crumbs of the listing that landed, so a folder gone from under the
    page that leaves it higher up comes in from the left too (`travel`, `slideIn`). The travel
    moves in whole device pixels (`slideSteps`: a keyframe every 1/14 of the time along the curve,
    each snapped to 1/dpr px and held), since a body painted at a fractional offset drew a seam
    at every cell's edge across the selection's wash and the focus ring. The Archives list does
    the same for a change of view: into the Forgotten view from the right, back from the left.
    The file list's table clips its own sideways overflow, so a body coming in from the right
    never makes the card scroll sideways: it stood 8 px past the card's edge for the 140 ms and a
    sideways bar flashed along the card's foot on every way into a folder, an empty one's most
    plainly (the user, 2026-11-03); the list never scrolls sideways, and the clip makes no scroll
    box of the table, so the header still sticks.
  - *A row an operation added* — an add's added and created records on the archive shown, the
    folder *Create folder…* made — wears half the selection's wash (`color-mix` at 50% with
    nothing) fading out over *wash*, 1200 ms, on the exit's curve. It is a layer over the row's
    own fill, so the selection and the focus ring are untouched. The store keeps those ids 4 s
    (`FRESH_HOLD`) and drops them on a change of folder.
  - *A row a Delete takes* fades out over *leave*, 100 ms, before the Delete is sent, and stays
    faded until a listing no longer holds it, whichever re-read brings that; a refusal brings it
    back with its error bar. A *Move* takes its rows away without a fade.
  - *A stateful banner* in the notice slot (*Notices and their tiers*) opens and closes its
    height — the grid's row from `minmax(0, 0fr)` to `minmax(0, 1fr)` with its opacity, over
    *move* (220 ms) on the entering curve, clipped while it moves — so the list under it slides
    rather than jumps (`unfold`); a banner already standing when its page is drawn does not
    animate. An InfoBar in flow opens and closes its height the same way; a floating one comes
    in with a 6 px drop over the fast duration, leaves with a fade over *leave*, and the others
    close up behind it.
  - *The viewer* (§6, *The viewer*) fades in over the fast duration and travels nothing; it goes
    at once when closed.
  None of it plays under reduced motion: the tokens collapse to 0, `--dur-wash` with them.
- *Rail.* The rail is a NavigationView (ruled 2026-10-17; its shape ruled 2026-10-18, phase 4a
  of the design review's directions 3, 6 and 10; `lib/rail.ts` decides what it shows,
  `Rail.svelte` draws it). **Expanded**, at a window of 1008 px and more, it is 212 px
  (`--rail-w`), and holds from the top:
  - **the vault head**, first since the brand row above it went (ruled
    2026-11-01: the window's caption names the app): the vault's name in
    the strong weight (the setting first, §3; "Vault" with no vault yet)
    over its state in the lock header's own words — *Unlocked*, *Locked*,
    *Unlocking*, *Needs setting up*, … — in the caption's second ink: a quiet button with the
    items' hover and press that goes to the Vault page, never itself drawn current (the *Vault*
    item is);
  - *Archives*, then **a row for each open archive** under it — those `VaultStatus.Opened` names,
    in its order, and the page's own before a status names it, so several stand after a lock
    left more than one open: indented, 32 px, the archive glyph at 16 px, the name cut by an
    ellipsis with the app's tooltip while it is cut, the row drawn current (the fill, the pill,
    the glyph in the accent) while its page shows. A click shows that page as it was left, or
    opens another archive's, leaving the one shown (§2.3). At its right a 20 px × titled "Close
    Photos 2024" is the graceful leave (§2.3); it is gone while a *Close* has left the archive and
    something still holds it, since a second leave does nothing and *Force close* is the head's
    and the Archives page's. While an operation runs on the archive — any kind, a reclaim
    included, but a drag out in its hover, and an add the page started that has said nothing
    yet (the Archive page's own rule, `lib/ops.ts` `busyOp`) — the × gives its place to **the
    rail's spinner** (ruled 2026-11-03, the user's: one archive does one thing at a time, so its
    row says it; a spinner with no percentage since 2026-11-04, the user's, *The foot*): the
    *Archives* item's own, 14 px in a 16 px box, an arc of the accent with round ends, 22
    hundredths of the circle (about 100° with its ends), over the whole circle in a pale tint
    of the accent (a quarter of it), turning linearly at a steady pace, once every 1.4 s
    (`--loop-spin`; 1.8 s read as slow in the real window, ruled 2026-11-04), slower than the
    pending ring's turn once a second; only the dash's offset
    moves. Every spinner on screen, the *Archives* item's included, is in one
    phase, each animation anchored to the document timeline's origin (`Rail.svelte` `inPhase`),
    so two or three archives busy at once turn as one; under reduced motion it stands still, the
    arc from 12 o'clock. Under a contrast theme the arc is Highlight with no track (a GrayText one
    outweighed it), HighlightText on a hovered item (§6, Controls). It stands centred where the × stood, the name's room unchanged,
    and is hidden from a reader: the row's tooltip, shown whether or not the name is cut, and its name
    say the archive and the operation, "Photos 2024 · Adding 20 files" (a busy reason's words
    without its tail, `lib/rail.ts` `rowBusy`). The row still opens the archive, from its spinner
    too; the × comes back when the operation ends, and the head's *Close* stays as it was,
    draining (§2.3);
  - *Vault*; the gap; and under a stroke, *Settings*.
  An item has no card of its own — the current one used to be a raised white card with a
  border, a shadow and bold text. The current item is the same subtle fill as a hover, at the
  regular weight, with a 3 × 16 px accent pill inside its left edge and its icon in the accent.
  Hover tints in over 120 ms and out over 160 ms — the ink at 6% over the ground, a tint that is
  seen in both themes (ruled 2026-10-14; `--surface-alt` was not); a press is instant (4%, the
  text to `--ink-2`); the current item's pill grows from its middle (160 ms, *out*; ruled
  2026-10-14, it was 180 ms) and the previous one's shrinks. While an operation runs, *Archives*
  wears the spinner of *The foot* (above; ruled 2026-10-18, a spinner since 2026-11-04) at its
  right edge, in phase with the busy rows'. **Compact**, below a 1008 px window
  (NavigationView's LeftCompact; `--rail-w-compact`, 48 px; the same query on `.shell`), it is a
  column of icons on its middle line, with no brand (ruled 2026-11-01; the mark
  stood alone under the toggle): a 32 px toggle (the hamburger, "Open navigation"),
  **the vault's state button** — a 32 px padlock, open while unlocked and closed
  otherwise, whose press is the foot's own act (*Lock now* while unlocked, *Unlock* while locked,
  in any other state the lock scene, which says what comes first) and whose name and tooltip say
  the vault, its state and that act, "Personal vault · Unlocked · Lock now" — then the items as
  40 px icons, each open archive as its glyph indented under *Archives* with no × and no spinner
  (the *Archives* icon's mark says it), so nothing on the compact rail closes an archive by
  accident (the page's *Close* is the way), the operation's
  mark off the *Archives* icon's corner (*The foot*), and *Settings* at the foot. The toggle opens
  **the flyout**, NavigationView's labels: a box beside the rail on the menu's surface, stroke and
  shadow, under the dialogs' smoke, holding the expanded rail's rows — the vault head, the items,
  the open archives by name — without the ×; it enters as a menu does, the arrows walk it, and
  Escape (the focus going back to the toggle), a press outside, a choice or the window widening
  closes it. **The rail's tooltips** are the app's own (*Controls*, below) — every icon of the
  compact rail, and the expanded rail's cut name and its × — and stand 4 px to the right of their
  item, centred on it (the child row is the anchor, so a name's tip clears its ×), falling back
  below only when the window has no room on the right: under their items they covered the next
  one, 36 to 40 px below (ruled 2026-10-18). Retired with this shape: the "Leaves Photos 2024"
  title on every rail item while an archive's page was open (ruled 2026-10-14 as an interim hint
  until the rail showed the open archive as a place of its own, which it now does, and untrue
  since leaving is explicit, §2.3), and the rail items greyed while locked.
- *Menus.* The `<select>` stays native and its picker is styled (`appearance: base-select`,
  Chromium 135+; WebView2 152 here): the list appears whole, falling 4 px and fading in over
  140 ms, rows tint on hover (120 ms), the chosen row wears the accent wash while the list
  fades out (100 ms). An older runtime ignores the declaration and shows the system popup,
  unanimated and unchanged. The app's own menus (`MenuButton`, `ContextMenu`; `lib/menu.ts`) are
  one shape (ruled 2026-10-18, phase 4a): a menu is groups of items with a separator between one
  group and the next, never one first, last or doubled; an item may carry its icon; a command's
  key stands at its right in the caption's second ink (*Create folder…* Ctrl+Shift+N, *Preview
  pane* Alt+P, *Delete archive…* Del); a setting carries a tick while on (`menuitemcheckbox`); a
  command that destroys is in the danger ink; a greyed item stays reachable by the arrows, does
  nothing when chosen, and says its reason in a few words as a second caption line under its
  label — on the row menus of both lists, the blank areas' menus and every menu the Archives
  page's one table feeds (§13, `archivesCopy.why`), a phrase with no closing full stop ("Nothing
  to paste", "This archive is closing", "Restore it first" — ruled 2026-10-26: the Archives
  page's table alone ended in one, and "Forgotten. Restore it first." became "Restore it first").
  The caption starts under the label's first letter and runs under the key to where the key
  ends, wrapping there: it never widens the menu, whose width its first lines and its minimum
  set (ruled 2026-10-27; it had wrapped in the label's own column beside the key). One reason
  keeps to one line and widens the menu instead: a busy archive's, "Adding 20 files… wait for it
  to end", which broke after "wait for it" (ruled 2026-11-03; §6, *The busy archive*) — on the
  row and blank menus, on the toolbar *More*'s *Move to…*, and on its *Delete archive…* when
  that is greyed behind a compaction or a re-key; the vault's own sentences under *Delete
  archive…* still wrap. The line is the menu's floor, so *More*, whose box hangs from its 32 px
  button, widens with it too (the page review of 2026-11-03 found the line running past its card).
  A reason the screen already gives is not said: the toolbar *More*'s *Move to…* with nothing
  selected is greyed with no second line (ruled 2026-10-27, §6).
  Two menus still say a reason in the full sentence of a button's title and keep its full stop
  until their own short phrases are written: an archive's page's toolbar *More* while the archive
  drains ("This archive is closing. Nothing more can be done in it.", `archivePageCopy.closing`,
  on *Move to…* and *Delete archive…*) and on *Delete archive…* while locked or Tampered
  (`archivePageCopy.deleteNeedsUnlock`, `deleteTampered`), and the Archives page's *View* on
  *Forgotten* with none forgotten ("No archive is forgotten.", `archivesCopy.noneForgotten`). An
  enabled item says nothing more, its title staying the native tooltip — unless it carries a
  note, a fact needed before choosing it, drawn in the same caption line (`MenuItem.note`,
  `secondLine`; a greyed item's reason wins over it): today only the file list's *Paste* of files
  cut in Explorer, "The originals stay where they are" (ruled 2026-10-26, §6, *Paste*); a menu
  whose items change while it stands is placed again, so a late caption keeps it whole inside
  the window; a menu over a
  box that clips (the Archives pane, the bottom panel) is drawn over the window against its
  button, above it when there is no room below; a long menu is capped in height and scrolls; an
  item whose name is cut takes the app's tooltip. **The context menu is the app's own** (ruled
  2026-10-26, phase 4b of the design review's direction 7, Explorer's habits): a right-click opens
  `ContextMenu` on a row of either list, on a list's blank area, in a text field that is not a
  secret, and on a value in an archive's *Details* dialog (§13). 2026-09-06 turned WebView2's own
  context menu off — its *Save image as* wrote a decrypted preview to Downloads — and that ruling
  stands and is untouched: this menu is drawn by the page, offers only the app's commands, and is
  not WebView2's. It is drawn as a button's menu is (above) and adds two marks: **the default
  item** — what Enter and a double-click do — **is bold and first**, and **a command's key stands
  at its right** in the caption's second ink, in the words a title puts in parentheses
  (`strings.ts` `keyNames`, which `keyTitles` reads, so a menu and a title never name a key two
  ways: *Open* Enter, *Extract…* Ctrl+E, *Rename…* F2, *Move to…* Ctrl+Shift+M, *Delete…* Del,
  *Create folder…* Ctrl+Shift+N, *New archive…* Ctrl+N, *Open file…* Ctrl+O, *Details…*
  Alt+Enter, *Cut* Ctrl+X, *Copy* Ctrl+C, *Paste* Ctrl+V — the field's and the file list's, one
  key name — *Select all* Ctrl+A). It stands
  at the pointer, or — opened by Shift+F10 or the Menu key — 8 px in from the focused row's left
  edge and under it, where Explorer puts it (`lib/menu.ts` `keyAnchor`), a row scrolled out of
  sight first brought into view the nearest way, clear of the header; either way it is pulled
  back inside the window. Opened by the keyboard its first item takes the focus; opened by the
  pointer nothing is highlighted until an arrow is pressed. The arrows walk it, Enter and Space
  take an item. Esc or Tab, a press elsewhere, the mouse wheel, a resize or the window losing the
  focus closes it, and so does a scroll under it once it has stood two frames — the scroll that
  brings its own row into view as it opens does not. Esc, Tab or a command puts the focus back
  on the row or the field it was opened from — a blank area's menu opened by Shift+F10 with no row
  focused has no row to return to, and the focus falls to the document's body as the menu goes
  (harmless: the list's keys still answer there); a press elsewhere leaves the
  focus where that press put it. The WebView's own `contextmenu` event that follows the key on Windows, within 600 ms, is
  that key's echo and is spent (`KEY_ECHO_MS`). The menus of the two lists are the Archive
  page's (§6, *The Archive page's menus*) and the Archives page's (§13, *The row's menu*).
  **A text field's menu** is *Cut* · *Copy* · *Paste* · ─ · *Select all*, on a right-click,
  Shift+F10 or the Menu key in the field, through one action (`lib/fieldmenu.ts` `use:fieldMenu`)
  that every plain field of the app wears — `TextField`, the Archives page's Filter, the record's
  name and description, the extract destination, the delete dialogs' typed name, the import
  path, an unlock method's name. *Cut* and *Copy* act on the field's selection and are greyed
  with none; *Paste* reads the clipboard through the WebView (`navigator.clipboard.readText()`),
  only when chosen, and writes it over the selection, and where the WebView refuses that read
  the item is greyed with "Use Ctrl+V", the key that still pastes; *Select all* selects the field,
  greyed while it is empty; a read-only field keeps *Copy* and *Select all*. **A secret field
  gets no menu at all**: the PIN and the password (`SecretField`), the recovery key's cells
  (`RecoveryInput`) and its readback (`RecoveryReveal`) carry `data-secret`, and the action
  refuses any field inside that mark or of type password, so a secret never passes through the
  page's menu code; a right-click there does nothing, WebView2's menu being off.
- *The save bar* (`SaveBar`) **has one job** (ruled 2026-10-18, phase 4a of the design review's
  direction 10): text that can be wrong in between — today the name and the description of an
  archive, behind the Archives page's pencil (§13) — is staged and saved by the bar. A choice
  applies the moment it is made, as Windows applies one, so a page made of choices has no bar:
  the Settings page and the lock times it was built for first (2026-09-07) apply each choice at
  once (§6, *Settings*; §3). Edits are staged, never saved on change: the page shows saved ⊕ draft and *derives*
  what is pending by diffing the two — dirty is never stored, so an edit put back by hand
  un-dirties itself; only what the user may change counts (a forgotten record's fields do not).
  While nothing is pending there is no bar. While something is, a frosted bar (`backdrop-filter`, the standard property alone — the
  `-webkit-` twin was found to be the only one the minifier kept, and the engine does not
  honour it, so the frost never rendered in a build; ruled 2026-09-12) (the surface at
  88% over a blur — enough to read through, not enough to read the content behind it — with an
  inset hairline so its edge reads) rises 8 px and fades in (fast) at the
  foot of the scroll pane — in flow after the content and sticky 12 px above the pane's bottom,
  so it can never cover the last row for good, nor the rail — and sinks 8 px and fades out
  (leave) when the last edit is reverted, discarded or saved. It names the changes rather than
  counting them: an accent count pill, then as many chips as fit — "Name · Photos 2025" (the
  field's own name);
  "+ label" and "− label" in the accent wash and the danger wash where a change adds or removes
  something — the rest folded into "+N more…", a click on which opens a popover of exactly the
  folded ones (fast, scaled from 97%; leave). Then *Discard* and the accent *Save changes*.
  Invalid input greys Save and says why in one red sentence at the bar's left, with the bar
  framed in the danger line; the field is marked in place too (`aria-invalid`), so the greyed
  button is never the only signal; Discard stays enabled. Saving disables both from the press,
  and once the save has taken 300 ms *Save changes* shows the pending ring and reads *Saving…*,
  as wide as it was (*The foot*'s pending ring, ruled 2026-10-18; it swapped the label at once
  and showed no ring). Success is the bar leaving — nothing else says so, a save of a name being
  no operation with an ending to report; failure is
  the page's error InfoBar, and the draft stays, so Save can be pressed again. Discard is one
  action, instant, unconfirmed. Ctrl+S saves while the bar is up and valid. The draft survives a
  visit to another page (the store keeps it). Validation is delta-aware where that applies:
  only a problem the edit introduced blocks Save; one that was already there is shown, not
  wedging an unrelated change. The page's controls press the way every control does; the
  bar's buttons dim to 85% while pressed.
- *Responsive.* The window never goes below 880 × 560. A page's two columns merge when the
  layer's body is narrower than 840 px, and a settings row stacks — the title, its line, then
  the control on a line of its own — when its card is narrower than 470 px; both are container
  queries, not viewport ones, so a narrow column stacks its rows while a wide one keeps them
  side by side. The save bar wraps its chips onto their own line at the same width. The rail
  turns compact, 48 px of icons with its flyout, below a 1008 px window (*Rail*, above; ruled
  2026-10-18) — a window query, since the rail is the shell's and not a page's. The Archive page's file table is the same kind of rule as the pages': it drops
  *Modified* first and *Type* next as the list narrows, measured on the list itself (a named
  container on the split; ruled 2026-10-18), Name and Size always, so the name column always
  keeps room (§6, the Archive page, for the widths); the Archives page's details move from the
  side pane to the bottom panel below 872 px of body (§6). The two kinds of query meet at the
  rail's switch: at 1008 px the expanded rail leaves the list below Modified's fold, and at
  1007 the compact rail gives the room back, so Modified returns — each width shows what fits
  its own list.
- *The locked banner* is one line of 40 px — on the Archives and Archive pages in the attention
  tier with its first sentence strong (*Notices and their tiers*; ruled 2026-10-18, it was the
  plain bar), on the Vault page the plain bar inside the page's 760 px column: its text vertically centred, its buttons (*Close*
  on an archive's page, *Close archive* or *Close all* on the Archives page, then *Unlock*) the small ones (28 px), the padding 6 px above and below (ruled 2026-09-11 after the text sat below the button's
  middle) — 40 px is the line's minimum, not its cap: a window too narrow for the sentence
  wraps it, and the line grows rather than cutting it.
- *The focus ring on a selectable row* — a row of the file list or of the Archives list — is
  an even 2 px ring drawn inside the row (an inset box shadow on its cells, never an `outline`
  on the `<tr>`, which Chromium draws per cell, unevenly, and lets the row's bottom border
  thicken; in a contrast theme, a box drawn over each cell in the system's colours, as
  *Controls* below says), in a green a step darker than the selected row's own ground
  (`--focus-row`, one token per theme), never the black outer ring of buttons and inputs (ruled
  2026-09-11); and the ring keeps its right edge at every width — the file list gives up its
  Modified and Type columns below two widths, and the edge moves to the last cell still shown
  (ruled 2026-09-12 after a review found it open there).
- *Dialogs stay put.* A dialog that offers a choice — a *Cancel*, a *Skip*, a *Replace* —
  does not close on a click outside it: the click is nothing (ruled 2026-09-10, "they have a
  Cancel"); Esc is *Cancel* where there is one, *Close* where the one action is *Close*, and
  *Skip* in the extract's conflict question (its corner close too) and in the refused-name
  question (every waiting name's *Skip* with its tick on), the compare list's *Cancel* skipping
  them all — never *Replace* (§3); while a
  dialog is up the page behind it is inert (`inert` on the shell), so no list shortcut fires. Only a dialog whose one act is *Close* —
  the details modal, the results dialog (its *Copy details* beside *Close* taking nothing away)
  — closes on the backdrop as
  well. A popover (a menu) closes on any click outside, as menus do. The Archive page's dialogs
  that ask for a name or a path — *Rename…*, *Create folder…*, the extract dialog, a refused
  name's *Rename…* — are forms (ruled 2026-10-14; the Archives page's *New archive…* is not one
  yet), and so are the lock screen's dialogs that take a name or a password — *Create a vault*
  (and *Rebuild the vault*), *Finish setting up* and the import dialog (ruled 2026-10-17; Enter in
  their password fields did nothing): each one's accent action is the submit button, so Enter in a
  field presses it, under the form rule — a greyed one leaves Enter doing nothing — and Esc still
  cancels; Enter on a card's radio or the tick presses it too, as WinUI's default button does, so
  Enter on the YubiKey's card starts the ceremony with the name it has (optional); it opens with the focus in its first field to type in, the caret at the end —
  *Rename…*'s with the stem selected, the create dialog's in the name — never a read-only one (the
  import dialog's path, which its *Choose…* fills) nor one inside a closed card; one with no field
  to type in yet opens on its submit button when that is enabled (*Finish setting up*'s
  *Continue*, until a card opens) and on its box when it is not (the import dialog before a file is
  read). Every other dialog takes the focus on its box, save the close question and the quit
  question: forms with no field, each opens with the focus on its submit, *Quit*, which Enter
  presses (§2.3, ruled 2026-10-17; §2.4, ruled 2026-11-03). A form that asks a question and has no field to type in — *Remove <name>?*, the
  password's *Change…* and *Turn on…* — opens with the focus on its question's checked answer
  (the radio checked in its `fieldset`), so that the question and the answer are read before
  anything else, and Enter there presses the submit (ruled 2026-10-27); the replacement's
  dialog, a form with no question and no field, opens on its submit, and the Re-key dialog,
  which is not a form, on its box. A dialog whose height changes with a choice made in it is
  anchored at the top (ruled 2026-10-17: centred, each card that opened moved the title up, from
  123 px to 20): the create, finish-setup and import dialogs stand with their top at a tenth of
  the window, never lower than where a 780 px box would stand centred (the create dialog's
  tallest state, 775 px, rounded up) and never nearer the edge than 20 px — 20 at an 820 px
  window and below, 108 at 1080 — and grow downward only, their body scrolling past 20 px from
  the bottom as every dialog's does (the import dialog's backup with the YubiKey's card ticked
  is taller and scrolls at 820 px, above). Every other dialog is centred.
- *A name in a dialog* (ruled 2026-11-03, after the user's add conflict, whose file name ran
  past the box's edge and gave its body a sideways scrollbar while the file's row under the
  title was cut without saying so). A user-given name — a file's, a folder's, an archive's, a
  vault's, a YubiKey's label — said in a dialog's title or in one of its rows (the add
  conflict's names and its *Replace* row, the compare list, *Move to…*'s tree, the results
  dialog, the merge list, the extract's *Everything in …*, the import's *Replace this vault (…)*
  tick) is one run that never breaks: the box widens from its ruled width (460, 520 or 640)
  until the longest such name stands whole, up to a cap of 640 px — the wide dialog's own, so
  no dialog is ever wider than the widest one ruled — or the window less the 20 px every dialog
  keeps at each side where that is less, which it never is from the 866 × 554 minimum (826)
  up; past the cap the name is cut at its end with an ellipsis, as the
  lists and the crumbs cut a name (the middle cut is the record's for a path alone, *Kept in*),
  and the app's tooltip holds it whole while it is cut (the compare list's holds the whole path,
  and always). A title wraps its words at its measure around the name, which takes a line of its
  own when it must; the punctuation glued to it, a title's "?", goes with it and is cut with it.
  The width is settled as the dialog opens, from the names it shows then, and again when its
  title changes, and never narrows while the dialog is up; a name drawn later, a folder *Move
  to…*'s tree opens, is cut at the width taken. Anything else too long for its line — a path, a
  name in a sentence or in a field's label or hint — breaks where it meets the edge, as the
  refused-name question's long name always did, and *Delete archive…*'s name to type is never
  cut but wraps on a line of its own under its label. So no dialog scrolls sideways for any name,
  R20's 255 code units or an archive's longer one (the mock, 1086 × 694 and 866 × 554 in both
  themes, names of 255 and 120 code units: every dialog body's scrollWidth is its clientWidth).
- *Type and spacing* (ruled 2026-10-17; the sizes inherited from the mockup — 12.5 and 11.5
  among fifteen, on a 1.45 line — are gone). Six type tokens and no other size, each on a
  whole-pixel line: caption 12/16, body 13/20, strong (600) 13/20 in Segoe UI Variable Text;
  section 16/22, sub 20/28 and hero 28/36, all 600, in Segoe UI Variable Display. Body is
  prose and the name in a list; caption is every other cell, a table header, a hint, the foot,
  a chip; strong is a field label and a setting's name; section heads a section; sub is a
  page's and a dialog's title; hero is the touch's lead and nothing else. Mono is 0.92 of its
  line's size, in the second ink. Text that is meant to be read is the second ink at the
  least (`--ink-2`, 6:1 or better on every ground and wash in both themes); the third (`--ink-3`) is
  for what is not read — a placeholder, a disabled label, the "—" of an empty cell, an icon.
  On the painted ground (*Controls*, below) the rail, the lock stage and the splash take the
  ground's inks (ruled 2026-11-02): in light the second ink a step darker, #47484E for #55565D,
  which keeps 6:1 there (6.1 to 6.6, where the plain one read 4.9 to 5.3), and the third
  #6E6F76 for #83848C on the rail's close x, the step line and the stage's card alone, so that
  the close x, a control whose only mark is its glyph, stands at 3.1:1; in dark both are the
  plain inks, #B5B6BE and #898A93. The cards and tables keep the plain second ink, and with it
  its step under the ink; the stage mark's thin lines keep the plain third.
  No capitals and no tracking: an eyebrow or a step label is a caption as written, in
  sentence case. A link that runs in a sentence takes that sentence's type: in a caption line
  it is a caption, never a step larger than its own words. Every inset and gap is on a 4 px grid (4, 8, 12, 16, 20, 24): a card's inset
  is 16 and a strip's (a bar, an InfoBar) 12 — and 12 for the compact cards of a first
  way in, which must fit a dialog (ruled 2026-10-17); an icon stands 8 from its label, 12
  beside a 20 px icon; the layer's gutter is 24. **The glyphs** are one hand (option A of the
  phase-5 study, ruled 2026-11-01): drawn for 16 px on a 20-unit grid, so that at 125 % a unit
  is one device pixel and a vertical or horizontal stroke, centred on a pixel, draws one solid
  pixel; one 1.5 weight and one corner radius; Windows' metaphor where Windows has one — a gear
  for Settings (it drew two sliders), Explorer's Rename, Move to and View, and Edit's pencil for
  the Archives pane's *Edit name and description* — and *Compact* a glyph of its own, two arrows
  pressing onto a line, so the box is an archive's alone. A glyph is 16 px beside words, in a
  button, a menu, a bar or a list's row (buttons and menus drew 14, which no grid lands on at
  125 %), and 16 for the rail's open archives, a first way in's methods and the touch's glyph
  where a touch stopped waiting, which stood at 20 until 2026-11-02 (25 device pixels at 125 %,
  off the grid and softer than the 16 px glyphs beside them); the sort chevron and a step disc's
  tick (10), the crumbs' separator (12) and a preview's type icon (48, and 96 in the viewer)
  keep their own sizes. The shield and the floppy disk, which nothing drew, are gone
  from the sprite. The fixed heights stay as ruled — the 40 px
  locked line, the 34 px foot (the 42 px op row went with the operation strip, ruled
  2026-10-18), the 44/64 panel, the file list's 36 px rows and the Archives list's 52 px
  two-line ones (ruled 2026-10-18), the 62 px head, and the foot's flyout rows of 40. A fact is
  drawn one way, a label · value list: the label a caption in the second ink, its column as
  wide as its longest label up to 120 px, the value in body beside it and left-aligned,
  wrapping onto as many lines as it needs (ruled 2026-10-17: it was one line that ellipsized,
  and the preview's narrow column cut "71% smaller" off its value) — or, for a path or a hash,
  the label over the value, which wraps and is never cut; the one path drawn on a single line
  beside its label, the create dialog's *Kept in*, is cut in the middle with its drive and file
  name kept and the whole path in its title (ruled 2026-10-17). An option's label — a checkbox's, a
  radio's — is the ink, since it is what is chosen; a description under it is the second ink
  (ruled 2026-10-17; the labels were the second ink and read as hints). A row taller than its
  name's line — every row of the Archives list, whose second line is always there (§13; ruled
  2026-10-18, it was there only with a description), a refused name with its reason — stands every
  cell on the name's first line, where a one-line row's text sits, and grows under it: 52 px
  for an archive (ruled 2026-10-17; the other cells were centred on the whole row). The Vault page's *This vault* is drawn so
  (its name with *Rename…* and its last change beside their labels, its file under its own, all
  one row above the lock times'), as are the backup card's facts (its *Last backup* became the card's status line, ruled
  2026-10-18), the data folder on the Settings page, and the import dialog's facts (ruled 2026-10-17:
  they were a setting row's bold name over a faint line, or a value pushed to the far edge).
  The touch's lead is the hero in a ceremony dialog too, as on the lock screen (ruled
  2026-10-17; it was a 21 px size of its own there).
- *Controls.* Every dialog and popover enters over 140 ms (the box also scales from 97%) and
  leaves over 100 ms; a panel that swaps its content in place — the lock screen's one panel and
  a dialog's ceremony panel, between steps (ruled 2026-10-17; the lock screen's was three cards
  that eased between live and dim) — crosses its views in one place, the old leaving fast first
  over 140 ms and the new arriving over 140 ms a gap later (Motion, *Unlock*). **A ceremony in a
  dialog is the lock screen's stage at a dialog's size** (ruled 2026-10-17: the one panel of
  2026-09-06, for the dialogs too) — the Vault page's acts (*Add an unlock method…*, *Remove…*,
  *Re-key vault…*, *Replace recovery keys…*, *Show recovery key…*, *Export backup…*, the
  password with every YubiKey) and the proof of *Import archives from a backup…* (§13). It has
  no title line of its own: the dialog's title names the act (ruled 2026-10-14, after the title
  was printed twice). Its views are the lock screen's, chosen by the same rule and turned the
  same way: the key art while a YubiKey is waited for — "Insert a YubiKey that already unlocks
  this vault" over the vault's YubiKeys by name (a YubiKey renamed to its default: that one
  alone), with "The new unlock method comes next." for an
  enrolment alone (the other acts prove it is you and say nothing of a next step) — two YubiKeys
  and one that is not the vault's as on the lock screen, the YubiKey's name as a chip, the PIN's
  fields with their reserved lines and the retries' inks, the last try's bar, a blocked PIN's
  lead and danger bar, a failure where it happened ("The YubiKey stopped waiting" in neutral ink
  after a timed-out touch), and the end as what is now true ("Unlock method added", "Vault
  re-keyed") over the accent check. A typed proof — a vault with no YubiKey proves it is you
  with its password — heads as the YubiKey's wait does, with what to type and why: "Type a
  password that already unlocks this vault" over "It proves it is you." ("The new unlock method
  comes next." for an enrolment, whose line already says the proving) (ruled 2026-10-17; the
  field stood alone under the dialog's title and said neither). The headings, a failure's among
  them, are the section size (16/22), since the dialog's title already stands at 20/28 and a 20
  px lead under it would rank the step with the act; the touch's lead is the hero, as on the
  lock screen. An enrolment draws a two-part line under the title, *Prove it is you · Add the
  new unlock method* — two halves, not three steps — while it runs and not at its Done, where
  the end's title and Next line stand alone (the plain-words ruling, 2026-11-29, rule 5) —
  its first half passing at the core's `SwapKey` or at the new secret's prompt; its swap is the key art over "Remove <the YubiKey
  that proved it>" and "Then insert the new YubiKey. Enfold carries on by itself.", and its
  second half's wait reads "Now insert the new YubiKey" (the core's own words for the swap, "the
  key to enroll", are never shown); a YubiKey that already unlocks the vault, inserted as the new
  one, is the same key art over "<its unlock method> already unlocks this vault" and "Remove it,
  then insert the YubiKey to add. Enfold carries on by itself.", *Cancel* alone in the foot and
  the lead said once to Narrator as it appears, told from the first swap by the core's note
  `vault.duplicate_slot` (ruled 2026-11-06: it was refused only after its PIN, the vault's
  password and its touch, as a failure offering *Start again*); and the new YubiKey's PIN stands
  alone under "Type the new YubiKey's PIN", its chip the YubiKey's label. *Switch to a YubiKey…*
  draws the same line and the same second half (§13). **The touch takes the box over** as it takes the lock's
  stage: the touch's gradient fills the body under an opacity that moves (220 ms on the entering
  curve; 160 ms on the exit's), the box's stroke fades with it, the title, the line and the
  words take the touch's inks, the rings, the hero, its line and the receipt stand in the middle
  — and the foot band stays as it is, with its *Cancel*. The green holds through whatever
  follows a touch with nothing asked since, as on the lock screen: the proof's derivation
  ("Checking that it is you…", since the vault is open already) and a proof's Done, and the new
  YubiKey's touch in an enrolment's second half — the core has the new YubiKey prove itself by
  its PIN and its touch before the vault depends on it — through the Done after it (ruled
  2026-10-17; the green used to leave as that Done's check popped, on the false ground that
  nothing was touched there). What has no touch behind it is drawn on the neutral panel: a typed
  proof's derivation and Done, the key made on the new YubiKey before its touch ("Adding the
  unlock method…"), and a Done after a prompt that came between the proof's touch and the end —
  a new password chosen — where the green would arrive only to leave. Once the proof has passed,
  the lead says what is being written, on whichever ground the derivation stood (ruled
  2026-10-27): "Removing the unlock method and re-keying the vault…", "Changing the password and
  re-keying the vault…", "Turning the password on and re-keying the vault…", "Replacing the
  recovery keys and re-keying the vault…" ("…the recovery key…" for one), "Re-keying the
  vault…", or without the re-key "Removing the unlock method…", "Changing the password…",
  "Updating every YubiKey…", and for an enrolment "Adding the unlock method…"; "Adding the
  YubiKey and re-keying the vault…" or "Adding the YubiKey…" for *Switch to a YubiKey…*; then,
  when a backup was asked for, "Saving the backup…". The end keeps its title and adds under it, as they
  apply, read from the left on the neutral panel — an end that adds anything is never drawn on
  the touch's green: a replacement's receipt, one row per recovery key, its label and "<new ID>
  replaces <old ID>"; then at most one bar, each with its button, then a note, then the Next line
  (the plain-words ruling, 2026-11-29; *On-screen words*). A replacement's bar, while no backup
  holds the new keys, "No backup holds the new keys yet; keep the old sheets until one does, then
  destroy them." with *Export backup…* (the line "Keep the old sheets until the new backup
  opens, then destroy them." once its backup was written; each in the singular for one key).
  Where the retirement of the file's earlier state did not land, the attention bar says what a
  copy taken now opens with, in the act's own words, and that Enfold retries: "The vault file's
  old state is not cleared: a copy taken now still opens with the removed unlock method. Enfold
  tries again at each change." ("…with a YubiKey and the old password", "…with a YubiKey alone",
  "…with the replaced recovery keys", "…still holds the vault's old key", "…with the password
  alone" by the act; "The vault file's old state is not cleared. Enfold tries again at each
  change." after adding an unlock method, a rename or turning the password off, which withdrew
  nothing; and the list of archives' earlier versions where only those are left), with *Why?*,
  which opens *Why changes wait*: the code's own line and the acts held meanwhile, "Until it has,
  changes to unlock methods, re-keying, backups, and creating, importing, forgetting, restoring
  or deleting archives wait. Archives open as usual." — then the note "The backup you asked for
  waits too." when the act's backup was skipped for it. Where the backup failed, the bar "The
  backup was not saved: <why>" with *Export backup…*, which closes this dialog and begins the
  export. After a YubiKey's enrolment proved with *Use recovery key instead*, the line of §13's
  *The recovery-key proof*. Last, the next step, decided from what the act committed, which its
  final state carries, and drawn only after the cautious answer (an act answered "I still have
  it" ends with none): its Next line, and its command as the foot's accent with *Close* beside
  it, the press closing this dialog and opening the next act's, in one chain with the password
  first (§13): after a re-keying removal that left only recovery keys, "Next: add a YubiKey or a
  password, then replace the recovery keys." ("…then change the password and replace the
  recovery keys." with the password on) with *Add an unlock method…*, which stays the next step
  while the vault has recovery keys alone, an unlock method added from it going on in the same
  chain; after a re-keying removal with the password on, "Next: change the password, then
  replace the recovery keys." with *Change…*; after a re-keying removal with it off, or a
  re-keying password change or turning on, "Next: replace the recovery keys." with *Replace
  recovery keys…* ("the other recovery keys" after a recovery key's removal), each in the
  singular where one recovery key is left; after a replacement with the password on, "Next: if
  the vault file was copied, change the password too." with *Change…*, unless the password was
  changed earlier in the same chain; after *Switch to a YubiKey…*, "Next: add a second YubiKey,
  kept apart, in case this one is lost." when it kept the vault's key, else the change or the
  replacement as above; and never back to recovery keys or a password change the same chain made
  — a chain being the acts begun from one another's ends, which an act begun from the page
  itself that re-keys starts anew and a lock
  ends. A recovery key's enrolment ends in the recovery key's dialog rather than here, so its
  next step is said once that dialog has closed, in the Vault page's notice slot: its
  Next line in the Done view's words (`ceremonyCopy.nextLine`, the plain-words ruling,
  2026-11-29), *Add an unlock method…* and a close button. A failure of a removal, a password
  change, turning the password on or off, a re-key or a replacement adds "Nothing was changed."
  under its bar, save a save that could not be confirmed or a conflict with another writer,
  which says so in its own words; a replacement that had shown recovery keys adds "The
  recovery keys shown were never added: destroy what you kept of them.", or, when its
  outcome is unknown — a save that could not be confirmed or a conflict, from its commit
  or the retirement after it — "The new recovery keys work only if the Vault page lists
  their IDs after you reopen it: keep every sheet until you have looked.", each in the
  singular for one recovery key. An act whose commit has landed ends done whatever fails
  after it, save an outcome that is unknown, which is Broken. **The buttons are the
  dialog's foot band's** (ruled 2026-10-17; the panel's own *Cancel* in the body was the
  last of the web modal's shapes): *Continue* beside *Cancel* while a prompt is up — the
  submit of the step's form by its id, so Enter in a field still presses it — *Cancel*
  alone while nothing is asked; after a failure the user did not choose — the YubiKey stopped
  waiting, a refusal — *Start again* (accent) beside *Cancel*, as the lock screen's failure has
  them (ruled 2026-10-17; the dialog offered only *Close*, and the act had to be found on the
  page and begun anew): the page begins the same act with what it was begun with — the same new
  unlock method and name, the same unlock method to remove, the same backup file — in the same
  dialog, which stays open, the failure standing until the new ceremony's first event takes its
  place; *Close* once the ceremony has otherwise ended. Escape is *Cancel* while it runs and
  closes the dialog after. The panel keeps one height for every step, the tallest's — the PIN's
  last try in an enrolment's proof, its bar's *Use recovery key* wrapping the sentence to three
  lines over the PIN and the vault's password, 373.6 px measured in Edge, 376 on the 4 px grid —
  so the box, 539 px, never jumps as the steps swap (ruled 2026-10-17; it was the mock's 380,
  which left 26 px of nothing under the tallest, then 356, which rose by 20 when the bar took the
  switch, ruled 2026-11-06). A button that grows to share a row centres its
  label, as a wide one does (*Continue*, *Unlock*, *Start again*). What the page cannot say in
  place is an InfoBar in the page's notice slot (*InfoBars*, under *Notices and their tiers*,
  above; ruled 2026-10-26, phase 4b of the design review's direction 4): the toasts, and
  2026-09-07's ruling that put them at the top of the window, centred on it, dropping in a
  little and leaving upward — `Toasts`, 16 px from the top, the text centred and balanced — are
  superseded. The controls are Windows' own, not a web page's (ruled 2026-10-17, from WinUI's
  values; the mockup's stills of WinUI states had become the states themselves). One rule for
  what looks like a link: a command is a button — *Cancel*, *Lock now*, "Use recovery key
  instead" are subtle buttons, 24 px high in the layer's foot — the lock screen's further
  commands too (*Backups and copies…*, *Rebuild the vault…*, "Use recovery key instead": 28 px;
  the panel's *Cancel* is a standard button beside its primary; in a dialog's ceremony "Use
  recovery key instead" is a standard button at the default height, start-aligned, the recovery
  key's glyph before its label, the last thing in its view one `--s4` under what precedes it, on
  the insert view, the PIN's and the vault's password asked alone alike, the accent staying with
  *Continue* — ruled 2026-11-06: the
  subtle one read as ink, not as a way out) and the replaced copy's *Restore
  it…*, a small button on its bar's 40 px line (ruled 2026-10-17; each was a link) —
  and a hyperlink button (*Show in Explorer*, *Locate…*, *Details…*) is kept for going somewhere
  or revealing something, and for the create dialog's *Keep it elsewhere…* and *Use the usual
  place*, which go to another place for the vault and stand in its one caption line, in the
  line's caption (ruled 2026-10-17; it was a 24 px subtle button, which with the path wrapped to
  a row of its own): the accent ink with no underline at rest (the underline at rest,
  ruled 2026-09-07, is gone), a subtle fill on hover as it darkens (`--accent-ink-hover`, a
  step past `--accent-ink`; brighter in the dark theme, where contrast goes the other way).
  Only a link inside running text keeps its underline, which thickens on hover. A button's
  press is instant and dims its text. A disabled button loses its hue, not its opacity: its
  text at 36% of the ink, a filled one's ground a neutral grey with its ink over it, never the
  pale accent slab or the pink a faded danger was; becoming enabled fades its ink in over
  120 ms. It answers no hover and no press, but it still takes the pointer, so its title — the
  reason it is greyed — shows on hover (ruled 2026-10-14; it used to let the pointer through,
  and every reason went unseen). A text field has a neutral 1 px underline at rest, a fill
  under the pointer, and the 2 px accent underline over the surface only while it has the
  focus — that underline is its focus cue, and it was on every field at rest, so every field
  looked focused; a field marked wrong has the same 2 px in the danger colour, focused or not.
  Checkboxes and radios are 20 px (16 in a list, its tick-all box and a row's alike, a row's on
  the square of the 16 px type icon whose slot it shares; ruled 2026-11-01 with the phase-5
  glyphs, reversing that day's 14 px row box), the accent filled when on — a radio
  an accent ring round a dot; a slider is a 4 px track, the accent up to the value, under a
  20 px thumb with a 12 px accent core; progress is a 3 px accent line over a 1 px track. A
  card is flat, a 1 px stroke and no shadow: a shadow says a thing floats — a menu, a floating
  InfoBar, the save bar, the bottom panel over the list, a dialog, the lock stage's panel (*Lock
  screen*, above; ruled 2026-11-01). The Settings page and the Vault page's
  *This vault* are Windows Settings' list: each setting a card of its own, 4 px from the next
  (ruled 2026-10-17; they were rows ruled off inside one card); the Vault page's ways to
  unlock are separate cards the same 4 px apart (ruled 2026-10-17; they stood 12 apart). A
  text box has no resize grip — the description's box is two lines, scrolling past them — a
  search box has no clear button of Chromium's own, and selected text wears the accent's line
  under the ink, never the engine's blue (ruled 2026-10-17). **A scrollbar is WinUI's thin bar,
  drawn in CSS** (ruled 2026-11-03, after the real window drew WebView2's own bar, a thick grey
  gutter with an arrow at each end, in the file list and on Settings; and twice more that day in
  the real window, where a first build's thumb, grown under the pointer as the study drew it,
  looked odd and jumped, and the line it left was a hair too thin with ends that looked cut): a 12
  px gutter with no arrows, clear but for a 3 px line with round ends in the strong control stroke
  3 px in from its right edge, which does not grow — Chromium animates no part of a
  `::-webkit-scrollbar`, so the growth could only jump — but darkens to the ink while the pointer
  is over the thumb itself and while it is held. In the viewer, whose ground is dark in both
  themes, the bar wears the dark theme's colours. The gutter never changes width, and every
  scroller's content gains what the system's bar took past it (3 px beside headless Edge's 15 px
  bar; the real window's was not measured). It is `::-webkit-scrollbar` in the stylesheet, so it
  looks the same on every machine, and `scrollbar-width` and `scrollbar-color` are set nowhere,
  since either makes Chromium ignore it; Chromium floors the thumb's borders to whole device
  pixels, so at 125 % the line is 4 device pixels, the nearest crisp width to the design's 3.75,
  and 5 at 150, 175 and 200 %; its corner radii are set per corner so that the fill's corners come
  out alike on both sides and the ends are round. Windows' own overlay bars were not taken:
  WebView2's option for them is out of Wails' reach, and the `OverlayScrollbar` feature flag is
  unverified in WebView2, hides the bar at rest, so nothing says a list scrolls, and is a Chromium
  name a runtime update can drop without a word. A contrast theme keeps the system's own bars,
  arrows and all, in its palette. **The window's ground is painted**
  (the phase-5 aurora study, ruled 2026-11-02, replacing the lookbook's green radial glow of
  2026-11-01 and the Mica material, retired with its switch): the demo's ground, three hues —
  blue at the top left, amber at the right, green at the foot — over a diagonal base, under a
  veil of near-white (#F3F3F3 at 82 %) in light and near-black (#202020 at 86 %) in dark, and
  over all of it a fade from the plain first-row colour, #D5D3D5 in light and #262526 in dark,
  to nothing 96 px down, so that the page's top row is one flat colour, which the shell gives
  the window's caption on Windows 11 (build 22000 and later; §2.4 says where Windows' own
  caption stands instead), and there the caption and the page meet with no line. The ground
  itself looks the same on every machine, Windows 10 included, which Mica could not promise: it
  followed the wallpaper, and it drew only from build 22621. It is the body's own background,
  unblurred: the same layers on a pseudo-element of the root turn all of the page's text
  greyscale, and blurred they band into rings in dark, while on the body the ground costs no
  line its ClearType (headless Edge 156; the real window is to confirm it). The root never
  scrolls, so the ground stays put while a list scrolls. It shows on the rail, the lock stage
  and the splash. The layer is semi-opaque over it, white at 50 % in light and #3A3A3A at 30 %
  in dark (direction 5's values), its stroke kept, so the hues show through it faintly, and the
  layer's foot, a flat band of the solid ground until then, has no fill of its own; the lock
  stage's card is the layer's paint too (*Lock screen*, above); cards, menus and dialogs keep
  their opaque fills; and what stands on the ground takes the ground's inks (*Type and spacing*,
  above). Where Windows asks for less transparency the layer is opaque again (`--layer`) and the
  stage's card is the surface; in a contrast theme the ground is the Canvas and the layer and
  the card are opaque Canvas, the painted ground's one rule standing outside the contrast
  themes. In a Windows contrast theme
  (`forced-colors: active`) the page is drawn in the system's colours alone, by one block at the
  stylesheet's end (ruled 2026-11-01): the selected row, the command or menu item under the
  pointer, the accent and filled danger buttons, a ticked box and the chosen segment are
  Highlight under HighlightText; the current rail item wears its 3 px pill and its edge in
  Highlight (direction 5 of the design review asked for a 3 px Highlight border; the pill
  carries the 3 px, since a border that wide would move the item's words); a focused row is a
  2 px Highlight ring round its fill, and a CanvasText one on a selected row, where a Highlight
  ring would vanish into the fill (direction 5 drew it Highlight on every row); what is greyed
  is GrayText; a greyed menu item under the keyboard takes no fill but a Highlight ring, its
  words still GrayText and its reason in the text's colour; a focused text field is framed in
  Highlight, and every other focus ring is CanvasText; the borders that only space things — a
  row's 4 px ends, the rail's items, the subtle buttons — are painted the Canvas, so they do not
  show as boxes; the icons take the colour of the text they stand by, and the mark, the
  identity drawings and the key art, whose SVG paint the system does not force, are
  drawn in CanvasText on the Canvas, the drawings' lines of writing, the box's inside
  corner and the key art's port in GrayText, and the key art's LED in Highlight; the lock
  stage's card and the boot failure's are opaque Canvas in a CanvasText stroke, with no
  shadow, and the layer is opaque Canvas. Nothing opts out of the system's forcing but
  what puts Highlight behind text and the rail's spinner, its arc in Highlight with no track
  (HighlightText on a hovered item; ruled 2026-11-04; it was a progress ring, whose measure
  was a gradient); the touch does not: its green gives way to Highlight rings round a CanvasText glyph, so the
  palette the user chose to read by wins. A
  dialog is two parts: its body — the title 20/28, 24 px all round — which scrolls when the
  window is short, and a foot band a step below the surface, behind a stroke, 20 px above and
  below its buttons and 24 at the sides, which holds them in equal widths and wraps a button
  to a row of its own rather than let it spill, in WinUI's content-dialog order — the act
  first, then any other way on, and the way out (*Cancel*, *Close*, *Go back*) last (ruled
  2026-10-17; the act used to stand last, at the right); Esc and Enter do what they did. A
  dialog whose foot holds no way out has a close button in its top-right corner instead, on
  the title's line at the body's 24 px inset: a 32 px subtle button with the × glyph, titled
  *Cancel (Esc)*, that does exactly what Esc does (ruled 2026-10-17). Only the close question
  and the quit question have one (§2.3, §2.4), each foot being its two answers — the quit
  question's close, as its Esc, being *Keep running* — and, since 2026-10-18, the extract's
  conflict question, which has no foot band at all, its answers being command rows in its body
  and its close being *Skip* (§3). Each page's head is one
  height, the line of a 32 px button, whether or not it carries one, so the body never starts
  at a different place from one page to the next; the Archive page's crumbs are exactly its
  title's line. A column of magnitudes — a size — is right-aligned, its header with it, so
  the digits line up, and its sort chevron stands before the word rather than after it, so the
  word stays flush whichever column sorts (ruled 2026-10-17); a column of dates or IDs is not, though its figures are of one width. A slider's label sits close beside it, fixed in width, and says the number alone,
  so nothing shifts as the value changes; what the number means — the recommendation, what 0
  does, what it applies to — is the row's line, never a suffix that comes and goes ("Recommended:
  3%; 0% is off. Applies to exports made from now on."). No tooltip and no tick: the label is
  the value, and a lone tick reads as a stray mark. **The app's own tooltip** (ruled
  2026-10-18 with the crumbs and the compact rail; `lib/tip.ts`, one action, `use:tip`) is one
  caption-type box on the surface with the stroke and `--shadow-pop`, 4 px under the element it
  names — above it when there is no room below, and in the rail 4 px to its right (*Rail*,
  above) — shown after 300 ms of hover and at once on keyboard focus, gone on leave, blur,
  Escape, a scroll or a press, and kept away after a press until the pointer has left; one at a
  time, and never with an 'i''s flyout (`lib/tip.ts`, `claimScreen`; ruled 2026-12-06); fading in over the fast duration, at once under reduced motion; taking no pointer. Where
  it names a cut name it shows only while the name is cut. It is used where a name is cut or an
  icon stands without its label — the crumbs and their ⋯ menu, the compact rail, the rail's cut
  names and its × — and the native title stays everywhere else, where a second of delay and the
  system's own box do no harm. A closed dialog answers no key or click
  while it fades: Svelte marks the element inert the moment the outro is committed
  (synchronously, before any frame) and clears that if the dialog is reopened mid-fade, and
  the handlers check `inert`.

## 7. Frontend

Svelte 5 + TypeScript on the Wails template, Vite; `@wailsio/runtime` pinned to the exact Wails
version, `package-lock.json` committed, `npm ci` in the Taskfile; the template's font and
background assets removed; no remote resource; Segoe UI Variable from the system. Bindings are
generated (`wails3 generate bindings`) and committed. Strings in one table. A number that is a
quantity is written in figures — "30 days", "5 minutes", "At least 2 unlock methods" —
not spelled out (ruled 2026-10-14). **One word per thing, consequences first** (ruled
2026-10-17, direction 8 of the design review): the head of `strings.ts` holds a glossary — on
screen the file is the *vault* (never "keystore"; the rail item and the page are *Vault*), a
YubiKey, the password or a recovery key is an *unlock method* (never "slot", "way in" or "way
to unlock"), a *backup* is an exported copy of the vault, the vault's password with every
YubiKey is *Password with every YubiKey*, an archive's *fingerprint* is the SHA-256 of its file
the registry keeps and is never "verified" (§2.3; ruled 2026-10-18); and, since phase 4a
(ruled 2026-10-18), the *vault head* is the rail's line naming the vault and its state, an open
archive's *row* in the rail is where it stands while it is open, the *Forgotten
view* is the Archives list of forgotten records (View › Forgotten, the chip), and *Backups and
copies* is the Vault page's section of every backup command (the lock screen's menu by the same
name); and, since phase 4b (ruled 2026-10-26), an *InfoBar* is what the page cannot say in place,
a bar in the page's notice slot (§6, *InfoBars*; the word *toast* is retired with them), *the
viewer* is a file looked at large inside the window from the Archive page (§6, *The viewer*),
and *Move to…* is the selection moved into a folder chosen in the archive's folder tree (§6,
*Move to…*); and, since 2026-10-26 (the user's rulings), *Paste* is the files copied — or cut —
in Explorer added to the folder shown, a drop's add by another gesture, never a deletion of the
originals (§6, *Paste*), and *Details…* opens an archive's second-register dialog (§13) — never
"Technical details", its name from 2026-10-17, and never "Properties", which would promise
Explorer's whole sheet — and a verb table
(`commandCopy`: *Forget archive…* / *Restore*, *Re-key archive…* / *Re-key vault…*, *Refresh
fingerprint*, *Close* — the graceful leave, wherever it stands: the Archive page's head and its
locked line, the rail row's × ("Close Photos 2024"), the Archives page's *More* — and *Force
close*, the kill switch, offered only for an archive a *Close* left that something still holds
(§2.3; ruled 2026-10-18); *Close archive* / *Close all* only on the Archives page's locked line
and *Close it* / *Close them* on the lock screen's notice, both the graceful leave by their own
words, turning into *Force close* / *Force close all* / *Force close them* once what they name is
still held after it (ruled 2026-10-19; they were the kill switch), *Add files…* / *Add a folder…* (it was *Add folder…*) / *Create folder…*, *Find
missing files*, and four backup verbs only:
*Inspect a backup…*, *Test that a backup opens…*, *Import archives from a backup…*, *Replace this
vault with a copy…* — *Replace with a copy…* on a banner's button — with *Restore from a vault or
backup…* at first run; and, since phase 4b, *Move to…* and *Copy name*; and, since 2026-10-26,
*Paste*, with no ellipsis, since nothing is asked first unless a name is taken, as with a drop,
and *Details…* in `archivesCopy`, the dialog titled *Details*, "Details: Photos 2024"); a command ends with "…" exactly when a dialog or a picker follows, and
the dialog's primary repeats its verb and object. A consequence dialog's title is a question
naming the object and its body at most two sentences, the consequence for the user's files and
then the safety net (`dialogCopy`), the mechanism behind a "How this works" disclosure where
one is kept (§6, *On-screen words*: the Vault page's forms have none since 2026-11-29). Two
registers: the format's words — keystore, slot, superblock, registry, KID, key version, seq,
generation, VMK, session keys, envelope, zstd, entangled — stand only in `technicalCopy`, which
an archive's *Details* dialog, a warning's "Why?" and a "How this works" read; a vitest over
every value of `strings.ts` and `validate.ts` fails on one anywhere else, with the YubiKey's own
PIV "slot" in two token codes as its listed exceptions. This spec keeps its own terms in prose;
a label quoted from a screen is the screen's word. Chips are in sentence case; a date is the
app's ISO form in lists, facts and dialogs, and relative ("yesterday, 03:24", "22 days ago",
`sinceText`) only where recency is the point — the last unlock, the last backup. A code with no copy of its own is never shown raw: it reads
"Something went wrong (archive.foo). The log in the data folder has the details.", with the
code set in muted mono where an InfoBar shows it (ruled 2026-10-14; the fallback had been
"Error: archive.foo").

## 8. Memory hygiene

The three retained secrets — the VMK and K_P in `keystore.Unlocked`, the KWK in
`keystore.Session` — and, since 2026-10-27, each new recovery key a replacement holds until the
replacement ends (`keystore.PreparedRecovery`, §13) live in pages the process allocates outside
the Go heap (`internal/secmem`: `VirtualAlloc` + `VirtualLock`, so they are never written to the
pagefile; erased by a loop the compiler cannot elide and released on `Close` and `Lock`; a page
the kernel refuses to lock is used unlocked and logged once, never fatal; three pages fit the
default minimum working set of 50, so the working set is not raised; a replacement adds one page
per new recovery key while it runs, a count not measured against that minimum). Not memguard
(SCOPE, ruled 2026-09-13): a secret handed to crypto/aes, HKDF, Argon2 or ML-KEM is copied by
the library beyond any enclave's reach, and the comments say where. Every other secret buffer
the application owns is zeroed best-effort (`kdf.Zero`) when it is done with. Crash dumps:
`SetErrorMode(SEM_NOGPFAULTERRORBOX | SEM_FAILCRITICALERRORS)` means the system does not invoke
Windows Error Reporting for the process, and `WerAddExcludedApplication` (per user, no
elevation) covers what the error mode does not — a report raised for something other than the
process's own fault; WER's LocalDumps, an administrator's opt-in that writes memory to disk
independently of the rest of WER, and the hibernation file remain outside a user-mode process's
control and are the documented limit. Destroying the window on close destroys the renderer's
copy of what was on screen.

## 9. BitLocker

**No detection: the checks were struck on 2026-09-13** (DECISIONS "Before the phone"). This
section once planned two tri-state checks — the system volume and the vault's volume, warning
on *Unprotected* — but no unelevated mechanism was ever measured: the WMI
`Win32_EncryptableVolume` class is documented admin-only, the shell property
`System.Volume.BitLockerProtection` stayed an unmeasured candidate, and the least-privilege
ruling forbids elevation. Nothing in the core or the shell reads a volume's protection status,
and the only warning the shell raises is lock-trigger detection's (§5). What remains is advice:
the import dialog's in-place choice says the file must stay on a BitLocker-protected fixed drive
and that removable media and network shares are outside Enfold's protection
(`ImportDialog.svelte`).

## 10. Testing

The core is tested without Wails: it takes app-side interfaces `Cards` (`Readers`, `Open`) and
`Card` (`Keys`, `PINState`, `Inspect`, `FirstEmptySlot`, `ProtectedManagementKey`, `Generate`,
`Token` returning `keystore.Token`, `Serial`, `Close`) with app-side `Prompter`/`PINStatus`/
`KeyInfo` types, so the ceremony and enrollment drivers run against a fake that covers every
`piv` error the states depend on; one windows-tagged adapter is the only importer of
`internal/piv`. Lock triggers are an interface the shell implements and the tests drive.
Keystore and archive are the real packages over temp files; timers take a clock. The keystore
exports two test hooks, `SetCommitFault` and `SetWriteSeen` (since 2026-10-27; nil outside
tests, each returning its restore), so that the core's tests fail a commit at a named step and
see where each write lands (FORMAT R41). The archive exports one in the same shape, `SetNow` (since 2026-11-04), which puts a
test's clock in place of the wall clock for every timestamp the archive writes, so that the order
by modified time — a file's `modified_at` is the time of its add (R32), not the source file's —
is tested with each add in its own second rather than on whatever seconds the adds happened to
land in. A ceremony's last step reaches the tests before the
ceremony has ended: a flow sets `StepDone`, `StepRecords` or the reveal's URL itself and only then
returns to the run that clears it, so a test that went straight on was refused with
`ceremony.in_progress` (three tests, five times, until 2026-11-04; with that window held open on
purpose, twelve tests in `merge_test.go`, `records_test.go`, `rekey_test.go` and `reveal_test.go`
failed so). The test recorder's wait for such a step therefore also waits on that ceremony's `done`
channel, when the ceremony is still at the very event seen. A test that builds its core by hand
has its folders removed with the same patience as the harness's (`removeTempDirs`), since the
anti-virus's stray copy of a deleted file failed testing's own removal about once in twenty race
runs of the package. The shell is exercised by hand in `wails3 dev` with
`ENFOLD_DATA_DIR` set to a throwaway data folder — which now holds the vault too (§2.1), so a
throwaway folder is a throwaway vault — instead of `%LOCALAPPDATA%\Enfold`. Frontend tests cover
the copy mapping of ceremony states and the "never 0 attempts" rule.

## 11. Format changes this layer needs (FORMAT.md §7)

- `ArchiveRecord.policy` bits: bit1 `hidden`, bit2 `no_compression`.
- `ArchiveRecord.last_seq u64` (the archive superblock `seq` of the last commit the registry
  recorded; identity without a key) and `hash_at_seq u64` (the `last_seq` at which
  `last_ciphertext_hash` was computed; equal means fresh).
- `Registry.idle_minutes u16`, `absolute_minutes u16` (zero = default).
- `registry_version` 3 (Revision 2, §18.2): the secrets section (§7.6) under `KWK_secrets` (R3)
  — recovery escrow, the entangled password's key, the VMK history — and `description` and
  `forgotten_at` on the archive record; no older version read.

## 12. Deferred, and open for the user

PDF preview (ruled 2026-09-13: no renderer in the window, pdf.js included — a temporary copy
opened by a browser, designed with the future "open a temporary copy, edit, put it back";
DECISIONS); an entropy estimate for a chosen password (ruled out 2026-09-13: the minimum of 8
is the rule; SCOPE);
(folder move is `Move` since the tree, §3);
the permitted range of the timeouts beyond the clamps. (The BitLocker check was struck
2026-09-13, §9; overwrite on extraction shipped — `ask` by default since 2026-10-14 (it was
`replace`), with `replace`, `skip` and `rename`, §3.)

## 13. Ruled 2026-09-07, critiqued the same day, to implement (with FORMAT.md Revision 2)

**The Archives page is the vault's inspector.** It lists registry records, not files, and it
grows into the full view; its shape was ruled 2026-10-18 (phase 4a of the design review's
direction 6, the page at its real size).

**The head** is the title *Archives* — the vault's name is the rail head's (§6, *Rail*; it was
the page's) — and beside it, on its baseline, one caption line for the vault, the count no pill
of its own (ruled 2026-10-17: a pill in the head is a state, *Locked*): the rows shown and their
stored total, summed by the page over them ("3 archives shown · 260 GB stored"), the vault
file's size (`VaultStatus.VaultFileSize`) and the registry's `ModifiedAt` (§2.1); for an empty
vault, the vault file and the date alone. While any record is forgotten, a *Forgotten · 2* chip
beside it is a button into the Forgotten view (below); while the view is up the chip shows
pressed, with an ×, and leads back out.

**The command bar** is one 40 px line that never wraps (it was a wrapping bar of ten commands):
[Open] (the one accent) [+ New archive…] [Open file…] │ [Refresh fingerprint] [Compact…]
[Re-key archive…] [⋯ More] … [Filter archives] (200 px) [View ▾]. When the bar lacks room, its
three verbs fold into *More* from the right, measured once per resize against an unseen copy of
them (`lib/cmdbar.ts`); Open, *New archive…* and *Open file…* lead it and Filter and View hold its
right end, never folding. *More*, greyed with "Select an archive first." while nothing is
selected, lists the folded verbs in the bar's order, then *Close* (or *Force close*, §2.3) while
the row is open, then *Hide* or *Unhide*, then, after a separator, *Forget archive…* and *Delete
archive…* (Del) in the danger ink; a greyed item says why under its label (§6, *Menus*). *View*,
with a layout glyph, holds *Show hidden* (ticked while on) and *Forgotten (N)* (ticked while that
view is up), greyed when nothing is forgotten and while locked, where it reads *Forgotten*.
*Find missing files* and *Import archives from a backup…* left the bar for the Vault page (§6).

**The row's menu** (ruled 2026-10-26, phase 4b of the design review's direction 7, Explorer's
habits; `lib/archcmds.ts`). A right-click on a row selects it — one archive at a time (§6) — and
opens its menu, the app's own (§6, *Menus*); Shift+F10 and the Menu key open the focused row's
(§6, *The lists' keys*). On the list: *Open* (the default, bold and first, Enter) with *Close* —
or *Force close*, once a *Close* has left the archive held (§2.3) — while the archive is open, and
*Show in Explorer*, greyed "Last seen on another system" on a path of another platform's syntax ·
─ · *Refresh fingerprint* · *Compact…* · *Re-key archive…* · *Hide* or *Unhide* · ─ ·
*Details…* (Alt+Enter), and *Locate…* only while the row is *Missing* · ─ · *Forget archive…* ·
*Delete archive…* (Del), both in the danger ink. In the Forgotten view a record can only come back
or go: *Restore* · ─ · *Delete archive…*. The list's blank area — the whole list column under the
header — clears the selection as a click there does and offers what makes or brings an archive:
*New archive…* (Ctrl+N; greyed while locked or Tampered) and *Open file…* (Ctrl+O, never greyed:
a locked vault answers with the lock scene, as a double-click in Explorer does, §14). Every
command here comes from one table (`archCommands`) and runs through one function, shared by the
bar, its *More*, the pane's *More* and the row's menu, so a command is greyed by one rule and
says one reason wherever it is offered — the menus' few words (`archivesCopy.why`: "Unlock the
vault first", "Changes to this vault are off", "Restore it first", "Already forgotten", "Wait
until its compaction ends"), while the bar's own buttons keep the codes' sentences as their
titles. With the narrow panel up, a menu asked for on another row waits for the panel to ride
that row to its line (§6, the bottom panel) and opens under the row where it came to rest — at
the pointer's x for a right-click, at the key's anchor for a key — since a menu put up at once
would stand where the row was. *Properties* is not offered: the pane is the facts, and Alt+Enter
opens *Details…*.

**The rows**: columns *Name*, *Size* (`last_stored_size`, the registry's last observation of the
file; right-aligned) and *Last saved* — no *Files* and no *Key vN* column (ruled 2026-10-14,
reversing the 2026-09-07 column set: the core counts files only for an open archive, and an
archive was open on this page only while it drained, so the column read "—" on every row; the
key version matters only around a rotation and moves to *Details…*), and no *Status*
column (ruled 2026-10-18; its chips moved onto the name's line). Each row is two lines in 52 px:
the name, then its chips in sentence case — *Missing* (a button, below), *Hidden*, *Forgotten*,
then one of *Compacting*, *Refreshing fingerprint*, *Re-keying* or *Open* — and under it, in the
second ink, the description, else the folder of the file, cut from the left so its own name
stays. Sorting by column and the filter box; one archive selected at a time (§6).

**The pane** shows the selected row, in order: the forgotten banner with *Restore*, when the row
is forgotten; the facts as §6's label · value list — *Size*, *Last saved*, *Created*,
*Compression*, *Fingerprint* (§2.3); the full `last_path` under its label *File*, wrapping
rather than cut (ruled 2026-10-17), with *Show in Explorer* · *Locate…* under it — worded "last
seen on another system at …" when the path's syntax is not this platform's; *Name and
description*, the description read at rest ("No description" in the third ink), behind a
28 px pencil (F2) that opens the two fields — *Name*, the registry's trusted name (FORMAT §7.4),
and *Description*, at most 460 px wide — with the save bar under them, its one job (§6),
*Discard* or a save that lands folding them back; and at its foot [Details…] and
[More ▾], the bar's *More* with every verb, folded or not — and no second Open. **With nothing
selected** the pane is the vault's summary: its head line, "**Personal vault** · 4 archives,
1 hidden · 260 GB" — over every record but the forgotten, the hidden counted apart while *Show
hidden* is off so that it squares with the title's "shown" — or, while locked, "**Personal
vault** · Locked · 1 archive open", since a locked vault lists only its open archives (§3) and no
figure of those is the vault's; then the backup row, one line, "Last backup 22 days ago" (or
"No backup is recorded here.") with an *Export…* link button after it, tinted attention while a
backup is owed (§6, *The backups card*), greyed while locked or Tampered, whose *Export…* goes to
the Vault page and starts its *Export backup…* there (a one-shot ask, withdrawn if the route
leaves the Vault page first and dropped by a lock or Tampered); then, for each archive the list
view would show with the missing note, whatever the filter holds, a row "<name> — file missing"
with *Locate…*. Below the threshold the collapsed panel's line carries the summary's head and, while
unlocked, its backup row (§6).

**The Forgotten view**, the Recycle Bin's shape, lists only the forgotten records — the page
reads the whole registry and filters it itself — each with "Key kept until <its forgotten date
plus 30 days>" as its second line and [Restore] [Delete archive…] at its right, under one line,
"A forgotten archive keeps its key for 30 days. After that its file cannot be opened."; a lock
leaves the view. *Show hidden* lists the hidden records beside the rest and never a forgotten
one: a forgotten record shows in the Forgotten view alone, the Recycle Bin's logic (ruled
2026-10-19).

*Details…* (ruled 2026-10-17: the pane's *KID* and *Key version* moved into it, where
the KID was already shown once; ruled 2026-10-26, the user's: it was *Technical details…*, and
*Details…* is the plainer word for the archive row's facts — *Properties* would promise
Explorer's whole sheet, while the pane holds the facts; the dialog is still the second register,
the format's words standing only there, under that name; the Tampered banner's *Why?* and its
"Why changes are off" dialog keep their own names) — the row menu's item, the pane's foot and
the bottom panel's header action, *Details… (Alt+Enter)* in their titles — opens a modal titled
*Details*, "Details: Photos 2024", with the versions table
(KID · created · retired · state), `archive_id`, the key version (vN, beside the current KID),
revision, last writer, `last_seq` and
`hash_at_seq` as two rows, *Last seq* and *Fingerprint at seq* (*N/A* while no fingerprint was
taken), the hash as *Fingerprint (SHA-256 of the file)* (ruled 2026-10-18; they were one row,
*Last seq / hash at seq*, and *Ciphertext hash*), the policy bits — every value selectable
(`user-select: text`) and no *Copy* buttons, a right-click on a value opening the app's menu
(§6, *Menus*) of two items: *Copy*, that value (greyed on an empty "—"), and *Copy all as text*,
every row of the dialog in its order as "Label: value" lines, for a report (ruled 2026-10-26,
phase 4b of the design review's direction 7; it was *Copy* alone), both through the runtime's
clipboard (`Clipboard.SetText`) — the hash wrapping
onto a second line rather than being cut and reading *N/A* while it is all zero (no fingerprint
taken yet, §2.3), one caption under the rows ("A fingerprint tells this file from another copy
of it, such as a restored backup. It is not a check of the file's contents."), the modal
scrolling as a whole and the versions table showing at least three rows before it scrolls on
its own. The pane's data is
`Archives.Details(id)` (below), read when the selection changes — and again when the row's
`HashBehind` or `ReceiptOwed` moves or the vault unlocks (§2.3) — not when the modal opens.
Tooltips only where text is cut short. There is no raw archive-key reveal: nothing opens an
archive from a bare key, and the way to hand one archive to someone is a later *export one
record as a small keystore*, the precursor of sharing.

*file missing* is the `Note` code `archive.file_missing` and is never computed inside `List`:
the core keeps a presence per record, refreshed by a pass after unlock and by the Vault page's *Find
missing files* (§6, *Backups and copies*) (`Archives.CheckFiles()`; *Check files* until 2026-10-17), and its chip
reads *Missing*, one path at a time with the state mutex released and a
2 s budget each, the probe abandoned on expiry so a path that does not answer is never reported
missing. Only paths on a local fixed volume of this machine are probed; a path whose syntax is
not this platform's, a removable or network drive and every UNC path are left unmeasured and
are checked only for the one record the user acts on — `last_path` reaches the registry from
*Import archives from a backup…* as easily as from *Locate…*, and opening `\\host\share` because a record says
so is an outbound authentication to a host someone else named. Until a pass has run the row
has no *Missing* chip, never a guess, and the Vault page's files line says "not checked yet"
(§6). **`CheckFiles()` answers when its pass has ended** (ruled
2026-10-18; it answered at once, with nothing but an error), with `CheckReport{Probed, Missing}`:
`Probed` counts the records whose path the pass measured — a local fixed path that answered
within its budget — and `Missing` those of them found absent; a path left unmeasured (UNC,
removable or network, another platform's syntax, over its budget) is in neither figure. A call
that lands while a pass runs for this vault joins it and answers its report; one that finds a
pass still running for a vault since locked away waits that one out and starts a fresh pass. The
probe rules above are unchanged, so the wait is bounded by the pass. *Find missing files* waits
with the pending ring and *Checking…* (§6, *The foot*), a second press meanwhile ignored, and ends
in the foot's done line: "Checked 3 archives · all files present" with the accent check, or
"Checked 3 archives · 1 file missing" in neutral ink, with no action — the *Missing* chips in
the list are the way on. The count is the archives checked, not the archives listed. A pass that
checked none — every archive on a removable, network or UNC path, an empty vault, a pass behind
a probe still held over its budget — establishes nothing, and ends in "No archive was checked" in
neutral ink, with no check and no claim that files are present. **The
*Missing* chip is a button** (ruled 2026-10-18, direction 7: the chip names the trouble and the
button is its cure), drawn as the chip, that selects its row and runs *Locate…* for it; its
title is the note's words and then "Locate… asks where it is now."; it is greyed by *Locate…*'s
own rule — the vault locked, the record forgotten — with that reason as its title. It is outside
the Tab order, the keyboard reaching *Locate…* through the pane's hyperlink button; once clicked
it keeps its own Enter and Space (§6, *The lists' keys*).

**Forget and delete.** *Forget archive…* (ruled 2026-10-17; it was *Forget key…*, the archive
key being a technical word) drops the record softly. Its dialog follows the template of
`strings.ts` (`dialogCopy`): "Forget Photos 2024? The file stays where it is. You can restore it
from View › Forgotten until <date>; after that its key is gone and the file cannot be opened."
[Forget archive] [Cancel]; Delete's reads "Delete Photos 2024? Deletes <path> for good, after
checking that the file really is this archive. Its key is kept for 30 days in case a copy of the
file turns up." [Delete archive] [Cancel]. The archive is closed first (a running operation is
cancelled) — on the Archives page once the name is typed and the act confirmed, never before,
so *Cancel* leaves an archive still draining a preview as it was, and a close the core refuses
ends the dialog with its reason and nothing removed (ruled 2026-10-14); then `forgotten_at` is set (FORMAT §7.1, §18.2) and
the record shows in the Forgotten view alone (never under *Show hidden*; ruled 2026-10-19) —
its key dropped at the first unlock after <date> — with *Restore*, which clears `forgotten_at`.
While forgotten the record still holds the keys, so `Open`, `Rename`, `SetDescription`,
`RotateKey`, `Verify`, `Compact`, `Locate`, `Hide` and `Unhide` are refused with
`archive.forgotten` (the Archives page greys the ones it offers — Open, Compact…, Re-key archive…,
Refresh fingerprint, Hide or Unhide, the pane's Locate… and its name and description fields — with those
words, ruled 2026-10-14) — never `archive.not_found`, which stays the answer for a record already
purged, so the page can tell "restore it" from "its key is gone" — and no registry write ever
updates a forgotten record. *Restore* and *Delete archive…* are the two actions that still work
on it, and a second *Forget* does not move `forgotten_at`: the retention clock never restarts.

*Delete archive…* is Forget plus the file (DESIGN trap 28). The file at `last_path` is opened
once and removed through that same handle, never by the name a second time, and never with a
handle this process is holding — the open archive is closed first, after the consent as for
*Forget archive…*, refused with `archive.busy`
while an operation or a preview reader is live. Four outcomes, and only two touch the record.
**`archive_id` matches**: the file is removed first, and only then is the record forgotten; if
the removal fails the record is *not* forgotten and the page says the file could not be removed
(`archive.delete_failed`). The record forgotten is the one of the vault the delete began under,
its vault ID at its path, marked before the open archive is closed (ruled 2026-12-11): another
vault selected while that close is on its way is answered as Forget is, with nothing removed;
a lock or another vault selected after that, while the file this vault's record names is being
removed, leaves the record current with its file gone (`archive.delete_failed`); and no other
vault's record of the same archive is forgotten, nor the file it names removed. The same holds
for Forget, which answers
`archive.not_found` when another vault is unlocked by the time it writes.
**Demonstrably not this archive** — the parent folder opened and the
leaf was not in it, or the envelope parsed and holds another `archive_id`: nothing is removed,
the page says so and asks once more before forgetting. **The path could not be reached** — the
volume, share or folder is not there: `archive.file_unreachable`, nothing removed, nothing
forgotten; *absent* is decided on the parent folder and never on the open of the file itself.
**Anything else** — the file is held, access denied, a short read, a wrong magic, an envelope
checksum that does not match: `archive.busy` or `archive.invalid`, **nothing removed and nothing
forgotten**, with *Retry*, *Locate…* and *Forget archive only…* offered (ruled 2026-10-17; it
was *Forget the key only*), because a record dropped
against a file that could not be read destroys the keys of an archive that is still intact. The Archive page's own *Delete archive…* is the same action on the archive it shows, in the same
dialog, asked first and over the Archive page: *Cancel* leaves the user where they were, in their
folder, and the archive is left only on consent — the leave *Close* performs (§2.3), then
closed as on the Archives page if a preview body or an operation still holds it — with the page
going back to the list when the dialog closes (ruled 2026-10-14, refining 2026-09-07's close
first). It is disabled while the vault is locked with the archive open (§2.3).

Both confirm by the archive's name typed (compared trimmed and exactly, case and all) — the name
stands once, as the field label's hint, with no placeholder repeating it; the field has the focus
when the dialog opens and Enter there presses the primary, which stays enabled with the field
empty and marks it instead (§6, Forms; ruled 2026-10-17) — and the
warning says only what is known here: with a `lastExportAt` for this vault at or after the
record's `created_at`, "The last backup of this vault, <date>, can open this archive if you still
have it." (one sentence, ruled 2026-10-17); otherwise "No backup of this vault is recorded here, so once its key
is gone no copy of this archive can be opened." (ruled 2026-10-17, in the user's words). No ceremony: the registry write
needs the session's key, not the VMK, and the brakes are the typed name, the retention and the
backup.

**The purge has one trigger.** Forgotten records are dropped at the end of a successful unlock
of the vault kept here, before any archive is opened, in one registry write of its own whose
`modified_at` decides (FORMAT §18.2) — beside, not inside, the write that pays the owed receipts,
since the two fail differently; a purge that would drop nothing writes nothing, so an unlock does
not restamp `modified_at` — and `archives.changed` follows with a line naming what went, the
consequence first: ""Photos 2024" was forgotten more than 30 days ago, so it can no longer be
opened.", or "3 forgotten archives can no longer be opened: …" (ruled 2026-10-17; it said the
key "was dropped", the format's act on a main surface). No other
registry write purges, so nothing is dropped while the vault is locked and no
Save on one archive destroys another's keys; the unlock of a staged copy — `VerifyBackup`,
`InspectFile`, `InspectRecords` — purges nothing. Every record while the vault is Tampered is
skipped and left to the next unlock.

**The entangled password is the vault's** (FORMAT §3.1, §18.1). `VaultStatus.Entangled` is the
slot region header's switch, known while Locked; the lock screen asks for the password once,
beside the PIN and after it (§2.2's one order; ruled 2026-10-17, this said "before the PIN"),
whenever it is on — the standalone-password and recovery ways in never ask,
whatever the switch says — and the typed password lives with the attempt (§2.2), so a cancel, a
retry and an adopted pending touch neither lose it nor ask again. The Vault page shows one row,
*Password with every YubiKey*, its line the state alone — "On", "Off", or "On, from the next
YubiKey added" — save that off on a vault that has a YubiKey it reads "Off. Turning it on is
recommended." (the owner's ruling, ruled 2026-12-06: the password is recommended with every
YubiKey and on by default where the switch is chosen; it read "Off"), and what the setting does
behind its label's 'i', *About this setting* (the
plain-words ruling, 2026-11-29), with *Change…*, *Turn off…* or *Turn on…*
(ruled 2026-10-17: "entangled" is the format's word and stays in this prose; the row read
*Entangled password*), backed by `Keys.EntangledState() {On, CanEnable,
Reason}`: turning it on asks whether the vault file could have been copied before now and then
for the new password twice, changing it asks whether someone else may know the password and then
for the new one twice, each re-keying the vault in the same commit on its first, pre-selected
answer (below), and turning it off confirms — "Stop requiring a password with every YubiKey?",
"After this, a YubiKey opens the vault with its PIN and touch alone. One of the vault's unlock
methods is asked for first." and *Turn off the password*, a standard button beside *Cancel*,
since nothing should suggest weakening the vault (ruled 2026-10-18; its primary was the accent
*Turn off password*, over a body that said nothing of the proof asked next), while turning it on
and changing it keep the accent; each is a ceremony for the VMK by any way in and then re-wraps
every hardware slot offline from the kept `K_P`, drawing a fresh `entangle_salt` (FORMAT §6).
On a vault with no YubiKey the row follows the cached facts the status and
`EntangledState.HasHardware` / `HasStandalone` carry (ruled 2026-11-07; worded by the plain-words
ruling, `lib/rekey.ts` `passwordRow`): beside a standalone password with the switch off, "Off",
*Turn on…* greyed "Switch to a YubiKey first."; beside one with the switch left on (a vault made
before option A), "On, from the next YubiKey added", *Change…* greyed "Switch to a YubiKey
first." and *Turn off…* live; on recovery keys alone with it on, "On, from the next YubiKey
added", *Change…* and *Turn off…* live, since a YubiKey added later is wrapped from the kept
`K_P`; on recovery keys alone with it off, "Off" (no YubiKey, so nothing is recommended yet:
ruled 2026-12-06).
**No field asks for the old password** (the ruling of 2026-09-07; reworded 2026-10-27, since the
proof itself may ask it): the change proves an unlock method first, as every act on this page
does, so proving with a YubiKey asks for the vault's current password with its PIN, as an unlock
does; but the dialog has no field of its own for the old password, and nothing else asks for it:
whoever reaches the VMK — by the recovery key or the standalone password as much as by a token —
can already enrol a way in of their own, so asking the old password there would be friction and
not a guard, while the password's purpose, a second factor against a stolen or broken token, is
untouched: a stolen token does not reach this page. The critique's alternative — the old asked
once, checked offline for one Argon2id run against the kept `K_P`, with a *Forgot it?* path that
turns the password off through the removal ceremony — is recorded in DECISIONS should the ruling
be revisited.

Turning it on is refused where the slot invariant would break (FORMAT §6.4): in a vault whose
active slots are all hardware keys, one password would then stand in front of every way in, so
`Keys.SetEntangled(true)` is refused for the invariant's reason before the ceremony starts and
before a password is typed; the row says it as its line, "Off. Add a recovery key to turn it
on.", with *Add a recovery key…* in *Turn on…*'s place, which opens *Add an unlock method* on
a recovery key (one line, not a bar and a title saying it twice); `CanEnable` greys the
switch ahead of any ceremony, as *Remove* is greyed from `SlotView.Removable`. The same
predicate from the other side: with the password on, `Removable` is false for the last recovery
slot when every other active slot is a hardware key. Turning it off is never refused. Enrolling a
key asks for no password — an enrolled key inherits the vault's setting and is wrapped from the
kept `K_P` offline — except the first way in of an adopted backup, which sets the vault's
entanglement afresh, a backup carrying no `K_P` (FORMAT R28). The rotate dialog loses its
"except a key whose entangled password…" clause: every way in is re-wrapped, always.

**Switch to a YubiKey…, the core's part** (ruled 2026-11-07; the page's forms and words are the
study's, under the owner's rulings). A password vault reaches a YubiKey in one act and one commit,
never through recovery keys alone: `Keys.BeginSwitchToToken(label, keepPassword, rekey,
withRecoveryKey)` (§3) proves it is the user, then sets up the new YubiKey exactly as *Add an
unlock method…* does, then commits `keystore.TradePasswordForToken`: the standalone password's
slot removed, the YubiKey's added, and the header's switch on with a fresh `entangle_salt` and the
`K_P` of the password the vault keeps, in the same flip (FORMAT §6), re-keying the vault in it on
`rekey` (FORMAT §8), then the commit that retires the state before (R41), then nothing more: the
act saves no backup and has no backup step (ruled 2026-11-07). The password always goes on — the
vault's password with every YubiKey, asked after its PIN — in the same words, typed once as the
proof and kept by the core until the commit (§2.2), or new ones, chosen in the second half's first
view, before the card, so that nothing typed can fail after a key is made on the YubiKey. A vault
that kept a `K_P` beside its standalone password has it replaced by the words typed. Every rule
the vault decides — no standalone password, no recovery key, a second password, a tampered
region, and, since the switch audit of the same day, the YubiKey's name (valid UTF-8 of at most
120 characters, `keystore.CheckLabel`: `params`) and the vault file's room for one more unlock
method (`vault.slots_full`) — is decided from the cached facts before the ceremony and from the
handle after the proof (`keystore.CanTradePasswordTo`), so nothing is written to a YubiKey for a
vault that would refuse it, and no refusal of the records follows Argon2id: the keystore asks the
same before its derivation. The YubiKey's name left empty is its serial's, unknown before the card:
its room is measured at the longest such name, which only admits, and at the shortest, which only
refuses, and between the two with the card's own once it is read, before its PIN; the key the
preflight stands in for the YubiKey's own is a size, never an identity, so a vault whose record
holds that very key refuses no other (the audit's second pass, the same day).
`BeginEnroll(token)` on a vault with a standalone password is refused the same way, as
`vault.slot_policy`, before any card is opened — from the cached facts before the ceremony, and
again from the handle the proof opened (`keystore.CanAddSlot`), which a cache made stale by an act
that added a password in between cannot pass (it was refused by the keystore at `AddSlot`, after a
key could have been made). The page's name fields take at most 120 characters.
A failure whose outcome is known, the commit's own included, changed nothing: the trade is one
commit, and what a failed commit wrote is retired at once, as for every act. Its end at Done
carries `Rekey`, `KeepPassword`, the YubiKey's label in `SlotLabel` and `After` (the switch on, the
recovery keys' IDs); an end short of Done after a key was generated carries `Generated`.

**Switch to a YubiKey…, the page's part** (ruled 2026-11-07, the study's words under the owner's
rulings: the verb a switch, never *Replace* or "in the password's place"; no *No password*; no
backup anywhere in the act). It is met on the password's card and in *Add an unlock method…* with
*YubiKey* chosen (§6), and named by the password's greyed *Remove…* and the row's lines (above);
`vault.slot_policy` says "A YubiKey cannot be added beside a password that opens the vault by
itself. Use Switch to a YubiKey… on the password's card." should the core's refusal ever reach the
page. The form, *Switch to a YubiKey?* (520 px, a form that opens on the checked answer of its
password's question, its height not changing with the answers; where the window is too short its
body scrolls under the fixed foot, as every dialog's does — 777 px of body in a 580 px view at
1086 × 694 and a 440 px one at 866 × 554, the bar and its tick within the first 330 px; the
owner accepted the scroll, 2026-11-27; since the plain-words ruling of 2026-11-29 it stands in
a 1086 × 694 window with no scrollbar), reads, in order: its body, "The password then opens the
vault only with a YubiKey. Earlier copies still open with the password alone, and the 2 replaced
copies in Enfold's folder may, until you delete them." (the clause on replaced copies only while
Enfold's folder keeps any, in the singular for one); one attention bar, "If this YubiKey is lost,
only a recovery key opens the vault.", holding the tick "I know where a recovery key for this
vault is kept", unticked each time the form opens, and under it its way out, "If not, Cancel and
use Show recovery key… first."; *Name this YubiKey*, optional, its placeholder the enrol
dialog's; the question *Password* over *Keep this vault's password* (pre-selected) and *Choose a
new password*, with no second lines; *Turn on…*'s question, *Could the vault file have been
copied before now?*, with its 'i', *About re-keying*, re-keying on its first, pre-selected
answer, whose second line is the follow-up by the password's answer and the recovery keys, "Re-
keys the vault. Then change the password and replace the recovery keys." with the same words,
"Re-keys the vault. Then replace the recovery keys." with a new password (singular for one), the
other's "The vault keeps its key."; the Next line by the password's answer, its two lines'
room kept so the box does not move, "Next: type the password, then insert the YubiKey, enter its
PIN and touch it." or "Next: type the password, then the new password twice, then the YubiKey's
PIN and a touch."; and *Switch to a YubiKey* or *Switch and re-key* (accent), greyed until the
tick is given, its title the way, "Tick that you know where a recovery key is kept.", beside
*Cancel*. How the PIN, the password and the touch follow one another, and the re-keying's
limits, are this spec's (above) and the 'i''s, no longer the form's. A user who
wants the YubiKey alone turns the password off afterwards with *Turn off…*.

The ceremony's dialog is *Switch to a YubiKey*, with the enrolment's two-part line (§6). Its proof
heads "Type this vault's password" over "It stays the vault's password, asked after the YubiKey's
PIN." with the same words, or "Then you choose the new one." with a new password, whose form alone
has *Use recovery key instead* under it (§13's *The recovery-key proof*; its note "One of this
vault's recovery keys proves it is you."); a wrong password is the house's line under the field.
With a new password the second half opens on "Choose the password asked after the YubiKey's PIN",
*Password* and *Type it again*, "Every YubiKey in this vault will ask for it. Longer is better; a
passphrase of several words is best.", before the card; then the enrolment's views exactly, the
first wait reading "Now insert the new YubiKey" with nothing to take out. A YubiKey the second half
refuses in a way another could pass stands with *Use another YubiKey* (accent, taking the focus)
beside *Cancel*: a blocked PIN under "Type the new YubiKey's PIN" with the danger bar "This
YubiKey's PIN is blocked, so it cannot be used here. Nothing was changed: the password still opens
the vault."; no free slot (its sentence by the YubiKey's firmware, §3 *Keys*), a key it cannot
use, a key that did not prove itself, or a YubiKey that cannot make the key Enfold needs (FORMAT
Revision 3) under "This YubiKey cannot be used here", the code's sentence on the bar and
"Nothing was changed: the password still opens the vault." under it; pressed, the swap names the refused YubiKey by its serial until
it is out. A failure the user did not choose heads "Could not add the YubiKey" over the code's bar
and "Nothing was changed: the password still opens the vault.", with *Start again* beside
*Cancel*. Every end after a key was made on the YubiKey adds "The YubiKey keeps a key Enfold made
for this vault; it is unused, and takes one of the YubiKey's slots.", a cancel included: a
cancelled switch with such a key stays on its dialog as "The switch was cancelled" over the
nothing-changed line and that one, with *Close* alone, where every other cancel closes its dialog.
A retirement owed is the house's bar, "The vault file's old state is not cleared: a copy taken now
still opens with the password alone. Enfold tries again at each change." Done reads *Switched to
a YubiKey* or *Switched to a YubiKey and vault re-keyed*, then its Next line with its command as
the foot's accent and *Close* beside it (the plain-words ruling, 2026-11-29: the PIN, password
and touch order, said a third time, and the if-lost line, the form's bar, went): re-keyed with
the same words, "Next: change the password, then replace the recovery keys." with *Change…*;
re-keyed with a new password, "Next: replace the recovery keys." with *Replace recovery keys…*
(a new password chosen in a re-keying switch counts as the chain's change); not re-keyed,
"Next: add a second YubiKey, kept apart, in case this one is lost." with *Add an unlock
method…*, an act of its own rather than a step in a chain. Afterwards the password's card is gone, the
YubiKey's reads "added today", the row reads "On", and the backups card says the last backup is behind when the vault was re-keyed.

**A password added to a vault whose switch is on ends the switch** (ruled 2026-11-07, the
downgrade's option A for 1.0). A standalone password joins only a vault with no YubiKey (FORMAT
§6.4), so on a vault of recovery keys alone whose switch is on, *Add an unlock method…* with
*Password* commits the slot with the header zeroed and the `entangled_key` record dropped, in the
one flip (`AddSlot`, FORMAT §6): no `K_P` is left for a later YubiKey to be wrapped from, and the
row reads off from then. The proof and the prompt are the enrolment's as before; nothing new is
asked. The page says it where it is decided, in the enrol dialog's attention bar and its line
(§6); the vault's last YubiKey's greyed *Remove…*, the removal's last-protector line and the
re-keying removal's end name a password beside the new YubiKey (below and §6).

**Merge records.** Beside *Replace this vault with a copy…* (which replaces the vault kept here)
an *Import archives from a backup…* action (ruled 2026-10-17; it was *Import records…*: the
screen says archives, the registry's records are this prose's) opens a backup or a vault over a staged copy and proves it before anything is listed. Its dialog bears the action's name, *Import archives from a backup*; the proof step's buttons are *Continue* and *Cancel*, and the list's *Import 2 archives* (the count the ticks', *Import archives* greyed with none) and *Cancel*, which discards what was read (ruled 2026-10-17; they were *Read the records*, *Merge 2 records* and *Discard*).
`Vault.InspectRecords(path)` is a ceremony for **this vault's** VMK by any way in — the VMK is
what derives `KWK_secrets` and so the retired VMKs (FORMAT §7.6) — and it tries the current VMK
and then each `vmk_history` VMK against the incoming registry, newest first by the file's own
`vmk_generation`, which orders the attempts and decides nothing (FORMAT §18.2); each attempt
derives that VMK's Metadata key and decrypts the incoming registry at *its own* offset, length
and nonce with the AAD built from *its own* superblock fields. A file that opens this way needs
no key from the user; anything else — another vault, or a backup from a *later* generation,
which happens when this vault was rolled back to an older copy — asks for that file's own
recovery key, and the dialog says which before the button is pressed, naming each recovery slot
by its ID (below). A file that no VMK and no key opens is reported as *not this vault, or from a
generation this vault no longer keeps*, never as corruption. The ceremony re-wraps what it read
under this vault's `KWK` and returns a handle with the record list; the handle lives until
`MergeRecords` consumes it, the dialog closes (`Vault.DiscardRecords(handle)`), a lock trigger
drops it with every held key (§2.1), or a re-key of this vault drops it, since its keys are
wrapped under the `KWK` the re-key replaced (a merge then answers `ceremony.stale_prompt`, as for
any dropped handle). `Vault.MergeRecords(handle, ids)` is then an ordinary
registry write on the session, refused with `vault.archives_open` while any archive is open,
`ceremony.in_progress` while a ceremony runs and `op.in_progress` while a save, verify, compact
or rotation runs. A file that opens but fails its own slot-region hash (FORMAT R25) is listed
all the same: every field of a row comes from its authenticated registry, and what R25 guards —
the slot records' public keys, which a rotation wraps the next VMK to — is nothing a merge uses
(a recovery slot the file is opened through by its own key is checked by its own AAD).
`IncomingRecords` says so beside the rows (`IncomingFile.Tampered`, ruled 2026-10-13): the
dialog warns above the list, in the danger tier (§6, ruled 2026-10-18), that the records can be merged but the file itself is not to be kept
or trusted as a backup — Import and Verify backup refuse it.

The records are listed with checkboxes, ticked by default: a record whose `archive_id`, KID and
key the vault already has is skipped and listed greyed as *Already here* (a chip in sentence
case, ruled 2026-10-17); a known archive with
a new KID gains that version (the file's envelope decides which is current); a new `archive_id`
is added; a record this vault holds as forgotten is listed unticked with the chip *Forgotten*,
"Forgotten here on <date>. Ticking it restores it." (ruled 2026-10-17: every row's chip is
`chipCopy`'s — *New*, *Update*, *Forgotten*, *Already here* — and its line names archives, not
records or key versions), and ticking it is an explicit *Restore*. Fields are never taken by counter alone: version
lists union; a field the local record leaves empty is filled; a field the two hold differently —
`name`, `description`, `policy` — keeps the local value and the row says what differed ("named
'Photos 2023' there"), except `always_require_full_auth`, which is set if either side has it and
cleared by neither; the fields that describe a *copy* — `last_path`, `last_seq`, `hash_at_seq`,
`last_ciphertext_hash`, `last_stored_size`, `last_written_at` — are the other vault's observation
of its own file and are never taken over the local ones. Every record the merge changes is
written with `revision = max(local, incoming) + 1` and this vault's `device_id` as
`last_writer`, so a merge in the other direction sees a descendant rather than a rival
(SYNC.md §5).

**The rotate dialog** — *Re-key the vault?*, opened by *Re-key vault…* (ruled 2026-10-17; it was
*Rotate now…*, which collided with the archive's *Rotate key…*), its body "Every unlock method
gets the vault's new key. Earlier copies and backups keep opening with the unlock methods they
had, and reaching the archives they held." with its 'i', *About re-keying*, saying when to
re-key and that an archive stays open to an earlier copy until *Re-key archive…* runs on it,
and the Next line "Next: one unlock method; the other YubiKeys need not be present." ("Next:
one unlock method." on a vault with no YubiKey; the plain-words ruling, 2026-11-29; it said "no
YubiKey is needed for this" until 2026-10-27, while the proof is a YubiKey wherever the vault has
one) and its buttons *Re-key
vault*, or *Re-key, then back up* once the backup is ticked (it opens unticked, ruled
2026-11-07; it opened ticked whenever the vault had a recovery key), and *Cancel* — shows
the last backup's time and offers a backup by the rule every dialog that re-keys shares
(below): it asks, it never refuses to rotate without one, and it never keeps a copy of the
vault (FORMAT §18.3, DESIGN trap 29). **The backup is taken after the re-key**, inside the
rotation's own ceremony once the re-key and its retiring commit have landed
(`RotateNow(backupPath)`: one proof, one dialog), at the vault's new key, and, like every
`Keys.Export`, records `lastExportAt`. Ruled 2026-10-27, reversing 2026-09-07 and 2026-10-17,
which took it before ("no backup means no rotation"): a backup taken before is at the vault's
key being retired, which on the "lost" path must be assumed leaked, and adopting it continues at
the vault's retired key (FORMAT §15, R28); one taken after is at the vault's new key and holds
no removed recovery key.

**Re-keying at a removal, a password change and turning the password on** (ruled 2026-10-27;
DESIGN §5, *Revocation*). *Remove…* opens *Remove <name>?* — "(added <date>)" after the name
where two methods share it — a form. Its body says what stops and what still opens, the replaced copies counted with their
way out (the plain-words ruling, 2026-11-29): "Desk YubiKey stops opening this vault now. Earlier
copies of the vault file still open with it, and the 2 replaced copies in Enfold's folder may,
until you delete them.", or for a recovery key, the one method a backup holds, "<label> (<ID>)
stops opening this vault now. Earlier copies and backups still open with it, …" (the clause on
replaced copies only while Enfold's folder keeps any, `RetiredCopies`, singular for one). Where
no YubiKey or password would remain (`lib/rekey.ts` `lastProtector`: the last YubiKey, or the only
password beside recovery keys alone), one attention bar: "After this only the recovery keys open
the vault. Add a YubiKey or a password here afterwards." Then it asks DESIGN §5's factual
question, naming the method: "Why are you removing this YubiKey?" (or "this recovery key?") over
*Lost, stolen, or I am not sure*, first and pre-selected, and *I still have it, and it never left
my control*; a standalone password is asked "Why are you removing this password?" over
*Someone else may know it, or I am not sure* and *Only I have ever known it*, since a password
is not lost but known. Under each answer a second line says what it does, so the dialog opens on
the checked answer (§6, Forms) and its height does not change with the answer: the other's "The
vault keeps its key.", the cautious one's the re-key and the follow-up the end will name, in at
most 15 words, per state as `followUp` picks it (`cautiousLineOf`): "Re-keys the vault. Then add
a YubiKey, change the password, replace the recovery keys." for the last YubiKey with the
password on ("…Then add a YubiKey or a password, then replace the recovery keys." with it off,
and for the only password); "Re-keys the vault. Then change the password and replace the
recovery keys." where another YubiKey stays and the password is on ("…Then replace the recovery
keys." with it off, and where another password stays), singular for one recovery key; for a
recovery key, "Re-keys the vault. The others may be exposed: Cancel and use Replace recovery
keys…" ("The other may be exposed" for one), since whoever has it can open an earlier copy or
backup and read the other recovery keys there. The question's legend has an 'i', *About
re-keying*, with what re-keying cannot do (a recovery key's removal its own paragraph, which
adds that *Replace recovery keys…* replaces them all and to check the unlock methods for any
the user did not add, FORMAT R38): the limit no longer stands open under the question, as its
"protects the future, not the past" line did until 2026-11-29. *Change…* opens *Change the password for every
YubiKey?*, whose body reads "Every YubiKey will ask for the new password. Earlier copies still
open with a YubiKey and the old password." and whose Next line reads "Next: one unlock method,
then the new password. Other YubiKeys need not be here.", and which asks "Why are you changing
the password?" with the standalone password's two answers; *Turn on…* opens *Require a password
with every YubiKey?*, its body "Every YubiKey will ask for this password after its PIN, so a
stolen YubiKey alone cannot open this vault file. Earlier copies still open with a YubiKey
alone.", its Next line "Next: one unlock method, then choose the password.", and asks "Could the
vault file have been copied before now?" over *Yes, or I am not sure* and *No, it was never
copied*, since a copy made before the switch keeps opening with a YubiKey alone; each cautious
answer's line is "Re-keys the vault. Then replace the recovery keys." (singular for one), and
each legend has the shared 'i'. On a vault with no YubiKey (recovery keys alone, the switch kept
for the next YubiKey added) each body is its first sentence alone, since no earlier copy need
hold a YubiKey, and the cautious line is "Re-keys the vault." alone, since *Replace recovery
keys…* is greyed there and the end names no next step. *Turn off…* asks nothing and offers no re-key: the file then opens without the
password anyway, so a re-key would revoke nothing. The first answer makes the act and the re-key
one commit (FORMAT §8), so a crash, a failure or a lock leaves the old state whole or the new
one; every act that writes the slot region, the re-key, the replacement and an enrolment among
them, is followed in its ceremony by the commit that retires the file's earlier state (FORMAT
R41), and when that does not land the act still ends done, saying so, takes no backup, and the
changes §2.1 names wait until it lands, each trying to finish it first, as the next unlock does;
the files inside the archives do not wait. A commit that fails after writing part of its change
is retired at once inside its own act, so that "Nothing was changed." stays true of the file. A
removal the invariant would refuse is refused before any ceremony. A re-keying removal of a
YubiKey does not ask for the YubiKey it takes away: the wait names the other YubiKeys, and where
none remains and no standalone password does, the proof is one of the vault's recovery keys; a
password's removal is proved by typing a password, the one removed included. **The backup** is
one rule in the five dialogs, the rotate dialog's and the replacement's included: *Export a
backup afterwards*, with its hint, "Last backup: none recorded" or the last one's time, drawn
whenever a recovery key remains after the act and, since 2026-11-07, unticked as the dialog opens
whatever the act and the answer (the owner: a local backup is a marginal feature for most users,
and ticked by default it added confusion and copies of the key material; it may matter again
with a cloud backup or sync); why a backup taken afterwards matters stands behind the tick's 'i',
*About backing up* ("A backup made before now is at the vault's old key; restoring it would
bring that key back. One made afterwards would not."; the replacement's tick has none), where
until 2026-11-29 a reason stood open above the tick; where no recovery key would remain, "No
backup of this vault can be made without a recovery key." stands in its place. The tick is the
user's from then on: the answer does not move it (it followed the answer until 2026-11-07). Each primary
names what its press does, the backup included: *Remove and re-key*, *Remove unlock method*,
*Remove, re-key and back up*, *Remove, then back up*, and likewise *Change…*, *Turn on…*,
*Re-key, then back up* and *Replace, then back up*. The backup is written inside the act's
ceremony after its change has committed and been retired, from the re-keyed vault; a Save dialog
cancelled at the press changes nothing, and an export that fails leaves the act done, its end
saying the backup was not saved and why. Each act proves an unlock method once and ends as what
is now true: "Unlock method removed and vault re-keyed", "Unlock method removed", "Password
changed and vault re-keyed", "Password changed", "Password turned on and vault re-keyed", "Vault
re-keyed", "Recovery keys replaced and vault re-keyed" ("Recovery key replaced and vault
re-keyed" for one); turning the password on or off without a re-key ends "Done". **The ends
point onward in one chain, the password first**: a re-keying removal's end offers *Add an unlock
method…* where a YubiKey's removal left the vault with recovery keys alone, else *Change…* where
the password is on, else *Replace recovery keys…*; an unlock method added from that end's button
goes on in the same chain; a re-keying password change's or turning on's end offers *Replace
recovery keys…*; the replacement's end offers *Change…* where the password is on and was not
changed earlier in the chain, and otherwise nothing; and an end never points back to recovery
keys or a password change its own chain made, a chain being the acts begun from one another's
ends: an act begun from the page itself that re-keys starts a new one, so that a later exposure
gets the whole advice again (§6, Controls). Each end decides from what its act committed, and
says the step as its Next line, only after the cautious answer, with its command as the foot's
accent (§6; the plain-words ruling, 2026-11-29; the cautious answer's second line said it
before the press). Each
act is its own commit, not one repair: until the chain's last act lands, the recovery keys an
earlier copy held still open the vault, and whoever holds one reads what the vault file holds
meanwhile.

**Replace recovery keys…** (ruled 2026-10-27; DESIGN §5, the table's fourth row; FORMAT R38). In
the head of *Unlock methods*, beside *Add an unlock method…* and *Re-key vault…*; greyed while
the vault has no recovery key ("Add a recovery key first.") or only recovery keys ("Add a
YubiKey or a password first."; the way alone, the plain-words ruling of 2026-11-29: a new
recovery key can be shown again only through one; the core refuses with `vault.setup_needed`: no protector would remain to show a
new recovery key again, and adding one is the next step anyway). Its dialog, *Replace
the recovery key?* or *Replace the 2 recovery keys?*, a form that opens on its submit
and says each line in the singular for one recovery key, reads (the plain-words ruling,
2026-11-29): its body, "You get 2 new recovery keys, and the old ones stop opening this vault.
Earlier copies and backups still open with the old ones.", with its 'i', *About when to
replace* — "Replace them when an earlier copy or backup of the vault may have been opened by
someone else: it holds every recovery key. If it was opened with a YubiKey or a password, remove
that unlock method first." —; one line on what to have ready, "Have a printer or a drive ready:
if Enfold locks after 10 minutes idle, nothing is changed." (`idleEffectiveMinutes`, the time
the session runs on, never a stored value the core clamps); the backup tick, unticked as it
opens (ruled 2026-11-07; it was always ticked), with its hint and no 'i'; and *Replace recovery
keys* (accent; *Replace recovery key* for one) or *Replace, then back up*, and *Cancel*.
Changing the password too stands at the end's Next line, not here. `Keys.ReplaceRecoveryKeys(backupPath,
withRecoveryKey)` is one ceremony of kind `replace`: the proof (a YubiKey, else the password,
or a recovery key by the user's word, ruled 2026-11-29: *Use recovery key instead* below);
then, for each old recovery key in the order the page lists them, a new recovery key made with
the old one's label, its ID none that another unlock method or another new recovery key shows
(FORMAT §18.4), and shown in the recovery key's dialog in keep mode (§6) until the user has kept
it (`StepKeepKey`, the prompt `kept`), the next one made only then; then the confirmation
(`StepConfirm`, the prompt `confirm`), one row per recovery key, its label and which new ID
replaces which old one; then one commit that adds the new recovery slots, removes every old one
and re-keys the vault, the new recovery keys' copies kept under the vault's new key only (FORMAT
§8), so none is ever readable with its old one; then the commit that retires the earlier state;
then the backup, after. Until the commit nothing is written, and each new recovery key is held
in a locked page from its making until the replacement ends (§8). A cancel, a lock or a failure
before the commit changes nothing — the act at once retiring whatever a failed commit wrote of
the new recovery keys, so that no sheet the page says to destroy still opens anything — and the
page names the recovery keys shown and never added — in the failed dialog, and in a bar on the
Vault page that stays until closed, across a lock, and goes when another vault is opened,
imported or created — so their sheets can be destroyed; every one-time link the act made is
dropped at its end, whatever the end; an outcome that is not known — a save that could not be
confirmed, or a conflict with another writer, which may come after the replacement itself
committed — is Broken, and the dialog and the Vault page's bar say to keep every sheet until,
after *Reopen*, the Vault page's IDs say which recovery keys are the vault's, never to destroy
them; the bar then settles itself by those IDs, at the first read of the unlock methods after
the reopen's unlock. The end lists the same rows and, by what the backup did, one line on the old sheets:
while no backup holds the new keys, the attention bar "No backup holds the new keys yet; keep
the old sheets until one does, then destroy them." with *Export backup…*; once its backup was
written, "Keep the old sheets until the new backup opens, then destroy them." (each in the
singular for one). The backups made before still open with the replaced recovery keys, and this
vault can still import archives from them (FORMAT §18.2); the end leaves them to the user. Its
Next line, "Next: if the vault file was copied, change the password too.", with *Change…*, stands
where the password is on and was not changed earlier in the chain; otherwise it offers none. The backups card then says, until a new backup
is recorded, that the last one "opens only with recovery keys this vault no longer has".

**The recovery-key proof** (ruled 2026-11-29, overturning 2026-10-17's "the dialogs offer no
recovery key" and 2026-10-27's two cases). What a recovery key opens did not change: it has
always opened the vault's key by itself, at the lock screen as in any reader of the format, and
so everything the vault holds. What changed is what the app lets its holder do. Before, they
reached the app's acts through the cases that existed (a removal of the vault's only YubiKey,
an enrolment with no YubiKey at hand, *Switch to a YubiKey…* with a new password) and through a
YubiKey of their own added first; but on a vault whose password with every YubiKey is on and
unknown to them, the YubiKey they add inherits that password, so while the vault kept two or
more YubiKeys they could not change or turn off the password, re-key the vault or remove a
YubiKey; with one YubiKey they could, but only by first removing it with a re-keying removal,
which a recovery key proved (2026-10-27), the vault of recovery keys alone it left proving the
rest. On a vault with a second standalone password and no YubiKey they reached no act at all:
the switch and a YubiKey's enrolment are refused there (`vault.slot_policy`), and a recovery
key's proof of an enrolment is refused on a vault with no YubiKey (`params`, §3). Since
2026-11-29 the app gives them the acts themselves: on a vault with two or more YubiKeys these
are new authority, as is every act a vault of two passwords admits (§3), and on a vault with one
YubiKey they no longer cost that YubiKey its place. The acts are: changing
or turning off the password with every YubiKey without its current words, re-keying, replacing
the recovery keys, exporting a backup and removing any unlock method the invariant allows (and,
beside them, *Rename…* and the records import), all but the three exceptions below. Every act on
this page whose proof would be a YubiKey's — *Add an unlock method…*, *Remove…* (a YubiKey's or a
recovery key's), *Re-key vault…*, *Change…*, *Turn on…* and *Turn off…*, *Replace recovery keys…*,
*Export backup…* and *Rename…*, and the records import's proof (*Import archives from a
backup…*) — offers *Use recovery key instead* on a vault that holds a recovery key and a YubiKey that may prove it (not
the one a re-keying removal leaves out), by one placement rule (`lib/lockscreen`
`offersRecoverySwitch`, `recoverySwitchAt`): wherever the proof waits on the user with the
YubiKey — the wait for a YubiKey of the vault, the PIN's form, alone or with the vault's
password, after a wrong PIN too, and the vault's password asked alone after an accepted PIN and
a wrong password — stands *Use recovery key instead*, a standard button (§6, Controls); on the
last try the attention bar carries *Use recovery key* in its place, as the lock screen's does,
and it is not drawn twice; at *No match* and at a blocked PIN *Use recovery key* is the accent
beside *Cancel*, as on the lock screen, No match keeping the step's own line and Blocked's bar
naming the way out (§6 names these exceptions) (ruled 2026-11-06 for an enrolment, widening
2026-10-27's wait and *No match*). Never while the YubiKey is read, touched or derived from, never
on the password prompt the merged form answers by itself, never in an enrolment's second half (a
blocked PIN there has *Cancel* alone). The three exceptions: *Switch to a YubiKey…* with the
same words, which only their typing proves (with a new password its proof is the vault's
password, typed, and the switch stands under that form; ruled 2026-11-07); a YubiKey renamed to
its default, which that YubiKey alone proves, its serial read from the card that proved; and
*Show recovery key…*, whose wait, PIN's form, last try's bar, Blocked and No match all stand
without it, as before 2026-11-29: a showing is a YubiKey's or the password's, never a recovery
key's (DESIGN §5, the ruling of 2026-09-07, kept on 2026-11-29; the core answers `params`, §3).
Pressed, the act is cancelled, the page waits until it has ended, as the lock screen's own switch does,
and begins the same act again with `withRecoveryKey`, the last argument of every act's call
(§3) — through the very closure its dialog handed the page (`lib/api.ts` `asRecoveryProof`) —
the dialog staying up throughout, and the proof is the recovery key, its note saying the plain
thing once: "Your recovery key proves it is you instead of a YubiKey.", with the act's own next
step after it where it has one ("The new YubiKey comes next.", "The new recovery key comes
next.", "You choose the password next." for *Change…* and *Turn on…*). A vault whose methods are
all recovery keys proves with one, as before, every act it admits ("This vault has only its
recovery keys, so one of them proves it is you."); it admits neither a showing nor *Replace
recovery keys…*, both refused `vault.setup_needed` (no YubiKey or password to authorise a
showing, none left to show a new key again), and both decided again inside the act from the
handle that proved, so that an unlock or a removal that lands after the check changes neither
(the rename audit of 2026-11-29, H1 and H2); its setup is *Finish setup*. A re-keying removal of the vault's
only YubiKey, with no standalone password, proves with one too, its note saying why
("One of this vault's recovery keys proves it is you, since the YubiKey being removed is not
asked for."). The records import's proof is drawn by the merge dialog, which passes the switch
the same way: pressed, the
inspection is cancelled and `Vault.InspectRecords` begun again inside `asRecoveryProof`, the
cancelled state held on the panel until the new one's first event, and taken once (*Start
again* keeps the recovery key's proof; the switch is not offered again); this vault's recovery
key proves it, and the file's own, when one is asked, is asked after it (§3). After an enrolment of a YubiKey proved so, a new YubiKey then comes at once, with no YubiKey to
take out first — unless a YubiKey of the vault is in the reader, which is waited out as any
YubiKey that already unlocks the vault is (§3 Keys, ruled 2026-11-06) — and the end says the
next step: "Now remove the lost YubiKey: Remove… on its card asks why, and re-keys the vault
when it was lost." A new recovery key is shown as any added
one is, its note saying when it can be shown again: "Show recovery key… shows it again, after a
YubiKey or a password.", or, on a vault of recovery keys alone, "… once a YubiKey or a password is
added." (the plain-words ruling, 2026-11-29, which cut the digits' caption); *Remove…* on the lost YubiKey is then enabled,
which is how a user with no spare YubiKey yet withdraws the lost one. No moment of an act but the
proof's waits on the user offers a recovery key; a YubiKey added with a recovery key is why the
replacement asks for unknown unlock methods to be removed. So the case the feature exists for — one YubiKey, lost, and one recovery
key — goes: unlock with the recovery key; add the new YubiKey, proving with the recovery key;
remove the lost one, answered *Lost, stolen, or I am not sure*, proving with the new YubiKey and
re-keying; with the password on, change it; then replace the recovery key. With no new YubiKey
yet, a second recovery key added the same way lets the lost one be removed now.

**The recovery key's ID** (FORMAT §18.4) is on the sheet, in the text file and at the reveal; the
lock screen's recovery prompt lists the vault's recovery keys by ID alone (§6; ruled 2026-11-29,
it listed *label · ID · date*) so the right sheet is picked before a digit is typed.

**Rename…** (ruled 2026-11-29). Each YubiKey's and each recovery key's card has *Rename…*; the
password's has none, its name being fixed. It opens the house's small rename form, *Rename
<name>*: *Name*, holding the current name, all of it selected, bounded as every label is (120
characters), with *Restore default*, a small standard button that empties it, and a placeholder
that says what an empty name gives ("Recovery key"; "Named after its serial number"): an empty
name is the default, here as at *Add an unlock method…*, and the name sent is trimmed. *Rename*
is greyed while the name would not change (the one it has; the empty name on a recovery key
already called "Recovery key"). The label is inside the record's authenticated wrap (FORMAT
§6), so a rename is an act with a proof like every other on the page, under the dialog title
*Rename <name>*: `Keys.BeginRename(recipientID, label, withRecoveryKey)` (§3) re-wraps that one
record under the new label in one commit, the record keeping its identity — its recipient ID,
its date, a recovery key's ID and escrow — and the vault its key and generation, landed as
every slot-region change is, with no format change. A YubiKey renamed to its default is proved
with that YubiKey, whose wait names it, another YubiKey being *No match* and no recovery key
offered; the core reads its serial from the card that proved, "YubiKey <serial>". The end is
quiet: the dialog closes by itself and the foot says "Renamed to <name>"; an end that carries
more (a retirement that did not land) stands on its dialog, and a failure has *Start again*.

**`lastExportAt`** is the settings file's (§3): an object `{vaultId, at, gen, recovery}` — the
hex `vault_id` of the vault exported, Unix seconds, and since 2026-10-27 the VMK generation
exported and the hex IDs of the recovery slots the backup holds (a stamp without them makes no
claim about either) — written only by `Keys.Export` and by the backup an act takes after its
change. It reads as *never* when absent, zero, ahead of the clock, or carrying another vault's
id, and *never* makes the confirmations above say that no backup is recorded here rather than
name a date. It is a local, unauthenticated convenience: it chooses wording (it also ticked the
backup of the dialogs that re-key until 2026-11-07, when that tick began to open unticked
whatever it says) and dates the backups card's status, which also says when the vault was
re-keyed after it or its recovery keys were replaced (§6, through `Vault.BackupStatus`, §3), and
it never gates a cryptographic operation.

**The acts run their ceremony in a dialog of their own** (ruled 2026-10-17). Once *Add an unlock
method*, *Remove <name>?*, the rotate dialog, the password's own dialogs or the replacement's is
answered, once *Export backup…*'s Save dialog has named a place, and at once for *Show recovery
key…*, the act's ceremony stands in a dialog that bears its name — *Add an unlock method*,
*Remove an unlock method*, *Re-key the vault*, *Show the recovery key*, *Export a backup*,
*Password with every YubiKey* (turning it on or off), *Change the password for every YubiKey*,
*Replace the recovery keys* (*Replace the recovery key* for one), *Switch to a YubiKey* — drawn
as §6, *Controls*,
says: the lock screen's views at a dialog's size, one height for every step, the touch's green
over the body, and its buttons in the foot band. The proof is the core's way in for a slot
change — the YubiKey where the vault has one, else its password (`acquireUnlocked`), not asking
for the YubiKey a re-keying removal takes away, and a recovery key in the two cases of *The
recovery-key proof* (above) — so the dialog opens on the YubiKey's wait at once rather than on a
quiet instant. The enrolment's is the one two-part line (*Prove it is you · Add the new unlock
method*, which *Switch to a YubiKey* shares); a recovery key enrolled, and the reveal, end in
the recovery key's dialog (§6), which
takes over from the act's; a replacement's new recovery keys are shown in it before
its commit, and the act's dialog returns for the confirmation and the end. The
proof of *Import archives from a backup…* runs the same panel inside that dialog,
between its proof step and its list, the foot band's *Continue* and *Cancel* then
the panel's. A proof typed on a vault with no YubiKey heads with what to type
and why, as the YubiKey's wait does; a failure the user did not choose offers
*Start again* beside *Cancel* in the act's own dialog, which begins the act again with what it
was begun with — an act that failed with its outcome known changed nothing and wrote no backup,
so it begins again whole, its backup to the same file, and a replacement with new recovery keys
(ruled 2026-10-27, reversing 2026-10-17's "no backup means no rotation": the rotation's backup
came first, and *Start again* after a failed backup began with the backup again); a failure
whose outcome is unknown leaves the vault Broken (§2.1), which refuses the act begun again.

**What changes in §3.** `VaultStatus` gains `Entangled`, `VaultFileSize` and `TamperedReason`
(`vault.tampered_hash` · `vault.tampered_generation`, so the warning can tell a damaged file from a
spliced or rolled-back region); §2.1's cached facts
are `VaultID`, `ModifiedAt`, `Entangled`, `Slots()`. `SlotView` loses `Entangled`, `Stale` and
`Escrowed` — every recovery slot has its escrow record from the commit that creates it (FORMAT
R38), so `vault.no_escrow`, `EscrowOpenedKey` and the Vault page's "Made before Enfold kept
recovery keys" state go too. `BeginEnroll(kind, label)` loses `entangle` and the `Choose` step
for hardware keys; `Choose` remains for `kind = password`, the standalone slot's own.
`CreateVault`, `ImportFile` and `FinishSetup` keep `entangle` — each is the moment a vault's
switch is chosen rather than inherited. `Keys.RewrapStale`, `VaultStatus.RotationPending`,
§2.2's rewrap loop and the lock screen's `SwapKey` state go with the deferred rotation (FORMAT
§8); a generation mismatch is `Tampered`. `ArchiveSummary` gains `Description` and
`ForgottenAt`; `List(showHidden)` lists hidden and forgotten records together, and the page,
which reads the whole registry, filters the views itself (`lib/archlist.ts` `viewRows`): *Show
hidden* adds the hidden records and never a forgotten one, and the Forgotten view (View ›
Forgotten) lists the forgotten records alone (ruled 2026-10-19); the chips on the name's line say
what a row is (*Hidden*, *Forgotten*; `chipKinds`). "There is no Forget in 1.0" is struck from §3 in favour of this section.

Bound methods this adds: `Archives.Rename(id, name)`, `Archives.SetDescription(id, text)` (at
most 1 024 bytes of UTF-8, FORMAT §7.1), `Archives.Forget(id)`, `Archives.Restore(id)`,
`Archives.Delete(id, alsoFile bool)`, `Archives.Details(id) ArchiveDetails{ArchiveID,
Description, CreatedAt, LastPath, CurrentKID, Revision, LastWriter, LastSeq, HashAtSeq,
LastCiphertextHash, ForgottenAt, AlwaysRequireFullAuth, Hidden, NoCompression, Versions
[]VersionView{KID, CreatedAt, RetiredAt, State}}` — one registry record read whole, hex strings
for ids and hashes, Unix seconds for times, the policy as named booleans, and no
`wrapped_archive_key`, no nonce and no offset, so §1's boundary holds; refused with
`vault.locked` outside Unlocked — `Archives.CheckFiles()`, `Vault.InspectRecords(path)` (a
ceremony of kind `records` that ends at `StepRecords` with the handle in `SlotLabel`, as the
reveal ends with its URL), `Vault.IncomingRecords(handle) IncomingFile{Records
[]IncomingRecord{ArchiveID, Name, Description, CreatedAt, Versions, Action skip · version · add ·
forgotten, ForgottenAt, Differs []{Field, Theirs}, Ticked}, Tampered}` (Tampered: that file fails
its own R25 hash), `Vault.MergeRecords(handle, ids)` (a registry write on the session)
and `Vault.DiscardRecords(handle)`, `Keys.EntangledState()`, `Keys.SetEntangled(on, rekey,
backupPath)` and `Keys.ChangeEntangledPassword(rekey, backupPath)` (ceremonies of kind
`entangle` and, since 2026-10-27, `password`), since 2026-10-27
`Keys.ReplaceRecoveryKeys(backupPath, withRecoveryKey)` (a ceremony of kind `replace`) and the
third argument of `Keys.BeginEnroll(kind, label, withRecoveryKey)` (the standalone password and the
first way in are the only `Choose` prompts, each typed twice on the page and sent once under the
one prompt — the first way in's in two fields of the create, restore or finish-setup dialog,
which answer the ceremony's first `Choose` prompt from there, the rest in a second field under
the one prompt; ruled 2026-10-17; each of the two fields with its own eye, out of the Tab order,
Alt+F8 turning it from the field, ruled 2026-12-10, §6; each a password field in both states, its
shown characters drawn over its bullets, and neither taking Chinese, Japanese or Korean text or
punctuation by any road, ruled 2026-12-11, §6, in place of the eye's `type="text"`), `Vault.LastExportAt() int64` (seconds, zero for *never*), and since 2026-10-18
`Vault.BackupStatus()` (§3). Codes this adds:
`archive.forgotten`, `archive.delete_failed`, `archive.file_unreachable`,
`archive.not_this_archive` (the proven mismatch: nothing removed, the page asks once more before
forgetting), `archive.description_long`, `archive.name_invalid` (a rename that is empty or over
1 024 bytes), `vault.not_this_vault` (no VMK and no key opened the incoming registry — never
worded as damage), `vault.tampered_hash`, `vault.tampered_generation`, `vault.escrow_missing` (the
registry keeps no copy of this recovery key — replace the slot; never a refusal of the unlock).
`vault.no_escrow` and `EscrowOpenedKey` go; `vault.stale` stays for the A/B stale-copy warning and
`Session.Live`. *Import archives from a backup…* lives on the Vault page, among *Backups and
copies* (§6; ruled 2026-10-18, direction 10 — it stood in the Archives page's command bar, with a
pointer to it from the Vault page's Backups card), and on the Archives page's empty vault — the
vault must be Unlocked for it, so the lock screen cannot offer it; the key-not-in-vault dialog's
*Import archives from a backup…* hands its ask to the Archives page, which opens the picker on
arrival, and a merge that succeeds there opens the file that dialog was about (§6, the Archive
page). The merge dialog stands above every route and closes on a lock. The rotate dialog's
backup is taken in the same press and the same ceremony as the rotation, after it (until
2026-10-27 the page began the rotation while the export's ceremony still ran, which the core
refused, so the vault was never re-keyed); a Save dialog cancelled at the press rotates nothing.

## 14. Install, upgrade, uninstall

*Ruled 2026-09-21 (the user's "do it this way" on every point); the decisions are marked where
they are taken.*

**One installer, per user, no elevation.** The installer, built with Inno Setup
(`build/windows/inno/enfold.iss`, the only installer — DECISIONS 2026-09-06, amended 2026-12-12)
installs for the current user alone: `%LOCALAPPDATA%\Programs\Enfold`, `PrivilegesRequired=lowest`,
no UAC prompt (decision 1). An unsigned
binary behind a UAC prompt is the worst first impression an unsigned binary can make; the vault
is per user already (§2.1); and DESIGN §2 accepts the same-user attacker, so the write
protection of Program Files buys nothing the design counts on. A machine-wide install is not
offered in 1.0. The installer's pages are, in order, Inno's *Select Additional Tasks* (one box,
*Create a desktop shortcut*, unticked), on a PC without the WebView2 Runtime a page that
installs it (below), *Install Enfold* (what is installed and where), the
progress, and Finish with *Run Enfold* — no
directory page, since there is one place and the one path the product lets a user choose is
the vault's, inside the application, and no licence page (decision 2). It writes `enfold.exe`,
`icon.ico`, Inno's uninstaller (normally `unins000.exe`) with its log, and a Start-menu
shortcut; a desktop shortcut, on the user's own desktop, only when its box is ticked — unticked
by default (ruled 2026-12-13, amending decision 2's "no desktop shortcut" after the owner's
clean-machine test looked for one); an upgrade preselects the box as the last install left it
(Inno's `UsePreviousTasks`), and a silent install, still not offered, could name the task,
`desktopicon`, with `/TASKS=` or `/MERGETASKS=`. The uninstall entry (HKCU,
`com.dreamxwarden01.enfold_is1`) carries the `ProductVersion` of `enfold.exe`, which the build
takes from `build/windows/info.json`, and `common:update:build-assets` rewrites that file from
`info.version` in `build/config.yml`, which is the release's.

**WebView2.** The Evergreen runtime is looked for — the machine's key, then the user's, a
version of `0.0.0.0` counting as absent — when the wizard comes to the page after *Select
Additional Tasks*, and once more before the files. When it is absent that page is shown, a
page of the wizard's own (ruled 2026-12-14), and Microsoft's bootstrapper is run from it,
only when the user presses the page's button, online only, as SCOPE says — **with its
own window**, not silently: the first VM test watched tens of seconds of an installer that
showed nothing while the runtime downloaded, so the bootstrapper's own window, with its
progress bar and its *Cancel*, is what the user sees (a cancel there is a failed run, and is
treated as one), and the wizard's page says that the window is Microsoft's — first, at a
press of *Install it* that carries no shield, as the user (a
per-user runtime, no prompt), its exit code written into Setup's log, **unless Microsoft Edge's
machine-level updater is on the computer**
(its `path` under `HKLM\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate`): then the run as the user
is skipped, since it cannot succeed and, run with its window, the bootstrapper asks for the
machine's rights by itself — the fourth VM test saw Microsoft's prompt, then Enfold's
question, then the prompt again — so the user meets one question and one prompt; and, when
the runtime is still absent after a run as the user, once more **elevated** — the first clean-machine test (2026-09-30)
found the per-user run failing on a machine that has Microsoft Edge, because Edge's machine-
level updater takes over a per-user install and needs the machine's rights (Microsoft's
distribution notes say so) — but only after asking (the user's ruling, 2026-09-30; its words
ruled on 2026-12-13, its place on 2026-12-14): the page, *Enfold needs the WebView2 Runtime*,
says what the runtime is and why Windows will ask, and carries one button named by what it
does, *Install it*, with Windows' shield; the wizard's *Next* is not shown until the runtime is
there, and *Cancel* is the no, which the page says; on arrival the focus is on *Cancel*, so
Enter installs nothing; each press of the button with the shield shows one UAC prompt,
Microsoft's signed bootstrapper's, not Enfold's: one in an install that goes well, and one more
for each *Try again* the user chooses. A press of *Install it* or *Try again* made less than a
double click's time after the page last changed is ignored: the second click of a double click
never presses the button that has just taken the first one's place.
A declined prompt, an installer that ran and failed, or
one that Windows could not start changes the same page to *The WebView2 Runtime is not
installed yet*: what happened, in plain words (a hint where the exit code is known, the code in
hexadecimal: the elevated run's, or, when that one has none, the as-user run's; Windows' own
error when it could not start), and two buttons, *Try again* (Setup looks for the runtime
first, then runs Microsoft's installer elevated once more) and *Open Microsoft's download page*
(the browser, as the user). Once the runtime is there the page says *The WebView2 Runtime is
installed* and shows *Next*. A stop ends on **Inno's Preparing page, rewritten** — no progress
bar, no details list, since a
progress page left standing reads as a hang (the user's second test, 2026-09-30) — titled
*Enfold was not installed*: the text says that nothing was installed — which is true of
Enfold, the check running before any file, key or shortcut of Enfold's is written — and why.
For the runtime the stop is reached only when it is not found as Setup gets ready, in a silent
run or after it went away: the reason, Microsoft's page for end users as a link, *Back* (twice,
to the page that installs it) and *Close*; no *Run Enfold* box. The stops
that are not about the runtime keep one *Close*.
The script's `PrepareToInstall` returns the reason before Setup's
first step, so nothing of Enfold's has been written (Microsoft's installer, run from the page
before, may by then have installed the runtime, and *Cancel* asked after that says so: "Setup
has not installed Enfold yet. If you leave now, only the WebView2 Runtime stays installed.";
and Setup's own switch `/LOG=` writes the file it is given before any
check, as `/SAVEINF=` does once the checks have passed — Inno's, and no directive turns them
off); an error raised on the runtime page (the bootstrapper that cannot be unpacked, for one)
is caught there and shown on the page as what happened, *Setup could not run Microsoft's
installer:* with the error's own words; an error raised while Setup
gets ready is caught and is a stop of the same kind, *Setup
could not get ready:* with the error's own words, because Inno left to itself would show a box
and then let *Next* go on to the files (the reviews' finding, 2026-12-12), and Setup's first
step refuses to begin unless `PrepareToInstall` returned its empty string; a failure after the
files have started is Inno's own
error, and Inno undoes what this run created, as far as it can — a file replaced in an upgrade
stays replaced, and a late failure of an upgrade can take the shortcut and the uninstall entry
with it, which the installer run again puts back; the
class `Enfold.efd` and `.efd` are written only after the last step that can fail, so a rollback
never leaves `.efd` pointing at nothing. The uninstaller ends the same way when it cannot proceed
(Enfold running and *Cancel* chosen; a folder it cannot write): a message box saying *Enfold was
not removed*, the reason, and that nothing was removed. A silent install (`/SILENT`,
`/VERYSILENT`) is not offered in 1.0. Run all the same on a PC without the runtime, it
installs nothing: the page is not shown, since nobody could press its button, and Setup stops
before the files with the runtime's stop, exit code 7; no switch presses that button.
Windows 11 ships the runtime; a
Windows 10 machine may not, and the clean-machine test below is that path.

**A running Enfold.** The installer never kills the process: an operation may be running — a
commit is crash-safe, a staged drag is nobody else's to end, and a kill is not an exit; no file
it installs is handed to Windows' Restart Manager (`CloseApplicationsFilterExcludes`), so not even
`/CLOSEAPPLICATIONS` can close it. Before it
writes, it opens `enfold.exe` for writing, without creating or truncating it — a write handle
that changes nothing;
a sharing violation means Enfold is running (the executable of a running process cannot be
opened for writing), and the installer says "Enfold is running. Quit it from the tray icon, then
Retry." with *Retry* and *Cancel*; an access denied is not that — a stopped executable the user
cannot write is a permissions problem, and the installer says so on its stop page ("Enfold's
folder cannot be written:", the folder on a line of its own, then "Check the permissions on
that folder, then run this installer again.") and stops rather than asking for a quit that
would change nothing. The uninstaller does the same
before it removes anything.

**Upgrade** is the installer run again: the files replaced in place, the shortcut and the
association rewritten (the desktop shortcut too while its box stays ticked; unticked, one made
before is left until the uninstall), the uninstall entry's version updated, and nothing under
the data folder
touched. A downgrade is the same run — nothing in the program folder is versioned data — except
that a vault or an archive written by a newer format refuses to open under the older program,
which is FORMAT.md's rule (§10), not the installer's.

**`.efd` belongs to Enfold** (decision 3). The installer registers `.efd` for the user — the class `Enfold.efd` (a ProgID has no spaces),
shown as "Enfold archive", the application's icon; the registry view the 64-bit Explorer reads
(`HKCU64` in the script) — and the uninstaller unregisters it, restoring what was
there before — the association that was
the user's before the first install, which an upgrade must not overwrite with Enfold's own (the
backup is taken only when the current default is not `Enfold.efd`); the open command quotes the
executable's path, since a per-user install path carries the user's name and its spaces; and a
WebView2 version of `0.0.0.0` counts as absent, as Microsoft's detection rule says. Opening an archive from Explorer — a double-click, *Open with*, a path on the
command line — reaches the one running instance (§2.4's single instance: a second launch hands
its arguments over and exits) or starts one, shows the window, and asks the core to open the
file **by its envelope's `archive_id`**, never by name: a record with that id opens as if its
row had been double-clicked — the vault unlocked first when it is locked, the lock scene, saying
"Unlock to open <file>" with a × that forgets the request (§6, the lock screen; ruled
2026-10-18), and then the archive — and the record's `last_path` moves to this path when it differs, the file
having just proved where it is, the same write *Locate…* makes (decision 4), written only
while the vault the open began under is the one selected, its vault ID at its path: overtaken
by another selection, it answers `vault.needs_unlock` (a vault then lost or broken answers its
own state) and the page asks once more (ruled 2026-12-11); no record with
that id → the page says "This archive is not in your vault." with *Import archives from a
backup…* as the way on (ruled 2026-10-17: "key" there was the archive key, a technical word),
the file is not touched, and a merge taken from there that succeeds opens the file once its
dialog closes — forgotten by a picker or merge closed without a merge, a lock or a newer open
(ruled 2026-10-18); a file that is not an Enfold archive (the magic wrong) is a
toast and nothing more. Several paths at once: the first is opened, the rest are counted and named in a toast ("2 more
archives were not opened: spare.efd, other.efd. Enfold opens one at a time."). The Archives
page's *Open file…* (Ctrl+O) and an `.efd` dropped on that page take this same path, from the
page rather than the shell (ruled 2026-10-14): the page numbers those opens itself, apart from
the shell's request numbers, and the newest open of either kind is the one whose answer
lands. A forgotten
record answers `archive.forgotten` as everywhere else (§13); a path that is not there answers
`archive.not_an_archive`, there being no archive either way; a path inside the data folder is
refused before anything is read, §3's vault-source rule holding for a command line as for a
dialog. **How the path reaches the page** (built 2026-09-21): at launch the shell parses its
arguments — flags skipped, a relative path resolved against the working directory, folders and
missing files skipped, the first remaining file the request — and holds the request in a slot
the page asks for at boot (`Shell.PendingOpen`, right after its first `Status()`), because an
event emitted at launch has no page to hear it yet; a second launch hands its arguments to the
running instance (`SecondInstanceData.Args`, which unlike `os.Args[1:]` still carries the
program's own path first — dropped, with a test), which stages the same slot and also emits
`shell.open`, so the request opens once whether the window was up (the event) or being
recreated from the tray (the slot); a sequence number makes it once. The core's call is
`Archives.OpenPath(path)` (§3), answering the archive's id and whether the record's path moved;
a vault that is Locked answers `needs_unlock`, the page keeps the path across the lock scene
and retries once after the unlock — or at once, when the refusal arrives after the status has
already turned Unlocked. Two more rules the review of the build wrote (2026-09-21): an archive
already open from another path is not moved — `archive.open_elsewhere`, the page naming the
open path ("This archive is already open from <path>. Close it there first.") — while the same
path simply shows it; a request staged while an earlier one is still waiting merges into it, the
earlier first path staying first and the newcomer's joining the rest; the page serialises the
requests and drops a result whose number is no longer the latest, leaves the archive it was
showing before it opens another, and takes down the previous request's dialog when it accepts
a new one; the envelope is read from a handle that has passed §3's opened-source check, so a
hard link to the vault answers `archive.source_is_vault`.

**Uninstall** removes the program folder, the shortcut (and the desktop one, when one was made:
Setup logged it), the association, the uninstall entry
and the WebView2 profile at `%LOCALAPPDATA%\Enfold\WebView2` — recreatable, and meant to hold
nothing decrypted: every response is `no-store`, the profile is swept at start and removed at
exit, and inspecting it after a preview is a release gate (§4) — and **nothing else under
`%LOCALAPPDATA%\Enfold`** (decision 5):
the vault at its default place, `settings.json` and the log stay, and the uninstaller's last
message says so: "Your vault
and settings stay in %LOCALAPPDATA%\Enfold. Delete that folder yourself if you mean to." — the path
left unexpanded, as Inno's last message has it (ruled 2026-12-12; Explorer's address bar opens
it as typed). The profile folder is removed whole: a file the user put inside it goes with it.
By hand, that is: Enfold refuses to create or select a vault, a backup or an archive there
(`swept_place`, §3, ruled 2026-12-12).
`%TEMP%\Enfold` is left to the temp folder's own life. Beyond the profile, nothing is removed that
the user could not recreate. The uninstaller removes itself too: Inno's uninstaller runs from a
temporary copy and removes itself, and the program folder is gone afterwards — unless the user
put a file of their own in it, which stays, and the folder with it.

**Distribution** (decision 6). GitHub Releases, one asset per release — `enfold-amd64-installer.exe` —
with its SHA-256 in the release notes, and the notes saying that the binaries are unsigned
(SCOPE, ruled 2026-09-13) and what SmartScreen shows: "Windows protected your PC" → *More
info* → *Run anyway*. No portable archive in 1.0: the executable runs from anywhere with its data
in `%LOCALAPPDATA%` regardless, and can be a second asset later. Not in 1.0 (decision 7): starting
with Windows (a settings switch writing the user's Run key, later), a machine-wide install,
languages other than English.

**The clean-machine test** — a VMware guest with Windows 10 and no WebView2 runtime, the passes
T1 to T16 of `docs/research/installer-inno.md` §5: install (the runtime page; *Cancel* there;
its prompt declined, then *Try again*), first run and a vault created, an `.efd` double-clicked from
Explorer, the installer run again over the running instance (refused, then accepted after a quit
from the tray), uninstall with the vault still in place and the uninstaller saying so, reinstall
opening the same vault, the `.efd` backup, a downgrade, the takeover of an NSIS install, light
and dark, a silent run, an elevated one, and last the owner's own machine. And, on the same
guest, the broad test of the application itself.

**Maintenance — the next release's, designed now** (the user's ask, 2026-09-21: "a mode that
detects the installed version and offers update, repair and uninstall"). The same installer
file serves all three, so nothing else has to be shipped or found. At start it reads the
uninstall entry (HKCU, `DisplayVersion`) and, when one is there, opens on a maintenance page
instead of the first page: the installer newer than what is installed → *Update* (the ordinary
run, the page saying which version becomes which); the same version → *Repair* (the ordinary
run: the files written again, the shortcut, the association and the entry rewritten) or
*Uninstall* (the installed uninstaller run and waited for, the installer then closing);
the installer older → the page says so and offers to install this version over the newer one
anyway, the caveat being FORMAT.md's — a file written by the newer program refuses to open —
and nothing the installer does. The uninstall entry gains `ModifyPath`, set through Inno's
`AppModifyPath`, pointing at the
installer's own place, so that *Apps & features* shows *Modify* beside *Uninstall* and opens the
same page (the installer copies itself to the program folder for that; the copy is what the
uninstaller removes). In 1.0 the installer over an existing install simply installs — the Update
and Repair paths without the page — since there is no second version to tell apart; the page
comes with the first release that has a predecessor. Checking for updates from inside the
application — an outbound request to GitHub — is an online service by SCOPE's rule and waits
with the rest of them.

