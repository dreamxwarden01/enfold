package app

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// More tests of the selection's races, ruled 2026-12-10
// (docs/research/selection-races.md), from the concurrency review: the ways
// round the five gaps the specification's tests do not take (a third
// caller, the same vault at another path, a Busy off the lock's own handle),
// the late results that must still land, the holds (a lock waits on no
// settings write), and the placement's other arrivals. Each forces its interleaving with a seam the
// package has; the one test that runs writers in parallel asserts only what
// holds for every interleaving.

// waitNone waits for the state to be None: a ceremony's Failed event reaches
// a test before its finish has put the state back.
func waitNone(t *testing.T, c *Core) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for c.Status().State != StateNone {
		if time.Now().After(deadline) {
			t.Fatalf("the state did not return to None: %+v", c.Status())
		}
		time.Sleep(time.Millisecond)
	}
}

// A third caller: OpenVaultFile(Q) stalls in its open, OpenVaultFile(R) lands,
// and Q is then asked for again, which bounces off the stalled call's handle
// and publishes Busy at Q. The stalled call's handle is then on the path
// selected, so it lands: Q is what was asked last. Memory, the file and the
// next start agree.
func TestAThirdSelectionOfTheStalledPathLands(t *testing.T) {
	c, _, data, _, q, r := lockedAtTheUsualPlace(t)
	atGate(t, "opened", func() {
		if e := c.OpenVaultFile(r, "R"); e != nil {
			t.Errorf("the later selection: %v", e)
		}
		if e := c.OpenVaultFile(q, "Q again"); !isCode(e, CodeVaultBusy) {
			t.Errorf("the selection that bounced off the stalled one: %v", e)
		}
	})
	if e := c.OpenVaultFile(q, "Q"); e != nil {
		t.Fatalf("the stalled selection, asked for again meanwhile: %v", e)
	}
	path, id, _ := selectedVault(c)
	if st := c.Status(); st.State != StateLocked || path != q || id != fileVaultID(t, q) {
		t.Fatalf("after the three selections: %+v", st)
	}
	fileEqualsMemory(t, c, "the three selections")
	if s := loadSettings(data); s.VaultPath != q {
		t.Fatalf("the settings name %q", s.VaultPath)
	}
	opensAt(t, data, q)
}

// The lock's own test with the same vault at another path: a copy of the
// vault's file, made before the vault gained a slot, is selected in the two
// statements the open's wait cannot see, and the lock's refresh runs after.
// The vault IDs are equal, so only the path tells the refresh that its
// handle's file is not the one selected: the copy's slots stand.
func TestALocksRefreshIsNotWrittenUnderTheSameVaultAtAnotherPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	pb := filepath.Join(t.TempDir(), "copy.eks")
	b, err := os.ReadFile(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pb, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h.unlockWithPassword()
	h.rec.reset()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollPassword, Label: "Second"}); e != nil {
		t.Fatal(e)
	}
	p := h.rec.waitCeremony(t, StepPassword, true)
	h.c.SubmitSecret("password", p.PromptID, testPassword)
	h.chooseNew("a second password")
	h.done()
	h.rec.reset()
	h.c.Lock()
	h.settleLock()
	if fileVaultID(t, pb) != fileVaultID(t, h.vault) || len(slotIDsOf(t, pb)) == len(slotIDsOf(t, h.vault)) {
		t.Fatal("the copy is not the same vault with other slots")
	}
	var after func()
	atGate(t, "waited", func() { after = lockOfAnUnlock(h) })
	e := h.c.OpenVaultFile(pb, "Copy")
	if after != nil {
		after()
	}
	h.c.lockWG.Wait()
	if e != nil {
		t.Fatalf("the selection after the lock: %v", e)
	}
	path, _, slots := selectedVault(h.c)
	if path != pb || !slices.Equal(slots, slotIDsOf(t, pb)) {
		t.Fatalf("the lock's refresh wrote its own file's slots under %s: %x", path, slots)
	}
}

