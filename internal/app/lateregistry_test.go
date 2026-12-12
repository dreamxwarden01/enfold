package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The tests of the vault's identity at registry writes, ruled 2026-12-11
// (docs/research/vault-identity.md, section 5): every act that ends with a
// registry write takes a mark of the vault it began under, its vault ID at
// its path, and the hold that writes compares that mark with the vault then
// selected. A is the vault an act began under, B another vault (B+r one that
// holds a record of the same archive, by a merge), and a copy at Q A's own
// file's bytes at another path. Each interleaving is forced through a seam the
// package has, or one this change adds (seams.compacted, seams.locating), so
// none runs in parallel.

// otherPassword is the password slot of the vault newForeign makes.
const otherPassword = "the other vault"

// lockSettled locks the vault when it is unlocked and waits for the lock's
// handle to be closed, so that a test may read or replace the file.
func (h *harness) lockSettled() {
	h.t.Helper()
	if h.status().State != StateUnlocked {
		return
	}
	h.rec.reset()
	h.c.LockNow(ReasonManual)
	h.settleLock()
}

// unlockAs runs the password ceremony to Unlocked with password, the vault
// at the selected path being whichever file is there now.
func (h *harness) unlockAs(password string) {
	h.t.Helper()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodPassword); e != nil {
		h.t.Fatalf("begin: %v", e)
	}
	st := h.rec.waitCeremony(h.t, StepPassword, true)
	if e := h.c.SubmitSecret("password", st.PromptID, password); e != nil {
		h.t.Fatalf("submit: %v", e)
	}
	h.rec.waitCeremony(h.t, StepDone, false)
	h.rec.waitState(h.t, StateUnlocked)
}

// swapIn puts body at the vault's own path while Locked and unlocks it with
// password: another vault published at the unchanged path, as
// TestAnUnlockOfAnotherVaultAtThePathResets does, or A's own bytes back.
func (h *harness) swapIn(body []byte, password string) {
	h.t.Helper()
	h.lockSettled()
	if err := os.WriteFile(h.vault, body, 0o600); err != nil {
		h.t.Fatal(err)
	}
	h.unlockAs(password)
}

// vaultBytes are the vault file's bytes, read while Locked and settled; the
// vault is unlocked again after when it was unlocked before.
func (h *harness) vaultBytes() []byte {
	h.t.Helper()
	was := h.status().State
	h.lockSettled()
	b := fileBytes(h.t, h.vault)
	if was == StateUnlocked {
		h.unlockWithPassword()
	}
	return b
}

// takeCopy writes the vault file's bytes at another path of their own: a
// copy at Q, the same vault ID as A.
func (h *harness) takeCopy() string {
	h.t.Helper()
	q := filepath.Join(h.t.TempDir(), "copy.eks")
	if err := os.WriteFile(q, h.vaultBytes(), 0o600); err != nil {
		h.t.Fatal(err)
	}
	return q
}

// selectCopy locks the vault, selects the copy at q and unlocks it with A's
// password: the same vault ID at another path.
func (h *harness) selectCopy(q string) {
	h.t.Helper()
	h.lockSettled()
	if e := h.c.OpenVaultFile(q, ""); e != nil {
		h.t.Fatalf("the selection of the copy: %v", e)
	}
	h.unlockWithPassword()
}

// selectA locks whatever is selected, selects A's own path and unlocks it.
func (h *harness) selectA() {
	h.t.Helper()
	h.lockSettled()
	if e := h.c.OpenVaultFile(h.vault, ""); e != nil {
		h.t.Fatalf("the selection of A: %v", e)
	}
	h.unlockWithPassword()
}

// recordOf is the selected, unlocked vault's record of aid, copied.
func (h *harness) recordOf(aid [16]byte) (format.ArchiveRecord, bool) {
	h.t.Helper()
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	sess, e := h.c.sessionLocked()
	if e != nil {
		h.t.Fatalf("the vault is not unlocked: %v", e)
	}
	a := findRecord(sess.Registry(), aid)
	if a == nil {
		return format.ArchiveRecord{}, false
	}
	r := *a
	r.Versions = slices.Clone(a.Versions)
	return r, true
}

// records is how many records the selected, unlocked vault holds.
func (h *harness) records() int {
	h.t.Helper()
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	sess, e := h.c.sessionLocked()
	if e != nil {
		h.t.Fatalf("the vault is not unlocked: %v", e)
	}
	return len(sess.Registry().Archives)
}

// modifiedAt is the selected vault file's modified_at as the core caches it
// after every commit: a write that landed, even one that changed nothing,
// moves it (FORMAT.md R35).
func (h *harness) modifiedAt() int64 {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	return h.c.vault.modifiedAt
}

// owedFor reports whether a receipt is owed to aid.
func (h *harness) owedFor(aid [16]byte) bool {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	_, ok := h.c.owed[aid]
	return ok
}

// pending is the handle's receipt flag.
func (h *harness) pending(oa *openArchive) bool {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	return oa.receiptOwed
}

// openCount is how many archives are open and how many opens are reserved.
func (h *harness) openCount() (open, reserved int) {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	return len(h.c.archives), len(h.c.opening)
}

// otherWithRecord is the bytes of another vault, its password otherPassword,
// that holds a record of the archive aid as a merge would have left it: the
// archive's real CurrentKID and last_path. The key under that kid is one the
// fixture makes itself (merge_test.go's version), not the archive's: that
// vault's record matches the archive by ID and kid and cannot open its file,
// which is why a reopen under it fails with archive.key and the tests here
// assert the exact code and the record, never only that nothing is open.
func (h *harness) otherWithRecord(aid [16]byte) []byte {
	h.t.Helper()
	a, ok := h.recordOf(aid)
	if !ok {
		h.t.Fatal("no record of the archive in the vault")
	}
	f := newForeign(h.t, filepath.Join(h.t.TempDir(), "other.eks"), true)
	f.add(format.ArchiveRecord{
		ArchiveID: aid, Name: a.Name, LastPath: a.LastPath, Policy: a.Policy, CreatedAt: a.CreatedAt,
		CurrentKID: a.CurrentKID, LastStoredSize: a.LastStoredSize, LastWrittenAt: a.LastWrittenAt,
		LastSeq: a.LastSeq, Revision: 1,
		Versions: []format.VersionRecord{f.version(aid, a.CurrentKID, a.CreatedAt)},
	})
	f.commit()
	return fileBytes(h.t, f.path)
}

// otherWithout is the bytes of another vault that holds no record at all.
func (h *harness) otherWithout() []byte {
	h.t.Helper()
	p := filepath.Join(h.t.TempDir(), "b.eks")
	makeVault(h.t, p, otherPassword)
	return fileBytes(h.t, p)
}

// parkedAdd starts an add of one file and parks its commit's end at its
// view: the archive's file committed, the receipt still to come, the
// handle's turn held. It returns the handle, the operation and resume.
func (h *harness) parkedAdd(t *testing.T, id string) (*openArchive, string, func()) {
	t.Helper()
	parked, resume := h.parkAtView(t, "publish")
	opID, e := h.c.AddFiles(id, rootID, []string{h.src(t, "late.txt", "a late receipt")}, PolicySkip)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case oa := <-parked:
		return oa, opID, resume
	case <-time.After(10 * time.Second):
		t.Fatal("the add never came to its view")
	}
	return nil, "", nil
}

// finish lets a parked operation go and waits for its end.
func (h *harness) finish(t *testing.T, opID string, resume func()) OpView {
	t.Helper()
	resume()
	return h.rec.waitOp(t, opID)
}

// sameRecordFields fails the test if the receipt's fields of a record moved.
func sameRecordFields(t *testing.T, what string, before, after format.ArchiveRecord) {
	t.Helper()
	if after.LastSeq != before.LastSeq || after.Revision != before.Revision || after.LastWriter != before.LastWriter ||
		after.LastStoredSize != before.LastStoredSize || after.LastWrittenAt != before.LastWrittenAt ||
		after.LastCiphertextHash != before.LastCiphertextHash || after.HashAtSeq != before.HashAtSeq {
		t.Fatalf("%s: the record moved: seq %d->%d, revision %d->%d, hash at %d->%d", what,
			before.LastSeq, after.LastSeq, before.Revision, after.Revision, before.HashAtSeq, after.HashAtSeq)
	}
}

// 1. A receipt that comes due after another vault holding a record of the
// same archive was published at the path is written into no record of it:
// the handle shows it pending and nothing is owed.
func TestAReceiptIsNotWrittenIntoAnotherVaultsRecord(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	oa, opID, resume := h.parkedAdd(t, id)
	h.swapIn(b, otherPassword)
	before, ok := h.recordOf(aid)
	if !ok {
		t.Fatal("B holds no record of the archive")
	}
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	after, _ := h.recordOf(aid)
	sameRecordFields(t, "B's record", before, after)
	if !h.pending(oa) {
		t.Fatal("the handle does not show its receipt pending")
	}
	h.c.mu.Lock()
	owed := len(h.c.owed)
	h.c.mu.Unlock()
	if owed != 0 {
		t.Fatalf("%d receipt(s) owed to the vault selected", owed)
	}
}

