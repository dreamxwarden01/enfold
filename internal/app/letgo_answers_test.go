package app

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// What a call answers while a handle is being let go (an archive's close off
// the mutex, ruled 2026-12-10); the first is the re-review's own test. The
// openers' wait for a handle being let go stands after
// every answer that needs no handle (the specification's 3.5, and its
// finding B6 against the design it was taken from): an Open of an archive
// the vault that follows does not have, and an Open under a lock, answer at
// once and never wait for the previous vault's read. No test of
// letgo_test.go or letgo_races_test.go holds that order: with the wait moved
// above the session and the record in openArchiveFor, or in openPathFor,
// every one of them passes.
func TestAnOpenThatNeedsNoHandleNeverWaitsForOneBeingLetGo(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	path := filepath.Join(h.dir, "a.enf")
	id, e := h.c.CreateArchive(path, "A", compressionNormal)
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
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	done := h.previewHeld(t, id, fileID, entered)

	// Another vault at the path, unlocked: A's handle is cut and let go, and
	// B has no record of A's archive.
	b := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, b, "the password of b")
	bytesB, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.vault, bytesB, 0o600); err != nil {
		t.Fatal(err)
	}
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
	stands := func(what string) {
		t.Helper()
		if h.goingOf(id) != oa {
			t.Fatalf("%s: A's handle is not the one being let go", what)
		}
		if isGone(oa) {
			t.Fatalf("%s: A's handle was closed with its read in flight", what)
		}
	}
	stands("after the unlock")

	// Under B: no record, said at once, by id and by the file.
	var byID, byPath *Error
	answers(t, "an Open of an archive the vault does not have", func() { _, byID = h.c.OpenArchive(id) })
	if !isCode(byID, CodeArchiveNotFound) {
		t.Fatalf("an Open of an archive the vault does not have: %v", byID)
	}
	answers(t, "an OpenPath of an archive the vault does not have", func() { _, byPath = h.c.OpenPath(path) })
	if !isCode(byPath, CodeKeyNotInVault) {
		t.Fatalf("an OpenPath of an archive the vault does not have: %v", byPath)
	}
	stands("after the opens under the other vault")

	// Under a lock: the session's answer, at once, by id and by the file.
	answers(t, "LockNow", func() { h.c.LockNow(ReasonManual) })
	if st := h.status(); st.State != StateLocked {
		t.Fatalf("the lock: %s", st.State)
	}
	answers(t, "an Open under a lock", func() { _, byID = h.c.OpenArchive(id) })
	if !isCode(byID, CodeNeedsUnlock) {
		t.Fatalf("an Open under a lock: %v", byID)
	}
	answers(t, "an OpenPath under a lock", func() { _, byPath = h.c.OpenPath(path) })
	if !isCode(byPath, CodeNeedsUnlock) {
		t.Fatalf("an OpenPath under a lock: %v", byPath)
	}
	stands("after the opens under the lock")
	answers(t, "Status", func() { h.c.Status() })

	release()
	within(t, oa.gone, "the handle's close")
	within(t, done, "the held preview's return")
	if g := h.goingOf(id); g != nil {
		t.Fatal("the closed handle is still listed as being let go")
	}
}

// A text preview held in its read when another vault is published does not
// hand on what that read brought back. One read fills the whole buffer of a
// file stored raw, so the cut is never met inside the call: at cb48d0c, and
// in this change before the re-decision, the previous vault's archive
// answered with a quarter of a megabyte of its text after the other vault
// was published. Decided again once the read returns, the call answers
// archive.not_open and carries nothing.
func TestATextPreviewHeldAcrossAPublicationCarriesNothing(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Previewed")
	// Noise does not compress, so the file is stored raw and one Read
	// brings the whole buffer.
	noise := make([]byte, 300<<10)
	rand.New(rand.NewSource(1)).Read(noise)
	h.add(t, id, rootID, PolicySkip, h.src(t, "n.bin", string(noise)))
	fileID := h.row(t, id, rootID, "n.bin").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	type answer struct {
		text string
		e    *Error
	}
	got := make(chan answer, 1)
	go func() {
		text, _, e := h.c.PreviewText(id, fileID, 0)
		got <- answer{text, e}
	}()
	within(t, entered, "the preview's read")

	h.publish(t)
	if h.goingOf(id) != oa {
		t.Fatal("the publication did not let the handle a preview reads go")
	}
	release()
	select {
	case a := <-got:
		if a.e == nil || a.e.Code != CodeArchiveNotOpen || a.text != "" {
			t.Fatalf("a preview held across the publication answered %d bytes, %v", len(a.text), a.e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the preview never returned")
	}
	within(t, oa.gone, "the handle's close")
}

// The same, in the window the outside audit named: the read has ended and
// the preview closes its reader, which waits for the archive's own mutex
// (held here as a close that waits for a stalled read holds it), when the
// other vault is published. The decision stands after that close, so the
// text is not handed on; decided before it, the call answered the previous
// vault's text once the mutex was free.
func TestATextPreviewLetGoWhileItsReaderClosesCarriesNothing(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id := h.openArchive(t, "Previewed")
	noise := make([]byte, 300<<10)
	rand.New(rand.NewSource(2)).Read(noise)
	h.add(t, id, rootID, PolicySkip, h.src(t, "n.bin", string(noise)))
	fileID := h.row(t, id, rootID, "n.bin").ID
	oa := h.open(t, id)
	entered, release := holdOneRead(t)
	t.Cleanup(func() { releaseAndAwaitGone(t, release, oa) })
	type answer struct {
		text string
		e    *Error
	}
	got := make(chan answer, 1)
	go func() {
		text, _, e := h.c.PreviewText(id, fileID, 0)
		got <- answer{text, e}
	}()
	within(t, entered, "the preview's read")

	// The archive's mutex is taken while the read is held, and the read is
	// then let go: it ends, and the reader's Close comes to the mutex.
	free := holdArchiveMutex(t, oa.a)
	release()
	awaitStackWith(t, "(*Core).PreviewText", "(*Reader).Close")

	h.publish(t)
	if h.goingOf(id) != oa {
		t.Fatal("the publication did not let the handle a preview still holds go")
	}
	free()
	select {
	case a := <-got:
		if a.e == nil || a.e.Code != CodeArchiveNotOpen || a.text != "" {
			t.Fatalf("a preview let go while its reader closed answered %d bytes, %v", len(a.text), a.e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the preview never returned")
	}
	within(t, oa.gone, "the handle's close")
}
