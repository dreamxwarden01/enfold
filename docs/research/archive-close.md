# An archive's close off Core.mu: the specification

**Ruled by the owner on 2026-12-10:** "do that archive-close change", after the record of the
selection's races named an archive's `Close` under `Core.mu` as work that is not bounded while
a preview's read stalls (`docs/DECISIONS.md`, 2026-12-10, ruling R4). This file is the
specification that change is built from: a map of the sites, two independent designs and a
judge, all read-only. Its one question for the owner, Part 2 (section 3.7: the committed view
taken before the mutex at six commit ends), is built with it on the judge's recommendation,
because without it the mutex rule would still not be true. The notes it cites by name
(`map.md`, `design-bodies-first.md`, `design-detach.md`) were the study's scratch files and are
not in the repository.

Written by the judge of this workflow from map.md, design-bodies-first.md and design-detach.md,
each checked against the code at cb48d0c by reading. Nothing was built, run or changed. Every
line number is cb48d0c's and was re-read for this file; where the map or a design cites another
number, section 9 says so. UNVERIFIED marks what reading could not settle.

Names used below, so that a builder does not have to choose them: `Core.going`, `detachLocked`,
`letGo`, `closeOrDetachLocked`, `awaitGoing`, `openArchive.left`, `Archive.StopReads`,
`archive.SetReadHook`, `committedView`, `takeView`, `setView`. Nothing is named retire or
retired: those words are the keystore's retirement (FORMAT R41) and `Core.retired` (core.go:138).

## 1. The verdict