// 2. Under another vault without the record the receipt is not "paid" by an
// empty commit into that vault's file: its modified_at stands and the handle
// shows the receipt pending.
func TestAReceiptIsNotPaidIntoAVaultWithoutTheRecord(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	b := h.otherWithout()
	oa, opID, resume := h.parkedAdd(t, id)
	h.swapIn(b, otherPassword)
	mod := h.modifiedAt()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	if got := h.modifiedAt(); got != mod {
		t.Fatalf("B's modified_at moved from %d to %d", mod, got)
	}
	if !h.pending(oa) {
		t.Fatal("the handle does not show its receipt pending")
	}
}

// 3. A receipt that comes due while another vault (B+r) is locked is not
// owed to it: B's next unlock pays nothing into its record of the archive.
func TestAReceiptDueUnderAnotherVaultsLockIsNeverPaidIntoIt(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	oa, opID, resume := h.parkedAdd(t, id)
	h.swapIn(b, otherPassword)
	before, _ := h.recordOf(aid)
	h.lockSettled()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	if !h.pending(oa) {
		t.Fatal("the handle does not show its receipt pending")
	}
	h.unlockAs(otherPassword)
	after, _ := h.recordOf(aid)
	sameRecordFields(t, "B's record after its unlock", before, after)
	if h.owedFor(aid) {
		t.Fatal("a receipt of A's archive is owed under B")
	}
}

// 4. The control: a lock and an unlock of the same vault while the commit's
// end is parked. The receipt lands in A's record at the file's sequence.
func TestAReceiptAcrossALockAndAnUnlockLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	oa, opID, resume := h.parkedAdd(t, id)
	h.lockSettled()
	h.unlockWithPassword()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	rec, _ := h.recordOf(aid)
	if seq := oa.a.Seq(); rec.LastSeq != seq || h.pending(oa) {
		t.Fatalf("A's record at seq %d, the file at %d, pending %v", rec.LastSeq, seq, h.pending(oa))
	}
}

// 5. The control: A, then another vault, then A again at its path while the
// commit's end is parked. The handle is A's again and the receipt lands.
func TestAHandleIsItsVaultsAgainWhenItComesBack(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	a := h.vaultBytes()
	b := h.otherWithout()
	oa, opID, resume := h.parkedAdd(t, id)
	h.swapIn(b, otherPassword)
	h.swapIn(a, testPassword)
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	rec, _ := h.recordOf(aid)
	if seq := oa.a.Seq(); rec.LastSeq != seq || h.pending(oa) {
		t.Fatalf("A's record at seq %d, the file at %d, pending %v", rec.LastSeq, seq, h.pending(oa))
	}
}

// 6. A receipt owed under a lock is paid only into the vault at the place it
// was owed to: a copy of A's file at another path, unlocked, takes nothing
// and the entry stays owed; A at its own path, unlocked, takes it.
func TestAnOwedReceiptWaitsForItsOwnVaultFile(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	q := h.takeCopy()
	oa, opID, resume := h.parkedAdd(t, id)
	h.lockSettled()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	seq := oa.a.Seq()
	if !h.owedFor(aid) {
		t.Fatal("the receipt is not owed under the lock")
	}
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	if e := h.c.OpenVaultFile(q, ""); e != nil {
		t.Fatalf("the selection of the copy: %v", e)
	}
	h.unlockWithPassword()
	rec, _ := h.recordOf(aid)
	if rec.LastSeq == seq {
		t.Fatalf("the copy at another path took the receipt (seq %d)", seq)
	}
	if !h.owedFor(aid) {
		t.Fatal("the entry owed to A was consumed by the copy")
	}
	list, e := h.c.ListArchives(true)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range list {
		if s.ID == id && s.ReceiptOwed {
			t.Fatal("the copy lists as owed to itself a receipt owed to A at its own place")
		}
	}
	h.selectA()
	rec, _ = h.recordOf(aid)
	if rec.LastSeq != seq || h.owedFor(aid) {
		t.Fatalf("A's record at seq %d (want %d), still owed %v", rec.LastSeq, seq, h.owedFor(aid))
	}
}

// An entry owed to a copy of A's file at another place is its own while it
// is owed: A's unlock at its path leaves it (S4). A newer receipt of the same
// archive written into A supersedes it (recordReceiptLocked's last lines:
// the archive's file is the receipt), so the copy's next unlock pays nothing
// over the newer one, its record stands where it was, and the archive's next
// open under the copy adopts the file. From the mutation review; rewritten
// when the identity review's finding 2 put the unconditional delete back.
func TestAnEntryOwedToACopyIsSupersededByANewerReceipt(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	q := h.takeCopy()
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}

	// Owed to the copy: opened under it, the commit's end under its lock.
	h.selectCopy(q)
	was, _ := h.recordOf(aid)
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	oaQ, opID, resume := h.parkedAdd(t, id)
	h.lockSettled()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add under the copy: %s", v.Error)
	}
	seqQ := oaQ.a.Seq()
	if !h.owedFor(aid) {
		t.Fatal("the receipt is not owed under the copy's lock")
	}
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}

	// A at its own path: the entry is not A's to pay; a receipt of A's own,
	// newer, supersedes it.
	h.selectA()
	if !h.owedFor(aid) {
		t.Fatal("A's unlock consumed the entry owed to the copy")
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "p.txt", "a receipt for A")); v.Error != "" {
		t.Fatalf("the add under A: %s", v.Error)
	}
	seqA := h.open(t, id).a.Seq()
	if seqA <= seqQ {
		t.Fatalf("A's commit left the file at seq %d, the copy's owed receipt at %d", seqA, seqQ)
	}
	if rec, _ := h.recordOf(aid); rec.LastSeq != seqA {
		t.Fatalf("A's record at seq %d, want %d", rec.LastSeq, seqA)
	}
	if h.owedFor(aid) {
		t.Fatal("a newer receipt written into A left the older entry owed, to be paid over it")
	}
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}

	// The copy again: nothing is paid over the newer receipt; the open adopts.
	h.selectCopy(q)
	rec, _ := h.recordOf(aid)
	if rec.LastSeq != was.LastSeq || h.owedFor(aid) {
		t.Fatalf("the copy's record at seq %d (want %d, the owed seq was %d), still owed %v", rec.LastSeq, was.LastSeq, seqQ, h.owedFor(aid))
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	if rec, _ = h.recordOf(aid); rec.LastSeq != seqA {
		t.Fatalf("the copy's record at seq %d after the open, the file at %d", rec.LastSeq, seqA)
	}
}

// A receipt owed to a vault at one name of its file is not paid over a newer
// one written through another name of the same file (a hard link here; a
// junction, a mapped drive or a UNC path in the field: samePath compares
// text, section 7 (d)): the newer receipt supersedes the owed one, and the
// record never moves back. From the identity review, finding 2.
func TestAnOwedReceiptIsNotPaidOverANewerOne(t *testing.T) {
	h := newHarness(t, nil, nil)
	link := filepath.Join(h.dir, "linked.eks")
	if err := os.Link(h.vault, link); err != nil {
		t.Skipf("no hard link here: %v", err)
	}
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	_, opID, resume := h.parkedAdd(t, id)
	h.lockSettled()
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	if !h.owedFor(aid) {
		t.Fatal("the receipt is not owed under the lock")
	}
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	if e := h.c.OpenVaultFile(link, ""); e != nil {
		t.Fatalf("the selection of the same file's other name: %v", e)
	}
	h.unlockWithPassword()
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "c.txt", "a newer commit")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	seq := h.open(t, id).a.Seq()
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	h.selectA()
	if rec, _ := h.recordOf(aid); rec.LastSeq != seq {
		t.Fatalf("the record went back to seq %d with the file at %d: an older receipt was paid over a newer one", rec.LastSeq, seq)
	}
}

// A receipt paid at an unlock clears the pending flag only of a handle of the
// vault it was paid into (S4's last lines). No interleaving the package's
// seams can force installs a handle of another place under the vault selected
// (OpenVaultFile refuses a move while an archive is open), so the state is
// set by hand, as the owed table is in selectionraces_test.go: an entry owed
// to A at its path, and the installed handle marked as a copy at Q. From the
// mutation review.
func TestAPaidReceiptClearsOnlyItsOwnVaultsHandle(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	oa := h.open(t, id)
	rec, _ := h.recordOf(aid)
	h.c.mu.Lock()
	m := h.c.markLocked()
	h.c.owed[aid] = owedReceipt{vault: m, kid: rec.CurrentKID, seq: rec.LastSeq, size: rec.LastStoredSize, writtenAt: rec.LastWrittenAt}
	oa.vault = vaultMark{id: m.id, path: filepath.Join(t.TempDir(), "copy.eks")}
	oa.receiptOwed = true
	h.c.applyOwedLocked()
	_, stillOwed := h.c.owed[aid]
	pending := oa.receiptOwed
	oa.vault = m // the handle is A's again for its close
	h.c.mu.Unlock()
	if stillOwed {
		t.Fatal("the entry owed to A was not paid into A")
	}
	if !pending {
		t.Fatal("A's payment cleared the pending flag of a handle of another place")
	}
}

