package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/archive"
	"github.com/dreamxwarden01/enfold/internal/format"
)

// An archive's close off the mutex (ruled 2026-12-10, after the record of
// the selection's races, ruling R4): no hold of the state mutex waits for a
// read in flight. A read that does not return — a preview on a share that
// died — is stood in for by archive.SetReadHook, which holds the call where
// such a read stands: admitted, inside the Reader's own mutex.

// holdOneRead holds the first Read or Seek that enters after it is set, under
// that Reader's mutex, until release is called; entered is closed when the
// call is held. Cleanup releases and restores, and runs before the harness's
// Close because it is registered after it.
func holdOneRead(t *testing.T) (entered <-chan struct{}, release func()) {
	t.Helper()
	var claimed atomic.Bool
	in, out := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release = func() { once.Do(func() { close(out) }) }
	restore := archive.SetReadHook(func([16]byte, bool) {
		if claimed.CompareAndSwap(false, true) {
			close(in)
			<-out
		}
	})
	t.Cleanup(func() {
		release()
		restore()
	})
	return in, release
}

// answers fails the test unless f returns within a second.
func answers(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("%s did not answer within a second", what)
	}
}

// previewHeld starts a PreviewText of the file on a goroutine of its own and
// returns once its first read is held; the channel it returns is closed when
// the call has returned, whatever it answered.
func (h *harness) previewHeld(t *testing.T, id, fileID string, entered <-chan struct{}) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.c.PreviewText(id, fileID, 0)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the preview's read never began")
	}
	return done
}

// releaseAndAwaitGone is the end every test that stalls a read registers:
// the read is let go and the test returns only once the handle is closed,
// so that nothing of it outlives the test.
func releaseAndAwaitGone(t *testing.T, release func(), oa *openArchive) {
	t.Helper()
	release()
	select {
	case <-oa.gone:
	case <-time.After(5 * time.Second):
		t.Error("the handle was not closed once its read was let go")
	}
}

// within fails the test unless ch is closed within five seconds.
func within(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not happen", what)
	}
}

// goingOf is the detached handle of the archive, nil when there is none.
func (h *harness) goingOf(id string) *openArchive {
	aid, _ := parseID(id)
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	return h.c.going[aid]
}

// isGone reports whether the handle's gone channel is closed.
func isGone(oa *openArchive) bool {
	select {
	case <-oa.gone:
		return true
	default:
		return false
	}
}

// awaitArchiveMutexHeld returns once a call that needs the archive's own
// mutex has waited for it for 100 ms: what holds it that long is a Close
// waiting for the read in flight. A probe that did wait returns when the
// mutex is let go.
func awaitArchiveMutexHeld(t *testing.T, a *archive.Archive) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		probe := make(chan struct{})
		go func() {
			a.Seq()
			close(probe)
		}()
		select {
		case <-probe:
		case <-time.After(100 * time.Millisecond):
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("nothing came to hold the archive's mutex")
		}
		time.Sleep(time.Millisecond)
	}
}

// awaitStackWith returns once one goroutine's stack holds every one of the
// frames: where no seam can stand, a call that has come to a mutex and waits
// there says so in its own stack.
func awaitStackWith(t *testing.T, frames ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		for _, g := range strings.Split(string(buf[:n]), "\n\n") {
			all := true
			for _, f := range frames {
				if !strings.Contains(g, f) {
					all = false
					break
				}
			}
			if all {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no goroutine came to %v", frames)
		}
		time.Sleep(time.Millisecond)
	}
}

// parkKill parks the first kill of a's Readers — Close's or DropReaders' —
// where it stands with the archive's mutex held and no Reader killed yet
// (archive.SetKillHook), so that what a Reader answers meanwhile is the
// cut's answer alone, never a kill that reached it first. parked is closed
// when the kill stands there. Cleanup lets it go and restores the hook; it
// runs before the cleanups registered earlier, a stalled read's release
// among them.
func parkKill(t *testing.T, a *archive.Archive) (parked <-chan struct{}, resume func()) {
	t.Helper()
	var claimed atomic.Bool
	in, out := make(chan struct{}), make(chan struct{})
	var once sync.Once
	resume = func() { once.Do(func() { close(out) }) }
	restore := archive.SetKillHook(func(k *archive.Archive) {
		if k == a && claimed.CompareAndSwap(false, true) {
			close(in)
			<-out
		}
	})
	t.Cleanup(func() {
		resume()
		restore()
	})
	return in, resume
}

