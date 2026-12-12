# The vault's identity at registry writes: the specification

**Ruled by the owner on 2026-12-11:** "do that core change", after the outside audit of the
archive's close found a queued key rotation writing its key version into another vault's
record, and the record of the selection's races had left members 14 to 22 of that family open
(`docs/DECISIONS.md`, 2026-12-10 and 2026-12-11). This file is the specification that change
is built from: a map of every late registry writer, two independent designs and a judge, all
read-only. Its two questions for the owner were ruled on 2026-12-12, both as it recommends:
the archive left open under another vault stays as recorded, and the refusal gets no code of
its own in this change. The notes it cites by name (`map.md`, `design-one-gate.md`,
`design-each-site.md`) were the study's scratch files and are not in the repository.


Written by reading alone: no go command, no test and no build was run. Every file:line is at
HEAD 83e8aa7 and was read for this note. Whatever could not be checked by reading is marked
UNVERIFIED. "A" is the vault an act began under, "B" another vault (another vault ID), "B+r" a B
that holds a record of the same archive ID (by a merge), "copy" a file with A's vault ID (a
backup, a file copy), "P" A's path, "Q" another path.

## 1. The verdict (150 words)

Neither design as written; a graft, nearer one-gate. Kept from one-gate: the vault mark
(vault ID, path) taken in the act's first hold and carried by the handle, the reservation and
the owed receipt; member 22 closed; an absent record never counted as paid; the handle left
open as the record has it. Kept from each-site: the shape the 2026-12-10 ruling names, one
predicate called in each writing hold, built on knownIDLocked so it holds in every state;
identity before the session, so a foreign receipt never enters c.owed; archive.not_found
where another vault is unlocked. Dropped: one-gate's shared sentinel error, its
unlocked-only gate and its marks compared with ==; each-site's handle changes, which are
incomplete and amend a recorded sentence. Added: two sites the map and both designs missed,
Forget's write and the page's Locate. About 160 product lines in four files, 27 tests, no
page change.

## 2. The sites today

The four cases asked for: L = a lock and nothing else; LU = a lock and an unlock of the same
vault; X = another vault without the record; C = a copy with the record (same vault ID; at P it
is reachable with a handle open, at Q only by an act that holds no handle). Xr (B+r) is added
where it differs from C.

How another vault gets under a running act (the reach of every row):
- With a handle installed, only an UNLOCK that finds another vault's bytes at the unchanged
  path publishes it: publishUnlockedLocked session.go:1409, the test at :1416, "It never
  refuses" :1411-1415. Every gated open refuses another path (openRefusalLocked
  session.go:540-555, :551) and another vault ID at the same path (session.go:320-328) while
  len(c.archives) > 0. The publication closes clean handles and lets read ones go
  (closeCleanArchivesLocked session.go:404-413); a handle whose turn is held, or that
  compacts, stays installed and mounted (:406-407). That handle is member 17's root.
- An act that holds no handle is not held back by the archive guard at all: CreateArchive
  between its holds, DeleteArchive (a c.deleting claim), an open between its reservation and
  its install (c.opening), Forget after its close, the page's Locate. For these another PATH
  can be selected too, so a copy at Q is reachable.
- A same-ID file is never "another vault" (knownIDLocked session.go:371-379; the tests at
  :320 and :1416 compare the ID): nothing is reset for it, at P or at Q.
- The cached vault ID changes to another vault's only after otherVaultLocked has run
  (writers: session.go:286, :351, :1188, :1454, keys.go:813, :2324, vaultfile.go:475), so
  c.owed never holds an entry of another vault ID than the selected one. It can hold entries
  of the same ID owed at another path.

