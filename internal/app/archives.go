package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dreamxwarden01/enfold/internal/archive"
	"github.com/dreamxwarden01/enfold/internal/compress"
	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// openArchive is one archive the core holds open (APP.md §2.3): the
// committed snapshot — the files and the directories, re-taken after every
// commit — the preview token, the reader count and what holds the handle
// open. There is no overlay and no dirty state since 2026-09-09: every
// operation is its own transaction, committed at its end, and no clock of
// its own since 2026-09-10 — an open archive has no timeout (DESIGN.md §10).
// Fields are guarded by Core.mu; opMu serialises operations that touch the
// handle, and a running operation holds it for the whole of its transaction.
type openArchive struct {
	id   [16]byte
	path string
	name string
	a    *archive.Archive
	opMu sync.Mutex // one operation on the handle at a time
	// The committed snapshot is both record tables: a directory is a record
	// of its own (FORMAT.md R39) and no folder is projected from a name.
	snap    []archive.FileInfo
	dirSnap []archive.DirInfo
	byID    map[[16]byte]int
	dirByID map[[16]byte]int
	seq     uint64
	// state is open | compacting | needs_reopen | closing | closed:
	// closing is the kill switch's from its first hold to the close, and a
	// detached handle's (Core.going) until letGo closes it.
	state   string
	token   string
	readers int
	// What holds the handle open (APP.md §2.3, ruled 2026-09-10). mounted is
	// the page: set by an Open, cleared by Leave, and an archive stays open
	// for as long as it stands, vault locked or not. claims are the
	// Archives-page operations that opened this archive for themselves and
	// have not registered their operation yet — the moment one is registered
	// the ops map holds the handle instead. With none of these, no reader and
	// no running operation, nothing is looking at the archive and it is
	// closed at once: there is no clock to wait for.
	mounted bool
	claims  int
	// gone is closed once, when the handle is really closed: by
	// closeArchiveLocked for a handle in the archives, by letGo for one that
	// was detached (Core.going). A caller that finds the handle closing — the
	// kill switch has it, or it is being let go — waits on it and then opens
	// afresh: nobody takes over a handle that is going.
	gone chan struct{}
	// left: the exit's wait gave up on this detached handle, whose reader
	// had not returned within the budget, and no later ResolveForShutdown
	// waits for it again (shutdown.go awaitGoing).
	left bool
	// The handle's figures, cached at every snapshot so that nothing under
	// the state mutex takes the archive's own mutex (a running hash holds
	// it for the whole read). records counts live files and directories
	// together; files counts files alone.
	size    uint64
	files   int
	records int
	free    uint64
	// copyMismatch: the file's seq is not the one the registry last saw.
	copyMismatch bool
	// Registry facts.
	kid        [16]byte
	keyVersion int
	// vault is the vault this handle was opened under, set once in
	// openReserved before the handle enters the archives and never written
	// again: a receipt is its vault's, written only while that vault is the
	// one selected (the vault's identity at registry writes, ruled
	// 2026-12-11).
	vault vaultMark
	// method is the archive's compression as the views name it: one of
	// the five words of APP.md §3, read from the record's policy.
	method      string
	receiptOwed bool
	lastSavedAt int64
	// Preview quiescing for the whole-file compaction the user asked for
	// (APP.md §2.3). The core's own reclaim never sets it: a move copies an
	// extent a reader may be reading and retargets nothing (FORMAT.md R40).
	quiesced bool
	// reclaiming: a reclaim has been found due and is being registered
	// (ops.go planLoop, ReclaimSpace), so that two commits ending at once —
	// or a commit and a reader's end — start one run, not two. The ops map
	// answers for the run from its registration on.
	reclaiming bool
	// The in-place run's figures (APP.md §2.3 "Space comes back", ruled
	// 2026-11-03): the plan is made off the commit's own call, on a
	// goroutine of its own, one at a time per archive (ops.go planReclaim).
	// fig is the last plan that landed, nil until one has; planning says a
	// plan is being made, and replan that a newer trigger came while it was,
	// so the plan in hand is dropped and made again rather than a second
	// one started beside it; planAuto is whether the plan may start the
	// automatic run, and planSelf the operation whose own commit asked for
	// it, which is not one of the operations that hold a run off.
	fig      *ReclaimView
	planning bool
	replan   bool
	planAuto bool
	planSelf *op
	// figHeld: fig was made while a preview reader held an extent, which
	// the plan left where it lies (archive.ReclaimPlan.ReadersHeld). Such a
	// figure saying nothing comes back is not final: a reader's end that
	// is not the last is then a trigger too (releaseReader), so that
	// neither the page's figure nor ReclaimSpace's refusal stands on a zero
	// a reader that has gone caused (the outside audit of 2026-11-04,
	// finding 3).
	figHeld bool
	// reclaimHeld: a run on this handle was cancelled, and the core starts
	// none by itself until the user asks for one (ReclaimSpace) or the
	// archive is opened again — a cancel is not a pause the next commit
	// undoes (the owner's softening, 2026-11-03). The figures go on being
	// made.
	reclaimHeld bool
}

// owedReceipt is a commit's receipt a lock stranded (APP.md §2.3). vault is
// the vault it is owed to, the handle's: it is paid only into that vault at
// that place (the vault's identity at registry writes, ruled 2026-12-11).
type owedReceipt struct {
	vault     vaultMark
	kid       [16]byte
	seq       uint64
	size      uint64
	writtenAt int64
	hash      *[32]byte
}

