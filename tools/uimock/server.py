"""A stand-in for the Wails backend so the built page can be exercised in a
browser: serves frontend/dist and answers POST /wails/runtime with canned
data. POST /mock/state replaces parts of the state from the outside.

Tours. tools/uimock/cdp.mjs is the headless Edge driver for this mock: it
shoots the page at the native 125 % scale with the scrollbars shown
(headless Edge's own bar; whether WebView2 lays out and draws the same is
for a screenshot of the real window to confirm), starts its own copy of
this server on a port the tour owns (never the default 8125 below), and
reads the device pixels back. tools/uimock/shoot.mjs is a small tour on
it, and README.md beside them says how to run one.

Events. The runtime has no socket here, so the mock queues what the core
would emit and the page drains it. GET /mock/events returns the queue and
empties it; paste this into the page once to have it dispatch them:

    setInterval(async () => {
      for (const e of await (await fetch("/mock/events")).json())
        window._wails.dispatchWailsEvent(e);
    }, 200);

That is what makes an operation visible: an add, a replace or an extract
here runs for a few seconds, ticking op.progress by bytes the way the core
does, and publishes nothing until it commits at its end (APP.md 2.3) -
but for an AddFiles, which commits each file but the last at a checkpoint
as the next begins, archive.changed between two op.progress, so the list
fills as it goes (ruled 2026-11-03).
POST /mock/preview {"name": "reclaim"} plays the in-place compaction the
core runs itself after a commit whose plan would give enough of the tail
back (APP.md 2.3, FORMAT.md R40) - the strip's *Reclaiming space*,
cancellable, the space back on the status line and "Reclaimed 2.9 GB in
Photos 2024" said when it ends.

Unused space (APP.md 6; the reclaim study's ruling of 2026-11-03). The
open archive's figures - ArchiveStat and its list row's Reclaim
{back, move, complete, atSeq} and CompactNeeds - are staged with
POST /mock/preview {"name": "space", "figure": F}, F one of SPACE_FIGURES:
"some" (2.9 GB unused of 48 GB, all of it back, about 11 GB to move; the
default), "split" (3.1 GB of 8.3 GB, 1.2 GB back in place), "compactOnly"
(2.9 GB that no move gives back), "incomplete" (a plan cut short),
"pending" (no plan yet), "under" (40 MiB) and "none" (0), each a commit
of the archive. The row of a closed archive carries none.
{"name": "reclaimSpace", "seconds": 20, "at": 0.38} is
the user's *Reclaim space* (Archives.ReclaimSpace, which the page calls
too): a requested run moving the figure's Move, its Returned growing as
it goes, the figure's Back given back at its end, and part of it at a
Cancel; "at" starts it that far through, for a shot of a run part way
("Reclaiming space · 4.5 GB of 11 GB moved · 1.1 GB back so far"). POST /mock/state {"compactRoom": 12000000000} makes Compact
refuse archive.compact_no_space with Needed, Free and Volume whenever the
drive's free bytes are under what the fresh copy needs.

An archive's lifetime (APP.md 2.3, ruled 2026-09-10) is played too: the
page's Archives.Open mounts one archive and mints a preview token; every
Archive-service method answers archive.not_open for an archive that is not
mounted, and the preview URL - served by this mock at /p/<token>/<id> -
answers 404 the moment the token is gone. Archives.Leave unmounts at once
and leaves the archive DRAINING while one of its own operations still runs
(the row keeps open: true until it ends, then archives.changed with open:
false); Archives.Close is the kill switch and cancels that operation.

The drag out of the window (APP.md 3, ruled 2026-09-10/11) is played as
far as a browser can play it: Shell.DragOut answers a fake dragout
operation labelled *Dragging N items* while it hovers and *Extracting N items* from
the drop on - the label alone while
it hovers, then the byte bar with Cancel while it stages, then that bar
standing full while the target copies inside its own Drop - and ends moved
when the fake DoDragDrop returns, which is when the call answers.
POST /mock/state {"drag": {"skip": true}} is the target answering Skip to
its own conflict dialog: no effect, and the operation ends cancelled with
the strip going at once (the drag that hung before the drop was made
synchronous). POST /mock/state
{"drag": {"selfDrop": true}} makes the next drag a self-drop - the call
answers selfDrop with nothing extracted, and the page performs the Move of
the ids it kept in flight when the WebView's drop lands on a folder row
(dispatch a drop event on one, since a native drag cannot run here: the
page tells its own drop by the names it carries, one File per dragged
record, so build the event's dataTransfer with a File of each selected
row's name - a drop of other names is Explorer's and stays an add) - and
{"drag": {"fail": "file.name_refused"}} fails the extraction half-way
through the preparing phase, which fails the drop's request (dragResult
failed).

The close question (APP.md 2.4, ruled 2026-09-13) is played too: POST
/mock/preview {"name": "close"} queues the shell.close the shell emits when
it has cancelled a window close, so the page shows its close question here;
Shell.CloseDecided records the answer in state["closeDecided"] and, with
remember, writes closeAction into the settings the page reads back.

Opening an archive from Explorer (APP.md 14) is played the same way: POST
/mock/preview {"name": "open", "path": "D:/Archives/Holiday 2024.efd"} - or
"paths" for several, the first opened and the rest counted - queues the
shell.open a second launch emits. The launch's own argument, which the page
asks for at boot rather than hearing, is staged with POST /mock/state
{"pendingOpen": {"seq": 1, "path": "...", "rest": []}} and then a reload.

Archives.OpenPath answers as the core does, as far as a mock without
envelopes can: a path a record carries opens that archive; a path whose
leaf a record carries at another folder opens it and moves the record
(relocated, the write Locate... makes); any other .efd is
archive.key_not_in_vault, since its keys are somewhere else; anything that
is not an .efd is archive.not_an_archive; and a locked vault answers
vault.needs_unlock, which sends the page to the lock scene with the path
kept.

The tray's Unlock... (APP.md 2.4, ruled 2026-10-17) is played as the shell
plays it: POST /mock/preview {"name": "unlock"} begins the ceremony the way
the tray's firstItem does - the YubiKey where the vault has one, else its
password - and then queues the shell.unlock, so the page shows its lock
scene with the ceremony already running - over an open archive too.

An unlock begun from the page (Vault.BeginUnlock: the rest panel's buttons,
or an explicit Unlock - the banner's, the foot's, an Explorer open's, which
begin it at once, APP.md 6, ruled 2026-10-17) is parked at its opening
step: WaitingForKey under the method named, or, with a touch pending, the
touch it picks up. Nothing moves on from there - the stage's other moments
are the PREVIEWS below - and Vault.CancelUnlock ends it cancelled, back at
Locked.

The first way in's ceremonies are played (APP.md 6, ruled 2026-10-17):
Create vault, Restore from a backup and Finish setting up run their steps
- the backup's recovery key first, then the chosen password's Choose
prompt, then the YubiKey's timed steps - and land the vault. The page
answers a prompt over the raw channel, which a browser lacks: the page is
served with a shim that posts each "secret ..." line to /mock/secret, so
the password typed in the dialog answers the Choose prompt from the page
and the next step follows. POST /mock/state {"refuseChosen": true} has the
next chosen password refused once (vault.password_short), the prompt left
standing for the panel's password step to ask. Start from first run with POST /mock/state
{"vault": {"state": "none"}} and a reload. The cards open with the password
with every YubiKey ticked (ruled 2026-12-06), so a YubiKey chosen asks the
Choose prompt before its key steps unless the tick was taken off; the vault
lands with the switch as sent, and the Vault page's row reads it. It lands
with its own unlock methods, not the staged ones: the first way in and the
recovery key (a finished setup keeps the vault's recovery keys), a YubiKey
left unnamed named after its serial, "YubiKey 18270541", as the core names
it (vaultfile.go firstWayIn, keys.go keyName), and its touch says that name.
A create that lands sends its end in the core's order (ruled 2026-12-10,
the line after a creation): the status that says Unlocked first (keys.go
enterCreated), then the recovery key's event, then that step again as the
ceremony's final event and a last status with no ceremony on it
(ceremony.go finish); so the lock screen at the first lock after it shows
what the app would.

A create's or a finish-setup's run past its YubiKey's touch is played as
events, not posted as a state, since the green holds through what follows
a touch only for a page that saw the touch (APP.md 6, ruled 2026-10-17):
POST /mock/preview {"name": "lock", "scene": "create_deriving"} - or
"create_done", "setup_deriving", "setup_done" (LOCK_SCENES) - with the
page on the lock screen.

The ceremony in a dialog (APP.md 6, 13; ruled 2026-10-17) is played on an
unlocked vault. The Vault page's acts - Keys.BeginEnroll, RemoveSlot,
RotateNow, ExportBackup, RevealRecoveryKey, SetEntangled,
ChangeEntangledPassword, ReplaceRecoveryKeys - and the import's proof,
Vault.InspectRecords, park their ceremony at the proof's opening wait
(begin_act) with what the page asked of them (the re-key, the backup's
path, the recovery-key switch), so the page's own buttons open the
dialog's panel; Vault.CancelUnlock, the panel's Cancel, ends it cancelled
with the vault still unlocked. A second act is refused while the first
has not ended (ceremony.in_progress), as the core refuses it. Each moment
after that is a scene, queued as the core's events a step apart, with the
page on the Vault page: POST /mock/preview {"name": "dialog", "scene":
"pin"} - or "touch", "swap", "new_key", "last_try", "blocked", "done",
"timeout"... (the list is DIALOG_SCENES; an unknown scene answers with
the names) - and "kind" for another act than the one parked ("enroll",
"remove", "rotate", "export", "reveal", "entangle", "password",
"replace", or "records" with the import dialog open on its proof and
Continue pressed). {"scene": "end"} ends what a scene left.

Add an unlock method... (ruled 2026-11-06). Its proof offers Use recovery
key instead wherever the YubiKey's way waits on the user, but only for an
enrolment the page itself began (the page records the act), so stage it by
opening Add an unlock method... from the page and pressing Add first, then
play "insert", "pin", "wrong_pin", "last_try" (the bar's own button),
"no_match", "blocked" or "blocked_last" (Use recovery key in the foot, the
bar naming the way out) or "password_again" (the vault's password asked
alone after a wrong one, the switch under it) over it; played with "kind"
"remove" (or any other act) the same scenes offer no switch. The proof's
PIN is merged with the vault's password
while the password with every YubiKey is on, as staged; the PIN alone is
POST /mock/state {"entangled": {"on": false}, "vault": {"entangled":
false}} and a reload. The second half asks the new YubiKey's PIN alone
("new_pin", after the reader was seen empty, the order that drew a password
field there before). A YubiKey that already unlocks the vault is refused on
insertion, as a wait (keys.go enrollOnce): "already" is the proving
YubiKey put back after it was pulled, "already_other" another of the
vault's, "already_pin" the first then the new YubiKey's PIN; the knob
"already" (a label, or true for the first YubiKey staged) puts that wait
before the new YubiKey in any scene that reaches it ("new_key", "new_pin",
"new_touch", "done", "mgmt_key"), and POST /mock/state {"enrolAlready":
true} does the same in the second half the recovery-key proof plays
(play_on), as the core does with a YubiKey of the vault left in. The
Unlock method list has no Password on a vault with a YubiKey, as staged;
the list of a vault without one is POST /mock/state {"vault":
{"hasHardwareSlot": false}} and a reload.

The dialog's Start again (ruled 2026-10-17) calls again the act the page
began, which parks again at the opening wait (begin_act): it is offered
only for an act the page itself began, so stage it by opening the act
from the page's own button first (Add an unlock method... then Add), then
the "timeout" or "failed" scene, then press Start again. A scene played
with no act begun shows Close alone, as an act the page cannot repeat.

The acts that re-key the vault (ruled 2026-10-27; the design is
docs/research/vmk-rotation.md, 2.5 and 3.10). A scene played over a
parked act carries what the act was begun with - its re-key, the YubiKey
a re-keying removal does not ask for ("without"), its backup - and its
Done ends the act as the core's does: the commit's phase, and the
backup's when one was asked for, before it; the act given to the staged
vault (the way in added or removed, the password's switch moved, the
recovery keys replaced) and the cards' Remove... read again; "after" read
from the vault so left, so the end's follow-up is the one the core would
lead to; the backups card's facts moved. Turning the password on or off
is such an act: the switch moves only at its Done. Knobs on the scene
override what the act gave: "rekey", "without" and "keepCount" ride every
event, "phase" the last, and "backedUp", "backupError", "retireError" and
"retireRemnant" the end:

    POST /mock/preview {"name": "dialog", "scene": "proof_done", "kind": "remove", "rekey": true}
    POST /mock/preview {"name": "dialog", "scene": "proof_done", "backupError": "file.exists"}
    POST /mock/preview {"name": "dialog", "scene": "deriving", "phase": "commit"}

"choose_on" plays turning the password on (the proof, the chosen
password, the commit, Done) and "replaced" a replacement's end with its
receipt. The replacement itself is played, not staged: {"name":
"dialog", "scene": "replace", "keys": 2} plays the proof's touch, then
shows each new recovery key at keep_key and waits for the page's Next
recovery key, then waits at confirm for its Replace recovery keys, then
commits and ends ("cancel_at": 1, or "confirm", cancels there; "fail":
"conflict" or "indeterminate" ends it Failed after the confirm with the
vault Broken, and "landed": true gives the vault the new keys first). A
proof by recovery key - Add an unlock method...'s Use recovery key
instead, the removal of the vault's only YubiKey with a re-key, any act
of a vault of recovery keys alone - parks at the recovery prompt and
plays on once the page answers it, through the act's Done.

The retirement's barrier (2.4): POST /mock/state {"retire_owed": true}, or
"retire_owed" beside any preview, a lock screen's or a dialog's, stages a
vault file that still holds a change's earlier state after its clearing
failed: the status carries retireOwed and the warning vault.retire_owed,
and the held calls - Archives.Create, RotateKey, Forget, Restore and
Delete, Vault.MergeRecords and InspectRecords, Keys.ExportBackup and every
Keys act but the reveal - answer vault.retire_owed while the content
calls go on. "owed" is a file that owes with no failed attempt (no
warning) and "lands" one whose next attempt succeeds: either is cleared
by the next held call, which goes on. A played end with "retireError"
leaves the vault owed, as the core's does. POST /mock/preview {"name":
"setup_needed_on"} is a vault left with recovery keys alone and its
password on, whose Finish setting up the core refuses at once
(vault.setup_password_on).

The backup line (APP.md 13, direction 9) is Vault.BackupStatus, answered
from state["backup"] as the core answers it: "at" is the last backup's
Unix seconds (0 for never) and Vault.LastExportAt answers the same "at", so
one knob words the Vault page's line and the delete dialog's sentence
alike; "archives", "missing" and "rekeyed" are the counts ("rekeyed" is
archives the backup holds with an older key, each counted once), and
they read 0 while the vault is not unlocked or is tampered, as the core's
do (only an unlocked registry is read). The staged default is behind - a
backup 22 days old that lacks 2 of 4 archives (the list's records not
forgotten). The poster computes "at"
from its own clock (the mock's NOW is its start, close enough):

    never:   POST /mock/state {"backup": {"at": 0, "archives": 4, "missing": 4, "rekeyed": 0}}
    behind:  POST /mock/state {"backup": {"at": <now - 1900000>, "archives": 4, "missing": 2, "rekeyed": 0}}
    re-key:  POST /mock/state {"backup": {"at": <now - 1900000>, "archives": 4, "missing": 0, "rekeyed": 1}}
    current: POST /mock/state {"backup": {"at": <now - 432000>, "archives": 4, "missing": 0, "rekeyed": 0}}

"vaultRekeyed" and "keysReplaced" (false by default) say the vault was
re-keyed, or its recovery keys all replaced, after that backup; they too
read false while the vault is not unlocked, or with no backup recorded:

    re-keyed:  POST /mock/state {"backup": {"at": <now - 432000>, "missing": 0, "vaultRekeyed": true}}
    replaced:  POST /mock/state {"backup": {"at": <now - 432000>, "missing": 0, "vaultRekeyed": true, "keysReplaced": true}}

Vault.InspectFile answers "rekeyed" from POST /mock/state {"fileRekeyed":
true} (false by default): the file is this vault's at a key it has since
replaced; and "vaultMatches" from {"fileMatches": false} (true by default):
the file is a backup of another vault.

The Archive page's copy_mismatch note (the fingerprint names this copy):
POST /mock/state {"stat": {"copyMismatch": true}} before the archive is
opened.

Each is a merge into the dict, so a line may name only what it moves. The
page reads the line when it draws the Vault page: stage, then reload or
navigate there.

The archives open in this process are named on the status (VaultStatus
"opened", APP.md 2.3): [{id, name}] by name, derived here from the
archives marked open - the mounted one and any still draining - so the
lock screen's and the banners' "Photos 2024 is still open" follow
Archives.Open, Leave and Close. Stage one open while locked by opening it
from the page and then {"vault": {"state": "locked"}} (an archive opened
stays open after a lock), or with {"archives": ...} carrying "open": true.
POST /mock/state {"openNames": ["Photos 2024", "Family videos"]} makes
exactly the archives named open (the page's mounted one stays mounted only
if named) and announces it, so two left open is one line:

    one, lock screen / Archives page:  {"vault": {"state": "locked"}, "openNames": ["Photos 2024"]}
    two:                               {"vault": {"state": "locked"}, "openNames": ["Photos 2024", "Family videos"]}
    the Archive page, locked:          open Photos 2024 from the page, then {"vault": {"state": "locked"}}
                                       (add "openNames": [..., "Family videos"] for a second beside it)

Archives.Close and Archives.CloseAll (the banners' *Close archive* / *Close
all*, the lock screen's *Close it* / *Close them*) close as the core does and
announce archives.changed and the status. Vault.Lock locks an unlocked vault
and announces it - the foot's *Lock now*, and the Tampered banner's *Replace
with a copy...* on a page, which locks and lets the lock screen open its
import dialog.

The Tampered state (APP.md 13, direction 9): the banner stands above the
lock screen's panel and first on every page while VaultStatus.tampered or the
vault.tampered warning (the page's one predicate, store.tampered):

    locked:    {"vault": {"state": "locked", "tampered": true, "tamperedReason": "vault.tampered_hash", "warnings": ["vault.tampered"]}}
    unlocked:  {"vault": {"state": "unlocked", "tampered": true, "tamperedReason": "vault.tampered_hash", "warnings": ["vault.tampered"]}}
    cleared:   {"vault": {"tampered": false, "tamperedReason": "", "warnings": []}}
    after a lock (the core's lock clears the fact, keeps the warning):
               {"vault": {"state": "locked", "tampered": false, "tamperedReason": "", "warnings": ["vault.tampered"]}}

then a reload; its Why? opens the "Why changes are off" dialog.

The boot failure (APP.md 2.4, direction 9): POST /mock/state
{"failNext": {"vault_status": "internal"}} and a reload refuse the page's
first Status once, so the boot shows its failure with Retry; Retry asks
again and draws. Shell.OpenDataFolder - the failure's Open data folder -
answers None and counts the asks in state["dataFolderOpened"]; POST
/mock/state {"failNext": {"open_data_folder": "io"}} refuses the next one
as a file manager that would not start.

Paste (APP.md 3 Shell.ClipboardFiles, 6; ruled 2026-10-26): the shell
reads the files a copy or a cut in Explorer left on the Windows clipboard,
which a browser cannot, so the mock answers Shell.ClipboardFiles from
state["clipboard"] - {"files": [{"path", "isDir"}], "move": false}, empty
by default, which is the greyed "Nothing to paste". Stage a copy with

    POST /mock/state {"clipboard": {"files": [{"path": "D:/Pictures/IMG_0001.HEIC", "isDir": false},
                                              {"path": "D:/Pictures/2024", "isDir": true}], "move": false}}

and a cut with "move": true (the item's caption says the originals stay);
{"clipboard": {"files": []}} empties it again. Nothing is stat'ed here:
the files are answered as staged, and the add they lead to runs as a
drop's does. POST /mock/state {"failNext": {"clipboard_files": "io"}}
refuses the next read as a clipboard another process held past the
shell's retries.

A paste, staged: open an archive (Photos 2024), stage the clipboard, then
either right-click the file list's blank area - the menu reads the
clipboard as it opens, *Paste  Ctrl+V* first - and take *Paste*, or press
Ctrl+V with the focus on the list (not in a field). Either runs the add a
drop runs, into the folder shown: CheckNames, AddFiles for the files and
AddFolder for each folder, a few seconds on the foot, then the done line.
To reach the collisions dialog, stage a name already in the folder shown
(Photos 2024's root holds IMG_7201.HEIC and the folder 2024):

    POST /mock/state {"clipboard": {"files": [{"path": "D:/Pictures/IMG_7201.HEIC", "isDir": false},
                                              {"path": "D:/Pictures/new-notes.txt", "isDir": false}], "move": false}}

With the clipboard empty, the menu's *Paste* is greyed with "Nothing to
paste" and Ctrl+V raises the info notice "Nothing to paste. Copy files in
Explorer first." A cut ("move": true) is added as copied, exactly as a
copy is: nothing here or in the core deletes the originals, and only the
menu item's caption tells the two apart. While the archive drains after
its Close the item is greyed with the closing reason and Ctrl+V does
nothing; with the vault locked a paste runs as a drop does.

Status's home and its ending (direction 4, phase 3). A Compact ends with
its OpView.returned set to what it gave back - the staged archive's unused
space, so Compact of Photos 2024 ends "Compacted Photos 2024: 2.9 GB given
back" (3.1e9 bytes) and one with none ends with 0 - and the archive's
storedSize and freeSpace follow. A reclaim's returned is as before.

Archives.CheckFiles() - *Find missing files* - answers once its pass has
ended with the core's CheckReport, {"probed": n, "missing": m}: the records
not forgotten on a local fixed path (a drive letter here; the UNC and
/Volumes paths are never probed) and those of them carrying the
archive.file_missing note. The staged list answers {"probed": 3,
"missing": 1} (Passport scans). It takes 0.8 s, so the busy state shows:

    slower:        POST /mock/state {"checkSeconds": 3}
    all present:   POST /mock/state {"archives": <the list with no "note">}
    refused once:  POST /mock/state {"failNext": {"check_files": "io"}}
    locked:        answers vault.needs_unlock

Two operations at once, for the foot's flyout and its "+1": with the vault
unlocked, POST /mock/preview {"name": "ops", "count": 2} starts an add of
three files on Family videos - left draining, as a page left mid-add is -
and a Compact of Photos 2024, each running 12 s ("seconds" moves it);
"count": 3 adds a Verify of Tax returns, and "add", "compact", "verify"
take other archive ids. The answer is the ops' ids. Any op's Cancel is
archive.CancelOp as ever, and it ends the op with op.cancelled here
whatever its kind (whether a row offers Cancel or "Runs to the end" is the
page's); the same two by
hand are Add files... on one archive's page, Back, then Compact... on
another row of the Archives page.

The foot's endings (direction 4, phase 3) - the done line - follow from
these and three more knobs:

    add with trouble:  POST /mock/state {"addFails": {"thumbs.db": "io"},
                       "pickFiles": ["D:/Pictures/a.jpg", "D:/Pictures/b.jpg",
                       "D:/Pictures/thumbs.db", "D:/Pictures/desktop.ini"]}, then Add
                       files... - every add reports one FileOutcome per source, and a
                       source whose leaf addFails names fails with that code
    a stopped extract: the foot's Cancel during an extract; the op ends
                       op.cancelled with the files written before it as
                       "extracted" outcomes, as the core's does
    the backup's path: POST /mock/state {"savePath": "E:/backup.eks"} - what
                       every save dialog answers (Export backup..., New archive...)
    a slow open:       POST /mock/state {"openSeconds": 3} - Archives.Open answers
                       that late, for the pending ring on Open from the list
    a long extract:    POST /mock/state {"extractSeconds": 200} - every Extract
                       runs that long (4 s by default); an op of more than 12 s
                       ticks twice a second, so the foot's "about 4 min left"
                       shows once 3 s of it have passed
    a long add:        POST /mock/state {"addSeconds": 120} - every AddFiles and
                       AddFolder runs that long (4 s by default), for the busy
                       archive (APP.md 6): its greyed commands, the veil over a
                       busy list, the busy callout, Delete archive... stopping it
    an add's plan:     POST /mock/state {"planSeconds": 6} - every add says
                       nothing for that long first (no op.progress), as the
                       core's add says nothing until its plan is made - for a
                       folder, once its whole tree is walked; the page holds
                       the id AddFiles answered as starting meanwhile
    a backup saved:    the export's "done" scene sets backup.at to now (and
                       missing and rekeyed to 0), as the core's export records
                       it, so the Backups card follows
    a picked folder:   POST /mock/state {"pickFolder": "D:/Pictures/2024"} - what
                       every folder picker answers (Add folder..., Extract's Browse);
                       a folder named like one already shown meets it as a merge in
                       the add collisions (direction 7). null restores D:/Pictures

The Archive page's View > Preview pane (Settings.previewPane, direction 3,
phase 4a) is a setting like the theme: true by default, and Settings.Set
- the page's own choice - writes it into the settings Settings.Get reads
back. Stage it off with POST /mock/state {"settings": {"previewPane": false}}
(a merge, so the other settings stay) and a reload; {"previewPane": true}
puts it back. Archive.PreviewText, for the pane and the viewer alike,
answers state["text"] - {"text": {"text": "...", "truncated": true}} stages
a cut one. The tray's running line (direction 10) is the shell's and has
no stand-in here. A Settings.Set that gives the vault a new displayName
(the Vault page's Rename...) moves the status's name too and emits
vault.state, as the core's SetSettings does (APP.md 3, Settings).

The lock times are the vault's, as in the core (APP.md 3, Settings; ruled
2026-10-19): Settings.Get answers idleMinutes and absoluteMinutes 0 and
timeoutsFromVault false while the vault is not unlocked - the Vault page's
selects then read "Unlock to see" - and Settings.Set writes them only from
a struct carrying timeoutsFromVault true while unlocked. The values stand
in state["settings"]; stage them with {"settings": {"idleMinutes": 15}}.
Three knobs for the choices that apply at once (direction 10):

    a slow write:      POST /mock/state {"settingsSeconds": 3} - every
                       Settings.Set answers that late, for the pending ring
                       on the select or the toggle that made it
    refused once:      POST /mock/state {"failNext": {"settings_set": "io"}} -
                       the next Settings.Set is refused with that code, the
                       code's line under the control and the old value back
    a test parked:     Keys.VerifyBackup - the Vault page's *Test that a backup
                       opens...* with the vault locked, or the lock screen's -
                       parks a "verify" ceremony at its recovery-key prompt on
                       the stage, the vault Unlocking while it runs; the
                       stage's Cancel ends it (Vault.CancelUnlock)

Vault.Activity moves locksAt to now plus the idle minutes and emits the
status while unlocked, as the core's grant does: the last minute's Stay
unlocked is staged with {"vault": {"locksAt": <now + 45>}} and undone by
any press the page reports, as in the app.

Switch to a YubiKey... (ruled 2026-11-07; APP.md 13). The vault's shape is
staged with POST /mock/preview {"name": "vaultShape", "shape": S} and then
a reload, S one of VAULT_SHAPES: "password" (a standalone password and one
recovery key, its switch off), "password_on" (the same with the switch left
on, as a vault made before option A could be), "password_two_recovery" (two
recovery keys, for the plural), "two_passwords" (two passwords and a
recovery key: the command greyed), "recovery_only" and "recovery_only_on"
(two recovery keys alone, the switch off or on: option A's bar in Add an
unlock method... with Password chosen, and the row's lines), "yubikeys" (the
staged default). Each leaves the vault unlocked, its cards' Remove... and the
row's facts read again (slot_facts), and Keys.EntangledState answers as the
core does: hasHardware, hasStandalone, and on an unlocked vault with a
standalone password canSwitch or switchReason (vault.tampered,
vault.no_recovery_slot, vault.slot_policy, in that order).

Keys.BeginSwitchToToken(label, keepPassword, rekey, withRecoveryKey) is
refused as the core refuses it before any card work (params for a recovery
key with the same words; vault.tampered; vault.slot_not_found,
vault.no_recovery_slot, vault.slot_policy; vault.needs_unlock;
ceremony.in_progress; the barrier) and is otherwise played through the
page's own answers (play_switch): the proof - the vault's password, or with
withRecoveryKey the recovery key's cells - then, with a new password, the
chosen one typed twice, then the new YubiKey's wait, its PIN (any), its
touch, the commit's phase and Done, the staged vault given the trade (the
password's card gone, the YubiKey's added, the switch on) and After read
from it. Every event carries keepPassword and rekey; no backup is ever
asked or taken. The knob POST /mock/state {"switchPlay": {...}} steers the
next acts until it is cleared with {"switchPlay": null}:

    "wrongPassword": true   the first password is refused (vault.auth) and
                            asked again on the same step
    "generate": true        a key is made on the YubiKey after its PIN, so
                            the PIN carries willGenerate (the made-key line
                            under its lead, FORMAT Revision 3), every state
                            after it carries generated, and a Cancel from
                            there ends on the end that says so
    "card": "blocked"       the new YubiKey's PIN is blocked: the act stands
                            at Blocked with token.pin_blocked and the prompt
                            "another"; Use another YubiKey waits for that
                            YubiKey to leave (the swap naming it), then the
                            next one passes
    "card": "proof" | "not_usable"
                            the same at Failed with token.proof (after a key
                            was made and touched) or token.not_usable
    "card": "full" | "full_fixed"
                            a YubiKey with no free slot of 9d and 82 to 95:
                            refused as it is read, before any PIN (Amendment
                            A of FORMAT Revision 3, keys.go keyToEnroll), at
                            Failed with token.no_empty_slot (firmware 5.7 or
                            later) or token.no_empty_slot_fixed (older)
    "card": "cannot_make" | "unusable"
                            the PIN asked with willGenerate, then the
                            YubiKey refuses to make the key, or makes one
                            that reads back unusable (generated: the key
                            stays), at Failed with token.cannot_make
    "touch": "timeout"      the YubiKey stops waiting at its touch: Failed
                            with token.touch, nothing committed (with
                            "generate", the key made is left on the card)
    "fail": "io"            the commit fails with that code: Failed, with
                            Start again (vault.indeterminate or
                            vault.conflict: the outcome unknown)
    "retireError": "io"     Done, the retirement owed (the house's bar)

The page's Add an unlock method... with YubiKey chosen on a password vault
opens the switch's form (no Keys call), and with Password chosen on
"recovery_only" or "recovery_only_on" draws option A's bar. Keys.BeginEnroll
for a YubiKey on a vault with a standalone password is refused
vault.slot_policy before anything is asked, as the core refuses it; a
password added to a vault of recovery keys alone turns the switch off at
its Done, in the same commit as the core's AddSlot.

The owner's rulings of 2026-11-29. A recovery key's name is optional:
Keys.BeginEnroll("recovery", "", ...) is admitted and the key added is
named "Recovery key", as the core names it. Keys.BeginRename(recipientID,
label, withRecoveryKey) is an act like the others (begin_act "rename"),
refused as the core refuses it before its ceremony: params for a label over
120 characters, a password's card, a YubiKey's default asked with the
recovery key, or a name equal to the one the method has ("" on a recovery
key already called "Recovery key" among them); vault.slot_not_found;
vault.tampered. Admitted, it parks at the proof's wait as every act does;
a YubiKey renamed to its default ("" for a YubiKey) waits for that YubiKey
alone, its name on every event as insertLabel and on the proof's chip, and
"no_match" over it is another YubiKey of the vault (token.no_key). Played
through "proof_done" its Done carries the new name as slotLabel - the
default is "Recovery key", or for a YubiKey "YubiKey <a serial>" made from
its recipient ID here, since no card is read - and the card takes it; the
page closes its dialog and says "Renamed to ..." in the foot. "failed"
over it is a failure with Start again, and "retireError" an end that
stands on its dialog with the house's bar:

    POST /mock/preview {"name": "dialog", "scene": "proof_done"}            (over a parked rename)
    POST /mock/preview {"name": "dialog", "scene": "failed"}
    POST /mock/preview {"name": "dialog", "scene": "no_match"}              (another YubiKey, a default's)

Every act whose proof would be a YubiKey's takes the recovery key's proof
(withRecoveryKey, the bound call's last argument; ruled 2026-11-29): Use
recovery key instead on its proof begins it again with it, which parks at
the recovery prompt and plays on once the page answers it (play_on), a
replacement through its keys shown one after another (replace_scene), the
records import's inspection to its list (the import dialog passes the
switch: open it, press Continue, then play "pin" with "kind" "records").
It is refused vault.no_recovery_slot on a vault with no recovery key. The
reveal never takes it: refused params before anything else, as the core
refuses it (keys.go RevealRecoveryKey; a showing is a protector's, DESIGN
5), so its proof offers no switch at any view ("pin" with "kind"
"reveal" over Show recovery key...). "five_recovery" among VAULT_SHAPES is a YubiKey and five
recovery keys, for the lock screen's list of IDs (lock the vault, then
POST /mock/preview {"name": "recovery"}); "unnamed_recovery" a vault
whose second recovery key was added with no name.

FORMAT Revision 3 (ruled 2026-12-07). Enfold makes its own key on a
YubiKey only where it adopts none, and says so under the PIN's lead while
the core's CeremonyState.willGenerate is set: the PIN of a create's and a
setup's YubiKey here (create_pin_make; the lock scenes, which make a key)
and of the dialogs' new YubiKey (new_pin_make; the switch's "generate").
willGenerate rides only that PIN, as the core clears it once the key is
made; create_pin and new_pin are a key adopted, with no line. The
refusals: a YubiKey with no free slot, told by its firmware (refused before
any PIN), and one that cannot make the key, in a dialog (DIALOG_SCENES
full, full_fixed, cannot_make: an Add a YubiKey ends there; the switch's
knobs above offer Use another YubiKey) and on the lock screen (create_full,
create_full_fixed, create_cannot_make, a create parked at Failed). The
factory management key's notice: POST /mock/preview {"name": "factoryKey"}
raises token.factory_management_key as the core does when an act that made
a key with it ends well - the status's warning and the vault.warning event -
and it stands among the vault's notices until Vault.Lock drops it (session.go
lockLocked); {"name": "factoryKey", "off": true} drops it."""
import json, os, re, secrets, sys, threading, time
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer

DIST = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "frontend", "dist")
NOW = int(time.time())
PORT = 8125

# Ids are 32 lowercase hex digits and the all-zero id is the archive's
# root directory - the same value the core, the page and the generated
# bindings spell (APP.md 3, FORMAT.md R39).
ROOT_ID = "0" * 32

state = {
    "vault": {
        "seq": 1, "state": "locked", "path": "D:/Vaults/personal.eks", "displayName": "Personal vault",
        "lastUnlockedAt": NOW - 86400, "locksAt": 0, "absoluteAt": 0, "modifiedAt": NOW - 3600,
        # The timeouts the core runs the session on (APP.md 3, ruled
        # 2026-10-17): 0 while locked, as the core sends them; a state set
        # to unlocked through /mock/state sets them too (10 and 60 are the
        # defaults) or the foot names no number.
        "idleEffectiveMinutes": 0, "absoluteEffectiveMinutes": 0,
        "entangled": True, "vaultFileSize": 148_480, "tampered": False, "warnings": [], "ops": [], "openArchives": 0,
        "hasPasswordSlot": False, "hasHardwareSlot": True, "pendingTouch": False,
        "setupNeeded": False, "defaultPath": "C:/Users/me/AppData/Local/Enfold/vault.eks", "missingPath": "",
        "keptElsewhere": True, "retiredCopies": 0, "retiredPath": "", "damaged": False, "damagedCopyPath": "",
    },
    # Every record carries its description and its forgotten_at
    # (FORMAT.md 7.1, 18.2): one row is forgotten, so Show hidden, Restore
    # and the retention line have something to render, and one keeps the
    # archive.file_missing note, which is the only thing that says a file
    # is gone (APP.md 13).
    "archives": [
        {"id": "a1" * 16, "name": "Photos 2024", "path": "D:/Archives/photos-2024.efd", "storedSize": 51_700_000_000,
         "lastWrittenAt": NOW - 7200, "keyVersion": 3, "open": False, "receiptOwed": False,
         "method": "normal", "hidden": False, "hashBehind": 2, "files": 12406, "freeSpace": 3_100_000_000,
         "description": "Iceland, the Dolomites, and everything off the phone.", "forgottenAt": 0},
        {"id": "b2" * 16, "name": "Family videos", "path": "/Volumes/Media/family-videos.efd", "storedSize": 227_000_000_000,
         "lastWrittenAt": NOW - 600000, "keyVersion": 1, "open": False, "receiptOwed": False,
         "method": "store", "hidden": False, "hashBehind": 0, "files": 96, "freeSpace": 0,
         "description": "", "forgottenAt": 0},
        {"id": "c3" * 16, "name": "Tax returns", "path": "D:/Archives/tax.efd", "storedSize": 193_000_000,
         "lastWrittenAt": NOW - 2000000, "keyVersion": 2, "open": False, "receiptOwed": False,
         "method": "best", "hidden": True, "hashBehind": 0, "files": 231, "freeSpace": 0,
         "description": "Scans and the filed returns, 2016 onwards.", "forgottenAt": 0},
        {"id": "d4" * 16, "name": "Passport scans", "path": "E:/missing/passports.efd", "storedSize": 10_300_000,
         "lastWrittenAt": NOW - 5000000, "keyVersion": 2, "open": False, "receiptOwed": False,
         "method": "fastest", "hidden": False, "hashBehind": 0, "note": "archive.file_missing", "files": 0, "freeSpace": 0,
         "description": "", "forgottenAt": 0},
        {"id": "e5" * 16, "name": "Old laptop backup", "path": "\\\\nas\\backups\\laptop.efd", "storedSize": 8_900_000_000,
         "lastWrittenAt": NOW - 26_000_000, "keyVersion": 1, "open": False, "receiptOwed": False,
         "method": "better", "hidden": False, "hashBehind": 0, "files": 0, "freeSpace": 0,
         "description": "The 2019 machine, kept until the photos are checked.", "forgottenAt": NOW - 400_000},
    ],
    # One incoming set behind a merge handle, one row per action the core
    # reports (APP.md 13). The mock dispatches no events, so the ceremony
    # itself is driven from the page; these are the records half of what
    # IncomingRecords answers.
    "incoming": [
        {"archiveId": "a1" * 16, "name": "Photos 2024", "description": "Iceland, the Dolomites, and everything off the phone.",
         "createdAt": NOW - 40_000_000, "versions": 3, "action": "skip", "forgottenAt": 0, "differs": [], "ticked": False},
        {"archiveId": "b2" * 16, "name": "Family videos", "description": "Everything off the camcorder tapes.",
         "createdAt": NOW - 38_000_000, "versions": 2, "action": "version", "forgottenAt": 0,
         "differs": [{"field": "description", "theirs": "Everything off the camcorder tapes."}], "ticked": True},
        {"archiveId": "f6" * 16, "name": "Recipes", "description": "", "createdAt": NOW - 9_000_000,
         "versions": 1, "action": "add", "forgottenAt": 0, "differs": [], "ticked": True},
        {"archiveId": "e5" * 16, "name": "Old laptop backup", "description": "",
         "createdAt": NOW - 44_000_000, "versions": 1, "action": "forgotten", "forgottenAt": NOW - 400_000,
         "differs": [{"field": "name", "theirs": "Laptop 2019"}], "ticked": False},
    ],
    # Whether that file fails its own slot-region hash (FORMAT.md R25):
    # IncomingRecords answers {records, tampered}, the set-level fact beside
    # the rows. POST /mock/state {"incomingTampered": true} shows the bar.
    "incomingTampered": False,
    # ArchiveStat lost Dirty, CapAt and SessionAlive on 2026-09-09 and
    # gained Records: an archive is clean between operations, and Extract
    # all is greyed on a record count of zero (APP.md 2.3, 3). It lost
    # ExpiresAt on 2026-09-10: an open archive has no timeout of its own,
    # so there is no deadline to carry.
    "stat": {"seq": 1, "id": "a1" * 16, "name": "Photos 2024", "size": 51_700_000_000, "files": 12406, "freeSpace": 3_100_000_000,
             "records": 0, "keyVersion": 3, "lastSavedAt": NOW - 7200, "state": "open",
             "receiptOwed": False, "copyMismatch": False},
    # The in-place run's last plan for that archive (ArchiveStat.Reclaim
    # less its atSeq, which is the Seq it is read at): the figure "some" of
    # SPACE_FIGURES. None is no plan yet.
    "reclaimFig": {"back": 3_100_000_000, "move": 11_800_000_000, "complete": True},
    # The index is a tree (APP.md 3, FORMAT.md R39): one record per
    # directory and per file, hanging off its parent by id, the root the
    # all-zero id and the path a derived thing. Every row is committed -
    # there is no pending vocabulary any more - so what is worth looking
    # at is an empty folder, a folder inside a folder, and a name longer
    # than any column can hold.
    "records": [
        {"id": "f0" * 16, "parentId": ROOT_ID, "isDir": True, "name": "2024", "size": 0, "storage": "", "savedPercent": 0, "modifiedAt": NOW - 900000},
        {"id": "fa" * 16, "parentId": ROOT_ID, "isDir": True, "name": "Empty folder", "size": 0, "storage": "", "savedPercent": 0, "modifiedAt": NOW - 30000},
        {"id": "f1" * 16, "parentId": ROOT_ID, "isDir": False, "name": "IMG_7201.HEIC", "size": 4_300_000, "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 90000},
        {"id": "f2" * 16, "parentId": ROOT_ID, "isDir": False, "name": "IMG_7202.HEIC", "size": 4_090_000, "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 90000},
        {"id": "f3" * 16, "parentId": ROOT_ID, "isDir": False, "name": "DJI_0042.MP4", "size": 851_000_000, "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 80000},
        {"id": "f4" * 16, "parentId": ROOT_ID, "isDir": False, "name": "trip-notes.md", "size": 12_300, "storage": "zstd+dict", "savedPercent": 71, "modifiedAt": NOW - 70000},
        {"id": "f5" * 16, "parentId": ROOT_ID, "isDir": False, "name": "itinerary.pdf", "size": 1_260_000, "storage": "zstd", "savedPercent": 18, "modifiedAt": NOW - 60000},
        {"id": "f6" * 16, "parentId": ROOT_ID, "isDir": False, "name": "receipts.csv", "size": 49_000, "storage": "zstd+dict", "savedPercent": 84, "modifiedAt": NOW - 50000},
        # A name longer than any column can hold: it ellipsizes, and the
        # cell carries the whole of it for the hover (APP.md 6).
        {"id": "f7" * 16, "parentId": ROOT_ID, "isDir": False,
         "name": "2024-07-14 Reykjavik to Vik - the long way round, with the puffins.HEIC", "size": 6_820_000,
         "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 40000},
        {"id": "e0" * 16, "parentId": "f0" * 16, "isDir": True, "name": "Trips", "size": 0, "storage": "", "savedPercent": 0, "modifiedAt": NOW - 880000},
        {"id": "e1" * 16, "parentId": "f0" * 16, "isDir": False, "name": "IMG_0001.HEIC", "size": 3_900_000, "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 900000},
        {"id": "e2" * 16, "parentId": "f0" * 16, "isDir": False, "name": "IMG_0002.HEIC", "size": 4_120_000, "storage": "raw", "savedPercent": 0, "modifiedAt": NOW - 890000},
        {"id": "e3" * 16, "parentId": "f0" * 16, "isDir": False, "name": "packing.txt", "size": 2_100, "storage": "zstd", "savedPercent": 79, "modifiedAt": NOW - 880000},
        {"id": "e4" * 16, "parentId": "f0" * 16, "isDir": False, "name": "budget.csv", "size": 31_000, "storage": "zstd+dict", "savedPercent": 84, "modifiedAt": NOW - 870000},
        {"id": "d0" * 16, "parentId": "e0" * 16, "isDir": True, "name": "Day one", "size": 0, "storage": "", "savedPercent": 0, "modifiedAt": NOW - 860000},
        {"id": "d1" * 16, "parentId": "e0" * 16, "isDir": False, "name": "day-one.md", "size": 4_400, "storage": "zstd", "savedPercent": 66, "modifiedAt": NOW - 860000},
        {"id": "d2" * 16, "parentId": "e0" * 16, "isDir": False, "name": "day-two.md", "size": 5_100, "storage": "zstd", "savedPercent": 68, "modifiedAt": NOW - 850000},
    ],
    # A slot carries no entangled, stale or escrowed since Revision 2: the
    # entangled password is the vault's one switch, no rotation is
    # deferred, and every recovery slot has its kept key (FORMAT.md R38).
    "slots": [
        {"recipientId": "01" * 16, "type": "hardware", "label": "YubiKey 5C — desk", "createdAt": NOW - 600000, "removable": True},
        {"recipientId": "02" * 16, "type": "hardware", "label": "YubiKey 5 NFC — travel", "createdAt": NOW - 500000, "removable": True},
        {"recipientId": "03" * 16, "type": "recovery", "label": "Recovery key — printed, in the safe", "createdAt": NOW - 600000, "recoveryId": "0303-0303", "removable": True},
        {"recipientId": "04" * 16, "type": "recovery", "label": "Recovery key — the first one", "createdAt": NOW - 900000, "recoveryId": "0404-0404", "removable": True},
    ],
    "entangled": {"on": True, "canEnable": True},
    # The last backup and what it lacks (Vault.BackupStatus, APP.md 13):
    # "at" is also Vault.LastExportAt's answer. Staged behind - 22 days
    # old, 2 of 5 archives created since - so the Vault page's line has
    # its attention form to draw (see the module docstring for the rest).
    "backup": {"at": NOW - 1_900_000, "archives": 4, "missing": 2, "rekeyed": 0,
               # Whether the vault was re-keyed, or its recovery keys all
               # replaced, after that backup (BackupStatus.vaultRekeyed and
               # keysReplaced): moved by a played act's Done (note_backup).
               "vaultRekeyed": False, "keysReplaced": False},
    # How many times Shell.OpenDataFolder was asked (the boot failure's
    # Open data folder): there is no Explorer here to open.
    "dataFolderOpened": 0,
    "settings": {"vaultPath": "D:/Vaults/personal.eks", "displayName": "Personal vault", "closeAction": "ask", "theme": "system",
                 "look": "native", "recoveryRecordPct": 3, "dictionaryBelow": 262144, "idleMinutes": 0, "absoluteMinutes": 0,
                 "timeoutsFromVault": True, "timeoutsAdjustable": True, "lastArchiveFolder": "D:/Archives",
                 # The Archive page's View > Preview pane (direction 3): on by
                 # default, moved by Settings.Set like the theme.
                 "previewPane": True},
    "text": {"text": "# Iceland, July 2024\n\nDay 1: Reykjavik...\n", "truncated": False},
    # What the destination already holds, keyed by the record's path inside
    # the archive: the mock's stand-in for the exclusive create the core
    # cannot do here. Under the `ask` policy each one comes back as a
    # `conflict` outcome carrying this stat, which is taken after the
    # refusal and never to decide it (APP.md 3, ruled 2026-09-10). The
    # first matches the archive's own copy exactly, so the compare list's
    # "Skip N files with the same date and size" has something to tick.
    "inDestination": {
        "IMG_7201.HEIC": {"size": 4_300_000, "modifiedAt": NOW - 90000},
        "itinerary.pdf": {"size": 990_000, "modifiedAt": NOW - 200000},
        "2024/IMG_0001.HEIC": {"size": 1_200_000, "modifiedAt": NOW - 400000},
    },
    # The destination's limits, the mock's stand-in for a volume that
    # refuses a name (APP.md 3, ruled 2026-09-10): a leaf longer than
    # nameOver code units is name_refused on placement - the puffins
    # photo above is 71 - and a full path longer than pathOver is
    # path_refused (a file's folder, or a folder itself, reported once
    # with nothing beneath it). POST /mock/state {"refuse": {...}} moves
    # them; the core has no such numbers, only the volume's refusal.
    "refuse": {"nameOver": 64, "pathOver": 200},
    # The operations running now, and the events the page has not drained.
    "ops": {},
    "events": [],
    # The archive the page has mounted (Archives.Open), and the preview
    # token minted for it - forgotten at Leave and at Close, after which
    # the URL is 404 whatever it says (APP.md 2.3, 4).
    "mounted": None,
    "token": "",
    # The drag out's switches (drag_out): a self-drop, an extraction that
    # fails while preparing, or a target that answers Skip. All three are
    # read at the next DragOut.
    "drag": {"selfDrop": False, "fail": "", "skip": False},
    # What the close question was answered with (APP.md 2.4): every
    # Shell.CloseDecided(action, remember) in order, so the pane can be
    # checked against what the shell would have been told. There is no
    # window to close here, so the call records and answers.
    "closeDecided": [],
    # The launch's "open this from Explorer" waiting in the shell (APP.md
    # 14): the page takes it at boot with Shell.PendingOpen, so it is
    # staged with POST /mock/state and then a reload. Seq 0 is none;
    # openSeq numbers the requests the previews queue.
    "pendingOpen": {"seq": 0, "path": "", "rest": []},
    "openSeq": 0,
    # What Explorer left on the clipboard, for Shell.ClipboardFiles (APP.md
    # 3, 6 Paste): the files a copy or a cut named, each with its kind, and
    # whether it was a cut. Empty by default - nothing to paste.
    "clipboard": {"files": [], "move": False},
    # The retirement's barrier (2.4, ruled 2026-10-27): False, or the vault
    # file still holds a change's earlier state - True (a failed attempt,
    # the warning standing), "owed" (none yet, no warning) or "lands" (the
    # next attempt succeeds). See barrier.
    "retire_owed": False,
    # The act a bound Keys call parked (act_of), until its ceremony ends:
    # its arguments say what its scenes carry and what its Done applies.
    "act": None,
    # Vault.InspectFile's rekeyed (FileInfo.Rekeyed): the file is this
    # vault's, made before the vault was last re-keyed.
    "fileRekeyed": False,
    # Vault.InspectFile's vaultMatches (FileInfo.VaultMatches): false, the
    # file is another vault's.
    "fileMatches": True,
}

# Scenes the lock screen cannot reach on its own here (the mock dispatches
# no events): POST /mock/preview {"name": "..."} puts one on the vault
# status, then reload the page. "pin" is the merged card of the ruling of
# 2026-09-08 — an entangled vault, a token ceremony parked at the PIN, with
# the vault's password waiting in the field beside it; "deadline" is the
# note the status carries when the five minutes from the touch ran out
# (APP.md 2.2); "locked" puts it back. The stage's moments (insert, touch,
# done, timeout, the password-only vault...) are listed after _cer below.
# "reclaim" is not a vault state but an operation: it plays the in-place
# compaction the core runs itself after a commit whose plan would give
# enough of the tail back (APP.md 2.3, FORMAT.md R40). It is in the same
# set because it is the same question - "show me that" - and the route
# tells the two apart by name.
# "close" is neither a vault state nor an operation but the one event the
# pane cannot raise for itself: the shell's cancelled window close (APP.md
# 2.4), which the page answers with its close question. "open" is the other
# one: the shell handing a second launch's file over (APP.md 14), which
# takes "path" or "paths" from the same body. "unlock" is the third: the
# tray's Unlock..., which the page answers with its lock scene (APP.md 2.4,
# ruled 2026-10-17). "dialog" is the fourth: a ceremony inside a dialog,
# played as events on an unlocked vault (DIALOG_SCENES, below). "ops" is
# two operations at once on two archives, for the foot's flyout (two_ops,
# direction 4). All are
# queued like every other event and drained by GET /mock/events.
PREVIEW_OPS = {
    "reclaim": lambda body: start_reclaim(),
    "reclaimSpace": lambda body: start_reclaim(requested=True, seconds=float(body.get("seconds", 12)), at=float(body.get("at", 0))),
    "space": lambda body: stage_space(body.get("figure", "some")),
    "close": lambda body: emit("shell.close", None),
    "open": lambda body: shell_open(body),
    "unlock": lambda body: tray_unlock(body),
    "dialog": lambda body: dialog_scene(body),
    "lock": lambda body: lock_scene(body),
    "ops": lambda body: two_ops(body),
    "vaultShape": lambda body: stage_vault_shape(body.get("shape", "password")),
    "factoryKey": lambda body: factory_key_notice(body),
}


FACTORY_KEY = "token.factory_management_key"


def factory_key_notice(body):
    """POST /mock/preview {"name": "factoryKey"}: the notice the core raises
    when an act that made a key with the factory management key ends well
    (FORMAT Revision 3, the owner's ruling 5 a; ceremony.go finish): the
    status's warning and the vault.warning event, so the page shows it as
    it arrives and then among the vault's standing notices. {"off": true}
    drops it; Vault.Lock drops it too, as the core's lockLocked does."""
    v = state["vault"]
    rest = [w for w in v.get("warnings") or [] if w != FACTORY_KEY]
    v["warnings"] = rest if body.get("off") else rest + [FACTORY_KEY]
    emit_status()
    if not body.get("off"):
        emit("vault.warning", {"code": FACTORY_KEY})
    return {"warnings": v["warnings"]}

PREVIEWS = {
    "pin": {
        "state": "unlocking", "entangled": True, "note": "",
        "ceremony": {
            "seq": 2, "kind": "unlock", "method": "token", "step": "pin", "promptId": "pin-1",
            "choose": False, "slotLabel": "YubiKey 5C — desk", "recoveryId": "", "retries": 3,
            "retriesKnown": True, "verified": False, "readerCount": 1, "n": 0, "pinAsked": False,
            "error": "", "removeLabel": "", "insertLabel": "", "archives": 0,
        },
    },
    "wrong_pin": {
        "state": "unlocking", "entangled": True, "note": "",
        "ceremony": {
            "seq": 3, "kind": "unlock", "method": "token", "step": "pin", "promptId": "pin-2",
            "choose": False, "slotLabel": "YubiKey 5C — desk", "recoveryId": "", "retries": 2,
            "retriesKnown": True, "verified": False, "readerCount": 1, "n": 0, "pinAsked": False,
            "error": "token.pin", "removeLabel": "", "insertLabel": "", "archives": 0,
        },
    },
    "wrong_password": {
        "state": "unlocking", "entangled": True, "note": "",
        "ceremony": {
            "seq": 4, "kind": "unlock", "method": "token", "step": "password", "promptId": "pw-2",
            "choose": False, "slotLabel": "YubiKey 5C — desk", "recoveryId": "", "retries": 0,
            "retriesKnown": False, "verified": True, "readerCount": 1, "n": 1, "pinAsked": True,
            "error": "vault.auth", "removeLabel": "", "insertLabel": "", "archives": 0,
        },
    },
    "deadline": {"state": "locked", "entangled": True, "note": "token.password_deadline", "ceremony": None},
    "locked": {"state": "locked", "entangled": True, "note": "", "ceremony": None,
               "hasHardwareSlot": True, "hasPasswordSlot": False},
}


def _cer(step, **over):
    """One unlock ceremony event, as the core emits it, for the stage's
    scenes below; everything not named is the event's zero."""
    c = {"seq": 5, "kind": "unlock", "method": "token", "step": step, "promptId": "", "choose": False,
         "slotLabel": "YubiKey 5C — desk", "recoveryId": "", "retries": 0, "retriesKnown": False,
         "verified": False, "readerCount": 1, "n": 0, "pinAsked": False, "error": "",
         "removeLabel": "", "insertLabel": "", "archives": 0}
    c.update(over)
    return c


# The lock screen's stage (APP.md 6, ruled 2026-10-17): one panel changing
# in place, each moment of an unlock staged as the core leaves it, so each
# can be looked at without a YubiKey. Reload the page after each.
#   insert    listening for the YubiKey: the key art, its LED breathing
#   two_keys  two YubiKeys in, on the insert step
#   no_match  a YubiKey that is not one of the vault's unlock methods
#   last_try  the PIN on its last try, after a wrong one (the bar above)
#   touch     the whole stage green, the rings pulsing
#   deriving  still green, the rings held at half: "Opening the vault..."
#   releasing the same green while the YubiKey is let go
#   done      the check; staged as Releasing so that it stands - the real
#             one holds only for the settle before the shell rises
#   timeout   the touch timed out (token.touch): the state is back at
#             Locked and the failure stays on the touch's step, neutral
#   blocked   the PIN is blocked: the core parks there until a cancel
#   password_only   a vault with no YubiKey: the rest panel's primary is
#             *Unlock with password*; "password_step" is its one step
#   recovery  the recovery key's cells, on the recovery line
#   create_insert / setup_insert   the first way in's wait for the YubiKey
#             it adds, staged at the SwapKey with nothing to remove that
#             opens the enrolment (a create names no method; a setup has
#             named the recovery key's). The live run, with the WaitingForKey
#             after it, is the dialogs' own: Create vault... or Finish
#             setting up... in the page, with POST /mock/state
#             {"enrolWait": 60} to hold the wait (first_way_in, below).
PREVIEWS.update({
    "insert": {"state": "unlocking", "ceremony": _cer("waiting_for_key")},
    "two_keys": {"state": "unlocking", "ceremony": _cer("two_keys", readerCount=2)},
    "no_match": {"state": "unlocking", "ceremony": _cer("no_match")},
    "last_try": {"state": "unlocking", "entangled": True, "ceremony": _cer(
        "pin", promptId="pin-3", retries=1, retriesKnown=True, error="token.pin")},
    "touch": {"state": "unlocking", "ceremony": _cer("touch", pinAsked=True, verified=True, n=1)},
    "deriving": {"state": "unlocking", "ceremony": _cer("deriving", pinAsked=True, verified=True, n=1)},
    "releasing": {"state": "releasing", "ceremony": _cer("releasing", pinAsked=True, verified=True, n=1)},
    "done": {"state": "releasing", "ceremony": _cer("done", pinAsked=True, verified=True, n=1)},
    "timeout": {"state": "locked", "ceremony": _cer("failed", pinAsked=True, verified=True, n=1, error="token.touch")},
    "blocked": {"state": "unlocking", "ceremony": _cer("blocked", error="token.pin_blocked")},
    "password_only": {"state": "locked", "entangled": False, "hasHardwareSlot": False, "hasPasswordSlot": True,
                      "note": "", "ceremony": None},
    "password_step": {"state": "unlocking", "entangled": False, "hasHardwareSlot": False, "hasPasswordSlot": True,
                      "ceremony": _cer("password", method="password", promptId="pw-1", slotLabel="")},
    "recovery": {"state": "unlocking", "ceremony": _cer("recovery", method="recovery", promptId="rk-1", slotLabel="")},
    "create_insert": {"state": "unlocking", "ceremony": _cer("swap_key", kind="create", method="", slotLabel="",
                                                             readerCount=0, insertLabel="the key to enroll")},
    "setup_insert": {"state": "unlocking", "setupNeeded": True, "ceremony": _cer(
        "swap_key", kind="setup", method="recovery", slotLabel="", readerCount=0, insertLabel="the key to enroll")},
})

# The lock screen's other states (APP.md 6, ruled 2026-10-17), each one
# preview away, so the one panel can be looked at in every shape it takes
# without a sequence of /mock/state posts. Each names every fact it leans
# on, since a preview is merged over whatever the last one left - start
# from "locked" when in doubt. Reload the page after each.
#   recovery_refused  the recovery key refused (vault.auth): the prompt
#             asked again with the error, a higher seq, the typed digits
#             brought back by the page's own draft (none after a reload)
#   no_service  ten seconds at the insert step with the Smart Card service
#             not running (token.no_service): the LED stops breathing
#   pending_touch  at rest with the YubiKey still blinking from a cancelled
#             unlock: *Continue unlocking* adopts the touch (APP.md 2.2)
#   broken    a save's outcome unknown: *Reopen the vault*
#   busy      the vault held by another Enfold
#   setup_needed  an adopted backup with its recovery key alone
#   setup_needed_on  recovery keys alone with the password on, as the
#             removal of the only YubiKey leaves such a vault: Finish
#             setting up is greyed, and refused (vault.setup_password_on)
#   first_run  no vault configured yet
#   absent    the configured vault is not at its path
#   damaged / damaged_no_copy  the file is there and is not a vault, with
#             and without the copy a replacement kept
#   create_pin / create_touch  a create's YubiKey after its wait, at first
#             run: no step line, the header *Creating*; create_pin is a key
#             already on the YubiKey adopted, so no made-key line
#   create_pin_make  the same PIN while Enfold is about to make its key on
#             the YubiKey (willGenerate): the made-key line under the lead
#             (FORMAT Revision 3, the owner's ruling 4)
#   create_full / create_full_fixed / create_cannot_make  a create's YubiKey
#             refused, parked at Failed until Start again or Cancel: no free
#             slot by its firmware (Amendment A), or no key it can make
#   setup_recovery  Finish setting up's recovery key, asked first
_AT_REST = {"state": "locked", "ceremony": None, "note": "", "pendingTouch": False, "setupNeeded": False,
            "missingPath": "", "damaged": False, "retiredCopies": 0, "retiredPath": "",
            "hasHardwareSlot": True, "hasPasswordSlot": False, "entangled": True}
_FIRST_RUN = dict(_AT_REST, state="none", hasHardwareSlot=False, entangled=False)
# Retired at noon UTC on 2026-10-01, so the date reads the same in any zone.
_RETIRED = "C:/Users/me/AppData/Local/Enfold/vault-replaced-1790856000-1.eks"
PREVIEWS.update({
    "recovery_refused": {"state": "unlocking", "ceremony": _cer(
        "recovery", seq=6, method="recovery", promptId="rk-2", slotLabel="", error="vault.auth")},
    "no_service": {"state": "unlocking", "ceremony": _cer("waiting_for_key", readerCount=0, error="token.no_service")},
    "pending_touch": dict(_AT_REST, pendingTouch=True),
    "broken": dict(_AT_REST, state="broken"),
    "busy": dict(_AT_REST, state="busy"),
    "setup_needed": dict(_AT_REST, setupNeeded=True, hasHardwareSlot=False, entangled=False),
    "setup_needed_on": dict(_AT_REST, setupNeeded=True, hasHardwareSlot=False, entangled=True),
    "first_run": _FIRST_RUN,
    "absent": dict(_FIRST_RUN, missingPath="D:/Vaults/personal.eks"),
    "damaged": dict(_FIRST_RUN, missingPath="D:/Vaults/personal.eks", damaged=True,
                    retiredCopies=1, retiredPath=_RETIRED),
    "damaged_no_copy": dict(_FIRST_RUN, missingPath="D:/Vaults/personal.eks", damaged=True),
    "create_pin": {"state": "unlocking", "ceremony": _cer(
        "pin", kind="create", method="", promptId="pin-c", retries=3, retriesKnown=True)},
    "create_touch": {"state": "unlocking", "ceremony": _cer("touch", kind="create", method="", pinAsked=True, n=1)},
    "create_pin_make": {"state": "unlocking", "ceremony": _cer(
        "pin", kind="create", method="", promptId="pin-m", retries=3, retriesKnown=True, willGenerate=True)},
    "create_full": {"state": "unlocking", "ceremony": _cer("failed", kind="create", method="", error="token.no_empty_slot")},
    "create_full_fixed": {"state": "unlocking", "ceremony": _cer("failed", kind="create", method="", error="token.no_empty_slot_fixed")},
    "create_cannot_make": {"state": "unlocking", "ceremony": _cer(
        "failed", kind="create", method="", pinAsked=True, error="token.cannot_make")},
    "setup_recovery": {"state": "unlocking", "setupNeeded": True, "ceremony": _cer(
        "recovery", kind="setup", method="recovery", promptId="rk-s", slotLabel="")},
})

def archive(archive_id):
    for a in state["archives"]:
        if a["id"] == archive_id:
            return a
    return None


def details(archive_id):
    """One registry record read whole (APP.md 13): no wrapped_archive_key,
    no nonce and no offset, so the app's one boundary holds."""
    a = archive(archive_id)
    if a is None:
        return None
    return {
        "archiveId": a["id"], "name": a["name"], "description": a.get("description", ""),
        "createdAt": NOW - 40_000_000, "lastPath": a["path"], "currentKid": a["id"][:32],
        "revision": 7, "lastWriter": "9f" * 8, "lastSeq": 812, "hashAtSeq": 810,
        # A ciphertext hash is 64 hex digits and takes a second line in the
        # modal rather than being cut; all zeros means no commit yet, which
        # reads N/A there (APP.md 13). The record with no file to hash is
        # the one that has never been written.
        "lastCiphertextHash": "0" * 64 if a.get("note") == "archive.file_missing" else (a["id"] + a["id"][::-1]),
        "lastStoredSize": a["storedSize"],
        "lastWrittenAt": a["lastWrittenAt"], "forgottenAt": a.get("forgottenAt", 0),
        "alwaysRequireFullAuth": False, "hidden": a["hidden"], "method": a["method"],
        "versions": [
            {"kid": a["id"][:32], "createdAt": NOW - 900_000, "retiredAt": 0, "state": "current"},
        ] + [
            {"kid": f"{i:02x}" * 16, "createdAt": NOW - 40_000_000 + i * 1_000_000, "retiredAt": NOW - 900_000, "state": "retired"}
            for i in range(1, a["keyVersion"])
        ],
    }


def set_field(args, field):
    a = archive(args[0]) if args else None
    if a is not None:
        a[field] = args[1]
    return None


def forget(args, at):
    a = archive(args[0]) if args else None
    if a is not None:
        a["forgottenAt"] = at
    return None


class Err:
    """A coded refusal, answered the way the Wails runtime reads one: a
    non-2xx JSON body whose `cause` carries the app's code (APP.md 3).
    `extra` is the one datum a code's copy needs beside it - retries for
    token.pin, path for archive.open_elsewhere - carried on `cause` as the
    core's app.Error carries it."""

    def __init__(self, code, **extra):
        self.code = code
        self.extra = extra


# ---- the archive's tree (APP.md 3, FORMAT.md R39) ----------------------
#
# One record per directory and per file, hanging off its parent by id. The
# page names a place by id and never by a path: Page's dirID, the parentID
# of CreateFolder / AddFiles / AddFolder / CheckNames / Move, and the root
# among Extract's recordIDs. A path is derived, for the row and the pane.

def record(rid):
    for r in state["records"]:
        if r["id"] == rid:
            return r
    return None


def children(pid):
    return [r for r in state["records"] if r["parentId"] == pid]


def subtree(rid):
    """The ids beneath rid, rid itself excluded."""
    out, stack = [], [rid]
    while stack:
        for c in children(stack.pop()):
            out.append(c["id"])
            stack.append(c["id"])
    return out


def path_of(r):
    parts, at = [r["name"]], r["parentId"]
    while at != ROOT_ID:
        up = record(at)
        if up is None:
            break
        parts.append(up["name"])
        at = up["parentId"]
    return "/".join(reversed(parts))


def size_of(r):
    """A directory's size is the sum beneath it."""
    if not r["isDir"]:
        return r["size"]
    return sum(record(i)["size"] for i in subtree(r["id"]) if not record(i)["isDir"])


def row(r):
    return {
        "id": r["id"], "parentId": r["parentId"], "isDir": r["isDir"], "name": r["name"],
        "path": path_of(r), "size": size_of(r), "storage": r["storage"],
        "savedPercent": r["savedPercent"], "modifiedAt": r["modifiedAt"],
    }


def crumbs_to(dir_id):
    """Root-inclusive and never empty: the first entry is the root, named
    with the archive's own name, the last is the folder shown."""
    chain, at = [], dir_id
    while at != ROOT_ID:
        rec = record(at)
        if rec is None:
            break
        chain.append({"id": rec["id"], "name": rec["name"]})
        at = rec["parentId"]
    chain.append({"id": ROOT_ID, "name": state["stat"]["name"]})
    return list(reversed(chain))


def stat():
    """ArchiveStat, with Records counted live: files and directories
    together, which is what Extract all is greyed on (APP.md 3); and the
    in-place run's figure and what Compact needs (reclaim_view)."""
    s = dict(state["stat"])
    s["records"] = len(state["records"])
    s["files"] = len([r for r in state["records"] if not r["isDir"]])
    s["reclaim"] = reclaim_view()
    s["compactNeeds"] = compact_needs()
    return s


def bump(archive_id=None):
    """One commit: the archive's seq advances and the page is told
    (APP.md 2.3, an operation is a transaction). An operation the Archives
    page started on an archive whose page is not open advances no tree the
    page is showing, so only the list is told."""
    if archive_id is not None and archive_id != state["stat"]["id"]:
        emit("archives.changed", {"purged": []})
        return
    state["stat"]["seq"] += 1
    state["stat"]["lastSavedAt"] = int(time.time())
    emit("archive.changed", {"id": state["stat"]["id"], "seq": state["stat"]["seq"]})
    emit("archives.changed", {"purged": []})


def new_id():
    state["nextId"] = state.get("nextId", 0) + 1
    return ("%032x" % (0xC0FFEE0000 + state["nextId"]))[-32:]


def live_dir(dir_id):
    """Is dir_id a directory that can be listed or written into: itself a
    live record, and every ancestor live with it. A folder whose ancestor
    was deleted went with it, and is file.not_found (APP.md 3)."""
    at = dir_id
    seen = set()
    while at != ROOT_ID:
        if at in seen:
            return False  # a cycle the mock's own state made
        seen.add(at)
        rec = record(at)
        if rec is None or not rec["isDir"]:
            return False
        at = rec["parentId"]
    return True


def parse_sort(sort_by):
    """Page's sort grammar (APP.md 3, ruled 2026-09-10), the core's rule:
    one or two signed keys, comma-separated - the column (name, size,
    type or modified, a leading "-" for descending), then optionally
    "name" or "-name" for the tie-break's direction; the empty string is
    name; a second name key must agree with a first. Anything else is
    None, and the caller answers params."""
    if sort_by == "":
        return ("name", False, False)
    parts = sort_by.split(",")
    if len(parts) > 2:
        return None
    key, desc = (parts[0][1:], True) if parts[0].startswith("-") else (parts[0], False)
    if key not in ("name", "size", "type", "modified"):
        return None
    name_desc = desc if key == "name" else False
    if len(parts) == 2:
        tie, tie_desc = (parts[1][1:], True) if parts[1].startswith("-") else (parts[1], False)
        if tie != "name" or (key == "name" and tie_desc != desc):
            return None
        name_desc = tie_desc
    return (key, desc, name_desc)


def name_key(name):
    """A stand-in for the core's collation: case ignored, runs of digits
    by value, then the name itself by code point so the order is total."""
    parts = re.split(r"(\d+)", name.casefold())
    return (tuple((0, int(x)) if x.isdigit() else (1, x) for x in parts if x != ""), name)


def ext_of(name):
    """The type key: the part after the last dot, folded; none when the
    dot is first or absent (APP.md 6)."""
    i = name.rfind(".")
    return "" if i <= 0 else name[i + 1:].lower()


def sorted_children(dir_id, order):
    """The children of dir_id in Page's order (APP.md 3): directories
    before files under every key and both directions, then the key, then
    the name in the tie-break's direction. Under size the directories,
    which show none, fall straight to the name; under type a file with no
    extension is first in both directions."""
    key, desc, name_desc = order
    dirs = [r for r in children(dir_id) if r["isDir"]]
    files = [r for r in children(dir_id) if not r["isDir"]]
    for group in (dirs, files):
        group.sort(key=lambda r: name_key(r["name"]), reverse=name_desc)
    if key == "size":
        files.sort(key=lambda r: r["size"], reverse=desc)
    elif key == "modified":
        dirs.sort(key=lambda r: r["modifiedAt"], reverse=desc)
        files.sort(key=lambda r: r["modifiedAt"], reverse=desc)
    elif key == "type":
        none = [r for r in files if ext_of(r["name"]) == ""]
        typed = [r for r in files if ext_of(r["name"]) != ""]
        typed.sort(key=lambda r: ext_of(r["name"]), reverse=desc)
        files = none + typed
    return dirs + files


def page(args):
    """Page(id, dirID, sortBy, offset, limit). A dirID that no longer names
    a live directory is file.not_found, never an empty listing under a
    breadcrumb that still names the place; a live empty directory answers
    zero rows with total 0. The rows come in sortBy's order (parse_sort),
    a page at a time: limit <= 0 is 200, over 1000 is 1000, and the Seq
    is the archive's, so the page can tell a listing that moved."""
    _, dir_id, sort_by, offset, limit = (list(args) + ["", ROOT_ID, "", 0, 0])[:5]
    order = parse_sort(sort_by or "")
    if order is None:
        return Err("params")
    if not live_dir(dir_id):
        return Err("file.not_found")
    kids = sorted_children(dir_id, order)
    offset = max(0, min(int(offset or 0), len(kids)))
    limit = int(limit or 0)
    limit = 200 if limit <= 0 else min(limit, 1000)
    rows = [row(r) for r in kids[offset:offset + limit]]
    return {"seq": state["stat"]["seq"], "rows": rows, "total": len(kids), "crumbs": crumbs_to(dir_id)}


def children_ids(args):
    """Children(id, dirID, sortBy): every live child of dirID in Page's
    order, its id and its kind and nothing else - what the header's tick
    and Ctrl+A select, the folder and not the rows loaded so far, and what
    a Delete's question counts, files and folders apart, past the rows
    loaded (APP.md 3)."""
    _, dir_id, sort_by = (list(args) + ["", ROOT_ID, ""])[:3]
    order = parse_sort(sort_by or "")
    if order is None:
        return Err("params")
    if not live_dir(dir_id):
        return Err("file.not_found")
    return [{"id": r["id"], "isDir": r["isDir"]} for r in sorted_children(dir_id, order)]


def a_dir(pid):
    """The parent a change may name: the root, or a directory live in the
    merged view."""
    return None if live_dir(pid) else Err("file.not_found")


def emit(name, data):
    """Queue what the core would emit; GET /mock/events drains it."""
    state["events"].append({"name": name, "data": data})


def op_view(op):
    return {k: v for k, v in op.items() if k != "cancelled"}


def start_op(kind, total, commit, seconds=4.0, steps=None, items=0, phase="", archive_id=None,
             policy="", destination="", on_cancel=None, quiet=0.0, on_step=None, first=1):
    """An operation is a transaction (APP.md 2.3): it begins, ticks
    op.progress by *bytes* - Done against Total, both plaintext - and
    commits at its end. A Cancel aborts it and publishes nothing: the
    records the commit would have made are never made (an add's
    checkpoints, through on_step, have published theirs already, and
    on_cancel reports them). Items is what the
    operation planned - the files an add, a replace or an extract will
    write - which is what the strip counts: "Adding 3 files", singular at
    one (APP.md 3, ruled 2026-09-09). An extract's OpView carries its
    Policy and Destination from its first event, so the conflict question
    is the operation's own (APP.md 3, ruled 2026-09-10). on_cancel, given
    the steps done and the steps in all, answers the FileOutcomes a cancel
    reports - an extract's, which keeps the files it wrote (APP.md 2.3).
    It ticks 24 times, or twice a second for a long one, so the foot's
    rate (5 s of samples) can say "about N min left". quiet is how long it
    says nothing first, its plan being made (an add's planSeconds); a
    cancel then ends it at once. on_step, given the step just ticked and
    the steps in all, runs after each tick: an add's checkpoints. first
    is the step it begins at, for a run shown part way through."""
    if steps is None:
        steps = max(24, int(seconds * 2))
    state["nextOp"] = state.get("nextOp", 0) + 1
    op_id = "op%d" % state["nextOp"]
    aid = archive_id or state["stat"]["id"]
    op = {"id": op_id, "kind": kind, "archiveId": aid, "done": 0, "total": total,
          "items": items, "phase": phase, "startedAt": int(time.time()), "finished": False, "results": [],
          "returned": 0}
    if policy:
        op["policy"] = policy
        op["destination"] = destination
    state["ops"][op_id] = op

    def run():
        waited = 0.0
        while waited < quiet and not op.get("cancelled"):
            time.sleep(0.1)
            waited += 0.1
        for i in range(first, steps + 1):
            if not op.get("cancelled"):
                time.sleep(seconds / steps)
            if op.get("cancelled"):
                op["finished"] = True
                op["error"] = "op.cancelled"
                if on_cancel is not None:
                    op["results"] = on_cancel(i - 1, steps)
                emit("op.done", op_view(op))
                finish_drain(aid)
                return
            op["done"] = total * i // steps
            emit("op.progress", op_view(op))
            if on_step is not None:
                on_step(i, steps)
        # A commit with something to report answers its FileOutcomes; the
        # rest answer None and the operation reports nothing.
        out = commit()
        if out is not None:
            op["results"] = out
        op["finished"] = True
        emit("op.done", op_view(op))
        bump(aid)
        finish_drain(aid)

    threading.Thread(target=run, daemon=True).start()
    return op_id


def running_ops(archive_id):
    return [o for o in state["ops"].values() if o["archiveId"] == archive_id and not o["finished"]]


def finish_drain(archive_id):
    """The last of a left archive's own operations has ended: it closes
    itself now (APP.md 2.3) and the list is told."""
    a = archive(archive_id)
    if a is None or not a.get("draining") or running_ops(archive_id):
        return
    a["draining"] = False
    a["open"] = False
    state["vault"]["openArchives"] = open_count()
    emit("archives.changed", {"purged": []})


def cancel_op(args):
    op = state["ops"].get(args[0] if args else "")
    if op is None:
        return Err("op.not_found")
    op["cancelled"] = True
    return None


def create_folder(args):
    """CreateFolder(id, parentID, name) returns the new record's id at
    once: the folder is immediately a real parent (FORMAT.md R39)."""
    _, parent, name = (list(args) + ["", ROOT_ID, ""])[:3]
    bad = a_dir(parent)
    if bad:
        return bad
    if not name or "/" in name:
        return Err("file.name")
    if any(c["name"].lower() == name.lower() for c in children(parent)):
        return Err("file.exists")
    rid = new_id()
    state["records"].append({"id": rid, "parentId": parent, "isDir": True, "name": name, "size": 0,
                             "storage": "", "savedPercent": 0, "modifiedAt": NOW})
    bump()
    return rid


def move(args):
    """Move(id, recordIDs, parentID), refused whole and in place: nothing
    is staged when any item fails, so the page can say why against the
    drag (APP.md 3)."""
    _, ids, parent = (list(args) + ["", [], ROOT_ID])[:3]
    ids = ids or []
    bad = a_dir(parent)
    if bad:
        return bad
    for rid in ids:
        r = record(rid)
        if r is None:
            return Err("file.not_found")
        if r["isDir"] and (parent == rid or parent in subtree(rid)):
            return Err("file.move_into_self")
    taken = {c["name"].lower() for c in children(parent) if c["id"] not in ids}
    for rid in ids:
        name = record(rid)["name"].lower()
        if name in taken:
            return Err("file.exists")
        taken.add(name)
    moved = False
    for rid in ids:
        r = record(rid)
        if r["parentId"] == parent:
            continue  # already there: a no-op
        r["parentId"] = parent
        moved = True
    if moved:
        bump()
    return None


def delete_records(args):
    """Delete(id, recordIDs): the page asks first and the operation then
    commits at once - a directory takes its subtree in the same commit,
    and there is no undo (APP.md 3, FORMAT.md R32)."""
    ids = (list(args) + ["", []])[1] or []
    gone = set()
    for rid in ids:
        if record(rid) is None:
            continue
        gone |= set(subtree(rid)) | {rid}
    if not gone:
        return None
    freed = sum(x["size"] for x in state["records"] if x["id"] in gone and not x["isDir"])
    state["records"][:] = [x for x in state["records"] if x["id"] not in gone]
    state["stat"]["freeSpace"] += freed
    bump()
    # The commit that freed the tail has truncated it; what is left is the
    # holes, and the core takes them itself once they are worth it.
    # The plan after the commit (ops.go planLoop): the figure for the
    # page, and the core's own run only when it is cheap.
    plan_after_commit()
    if reclaim_due():
        start_reclaim()
    return None


# The rule the core reclaims on by itself (APP.md 2.3, FORMAT.md R40, the
# owner's softening of 2026-11-03): a whole plan that gives the file
# system back 64 MiB or more of the tail, at least a quarter of what it
# moves, and moves 256 MiB at most; a larger run waits for the user's
# *Reclaim space*. The mock has no layout to plan on: after a delete it
# takes all the unused space for what comes back and a quarter of the live
# bytes for the move; what the core measures is bytes returned, never the
# size of a hole.
RECLAIM_FLOOR = 64 * 1024 * 1024
RECLAIM_CHEAP = 256 * 1024 * 1024


def reclaim_due():
    st = state["stat"]
    f = state.get("reclaimFig")
    return (f is not None and f["complete"] and f["move"] <= RECLAIM_CHEAP and f["back"] >= RECLAIM_FLOOR
            and f["back"] * 4 >= f["move"] and st["freeSpace"] >= RECLAIM_FLOOR)


# The staged figures (APP.md 6, *Unused space*): size, unused space, and
# the plan's Back, Move and Complete - None for no plan yet.
SPACE_FIGURES = {
    "some":        (51_700_000_000, 3_100_000_000, (3_100_000_000, 11_800_000_000, True)),
    "split":       (8_900_000_000, 3_330_000_000, (1_290_000_000, 430_000_000, True)),
    "compactOnly": (51_700_000_000, 3_100_000_000, (0, 11_800_000_000, True)),
    "incomplete":  (51_700_000_000, 3_100_000_000, (0, 3_960_000_000, False)),
    "pending":     (51_700_000_000, 3_100_000_000, None),
    "under":       (51_700_000_000, 40 * 1024 * 1024, (40 * 1024 * 1024, 0, True)),
    "none":        (51_700_000_000, 0, (0, 0, True)),
}


def fig_of(back, move, complete):
    return {"back": back, "move": move, "complete": complete}


def stage_space(name):
    """Stages one of SPACE_FIGURES on the open archive and tells the page,
    as a plan landing does (archives.changed alone)."""
    size, free, plan = SPACE_FIGURES.get(name, SPACE_FIGURES["some"])
    st = state["stat"]
    st["size"], st["freeSpace"] = size, free
    state["reclaimFig"] = fig_of(*plan) if plan else None
    a = archive(st["id"])
    if a is not None:
        a["storedSize"], a["freeSpace"] = size, free
    bump(st["id"])
    return name


def plan_after_commit():
    """A delete's plan (see reclaim_due): all the unused space back, a
    quarter of the live bytes to move."""
    st = state["stat"]
    live = max(0, st["size"] - st["freeSpace"])
    state["reclaimFig"] = fig_of(st["freeSpace"], live // 4, True)


def reclaim_view():
    """ArchiveStat.Reclaim for the open archive, at the current Seq; None
    before the first plan and while it compacts."""
    f = state.get("reclaimFig")
    if f is None or compacting_now():
        return None
    return dict(f, atSeq=state["stat"]["seq"])


def compact_needs():
    st = state["stat"]
    return 0 if compacting_now() else max(0, st["size"] - st["freeSpace"])


def compacting_now():
    return any(o["kind"] == "compact" for o in running_ops(state["stat"]["id"]))


def running_reclaim():
    """The run on the books, or None. The core plans no second run over a
    first (ops.go reclaimDueLocked): a run is an operation of the archive,
    and an operation of the archive is what holds the next one off."""
    for o in running_ops(state["stat"]["id"]):
        if o["kind"] == "reclaim":
            return o
    return None


def reclaim_space(args):
    """Archives.ReclaimSpace(id): the user's run (APP.md 2.3) - for an open
    archive, refused when a reclaim of it runs (archive.busy) or the last
    whole plan says nothing comes back (archive.nothing_to_reclaim)."""
    a = archive(args[0]) if args else None
    if a is None:
        return Err("archive.not_found")
    if not a.get("open") or a["id"] != state["stat"]["id"]:
        return Err("archive.not_open")
    if compacting_now():
        return Err("archive.compacting")
    if running_reclaim() is not None:
        return Err("archive.busy")
    f = state.get("reclaimFig")
    if f is not None and f["complete"] and f["back"] == 0:
        return Err("archive.nothing_to_reclaim")
    return start_reclaim(requested=True)


def start_reclaim(requested=False, seconds=6.0, at=0.0):
    """*Reclaiming space* (APP.md 2.3, 6): the in-place compaction the user
    did not ask for, cancellable, which lowers the live data into the holes
    a budget per commit and gives the tail back as it comes free. Its Items
    is zero - it moves bytes, not files - its Total is the bytes to move,
    its phase the copies it is made of, which the strip does not repeat,
    and what came back is said apart from what moved: Returned is the
    file's own shrinking, which the page reports as "Reclaimed 1.2 GB".

    A run already on the books is answered instead of a second being begun,
    and what this one reports is measured on its own run alone: the file's
    size when it began against the size it leaves, never the free map read
    at its commit, which a delete made while it ran has already grown."""
    running = running_reclaim()
    if running is not None:
        return running["id"]
    st = state["stat"]
    before = st["size"]
    f = state.get("reclaimFig")
    # What this run set out to give back and the bytes it moves for it:
    # the plan's, or for a run with no whole plan all the unused space for
    # a quarter of the live bytes.
    if f is not None and f["complete"]:
        holes, live = min(f["back"], st["freeSpace"]), f["move"]
    else:
        holes = st["freeSpace"]
        live = max(0, before - holes) // 4

    def give(n, left):
        n = min(n, st["freeSpace"])
        st["size"] = max(0, st["size"] - n)
        st["freeSpace"] -= n
        # A run's end makes the figures again (ops.go finishOp): left is the
        # plan made there, (back, move) - nothing for a run that finished,
        # since what is left only Compact reaches.
        state["reclaimFig"] = fig_of(left[0], left[1], True)
        state["ops"][op_id]["returned"] = max(0, before - st["size"])

    def commit():
        # This run's own holes, and no more: space freed under it belongs to
        # the run after, which the next commit plans. Runs on the
        # operation's thread, once start_op has answered the id below.
        give(holes, (0, 0))
        state["ops"][op_id]["ended"] = "finished"

    def step(i, n):
        # Returned and Moved are kept current after every commit (OpView,
        # APP.md 2.3), so the page can say "1.1 GB back so far".
        o = state["ops"][op_id]
        o["moved"] = live * i // n
        o["returned"] = holes * i // n

    def cancelled(i, n):
        # Every commit before the cancel stands: what they gave back, and
        # the page is told as a commit tells it. The plan made at the end
        # finds the holes the run did not reach still there, so the archive
        # is back to reclaimable (the judge's "Cancelled" row): what is left
        # of them, for what is left of the moving.
        given = holes * i // n
        give(given, (holes - given, live * (n - i) // n))
        bump(st["id"])
        return []

    steps = max(24, int(seconds * 2))
    op_id = start_op("reclaim", live, commit, seconds=seconds, phase="moving", on_step=step, on_cancel=cancelled,
                     steps=steps, first=max(1, int(at * steps)))
    state["ops"][op_id].update({"requested": requested, "moved": 0})
    return op_id


def rename_record(args):
    _, rid, name = (list(args) + ["", "", ""])[:3]
    r = record(rid)
    if r is None:
        return Err("file.not_found")
    if not name or "/" in name:
        return Err("file.name")
    if any(c["name"].lower() == name.lower() and c["id"] != rid for c in children(r["parentId"])):
        return Err("file.exists")
    r["name"] = name
    bump()
    return None


def check_names(args):
    """CheckNames(id, parentID, names): a name offered with a trailing "/"
    is offered as a directory, and the collision carries the kind on both
    sides."""
    _, parent, names = (list(args) + ["", ROOT_ID, []])[:3]
    live = children(parent)
    out = []
    for n in names or []:
        is_dir = n.endswith("/")
        bare = n[:-1] if is_dir else n
        for c in live:
            if c["name"].lower() == bare.lower():
                out.append({"name": bare, "isDir": is_dir, "existing": c["id"],
                            "existingIsDir": c["isDir"]})
                break
    return out


ADDED_SIZE = 14_800_000  # one added file's plaintext, so the bar has a run


def add_one(parent, path, is_dir):
    name = [p for p in path.replace("\\", "/").split("/") if p][-1]
    state["records"].append({"id": new_id(), "parentId": parent, "isDir": is_dir, "name": name,
                             "size": 0 if is_dir else ADDED_SIZE, "storage": "" if is_dir else "zstd",
                             "savedPercent": 0 if is_dir else 31, "modifiedAt": NOW})


def add_files(args):
    """AddFiles(id, parentID, paths, policy) runs for a few seconds, ticking
    by bytes, and commits at checkpoints as the core does (APP.md 2.3, ruled
    2026-11-03): as each file but the last is written whole and the next
    begins, the files written so far land - their records made, the seq
    bumped, archive.changed between two op.progress - so the list fills as
    the add goes; the last lands with the final commit. A cancel keeps what
    landed and reports those outcomes alone."""
    _, parent, paths = (list(args) + ["", ROOT_ID, []])[:3]
    bad = a_dir(parent)
    if bad:
        return bad
    paths = list(paths or [])
    if not paths:
        return Err("params")

    fails = dict(state.get("addFails") or {})
    landed = []  # the outcomes so far, a checkpoint's or the final commit's
    kept = [0]   # how many of them a checkpoint has published
    aid = state["stat"]["id"]

    def land(upto):
        # One FileOutcome per source, as the core reports them (APP.md 3):
        # a source whose leaf POST /mock/state {"addFails": {"thumbs.db":
        # "io"}} names fails with that code and adds nothing. Answers how
        # many were written.
        wrote = 0
        for p in paths[len(landed):upto]:
            name = [x for x in p.replace("\\", "/").split("/") if x][-1]
            res = {"path": p, "name": name, "isDir": False, "outcome": "added", "size": ADDED_SIZE, "modifiedAt": NOW}
            if name in fails:
                res["outcome"], res["code"] = "failed", fails[name]
                res["size"] = 0
            else:
                add_one(parent, p, False)
                wrote += 1
            landed.append(res)
        return wrote

    def checkpoint(i, steps):
        # The files written whole by this tick, while another is still to
        # come: a checkpoint commits them (the last waits for the end). As
        # in the core, a checkpoint is taken only once a file was written
        # whole since the last one (ops.go checkpointDue, r.owing): a run of
        # failures alone publishes nothing, and its outcomes wait for the
        # next commit (the outside audit of 2026-11-03, finding 4).
        whole = min(i * len(paths) // steps, len(paths) - 1)
        if whole > len(landed) and land(whole) > 0:
            kept[0] = len(landed)
            bump(aid)

    def commit():
        land(len(paths))
        return list(landed)

    # A cancel reports what the checkpoints published and nothing after it,
    # as the core's abort does (ops.go addTree, results[:kept]).
    return start_op("add", ADDED_SIZE * len(paths), commit, items=len(paths),
                    on_cancel=lambda done, steps: landed[:kept[0]], on_step=checkpoint, **add_timing())


def add_timing():
    """An add's own pace: state["addSeconds"] (4 s by default) and
    state["planSeconds"], the silence before its first op.progress."""
    return {"seconds": float(state.get("addSeconds") or 4.0), "quiet": float(state.get("planSeconds") or 0.0)}


def add_folder(args):
    _, parent, path = (list(args) + ["", ROOT_ID, ""])[:3]
    bad = a_dir(parent)
    if bad:
        return bad
    return start_op("add", ADDED_SIZE, lambda: add_one(parent, path, True), items=1, **add_timing())


def replace_file(args):
    """Replace(id, fileID, path): the in-place edit, cancellable like an
    add."""
    _, rid, _path = (list(args) + ["", "", ""])[:3]
    if record(rid) is None:
        return Err("file.not_found")
    return start_op("replace", ADDED_SIZE, lambda: None, items=1)


# The four policies of APP.md 3 (ruled 2026-09-10). Replace is the default
# when none is given - the wizard default of every archiver - and anything
# else is params: the old code treated an unknown word as skip, which would
# now silently mean "not replace".
EXTRACT_POLICIES = ("replace", "skip", "rename", "ask")


def extract_plan(ids):
    """The records an Extract would write, parents first: each selected
    record, everything live beneath a selected directory and the ancestors
    of all of them, the all-zero id meaning the whole archive. An empty
    plan is file.not_found."""
    if ROOT_ID in (ids or []):
        want = {r["id"] for r in state["records"]}
    else:
        want = set()
        for rid in ids or []:
            r = record(rid)
            if r is None:
                continue
            want |= {rid} | set(subtree(rid))
            at = r["parentId"]
            while at != ROOT_ID and record(at) is not None:
                want.add(at)
                at = record(at)["parentId"]
    out = []

    def walk(pid):
        for c in children(pid):
            if c["id"] in want:
                out.append(c)
                if c["isDir"]:
                    walk(c["id"])
    walk(ROOT_ID)
    return out


def under(dest, p):
    """Where a record lands: the destination plus its path in the archive,
    which is what the core joins (APP.md 3)."""
    return dest.rstrip("/\\") + "\\" + p.replace("/", "\\")


def valid_name(name):
    """R20 as far as the mock judges it: one non-empty element, no slash
    or other forbidden character, no trailing space or dot, at most 255
    code units."""
    if not name or name in (".", "..") or len(name.encode("utf-16-le")) // 2 > 255:
        return False
    if any(c in '\\/:*?"<>|' or ord(c) < 32 for c in name):
        return False
    return name[-1] not in " ."


def extract(args):
    """Extract(id, recordIDs, dir, policy, names): the all-zero id among
    the records is the whole archive; an empty list is params, never
    everything. Nothing is recorded about the destination - the dialog is
    prefilled from the archive's own folder, and no folder is kept from the
    last time (ruled 2026-09-10). `ask` extracts everything that collides
    with nothing and reports each collision as a `conflict` outcome
    carrying the existing file's size and date, for the page to ask about
    and re-issue. `names` maps a record id to the one path element it is
    written under in this extract only - what Shorten and Rename... send
    after a name_refused - a directory's new name carrying its subtree; a
    name that breaks R20, or an id that is not a record's, is params. The
    destination's refusals (state["refuse"]) are per record: a leaf too
    long is name_refused, a path too long path_refused - a folder's once,
    with nothing beneath it - and the rest is written."""
    ids, dest, policy, names = (list(args) + ["", [], "", "", None])[1:5]
    if not ids:
        return Err("params")
    policy = policy or "replace"
    if policy not in EXTRACT_POLICIES:
        return Err("params")
    names = dict(names or {})
    for k, v in names.items():
        if k == ROOT_ID or record(k) is None or not valid_name(v):
            return Err("params")
    plan = extract_plan(ids)
    files = [r for r in plan if not r["isDir"]]
    if not files:
        return Err("file.not_found")
    total = sum(r["size"] for r in files) or ADDED_SIZE
    here = state["inDestination"]
    limits = state["refuse"]

    def out_path(r):
        """The path written under the destination: the archive path with
        every renamed element - the record's own, or an ancestor's -
        replaced for this extract."""
        parts, at = [], r
        while at is not None and at["id"] != ROOT_ID:
            parts.append(names.get(at["id"], at["name"]))
            at = record(at["parentId"])
        return "/".join(reversed(parts))

    def commit():
        out = []
        refused_dirs = set()
        for r in plan:
            p = path_of(r)
            rel = out_path(r)
            full = under(dest, rel)
            # A folder the destination refused takes its subtree with it:
            # reported once, for its top (APP.md 3).
            at = r["parentId"]
            skip = False
            while at != ROOT_ID:
                if at in refused_dirs:
                    skip = True
                    break
                at = record(at)["parentId"] if record(at) else ROOT_ID
            if skip:
                continue
            # Every extract outcome carries the record's id and the archive
            # copy's size and date (APP.md 3, ruled 2026-09-10): the page
            # walks nothing for its compare list or its re-issue.
            res = {"path": full, "name": p, "isDir": r["isDir"], "outcome": "created" if r["isDir"] else "extracted",
                   "id": r["id"], "size": 0 if r["isDir"] else r["size"], "modifiedAt": r["modifiedAt"]}
            leaf = rel.split("/")[-1]
            if r["isDir"]:
                if len(full) > limits["pathOver"]:
                    res["outcome"], res["code"] = "path_refused", "file.path_refused"
                    refused_dirs.add(r["id"])
                out.append(res)
                continue
            if len(full) - len(leaf) > limits["pathOver"]:
                # The temporary in that folder is what the volume refuses:
                # the path, and no name helps.
                res["outcome"], res["code"] = "path_refused", "file.path_refused"
            elif len(leaf) > limits["nameOver"]:
                res["outcome"], res["code"] = "name_refused", "file.name_refused"
            else:
                existing = here.get(rel)
                if existing is not None:
                    if policy == "skip":
                        res["outcome"] = "skipped"
                    elif policy == "ask":
                        res["outcome"] = "conflict"
                        res["existing"] = dict(existing)
                    elif policy == "rename":
                        res["path"] = full + " (2)"
                    else:
                        here.pop(rel, None)  # replaced: the destination holds ours now
            out.append(res)
        return out

    def written(done_steps, steps):
        """What a cancelled extract reports: the files it had written when
        the cancel landed, as the core's extractItems answers them - it
        checks between files and keeps what is on disk (APP.md 2.3)."""
        n = len(files) * done_steps // steps
        return [{"path": under(dest, out_path(r)), "name": path_of(r), "isDir": False, "outcome": "extracted",
                 "id": r["id"], "size": r["size"], "modifiedAt": r["modifiedAt"]} for r in files[:n]]

    return start_op("extract", total, commit, seconds=float(state.get("extractSeconds", 4.0)), items=len(files),
                    policy=policy, destination=dest, on_cancel=written)


# ---- the drag out of the window (APP.md 3, ruled 2026-09-10/11) --------
#
# The staged route: one native drag per gesture, the staging folder under
# %LOCALAPPDATA%\Enfold\drag, the files written by the drop's own request
# after the button's release - the strip's byte bar - and then that same bar
# standing full while the target finishes the drop. The drop is synchronous
# (APP.md 3, ruled 2026-09-11: the data object offers no
# IDataObjectAsyncCapability, so the target has to finish inside Drop),
# which here means Shell.DragOut does not answer until the whole thing is
# over, and the operation ends when it does. The mock has no OLE and no
# Explorer, so the phases run on a clock.

DRAG_ROOT = "C:\\Users\\me\\AppData\\Local\\Enfold\\drag\\"
DRAG_HOVER = 1.0       # the hover, before the fake release
DRAG_PREPARING = 3.0   # the drop's request running the extraction
DRAG_AWAITING = 2.5    # the target's own copy, inside its Drop
DRAG_TICK = 0.1        # how often a waiting phase looks for a cancel

# One native drag at a time (APP.md 3 "One gesture"): a second DragOut is
# drag.busy while DoDragDrop would still be running, which the synchronous
# drop makes the whole of the drag - the call returns when the target has
# finished (the Go core's Begin/Run contract).
drag_running = threading.Lock()


def drag_plan(ids):
    """The records a drag stages, each with its path under the items
    folder: every selected record at the top under its own name, wherever
    it sits in the tree, and a selected directory's whole subtree beneath
    it - never the ancestors up to the root, which an extract writes and a
    drag does not (APP.md 3, dragout.go). The walk goes from the root
    through every folder, selected or not, so a selection inside an
    unselected parent is staged too (the outside review's finding 10 on the
    mock: it was skipped, and the plan came out empty)."""
    want = set(ids)
    out = []

    def walk(pid, under):
        for c in children(pid):
            if under is not None:
                rel = under + "\\" + c["name"]
            elif c["id"] in want:
                rel = c["name"]
            else:
                rel = None
            if rel is not None:
                out.append((c, rel))
            if c["isDir"]:
                walk(c["id"], rel)
    walk(ROOT_ID, None)
    return out


def drag_out(args):
    """Shell.DragOut(archiveID, recordIDs): blocks until DoDragDrop would
    return, which under the synchronous drop is when the target has
    finished - at once for a self-drop - and answers the DragOutResult. The
    dragout operation it registers is the strip's: "dragging" during the
    hover, "preparing" by bytes, "awaiting" with the bar full while the
    target copies, and op.done with dragResult saying how it ended -
    moved, copied, cancelled, refused, self_drop or failed. DragItems is
    what the gesture named, folders included, which is what the strip
    counts ("Dragging 2 items", then "Extracting 2 items"); Items is the files the extraction
    writes, which is what the bar measures. An empty selection or the root
    is params, an id that is not live file.not_found, two records that
    would take one name at the top file.exists, and a second drag while the
    first has not returned drag.busy."""
    archive_id, ids = (list(args) + ["", []])[:2]
    if state.get("mounted") != archive_id:
        return Err("archive.not_open")
    ids = ids or []
    if not ids or ROOT_ID in ids:
        return Err("params")
    if not drag_running.acquire(blocking=False):
        return Err("drag.busy")
    try:
        return run_drag(archive_id, ids)
    finally:
        drag_running.release()


def run_drag(archive_id, ids):
    """The drag itself, under the running lock: what drag_out answers."""
    tops = []
    for rid in ids:
        r = record(rid)
        if r is None:
            return Err("file.not_found")
        tops.append(r["name"].lower())
    if len(set(tops)) != len(tops):
        return Err("file.exists")
    plan = drag_plan(ids)
    files = [r for r, _ in plan if not r["isDir"]]
    total = sum(r["size"] for r in files)
    folder = DRAG_ROOT + secrets.token_hex(4)
    self_drop = bool(state["drag"].get("selfDrop"))
    fail = state["drag"].get("fail") or ""
    skip = bool(state["drag"].get("skip"))

    state["nextOp"] = state.get("nextOp", 0) + 1
    op_id = "op%d" % state["nextOp"]
    op = {"id": op_id, "kind": "dragout", "archiveId": archive_id, "done": 0, "total": 0,
          "items": len(files), "dragItems": len(ids), "phase": "dragging",
          "startedAt": int(time.time()), "finished": False,
          "results": [], "returned": 0}
    state["ops"][op_id] = op
    emit("op.progress", op_view(op))

    def outcome(planned, code=""):
        # The path is the drag's folder, then items, then the record's
        # place beneath a selected top (dragout.Result.Folder).
        r, rel = planned
        res = {"path": folder + "\\items\\" + rel, "name": path_of(r), "isDir": r["isDir"],
               "outcome": "created" if r["isDir"] else "extracted",
               "id": r["id"], "size": 0 if r["isDir"] else r["size"], "modifiedAt": r["modifiedAt"]}
        if code:
            res["outcome"], res["code"] = "failed", code
        return res

    returned = threading.Event()
    result = {"selfDrop": False, "extracted": False, "effect": 0, "folder": folder, "opId": op_id}

    def end(reason, error="", results=None):
        op["finished"] = True
        op["dragResult"] = reason
        if error:
            op["error"] = error
        if results is not None:
            op["results"] = results
        emit("op.done", op_view(op))
        returned.set()
        finish_drain(archive_id)

    def run():
        time.sleep(DRAG_HOVER)
        if op.get("cancelled"):
            return end("cancelled", "op.cancelled")
        if self_drop:
            # The button came up over Enfold's own window: nothing is
            # extracted, the folder goes at once, and the page performs
            # the Move (APP.md 3).
            result["selfDrop"] = True
            return end("self_drop")
        op["phase"], op["total"] = "preparing", total
        emit("op.progress", op_view(op))
        steps = 24
        for i in range(1, steps + 1):
            time.sleep(DRAG_PREPARING / steps)
            if op.get("cancelled"):
                # The cancel fails the drop's request and Explorer
                # abandons the drop.
                return end("cancelled", "op.cancelled")
            if fail and i == steps // 2:
                # A record could not be written: the request fails rather
                # than hand out half-written files, and the drag ends
                # failed with the extraction's code - refused is a target
                # that let the data object go without ever asking.
                out = [outcome(pl) for pl in plan[:-1]] + [outcome(plan[-1], fail)] if plan else []
                return end("failed", fail, out)
            op["done"] = total * i // steps
            emit("op.progress", op_view(op))
        # The staging is done and the target has the paths: the bar stays
        # where it is, full, with nothing to cancel, while the target
        # finishes the drop inside its own Drop (APP.md 3). DoDragDrop has
        # not returned yet, so neither has the call.
        op["phase"], op["done"] = "awaiting", total
        emit("op.progress", op_view(op))
        result["extracted"] = True
        # A cancel or a Close while awaiting ends the operation there and
        # then as cancelled, like the core: nothing of the drag is left to
        # end - the files are Explorer's - and the strip must not linger
        # behind a page that has closed (dragout.go wait).
        waited = 0.0
        while waited < DRAG_AWAITING:
            time.sleep(DRAG_TICK)
            waited += DRAG_TICK
            if op.get("cancelled"):
                return end("cancelled", "op.cancelled")
        if skip:
            # The user answered Skip to the target's conflict dialog, or
            # cancelled it: DoDragDrop comes back with DROPEFFECT_NONE and
            # the drop is over - cancelled, and the strip goes (APP.md 3,
            # ruled 2026-09-11 after the drag that hung on exactly this).
            return end("cancelled")
        result["effect"] = 2  # DROPEFFECT_MOVE: a same-volume drop is one rename
        end("moved", results=[outcome(pl) for pl in plan])

    threading.Thread(target=run, daemon=True).start()
    returned.wait()
    return result


# ---- an archive's lifetime (APP.md 2.3, ruled 2026-09-10) --------------
#
# An open archive has no timeout of its own. Leaving its page closes it at
# once - Archives.Leave - or, while one of its own operations still runs,
# when that operation ends (draining: nothing new is admitted meanwhile);
# *Close archive* is the kill switch, which closes it whatever is reading it
# and cancels the operation. The Archives page's own operations never ask
# for it to be opened first: they open it themselves, run, and close it
# again.

def open_count():
    return len([a for a in state["archives"] if a.get("open")])


def mounted_only(method):
    """Every Archive-service method is the mounted page's (APP.md 2.3):
    an archive that is not mounted - never opened, left, closed, draining -
    answers archive.not_open, the token notwithstanding. CancelOp and Op
    are not wrapped: they stay allowed."""
    def guarded(args):
        if not args or state.get("mounted") != args[0]:
            return Err("archive.not_open")
        return method(args)
    guarded.__name__ = getattr(method, "__name__", "method")
    return guarded


def preview_url(args):
    """PreviewURL(id, fileID): the loopback URL the mock itself serves, under
    the token minted at Open (APP.md 4)."""
    return "http://127.0.0.1:%d/p/%s/%s" % (PORT, state["token"], (list(args) + ["", ""])[1])


def open_archive(args):
    """Archives.Open(id): the page has it now. It needs the session
    (APP.md 2.3, "What stays usable after a lock") - unless this page
    already has it, in which case the lock preserved it and Open answers
    Stat as before. A token is minted for the previews; any earlier one is
    forgotten with the archive it belonged to. state["openSeconds"] holds
    the answer back that long (default 0), so an open from the list can be
    seen waiting - the pending ring in the row's status cell."""
    time.sleep(float(state.get("openSeconds", 0)))
    a = archive(args[0]) if args else None
    if a is None:
        return Err("archive.not_found")
    if state["vault"]["state"] != "unlocked" and state.get("mounted") != a["id"]:
        return Err("vault.needs_unlock")
    if state.get("mounted") != a["id"]:
        state["mounted"] = a["id"]
        state["token"] = secrets.token_hex(16)
    a["open"] = True
    a["draining"] = False
    state["vault"]["openArchives"] = open_count()
    return stat()


def leaf(p):
    """The last segment of a path in either slash."""
    return p.replace("\\", "/").rsplit("/", 1)[-1]


def same_place(a, b):
    """Two paths naming one file, as far as text can say: separators
    unified and case ignored, which stands in for the core's own resolve
    of links and short names (APP.md 14)."""
    return bool(a) and bool(b) and a.replace("\\", "/").lower() == b.replace("\\", "/").lower()


def open_path(args):
    """Archives.OpenPath(path): the archive a *file* is, for Explorer -
    a double-click, an Open with, a path on the command line (APP.md 14,
    decision 4). The core reads the file's plaintext envelope and finds
    the record by the archive_id in it, never by the name; the mock has no
    envelopes, so the leaf stands in for the id and the extension for the
    magic. What each answer plays:

    - a path a record carries: that archive opens, as a double-click of
      its row opens it;
    - the same leaf at another folder: the record follows the file that
      has just proved where it is (relocated - the write Locate... makes)
      and the archive opens;
    - any other .efd: archive.key_not_in_vault, the file untouched, and
      the page offers Import records...;
    - anything that is not an .efd: archive.not_an_archive, a toast;
    - a locked vault: vault.needs_unlock, whereupon the page shows the
      lock scene and keeps the path for after the unlock;
    - a forgotten record: archive.forgotten;
    - a copy of an archive that is already open, at another path:
      archive.open_elsewhere, carrying the file the handle is on, which
      the toast names. Nothing is opened and nothing is recorded."""
    path = (list(args) + [""])[0]
    if not path:
        return Err("params")
    if not path.lower().endswith(".efd"):
        return Err("archive.not_an_archive")
    if state["vault"]["state"] != "unlocked":
        return Err("vault.needs_unlock")
    relocated = False
    a = next((x for x in state["archives"] if same_place(x["path"], path)), None)
    if a is None:
        a = next((x for x in state["archives"] if leaf(x["path"]) == leaf(path)), None)
        relocated = a is not None
    if a is None:
        return Err("archive.key_not_in_vault")
    if a.get("forgottenAt"):
        return Err("archive.forgotten")
    # One handle per archive (APP.md 2.3): a second copy of an archive
    # that is already open cannot be opened, and recording it would leave
    # the registry naming a file the page is not reading. The refusal
    # names the file the handle is on; the same file is no refusal at all.
    if state.get("mounted") == a["id"] and not same_place(a["path"], path):
        return Err("archive.open_elsewhere", path=a["path"])
    if relocated:
        a["path"] = path
        emit("archives.changed", {"purged": []})
    out = open_archive([a["id"]])
    if isinstance(out, Err):
        return out
    return {"archiveId": a["id"], "relocated": relocated}


def note_open_seq():
    """Raise the request high-water mark to anything staged (APP.md 14).
    Called when a request is staged from outside and again when
    PendingOpen consumes one - before it is cleared, or a preview fired
    after a consumed staged seq would reuse it and the page, which opens
    each numbered request once, would drop it in silence."""
    state["openSeq"] = max(state.get("openSeq", 0), (state.get("pendingOpen") or {}).get("seq", 0))


def next_open_seq():
    """The number of the next request queued."""
    note_open_seq()
    state["openSeq"] += 1
    return state["openSeq"]


def pending_open(args=None):
    """Shell.PendingOpen(): the launch's own "open this from Explorer",
    which the page asks for at boot because there was no page to emit it
    to (APP.md 14). The ask is the take, so it is handed over once; Seq 0
    is nothing waiting. Stage one with POST /mock/state
    {"pendingOpen": {"seq": 1, "path": "D:/Archives/x.efd", "rest": []}}
    and reload."""
    req = state.get("pendingOpen") or {"seq": 0, "path": "", "rest": []}
    note_open_seq()
    state["pendingOpen"] = {"seq": 0, "path": "", "rest": []}
    return req


def shell_open(body):
    """The shell.open a second launch emits (APP.md 14): its page is
    already up, so it is told rather than asked. "path" names one file,
    "paths" several - the first is opened and the rest are counted in a
    toast - and neither names the first archive of the list."""
    paths = body.get("paths") or ([body["path"]] if body.get("path") else [])
    if not paths:
        paths = [state["archives"][0]["path"]]
    req = {"seq": next_open_seq(), "path": paths[0], "rest": list(paths[1:])}
    # Staged as well as emitted, exactly as the shell does it: a second
    # launch may be the one recreating a window whose page is not
    # listening yet, so the slot is the backstop and the event is the
    # fast path. A page that hears the event empties the slot itself.
    state["pendingOpen"] = dict(req)
    emit("shell.open", req)
    return req


def leave_archive(args):
    """Archives.Leave(id): the page left it. Nothing new is admitted from
    this moment - the methods answer archive.not_open and the preview URL
    404 - and it closes at once, its keys gone, unless one of its own
    operations still runs, in which case it is DRAINING: the row keeps
    open: true until that operation ends, then archives.changed says
    open: false (APP.md 2.3). An archive that is not open answers nil: it
    had already been left."""
    a = archive(args[0]) if args else None
    if a is None:
        return None
    if state.get("mounted") == a["id"]:
        state["mounted"] = None
        state["token"] = ""
    if a.get("open") and running_ops(a["id"]):
        a["draining"] = True
    else:
        a["draining"] = False
        a["open"] = False
    state["vault"]["openArchives"] = open_count()
    return None


def close_archive(args):
    """Archives.Close(id): the kill switch. It closes now, readers or not,
    dropping every in-flight body and cancelling an operation of its own
    that is running - the op ends with op.cancelled - and never waits
    behind one (APP.md 2.3)."""
    a = archive(args[0]) if args else None
    if a is None:
        return None
    for o in running_ops(a["id"]):
        o["cancelled"] = True
    if state.get("mounted") == a["id"]:
        state["mounted"] = None
        state["token"] = ""
    a["draining"] = False
    a["open"] = False
    state["vault"]["openArchives"] = open_count()
    # The core's close announces the list and the status (archives.go):
    # the lock screen's and the banners' names follow it (direction 9).
    emit("archives.changed", {"purged": []})
    emit_status()
    return None


def close_all(args=None):
    """Archives.CloseAll(): every open archive closed as Close closes one;
    the answer is the ids that stayed open - none here, since the mock
    holds no handle a compaction would keep (archives.go CloseAllArchives).
    The locked banners' *Close all* and the lock screen's *Close them*."""
    for a in state["archives"]:
        if a.get("open"):
            for o in running_ops(a["id"]):
                o["cancelled"] = True
            a["open"] = False
            a["draining"] = False
    state["mounted"] = None
    state["token"] = ""
    state["vault"]["openArchives"] = open_count()
    emit("archives.changed", {"purged": []})
    emit_status()
    return []


def lock_vault(args=None):
    """Vault.Lock(): the lock trigger, accepted in every state (session.go
    LockNow). An unlocked vault turns Locked and says so; the archives the
    page holds stay open, as the core's do (APP.md 2.3). The Tampered
    banner's *Replace with a copy...* on a page locks first this way, and
    so does the foot's *Lock now*. As the core's lockLocked does, the lock
    of an unlocked vault clears "tampered" and its reason and keeps the
    vault.tampered warning, so "locked after a Tampered unlock" stages
    itself; a vault already Locked is left as it is (the page asks such a
    vault for no lock)."""
    v = state["vault"]
    if v.get("state") == "unlocked":
        # A lock cancels the ceremony a dialog's act runs, as the core's
        # LockNow does, so no act outlives the session it began in.
        end_act()
        v.update({"state": "locked", "locksAt": 0, "absoluteAt": 0, "idleEffectiveMinutes": 0, "absoluteEffectiveMinutes": 0,
                  "tampered": False, "tamperedReason": ""})
        # The factory management key's notice stands until the lock
        # (session.go lockLocked, FORMAT Revision 3).
        v["warnings"] = [w for w in v.get("warnings") or [] if w != FACTORY_KEY]
        emit_status()
    return None


def mark_open(names):
    """POST /mock/state {"openNames": [...]}: exactly the archives named are
    open in this process - a knob for "opened" while Locked, which the page
    cannot reach by itself past the first (Archives.Open needs the session).
    The archive the page has mounted stays mounted only if it is named."""
    for a in state["archives"]:
        a["open"] = a["name"] in names
        a["draining"] = False
    if state.get("mounted") and not (archive(state["mounted"]) or {}).get("open"):
        state["mounted"] = None
        state["token"] = ""
    state["vault"]["openArchives"] = open_count()
    emit("archives.changed", {"purged": []})
    emit_status()


def record_op(kind, args, total, seconds=4.0, phase=""):
    """A record-level operation from the Archives page - Verify, Compact,
    Rotate key. It runs whether or not the archive's page is open: while
    the vault is unlocked the core unwraps the key with the session's KWK,
    opens the file for the operation and closes it again (APP.md 2.3, ruled
    2026-09-10). An archive left closed stays closed."""
    a = archive(args[0]) if args else None
    if a is None:
        return Err("archive.not_found")
    if state["vault"]["state"] != "unlocked":
        return Err("vault.needs_unlock")
    if kind == "compact" and state.get("compactRoom") is not None:
        # The drive's check before a byte is written (ruled 2026-11-04):
        # the fresh copy needs about Size - FreeSpace.
        if a["id"] == state["stat"]["id"]:
            need = max(0, state["stat"]["size"] - state["stat"]["freeSpace"])
        else:
            need = max(0, a["storedSize"] - a.get("freeSpace", 0))
        room = int(state["compactRoom"])
        if room < need:
            vol = a["path"][:2].upper() if re.match(r"^[A-Za-z]:", a["path"]) else ""
            return Err("archive.compact_no_space", needed=need, free=room, volume=vol)

    def commit():
        if kind == "rotate":
            a["keyVersion"] += 1
        if kind == "compact":
            # What a compaction gives back is the file's own shrinking - its
            # size before less its size after, as the core's OpView.Returned
            # says it (APP.md 2.3, direction 4): here the unused space the
            # staged archive carries, the open one's from its status line,
            # so Photos 2024 says "Compacted Photos 2024: 2.9 GB given
            # back" and an archive with none says 0.
            given = a.get("freeSpace", 0)
            if a["id"] == state["stat"]["id"]:
                st = state["stat"]
                given = st["freeSpace"]
                st["size"] = max(0, st["size"] - st["freeSpace"])
                st["freeSpace"] = 0
                state["reclaimFig"] = fig_of(0, 0, True)
            a["freeSpace"] = 0
            a["storedSize"] = max(0, a["storedSize"] - given)
            # The commit runs on the operation's thread, once start_op has
            # answered the id below.
            state["ops"][op_id]["returned"] = given
        if kind == "verify":
            a["hashBehind"] = 0
        return None

    op_id = start_op(kind, total, commit, seconds=seconds, phase=phase, archive_id=a["id"])
    return op_id


# The paths the core's presence pass probes (APP.md 13): a local fixed
# volume only. The mock has no volume API, so a drive-letter path stands
# for one; a UNC path and a /Volumes path (another platform's syntax) are
# never probed.
LOCAL_FIXED = re.compile(r"^[A-Za-z]:[\\/]")


TIMEOUT_KEYS = ("idleMinutes", "absoluteMinutes", "timeoutsFromVault", "timeoutsAdjustable")


def settings_get(args=None):
    """Settings.Get: the settings, with the lock times the core reads from
    the vault's registry only while Unlocked - 0, 0 and timeoutsFromVault
    false otherwise, as GetSettings answers (APP.md 3, Settings). The mock
    keeps the registry's values in state["settings"] all the same."""
    s = dict(state["settings"])
    if state["vault"].get("state") != "unlocked":
        s.update({"idleMinutes": 0, "absoluteMinutes": 0, "timeoutsFromVault": False, "timeoutsAdjustable": False})
    return s


def settings_set(args):
    """Settings.Set: the page's whole struct, merged. A new displayName moves
    the status's name with it and emits vault.state, as the core does. The
    lock times are taken only from a struct that carries timeoutsFromVault
    true - a read made while Unlocked - and only while Unlocked, as the
    core's SetSettings takes them (ruled 2026-10-19); otherwise the
    registry's stand. Named, so failNext {"settings_set": code} refuses the
    next write once; state["settingsSeconds"] holds every write that long
    first, for the pending ring on a choice (APP.md 6, direction 10)."""
    time.sleep(float(state.get("settingsSeconds") or 0))
    if not args:
        return None
    s = dict(args[0] or {})
    timed = bool(s.get("timeoutsFromVault")) and state["vault"].get("state") == "unlocked"
    for k in TIMEOUT_KEYS:
        if k in ("timeoutsFromVault", "timeoutsAdjustable") or not timed:
            s.pop(k, None)
    state["settings"].update(s)
    v = state["vault"]
    name = s.get("displayName") or ""
    if name and v.get("path") and v.get("displayName") != name:
        v["displayName"] = name
        emit_status()
    return None


def check_files(args=None):
    """Archives.CheckFiles() answers when its pass has ended, with what the
    pass measured and what it found missing - {"probed", "missing"}, the
    core's CheckReport - for *Find missing files*' line (APP.md 13,
    direction 4). Measured is every record not forgotten whose path is a
    local fixed one; missing is those of them carrying the
    archive.file_missing note. On the staged list that is three probed -
    Photos 2024, Tax returns (hidden, still checked), Passport scans - and
    one missing; Family videos (/Volumes) and the forgotten laptop backup
    (UNC) are counted in neither. The pass takes state["checkSeconds"]
    (0.8 s unless staged) so the page's busy state can be seen; a locked
    vault answers vault.needs_unlock, as the core's session gate does."""
    if state["vault"]["state"] != "unlocked":
        return Err("vault.needs_unlock")
    time.sleep(float(state.get("checkSeconds", 0.8)))
    probed = missing = 0
    for a in state["archives"]:
        if a.get("forgottenAt") or not LOCAL_FIXED.match(a.get("path") or ""):
            continue
        probed += 1
        if a.get("note") == "archive.file_missing":
            missing += 1
    return {"probed": probed, "missing": missing}


def two_ops(body):
    """POST /mock/preview {"name": "ops", "count": 2} - two operations at
    once on two archives, for the foot's ops flyout (direction 4): an add of
    three files on Family videos and a Compact of Photos 2024, which ends
    "Compacted Photos 2024: 2.9 GB given back". "count": 1 starts the add
    alone; 3 adds a Verify of Tax returns. "seconds" (default 12) is how
    long each runs, long enough to open the flyout and shoot it; "add",
    "compact" and "verify" name other archives by id. They run on the
    Archives page's terms - the archive opened for the operation and closed
    after (APP.md 2.3) - so the vault must be unlocked: a locked one answers
    {"error": "vault.needs_unlock"} and starts nothing. Answers the ids
    started, in that order. The same two by hand, from the page: Add files
    on one archive's page, then Compact another from the Archives page."""
    if state["vault"]["state"] != "unlocked":
        return {"error": "vault.needs_unlock"}
    count = int(body.get("count", 2))
    seconds = float(body.get("seconds", 12))
    started = []
    add_to = archive(body.get("add") or "b2" * 16)
    if add_to is None:
        return {"error": "archive.not_found"}
    files = 3
    mounted = state.get("mounted") == add_to["id"]
    if not mounted:
        # An add is the archive page's own operation, so on an archive whose
        # page is not the one showing it is one the user began there and
        # then left: the archive is DRAINING, open until the add ends
        # (APP.md 2.3), and finish_drain closes it then.
        add_to["open"] = True
        add_to["draining"] = True
        state["vault"]["openArchives"] = open_count()
        emit("archives.changed", {"purged": []})
        emit_status()

    def added():
        if mounted:
            for n in ("IMG_2041.jpg", "IMG_2042.jpg", "IMG_2043.jpg"):
                add_one(ROOT_ID, "D:/Pictures/" + n, False)
        add_to["files"] = add_to.get("files", 0) + files
        add_to["storedSize"] += ADDED_SIZE * files
        add_to["lastWrittenAt"] = int(time.time())

    started.append(start_op("add", ADDED_SIZE * files, added, seconds=seconds, items=files,
                            archive_id=add_to["id"]))
    for kind, default, total in (("compact", "a1" * 16, 8_000_000_000), ("verify", "c3" * 16, 4_000_000_000)):
        if len(started) >= count:
            break
        out = record_op(kind, [body.get(kind) or default], total, seconds=seconds,
                        phase="compacting" if kind == "compact" else "")
        if isinstance(out, Err):
            return {"error": out.code, "started": started}
        started.append(out)
    return started


def activity(args=None):
    """Vault.Activity: the session saw input, so the idle deadline moves to
    now plus the idle minutes and the status is emitted once, as the core's
    grant does (session.go Activity) - the foot's Stay unlocked and every
    press the page reports. Nothing while the vault is not unlocked."""
    v = state["vault"]
    if v["state"] != "unlocked":
        return None
    idle = v.get("idleEffectiveMinutes") or 10
    v["locksAt"] = int(time.time()) + idle * 60
    emit_status()
    return None


def vault_status(args=None):
    """Status carries Ops so a window recreated mid-operation recovers the
    progress it was showing (APP.md 2.4). Named, not a lambda, so that
    POST /mock/state {"failNext": {"vault_status": "internal"}} can refuse
    the first Status once - the boot failure with Retry (2.4). "opened"
    names the open archives by name, as the core's VaultStatus.Opened
    does (APP.md 2.3)."""
    v = dict(state["vault"])
    v["ops"] = [op_view(o) for o in state["ops"].values() if not o["finished"]]
    v["openArchives"] = state["vault"]["openArchives"]
    v["opened"] = opened()
    # The retirement's barrier (2.4): retireOwed is the core's cached fact,
    # known while Locked too, and the warning stands only once an attempt
    # failed - a file merely owed, as after a crash, carries none.
    owed = state.get("retire_owed")
    v["retireOwed"] = bool(owed)
    v["warnings"] = [w for w in v.get("warnings") or [] if w != "vault.retire_owed"]
    if owed and owed != "owed":
        v["warnings"].append("vault.retire_owed")
    return v


def opened():
    """VaultStatus.opened: [{id, name}] of the archives open here, sorted
    by name with case aside and then by id, as the core sorts them."""
    refs = [{"id": a["id"], "name": a["name"]} for a in state["archives"] if a.get("open")]
    return sorted(refs, key=lambda r: (r["name"].lower(), r["id"]))


def backup_status(args=None):
    """Vault.BackupStatus(): the last backup's time and what it lacks
    (APP.md 13). The counts are 0 unless the vault is unlocked and not
    tampered - only an unlocked registry is read, as in the core - and
    "at" stands either way. Named, so failNext can refuse it. vaultRekeyed
    and keysReplaced follow the counts, and are said only of a backup
    recorded here (keys.go BackupStatus: no stamp, nothing to be behind)."""
    b = state.get("backup") or {}
    v = state["vault"]
    out = {"at": int(b.get("at", 0)), "archives": 0, "missing": 0, "rekeyed": 0,
           "vaultRekeyed": False, "keysReplaced": False}
    if v.get("state") == "unlocked" and not v.get("tampered"):
        for k in ("archives", "missing", "rekeyed"):
            out[k] = int(b.get(k, 0))
        if out["at"]:
            for k in ("vaultRekeyed", "keysReplaced"):
                out[k] = bool(b.get(k, False))
    return out


def last_export_at(args=None):
    """Vault.LastExportAt(): the same "at" BackupStatus answers, so one
    knob words both (APP.md 13)."""
    return int((state.get("backup") or {}).get("at", 0))


def open_data_folder(args=None):
    """Shell.OpenDataFolder(): the boot failure's Open data folder (APP.md
    2.4). No Explorer here: the ask is counted and answered None."""
    state["dataFolderOpened"] = state.get("dataFolderOpened", 0) + 1
    return None


def clipboard_files(args=None):
    """Shell.ClipboardFiles(): Paste's source (APP.md 3, 6; ruled
    2026-10-26) - the files state["clipboard"] stages, answered as the core
    answers them: files never null, and move false when there are none.
    Named, so failNext {"clipboard_files": "io"} can refuse it."""
    c = state.get("clipboard") or {}
    files = [{"path": str(f.get("path", "")), "isDir": bool(f.get("isDir"))}
             for f in (c.get("files") or []) if f.get("path")]
    return {"files": files, "move": bool(c.get("move")) and bool(files)}


def create_archive(args):
    """Archives.Create(path, name, method) since the ruling of 2026-09-08:
    the compression method is the record's, chosen once and obeyed by every
    later writer (FORMAT.md 7.1). A path that already holds a file is
    refused with archive.exists, as the core's O_EXCL create is - Enfold
    never overwrites a file it did not make."""
    path, name, method = (list(args) + ["", "", "normal"])[:3]
    if any(a["path"] == path for a in state["archives"]):
        return Err("archive.exists")
    a = {
        "id": ("%02x" % (len(state["archives"]) + 16)) * 16, "name": name or "New archive",
        "path": path or "D:/Archives/new.efd", "storedSize": 0, "lastWrittenAt": NOW,
        "keyVersion": 1, "open": False, "receiptOwed": False,
        "method": method or "normal", "hidden": False, "hashBehind": 0, "files": 0,
        "freeSpace": 0, "description": "", "forgottenAt": 0,
    }
    state["archives"].append(a)
    return a["id"]


def listed(show_hidden):
    return [decorated(a) for a in state["archives"] if show_hidden or (not a["hidden"] and not a.get("forgottenAt"))]


def decorated(a):
    """A row as the core decorates an open archive's (archives.go
    decorateLocked): the open handle's size, unused space, Reclaim and
    CompactNeeds - the mounted archive's from its status, none for another
    open one, nothing at all for a closed one, and while it compacts its
    state and no figure."""
    row = dict(a, reclaim=None, compactNeeds=0)
    if not a.get("open"):
        return row
    if a["id"] == state["stat"]["id"]:
        if compacting_now():
            row.update(state="compacting", freeSpace=0)
            return row
        st = state["stat"]
        row.update(storedSize=st["size"], freeSpace=st["freeSpace"], reclaim=reclaim_view(), compactNeeds=compact_needs())
    return row


def close_decided(args):
    """Shell.CloseDecided(action, remember): the close question's answer
    (APP.md 2.4). The service takes "tray" or "quit" and nothing else; with
    remember the answer is written to closeAction through the core's own
    settings, which here is this dict. No window closes and nothing quits -
    the answer is recorded in state["closeDecided"] so the pane can be
    checked against what the shell would have been told."""
    action, remember = (list(args) + ["", False])[:2]
    if action not in ("tray", "quit"):
        return Err("params")
    if remember:
        state["settings"]["closeAction"] = action
    state["closeDecided"].append({"action": action, "remember": bool(remember)})
    return None


# ---- The first way in's ceremonies (APP.md 6, ruled 2026-10-17) -------
#
# CreateVault, ImportFile (a backup: InspectFile here always answers one)
# and FinishSetup play their ceremony, so the dialogs' flow can be seen
# end to end: the password typed in the dialog answers the ceremony's
# Choose prompt from the page, and the next step follows. The page sends a
# secret over the raw channel (System.invoke), which a browser does not
# have; the shim index.html is served with (SHIM, below) posts each
# "secret <kind> <promptId> <value>" to /mock/secret instead, where it
# answers the prompt that stands - or is refused as the core refuses it,
# with secret.refused and the prompt left standing. POST /mock/state
# {"refuseChosen": true} refuses the next chosen password once with
# vault.password_short whatever it is, so the fallback (the panel's password step
# asking the Choose prompt itself) can be seen; the core would refuse it only under
# 8 characters, which the dialog never sends. The YubiKey's own steps are
# timed, never asked: there is no key here.

CEREMONY = {"kind": "", "prompt": None, "answer": None, "cancelled": False, "before": None, "quiet": False, "run": None}
CEREMONY_LOCK = threading.Lock()


def next_seq():
    """One counter for the status and the ceremony, as the core's bump():
    above the scenes PREVIEWS hard-codes, so a ceremony played here is
    always newer than one of them the page has seen."""
    state["vault"]["seq"] = max(state["vault"]["seq"], 10) + 1
    return state["vault"]["seq"]


def emit_status():
    next_seq()
    emit("vault.state", vault_status())


# The re-keying acts' fields the core leaves out of its JSON while they are
# empty (types.go CeremonyState, omitempty): left out here too, so the page
# meets the shape the app sends it.
OMIT_EMPTY = ("phase", "without", "backupError", "retireError", "retireRemnant", "oldIds", "newIds", "after",
              # Switch to a YubiKey...'s two (types.go, omitempty).
              "keepPassword", "generated",
              # FORMAT Revision 3's (types.go, omitempty).
              "willGenerate")


def ceremony_event(kind, step, **extra):
    c = {"seq": next_seq(), "kind": kind, "method": "", "step": step, "promptId": "", "choose": False,
         "slotLabel": "", "recoveryId": "", "retries": 0, "retriesKnown": False, "verified": False,
         "readerCount": 1, "n": 0, "pinAsked": False, "error": "", "removeLabel": "", "insertLabel": "",
         "archives": 0,
         # The acts that re-key (ruled 2026-10-27): whether the act re-keys
         # in its own commit, its phase once proved (commit, backup), the
         # YubiKey a re-keying removal does not ask for, the backup's and
         # the retirement's outcomes, a replacement's keys and the vault
         # the act left (After).
         "rekey": False, "phase": "", "without": "", "backedUp": False, "backupError": "", "retireError": "",
         "retireRemnant": False, "keepIndex": 0, "keepCount": 0, "oldIds": [], "newIds": [], "after": None,
         "keepPassword": False, "generated": False,
         # FORMAT Revision 3: Enfold is about to make a key on the YubiKey
         # read (types.go WillGenerate), the PIN's made-key line.
         "willGenerate": False}
    c.update(extra)
    for k in OMIT_EMPTY:
        if not c[k]:
            del c[k]
    return c


def emit_ceremony(kind, step, **extra):
    c = ceremony_event(kind, step, **extra)
    state["vault"]["ceremony"] = c
    emit("vault.ceremony", c)


def verify_backup(args):
    """Keys.VerifyBackup(path) - *Test that a backup opens...* - parks a
    "verify" ceremony at its recovery-key prompt on a Locked vault, as the
    core's check asks for the backup's recovery key: the vault reads
    Unlocking while it runs (vaultfile.go), so the lock screen's stage
    shows the test begun, "Testing <file>" in its lead. Its Cancel is
    Vault.CancelUnlock, as for any ceremony on the stage. Refused as the
    core's import gate refuses it: vault.unlocked while unlocked,
    ceremony.in_progress while one runs, vault.busy otherwise."""
    v = state["vault"]
    st = v.get("state")
    if st == "unlocked":
        return Err("vault.unlocked")
    if st == "unlocking" or CEREMONY["kind"]:
        return Err("ceremony.in_progress")
    if st not in ("locked", "none"):
        return Err("vault.busy")
    v["state"] = "unlocking"
    emit_status()
    emit_ceremony("verify", "recovery", method="recovery", promptId="vrk-1")
    return None


class Cancelled(Exception):
    pass


def pause(seconds):
    end = time.time() + seconds
    while time.time() < end:
        if CEREMONY["cancelled"]:
            raise Cancelled()
        time.sleep(0.05)


def ask(kind, secret, step, choose=False, prompt_id=None, **extra):
    """A prompt: the ceremony stands at it until the page answers it on
    /mock/secret, or the ceremony is cancelled. extra goes on the event
    (the method the core has named by then); prompt_id, when given, is the
    id the event carries (the core draws one per prompt)."""
    prompt_id = prompt_id or secrets.token_hex(8)
    with CEREMONY_LOCK:
        CEREMONY["prompt"] = {"id": prompt_id, "secret": secret, "choose": choose}
        CEREMONY["answer"] = None
    emit_ceremony(kind, step, promptId=prompt_id, choose=choose, **extra)
    while True:
        pause(0.05)
        with CEREMONY_LOCK:
            if CEREMONY["answer"] is not None:
                value, CEREMONY["answer"] = CEREMONY["answer"], None
                return value


def submit_secret(message):
    """The raw channel's "secret <kind> <promptId> <value>", as the core's
    SubmitSecret takes it: a stale id or kind is ceremony.stale_prompt; a
    chosen password under 8 characters is vault.password_short and the
    prompt stands (so does the knob's refusal)."""
    parts = message.split(" ", 3)
    if len(parts) != 4 or parts[0] != "secret":
        return
    _, kind, prompt_id, value = parts
    with CEREMONY_LOCK:
        p = CEREMONY["prompt"]
        if p is None or p["id"] != prompt_id or p["secret"] != kind:
            emit("secret.refused", {"code": "ceremony.stale_prompt"})
            return
        if kind == "password" and p["choose"] and (len(value) < 8 or state.pop("refuseChosen", False)):
            emit("secret.refused", {"code": "vault.password_short"})
            return
        CEREMONY["prompt"] = None
        CEREMONY["answer"] = value


# The cards' tick as every dialog that shows them opens (lib/firstwayin.ts
# ENTANGLE_DEFAULT; the owner's ruling, ruled 2026-12-06: the password with
# every YubiKey on by default). The page always sends the tick; this is
# what a call made by hand without it gets, the same default.
ENTANGLE_DEFAULT = True


# The serial of the YubiKey a played first way in finds (the create's, the
# adopted backup's, the finished setup's): another than the dialogs' new
# YubiKey (_NEW_KEY), so that one added afterwards is told apart.
FIRST_SERIAL = 18270541


def first_label(label):
    """The first YubiKey's name as the core gives it: the label typed, else
    "YubiKey <serial>" (vaultfile.go firstWayIn, keys.go keyName)."""
    return label or "YubiKey %d" % FIRST_SERIAL


def first_way_in(kind, first, entangle, method="", label=""):
    """The core's firstWayIn: the chosen password first, before the key
    (APP.md 3), then the key's own steps, the touch naming the key as the
    core does (label, else after its serial: first_label). As the core does (enrollToken,
    then waitForOneReader), the token flow opens at SwapKey with nothing to
    remove and then waits at WaitingForKey - under the method the core
    named before, which for a create is none and for an adopted backup is
    the recovery key's, never "token": the page must draw this wait from
    the steps alone. POST /mock/state {"enrolWait": 60} holds the wait that
    many seconds (1.5 by default), so it can be looked at."""
    if first == "password" or entangle:
        ask(kind, "password", "password", choose=True, method=method)
    if first == "token":
        emit_ceremony(kind, "swap_key", method=method, insertLabel="the key to enroll")
        emit_ceremony(kind, "waiting_for_key", method=method, readerCount=0)
        pause(float(state.get("enrolWait", 1.5)))
        emit_ceremony(kind, "touch", method=method, slotLabel=first_label(label), n=1)
        pause(1.5)
    emit_ceremony(kind, "deriving", method=method)
    pause(0.8)


def play(kind, first, entangle, after, label=""):
    """One ceremony of the first way in, on its own thread: the state goes
    to unlocking, the steps play, and `after` lands the ending."""
    if CEREMONY["kind"]:
        return Err("ceremony.in_progress")
    CEREMONY.update({"kind": kind, "prompt": None, "answer": None, "cancelled": False,
                     "before": dict(state["vault"])})
    state["vault"]["state"] = "unlocking"
    # Every ceremony opens at WaitingForKey with no method named (the
    # core's newCeremonyLocked), carried on the status that says Unlocking.
    state["vault"]["ceremony"] = ceremony_event(kind, "waiting_for_key", readerCount=0)
    emit_status()

    def run():
        try:
            method = ""
            if kind != "create":
                # An adopted backup opens with its own recovery key first,
                # and the core names that way in (credential's setMethod).
                method = "recovery"
                emit_ceremony(kind, "waiting_for_key", method=method, readerCount=0)
                ask(kind, "recovery", "recovery", method=method)
                emit_ceremony(kind, "deriving", method=method)
                pause(0.8)
            first_way_in(kind, first, entangle, method, label)
            after()
        except Cancelled:
            back = CEREMONY["before"] or {}
            state["vault"]["state"] = back.get("state", "locked")
            emit_ceremony(kind, "failed", error="ceremony.cancelled")
            state["vault"]["ceremony"] = None
            emit_status()
        finally:
            with CEREMONY_LOCK:
                CEREMONY.update({"kind": "", "prompt": None, "answer": None})

    threading.Thread(target=run, daemon=True).start()
    return None


def landed(first, entangle, name=None, label="", recovery=None):
    """The first way in written: the vault's switch is what the cards sent
    for a YubiKey (the core's CreateOptions.Entangle / AddFirstWayIn), and
    the Vault page's row reads it from Keys.EntangledState, so both carry
    it - the row read the at-rest default before (ruled 2026-12-06). The
    vault's unlock methods are its own: the first way in, named as the core
    names it (first_label; a password is "Password"), beside the recovery
    keys given, else one new recovery key with the core's default name,
    "Recovery key" (recovery: its recipient ID)."""
    now = int(time.time())
    if first == "token":
        way = {"recipientId": secrets.token_hex(16), "type": "hardware", "label": first_label(label), "createdAt": now, "removable": True}
    else:
        way = {"recipientId": secrets.token_hex(16), "type": "password", "label": "Password", "createdAt": now, "removable": True}
    keys = [s for s in state["slots"] if s["type"] == "recovery"] if recovery is None else []
    if recovery is not None:
        keys = [{"recipientId": recovery, "type": "recovery", "label": "Recovery key", "createdAt": now,
                 "recoveryId": recovery_id(recovery), "removable": True}]
    state["slots"] = [way] + keys
    v = state["vault"]
    on = first == "token" and bool(entangle)
    v.update({"hasHardwareSlot": first == "token", "hasPasswordSlot": first == "password",
              "entangled": on, "setupNeeded": False})
    state["entangled"]["on"] = on
    if name:
        v["displayName"] = name
    slot_facts()


def create_vault(args):
    """Vault.CreateVault(path, displayName, kind, label, entangle, replace):
    the ceremony ends Unlocked with the new recovery key shown once (the
    reveal's one-time URL, which GET /s/ serves here)."""
    path, name, first, label, entangle, replace = (list(args) + ["", "", "token", "", ENTANGLE_DEFAULT, False])[:6]

    def after():
        # The recovery key the reveal shows: its ID is the event's.
        landed(first, entangle, name or "Personal vault", label, recovery="4f2a91c3" + secrets.token_hex(12))
        state["vault"].update({"state": "unlocked", "idleEffectiveMinutes": 10, "absoluteEffectiveMinutes": 60,
                               "lastUnlockedAt": int(time.time()), "path": path or state["vault"]["defaultPath"]})
        # In the core's order (ruled 2026-12-10, the line after a creation):
        # the status that says Unlocked first, its ceremony still the
        # Deriving step (keys.go enterCreated, its emitState), then the
        # recovery key's event (keys.go, StepRecovery with the reveal's URL),
        # then the same step again as the ceremony's final event and the
        # status after it, no ceremony on it (ceremony.go finish). The mock
        # sent the recovery key's event before the Unlocked status until
        # then, so the store's drop at the transition hid the line the
        # core's order left standing at the first lock.
        emit_status()
        url, rid = "/s/" + secrets.token_hex(8), "4F2A-91C3"
        emit_ceremony("create", "recovery", slotLabel=url, recoveryId=rid)
        emit_ceremony("create", "recovery", slotLabel=url, recoveryId=rid)
        state["vault"]["ceremony"] = None
        emit_status()

    return play("create", first, entangle, after, label)


def import_file(args):
    """Vault.ImportFile(path, displayName, method, kind, label, entangle,
    replace) of a backup: its recovery key, then the first way in; it ends
    Done with the vault installed and locked."""
    path, name, _method, first, label, entangle, replace = (list(args) + ["", "", "recovery", "token", "", ENTANGLE_DEFAULT, False])[:7]

    def after():
        # The backup's own recovery key, which opened it.
        landed(first, entangle, name, label, recovery=secrets.token_hex(16))
        state["vault"]["state"] = "locked"
        emit_ceremony("import", "done")
        emit_status()

    return play("import", first, entangle, after, label)


def finish_setup(args):
    """Vault.FinishSetup(kind, label, entangle): the recovery key, then the
    first way in, ending Unlocked."""
    first, label, entangle = (list(args) + ["token", "", ENTANGLE_DEFAULT])[:3]
    v = state["vault"]
    # Refused before its ceremony on a vault whose password is on, whose
    # first way in AddFirstWayIn cannot write: the core answers at once,
    # after its own setup-needed check (vaultfile.go FinishSetup), rather
    # than after the recovery key, the choice and the YubiKey.
    if not CEREMONY["kind"] and v.get("setupNeeded") and v.get("entangled"):
        return Err("vault.setup_password_on")

    def after():
        landed(first, entangle, label=label)  # the vault's recovery keys stay
        state["vault"].update({"state": "unlocked", "idleEffectiveMinutes": 10, "absoluteEffectiveMinutes": 60})
        emit_ceremony("setup", "done")
        emit_status()

    return play("setup", first, entangle, after, label)


def cancel_unlock(args):
    """Vault.CancelUnlock: the ceremony played here ends cancelled; an
    unlock parked by begin_unlock, or staged by a preview, ends as the
    core ends a cancelled one - a Failed event with ceremony.cancelled,
    then the state back at Locked."""
    if CEREMONY["kind"]:
        CEREMONY["cancelled"] = True
        return None
    v = state["vault"]
    # A dialog's ceremony, parked by begin_act or staged by a scene, ends
    # cancelled and leaves the vault unlocked.
    if v["state"] == "unlocked":
        return end_act()
    if v["state"] in ("unlocking", "releasing") and (v.get("ceremony") or {}).get("kind") == "unlock":
        emit_ceremony("unlock", "failed", method=v["ceremony"].get("method", ""), error="ceremony.cancelled")
        v["state"] = "locked"
        emit_status()
    return None


def begin_unlock(args):
    """Vault.BeginUnlock(method): the unlock parked at its opening step, as
    the core leaves it until a YubiKey answers - WaitingForKey under the
    method named (APP.md 2.2); a pending touch is picked up instead, at the
    touch (the rest panel's *Continue unlocking*). Refused, as the core
    refuses it, for a vault that is not at rest, and with a YubiKey or a
    password for one that needs setting up."""
    v = state["vault"]
    method = args[0] if args else "token"
    if CEREMONY["kind"] or v["state"] != "locked":
        return Err("vault.busy") if v["state"] == "busy" else None
    # The core refuses the token and the password only (ceremony.go
    # BeginUnlock): a vault that needs setting up has no such way in, and
    # its recovery key still opens it - the lock screen's one way in where
    # Finish setting up is greyed (setup_needed_on).
    if v.get("setupNeeded") and method in ("token", "password"):
        return Err("vault.setup_needed")
    v["state"] = "unlocking"
    v["note"] = ""
    if v.get("pendingTouch") and method == "token":
        v["pendingTouch"] = False
        emit_ceremony("unlock", "touch", method="token", slotLabel="YubiKey 5C — desk", pinAsked=True, verified=True, n=1)
    else:
        emit_ceremony("unlock", "waiting_for_key", method=method, readerCount=0)
    emit_status()
    return None


# The ceremony in a dialog (APP.md 6, 13; ruled 2026-10-17): the Vault
# page's acts - Add an unlock method..., Remove..., Re-key..., Show the
# recovery key..., Export a backup..., the password with every YubiKey -
# and the proof of Import archives from a backup... run the lock screen's
# ceremony inside their dialog. The page's own buttons only open the
# panel here (begin_act parks the act at its opening wait, as begin_unlock
# parks an unlock); each moment after that is a scene, queued as the
# core's events on an unlocked vault, so the dialog moves through them as
# it would. With the page on the Vault page (the rail's second item):
#     POST /mock/preview {"name": "dialog", "scene": "pin"}
# and "kind" names another act than the one parked, or the enrolment
# ("remove", "rotate", "export", "reveal", "entangle", "password",
# "replace", "records" - the last with the import dialog open on its
# proof, Continue pressed). A scene replays its whole
# run up to its moment, a step apart, so the panel's held views and the
# enrolment's two-part line see the order the core emits. The scenes:
#   insert     the proof's wait for a YubiKey the vault has (key art)
#   two_keys   two YubiKeys in;  no_match  one that is not the vault's
#   pin        the YubiKey's PIN and the vault's password, merged
#   wrong_pin  the PIN refused (2 tries left);  last_try  1 left: the bar
#   blocked    the PIN blocked: the danger bar; in an enrolment's proof the
#              bar names the way out and the foot holds Use recovery key
#              beside Cancel (ruled 2026-11-06, R8), elsewhere Cancel alone
#   blocked_last  the same, reached as the core reaches it from the last
#              try: the wrong PIN, the release step, then the park
#   password_again  the PIN accepted, the touch made, the vault's password
#              refused (vault.auth) and asked alone (attempt.loop): in an
#              enrolment's proof the switch under the form (R9)
#   touch      the green takes the box: the rings, the hero lead
#   deriving   still green, the rings held at half: "Checking that..."
#   swap       an enrolment's swap: the proving YubiKey to come out
#   new_key    an enrolment's second half: "Now insert the new YubiKey"
#   new_pin    the new YubiKey's PIN, alone, on the second half's line: a
#              key already on it adopted, so no made-key line
#   new_pin_make  the same while Enfold is about to make its key on it
#              (willGenerate): the made-key line under the lead (FORMAT
#              Revision 3, the owner's ruling 4)
#   full / full_fixed  the new YubiKey has no free slot, firmware 5.7 or
#              later / older: refused as it is read, nothing asked
#              (Amendment A); an Add a YubiKey ends there, Close
#   cannot_make  the new YubiKey's PIN with the line, then the YubiKey
#              refuses to make the key (token.cannot_make), Close
#   already    a YubiKey that already unlocks the vault inserted as the new
#              one - the proving one put back after it was pulled - waited
#              out with nothing asked of it (keys.go enrollOnce; ruled
#              2026-11-06): the swap's key art, Cancel alone
#   already_other  the same wait for another of the vault's YubiKeys
#   already_pin    "already", that YubiKey out, then the new one's PIN
#   new_touch  the new YubiKey's own touch (keys.go proveKey): the green
#   done       ... and the enrolment's Done after it, on the same green,
#              Close in the band (it was drawn neutral, with no touch)
#   proof_done the act's end after the proof's touch: Done on the green
#   timeout    the touch timed out (token.touch): neutral, Close
#   failed     refused (vault.auth): the danger bar, Close
#   password   a typed proof on a vault without a YubiKey
#   choose     an enrolment of a password: the chosen one, typed twice
#   mgmt_key   the new YubiKey's management key, in hex
#   recovery   the recovery key's cells (kind "records": the import's)
#   choose_on  turning the password on: the proof, the vault's chosen
#              password, then the commit's phase and Done (kind entangle)
#   replaced   a replacement's end: the proof's touch, the commit's and
#              the backup's phases, Done with its receipt (kind replace)
#   replace    the replacement played through the page's own answers
#              (replace_scene): each new key kept, the one confirmation
# Played over the parked act, a scene's Done ends that act as the core
# ends it (end_events).
# POST /mock/preview {"name": "dialog", "scene": "end"} ends whatever a
# scene left as Vault.CancelUnlock does, the dialog's Cancel included.
_PROVE = [("waiting_for_key", {"readerCount": 0}),
          ("pin", {"promptId": "dpin-1", "retries": 3, "retriesKnown": True, "slotLabel": "YubiKey 5C \u2014 desk"})]
# On an entangled vault (the mock's) the core asks the vault's password
# once the PIN is accepted, before the touch (APP.md 2.2); the page
# answers it from the merged card by itself, so the card is done with it
# before any later prompt - an enrolment's chosen password included.
_TOUCHED = _PROVE + [("password", {"promptId": "dpw-v", "slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True}),
                     ("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True}),
                     ("touch", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1})]
_SWAPPED = _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1}),
                       ("swap_key", {"removeLabel": "YubiKey 5C \u2014 desk", "insertLabel": "the key to enroll"})]
_NEW = _SWAPPED + [("swap_key", {"insertLabel": "the key to enroll"}), ("waiting_for_key", {"readerCount": 0})]
# The new YubiKey is a fresh one, named after its serial as the core names
# one left unnamed (keys.go enrollOn): one of the vault's own is refused on
# insertion (_already), so it can never be the one asked for its PIN here.
_NEW_KEY = "YubiKey 21043355"
_NEW_TOUCHED = _NEW + [("pin", {"promptId": "dpin-n2", "retries": 3, "retriesKnown": True, "slotLabel": _NEW_KEY}),
                       ("touch", {"slotLabel": _NEW_KEY, "pinAsked": True, "n": 1})]


def _already(label):
    """The core's wait for a YubiKey that already unlocks the vault (keys.go
    enrollOnce, waitOutEnrolled; ruled 2026-11-06): the swap naming that
    unlock method with the note vault.duplicate_slot, while it is in; then,
    once it is out, the swap cleared and the reader seen empty."""
    return [("swap_key", {"insertLabel": "the key to enroll", "removeLabel": label, "error": "vault.duplicate_slot"})]


_OUT = [("swap_key", {"insertLabel": "the key to enroll"}), ("waiting_for_key", {"readerCount": 0})]
DIALOG_SCENES = {
    "insert": _PROVE[:1],
    "two_keys": _PROVE[:1] + [("two_keys", {"readerCount": 2})],
    "no_match": _PROVE[:1] + [("no_match", {"slotLabel": ""})],
    "pin": _PROVE,
    "wrong_pin": _PROVE + [("pin", {"promptId": "dpin-2", "retries": 2, "retriesKnown": True, "error": "token.pin", "slotLabel": "YubiKey 5C \u2014 desk"})],
    "last_try": _PROVE + [("pin", {"promptId": "dpin-3", "retries": 1, "retriesKnown": True, "error": "token.pin", "slotLabel": "YubiKey 5C \u2014 desk"})],
    "blocked": _PROVE[:1] + [("blocked", {"error": "token.pin_blocked", "slotLabel": "YubiKey 5C \u2014 desk"})],
    # The last try typed wrong: the core releases the card through its
    # release step before it parks at Blocked (ceremony.go verifyPIN,
    # verifiedExit, park).
    "blocked_last": _PROVE + [("pin", {"promptId": "dpin-3", "retries": 1, "retriesKnown": True, "error": "token.pin", "slotLabel": "YubiKey 5C \u2014 desk"}),
                              ("releasing", {"slotLabel": "YubiKey 5C \u2014 desk"}),
                              ("blocked", {"error": "token.pin_blocked", "slotLabel": "YubiKey 5C \u2014 desk"})],
    # A wrong vault's password is known only after the touch (APP.md 2.2):
    # the merged card's password went out by itself, the touch was made,
    # and the core asks the password alone, with vault.auth as its note
    # (attempt.go loop, after releaseCardForRetry).
    "password_again": _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1}),
                                  ("password", {"promptId": "dpw-2", "error": "vault.auth", "slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1})],
    "touch": _TOUCHED,
    "deriving": _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1})],
    "swap": _SWAPPED,
    "new_key": _NEW,
    "new_pin": _NEW + [("pin", {"promptId": "dpin-n", "retries": 3, "retriesKnown": True, "slotLabel": _NEW_KEY})],
    # FORMAT Revision 3: the new YubiKey about to be given Enfold's key, and
    # its refusals (keys.go keyToEnroll).
    "new_pin_make": _NEW + [("pin", {"promptId": "dpin-m", "retries": 3, "retriesKnown": True, "slotLabel": _NEW_KEY, "willGenerate": True})],
    "full": _NEW + [("releasing", {"slotLabel": _NEW_KEY}), ("failed", {"error": "token.no_empty_slot", "slotLabel": _NEW_KEY})],
    "full_fixed": _NEW + [("releasing", {"slotLabel": _NEW_KEY}), ("failed", {"error": "token.no_empty_slot_fixed", "slotLabel": _NEW_KEY})],
    "cannot_make": _NEW + [("pin", {"promptId": "dpin-m", "retries": 3, "retriesKnown": True, "slotLabel": _NEW_KEY, "willGenerate": True}),
                           ("deriving", {"slotLabel": _NEW_KEY, "pinAsked": True}),
                           ("releasing", {"slotLabel": _NEW_KEY, "pinAsked": True}),
                           ("failed", {"error": "token.cannot_make", "slotLabel": _NEW_KEY, "pinAsked": True})],
    "already": _NEW + _already("YubiKey 5C \u2014 desk"),
    "already_other": _NEW + _already("YubiKey 5 NFC \u2014 travel"),
    "already_pin": _NEW + _already("YubiKey 5C \u2014 desk") + _OUT + [("pin", {"promptId": "dpin-n", "retries": 3, "retriesKnown": True, "slotLabel": _NEW_KEY})],
    # The new YubiKey proves itself by its PIN and its touch before the
    # vault depends on it (keys.go proveKey), so the enrolment's Done comes
    # after that touch, on its green (APP.md 6, Controls; ruled 2026-10-17).
    "new_touch": _NEW_TOUCHED,
    "done": _NEW_TOUCHED + [("done", {"slotLabel": _NEW_KEY, "pinAsked": True, "n": 1})],
    "proof_done": _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1}),
                              ("done", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1})],
    "timeout": _TOUCHED + [("failed", {"error": "token.touch", "slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "n": 1})],
    "failed": _PROVE + [("failed", {"error": "vault.auth", "slotLabel": "YubiKey 5C \u2014 desk"})],
    "password": [("waiting_for_key", {"readerCount": 0, "method": "password"}),
                 ("password", {"promptId": "dpw-1", "method": "password"})],
    "choose": _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1}),
                          ("password", {"promptId": "dpw-c", "choose": True})],
    "mgmt_key": _NEW + [("management_key", {"promptId": "dmk-1", "slotLabel": _NEW_KEY})],
    "recovery": [("waiting_for_key", {"readerCount": 0, "method": "recovery"}),
                 ("recovery", {"promptId": "drk-1", "method": "recovery"})],
    # Turning the password on (keys.go SetEntangled): the proof, then the
    # vault's chosen password under its one prompt, then Done, which the
    # commit's phase precedes as the scene is played (end_events).
    "choose_on": _TOUCHED + [("deriving", {"slotLabel": "YubiKey 5C \u2014 desk", "pinAsked": True, "verified": True, "n": 1}),
                             ("password", {"promptId": "dpw-c", "choose": True}),
                             ("done", {})],
    # A replacement's end (keys.go replaceWith): the proof's touch, then the
    # commit's and the backup's phases and Done with its receipt - oldIds,
    # newIds - and the backup written (dialog_scene, end_events).
    "replaced": _TOUCHED + [("done", {})],
}


# The kinds a dialog runs (the lock screen runs unlock, create, setup,
# import and verify). "password" is the password's change, an act of its
# own since it can re-key the vault (keys.go ChangeEntangledPassword), and
# "replace" the recovery keys' replacement (ruled 2026-10-27).
DIALOG_KINDS = ("enroll", "remove", "rotate", "export", "reveal", "entangle", "password", "replace", "records", "toToken", "rename")

# The acts whose commit writes the slot region, through the core's
# landChange: each passes Phase "commit" once its proof has passed and
# ends with After, the vault as it left it (types.go CeremonyState).
COMMITS = ("enroll", "remove", "password", "entangle", "rotate", "replace", "rename")

# A scene's own act, for a scene played without a "kind" (dialog_scene).
SCENE_KINDS = {"choose_on": "entangle", "replaced": "replace"}

# The knobs a dialog scene carries on its end's event, beside what the
# act itself gives it (dialog_scene, end_events).
END_KNOBS = ("backedUp", "backupError", "retireError", "retireRemnant")


def _unlocked_for_dialogs():
    """The Vault page's acts run on an unlocked vault: made so, with the
    core's default timeouts, if a scene finds it otherwise."""
    v = state["vault"]
    if v["state"] != "unlocked":
        now = int(time.time())
        v.update({"state": "unlocked", "note": "", "ceremony": None, "locksAt": now + 600, "absoluteAt": now + 3600,
                  "idleEffectiveMinutes": 10, "absoluteEffectiveMinutes": 60})
        emit_status()


def dialog_scene(body):
    """POST /mock/preview {"name": "dialog", "scene": ..., "kind": ...}:
    one of DIALOG_SCENES, played as the core's events a step apart on a
    thread of its own, so the page sees each as it would. "end" ends what
    a scene or begin_act left, as a cancel does; "replace" plays the
    replacement through the page's own answers (replace_scene).

    The act is "kind", else the scene's own (SCENE_KINDS), else the one a
    bound call parked (state["act"]), else the enrolment. A scene of the
    parked act carries what the act was begun with - its re-key and the
    YubiKey a re-keying removal does not ask for - and plays its Done as
    the core ends it (end_events): the commit's phase, the backup's when
    one was asked for, the act given to the staged vault (apply_act) and
    After read from the vault so left, so the page's follow-ups are
    decided as the core's are. Knobs override what the act gave: "rekey",
    "without" and "keepCount" ride every event, "phase" the last, and
    END_KNOBS the end's; a "retireError" there leaves the vault owed and
    an asked-for backup not taken, as the core's backUpAfter leaves it."""
    scene = body.get("scene", "")
    if scene == "end":
        return end_act()
    if scene == "replace":
        return replace_scene(body)
    steps = DIALOG_SCENES.get(scene)
    if steps is None:
        return {"scenes": sorted(list(DIALOG_SCENES) + ["end", "replace"])}
    # "already": a YubiKey of the vault inserted first as the new one, in a
    # scene that reaches the second half's wait: refused on insertion, then
    # out, then the scene goes on (ruled 2026-11-06).
    if body.get("already") and steps[:len(_NEW)] == _NEW:
        steps = _NEW + _already(already_label(body["already"])) + _OUT + steps[len(_NEW):]
    supersede()
    parked = state.get("act") or {}
    kind = body.get("kind") or SCENE_KINDS.get(scene) or parked.get("kind") or "enroll"
    gap = float(body.get("gap", 0.3))
    method = "password" if scene == "password" else "recovery" if scene == "recovery" else "token"
    _unlocked_for_dialogs()
    if parked.get("kind") == kind:
        act, applies = dict(parked), True
    elif scene == "choose_on" and kind == "entangle":
        # Turning the password on, played with no act parked: the switch
        # still moves at its Done, as the scene says it does.
        act, applies = act_of(kind, [True, bool(body.get("rekey")), ""]), True
    else:
        # Nothing parked of this kind: nothing to give the staged vault but
        # a replacement's keys, which need no argument (apply_act).
        act, applies = act_of(kind, []), kind == "replace"
    if "rekey" in body:
        act["rekey"] = bool(body["rekey"])
    carry = dict({"rekey": act["rekey"], "without": act["without"]}, **only_fields(act))
    carry.update({k: body[k] for k in ("rekey", "without", "keepCount") if k in body})
    end = {k: body[k] for k in END_KNOBS if k in body}
    tail = {}
    if scene == "replaced" and kind == "replace":
        tail = receipt(act, int(body.get("keepCount") or body.get("keys") or 0))
        end.setdefault("backedUp", True)
    events = []
    for step, extra in steps:
        ev = dict({"method": method}, **carry)
        ev.update(extra)
        if carry.get("insertLabel"):
            # A default's proof is that YubiKey's own; another one is No
            # match, the core's token.no_key (keys.go acquireUnlocked only).
            if ev.get("slotLabel"):
                ev["slotLabel"] = carry["insertLabel"]
            if step == "no_match":
                ev.update(slotLabel="", error="token.no_key")
        if step == "done" and kind in COMMITS + ("export",):
            ev.update(tail)
            events += end_events(act, ev, end, applies)
            break
        if step in ("done", "failed"):
            ev.update(end)
        events.append((step, ev))
    if "phase" in body:
        events[-1] = (events[-1][0], with_fields(events[-1][1], {"phase": body["phase"]}))
    threading.Thread(target=play_events, args=(kind, events, time.sleep, gap), daemon=True).start()
    return {"scene": scene, "kind": kind, "steps": [s for s, _ in events]}


def already_label(knob):
    """The unlock method the "already" knobs name: the label given, or the
    first YubiKey the vault has staged."""
    if isinstance(knob, str):
        return knob
    return next((x["label"] for x in state["slots"] if x["type"] == "hardware"), "YubiKey 5C \u2014 desk")


def replace_scene(body):
    """POST /mock/preview {"name": "dialog", "scene": "replace", "keys": n}:
    the replacement played, not staged, as the core runs it (keys.go
    replaceWith; ruled 2026-10-27), so that the page's own keep mode and
    confirmation answer it: the proof's touch (the typed password on a
    vault without a YubiKey); the IDs of the recovery keys it replaces, in
    the order the Vault page lists them; then for each new key its
    one-time URL (served at /s/), its ID, keepIndex, keepCount and the new
    IDs so far at keep_key, waiting for the page's kept answer before the
    next key is shown; then the confirm prompt; then the commit, the
    backup when the parked act asked for one ("backup" here, a path or
    true, for a scene with none parked), and Done with the receipt and
    After, the new keys given to the staged vault. "cancel_at": n (or
    "confirm") cancels there; "fail": "conflict" or "indeterminate" ends it
    Failed after the confirm with that code and the vault Broken, as an
    unknown outcome leaves it ("landed": true gives the staged vault the
    new keys first, the case in which the commit did land); "keys" is how
    many (the staged recovery keys by default)."""
    supersede()
    _unlocked_for_dialogs()
    parked = state.get("act") or {}
    if parked.get("kind") == "replace":
        act = dict(parked)
    else:
        b = body.get("backup")
        act = act_of("replace", [b if isinstance(b, str) else "E:/backup-2026-10-27.eks" if b else ""])
    tail = receipt(act, int(body.get("keys") or body.get("keepCount") or 0))
    n, old_ids, new_ids = tail["keepCount"], tail["oldIds"], tail["newIds"]
    gap = float(body.get("gap", 0.3))
    cancel_at = str(body.get("cancel_at", ""))
    fail = str(body.get("fail") or "")
    method = proof_of(act)
    proof = _TOUCHED if method == "token" else [] if method == "recovery" else [("password", {"promptId": "dpw-r"}), ("deriving", {})]
    base = {"method": method, "rekey": True, "keepCount": n}
    end = {k: body[k] for k in END_KNOBS if k in body}

    def stop_at(step, ev):
        # The knob's cancel: the step drawn with a prompt of its own, then
        # ended as the page's Cancel ends it (run_act).
        emit_ceremony("replace", step, promptId=secrets.token_hex(8), **ev)
        pause(gap * 3)
        raise Cancelled()

    def run(release):
        if method == "recovery":
            # Use recovery key instead (ruled 2026-11-29): the cells, which
            # the page answers, then the derivation, as play_on asks them.
            ask("replace", "recovery", "recovery", prompt_id="drk-r", **base)
            emit_ceremony("replace", "deriving", **base)
            pause(gap)
        for step, extra in proof:
            emit_ceremony("replace", step, **dict(base, **extra))
            pause(gap)
        # The replaced keys' IDs and their count are set once the proof
        # has passed, before the first key is drawn (keys.go replaceWith).
        ev = dict(base, oldIds=old_ids)
        emit_ceremony("replace", "deriving", **ev)
        pause(gap)
        for i in range(1, n + 1):
            ev = dict(ev, slotLabel="/s/" + secrets.token_hex(8), recoveryId=new_ids[i - 1],
                      keepIndex=i, newIds=new_ids[:i])
            if cancel_at == str(i):
                stop_at("keep_key", ev)
            ask("replace", "kept", "keep_key", **ev)
        # Every key is kept by the confirmation: the last one's URL is not
        # carried into it (keys.go confirm).
        ev = dict(ev, slotLabel="", recoveryId="")
        if cancel_at == "confirm":
            stop_at("confirm", ev)
        ask("replace", "confirm", "confirm", **ev)
        if fail:
            ev = dict(ev, phase="commit")
            emit_ceremony("replace", "deriving", **ev)
            pause(gap)
            if body.get("landed"):
                apply_act(act)
            # An outcome the handle cannot know, or another writer's
            # commit, leaves the vault Broken (ceremony.run).
            state["vault"]["state"] = "broken"
            code = fail if fail.startswith("vault.") else "vault." + fail
            play_events("replace", [("failed", dict(ev, error=code))], pause, 0, release)
            return
        play_events("replace", end_events(act, ev, end, True), pause, gap, release)

    run_act("replace", run)
    return {"scene": "replace", "kind": "replace", "keys": n, "oldIds": old_ids, "newIds": new_ids}


# Lock-screen scenes (POST /mock/preview {"name": "lock", "scene": ...}):
# the first-run create's and the finish-setup's runs past their YubiKey's
# touch, played as the core's events a step apart, since the green holds
# through what follows a touch only for a page that saw the touch (APP.md
# 6, ruled 2026-10-17) - a static preview at the derivation is a page that
# joined late. Each stops at its last event; Vault.CancelUnlock or the
# "locked" preview ends it.
#   create_deriving  wait, PIN, the key made, the touch, then the derivation
#                    that creates the vault ("Creating the vault...")
#   create_done      ... then Done (a lock landed before the recovery key)
#   setup_deriving   the recovery key, the opening derivation, the wait, the
#                    PIN, the touch, then the derivation that adds the first
#                    way in ("Adding the unlock method...")
#   setup_done       ... then Done ("Set up")
_C_SLOT = {"slotLabel": "YubiKey 5C \u2014 desk"}
_CREATE_TOUCHED = [("waiting_for_key", {"readerCount": 0}),
                   ("swap_key", {"insertLabel": "the key to enroll"}),
                   ("waiting_for_key", {"readerCount": 0}),
                   ("pin", dict(_C_SLOT, promptId="lpin-c", retries=3, retriesKnown=True, willGenerate=True)),
                   ("deriving", dict(_C_SLOT, pinAsked=True, generated=True)),
                   ("touch", dict(_C_SLOT, pinAsked=True, n=1)),
                   ("deriving", dict(_C_SLOT, pinAsked=True, n=1))]
_SETUP_TOUCHED = [("recovery", {"method": "recovery", "promptId": "lrk-s", "slotLabel": ""}),
                  ("deriving", {"method": "recovery", "slotLabel": ""}),
                  ("swap_key", {"method": "recovery", "insertLabel": "the key to enroll"}),
                  ("waiting_for_key", {"method": "recovery", "readerCount": 0}),
                  ("pin", dict(_C_SLOT, method="recovery", promptId="lpin-s", retries=3, retriesKnown=True, willGenerate=True)),
                  ("touch", dict(_C_SLOT, method="recovery", pinAsked=True, n=1)),
                  ("deriving", dict(_C_SLOT, method="recovery", pinAsked=True, n=1))]
LOCK_SCENES = {
    "create_deriving": ("create", _CREATE_TOUCHED),
    "create_done": ("create", _CREATE_TOUCHED + [("done", dict(_C_SLOT, pinAsked=True, n=1))]),
    "setup_deriving": ("setup", _SETUP_TOUCHED),
    "setup_done": ("setup", _SETUP_TOUCHED + [("done", dict(_C_SLOT, method="recovery", pinAsked=True, n=1))]),
}


def lock_scene(body):
    """POST /mock/preview {"name": "lock", "scene": ...}: one of
    LOCK_SCENES, played on the lock screen as the core's events a step
    apart ("gap", seconds, default 0.3). The vault is first made what the
    act runs on - no vault yet for a create, an adopted backup for a
    setup - and unlocking."""
    scene = body.get("scene", "")
    found = LOCK_SCENES.get(scene)
    if found is None:
        return {"scenes": sorted(LOCK_SCENES)}
    kind, steps = found
    gap = float(body.get("gap", 0.3))
    base = _FIRST_RUN if kind == "create" else dict(_AT_REST, setupNeeded=True, hasHardwareSlot=False, entangled=False)
    state["vault"].update(dict(base, state="unlocking", ceremony=None))
    emit_status()

    def run():
        for step, extra in steps:
            ev = dict({"method": ""}, **extra)
            emit_ceremony(kind, step, **ev)
            time.sleep(gap)

    threading.Thread(target=run, daemon=True).start()
    return {"scene": scene, "kind": kind, "steps": [s for s, _ in steps]}


def begin_act(kind):
    """The Vault page's acts (Keys.BeginEnroll, RemoveSlot, RotateNow,
    ExportBackup, RevealRecoveryKey, SetEntangled, ChangeEntangledPassword,
    ReplaceRecoveryKeys; Vault.InspectRecords), refused as the core refuses
    them: the act's own pre-checks first (refusal_of), then beginAs's - not
    unlocked; tampered, but for the reveal and the inspection; a ceremony
    that has not ended, so that a second act waits for the first, as the
    page's "Back up, then re-key" must; and the retirement's barrier for
    every act but the reveal, which only reads (barrier). Admitted, the act
    is kept as state["act"] and parked at the proof's opening wait under
    the way the core proves with (proof_of), its re-key and "without" on
    the event from the first, as the core sets them before its first emit,
    so that the page's own button opens its panel. A proof by recovery key
    parks at the recovery prompt and plays on once the page answers it
    (play_on); the moments after a YubiKey's wait are DIALOG_SCENES.
    Vault.CancelUnlock ends it."""
    def begin(args):
        v = state["vault"]
        act = act_of(kind, args or [])
        e = refusal_of(act)
        if e is not None:
            return e
        if v["state"] != "unlocked":
            return Err("vault.needs_unlock")
        if v.get("tampered") and kind not in ("reveal", "records"):
            return Err("vault.tampered")
        if CEREMONY["kind"] or _dialog_running():
            return Err("ceremony.in_progress")
        if kind != "reveal":
            e = barrier()
            if e is not None:
                return e
        state["act"] = act
        base = dict({"rekey": act["rekey"], "without": act["without"]}, **only_fields(act))
        method = proof_of(act)
        if method == "recovery" and kind == "replace":
            replace_scene({})
        elif method == "recovery":
            play_on(act, base)
        else:
            emit_ceremony(kind, "waiting_for_key", method=method, readerCount=0, **base)
        return None
    return begin


def only_fields(act):
    """The fields a YubiKey renamed to its default carries on every event
    (keys.go BeginRename): insertLabel, that YubiKey's name, which its wait
    says; nothing for any other act."""
    slot = _slot(act.get("only") or "")
    return {"insertLabel": slot["label"]} if slot is not None else {}


def end_act():
    """A cancel of a dialog's ceremony, as the core ends one: a Failed
    event with ceremony.cancelled and the fields the state had (finish
    keeps them); the vault stays unlocked. An act whose thread waits on a
    prompt here ends through that thread, which says so itself
    (run_act)."""
    if CEREMONY["kind"] in DIALOG_KINDS:
        CEREMONY["cancelled"] = True
        return None
    c = state["vault"].get("ceremony") or {}
    if c.get("kind") in DIALOG_KINDS and c.get("step") not in ("done", "failed"):
        emit_ceremony(c["kind"], "failed", **dict(carried(c), error="ceremony.cancelled"))
        state["vault"]["ceremony"] = None
    state["act"] = None
    return None


# ---- The re-keying acts (ruled 2026-10-27; docs/research/vmk-rotation.md)
#
# The six Keys methods take what the dialogs asked (2.1): whether the act
# re-keys the vault in the same commit, the backup's path ("" for none),
# and at Add an unlock method... whether a recovery key proves it. The
# helpers below keep the parked act, refuse what the core refuses before a
# ceremony, choose the proof as the core does, hold the calls the
# retirement's barrier holds, and end an act as landChange, backUpAfter
# and finish end it, so that the page meets here the events, the fields
# and the refusals it meets in the app.

def barrier():
    """retireBarrierLocked as a call meets it (2.4), from the staged
    state["retire_owed"]: nothing owed admits. "owed" (owed with no failed
    attempt, as after a crash between a change and its retirement) and
    "lands" (a failed attempt, its warning standing, whose next try
    succeeds) are finished here - the fact and the warning cleared, the
    status emitted - and the call goes on. True or "failed" (the try fails
    again) refuses with vault.retire_owed before anything is written."""
    owed = state.get("retire_owed")
    if not owed:
        return None
    if owed in ("owed", "lands"):
        state["retire_owed"] = False
        emit_status()
        return None
    return Err("vault.retire_owed")


def held(fn):
    """A registry mutation the barrier holds (2.4's table): Archives.Create,
    RotateKey, Forget, Restore and Delete, and Vault.MergeRecords. Not the
    content calls - the files inside an archive, its own operations - nor
    the registry writes the barrier leaves alone (rename, description,
    hide, locate), which go on while a retirement is owed."""
    def call(args):
        e = barrier()
        return e if e is not None else fn(args)
    call.__name__ = getattr(fn, "__name__", "held")
    return call


def _slot(recipient_id):
    return next((s for s in state["slots"] if s["recipientId"] == recipient_id), None)


def recovery_id(recipient_id):
    """A recovery key's ID, as the cards and the sheets show it: the first
    four bytes of its recipient ID in upper-case hex (core.go recoveryID)."""
    s = recipient_id[:8].upper()
    return s[:4] + "-" + s[4:]


def act_of(kind, args):
    """The act a bound call begins, read from its arguments in the order the
    bindings send them (2.1): what it re-keys, the YubiKey a re-keying
    removal does not ask for ("without", the core's Without, from the
    first event), the backup's path, the recovery-key switch. Kept as
    state["act"] while its ceremony runs, so that its scenes and its Done
    carry what the page asked for."""
    # Every act's last argument is withRecoveryKey since 2026-11-29.
    a = list(args) + ["", "", "", ""]
    act = {"kind": kind, "rekey": False, "rekeyAsked": False, "without": "", "backup": "", "recovery": False}
    if kind == "enroll":
        act.update(type=str(a[0] or "token"), label=str(a[1] or ""), recovery=bool(a[2]))
    elif kind == "remove":
        rid = str(a[0] or "")
        act.update(recipientId=rid, rekey=bool(a[1]), backup=str(a[2] or ""), recovery=bool(a[3]))
        slot = _slot(rid)
        if act["rekey"] and slot is not None and slot["type"] == "hardware":
            act["without"] = rid
    elif kind == "password":
        act.update(rekey=bool(a[0]), backup=str(a[1] or ""), recovery=bool(a[2]))
    elif kind == "entangle":
        # Only turning the password on re-keys (keys.go SetEntangled:
        # rekeys := on && rekey); turning it off with a re-key or a backup
        # asked is refused (refusal_of).
        act.update(on=bool(a[0]), rekeyAsked=bool(a[1]), rekey=bool(a[0]) and bool(a[1]), backup=str(a[2] or ""), recovery=bool(a[3]))
    elif kind in ("rotate", "replace"):
        # A re-key is the act itself, not a choice beside it: Rekey stays
        # false for kind rotate and is always true for a replacement.
        act.update(backup=str(a[0] or ""), rekey=kind == "replace", recovery=bool(a[1]))
    elif kind == "export":
        act.update(backup=str(a[0] or ""), recovery=bool(a[1]))
    elif kind in ("reveal", "records"):
        act.update(recipientId=str(a[0] or "") if kind == "reveal" else "", recovery=bool(a[1]))
    elif kind == "rename":
        # Keys.BeginRename(recipientID, label, withRecoveryKey): an empty
        # label is the default; a YubiKey's is proved by that YubiKey alone
        # (only), its serial read from the card that proved (keys.go).
        rid = str(a[0] or "")
        act.update(recipientId=rid, label=str(a[1] or ""), recovery=bool(a[2]))
        slot = _slot(rid)
        if slot is not None and slot["type"] == "hardware" and not act["label"]:
            act["only"] = rid
    return act


def proof_of(act):
    """The way the core proves an act with (keys.go acquireUnlocked): a
    YubiKey where the vault has one other than the YubiKey a re-keying
    removal takes away, else its password, else - and whenever the user
    said no YubiKey of the vault is at hand - a recovery key."""
    v = state["vault"]
    if act.get("only"):
        return "token"
    token = bool(v.get("hasHardwareSlot")) and (not act.get("without") or any(
        s["type"] == "hardware" and s["recipientId"] != act["without"] for s in state["slots"]))
    if act.get("recovery") or not (token or v.get("hasPasswordSlot")):
        return "recovery"
    return "token" if token else "password"


def refusal_of(act):
    """What the core refuses before an act's ceremony (keys.go): the
    arguments that never go together first, whatever the state; then,
    while Unlocked and from the cached facts, the tampered reason before
    the act's own, so that the reason given is the one to act on; then the
    backup's, a vault left with no recovery key having nothing a backup
    could hold. None lets the act begin."""
    kind, v, slots = act["kind"], state["vault"], state["slots"]
    types = [s["type"] for s in slots]
    if kind == "entangle" and not act["on"] and (act["rekeyAsked"] or act["backup"]):
        return Err("params")
    # A recovery key's name is optional (ruled 2026-11-29): only a password
    # proved by a recovery key is refused here.
    if kind == "enroll" and act["recovery"] and act["type"] == "password":
        return Err("params")
    if kind == "rename" and len(act["label"]) > 120:
        return Err("params")
    # A showing is a protector's alone (ruled 2026-09-07, kept 2026-11-29):
    # the recovery key's proof is refused before anything else is asked.
    if kind == "reveal" and act["recovery"]:
        return Err("params")
    if v.get("state") != "unlocked":
        return None
    tampered = "vault.tampered" if v.get("tampered") else None
    code = None
    if kind == "remove":
        slot = _slot(act["recipientId"])
        code = tampered or ("vault.slot_not_found" if slot is None
                            else None if slot.get("removable") else "vault.invariant")
    elif kind == "entangle" and act["on"]:
        code = tampered or (None if state["entangled"].get("canEnable") else "vault.invariant")
    elif kind == "password":
        code = tampered or (None if state["entangled"].get("on") else "params")
    elif kind == "enroll" and act["type"] == "token" and "password" in types:
        # A YubiKey never joins beside a standalone password: refused before
        # the proof and any card work (ruled 2026-11-07); the way is Switch
        # to a YubiKey... on the password's card.
        code = tampered or "vault.slot_policy"
    elif kind == "enroll" and act["recovery"]:
        code = tampered or ("params" if "hardware" not in types
                            else None if "recovery" in types else "vault.no_recovery_slot")
    elif kind == "replace":
        code = tampered or ("vault.setup_needed" if types and set(types) == {"recovery"}
                            else None if "recovery" in types else "vault.no_recovery_slot")
    elif kind in ("rotate", "export"):
        code = tampered
    elif kind == "reveal":
        slot = _slot(act["recipientId"])
        code = ("vault.slot_not_found" if slot is None or slot["type"] != "recovery"
                else None if set(types) - {"recovery"} else "vault.setup_needed")
    elif kind == "rename":
        slot = _slot(act["recipientId"])
        name = act["label"] or ("Recovery key" if slot is not None and slot["type"] == "recovery" else "")
        code = tampered or ("vault.slot_not_found" if slot is None
                            else "params" if slot["type"] not in ("hardware", "recovery")
                            or act.get("only") and act["recovery"]
                            or name and name == slot["label"] else None)
    # The recovery key's proof on any act but an enrolment, which has its
    # own rule above, and the reveal, refused it at the top (keys.go
    # recoveryProofRefusalLocked).
    if code is None and act["recovery"] and kind != "enroll" and "recovery" not in types:
        code = "vault.no_recovery_slot"
    if code is None and act["backup"] and not any(
            s["type"] == "recovery" and s["recipientId"] != act.get("recipientId") for s in slots):
        code = "vault.no_recovery_slot"
    return Err(code) if code else None


def _dialog_running():
    """A dialog's ceremony that has not ended, which the core holds as its
    one ceremony until finish clears it: anything but its final state.
    That is done or failed, or, with no prompt standing, the recovery key
    shown (an enrolment's or a reveal's) or the import's record list,
    which finish leaves as they are (ceremony.go)."""
    c = state["vault"].get("ceremony") or {}
    if c.get("kind") not in DIALOG_KINDS:
        return False
    step = c.get("step")
    if step in ("done", "failed"):
        return False
    return not (step in ("recovery", "records") and not c.get("promptId"))


def carried(c):
    """A ceremony state's own fields, for the next event of the same act:
    the core's state keeps them from one event to the next."""
    return {k: v for k, v in c.items() if k not in ("seq", "kind", "step", "promptId", "choose", "error")}


def with_fields(f, extra):
    """An event's fields with extra on them, made now or when it is played."""
    if callable(f):
        return lambda: dict(f(), **extra)
    return dict(f, **extra)


def run_act(kind, run):
    """A dialog's act that waits on the page's answers here - a proof by
    recovery key, a replacement - on a thread of its own, as the first way
    in's ceremonies run (play): CEREMONY says one runs, so a second act is
    refused, and Vault.CancelUnlock - the dialog's Cancel, a lock - ends it
    with ceremony.cancelled and the fields it had, the vault left unlocked.
    A scene played over it ends it without a word (supersede). run is
    handed release, which gives the mark up before the act's final event,
    as the core's finish clears its ceremony before it emits the last
    state, so that an act begun at once on that event is admitted; the
    mark is this run's own (a token), so a late release never clears a
    newer act's."""
    token = object()
    with CEREMONY_LOCK:
        CEREMONY.update({"kind": kind, "prompt": None, "answer": None, "cancelled": False, "quiet": False,
                         "before": None, "run": token})

    def release():
        with CEREMONY_LOCK:
            if CEREMONY.get("run") is token:
                CEREMONY.update({"kind": "", "prompt": None, "answer": None, "cancelled": False, "quiet": False,
                                 "run": None})

    def go():
        try:
            run(release)
        except Cancelled:
            if CEREMONY.get("run") is token and not CEREMONY.get("quiet"):
                last = state["vault"].get("ceremony") or {}
                release()
                emit_ceremony(kind, "failed", **dict(carried(last), error="ceremony.cancelled"))
                state["vault"]["ceremony"] = None
                state["act"] = None
                emit_status()
        finally:
            release()

    threading.Thread(target=go, daemon=True).start()


def supersede():
    """A scene played over a dialog's act that waits on a prompt here ends
    that act's thread first, quietly: the scene's events take its place in
    the panel, and the parked act stays for the scene to carry."""
    if CEREMONY["kind"] not in DIALOG_KINDS:
        return
    CEREMONY["quiet"] = True
    CEREMONY["cancelled"] = True
    for _ in range(40):
        if not CEREMONY["kind"]:
            return
        time.sleep(0.05)


def play_on(act, base):
    """A proof by recovery key, as the core's acquireUnlocked takes it - the
    switch at Add an unlock method... (Use recovery key instead), the
    removal of the vault's only YubiKey with a re-key, an act of a vault of
    recovery keys alone - parked at the recovery prompt (drk-1) as every
    act parks at its proof, but one the page can answer, since no YubiKey
    is needed from there on. Answered, the act plays on as the core runs
    it: an enrolment's second half - no YubiKey proved, so none is asked
    out first; a YubiKey of the vault left in waited out ("enrolAlready");
    then the new one's PIN, which the page answers, and its touch - or
    the chosen password, then the commit, the backup and the end
    (end_events)."""
    kind = act["kind"]

    def run(release):
        ev = dict(base, method="recovery")
        ask(kind, "recovery", "recovery", prompt_id="drk-1", **ev)
        emit_ceremony(kind, "deriving", **ev)
        pause(0.8)
        if kind == "enroll" and act["type"] == "token":
            emit_ceremony(kind, "swap_key", insertLabel="the key to enroll", **ev)
            wait = float(state.get("enrolWait", 1.5))
            if state.get("enrolAlready"):
                # A YubiKey of the vault left in the reader: no first swap on
                # this path, so it is the first card the second half opens,
                # and it is waited out with nothing asked (keys.go
                # enrollOnce; ruled 2026-11-06).
                emit_ceremony(kind, "swap_key", insertLabel="the key to enroll", removeLabel=already_label(state["enrolAlready"]),
                              error="vault.duplicate_slot", **ev)
                pause(wait * 2)
                emit_ceremony(kind, "swap_key", insertLabel="the key to enroll", **ev)
            emit_ceremony(kind, "waiting_for_key", readerCount=0, **ev)
            pause(wait)
            # The new YubiKey proves itself by its PIN, asked alone, and its
            # touch (keys.go proveKey).
            ev = dict(ev, slotLabel=act["label"] or _NEW_KEY)
            ask(kind, "pin", "pin", retries=3, retriesKnown=True, **ev)
            emit_ceremony(kind, "touch", pinAsked=True, n=1, **ev)
            pause(1.5)
        elif kind == "password" or kind == "entangle" and act["on"] or kind == "enroll" and act["type"] == "password":
            ask(kind, "password", "password", choose=True, **ev)
        play_events(kind, end_events(act, ev, {}, True), pause, 0.5, release)

    run_act(kind, run)


# ---- Switch to a YubiKey... (ruled 2026-11-07; keys.go BeginSwitchToToken)

def _pw(rid, label="Password", days=60):
    return {"recipientId": rid * 16, "type": "password", "label": label, "createdAt": NOW - days * 86400, "removable": True}


def _rk(rid, label, days=60):
    r = rid * 16
    return {"recipientId": r, "type": "recovery", "label": label, "createdAt": NOW - days * 86400, "recoveryId": recovery_id(r), "removable": True}


# The vaults the switch and option A are seen on: the slots, and whether the
# header's switch is on.
VAULT_SHAPES = {
    "password": (lambda: [_pw("11"), _rk("12", "Recovery key \u2014 printed, in the safe")], False),
    "password_on": (lambda: [_pw("11"), _rk("12", "Recovery key \u2014 printed, in the safe")], True),
    "password_two_recovery": (lambda: [_pw("11"), _rk("12", "Recovery key \u2014 printed, in the safe"), _rk("13", "Recovery key \u2014 the drawer", 30)], False),
    "two_passwords": (lambda: [_pw("11"), _pw("14", days=20), _rk("12", "Recovery key \u2014 printed, in the safe")], False),
    "recovery_only": (lambda: [_rk("12", "Recovery key \u2014 printed, in the safe"), _rk("13", "Recovery key \u2014 the drawer", 30)], False),
    "recovery_only_on": (lambda: [_rk("12", "Recovery key \u2014 printed, in the safe"), _rk("13", "Recovery key \u2014 the drawer", 30)], True),
    # The lock screen's list of IDs (ruled 2026-11-29): five to wrap.
    "five_recovery": (lambda: [
        {"recipientId": "01" * 16, "type": "hardware", "label": "YubiKey 5C \u2014 desk", "createdAt": NOW - 600000, "removable": True},
        _rk("c4", "Recovery key"), _rk("6c", "Recovery key \u2014 the drawer", 40), _rk("9a", "Recovery key", 30),
        _rk("3e", "Recovery key \u2014 office", 20), _rk("b7", "Recovery key", 10)], True),
    # A second recovery key added with no name: the core's default.
    "unnamed_recovery": (lambda: [
        {"recipientId": "01" * 16, "type": "hardware", "label": "YubiKey 5C \u2014 desk", "createdAt": NOW - 600000, "removable": True},
        _rk("03", "Recovery key \u2014 printed, in the safe"), _rk("5d", "Recovery key", 1)], True),
    "yubikeys": (lambda: [
        {"recipientId": "01" * 16, "type": "hardware", "label": "YubiKey 5C \u2014 desk", "createdAt": NOW - 600000, "removable": True},
        {"recipientId": "02" * 16, "type": "hardware", "label": "YubiKey 5 NFC \u2014 travel", "createdAt": NOW - 500000, "removable": True},
        _rk("03", "Recovery key \u2014 printed, in the safe"), _rk("04", "Recovery key \u2014 the first one", 100)], True),
}


def stage_vault_shape(name):
    """POST /mock/preview {"name": "vaultShape", "shape": ...}: the staged
    vault takes one of VAULT_SHAPES, unlocked, with the facts the core reads
    from its slots (slot_facts); the page reads them at its next load."""
    shape = VAULT_SHAPES.get(name)
    if shape is None:
        return {"shapes": sorted(VAULT_SHAPES)}
    slots, on = shape
    state["slots"] = slots()
    state["entangled"]["on"] = state["vault"]["entangled"] = on
    slot_facts()
    _unlocked_for_dialogs()
    emit_status()
    return {"shape": name}


def trade_reason():
    """keystore.CanTradePassword from the staged slots, as the core ranks
    it: no standalone password, or a YubiKey beside one (not found); no
    recovery key; a second password (policy)."""
    types = [s["type"] for s in state["slots"]]
    if "password" not in types or "hardware" in types:
        return "vault.slot_not_found"
    if "recovery" not in types:
        return "vault.no_recovery_slot"
    if types.count("password") > 1:
        return "vault.slot_policy"
    return ""


def entangled_state(args=None):
    """Keys.EntangledState (keys.go): the switch and whether it could be
    turned on, then the ways in known while Locked too, and on an unlocked
    vault with a standalone password whether Switch to a YubiKey... could
    begin, with the first reason it could not (the tampered one first)."""
    e = dict(state["entangled"])
    types = [s["type"] for s in state["slots"]]
    e["hasHardware"], e["hasStandalone"] = "hardware" in types, "password" in types
    if state["vault"].get("state") == "unlocked" and e["hasStandalone"]:
        why = "vault.tampered" if state["vault"].get("tampered") else trade_reason()
        if why:
            e["switchReason"] = why
        else:
            e["canSwitch"] = True
    return e


def begin_switch(args):
    """Keys.BeginSwitchToToken(label, keepPassword, rekey, withRecoveryKey),
    refused as the core refuses it before any ceremony and any card call,
    then played (play_switch)."""
    a = list(args or []) + ["", False, False, False]
    label, keep, rekey, recovery = str(a[0] or ""), bool(a[1]), bool(a[2]), bool(a[3])
    v = state["vault"]
    if recovery and keep:
        return Err("params")
    if v.get("state") == "unlocked":
        why = "vault.tampered" if v.get("tampered") else trade_reason()
        if why:
            return Err(why)
    if v.get("state") != "unlocked":
        return Err("vault.needs_unlock")
    if CEREMONY["kind"] or _dialog_running():
        return Err("ceremony.in_progress")
    e = barrier()
    if e is not None:
        return e
    act = {"kind": "toToken", "label": label, "keep": keep, "rekey": rekey, "rekeyAsked": rekey, "recovery": recovery,
           "without": "", "backup": ""}
    state["act"] = act
    play_switch(act)
    return None


def play_switch(act):
    """The act of kind toToken as the core runs it (keys.go switchToToken),
    through the page's answers: the proof, the new password when one is
    chosen, the new YubiKey (enrollTokenOrAnother, steered by the
    "switchPlay" knob), then one commit and Done (finish_switch)."""
    kind = "toToken"
    knobs = dict(state.get("switchPlay") or {})
    base = {"rekey": act["rekey"], "keepPassword": act["keep"]}

    def run(release):
        wait = float(state.get("enrolWait", 1.5))
        emit_ceremony(kind, "waiting_for_key", readerCount=0, **base)
        # The opening wait reaches the page before the proof's prompt, as
        # the core's two emits do (beginAs, then the goroutine's first ask):
        # one drain of the queue would otherwise carry both at once.
        pause(0.4)
        if act["recovery"]:
            ev = dict(base, method="recovery")
            ask(kind, "recovery", "recovery", prompt_id="drk-1", **ev)
        else:
            ev = dict(base, method="password")
            ask(kind, "password", "password", **ev)
            if knobs.get("wrongPassword"):
                emit_ceremony(kind, "deriving", **ev)
                pause(0.6)
                ask(kind, "password", "password", error="vault.auth", **ev)
        emit_ceremony(kind, "deriving", **ev)
        pause(0.8)
        if not act["keep"]:
            # The second half's first view, before the card.
            ask(kind, "password", "password", choose=True, **ev)
        serial, card, gen = 21043355, knobs.get("card", ""), {}
        while True:
            emit_ceremony(kind, "swap_key", insertLabel="the key to enroll", **ev, **gen)
            emit_ceremony(kind, "waiting_for_key", readerCount=0, **ev, **gen)
            pause(wait)
            slot = dict(ev, slotLabel=act["label"] or "YubiKey %d" % serial, **gen)
            if card == "blocked":
                emit_ceremony(kind, "releasing", **slot)
                pause(0.4)
                ask(kind, "another", "blocked", error="token.pin_blocked", **slot)
            elif card in ("full", "full_fixed"):
                # No free slot: refused as the card is read, nothing asked
                # of it, in the words its firmware allows (Amendment A of
                # FORMAT Revision 3, keys.go keyToEnroll 3c).
                code = "token.no_empty_slot" if card == "full" else "token.no_empty_slot_fixed"
                emit_ceremony(kind, "releasing", **slot)
                pause(0.4)
                ask(kind, "another", "failed", error=code, **slot)
            else:
                makes = bool(knobs.get("generate")) or card in ("proof", "cannot_make", "unusable")
                ask(kind, "pin", "pin", retries=3, retriesKnown=True, **dict(slot, willGenerate=makes))
                if makes:
                    # The key made on the YubiKey before its touch; the
                    # made-key line went with the PIN (Generate clears it).
                    emit_ceremony(kind, "deriving", pinAsked=True, **slot)
                    pause(1.0)
                    if card != "cannot_make":
                        gen = {"generated": True}
                        slot.update(gen)
                if card in ("not_usable", "cannot_make", "unusable"):
                    code = "token.not_usable" if card == "not_usable" else "token.cannot_make"
                    emit_ceremony(kind, "releasing", pinAsked=True, **slot)
                    pause(0.4)
                    ask(kind, "another", "failed", error=code, pinAsked=True, **slot)
                elif card == "proof":
                    emit_ceremony(kind, "touch", pinAsked=True, n=1, **slot)
                    pause(1.5)
                    emit_ceremony(kind, "releasing", pinAsked=True, n=1, **slot)
                    pause(0.4)
                    ask(kind, "another", "failed", error="token.proof", pinAsked=True, n=1, **slot)
                else:
                    break
            # Use another YubiKey: the refused one is waited out, named by
            # its serial, and the next one passes.
            emit_ceremony(kind, "swap_key", insertLabel="the key to enroll", removeLabel="YubiKey %d" % serial, **ev, **gen)
            pause(wait * 1.5)
            serial, card = 30117264, ""
        emit_ceremony(kind, "touch", pinAsked=True, n=1, **slot)
        pause(1.5)
        commit = dict(slot, pinAsked=True, n=1, phase="commit")
        if knobs.get("touch") == "timeout":
            # The YubiKey stopped waiting at the touch: the act ends there,
            # nothing committed, the key made (if any) left on the card.
            emit_ceremony(kind, "releasing", pinAsked=True, n=1, **slot)
            pause(0.4)
            play_events(kind, [("failed", dict(slot, pinAsked=True, n=1, error="token.touch"))], pause, 0.8, release)
            return
        if knobs.get("fail"):
            events = [("deriving", commit), ("failed", dict(commit, error=knobs["fail"]))]
        else:
            end = {k: knobs[k] for k in ("retireError",) if knobs.get(k)}
            events = [("deriving", commit), ("done", lambda: finish_switch(act, commit, end))]
        play_events(kind, events, pause, 0.8, release)

    run_act(kind, run)


def finish_switch(act, ev, end):
    """The trade on the staged vault (keystore.TradePasswordForToken): the
    standalone password's card gone and the YubiKey's added in its place in
    the list, the switch on; a retirement left owed by the knob; the backups
    card's facts moved by the re-key, no backup taken; After read from the
    vault so left."""
    slots, now = state["slots"], int(time.time())
    label = ev.get("slotLabel") or "YubiKey 21043355"
    at = next((i for i, s in enumerate(slots) if s["type"] == "password"), len(slots))
    slots[:] = [s for s in slots if s["type"] != "password"]
    slots.insert(min(at, len(slots)), {"recipientId": secrets.token_hex(16), "type": "hardware", "label": label, "createdAt": now, "removable": True})
    state["entangled"]["on"] = state["vault"]["entangled"] = True
    slot_facts()
    if end.get("retireError") and not state.get("retire_owed"):
        state["retire_owed"] = True
    note_backup(act, False)
    out = dict(ev)
    out.update(end)
    out["after"] = after_facts()
    return out


def play_events(kind, events, wait, gap, ended=None):
    """Emits an act's events a step apart - wait is pause for an act a
    cancel may end, time.sleep for a scene. An end (Done, Failed, or a
    final state made as it is played) ends the act: ended (a live act's
    release) runs first, then the parked act is forgotten and the status
    emitted after the event, as the core's finish emits vault.state after
    its last vault.ceremony; nothing is played after an end."""
    for step, f in events:
        if callable(f) or step in ("done", "failed"):
            fields = f() if callable(f) else f
            if ended is not None:
                ended()
            emit_ceremony(kind, step, **fields)
            state["act"] = None
            emit_status()
            return
        emit_ceremony(kind, step, **f)
        wait(gap)


def end_events(act, ev, end, applies):
    """An act's end once its proof has passed, as the core's landChange,
    backUpAfter and finish make it (keys.go): Phase "commit" for an act
    that writes the slot region; Phase "backup" when a backup was asked
    for and the retirement landed - with a "retireError" the backup is not
    taken and the act's backupError is vault.retire_owed, and the backup
    asked for is otherwise written (backedUp) unless a knob says why not;
    then the final state. That one is made as it is played (finish_act),
    since that is when the act lands on the staged vault and After is read
    from the vault so left. The phase stays on the final state, as the
    core's state keeps it."""
    kind = act["kind"]
    end = dict(end)
    out = []
    if kind in COMMITS:
        ev = dict(ev, phase="commit")
        out.append(("deriving", ev))
    if end.get("retireError"):
        if act.get("backup") and "backupError" not in end:
            end["backupError"] = "vault.retire_owed"
    elif kind == "export" or act.get("backup") or end.get("backedUp") or end.get("backupError"):
        if end.get("backupError") != "vault.retire_owed":
            ev = dict(ev, phase="backup")
            out.append(("deriving", ev))
        if kind != "export" and not end.get("backupError"):
            end["backedUp"] = True
    step = "done"
    if kind == "enroll" and applies and act.get("type") == "recovery":
        # A recovery key's enrolment ends showing the new key, which the
        # page draws in the recovery key's dialog (keys.go BeginEnroll).
        step = "recovery"
    elif kind == "records":
        step = "records"
    elif kind == "reveal" and applies:
        # The key shown in the recovery key's dialog, which App draws
        # (keys.go RevealRecoveryKey): the final state, no prompt.
        step = "recovery"
    out.append((step, lambda: finish_act(act, ev, end, applies)))
    return out


def finish_act(act, ev, end, applies):
    """The final state of an act that landed: the act given to the staged
    vault when its arguments say what that is (apply_act); the vault left
    owed by a retirement that did not land (the warning then stands, as
    the core's retireFailed leaves it); the backups card's facts moved
    (note_backup); and After, for an act that wrote the slot region."""
    kind = act["kind"]
    out = dict(ev)
    out.update(end)
    if applies:
        out.update(apply_act(act))
    if kind == "records":
        out["slotLabel"] = "mock-incoming"  # the merge's handle (merge.go): IncomingRecords reads no handle here
    if kind == "reveal" and applies:
        s = _slot(act.get("recipientId") or "")
        out.update(slotLabel="/s/" + secrets.token_hex(8), recoveryId=(s or {}).get("recoveryId", ""))
    if end.get("retireError") and not state.get("retire_owed"):
        state["retire_owed"] = True
    note_backup(act, bool(end.get("backedUp")) or kind == "export")
    if kind in COMMITS:
        out["after"] = after_facts()
    return out


def apply_act(act):
    """What an act committed, on the staged vault (keys.go): the way in an
    enrolment added - a recovery key's shown at once, its one-time URL and
    ID on the final state - the one a removal took away, the switch moved,
    every recovery key a replacement made in place of the one it replaces
    with that one's label; then the facts the core reads again from the
    slots (slot_facts). What it returns rides the final state."""
    kind, slots, now, out = act["kind"], state["slots"], int(time.time()), {}
    if kind == "enroll":
        rid = secrets.token_hex(16)
        typ = {"token": "hardware", "password": "password", "recovery": "recovery"}.get(act.get("type"), "hardware")
        label = act.get("label") or {"password": "Password", "recovery": "Recovery key"}.get(typ, "YubiKey 21043355")
        s = {"recipientId": rid, "type": typ, "label": label, "createdAt": now, "removable": True}
        if typ == "recovery":
            s["recoveryId"] = recovery_id(rid)
            out = {"slotLabel": "/s/" + secrets.token_hex(8), "recoveryId": s["recoveryId"]}
        if typ == "password" and not any(x["type"] == "hardware" for x in slots):
            # Option A (ruled 2026-11-07): a password joins only a vault with
            # no YubiKey, and its commit ends the switch (keystore AddSlot).
            state["entangled"]["on"] = state["vault"]["entangled"] = False
        slots.append(s)
    elif kind == "remove":
        slots[:] = [s for s in slots if s["recipientId"] != act.get("recipientId")]
    elif kind == "rename":
        # The record wrapped again under its new name, its identity kept
        # (keystore RenameSlot); the default as the core gives it, a
        # YubiKey's from a serial this mock makes of its recipient ID.
        s = _slot(act.get("recipientId") or "")
        if s is not None:
            name = act.get("label") or ("Recovery key" if s["type"] == "recovery" else "YubiKey %d" % (int(s["recipientId"][:8], 16) % 100000000))
            s["label"] = name
            out = {"slotLabel": name}
    elif kind == "entangle":
        state["entangled"]["on"] = state["vault"]["entangled"] = bool(act.get("on"))
    elif kind == "replace":
        for s, rid in zip([s for s in slots if s["type"] == "recovery"], act.get("newRids") or []):
            s.update(recipientId=rid, recoveryId=recovery_id(rid), createdAt=now)
    slot_facts()
    return out


def slot_facts():
    """The facts the core derives from the slot set after a change
    (session.go statusLocked; keystore Removable and CanEnableEntangled):
    which ways in the vault has, whether it is left with recovery keys
    alone, and FORMAT 6.4's invariant for each card's Remove... and for
    turning the password on, as keystore checkInvariant applies it - no
    standalone password beside a YubiKey, and two ways in whose required
    secrets are disjoint. A count of ways in is not that rule: every
    standalone password needs the one secret "password", whichever it is,
    and every YubiKey needs the vault's password while it is on, so two
    standalone passwords and one recovery key let go of a password but
    never of the recovery key."""
    slots, v = state["slots"], state["vault"]

    def secrets_of(s, entangled):
        # keystore secrets(): a YubiKey's own key, and "pwd" while the
        # vault's password is on; one name for every standalone password;
        # each recovery key its own.
        if s["type"] == "hardware":
            return {"token:" + s["recipientId"]} | ({"pwd"} if entangled else set())
        if s["type"] == "password":
            return {"password"}
        return {"recovery:" + s["recipientId"]}

    def holds(rest, entangled):
        types = {s["type"] for s in rest}
        if "hardware" in types and "password" in types:
            return False
        sets = [secrets_of(s, entangled) for s in rest]
        return any(sets[i].isdisjoint(sets[j]) for i in range(len(sets)) for j in range(i + 1, len(sets)))

    on = bool(state["entangled"].get("on"))
    for s in slots:
        s["removable"] = holds([o for o in slots if o is not s], on)
    state["entangled"]["canEnable"] = holds(slots, True)
    v["hasHardwareSlot"] = any(s["type"] == "hardware" for s in slots)
    v["hasPasswordSlot"] = any(s["type"] == "password" for s in slots)
    v["setupNeeded"] = bool(slots) and not v["hasHardwareSlot"] and not v["hasPasswordSlot"]


def after_facts():
    """CeremonyState.After (keys.go afterFactsOf): the recovery keys' IDs
    as the cards show them, the switch, and whether every way in is a
    recovery key - read from the staged vault as the act left it."""
    slots = state["slots"]
    return {"recoveryIds": [s.get("recoveryId", "") for s in slots if s["type"] == "recovery"],
            "entangled": bool(state["entangled"].get("on")),
            "setupNeeded": bool(slots) and all(s["type"] == "recovery" for s in slots)}


def note_backup(act, backed_up):
    """The backups card's facts after an act (keys.go BackupStatus, read
    from the stamp a backup writes): a backup taken records its date and
    holds every archive, the vault's key and its recovery keys as they now
    are; a re-key without one leaves the last backup at a retired key, and
    a replacement without one leaves it opening only with keys replaced."""
    b = state.setdefault("backup", {})
    if backed_up:
        b.update(at=int(time.time()), missing=0, rekeyed=0, vaultRekeyed=False, keysReplaced=False)
    elif b.get("at") and (act.get("rekey") or act["kind"] in ("rotate", "replace")):
        b["vaultRekeyed"] = True
        if act["kind"] == "replace":
            b["keysReplaced"] = True


def receipt(act, n):
    """A replacement's IDs (keys.go replaceWith): the recovery keys it
    replaces, in the order the Vault page lists them, and as many new
    ones, n of each (the staged count when n is 0), the new recipient IDs
    kept on the act so that its Done gives the staged vault those keys."""
    olds = [s["recoveryId"] for s in state["slots"] if s["type"] == "recovery"]
    n = n or len(olds) or 1
    olds = (olds + [recovery_id(secrets.token_hex(16)) for _ in range(n)])[:n]
    act["newRids"] = [secrets.token_hex(16) for _ in range(n)]
    return {"oldIds": olds, "newIds": [recovery_id(r) for r in act["newRids"]], "keepIndex": n, "keepCount": n}


def tray_unlock(body):
    """The tray's Unlock... (tray_windows.go firstItem): begin the unlock
    where the vault is Locked - the YubiKey where it has one, else the
    password - then tell the page, which shows its lock scene."""
    v = state["vault"]
    if v["state"] == "locked":
        begin_unlock(["token" if v.get("hasHardwareSlot") else "password"])
    emit("shell.unlock", None)


# What the page's System.invoke reaches in a browser: WebView2's
# postMessage, stood in by a POST of the "secret ..." line to /mock/secret.
# Defined before the page's modules load (the runtime picks its channel
# once, at import); every other runtime message (window drags, ready) is
# dropped, as a browser has no window to move.
SHIM = (b'<script>window.chrome = window.chrome || {};'
        b'if (!window.chrome.webview) window.chrome.webview = { postMessage: function (m) {'
        b'if (typeof m === "string" && m.indexOf("secret ") === 0)'
        b' fetch("/mock/secret", { method: "POST", headers: { "Content-Type": "text/plain" }, body: m });'
        b'} };</script>')


def handle(method_id, args):
    v = state["vault"]
    m = METHODS.get(method_id)
    if m is None:
        return None
    # A refusal staged from outside, for the paths a happy mock cannot
    # reach: POST /mock/state {"failNext": {"page": "archive.compacting"}}
    # makes the next call of that method answer that code once. Mock
    # scaffolding; the core has nothing of the kind.
    pending = state.get("failNext") or {}
    name = getattr(m, "__name__", "")
    if name in pending:
        return Err(pending.pop(name))
    return m(args)

METHODS = {
    3940765069: vault_status,                                   # vault.Status
    3956196437: lambda a: [{"name": "Yubico YubiKey OTP+FIDO+CCID 0"}],
    1779776360: begin_unlock,                                   # BeginUnlock
    3770426637: lambda a: None, 951839700: lock_vault, 4094929714: lambda a: None, 2320277474: activity,  # 951839700 vault.Lock, 2320277474 vault.Activity
    2953146167: lambda a: None, 882388909: lambda a: None,
    4176692468: lambda a: listed(bool(a and a[0])),             # archives.List
    923201420: open_archive,                                    # archives.Open
    2811090123: open_path,                                      # archives.OpenPath (APP.md 14)
    660127987: leave_archive,                                   # archives.Leave (the page left)
    1388822288: close_archive,                                  # archives.Close (the kill switch)
    2300343171: close_all, 2169725132: lambda a: None, 474530495: lambda a: None,     # archives.CloseAll
    422512670: lambda a: None, 1162996984: held(create_archive),  # archives.Create, held by the barrier (2.4)
    # Verify, Compact and Rotate key run on a closed archive: the core
    # opens it for the operation and closes it again (APP.md 2.3).
    2111968017: lambda a: record_op("compact", a, 8_000_000_000, seconds=6.0, phase="compacting"),
    2422192787: reclaim_space,                                  # archives.ReclaimSpace (APP.md 2.3)
    3689812034: held(lambda a: record_op("rotate", a, 1_000_000)),  # archives.RotateKey, held
    3359801409: lambda a: record_op("verify", a, 4_000_000_000, seconds=5.0),
    # The archive's tree, and its operations. Save, Discard and KeepOpen
    # went on 2026-09-09: each operation is its own transaction, committed
    # at its end, and CancelOp aborts a running add or replace.
    # Each of these is the mounted page's: an archive that is not mounted
    # - left, closed, draining - answers archive.not_open (APP.md 2.3).
    2601627082: mounted_only(page),                             # archive.Page
    1305430966: mounted_only(children_ids),                     # archive.Children
    2565212395: mounted_only(lambda a: stat()),                 # archive.Stat
    3241529081: mounted_only(create_folder),                    # archive.CreateFolder
    191579688: mounted_only(move),                              # archive.Move
    2769288047: mounted_only(add_files), 3008447636: mounted_only(add_folder),
    3231340199: mounted_only(replace_file), 3839303214: mounted_only(delete_records),
    3028646727: mounted_only(rename_record), 585645538: mounted_only(extract),
    913354260: mounted_only(preview_url), 723007364: mounted_only(lambda a: state["text"]),
    1850767145: mounted_only(check_names),
    2446376312: cancel_op,                                      # archive.CancelOp (allowed while draining)
    448053830: lambda a: op_view(state["ops"].get(a[0] if a else "", {"id": "", "kind": "add", "archiveId": "", "done": 0, "total": 0, "items": 0, "phase": "", "startedAt": NOW, "finished": True})),
    632849442: lambda a: state["slots"], 309727738: lambda a: None, 3159373965: lambda a: None, 1280438677: lambda a: None,
    207819850: lambda a: None, 3463005426: lambda a: None, 3166408438: lambda a: None,  # RevealRecoveryKey, SaveRecoveryKey, DropRecoveryKey
    332274822: lambda a: None,
    # The vault's entangled password and the last backup (APP.md §13). Each
    # id is FNV-1a/32 over "github.com/dreamxwarden01/enfold/internal/app/
    # api.<Struct>.<Method>" — the name only, so a method keeps its id
    # whatever its arguments become (BeginEnroll lost one and later gained
    # one; the acts that re-key gained theirs) and a rename moves one in
    # silence.
    898464716: entangled_state,                                 # keys.EntangledState (the switch's facts too)
    3195461596: begin_switch,                                   # keys.BeginSwitchToToken (ruled 2026-11-07)
    2247223905: lambda a: None,                                 # keys.SetEntangled (a ceremony: begin_act, below)
    3747209322: lambda a: None,                                 # keys.ChangeEntangledPassword (the same)
    3774546620: last_export_at,                                 # vault.LastExportAt (backup.at)
    2057616059: backup_status,                                  # vault.BackupStatus (APP.md 13)
    3319062579: lambda a: {"path": a[0], "kind": "backup", "modifiedAt": NOW - 90000, "vaultMatches": bool(state.get("fileMatches", True)), "slotCount": 1, "hardware": 0, "password": 0, "recovery": 1, "newer": False,
                           "recoverySlots": [{"recipientId": "03" * 16, "label": "Recovery key - printed, in the safe", "createdAt": NOW - 600000}], "generation": 4,
                           "rekeyed": bool(state.get("fileRekeyed"))},  # vault.InspectFile
    # The Archives page as the inspector, and the merge (APP.md 13).
    2187678638: lambda a: set_field(a, "name"),                 # archives.Rename
    48311342: lambda a: set_field(a, "description"),            # archives.SetDescription
    2517846314: lambda a: details(a[0]) if a else None,         # archives.Details
    2605071885: held(lambda a: forget(a, NOW)),                 # archives.Forget, held by the barrier (2.4)
    2523843286: held(lambda a: forget(a, 0)),                   # archives.Restore, held
    2185012391: held(lambda a: forget(a, NOW)),                 # archives.Delete, held
    118112595: check_files,                                     # archives.CheckFiles (a CheckReport)
    1148297629: lambda a: None,                                 # vault.InspectRecords (a ceremony)
    2398325755: lambda a: {"records": state["incoming"], "tampered": state["incomingTampered"]},  # vault.IncomingRecords
    1344102321: held(lambda a: None),                           # vault.MergeRecords, held
    3468826983: lambda a: None,                                 # vault.DiscardRecords
    18027300: lambda a: None, 1994498129: lambda a: None, 3093488550: verify_backup,  # ImportFile, FinishSetup, VerifyBackup
    2652127606: settings_get, 740356410: settings_set,
    3606391931: lambda a: None, 3229291943: lambda a: state.get("pickFiles") or ["D:/Pictures/a.jpg", "D:/Pictures/b.jpg"], 2529646972: lambda a: state.get("pickFolder") or "D:/Pictures", 2079207478: lambda a: None,
    842300112: lambda a: None, 1923582270: lambda a: state.get("savePath") or "D:/new.efd", 3130426784: lambda a: None,
    945813141: drag_out,                                        # shell.DragOut (APP.md 3)
    2169987085: close_decided,                                  # shell.CloseDecided (APP.md 2.4)
    1615108156: pending_open,                                   # shell.PendingOpen (APP.md 14)
    664142233: open_data_folder,                                # shell.OpenDataFolder (APP.md 2.4)
    1712651084: clipboard_files,                                # shell.ClipboardFiles (APP.md 3, 6 Paste)
}
# The Vault page's acts and the import's proof open their panel (begin_act,
# above): they answered None and drew nothing before. Turning the password
# on or off is one of them since the re-key was built: it no longer flips
# the switch at once, but at its played Done, as the core commits only
# then; and ReplaceRecoveryKeys is new.
METHODS.update({
    309727738: begin_act("enroll"),                             # keys.BeginEnroll
    1280438677: begin_act("remove"),                            # keys.RemoveSlot
    332274822: begin_act("rotate"),                             # keys.RotateNow
    3159373965: begin_act("export"),                            # keys.ExportBackup
    207819850: begin_act("reveal"),                             # keys.RevealRecoveryKey
    2247223905: begin_act("entangle"),                          # keys.SetEntangled
    3747209322: begin_act("password"),                          # keys.ChangeEntangledPassword
    3877776464: begin_act("replace"),                           # keys.ReplaceRecoveryKeys (new)
    1148297629: begin_act("records"),                           # vault.InspectRecords
    959936372: begin_act("rename"),                             # keys.BeginRename (ruled 2026-11-29)
})
# The first way in's ceremonies, played (see above): they answered None and
# played nothing before, so a dialog's Continue led nowhere here.
METHODS.update({
    882388909: create_vault,                                    # vault.CreateVault
    18027300: import_file,                                      # vault.ImportFile
    1994498129: finish_setup,                                   # vault.FinishSetup
    3770426637: cancel_unlock,                                  # vault.CancelUnlock
})

class H(SimpleHTTPRequestHandler):
    def __init__(self, *a, **k):
        super().__init__(*a, directory=DIST, **k)

    def log_message(self, *a):
        pass

    def do_GET(self):
        # The page itself, with the raw channel's stand-in ahead of its
        # modules (SHIM, above).
        if self.path.split("?")[0] in ("/", "/index.html"):
            with open(os.path.join(DIST, "index.html"), "rb") as f:
                data = f.read().replace(b"<head>", b"<head>" + SHIM, 1)
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # What the core would have emitted, drained by the page (see the
        # module docstring for the one line that dispatches them).
        if self.path.startswith("/mock/events"):
            queued, state["events"] = state["events"], []
            return self.reply(queued)
        # The preview transport (APP.md 4): a body under the token minted
        # at Open, and 404 for anything else - a token that was forgotten
        # at Leave or Close, or one the mount does not know - so the page's
        # <img> shows what the core would: nothing, once the page is left.
        if self.path.startswith("/p/"):
            parts = self.path.split("/")
            token = parts[2] if len(parts) > 2 else ""
            if not state.get("mounted") or not token or token != state["token"]:
                self.send_response(404)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            data = (b'<svg xmlns="http://www.w3.org/2000/svg" width="640" height="400" viewBox="0 0 640 400">'
                    b'<rect width="640" height="400" fill="#c9d9d5"/>'
                    b'<circle cx="480" cy="120" r="48" fill="#f2efe4"/>'
                    b'<path d="M0 400 L200 190 L330 320 L420 240 L640 400 Z" fill="#4c7c72"/></svg>')
            self.send_response(200)
            self.send_header("Content-Type", "image/svg+xml")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # The one-time recovery URL the core would mint: 48 digits, once.
        if self.path.startswith("/s/"):
            data = b"1234 5678 9012 3456 7890 1234 5678 9012 3456 7890 1234 5678"
            self.send_response(200)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        super().do_GET()

    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        if self.path.startswith("/mock/secret"):
            # A line, not JSON: what the shim posts for System.invoke.
            submit_secret(self.rfile.read(n).decode("utf-8"))
            return self.reply({"ok": True})
        body = json.loads(self.rfile.read(n) or b"{}")
        if self.path.startswith("/mock/preview"):
            name = body.get("name", "")
            if "retire_owed" in body:
                # The retirement's barrier, staged beside any preview - a
                # lock screen's or a dialog's - and said on the status.
                state["retire_owed"] = body["retire_owed"]
                emit_status()
            if name in PREVIEW_OPS:
                return self.reply({"ok": True, "op": PREVIEW_OPS[name](body)})
            over = PREVIEWS.get(name)
            if over is None:
                return self.reply({"ok": False, "names": sorted(list(PREVIEWS) + list(PREVIEW_OPS))})
            state["vault"].update(over)
            # A state made unlocked from outside says the core's defaults
            # for the effective timeouts unless the poster set them.
            if state["vault"].get("state") == "unlocked" and not state["vault"].get("idleEffectiveMinutes"):
                state["vault"]["idleEffectiveMinutes"], state["vault"]["absoluteEffectiveMinutes"] = 10, 60
            return self.reply({"ok": True})
        if self.path.startswith("/mock/state"):
            names = body.pop("openNames", None)
            for k, v in body.items():
                if isinstance(state.get(k), dict) and isinstance(v, dict):
                    state[k].update(v)
                else:
                    state[k] = v
            # After the merge, so the count it sets is not undone by a
            # "vault" posted beside it.
            if names is not None:
                mark_open(names)
            # A request staged from outside raises the high-water mark at
            # once, so a preview fired after it is newer than it whether
            # or not the page has come for it yet (APP.md 14).
            note_open_seq()
            return self.reply({"ok": True})
        args = body.get("args") or {}
        if isinstance(args, dict) and "methodID" in args:
            out = handle(args["methodID"], args.get("args") or [])
            if isinstance(out, Err):
                return self.refuse(out.code, out.extra)
            return self.reply(out)
        return self.reply({})

    def refuse(self, code, extra=None):
        cause = {"code": code}
        cause.update(extra or {})
        data = json.dumps({"kind": "Error", "message": code, "cause": cause}).encode()
        self.send_response(500)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def reply(self, obj):
        data = json.dumps(obj).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def end_headers(self):
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

if __name__ == "__main__":
    PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8125
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
