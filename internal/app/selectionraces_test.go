package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The tests of the selection's races, ruled 2026-12-10
// (docs/research/selection-races.md, section 6): G1, a creation that
// replaces a file arriving at its place; G2, a failed Reopen written over a
// replacement; the late selection written over a later one; G3, a lock's late
// refresh written over a new selection; G4, the saved selection behind
// memory; G5, a vault lost with archives open; and the family's members
// built with them. Each forces its interleaving with a seam the package
// already has, or one this change adds (seams.placing, seams.opened,
// seams.converted, settingsHook, and gateHook's kind "waited"), so none
// runs in parallel.

// fileVaultID reads a keystore file's vault ID and closes it at once.
func fileVaultID(t *testing.T, path string) [16]byte {
	t.Helper()
	ks, err := keystore.Open(path)
	if err != nil {
		t.Fatalf("the test's own open of %s: %v", path, err)
	}
	defer ks.Close()
	return ks.VaultID()
}

// keptCopies are the files the data folder keeps of what sat at a vault's
// place: retired vaults, damaged copies and anything else, in that order.
func keptCopies(t *testing.T, data string) []string {
	t.Helper()
	entries, _ := os.ReadDir(data)
	var out []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, retiredPrefix) || strings.HasPrefix(n, damagedPrefix) || strings.HasPrefix(n, otherPrefix) {
			out = append(out, filepath.Join(data, n))
		}
	}
	return out
}

// selectedVault is what the core holds of the vault selected: its path, its
// ID and its slots' recipient IDs.
func selectedVault(c *Core) (path string, id [16]byte, slots [][16]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.vault.slots {
		slots = append(slots, s.RecipientID)
	}
	return c.vault.path, c.vault.vaultID, slots
}

// slotIDsOf are a keystore file's slots' recipient IDs.
func slotIDsOf(t *testing.T, path string) [][16]byte {
	t.Helper()
	ks, err := keystore.Open(path)
	if err != nil {
		t.Fatalf("the test's own open of %s: %v", path, err)
	}
	defer ks.Close()
	var out [][16]byte
	for _, s := range ks.Slots() {
		out = append(out, s.RecipientID)
	}
	return out
}

// opensAt starts a second core on the data folder data, as the next start
// does, and checks that it opens the vault at path.
func opensAt(t *testing.T, data, path string) {
	t.Helper()
	c, _ := freshCore(t, data)
	if st := c.Status(); st.State != StateLocked || !samePath(st.Path, path) {
		t.Fatalf("the next start opens %q (%s), not %s", st.Path, st.State, path)
	}
}