// findArchive returns the archive a page-facing call may use, or the code.
// It serves the page's own methods — Page, Stat, the previews, the
// operations — and answers for a handle the page does not hold exactly as
// for none: archive.not_open. That is the draining state of APP.md §2.3 and
// §4 in one predicate — a handle whose page was left while a body was in
// flight, or which the kill switch is closing, or which an Archives-page
// operation opened for itself, is held by what is in flight and nothing
// else, and admits no new request until an Open mounts it again. Cancel of
// a running operation does not come through here and stays allowed.
func (c *Core) findArchive(id string) (*openArchive, *Error) {
	aid, ok := parseID(id)
	if !ok {
		return nil, coded(CodeParams)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	oa := c.archives[aid]
	if oa == nil || !oa.mounted {
		return nil, coded(CodeArchiveNotOpen)
	}
	switch oa.state {
	case "compacting":
		return nil, coded(CodeArchiveCompacting)
	case "needs_reopen":
		return nil, coded(CodeArchiveNeedsReopen)
	}
	return oa, nil
}

// ListArchives lists the registry's archives — the session's registry when
// unlocked, the open ones alone when locked. Hidden and forgotten records
// are listed together under showHidden and the Status column separates them
// (APP.md §13). Nothing here touches the file system: file missing is the
// presence map's, refreshed by the pass after an unlock and by CheckFiles,
// and a record no pass has measured has no Note at all.
func (c *Core) ListArchives(showHidden bool) ([]ArchiveSummary, *Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []ArchiveSummary{}
	seen := map[[16]byte]bool{}
	if sess, e := c.sessionLocked(); e == nil {
		g := sess.Registry()
		for i := range g.Archives {
			a := &g.Archives[i]
			if (a.Policy&format.PolicyHidden != 0 || a.Forgotten()) && !showHidden {
				continue
			}
			s := ArchiveSummary{
				ID: hexID(a.ArchiveID), Name: a.Name, Path: a.LastPath, StoredSize: a.LastStoredSize,
				LastWrittenAt: a.LastWrittenAt, KeyVersion: len(a.Versions),
				Method: methodOf(a.Policy), Hidden: a.Policy&format.PolicyHidden != 0,
				HashBehind: a.LastSeq - a.HashAtSeq, Description: a.Description, ForgottenAt: a.ForgottenAt,
			}
			if r, owed := c.owed[a.ArchiveID]; owed && c.sameVaultLocked(r.vault) {
				s.ReceiptOwed = true // owed to this vault at this place
			}
			c.decorateLocked(&s, a.ArchiveID)
			if !s.Open && c.vault.presenceKnown[a.ArchiveID] && !c.vault.presence[a.ArchiveID] {
				s.Note = CodeArchiveMissing
			}
			seen[a.ArchiveID] = true
			out = append(out, s)
		}
	}
	for id, oa := range c.archives {
		if seen[id] {
			continue
		}
		s := ArchiveSummary{ID: hexID(id), Name: oa.name, Path: oa.path, KeyVersion: oa.keyVersion, Method: oa.method, LastWrittenAt: oa.lastSavedAt}
		c.decorateLocked(&s, id)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// decorateLocked adds what the core knows about an open archive.
func (c *Core) decorateLocked(s *ArchiveSummary, id [16]byte) {
	oa := c.archives[id]
	if oa == nil {
		return
	}
	s.Open, s.State, s.ReceiptOwed = true, oa.state, s.ReceiptOwed || oa.receiptOwed
	if oa.state != "needs_reopen" && oa.state != "compacting" {
		s.Files, s.FreeSpace = oa.files, oa.free
		if oa.size > 0 {
			s.StoredSize = oa.size
		}
		s.Reclaim, s.CompactNeeds = oa.figLocked(), oa.compactNeeds()
	}
	if oa.copyMismatch && s.Note == "" {
		s.Note = CodeArchiveCopyMismatch
	}
}

// emitArchivesChanged tells the frontend to re-fetch the list. Purged is
// empty on every change but the purge's own (APP.md §13).
func (c *Core) emitArchivesChanged() {
	c.emit(EventArchivesChanged, ArchivesChanged{Purged: []string{}})
}

// emitArchiveChanged bumps and announces one archive's sequence.
func (c *Core) emitArchiveChanged(oa *openArchive) {
	c.mu.Lock()
	oa.seq++
	seq := oa.seq
	c.mu.Unlock()
	c.emit(EventArchiveChanged, ArchiveChanged{ID: hexID(oa.id), Seq: seq})
}

// archiveKeys unwraps every version's key of a record, current first.
// Caller holds the state mutex; the keys are the caller's to zero.
func (c *Core) archiveKeysLocked(rec *format.ArchiveRecord) ([]archive.Key, *Error) {
	sess, e := c.sessionLocked()
	if e != nil {
		return nil, e
	}
	var keys []archive.Key
	add := func(v *format.VersionRecord) *Error {
		k, err := sess.UnwrapArchiveKey(rec.ArchiveID, v)
		if err != nil {
			return c.fail("unwrap archive key", err)
		}
		keys = append(keys, archive.Key{KID: v.KID, Key: k})
		return nil
	}
	for i := range rec.Versions {
		if rec.Versions[i].KID == rec.CurrentKID {
			if e := add(&rec.Versions[i]); e != nil {
				return nil, e
			}
		}
	}
	for i := range rec.Versions {
		if rec.Versions[i].KID != rec.CurrentKID {
			if e := add(&rec.Versions[i]); e != nil {
				zeroKeys(keys)
				return nil, e
			}
		}
	}
	return keys, nil
}

func zeroKeys(keys []archive.Key) {
	for i := range keys {
		kdf.Zero(keys[i].Key[:])
	}
}

// The compression methods a create chooses between (APP.md §3, §6): the
// five words the New archive dialog's segments carry. store is the
// policy's no_compression bit — every file raw, DESIGN.md trap 8 — and
// the other four are the level of FORMAT.md §7.1 bits 3–5, which every
// later writer of the archive follows, on any machine.
const (
	compressionStore   = "store"
	compressionFastest = "fastest"
	compressionNormal  = "normal"
	compressionBetter  = "better"
	compressionBest    = "best"
)

// policyForMethod turns one of those words into the record's policy bits;
// ok is false for anything else.
func policyForMethod(method string) (uint32, bool) {
	var level uint32
	switch method {
	case compressionStore:
		return format.PolicyNoCompression, true
	case compressionFastest:
		level = format.PolicyLevelFastest
	case compressionNormal:
		// Written explicitly rather than left unset, so that the record
		// says what it was created with and not what a writer defaults to.
		level = format.PolicyLevelNormal
	case compressionBetter:
		level = format.PolicyLevelBetter
	case compressionBest:
		level = format.PolicyLevelBest
	default:
		return 0, false
	}
	p, err := format.SetPolicyLevel(0, level)
	if err != nil {
		return 0, false
	}
	return p, true
}

// methodOf names a record's compression for the views: the raw bit first,
// since it decides on its own, then the level — an unset one reading as
// the writer's default, Normal (FORMAT.md §7.1).
func methodOf(policy uint32) string {
	if policy&format.PolicyNoCompression != 0 {
		return compressionStore
	}
	switch format.PolicyLevel(policy) {
	case format.PolicyLevelFastest:
		return compressionFastest
	case format.PolicyLevelBetter:
		return compressionBetter
	case format.PolicyLevelBest:
		return compressionBest
	}
	return compressionNormal
}

// compressLevelOf maps the record's level onto the compressor's presets;
// an unset field is the default, as FORMAT.md §7.1 says.
func compressLevelOf(policy uint32) compress.Level {
	switch format.PolicyLevel(policy) {
	case format.PolicyLevelFastest:
		return compress.Fastest
	case format.PolicyLevelBetter:
		return compress.Better
	case format.PolicyLevelBest:
		return compress.Best
	}
	return compress.Default
}

// archiveOptions builds the writer options from the record and settings.
// The archive's own policy decides how it is written, whoever opens it:
// the raw bit and the level of FORMAT.md §7.1 travel with the archive.
// ArchiveID is the record's own, which is the reader's way into a file whose
// envelope a crash inside a rotation left unreadable (FORMAT.md R33).
func (c *Core) archiveOptionsLocked(rec *format.ArchiveRecord) archive.Options {
	return archive.Options{
		ArchiveID:     rec.ArchiveID,
		DeviceID:      c.deviceIDLocked(),
		NoCompression: rec.Policy&format.PolicyNoCompression != 0,
		Compress:      compress.Params{Level: compressLevelOf(rec.Policy)},
		DictBelow:     c.settings.DictionaryBelow,
	}
}

func (c *Core) deviceIDLocked() [16]byte {
	if sess, e := c.sessionLocked(); e == nil {
		return sess.Registry().DeviceID
	}
	return [16]byte{}
}

// OpenArchive opens a registry archive under the session for its page: the
// archive stays open while the page is shown and has no timeout of its own
// (APP.md §2.3). An archive the core already holds — for an operation of the
// Archives page, or for a reader of a page that was left — is joined rather
// than opened a second time, which is what keeps the archive layer's
// one-handle-per-path rule.
func (c *Core) OpenArchive(id string) (ArchiveStat, *Error) {
	return c.openArchiveFor(id, true)
}

// OpenPath opens the archive a *file* is: a double-click in Explorer, an
// *Open with*, a path on the command line (APP.md §14, decision 4). The
// file is read for its plaintext envelope alone — a few hundred bytes at
// the head, never an open of the archive — and the record is found by the
// archive_id in it and never by the name, so a file that was renamed or
// moved still opens and a file that took an archive's name does not.
//
// What it answers:
//
//   - a record with that id, the vault Unlocked → the record's last_path is
//     moved to this path when it differs, exactly as *Locate…* writes it,
//     and the archive is opened as a double-click of its row opens it. The
//     id comes back and the page goes there.
//   - the vault Locked → vault.needs_unlock, the code every other call of a
//     locked vault answers. The page draws the lock scene and keeps the
//     path, and asks again once the unlock lands.
//   - no record with that id → archive.key_not_in_vault, the file untouched.
//   - a forgotten record → archive.forgotten, as every other operation on
//     one answers (§13): the keys are still there, and it is restored
//     rather than found again.
//   - the archive already open, or being opened, from another file of the
//     same archive_id → archive.open_elsewhere, with that path named. One
//     handle per archive is the rule (§2.3), so this call could not open
//     the file it was given; moving last_path to it would leave the
//     registry naming a copy the page is not reading. The same file,
//     already open → the id, and the page goes there.
//   - an envelope that does not decode, or a file that cannot be read →
//     archive.not_an_archive.
//
// Enfold's own place is refused before any of that: the data folder and
// the vault file are not paths a call of the user's may name (§3), and a
// command line is as much the user's as a dialog is. The refusal is made
// twice — on the name, and then on the handle that was opened, which is
// the one a hard link to vault.eks cannot be spelled around (ops.go
// refuseOpenedSource, the outside review of 2026-09-13).
func (c *Core) OpenPath(path string) (OpenPathResult, *Error) {
	if !filepath.IsAbs(path) {
		// The shell resolves a relative argument against the launch's own
		// working directory before it hands one over (APP.md §14); the
		// core's own working directory is nobody's to guess from.
		return OpenPathResult{}, coded(CodeParams)
	}
	if e := c.refuseVaultPlaces(path); e != nil {
		return OpenPathResult{}, e
	}
	env, e := c.envelopeAt(path)
	if e != nil {
		return OpenPathResult{}, e
	}
	return c.openPathFor(env.ArchiveID, path)
}

// openPathFor is OpenPath once the envelope has named the archive: the
// record, what already holds that archive, the move of last_path and the
// open, in that order.
//
// **Why the reservation** (the second review's finding 1). Three things
// have to agree, and they are decided in three different places: whether
// a handle exists, whether an archive.Open is on its way to becoming one,
// and which file last_path names. Reading the first two and then letting
// the mutex go — with the move and the open still to come — leaves a
// window in which an operation of the Archives page (a Verify, a Compact)
// starts opening the archive at the path this call is about to replace.
// This call would then move last_path to its own file and join that other
// open, and answer success while the page reads the other copy.
//
// So the reservation this call takes before it releases the mutex covers
// the move as well: an open starting inside that window waits for it, and
// re-reads last_path afterwards, which by then names this file. A
// reservation someone else holds is answered like a handle — the same
// file is joined, another file is archive.open_elsewhere — and every wait
// is followed by re-asking the whole question, since anything may have
// happened while this call was not holding the mutex.
func (c *Core) openPathFor(aid [16]byte, path string) (OpenPathResult, *Error) {
	id := hexID(aid)
	// The file this call was given, resolved once and outside the mutex:
	// every comparison below is against this, so the only resolving done
	// under the lock is of the one path that can only be read there — the
	// path a handle or a reservation holds (samePlaceAs).
	want := resolveLinks(path)
	for {
		c.mu.Lock()
		sess, e := c.sessionLocked()
		if e != nil {
			c.mu.Unlock()
			return OpenPathResult{}, e
		}
		rec := findRecord(sess.Registry(), aid)
		if rec == nil {
			c.mu.Unlock()
			return OpenPathResult{}, coded(CodeKeyNotInVault)
		}
		if rec.Forgotten() {
			c.mu.Unlock()
			return OpenPathResult{}, coded(CodeArchiveForgotten)
		}
		last := rec.LastPath
		// A handle for this archive already exists — held by the page, by
		// an operation of the Archives page, or draining behind one — and
		// it was opened on one particular file. A second copy of the same
		// archive is not that file, and there is one handle per archive.
		if oa := c.archives[aid]; oa != nil {
			if oa.state == "closing" {
				// The kill switch has it: it is gone in a moment, and what
				// follows is a fresh open. Nothing is decided against a
				// handle that is being closed under this call — and after
				// the wait the whole question is asked again, since
				// anything may have happened while the mutex was not held.
				gone := oa.gone
				c.mu.Unlock()
				<-gone
				if c.seams.redeciding != nil {
					c.seams.redeciding() // a test, between the wait and the next turn
				}
				continue
			}
			if !samePlaceAs(want, oa.path) {
				openPath := oa.path
				c.mu.Unlock()
				return OpenPathResult{}, &Error{Code: CodeOpenElsewhere, Path: openPath}
			}
			// The very file that is open, and it is mounted here rather
			// than by a second call: comparing the path, letting the mutex
			// go and then opening by id leaves a window in which a Leave
			// or an operation's end closes this handle and another copy's
			// OpenPath installs a handle on *its* file, which this call
			// would then join and report success for (the fourth review's
			// finding). Decided and acted on without the mutex going in
			// between, there is no such window.
			if c.seams.mounting != nil {
				c.seams.mounting() // a test, holding the mutex
			}
			if _, e := c.mountOpenLocked(oa, true); e != nil {
				c.mu.Unlock()
				return OpenPathResult{}, e
			}
			c.mu.Unlock()
			return OpenPathResult{ArchiveID: id}, nil
		}
		// No handle yet, but perhaps an open on its way to one. It knows
		// which file it is opening, which is the whole question here.
		if res := c.opening[aid]; res != nil {
			openPath, done := res.path, res.done
			if !samePlaceAs(want, openPath) {
				c.mu.Unlock()
				return OpenPathResult{}, &Error{Code: CodeOpenElsewhere, Path: openPath}
			}
			c.mu.Unlock()
			<-done
			if c.seams.redeciding != nil {
				c.seams.redeciding() // a test, between the wait and the next turn
			}
			continue // joined: ask the whole question again
		}
		if c.deleting[aid] {
			// A delete has claimed this record and its file is going.
			c.mu.Unlock()
			return OpenPathResult{}, coded(CodeArchiveBusy)
		}
		if g := c.going[aid]; g != nil {
			// A handle of this archive is still being let go, holding its
			// file and its path claim: waited for before the reservation and
			// before Locate moves last_path, and then the whole question is
			// asked again (an archive's close off the mutex, ruled
			// 2026-12-10).
			gone := g.gone
			c.mu.Unlock()
			<-gone
			if c.seams.redeciding != nil {
				c.seams.redeciding() // a test, between the wait and the next turn
			}
			continue
		}
		// Nothing holds this archive, and from here nothing else may start
		// opening it without waiting: the reservation stands across the
		// move of last_path, so no open reads the path this call is
		// replacing.
		res := c.reserveOpenLocked(aid, path)
		c.mu.Unlock()
		// The file has just proved where it is, so the record follows it —
		// through Locate's own write, which is the one place that write is
		// made, and only into the vault the reservation was taken under. An
		// OpenPath overtaken by another vault, or by a copy of this one's file
		// at another place, answers what an open overtaken answers
		// (openReserved), on which the page asks once more and the vault then
		// selected decides afresh (the vault's identity at registry writes,
		// ruled 2026-12-11).
		relocated := false
		if !samePlaceAs(want, last) {
			if elsewhere, e := c.locateFor(res.vault, id, path); e != nil {
				c.releaseOpen(aid, res)
				if elsewhere && e.Code == CodeArchiveNotFound {
					return OpenPathResult{}, coded(CodeNeedsUnlock)
				}
				return OpenPathResult{}, e
			}
			relocated = true
		}
		if c.seams.relocated != nil {
			c.seams.relocated() // a test, the move made and the open still to come
		}
		// And now the open, under the reservation this call still holds —
		// not a release followed by an open by id, which would let another
		// copy's OpenPath reserve, move last_path to itself and install a
		// handle on it in between, leaving this call to join that handle
		// and answer success for a file it was never given (the third
		// review's finding 1). openReserved opens this path and releases
		// the reservation once the handle is installed.
		if _, e := c.openReserved(aid, true, res); e != nil {
			return OpenPathResult{}, e
		}
		return OpenPathResult{ArchiveID: id, Relocated: relocated}, nil
	}
}

// envelopeAt reads a file's plaintext envelope — the head of it, a few
// hundred bytes of the 4 KiB block, never an open of the archive — from a
// handle this opens itself, and judges that handle before it reads a byte
// of it (APP.md §14, §3).
//
// The handle rather than the name, because the name has already been
// judged and a name is not what a file is: a hard link to vault.eks, in a
// folder of the caller's own and under a name of its own, is a path no
// containment test can recognise, and only refuseOpenedSource — os.SameFile
// on the handle, and the path Windows resolved it to — sees it. Without
// that, a command line naming such a link would have the vault's first
// 4 KiB read and answered about (the review's finding 6).
//
// Everything a read can fail with is one answer: a file that is not an
// Enfold archive, or is not there, or will not be read. The cause goes to
// the log, as every other lower-layer error does.
func (c *Core) envelopeAt(path string) (*format.Envelope, *Error) {
	f, err := os.Open(path)
	if err != nil {
		c.log("open path: %s: %v", path, err)
		return nil, coded(CodeNotAnArchive)
	}
	defer f.Close()
	if e := c.refuseOpenedSource(f); e != nil {
		return nil, e
	}
	var b [format.SuperblockSize]byte
	if _, err := f.ReadAt(b[:], int64(format.EnvelopeOff)); err != nil {
		c.log("open path: %s: reading the envelope: %v", path, err)
		return nil, coded(CodeNotAnArchive)
	}
	env, err := format.DecodeEnvelope(b[:])
	if err != nil {
		c.log("open path: %s: %v", path, err)
		return nil, coded(CodeNotAnArchive)
	}
	return env, nil
}

// seams are the moments of an open and a close that a test can stand in.
// What the orderings of §14 are for is what a *second* caller meets at
// each of them, and that cannot be established from outside: every one of
// these is a point a test holds a call at so that the interleaving is
// ordered rather than raced.
//
//   - mounting: inside OpenPath's same-path branch, the state mutex
//     **held**. The window of the fourth review's finding, which must no
//     longer exist: a call held here proves the mutex cannot be taken.
//   - redeciding: after one of OpenPath's waits — a closing handle, a
//     reservation for the same file — and before the next turn of the
//     decision. A call held here is one whose second turn is about to
//     read a world the test has changed under it.
//   - relocated: after OpenPath's move of last_path and before the open,
//     the reservation held. The window the reservation exists for.
//   - closing: inside CloseArchive, immediately before it takes the state
//     mutex. A close held here is inside the core and cannot proceed, so
//     what another caller sees meanwhile is not a matter of timing.
//   - rekeyed: a re-keying act's commits have landed, before the next
//     Session is installed (landChange).
//   - committed: an act's change has landed, before its retirement
//     (landChange): the moment between the two commits of FORMAT R41.
//   - created: CreateArchive has made its archive file and not yet
//     published its record, the state mutex released: the moment a
//     re-keying act can land in.
//   - failAt: asked with "commit", "retire" or "session" before the act's
//     keystore write, before the retirement an act, the unlock or the
//     barrier would make, or before the next Session's derivation after a
//     landed commit; what it returns fails that step in place of the call,
//     and nil lets the call run.
//   - planning: on the plan's own goroutine, before the dry run is made
//     (ops.go planLoop): a test holds the plan here to show the commit that
//     asked for it has already returned.
//
// Every field is nil in every build but a test's.
type seams struct {
	mounting   func()
	redeciding func()
	relocated  func()
	closing    func()
	rekeyed    func()
	committed  func()
	created    func()
	failAt     func(point string) error
	planning   func()
	// committing runs in generateIn with the management key in hand, just
	// before the GENERATE's commit point and outside the state mutex, so a
	// test can cancel or lock in that interval (the outside audit of
	// 2026-12-07).
	committing func()
	// placing runs in install after its last look at the destination and
	// before the placement, so a test can put another process's file there
	// in exactly that window (the selection's races, ruled 2026-12-10, G1).
	placing func()
	// opened runs in openReserved after archive.Open has returned and before
	// the hold that installs the handle, so a test can lock in between (the
	// selection's races, member 2).
	opened func()
	// converted runs in InspectRecords after the incoming records are
	// converted and before the hold that stores them, so a test can lock in
	// between (the selection's races, member 3).
	converted func()
	// takingView runs at a commit's end before its view is taken from the
	// archive (takeView) and before Verify reads the file's figures
	// (verifiedFigures), with the handle's turn held and the state mutex
	// free: site is publish, abort, reclaimCommitted, reclaimFailed, rotate
	// or verify (an archive's close off the mutex, ruled 2026-12-10, part 2).
	takingView func(oa *openArchive, site string)
	// compacted runs at a compaction's end after the finished handle is
	// closed and before the hold that records its receipt, the state mutex
	// free, so a test can publish another vault in between (the vault's
	// identity at registry writes, ruled 2026-12-11).
	compacted func()
	// locating runs in Locate after the new path has been found and before
	// the hold that writes it, the state mutex free, so a test can select
	// another vault in between (the same ruling).
	locating func()
}

// fail is failAt's answer for point, nil when no test set the seam.
func (s *seams) fail(point string) error {
	if s.failAt == nil {
		return nil
	}
	return s.failAt(point)
}

// opening is one archive.Open on its way: the file it is opening, and the
// channel closed once the handle is installed or the open has failed. It
// stands in Core.opening for the whole of that window, so a second opener
// waits for it instead of opening a second handle — and can ask which
// file it is, which is what OpenPath answers about before any handle
// exists (APP.md §2.3, §14).
//
// vault is the vault the open began under, marked in the hold that reserved
// it, in which both callers have read a live session: the open is installed
// only under that vault, and OpenPath's move of last_path is written only
// into it (the vault's identity at registry writes, ruled 2026-12-11).
type opening struct {
	path  string
	done  chan struct{}
	vault vaultMark
}

// reserveOpenLocked installs a reservation for aid. The caller holds the
// state mutex and must release the reservation on every way out.
func (c *Core) reserveOpenLocked(aid [16]byte, path string) *opening {
	res := &opening{path: path, done: make(chan struct{}), vault: c.markLocked()}
	c.opening[aid] = res
	return res
}

// mountOpenLocked is the whole of what an Open does to a handle that
// already exists, in one place so that openArchiveFor and OpenPath do the
// same thing (the fourth review's finding): the handle is mounted when
// the page is what asks and does not hold it yet, and the stat is taken.
// Nothing is emitted — an Open that found a handle changed no archive.
//
// Mounting a handle the page does not hold — one the core opened for an
// Archives-page operation, or one draining after its page was left — is
// an Open, and an Open needs the session (APP.md §2.3, "What stays usable
// after a lock"): a lock preserves the page an archive already had and
// never hands a page one it did not have. The handle then stays as it
// was, unmounted.
//
// The caller holds the state mutex and has established that the handle is
// not closing.
func (c *Core) mountOpenLocked(oa *openArchive, mounted bool) (ArchiveStat, *Error) {
	if mounted && !oa.mounted {
		if _, e := c.sessionLocked(); e != nil {
			return ArchiveStat{}, e
		}
		oa.mounted = true
	}
	return c.statLocked(oa), nil
}

// releaseOpen takes the reservation down and wakes whoever waited on it.
func (c *Core) releaseOpen(aid [16]byte, res *opening) {
	c.mu.Lock()
	if c.opening[aid] == res {
		delete(c.opening, aid)
	}
	c.mu.Unlock()
	close(res.done)
}

// openArchiveFor is the open itself; mounted says whether the page is what
// asks for it. An operation of the Archives page opens with mounted false —
// nothing but the operation holds the handle, so it closes again when the
// operation ends (APP.md §2.3) — and a page that opens the same archive
// meanwhile joins the handle and mounts it, which keeps it open afterwards.
//
// Two callers opening a closed archive at once — an Archives-page operation
// and the page — must end with one handle, not with the archive layer's
// ErrBusy for the second: the first installs an opening reservation under
// the state mutex before it calls archive.Open, and the second finds it,
// waits for it outside the mutex and comes back in to join the handle (the
// outside review of 2026-09-10, finding 5). A handle the kill switch is
// closing is waited for the same way and then opened afresh.
func (c *Core) openArchiveFor(id string, mounted bool) (ArchiveStat, *Error) {
	aid, ok := parseID(id)
	if !ok {
		return ArchiveStat{}, coded(CodeParams)
	}
	c.mu.Lock()
	if oa := c.archives[aid]; oa != nil {
		if oa.state == "closing" {
			// The kill switch has this handle: it is gone in a moment, and
			// what follows is a fresh open — a page never takes over a
			// handle that is being closed under it.
			gone := oa.gone
			c.mu.Unlock()
			<-gone
			return c.openArchiveFor(id, mounted)
		}
		st, e := c.mountOpenLocked(oa, mounted)
		c.mu.Unlock()
		return st, e
	}
	if res := c.opening[aid]; res != nil {
		// Someone else is opening this archive right now: wait for their
		// handle and join it, so that the archive layer sees one Open per
		// path (APP.md §2.3).
		c.mu.Unlock()
		<-res.done
		return c.openArchiveFor(id, mounted)
	}
	if c.deleting[aid] {
		// A delete has claimed this record and its file is going: it is not
		// opened between that claim and the write (APP.md §13).
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeArchiveBusy)
	}
	sess, e := c.sessionLocked()
	if e != nil {
		c.mu.Unlock()
		return ArchiveStat{}, e
	}
	rec := findRecord(sess.Registry(), aid)
	if rec == nil {
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeArchiveNotFound)
	}
	if rec.Forgotten() {
		// The keys are still there: the record is restored, not found again
		// (APP.md §13).
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeArchiveForgotten)
	}
	if g := c.going[aid]; g != nil {
		// A handle of this archive is still being let go: its file and its
		// path claim are held until it is. Waited for, as one the kill switch
		// has, and then the whole question is asked again (an archive's close
		// off the mutex, ruled 2026-12-10).
		gone := g.gone
		c.mu.Unlock()
		<-gone
		return c.openArchiveFor(id, mounted)
	}
	// The reservation: from here until the handle is installed or the open
	// has failed, a second opener of this archive waits rather than opening
	// a second handle. It names the file this open is for, and openReserved
	// releases it — never this function, and never before the handle is in.
	res := c.reserveOpenLocked(aid, rec.LastPath)
	c.mu.Unlock()
	return c.openReserved(aid, mounted, res)
}