// earlierBytesBack builds the setup of tests 7 and 8: the vault file's bytes
// from before the archive was created are put back at its path while Locked,
// and unlocked. It is the same vault ID, so the open handle stays, and the
// vault holds no record of the archive.
func earlierBytesBack(t *testing.T) (*harness, string, *openArchive) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	early := h.vaultBytes()
	id := h.openArchive(t, "A")
	h.swapIn(early, testPassword)
	aid, _ := parseID(id)
	if _, ok := h.recordOf(aid); ok {
		t.Fatal("the earlier file holds the record")
	}
	return h, id, h.open(t, id)
}

// 7. A receipt for a record gone from its own vault is never counted as
// paid: the handle shows it pending, the copy mismatch stands, nothing is
// owed and no commit was made.
func TestAReceiptForARecordGoneFromItsVaultStaysPending(t *testing.T) {
	h, id, oa := earlierBytesBack(t)
	aid, _ := parseID(id)
	h.c.mu.Lock()
	oa.copyMismatch = true // what the registry last saw is not this file
	h.c.mu.Unlock()
	mod := h.modifiedAt()
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "b.txt", "a commit")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	h.c.mu.Lock()
	owedFlag, mismatch := oa.receiptOwed, oa.copyMismatch
	h.c.mu.Unlock()
	if !owedFlag || !mismatch {
		t.Fatalf("pending %v, copy mismatch %v", owedFlag, mismatch)
	}
	if h.owedFor(aid) {
		t.Fatal("a receipt for an absent record is owed")
	}
	if got := h.modifiedAt(); got != mod {
		t.Fatalf("an empty commit moved modified_at from %d to %d", mod, got)
	}
}

// 8. A Verify of a record gone from its own vault records nothing and says
// so: archive.not_found, not success.
func TestAVerifyOfARecordGoneFromItsVaultIsNotFound(t *testing.T) {
	h, id, _ := earlierBytesBack(t)
	opID, e := h.c.Verify(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the verify of an absent record: %q", v.Error)
	}
}

// A Verify of a record gone from its own vault makes no commit (S6: the
// write returns errNoChange for an absent record): modified_at stands. From
// the mutation review.
func TestAVerifyOfARecordGoneFromItsVaultMakesNoCommit(t *testing.T) {
	h, id, _ := earlierBytesBack(t)
	mod := h.modifiedAt()
	opID, e := h.c.Verify(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the verify of an absent record: %q", v.Error)
	}
	if got := h.modifiedAt(); got != mod {
		t.Fatalf("an empty commit moved modified_at from %d to %d", mod, got)
	}
}

// A receipt owed to a vault whose record of the archive is gone from it at
// the unlock (the vault file's bytes from before the archive was created,
// put back at its path under the lock: the same vault) is dropped, as APP.md
// 2.3 says, and never counted as paid: the handle still shows it pending and
// the unlock makes no commit for it, so modified_at stands (FORMAT.md R35).
// From the identity review, finding 1.
func TestAnOwedReceiptForARecordGoneAtTheUnlockStaysPending(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	early := h.vaultBytes()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	oa := h.open(t, id)
	h.lockSettled()
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "b.txt", "a commit under a lock")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	if !h.owedFor(aid) || !h.pending(oa) {
		t.Fatalf("under the lock: owed %v, pending %v", h.owedFor(aid), h.pending(oa))
	}
	if err := os.WriteFile(h.vault, early, 0o600); err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(t.TempDir(), "early.eks")
	if err := os.WriteFile(beside, early, 0o600); err != nil {
		t.Fatal(err)
	}
	ks, err := keystore.Open(beside)
	if err != nil {
		t.Fatal(err)
	}
	mod := ks.ModifiedAt()
	ks.Close()
	h.unlockWithPassword()
	if _, held := h.recordOf(aid); held {
		t.Fatal("the earlier file holds the record")
	}
	if !h.pending(oa) {
		t.Fatal("a receipt for a record the vault does not hold was counted as paid")
	}
	if got := h.modifiedAt(); got != mod {
		t.Fatalf("an empty commit moved modified_at from %d to %d", mod, got)
	}
	if h.owedFor(aid) {
		t.Fatal("the receipt for an absent record is still owed")
	}
}

// 9. A Verify whose end comes after another vault holding the record was
// published is not recorded in it.
func TestAVerifyIsNotRecordedInAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body"))
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	parked, resume := h.parkAtView(t, "verify")
	opID, e := h.c.Verify(id)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-parked:
	case <-time.After(10 * time.Second):
		t.Fatal("the verify never came to its figures")
	}
	h.swapIn(b, otherPassword)
	before, _ := h.recordOf(aid)
	if v := h.finish(t, opID, resume); v.Error != CodeArchiveNotFound {
		t.Fatalf("the verify under another vault: %q", v.Error)
	}
	after, _ := h.recordOf(aid)
	if after.LastCiphertextHash != before.LastCiphertextHash || after.HashAtSeq != before.HashAtSeq {
		t.Fatalf("B's hash moved: at %d -> %d", before.HashAtSeq, after.HashAtSeq)
	}
}

// compactedOnce has the compaction's end run f once, in the compacted seam.
func (h *harness) compactedOnce(f func()) {
	var fired atomic.Bool
	h.c.seams.compacted = func() {
		if fired.CompareAndSwap(false, true) {
			f()
		}
	}
	h.t.Cleanup(func() { h.c.seams.compacted = nil })
}

// 10. A compaction whose end comes after another vault holding the record
// was published records no receipt in it and reopens nothing under it.
func TestACompactionIsNeitherRecordedNorReopenedUnderAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body"))
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	var before format.ArchiveRecord
	h.compactedOnce(func() {
		h.swapIn(b, otherPassword)
		before, _ = h.recordOf(aid)
	})
	opID, e := h.c.Compact(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the compaction under another vault: %q", v.Error)
	}
	after, _ := h.recordOf(aid)
	sameRecordFields(t, "B's record", before, after)
	if open, _ := h.openCount(); open != 0 {
		t.Fatalf("%d archive(s) open under B", open)
	}
}

// 11. The control: a compaction ending under a lock of its own vault owes
// its receipt with its hash, answers vault.needs_unlock for the reopen, and
// the unlock pays the receipt: the hash is current.
func TestACompactionEndingLockedOwesItsReceipt(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body"))
	aid, _ := parseID(id)
	seq := h.open(t, id).a.Seq()
	h.compactedOnce(func() { h.lockSettled() })
	opID, e := h.c.Compact(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeNeedsUnlock {
		t.Fatalf("the compaction ending locked: %q", v.Error)
	}
	h.unlockWithPassword()
	rec, _ := h.recordOf(aid)
	if rec.LastSeq != seq+1 || rec.HashAtSeq != rec.LastSeq {
		t.Fatalf("A's record at seq %d (want %d), hash at %d", rec.LastSeq, seq+1, rec.HashAtSeq)
	}
}

// queuedRotation holds the handle's turn, starts a rotation and returns once
// it waits for that turn. The caller lets the turn go.
func (h *harness) queuedRotation(t *testing.T, id string) (*openArchive, string) {
	t.Helper()
	oa := h.open(t, id)
	oa.opMu.Lock()
	opID, e := h.c.RotateKey(id)
	if e != nil {
		oa.opMu.Unlock()
		t.Fatal(e)
	}
	awaitQueuedOn(t, "(*Core).RotateKey")
	return oa, opID
}

// 12. A rotation queued on a handle that is closed while it waits writes no
// key version: archive.not_open, A's record with the one version it had.
func TestAQueuedRotationOnAClosedHandleWritesNoVersion(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	oa, opID := h.queuedRotation(t, id)
	h.c.mu.Lock()
	handed := h.c.closeOrDetachLocked(oa)
	h.c.mu.Unlock()
	if handed {
		t.Fatal("a handle nothing reads was handed to letGo")
	}
	oa.opMu.Unlock()
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotOpen {
		t.Fatalf("the rotation on a closed handle: %q", v.Error)
	}
	if rec, _ := h.recordOf(aid); len(rec.Versions) != 1 {
		t.Fatalf("A's record holds %d versions", len(rec.Versions))
	}
}

// 13. A rotation queued while another vault holding the record is published
// writes no version anywhere and leaves the file as it was: A, back at its
// path, opens the archive.
func TestARotationUnderAnotherVaultWritesNoVersion(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	a := h.vaultBytes()
	b := h.otherWithRecord(aid)
	oa, opID := h.queuedRotation(t, id)
	seq := oa.a.Seq()
	h.swapIn(b, otherPassword)
	before, _ := h.recordOf(aid)
	oa.opMu.Unlock()
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the rotation under another vault: %q", v.Error)
	}
	after, _ := h.recordOf(aid)
	if len(after.Versions) != len(before.Versions) || after.CurrentKID != before.CurrentKID {
		t.Fatalf("B's record took a version: %d -> %d", len(before.Versions), len(after.Versions))
	}
	if got := oa.a.Seq(); got != seq {
		t.Fatalf("the file moved from seq %d to %d", seq, got)
	}
	h.swapIn(a, testPassword)
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("A's archive after the refused rotation: %v", e)
	}
}

