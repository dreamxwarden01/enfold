package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The tests of the repairs of the rename audit's second pass of 2026-11-30:
// an import's and a creation's "a vault is already here" decided again under
// the hold that creates the ceremony, and at the install (K1), and a backup's
// "a recovery key stays" decided again from the handle that proved (K2). Each
// forces its interleaving with a package hook (gateHook, beginHook), so none
// runs in parallel.

// atGate runs f once, the first time an import or a creation of kind
// reaches its final hold: after its first gate has released the state mutex
// and before the hold that creates the ceremony. A compare-and-swap, not a
// sync.Once: f is itself an import or a creation, which comes back through
// the hook, and a Once called from inside its own Do never returns.
func atGate(t *testing.T, kind string, f func()) {
	t.Helper()
	var fired atomic.Bool
	h := func(k string) {
		if k == kind && fired.CompareAndSwap(false, true) {
			f()
		}
	}
	gateHook.Store(&h)
	t.Cleanup(func() { gateHook.Store(nil) })
}

// atBeginOnce is atBegin for an f that is itself an act of the same kind,
// for the same reason as atGate.
func atBeginOnce(t *testing.T, kind string, f func()) {
	t.Helper()
	var fired atomic.Bool
	h := func(k string) {
		if k == kind && fired.CompareAndSwap(false, true) {
			f()
		}
	}
	beginHook.Store(&h)
	t.Cleanup(func() { beginHook.Store(nil) })
}