// openReserved is the open itself, run with the reservation already held:
// openArchiveFor's own, taken over the file the record names, or the one
// OpenPath holds across its move of last_path (APP.md §14). It opens
// **res.path** — the file the reservation was taken for, not whatever the
// record says by the time it runs — installs the handle, and releases the
// reservation only then.
//
// That the release comes after the handle and not before is the whole
// point (the third review's finding 1). Releasing first and reopening by
// id leaves a gap in which another OpenPath, for another copy of the same
// archive, reserves, moves last_path to its own file and installs a
// handle on it; the first call then joins that handle and answers success
// for a file nobody asked it about. Held through, there is no gap: the
// second call meets the reservation, sees which file it is for, and
// either waits for it or is refused.
func (c *Core) openReserved(aid [16]byte, mounted bool, res *opening) (ArchiveStat, *Error) {
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		c.releaseOpen(aid, res)
	}
	defer release()
	id, path := hexID(aid), res.path
	c.mu.Lock()
	sess, e := c.sessionLocked()
	if e != nil {
		c.mu.Unlock()
		return ArchiveStat{}, e
	}
	// The vault the open began under, marked with the reservation: the keys
	// are read only from it, and the install below is decided again against
	// it (the selection's races, ruled 2026-12-10, member 2; with its path,
	// the vault's identity at registry writes, ruled 2026-12-11). A copy of
	// its file selected at another path is not it.
	m := res.vault
	if !c.sameVaultLocked(m) {
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeNeedsUnlock)
	}
	rec := findRecord(sess.Registry(), aid)
	if rec == nil {
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeArchiveNotFound)
	}
	if rec.Forgotten() {
		c.mu.Unlock()
		return ArchiveStat{}, coded(CodeArchiveForgotten)
	}
	keys, e := c.archiveKeysLocked(rec)
	if e != nil {
		c.mu.Unlock()
		return ArchiveStat{}, e
	}
	opts := c.archiveOptionsLocked(rec)
	name, kid, nv, method, lastAt, lastSeq := rec.Name, rec.CurrentKID, len(rec.Versions), methodOf(rec.Policy), rec.LastWrittenAt, rec.LastSeq
	c.mu.Unlock()

	a, err := archive.Open(path, keys, opts)
	zeroKeys(keys)
	if err != nil {
		if os.IsNotExist(err) {
			return ArchiveStat{}, coded(CodeArchiveMissing)
		}
		return ArchiveStat{}, c.fail("open archive", err)
	}
	oa := &openArchive{id: aid, path: path, name: name, vault: m, a: a, kid: kid, keyVersion: nv, method: method, lastSavedAt: lastAt, gone: make(chan struct{})}
	oa.token = newToken()
	oa.refreshSnapshot()
	if c.seams.opened != nil {
		c.seams.opened()
	}
	c.mu.Lock()
	// An Open needs the session (APP.md §2.3, "What stays usable after a
	// lock"), decided again under the hold that installs the handle: a lock,
	// or another vault unlocked, that landed during archive.Open is answered
	// as a fresh open would be answered now, and the handle is closed after
	// the mutex is released (the selection's races, ruled 2026-12-10, member
	// 2), and since 2026-12-11 by the whole mark, the vault's place with its
	// ID.
	if _, e = c.sessionLocked(); e == nil && !c.sameVaultLocked(m) {
		e = coded(CodeNeedsUnlock)
	}
	if e != nil {
		c.mu.Unlock()
		a.Close()
		return ArchiveStat{}, e
	}
	if c.archives[aid] != nil { // raced with another Open
		c.mu.Unlock()
		a.Close()
		release() // before re-entering, or the re-entry would wait on itself
		return c.openArchiveFor(id, mounted)
	}
	if c.deleting[aid] {
		// A delete claimed the record while the file was being opened: the
		// handle is dropped rather than installed over a file that is going.
		c.mu.Unlock()
		a.Close()
		return ArchiveStat{}, coded(CodeArchiveBusy)
	}
	c.archives[aid] = oa
	oa.state = "open"
	oa.mounted = mounted
	if a.Stale() != nil || a.FreeMapRebuilt() != nil || a.EnvelopeStale() {
		c.log("archive %s opened with warnings: stale=%v freemap=%v envelope=%v", name, a.Stale(), a.FreeMapRebuilt(), a.EnvelopeStale())
	}
	// The reopen check is on last_seq alone (APP.md §2.3, amended
	// 2026-09-09). The size is not compared: an aborted transaction's tail
	// leaves the file larger at the same seq, and the archive layer reclaims
	// it.
	switch fileSeq := a.Seq(); {
	case lastSeq == 0 || fileSeq == lastSeq:
	case fileSeq < lastSeq:
		// Behind the record: an older copy of the file is back — a restored
		// backup. Shown on the archive until a commit records this copy,
		// never adopted silently.
		c.log("archive %s: registry saw seq %d, file is at %d", name, lastSeq, fileSeq)
		oa.copyMismatch = true
	default:
		// Ahead of it: a commit landed and its receipt did not — a crash
		// before the next unlock. The file is the work, so it is adopted, and
		// the registry is brought up to it at this write or owes it like any
		// other receipt.
		c.log("archive %s: the file is at seq %d, ahead of the registry's %d: a receipt was lost", name, fileSeq, lastSeq)
		size, _, _ := a.Stat()
		// The commit nobody recorded happened when the file was last
		// written, not when the registry last heard of it: adopting under
		// lastAt would name a newer commit with an older time, and the
		// Archives list would show a "last saved" earlier than the work it
		// describes. The file's own modification time is the honest source;
		// a stat that fails leaves now, as every other receipt has.
		at := c.now().Unix()
		if fi, err := os.Stat(path); err == nil {
			at = fi.ModTime().Unix()
		}
		oa.lastSavedAt = at
		c.recordReceiptLocked(oa, archive.Receipt{Seq: fileSeq, Size: size, WrittenAt: at}, nil)
	}
	st := c.statLocked(oa)
	c.mu.Unlock()
	c.emitArchivesChanged()
	c.emitState()
	// The figures for the pane and the panel, made off this call as after a
	// commit. An open starts no run: only a commit, the end of an operation
	// or the last reader's close does (APP.md §2.3).
	c.planReclaim(oa, nil, false)
	return st, nil
}