// 14. The control: a rotation queued across a lock and an unlock of the same
// vault lands: two versions in A, and the archive opens again under the new
// key.
func TestARotationQueuedAcrossALockAndAnUnlockLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	oa, opID := h.queuedRotation(t, id)
	h.lockSettled()
	h.unlockWithPassword()
	oa.opMu.Unlock()
	if v := h.rec.waitOp(t, opID); v.Error != "" {
		t.Fatalf("the rotation across a lock and an unlock: %q", v.Error)
	}
	if rec, _ := h.recordOf(aid); len(rec.Versions) != 2 {
		t.Fatalf("A's record holds %d versions", len(rec.Versions))
	}
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the archive after its rotation: %v", e)
	}
}

// createdOnce has CreateArchive run f once between its file and its record.
func (h *harness) createdOnce(f func()) {
	var fired atomic.Bool
	h.c.seams.created = func() {
		if fired.CompareAndSwap(false, true) {
			f()
		}
	}
	h.t.Cleanup(func() { h.c.seams.created = nil })
}

// absent fails the test if anything is at p.
func absent(t *testing.T, p, what string) {
	t.Helper()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("%s: the file is still there: %v", what, err)
	}
}

// 15. A creation whose record comes due after another vault was published
// at the path registers nowhere and removes its file.
func TestANewArchiveIsNotRegisteredInAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	b := h.otherWithout()
	h.createdOnce(func() { h.swapIn(b, otherPassword) })
	p := filepath.Join(h.dir, "new.enf")
	if _, e := h.c.CreateArchive(p, "New", compressionNormal); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("the creation under another vault: %v", e)
	}
	absent(t, p, "the creation under another vault")
	if n := h.records(); n != 0 {
		t.Fatalf("B holds %d record(s)", n)
	}
}

// 16. The same with a copy of A's file selected at another path: the same
// vault ID, another place. Refused, the file removed, the copy's registry
// unchanged.
func TestANewArchiveIsNotRegisteredInACopyAtAnotherPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	q := h.takeCopy()
	var n int
	var mod int64
	h.createdOnce(func() {
		h.selectCopy(q)
		n, mod = h.records(), h.modifiedAt()
	})
	p := filepath.Join(h.dir, "new.enf")
	if _, e := h.c.CreateArchive(p, "New", compressionNormal); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("the creation under a copy at another path: %v", e)
	}
	absent(t, p, "the creation under a copy")
	if got := h.records(); got != n || h.modifiedAt() != mod {
		t.Fatalf("the copy's registry changed: %d record(s) -> %d", n, got)
	}
}

// 17. The control: a creation meeting a lock answers vault.needs_unlock and
// removes its file.
func TestANewArchiveMeetingALockIsRemoved(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	h.createdOnce(func() { h.lockSettled() })
	p := filepath.Join(h.dir, "new.enf")
	if _, e := h.c.CreateArchive(p, "New", compressionNormal); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("the creation meeting a lock: %v", e)
	}
	absent(t, p, "the creation meeting a lock")
}

// Under another vault that is locked, the refusal is the state's own (S9,
// elsewhereRefusalLocked; section 4): a creation whose record comes due while
// another vault, published at the path, is locked answers vault.needs_unlock
// and removes its file. From the mutation review.
func TestANewArchiveUnderAnotherVaultLockedAnswersItsState(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	b := h.otherWithout()
	h.createdOnce(func() {
		h.swapIn(b, otherPassword)
		h.lockSettled()
	})
	p := filepath.Join(h.dir, "new.enf")
	if _, e := h.c.CreateArchive(p, "New", compressionNormal); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("the creation under another vault, locked: %v", e)
	}
	absent(t, p, "the creation under another vault, locked")
}

// 18. The control: a creation across a lock and an unlock of the same vault
// is registered in A and keeps its file.
func TestANewArchiveAcrossALockAndAnUnlockLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	h.createdOnce(func() {
		h.lockSettled()
		h.unlockWithPassword()
	})
	p := filepath.Join(h.dir, "new.enf")
	id, e := h.c.CreateArchive(p, "New", compressionNormal)
	if e != nil {
		t.Fatalf("the creation across a lock and an unlock: %v", e)
	}
	aid, _ := parseID(id)
	if _, ok := h.recordOf(aid); !ok {
		t.Fatal("the new archive is not registered in A")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the new archive's file: %v", err)
	}
}

// removalThen wraps the real removal of a delete: f runs once the file is
// gone and before the delete's forget.
func removalThen(t *testing.T, f func()) {
	prev := deleteArchiveFile
	deleteArchiveFile = func(path string, aid [16]byte) (bool, error) {
		removed, err := prev(path, aid)
		f()
		return removed, err
	}
	t.Cleanup(func() { deleteArchiveFile = prev })
}

// 19. A delete whose forget comes due after a copy of A's file was selected
// at another path forgets nothing there and writes nothing into its
// presence maps: archive.delete_failed, as a lock in between answers.
func TestADeletesForgetIsNotWrittenIntoACopyAtAnotherPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.c.deps.Volumes = &fakeVolumes{fixed: map[string]bool{}} // no pass measures anything
	h.unlockWithPassword()
	id, _ := h.newArchive("A")
	aid, _ := parseID(id)
	q := h.takeCopy()
	removalThen(t, func() {
		h.selectCopy(q)
		h.c.mu.Lock()
		h.c.vault.presence, h.c.vault.presenceKnown = map[[16]byte]bool{}, map[[16]byte]bool{}
		h.c.mu.Unlock()
	})
	if e := h.c.DeleteArchive(id, true); !isCode(e, CodeArchiveDeleteFailed) {
		t.Fatalf("the delete under a copy at another path: %v", e)
	}
	rec, ok := h.recordOf(aid)
	if !ok || rec.Forgotten() {
		t.Fatalf("the copy's record: present %v, forgotten %v", ok, rec.Forgotten())
	}
	h.c.mu.Lock()
	_, known := h.c.vault.presenceKnown[aid]
	_, measured := h.c.vault.presence[aid]
	h.c.mu.Unlock()
	if known || measured {
		t.Fatal("the delete wrote into the copy's presence maps")
	}
}

// 20. The same with another vault holding the record published at the
// path: its record is not forgotten.
func TestADeletesForgetIsNotWrittenIntoAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, _ := h.newArchive("A")
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	removalThen(t, func() { h.swapIn(b, otherPassword) })
	if e := h.c.DeleteArchive(id, true); !isCode(e, CodeArchiveDeleteFailed) {
		t.Fatalf("the delete under another vault: %v", e)
	}
	rec, ok := h.recordOf(aid)
	if !ok || rec.Forgotten() {
		t.Fatalf("B's record: present %v, forgotten %v", ok, rec.Forgotten())
	}
}

// A delete marks its vault before it closes the archive, not after: another
// vault holding the record, published while that close was on its way, has
// no file removed and no record forgotten by a delete confirmed under the
// first (the outside audit's finding: the mark was taken after the close, so
// both checks passed against the vault that had come in). archive.not_found,
// the file where it was.
func TestADeleteBegunUnderOneVaultRemovesNothingUnderAnother(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	was, ok := h.recordOf(aid)
	if !ok || was.LastPath == "" {
		t.Fatal("no record of the archive, or no path in it")
	}
	b := h.otherWithRecord(aid)
	var fired atomic.Bool
	h.c.seams.closing = func() {
		if fired.CompareAndSwap(false, true) {
			h.swapIn(b, otherPassword)
		}
	}
	t.Cleanup(func() { h.c.seams.closing = nil })
	if e := h.c.DeleteArchive(id, true); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("the delete under another vault: %v", e)
	}
	h.c.seams.closing = nil
	if !fired.Load() {
		t.Fatal("the close's seam never ran: the archive was not open")
	}
	if _, err := os.Stat(was.LastPath); err != nil {
		t.Fatalf("the archive's file after a delete that was refused: %v", err)
	}
	rec, ok := h.recordOf(aid)
	if !ok || rec.Forgotten() {
		t.Fatalf("B's record: present %v, forgotten %v", ok, rec.Forgotten())
	}
}

// 21. A Forget whose write comes due after another vault holding the record
// was published, while its close of the archive was on its way, forgets
// nothing there: archive.not_found.
func TestAForgetIsNotWrittenIntoAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	var fired atomic.Bool
	h.c.seams.closing = func() {
		if fired.CompareAndSwap(false, true) {
			h.swapIn(b, otherPassword)
		}
	}
	t.Cleanup(func() { h.c.seams.closing = nil })
	if e := h.c.ForgetArchive(id); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("the forget under another vault: %v", e)
	}
	h.c.seams.closing = nil
	rec, ok := h.recordOf(aid)
	if !ok || rec.Forgotten() {
		t.Fatalf("B's record: present %v, forgotten %v", ok, rec.Forgotten())
	}
}