// importToLocked imports the vault file src with its password, without
// replace, and waits for the import to end Locked: the other caller's whole
// act, run inside the window.
func importToLocked(t *testing.T, c *Core, rec *recorder, src, name, password string) {
	t.Helper()
	rec.reset()
	if e := c.ImportFile(src, name, MethodPassword, EnrollOptions{}, false); e != nil {
		t.Fatalf("the other import: %v", e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	if e := c.SubmitSecret("password", p.PromptID, password); e != nil {
		t.Fatalf("the other import's password: %v", e)
	}
	rec.waitCeremony(t, StepDone, false)
	rec.waitState(t, StateLocked)
	rec.reset()
}

// goneAway makes the vault's file go away under a Locked core, as a drive
// pulled does: the handle is closed as Reopen closes it, then change is done
// to the file (moved away, or overwritten), then Reopen judges what is left.
// The handle is closed by hand first because Windows refuses to move or
// rewrite a file still open.
func goneAway(t *testing.T, c *Core, change func()) {
	t.Helper()
	c.mu.Lock()
	ks := c.vault.ks
	c.vault.ks = nil
	c.mu.Unlock()
	if ks != nil {
		ks.Close()
	}
	change()
	c.Reopen() // refused as the file is: the state is None, its path named as missing
	if st := c.Status(); st.State != StateNone || st.MissingPath == "" {
		t.Fatalf("the vault did not go away: %+v", st)
	}
}

// twoVaults are two vault files to import, A's and B's, in a folder of
// their own.
func twoVaults(t *testing.T) (a, b string) {
	t.Helper()
	dir := t.TempDir()
	a, b = filepath.Join(dir, "a.eks"), filepath.Join(dir, "b.eks")
	makeVault(t, a, "the password of a")
	makeVault(t, b, "the password of b")
	return a, b
}

// keptAs checks that the vault configured is B's at path, Locked, its file
// the bytes it had, nothing retired and nothing staged in the folders named.
func keptAs(t *testing.T, c *Core, path, name string, bytesWere []byte, dirs ...string) {
	t.Helper()
	st := c.Status()
	if st.State != StateLocked || st.Path != path || st.DisplayName != name || st.RetiredCopies != 0 || st.DamagedCopyPath != "" {
		t.Fatalf("B's vault is not the one configured: %+v", st)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, bytesWere) {
		t.Fatalf("B's vault was touched: %v", err)
	}
	for _, d := range dirs {
		if staged(d) {
			t.Fatalf("a staged copy was left in %s", d)
		}
	}
}

// K1, the import: A's import, without replace, passes its first gate with no
// vault; B's import lands and ends Locked before A's final hold. A is refused
// vault.exists, the code a second import without replace gets, from that
// hold: B's vault untouched and still the one configured, A's staged copy
// removed, no ceremony begun.
func TestAnImportRacedByAnotherImportIsRefused(t *testing.T) {
	srcA, srcB := twoVaults(t)
	data := t.TempDir()
	c, rec := freshCore(t, data)
	def := filepath.Join(data, "vault.eks")
	atGate(t, "import", func() { importToLocked(t, c, rec, srcB, "B", "the password of b") })
	if e := c.ImportFile(srcA, "A", MethodPassword, EnrollOptions{}, false); !isCode(e, CodeVaultExists) {
		t.Fatalf("A's import over B's vault without replace: %v", e)
	}
	bytesB, err := os.ReadFile(def)
	if err != nil {
		t.Fatal(err)
	}
	keptAs(t, c, def, "B", bytesB, data)
	// B's ceremony had ended before A's final hold, so a ceremony installed
	// now would be A's, waiting for its password.
	c.mu.Lock()
	begun := c.cer != nil
	c.mu.Unlock()
	if begun {
		t.Fatal("A's import began a ceremony")
	}
	// And from the first gate now, as before.
	if e := c.ImportFile(srcA, "A", MethodPassword, EnrollOptions{}, false); !isCode(e, CodeVaultExists) {
		t.Fatalf("a second import without replace: %v", e)
	}
	keptAs(t, c, def, "B", bytesB, data)
}

// K1, the creation against a vault installed meanwhile: A's creation, with
// and without replace, passes its first gate with no vault; B's import lands
// and ends Locked before A's final hold. A is refused vault.kept, the code a
// creation over a vault kept gets: B's vault untouched, nothing built.
func TestACreationRacedByAnImportIsRefused(t *testing.T) {
	for _, replace := range []bool{false, true} {
		_, srcB := twoVaults(t)
		data := t.TempDir()
		c, rec := freshCore(t, data)
		c.SetAppOrigin("wails://wails")
		def := filepath.Join(data, "vault.eks")
		atGate(t, "create", func() { importToLocked(t, c, rec, srcB, "B", "the password of b") })
		if e := c.CreateVault("", "A", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, replace); !isCode(e, CodeVaultKept) {
			t.Fatalf("A's creation over B's vault (replace=%v): %v", replace, e)
		}
		bytesB, err := os.ReadFile(def)
		if err != nil {
			t.Fatal(err)
		}
		keptAs(t, c, def, "B", bytesB, data)
	}
}

// K1, the creation against an archive opened meanwhile: the vault kept
// elsewhere is absent when A's creation passes its first gate (None, no
// archive open); before A's final hold the file comes back, is unlocked, an
// archive is opened, the vault is locked and its file
// goes away again, the archive still open over a vault that is None. A is
// refused vault.archives_open from that hold, nothing built at its place.
// The same race leaving the vault Locked is refused vault.kept, the first
// of the creation's rules.
func TestACreationRacedByAnOpenArchiveIsRefused(t *testing.T) {
	h := newHarness(t, nil, nil)
	aside := h.vault + ".aside"
	goneAway(t, h.c, func() {
		if err := os.Rename(h.vault, aside); err != nil {
			t.Fatal(err)
		}
	})
	h.c.SetAppOrigin("wails://wails")
	place := filepath.Join(t.TempDir(), "new.eks")
	var id string
	n := 0
	back := func() {
		if err := os.Rename(aside, h.vault); err != nil {
			t.Fatal(err)
		}
		if e := h.c.Reopen(); e != nil {
			t.Fatalf("the vault back: %v", e)
		}
		h.unlockWithPassword()
		var e *Error
		n++
		id, e = h.c.CreateArchive(filepath.Join(h.dir, fmt.Sprintf("a%d.enf", n)), "A", compressionNormal)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := h.c.OpenArchive(id); e != nil {
			t.Fatal(e)
		}
		h.c.Lock()
		h.rec.waitState(t, StateLocked)
	}
	atGate(t, "create", func() {
		back()
		goneAway(t, h.c, func() {
			if err := os.Rename(h.vault, aside); err != nil {
				t.Fatal(err)
			}
		})
	})
	if e := h.c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("a creation with an archive opened meanwhile: %v", e)
	}
	if _, err := os.Stat(place); err == nil || staged(filepath.Dir(place)) {
		t.Fatal("the refused creation built something")
	}
	h.c.mu.Lock()
	open := len(h.c.archives)
	h.c.mu.Unlock()
	if open != 1 {
		t.Fatalf("the archive opened meanwhile: %d open", open)
	}

	// The vault left Locked with the archive open: vault.kept answers first.
	// The file is still away from the first race, the vault None.
	if e := h.c.CloseArchive(id); e != nil {
		t.Fatal(e)
	}
	atGate(t, "create", back)
	if e := h.c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); !isCode(e, CodeVaultKept) {
		t.Fatalf("a creation with a vault and an archive back meanwhile: %v", e)
	}
	if _, err := os.Stat(place); err == nil || staged(filepath.Dir(place)) {
		t.Fatal("the refused creation built something")
	}
	if st := h.status(); st.State != StateLocked || st.Path != h.vault {
		t.Fatalf("the vault come back is not the one configured: %+v", st)
	}
}