func findRecord(g *format.Registry, id [16]byte) *format.ArchiveRecord {
	for i := range g.Archives {
		if g.Archives[i].ArchiveID == id {
			return &g.Archives[i]
		}
	}
	return nil
}

func newToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// committedView is the committed state as the archive has it: both record
// tables and the three figures. It is taken from the archive with the
// handle's turn held (or by the opener, before anyone else has the handle)
// and the state mutex free, and installed under the state mutex, so that no
// hold of the state mutex takes the archive's own, which a goroutine holding
// no lock of the core can hold across a read in flight (an archive's close
// off the mutex, ruled 2026-12-10). With the turn held no commit lands
// between the taking and the installing, and a Reader opening or closing
// meanwhile changes neither the index nor the free map.
type committedView struct {
	files []archive.FileInfo
	dirs  []archive.DirInfo
	size  uint64
	count int
	free  uint64
}

// takeView takes the committed view from the archive at a commit's end. The
// caller holds opMu and does not hold the state mutex; site names the end
// for the takingView seam, which runs first, so that a test can hold the
// archive's own mutex between the end's last archive call and its view and
// see that the state mutex is still free (the second review of an
// archive's close off the mutex, ruled 2026-12-10).
func (c *Core) takeView(oa *openArchive, site string) committedView {
	if c.seams.takingView != nil {
		c.seams.takingView(oa, site) // a test, before the archive is asked
	}
	return viewOf(oa.a)
}

// viewOf is the committed view as the archive has it: Files, Dirs, Stat.
func viewOf(a *archive.Archive) committedView {
	v := committedView{files: a.Files(), dirs: a.Dirs()}
	v.size, v.count, v.free = a.Stat()
	return v
}

// refreshSnapshot re-takes the committed view — both record tables, since
// the index is a tree — and installs it. Only the opener calls it, before
// the handle is installed and with no seam; every commit's end takes the
// view before the state mutex (takeView) and installs it under it (setView).
func (oa *openArchive) refreshSnapshot() { oa.setView(viewOf(oa.a)) }

