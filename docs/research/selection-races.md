# The five races of the vault's selection: the review and the one recommended design

**Ruled by the owner on 2026-12-10: R1 (a), R2 (a), R3 (a), R4 (a)** (section 4): an identity
checked at each site, built before 1.0 as one change, exclusive placement and no more against
another process, and the mutex rule worded as the code keeps it. This file is the specification
that change is built from. The notes it cites by name (`xg/...`, `astra/...`) were the study's
scratch files and are not in the repository; the outside audit that first listed the five is
recorded in `docs/DECISIONS.md`, 2026-11-30.

Judge's notes, 2026-12-10, revised the same day after the adversarial check (`xg/check.md`). A read-only study: nothing was built, run or tested, and nothing in the repo was touched.

Every file:line below is the committed state at 81e9002 (`git show 81e9002:<path>`). HEAD has since moved to 52c77d9. Of the files this design changes, that commit touches only keys.go: 12 lines added after line 1163, so every later keys.go line is 12 higher at HEAD.

Read for this: the six verifier notes, the two designs, the critic's review, the outside auditor's second reading (`astra/selection-out.txt`, 26 KB, checked and not trusted), the gates audit of 2026-11-30, the adversarial check, and the code itself wherever a decision below turns on it. Appendix 10 says what the check found and what was done with each finding.

## 1. The verdict in 150 words

All five gaps are real in the core at 81e9002. None corrupts a key or an archive. The worst is G1, the only irreversible one: a creation replaces, keeping no copy, a file another process put at its place at the last instant. The likeliest need no race: a vault that first opened Busy never has its selection saved, and a vault lost while archives were open comes back as "another vault". No caller reaches G2, only a test seam; G5's import and selection need the API. One relative is reachable from the page: a selection whose file open stalls lands over a later choice.

The fix is one change of about 250 lines in eight core files, with no page change. It is not the single generation the record names: each late result is checked against what identifies its vault there, and one counter serves one function (ruling 1).

## 2. The five gaps

| gap | real at 81e9002 | who can reach it | what is wrong when it happens | likelihood, one user | severity |
|---|---|---|---|---|---|
| G1, a creation replaces a file that just arrived | yes, narrowed by the install's first look, not closed | only another process writing at the vault's place | the arriving file is gone with no copy | very low | medium |
| G2, a failed Reopen writes "missing" over a replacement | yes in the core | no caller: only a test seam. Its relative: two calls microseconds apart | a good vault shown as missing or damaged | never in use | low |
| G3, a lock's late refresh writes the old vault's facts | yes | two calls at once: an unlock and a lock inside one file open, and the lock's refresh held back past it | vault B shown with vault A's facts | practically never | low |
| G4, the saved selection behind memory | yes, six writers and one shared temp file | the races: two saves in one millisecond. One member needs no race | the next start opens the previous vault, or says "no vault yet" | races very low; the Busy case certain once its trigger occurs | medium |
| G5, None with open archives holds nothing back | yes in the core | import and selection: the API only. The same vault treated as another: ordinary clicks | open archives closed under the user, owed receipts dropped | rare | medium |

