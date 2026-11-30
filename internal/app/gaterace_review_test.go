package app

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The review's own interleavings of the repairs of the rename audit's second
// pass of 2026-11-30 (K1, K2), beside gaterace_test.go: the ones that file
// does not pin. Each forces its window with gateHook or beginHook, so none
// runs in parallel.

// lockedElsewhere is a harness's vault, Locked, kept elsewhere than the one
// place, with the bytes of its file: the vault an import over it replaces
// only with replace.
func lockedElsewhere(t *testing.T) (*harness, []byte) {
	t.Helper()
	h := newHarness(t, nil, nil)
	b, err := os.ReadFile(h.vault)
	if err != nil {
		t.Fatal(err)
	}
	return h, b
}

// untouched checks that the harness's vault is still the one configured,
// Locked, its file the bytes it had, and nothing staged or installed at the
// one place.
func untouched(t *testing.T, h *harness, was []byte) {
	t.Helper()
	if st := h.status(); st.State != StateLocked || st.Path != h.vault || st.RetiredCopies != 0 {
		t.Fatalf("the vault kept is not the one configured: %+v", st)
	}
	if got, err := os.ReadFile(h.vault); err != nil || !bytes.Equal(got, was) {
		t.Fatalf("the vault kept was touched: %v", err)
	}
	data := filepath.Join(h.dir, "data")
	if staged(data) {
		t.Fatal("a staged copy was left in the data folder")
	}
	if _, err := os.Stat(filepath.Join(data, "vault.eks")); err == nil {
		t.Fatal("something was installed at the one place")
	}
}

// K1, the import with replace against an archive opened meanwhile: A's
// import passes its first gate over a Locked vault with no archive open;
// before A's final hold the vault is unlocked, an archive opened, and the
// vault locked, the archive still open. A is refused vault.archives_open from
// that hold: its saves would land in the wrong registry.
func TestReviewAnImportWithReplaceRacedByAnOpenArchiveIsRefused(t *testing.T) {
	h, was := lockedElsewhere(t)
	src := filepath.Join(t.TempDir(), "a.eks")
	makeVault(t, src, "the password of a")
	atGate(t, "import", func() {
		h.unlockWithPassword()
		id, e := h.c.CreateArchive(filepath.Join(h.dir, "a.enf"), "A", compressionNormal)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := h.c.OpenArchive(id); e != nil {
			t.Fatal(e)
		}
		h.c.Lock()
		h.rec.waitState(t, StateLocked)
		// The archive's registration is a write to the vault's file.
		b, err := os.ReadFile(h.vault)
		if err != nil {
			t.Fatal(err)
		}
		was = b
	})
	if e := h.c.ImportFile(src, "A", MethodPassword, EnrollOptions{}, true); !isCode(e, CodeArchivesOpen) {
		t.Fatalf("an import with an archive opened meanwhile: %v", e)
	}
	untouched(t, h, was)
}

// K1, the import with replace against an unlock meanwhile: refused
// vault.unlocked from the final hold, the staged copy removed.
func TestReviewAnImportRacedByAnUnlockIsRefused(t *testing.T) {
	h, was := lockedElsewhere(t)
	src := filepath.Join(t.TempDir(), "a.eks")
	makeVault(t, src, "the password of a")
	atGate(t, "import", h.unlockWithPassword)
	if e := h.c.ImportFile(src, "A", MethodPassword, EnrollOptions{}, true); !isCode(e, CodeVaultUnlocked) {
		t.Fatalf("an import with an unlock meanwhile: %v", e)
	}
	h.c.Lock()
	h.rec.waitState(t, StateLocked)
	untouched(t, h, was)
}