// fileEqualsMemory checks that settings.json holds exactly what the core's
// settings in memory would write.
func fileEqualsMemory(t *testing.T, c *Core, writer string) {
	t.Helper()
	c.mu.Lock()
	want, err := json.MarshalIndent(c.settings, "", "  ")
	c.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(c.settingsPath())
	if err != nil {
		t.Fatalf("%s: settings.json: %v", writer, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: settings.json is not memory:\nfile   %s\nmemory %s", writer, got, want)
	}
}

// G1, without consent: a creation whose place is empty at its last look,
// another process's file arriving there before the placement. The creation
// ends Failed with vault.exists, the stranger's bytes intact, nothing
// retired, nothing built left behind.
func TestACreationLeavesAFileThatArrivesAtThePlacement(t *testing.T) {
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
	if e := c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	c.SubmitSecret("password", p.PromptID, "a password")
	end := rec.waitCeremony(t, StepFailed, false)
	if end.Error != CodeVaultExists {
		t.Fatalf("the placement over a file that arrived: %+v", end)
	}
	if got, err := os.ReadFile(place); err != nil || !bytes.Equal(got, stranger) {
		t.Fatalf("the file that arrived was touched: %v", err)
	}
	if kept := keptCopies(t, data); len(kept) != 0 {
		t.Fatalf("something was retired: %v", kept)
	}
	if staged(filepath.Dir(place)) {
		t.Fatal("the built file was left behind")
	}
}

// G1, with consent: a first-run import, whose consent is the import's own,
// meets another process's file arriving at the vault's place after its last
// look. The new vault is in place, and a kept copy holds the stranger's
// bytes: the consent promises the copy.
func TestAFirstRunImportKeepsAFileThatArrivesAtThePlacement(t *testing.T) {
	srcA, _ := twoVaults(t)
	data := t.TempDir()
	c, rec := freshCore(t, data)
	def := filepath.Join(data, "vault.eks")
	stranger := []byte("another process's file")
	c.seams.placing = func() {
		if err := os.WriteFile(def, stranger, 0o600); err != nil {
			t.Error(err)
		}
	}
	importToLocked(t, c, rec, srcA, "A", "the password of a")
	if st := c.Status(); st.State != StateLocked || st.Path != def || fileVaultID(t, def) != fileVaultID(t, srcA) {
		t.Fatalf("the import is not in place: %+v", st)
	}
	kept := keptCopies(t, data)
	if len(kept) != 1 {
		t.Fatalf("the stranger was not kept: %v", kept)
	}
	if got, err := os.ReadFile(kept[0]); err != nil || !bytes.Equal(got, stranger) {
		t.Fatalf("the kept copy is not the stranger's: %v", err)
	}
}

// G1, the control: with nothing arriving, the creation lands through the
// same placement, the seam run.
func TestACreationWithNothingArrivingLands(t *testing.T) {
	data := t.TempDir()
	c, rec := freshCore(t, data)
	c.SetAppOrigin("wails://wails")
	place := filepath.Join(t.TempDir(), "new.eks")
	var ran atomic.Bool
	c.seams.placing = func() { ran.Store(true) }
	if e := c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	c.SubmitSecret("password", p.PromptID, "a password")
	rec.waitCeremony(t, StepRecovery, false)
	rec.waitState(t, StateUnlocked)
	if st := c.Status(); st.Path != place || !st.HasPasswordSlot || st.RetiredCopies != 0 {
		t.Fatalf("the creation: %+v", st)
	}
	if !ran.Load() {
		t.Fatal("the placement's seam did not run")
	}
}

// G2: Reopen of a vault gone away fails its open; before the failure is
// noted, an import installs vault B at the same path and ends Locked. The
// failure is not written over B: B is kept as installed, and Reopen answers
// its error.
func TestAFailedReopenIsNotWrittenOverAVaultInstalledMeanwhile(t *testing.T) {
	srcA, srcB := twoVaults(t)
	data := t.TempDir()
	c, rec := freshCore(t, data)
	def := filepath.Join(data, "vault.eks")
	importToLocked(t, c, rec, srcA, "A", "the password of a")
	goneAway(t, c, func() {
		if err := os.Rename(def, def+".aside"); err != nil {
			t.Fatal(err)
		}
	})
	atGate(t, "opened", func() { importToLocked(t, c, rec, srcB, "B", "the password of b") })
	if e := c.Reopen(); e == nil {
		t.Fatal("the failed Reopen answered nil")
	}
	bytesB, err := os.ReadFile(def)
	if err != nil {
		t.Fatal(err)
	}
	keptAs(t, c, def, "B", bytesB, data)
	if st := c.Status(); st.MissingPath != "" {
		t.Fatalf("B is named missing: %+v", st)
	}
}

// G2's relative (member 12): Reopen of a Busy vault bounces off a handle
// that is then closed, and an OpenVaultFile of the same path lands Locked
// before Reopen's Busy is written. The Busy is the older news: the vault
// stays Locked with its facts.
func TestALateBusyIsNotWrittenOverALockedVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the reopen of a held file: %v", e)
	}
	atGate(t, "opened", func() {
		held.Close()
		if e := h.c.OpenVaultFile(h.vault, ""); e != nil {
			t.Errorf("the other open: %v", e)
		}
	})
	if e := h.c.Reopen(); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("the late Busy: %v", e)
	}
	st := h.status()
	path, id, slots := selectedVault(h.c)
	if st.State != StateLocked || path != h.vault || id != fileVaultID(t, h.vault) || !slices.Equal(slots, slotIDsOf(t, h.vault)) {
		t.Fatalf("a late Busy was written over the Locked vault: %+v", st)
	}
}