Bodies-first, made smaller, with three grafts from detach. Core.mu keeps closing an archive
itself only where no reader is counted, which is today's code and today's behaviour in every
case no test stalls. A handle something still reads is cut with one atomic store
(`Archive.StopReads`), detached into `Core.going` and closed by a goroutine that owns its opMu;
only the two callers that cannot wait do this (another vault's publication, the exit). The two
callers that can wait (the kill switch, a compaction's end) get one line each: `oa.a.Close()`
with opMu held and the mutex free, before the hold they already have. From detach: the exit
locks first and waits after, the test hook is atomic, the opener's wait sits before the
reservation. Detach alone is not buildable: it never cuts the other bodies. A second part takes
the committed view off the mutex at every commit's end; without it the rule is not true.

## 2. The sites

### 2.1 Core.mu held while an archive's handle is closed

`closeArchiveLocked` (internal/app/archives.go:1267-1274) is the one body: token cleared,
unmounted, deleted from `c.archives`, `oa.a.Close()` (1271), state closed, `close(oa.gone)`.
`Archive.Close` (internal/archive/archive.go:870-878) takes a.mu and runs `teardown` (896-932),
which kills every Reader (901-903); `Reader.kill` (internal/archive/reader.go:186-190) takes
r.mu, which `Read` (115) and `Seek` (132) hold for their whole call. Then `a.f.Close()` (923),
which on Windows waits for every ReadAt in flight on the descriptor (Go 1.26.0
internal/poll/fd_windows.go:521-536, read). It has exactly five callers (grep, non-test):

| # | Site | Holds | Waits for today, worst case | Reach |
|---|------|-------|------------------------------|-------|
| C1 | `dropIfUnheldLocked` archives.go:1054-1070 (close 1068) | Core.mu, opMu by TryLock | Nothing of another goroutine: it fires only with `oa.readers == 0` (1058). Bounded by the file's own unlock and CloseHandle. | LeaveArchive 1014, settleArchive 1078, releaseReader 1113, releaseClaim 1190, finishOp ops.go:240 |
| C2 | `CloseArchive`, the kill switch, archives.go:1211-1261 (close 1254) | first hold 1219-1243 (no archive call); `DropReaders` 1245 with Core.mu free; `opMu.Lock` 1249; then Core.mu + opMu 1250-1256 | A straggler: a request counted (preview.go:134, archives.go:2073) before 1239 whose `OpenReader` ran after 1245 returned. Its Read or Seek in flight is waited for under Core.mu at 1254. | Force close, Close all (1278), Forget (closeForRecord 1351), Delete (closeQuietForRecord 1376) |
| C3 | end of a compaction, internal/app/ops.go:1933-1954 (close 1939) | Core.mu + opMu (Lock 1866) | After a FAILED `Compact` (for one, `ErrBusy` "readers are open", internal/archive/rotate.go:127-129) the Close at 1939 is a real teardown and waits for an Extract's read: Extract takes no opMu (ops.go:1419-1431, 1560-1576) and `findArchive` admits a quiesced handle (archives.go:145-150). After a successful Compact the handle is already closed (rotate.go, `a.closed = true` before the rename) and the Close is a no-op. | Compact |
| C4 | the exit, internal/app/shutdown.go:60-70 (close 66) | opMu by TryLock (61), Core.mu (64) | Any Reader in flight, with no bound and no `DropReaders` before it. `LockNow` (71) is behind it; the 3 s budget is not kept. | tray Quit, OS shutdown, `Core.Close` (core.go:275). `ResolveForShutdown` runs three times on a tray Quit (main_windows.go endQuit, onShutdown, then `Core.Close`), twice at an OS shutdown. |
| C5 | `closeCleanArchivesLocked` internal/app/session.go:401-409 (close 406), from `otherVaultLocked` 385-389 | Core.mu of the publishing hold, opMu by TryLock (403) | Any Reader in flight: a preview body, a PreviewText, an Extract's file. It looks at state and opMu only, never at `oa.readers`. The audit's finding. | session.go:330 (an open of another vault's file; gated opens with archives open are refused at 321-327, so the ungated ones: vaultfile.go:363, vaultfile.go:968) and session.go:1413 (an unlock: ceremony.go:1419, keys.go:2971, vaultfile.go:974) |

### 2.2 Core.mu held while the archive's own mutex is taken for something else

Not closes, but each is a hold of Core.mu that takes a.mu, and a.mu can be held across disk work
by a goroutine that holds neither Core.mu nor opMu.

| # | Site | Call under Core.mu |
|---|------|--------------------|
| V1 | `opTx.publish` archives.go:1554-1576 | `oa.refreshSnapshot()` at 1567 and 1571 (`Files`, `Dirs`, `Stat`: archives.go:973-983) |
| V2 | `opTx.abort` archives.go:1591-1593 | `refreshSnapshot` at 1592 |
| V3 | `reclaimCommitted` ops.go:2513-2519 | `refreshSnapshot` at 2514 |
| V4 | `reclaimFailed` ops.go:2532-2540 | `refreshSnapshot` at 2538 |
| V5 | RotateKey's end ops.go:2662-2667 | `refreshSnapshot` at 2665 |
| V6 | Verify ops.go:1754-1768 | `oa.a.Seq()` 1755, `oa.a.Stat()` 1756 |
| V7 | `openReserved`'s install archives.go:875-942 | `a.Stale`, `a.FreeMapRebuilt`, `a.EnvelopeStale`, `a.Seq`, `a.Stat` (906-927) on the handle installed at 903 in this same hold: nobody else has it. Bounded. Unchanged. |

V1-V6 hold opMu, so the a.mu holders that also hold opMu (Commit, Hash, Compact, MoveExtents,
Publish, RotateKey, RepairEnvelope) cannot be on the other side. Who can:

- `Archive.DropReaders` (archive.go:886-892), called by the kill switch at archives.go:1245 with
  no core lock: it holds a.mu while it waits for each Reader's r.mu. A commit that cannot be
  cancelled finishes, takes Core.mu, and waits at V1 for a.mu while DropReaders waits for a
  stalled read. Reachable; the window is narrow (DropReaders must take a.mu between the
  commit's own a.mu and V1's).
- `OpenReader` of a compressed file (reader.go:54-100): `cr.Reset` at reader.go:86 reads the
  frame header through `r.frame.start(r.src)` (internal/compress/reader.go:110), one sealed
  chunk from the file, under a.mu. A preview opening on a stalled share while any commit
  publishes holds V1-V6, and Core.mu with them.
- `Reader.Close` (reader.go:205-231) and `PlanReclaim` (reclaim.go:164) take a.mu in memory only.

### 2.3 Who waits on oa.gone, and who closes it

Created at archives.go:869, closed only at 1273. Four waiters, each only on a handle it found
in `c.archives` in state `closing` (set only at 1241): openPathFor 481-494, openArchiveFor
756-764, acquireForOperation 1159-1166, a second CloseArchive 1231-1238. No test waits on it.

### 2.4 How a reader is counted (what the rule stands on)

Three sources of a Reader in the core, and no other (grep `OpenReader(`, `extractFile(`,
`readers++`): the preview handler (count preview.go:134, release deferred 138, `OpenReader` 139,
`rd.Close` deferred 144, so the Reader is closed before the count is released);
`PreviewText` (count archives.go:2073, release deferred 2075, `OpenReader` 2076, `r.Close`
deferred 2080); an Extract or drag out's file (count ops.go:1560-1562, `extractFile` 1565/1572
whose `a.Extract` opens and closes the Reader, uncount 1574-1576). So **`oa.readers == 0` under
Core.mu means no Reader of that handle exists and none can be made without Core.mu.**
`PreviewText` counts in a second hold that does not look again at whether the handle is still
installed (2064-2074): it can count on a handle that was closed or detached since
`findArchive`. The map does not say so; section 3 depends on it.

## 3. The design

### 3.1 The rule

1. Core.mu calls `Archive.Close` in one place, `closeArchiveLocked`, and only when its caller
   holds opMu and either no reader is counted (`oa.readers == 0`) or the handle is closed
   already. Then the Close waits for no other goroutine: with no Reader there is no r.mu to
   wait for and no ReadAt in flight; the a.mu holders that do disk work all need opMu or a
   counted Reader; what is left is the file's own unlock and CloseHandle, which R4 names.
2. A caller that can wait (the kill switch, a compaction's end) closes the handle itself with
   opMu held and Core.mu free, then takes the hold it always took. A caller that cannot wait
   (another vault's publication, the exit) cuts and detaches a handle something still reads in
   its hold, and a goroutine that owns the handle's opMu closes it after.
3. A handle is cut before anything waits: `Archive.StopReads` is one atomic store, after which
   every Reader's next Read or Seek and every OpenReader of that handle answer `ErrClosed`.
4. Part 2: no hold of Core.mu takes a.mu of an installed handle except rule 1's Close and the
   opener's own fresh handle (V7). The committed view is taken before the mutex.

Lock orders after the change: `settingsMu` then `mu` (unchanged); opMu then `mu`; opMu then
a.mu then r.mu; `mu` then a.mu only in `closeArchiveLocked` and V7; `mu` never waits for opMu
(TryLock only); nothing holding a.mu takes `mu`.

### 3.2 State

| Thing | Where | Guard | Meaning |
|---|---|---|---|
| `Core.going map[[16]byte]*openArchive` (new) | core.go beside `archives` (126); made in `New` (193), never lazily | Core.mu | Handles cut and detached while something read them, not yet closed: out of `archives`, their file and path claim still held. At most one per archive id (an opener waits for it before it reserves). Added by `detachLocked`, removed by `letGo` only if the entry is that handle. |
| `openArchive.left bool` (new) | archives.go, beside `gone` | Core.mu | The exit's wait gave up on this handle; no later `ResolveForShutdown` waits for it again. |
| `openArchive.gone` (existing, 58) | | closed once, under Core.mu | Closed when the handle is really closed: by `closeArchiveLocked` for an installed handle, by `letGo` for a detached one. The two never meet: `closeArchiveLocked` is reached only for a handle in `c.archives` (C1 checks at 1055, C2 at 1251, C4 at 65, C5 ranges the map, C3 holds opMu in a state every other closer refuses), and a detached handle is never installed again. |
| `openArchive.state` (42) | | Core.mu | A detached handle is `closing` until `letGo` sets `closed`. The comment at 42 lists three values; make it list all five. |
| opMu passed on (new use) | | | `closeOrDetachLocked` returning true means opMu now belongs to `letGo`, which unlocks it after `gone`. Go allows the Unlock from another goroutine. |
| `Archive.readsStopped atomic.Bool` (new) | internal/archive/archive.go, Archive struct; import `sync/atomic` | atomic | Set by `StopReads`. Read by `OpenReader` and `Reader.usable` only. NOT read by `a.usable()` (archive.go:556): Commit, Abort, Files, Stat, Close, Reader.Close are untouched. |
| `readHook atomic.Pointer[func(file [16]byte, seek bool)]` (new, tests) | internal/archive/reader.go | atomic | Nil in every build but a test's. |

### 3.3 internal/archive

```go
// StopReads is the half of a close that cannot wait at all: from now on every
// Reader's next Read or Seek, and every OpenReader, fail with ErrClosed. It
// takes no lock and waits for nothing; a call in flight finishes its own
// work. Commit, Abort and the handle's other calls are untouched, and Close
// is still what ends the Readers, zeroes the keys and lets the file go.
func (a *Archive) StopReads() { a.readsStopped.Store(true) }
```

- `OpenReader` (reader.go:54): after `a.usable()` at 57, `if a.readsStopped.Load() { return nil, ErrClosed }`.
  It stays under a.mu, before the DEK is unwrapped and before any read of the file.
- `Reader.usable` (reader.go:108): `if r.closed || r.dead.Load() || r.a.readsStopped.Load()`.
  `Extract` and `ExtractTo` go through both.
- The hook, in `Read` after `usable()` (118-120) and in `Seek` after `usable()` (135-137), r.mu held:
  `if h := readHook.Load(); h != nil { (*h)(r.info.ID, false) }` (`true` in Seek).

```go
// SetReadHook installs f for a test, in this package or another: it is called
// by Read and Seek once the call is admitted, with the Reader's mutex held,
// which is where a read stalled on a dead share stands. It returns a function
// that puts the previous hook back. Never called outside tests.
func SetReadHook(f func(file [16]byte, seek bool)) (restore func()) {
	var p *func(file [16]byte, seek bool)
	if f != nil {
		p = &f
	}
	prev := readHook.Swap(p)
	return func() { readHook.Store(prev) }
}
```

`DropReaders`, `Close`, `teardown`, `kill` and `Reader.Close` are NOT changed. Update the doc
of `DropReaders` (archive.go:880-885) and of `Reader` (reader.go:19-36) to name `StopReads`.

### 3.4 internal/app: the two new functions (archives.go, beside closeArchiveLocked)

```go
// closeOrDetachLocked is the close of a caller that cannot wait: the hold that
// publishes another vault, and the exit. A handle nothing reads is closed here,
// as it always was. One something still reads is cut -- every body's next
// read and every new reader refused -- taken out of the archives and handed,
// with its opMu, to letGo, which closes it with the state mutex free. Caller
// holds the state mutex and opMu and has found the handle in c.archives; true
// means opMu is letGo's from here on and the caller must not unlock it.
func (c *Core) closeOrDetachLocked(oa *openArchive) (handed bool) {
	if oa.readers == 0 {
		c.closeArchiveLocked(oa)
		return false
	}
	oa.a.StopReads()
	oa.token = ""
	oa.mounted = false
	delete(c.archives, oa.id)
	oa.state = "closing"
	c.going[oa.id] = oa
	go c.letGo(oa)
	return true
}

// letGo closes a detached handle on a goroutine of its own. The Close waits
// for the read in flight, with no lock of the core but the handle's own turn,
// which it was handed locked: an operation that took the handle before it was
// detached and waits for its turn gets it only once the handle is closed, and
// begins nothing. Nothing is emitted: the page stopped being told of this
// archive when it was detached.
func (c *Core) letGo(oa *openArchive) {
	oa.a.Close()
	c.mu.Lock()
	if c.going[oa.id] == oa {
		delete(c.going, oa.id)
	}
	oa.state = "closed"
	close(oa.gone)
	c.mu.Unlock()
	oa.opMu.Unlock()
}
```

The entry leaves `c.going` in the same hold that closes `gone`, so a waiter that wakes and asks
again never finds an entry whose `gone` is closed. `closeArchiveLocked` (1267-1274) keeps its
code; its comment gains the precondition of rule 1.

### 3.5 Every site as it will be

**C1 `dropIfUnheldLocked`**: unchanged. Its first test (1055) already answers false for a
detached handle, so `releaseReader` of a body that read one only uncounts, and its
`reclaimIfWorth` is refused by `plannableLocked` (ops.go:2116).

**C5 `closeCleanArchivesLocked`** (session.go:401-409):

```go
for _, oa := range c.archives { // deleting while ranging is defined
	if oa.state == "compacting" || !oa.opMu.TryLock() {
		continue // an operation holds it: left open, as before (member 17, not widened)
	}
	if !c.closeOrDetachLocked(oa) {
		oa.opMu.Unlock()
	}
}
```

Order inside the publishing hold: Core.mu (the caller's), TryLock opMu, then either
`closeArchiveLocked` (a.mu, bounded) and Unlock opMu, or StopReads, the map edits, `go letGo`,
opMu left locked. No wait. `letGo` blocks on Core.mu only after its Close, so it cannot hold the
publication up.

**C4 the exit** (shutdown.go:60-71):

```go
for _, oa := range list {
	if !oa.opMu.TryLock() {
		continue // an operation did not end in time: its handle is its own
	}
	c.mu.Lock()
	handed := false
	if c.archives[oa.id] == oa {
		handed = c.closeOrDetachLocked(oa)
	}
	c.mu.Unlock()
	if !handed {
		oa.opMu.Unlock()
	}
}
c.LockNow(ReasonExit)
c.awaitGoing(deadline)
```

`LockNow` before the wait: the vault's keys never wait for an archive's reader, and the
lock's own goroutine closes the vault file while the wait runs, so `Core.Close`'s `awaitLocks`
finds it done even when the wait used the whole budget.

```go
// awaitGoing waits for the handles still being let go -- those this end
// detached and any an earlier publication did -- for what is left of the end's
// budget and never past it. One whose reader has not returned by then is left
// to the end of the process, said once in the log without a name, and is not
// waited for again: ResolveForShutdown runs up to three times at one exit.
func (c *Core) awaitGoing(deadline time.Time) {
	c.mu.Lock()
	var waits []*openArchive
	for _, oa := range c.going {
		if !oa.left {
			waits = append(waits, oa)
		}
	}
	c.mu.Unlock()
	if len(waits) == 0 {
		return
	}
	t := time.NewTimer(max(deadline.Sub(c.now()), 0))
	defer t.Stop()
	for i, oa := range waits {
		select {
		case <-oa.gone:
		case <-t.C:
			c.mu.Lock()
			for _, w := range waits[i:] {
				w.left = true
			}
			c.mu.Unlock()
			c.log("shutdown: %d archive handle(s) were still being read at the end of the budget: left to the end of the process", len(waits)-i)
			return
		}
	}
}
```

The timer is real time and the deadline is the injected clock's, as `awaitLocks` does
(shutdown.go:96-121).

**C2 `CloseArchive`** (archives.go:1211-1261). Two additions, nothing removed:

```go
	oa.token = ""
	oa.mounted = false
	oa.state = "closing"
	c.cancelOpsLocked(aid)
	oa.a.StopReads() // NEW, after the cancel: an extract's failed read then finds its context cancelled, as it does today
	c.mu.Unlock()
	oa.a.DropReaders()
	oa.opMu.Lock()
	oa.a.Close() // NEW: the handle's turn held, the state mutex free. Idempotent: a no-op when another closer got there first.
	c.mu.Lock()
	if c.archives[aid] == oa {
		c.closeArchiveLocked(oa) // the bookkeeping, and gone; the handle is closed already
	}
	c.mu.Unlock()
	oa.opMu.Unlock()
```

Why the unconditional Close is right: every closer of an installed handle needs its opMu (C1,
C4, C5 by TryLock, C3 holds it), so with opMu held the handle is either still installed, and
this is its close, or it was closed by someone who released opMu only after closing it
(`letGo` unlocks after `gone`; C1 closes in its hold). Between the Close and the hold the handle
is installed, `closing`, with its archive closed: every observer already treats `closing` as
off limits (openers and a second Close wait on `gone`, `findArchive` answers not_open since it
is unmounted, the preview has no token, `dropIfUnheldLocked` fails its TryLock,
`busyForRecordLocked` answers busy). `CloseArchive` still returns only after `gone`.

**C3 the end of a compaction** (ops.go:1929-1939). One statement:

```go
	hash, newSize, err := oa.a.Compact(ctx, ...)
	// NEW. The handle is closed here, with its turn held and the state mutex
	// free: after a compaction that failed this is the real close, and it may
	// wait for an extract's read; after one that succeeded it is a no-op.
	oa.a.Close()
	c.mu.Lock()
	mounted := oa.mounted
	c.closeArchiveLocked(oa) // unchanged; now only the bookkeeping
```

State `compacting` with opMu held keeps every other closer out (C1 1058, C2 1225, C5 403, C4's
TryLock), and "installed, compacting, archive already closed" is what a successful Compact
leaves at this line today. The receipt, the reopen at ops.go:1965 and `defer oa.opMu.Unlock()`
(1867) are untouched; the reopen still finds the path claim released (registry.go:48-66,
teardown releases it last, archive.go:925-930).

**Openers meeting a handle in `c.going`.** In `openArchiveFor`, immediately before
`res := c.reserveOpenLocked(aid, rec.LastPath)` (archives.go:803), so that not_found, forgotten,
busy-by-delete and needs-unlock answer without waiting:

```go
	if g := c.going[aid]; g != nil {
		// A handle of this archive is still being let go: its file and its path
		// claim are held until it is. Waited for, as one the kill switch has,
		// and then the whole question is asked again.
		gone := g.gone
		c.mu.Unlock()
		<-gone
		return c.openArchiveFor(id, mounted)
	}
```

In `openPathFor`, immediately before `res := c.reserveOpenLocked(aid, path)` (archives.go:542),
so before the reservation and before `Locate` moves last_path:

```go
		if g := c.going[aid]; g != nil {
			gone := g.gone
			c.mu.Unlock()
			<-gone
			if c.seams.redeciding != nil {
				c.seams.redeciding()
			}
			continue
		}
```

`acquireForOperation` (1146-1157) needs nothing: with no entry in `c.archives` it calls
`openArchiveFor`. The compaction's reopen never meets a going handle (C3 closes in line).

**Delete and Forget.** `busyForRecordLocked` (internal/app/records.go:182):
`if c.archives[aid] != nil || c.going[aid] != nil { return coded(CodeArchiveBusy) }`.
`closeForRecord` and `closeQuietForRecord` find no entry in `c.archives` and return, as today
for a closed archive.

**Everything that reads `c.archives` as "is an archive open"** (session.go:321, 547,
keys.go:2939, merge.go:441, vaultfile.go:545, `statusLocked` session.go:667-670, ListArchives
archives.go:203): unchanged. A detached handle is not open: nothing can commit through it.

### 3.6 Why the cut and the hand-over are both load-bearing

- Without `StopReads`: `teardown` kills Readers one at a time under a.mu and waits on each
  (archive.go:901-903), so while it waits for the stalled one, every Reader it has not reached
  keeps serving the previous vault's plaintext after the other vault is published; and a
  request counted before the hold (preview.go:134) or on a stale handle (archives.go:2073)
  can still `OpenReader` until the closer's goroutine has set `a.closed`. With it, in the same
  hold that detaches, neither is possible.
- Without the hand-over of opMu: CreateFolder (archives.go:1791), DeleteRecords (1851),
  RenameRecord (1894), MoveRecords (1966), an add (ops.go:811), a replace (1246), Verify
  (1732), RotateKey (2597) take the handle before the publication, wait on `opMu.Lock`, and do
  not look at `c.archives` again. Given opMu while the old handle is still open they would
  Begin, commit and record a receipt under the other vault. Handed over, they get it after the
  Close and `Begin` answers `ErrClosed` (internal/archive/tx.go:39-42).

### 3.7 Part 2: the committed view taken before the mutex

```go
// committedView is the committed state as the archive has it: both record
// tables and the three figures. It is taken from the archive with the
// handle's turn held (or by the opener, before anyone else has the handle)
// and the state mutex free, and installed under the state mutex.
type committedView struct {
	files []archive.FileInfo
	dirs  []archive.DirInfo
	size  uint64
	count int
	free  uint64
}

func takeView(a *archive.Archive) committedView // Files, Dirs, Stat
func (oa *openArchive) setView(v committedView)  // the body of refreshSnapshot from "oa.snap =" on, with no archive call
func (oa *openArchive) refreshSnapshot() { oa.setView(takeView(oa.a)) } // kept for openReserved (871), the opener, no lock
```

| Site | As it will be |
|---|---|
| V1 publish (archives.go:1549-1576) | after `Commit` and `stood()`: `var v committedView; if !errors.Is(err, archive.ErrIndeterminate) { v = takeView(oa.a) }`; then `c.mu.Lock()`; `oa.setView(v)` where 1567 and 1571 are. The indeterminate branch installs nothing, as today. |
| V2 abort (1588-1594) | `t.tx.Abort(); v := takeView(t.oa.a); c.mu.Lock(); t.oa.setView(v); c.mu.Unlock()` |
| V3 reclaimCommitted (ops.go:2512) | `v := takeView(oa.a)` before `c.mu.Lock()`, `oa.setView(v)` at 2514 |
| V4 reclaimFailed (2530) | take before the lock unless indeterminate; `setView` in the else branch at 2538 |
| V5 RotateKey's end (2662) | `v := takeView(oa.a)` before `c.mu.Lock()`, `oa.setView(v)` at 2665 |
| V6 Verify (1754-1756) | the two lines `seq := oa.a.Seq()` and `size, _, _ := oa.a.Stat()` move above `c.mu.Lock()` |

The figures are the same: opMu is held at every site, so no commit lands between the taking
and the installing; a Reader opening or closing in between changes `a.pool` and `a.held`, never
`a.free` or the index that `Files`, `Dirs` and `Stat` read (reader.go:93-98, 220-229;
archive.go:678-712). A reader of `oa.snap` in between sees the previous view, as it does today
between `Commit` returning and `c.mu.Lock()`. This is what archives.go:59-61 already says the
cache is for ("so that nothing under the state mutex takes the archive's own mutex").

## 4. What the page sees

No bound type, event, code or field changes, and no page change. Existing answers are given
at moments that did not exist before, all of them only while a read is in flight on a handle
that is being let go:

- Another vault published (an unlock, an open): the same events in the same order; the
  archive leaves `VaultStatus.Opened` at the publication, as it does today when the hold ends;
  a body in flight is cut at its next chunk; a `PreviewText` in flight answers
  `archive.not_open` (errors.go:443) or pends until the stalled read returns (section 7).
  Every other call answers at once; today they all hang.
- An `Archives.Open` or `OpenPath` of that archive under the new vault pends until the handle
  is let go, as an Open pends today behind a handle the kill switch is closing.
- `Archives.Delete` and `Forget` of it answer `archive.busy`, the code APP.md section 13 gives
  for a live preview reader.
- The exit ends within its budget.

Sentences of the documents:

- docs/DESIGN.md:777-780 changes. It reads "...and an archive's `Close` -- which waits for one
  read or seek of a preview in flight to end, and so is bounded only while that read is; taking
  it off the mutex is a change of its own." It becomes: "...and an archive's `Close` where
  nothing reads the archive: no reader is counted, so the close waits for nobody's read. A
  handle something still reads is cut and detached under the mutex and closed after it, by the
  caller when it can wait and by a goroutine of its own when it cannot (`DECISIONS.md`, the
  entry after the selection's races)." With Part 2 add: "The view a commit ends with is taken
  from the archive before the mutex, so no hold of it takes an archive's own mutex but that
  close and the opener's."
- docs/APP.md:2188 ("the archives are closed, then the lock -- bounded to ~3 s in all") becomes:
  "the archives are closed -- one a preview or an extraction is still reading is cut and
  detached instead, and its handle closed when that read returns, or left to the end of the
  process when the budget runs out first -- then the lock -- bounded to ~3 s in all."
- docs/APP.md:671-673 ("...so the state mutex stays short and a lock trigger is never held up
  by I/O") is unchanged and becomes true without exception with Part 2.
- docs/APP.md:2125 ("closing the archive drops the token and `Archive.Close` fails every
  in-flight body") and 764-766 (the kill switch) stay as written and stay true.
- docs/DECISIONS.md: a new entry after 7443's, in the house's amending style: "**That sentence
  is amended:**" for the R4 bullet at 7464-7476. It states rule 1 to 3, the four sites, what
  stays open (section 7), and, with Part 2, that R4 holds with no caveat for an archive.

## 5. The tests

Seam for all of them: `archive.SetReadHook` (3.3). App helper, in a new file
internal/app/letgo_test.go:

```go
// holdOneRead holds the first Read or Seek that enters after it is set, under
// that Reader's mutex, until release is called; entered is closed when the
// call is held. Cleanup releases and restores, and runs before the harness's
// Close (fakes_test.go:1089) because it is registered after it.
func holdOneRead(t *testing.T) (entered <-chan struct{}, release func())

// answers fails the test unless f returns within a second.
func answers(t *testing.T, what string, f func())
```

"Live" below means: `answers(t, "Status", func() { h.c.Status() })`, and last in the test
`answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })`. No test asserts on `os.Rename`
or any share mode; "still held" is `c.going[aid] == oa` and `gone` not closed.

internal/archive (kill_test.go):

| Test | Assertion | On cb48d0c |
|---|---|---|
| A1 `TestStopReadsEndsEveryReadAndNothingElse` | Two Readers open; StopReads; each one's Read and Seek answer ErrClosed; OpenReader answers ErrClosed; Begin, AddDir, Commit, Files and Stat still work; each Reader's Close releases its extent (`len(a.held) == 0`); Close works. | does not compile (new call) |
| A2 `TestStopReadsNeverWaitsForAReadInFlight` | Reader 1 held in Read by the hook. StopReads returns; Reader 2's Read answers ErrClosed while 1 is held; `Close` started on a goroutine has not returned after 100 ms; release; the held Read returns its bytes with no error; its next Read is ErrClosed; Close returns. | does not compile |

internal/app (letgo_test.go):

| Test | Setup and assertion | On cb48d0c |
|---|---|---|
| T1 `TestAnUnlockOfAnotherVaultNeverWaitsForAReadInFlight` | The setup of `TestAnUnlockOfAnotherVaultAtThePathResets` (selectionraces_test.go:934) plus one file added before the lock. After the lock: a second Reader opened white-box on the handle and kept; a `PreviewText` on a goroutine, held in Read. B's bytes at the path, B's unlock. While held: the ceremony reaches StepDone and StateUnlocked; `len(c.archives) == 0`; `c.going[aid]` is A's handle and its `gone` is open; the kept Reader's Read answers `archive.ErrClosed` at once; a second `otherVaultLocked` under the mutex returns and changes nothing; live. Release: `gone` closes within a second, `c.going` is empty, the `PreviewText` call has returned. | FAILS: the unlock's hold never ends (session.go:406), StepDone is never reached |
| T2 `TestAnOpenWaitsForAHandleBeingLetGoAndADeleteIsBusy` | One vault, archive open with a file, `PreviewText` held. White-box: `c.mu.Lock(); c.otherVaultLocked(); c.mu.Unlock()` inside `answers`. Then `OpenArchive(id)` on a goroutine has not returned after 200 ms; `DeleteArchive(id, true)` answers archive.busy; `Status` answers. Release: the Open returns nil with a handle that is not the old one; the old `gone` is closed. | FAILS: the white-box call never returns |
| T3 `TestTheExitKeepsItsBudgetWithAReadInFlight` | `PreviewText` held. `ResolveForShutdown(300 * time.Millisecond)` returns within 2 s; the state is Locked; the handle is in `c.going` with `left` true; a second `ResolveForShutdown(300 * time.Millisecond)` returns within 150 ms. Release; the test waits for `gone`; no panic; nothing is emitted after it. | FAILS: never returns (shutdown.go:66) |
| T4 `TestTheExitWaitsForAHandleWhoseReaderEnds` | `holdReader` (lifetime_test.go:21, a count with no Reader). `ResolveForShutdown(3 * time.Second)` returns promptly and the handle's `gone` is closed when it does; `c.going` is empty. Pins that `Close` still means the file is shut. | passes in substance (closed in the hold); the new path is what it pins |
| T5 `TestAForceCloseCutsEveryBodyBehindAStalledOne` | Eight Readers opened white-box and kept; a `PreviewText` held. `CloseArchive` on a goroutine; once `oa.state == "closing"`: every kept Reader's Read answers ErrClosed while the read is held; live; CloseArchive has not returned. Release: it returns nil and the archive is not open. | the mutex part passes (the kill switch already waits off the mutex); the cut FAILS about 8 runs in 9 (the Readers after the stalled one in map order are still live) |
| T6 `TestACompactionThatFailsUnderAReadLeavesTheMutexFree` | Archive open with a file. A Reader opened white-box, NOT counted, held in Read on a goroutine: the extract's file whose read began after the drain. `Compact(id)`: the drain passes, `Compact` answers ErrBusy (rotate.go:127). While held: the operation has not finished; live. Release: the operation ends with an error, the archive is closed, `gone` is closed. | FAILS: Status hangs (ops.go:1939 under the mutex) |
| T10 `TestACommitsEndNeverHoldsTheMutexForTheArchive` (Part 2) | `PreviewText` held. White-box: take opMu, `beginOp`, `AddDir`, set `t.stood` to park, `go t.commit(ctx)`; when parked, `go oa.a.DropReaders()` and probe until a.mu is held (a goroutine calling `oa.a.Seq()` that has not returned after 100 ms); let `stood` go. While held: live; the commit has not returned. Release: the commit returns nil, the folder is in the page. | FAILS: publish waits for a.mu under the mutex (archives.go:1571), Status hangs |

Existing tests that must pass unchanged, named because they pin a close: lifetime_test.go (all,
`TestCloseDropsTheReaders` 451 and `TestCloseNeverWaitsBehindARunningAdd` 243 above all);
records_test.go 488 and 641; openpath_test.go 471; selectionraces_test.go 725-979,
selectionraces_more_test.go 299-391, selectionraces_halves_test.go 154; reclaim_test.go 477,
568, 729, 1057; reclaim_space_test.go 293, 429; dragout_test.go 463, 511, 622; core_test.go
908, 970, 1240; checkpoint_test.go 540; archives_test.go 387; internal/archive kill_test.go 17
and 85. All of both packages with `-race` (MinGW at D:\mingw64, GOTMPDIR as pinned), and
letgo_test.go with `-count=20`.

## 6. The build, in order

| Step | What | Product lines | Test lines |
|---|---|---|---|
| 1 | internal/archive: `readsStopped`, `StopReads`, the two checks, `readHook`, `SetReadHook`; A1, A2. `go test ./internal/archive`, then `-race`. | archive.go +14, reader.go +24 | +90 |
| 2 | internal/app: `Core.going` (field, comment, `New`), `openArchive.left`, `closeOrDetachLocked`, `letGo`, the comment of `closeArchiveLocked`, of `gone` and of `state`; `closeCleanArchivesLocked`; the exit's loop, `LockNow`, `awaitGoing`; the two opener waits; `busyForRecordLocked`. T1, T2, T3, T4. | core.go +8, archives.go +70, session.go +3 -2, shutdown.go +42 -3, records.go +1 -1 | +300 |
| 3 | The kill switch (two lines and the doc at archives.go:1198-1210); the compaction's end (one line). T5, T6. | archives.go +8, ops.go +5 | +110 |
| 4 | Both packages, then `go test ./...`, then `-race ./internal/app ./internal/archive`. | | |
| 5 | Part 2: `committedView`, `takeView`, `setView`, the six sites; T10. Steps 4's runs again. Its own commit. | archives.go +30 -14, ops.go +11 -3 | +70 |
| 6 | The outside audit, read-only (Codex, the house rule for a core change), on the whole diff, before any commit. Findings above nit verified, then fixed or answered. | | |
| 7 | docs/DECISIONS.md (new entry), docs/DESIGN.md:777-780, docs/APP.md:2188; the comments at session.go:398-400 and shutdown.go:7-14. Committed with the code. | about 45 lines of docs | |

About +215 / -25 product lines in all, about +570 test lines. Part 1 (steps 1 to 4) stands by
itself and closes the audit's finding, the exit, the compaction and the kill switch's
straggler.

## 7. What stays open, said plainly

- A read on a dead share never returns. Until it does, that one handle keeps its keys, its
  file, its OS lock and its path claim, exactly as long as today; the core is no longer frozen
  meanwhile. An Open of that archive pends, a Delete or Forget of it answers busy, a user's
  Force close of it pends (off the mutex, as today).
- Nothing interrupts a call in flight. A compressed Seek still decompresses to its target;
  `http.ServeContent` seeks to the end first (preview.go:154), so a compressed preview
  decompresses the whole file once per request. Off every core lock now.
- While `letGo`'s Close waits for the stalled Reader it holds that handle's a.mu, so the other
  bodies of the same handle, already cut, park in their own `rd.Close` until the stalled read
  returns, and one chunk of plaintext in each of their decoders is zeroed only then. A
  `PreviewText` among them pends for as long. They hold no lock of the core. The kill switch's
  `DropReaders` does the same today.
- An operation that took the handle before it was detached and waits for opMu stays listed as
  running until the stalled read returns, then fails. The exit does not cancel it (it cancels
  by `c.archives`, shutdown.go:41-47) and does not wait for it.
- With nothing reading it, an archive's Close is still under Core.mu, with the file's own
  UnlockFileEx and CloseHandle: this goroutine's OS call, the class R4 names. Not closed here.
- At the exit, a read that outlives the budget leaves its handle and that archive's keys to
  the end of the process. Today the exit does not end at all.
- Member 17, unchanged and not widened: an archive in the middle of an operation when another
  vault is published stays open under it.
- Without Part 2: the two cases of 2.2 remain, and the document must name them instead of
  saying the rule holds.
- Found in passing, not part of this change, not fixed by it: (a) archives.go:935 calls
  `os.Stat(path)` under Core.mu, in the lost-receipt branch of an open; a file-system call R4
  does not name. (b) RotateKey's goroutine (ops.go:2597-2633) writes a key version by archive
  id after waiting for opMu without looking at `c.archives` again, so one registered just
  before another vault's publication can write into that vault's record if it has one; same
  today, a sibling of members 14 to 22.

## 8. What was not chosen, and why

- **Detach everywhere** (design-detach: every close in two halves, a goroutine per close,
  `dropIfUnheldLocked` returning `gone` and five callers waiting on it, the compaction's defer
  replaced by a flag). It changes the timing of every close in the product to close a case
  that needs a reader in flight. It opens, with no reader at all, a window after any
  publication in which a Delete answers `archive.busy` and a test that looks at the file races
  a goroutine. It also lacks the cut (9, D1).
- **`DropReaders` killing with a.mu released** (design-detach 3.12). Correct as designed. Not
  needed once Part 2 is in: nothing under Core.mu takes a.mu behind it. It would also let the
  other bodies end at once (section 7, third item). Left out as a change to the kill's locking,
  which an outside review hardened, for a gain no rule here needs. The first thing to add if
  the parked bodies are ever a complaint.
- **Moving the compressed header read out of a.mu** (design-detach's owner question). Part 2
  closes the same case from the core's side, without touching how a Reader is made, and
  covers any a.mu holder a later change adds.
- **Detaching at the compaction's end** (design-bodies-first S1.3) and the `mine` pre-check
  in the kill switch (S1.2): one unconditional `oa.a.Close()` does each.
- **Waiting for the going handles before `LockNow`** (design-bodies-first S1.4): the lock would
  wait up to the whole budget behind a reader.
- **A wait by path** (`goingAtLocked`, design-bodies-first): another archive id at a held path
  needs the file replaced under a handle that does not share deletion; `archive.Open` answers
  `ErrBusy`, which is `archive.busy` (errors.go:432), and that is the true answer.
- **`archive.busy` for an Open that meets a going handle**: in the ordinary case the handle is
  gone in milliseconds and the refusal would be noise; waiting is what an Open already does
  for a handle that is closing.
- **A WaitGroup for the exit**: `c.going` is the register, read under the mutex.
- **A plain package variable for the hook** (design-bodies-first): preview handlers read it
  from their own goroutines; under `-race` it must be atomic.

## 9. Findings against the map and the designs, and how each is resolved

Against the map:

- M1. `PreviewText` counts in a second hold without looking at the handle again
  (archives.go:2064-2074). The map lists it as "the same" as the preview handler. Resolved: 2.4
  says it; the cut (3.6) is what makes it harmless.
- M2. `ResolveForShutdown` runs three times on a tray Quit, not twice (endQuit, onShutdown,
  `Core.Close`). Resolved: `openArchive.left`.
- M3. Numbers: the preview's predicate is preview.go:123, not 129; abort's refresh is
  archives.go:1592, not 1597; `cr.Reset` is reader.go:86, not 84; the reopen is ops.go:1965.
  Everything else the map names was found where it says. No closer and no `gone` waiter is
  missing from it (grep of `oa.a`, `.a.`, `gone`, `opMu`, `refreshSnapshot`).
- M4. archives.go:935, `os.Stat` under Core.mu, is not in the map. Section 7.

Against design-detach:

- D1 (breaks a rule). No cut. While `closeDetached`'s Close waits for the stalled Reader, the
  Readers it has not reached keep serving the previous vault's archive after the other vault
  is published, and a counted straggler can open a Reader until the goroutine has run.
  Resolved: `StopReads` in the detaching hold.
- D2. Every close asynchronous: a spurious `archive.busy` for a Delete right after any
  publication, and races for tests that look at the file. Resolved: the close stays in the
  hold when nothing reads.
- D3. One case of the rule left open by its own account (the compressed header under a.mu).
  Resolved: Part 2.
- D4. `awaitClosings` waits a full budget in each of up to three calls. Resolved: `left`.
- D5. Its test 7 names `seams.committed`, which is the keystore act's seam (archives.go:630),
  and on cb48d0c the add stops at its own `Commit` on a.mu with the mutex free: it fails there
  for another reason than the one given. Resolved: T10 parks in `opTx.stood`.
- D6. Sound and taken: `LockNow` before the wait; the atomic hook; the opener's wait before
  the reservation; busy for Delete; no change to the `len(c.archives)` gates.

Against design-bodies-first:

- B1. The exit waits before `LockNow`: the lock is delayed by up to the budget, and
  `awaitLocks` then has none. Resolved: detach's order.
- B2. The same three-fold wait as D4. Resolved: `left`.
- B3. Its S2 test ("hold the read, call DropReaders, run RenameRecord, assert Status") passes
  on cb48d0c: the rename stops at `Begin` on a.mu with the mutex free. Resolved: T10.
- B4. The compaction's end is given a detach, a `c.going` entry and a second hold; one line
  does it. The kill switch is given a `mine` check and a guard; one line does it. Resolved: 3.5.
- B5. `readSeam` as a plain variable races under `-race`. Resolved: atomic.
- B6. The opener's wait is placed before the record lookup, so an Open of an archive the new
  vault does not have waits for a stalled read before it answers not_found. Resolved: placed
  before the reservation.
- B7. `StopReads` in the kill switch's first hold was placed before `cancelOpsLocked`: an
  extract's read can then fail before its context is cancelled and report one file failed in
  an operation that was cancelled. Resolved: after the cancel.
- B8. The names `retire` and `c.retired`-adjacent: taken by the keystore. Resolved: `letGo`.
- B9. Sound and taken: the rule (Close under the mutex only with no reader counted), the cut,
  the hand-over of opMu, `c.going`, the view split, Delete busy, Open waits.

UNVERIFIED, because nothing was run:

- Every "FAILS on cb48d0c" and "passes" above is by reading.
- Whether a `PreviewText` held in its first Read returns text or `archive.not_open` after the
  release (it depends on whether the stream reader returns EOF with the last bytes). T1 and T3
  assert only that it returned.
- That `Compact` in T6 reaches `ErrBusy` through the public call with an uncounted Reader (read:
  ops.go:1869-1929, rotate.go:118-129; the session's absolute cap must leave room, as in the
  existing compaction tests).
- The sizes in section 6 are estimates.