// K1, the creation against vault.kept's damaged rule: A's creation elsewhere
// passes its first gate with no vault; before its final hold B's vault is
// installed and its file is then found damaged (None, the damaged file named
// at the one place). A is refused vault.kept: a damaged vault is rebuilt at
// its own place and nowhere else. A creation at that place without replace
// passed every rule of the final hold (its absent-destination check was made
// before B's install), and is refused vault.exists by the install, the third
// lock: the damaged file is left as it is, nothing retired.
func TestACreationRacedByADamagedVaultIsRefused(t *testing.T) {
	for _, here := range []bool{false, true} {
		_, srcB := twoVaults(t)
		data := t.TempDir()
		c, rec := freshCore(t, data)
		c.SetAppOrigin("wails://wails")
		def := filepath.Join(data, "vault.eks")
		junk := []byte("not a keystore at all")
		atGate(t, "create", func() {
			importToLocked(t, c, rec, srcB, "B", "the password of b")
			goneAway(t, c, func() {
				if err := os.WriteFile(def, junk, 0o600); err != nil {
					t.Fatal(err)
				}
			})
			if st := c.Status(); !st.Damaged || st.MissingPath != def {
				t.Fatalf("the vault is not damaged: %+v", st)
			}
		})
		if !here {
			place := filepath.Join(t.TempDir(), "new.eks")
			if e := c.CreateVault(place, "A", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); !isCode(e, CodeVaultKept) {
				t.Fatalf("a creation elsewhere with a damaged vault meanwhile: %v", e)
			}
			if _, err := os.Stat(place); err == nil || staged(filepath.Dir(place)) {
				t.Fatal("the refused creation built something")
			}
		} else {
			rec.reset()
			if e := c.CreateVault("", "A", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); e != nil {
				t.Fatalf("a creation at the damaged vault's place begins: %v", e)
			}
			p := rec.waitCeremony(t, StepPassword, true)
			c.SubmitSecret("password", p.PromptID, "a password")
			end := rec.waitCeremony(t, StepFailed, false)
			if end.Error != CodeVaultExists {
				t.Fatalf("the install over the damaged file without replace: %+v", end)
			}
			rec.waitState(t, StateNone)
		}
		got, err := os.ReadFile(def)
		if err != nil || !bytes.Equal(got, junk) {
			t.Fatalf("the damaged file was touched: %v", err)
		}
		if st := c.Status(); st.State != StateNone || !st.Damaged || st.DamagedCopyPath != "" || st.RetiredCopies != 0 {
			t.Fatalf("after the refusal: %+v", st)
		}
		if staged(data) {
			t.Fatal("a staged copy was left behind")
		}
	}
}