The changes since the audit (the commit point of the YubiKey's GENERATE, the deadline that cancels under the mutex, the P-384 slot) touch none of these sites. The `madeEpoch` moves they added (session.go:870-871, 993-994) are bookkeeping for generated keys and identify nothing here.

### G1. A creation without consent replaces a file that arrived

Real. `install` looks at the destination twice with no lock held (vaultfile.go:333, :345) and then renames with `os.Rename` (vaultfile.go:433), which on Windows replaces whatever is there. The comment at vaultfile.go:328-330 concedes the window.

The interleaving:
1. A creation without `replace` reaches `install`; both looks say the place is empty (vaultfile.go:333, :345).
2. Another process creates and closes a file at the destination.
3. The rename at vaultfile.go:355 replaces it. Nothing was retired, so no copy exists.
4. The creation reports success. If the file arrives between the two looks instead, it is copied and then replaced, still without consent.

The second window applies to every caller, including those with consent: their consent promises a kept copy (vaultfile.go:562-567), and a file that arrives after the last look gets none. The retry loop keeps that window open for up to half a second when the first rename fails (vaultfile.go:432-437).

What is lost: the arriving file. The file worth fearing is the user's own lost vault put back by hand, by a restore tool or by a sync client during a "Create instead". The new vault and its keys are sound.

Likelihood: it needs another process. Two installs cannot overlap, because each holds a ceremony (vaultfile.go:557-571, keys.go:2840-2848), and a second Enfold in the same Windows session is excluded (main_windows.go:208, not re-read by me). At the usual place it is near zero. For a vault kept in a synced folder it is very low but not zero.

Severity: medium. It is the only one of the five that destroys a file, and it needs another process.

### G2. A failed Reopen publishes a stale failure over a replacement

Real in the core. No caller can reach it: only a test seam does.

The interleaving, which exists only under the seam:
1. `Reopen` passes its first two holds from None or Locked (session.go:904-914, :185-194); `keystore.Open` fails because the file is absent or not a keystore (session.go:195).
2. Before the failure is noted, an import installs vault B at the same path and ends Locked (vaultfile.go:626, :379).
3. Reopen's later gates pass: Locked, same path, no ceremony (session.go:888-899). The gate knows nothing else.
4. `dropFactsLocked` and `noteMissingLocked` (session.go:936-937) write None and "missing" over B.

Why no caller gets there. Every hold Reopen takes refuses a live ceremony and the Unlocking state (session.go:905, :186, :203 and :932, all through `reopenRefusalLocked`, session.go:889-891). An import is a ceremony from the hold that creates it (vaultfile.go:568-570) until `finish` clears it (ceremony.go:360-361), and so is a creation (keys.go:2844-2848). So step 2, with its typed proof, its key derivation and its install, must begin and end inside one of two windows: between Reopen's first hold and its last (session.go:194 to :201, the length of one `keystore.Open`), or between the open's return and the hold that notes the failure (session.go:235 to :931).

- An import installs only at the usual place (vaultfile.go:626), which is in the data folder, `%LOCALAPPDATA%\Enfold` (core.go:75, :245). An open that fails there lasts one local file open. Both windows are that short or shorter, and a whole import, with its typed proof and its key derivation, does not fit, whoever calls it.
- A creation can name the vault's own place elsewhere (keys.go:2809-2812). It begins only from None (keys.go:2925), and from None the page's "Try again" is `OpenVaultFile`, not `Reopen` (Lock.svelte:631-639, :933, :949). So this needs a caller of the API, and a medium on which one failing open outlasts a whole creation at the same path.
- The page calls `Reopen` only from Busy and from Broken (Lock.svelte:1017, :1022), and from those states neither an import nor a creation can begin (vaultfile.go:452-455).

The test of section 6 reaches it with `atGate("opened", ...)`, which holds Reopen between its open and its last hold for as long as an import takes.

What would be shown, under the seam: a good vault as missing or damaged, after which an import without `replace` or a rebuild would pass over it. The replaced vault would be kept as a copy. One "Try again" repairs the display.

A relative: two opens of one path overlap. `keystore.Open` takes this process's claim on the path before it reads the file (keystore/file.go:170-179, lock_windows.go:40-48). So a second click during a slow open is answered Busy at once and writes Busy first; the first open then writes Locked over it, through the exception at session.go:426. That end is right, and it is what two clicks give. The wrong order, Busy written over the first one's good Locked (session.go:209-231), needs the second open's claim to land after the first one's read has ended and before its handle is closed under its last hold (session.go:269): microseconds, unless something else holds the mutex just then. One more click heals it.

Severity: low. A state shown wrongly until the next click, in an order no hand produces.

### G3. A lock's deferred refresh writes the old vault's facts over a new selection

Real. `afterLock` writes the facts of the handle it holds with no test at all (session.go:1051-1053). The only guard is the wait at session.go:184, which an open takes before its first hold and which cannot see a lock that begins later.

The interleaving:
1. `OpenVaultFile(PB)` passes the wait and its first hold while vault A is Locked, and starts reading B's file (session.go:184-195).
2. Another call unlocks A; then a lock trigger locks it. `lockLocked` hands A's handle to `afterLock` (session.go:1023-1033).
3. `afterLock` is held back. With nothing to wait for it takes the mutex within microseconds of the lock (session.go:1042-1052) and writes A's facts over A, which harms nothing. It waits on a pending touch that held the handle (session.go:1045-1046; how long that can last, a card's timeout by the check's reading, I did not trace). It also waits on a cancelled ceremony (session.go:1043), but while that ceremony lives the open's gate refuses (session.go:419).
4. The open's last hold passes its gate and publishes path PB with B's facts (session.go:263-272).
5. `afterLock` takes the mutex and writes A's vault ID, slots, generation and dates under B's path.

The verifier's note that the event is "re-emitted at the same sequence number" is wrong. `emitState` advances the sequence (session.go:565), so the page takes A's facts as the newest truth.

What the user sees: B's path with A's ways in, dates and backup status, and false answers from `InspectFile`, on which a consent to replace is worded. Nothing is written to a file or a card. It heals at the next open or unlock.

Likelihood: a whole unlock and a lock inside one file open, from two bound calls at once, and the refresh held back besides. Practically never for one user.

Severity: low.

### G4. The selection saved to settings.json falls behind memory

Real, and wider than the record. There are six writers, not two: session.go:478-484, vaultfile.go:364-368, settings.go:216-226, settings.go:260-283, keys.go:2499-2506 and ops.go:2778-2789. Each copies the whole of the settings under one hold and writes the copy under none, all through one temp name (settings.go:136).

The interleaving, by a race:
1. `SetSettings` copies the settings, vault path X included (settings.go:261), and releases the mutex.
2. `OpenVaultFile(Y)` publishes Y, then copies and saves settings that name Y (session.go:478-482).
3. `SetSettings` writes its copy (settings.go:273). The disk says X. Memory says path Y, and `SetSettings` then puts the display name of its copy, X's, back into the settings in memory (settings.go:282).
4. The next start opens X (core.go:202-223). Two writers inside one write of the temp file can also tear it, and a torn file loads as the defaults (settings.go:88-89): a vault kept elsewhere is then not named at all.

The member nobody listed until the critic, with no race:
1. `OpenVaultFile(Y)` finds Y held by another process. It publishes path Y as Busy (session.go:218) and returns before any save (session.go:460-463).
2. The Busy card's "Try again" is `Reopen` (Lock.svelte:1017), which publishes Locked and never writes settings (session.go:903-948).
3. Y is unlocked and used. settings.json still names the previous vault, or none.
4. The next start opens the previous vault, or shows "no vault yet", the screen core.go:226-227 says must not appear.

I confirmed that second sequence at the lines given. Its trigger is a vault on a share that another machine holds at that moment. That a lock across SMB clients is answered as Busy is UNVERIFIED.

What is lost: the selection and the conveniences. No vault file, key or archive is written by any settings path.

Severity: medium. The races are very unlikely. The Busy case is certain once its trigger occurs, and "no vault yet" invites a second vault.

### G5. A vault lost while archives were open leaves a state that holds nothing back

Real in the core. Both archive guards exempt None (session.go:429, vaultfile.go:465), and the contract already forbids it: "An import is refused while any archive is open" (APP.md:247).

The interleaving, sequential:
1. An archive is open under vault A. A's file is lost; a save's receipt fails, the state is Broken, and `Reopen` fails: `dropFactsLocked` writes None, zeroes the vault ID and keeps the archives (vaultfile.go:396-410).
2. An import or an `OpenVaultFile` of another file is admitted, because both guards exempt None.
3. The publication compares the file's ID with the zeroed one (session.go:237), so every vault is "another": owed receipts are cleared and clean archives closed (session.go:241-242). A busy archive stays open under the new vault (session.go:286-292).
4. That archive's later receipt is written by archive ID alone (ops.go:1692-1697): dropped silently, or landed in a copy of the vault.

Both the verifier and the critic call step 2 "ordinary clicks". It is not. The page already disables both the import and "use this file where it is" while any archive is open, in every state (ImportDialog.svelte:114, :208-209, :241, :243), and "Find it" and "Restore from" both go through that dialog (Lock.svelte:717-720, :937, :950-951). So step 2 needs the API. Whether the dialog can be submitted from the keyboard while its button is disabled is UNVERIFIED.

What the page does reach is step 3 alone. "Try again" at the same path is not disabled (Lock.svelte:949), and the same vault coming back is treated as another one. The same happens after a Busy in between, because session.go:237 ignores the ID that the Busy write set aside (session.go:215-219).

What the user loses: the views of their open archives close under them, and receipts owed to the registry are dropped. A later open then shows the copy-mismatch banner, which heals at the next save. No file is harmed.

Likelihood: for the page, the door to None with archives open is Broken, which needs a registry write whose outcome cannot be confirmed (a pulled drive, a dropped share). Whether a lost drive is classed that way is UNVERIFIED. A caller of the API has a second door: `Reopen` from Locked with the file gone, which is how the project's own test gets there (gaterace_test.go:76-91, :187). Rare, and plausible for a vault kept on removable media.

Severity: medium.

## 3. What else belongs to the family

Ranked by what a user can reach. "Closed" means by the design in section 5.

| # | member | where | reach | closed |
|---|---|---|---|---|
| 1 | A selection that opened Busy is never saved | session.go:460-463, :903-948 | sequential; a vault on a share | yes |
| 2 | An archive's open that ends after a lock is installed and shown | archives.go:823 decides, :857-873 acts | an ordinary lock during an open | yes |
| 3 | A merge's converted records are stored after a lock cleared them | merge.go:121-127 against session.go:987 | an ordinary lock during the conversion | yes |
| 4 | The same vault after a Busy in between is "another vault": receipts cleared, archives closed | session.go:237 against :215-219 | sequential; Broken, Reopen, Busy, Try again | yes |
| 5 | A selection that ends late is written over a later one: another file chosen, or a vault installed, while its open was stalled | session.go:418-433 passes, :237-272 publishes, :478-482 saves | the page: the dialog closes before the call is awaited (ImportDialog.svelte:148, :151) and nothing holds back a second choice (Lock.svelte:150-155); it needs a file open that stalls for seconds and then succeeds | yes |
| 6 | The archive guard is decided by path and never again from the opened file | session.go:429, :237-243 | another vault's file at the same path (two sticks) | yes |
| 7 | An unlock adopts another vault found at the unchanged path with no reset | ceremony.go:1375-1419, session.go:1308 | the file swapped while Locked | yes, the reset |
| 8 | SetSettings reads the registry with no lock, and writes the lock times to whichever vault is then current | settings.go:302, :307 | a data race; cross-vault never by hand | yes |
| 9 | `retire` removes a name it did not create, which can be an older kept copy | vaultfile.go:91, :96, :304-305 | two retirements in one second and an unreadable source | yes |
| 10 | Reopen and OpenVaultFile put back a display name captured before a rename | session.go:449-451, :913, :263 | milliseconds | yes |
| 11 | OpenVaultFile's stale damage verdict | session.go:464-468 | milliseconds | yes |
| 12 | A second open writes Busy over the first one's Locked (G2's relative) | session.go:209-231 | two calls, the second one's claim landing in the microseconds between the first open's read and its close (keystore/file.go:170-179, session.go:269) | yes |
| 13 | settings.json is renamed without a flush: empty after a power cut, "no vault yet" | settings.go:137-140 | a power cut | yes |
| 14 | CreateArchive registers its record in whatever vault is unlocked at the end | ops.go:2715-2764 | a lock, a switch and an unlock inside one file creation | no |
| 15 | DeleteArchive's forget and presence land by archive ID after a switch | records.go:366-428 (not re-read) | only in a copy of the same vault | no |
| 16 | A stale-session `LockNow` locks whatever is current | session.go:597 | an unlock inside a goroutine hop | no |
| 17 | A receipt is written by archive ID alone, "paid" when the record is absent | ops.go:1692-1697 | only through member 7's remainder | no |
| 18 | A card's reset warning among the next unlock's notices; an old folder scan winning; the page's unstamped replies | vaultfile.go:229-248; attempt.go:723-733 and state.svelte.ts:1436-1518 (neither re-read) | display only | no |
| 19 | A tamper verdict noted after a failed unlock of a file swapped at the unchanged path, shown under the previous vault's facts | ceremony.go:1387, :1648-1656 | the file swapped while Locked; display only | no |
| 20 | RotateKey's `archive.envelope_stale` warning raised on whatever vault is then selected | ops.go:2640-2649 | a switch inside a failed rotation; display only | no |
| 21 | `finish` after a panic clears the ceremony, releases the mutex for the card, then restores the state it remembered | ceremony.go:360-378 | only after a panic that left a card held | no |
| 22 | OpenPath's `Locate`, made after its reservation and outside the mutex, can write last_path into a later selection | archives.go:542-552 | member 15's class | no |