| # | site (HEAD) | L | LU | X | C / Xr | reach |
|---|---|---|---|---|---|---|
| R | recordReceiptLocked ops.go:1692-1716; callers archives.go:978 (open's adoption), :1731 (every commit and add checkpoint), ops.go:1962 (compaction), :2538 (reclaim), :2680 and :2692 (rotation) | session refuses, c.owed[archive ID] = receipt (:1707-1711), paid by applyOwedLocked at the next unlock | written, or paid at the unlock | fn returns nil for an absent record (:1696-1698), which is NOT errNoChange: an unchanged registry is committed into B's file (session.go:804-810 abandons only errNoChange), then receiptOwed and copyMismatch are cleared and the owed entry deleted (:1713-1715): "paid" | C at P: written into the copy's record by archive ID, no kid check. Xr: B's record takes A's file's seq, size, time, hash; Revision++, LastWriter = B's device | a handle busy at B's publication; the length of the operation (an add, a compaction, a verify) |
| A | applyOwedLocked session.go:1554-1595; callers :1482, ceremony.go:379, attempt.go:589, shutdown.go:63 | n/a | pays by archive ID and CurrentKID; unmatched dropped; receiptOwed cleared for every id | B's publication emptied the table first (session.go:386) | C at Q: not another vault, so the table is kept and PAID INTO THE COPY (no race needed: owe under a lock, close the archive, open a backup at Q, unlock). Xr after B was published and locked: a receipt of A's leftover handle is owed by archive ID and paid into B+r at B's next unlock | by hand, no timing |
| V | Verify's end hold ops.go:1757-1772 | op fails vault.needs_unlock; nothing owed | lands | success, an unchanged commit into B, copyMismatch cleared | written into the copy's / B+r's record (hash, seq, size) | the hash of the whole file: minutes |
| C | compaction's end ops.go:1951-1990 (receipt :1962, reopen :1984) | receipt owed with its hash; the reopen answers vault.needs_unlock; paid at the unlock | lands, reopened | "paid" as R; the reopen answers archive.not_found; the file is compacted | receipt into the copy / B+r; then openArchiveFor reopens whatever that vault's record names, under it | the whole-file rewrite: minutes; "compacting" is always skipped by the publication |
| K | RotateKey's registry hold ops.go:2634-2662 (write :2641, the file :2664) | vault.needs_unlock or ceremony.in_progress; nothing written; file untouched | lands in A, file rotated | "archive record missing" (:2644), an internal error; file untouched (the barrier may first have finished B's own owed retirement) | C at P: version into the copy, file rotated. Xr: a key version wrapped under B's session into B's record, CurrentKID moved; then (handle busy, still installed) A's file is re-sealed under a kid only B holds, or (handle closed or let go while queued) the file part fails and B keeps a version no file uses. No check that c.archives[oa.id] == oa | the rotation waits at oa.opMu.Lock() :2622 behind any operation: as long as that operation |
| N | CreateArchive ops.go:2715-2797 (hold 1 :2741-2760, file :2761, seam :2773, write :2777, removal :2791) | file removed, vault.needs_unlock | registered in A, key wrapped at the write | REGISTERED IN B, key wrapped under B, last_path = the new file | registered in the copy (at P or at Q) | no handle: any selection; a path whose create stalls |
| D | DeleteArchive records.go:324-442 (hold 1 :338-369, removal :390, forget :414-426, presence :427-431, failure :432-438) | file gone, archive.delete_failed, record current, presence marked in A's maps | forgotten in A | errNoChange (:417): SUCCESS answered, A's record current with its file gone | the copy's or B+r's record is forgotten for a file it may not name; presence written into its maps | no handle; a folder read and a removal that stall |
| F | ForgetArchive records.go:206-250 (hold 1 :211-213, closeForRecord :222, hold 2 :223-243) | vault.needs_unlock | forgotten | archive.not_found | the copy's or B+r's record forgotten | closeForRecord (archives.go:1501-1518) waits up to 3 s and then for the handle's turn in CloseArchive: a stalled operation; missed by the map |
| P | OpenPath: reservation archives.go:565, Locate :571 (ops.go:2845-2868), openReserved :587 | vault.needs_unlock, reservation released | lands | Locate answers archive.not_found | last_path moved in the copy / B+r; openReserved's first hold (archives.go:873-898) then reads record and keys of whatever vault is unlocked and installs the handle under it | one os.Stat; a stalled share (member 22) |
| L | the page's Locate ops.go:2845-2868 (stat :2850, write :2853) | vault.needs_unlock | lands | archive.not_found | written into the copy / B+r | one os.Stat before the write, nothing read of the vault first; missed by the map |
| O | an open's install archives.go:914-942 (check :921) | refused, handle closed | lands (pinned selectionraces_more_test.go:391) | refused vault.needs_unlock | C at Q: the ID is equal, so the handle opened with A's keys is installed under the copy | archive.Open |

Not late (decided and written in one hold, nothing off the mutex before): RenameArchive
records.go:38, SetArchiveDescription :83, RestoreArchive :260, HideArchive ops.go:2823,
MergeRecords merge.go:468 (the mutex held throughout, the handle dropped at every lock), the
purge session.go:1521, the lock times settings.go:429-446 (already checked against the vault
ID, member 8). Key ceremonies write through their own handle (keys.go:2307).

## 3. The design

### 3.1 The rule

Every act that ends with a registry write takes, in its first hold, a mark of the vault it
began under; the hold that writes compares the mark with the vault selected then, before the
barrier and before the registry, and writes only when they are the same. Otherwise nothing is
written anywhere: a receipt is left to the archive's own file and shown pending on its handle,
a creation removes the file it made, and every other act answers a code the page already
words. A lock and an unlock of the same vault, a re-key, a Busy or a lost-and-found in between
are the same vault and change nothing of today.

### 3.2 The identity

`vaultMark{id [16]byte; path string}`: the vault ID as knownIDLocked gives it and
c.vault.path. Nothing of the session, the generation or rev: a lock and an unlock install a
new Session, a re-key installs the next one while Unlocked (settings.go:424-426), the
generation moves with our own commits, rev moves at every lock, and the record rules there is
no session-wide revision.

| what happened | id | path | same vault? |
|---|---|---|---|
| lock; lock + unlock; re-key; a ceremony | same | same | yes |
| Busy in between (busyID), lost and found (lostID) | same | same | yes |
| a same-ID file put at P (restored backup, import in place) | same | same | yes: ruled 2026-12-10 ("the same vault coming back"); nothing but the generation could tell them apart |
| a copy opened at Q | same | differs | no |
| a rebuilt vault at P (fresh ID, keystore/mutate.go:71-72) | differs | same | no |
| another vault, with the record or not | differs | any | no |

The comparison is state-independent (knownIDLocked covers Locked, Busy and None), so "not the
same vault" is true while the other vault is merely locked too. Paths are compared with
samePath (core.go:271) and never with ==.

### 3.3 State and helpers (all under Core.mu)

session.go, beside knownIDLocked (:371):

```go
// vaultMark names the vault an act began under: its vault ID and the place of
// its file. A lock and an unlock, a re-key, a Busy or a None in between leave
// both as they are; only another file's publication moves either.
type vaultMark struct {
	id   [16]byte
	path string
}

// markLocked is the mark of the vault selected now. Caller holds the state mutex.
func (c *Core) markLocked() vaultMark {
	return vaultMark{id: c.knownIDLocked(), path: c.vault.path}
}

// sameVaultLocked: the vault selected now, in whatever state, is the one m
// names. The zero mark names none. Caller holds the state mutex.
func (c *Core) sameVaultLocked(m vaultMark) bool {
	return m.id != ([16]byte{}) && m.id == c.knownIDLocked() && samePath(m.path, c.vault.path)
}

// elsewhereRefusalLocked answers an act whose vault is not the one selected:
// the state's own refusal, as sessionLocked words it, and archive.not_found
// while another vault is unlocked. It never reads the handle (a ceremony may
// hold it). Caller holds the state mutex.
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
```