// K1, the third lock alone: a creation without replace whose place was empty
// when it began finds a file there at the install (another process put it
// there during the prompt) and is refused vault.exists, the file left as it
// is; with replace the same file is retired, as before.
func TestACreationsInstallRefusesAFileThatAppeared(t *testing.T) {
	for _, replace := range []bool{false, true} {
		data := t.TempDir()
		c, rec := freshCore(t, data)
		c.SetAppOrigin("wails://wails")
		place := filepath.Join(t.TempDir(), "new.eks")
		if e := c.CreateVault(place, "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, replace); e != nil {
			t.Fatal(e)
		}
		p := rec.waitCeremony(t, StepPassword, true)
		stranger := []byte("someone else's file")
		if err := os.WriteFile(place, stranger, 0o600); err != nil {
			t.Fatal(err)
		}
		c.SubmitSecret("password", p.PromptID, "a password")
		if !replace {
			end := rec.waitCeremony(t, StepFailed, false)
			if end.Error != CodeVaultExists {
				t.Fatalf("the install over a file that appeared: %+v", end)
			}
			rec.waitState(t, StateNone)
			if got, err := os.ReadFile(place); err != nil || !bytes.Equal(got, stranger) {
				t.Fatalf("the file that appeared was touched: %v", err)
			}
			if staged(filepath.Dir(place)) {
				t.Fatal("the built file was left behind")
			}
			continue
		}
		rec.waitCeremony(t, StepRecovery, false)
		rec.waitState(t, StateUnlocked)
		if st := c.Status(); st.Path != place || !st.HasPasswordSlot {
			t.Fatalf("the creation with replace: %+v", st)
		}
	}
}

// backupVault is an unlocked vault of two YubiKeys, their switch on when
// password is not empty, and the recovery keys named: the card holds the
// first YubiKey's key, the second is another card's, never asked for. The
// digits of the first recovery key come back.
func backupVault(t *testing.T, password string, recovery ...string) (*harness, []string) {
	t.Helper()
	card, pub := cardWithKey("123456")
	_, pub2 := cardWithKey("654321")
	specs := []keystore.SlotSpec{
		keystore.HardwareSlot{PublicKey: pub, Label: "Test key"},
		keystore.HardwareSlot{PublicKey: pub2, Label: "Other key"},
	}
	var ds []string
	for _, label := range recovery {
		r, d := newRecoverySpec(t, label)
		specs = append(specs, r)
		ds = append(ds, d)
	}
	h := rekeyHarness(t, readerWith(card), password, ds[0], specs...)
	h.unlockWithToken()
	h.ceremonyGone()
	return h, ds
}

// removeByYubiKey removes the method labelled label, proved by the YubiKey,
// and waits for it to end Done: the other caller's act, run in the window.
func (h *harness) removeByYubiKey(label string) {
	h.t.Helper()
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot(label).RecipientID, false, "", false); e != nil {
		h.t.Fatalf("the other removal: %v", e)
	}
	h.answerTokenUnlock("123456")
	h.done()
	h.rec.reset()
}

// K2, the removal: an unentangled vault of two YubiKeys and recovery keys R1,
// R2, R3. The ordinary removal with a backup lands and writes it (R3). Then
// A asks to remove R1 with a backup, its pre-check seeing R2; B removes R2
// before A begins; A proves with R1. A is refused vault.no_recovery_slot, the
// pre-check's code, from the handle that proved, before anything is written:
// R1 still held, the generation unchanged, no backup written.
func TestARemovalWithABackupAfterTheOtherRecoveryKeyWentIsRefused(t *testing.T) {
	h, ds := backupVault(t, "", "R1", "R2", "R3")
	ordinary := filepath.Join(h.dir, "ordinary.eks")
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("R3").RecipientID, false, ordinary, false); e != nil {
		t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	if end := h.done(); !end.BackedUp || end.BackupError != "" {
		t.Fatalf("the ordinary removal with a backup: %+v", end)
	}
	if _, err := os.Stat(ordinary); err != nil {
		t.Fatal("the ordinary removal wrote no backup")
	}

	backup := filepath.Join(h.dir, "backup.eks")
	atBeginOnce(t, "remove", func() { h.removeByYubiKey("R2") })
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("R1").RecipientID, false, backup, true); e != nil {
		t.Fatalf("the pre-check saw R2: %v", e)
	}
	gen := h.generation()
	labels := h.labels()
	h.answerRecovery(ds[0])
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeNoRecoverySlot {
		t.Fatalf("the removal of the last recovery key with a backup: %+v", end)
	}
	if h.generation() != gen || !slices.Equal(h.labels(), labels) || h.owes() {
		t.Fatalf("the refused removal changed the vault: generation %d (was %d), %v", h.generation(), gen, h.labels())
	}
	if !slices.Contains(h.labels(), "R1") {
		t.Fatalf("R1 is gone: %v", h.labels())
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("the refused removal wrote a backup")
	}
	// And from the pre-check now, as before.
	if e := h.c.RemoveSlot(h.slot("R1").RecipientID, false, backup, true); !isCode(e, CodeNoRecoverySlot) {
		t.Fatalf("the pre-check with R1 the last: %v", e)
	}
}