Members 14 to 22 are named in the record and left as they are. Each needs a human proof inside milliseconds, a panic, or is display only, and for 14 a check that dropped the record would be the same failure a lock already causes. Members 19 to 22 come from the verifiers' sweep by way of the check; I read the lines given and did not trace them further.

## 4. What only the owner can rule

### Ruling 1. The shape: is it the revision the record names?

The record of 2026-11-30 (DECISIONS.md:6950-6958) asks for "a revision that every delayed result is checked against". The evidence says no single revision can be right in this code. Receipts, an open archive, the lock times and a rename must all survive a lock, and a ceremony's own results need no check at all, since the ceremony already holds the state.

- **(a) One change, an identity at each site, one counter in one function.** This document. About 250 lines. Each late result is checked against what identifies its vault there: the opened file's own ID and path, the ceremony's latch, a writer lock, the file system. One counter serves the gated open alone, for the two results a handle cannot vouch for: one that carries no handle, and one that would move the selection to another path. Nothing can be dropped falsely across a lock. The new DECISIONS entry amends the record's sentence.
- **(b) The generation as recorded,** corrected as the critic asks. About 320 lines: a counter moved at seven sites and three kinds of key to choose among. It gives one name to search for. It costs a new kind of bug, a result silently dropped because the wrong key was chosen, and it still needs every local fix for G1, G4 and G5.

Recommend (a). G1, G4 and G5 never needed a generation. G2 and the late selection need a counter in three branches of one function, and G3 is closed there and again from the lock's own handle.

### Ruling 2. When

- **(a) Before 1.0, as one change,** built once the fixes from the hardware pass have landed and keys.go is quiet. One round of build, review, outside audit and gates for about 250 lines and about 650 lines of tests. 1.0 then ships with a vault kept elsewhere (removable, shared or synced) behaving as APP.md says.
- **(b) Before 1.0 only what a user reaches without a race** (the Busy selection, the same vault treated as another, exclusive placement), about 120 lines, and the rest after. Two audit rounds for one family, and `openVaultFileGated` left half changed between them.
- **(c) After 1.0,** with the five recorded as accepted. Nothing now and nothing gained. The Busy case stays certain for a vault on a share.

Recommend (a). Every part is small, the tests are deterministic, and one audit round costs less than two.

### Ruling 3. Another process writing in the vault's folder: how much code is it worth?

- **(a) Exactly what makes the irreversible outcome impossible:** exclusive placement, about 45 lines. Recorded as accepted: a file rewritten between its kept copy and the replacing rename the user asked for; a second Windows session of the same user; the rename's durability across a power cut.
- **(b) None.** Record G1 as accepted. Saves 45 lines and leaves the sentence at APP.md:1895-1897 false.
- **(c) More:** also close the rewrite window with `ReplaceFileW` or a side-rename. That moves where the kept copy lives for a vault kept elsewhere, or empties the place for an instant against vaultfile.go:273-275, for a writer that runs as the user and can do worse.

Recommend (a). The cost is small and the loss cannot be undone. The threat alone would not justify it.

### Ruling 4. The wording of the mutex rule

The house rule reads "the session's mutex is never held across file or card work". The code holds it, on purpose, across the registry commit (session.go:624-631), across the unlock's retirement and owed receipts (session.go:1274, :1335), and across every Close of a vault handle (session.go:192, :205, :269, :910; vaultfile.go:341). This design adds no new kind. It uses the first for the lock times and the last to close a refused handle.

- **(a) Word the rule as the code keeps it:** never across unbounded file or card work (an open, a copy, a rename, a card), with the bounded exceptions named. One sentence in the entry. Audits stop reporting these sites again.
- **(b) Keep the absolute wording.** This change then leaves the unlocked read at settings.go:302 as it is, and a separate, large change must move the registry commit off the mutex, on which the ordering at session.go:624-627 depends.

Recommend (a).

### Answered by the evidence, so not asked