// What section 5.7 leaves open, and that it heals: an open of the vault's own
// path that begins in the two statements after its wait, while an unlock and a
// lock complete there, meets the lock's handle and publishes Busy. The lock's
// refresh then writes no facts under Busy, and one Reopen ends Locked as the
// same vault: a receipt owed across it is still owed.
func TestABusyOffTheLocksOwnHandleHeals(t *testing.T) {
	h := newHarness(t, nil, nil)
	_, idA, _ := selectedVault(h.c)
	aid := [16]byte{1}
	var after func()
	atGate(t, "waited", func() {
		after = lockOfAnUnlock(h)
		oweReceipt(h, aid) // after the unlock, which settles what was owed
	})
	e := h.c.OpenVaultFile(h.vault, "")
	if after != nil {
		after()
	}
	h.c.lockWG.Wait()
	if !isCode(e, CodeVaultBusy) {
		t.Fatalf("the open that met the lock's handle: %v", e)
	}
	_, id, slots := selectedVault(h.c)
	if st := h.status(); st.State != StateBusy || id != ([16]byte{}) || len(slots) != 0 {
		t.Fatalf("the lock's refresh wrote facts under Busy: %+v", st)
	}
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}
	_, id, _ = selectedVault(h.c)
	if st := h.status(); st.State != StateLocked || id != idA {
		t.Fatalf("after try again: %+v", st)
	}
	h.c.mu.Lock()
	_, owed := h.c.owed[aid]
	h.c.mu.Unlock()
	if !owed {
		t.Fatal("a Busy off the lock's own handle made the same vault another one")
	}
}

// Every writer of settings.json at once, two of them selections that overtake
// each other. Whatever the interleaving, once all have returned the file is
// memory as it stands, the path the settings name is the vault selected, and
// the vault is Locked: no selection is left Busy off a rival's handle.
func TestTheSettingsFileIsMemoryAfterConcurrentWriters(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	x := h.vault
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	dirs := []string{t.TempDir(), t.TempDir()}
	const rounds = 5
	var wg sync.WaitGroup
	run := func(f func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				f(i)
			}
		}()
	}
	run(func(i int) {
		s := h.c.GetSettings()
		s.Theme, s.DisplayName = []string{"dark", "light"}[i%2], ""
		if e := h.c.SetSettings(s); e != nil {
			t.Errorf("the settings: %v", e)
		}
	})
	run(func(i int) {
		if e := h.c.SetCloseAction([]string{CloseTray, CloseQuit}[i%2]); e != nil {
			t.Errorf("the close action: %v", e)
		}
	})
	run(func(i int) { h.c.recordExport(uint64(i+1), nil) })
	run(func(i int) { h.c.rememberArchiveFolder(dirs[i%2]) })
	selects := func(first, second string) func(int) {
		return func(i int) {
			p := first
			if i%2 == 1 {
				p = second
			}
			// Landed, bounced off the other one's handle, or overtaken by it.
			if e := h.c.OpenVaultFile(p, ""); e != nil && !isCode(e, CodeVaultBusy) && !isCode(e, CodeCeremonyRunning) {
				t.Errorf("a selection: %v", e)
			}
		}
	}
	run(selects(x, y))
	run(selects(y, x))
	wg.Wait()
	fileEqualsMemory(t, h.c, "the writers together")
	h.c.mu.Lock()
	named, selected, state := h.c.settings.VaultPath, h.c.vault.path, h.c.vault.state
	h.c.mu.Unlock()
	if named != selected || state != StateLocked {
		t.Fatalf("the settings name %q, the vault selected is %q (%s)", named, selected, state)
	}
	if f := loadSettings(data); f.VaultPath != selected {
		t.Fatalf("the file names %q, the vault selected is %q", f.VaultPath, selected)
	}
}

// A lock waits on no settings write, and the lock times are not written
// behind it: a lock trigger fired while SetSettings holds the writer lock,
// before its file is written, returns at once, and the idle time the save
// carried is not in the registry at the next unlock. The save says so: it
// answers vault.needs_unlock, as before the races were closed, and never
// that lock times were saved that were not (site I, point 4).
func TestALockDoesNotWaitForASettingsWrite(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	s := h.c.GetSettings()
	if !s.TimeoutsFromVault {
		t.Fatalf("the settings of an unlocked vault: %+v", s)
	}
	was := s.IdleMinutes
	var fired atomic.Bool
	hook := func() {
		if !fired.CompareAndSwap(false, true) {
			return
		}
		locked := make(chan struct{})
		go func() {
			h.c.LockNow(ReasonManual)
			close(locked)
		}()
		select {
		case <-locked:
		case <-time.After(5 * time.Second):
			t.Error("a lock waited for the settings write")
		}
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	s.Theme, s.DisplayName, s.IdleMinutes = "dark", "", 7
	h.rec.reset()
	e := h.c.SetSettings(s)
	if !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("lock times overtaken by a lock were answered %v", e)
	}
	h.settleLock()
	if f := loadSettings(h.c.deps.DataDir); f.Theme != "dark" {
		t.Fatalf("the machine-local part was not saved: %+v", f)
	}
	h.unlockWithPassword()
	if got := h.c.GetSettings().IdleMinutes; got != was {
		t.Fatalf("the lock times were written behind a lock: %d, was %d", got, was)
	}
}