// setView installs a committed view taken by takeView (APP.md §2.3). It
// makes no archive call. Caller holds the state mutex and opMu, or is the
// opener.
func (oa *openArchive) setView(v committedView) {
	oa.snap = v.files
	oa.dirSnap = v.dirs
	oa.byID = make(map[[16]byte]int, len(oa.snap))
	for i := range oa.snap {
		oa.byID[oa.snap[i].ID] = i
	}
	oa.dirByID = make(map[[16]byte]int, len(oa.dirSnap))
	for i := range oa.dirSnap {
		oa.dirByID[oa.dirSnap[i].ID] = i
	}
	oa.size, oa.files, oa.free = v.size, v.count, v.free
	// Records is what Extract all is greyed on: live files and folders
	// together, since the file count alone cannot say whether the tree holds
	// anything (APP.md §3).
	oa.records = len(oa.snap) + len(oa.dirSnap)
}

// LeaveArchive is the page leaving the archive (APP.md §2.3, ruled
// 2026-09-10): the archive closes at once and its DEKs go with it, unless
// something is still reading it over the preview transport — then it is
// **draining**: the token admits no new request, every page-facing method
// answers archive.not_open (findArchive), the bodies in flight finish, and
// the archive closes itself after the last (releaseReader). A draining
// archive gets **no timeout** in this version: the state exists for the
// external playback of §4 and its timeout is decided with it, so the core
// says so in the log rather than inventing a clock. A running operation
// holds the handle the same way and the close follows it (ops.go finishOp).
// An archive that is not open, or that the page does not hold, was already
// left: nothing to do.
func (c *Core) LeaveArchive(id string) *Error {
	aid, ok := parseID(id)
	if !ok {
		return coded(CodeParams)
	}
	c.mu.Lock()
	oa := c.archives[aid]
	if oa == nil || !oa.mounted {
		c.mu.Unlock()
		return nil
	}
	oa.mounted = false
	closed := c.dropIfUnheldLocked(oa)
	readers, name := oa.readers, oa.name
	c.mu.Unlock()
	switch {
	case closed:
		c.emitArchivesChanged()
		c.emitState()
	case readers > 0:
		c.log("archive %s: the page was left while %d readers still hold it: it drains — no new request, closed after the last body — with no timeout of its own in this version (APP.md §2.3)", name, readers)
	default:
		c.log("archive %s: the page was left with work still running on it: it closes when that work ends (APP.md §2.3)", name)
	}
	return nil
}

// LeaveAllArchives leaves every archive a page holds: what the shell calls
// as the window is destroyed (APP.md §2.3, §2.4), since the process keeps
// running in the tray and a window recreated from it starts at the list.
// Each archive closes, or drains, exactly as LeaveArchive leaves it.
func (c *Core) LeaveAllArchives() {
	c.mu.Lock()
	var ids []string
	for id, oa := range c.archives {
		if oa.mounted {
			ids = append(ids, hexID(id))
		}
	}
	c.mu.Unlock()
	for _, id := range ids {
		c.LeaveArchive(id)
	}
}

// dropIfUnheldLocked closes an archive nothing holds any more: its page has
// been left (or it was opened for one operation of the Archives page and
// never mounted), no preview reader is reading it, no operation is running
// on it and no claim stands. It is the whole of the archive's lifetime rule
// since the idle clock went (APP.md §2.3, DESIGN.md §10). It reports whether
// the handle was closed, so the caller can announce it outside the mutex.
// Caller holds the state mutex and not opMu.
func (c *Core) dropIfUnheldLocked(oa *openArchive) bool {
	if c.archives[oa.id] != oa || oa.mounted || oa.claims > 0 {
		return false
	}
	if oa.readers > 0 || oa.quiesced || oa.state == "compacting" || c.hasRunningOpLocked(oa.id) {
		return false
	}
	// A short call that takes the handle without registering an operation —
	// a rename, a delete, a folder — holds opMu; it closes the archive itself
	// on its way out (settleArchive), so nothing is left open here.
	if !oa.opMu.TryLock() {
		return false
	}
	defer oa.opMu.Unlock()
	c.closeArchiveLocked(oa)
	return true
}

// settleArchive closes an archive nothing holds any more and announces it.
// Every call that could have been the last thing holding one ends with it:
// the calls that take opMu without registering an operation, and the reader
// releases.
func (c *Core) settleArchive(oa *openArchive) {
	c.mu.Lock()
	closed := c.dropIfUnheldLocked(oa)
	c.mu.Unlock()
	if closed {
		c.emitArchivesChanged()
		c.emitState()
	}
}

// releaseReader ends one preview reader and closes the archive when that
// reader was the last thing holding a page the user has left (APP.md §2.3).
// The last reader of an archive that stays open is where a reclaim is
// planned again: an extent a reader held was left where it lay for the
// run, and may move now (§2.3, FORMAT.md R40); so is any reader's end
// while the figure is a zero readers may have caused (openArchive.figHeld).
// A release that lands while an operation of the archive is registered
// plans nothing here — a run under another operation would only wait on
// the handle — and is not lost either: that operation's own end plans one
// (ops.go finishOp).
func (c *Core) releaseReader(oa *openArchive) {
	c.mu.Lock()
	if oa.readers > 0 {
		oa.readers--
	}
	last := oa.readers == 0
	// A reader that is not the last plans again only when the figure in
	// hand is a zero made while readers held extents, on an archive with
	// unused space to give: that zero may have been this reader's doing,
	// and while it stands the page offers no Reclaim space and
	// ReclaimSpace refuses (archive.nothing_to_reclaim) — with the other
	// reader still open, the last reader's close would come too late, or
	// never (the outside audit of 2026-11-04, finding 3). Any other
	// figure is left for the last reader: a preview streams in many
	// requests, and a plan per request on a figure that already offers the
	// run, or on an archive without a hole, is work for nothing.
	zeroHeld := !last && oa.fig != nil && oa.figHeld && oa.fig.Complete && oa.fig.Back == 0 && oa.free > 0
	closed := c.dropIfUnheldLocked(oa)
	c.mu.Unlock()
	if closed {
		c.emitArchivesChanged()
		c.emitState()
		return
	}
	if last || zeroHeld {
		c.reclaimIfWorth(oa, nil)
	}
}

// acquireForOperation resolves the archive one of the Archives page's own
// operations runs on — Verify, Compact, RotateKey (APP.md §2.3, ruled
// 2026-09-10: the Archives page's operations never ask for the archive to be
// opened first). The handle the page holds is joined; an archive whose page
// is not open is opened as the core's own, its key unwrapped through the
// session, and closed again — the key destroyed — when the operation ends
// (ops.go finishOp). A page that opens it meanwhile joins this handle rather
// than opening a second, so the archive layer's one-handle-per-path rule is
// never tripped. A session that is not live answers as it always did: the
// unwrap needs it.
//
// It returns holding a claim on the handle, which keeps it open until the
// operation is registered; the operation drops the claim as its first act
// (releaseClaim), and a path that then fails to start one must drop it too.
func (c *Core) acquireForOperation(id string) (*openArchive, *Error) {
	aid, ok := parseID(id)
	if !ok {
		return nil, coded(CodeParams)
	}
	for {
		c.mu.Lock()
		oa := c.archives[aid]
		if oa == nil {
			// Opened as the core's own handle, unmounted; the open joins a
			// concurrent one through its reservation. The handle is looked
			// up again rather than trusted: with no claim on it yet, a Leave
			// that landed in between could have closed it, and the loop then
			// simply opens it once more.
			c.mu.Unlock()
			if _, e := c.openArchiveFor(id, false); e != nil {
				return nil, e
			}
			continue
		}
		if oa.state == "closing" {
			// The kill switch has this handle: wait for it to go and open
			// afresh, as a page would.
			gone := oa.gone
			c.mu.Unlock()
			<-gone
			continue
		}
		switch oa.state {
		case "compacting":
			c.mu.Unlock()
			return nil, coded(CodeArchiveCompacting)
		case "needs_reopen":
			c.mu.Unlock()
			return nil, coded(CodeArchiveNeedsReopen)
		}
		oa.claims++
		c.mu.Unlock()
		return oa, nil
	}
}

// releaseClaim gives back what acquireForOperation took. Called from inside
// the operation — where the ops map holds the archive instead, so nothing
// closes — and from every path that acquired one and then did not start an
// operation at all, where it is the close.
func (c *Core) releaseClaim(oa *openArchive) {
	c.mu.Lock()
	if oa.claims > 0 {
		oa.claims--
	}
	closed := c.dropIfUnheldLocked(oa)
	c.mu.Unlock()
	if closed {
		c.emitArchivesChanged()
		c.emitState()
	}
}

// CloseArchive is the kill switch of APP.md §2.3: it closes now, readers or
// not, and never waits behind an add or a verify. Under the state mutex the
// token dies and the handle is marked closing — unmounted, so every
// page-facing method answers archive.not_open from here on, and an Open
// waits for it to be gone — every running operation on it is cancelled, and
// the handle is cut (archive.StopReads), so every body over the preview
// transport fails at its next chunk (§4), the ones behind a read that does
// not return included; then the in-flight readers are killed
// (archive.DropReaders); and only then is the handle's own turn taken, which
// is short — a cancelled operation lets go at its next chunk, its transaction
// aborted and nothing published — and the handle closed with that turn held
// and the state mutex free, since the close waits for a read in flight (an
// archive's close off the mutex, ruled 2026-12-10). The archive is clean
// between operations, so there is nothing to ask about. A compaction is the
// one refusal: it holds the archive's mutex for its whole run and is
// cancelled through its own operation instead.
func (c *Core) CloseArchive(id string) *Error {
	aid, ok := parseID(id)
	if !ok {
		return coded(CodeParams)
	}
	if c.seams.closing != nil {
		c.seams.closing() // a test, inside the core and not yet holding the mutex
	}
	c.mu.Lock()
	oa := c.archives[aid]
	if oa == nil {
		c.mu.Unlock()
		return coded(CodeArchiveNotOpen)
	}
	if oa.state == "compacting" || oa.quiesced {
		// A compaction holds the archive's mutex for its whole run: say so
		// now rather than after it.
		c.mu.Unlock()
		return coded(CodeArchiveCompacting)
	}
	if oa.state == "closing" {
		// Another Close has it: it is gone in a moment, which is what this
		// call asked for.
		gone := oa.gone
		c.mu.Unlock()
		<-gone
		return nil
	}
	oa.token = ""
	oa.mounted = false
	oa.state = "closing"
	c.cancelOpsLocked(aid)
	// The cut, after the cancel: an extraction's read that fails on it then
	// finds its operation cancelled, as it does at the kill below.
	oa.a.StopReads()
	c.mu.Unlock()
	// The bodies fail first: nothing waits for the operation's turn.
	oa.a.DropReaders()
	// The handle's turn: the operation cancelled above lets go at its next
	// chunk. It may have closed the archive itself on its way out — an
	// unmounted handle nothing holds — in which case the job is done.
	oa.opMu.Lock()
	// The close itself, with the handle's turn held and the state mutex
	// free: it waits for a read still in flight. Idempotent, so a no-op when
	// another closer got there first: every closer of an installed handle
	// holds its turn, and letGo lets it go only after the close.
	oa.a.Close()
	c.mu.Lock()
	if c.archives[aid] == oa {
		// A handle in needs_reopen is broken but still holds the file:
		// closing it is what lets a reopen succeed. The handle is closed
		// already; this is the bookkeeping, and gone.
		c.closeArchiveLocked(oa)
	}
	c.mu.Unlock()
	oa.opMu.Unlock()
	c.emitArchivesChanged()
	c.emitState()
	return nil
}