// movedArchive creates an archive, takes a copy of the vault file holding
// its record, and moves the archive's file: what OpenPath and Locate adopt.
func movedArchive(t *testing.T, h *harness) (id, was, now, q string) {
	t.Helper()
	was = filepath.Join(h.dir, "moving.efd")
	id, e := h.c.CreateArchive(was, "Moving", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	q = h.takeCopy()
	now = filepath.Join(h.dir, "moved", "moved.efd")
	if err := os.MkdirAll(filepath.Dir(now), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(now, fileBytes(t, was), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(was); err != nil {
		t.Fatal(err)
	}
	return id, was, now, q
}

// locatingOnce has Locate run f once between its stat and its write.
func (h *harness) locatingOnce(f func()) {
	var fired atomic.Bool
	h.c.seams.locating = func() {
		if fired.CompareAndSwap(false, true) {
			f()
		}
	}
	h.t.Cleanup(func() { h.c.seams.locating = nil })
}

// 22. OpenPath's move of last_path, overtaken by a copy of A's file selected
// at another path, is written nowhere: vault.needs_unlock, the copy's
// last_path where it was, no handle and no reservation left.
func TestOpenPathsLocateIsNotWrittenIntoAnotherSelection(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, was, now, q := movedArchive(t, h)
	aid, _ := parseID(id)
	h.locatingOnce(func() { h.selectCopy(q) })
	if _, e := h.c.OpenPath(now); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("OpenPath overtaken by a copy: %v", e)
	}
	if rec, _ := h.recordOf(aid); !samePath(rec.LastPath, was) {
		t.Fatalf("the copy's last_path is %s, want %s", rec.LastPath, was)
	}
	if open, reserved := h.openCount(); open != 0 || reserved != 0 {
		t.Fatalf("%d archive(s) open, %d reservation(s) left", open, reserved)
	}
}

// 23. An archive's open overtaken by a copy of A's file selected at another
// path is not installed under it: the vault ID is the same, the place is
// not.
func TestAnArchivesOpenIsNotInstalledUnderACopyAtAnotherPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, _ := h.newArchive("A")
	q := h.takeCopy()
	var fired atomic.Bool
	h.c.seams.opened = func() {
		if fired.CompareAndSwap(false, true) {
			h.selectCopy(q)
		}
	}
	t.Cleanup(func() { h.c.seams.opened = nil })
	if _, e := h.c.OpenArchive(id); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("an open overtaken by a copy: %v", e)
	}
	if open, reserved := h.openCount(); open != 0 || reserved != 0 {
		t.Fatalf("%d archive(s) open, %d reservation(s) left", open, reserved)
	}
}

// 24. OpenPath's reservation, its move landed in A, opens nothing under a
// copy of A's file selected at another path before the open.
func TestAReservationOpensNothingUnderAnotherSelection(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	_, _, now, q := movedArchive(t, h)
	var fired atomic.Bool
	h.c.seams.relocated = func() {
		if fired.CompareAndSwap(false, true) {
			h.selectCopy(q)
		}
	}
	t.Cleanup(func() { h.c.seams.relocated = nil })
	if _, e := h.c.OpenPath(now); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("a reservation overtaken by a copy: %v", e)
	}
	if open, reserved := h.openCount(); open != 0 || reserved != 0 {
		t.Fatalf("%d archive(s) open, %d reservation(s) left", open, reserved)
	}
}

// The reservation's mark is checked in openReserved's first hold, before the
// keys are read (S2): an OpenPath whose move landed in A, overtaken before
// the open by another vault that holds no record of the archive, answers
// what an open overtaken answers, vault.needs_unlock, and not that vault's
// archive.not_found. Without the first hold's check the record is looked up
// in the other vault and the open answers archive.not_found. From the
// mutation review.
func TestAReservationOvertakenByAnotherVaultIsNeedsUnlock(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	_, _, now, _ := movedArchive(t, h)
	b := h.otherWithout()
	var fired atomic.Bool
	h.c.seams.relocated = func() {
		if fired.CompareAndSwap(false, true) {
			h.swapIn(b, otherPassword)
		}
	}
	t.Cleanup(func() { h.c.seams.relocated = nil })
	if _, e := h.c.OpenPath(now); !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("a reservation overtaken by another vault: %v", e)
	}
	if open, reserved := h.openCount(); open != 0 || reserved != 0 {
		t.Fatalf("%d archive(s) open, %d reservation(s) left", open, reserved)
	}
}

// 25. The page's Locate, overtaken by a copy of A's file selected at another
// path, is written nowhere: archive.not_found, the copy's last_path where it
// was.
func TestALocateFromThePageIsNotWrittenIntoAnotherSelection(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, was, now, q := movedArchive(t, h)
	aid, _ := parseID(id)
	h.locatingOnce(func() { h.selectCopy(q) })
	if e := h.c.Locate(id, now); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("Locate overtaken by a copy: %v", e)
	}
	if rec, _ := h.recordOf(aid); !samePath(rec.LastPath, was) {
		t.Fatalf("the copy's last_path is %s, want %s", rec.LastPath, was)
	}
}

// markHolds checks sameVaultLocked against m as the core stands now.
func (h *harness) markHolds(m vaultMark) bool {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	return h.c.sameVaultLocked(m)
}

// 26. The mark: the same vault in every state is the same (Locked, Busy
// through busyID, None through lostID); another vault ID, the same ID at
// another path and the zero mark are not; the path is compared as samePath
// compares it.
func TestTheVaultMark(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.c.mu.Lock()
	m := h.c.markLocked()
	h.c.mu.Unlock()
	if m.id != fileVaultID(t, h.vault) || m.path != h.vault {
		t.Fatalf("the mark of the vault selected: %x at %s", m.id, m.path)
	}
	if !h.markHolds(m) {
		t.Fatal("Locked: the same vault is not the same")
	}
	h.unlockWithPassword()
	if !h.markHolds(m) {
		t.Fatal("Unlocked: the same vault is not the same")
	}
	h.lockSettled()
	other := m
	other.id[0] ^= 1
	if h.markHolds(other) {
		t.Fatal("another vault ID is the same vault")
	}
	if h.markHolds(vaultMark{id: m.id, path: filepath.Join(t.TempDir(), "vault.eks")}) {
		t.Fatal("the same vault ID at another path is the same vault")
	}
	if h.markHolds(vaultMark{}) || h.markHolds(vaultMark{path: h.vault}) {
		t.Fatal("the zero mark names a vault")
	}
	spelled := filepath.Dir(h.vault) + string(filepath.Separator) + "." + string(filepath.Separator) + strings.ToUpper(filepath.Base(h.vault))
	if !h.markHolds(vaultMark{id: m.id, path: spelled}) {
		t.Fatalf("the same place spelled %s is another place", spelled)
	}

	// Busy: the file held, the selection of the same path is Busy, the ID
	// kept as busyID.
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the selection of a held file: %v", e)
	}
	busy := h.markHolds(m)
	held.Close()
	if !busy {
		t.Fatal("Busy: the same vault is not the same")
	}
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}

	// None: the file gone, its ID kept as lostID.
	aside := h.vault + ".aside"
	goneAway(t, h.c, func() {
		if err := os.Rename(h.vault, aside); err != nil {
			t.Fatal(err)
		}
	})
	if !h.markHolds(m) {
		t.Fatal("None: the same vault is not the same")
	}
	if h.markHolds(other) {
		t.Fatal("None: another vault ID is the same vault")
	}
	if err := os.Rename(aside, h.vault); err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("the vault back: %v", e)
	}
	if !h.markHolds(m) {
		t.Fatal("the vault back: the same vault is not the same")
	}
}

// The zero mark names no vault even when no vault is known at all, where the
// selected vault's ID and path are zero too (sameVaultLocked's first term).
// From the mutation review.
func TestTheZeroMarkNamesNoVaultWhenNoneIsKnown(t *testing.T) {
	dir := t.TempDir()
	removeTempDirs(t, dir) // the core is built by hand: see tempdir_test.go
	rec := &recorder{}
	c, _ := New(Deps{Events: rec, Clock: newFakeClock(), DataDir: filepath.Join(dir, "data")})
	c.Start()
	defer c.Close()
	c.mu.Lock()
	same, m := c.sameVaultLocked(vaultMark{}), c.markLocked()
	c.mu.Unlock()
	if m != (vaultMark{}) {
		t.Fatalf("no vault known, yet the mark is %x at %q", m.id, m.path)
	}
	if same {
		t.Fatal("the zero mark names the vault when none is known")
	}
}