// G2's control, which passed before this change and must stay green: two
// Reopens from Busy, the one that bounced off the other's handle finishing
// first, end Locked. A counter that refused a handle on the selected path
// would fail it.
func TestTwoReopensFromBusyEndLocked(t *testing.T) {
	h := newHarness(t, nil, nil)
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the reopen of a held file: %v", e)
	}
	held.Close()
	atGate(t, "opened", func() {
		if e := h.c.Reopen(); !isCode(e, CodeVaultBusy) {
			t.Errorf("the reopen that bounced: %v", e)
		}
	})
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("the reopen that holds the handle: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault || !st.HasPasswordSlot {
		t.Fatalf("after two reopens: %+v", st)
	}
}

// lockedAtTheUsualPlace is a fresh core with vault A imported to the usual
// place and Locked, and two more vault files, Q and R, beside it.
func lockedAtTheUsualPlace(t *testing.T) (c *Core, rec *recorder, data, srcB, q, r string) {
	t.Helper()
	srcA, srcB := twoVaults(t)
	data = t.TempDir()
	c, rec = freshCore(t, data)
	importToLocked(t, c, rec, srcA, "A", "the password of a")
	dir := t.TempDir()
	q, r = filepath.Join(dir, "q.eks"), filepath.Join(dir, "r.eks")
	makeVault(t, q, "the password of q")
	makeVault(t, r, "the password of r")
	return c, rec, data, srcB, q, r
}

// The late selection (member 5): OpenVaultFile(Q) stalls in its open while
// OpenVaultFile(R) lands and is saved. Q is refused as overtaken and nothing
// of it is written: R stays selected, in memory and on disk, and Q's handle
// was closed.
func TestALateSelectionIsNotWrittenOverALaterOne(t *testing.T) {
	c, _, data, _, q, r := lockedAtTheUsualPlace(t)
	atGate(t, "opened", func() {
		if e := c.OpenVaultFile(r, "R"); e != nil {
			t.Errorf("the later selection: %v", e)
		}
	})
	if e := c.OpenVaultFile(q, "Q"); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("the late selection: %v", e)
	}
	if st := c.Status(); st.State != StateLocked || st.Path != r || st.DisplayName != "R" {
		t.Fatalf("the later selection was written over: %+v", st)
	}
	if s := loadSettings(data); s.VaultPath != r || s.DisplayName != "R" {
		t.Fatalf("the settings name %q (%q)", s.VaultPath, s.DisplayName)
	}
	ks, err := keystore.Open(q)
	if err != nil {
		t.Fatalf("the refused open's handle was left open: %v", err)
	}
	ks.Close()
	opensAt(t, data, r)
}

// The late selection, the vault installed at the unchanged path: an import
// of B with replace lands at the usual place while OpenVaultFile(Q) stalls.
// Q is refused; the usual place, B's vault, stays selected. A rule that
// compared the selected path with the one read at the first hold would let
// Q land here.
func TestALateSelectionIsNotWrittenOverAVaultInstalledAtTheSamePath(t *testing.T) {
	c, rec, data, srcB, q, _ := lockedAtTheUsualPlace(t)
	def := filepath.Join(data, "vault.eks")
	atGate(t, "opened", func() {
		rec.reset()
		if e := c.ImportFile(srcB, "B", MethodPassword, EnrollOptions{}, true); e != nil {
			t.Errorf("the import: %v", e)
			return
		}
		p := rec.waitCeremony(t, StepPassword, true)
		if e := c.SubmitSecret("password", p.PromptID, "the password of b"); e != nil {
			t.Errorf("the import's password: %v", e)
		}
		rec.waitCeremony(t, StepDone, false)
		rec.waitState(t, StateLocked)
	})
	if e := c.OpenVaultFile(q, "Q"); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("the late selection: %v", e)
	}
	path, id, _ := selectedVault(c)
	if path != def || id != fileVaultID(t, srcB) {
		t.Fatalf("the vault installed was written over: %s", path)
	}
	if s := loadSettings(data); s.VaultPath != "" || s.DisplayName != "B" {
		t.Fatalf("the settings name %q (%q)", s.VaultPath, s.DisplayName)
	}
	opensAt(t, data, def)
}

