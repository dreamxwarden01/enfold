package app

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// The re-review's tests of the selection's races, ruled 2026-12-10
// (docs/research/selection-races.md), after the repair of the two reviews.
// Each holds a half of a check that no test held, shown by a mutant that
// passed every other test: the vault ID that keys the lock times of a
// settings save (site I, point 4; the mutation review's S32), the lock and the
// unlock of the same vault that must not cancel them, the vault ID that keys
// an archive's install (site J; S34a), and the cancel that ends a merge's
// ceremony (site K; S35b). Each forces its interleaving with a seam of the
// change, so none runs in parallel.

// unlockWithPasswordOf runs the password ceremony to Unlocked with password,
// for a vault file the harness did not make.
func unlockWithPasswordOf(t *testing.T, h *harness, password string) {
	t.Helper()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodPassword); e != nil {
		t.Fatalf("begin: %v", e)
	}
	p := h.rec.waitCeremony(t, StepPassword, true)
	if e := h.c.SubmitSecret("password", p.PromptID, password); e != nil {
		t.Fatalf("submit: %v", e)
	}
	h.rec.waitCeremony(t, StepDone, false)
	h.rec.waitState(t, StateUnlocked)
}

// Site I, point 4, the vault ID: a save that changes the lock times has read
// its vault and not yet written its file when that vault is locked, another
// vault is selected and that one is unlocked. The lock times are not written
// to the other vault, and the save says so (vault.needs_unlock): at dab8caa
// they were written to whichever vault was then unlocked (member 8). A second
// hold that did not compare the vault ID would write them here.
func TestLockTimesAreNotWrittenToAnotherVaultUnlockedMeanwhile(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	idY := fileVaultID(t, y) // read now: the core holds the file once it is unlocked
	h.unlockWithPassword()
	s := h.c.GetSettings()
	if !s.TimeoutsFromVault {
		t.Fatalf("the settings of an unlocked vault: %+v", s)
	}
	var fired atomic.Bool
	selected := make(chan *Error, 1)
	wasY := -1
	hook := func() {
		if !fired.CompareAndSwap(false, true) {
			return
		}
		h.rec.reset()
		h.c.LockNow(ReasonManual)
		h.settleLock()
		// The selection publishes Y and then waits, in its own save, for the
		// writer lock this save holds: it is left to finish after the save.
		go func() { selected <- h.c.OpenVaultFile(y, "Y") }()
		deadline := time.Now().Add(5 * time.Second)
		for {
			st := h.c.Status()
			if st.State == StateLocked && st.Path == y {
				break
			}
			if time.Now().After(deadline) {
				t.Errorf("the other vault was not selected: %+v", st)
				return
			}
			time.Sleep(time.Millisecond)
		}
		unlockWithPasswordOf(t, h, "the password of y")
		wasY = h.c.GetSettings().IdleMinutes
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	s.Theme, s.DisplayName, s.IdleMinutes = "dark", "", 7
	e := h.c.SetSettings(s)
	select {
	case oe := <-selected:
		if oe != nil {
			t.Fatalf("the selection of the other vault: %v", oe)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the selection did not return")
	}
	if wasY < 0 || wasY == 7 {
		t.Fatalf("the other vault's idle time was %d before the save: the test proves nothing", wasY)
	}
	if !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("lock times overtaken by another vault's unlock were answered %v", e)
	}
	if _, id, _ := selectedVault(h.c); id != idY {
		t.Fatalf("the vault unlocked is not the other one: %x", id)
	}
	if got := h.c.GetSettings(); !got.TimeoutsFromVault || got.IdleMinutes != wasY {
		t.Fatalf("the lock times were written to another vault: %d, was %d", got.IdleMinutes, wasY)
	}
	if f := loadSettings(data); f.Theme != "dark" || f.VaultPath != y {
		t.Fatalf("the settings name %q, theme %q", f.VaultPath, f.Theme)
	}
	fileEqualsMemory(t, h.c, "the save and the selection")
}

// Site I, point 4, the late result that must still land: the vault is locked
// and unlocked again while the save's file is being written. It is the same
// vault, under another Session: the lock times are written to it and the
// save answers nil. A second hold keyed to the Session, or one that refused
// whenever a lock had passed, would drop the user's choice.
func TestLockTimesLandAcrossALockAndAnUnlockOfTheSameVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	s := h.c.GetSettings()
	if !s.TimeoutsFromVault || s.IdleMinutes == 7 {
		t.Fatalf("the settings of an unlocked vault: %+v", s)
	}
	var fired atomic.Bool
	hook := func() {
		if !fired.CompareAndSwap(false, true) {
			return
		}
		h.rec.reset()
		h.c.LockNow(ReasonManual)
		h.settleLock()
		h.unlockWithPassword()
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	s.Theme, s.DisplayName, s.IdleMinutes = "dark", "", 7
	if e := h.c.SetSettings(s); e != nil {
		t.Fatalf("lock times across a lock and an unlock of the same vault: %v", e)
	}
	if got := h.c.GetSettings(); !got.TimeoutsFromVault || got.IdleMinutes != 7 {
		t.Fatalf("the lock times were not written: %+v", got)
	}
	if st := h.status(); st.State != StateUnlocked {
		t.Fatalf("after the save: %+v", st)
	}
}

// Site J, the vault ID: an archive's file is being opened with the keys of
// the vault unlocked when that vault is locked, another vault is selected and
// that one is unlocked. The reservation of an open in flight is counted by no
// selector's guard, so the selection passes; the install is what refuses. The
// archive is not installed under the other vault, where its saves would land
// in the wrong registry (APP.md 2.1): the open answers vault.needs_unlock and
// no archive is open.
func TestAnArchivesOpenIsNotInstalledUnderAnotherVaultUnlockedMeanwhile(t *testing.T) {
	h := newHarness(t, nil, nil)
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	var fired atomic.Bool
	h.c.seams.opened = func() {
		if !fired.CompareAndSwap(false, true) {
			return
		}
		h.rec.reset()
		h.c.LockNow(ReasonManual)
		h.settleLock()
		if e := h.c.OpenVaultFile(y, "Y"); e != nil {
			t.Errorf("the selection of the other vault: %v", e)
			return
		}
		unlockWithPasswordOf(t, h, "the password of y")
	}
	_, e = h.c.OpenArchive(id)
	h.c.seams.opened = nil
	if !fired.Load() {
		t.Fatal("the open's seam did not run")
	}
	if !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("an open overtaken by another vault's unlock: %v", e)
	}
	h.c.mu.Lock()
	open := len(h.c.archives)
	h.c.mu.Unlock()
	if open != 0 {
		t.Fatalf("%d archive(s) of the first vault open under the other", open)
	}
	if st := h.status(); st.State != StateUnlocked || st.Path != y {
		t.Fatalf("the other vault is not the one unlocked: %+v", st)
	}
}