Fields: `openArchive.vault vaultMark` (archives.go:29: set once, in openReserved, before the
handle enters c.archives; never written again); `opening.vault vaultMark` (archives.go:717);
`owedReceipt.vault vaultMark` (archives.go:126). Seams, nil outside tests (archives.go:668):
`compacted func()` and `locating func()`. Nothing bound, no event, no code, no setting, no
file format.

### 3.4 Every site as it will be

**S1 reserveOpenLocked** archives.go:724: the reservation takes `vault: c.markLocked()`. Both
callers (:565, :842) have read a live session in that hold, so the mark is never zero.

**S2 openReserved** archives.go:862. Hold 1 (:873-898), after sessionLocked succeeds:
`m := res.vault; if !c.sameVaultLocked(m) { c.mu.Unlock(); return ArchiveStat{},
coded(CodeNeedsUnlock) }`; `vid` (:881) goes. The handle literal (:908) takes `vault: m`. Hold
2 (:921): `if _, e = c.sessionLocked(); e == nil && !c.sameVaultLocked(m) { e =
coded(CodeNeedsUnlock) }`. Same code as today, now with the path and from the reservation.
The "raced with another Open" re-entry (:929-934) is reached only past that check. Nothing is
kept: the refusal installs nothing and closes the file, as today.

**S3 recordReceiptLocked** ops.go:1692:

```go
func (c *Core) recordReceiptLocked(oa *openArchive, rec archive.Receipt, hash *[32]byte) {
	if !c.sameVaultLocked(oa.vault) {
		// Another vault is selected. Written nowhere and owed to no one here
		// (c.owed is the selected vault's): the archive's file is the receipt,
		// adopted at its next open under its own vault (openReserved).
		oa.receiptOwed = true
		c.log("receipt for %s not written: its vault is not the one selected", oa.name)
		return
	}
	r := owedReceipt{vault: oa.vault, kid: oa.kid, seq: rec.Seq, size: rec.Size, writtenAt: rec.WrittenAt, hash: hash}
	missing := false
	e := c.updateRegistryLocked(func(g *registry) error {
		a := findRecord(g, oa.id)
		if a == nil {
			missing = true
			return errNoChange // nothing to write: no commit, no restamp
		}
		... the fields as today ...
	})
	switch {
	case e != nil:
		c.owed[oa.id] = r; oa.receiptOwed = true; c.log(...); return      // as today
	case missing:
		oa.receiptOwed = true   // never paid into a record that is not there
		c.log("receipt for %s not written: the vault holds no record of it", oa.name)
		return                  // not in c.owed, copyMismatch untouched
	}
	oa.receiptOwed, oa.copyMismatch = false, false
	if o, ok := c.owed[oa.id]; ok && c.sameVaultLocked(o.vault) {
		delete(c.owed, oa.id)
	}
}
```
Signature unchanged; all six callers unchanged. Commits, checkpoints and reclaims
(archives.go:1731, ops.go:2538) need no code of their own. The commit itself is in the
archive's file and the operation answers success, as today.

**S4 applyOwedLocked** session.go:1554: the batch is the entries with
`c.sameVaultLocked(r.vault)`; the others stay in c.owed untouched. With an empty batch it
returns. The write is today's. On failure only the batch is put back. On success receiptOwed
is cleared only on `c.archives[id]` whose `oa.vault` is the same vault. Unmatched entries of
the batch (kid moved, record gone, forgotten) are dropped as today.

**S5 ListArchives** archives.go:187: `if r, ok := c.owed[a.ArchiveID]; ok &&
c.sameVaultLocked(r.vault)`.