// holdArchiveMutex has a goroutine that holds no lock of the core take a's
// own mutex and keep it — a DropReaders parked at its kills, where one that
// waits for a stalled read stands — and returns once it has. free lets it
// go; cleanup lets it go and waits for the DropReaders to return.
func holdArchiveMutex(t *testing.T, a *archive.Archive) (free func()) {
	t.Helper()
	parked, resume := parkKill(t, a)
	dropped := make(chan struct{})
	go func() {
		defer close(dropped)
		a.DropReaders()
	}()
	t.Cleanup(func() {
		resume()
		select {
		case <-dropped:
		case <-time.After(5 * time.Second):
			t.Error("the DropReaders that held the archive's mutex never returned")
		}
	})
	within(t, parked, "the archive's mutex held")
	return resume
}

// parkAtView parks the first commit's end at site in the takingView seam:
// its archive work done, its view not yet taken, the handle's turn held. The
// handle is sent on parked once the end stands there. Set it before the end
// can run: the seam is read without a lock. Cleanup lets the end go.
func (h *harness) parkAtView(t *testing.T, site string) (parked <-chan *openArchive, resume func()) {
	t.Helper()
	var claimed atomic.Bool
	in, out := make(chan *openArchive, 1), make(chan struct{})
	var once sync.Once
	resume = func() { once.Do(func() { close(out) }) }
	h.c.seams.takingView = func(oa *openArchive, at string) {
		if at == site && claimed.CompareAndSwap(false, true) {
			in <- oa
			<-out
		}
	}
	t.Cleanup(resume)
	return in, resume
}

// takesItsViewOffTheMutex is rule 4 at one commit's end (an archive's close
// off the mutex, ruled 2026-12-10, part 2). Parked at its view, the end
// holds no state mutex, so the core answers. The archive's own mutex is then
// taken by a goroutine that holds no lock of the core, and the end, let go,
// comes to that mutex — its own stack says so, with every one of frames —
// with the state mutex still free, so the core answers again. It returns the
// handle and free, which lets the archive's mutex go; the caller asserts
// what has not returned yet before it calls free.
func (h *harness) takesItsViewOffTheMutex(t *testing.T, parked <-chan *openArchive, resume func(), frames ...string) (*openArchive, func()) {
	t.Helper()
	var oa *openArchive
	select {
	case oa = <-parked:
	case <-time.After(10 * time.Second):
		t.Fatal("the end never came to its view")
	}
	answers(t, "Status, with the end parked at its view", func() { h.c.Status() })
	free := holdArchiveMutex(t, oa.a)
	resume()
	awaitStackWith(t, frames...)
	answers(t, "Status, with the end at the archive's mutex", func() { h.c.Status() })
	return oa, free
}

// The audit's finding (DECISIONS.md 2026-12-10, R4): another vault unlocked
// at the path, while a preview's read of the previous vault's archive is in
// flight. The publication's hold cuts the handle and lets it go off the
// mutex: the unlock ends, every other body of that handle refuses at once,
// the core answers, and the handle is closed the moment the read returns.
// The setup is TestAnUnlockOfAnotherVaultAtThePathResets's, with a file.
func TestAnUnlockOfAnotherVaultNeverWaitsForAReadInFlight(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "the previous vault's plaintext"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	h.c.Lock()
	h.settleLock()

	oa := h.open(t, id)
	fid, _ := parseID(fileID)
	kept, err := oa.a.OpenReader(fid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { kept.Close() })
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	b := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, b, "the password of b")
	bytesB, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.vault, bytesB, 0o600); err != nil {
		t.Fatal(err)
	}
	// letGo's Close is parked before its kills, so that the kept reader's
	// answer below is the cut's (closeOrDetachLocked's StopReads), never the
	// teardown's kill reaching it first.
	killing, resumeKill := parkKill(t, oa.a)
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodPassword); e != nil {
		t.Fatal(e)
	}
	p := h.rec.waitCeremony(t, StepPassword, true)
	if e := h.c.SubmitSecret("password", p.PromptID, "the password of b"); e != nil {
		t.Fatal(e)
	}
	h.rec.waitCeremony(t, StepDone, false)
	h.rec.waitState(t, StateUnlocked)
	within(t, killing, "letGo's close at its kills")

	aid, _ := parseID(id)
	stands := func(what string) {
		t.Helper()
		h.c.mu.Lock()
		open, going := len(h.c.archives), h.c.going[aid]
		h.c.mu.Unlock()
		if open != 0 {
			t.Fatalf("%s: A's archive is still open under B: %d", what, open)
		}
		if going != oa {
			t.Fatalf("%s: A's handle is not the one being let go: %p", what, going)
		}
		if isGone(oa) {
			t.Fatalf("%s: A's handle was closed with its read in flight", what)
		}
	}
	stands("after the unlock")
	var readErr error
	answers(t, "a kept reader's read", func() { _, readErr = kept.Read(make([]byte, 16)) })
	if !errors.Is(readErr, archive.ErrClosed) {
		t.Fatalf("a body of the previous vault's archive after the unlock: %v", readErr)
	}
	resumeKill()
	answers(t, "a second publication's close", func() {
		h.c.mu.Lock()
		h.c.otherVaultLocked()
		h.c.mu.Unlock()
	})
	stands("after a second publication")
	answers(t, "Status", func() { h.c.Status() })
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	select {
	case <-oa.gone:
	case <-time.After(time.Second):
		t.Fatal("the handle was not closed within a second of its read's return")
	}
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
	within(t, done, "the held preview's return")
}