// The late selection's control, which passed before this change and must
// stay green: a vault missing at start has no path in memory; the file put
// back, two selections of it overlap, the second bouncing off the first
// one's handle and writing Busy first. The first one's good result lands.
func TestTwoSelectionsOfAVaultMissingAtStartEndLocked(t *testing.T) {
	data := t.TempDir()
	p := filepath.Join(t.TempDir(), "p.eks")
	s := defaultSettings()
	s.VaultPath = p
	if err := saveSettings(data, s); err != nil {
		t.Fatal(err)
	}
	c, _ := freshCore(t, data)
	if st := c.Status(); st.State != StateNone || st.Path != "" || st.MissingPath != p {
		t.Fatalf("the vault is not missing at start: %+v", st)
	}
	makeVault(t, p, "the password of p")
	atGate(t, "opened", func() {
		if e := c.OpenVaultFile(p, ""); !isCode(e, CodeVaultBusy) {
			t.Errorf("the selection that bounced: %v", e)
		}
	})
	if e := c.OpenVaultFile(p, ""); e != nil {
		t.Fatalf("the selection that holds the handle: %v", e)
	}
	if st := c.Status(); st.State != StateLocked || st.Path != p || !st.HasPasswordSlot {
		t.Fatalf("after two selections: %+v", st)
	}
}

// Site E, a loss moves the counter: a selection of Q stalls in its open
// while the vault's file goes away and Reopen notes it None (dropFactsLocked
// publishes). Q was asked before that publication, so it is refused as
// overtaken and the state stays None.
func TestALateSelectionIsNotWrittenOverAVaultLost(t *testing.T) {
	c, _, data, _, q, _ := lockedAtTheUsualPlace(t)
	def := filepath.Join(data, "vault.eks")
	atGate(t, "opened", func() {
		goneAway(t, c, func() {
			if err := os.Rename(def, def+".aside"); err != nil {
				t.Error(err)
			}
		})
	})
	if e := c.OpenVaultFile(q, "Q"); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("the late selection: %v", e)
	}
	if st := c.Status(); st.State != StateNone {
		t.Fatalf("the late selection landed: %+v", st)
	}
}

// lockOfAnUnlock unlocks the harness's vault and locks it under the mutex,
// returning the lock's unbounded half unrun: the refresh it hands afterLock
// is held back until the test runs it.
func lockOfAnUnlock(h *harness) func() {
	h.unlockWithPassword()
	h.c.mu.Lock()
	after := h.c.lockLocked(ReasonInactive)
	h.c.mu.Unlock()
	return after
}

// G3, the interleaving of section 2: OpenVaultFile(PB) stalls in its open
// while vault A is unlocked and locked, the lock's refresh held back. The
// selection is refused as overtaken, and the refresh, run after, writes A's
// facts under A's path: nothing of B is shown under either.
func TestALocksLateRefreshIsNotWrittenOverAnotherSelection(t *testing.T) {
	h := newHarness(t, nil, nil)
	pb := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, pb, "the password of b")
	_, idA, slotsA := selectedVault(h.c)
	var after func()
	atGate(t, "opened", func() { after = lockOfAnUnlock(h) })
	e := h.c.OpenVaultFile(pb, "B")
	if after != nil {
		after()
	}
	h.c.lockWG.Wait()
	if !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("the selection overtaken by an unlock and a lock: %v", e)
	}
	path, id, slots := selectedVault(h.c)
	if path != h.vault || id != idA || !slices.Equal(slots, slotsA) {
		t.Fatalf("A's path %s, ID %x, slots %x", path, id, slots)
	}
}