**S6 Verify's end** ops.go:1757-1772: `if !c.sameVaultLocked(oa.vault) { e =
c.elsewhereRefusalLocked() } else { e = c.updateRegistryLocked(fn) }`; fn sets `missing` and
returns errNoChange for an absent record; after it `missing` answers archive.not_found;
copyMismatch is cleared only when the hash was written. Nothing owed, as under a lock today;
the envelope repair already made stays (the file's own).

**S7 compaction's end** ops.go:1951-1990: after `oa.a.Close()` the seam
`if c.seams.compacted != nil { c.seams.compacted() }`; in the end hold, after
closeArchiveLocked, `var away *Error; if !c.sameVaultLocked(oa.vault) { away =
c.elsewhereRefusalLocked() }`; the receipt call and o.returned as today (S3 writes nothing
when away); after the hold and after the existing `err != nil` branch:
`if away != nil { c.emitArchivesChanged(); c.emitState(); return nil, away }`, before the
reopen. The file is compacted; nothing is reopened under another vault's record; the
operation answers what today's X and L answer (archive.not_found, vault.needs_unlock).

**S8 RotateKey's registry hold** ops.go:2634-2662:

```go
c.mu.Lock()
now := c.now().Unix()
var e *Error
switch {
case c.archives[oa.id] != oa:
	e = coded(CodeArchiveNotOpen) // closed or let go while this waited for its turn
case !c.sameVaultLocked(oa.vault):
	e = c.elsewhereRefusalLocked() // no key version for another vault's record
default:
	e = c.publishRegistryLocked(... as today ...)
}
c.mu.Unlock()
if e != nil { return nil, e }
```
Order of writes and crash rule unchanged (archive/rotate.go:25-30, DESIGN trap 21): the
version goes into the registry first, now only A's and only while the handle is installed;
every refusal comes before the first write and returns before `oa.a.RotateKey`, so the
envelope can only ever name a kid A holds and B never receives a version. A vault published
between the registry write and the file part cannot stop the file part (the turn is held, the
handle stays): the file ends under a kid A holds, and the end hold's receipt is S3. The two end
holds (:2671-2682, :2688-2693) are unchanged.

**S9 CreateArchive** ops.go:2741-2793: hold 1, after sessionLocked, `m := c.markLocked()`.
The write is taken explicitly:

```go
c.mu.Lock()
var e *Error
if c.sameVaultLocked(m) {
	e = c.publishRegistryLocked(... fn as today ...)
} else {
	e = c.elsewhereRefusalLocked() // registered in no vault
}
c.mu.Unlock()
if e != nil {
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		c.log("create: the new archive %s could not be removed: %v", filepath.Base(p), err)
	}
	return "", e
}
```
The file in every case: same vault and the write lands: kept and registered (a re-key between
the holds still lands, rekey_test.go:3705). Locked, a ceremony, an owed retirement, the vault
lost: removed, today's code. Another vault or a copy at Q: removed, archive.not_found (or the
state's refusal while that vault is locked). The file is an empty archive made by this call
with O_EXCL whose key exists only in this call's memory, so no vault could ever open it. Left
unregistered only by a removal that fails (logged; the user is told the creation failed and
nothing of the file, as today on the locked path) or by a crash between the file and the
removal (today's).

**S10 DeleteArchive** records.go: hold 1, after sessionLocked (:350), `m := c.markLocked()`.
The forget and the presence write share one hold:

```go
c.mu.Lock()
if c.sameVaultLocked(m) {
	e = c.publishRegistryAtLocked(true, ... fn as today ...)
	if c.vault.presenceKnown != nil {
		c.vault.presenceKnown[aid], c.vault.presence[aid] = true, false
	}
} else {
	e = c.elsewhereRefusalLocked()
}
c.mu.Unlock()
```
then the existing failure branch (:432-438: log, archives.changed, archive.delete_failed).
The presence write stays unconditional inside the same-vault branch (as today when the write
failed). Not written: the forget. A's record stays current with its file gone, exactly what
today's locked ending leaves; A's next unlock marks it missing and Forget finishes it.

**S11 ForgetArchive** records.go:211-243: hold 1 takes `m := c.markLocked()` before the
barrier. Hold 2 begins `if !c.sameVaultLocked(m) { e := c.elsewhereRefusalLocked();
c.mu.Unlock(); return e }`, before the busy check. A Forget begun with no vault known has the
zero mark and answers the state's own refusal, as today (vault.none).

**S12 Locate and OpenPath** ops.go:2845, archives.go:565-576:

```go
func (c *Core) Locate(id, newPath string) *Error {
	c.mu.Lock()
	m := c.markLocked()
	c.mu.Unlock()
	_, e := c.locateFor(m, id, newPath)
	return e
}