// closeArchiveLocked drops the archive: token forgotten, handle closed —
// which fails every in-flight preview body and zeroes the keys — and gone
// closed, which wakes whoever was waiting for this handle to go. Caller holds
// the state mutex and opMu, and has found the handle in c.archives.
//
// It is the one place the state mutex calls Archive.Close, and only where
// that Close waits for no other goroutine (an archive's close off the mutex,
// ruled 2026-12-10): either no reader is counted (oa.readers == 0), so no
// Reader exists and none can be made without the state mutex, or the caller
// has closed the handle already with the state mutex free (the kill switch,
// a compaction's end) and this is the bookkeeping. A handle something still
// reads goes through closeOrDetachLocked instead.
//
// The state mutex takes an archive's own mutex here only with that handle's
// opMu held, and otherwise only on the opener's fresh handle: an operation's
// progress callback takes the state mutex under the archive's mutex (Compact,
// MoveExtents), always with opMu held, so the two orders never meet. A hold
// of the state mutex that took an archive's mutex without its opMu would
// deadlock against a running compaction's progress.
func (c *Core) closeArchiveLocked(oa *openArchive) {
	oa.token = ""
	oa.mounted = false
	delete(c.archives, oa.id)
	oa.a.Close()
	oa.state = "closed"
	close(oa.gone)
}

// closeOrDetachLocked is the close of a caller that cannot wait: the hold that
// publishes another vault, and the exit. A handle nothing reads is closed here,
// as it always was. One something still reads is cut — every body's next
// read and every new reader refused — taken out of the archives and handed,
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
// archive when it was detached. The entry leaves c.going in the hold that
// closes gone, so a waiter that wakes and asks again never finds it.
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

// CloseAllArchives closes what it can and reports what stayed open — an
// archive being compacted, which holds its handle for the whole run.
func (c *Core) CloseAllArchives() []string {
	c.mu.Lock()
	var list []*openArchive
	for _, oa := range c.archives {
		list = append(list, oa)
	}
	c.mu.Unlock()
	var kept []string
	for _, oa := range list {
		if e := c.CloseArchive(hexID(oa.id)); e != nil {
			kept = append(kept, hexID(oa.id))
		}
	}
	return kept
}

// cancelOpsLocked cancels every unfinished operation of one archive and
// returns what to wait on. Caller holds the state mutex.
func (c *Core) cancelOpsLocked(aid [16]byte) []*op {
	id := hexID(aid)
	var running []*op
	for _, o := range c.ops {
		if !o.finished && o.archiveID == id {
			o.cancel()
			running = append(running, o)
		}
	}
	return running
}

// awaitOps waits for cancelled operations to end, bounded. A cancel reaches
// the write loop within one chunk, so this is milliseconds; the bound is
// there so that nothing waits forever on a syscall that will not return.
func (c *Core) awaitOps(running []*op, budget time.Duration) {
	if len(running) == 0 {
		return
	}
	limit := time.After(budget)
	for _, o := range running {
		select {
		case <-o.over:
		case <-limit:
			c.log("operation %s did not end within %v", o.kind, budget)
			return
		}
	}
}

// hasRunningOpLocked reports whether an unfinished operation stands against
// one archive. Caller holds the state mutex.
func (c *Core) hasRunningOpLocked(aid [16]byte) bool {
	id := hexID(aid)
	for _, o := range c.ops {
		if !o.finished && o.archiveID == id {
			return true
		}
	}
	return false
}