// K2, the other acts that take a backup and remove no recovery key: the
// re-key and turning the vault's password on, on an unentangled vault of two
// YubiKeys and R1. Each pre-check sees R1; B removes R1, the last recovery
// key, before the act begins (two unentangled YubiKeys keep the invariant);
// the act proves with the YubiKey and is refused vault.no_recovery_slot from
// the handle, before a new password is asked and before anything is
// written. Before the repair the re-key landed and only its backup was
// refused; turning the password on was refused by the keystore's invariant
// at the commit, after the new password was asked. Changing the password
// cannot meet the window: on an entangled vault of YubiKeys the last
// recovery key is not removable (FORMAT §6.4), which the last part shows.
func TestABackupActAfterTheLastRecoveryKeyWentIsRefused(t *testing.T) {
	for _, act := range []struct {
		kind  string
		begin func(h *harness, backup string) *Error
	}{
		{"rotate", func(h *harness, backup string) *Error { return h.c.RotateNow(backup, false) }},
		{"entangle", func(h *harness, backup string) *Error { return h.c.SetEntangled(true, false, backup, false) }},
	} {
		h, _ := backupVault(t, "", "R1")
		backup := filepath.Join(h.dir, "backup.eks")
		atBegin(t, act.kind, func() { h.removeByYubiKey("R1") })
		h.rec.reset()
		if e := act.begin(h, backup); e != nil {
			t.Fatalf("%s: the pre-check saw R1: %v", act.kind, e)
		}
		gen := h.generation()
		labels := h.labels()
		mark := h.mark()
		h.answerTokenUnlock("123456")
		end := h.end()
		if end.Step != StepFailed || end.Error != CodeNoRecoverySlot {
			t.Fatalf("%s with no recovery key left for its backup: %+v", act.kind, end)
		}
		for _, s := range h.ceremoniesSince(mark) {
			if s.Choose {
				t.Fatalf("%s asked for a new password: %+v", act.kind, s)
			}
		}
		if h.generation() != gen || !slices.Equal(h.labels(), labels) || h.status().Entangled || h.owes() {
			t.Fatalf("%s changed the vault: generation %d (was %d), %v", act.kind, h.generation(), gen, h.labels())
		}
		if slices.Contains(labels, "R1") {
			t.Fatalf("%s: R1 was not removed in the window: %v", act.kind, labels)
		}
		if _, err := os.Stat(backup); err == nil {
			t.Fatalf("%s wrote a backup", act.kind)
		}
		beginHook.Store(nil)
	}

	h, _ := backupVault(t, "the vault's password", "R1")
	if e := h.c.RemoveSlot(h.slot("R1").RecipientID, false, "", false); !isCode(e, CodeInvariant) {
		t.Fatalf("the last recovery key of an entangled vault of YubiKeys: %v", e)
	}
}

// The same shape in OpenVaultFile and Reopen (the review of the second
// pass's repair): each decides its gate and releases the state mutex, and
// the open closes the old handle and writes Locked, the path and the facts
// under later holds. An unlock that lands in between keeps its session
// only because those holds decide the gate again (openVaultFileGated).

// stillUnlocked checks that the harness's vault is Unlocked, its session
// live and its path the one configured, and then locks it.
func stillUnlocked(t *testing.T, h *harness) {
	t.Helper()
	h.c.mu.Lock()
	state, live, path := h.c.vault.state, h.c.vault.sess != nil && h.c.vault.ks != nil, h.c.vault.path
	h.c.mu.Unlock()
	if state != StateUnlocked || !live || path != h.vault {
		t.Fatalf("the unlock was written over: state %v, session and handle live %v, path %s", state, live, path)
	}
	h.c.Lock()
	h.rec.waitState(t, StateLocked)
	if st := h.status(); st.Path != h.vault {
		t.Fatalf("after the lock, the vault configured is %s", st.Path)
	}
}