// locateFor is Locate for the vault m names; elsewhere says the write was
// refused because another vault is the one selected.
func (c *Core) locateFor(m vaultMark, id, newPath string) (elsewhere bool, e *Error) {
	... params, os.Stat as today, in today's order ...
	if c.seams.locating != nil { c.seams.locating() }
	c.mu.Lock()
	if !c.sameVaultLocked(m) {
		elsewhere, e = true, c.elsewhereRefusalLocked()
	} else {
		e = c.updateRegistryLocked(... fn as today ...)
	}
	c.mu.Unlock()
	if e == nil { c.emitArchivesChanged() }
	return elsewhere, e
}
```
openPathFor calls `elsewhere, e := c.locateFor(res.vault, id, path)`; on an error it releases
the reservation as today, and when `elsewhere && e.Code == CodeArchiveNotFound` it answers
`coded(CodeNeedsUnlock)`: the code openReserved already answers for an open overtaken by
another vault, on which the page asks once more (state.svelte.ts:861-869) and the vault then
unlocked decides afresh. Locate's new first hold reads the mark and nothing else.

**Untouched, deliberately:** closeCleanArchivesLocked, otherVaultLocked, updateRegistry* and
publishRegistry*, mountOpenLocked, acquireForOperation, statusLocked, decorateLocked, the
single-hold writers, the ceremonies. No new hold of Core.mu across file or card work
(os.Remove and os.Stat stay outside; Delete's two short holds become one); no new lock order.

### 3.5 What becomes of each result that cannot be written

| result | under another vault | kept? |
|---|---|---|
| a commit's, checkpoint's, reclaim's, rotation's receipt | not written, not owed; handle shows pending; logged | by the archive file: A's next open adopts seq, size, time (archives.go:960-979) |
| a compaction's receipt | as above; no reopen | as above; the hash is lost until a Verify (the row reads behind) |
| an open's adoption | cannot happen: the install is refused first | n/a |
| a receipt owed earlier (c.owed) | not paid into a copy at Q: stays in the table | paid when A is unlocked at P again; dropped when another vault ID is published (as today) or at exit |
| a verification's hash | not written; the operation fails | no (as under a lock today): run it again under A |
| a rotation's key version | nothing written anywhere, file untouched | nothing to keep |
| a new archive's record | not written; the file removed | nothing to keep |
| a delete's forget | not written; archive.delete_failed | A's record current, file gone: "file missing" at A's next unlock, then Forget |
| a forget | not written; refused | nothing changed |
| a moved archive's last_path | not written; refused | nothing changed |

## 4. What the page sees (no page file changes)

| refusal | code | sentence (frontend/src/lib/strings.ts) | exact? |
|---|---|---|---|
| a receipt whose vault is not selected, or whose record is gone from its vault | none; the row and Stat carry receiptOwed | Details: "Receipt: Pending" (:2945-2946), fingerprint "From before the last save" (:1600) | yes: the registry has not counted the save |
| Verify, rotation, compaction, Forget, the page's Locate ending under another UNLOCKED vault | archive.not_found | "The archive is not in this vault." (:602) | exact for a vault without the record and for a creation; inexact where that vault holds a merged record or is a copy that lists the archive (the sentence is then true only of the archive the act ran on) |
| the same under a vault that is locked, lost or broken | the state's own: vault.needs_unlock, vault.none, vault.broken | "Unlock the vault first." (:510) and theirs | yes, as today |
| CreateArchive under another unlocked vault | archive.not_found, shown by the page's notice (ArchivesPage.svelte:241-243, :1222-1230) | "The archive is not in this vault." | true (it is in none); it does not say the file was removed, as today's locked ending does not |
| Verify of a record gone from its own vault | archive.not_found | same | yes |
| rotation whose handle was closed or let go while it waited | archive.not_open | "The archive is not open." (:591) | yes |
| Delete whose forget meets another vault | archive.delete_failed | "The file is this archive, and it could not be deleted. Nothing was forgotten: ..." (:617; the dialog's own :1993) | NOT exact (the file is gone), the same inexactness today's locked ending has (records.go:432-437) |
| OpenPath or an open overtaken | vault.needs_unlock | "Unlock the vault first." | inexact while another vault is unlocked; in OpenPath the page asks once more first, so it shows only if that fails too; member 2's existing answer |

Events: kinds unchanged. Sentences of the documents (the builder words them; these are the
facts each must carry):

- docs/APP.md §2.3, after "...applied when the ceremony ends or at the next unlock before any
  archive is opened (dropped if the record's kid moved), shown as "saved; vault record
  pending"." (about line 676), ADD: a receipt is its vault's: the handle carries the vault it
  was opened under, its vault ID at its path; a receipt that comes due while another vault is
  selected is written nowhere and owed to no one, the handle shows it pending and the file is
  the receipt, adopted at the archive's next open under its own vault; a receipt owed is paid
  only into the vault at the place it was owed to; a record that is not in the registry is
  never counted as paid.
- docs/APP.md §2.3, the RotateKey bullet ("registry write #1 ...", about line 857), ADD: made
  only while the handle is still the installed one (archive.not_open) and only into the vault
  the archive was opened under (archive.not_found while another vault is unlocked): the file
  is re-sealed only after its own vault holds the version.
- docs/APP.md §3, the method list at `OpenPath` ("its `last_path` moved to this path when it
  differs — the same write as `Locate`", line 1220) and §14 (about line 6209), ADD: written
  only while the vault the call began under is the one selected; overtaken, it answers
  vault.needs_unlock and the page asks once more. At `Create`: a new archive is registered in
  the vault the creation began under or its file is removed.
- docs/APP.md §13, after "**`archive_id` matches**: the file is removed first, and only then
  is the record forgotten; ..." (about line 5496), ADD: the record forgotten is the one of
  the vault the delete began under; a lock or another vault during the removal leaves the
  record current with its file gone (archive.delete_failed), and no other vault's record of
  the same archive is forgotten. The same for Forget.
- docs/APP.md lines 247-248 and strings.ts:509 ("their saves would land in the wrong vault")
  stay: the guard stays and is still the first defence.
- docs/DESIGN.md "A result that arrives late" (line 750), a new bullet after the archive's
  open: a registry write an act on an archive ends with (a receipt, a verification's hash, a
  rotation's key version, a new archive's record, a deleted or forgotten record, a moved
  path) is checked against the vault the act began under, its vault ID at its path, carried
  by the handle, the reservation, the owed receipt or the act; a lock and an unlock of that
  vault or a re-key let it land; under any other vault it is written nowhere. The bullet
  above it ("the vault ID it began with") gains "at its path".
- docs/DESIGN.md trap 21 (line 1000), ADD: the registry is the one the archive was opened
  under, and only while its handle is the installed one.
- docs/DECISIONS.md: a new entry; 2026-12-10's "Left open" loses members 14, 15, 17 (the
  write) and 22; 2026-12-11's "A rotation queued on a handle writes its new key version by
  archive ID ..." is closed; its "stays open under it (member 17, not widened)" stays TRUE
  and gains "and nothing it does reaches that vault's registry".

## 5. The tests (new file internal/app/lateregistry_test.go)

Helpers, all from existing code: `newForeign(t, path, true)` with `version`, `add`, `commit`
(merge_test.go:27, :64, :85, :88) builds another vault with a password slot ("the other vault") holding a
record of a given archive ID and kid (B+r); `makeVault` (vault_test.go:269) builds B without
it; the swap of the file at the path and the unlock with the other password as
selectionraces_test.go:934-966; `h.settleLock` (merge_test.go:113); `parkAtView`
(letgo_test.go:229); `awaitQueuedOn` (letgo_races_test.go:26); `selectedVault`, `fileVaultID`
(selectionraces_test.go:29, :56). A copy at Q is the vault file's bytes written to another
path while Locked and settled, then `OpenVaultFile(Q, "")` and `unlockWithPassword`. B+r's
record takes the archive's real CurrentKID (so that HEAD's applyOwed would match it) and
last_path. "F" = expected to fail on HEAD, "C" = control expected to pass; every one is by
reading: UNVERIFIED. Tests using a NEW seam are judged with the seam field alone added.

| # | name | seam | asserts | HEAD |
|---|---|---|---|---|
| 1 | TestAReceiptIsNotWrittenIntoAnotherVaultsRecord | parkAtView "publish" (an add) | while parked B+r is swapped in and unlocked; after: B's record LastSeq, Revision, LastWriter unchanged; oa.receiptOwed; c.owed empty | F |
| 2 | TestAReceiptIsNotPaidIntoAVaultWithoutTheRecord | same | B without the record: oa.receiptOwed true; B's modified_at not moved by the receipt | F (paid, and an empty commit) |
| 3 | TestAReceiptDueUnderAnotherVaultsLockIsNeverPaidIntoIt | same | B+r unlocked, then locked, then the end let go, then B unlocked again: B's record unchanged, no entry for the archive in c.owed | F (owed by ID and kid, paid at B's unlock) |
| 4 | TestAReceiptAcrossALockAndAnUnlockLands | same | lock, unlock of A while parked: A's record at the file's seq, receiptOwed false | C |
| 5 | TestAHandleIsItsVaultsAgainWhenItComesBack | same | A, B, A while parked: the receipt lands in A | C |
| 6 | TestAnOwedReceiptWaitsForItsOwnVaultFile | none | owe under a lock, close the archive, copy at Q opened and unlocked: its record unchanged, the entry still owed; lock, P opened and unlocked: A's record has the seq, c.owed empty | F (paid into the copy) |
| 7 | TestAReceiptForARecordGoneFromItsVaultStaysPending | none | the vault file's bytes from before the archive was created are put back at P while locked, unlock (same ID: the handle stays), a commit: oa.receiptOwed true, copyMismatch untouched, modified_at not moved | F |
| 8 | TestAVerifyOfARecordGoneFromItsVaultIsNotFound | none | the same setup: Verify fails archive.not_found | F (success) |
| 9 | TestAVerifyIsNotRecordedInAnotherVault | parkAtView "verify" | B+r swapped in: the operation fails archive.not_found; B's LastCiphertextHash and HashAtSeq unchanged | F |
| 10 | TestACompactionIsNeitherRecordedNorReopenedUnderAnotherVault | NEW compacted | B+r swapped in: fails archive.not_found; B's record unchanged; no archive open | F |
| 11 | TestACompactionEndingLockedOwesItsReceipt | NEW compacted | lock only: vault.needs_unlock; after the unlock A's record has seq and hash (HashAtSeq == LastSeq) | C |
| 12 | TestAQueuedRotationOnAClosedHandleWritesNoVersion | the test holds oa.opMu, awaitQueuedOn "(*Core).RotateKey", closeOrDetachLocked as letgo_races_test.go:313 | archive.not_open; A's record still has one version | F (two) |
| 13 | TestARotationUnderAnotherVaultWritesNoVersion | the test holds oa.opMu, rotation queued, B+r swapped in, turn released | archive.not_found; B's Versions and CurrentKID unchanged; the file's seq unchanged; A swapped back and unlocked opens the archive | F (a version in B; A cannot open its file) |
| 14 | TestARotationQueuedAcrossALockAndAnUnlockLands | same with A unlocked again | two versions in A, the archive reopens | C |
| 15 | TestANewArchiveIsNotRegisteredInAnotherVault | created | B swapped in: archive.not_found, no file at the path, no record in B | F |
| 16 | TestANewArchiveIsNotRegisteredInACopyAtAnotherPath | created | copy at Q selected and unlocked: refused, file gone, the copy's registry unchanged | F |
| 17 | TestANewArchiveMeetingALockIsRemoved | created | lock only: vault.needs_unlock, no file (unpinned today) | C |
| 18 | TestANewArchiveAcrossALockAndAnUnlockLands | created | registered in A, the file kept | C |
| 19 | TestADeletesForgetIsNotWrittenIntoACopyAtAnotherPath | the deleteArchiveFile var (records.go:311), wrapping the real removal | after the removal the copy at Q is selected and unlocked: archive.delete_failed; the copy's record not forgotten; its presence maps hold nothing for the archive | F (forgotten, success) |
| 20 | TestADeletesForgetIsNotWrittenIntoAnotherVault | same | B+r at P: archive.delete_failed; B's record not forgotten | F |
| 21 | TestAForgetIsNotWrittenIntoAnotherVault | closing (archives.go:1301), reached through closeForRecord with the archive open and idle | B+r swapped in inside the seam: archive.not_found; B's record not forgotten | F |
| 22 | TestOpenPathsLocateIsNotWrittenIntoAnotherSelection | NEW locating | OpenPath of a moved file; in the seam the copy at Q is selected and unlocked: vault.needs_unlock; the copy's last_path unchanged; no handle; no reservation left | F |
| 23 | TestAnArchivesOpenIsNotInstalledUnderACopyAtAnotherPath | opened | in the seam the copy at Q: vault.needs_unlock, nothing installed | F (the ID is equal) |
| 24 | TestAReservationOpensNothingUnderAnotherSelection | relocated (archives.go:577) | after the move landed in A the copy at Q is selected: vault.needs_unlock, nothing installed | F |
| 25 | TestALocateFromThePageIsNotWrittenIntoAnotherSelection | NEW locating | Locate; in the seam the copy at Q: archive.not_found; the copy's last_path unchanged | F |
| 26 | TestTheVaultMark | none | sameVaultLocked: Locked, Busy (busyID), None (lostID) of the same vault true; another ID, the same ID at another path, the zero mark false; the path compared as samePath compares | new symbol |
| 27 | TestEveryInstalledHandleCarriesItsVault | none | after OpenArchive, a Verify of a closed archive, OpenPath and a compaction's reopen, the handle's mark is the selected vault's | new symbol |

Existing tests that must pass unchanged (to be re-read before the build): commit_test.go:33,
checkpoint_test.go:615, reclaim_test.go:807, mutation_test.go:45, core_test.go:689,
rekey_test.go:3705/2828/1096, selectionraces_test.go:759/777/934,
selectionraces_more_test.go:118/299/356/391, selectionraces_halves_test.go:154,
letgo_races_test.go:313, records_test.go:596, openpath_test.go:306/601,
lifetime_test.go:478. The hand-seeded `owedReceipt{seq: 7}` (selectionraces_test.go:700) has
the zero mark: it is now neither paid nor dropped by an unlock; those tests assert only that
it is still owed or that another vault's publication emptied the table (UNVERIFIED that no
other test expects it consumed).

## 6. The build, in order

1. session.go: vaultMark, markLocked, sameVaultLocked, elsewhereRefusalLocked (about 30
   lines). Test 26.
2. archives.go: the three fields, reserveOpenLocked, openReserved's two holds and the handle
   literal (about 15). Tests 23, 24 (its seam, relocated, exists; it needs S1 and S2 alone)
   and 27.
3. ops.go recordReceiptLocked (about 20), session.go applyOwedLocked (about 12),
   archives.go ListArchives (2). Tests 1 to 7.
4. ops.go Verify's end (about 12), the compaction's end and the compacted seam (about 12).
   Tests 8 to 11.
5. ops.go RotateKey's registry hold (about 10). Tests 12 to 14.
6. ops.go CreateArchive (about 14). Tests 15 to 18.
7. records.go DeleteArchive (about 12) and ForgetArchive (about 8). Tests 19 to 21.
8. ops.go Locate and locateFor, archives.go openPathFor, the locating seam (about 28).
   Tests 22, 25.
9. Each F test seen failing on HEAD (with only the seam fields added) before its step; go
   vet; the whole suite and each new test 50 times under the race detector; a mutation pass
   (each comparison removed or turned must fail a test); the outside audit (a backend
   change); APP.md, DESIGN.md, DECISIONS.md, this specification as
   docs/research/late-registry.md; one commit.

About 160 product lines in session.go, archives.go, ops.go, records.go; about 950 lines of
tests in one file; no frontend file.

## 7. What stays open, said plainly

- **Member 14** (CreateArchive registers in whatever vault is unlocked at its end): CLOSED
  (S9). Left: a removal that fails leaves an empty unopenable file, logged, the user told only
  that the creation failed; a crash between the file and its record (both today's).
- **Member 15** (DeleteArchive's forget and presence by archive ID after a switch): CLOSED
  (S10). The answer under another vault is today's inexact archive.delete_failed.
- **Member 16** (a stale session's LockNow locks whatever is current, session.go:723,
  keys.go:2302): LEFT, does not belong. No registry write; an extra lock is the safe
  direction (receipts owe); its premise is an invariant violation by the code's own comment.
- **Member 17** (a receipt by archive ID alone, "paid" when the record is absent): CLOSED for
  every receipt, for Verify and for the owed table. Its ROOT is LEFT as the record has it: an
  archive in the middle of an operation when another vault is published stays open and mounted
  under it; that vault's page still lists it (ListArchives' second loop archives.go:198-205,
  statusLocked session.go:671-674) and can read and edit it; edits go to that file, its
  receipt reads pending, and nothing it does reaches that vault's registry (owner question 1).
- **Members 18, 19, 20** (the card's reset warning, the tamper verdict, the stale-envelope
  warning on the vault then selected): LEFT, do not belong: display only. 20's own fault is
  that no site ever clears it (one setter, ops.go:2673); guarding the set would only make it
  vanish.
- **Member 21** (finish after a panic, ceremony.go:357-392): LEFT; its applyOwedLocked now
  pays only the selected vault's entries, so its registry half is closed by construction.
- **Member 22** (OpenPath's Locate): CLOSED (S12), and with it the gap behind it: the
  reservation now carries the vault, so the open that follows cannot install under another.
- **The audit, an operation finishing under another vault**: CLOSED as to "carry the
  originating vault identity to the final registry-write hold". "Retain rather than misapply"
  is met only so far: the result is never misapplied and never counted as paid; it is retained
  by the archive file and the handle's pending flag, NOT in memory for A. After A, B, A the
  registry catches up at the archive's next open or commit, without a compaction's hash.
- **The audit, high, a queued RotateKey**: CLOSED, both halves (the installed-handle check and
  the vault).
- **The audit, medium, Delete's quiet check and Forget's reader gap** (archives.go:1526-1535
  and :1501-1518 against CloseArchive :1296): LEFT, does not belong. It writes no registry and
  crosses no vault: an operation or preview that begins between the check and the close is
  cancelled or cut instead of answered archive.busy, on an archive the user is deleting or
  forgetting, and the act decides busy again in its own hold. Its correction splits the kill
  switch (a first-hold "mark closing" run in the deciding hold, the rest off the mutex), code
  the archive-close change rewrote days ago: a change of its own under that rule.
- **Found in passing, taken**: Forget's write (S11) and the page's Locate (S12); the empty
  commit a receipt or a verify made into a vault without the record.
- **Found in passing, left**: (a) a same-ID file put at P is the same vault (ruled): a
  restored older copy takes late receipts, a rotation's version, a creation. (b) Between the
  compaction's end hold and its reopen's first hold another vault can be published: the
  reopen then opens that vault's own record, unasked, with its own keys (two statements
  apart). (c) c.owed holds one entry per archive ID: a copy's own owed receipt replaces a
  kept one of A's (the file adopts). (d) samePath is textual: the same file under another
  spelling (a UNC path, a junction) is another place, so owed receipts wait and late writes
  refuse. (e) The presence pass (records.go:578) and the settings save (settings.go:429)
  compare the vault ID and not the path: display, and the vault's own lock times in its own
  copy. (f) A rotation cancelled by the kill switch after it won the turn, or on a handle an
  operation ahead left needs_reopen, still writes a version its own vault holds and no file
  uses (harmless, as before). (g) An owed receipt whose record is absent or whose kid moved at
  its own vault's unlock is still dropped, as APP.md says. (h) RenameArchive's second hold
  renames a leftover handle of another vault (display).

## 8. What was not chosen, and why

- The session, the generation, rev or the vault handle as the identity: each moves at a lock
  or with our own commits, and what must survive a lock and an unlock would be dropped
  (ruled 2026-12-10).
- One-gate's `For` writers and the sentinel `errElsewhere`: a shared *Error compared by
  pointer in a type whose Is matches by code, handed on by classify to operation results.
  The ruling's own shape, an identity checked at each site, needs no new writer.
- "Elsewhere only while Unlocked": it lets A's receipts into c.owed and Delete's presence
  into B's maps while B is locked. The state-independent comparison keeps c.owed the selected
  vault's alone.
- vault.needs_unlock for every refusal: false while another vault is unlocked. Kept only in
  the open chain, where it is member 2's answer and the page asks once more.
- Each-site's handle changes (unmounted at the publication, refused to the other vault's
  page, closed at its operation's end): incomplete as designed (status and the list still
  name the handle), eight more sites in code four audits read, about ten letgo tests that
  call otherVaultLocked directly, and an amendment of a sentence recorded yesterday. Not
  needed for the registry (owner question 1).
- Keeping A's refused receipts in memory for A (c.owed keyed by vault, or on the handle): the
  table is emptied at another vault's publication by a pinned ruling
  (selectionraces_more_test.go:356), and A's own return closes its clean handles; the file's
  adoption already is the backstop.
- A compaction ending under another vault answering success (one-gate): it changes today's
  answer for no gain.
- Telling a same-ID file at the same path from the vault; closing the reopen's two-statement
  window; a needs_reopen check in the rotation; guarding the stale-envelope warning; a code of
  its own (owner question 2); Delete's and Forget's two holds (section 7).

## 9. Findings against the map and the designs, and how each is resolved

The map:
1. Forget's write is called "not a late write" (1.10, 1.12). It follows closeForRecord's
   wait off the mutex after a first hold, and lands by archive ID in whatever vault is
   current. Resolved: S11.
2. The page's Locate is listed as a single-hold write (1.12). An os.Stat precedes its write
   and nothing of the vault is read first. Resolved: S12.
3. In X a receipt and a verify are said to write nothing. Their fn returns nil, not
   errNoChange, so an unchanged registry is committed into B's file (session.go:804-810).
   Resolved: identity first; an absent record returns errNoChange.
4. Not said: a handle left under B is named by ListArchives' second loop and by
   statusLocked whether or not B has the record. It decides against each-site's 4.9.
5. "c.vault.path is written only at an open's publication" (both designs repeat it): install's
   failed reopen also sets it (vaultfile.go:369, through dropFactsLocked :475), with lostID
   the vault before. Harmless (None writes nothing, the next open decides from the bytes).
6. The acts the guard does not hold are given as CreateArchive and DeleteArchive; an open
   between reservation and install, Forget after its close and Locate are three more.
7. Lines one to three off in places (session.go:320 for 318; archives.go:900, :914 for 899,
   917; ops.go:1878, :1984; records.go:427-431, :437). This note uses HEAD's.

One-gate:
8. errElsewhere (above, section 8). Resolved: no sentinel.
9. Marks compared with == (the owed batch, ListArchives, the delete after a written receipt)
   while the gate uses samePath: after the same file is selected under another spelling an
   entry is never paid, or a stale one survives a newer receipt and is paid over it at a
   later unlock. Resolved: sameVaultLocked everywhere.
10. Its test 3 cannot hold as written: with B swapped in and not yet published, the entry
    owed to A is emptied by B's own publication (session.go:1416-1418), so "the entry still in
    c.owed" fails, and HEAD passes the other half. Interleaving 1 says the same wrong thing.
    Resolved: test 3 here publishes B, locks it, and only then lets the receipt come due.
11. "Unlock the vault first." for a creation, a verify and a rotation under an unlocked
    vault. Resolved: archive.not_found there.
12. The unlocked-only gate (section 8). 13. Forget and Locate ungated. 14. A four-valued
    receipt outcome and an optional needs_reopen check: not needed.

Each-site:
15. 4.9 is incomplete and out of the brief (section 8). Its test 4 falls with it.
16. Member 22 left, and the reservation carries no vault: after OpenPath's move landed in A,
    openReserved's first hold takes record, keys and path of the copy then selected and
    installs under it, past its own new path check. Resolved: S1, S2.
17. An absent record still "paid" in the handle's own vault, and Verify still success with
    nothing recorded. Resolved: S3, S6.
18. archive.not_found also while the other vault is locked. Resolved: the state's own refusal.
19. Owed entries carry the path alone, correct only through two invariants. Resolved: the
    whole mark, one comparison.
20. Forget and Locate ungated; "Locate ends as a fresh OpenPath would" is true of the outcome
    only because the page asks again.

Both: tests that need a backup exported before the archive existed can use the vault file's
earlier bytes instead (UNVERIFIED either way).