// The control of the test above: a save that changes no lock time, overtaken
// by the same lock, answers nil, as it did before the races were closed: the
// page asked for nothing that was not stored.
func TestASettingsSaveOvertakenByALockWithTheSameLockTimesIsSaved(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	s := h.c.GetSettings()
	if !s.TimeoutsFromVault {
		t.Fatalf("the settings of an unlocked vault: %+v", s)
	}
	var fired atomic.Bool
	hook := func() {
		if fired.CompareAndSwap(false, true) {
			h.c.LockNow(ReasonManual)
		}
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	s.Theme, s.DisplayName = "dark", ""
	if e := h.c.SetSettings(s); e != nil {
		t.Fatalf("a save with the lock times unchanged, overtaken by a lock: %v", e)
	}
	h.settleLock()
	if f := loadSettings(h.c.deps.DataDir); f.Theme != "dark" {
		t.Fatalf("the machine-local part was not saved: %+v", f)
	}
}

// A lost vault with an archive open, through every way back the page and the
// API have: a second failure, a selection of the absent file, another path,
// a creation, then the file back but held (Busy), an import, and at last the
// same file opened. It is the same vault throughout: the receipt is owed and
// the archive open at the end, and the archive is still the page's after the
// unlock.
func TestALostVaultIsTheSameVaultAfterFailuresAndABusy(t *testing.T) {
	h, aid, aside := lostWithAnArchiveOpen(t)
	oweReceipt(h, aid)
	if e := h.c.Reopen(); e == nil {
		t.Fatal("the reopen of an absent file answered nil")
	}
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeVaultNotFound) {
		t.Fatalf("the selection of an absent file: %v", e)
	}
	other := filepath.Join(t.TempDir(), "other.eks")
	makeVault(t, other, "the password of other")
	if e := h.c.OpenVaultFile(other, "Other"); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("another path with an archive open: %v", e)
	}
	place := filepath.Join(t.TempDir(), "new.eks")
	if e := h.c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("a creation with an archive open: %v", e)
	}
	stillHeld(t, h, aid)
	if err := os.Rename(aside, h.vault); err != nil {
		t.Fatal(err)
	}
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the selection of a held file: %v", e)
	}
	if e := h.c.ImportFile(other, "Other", MethodPassword, EnrollOptions{}, true); e == nil {
		held.Close()
		t.Fatal("an import began over a Busy vault with an archive open")
	}
	held.Close()
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault {
		t.Fatalf("after try again: %+v", st)
	}
	stillHeld(t, h, aid)
	h.unlockWithPassword()
	h.c.mu.Lock()
	open := h.c.archives[aid] != nil
	h.c.mu.Unlock()
	if !open {
		t.Fatal("the unlock of the same vault closed its archive")
	}
	if _, e := h.c.OpenArchive(hexID(aid)); e != nil {
		t.Fatalf("the archive under the vault come back: %v", e)
	}
}

// Another vault at the lost vault's path inherits nothing: Reopen is refused
// while the archive is open, as OpenVaultFile is, and once the archive is
// closed the other vault lands with the receipt gone.
func TestAnotherVaultAtTheLostPathInheritsNothing(t *testing.T) {
	h, aid, _ := lostWithAnArchiveOpen(t)
	oweReceipt(h, aid)
	b := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, b, "the password of b")
	bytesB, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.vault, bytesB, 0o600); err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("a reopen onto another vault with an archive open: %v", e)
	}
	stillHeld(t, h, aid)
	if e := h.c.CloseArchive(hexID(aid)); e != nil {
		t.Fatalf("closing the lost vault's archive: %v", e)
	}
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("the reopen with nothing open: %v", e)
	}
	_, id, _ := selectedVault(h.c)
	h.c.mu.Lock()
	owed := len(h.c.owed)
	h.c.mu.Unlock()
	if st := h.status(); st.State != StateLocked || id != fileVaultID(t, b) || owed != 0 {
		t.Fatalf("the other vault: %+v, %d receipt(s) owed", st, owed)
	}
}