// carriesItsVault fails the test if the handle's mark is not the mark of the
// vault selected now.
func (h *harness) carriesItsVault(t *testing.T, oa *openArchive, what string) {
	t.Helper()
	h.c.mu.Lock()
	got, want := oa.vault, h.c.markLocked()
	h.c.mu.Unlock()
	if got != want || got.id == ([16]byte{}) {
		t.Fatalf("%s: the handle's mark is %x at %s, the vault's %x at %s", what, got.id, got.path, want.id, want.path)
	}
}

// 27. Every way a handle is installed gives it the mark of the vault it was
// opened under: an Open of the page, the Archives page's own open for a
// Verify of a closed archive, OpenPath, and a compaction's reopen.
func TestEveryInstalledHandleCarriesItsVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	h.carriesItsVault(t, h.open(t, id), "OpenArchive")

	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	parked, resume := h.parkAtView(t, "verify")
	opID, e := h.c.Verify(id)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case oa := <-parked:
		h.carriesItsVault(t, oa, "the Verify of a closed archive")
	case <-time.After(10 * time.Second):
		t.Fatal("the verify never came to its figures")
	}
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the verify: %s", v.Error)
	}

	id2, was := h.newArchive("B")
	now := filepath.Join(h.dir, "moved", "b.enf")
	if err := os.MkdirAll(filepath.Dir(now), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	if _, e := h.c.OpenPath(now); e != nil {
		t.Fatalf("OpenPath: %v", e)
	}
	h.carriesItsVault(t, h.open(t, id2), "OpenPath")

	if e := h.c.CloseArchive(id2); e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	opID, e = h.c.Compact(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != "" {
		t.Fatalf("the compaction: %s", v.Error)
	}
	h.carriesItsVault(t, h.open(t, id), "the compaction's reopen")
}

// The identity review's tests: what a handle left open under another vault
// can still reach, in each state that vault can be in; the rotation's own
// late receipt; the acts that hold no handle across another vault and back;
// and the state's own refusal. They use this file's helpers and seams.

// leftUnderAnother leaves A's handle of a new archive installed under another
// vault that holds a record of the same archive (B+r), unlocked at the
// unchanged path: an add's end is parked while B is published, which keeps
// the handle (its turn is held), and is then let go. It returns the handle
// and B's record as it stood once that add had ended.
func leftUnderAnother(t *testing.T) (h *harness, id string, oa *openArchive, before format.ArchiveRecord) {
	t.Helper()
	h = newHarness(t, nil, nil)
	h.unlockWithPassword()
	id = h.openArchive(t, "A")
	aid, _ := parseID(id)
	b := h.otherWithRecord(aid)
	oa, opID, resume := h.parkedAdd(t, id)
	h.swapIn(b, otherPassword)
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	before, ok := h.recordOf(aid)
	if !ok {
		t.Fatal("B holds no record of the archive")
	}
	h.c.mu.Lock()
	installed := h.c.archives[aid] == oa
	h.c.mu.Unlock()
	if !installed || !h.pending(oa) {
		t.Fatalf("the handle left under B: installed %v, pending %v", installed, h.pending(oa))
	}
	return h, id, oa, before
}

// sameVersions fails the test if a record's key versions moved.
func sameVersions(t *testing.T, what string, before, after format.ArchiveRecord) {
	t.Helper()
	if len(after.Versions) != len(before.Versions) || after.CurrentKID != before.CurrentKID {
		t.Fatalf("%s: %d version(s) -> %d, the current kid moved %v", what, len(before.Versions), len(after.Versions), after.CurrentKID != before.CurrentKID)
	}
}

// A rotation's own receipt (S3 through RotateKey's end hold) is its vault's:
// the key version is in A's registry and the file is re-sealed under it when
// another vault holding a record of the same archive is published before the
// end. Nothing of it reaches that vault's record, the handle shows the
// receipt pending, nothing is owed, and A, back at its path, holds the two
// versions and opens the archive under the new one.
func TestARotationsReceiptIsNotWrittenIntoAnotherVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	b := h.otherWithRecord(aid)
	parked, resume := h.parkAtView(t, "rotate")
	opID, e := h.c.RotateKey(id)
	if e != nil {
		t.Fatal(e)
	}
	var oa *openArchive
	select {
	case oa = <-parked:
	case <-time.After(10 * time.Second):
		t.Fatal("the rotation never came to its view")
	}
	// The file is re-sealed and A's registry holds the version: A's bytes
	// are taken now, and B is published at the path.
	h.lockSettled()
	a := fileBytes(t, h.vault)
	if err := os.WriteFile(h.vault, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h.unlockAs(otherPassword)
	before, _ := h.recordOf(aid)
	if v := h.finish(t, opID, resume); v.Error != "" {
		t.Fatalf("the rotation: %s", v.Error)
	}
	after, _ := h.recordOf(aid)
	sameRecordFields(t, "B's record", before, after)
	sameVersions(t, "B's record", before, after)
	if !h.pending(oa) || h.owedFor(aid) {
		t.Fatalf("pending %v, owed %v", h.pending(oa), h.owedFor(aid))
	}
	seq := oa.a.Seq()
	h.swapIn(a, testPassword)
	rec, _ := h.recordOf(aid)
	if len(rec.Versions) != 2 {
		t.Fatalf("A's record holds %d version(s)", len(rec.Versions))
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("A's archive after its rotation: %v", e)
	}
	if rec, _ = h.recordOf(aid); rec.LastSeq != seq {
		t.Fatalf("A's record at seq %d after the open adopted the file, the file at %d", rec.LastSeq, seq)
	}
}

// Nothing an act begun under another vault does on a handle left open under
// it reaches that vault's registry (section 7, member 17's root as it is
// left): a rotation asked there writes no key version and leaves the file
// sealed as it was, a verification records no hash, and a compaction records
// no receipt and reopens nothing.
func TestActsBegunUnderAnotherVaultOnAHandleLeftThereWriteNothing(t *testing.T) {
	h, id, oa, before := leftUnderAnother(t)
	aid, _ := parseID(id)
	seq := oa.a.Seq()

	opID, e := h.c.RotateKey(id)
	if e != nil {
		t.Fatalf("the rotation asked under B: %v", e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the rotation asked under B: %q", v.Error)
	}
	after, _ := h.recordOf(aid)
	sameVersions(t, "B's record after the rotation", before, after)
	if got := oa.a.Seq(); got != seq {
		t.Fatalf("the rotation moved the file from seq %d to %d", seq, got)
	}

	opID, e = h.c.Verify(id)
	if e != nil {
		t.Fatalf("the verification asked under B: %v", e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the verification asked under B: %q", v.Error)
	}
	after, _ = h.recordOf(aid)
	sameRecordFields(t, "B's record after the verification", before, after)

	opID, e = h.c.Compact(id)
	if e != nil {
		t.Fatalf("the compaction asked under B: %v", e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotFound {
		t.Fatalf("the compaction asked under B: %q", v.Error)
	}
	after, _ = h.recordOf(aid)
	sameRecordFields(t, "B's record after the compaction", before, after)
	sameVersions(t, "B's record after the compaction", before, after)
	if open, _ := h.openCount(); open != 0 {
		t.Fatalf("%d archive(s) open under B after the compaction", open)
	}
	if h.owedFor(aid) {
		t.Fatal("a receipt of A's archive is owed under B")
	}
}

// A receipt that comes due on a handle left under another vault is owed to
// no one in every state that vault can be in, not while it is Unlocked alone
// (the comparison is knownIDLocked's): Unlocked with a slot change holding
// its handle, Locked, Busy (its ID kept as busyID) and lost (None, its ID
// kept as lostID). Neither the end of that slot change nor that vault, found
// and unlocked again, pays anything into its record of the archive.
func TestAHandleLeftUnderAnotherVaultOwesNothingInAnyOfItsStates(t *testing.T) {
	h, id, oa, before := leftUnderAnother(t)
	aid, _ := parseID(id)
	commit := func(state, name string) {
		t.Helper()
		if v := h.add(t, id, rootID, PolicySkip, h.src(t, name, "a commit under "+state)); v.Error != "" {
			t.Fatalf("%s: the add: %s", state, v.Error)
		}
		if h.owedFor(aid) || !h.pending(oa) {
			t.Fatalf("%s: owed %v, pending %v", state, h.owedFor(aid), h.pending(oa))
		}
	}

	// A slot change holds B's handle: a registry write there waits for it,
	// and on the record a receipt that meets it is owed and paid at its end.
	h.rec.reset()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollPassword, Label: "Second"}); e != nil {
		t.Fatal(e)
	}
	p1 := h.rec.waitCeremony(t, StepPassword, true)
	if e := h.c.SubmitSecret("password", p1.PromptID, otherPassword); e != nil {
		t.Fatal(e)
	}
	p2 := h.rec.waitFor(t, EventVaultCeremony, func(p any) bool {
		s, ok := p.(CeremonyState)
		return ok && s.Step == StepPassword && s.PromptID != "" && s.PromptID != p1.PromptID
	}).(CeremonyState)
	commit("a slot change", "ceremony.txt")
	if e := h.c.SubmitSecret("password", p2.PromptID, "a second password"); e != nil {
		t.Fatal(e)
	}
	h.rec.waitCeremony(t, StepDone, false)
	after, _ := h.recordOf(aid)
	sameRecordFields(t, "B's record after its slot change", before, after)

	h.lockSettled()
	commit("Locked", "locked.txt")

	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	var let sync.Once
	letGo := func() { let.Do(func() { held.Close() }) }
	t.Cleanup(letGo) // a failure below must not leave the file held
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeVaultBusy) {
		t.Fatalf("the selection of a held file: %v", e)
	}
	commit("Busy", "busy.txt")
	letGo()
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}

	aside := h.vault + ".aside"
	goneAway(t, h.c, func() {
		if err := os.Rename(h.vault, aside); err != nil {
			t.Fatal(err)
		}
	})
	commit("None", "none.txt")
	if err := os.Rename(aside, h.vault); err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("the vault back: %v", e)
	}

	h.unlockAs(otherPassword)
	after, _ = h.recordOf(aid)
	sameRecordFields(t, "B's record after its unlock", before, after)
	if h.owedFor(aid) {
		t.Fatal("a receipt of A's archive is owed under B")
	}
}