// K1, the import without replace against a creation meanwhile, which ends
// Unlocked and is then locked: refused vault.exists, the created vault the
// one configured.
func TestReviewAnImportRacedByACreationIsRefused(t *testing.T) {
	data := t.TempDir()
	c, rec := freshCore(t, data)
	c.SetAppOrigin("wails://wails")
	src := filepath.Join(t.TempDir(), "a.eks")
	makeVault(t, src, "the password of a")
	def := filepath.Join(data, "vault.eks")
	atGate(t, "import", func() {
		rec.reset()
		if e := c.CreateVault("", "B", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); e != nil {
			t.Fatal(e)
		}
		p := rec.waitCeremony(t, StepPassword, true)
		c.SubmitSecret("password", p.PromptID, "a password")
		rec.waitCeremony(t, StepRecovery, false)
		rec.waitState(t, StateUnlocked)
		c.CancelUnlock()
		c.Lock()
		rec.waitState(t, StateLocked)
		rec.reset()
	})
	if e := c.ImportFile(src, "A", MethodPassword, EnrollOptions{}, false); !isCode(e, CodeVaultExists) {
		t.Fatalf("an import without replace over a vault created meanwhile: %v", e)
	}
	st := c.Status()
	if st.State != StateLocked || st.Path != def || st.DisplayName != "B" || st.RetiredCopies != 0 {
		t.Fatalf("the created vault is not the one configured: %+v", st)
	}
	if staged(data) {
		t.Fatal("a staged copy was left behind")
	}
}

// K1, the creation against a vault selected meanwhile (OpenVaultFile, the
// "open a vault kept elsewhere" of §2.1): refused vault.kept, nothing built.
func TestReviewACreationRacedByAVaultSelectedIsRefused(t *testing.T) {
	data := t.TempDir()
	c, _ := freshCore(t, data)
	c.SetAppOrigin("wails://wails")
	other := filepath.Join(t.TempDir(), "b.eks")
	makeVault(t, other, "the password of b")
	was, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	atGate(t, "create", func() {
		if e := c.OpenVaultFile(other, "B"); e != nil {
			t.Fatal(e)
		}
	})
	if e := c.CreateVault("", "A", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); !isCode(e, CodeVaultKept) {
		t.Fatalf("a creation with a vault selected meanwhile: %v", e)
	}
	if st := c.Status(); st.State != StateLocked || st.Path != other {
		t.Fatalf("the vault selected is not the one configured: %+v", st)
	}
	if got, err := os.ReadFile(other); err != nil || !bytes.Equal(got, was) {
		t.Fatal("the vault selected was touched")
	}
	if _, err := os.Stat(filepath.Join(data, "vault.eks")); err == nil || staged(data) {
		t.Fatal("the refused creation built something")
	}
}

// K1, the ordinary acts unchanged: an import with no vault and without
// replace, then one with replace over it, each installed; a creation with
// no vault, without replace, installed and Unlocked.
func TestReviewTheOrdinaryImportAndCreationStillLand(t *testing.T) {
	srcA, srcB := twoVaults(t)
	data := t.TempDir()
	c, rec := freshCore(t, data)
	def := filepath.Join(data, "vault.eks")
	importToLocked(t, c, rec, srcA, "A", "the password of a")
	if st := c.Status(); st.Path != def || st.DisplayName != "A" {
		t.Fatalf("the first import: %+v", st)
	}
	rec.reset()
	if e := c.ImportFile(srcB, "B", MethodPassword, EnrollOptions{}, true); e != nil {
		t.Fatal(e)
	}
	p := rec.waitCeremony(t, StepPassword, true)
	c.SubmitSecret("password", p.PromptID, "the password of b")
	rec.waitCeremony(t, StepDone, false)
	rec.waitState(t, StateLocked)
	if st := c.Status(); st.Path != def || st.DisplayName != "B" || st.RetiredCopies != 1 {
		t.Fatalf("the import with replace: %+v", st)
	}

	data2 := t.TempDir()
	c2, rec2 := freshCore(t, data2)
	c2.SetAppOrigin("wails://wails")
	if e := c2.CreateVault("", "New", EnrollOptions{Kind: EnrollPassword, Label: "pw"}, false); e != nil {
		t.Fatal(e)
	}
	p = rec2.waitCeremony(t, StepPassword, true)
	c2.SubmitSecret("password", p.PromptID, "a password")
	rec2.waitCeremony(t, StepRecovery, false)
	rec2.waitState(t, StateUnlocked)
	if st := c2.Status(); st.Path != filepath.Join(data2, "vault.eks") {
		t.Fatalf("the ordinary creation: %+v", st)
	}
}