// G3, the lock's own test (site D): the unlock and the lock fall after the
// open's wait and before its first hold, so the open publishes B. The lock's
// refresh, run after, finds another path selected and writes nothing.
func TestALocksLateRefreshChecksItsOwnPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	pb := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, pb, "the password of b")
	var after func()
	atGate(t, "waited", func() { after = lockOfAnUnlock(h) })
	e := h.c.OpenVaultFile(pb, "B")
	if after != nil {
		after()
	}
	h.c.lockWG.Wait()
	if e != nil {
		t.Fatalf("the selection after the lock: %v", e)
	}
	path, id, slots := selectedVault(h.c)
	if path != pb || id != fileVaultID(t, pb) || !slices.Equal(slots, slotIDsOf(t, pb)) {
		t.Fatalf("B's path %s, ID %x, slots %x", path, id, slots)
	}
}

// Site D, the path half: a backup of the vault (the same ID, other slots) at
// another path is selected after an unlock and a lock whose refresh is held
// back. The refresh is of the vault's own file and is not written under the
// backup: a refresh keyed to the vault ID alone would put the vault's slots
// there.
func TestALocksLateRefreshIsNotWrittenUnderABackupAtAnotherPath(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	pc := filepath.Join(t.TempDir(), "backup.eks")
	if e := h.exportBackup(pc); e != nil {
		t.Fatal(e)
	}
	h.c.Lock()
	h.settleLock()
	if fileVaultID(t, pc) != fileVaultID(t, h.vault) {
		t.Fatal("the backup is not the same vault")
	}
	if slices.Equal(slotIDsOf(t, pc), slotIDsOf(t, h.vault)) {
		t.Fatal("the backup's slots are the vault's: the test proves nothing")
	}
	var after func()
	atGate(t, "waited", func() { after = lockOfAnUnlock(h) })
	e := h.c.OpenVaultFile(pc, "C")
	if after != nil {
		after()
	}
	h.c.lockWG.Wait()
	if e != nil {
		t.Fatalf("the selection of the backup: %v", e)
	}
	path, _, slots := selectedVault(h.c)
	if path != pc || !slices.Equal(slots, slotIDsOf(t, pc)) {
		t.Fatalf("the backup's path %s, slots %x", path, slots)
	}
}

// G3's control: a lock lands between an act's commit and its retirement,
// where the act's own refresh finds no handle; the lock's refresh is what
// puts the new slot on the lock screen, and it still does.
func TestALocksRefreshAfterAnActStillLands(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	h.c.seams.committed = func() { h.c.LockNow(ReasonManual) }
	h.rec.reset()
	if e := h.c.BeginEnroll(EnrollOptions{Kind: EnrollPassword, Label: "Second"}); e != nil {
		t.Fatal(e)
	}
	p := h.rec.waitCeremony(t, StepPassword, true)
	h.c.SubmitSecret("password", p.PromptID, testPassword)
	h.chooseNew("a second password")
	h.done()
	h.c.seams.committed = nil
	h.settleLock()
	if !slices.Contains(h.labels(), "Second") {
		t.Fatalf("the lock screen's slots: %v", h.labels())
	}
}

// G4, the race: SetSettings has copied the settings and not yet written
// them when OpenVaultFile(Y) selects Y and saves. Both land: the file names Y,
// by its path and its name, and holds the theme, and the next start opens Y.
// SetSettings sent no name, so the name of the vault selected meanwhile is
// neither put back nor emptied (site I, point 2). Under this change the
// open's save waits for the writer lock SetSettings holds while the hook
// runs, so the hook's wait always runs its 300 ms out: that is not a hang.
func TestASettingsSaveDoesNotPutAnOlderSelectionBack(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	var fired atomic.Bool
	var opened *Error
	finished := make(chan struct{})
	hook := func() {
		if !fired.CompareAndSwap(false, true) {
			return
		}
		go func() {
			opened = h.c.OpenVaultFile(y, "Y")
			close(finished)
		}()
		select {
		case <-finished:
		case <-time.After(300 * time.Millisecond):
		}
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	s := h.c.GetSettings()
	s.Theme, s.DisplayName = "dark", ""
	if e := h.c.SetSettings(s); e != nil {
		t.Fatalf("the settings save: %v", e)
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the selection did not return")
	}
	if opened != nil {
		t.Fatalf("the selection: %v", opened)
	}
	if f := loadSettings(data); f.VaultPath != y || f.Theme != "dark" || f.DisplayName != "Y" {
		t.Fatalf("the settings name %q (%q), theme %q", f.VaultPath, f.DisplayName, f.Theme)
	}
	if st := h.status(); st.DisplayName != "Y" {
		t.Fatalf("the status names %q", st.DisplayName)
	}
	opensAt(t, data, y)
}

// G4, the Busy case, no race: a selection that finds its file held is
// published Busy, and "Try again" (Reopen) lands it Locked. The selection is
// saved: the next start opens Y.
func TestABusySelectionIsSaved(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	held, err := keystore.Open(y)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(y, "Y"); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the selection of a held file: %v", e)
	}
	held.Close()
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != y {
		t.Fatalf("after try again: %+v", st)
	}
	if f := loadSettings(data); f.VaultPath != y {
		t.Fatalf("the settings name %q", f.VaultPath)
	}
	opensAt(t, data, y)
}