// The control for the acts that hold no handle: a creation whose record
// comes due after another vault was published at the path and the creation's
// own vault was put back there (A, B, A) is registered in A and keeps its
// file, as a lock and an unlock of A alone let it. The mark is the vault's
// ID at its path and nothing of the publications in between.
func TestANewArchiveAcrossAnotherVaultAndBackLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	a := h.vaultBytes()
	b := h.otherWithout()
	h.createdOnce(func() {
		h.swapIn(b, otherPassword)
		h.swapIn(a, testPassword)
	})
	p := filepath.Join(h.dir, "new.enf")
	id, e := h.c.CreateArchive(p, "New", compressionNormal)
	if e != nil {
		t.Fatalf("the creation across another vault and back: %v", e)
	}
	aid, _ := parseID(id)
	if _, ok := h.recordOf(aid); !ok {
		t.Fatal("the new archive is not registered in A")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the new archive's file: %v", err)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the new archive does not open under A: %v", e)
	}
}

// The same file under another name is another place to the mark, which
// compares paths as text (section 7 (d), left): a late write then fails
// closed. The vault file is reached through a hard link, selected and
// unlocked between a creation's file and its record: the record is written
// nowhere and the file removed, as under a copy at another path.
func TestTheSameFileUnderAnotherNameFailsClosed(t *testing.T) {
	h := newHarness(t, nil, nil)
	link := filepath.Join(h.dir, "linked.eks")
	if err := os.Link(h.vault, link); err != nil {
		t.Skipf("no hard link here: %v", err)
	}
	h.unlockWithPassword()
	var n int
	var mod int64
	h.createdOnce(func() {
		h.selectCopy(link)
		n, mod = h.records(), h.modifiedAt()
	})
	p := filepath.Join(h.dir, "new.enf")
	if _, e := h.c.CreateArchive(p, "New", compressionNormal); !isCode(e, CodeArchiveNotFound) {
		t.Fatalf("the creation under the same file's other name: %v", e)
	}
	absent(t, p, "the creation under the same file's other name")
	if got := h.records(); got != n || h.modifiedAt() != mod {
		t.Fatalf("the registry changed: %d record(s) -> %d", n, got)
	}
}

// A rotation queued on a handle that a publication cuts and hands to letGo
// while it waits (closeOrDetachLocked's second arm: a preview still reads the
// handle) gets the turn only once the handle is closed, finds it not the
// installed one and writes no key version: the handed variant of
// TestAQueuedRotationOnAClosedHandleWritesNoVersion. The turn the test holds
// stands for the operation that was ending, as in
// TestAnOperationQueuedOnADetachedHandleBeginsNothing.
func TestARotationQueuedOnAHandleLetGoWritesNoVersion(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Queued")
	aid, _ := parseID(id)
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	seq := oa.a.Seq()
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	oa.opMu.Lock()
	opID, e := h.c.RotateKey(id)
	if e != nil {
		oa.opMu.Unlock()
		t.Fatal(e)
	}
	awaitQueuedOn(t, "(*Core).RotateKey")
	h.c.mu.Lock()
	handed := h.c.closeOrDetachLocked(oa)
	h.c.mu.Unlock()
	if !handed {
		oa.opMu.Unlock()
		t.Fatal("a handle something reads was closed under the mutex")
	}
	release()
	if v := h.rec.waitOp(t, opID); v.Error != CodeArchiveNotOpen {
		t.Fatalf("the rotation on a handle that was let go: %q", v.Error)
	}
	if !isGone(oa) {
		t.Fatal("the rotation got the turn before the handle was gone")
	}
	within(t, done, "the held preview's return")
	if rec, _ := h.recordOf(aid); len(rec.Versions) != 1 {
		t.Fatalf("A's record holds %d versions", len(rec.Versions))
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the open after the handle went: %v", e)
	}
	if got := h.open(t, id).a.Seq(); got != seq {
		t.Fatalf("the file moved from seq %d to %d under a handle that was let go", seq, got)
	}
}

// The kill switch that lands after a rotation has won the handle's turn and
// before its registry hold (section 7 (f), left as harmless): the handle is
// still the installed one and its vault the one selected, so the version may
// be written while the file part runs on a cancelled operation. Whatever the
// rotation then answers, the close ends, and the archive opens again under
// its own vault, whose record holds every kid the file can name. The rotation
// is held at its first progress event, which it sends with the turn held and
// the state mutex free.
func TestAKillSwitchBehindARotationsTurnLeavesTheArchiveItsVaults(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	oa := h.open(t, id)
	atTurn, goOn := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	var once sync.Once
	resume := func() { once.Do(func() { close(goOn) }) }
	h.rec.onEvent(func(name string, payload any) {
		v, ok := payload.(OpView)
		if name == EventOpProgress && ok && v.Kind == "rotate" && v.Phase == "registry" && held.CompareAndSwap(false, true) {
			close(atTurn)
			<-goOn
		}
	})
	t.Cleanup(func() {
		resume() // a failure below must not leave the rotation held
		h.rec.onEvent(nil)
	})
	opID, e := h.c.RotateKey(id)
	if e != nil {
		t.Fatal(e)
	}
	within(t, atTurn, "the rotation's turn")
	closed := make(chan *Error, 1)
	go func() { closed <- h.c.CloseArchive(id) }()
	h.awaitClosing(t, oa)
	resume()
	v := h.rec.waitOp(t, opID)
	select {
	case e := <-closed:
		if e != nil {
			t.Fatalf("the kill switch: %v", e)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the kill switch never returned")
	}
	rec, ok := h.recordOf(aid)
	if !ok {
		t.Fatal("A holds no record of the archive")
	}
	t.Logf("the rotation answered %q, its vault holding %d version(s)", v.Error, len(rec.Versions))
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the archive after the kill switch met its rotation (%q, %d versions): %v", v.Error, len(rec.Versions), e)
	}
}

// The controls for the other acts that hold no handle (the creation's is
// above): a delete, a Forget and a Locate from the page whose write comes due
// after another vault holding a record of the same archive was published at
// the path and their own vault was put back there (A, B, A) land in A, as a
// lock and an unlock of A alone let them.
func TestActsWithoutAHandleAcrossAnotherVaultAndBackLand(t *testing.T) {
	t.Run("delete", func(t *testing.T) {
		h := newHarness(t, nil, nil)
		h.unlockWithPassword()
		id, p := h.newArchive("A")
		aid, _ := parseID(id)
		b := h.otherWithRecord(aid)
		a := h.vaultBytes()
		removalThen(t, func() {
			h.swapIn(b, otherPassword)
			h.swapIn(a, testPassword)
		})
		if e := h.c.DeleteArchive(id, true); e != nil {
			t.Fatalf("the delete across another vault and back: %v", e)
		}
		absent(t, p, "the delete across another vault and back")
		if rec, ok := h.recordOf(aid); !ok || !rec.Forgotten() {
			t.Fatalf("A's record: present %v, forgotten %v", ok, rec.Forgotten())
		}
	})
	t.Run("forget", func(t *testing.T) {
		h := newHarness(t, nil, nil)
		h.unlockWithPassword()
		id := h.openArchive(t, "A")
		aid, _ := parseID(id)
		b := h.otherWithRecord(aid)
		a := h.vaultBytes()
		var fired atomic.Bool
		h.c.seams.closing = func() {
			if fired.CompareAndSwap(false, true) {
				h.swapIn(b, otherPassword)
				h.swapIn(a, testPassword)
			}
		}
		t.Cleanup(func() { h.c.seams.closing = nil })
		if e := h.c.ForgetArchive(id); e != nil {
			t.Fatalf("the forget across another vault and back: %v", e)
		}
		h.c.seams.closing = nil
		if rec, ok := h.recordOf(aid); !ok || !rec.Forgotten() {
			t.Fatalf("A's record: present %v, forgotten %v", ok, rec.Forgotten())
		}
	})
	t.Run("locate", func(t *testing.T) {
		h := newHarness(t, nil, nil)
		h.unlockWithPassword()
		id, _, now, _ := movedArchive(t, h)
		aid, _ := parseID(id)
		b := h.otherWithRecord(aid)
		a := h.vaultBytes()
		h.locatingOnce(func() {
			h.swapIn(b, otherPassword)
			h.swapIn(a, testPassword)
		})
		if e := h.c.Locate(id, now); e != nil {
			t.Fatalf("Locate across another vault and back: %v", e)
		}
		if rec, _ := h.recordOf(aid); !samePath(rec.LastPath, now) {
			t.Fatalf("A's last_path is %s, want %s", rec.LastPath, now)
		}
	})
}