// Site K, the cancel: a merge's records are converted and the user cancels
// before they are stored. No lock latched the ceremony; its context alone
// says it ended. Nothing of the records is stored, and the vault stays
// unlocked.
func TestAMergesRecordsConvertedBeforeACancelAreNotStored(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	later := filepath.Join(h.dir, "later.eks")
	if e := h.exportBackup(later); e != nil {
		t.Fatal(e)
	}
	var fired atomic.Bool
	h.c.seams.converted = func() {
		fired.Store(true)
		if e := h.c.CancelUnlock(); e != nil {
			t.Errorf("the cancel: %v", e)
		}
	}
	h.rec.reset()
	if e := h.c.InspectRecords(later, false); e != nil {
		t.Fatal(e)
	}
	h.c.mu.Lock()
	cer := h.c.cer
	h.c.mu.Unlock()
	p := h.rec.waitCeremony(t, StepPassword, true)
	h.c.SubmitSecret("password", p.PromptID, testPassword)
	select {
	case <-cer.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the records ceremony did not end")
	}
	h.c.seams.converted = nil
	if !fired.Load() {
		t.Fatal("the merge's seam did not run")
	}
	h.c.mu.Lock()
	incoming := h.c.vault.incoming
	h.c.mu.Unlock()
	if incoming != nil {
		t.Fatalf("converted records stored after the cancel: %d", len(incoming))
	}
	if st := h.status(); st.State != StateUnlocked {
		t.Fatalf("after the cancel: %+v", st)
	}
}