// G4, the table: each of the six writers of settings.json alone leaves the
// file equal to memory, and every save it makes is made under the writer
// lock (settingsMu). A writer that bypasses the two functions that order the
// writes (persistSettings, commitSettings) and saves its own copy leaves the
// file equal to memory when it runs alone, so the equality cannot see it: the
// hook in the save does (the specification's section 6 claimed the equality
// alone would; corrected by the mutation review, 2026-12-10).
func TestEverySettingsWriterLeavesTheFileEqualToMemory(t *testing.T) {
	h := newHarness(t, nil, nil)
	y := filepath.Join(t.TempDir(), "y.eks")
	makeVault(t, y, "the password of y")
	var cur atomic.Pointer[Core]
	cur.Store(h.c)
	var saves atomic.Int32
	hook := func() {
		n := saves.Add(1)
		if c := cur.Load(); c.settingsMu.TryLock() {
			c.settingsMu.Unlock()
			t.Errorf("save %d made outside the writer lock", n)
		}
	}
	settingsHook.Store(&hook)
	t.Cleanup(func() { settingsHook.Store(nil) })
	for _, w := range []struct {
		name  string
		write func()
	}{
		{"the selection", func() {
			if e := h.c.OpenVaultFile(y, "Y"); e != nil {
				t.Fatal(e)
			}
		}},
		{"the export stamp", func() { h.c.recordExport(3, []string{"00112233445566778899aabbccddeeff"}) }},
		{"the archive folder", func() { h.c.rememberArchiveFolder(h.dir) }},
		{"the close action", func() {
			if e := h.c.SetCloseAction(CloseTray); e != nil {
				t.Fatal(e)
			}
		}},
		{"the settings", func() {
			s := h.c.GetSettings()
			s.Theme, s.PreviewPane, s.DisplayName = "light", false, "Renamed"
			if e := h.c.SetSettings(s); e != nil {
				t.Fatal(e)
			}
		}},
	} {
		w.write()
		fileEqualsMemory(t, h.c, w.name)
	}
	// The install, the sixth: an import into a core of its own.
	srcA, _ := twoVaults(t)
	c, rec := freshCore(t, t.TempDir())
	cur.Store(c)
	importToLocked(t, c, rec, srcA, "A", "the password of a")
	fileEqualsMemory(t, c, "the install")
	if n := saves.Load(); n < 6 {
		t.Fatalf("only %d saves seen", n)
	}
}

// lostWithAnArchiveOpen is the setup of
// TestACreationRacedByAnOpenArchiveIsRefused: an archive open under the
// harness's vault, a lock, and the vault's file gone away, so the state is
// None with the archive still open. It returns the archive's ID and where
// the file went.
func lostWithAnArchiveOpen(t *testing.T) (h *harness, aid [16]byte, aside string) {
	t.Helper()
	h = newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	h.c.Lock()
	h.settleLock()
	aside = h.vault + ".aside"
	goneAway(t, h.c, func() {
		if err := os.Rename(h.vault, aside); err != nil {
			t.Fatal(err)
		}
	})
	aid, _ = parseID(id)
	return h, aid, aside
}