// closeForRecord makes room for a *Forget key…* of an archive that is open
// (APP.md §13): a running operation is cancelled — its transaction aborted,
// nothing published — and the archive is closed. There are no unsaved
// changes to ask about since 2026-09-09.
//
// The cancel comes first and is awaited, because an operation counts itself
// among the archive's readers while it holds a file open — an extract does
// so around every file it writes — and a readers count sampled before the
// cancel cannot tell that handle from a preview stream. Once the cancelled
// operations have ended, a reader still standing is a genuine preview: §13
// keeps `archive.busy` for it, since a stream someone is watching is not
// this call's to end. The archive stays open and busyForRecordLocked then
// refuses.
func (c *Core) closeForRecord(aid [16]byte) {
	c.mu.Lock()
	if c.archives[aid] == nil {
		c.mu.Unlock()
		return
	}
	running := c.cancelOpsLocked(aid)
	c.mu.Unlock()
	c.awaitOps(running, 3*time.Second)
	c.mu.Lock()
	oa := c.archives[aid]
	if oa == nil || oa.readers > 0 {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.CloseArchive(hexID(aid))
}

// closeQuietForRecord is the *Delete archive…* half of the same pair. §13's
// Delete paragraph is unamended: "the open archive is closed first, refused
// with `archive.busy` while an operation or a preview reader is live" — so a
// delete never cancels anything. Only a quiet archive is closed; against a
// live operation or reader the handle stays and busyForRecordLocked answers
// `archive.busy`.
func (c *Core) closeQuietForRecord(aid [16]byte) {
	c.mu.Lock()
	oa := c.archives[aid]
	if oa == nil || oa.readers > 0 || c.hasRunningOpLocked(aid) {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.CloseArchive(hexID(aid))
}

// statLocked builds the status strip. Caller holds the state mutex.
func (c *Core) statLocked(oa *openArchive) ArchiveStat {
	st := ArchiveStat{ID: hexID(oa.id), Name: oa.name, Seq: oa.seq, KeyVersion: oa.keyVersion, State: oa.state, LastSavedAt: oa.lastSavedAt, ReceiptOwed: oa.receiptOwed, CopyMismatch: oa.copyMismatch}
	if oa.state != "needs_reopen" && oa.state != "compacting" {
		st.Size, st.Files, st.Records, st.FreeSpace = oa.size, oa.files, oa.records, oa.free
		st.Reclaim, st.CompactNeeds = oa.figLocked(), oa.compactNeeds()
	}
	return st
}

// figLocked is a copy of the handle's last figures, nil before the first
// plan has landed. A copy, since the view leaves the state mutex. Caller
// holds the state mutex.
func (oa *openArchive) figLocked() *ReclaimView {
	if oa.fig == nil {
		return nil
	}
	f := *oa.fig
	return &f
}

// compactNeeds is what a whole-file Compact needs free beside the archive:
// the fresh copy holds everything the file holds but its holes, so about
// the size less the unused space (FORMAT.md R33; the free map and the header
// the figure leaves out are a few kilobytes). Caller holds the state mutex.
func (oa *openArchive) compactNeeds() uint64 {
	if oa.free >= oa.size {
		return 0
	}
	return oa.size - oa.free
}

// Stat is the open archive's status strip.
func (c *Core) Stat(id string) (ArchiveStat, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return ArchiveStat{}, e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.statLocked(oa), nil
}

// An open archive has no clock (APP.md §2.3, DESIGN.md §10, ruled
// 2026-09-10): it stays open while its page is shown — vault locked or not,
// window on screen or hidden to the tray — and is closed the moment the page
// is left (LeaveArchive), the last reader of a left page ends
// (releaseReader), or the operation that opened it for itself finishes
// (ops.go finishOp). A timer that closed it under the user's eyes was
// cutting work off for nothing, and the session's own timeout still guards
// the keystore.

// An operation is a transaction (APP.md §2.3, DECISIONS 2026-09-09): Begin
// at its start, Commit at its end, then the receipt, one Session.UpdateRegistry
// and archive.changed; Abort of the open transaction on failure and on
// Cancel (what an add's checkpoints committed stays). An add also commits at
// its checkpoints (ruled 2026-11-03, ops.go addTree): each is a commit like
// any other, followed at once by a fresh Begin on the same operation.

// opTx is one operation's transaction together with the guard APP.md §2.3
// needs behind it. Every caller defers end() the moment beginOp returns, and
// end() aborts unless the operation committed or aborted of its own accord —
// so an exit nobody wrote code for leaves nothing open. A panic the operation
// runner recovers (ops.go startOp) is the one that was found: the transaction
// stayed open and every later operation on that archive answered
// archive.dirty (ErrTxOpen) until the handle was closed (the outside audit of
// 2026-09-09).
type opTx struct {
	c  *Core
	oa *openArchive
	tx *archive.Tx
	// op is the long operation this transaction belongs to, when it belongs
	// to one: an add, a replace. A rename, a move, a delete and a folder are
	// their own call and have none. It is the operation the reclaim after
	// the final commit is allowed to see running, since by then it is over;
	// a checkpoint's commit is not that commit (checkpoint, below).
	op *op
	// over: committed or aborted, so end() has nothing left to do. A
	// checkpoint lowers it again with the transaction it begins, so the one
	// deferred end() guards whichever transaction is open.
	over bool
	// stood, when set, runs the moment a commit has stood — before the
	// receipt, the events and anything else after it that can panic — so
	// that what the commit published is on record even if the operation
	// dies on the way out of it (an add's checkpoints, ops.go addTree; the
	// outside audit of 2026-11-03, finding 1). Nil for the rest.
	stood func()
}

// beginOp opens the transaction one operation runs in; o is the operation it
// belongs to, or nil for a call that is not one. Caller holds opMu and defers
// end() before anything else can fail.
func (c *Core) beginOp(oa *openArchive, o *op) (*opTx, *Error) {
	tx, err := oa.a.Begin()
	if err != nil {
		return nil, c.fail("begin", err)
	}
	return &opTx{c: c, oa: oa, tx: tx, op: o}, nil
}

// end is the deferred guard: any exit that is not a commit is an abort.
func (t *opTx) end() {
	if !t.over {
		t.abort()
	}
}

// commit publishes it. The commit — index seal, free map, two syncs — runs
// under the archive's own mutex only, so the state mutex stays short and a
// lock trigger is never held up by I/O; the receipt is written under the
// state mutex right after, and a lock that lands between the two leaves it
// owed. Caller holds opMu. A commit that fails has aborted the transaction
// itself (the archive's contract) or left the handle for a reopen, so the
// guard leaves it alone from here.
//
// The flag is set after the call, never before it: a panic raised inside
// Commit must still find over == false, so that end() aborts and no
// transaction is left open behind it (the outside audit of 2026-09-09,
// finding 4). Abort after a Commit is a no-op either way — the archive's
// contract (archive/tx.go Abort) — so the ordinary paths are unchanged.
func (t *opTx) commit(ctx context.Context) *Error {
	if e := t.publish(ctx); e != nil {
		return e
	}
	// The tail of the file came back with the commit itself (FORMAT.md R31
	// as amended); a hole with live data above it is a move's (R40), and
	// this is where the core decides that a run is worth it (APP.md §2.3).
	t.c.reclaimIfWorth(t.oa, t.op)
	return nil
}

// checkpoint is an add's commit on the way (ruled 2026-11-03, APP.md §2.3):
// the transaction is published as any commit is — the index sealed, the
// superblock flipped, the snapshot taken again, the receipt recorded or
// owed, the sequence advanced, archive.changed — and a fresh transaction is
// begun at once on the same operation, under the same opMu, for the rest of
// the plan. It never plans a reclaim: the operation is still running and
// still holds the handle's turn, so a run started here would be registered
// beside it and wait behind it; the final commit plans one as every commit
// does, and an add that ends without one is covered by finishOp's trigger.
// The bytes the commit freed are R31's quarantine and the new transaction
// cannot take them: Begin clones the archive's pool, which holds the
// losing copy's extents back for one commit (archive/archive.go
// rebuildPool). A Begin that fails after the commit leaves the operation
// with nothing open and the checkpoint's commit published, which stood has
// already put on record. Caller holds opMu.
func (t *opTx) checkpoint(ctx context.Context) *Error {
	if e := t.publish(ctx); e != nil {
		return e
	}
	tx, err := t.oa.a.Begin()
	if err != nil {
		return t.c.fail("begin", err)
	}
	t.tx, t.over = tx, false
	return nil
}

// publish is the commit's body, shared by the final commit and the add's
// checkpoints: everything a commit does but the reclaim.
func (t *opTx) publish(ctx context.Context) *Error {
	c, oa := t.c, t.oa
	rec, err := t.tx.Commit(ctx)
	t.over = true
	if err == nil && t.stood != nil {
		t.stood()
	}
	// The view is taken before the state mutex (committedView). An outcome
	// that is unknown installs none, as before.
	var v committedView
	if !errors.Is(err, archive.ErrIndeterminate) {
		v = c.takeView(oa, "publish")
	}
	c.mu.Lock()
	if err != nil {
		if errors.Is(err, archive.ErrIndeterminate) {
			// The outcome is unknown: the handle is finished and the page
			// must reopen the file to learn what landed.
			oa.state = "needs_reopen"
			c.mu.Unlock()
			c.emitArchivesChanged()
			c.emitState()
			return c.fail("commit", err)
		}
		// Any other failure aborted the transaction (the archive's
		// contract): nothing was published and the snapshot still stands.
		oa.setView(v)
		c.mu.Unlock()
		return c.fail("commit", err)
	}
	oa.setView(v)
	oa.lastSavedAt = rec.WrittenAt
	oa.seq++
	seq := oa.seq
	c.recordReceiptLocked(oa, rec, nil)
	c.mu.Unlock()
	c.emit(EventArchiveChanged, ArchiveChanged{ID: hexID(oa.id), Seq: seq})
	c.emitArchivesChanged()
	c.emitState()
	return nil
}

// abort discards the transaction: nothing is published, and the bytes it
// wrote lie in extents the committed free map still holds free — the
// superblock the readers use never named them, so nothing is lost and
// nothing leaks (APP.md §2.3). The tail it appended is truncated away, which
// is why the snapshot's figures are taken again. Caller holds opMu.
func (t *opTx) abort() {
	t.over = true
	t.tx.Abort()
	v := t.c.takeView(t.oa, "abort") // before the state mutex (committedView)
	t.c.mu.Lock()
	t.oa.setView(v)
	t.c.mu.Unlock()
}

// currentFile is the live file of the committed snapshot. Only a file has
// content, so a directory's id answers false, as an unknown one does.
func (oa *openArchive) currentFile(fid [16]byte) (archive.FileInfo, bool) {
	i, ok := oa.byID[fid]
	if !ok {
		return archive.FileInfo{}, false
	}
	return oa.snap[i], true
}

// Page lists the children of one directory, files and folders in one list,
// with the breadcrumb from the root down to it (APP.md §3). dirID is a
// record id — the all-zero id is the root — never a path, and one that no
// longer names a live directory answers file.not_found rather than an empty
// listing under a breadcrumb that still names the place: the page walks the
// Crumbs it last held upwards until one answers.
//
// sortBy is one or two signed keys, comma-separated (APP.md §3, ruled
// 2026-09-10): the column — `name`, `size`, `type` or `modified`, a leading
// `-` for descending — then optionally `name` or `-name`, the direction the
// name breaks ties in; the empty string is `name`. Directories come before
// files under every key and both directions, then the key, then the name.
// The order is the core's so that every page of a long directory comes in
// one order (sort.go); a string the grammar does not read is params. limit
// is clamped to 1 000 rows; one of zero or less is 200.
func (c *Core) Page(id, dirID, sortBy string, offset, limit int) (Page, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return Page{}, e
	}
	did, ok := parseID(dirID)
	if !ok {
		return Page{}, coded(CodeParams)
	}
	order, ok := parseSortOrder(sortBy)
	if !ok {
		return Page{}, coded(CodeParams)
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m := oa.merge()
	if !m.dirUsable(did) {
		return Page{}, coded(CodeFileNotFound)
	}
	kids := c.names.sortedKids(m.kids[did], order)
	total := len(kids)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	// Only the window is rendered: a row's joined path and a folder's size
	// beneath are walks of the tree, and a page asks for at most a thousand
	// of them, however long the directory.
	rows := make([]FileRow, 0, end-offset)
	for _, r := range kids[offset:end] {
		rows = append(rows, fileRow(m, r))
	}
	return Page{Seq: oa.seq, Rows: rows, Total: total, Crumbs: m.crumbs(did, oa.name)}, nil
}

// Children answers every live child of dirID — its id and its kind — in the
// order sortBy names — the same grammar as Page's, so the page asks for the
// folder's ids in the order its rows come — and nothing else: what the
// header's tick and Ctrl+A select is the folder, loaded or not, and a long
// folder pages in as the list scrolls; the kind is what a Delete's question
// counts, files and folders apart, when the selection reaches past the rows
// loaded (APP.md §3). It is cheap for that reason: ids and kinds only, no
// path joined, no size summed. An id that no longer names a live directory
// is file.not_found, as for Page; an unreadable sortBy is params.
func (c *Core) Children(id, dirID, sortBy string) ([]ChildRef, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return nil, e
	}
	did, ok := parseID(dirID)
	if !ok {
		return nil, coded(CodeParams)
	}
	order, ok := parseSortOrder(sortBy)
	if !ok {
		return nil, coded(CodeParams)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m := oa.merge()
	if !m.dirUsable(did) {
		return nil, coded(CodeFileNotFound)
	}
	kids := c.names.sortedKids(m.kids[did], order)
	out := make([]ChildRef, len(kids))
	for i, r := range kids {
		out[i] = ChildRef{ID: hexID(r.id), IsDir: r.isDir}
	}
	return out, nil
}

// fileRow renders one record. A directory's Size is the sum beneath it and
// its ModifiedAt the record's own; it has no storage of its own.
func fileRow(m *merged, r *mergedRec) FileRow {
	row := FileRow{
		ID: hexID(r.id), ParentID: hexID(r.parentID), IsDir: r.isDir,
		Name: r.name, Path: m.path(r.id), ModifiedAt: r.modifiedAt,
	}
	if r.isDir {
		row.Size = m.sizeBeneath(r.id)
		return row
	}
	row.Size = r.size
	switch r.storage {
	case format.StorageZstd:
		row.Storage = "zstd"
	case format.StorageZstdDict:
		row.Storage = "zstd+dict"
	default:
		row.Storage = "raw"
	}
	if r.storage != format.StorageRaw && r.size > 0 && r.storedSize < r.size {
		row.SavedPercent = int((r.size - r.storedSize) * 100 / r.size)
	}
	return row
}

// CheckNames reports which of the offered names collide with a live child of
// parentID, so the UI can ask once before an add (APP.md §3). A name given
// with a trailing "/" is offered as a directory — R20 keeps a "/" out of
// every real name, so the mark is unambiguous — and the collision carries
// the kind on both sides, so the dialog can say "Photos is a file here" and
// grey Replace whenever the two differ. An offered name format.ValidateName
// refuses is not a collision and is not reported here: a Collision names the
// record in the way and there is none, and the add says so where APP.md §3
// puts it — one FileOutcome of `failed` with `file.name`, named in the
// results and never silently skipped.
func (c *Core) CheckNames(id, parentID string, names []string) ([]Collision, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return nil, e
	}
	pid, ok := parseID(parentID)
	if !ok {
		return nil, coded(CodeParams)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m := oa.merge()
	if !m.dirUsable(pid) {
		return nil, coded(CodeFileNotFound)
	}
	out := []Collision{}
	for _, n := range names {
		offered := strings.TrimSuffix(n, "/")
		isDir := offered != n
		if format.ValidateName(offered) != nil {
			continue // a name the walk will refuse, not a collision
		}
		x := m.sibling(pid, offered, [16]byte{})
		if x == nil {
			continue
		}
		out = append(out, Collision{
			Name: n, IsDir: isDir, Existing: hexID(x.id), ExistingIsDir: x.isDir,
		})
	}
	return out, nil
}

// CreateFolder commits a directory record under parentID at once (APP.md
// §3): a folder is a record, so an empty one is a real thing and never a
// fiction of the page (FORMAT.md R39, DESIGN.md trap 31), and its
// modified_at is the time it was made — nothing writes it again (R32). The
// name is validated and matched like any other's.
func (c *Core) CreateFolder(id, parentID, name string) (string, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return "", e
	}
	pid, ok := parseID(parentID)
	if !ok {
		return "", coded(CodeParams)
	}
	// The page may have been left while this call held the handle: the
	// archive is closed on the way out then, since nothing waits for a clock
	// any more (APP.md §2.3).
	defer c.settleArchive(oa)
	oa.opMu.Lock()
	defer oa.opMu.Unlock()
	c.mu.Lock()
	m := oa.merge()
	if !m.dirUsable(pid) {
		c.mu.Unlock()
		return "", coded(CodeFileNotFound)
	}
	if format.ValidateName(name) != nil {
		c.mu.Unlock()
		return "", coded(CodeFileName)
	}
	if m.sibling(pid, name, [16]byte{}) != nil {
		c.mu.Unlock()
		return "", coded(CodeFileExists)
	}
	if e := m.boundsNew(pid, true, name); e != nil {
		c.mu.Unlock()
		return "", e
	}
	at := c.now().Unix()
	c.mu.Unlock()
	t, e := c.beginOp(oa, nil)
	if e != nil {
		return "", e
	}
	defer t.end()
	info, err := t.tx.AddDir(pid, name, at)
	if err != nil {
		return "", c.fail("create folder", err)
	}
	if e := t.commit(context.Background()); e != nil {
		return "", e
	}
	return hexID(info.ID), nil
}

// DeleteRecords deletes each record in one transaction (APP.md §3). A
// directory takes its subtree as the index has it, tombstoned in the same
// commit (FORMAT.md R39, R32): one commit however large the subtree. The
// page asks first — naming files and folders apart, saying a folder takes
// everything beneath it and that this cannot be undone — and the core does
// not ask again: deletion is cryptographic erasure and there is no undo.
func (c *Core) DeleteRecords(id string, recordIDs []string) *Error {
	oa, e := c.findArchive(id)
	if e != nil {
		return e
	}
	ids := make([][16]byte, 0, len(recordIDs))
	for _, str := range recordIDs {
		rid, ok := parseID(str)
		if !ok || rid == format.RootID {
			return coded(CodeParams)
		}
		ids = append(ids, rid)
	}
	// The page may have been left while this call held the handle: the
	// archive is closed on the way out then, since nothing waits for a clock
	// any more (APP.md §2.3).
	defer c.settleArchive(oa)
	oa.opMu.Lock()
	defer oa.opMu.Unlock()
	c.mu.Lock()
	targets, e := oa.merge().batch(ids)
	c.mu.Unlock()
	if e != nil {
		return e
	}
	if len(targets) == 0 {
		return nil
	}
	t, e := c.beginOp(oa, nil)
	if e != nil {
		return e
	}
	defer t.end()
	for _, r := range targets {
		if err := t.tx.Delete(r.id); err != nil {
			return c.fail("delete", err)
		}
	}
	return t.commit(context.Background())
}

// RenameRecord renames one record, file or directory (APP.md §3): a "/" is
// refused, a name that folds onto a live sibling of the record's own parent
// is file.exists — a change of case alone is not one, since a record is not
// its own sibling — and a folder whose new name would push a record beneath
// it past R39's path bound is file.tree_bounds. It writes name, and never
// modified_at. Pre-flighted before anything is written, then committed.
func (c *Core) RenameRecord(id, recordID, newName string) *Error {
	oa, e := c.findArchive(id)
	if e != nil {
		return e
	}
	rid, ok := parseID(recordID)
	if !ok || rid == format.RootID {
		return coded(CodeParams)
	}
	// The page may have been left while this call held the handle: the
	// archive is closed on the way out then, since nothing waits for a clock
	// any more (APP.md §2.3).
	defer c.settleArchive(oa)
	oa.opMu.Lock()
	defer oa.opMu.Unlock()
	c.mu.Lock()
	m := oa.merge()
	r := m.live(rid)
	switch {
	case r == nil:
		c.mu.Unlock()
		return coded(CodeFileNotFound)
	case format.ValidateName(newName) != nil:
		c.mu.Unlock()
		return coded(CodeFileName)
	case newName == r.name:
		c.mu.Unlock()
		return nil // already that name: nothing is written
	case m.sibling(r.parentID, newName, r.id) != nil:
		c.mu.Unlock()
		return coded(CodeFileExists)
	}
	if e := m.bounds(r.id, r.isDir, r.parentID, newName); e != nil {
		c.mu.Unlock()
		return e
	}
	c.mu.Unlock()
	t, e := c.beginOp(oa, nil)
	if e != nil {
		return e
	}
	defer t.end()
	if err := t.tx.Rename(rid, newName); err != nil {
		return c.fail("rename", err)
	}
	return t.commit(context.Background())
}

// MoveRecords re-parents each record, one record written whatever subtree
// hangs beneath it (APP.md §3). The batch is pre-flighted against R39 before
// anything is written and is refused whole and in place, so the user retries
// with a name rather than finding half a selection moved: a destination that
// is not the root or a live directory is file.not_found, as is a record that
// is not live; a directory moved into itself or into a descendant is
// file.move_into_self; a name a live child of the destination already holds
// under case folding, or that two records of the batch would both take, is
// file.exists; and a subtree that would then stand too deep or join to too
// long a path is file.tree_bounds. A record whose own ancestor is in the
// batch travels with it, and one already under parentID is a no-op. It
// writes parent_id, and never modified_at. The whole batch is one
// transaction, so a refusal from the archive leaves nothing behind either.
func (c *Core) MoveRecords(id string, recordIDs []string, parentID string) *Error {
	oa, e := c.findArchive(id)
	if e != nil {
		return e
	}
	pid, ok := parseID(parentID)
	if !ok {
		return coded(CodeParams)
	}
	if len(recordIDs) == 0 {
		return coded(CodeParams)
	}
	ids := make([][16]byte, 0, len(recordIDs))
	for _, str := range recordIDs {
		rid, ok := parseID(str)
		if !ok || rid == format.RootID {
			return coded(CodeParams)
		}
		ids = append(ids, rid)
	}
	// The page may have been left while this call held the handle: the
	// archive is closed on the way out then, since nothing waits for a clock
	// any more (APP.md §2.3).
	defer c.settleArchive(oa)
	oa.opMu.Lock()
	defer oa.opMu.Unlock()
	c.mu.Lock()
	m := oa.merge()
	if !m.dirUsable(pid) {
		c.mu.Unlock()
		return coded(CodeFileNotFound)
	}
	batch, e := m.batch(ids)
	if e != nil {
		c.mu.Unlock()
		return e
	}
	var moving [][16]byte
	var names []string
	for _, r := range batch {
		if r.parentID == pid {
			continue // already there
		}
		if r.isDir && m.isBelow(pid, r.id) {
			c.mu.Unlock()
			return coded(CodeMoveIntoSelf)
		}
		if m.sibling(pid, r.name, r.id) != nil {
			c.mu.Unlock()
			return coded(CodeFileExists)
		}
		for _, o := range names {
			if strings.EqualFold(o, r.name) {
				c.mu.Unlock()
				return coded(CodeFileExists) // two of the batch, one name
			}
		}
		if e := m.bounds(r.id, r.isDir, pid, r.name); e != nil {
			c.mu.Unlock()
			return e
		}
		moving = append(moving, r.id)
		names = append(names, r.name)
	}
	c.mu.Unlock()
	if len(moving) == 0 {
		return nil // every record was already there
	}
	t, e := c.beginOp(oa, nil)
	if e != nil {
		return e
	}
	defer t.end()
	for _, rid := range moving {
		if err := t.tx.Move(rid, pid); err != nil {
			// The pre-flight proved the batch legal, so a refusal here is
			// the archive disagreeing with the view the user was shown: the
			// transaction is dropped whole and nothing is published.
			return c.fail("move", err)
		}
	}
	return t.commit(context.Background())
}

// PreviewURL is the loopback URL of a file. It acts on a record, so the root
// is params and never previewed (APP.md §3).
func (c *Core) PreviewURL(id, fileID string) (string, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return "", e
	}
	fid, ok := parseID(fileID)
	if !ok || fid == format.RootID {
		return "", coded(CodeParams)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if oa.quiesced {
		return "", coded(CodeArchiveCompacting)
	}
	// A file of the committed snapshot: a directory's id has no content to
	// serve (APP.md §3).
	if _, ok := oa.currentFile(fid); !ok {
		return "", coded(CodeFileNotFound)
	}
	return c.preview.url(oa.token, fid), nil
}

// PreviewText reads up to maxBytes of a file's plaintext. The root is params
// here too, for the same reason (APP.md §3).
func (c *Core) PreviewText(id, fileID string, maxBytes int) (string, bool, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return "", false, e
	}
	fid, ok := parseID(fileID)
	if !ok || fid == format.RootID {
		return "", false, coded(CodeParams)
	}
	if maxBytes <= 0 || maxBytes > 1<<20 {
		maxBytes = 256 << 10
	}
	c.mu.Lock()
	if oa.quiesced {
		c.mu.Unlock()
		return "", false, coded(CodeArchiveCompacting)
	}
	if _, ok := oa.currentFile(fid); !ok {
		c.mu.Unlock()
		return "", false, coded(CodeFileNotFound)
	}
	oa.readers++
	c.mu.Unlock()
	r, err := oa.a.OpenReader(fid)
	if err != nil {
		c.releaseReader(oa)
		return "", false, c.fail("preview text", err)
	}
	// The reader and the count are let go below, before the answer is
	// decided, and nothing is deferred that can wait after it; this is only
	// for a read that panics, and does nothing once they are let go.
	held := true
	defer func() {
		if held {
			r.Close()
			c.releaseReader(oa)
		}
	}()
	buf := make([]byte, maxBytes+1)
	n, err := readFull(r, buf)
	// Everything that can wait comes before the decision: the reader's
	// Close takes the archive's own mutex, and waits there behind another
	// reader's opening or a close; the count's release takes the state
	// mutex. Whatever lets the handle go during either wait must be seen by
	// the decision, so nothing waits between it and the answer (the outside
	// audit of this change, both passes).
	r.Close()
	c.releaseReader(oa)
	held = false
	if err != nil {
		return "", false, c.fail("preview text", err)
	}
	// The handle may have been let go while this read was in flight, or
	// while its reader closed: another vault published, the exit, a Close,
	// the page left. A call in flight finishes its own work
	// (Archive.StopReads), and one read can fill the whole buffer, so the
	// cut may never be met here. What was read is then the text of an
	// archive that is no longer open: decided again, as the first hold
	// decided it, it is not handed on (an archive's close off the mutex,
	// ruled 2026-12-10).
	c.mu.Lock()
	still := c.archives[oa.id] == oa && oa.mounted
	c.mu.Unlock()
	if !still {
		clear(buf)
		return "", false, coded(CodeArchiveNotOpen)
	}
	truncated := n > maxBytes
	if truncated {
		n = maxBytes
	}
	return string(buf[:n]), truncated, nil
}

func readFull(r interface{ Read([]byte) (int, error) }, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		n += m
		if err != nil {
			if errors.Is(err, errEOF) || err.Error() == "EOF" {
				return n, nil
			}
			return n, err
		}
	}
	return n, nil
}

var errEOF = errors.New("EOF")
