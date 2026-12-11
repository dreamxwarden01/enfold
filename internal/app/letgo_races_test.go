package app

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/archive"
)

// The interleavings of an archive's close off the mutex (ruled 2026-12-10)
// that its review forced and the tests of letgo_test.go do not: a handle the
// kill switch and a publication both reach, openers and operations that meet
// a handle being let go, bodies cut by a publication, and closes of every
// kind raced against readers. They use letgo_test.go's helpers and the same
// seam, archive.SetReadHook.

// awaitQueuedOn returns once a goroutine running the frame stands in a
// mutex's slow path and not under any of the frames in not: a call that has
// come to a lock and waits there says so in its own stack.
func awaitQueuedOn(t *testing.T, frame string, not ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
	stacks:
		for _, g := range strings.Split(string(buf[:n]), "\n\n") {
			if !strings.Contains(g, frame) || !strings.Contains(g, "lockSlow") {
				continue
			}
			for _, f := range not {
				if strings.Contains(g, f) {
					continue stacks
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no goroutine came to wait for a mutex under %s", frame)
		}
		time.Sleep(time.Millisecond)
	}
}

// publish makes the close another vault's publication makes, in a hold of
// the state mutex of its own, and fails the test if that hold waits.
func (h *harness) publish(t *testing.T) {
	t.Helper()
	answers(t, "the publication's close", func() {
		h.c.mu.Lock()
		h.c.otherVaultLocked()
		h.c.mu.Unlock()
	})
}

// awaitClosing returns once the kill switch has marked the handle closing.
func (h *harness) awaitClosing(t *testing.T, oa *openArchive) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.c.mu.Lock()
		closing := oa.state == "closing"
		h.c.mu.Unlock()
		if closing {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the kill switch never marked the handle closing")
		}
		time.Sleep(time.Millisecond)
	}
}