// The archive's open that must still land: a lock and an unlock of the same
// vault both complete while the archive's file is being opened. The install
// is keyed to the state and the vault's ID, not to the session, so the open
// is answered as a fresh one would be now: it lands.
func TestAnArchivesOpenAcrossALockAndAnUnlockLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	if e := h.c.CloseArchive(id); e != nil {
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
		h.unlockWithPassword()
	}
	_, e = h.c.OpenArchive(id)
	h.c.seams.opened = nil
	if e != nil {
		t.Fatalf("an open across a lock and an unlock of the same vault: %v", e)
	}
	h.c.mu.Lock()
	open := len(h.c.archives)
	h.c.mu.Unlock()
	if open != 1 {
		t.Fatalf("%d archive(s) open", open)
	}
}

// G1, a creation with replace: the place is empty at the last look and
// another process's file arrives before the placement. The consent promises a
// copy: the new vault is in place and the copy holds the stranger's bytes.
func TestACreationWithReplaceKeepsAFileThatArrives(t *testing.T) {
	data := t.TempDir()
	c, rec := freshCore(t, data)
	c.SetAppOrigin("wails://wails")
	place := filepath.Join(t.TempDir(), "new.eks")
	stranger := []byte("another process's file")
	c.seams.placing = func() {
		if err := os.WriteFile(place, stranger, 0o600); err != nil {
			t.Error(err)
		}
	}
	if e := c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, true); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	c.SubmitSecret("password", p.PromptID, "a password")
	rec.waitCeremony(t, StepRecovery, false)
	rec.waitState(t, StateUnlocked)
	if st := c.Status(); st.Path != place || !st.HasPasswordSlot {
		t.Fatalf("the creation: %+v", st)
	}
	kept := keptCopies(t, data)
	if len(kept) != 1 {
		t.Fatalf("the stranger was not kept once: %v", kept)
	}
	if got, err := os.ReadFile(kept[0]); err != nil || !bytes.Equal(got, stranger) {
		t.Fatalf("the kept copy is not the stranger's: %v", err)
	}
	if staged(filepath.Dir(place)) {
		t.Fatal("the built file was left behind")
	}
}

// G1, what arrives is not a file: a folder at the vault's place after the
// import's last look. Nothing is replaced, nothing kept and nothing staged
// left; the import ends Failed and the state is as it was.
func TestAnImportMeetingAFolderAtThePlacementReplacesNothing(t *testing.T) {
	srcA, _ := twoVaults(t)
	data := t.TempDir()
	c, rec := freshCore(t, data)
	def := filepath.Join(data, "vault.eks")
	c.seams.placing = func() {
		if err := os.Mkdir(def, 0o700); err != nil {
			t.Error(err)
		}
	}
	rec.reset()
	if e := c.ImportFile(srcA, "A", MethodPassword, EnrollOptions{}, false); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	c.SubmitSecret("password", p.PromptID, "the password of a")
	end := rec.waitCeremony(t, StepFailed, false)
	t.Logf("the import over a folder ended: %s", end.Error)
	waitNone(t, c)
	if fi, err := os.Stat(def); err != nil || !fi.IsDir() {
		t.Fatalf("the folder that arrived was touched: %v", err)
	}
	if kept := keptCopies(t, data); len(kept) != 0 {
		t.Fatalf("something was retired: %v", kept)
	}
	if staged(data) {
		t.Fatal("the staged copy was left behind")
	}
	if s := loadSettings(data); s.VaultPath != "" || s.DisplayName != "" {
		t.Fatalf("the failed import wrote the settings: %+v", s)
	}
}