// An Open of an archive whose handle is being let go waits for it, as one
// waits for a handle the kill switch is closing, and then opens afresh; a
// Delete meanwhile is archive.busy, since the file and its path are held.
func TestAnOpenWaitsForAHandleBeingLetGoAndADeleteIsBusy(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Read")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	answers(t, "the publication's close", func() {
		h.c.mu.Lock()
		h.c.otherVaultLocked()
		h.c.mu.Unlock()
	})
	opened := make(chan *Error, 1)
	go func() {
		_, e := h.c.OpenArchive(id)
		opened <- e
	}()
	select {
	case e := <-opened:
		t.Fatalf("an Open answered while the handle was still being let go: %v", e)
	case <-time.After(200 * time.Millisecond):
	}
	var del *Error
	answers(t, "Delete", func() { del = h.c.DeleteArchive(id, true) })
	if !isCode(del, CodeArchiveBusy) {
		t.Fatalf("a Delete of an archive being let go: %v", del)
	}
	// The Delete's answer also comes from the held file (deleteArchiveFile);
	// a Forget never touches the file, so it is the record check's alone
	// (busyForRecordLocked).
	var forgot *Error
	answers(t, "Forget", func() { forgot = h.c.ForgetArchive(id) })
	if !isCode(forgot, CodeArchiveBusy) {
		t.Fatalf("a Forget of an archive being let go: %v", forgot)
	}
	answers(t, "Status", func() { h.c.Status() })

	release()
	select {
	case e := <-opened:
		if e != nil {
			t.Fatalf("the Open after the handle went: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the Open did not return once the handle was let go")
	}
	if !isGone(oa) {
		t.Fatal("the Open returned before the old handle was closed")
	}
	if h.open(t, id) == oa {
		t.Fatal("the Open took over the handle that was being let go")
	}
	within(t, done, "the held preview's return")
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// The exit keeps its budget with a read in flight (APP.md §5): the handle is
// cut and let go, the vault is locked, and a read that outlives the budget
// leaves its handle to the end of the process, said once and not waited for
// again by the next ResolveForShutdown of the same exit.
func TestTheExitKeepsItsBudgetWithAReadInFlight(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Read")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	h.planned(t, id)
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	ended := make(chan struct{})
	go func() {
		h.c.ResolveForShutdown(300 * time.Millisecond)
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the exit did not end within its budget")
	}
	if st := h.status(); st.State != StateLocked {
		t.Fatalf("the exit did not lock: %s", st.State)
	}
	aid, _ := parseID(id)
	h.c.mu.Lock()
	going, left := h.c.going[aid], oa.left
	h.c.mu.Unlock()
	if going != oa || !left {
		t.Fatalf("the handle the exit left: going %p (want %p), left %v", going, oa, left)
	}
	if !h.logged("left to the end of the process") {
		t.Fatal("the exit did not say it left a handle to the end of the process")
	}
	again := make(chan struct{})
	go func() {
		h.c.ResolveForShutdown(300 * time.Millisecond)
		close(again)
	}()
	select {
	case <-again:
	case <-time.After(150 * time.Millisecond):
		t.Fatal("a second ResolveForShutdown waited again for a handle already left")
	}
	h.settleLock()
	n := len(h.rec.snapshot())

	release()
	within(t, oa.gone, "the left handle's close")
	within(t, done, "the held preview's return")
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
	if m := len(h.rec.snapshot()); m != n {
		t.Fatalf("%d event(s) emitted after the exit for a handle let go", m-n)
	}
}

// A handle the exit detaches whose reader ends at once is waited for: the
// exit returns with the handle closed, so that Close still means the file
// is shut. The count with no Reader is holdReader's.
func TestTheExitWaitsForAHandleWhoseReaderEnds(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Counted")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	oa := h.holdReader(t, id)

	answers(t, "the exit", func() { h.c.ResolveForShutdown(3 * time.Second) })
	if !isGone(oa) {
		t.Fatal("the exit returned before the handle was closed")
	}
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
	if h.isHeld(id) {
		t.Fatal("the archive is still held after the exit")
	}
}

// The kill switch cuts every body of the handle at once, the ones behind a
// stalled read included (APP.md §2.3, §4): DropReaders reaches them one by
// one and waits at the stalled one, so StopReads, in the hold that marks
// the handle closing, is what ends the rest. DropReaders is parked before
// its first kill while the kept bodies are read, so that their answer is the
// cut's and never depends on the order it would have reached them in. The
// core answers meanwhile and Close returns once the read does.
func TestAForceCloseCutsEveryBodyBehindAStalledOne(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Killed")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	fid, _ := parseID(fileID)
	var kept []*archive.Reader
	t.Cleanup(func() {
		for _, r := range kept {
			r.Close()
		}
	})
	for range 8 {
		r, err := oa.a.OpenReader(fid)
		if err != nil {
			t.Fatal(err)
		}
		kept = append(kept, r)
	}
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)
	killing, resumeKill := parkKill(t, oa.a)

	closed := make(chan *Error, 1)
	go func() { closed <- h.c.CloseArchive(id) }()
	within(t, killing, "the kill switch's DropReaders at its kills")
	h.c.mu.Lock()
	closing := oa.state == "closing"
	h.c.mu.Unlock()
	if !closing {
		t.Fatal("the kill switch came to its kills before it marked the handle closing")
	}
	for i, r := range kept {
		var err error
		answers(t, "a kept reader's read", func() { _, err = r.Read(make([]byte, 16)) })
		if !errors.Is(err, archive.ErrClosed) {
			t.Fatalf("body %d behind the stalled read after the kill switch: %v", i+1, err)
		}
	}
	resumeKill()
	answers(t, "Status", func() { h.c.Status() })
	select {
	case e := <-closed:
		t.Fatalf("Close returned with a read in flight: %v", e)
	default:
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	select {
	case e := <-closed:
		if e != nil {
			t.Fatalf("close: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return once the read had")
	}
	if h.isHeld(id) {
		t.Fatal("the archive is still held after the kill switch")
	}
	within(t, done, "the held preview's return")
}

// A compaction that fails under a read it could not see — an extract's file
// whose read began after the drain: a Reader the count does not hold — ends
// with the handle closed, and the close that waits for that read waits with
// the state mutex free.
func TestACompactionThatFailsUnderAReadLeavesTheMutexFree(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Compacted")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "an extracted file"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	fid, _ := parseID(fileID)
	r, err := oa.a.OpenReader(fid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	read := make(chan error, 1)
	go func() {
		_, err := r.Read(make([]byte, 1024))
		read <- err
	}()
	within(t, entered, "the uncounted read's start")

	opID, e := h.c.Compact(id)
	if e != nil {
		t.Fatalf("compact: %v", e)
	}
	// The compaction's close of the handle is waiting for the read.
	awaitArchiveMutexHeld(t, oa.a)
	answers(t, "Status", func() { h.c.Status() })
	h.c.mu.Lock()
	o := h.c.ops[opID]
	finished := o != nil && o.finished
	h.c.mu.Unlock()
	if finished {
		t.Fatal("the compaction finished with the read still in flight")
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	if v := h.rec.waitOp(t, opID); v.Error == "" {
		t.Fatalf("the compaction under a read succeeded: %+v", v)
	}
	if h.isHeld(id) {
		t.Fatal("the failed compaction left the archive open")
	}
	if !isGone(oa) {
		t.Fatal("the failed compaction's handle was not closed")
	}
	select {
	case err := <-read:
		if err != nil {
			t.Fatalf("the held read: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the held read never returned")
	}
}

// Part 2 of an archive's close off the mutex: the view a commit ends with is
// taken from the archive before the state mutex, so no hold of it waits for
// the archive's own mutex. That mutex can be held across a read in flight by
// a goroutine that holds no lock of the core — the kill switch's DropReaders
// waits there for a stalled read — and a commit that ends meanwhile must not
// take the state mutex with it. The end is parked at its view (the
// takingView seam), so the test needs no race to be won; the tests after
// this one hold the same rule at the other ends.
func TestACommitsEndNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Committed")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	oa := h.open(t, id)
	parked, resume := h.parkAtView(t, "publish")

	// A folder's commit, parked at its view: published in the file, its
	// view not yet taken.
	oa.opMu.Lock()
	tx, e := h.c.beginOp(oa, nil)
	if e != nil {
		oa.opMu.Unlock()
		t.Fatal(e)
	}
	if _, err := tx.tx.AddDir(format.RootID, "after", 1); err != nil {
		tx.end()
		oa.opMu.Unlock()
		t.Fatal(err)
	}
	committed := make(chan *Error, 1)
	go func() {
		defer oa.opMu.Unlock()
		defer tx.end()
		committed <- tx.commit(context.Background())
	}()
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*opTx).publish", "(*Core).takeView", "(*Archive).Files")
	select {
	case e := <-committed:
		t.Fatalf("the commit returned with the archive's mutex held: %v", e)
	default:
	}

	free()
	select {
	case e := <-committed:
		if e != nil {
			t.Fatalf("the commit: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the commit did not return once the archive's mutex was let go")
	}
	h.row(t, id, rootID, "after")
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// An abort's end takes the view it reinstalls before the state mutex, as a
// commit's does (opTx.abort): the transaction is aborted, the view taken
// with the state mutex free, and nothing of the transaction is in it.
func TestAnAbortsEndNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Aborted")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	oa := h.open(t, id)
	h.c.mu.Lock()
	records := oa.records
	h.c.mu.Unlock()
	parked, resume := h.parkAtView(t, "abort")

	oa.opMu.Lock()
	tx, e := h.c.beginOp(oa, nil)
	if e != nil {
		oa.opMu.Unlock()
		t.Fatal(e)
	}
	if _, err := tx.tx.AddDir(format.RootID, "never", 1); err != nil {
		tx.end()
		oa.opMu.Unlock()
		t.Fatal(err)
	}
	aborted := make(chan struct{})
	go func() {
		defer close(aborted)
		defer oa.opMu.Unlock()
		tx.end() // not committed: the guard aborts
	}()
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*opTx).abort", "(*Core).takeView", "(*Archive).Files")
	select {
	case <-aborted:
		t.Fatal("the abort returned with the archive's mutex held")
	default:
	}

	free()
	within(t, aborted, "the abort's return once the archive's mutex was let go")
	h.c.mu.Lock()
	after := oa.records
	h.c.mu.Unlock()
	if after != records {
		t.Fatalf("the aborted folder is in the view: %d records, %d before", after, records)
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// A reclaim's commit ends as every commit does (reclaimCommitted): its view
// is taken before the state mutex. The run is parked at the view of its
// first commit, which has moved a file into the hole.
func TestAReclaimsCommitNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	h.lowerRule(smallRule)
	parked, resume := h.parkAtView(t, "reclaimCommitted")

	h.rec.reset()
	id, stay, _ := h.holed(t, "Reclaimed", 1<<20, 300<<10, 300<<10)
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*Core).reclaimCommitted", "(*Core).takeView", "(*Archive).Files")
	if !h.reclaimRunning() {
		t.Fatal("the reclaim finished with the archive's mutex held")
	}

	free()
	if o := h.waitReclaim(t); o.Error != "" {
		t.Fatalf("the reclaim: %+v", o)
	}
	h.extractsAll(t, id, stay)
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// A reclaim's commit that failed and was aborted reinstalls the view it
// left, taken before the state mutex (reclaimFailed). The failure is made
// as the run makes it, with the handle's turn held: the bookkeeping needs no
// run, and a move that fails on demand has no seam.
func TestAReclaimsFailureNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Failed")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	oa := h.open(t, id)
	parked, resume := h.parkAtView(t, "reclaimFailed")

	failed := make(chan error, 1)
	go func() {
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		failed <- h.c.reclaimFailed(oa, errors.New("a move that did not land"))
	}()
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*Core).reclaimFailed", "(*Core).takeView", "(*Archive).Files")
	select {
	case err := <-failed:
		t.Fatalf("the failure's end returned with the archive's mutex held: %v", err)
	default:
	}

	free()
	select {
	case err := <-failed:
		if !errors.Is(err, errReclaimIncomplete) {
			t.Fatalf("the failure's end: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the failure's end did not return once the archive's mutex was let go")
	}
	h.c.mu.Lock()
	state := oa.state
	h.c.mu.Unlock()
	if state != "open" {
		t.Fatalf("an aborted reclaim's handle is in state %q", state)
	}
	h.row(t, id, rootID, "a.txt")
}

// A re-key of the archive ends with the view taken before the state mutex
// (RotateKey): the rotation is in the file, the handle's figures not yet.
func TestARotationsEndNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Rotated")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	parked, resume := h.parkAtView(t, "rotate")

	opID, e := h.c.RotateKey(id)
	if e != nil {
		t.Fatalf("rotate: %v", e)
	}
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*Core).RotateKey", "(*Core).takeView", "(*Archive).Files")
	h.c.mu.Lock()
	o := h.c.ops[opID]
	finished := o != nil && o.finished
	h.c.mu.Unlock()
	if finished {
		t.Fatal("the rotation finished with the archive's mutex held")
	}

	free()
	if v := h.rec.waitOp(t, opID); v.Error != "" {
		t.Fatalf("the rotation: %+v", v)
	}
	h.row(t, id, rootID, "a.txt")
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// A verify reads the file's figures it records before the state mutex
// (verifiedFigures): the hash is made, the registry not yet written.
func TestAVerifysEndNeverHoldsTheMutexForTheArchive(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Verified")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	parked, resume := h.parkAtView(t, "verify")

	opID, e := h.c.Verify(id)
	if e != nil {
		t.Fatalf("verify: %v", e)
	}
	_, free := h.takesItsViewOffTheMutex(t, parked, resume, "(*Core).verifiedFigures", "(*Archive).Seq")
	h.c.mu.Lock()
	o := h.c.ops[opID]
	finished := o != nil && o.finished
	h.c.mu.Unlock()
	if finished {
		t.Fatal("the verify finished with the archive's mutex held")
	}

	free()
	if v := h.rec.waitOp(t, opID); v.Error != "" {
		t.Fatalf("the verify: %+v", v)
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// letGo hands the handle's turn back once the handle is closed, and only
// then (the audit's rule: a lock handed to another goroutine is unlocked by
// exactly that goroutine): an operation that took the handle before it was
// detached and waits for its turn gets it, and begins nothing.
func TestLetGoGivesTheTurnBackOnceTheHandleIsClosed(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Turn")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	answers(t, "the publication's close", func() {
		h.c.mu.Lock()
		h.c.otherVaultLocked()
		h.c.mu.Unlock()
	})
	turned := make(chan struct{})
	go func() {
		oa.opMu.Lock()
		oa.opMu.Unlock()
		close(turned)
	}()
	select {
	case <-turned:
		t.Fatal("the turn of a handle being let go was given before its close")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	within(t, oa.gone, "the handle's close")
	within(t, turned, "the turn given back after the close")
	within(t, done, "the held preview's return")
}

// The exit locks before it waits for a handle being let go (APP.md §5): the
// vault's keys never wait for an archive's reader.
func TestTheExitLocksBeforeItWaitsForAHandleBeingLetGo(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Order")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	h.planned(t, id)
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	ended := make(chan struct{})
	go func() {
		h.c.ResolveForShutdown(10 * time.Second)
		close(ended)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for h.status().State != StateLocked {
		if time.Now().After(deadline) {
			t.Fatal("the exit did not lock while it waited for a reader")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-ended:
		t.Fatal("the exit ended with the read still in flight")
	default:
	}
	release()
	within(t, ended, "the exit's end once the read returned")
	within(t, done, "the held preview's return")
}