// A handle the kill switch has marked closing, and whose turn it has not
// taken yet because its DropReaders waits for a read in flight, is still in
// the archives when another vault is published: the publication's TryLock
// wins, the handle is detached and letGo closes it. The kill switch then
// finds the handle closed by someone who held its turn, closes nothing a
// second time, and returns once the handle is gone. A second close of gone
// would panic here.
func TestAKillSwitchsHandleTakenByAPublicationIsClosedOnce(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Taken")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a body"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	closed := make(chan *Error, 1)
	go func() { closed <- h.c.CloseArchive(id) }()
	h.awaitClosing(t, oa)
	// The kill switch stands in DropReaders: the archive's mutex held, the
	// handle's turn not taken.
	awaitArchiveMutexHeld(t, oa.a)

	h.publish(t)
	aid, _ := parseID(id)
	h.c.mu.Lock()
	open, going := h.c.archives[aid], h.c.going[aid]
	h.c.mu.Unlock()
	if open != nil || going != oa {
		t.Fatalf("after the publication: open %p, going %p (want nil, %p)", open, going, oa)
	}
	if isGone(oa) {
		t.Fatal("the handle was closed with its read in flight")
	}
	answers(t, "Status", func() { h.c.Status() })
	// The archive is not open any more: a second Close says so at once.
	var again *Error
	answers(t, "a second Close", func() { again = h.c.CloseArchive(id) })
	if !isCode(again, CodeArchiveNotOpen) {
		t.Fatalf("a Close of an archive being let go: %v", again)
	}
	select {
	case e := <-closed:
		t.Fatalf("the kill switch returned with the read in flight: %v", e)
	default:
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	select {
	case e := <-closed:
		if e != nil {
			t.Fatalf("the kill switch: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the kill switch did not return once the read had")
	}
	if !isGone(oa) {
		t.Fatal("the kill switch returned before the handle was closed")
	}
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
	if h.isHeld(id) {
		t.Fatal("the archive is still held")
	}
	// The turn was given back exactly once: it can be taken and let go.
	if !oa.opMu.TryLock() {
		t.Fatal("the closed handle's turn is still held")
	}
	oa.opMu.Unlock()
	within(t, done, "the held preview's return")
}

// OpenPath's wait for a handle being let go (archives.go openPathFor), as
// OpenArchive's: it stands before the reservation and before last_path can
// move, and the whole question is asked again after it; then it opens
// afresh. The reader that was held ends after the fresh open, and its
// release must leave the new handle alone.
func TestAnOpenPathWaitsForAHandleBeingLetGo(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, path := h.newArchive("Path")
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	h.publish(t)
	// A Forget is refused as a Delete is: the predicate is one.
	var forgot *Error
	answers(t, "Forget", func() { forgot = h.c.ForgetArchive(id) })
	if !isCode(forgot, CodeArchiveBusy) {
		t.Fatalf("a Forget of an archive being let go: %v", forgot)
	}
	var redecided sync.Once
	asked := make(chan struct{})
	h.c.seams.redeciding = func() { redecided.Do(func() { close(asked) }) }
	type answer struct {
		r OpenPathResult
		e *Error
	}
	opened := make(chan answer, 1)
	go func() {
		r, e := h.c.OpenPath(filepath.Clean(path))
		opened <- answer{r, e}
	}()
	select {
	case a := <-opened:
		t.Fatalf("an OpenPath answered while the handle was still being let go: %+v %v", a.r, a.e)
	case <-asked:
		t.Fatal("OpenPath asked again before the handle was gone")
	case <-time.After(200 * time.Millisecond):
	}
	aid, _ := parseID(id)
	h.c.mu.Lock()
	reserved := h.c.opening[aid] != nil
	h.c.mu.Unlock()
	if reserved {
		t.Fatal("OpenPath reserved the archive before the handle being let go was gone")
	}
	answers(t, "Status", func() { h.c.Status() })

	release()
	select {
	case a := <-opened:
		if a.e != nil || a.r.ArchiveID != id || a.r.Relocated {
			t.Fatalf("the OpenPath after the handle went: %+v %v", a.r, a.e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OpenPath did not return once the handle was let go")
	}
	if !isGone(oa) {
		t.Fatal("OpenPath returned before the old handle was closed")
	}
	select {
	case <-asked:
	default:
		t.Fatal("OpenPath did not ask the whole question again after its wait")
	}
	fresh := h.open(t, id)
	if fresh == oa {
		t.Fatal("OpenPath took over the handle that was being let go")
	}
	// The body that was held ends on the old handle, and its release is
	// the old handle's: the fresh one stays open, mounted, with no reader.
	within(t, done, "the held preview's return")
	h.c.mu.Lock()
	still, mounted, readers, old := h.c.archives[aid], fresh.mounted, fresh.readers, oa.readers
	h.c.mu.Unlock()
	if still != fresh || !mounted || readers != 0 {
		t.Fatalf("the fresh handle after the old body's end: installed %v, mounted %v, readers %d", still == fresh, mounted, readers)
	}
	if old != 0 {
		t.Fatalf("the old handle still counts %d reader(s)", old)
	}
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
}

// The exit waits for a handle an earlier publication let go, within its
// budget and once (shutdown.go awaitGoing: "and any an earlier publication
// did"), while a handle it detaches itself whose reader has ended is closed
// when it returns.
func TestTheExitKeepsItsBudgetForAHandleAPublicationLetGo(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Stalled")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)
	h.publish(t)
	if h.goingOf(id) != oa {
		t.Fatal("the publication did not let the handle go")
	}
	// A second archive, opened after the publication, with a count and no
	// Reader: the exit detaches it and it is closed at once.
	other := h.openArchive(t, "Counted")
	h.planned(t, other)
	counted := h.holdReader(t, other)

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
	within(t, counted.gone, "the close of the handle nothing read")
	h.c.mu.Lock()
	n, left := len(h.c.going), oa.left
	h.c.mu.Unlock()
	if n != 1 || h.goingOf(id) != oa || !left {
		t.Fatalf("after the exit: %d handle(s) being let go, left %v", n, left)
	}
	if !h.logged("left to the end of the process") {
		t.Fatal("the exit did not say it left a handle to the end of the process")
	}
	answers(t, "a second exit", func() { h.c.ResolveForShutdown(10 * time.Second) })

	release()
	within(t, oa.gone, "the left handle's close")
	within(t, done, "the held preview's return")
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
}

// An operation that took the handle before another vault was published,
// and stands queued for the handle's turn when the publication's TryLock
// wins it, gets the turn only once the handle is closed, begins nothing and
// answers archive.not_open: nothing of the previous vault's archive is
// written under the vault that follows. The turn the test holds stands for
// the operation that was ending; closeOrDetachLocked is called as the
// publication's hold calls it once its TryLock has succeeded.
func TestAnOperationQueuedOnADetachedHandleBeginsNothing(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Queued")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	seq := oa.a.Seq()
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	oa.opMu.Lock()
	renamed := make(chan *Error, 1)
	go func() { renamed <- h.c.RenameRecord(id, fileID, "b.txt") }()
	awaitQueuedOn(t, "(*Core).RenameRecord", "findArchive", "settleArchive")
	h.c.mu.Lock()
	handed := h.c.closeOrDetachLocked(oa)
	h.c.mu.Unlock()
	if !handed {
		oa.opMu.Unlock()
		t.Fatal("a handle something reads was closed under the mutex")
	}
	answers(t, "Status", func() { h.c.Status() })
	select {
	case e := <-renamed:
		t.Fatalf("the rename got the handle's turn before the handle was closed: %v", e)
	case <-time.After(100 * time.Millisecond):
	}

	release()
	select {
	case e := <-renamed:
		if !isCode(e, CodeArchiveNotOpen) {
			t.Fatalf("the rename on a handle that was let go: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the rename never got the handle's turn")
	}
	if !isGone(oa) {
		t.Fatal("the rename got the turn before the handle was gone")
	}
	within(t, done, "the held preview's return")
	// Nothing was committed: the file is at the sequence it had, under the
	// name it had.
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the open after the handle went: %v", e)
	}
	if got := h.open(t, id).a.Seq(); got != seq {
		t.Fatalf("the file moved from seq %d to %d under a handle that was let go", seq, got)
	}
	h.row(t, id, rootID, "a.txt")
}

// PreviewText counts its reader in a second hold that does not look at the
// handle again (the specification's 2.4): a count that lands on a handle
// already detached opens nothing, serves nothing and holds no lock of the
// core while it waits for the archive's own; its release is the old
// handle's alone. The count below is made as that second hold makes it.
func TestAReaderCountedOnADetachedHandleOpensNothing(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Stale")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "the previous vault's plaintext"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)
	h.publish(t)

	fid, _ := parseID(fileID)
	h.c.mu.Lock()
	oa.readers++
	h.c.mu.Unlock()
	stale := make(chan error, 1)
	go func() {
		r, err := oa.a.OpenReader(fid)
		if r != nil {
			r.Close()
		}
		h.c.releaseReader(oa)
		stale <- err
	}()
	answers(t, "Status", func() { h.c.Status() })
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	select {
	case err := <-stale:
		if !errors.Is(err, archive.ErrClosed) {
			t.Fatalf("a reader opened on a handle that was let go: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stale reader's open never returned")
	}
	within(t, oa.gone, "the handle's close")
	within(t, done, "the held preview's return")
	h.c.mu.Lock()
	readers := oa.readers
	h.c.mu.Unlock()
	if readers != 0 {
		t.Fatalf("the old handle still counts %d reader(s)", readers)
	}
}

// An extraction's file whose read is in flight when another vault is
// published (an extraction takes no turn on the handle, so the
// publication's TryLock wins): the handle is cut and let go, the read in
// flight is the last thing the previous vault's archive gives, that file
// and every file after it fail, and nothing of them is left at the
// destination. The files are larger than one read, so the cut falls inside
// the first.
func TestAnExtractionCutByAPublicationLeavesNothingBehind(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Extracted")
	body := strings.Repeat("the previous vault's plaintext, line after line. ", 1<<15)
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", body), h.src(t, "b.txt", body))
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	out := outDir(t)
	opID, e := h.c.Extract(id, []string{rootID}, out, ExtractSkip, nil)
	if e != nil {
		t.Fatalf("extract: %v", e)
	}
	within(t, entered, "the extraction's first read")

	h.publish(t)
	if h.goingOf(id) != oa || h.isHeld(id) {
		t.Fatal("the publication did not let the handle an extraction reads go")
	}
	answers(t, "Status", func() { h.c.Status() })
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })

	release()
	v := h.rec.waitOp(t, opID)
	if len(v.Results) != 2 {
		t.Fatalf("the extraction's outcomes: %+v", v.Results)
	}
	for _, r := range v.Results {
		if r.Outcome != "failed" {
			t.Fatalf("a file of the previous vault's archive after the publication: %+v", r)
		}
	}
	within(t, oa.gone, "the handle's close")
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			t.Errorf("left at the destination: %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The preview transport's own body (preview.go serveFile), held in the seek
// http.ServeContent begins with, when another vault is published: the
// handler's count is what lets the handle go, the call in flight is the
// last the handler gets, the response carries nothing of the file, and the
// token is dead for the request after it.
func TestATransportBodyCutByAPublicationCarriesNothing(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Streamed")
	const plaintext = "the previous vault's plaintext"
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", plaintext))
	url, e := h.c.PreviewURL(id, h.row(t, id, rootID, "a.txt").ID)
	if e != nil {
		t.Fatal(e)
	}
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	type answer struct {
		status int
		body   []byte
		err    error
	}
	got := make(chan answer, 1)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			got <- answer{err: err}
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		got <- answer{status: resp.StatusCode, body: body}
	}()
	within(t, entered, "the body's first call")

	h.publish(t)
	if h.goingOf(id) != oa || h.isHeld(id) {
		t.Fatal("the publication did not let the handle a body reads go")
	}
	answers(t, "Status", func() { h.c.Status() })
	select {
	case a := <-got:
		t.Fatalf("the body ended with its call in flight: %+v", a)
	default:
	}

	release()
	select {
	case a := <-got:
		if a.err == nil && (a.status == http.StatusOK || strings.Contains(string(a.body), plaintext)) {
			t.Fatalf("a body of the previous vault's archive after the publication: %d %q", a.status, a.body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the body never ended")
	}
	within(t, oa.gone, "the handle's close")
	if code := getStatus(t, url); code != http.StatusNotFound {
		t.Fatalf("the token outlived the handle: %d", code)
	}
	h.c.mu.Lock()
	readers := oa.readers
	h.c.mu.Unlock()
	if readers != 0 {
		t.Fatalf("the old handle still counts %d reader(s)", readers)
	}
}

// Rule 4 as a property: with the archive's own mutex held across a read in
// flight by a goroutine that holds no lock of the core (the kill switch's
// DropReaders stands so), every call that takes the state mutex answers —
// the page's own reads, a publication, the exit — and so they do with an
// operation standing on that mutex inside Begin, the handle's turn held.
func TestNoHoldOfTheStateMutexWaitsForTheArchivesOwn(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Held")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", "a"))
	fileID := h.row(t, id, rootID, "a.txt").ID
	h.planned(t, id)
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)
	go oa.a.DropReaders()
	awaitArchiveMutexHeld(t, oa.a)

	reads := func(when string) {
		t.Helper()
		answers(t, when+": Status", func() { h.c.Status() })
		answers(t, when+": ListArchives", func() { h.c.ListArchives(true) })
		answers(t, when+": Stat", func() { h.c.Stat(id) })
		answers(t, when+": Page", func() { h.c.Page(id, rootID, "name", 0, 500) })
		answers(t, when+": PreviewURL", func() { h.c.PreviewURL(id, fileID) })
	}
	reads("the archive's mutex held")

	// An operation comes to that mutex in Begin, with the handle's turn.
	renamed := make(chan *Error, 1)
	go func() { renamed <- h.c.RenameRecord(id, fileID, "b.txt") }()
	awaitStackWith(t, "(*Core).RenameRecord", "(*Archive).Begin")
	reads("an operation standing in Begin")

	// A publication: the handle's turn is the operation's, so it is left
	// open, as before, and the hold does not wait.
	h.publish(t)
	if !h.isHeld(id) || h.goingOf(id) != nil {
		t.Fatal("a handle an operation holds was closed or let go by a publication")
	}
	// The exit: the same, within its budget, and the vault is locked.
	ended := make(chan struct{})
	go func() {
		h.c.ResolveForShutdown(200 * time.Millisecond)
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
	select {
	case e := <-renamed:
		t.Fatalf("the rename returned with the archive's mutex held: %v", e)
	default:
	}

	release()
	select {
	case e := <-renamed:
		if e != nil {
			t.Fatalf("the rename once the archive's mutex was let go: %v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the rename did not return once the archive's mutex was let go")
	}
	within(t, done, "the held preview's return")
	// The exit left every page, so the handle goes with its last holder.
	within(t, oa.gone, "the handle's close")
}

// Closes of every kind raced against one another and against readers, an
// operation and opens, with every read yielding the processor so that the
// windows are wide: no handle is closed twice, no turn is unlocked twice
// (either is a crash), and when everything has returned nothing is left
// being let go, every handle that was seen is installed or gone, and every
// handle that is gone has given its turn back.
func TestClosesRacedAgainstReadersEndClean(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Raced")
	h.add(t, id, rootID, PolicySkip, h.src(t, "a.txt", strings.Repeat("a body of some length. ", 4096)))
	fileID := h.row(t, id, rootID, "a.txt").ID
	restore := archive.SetReadHook(func([16]byte, bool) { runtime.Gosched() })
	t.Cleanup(restore)
	aid, _ := parseID(id)
	seen := map[*openArchive]bool{}
	note := func() {
		h.c.mu.Lock()
		if oa := h.c.archives[aid]; oa != nil {
			seen[oa] = true
		}
		if oa := h.c.going[aid]; oa != nil {
			seen[oa] = true
		}
		h.c.mu.Unlock()
	}
	// The publication's close, counting the holds that let a handle go: the
	// entry stands until the hold ends, since letGo needs the mutex to take
	// it out.
	var detached atomic.Int32
	publication := func() {
		h.c.mu.Lock()
		h.c.otherVaultLocked()
		if len(h.c.going) > 0 {
			detached.Add(1)
		}
		h.c.mu.Unlock()
	}
	names := [2]string{"a.txt", "b.txt"}
	for i := range 30 {
		if _, e := h.c.OpenArchive(id); e != nil {
			t.Fatalf("round %d: open: %v", i, e)
		}
		note()
		var wg sync.WaitGroup
		run := func(f func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				f()
			}()
		}
		for range 3 {
			run(func() { h.c.PreviewText(id, fileID, 0) })
		}
		run(func() { h.c.RenameRecord(id, fileID, names[(i+1)%2]) })
		switch i % 3 {
		case 0:
			run(publication)
			run(func() { h.c.CloseArchive(id) })
		case 1:
			run(func() { h.c.CloseArchive(id) })
			run(func() { h.c.LeaveArchive(id) })
			run(publication)
		default:
			run(publication)
			run(func() { h.c.OpenArchive(id) })
			run(func() { h.c.PreviewText(id, fileID, 0) })
		}
		run(note)
		finished := make(chan struct{})
		go func() {
			wg.Wait()
			close(finished)
		}()
		select {
		case <-finished:
		case <-time.After(20 * time.Second):
			t.Fatalf("round %d: the calls did not all return", i)
		}
		note()
		// Whatever is left open is closed by the kill switch, and whatever
		// was being let go is gone a moment after its last read.
		h.c.CloseArchive(id)
		deadline := time.Now().Add(5 * time.Second)
		for {
			h.c.mu.Lock()
			going, open := len(h.c.going), h.c.archives[aid]
			h.c.mu.Unlock()
			if going == 0 && open == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: %d handle(s) still being let go, open %v", i, going, open != nil)
			}
			time.Sleep(time.Millisecond)
		}
		for oa := range seen {
			if !isGone(oa) {
				t.Fatalf("round %d: a handle that is neither open nor being let go was never closed", i)
			}
			if !oa.opMu.TryLock() {
				// An operation that took the handle may still be on its way
				// out with the turn: it lets go in a moment.
				turn := make(chan struct{})
				go func() {
					oa.opMu.Lock()
					close(turn)
				}()
				within(t, turn, "a closed handle's turn given back")
			}
			oa.opMu.Unlock()
			h.c.mu.Lock()
			state := oa.state
			h.c.mu.Unlock()
			if state != "closed" {
				t.Fatalf("round %d: a handle that is gone is in state %q", i, state)
			}
			delete(seen, oa)
		}
	}
	t.Logf("%d of 30 publications let a handle go with a reader on it", detached.Load())
}