- **An archive's open that ends after a lock is refused.** APP.md:804-810 and archives.go:695-700 already say an Open needs the session, "so a lock never hands a page an archive it did not have". For an archive opened from Explorer the page already expects `vault.needs_unlock` and finishes the open after the unlock (state.svelte.ts:307-311). For an open from the list it would show the code's sentence, "Unlock the vault first." (strings.ts:510; the list's own handler not traced). The same rule ends an operation from the Archives page whose own open is overtaken by a lock (`acquireForOperation`, archives.go:1107-1122, opens through the same function): the operation answers `vault.needs_unlock`. An operation on an archive already open is untouched. Strike this from the build if you disagree.
- **A selection that ends after anything else was published is dropped.** The record of 2026-11-30 asks for exactly this, and Reopen's gate already refuses "another vault configured since, which Reopen would otherwise put back" (session.go:883-887, :895-896). The rule also drops a selection during whose stalled open the user unlocked and locked the vault it would replace; today that selection lands afterwards. Strike that one case if you disagree: the rule then compares the selected path and the vault's ID with those read at the first hold, about five lines more, and the lock's own test (site D) becomes G3's only guard.
- **None with open archives refuses another path.** The page already does (ImportDialog.svelte:241, :243). Letting the same vault pass at a new drive letter would be a feature with page work, and can follow.
- **A selection that opens Busy is saved at once.** Memory already names it (session.go:218), and the gap is exactly the file falling behind memory.
- **The same vault after a Busy keeps its receipts and archives.** The comment at session.go:238 says "Another vault", and the ruling of 2026-11-07 already says a Busy in between is none.
- **The settings file is flushed before its rename.** core.go:226-227 states the goal the missing flush defeats.

## 5. The design

### 5.1 The principle

A result that arrives late is checked, in the hold that writes it, against what identifies its vault at that site.

- A result that carries a handle (a successful open, an unlock, the lock's refresh) is checked against the handle's own vault ID and path. While the handle is open, no other reading of that path can exist in this process (keystore/lock_windows.go:40-48).
- A handle proves what its own file is. It does not prove that its path is still the one the user chose. So an open that would move the selection to another path is checked against a counter of publications as well.
- A result that carries no handle (an open that failed, or found the file busy) is checked against the same counter.
- A ceremony's result is checked against its latch. Settings are ordered by a writer lock. Against another process only the file system can decide.

### 5.2 The state added

All under `Core.mu` unless said.

1. `c.vault.rev uint64`, beside `busyID` (session.go:60). It counts the publications of the vault's state and moves in the hold that writes None, Busy, Locked, Unlocked or Broken. It has one reader, `openVaultFileGated`, which asks one question of it: was anything published since this open's first hold? Two results depend on the answer: one that carries no handle, and one that would move the selection to another path. It identifies no vault, no unlock and no session, and a lock does not move it. The comment on the field must say so, so that nothing else is ever keyed to it.
2. `c.vault.lostID [16]byte`, beside `busyID`. The vault ID that `dropFactsLocked` forgot. It is read only by `knownIDLocked()`, which answers the first of `vaultID`, `busyID`, `lostID` that is not zero. The bookkeeping for generated keys at session.go:245-261 keeps its own test and is not touched.
3. `Core.settingsMu sync.Mutex`, beside `lockWG` (core.go:146). It serialises every write of settings.json. The order is `settingsMu`, then `mu`. It is never taken with `mu` held, and no lock trigger takes it, so the lock action never waits on a disk.
4. Test seams, nil outside tests: `c.seams.placing` (install, after the last look and before the exclusive placement), `c.seams.opened` (archives.go, between line 853 and line 857), `c.seams.converted` (merge.go, before line 122), and `settingsHook`, a package-level atomic pointer as `gateHook` is (vaultfile.go:479), fired at the top of `saveSettings`. `gateHook` gains one kind, "waited", fired in a gated open after the wait at session.go:184 and before the first hold.

Nothing reaches the page or the API types. settings.json holds exactly the fields it holds today.

### 5.3 The rule at every site

**Site A. `openVaultFileGated` (session.go:169-274).** The third parameter becomes a small struct, so that the two callers hand in what they write:

```go
type openHooks struct {
    gate      func() *Error      // decided again under each hold, as today
    published func(name string)  // under the last hold, after a Busy or a Locked publication of path
    failed    func(err error)    // under the last hold, for a failure that is not Busy and is not stale
}
```

`openVaultFile` passes the zero value. The steps:

1. First hold (session.go:185-194), after the gate passes: `rev0 := c.vault.rev`. Captured here, after the wait, and not in the caller: a rival that published before this read began does not make it stale.
2. Last hold (session.go:201 onward): the gate first, exactly as today (session.go:203-208), so every existing refusal keeps its code.
3. The name is resolved here and no longer in the caller. An empty `displayName` means the name as it stands: `c.vault.displayName` when `path` is the configured path and that name is not empty, else `mustString(c.settings.DisplayName, defaultDisplayName)`.
4. `stale := h.gate != nil && c.vault.rev != rev0`: something was published since this open's first hold. An ungated open (the start, an install, FinishSetup's refresh) is never stale: nothing else can publish beside it.
5. Busy (session.go:209-231). If `stale`: return `coded(CodeCeremonyRunning)` with nothing written. This is the overtaken result, under the code `reopenRefusalLocked` already gives for "another vault configured since" (session.go:895-896). Otherwise as today, then `c.vault.rev++`, then `h.published(name)` if set.
6. Any other failure. If not `stale` and `h.failed` is set: `h.failed(err)`. The error itself is returned either way: what it says of the file is true whenever it arrives, and only its write can be stale. Nothing else is written.
7. Success, with a handle on `path` in hand.
   - If `stale && !samePath(c.vault.path, path)`: close `ks` and return the overtaken refusal with nothing written. An open that would move the selection to another path writes only when nothing was published since it began.
   - Otherwise `path` is the selected path, nothing fresher than a handle on it exists in this process, and the counter decides nothing. A Reopen, a "Try again", and an open whose rival bounced off its handle and wrote Busy first all publish.
   - `other := ks.VaultID() != c.knownIDLocked()`. This replaces the test at session.go:237, which ignored the ID a Busy set aside.
   - If `other && h.gate != nil && len(c.archives) > 0`: close `ks` and return `coded(CodeArchivesOpen)` with nothing written. The archive guard is decided again from the handle.
   - If `other`: `c.otherVaultLocked()`, which is session.go:241-243 moved into a function.
   - session.go:245-261 unchanged.
   - `c.vault.busyID, c.vault.lostID` zeroed (was session.go:262).
   - The publication at session.go:263-272 as it is, with the resolved name; `c.vault.rev++`; `h.published(name)` if set.

Why step 7 compares with the path as it stands, and not with the path read at the first hold (the check's own suggestion; appendix 10). Two cases decide it, and a test of section 6 holds each.
- A vault missing at start has no path in memory, only the missing name (core.go:223-230, vaultfile.go:254-257). Two clicks on "Try again" give the second a Busy, written first, which sets the path (session.go:218). The first click's good result must still land, as it does today. Its path is then the selected one.
- An import during a stalled selection installs at the usual place, and the path there is what it was (vaultfile.go:379, session.go:263). The vault is new, and the stalled selection must not land over it. The counter moved.

**Site B. `OpenVaultFile` (session.go:439-487).**

1. The first hold decides the gate only. Lines 449-451 go; the caller's `displayName` is passed through.
2. Hooks: the gate as today; `published` sets `c.settings.VaultPath, c.settings.DisplayName = c.overrideFor(path), name`; `failed` is today's lines 465-467, now inside the hold that decided the gate.
3. After the call: a refusal, the overtaken one included, returns with nothing written. Busy calls `c.saveSelection("open")`, emits the state and returns `vault.busy`. Any other error emits the state and is mapped as at lines 470-476. Success calls `c.saveSelection("open")` and emits the state.
4. Lines 464-468 and 478-484 go.

`saveSelection` is vaultfile.go:368-378 moved into a function: `persistSettings`, then the `settings.unsaved` warning raised on failure and cleared on success. The install calls it too.

**Site C. `Reopen` (session.go:903-948).**

1. The first hold as today, capturing only `path` (line 913).
2. Hooks: the gate as at line 921; `failed` runs `c.dropFactsLocked(path, c.vault.displayName)` and `c.noteMissingLocked(path, err)`; `published` is nil, since a Reopen never changes the selection. The name passed is empty.
3. Lines 927-939, the separate hold that noted the failure, go. The check and its act are now one hold. After the call Reopen does what it does today: a refusal returns; the state is emitted; Busy answers `vault.busy`; any other error goes through `c.fail("reopen", err)`, a stale one included, which wrote nothing.

**Site D. The lock (session.go:1023-1058).**

1. `lockLocked` captures `path := v.path` with `ks` (line 1023) and hands it to `afterLock`.
2. `afterLock`, lines 1051-1053: `if samePath(c.vault.path, path) && c.vault.vaultID == ks.VaultID() { c.cacheFactsLocked(ks) }`. The close, the `lockWG.Done` and both emits stay as they are.
3. Why no counter: while `afterLock` holds the handle, nothing else in this process can read that path, so only the path or the vault ID can differ. The vault ID is immutable (keystore/file.go:299-300), so no mutation can make this test skip a refresh it should make.
4. What is left for it to do. Site A already refuses G3's interleaving at the open, because the unlock moved the counter and the open would change the path. This test covers the open whose first hold falls after that unlock (the two statements at session.go:184-185), which site A cannot see, and it makes the refresh right from its own handle whatever an open did.

**Site E. The publications that move `rev`.** `c.vault.rev++` at session.go:229 (Busy), :270 (Locked), :879 (`brokenLocked`), :1290 and :1314 (`publishUnlockedLocked`), and vaultfile.go:398 (`dropFactsLocked`). Six lines. These are every write of the vault's path (session.go:218, :263; vaultfile.go:398), and every write of a resting state except the lock's (session.go:1026) and a ceremony's return to the state it began from (ceremony.go:375-377), neither of which selects or reads a file. The unlock's publication is in the list for two reasons: an open that bounced off an unlock's own handle must not write Busy after that unlock and its lock, and a selection stalled across an unlock and a lock must not land after them.

**Site F. `publishUnlockedLocked` (session.go:1272).** At its top, before the retirement: `if ks.VaultID() != c.knownIDLocked() { c.otherVaultLocked() }`. An unlock that finds another vault at the unchanged path resets as an open does. It never refuses: `FinishSetup` reaches this publication after its own commit has landed (vaultfile.go:850-891), and an error there would be read as "nothing was changed".

**Site G. `dropFactsLocked` (vaultfile.go:396-410).** Before zeroing: if `vaultID`, or else `busyID`, is not zero, `lostID` takes it. Then as today.

**Site H. The archive guards.** vaultfile.go:465 becomes `if needArchivesClosed && len(c.archives) > 0`. session.go:429 becomes `if len(c.archives) > 0 && !samePath(path, c.vault.path)`. `dropFactsLocked` keeps the path, so "Try again" at the same path still passes, and step 7 of site A then decides from the handle. Both gates are already decided again under the acting hold (session.go:186, :203; vaultfile.go:557), so nothing else changes.

**Site I. The settings (settings.go, core.go).**

```go
// Every change of c.settings made under mu is followed by one call.
func (c *Core) persistSettings() error {
    c.settingsMu.Lock(); defer c.settingsMu.Unlock()
    c.mu.Lock(); file := c.settings; c.mu.Unlock()
    return saveSettings(c.deps.DataDir, file)
}

// The write-first save: only a written file moves memory, by the same edit.
func (c *Core) commitSettings(edit func(*settingsFile), applied func()) error {
    c.settingsMu.Lock(); defer c.settingsMu.Unlock()
    c.mu.Lock(); file := c.settings; edit(&file); c.mu.Unlock()
    if err := saveSettings(c.deps.DataDir, file); err != nil { return err }
    c.mu.Lock(); edit(&c.settings); if applied != nil { applied() }; c.mu.Unlock()
    return nil
}
```

1. Memory-first writers keep their order and replace their `saveSettings` call with `persistSettings`: the selection (sites A and B), the install (vaultfile.go:364-368, through `saveSelection`), `recordExport` (keys.go:2499-2506) and `rememberArchiveFolder` (ops.go:2778-2789).
2. Write-first writers go through `commitSettings`: `SetCloseAction` (settings.go:216-226) with an edit of one field, and `SetSettings` (settings.go:260-283) with an edit of the fields it owns. `edit` touches the caller's own fields only and is safe to run twice. For `SetSettings` the display name is its own field only when the page sent one (settings.go:267-269), so the name of a vault selected meanwhile is no longer put back (settings.go:282).
3. `SetSettings` moves the vault's display name (settings.go:290-293) inside `applied`, so the settings' name and the vault's name move in one hold.
4. `SetSettings`' lock times (settings.go:300-320). Before the save, one short hold captures `id0 := c.vault.vaultID` and whether the state is Unlocked (today's `unlocked`, settings.go:271); without that the lock times are skipped, as today. After the save, one hold: if the state is Unlocked and `c.vault.vaultID == id0`, read `c.vault.sess.Registry()` as `GetSettings` reads it (settings.go:189-195), compare, and when changed call `updateRegistryLocked` and `armTimersLocked` in that same hold. The key is the vault ID and not the Session pointer: a re-key installs the next Session while Unlocked (keys.go:2295-2302) and must not cancel the user's choice.
5. `saveSettings` (settings.go:131-141) fires `settingsHook`, then opens the temp file, writes, calls `Sync`, closes and renames. The temp name stays: writes are now serialised, and core_test.go:1481-1487 and settings_test.go:80 use it to fail a save.

Why no revision counters are needed. Take the last save to finish. If it is a `persistSettings`, any change of memory after its copy would be followed by a later save, which contradicts "last". If it is a `commitSettings`, the same holds, and its own fields are applied after its write. Either way the file equals memory when the last writer returns.

**Site J. The archive's open (archives.go:811-873).** The first hold captures `vid := c.vault.vaultID` (near line 823). The hold at line 857 begins with two tests: the session, decided again as line 823 decides it, and `c.vault.vaultID == vid`. If either fails, the mutex is released first and `a` is closed after, exactly as lines 859-860 and 867-868 do, and the call answers what a fresh open would be answered now: the session's refusal, or `vault.needs_unlock` when another vault is unlocked. No file work is added under the mutex. The reservation in `c.opening` is not counted by any selector's guard; this check covers it. The function also serves the core's own open for an operation from the Archives page (`acquireForOperation`, archives.go:1107-1122), which is refused the same way.

**Site K. The merge (merge.go:122).** Under that hold: `if cer.latch || cer.ctx.Err() != nil { c.mu.Unlock(); return ErrTokenCancelled }`. It is the check ceremony.go:1413 already makes before an unlock publishes.

### 5.4 The file-system side

**The placement (vaultfile.go:331-361).** The first look at lines 332-336 stays, so that a creation is refused before anything is closed. Lines 344-361 become one call, `retired, err := c.place(staged, dst, mayReplace)`:

```go
func (c *Core) place(staged, dst string, mayReplace bool) (string, error) {
    if mayReplace {
        if _, err := os.Stat(dst); err == nil {
            r, err := c.retire(dst, c.vaultPlace(dst))      // a file is there and the user consented: as today
            if err != nil { return "", installError("retiring the file at the vault's place", err) }
            if err := renameRetrying(staged, dst); err != nil { os.Remove(r); return "", installError("installing the vault", err) }
            return r, nil
        } else if !errors.Is(err, fs.ErrNotExist) {
            return "", installError("the file at the vault's place", err)
        }
    }
    if c.seams.placing != nil { c.seams.placing() }          // after the last look, before the placement
    err := placeExclusiveRetrying(staged, dst)                // MoveFileEx with no replace flag
    if err == nil { return "", nil }
    if !errors.Is(err, os.ErrExist) { return "", installError("installing the vault", err) }
    if !mayReplace { return "", coded(CodeVaultExists) }      // it arrived: never touched
    r, rerr := c.retire(dst, c.vaultPlace(dst))               // it arrived and the user consented: kept first, once
    if rerr != nil { return "", installError("retiring the file at the vault's place", rerr) }
    if err := renameRetrying(staged, dst); err != nil { os.Remove(r); return "", installError("installing the vault", err) }
    return r, nil
}
```

- `placeExclusiveRetrying` is `placeExclusive` (place_windows.go:33-49) in `renameRetrying`'s five-step patience. It tries again only on what `installError` calls busy (access denied, error 32, error 33) and never on `os.ErrExist`.
- `installError` (vaultfile.go:415-426) gains `fs.ErrExist` mapped to `vault.exists`.
- Without consent, nothing at the destination is ever replaced or copied, whenever it arrives. With consent, a file that arrives after the look is copied before it is replaced, as the consent promises.
- The staged file sits in the destination's own folder (keys.go:2852; the data folder for an import), so the move never crosses a volume.

**What this rests on, UNVERIFIED.** That `MoveFileEx` without the replace flag decides "the name is taken" and the rename as one step on NTFS, and the same on SMB shares and on FAT and exFAT. The extraction already rests on it (extract.go:72). I read no Microsoft document and ran nothing. The DECISIONS entry should cite the document once someone has read it.

**What another process can still do.** Rewrite or replace the existing file between its kept copy (vaultfile.go:300) and the replacing rename the user asked for: the newest bytes are lost and the copy holds the version before. Ruling 3 leaves this open. It can also write, truncate or delete the vault at any time after it is placed. The keystore's lock is one byte for another Enfold and denies nothing else (keystore/lock_windows.go:16-21).

**A rider in the same function: `retire` must not remove a name it did not create.** `copyFile` opens the source before it creates the destination (vaultfile.go:91, :96). A source that will not open returns an error that is not "exists", and `retire` then removes the destination name (vaultfile.go:304-305), which can be an older kept copy with the same second in its name. The fix: `copyFile` removes its own destination on each failure after its create succeeded; line 305 goes; so does the remove at vaultfile.go:79, for the same reason. The remove at line 77 stays.

**The settings file.** One writer at a time in this process, so the temp file cannot tear and no rename finds it gone. A crash between the write and the rename leaves the old settings.json whole and a stray temp file that is never read. With the `Sync`, a power cut no longer leaves an empty file under the real name.

**A crash between the steps of an install** is as today: a copy made and no rename leaves a kept copy of a vault that was not replaced; a rename made and no settings write leaves the file adopted at the usual place by the next start (core.go:207-214).

### 5.5 What the page sees

- No new event, field or code, and no page change.
- Every refusal uses a code the page already words: `vault.archives_open` (strings.ts:509), `vault.exists`, `vault.needs_unlock` (strings.ts:510) and `ceremony.in_progress` (strings.ts:536).
- An overtaken open writes nothing and emits nothing of its own. Whoever overtook it already emitted the state at a higher sequence number, and the page orders by it (state.svelte.ts:1059).
- An overtaken selection is shown where the page shows an answer: "use this file where it is" and the missing card's "Try again" both put it in a toast (ImportDialog.svelte:150-154, Lock.svelte:634-638). The toast reads "An unlock is already in progress." over the later choice, which stands. The sentence is the existing code's and is inexact here. A code of its own would be one string in the page, and is not part of this change.
- The Busy and Broken cards call `void Vault.Reopen()` and drop its answer (Lock.svelte:1017, :1022). An overtaken Reopen therefore shows nothing, which is right. One new refusal is dropped with it: a Reopen that finds another vault at the path while archives are open is refused `vault.archives_open`, and the click shows nothing. Today that click publishes the other vault and closes the clean archives. The way on is to close the archives and click again. The page lists a locked vault's open archives (APP.md:5249); that it lets them be closed beside the Busy and Broken cards is UNVERIFIED. Showing Reopen's answer is a page change, named in the entry and not part of this one.
- Two clicks on "Try again" during one slow open are answered as today: the second gets `vault.busy` at once, a Busy card shows, and the first open ends Locked. Only the microsecond order of member 12 changes: the late Busy is dropped, and its click is told "An unlock is already in progress." over a vault correctly shown Locked.
- A reloaded page rebuilds from `Status`, which no part of this design changes.

### 5.6 How the design answers the house's rules

- A refusal decided under one hold is decided again under the hold that acts: the archive guard at the publication, the session at the archive's install, Reopen's failure in the hold that decided its gate.
- A check made before a proof is made again after it, from the handle: site A step 7, site D, site F.
- Nothing is written to a YubiKey unless the vault will accept it: unchanged. The exclusive refusal stands where the install's existing refusal already stands, after the first way in (keys.go:2864, :2891). A second attempt then finds the key already on the card and adopts it, with no second GENERATE (keys.go:1337-1340; the body of `firstAdoptable` not read, UNVERIFIED).
- A handle is closed once, by whoever holds it: a refused or overtaken open closes its own handle in the hold that refuses (site A, step 7), as session.go:204-206 does today.
- The mutex across file work: no new kind (ruling 4). Site J closes its archive after the mutex is released.
- Nothing decrypted to disk, nothing of the registry in settings.json, no secret in a bound call: untouched.
- A vault file never replaced or deleted without consent, and a replaced copy kept: section 5.4.

### 5.7 What stays open, said plainly

- The rewrite window of a replacement the user asked for (section 5.4, ruling 3).
- An open that begins in the two statements between its wait and its first hold (session.go:184-185) while an unlock and a lock both complete there. It can still meet this process's own handle and write Busy. No hand can reach it, and one click heals it.
- Two selections in flight at once. The first to finish stands and the other is refused, whichever was asked last. The user is told by the toast and chooses again. Ordering by the moment of asking would need a second counter, and is not built.
- An archive that is in the middle of an operation at the moment an unlock finds another vault at the unchanged path. It stays open under that vault, and its receipt is written by archive ID alone (member 17).
- Members 14 to 22 of section 3.
- A second Windows session of the same user running a second Enfold: UNVERIFIED that it can, and not addressed.

## 6. The tests

All in package `app`, in a new file, with the helpers that exist: `atGate` (gaterace_test.go:27), `importToLocked` (:56), `goneAway` (:76), `twoVaults` (:94), `keptAs` (:105), `freshCore` (vault_test.go:334), `staged` (vault_test.go:365), `newHarness` (fakes_test.go:1036), `unlockWithPassword` (fakes_test.go:1097), the `gateHook` kinds "open" and "opened" (session.go:180, :197), and `seams.committed` (keys.go:2076). None was run. "Fails today" is by reading.

**G1.** `seams.placing` writes a stranger file at the destination. Step 1 of the build puts the seam before today's rename, so the test is first seen failing.
- A creation without `replace`: the ceremony ends Failed with `vault.exists`, the stranger's bytes are intact, nothing is retired, nothing staged is left. Fails today: the stranger is replaced.
- A first-run import: the new vault is in place and a kept copy holds the stranger's bytes. Fails today: no copy.
- Control: a creation with nothing arriving succeeds.

**G2.** `importToLocked(A)`; `goneAway` (the file renamed aside); `atGate("opened", import B to Locked)`; `Reopen()`. Assert `keptAs(def, "B", bytesB)` and that Reopen returned an error. Fails today: None with the path named missing. Only this seam reaches the interleaving (section 2).
- The relative (member 12): the test holds the file with `keystore.Open` so that the state is Busy; `Reopen` with `atGate("opened", ...)`, in which the test closes its handle and calls `OpenVaultFile` of the same path. Assert Locked with the facts. Fails today: Busy.
- Control, which passes today and must stay green: two Reopens from Busy, the one that bounced finishing first, end Locked. It fails on any design that lets the counter refuse a handle on the selected path.

**The late selection (member 5).** Two vault files Q and R beside a Locked vault at the usual place.
- `atGate("opened", func() { OpenVaultFile(R) })` around `OpenVaultFile(Q)`. Assert: the call for Q returned a refusal; the path is R; `loadSettings(dir)` names R and a fresh core on the same data folder opens R; the test can open Q itself with `keystore.Open`, so the refused handle was closed. Fails today: Q is selected and saved.
- A vault installed at the unchanged path: the same, with an import of B with `replace` (the body of `importToLocked` with `replace` true) in place of the second selection. Assert the path is the usual place, the vault ID is B's and the settings name no other path. Fails today: Q. It also fails on a rule that compares the selected path with the one read at the first hold.
- Control, which passes today and must stay green: a fresh core whose configured vault is absent at start, the file then put back. `atGate("opened", func() { OpenVaultFile(P) })` around `OpenVaultFile(P)`: the inner call bounces off the outer one's handle and writes Busy first. Assert the outer call returned nil and the state is Locked with the facts. It fails on a rule that compares the selected path with the one read at the first hold, which was empty.

**G3.** A harness for A and a second vault file B.
- The interleaving of section 2: `atGate("opened", ...)` around `OpenVaultFile(PB)`: unlock A and wait for the unlock's ceremony to end, then `c.mu.Lock(); after := c.lockLocked(ReasonInactive); c.mu.Unlock()`. When the open returns: `after(); c.lockWG.Wait()`. Assert the open was refused, the path is A's, and the vault ID and slots are A's. Fails today: B's path with A's facts.
- The lock's own test (site D): the same with `atGate("waited", ...)`, so that the unlock and the lock fall before the open's first hold and the open publishes B. When the open returns: `after(); c.lockWG.Wait()`. Assert the path is PB and the vault ID and slots are B's. Fails today: A's. The "waited" kind is added in step 1 of the build, where this test is first seen failing.
- Control: `seams.committed = func() { c.LockNow(ReasonManual) }` during an act that adds a slot; after the ceremony and `lockWG.Wait()`, the lock screen's slots include the new one. This is the one case in which the lock's refresh matters, since the act's own refresh found no handle (keys.go:812). A control of "lock, wait, the facts are the file's" would pass on a refresh that never ran.

**G4.**
- The race: `settingsHook`, once, fires inside `SetSettings(theme)`. It starts `OpenVaultFile(Y)` on a goroutine and waits for it to return, at most 300 ms. Assert, after both calls return: `SetSettings` returned nil, and `loadSettings(dir)` names Y and holds the theme; a fresh core on the same data folder opens Y. Fails today: the open saves Y, then `SetSettings` writes X over it. The hook stands before the write. A hook between the write and the rename would pass on today's code. Under the fix the wait always runs its 300 ms out, because the open's save waits for the writer lock that `SetSettings` holds while the hook runs; the test says so, so that the wait is not read as a hang.
- The Busy case, no seam: `OpenVaultFile(Y)` while the test holds Y; close the handle; `Reopen()`; `loadSettings(dir)` names Y and a fresh core opens Y. Fails today.
- A table: each of the six writers alone, the file equals memory afterwards. It catches a writer that bypasses the two functions.
- The existing tests that fail a save through the temp name must stay green.

**G5.** The setup of `TestACreationRacedByAnOpenArchiveIsRefused` (gaterace_test.go:187-262): an archive open, a lock, `goneAway`.
- `ImportFile` and `OpenVaultFile` of another path are refused `vault.archives_open`. Fails today: the first begins, the second returns nil.
- The same vault back: seed `c.owed`, put the file back, `OpenVaultFile` of the same path. The receipt is still owed and the archive still open. Fails today: cleared and closed.
- Another vault at the same path: B's bytes at A's path, the archive open. Refused `vault.archives_open`, nothing written, the receipt still owed. Fails today: nil, receipts cleared.
- A Busy in between: owed receipts, Busy (the test holds the file), release, `Reopen`. The receipts survive. Fails today.

**The family.**
- The archive's open: `seams.opened` calls `LockNow`; the open answers `vault.needs_unlock` and `c.archives` is empty. Fails today.
- The merge: `seams.converted` calls `LockNow`; `c.vault.incoming` is nil afterwards. Fails today.
- The unlock of another vault: an archive open under A and clean, a lock, B's bytes at A's path, then an unlock with B's password. Assert A's archive is closed: `len(c.archives) == 0`. Fails today: it stays open, since the unlock's publication has no reset for another vault (session.go:1272-1323). A seeded receipt proves nothing here. The unlock empties `c.owed` today too, whenever B's registry write succeeds, although no record matches (session.go:1321, :1335, :1411-1412, :1415-1418).
- The kept copy: a fixed clock; `c.retire(path, false)` of a junk file; hold the source with an exclusive handle; `c.retire(path, false)` again. The first copy still exists. Fails today. Windows only. `vaultPlace` must be false both times: with true, the first copy takes the damaged prefix and `.eks` (vaultfile.go:293-294), the second the other prefix and `.bin`, the names differ and today's remove deletes nothing. That `os.Stat` answers for a file held exclusively (vaultfile.go:281) is UNVERIFIED.

Must stay green: switchaudit_test.go:272 and :519 (generated-key memory across a Busy of the same vault), commitpoint_test.go, and the whole of gaterace_test.go and gaterace_review_test.go.

## 7. The build

0. Wait for the other team's work in keys.go and the frontend to land. This change touches keys.go only at `recordExport`, three lines.
1. The four seams and the "waited" kind, and every test of section 6, seen failing where it says so. No behaviour change. About 25 lines and about 650 lines of tests.
2. The open and the lock (session.go, vaultfile.go): `lostID`, `knownIDLocked`, `otherVaultLocked`, the two guards, `rev` and its six moves, `openHooks`, the stale rule for the three results, the two `failed` hooks, the two trailing holds deleted, the name resolved in the last hold, sites D, F and G. About 95 lines, as one step, because every part of it rewrites `openVaultFileGated`. Closes G2, G3, G5 and members 4, 5, 6, 7, 10, 11 and 12.
3. The settings (core.go, settings.go, session.go, vaultfile.go, keys.go, ops.go): `settingsMu`, the two functions, `saveSelection`, the `published` hook's use, the `Sync`, the lock times in one hold. About 75 lines. It needs step 2, which creates the hook. Closes G4 and members 1, 8 and 13.
4. The placement (vaultfile.go): `place`, `placeExclusiveRetrying`, the mapping, the rider. About 60 lines. Closes G1 and member 9.
5. The archive's open and the merge (archives.go, merge.go). About 15 lines. Closes members 2 and 3.
6. The documents. APP.md:1895-1903 reworded to what is now true: the placement refuses in the file system; an open that failed or bounced is not written over a fresher one, and a selection that ends late is not written over a later one. One sentence each at APP.md:260-266 and :1966. A paragraph in DESIGN.md. A dated DECISIONS entry that amends the sentence of 2026-11-30, names each identity, lists members 14 to 22 as left open, names the two things a page change would improve (Reopen's answer shown; a code of its own for an overtaken selection), and carries the four rulings.

Honest size: about 250 production lines across eight files (session.go, vaultfile.go, settings.go, core.go, keys.go, ops.go, archives.go, merge.go), about 25 more for the seams, and about 650 lines of tests in 23 tests. Step 3 needs step 2. Steps 4 and 5 need only step 1. They can land as one commit, or as four under one entry in the order 2, 3, 4, 5.

How it lands, as every core change does: built by agents; a security review by the stronger model, pointed at site A (the one function where three of the five meet) and at `commitSettings`; the outside audit before the commit, asked specifically whether any site can now drop a result that must survive a lock, whether a good result on the selected path can be refused as stale, and whether any path still writes settings outside the two functions; the gates; the DECISIONS entry. One hardware-free change: no card code is touched.

## 8. What was not chosen

- **A generation checked at every delayed result.** Three keys in practice; it drops a good result when two Reopens overlap; a wrong key is a new, silent bug.
- **A snapshot of fields in place of the counter.** A list to maintain, a blind spot, the same lost result.
- **The selected path compared with the one read at the first hold,** for a late selection. It leaves a false Busy after two clicks on a vault missing at start, and misses a vault installed at the unchanged path (site A; appendix 10).
- **Shutting everything else out while an open runs.** An unlock would be refused while an open of a dead network path hangs.
- **Counting archive opens in flight in the selectors' guards.** It refuses with no archive listed, and misses the open that ends after a lock.
- **Revision counters for settings.** Unneeded once memory is copied inside the writer lock.
- **`ReplaceFileW` or a side-rename.** Ruling 3.
- **The same vault at a new drive letter with archives open.** Needs page work; it can follow.
- **Checks at CreateArchive, DeleteArchive, receipts, the stale lock.** Unreachable by hand, or display only.

## 9. Appendix: every finding of the critic, and how it is resolved

**The gaps (the critic's section 1).**
- G1 real, only another process: agreed.
- G2 real in the code, not page-reachable as described: agreed and confirmed at Lock.svelte:631-639 and :1016-1022. Narrowed since by the check: no caller reaches it, and the two-click relative needs microseconds (appendix 10).
- G3 real, and the verifier's "no bump" wrong: agreed, session.go:565.
- G4 real with six writers, plus the Busy case nobody listed: agreed and confirmed at session.go:460-463 and :903-948. It is member 1.
- G5 "sequential, the most likely": corrected. The page disables the import and the in-place selection with any archive open (ImportDialog.svelte:241, :243), so only the same-path "Try again" is reachable by clicks. The critic's point that the guard is by path stands and is built (site A, step 7).

**Design ONE GENERATION (the critic's section 2).**
1. It drops a good result when two Reopens overlap: resolved. The counter never refuses a handle on the selected path, and it is captured after the wait (site A, steps 1, 4 and 7).
2. OpenVaultFile's Busy write left unguarded: resolved. The rule lives in `openVaultFileGated` for every gated caller.
3. G5 closed by path, not identity: resolved (site A, step 7).
4. The Busy-then-retry selection never saved: resolved. `published` runs at the Busy publication too, and `OpenVaultFile` saves on its Busy return (site B).
5. One generation is three keys, and the record's sentence cannot be made true: accepted. The counter serves one function, and ruling 1 asks the owner to amend the record.
6. The seam at the top of the loop lets a wrong implementation pass: resolved. One seam, after the last look and before the exclusive placement.
7. A writer that forgets to move the settings revision is skipped: resolved by having no such counter, and by the table test.
8. Counting `c.opening` refuses with no archive listed and misses the open after a lock: resolved by site J; `c.opening` is counted nowhere.
9. The page re-reads settings after a save, and a refused Reopen is never shown: confirmed at state.svelte.ts:1005-1011 and Lock.svelte:1017, :1022. The absence of an unhandled-rejection handler was not re-checked.

**Design LOCAL FIXES (the critic's section 3).**
1. The snapshot check on success has the same fault: resolved as above.
2. Its G4 test passes on today's code: resolved. The hook stands before the write, and the test also asserts the save's own result and field.
3. The snapshot's blind spot does not need another process: resolved. A counter, moved at the unlock's publication.
4. Reusing `busyID` touches the bookkeeping for generated keys: resolved by a separate `lostID`.
5. G5 by path; the Busy selection: resolved as above.
6. Its archive test lets an open land after a lock: resolved by site J.
7. It refuses the flush: the flush is built.

**What both missed (the critic's section 4).**
- M1, only a failure can be stale: adopted for the selected path. Across paths a success can be stale too, which the check showed (appendix 10, finding 1).
- M2, the Busy selection: adopted, saved at once.
- M3, the guard decided again from the handle: adopted. Its suggestion that the same vault at another path may then pass with archives open is not taken, since the page forbids it today.
- M4, an open that lands after a lock: adopted, keyed to the state and the vault ID and not to the Session pointer.
- M5, the G3 control: adopted.
- M6, exclude and not detect: weighed and not chosen (section 8).
- M7, the page's settings echo: recorded, not built. The page reads immediately before it writes (state.svelte.ts:1005-1006), so the window is two calls wide.
- M8, consent to replace is a boolean that names no vault: recorded, not built. The dialog is modal, so it is the API only.
- M9, the mutex rule is not what the code does: ruling 4.
- M10, the refusal after a key may have been written to a YubiKey: resolved in the main. `forgetEnrolled` drops the memory of the key at keys.go:2880, and a second attempt adopts the key it finds on the card with no second GENERATE (keys.go:1337-1340). `firstAdoptable` itself was not read.

**The file system (the critic's section 5).**
- What Go's source settles (the replacing rename, the share mode, the create mode): taken from the critic's reading; I did not read Go's source again.
- The four UNVERIFIED points on `MoveFileEx`: still UNVERIFIED, and said so in section 5.4.
- The rename's durability without write-through: recorded under ruling 3 (a), not built.
- A creation kept elsewhere that crashes leaves its staged file beside its destination (vaultfile.go:51-53): one line for the record.

**The size and the parts worth taking (the critic's sections 6 and 7).** The local design is the base and every part the critic names is in section 5. One departure: `commitSettings` no longer applies the whole copy to memory. The selection now moves settings memory inside the publication hold, outside the writer lock, so a whole-copy apply would put an old path back. The edit is applied twice and touches its own fields only.

**The critic's questions for the owner (its section 8).**
- An open that finishes after a lock: answered by APP.md:804-810.
- The same vault at another path: answered by the page.
- A Busy selection, when saved: at once.
- The mutex rule's wording: ruling 4.

**The outside auditor's second reading, checked.** Agreed: the five are real; a new counter apart from `madeEpoch`; the placement needs the file system; the settings need one writer; G5 needs an admission rule. Taken from it: the archive's open and the merge's store (it rated both high, and both are built), the kept copy `retire` can delete, the display name put back. Not taken: a generation that moves at a lock and at Close and is checked everywhere, which its own caveat about receipts argues against; its checks at CreateArchive, DeleteArchive, the presence pass and the folder scan.

## 10. Appendix: THE CHECK'S FINDINGS AND THEIR RESOLUTION

Each finding was checked by me at the lines it names. All three findings passed to the judge are right, and the document is corrected in place. One part of the first is wrong: the fix it proposes. The check's lower notes were checked the same way and are listed after.

**Finding 1 (medium, the design). "A handle on path is in hand, so nothing fresher exists" is false across paths.**

Right. `OpenVaultFile(Q)` stalls in `keystore.Open`. `OpenVaultFile(R)` publishes and saves R. Q's last hold passes `openRefusalLocked(Q)`: Locked, no ceremony, no pending touch, no archive (session.go:418-433). Q is then published over R (session.go:237-272) and saved (session.go:478-482). The page can reach it: `useInPlace` closes the dialog at ImportDialog.svelte:148 and awaits the call at :151, and `openImport` holds nothing back while a call runs (Lock.svelte:150-155). I did not trace whether another layer of the page blocks a second choice; that stays UNVERIFIED. The trigger is a file open that stalls for the seconds a second choice takes and then succeeds.

Corrected: section 1; section 3, member 5; sections 5.1 and 5.2; site A, steps 4 to 7; site D, step 4; site E; sections 5.5 and 5.7; "Answered by the evidence"; the tests of the late selection and of G3; ruling 1's wording; the build.

The fix as the check wrote it is not taken. It was: capture `path0` at the first hold, and refuse a gated success when `c.vault.rev != rev0 && !samePath(c.vault.path, path0)`. Two faults, both by reading:
- It refuses a good result that lands today. A vault missing at start leaves `c.vault.path` empty: a failed open writes nothing (session.go:232-235) and only the missing name is set (core.go:223-230, vaultfile.go:254-257). Two clicks on "Try again", which nothing holds back (Lock.svelte:631-639): the second bounces off the first one's handle and writes Busy first, which the check itself calls the usual order, and that write sets the path to P (session.go:218). The first click's success then finds the counter moved and the path different from the empty `path0`, and is refused. A false Busy stands where today the end is Locked (session.go:426, :263-270). The check's sentence "Same-path ... Try-again ... are unaffected" does not hold for this state, nor for any first selection asked twice.
- It misses a vault installed at the unchanged path. An import during the stalled open installs at the usual place and publishes through `openVaultFile` (vaultfile.go:626, :379; session.go:263). If the vault was already at the usual place, the path equals `path0`, the test passes, and Q is published over the vault just imported.

The rule built is site A, step 7: a gated success is refused as overtaken when something was published since its first hold and the path now selected is not its own. Same-path Reopen and "Try again", the two-Reopens control and the two-click case above all publish. The test the check asked for is in section 6, with one test for each fault.

One consequence the check's fix would not have had: a selection stalled across an unlock and a lock of the vault it would replace is dropped. Section 4 says so under "Answered by the evidence", with what to build if the owner strikes it.

**Finding 2 (medium, G2). G2 is reachable only through a test seam; the relative is backwards.**

Right, both parts.
- The gates: session.go:905, :186, :203 and :932, through `reopenRefusalLocked` (session.go:889-891), refuse a live ceremony and Unlocking. An import is a ceremony from vaultfile.go:568-570 to ceremony.go:360-361 and installs only at the usual place (vaultfile.go:626), in the data folder (core.go:75, :245). Both windows last one local file open or less. "A caller of the API, or a page out of step with the core" was wrong.
- One thing the check did not weigh, and I add: a creation can name the vault's own place elsewhere (keys.go:2809-2812). It begins only from None (keys.go:2925), where the page calls `OpenVaultFile` and not `Reopen`. That leaves a caller of the API on a medium where one failing open outlasts a whole creation. It does not change the verdict.
- The relative: `keystore.Open` takes the claim before it reads (keystore/file.go:170-179), so during a slow open the second click's Busy lands first and the first open's Locked is written over it through session.go:426. The wrong order needs microseconds.

Corrected: section 1; the table's G2 row; section 2, G2; section 3, member 12 (it was row 7, and is ranked lower now); section 5.5; appendix 9.

**Finding 3 (medium, the tests). "No receipt is owed afterwards. Fails today" passes today.**

Right. `publishUnlockedLocked` calls `settleAfterUnlockLocked` (session.go:1321), which calls `applyOwedLocked` (session.go:1335). That empties `c.owed` before the registry write (session.go:1411-1412) and puts the receipts back only when the write fails (session.go:1436-1441); a receipt that matches no record changes nothing and is gone (session.go:1415-1418). Corrected in section 6: the test asserts that A's clean archive is closed after the unlock, which fails today because session.go:1272-1323 has no reset for another vault.

**The check's lower notes.**

- G3's interleaving omitted what holds `afterLock` back: right (session.go:1042-1052). Step 3 added. With finding 1's rule the interleaving is now refused at the open, and site D covers the rest.
- G4, memory regresses too: right (settings.go:282). Step 3 of the interleaving and site I, point 2, say so.
- G5, a second door through `Reopen` from Locked: right (gaterace_test.go:76-91). Added to G5's likelihood.
- D2, step 4 swapped true errors for a false code: right. Site A, step 6: a failure returns its own error whenever it arrives, and only its write is skipped when stale. A stale Busy is still refused as overtaken, because its publication is the write.
- D3, the new refusal after Reopen is invisible on the Busy and Broken cards: right (Lock.svelte:1017, :1022). Said in section 5.5 and named for the entry in step 6.
- D4, site J did not say where the archive is closed: right. Site J now releases the mutex first, as archives.go:859-860 does, and names the operations' open (archives.go:1107-1122); so does "Answered by the evidence".
- D5, ruling 1 contradicted site J: right. It reads "an open archive" now.
- T2, the kept-copy test fails today only with `retire(path, false)`: right (vaultfile.go:288-294, :305). Specified.
- The G4 race test's 300 ms: said in the test.
- B1, the build's steps were not independent: right. Old steps 2 and 3 are one step, and the order is stated.
- The four rows of the sweep the design neither closed nor listed: added as members 19 to 22, left open.
- "The counter's job is smaller than the judge says": superseded by finding 1. Its job is larger: two results, in one function.

Found wrong in the check: the fix of finding 1, as above, and one citation (ImportDialog.svelte:146-150 is :145-155, the close at :148 and the await at :151). Nothing else.