// oweReceipt seeds a receipt owed to the archive aid.
func oweReceipt(h *harness, aid [16]byte) {
	h.c.mu.Lock()
	h.c.owed[aid] = owedReceipt{seq: 7}
	h.c.mu.Unlock()
}

// stillHeld checks that the receipt owed to aid is still owed and the
// archive still open.
func stillHeld(t *testing.T, h *harness, aid [16]byte) {
	t.Helper()
	h.c.mu.Lock()
	_, owed := h.c.owed[aid]
	open := h.c.archives[aid] != nil
	h.c.mu.Unlock()
	if !owed || !open {
		t.Fatalf("the receipt owed %v, the archive open %v", owed, open)
	}
}

// G5, another file: with the vault lost and an archive open, an import and
// a selection of another path are refused vault.archives_open, as the
// contract says (APP.md, "An import is refused while any archive is open").
// Another path is refused by the gate (openRefusalLocked) even when its file
// is the lost vault's own: the handle's guard would let the same vault pass,
// so another vault alone would not show the gate's None case.
func TestALostVaultWithAnArchiveOpenRefusesAnotherFile(t *testing.T) {
	h, aid, aside := lostWithAnArchiveOpen(t)
	other := filepath.Join(t.TempDir(), "other.eks")
	makeVault(t, other, "the password of other")
	if e := h.c.ImportFile(other, "Other", MethodPassword, EnrollOptions{}, false); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("an import with an archive open: %v", e)
	}
	if e := h.c.OpenVaultFile(other, "Other"); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("a selection of another path with an archive open: %v", e)
	}
	b, err := os.ReadFile(aside)
	if err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.eks")
	if err := os.WriteFile(cp, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(cp, "Copy"); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("the vault's own copy at another path with an archive open: %v", e)
	}
	if st := h.status(); st.State != StateNone || st.MissingPath != h.vault {
		t.Fatalf("after the refusals: %+v", st)
	}
	h.c.mu.Lock()
	open := h.c.archives[aid] != nil
	h.c.mu.Unlock()
	if !open {
		t.Fatal("the archive was closed")
	}
}

// G5, the same vault back: its file put back and selected again at the same
// path. It is not another vault: the receipt stays owed and the archive open.
func TestALostVaultBackIsTheSameVault(t *testing.T) {
	h, aid, aside := lostWithAnArchiveOpen(t)
	oweReceipt(h, aid)
	if err := os.Rename(aside, h.vault); err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(h.vault, ""); e != nil {
		t.Fatalf("the vault back: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault {
		t.Fatalf("the vault back: %+v", st)
	}
	stillHeld(t, h, aid)
}

// G5, another vault at the same path: B's bytes where A's file was, an
// archive of A's open. The selection is refused vault.archives_open from the
// handle, nothing written: the receipt still owed, the archive still open.
func TestAnotherVaultAtTheSamePathWithAnArchiveOpenIsRefused(t *testing.T) {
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
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("another vault at the same path: %v", e)
	}
	if st := h.status(); st.State != StateNone || st.MissingPath != h.vault {
		t.Fatalf("the refusal wrote: %+v", st)
	}
	stillHeld(t, h, aid)
	ks, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatalf("the refused handle was left open: %v", err)
	}
	ks.Close()
}

// G5, a Busy in between: the lost vault's file back but held, so the
// selection is Busy; released, "Try again" opens it. It is still the same
// vault: the receipt stays owed and the archive open.
func TestALostVaultBackAfterABusyIsTheSameVault(t *testing.T) {
	h, aid, aside := lostWithAnArchiveOpen(t)
	oweReceipt(h, aid)
	if err := os.Rename(aside, h.vault); err != nil {
		t.Fatal(err)
	}
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.Reopen(); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the reopen of a held file: %v", e)
	}
	held.Close()
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault {
		t.Fatalf("after try again: %+v", st)
	}
	stillHeld(t, h, aid)
}