// What an act overtaken by another vault answers is that vault's state's own
// refusal (section 4): a Locate from the page whose write comes due under
// another vault holding the record answers vault.needs_unlock once that vault
// is locked and vault.none once its file is lost, and in neither state is
// anything written into its record, found and unlocked again.
func TestAnOvertakenLocateAnswersTheStatesOwnRefusal(t *testing.T) {
	for _, tc := range []struct {
		state string
		want  Code
	}{{"locked", CodeNeedsUnlock}, {"lost", CodeNoVault}} {
		t.Run(tc.state, func(t *testing.T) {
			h := newHarness(t, nil, nil)
			h.unlockWithPassword()
			id, was, now, _ := movedArchive(t, h)
			aid, _ := parseID(id)
			b := h.otherWithRecord(aid)
			aside := h.vault + ".aside"
			h.locatingOnce(func() {
				h.swapIn(b, otherPassword)
				h.lockSettled()
				if tc.state == "lost" {
					goneAway(t, h.c, func() {
						if err := os.Rename(h.vault, aside); err != nil {
							t.Fatal(err)
						}
					})
				}
			})
			if e := h.c.Locate(id, now); !isCode(e, tc.want) {
				t.Fatalf("Locate overtaken by another vault, %s: %v", tc.state, e)
			}
			if tc.state == "lost" {
				if err := os.Rename(aside, h.vault); err != nil {
					t.Fatal(err)
				}
				if e := h.c.Reopen(); e != nil {
					t.Fatalf("the vault back: %v", e)
				}
			}
			h.unlockAs(otherPassword)
			if rec, ok := h.recordOf(aid); !ok || !samePath(rec.LastPath, was) {
				t.Fatalf("B's record: present %v, last_path %s, want %s", ok, rec.LastPath, was)
			}
		})
	}
}

// A delete whose forget comes due under another vault that holds no record of
// the archive is not answered as done (before the ruling it was: the file
// gone, its own vault's record current, success): archive.delete_failed, and
// that vault's registry is not written, not even by a commit that changes
// nothing.
func TestADeleteUnderAVaultWithoutTheRecordIsNotDone(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, p := h.newArchive("A")
	b := h.otherWithout()
	var mod int64
	removalThen(t, func() {
		h.swapIn(b, otherPassword)
		mod = h.modifiedAt()
	})
	if e := h.c.DeleteArchive(id, true); !isCode(e, CodeArchiveDeleteFailed) {
		t.Fatalf("the delete under a vault without the record: %v", e)
	}
	absent(t, p, "the delete under a vault without the record")
	if n := h.records(); n != 0 || h.modifiedAt() != mod {
		t.Fatalf("B's registry changed: %d record(s), modified_at %d -> %d", n, mod, h.modifiedAt())
	}
}

// What the unlock counts as paid is decided entry by entry (applyOwedLocked;
// the vault's identity at registry writes, ruled 2026-12-11). The test above
// that a record gone at the unlock stays pending holds a batch no record
// took; these two hold the batch a record took in part, and the entry whose
// record is there under another kid. No seam: nothing is parked.

// modifiedAtOf is the modified_at of a vault file's bytes, read from a copy
// beside the test so that the file at the vault's own path is not held.
func modifiedAtOf(t *testing.T, body []byte) int64 {
	t.Helper()
	beside := filepath.Join(t.TempDir(), "beside.eks")
	if err := os.WriteFile(beside, body, 0o600); err != nil {
		t.Fatal(err)
	}
	ks, err := keystore.Open(beside)
	if err != nil {
		t.Fatal(err)
	}
	defer ks.Close()
	return ks.ModifiedAt()
}

// Two receipts are owed under a lock, and the vault file put back at its path
// (the same vault) holds the record of one archive alone: the unlock pays that
// one and clears its handle, and the other is dropped and never counted as
// paid, its handle still pending. The commit is made, for the one it paid.
func TestAMixedBatchClearsOnlyThePaidHandles(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	idX := h.openArchive(t, "X")
	early := h.vaultBytes() // X's record and not yet Y's
	idY := h.openArchive(t, "Y")
	aidX, _ := parseID(idX)
	aidY, _ := parseID(idY)
	oaX, oaY := h.open(t, idX), h.open(t, idY)
	h.lockSettled()
	if v := h.add(t, idX, rootID, PolicySkip, h.src(t, "x.txt", "a commit to X under a lock")); v.Error != "" {
		t.Fatalf("the add to X: %s", v.Error)
	}
	if v := h.add(t, idY, rootID, PolicySkip, h.src(t, "y.txt", "a commit to Y under a lock")); v.Error != "" {
		t.Fatalf("the add to Y: %s", v.Error)
	}
	if !h.owedFor(aidX) || !h.owedFor(aidY) || !h.pending(oaX) || !h.pending(oaY) {
		t.Fatalf("under the lock: owed %v %v, pending %v %v", h.owedFor(aidX), h.owedFor(aidY), h.pending(oaX), h.pending(oaY))
	}
	if err := os.WriteFile(h.vault, early, 0o600); err != nil {
		t.Fatal(err)
	}
	mod := modifiedAtOf(t, early)
	h.unlockWithPassword()
	rec, held := h.recordOf(aidX)
	if !held {
		t.Fatal("the earlier file holds no record of X")
	}
	if _, held := h.recordOf(aidY); held {
		t.Fatal("the earlier file holds the record of Y")
	}
	if seq := oaX.a.Seq(); rec.LastSeq != seq || h.pending(oaX) {
		t.Fatalf("X's record at seq %d, its file at %d, pending %v", rec.LastSeq, seq, h.pending(oaX))
	}
	if !h.pending(oaY) {
		t.Fatal("a receipt for a record the vault does not hold was counted as paid beside one that was")
	}
	if h.owedFor(aidX) || h.owedFor(aidY) {
		t.Fatalf("after the unlock: owed %v %v", h.owedFor(aidX), h.owedFor(aidY))
	}
	if got := h.modifiedAt(); got == mod {
		t.Fatal("the receipt paid into X's record made no commit")
	}
}

// A receipt owed under the archive's new kid meets, at the unlock, a record
// that is there under the kid before it (the vault file's bytes from before
// the rotation, put back at its path under the lock: the same vault). It is
// dropped, as APP.md 2.3 says of a record whose kid moved, and never counted
// as paid: the handle still shows it pending, the record stands as that file
// had it, and the unlock makes no commit for it.
func TestAnOwedReceiptWhoseKidMovedAtTheUnlockStaysPending(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "A")
	aid, _ := parseID(id)
	early := h.vaultBytes() // the record under its first kid
	was, _ := h.recordOf(aid)
	opID, e := h.c.RotateKey(id)
	if e != nil {
		t.Fatal(e)
	}
	if v := h.rec.waitOp(t, opID); v.Error != "" {
		t.Fatalf("the rotation: %s", v.Error)
	}
	oa := h.open(t, id)
	h.lockSettled()
	if v := h.add(t, id, rootID, PolicySkip, h.src(t, "k.txt", "a commit under a lock")); v.Error != "" {
		t.Fatalf("the add: %s", v.Error)
	}
	if !h.owedFor(aid) || !h.pending(oa) {
		t.Fatalf("under the lock: owed %v, pending %v", h.owedFor(aid), h.pending(oa))
	}
	if err := os.WriteFile(h.vault, early, 0o600); err != nil {
		t.Fatal(err)
	}
	mod := modifiedAtOf(t, early)
	h.unlockWithPassword()
	rec, held := h.recordOf(aid)
	if !held {
		t.Fatal("the earlier file holds no record of the archive")
	}
	h.c.mu.Lock()
	kid := oa.kid
	h.c.mu.Unlock()
	if rec.CurrentKID == kid {
		t.Fatal("the earlier file holds the record under the new kid")
	}
	sameRecordFields(t, "the record under its earlier kid", was, rec)
	if !h.pending(oa) {
		t.Fatal("a receipt for a record whose kid moved was counted as paid")
	}
	if h.owedFor(aid) {
		t.Fatal("the receipt for a record whose kid moved is still owed")
	}
	if got := h.modifiedAt(); got != mod {
		t.Fatalf("an empty commit moved modified_at from %d to %d", mod, got)
	}
}