// An unlock that lands before the open's first hold, or before its last:
// OpenVaultFile of another vault is refused vault.unlocked, nothing closed
// or written.
func TestAnOpenVaultFileRacedByAnUnlockIsRefused(t *testing.T) {
	for _, at := range []string{"open", "opened"} {
		t.Run(at, func(t *testing.T) {
			h := newHarness(t, nil, nil)
			other := filepath.Join(t.TempDir(), "x.eks")
			makeVault(t, other, "the password of x")
			atGate(t, at, h.unlockWithPassword)
			if e := h.c.OpenVaultFile(other, "X"); !isCode(e, CodeVaultUnlocked) {
				t.Fatalf("an open with an unlock meanwhile: %v", e)
			}
			stillUnlocked(t, h)
		})
	}
}

// An unlock begun before the open's last hold, its ceremony waiting for
// the password: OpenVaultFile is refused ceremony.in_progress, and the unlock
// cancelled leaves the vault configured as it was.
func TestAnOpenVaultFileRacedByAnUnlockBegunIsRefused(t *testing.T) {
	h := newHarness(t, nil, nil)
	other := filepath.Join(t.TempDir(), "x.eks")
	makeVault(t, other, "the password of x")
	atGate(t, "opened", func() {
		h.rec.reset()
		if e := h.c.BeginUnlock(MethodPassword); e != nil {
			t.Errorf("begin: %v", e)
			return
		}
		h.rec.waitCeremony(t, StepPassword, true)
	})
	if e := h.c.OpenVaultFile(other, "X"); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("an open with an unlock begun meanwhile: %v", e)
	}
	if e := h.c.CancelUnlock(); e != nil {
		t.Fatal(e)
	}
	h.rec.waitState(t, StateLocked)
	if st := h.status(); st.Path != h.vault {
		t.Fatalf("the vault configured is %s", st.Path)
	}
}

// Reopen of a Locked vault, an unlock landing before the open's first
// hold: refused ceremony.in_progress, the session kept. Before its last hold
// the open holds the vault's own file, which an unlock cannot then read
// (vault.busy), so there an unlock begun stands in for one landed.
func TestAReopenRacedByAnUnlockIsRefused(t *testing.T) {
	h := newHarness(t, nil, nil)
	atGate(t, "open", h.unlockWithPassword)
	if e := h.c.Reopen(); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("a reopen with an unlock meanwhile: %v", e)
	}
	stillUnlocked(t, h)
}

func TestAReopenRacedByAnUnlockBegunIsRefused(t *testing.T) {
	h := newHarness(t, nil, nil)
	var prompt string
	atGate(t, "opened", func() {
		h.rec.reset()
		if e := h.c.BeginUnlock(MethodPassword); e != nil {
			t.Errorf("begin: %v", e)
			return
		}
		prompt = h.rec.waitCeremony(t, StepPassword, true).PromptID
	})
	if e := h.c.Reopen(); !isCode(e, CodeCeremonyRunning) {
		t.Fatalf("a reopen with an unlock begun meanwhile: %v", e)
	}
	// The unlock goes on from its prompt, the reopen's handle closed.
	if e := h.c.SubmitSecret("password", prompt, testPassword); e != nil {
		t.Fatal(e)
	}
	h.rec.waitState(t, StateUnlocked)
	stillUnlocked(t, h)
}

// The controls: with nothing in the window, OpenVaultFile and Reopen land.
func TestAnOpenVaultFileAndAReopenUnracedLand(t *testing.T) {
	h := newHarness(t, nil, nil)
	if e := h.c.Reopen(); e != nil {
		t.Fatalf("reopen: %v", e)
	}
	other := filepath.Join(t.TempDir(), "x.eks")
	makeVault(t, other, "the password of x")
	if e := h.c.OpenVaultFile(other, "X"); e != nil {
		t.Fatalf("open: %v", e)
	}
	if st := h.status(); st.State != StateLocked || st.Path != other {
		t.Fatalf("after the open: %+v", st)
	}
}