// A selection whose save fails stands in memory with settings.unsaved raised,
// as an install's does, and the next writer of any field writes it: the file
// is memory again, and the next start opens the vault selected.
func TestASelectionWhoseSaveFailedIsWrittenByTheNextWriter(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	blocked := filepath.Join(data, "settings.json.tmp")
	if err := os.MkdirAll(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(y, "Y"); e != nil {
		t.Fatalf("the selection: %v", e)
	}
	if st := h.status(); st.Path != y || !slices.Contains(st.Warnings, CodeSettingsUnsaved) {
		t.Fatalf("the selection whose save failed: %+v", st)
	}
	if f := loadSettings(data); f.VaultPath == y {
		t.Fatal("the blocked save wrote the file")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	h.rec.reset()
	if e := h.c.SetCloseAction(CloseTray); e != nil {
		t.Fatal(e)
	}
	fileEqualsMemory(t, h.c, "the next writer")
	if f := loadSettings(data); f.VaultPath != y {
		t.Fatalf("the settings name %q", f.VaultPath)
	}
	if slices.Contains(h.status().Warnings, CodeSettingsUnsaved) {
		t.Fatal("settings.unsaved stands after another writer wrote the file, the vault selected included")
	}
	// The page holds the warning as a standing one: it is told by a status,
	// which a save of the close action sends for nothing else.
	h.rec.waitFor(t, EventVaultState, func(p any) bool {
		st, ok := p.(VaultStatus)
		return ok && st.Path == y && !slices.Contains(st.Warnings, CodeSettingsUnsaved)
	})
	// And a save that clears nothing sends none.
	before := len(h.rec.snapshot())
	if e := h.c.SetCloseAction(CloseTray); e != nil {
		t.Fatal(e)
	}
	for _, ev := range h.rec.snapshot()[before:] {
		if ev.name == EventVaultState {
			t.Fatal("a save that cleared no warning sent a status")
		}
	}
	opensAt(t, data, y)
}

// The warning follows the writes in their order (the outside audit,
// 2026-12-10): X is selected and its save is held at the top of its write; Y
// is selected meanwhile, and its save waits its turn behind X's. X's write
// lands; Y's then fails. Memory names Y, the file names X, and the warning
// stands, because the write that came last is the one that failed. A warning
// kept outside the writer lock could be cleared by X after Y had raised it.
func TestTheUnsavedWarningFollowsTheOrderOfTheWrites(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	dir := t.TempDir()
	x, y := filepath.Join(dir, "x.eks"), filepath.Join(dir, "y.eks")
	makeVault(t, x, "the password of x")
	makeVault(t, y, "the password of y")
	blocked := filepath.Join(data, "settings.json.tmp")
	var saves atomic.Int32
	second := make(chan *Error, 1)
	hook := func() {
		switch saves.Add(1) {
		case 1:
			// X's write, the writer lock held: Y is selected now and its
			// save queues behind this one.
			go func() { second <- h.c.OpenVaultFile(y, "Y") }()
			deadline := time.Now().Add(5 * time.Second)
			for h.status().Path != y {
				if time.Now().After(deadline) {
					t.Error("Y was not published while X's save was held")
					return
				}
				time.Sleep(time.Millisecond)
			}
		case 2:
			// Y's write: it cannot create its temporary file.
			if err := os.MkdirAll(blocked, 0o700); err != nil {
				t.Error(err)
			}
		}
	}
	settingsHook.Store(&hook)
	defer settingsHook.Store(nil)
	if e := h.c.OpenVaultFile(x, "X"); e != nil {
		t.Fatalf("the first selection: %v", e)
	}
	if e := <-second; e != nil {
		t.Fatalf("the second selection: %v", e)
	}
	settingsHook.Store(nil)
	if n := saves.Load(); n != 2 {
		t.Fatalf("%d saves, want 2", n)
	}
	st := h.status()
	if st.Path != y {
		t.Fatalf("memory names %q, want Y", st.Path)
	}
	if f := loadSettings(data); f.VaultPath != x {
		t.Fatalf("the file names %q, want X: Y's write was to fail", f.VaultPath)
	}
	if !slices.Contains(st.Warnings, CodeSettingsUnsaved) {
		t.Fatal("the last write failed and settings.unsaved is not raised")
	}
	// The next write that lands repairs the file and clears the warning.
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if e := h.c.SetCloseAction(CloseTray); e != nil {
		t.Fatal(e)
	}
	if slices.Contains(h.status().Warnings, CodeSettingsUnsaved) {
		t.Fatal("settings.unsaved stands after a write that landed")
	}
	fileEqualsMemory(t, h.c, "the write that landed")
	opensAt(t, data, y)
}