// K2, the removal with a backup and a re-key: the same window as the plain
// removal's (gaterace_test.go), RemoveSlotAndRotate's commit never reached.
func TestReviewARekeyingRemovalWithABackupAfterTheOtherRecoveryKeyWentIsRefused(t *testing.T) {
	h, ds := backupVault(t, "", "R1", "R2")
	backup := filepath.Join(h.dir, "backup.eks")
	atBeginOnce(t, "remove", func() { h.removeByYubiKey("R2") })
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("R1").RecipientID, true, backup, true); e != nil {
		t.Fatalf("the pre-check saw R2: %v", e)
	}
	gen := h.generation()
	labels := h.labels()
	h.answerRecovery(ds[0])
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeNoRecoverySlot {
		t.Fatalf("the re-keying removal of the last recovery key with a backup: %+v", end)
	}
	if h.generation() != gen || !slices.Equal(h.labels(), labels) || !slices.Contains(labels, "R1") || h.owes() {
		t.Fatalf("the refused removal changed the vault: %v", h.labels())
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("the refused removal wrote a backup")
	}
}

// K2, the removal without a backup in the same window is not refused by the
// new check: two unentangled YubiKeys keep the invariant, so the last
// recovery key goes, as before.
func TestReviewARemovalWithoutABackupInTheWindowStillLands(t *testing.T) {
	h, ds := backupVault(t, "", "R1", "R2")
	atBeginOnce(t, "remove", func() { h.removeByYubiKey("R2") })
	h.rec.reset()
	if e := h.c.RemoveSlot(h.slot("R1").RecipientID, false, "", true); e != nil {
		t.Fatal(e)
	}
	h.answerRecovery(ds[0])
	h.done()
	if slices.Contains(h.labels(), "R1") {
		t.Fatalf("R1 stayed: %v", h.labels())
	}
}

// K2, changing the vault's password: the body's check is reachable, not only
// a backstop. A's pre-check sees the switch on and R1; before A begins, B
// turns the switch off and then removes R1, the last recovery key (two
// unentangled YubiKeys keep the invariant). A proves with the YubiKey and is
// refused vault.no_recovery_slot before a new password is asked.
func TestReviewAPasswordChangeAfterTheSwitchWentOffAndTheLastRecoveryKeyWentIsRefused(t *testing.T) {
	h, _ := backupVault(t, "the vault's password", "R1")
	backup := filepath.Join(h.dir, "backup.eks")
	atBeginOnce(t, "password", func() {
		h.rec.reset()
		if e := h.c.SetEntangled(false, false, "", false); e != nil {
			t.Fatalf("the switch off: %v", e)
		}
		h.answerTokenUnlock("123456")
		h.done()
		h.entangled = ""
		h.removeByYubiKey("R1")
	})
	h.rec.reset()
	if e := h.c.ChangeEntangledPassword(false, backup, false); e != nil {
		t.Fatalf("the pre-check saw the switch on and R1: %v", e)
	}
	mark := h.mark()
	h.answerTokenUnlock("123456")
	end := h.end()
	if end.Step != StepFailed || end.Error != CodeNoRecoverySlot {
		t.Fatalf("the password change with no recovery key left for its backup: %+v", end)
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.Choose {
			t.Fatalf("a new password was asked: %+v", s)
		}
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("a backup was written")
	}
}