// G5's member 4 from Locked: an archive open under a Locked vault, a
// selection of the same path answers Busy (the vault's ID kept as busyID),
// released, "Try again". It is still the same vault: the receipt stays owed
// and the archive open. From None, as above, busyID is never set, so only
// this case holds knownIDLocked's Busy half.
func TestALockedVaultBackAfterABusyIsTheSameVault(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	h.c.Lock()
	h.settleLock()
	aid, _ := parseID(id)
	oweReceipt(h, aid)
	held, err := keystore.Open(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(h.vault, ""); !isCode(e, CodeVaultBusy) {
		held.Close()
		t.Fatalf("the selection of a held file: %v", e)
	}
	held.Close()
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("try again: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault {
		t.Fatalf("after try again: %+v", st)
	}
	stillHeld(t, h, aid)
}

// The family, member 2: an archive's open ends after a lock. It is not
// installed: the open answers vault.needs_unlock and no archive is open.
func TestAnArchivesOpenOvertakenByALockIsRefused(t *testing.T) {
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
	h.c.seams.opened = func() { h.c.LockNow(ReasonManual) }
	_, e = h.c.OpenArchive(id)
	h.c.seams.opened = nil
	if !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("an open overtaken by a lock: %v", e)
	}
	h.c.mu.Lock()
	open := len(h.c.archives)
	h.c.mu.Unlock()
	if open != 0 {
		t.Fatalf("%d archive(s) open after the lock", open)
	}
}

// The family, member 3: a merge's records converted, a lock lands before
// they are stored. Nothing of them is stored: the lock dropped every merge
// handle, and the ceremony does not put one back.
func TestAMergesRecordsConvertedBeforeALockAreNotStored(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	later := filepath.Join(h.dir, "later.eks")
	if e := h.exportBackup(later); e != nil {
		t.Fatal(e)
	}
	h.c.seams.converted = func() { h.c.LockNow(ReasonManual) }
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
	h.settleLock()
	h.c.mu.Lock()
	incoming := h.c.vault.incoming
	h.c.mu.Unlock()
	if incoming != nil {
		t.Fatalf("converted records stored after the lock: %d", len(incoming))
	}
}

// The family, member 7: another vault's file at the unchanged path while
// Locked, unlocked with its own password. The unlock resets as an open of
// another vault does: A's clean archive is closed.
func TestAnUnlockOfAnotherVaultAtThePathResets(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	h.c.Lock()
	h.settleLock()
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
	if _, id, _ := selectedVault(h.c); id != fileVaultID(t, b) {
		t.Fatalf("the unlock is not of B: %x", id)
	}
	h.c.mu.Lock()
	open := len(h.c.archives)
	h.c.mu.Unlock()
	if open != 0 {
		t.Fatalf("A's archive is still open under B: %d", open)
	}
}

// The family, member 2, the handle: an archive's open refused after a lock
// closes the archive it opened, so the next open after an unlock is not
// refused as busy.
func TestAnArchiveRefusedByALockIsClosed(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
	if e != nil {
		t.Fatal(e)
	}
	h.c.seams.opened = func() { h.c.LockNow(ReasonManual) }
	_, e = h.c.OpenArchive(id)
	h.c.seams.opened = nil
	if !isCode(e, CodeNeedsUnlock) {
		t.Fatalf("an open overtaken by a lock: %v", e)
	}
	h.settleLock()
	h.unlockWithPassword()
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the open after the unlock: %v", e)
	}
}

// The family, member 9's rider: copyFile removes its own half copy when it
// fails after its create (here, over the limit), and never a name it did not
// create. retire and stage no longer remove a name on its strength.
func TestCopyFileLeavesNoHalfCopy(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("ten bytes!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst, 4); err == nil {
		t.Fatal("a copy over the limit succeeded")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("a half copy was left: %v", err)
	}
	if err := os.WriteFile(dst, []byte("another's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst, 64); err == nil {
		t.Fatal("a copy over an existing name succeeded")
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "another's" {
		t.Fatalf("a name copyFile did not create was touched: %v", err)
	}
}
