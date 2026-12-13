package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Nothing kept goes where Enfold clears (APP.md §3, A place Enfold clears;
// ruled 2026-12-12): no vault, backup or archive is created at, selected at
// or moved to a place Enfold clears by itself, and the refusal is decided
// before any hold of the state mutex.

// mkdirs makes each folder, and its parents, under the test's own folder.
func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

// predicateCore is a core that is never started: sweptPlace reads nothing
// but Deps, so the predicate is judged without a vault, a preview or a
// scavenge. The profile is made by the test, as the shell makes it in the
// application (main_windows.go sweepProfile); the core does not.
func predicateCore(t *testing.T, swept ...string) (c *Core, dir, data, profile string) {
	t.Helper()
	dir = t.TempDir()
	data = filepath.Join(dir, "data")
	profile = filepath.Join(data, profileDirName)
	mkdirs(t, profile, filepath.Join(data, "drag"))
	c, err := New(Deps{Events: &recorder{}, Clock: newFakeClock(), DataDir: data, Swept: swept})
	if err != nil {
		t.Fatal(err)
	}
	return c, dir, data, profile
}

// TestSweptPlaceThePredicate: every swept place and anything beneath it,
// a tail that is not there yet included, and nothing else: the data folder
// itself, the one place, a retired copy, a sibling whose name only begins
// like a swept one and a file whose name only begins like a swept file all
// stay legitimate.
func TestSweptPlaceThePredicate(t *testing.T) {
	c, dir, data, profile := predicateCore(t)
	root := c.dragRoot()
	settings := filepath.Join(data, "settings.json")
	if err := os.WriteFile(settings, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, filepath.Join(data, "WebView2x"), filepath.Join(data, "WebView2-old"), filepath.Join(data, "notes"))
	for _, p := range []string{
		profile,
		filepath.Join(profile, "v.eks"),
		filepath.Join(profile, "new", "deeper", "v.eks"),
		filepath.Join(data, "x", "..", profileDirName, "v.eks"),
		root,
		filepath.Join(root, "id", "items", "f"),
		settings,
		filepath.Join(data, "settings.json.tmp"),
	} {
		if !c.sweptPlace(p) {
			t.Errorf("%s was not judged a swept place", p)
		}
	}
	for _, p := range []string{
		"",
		data,
		filepath.Join(data, "vault.eks"),
		filepath.Join(data, "WebView2x", "v.eks"),
		filepath.Join(data, "WebView2-old", "v.eks"),
		filepath.Join(data, "vault-replaced-1-000.eks"),
		filepath.Join(data, "notes", "settings.json"),
		filepath.Join(data, "settings.json.bak"),
		filepath.Join(dir, "notes.txt"),
	} {
		if c.sweptPlace(p) {
			t.Errorf("%q was judged a swept place", p)
		}
	}
}

// TestSweptPlaceTheShellsList: Deps.Swept replaces the fallback profile, an
// empty entry is passed over rather than read as the working directory, and
// the core's own places (the settings and the drag root) stay swept
// whatever the shell names.
func TestSweptPlaceTheShellsList(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	elsewhere := filepath.Join(dir, "elsewhere")
	log := filepath.Join(data, "enfold.log")
	mkdirs(t, elsewhere, filepath.Join(data, profileDirName))
	c, err := New(Deps{Events: &recorder{}, Clock: newFakeClock(), DataDir: data, Swept: []string{elsewhere, "", log, log + ".1"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(elsewhere, "v.eks"),
		log,
		log + ".1",
		filepath.Join(data, "settings.json"),
		filepath.Join(c.dragRoot(), "v.eks"),
	} {
		if !c.sweptPlace(p) {
			t.Errorf("%s was not judged a swept place", p)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(data, profileDirName, "v.eks"), // named by the fallback only
		filepath.Join(wd, "v.eks"),                   // "" is not the working directory
		filepath.Join(data, "vault.eks"),
	} {
		if c.sweptPlace(p) {
			t.Errorf("%s was judged a swept place", p)
		}
	}
}

// noCeremony fails the test when a refused call left a ceremony behind:
// the refusal is made before any gate, so nothing is asked.
func noCeremony(t *testing.T, c *Core, what string) {
	t.Helper()
	if st := c.Status(); st.Ceremony != nil {
		t.Fatalf("%s left a ceremony: %+v", what, *st.Ceremony)
	}
}

// TestCreateVaultRefusesASweptPlace: a vault is never created in the
// profile, with or without replace, nor over the settings, which the same
// call's settings write would replace; the default place still begins its
// ceremony.
func TestCreateVaultRefusesASweptPlace(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	profile := filepath.Join(data, profileDirName)
	mkdirs(t, profile) // as the shell makes it
	c, rec := freshCore(t, data)
	first := EnrollOptions{Kind: EnrollPassword, Label: "Password"}
	for _, replace := range []bool{false, true} {
		if e := c.CreateVault(filepath.Join(profile, "v.eks"), "Mine", first, replace); !isCode(e, CodeSweptPlace) {
			t.Fatalf("CreateVault in the profile (replace %v): %v", replace, e)
		}
		noCeremony(t, c, "CreateVault in the profile")
		if st := c.Status(); st.State != StateNone {
			t.Fatalf("after the refusal: %s", st.State)
		}
		if staged(profile) {
			t.Fatal("the refused create staged a file in the profile")
		}
	}

	settings := filepath.Join(data, "settings.json")
	if err := saveSettings(data, loadSettings(data)); err != nil {
		t.Fatal(err)
	}
	was, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if e := c.CreateVault(settings, "Mine", first, true); !isCode(e, CodeSweptPlace) {
		t.Fatalf("CreateVault over the settings: %v", e)
	}
	noCeremony(t, c, "CreateVault over the settings")
	if now, err := os.ReadFile(settings); err != nil || string(now) != string(was) {
		t.Fatalf("the settings changed under a refused create: %q, %v", now, err)
	}
	if staged(data) {
		t.Fatal("the refused create staged a file in the data folder")
	}

	rec.reset()
	if e := c.CreateVault("", "Mine", first, false); e != nil {
		t.Fatalf("CreateVault at the one place: %v", e)
	}
	rec.waitCeremony(t, StepPassword, true)
	if e := c.CancelUnlock(); e != nil {
		t.Fatal(e)
	}
}

// TestOpenVaultFileRefusesASweptPlace: a copy of the vault in the profile
// is never selected where it is; the selection, in memory and on disk,
// stays the vault it was.
func TestOpenVaultFileRefusesASweptPlace(t *testing.T) {
	h := newHarness(t, nil, nil)
	data := h.c.deps.DataDir
	profile := filepath.Join(data, profileDirName)
	mkdirs(t, profile)
	copied := filepath.Join(profile, "copy.eks")
	if err := os.WriteFile(copied, h.vaultBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	was := h.status().Path
	if e := h.c.OpenVaultFile(copied, ""); !isCode(e, CodeSweptPlace) {
		t.Fatalf("OpenVaultFile in the profile: %v", e)
	}
	if now := h.status().Path; now != was {
		t.Fatalf("the selection moved from %s to %s", was, now)
	}
	if got := loadSettings(data).VaultPath; !samePlace(got, h.vault) {
		t.Fatalf("the settings name %q, want the vault %s", got, h.vault)
	}
}

// answer is one call's name and what it answered.
type answer struct {
	call string
	e    *Error
}

// backupActs is ExportBackup and every act that takes a backupPath, each
// asked to write its backup at p, in a fixed order. slot is the slot
// RemoveSlot names, well formed: the place answers before it is looked up.
func backupActs(c *Core, p, slot string) []answer {
	return []answer{
		{"ExportBackup", c.ExportBackup(p, false)},
		{"SetEntangled", c.SetEntangled(true, false, p, false)},
		{"ChangeEntangledPassword", c.ChangeEntangledPassword(false, p, false)},
		{"RemoveSlot", c.RemoveSlot(slot, false, p, false)},
		{"RotateNow", c.RotateNow(p, false)},
		{"ReplaceRecoveryKeys", c.ReplaceRecoveryKeys(p, false)},
	}
}

// TestBackupsRefuseASweptPlace: no backup is written into the profile or
// the drag-out staging root, Locked or Unlocked, and the refusal comes
// before any ceremony: nothing is asked and no file is made.
func TestBackupsRefuseASweptPlace(t *testing.T) {
	h := newHarness(t, nil, nil)
	profile := filepath.Join(h.c.deps.DataDir, profileDirName)
	mkdirs(t, profile)
	places := []string{filepath.Join(profile, "b.eks"), filepath.Join(h.c.dragRoot(), "b.eks")}
	for _, unlocked := range []bool{false, true} {
		if unlocked {
			h.unlockWithPassword()
		}
		for _, p := range places {
			for _, a := range backupActs(h.c, p, hexID([16]byte{1})) {
				if !isCode(a.e, CodeSweptPlace) {
					t.Errorf("%s with a backup at %s (unlocked %v): %v", a.call, p, unlocked, a.e)
				}
			}
			noCeremony(t, h.c, "a backup in a swept place")
			if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("a refused backup left %s: %v", p, err)
			}
		}
	}
}

// TestABackupBeneathTheDataFolder: a backup is refused anywhere in the data
// folder, which is Enfold's own, and not only directly in it (APP.md §3
// Keys, the entry of 2026-09-07); the answer stays params. The vault has a
// second password, so that RemoveSlot reaches the place (rekey_test.go
// TestBackupRefusals); SetEntangled and ChangeEntangledPassword are left
// out, since a password vault answers them before any backup is looked at.
func TestABackupBeneathTheDataFolder(t *testing.T) {
	h := passwordsHarness(t, 2)
	h.unlockWithPassword()
	second := h.slot("Second").RecipientID
	data := h.c.deps.DataDir
	mkdirs(t, filepath.Join(data, "sub"))
	for _, p := range []string{filepath.Join(data, "b.eks"), filepath.Join(data, "sub", "b.eks")} {
		for _, a := range []answer{
			{"ExportBackup", h.c.ExportBackup(p, false)},
			{"RemoveSlot", h.c.RemoveSlot(second, false, p, false)},
			{"RotateNow", h.c.RotateNow(p, false)},
			{"ReplaceRecoveryKeys", h.c.ReplaceRecoveryKeys(p, false)},
		} {
			if !isCode(a.e, CodeParams) {
				t.Errorf("%s with a backup at %s: %v", a.call, p, a.e)
			}
		}
		noCeremony(t, h.c, "a backup in the data folder")
	}
}

// TestCreateArchiveRefusesASweptPlace: no archive is created in the profile
// or the drag-out staging root: no file, no record, and the remembered
// folder of the New archive dialog stays where it was.
func TestCreateArchiveRefusesASweptPlace(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	profile := filepath.Join(h.c.deps.DataDir, profileDirName)
	mkdirs(t, profile, h.c.dragRoot())
	h.newArchive("Kept")
	before, e := h.c.ListArchives(true)
	if e != nil {
		t.Fatal(e)
	}
	folder := h.c.GetSettings().LastArchiveFolder
	for _, p := range []string{filepath.Join(profile, "a.efd"), filepath.Join(h.c.dragRoot(), "a.efd")} {
		if _, e := h.c.CreateArchive(p, "Lost", compressionNormal); !isCode(e, CodeSweptPlace) {
			t.Fatalf("CreateArchive at %s: %v", p, e)
		}
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("a refused create left %s: %v", p, err)
		}
	}
	after, e := h.c.ListArchives(true)
	if e != nil {
		t.Fatal(e)
	}
	if len(after) != len(before) {
		t.Fatalf("the list went from %d records to %d", len(before), len(after))
	}
	if got := h.c.GetSettings().LastArchiveFolder; got != folder {
		t.Fatalf("lastArchiveFolder moved from %q to %q", folder, got)
	}
}

// copyTo copies src to dst, a test's own files only.
func copyTo(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	mkdirs(t, filepath.Dir(dst))
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestLocateRefusesASweptPlace: a record is never moved onto a copy of its
// file in the profile; last_path still names the first file.
func TestLocateRefusesASweptPlace(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, p := h.newArchive("Kept")
	copied := filepath.Join(h.c.deps.DataDir, profileDirName, "a.efd")
	copyTo(t, p, copied)
	if e := h.c.Locate(id, copied); !isCode(e, CodeSweptPlace) {
		t.Fatalf("Locate into the profile: %v", e)
	}
	d, e := h.c.ArchiveDetails(id)
	if e != nil {
		t.Fatal(e)
	}
	if !samePlace(d.LastPath, p) {
		t.Fatalf("last_path is %s, want %s", d.LastPath, p)
	}
}

// TestOpenPathDoesNotFollowIntoTheDragRoot: a double-click on a copy of an
// archive inside the drag-out staging root, whose record names another
// place, would move last_path there through locateFor; it is refused, the
// record stays, and the reservation the call took is released, so the
// original opens by its row. The staging root is outside the data folder,
// as the application's is, or the data folder's own refusal would answer.
func TestOpenPathDoesNotFollowIntoTheDragRoot(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	id, p := h.newArchive("Kept")
	copied := filepath.Join(h.c.dragRoot(), "x", "items", "a.efd")
	copyTo(t, p, copied)
	if _, e := h.c.OpenPath(copied); !isCode(e, CodeSweptPlace) {
		t.Fatalf("OpenPath of a copy in the drag root: %v", e)
	}
	if got := h.recordPath(id); !samePlace(got, p) {
		t.Fatalf("last_path is %s, want %s", got, p)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the original did not open after the refusal: %v", e)
	}
}

// TestOpenPathInTheProfileAnswersAsBefore: a file in the profile is in the
// data folder, which OpenPath refuses before anything (archive.source_is_vault),
// as it did before swept places were ruled.
func TestOpenPathInTheProfileAnswersAsBefore(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	_, p := h.newArchive("Kept")
	copied := filepath.Join(h.c.deps.DataDir, profileDirName, "a.efd")
	copyTo(t, p, copied)
	if _, e := h.c.OpenPath(copied); !isCode(e, CodeSourceIsVault) {
		t.Fatalf("OpenPath of a file in the profile: %v", e)
	}
}

// TestSweptSourcesStayReadable: a source that is only read is never
// refused for its place, since importing a file out of a swept place is the
// way out of it: InspectFile answers the file's facts and ImportFile begins
// its ceremony.
func TestSweptSourcesStayReadable(t *testing.T) {
	h := newHarness(t, nil, nil)
	copied := filepath.Join(h.c.deps.DataDir, profileDirName, "copy.eks")
	mkdirs(t, filepath.Dir(copied))
	if err := os.WriteFile(copied, h.vaultBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	info, e := h.c.InspectFile(copied)
	if e != nil {
		t.Fatalf("InspectFile of a copy in the profile: %v", e)
	}
	if info.Kind != "vault" || !info.VaultMatches {
		t.Fatalf("the copy's facts: %+v", info)
	}
	h.rec.reset()
	if e := h.c.ImportFile(copied, "Copy", MethodPassword, EnrollOptions{}, true); e != nil {
		t.Fatalf("ImportFile of a copy in the profile: %v", e)
	}
	h.rec.waitCeremony(t, StepPassword, true)
	if e := h.c.CancelUnlock(); e != nil {
		t.Fatal(e)
	}
}

// TestTheSweptCheckTakesNoLock: the predicate opens every existing part of
// a path, and nothing waits for a disk while it holds the state mutex (R4),
// so every call it guards decides it before its first hold. With c.mu held
// by the test, each call with a path in the profile must still answer
// swept_place. Locate is left out: its marking hold comes first by design,
// and the check stands between its holds.
func TestTheSweptCheckTakesNoLock(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	profile := filepath.Join(h.c.deps.DataDir, profileDirName)
	mkdirs(t, profile)
	if err := os.WriteFile(filepath.Join(profile, "copy.eks"), h.vaultBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	in := func(name string) string { return filepath.Join(profile, name) }
	someone := hexID([16]byte{1})
	calls := map[string]func() *Error{
		"CreateVault": func() *Error {
			return h.c.CreateVault(in("v.eks"), "Mine", EnrollOptions{Kind: EnrollPassword, Label: "Password"}, true)
		},
		"OpenVaultFile":           func() *Error { return h.c.OpenVaultFile(in("copy.eks"), "") },
		"ExportBackup":            func() *Error { return h.c.ExportBackup(in("b.eks"), false) },
		"SetEntangled":            func() *Error { return h.c.SetEntangled(true, false, in("b.eks"), false) },
		"ChangeEntangledPassword": func() *Error { return h.c.ChangeEntangledPassword(false, in("b.eks"), false) },
		"RemoveSlot":              func() *Error { return h.c.RemoveSlot(someone, false, in("b.eks"), false) },
		"RotateNow":               func() *Error { return h.c.RotateNow(in("b.eks"), false) },
		"ReplaceRecoveryKeys":     func() *Error { return h.c.ReplaceRecoveryKeys(in("b.eks"), false) },
		"CreateArchive": func() *Error {
			_, e := h.c.CreateArchive(in("a.efd"), "Lost", compressionNormal)
			return e
		},
	}
	answers := make(chan answer, len(calls))
	h.c.mu.Lock()
	held := true
	release := func() {
		if held {
			held = false
			h.c.mu.Unlock()
		}
	}
	defer release()
	for name, call := range calls {
		go func() { answers <- answer{name, call()} }()
	}
	deadline := time.After(5 * time.Second)
	for range calls {
		select {
		case a := <-answers:
			if !isCode(a.e, CodeSweptPlace) {
				release()
				t.Fatalf("%s answered %v under a held mutex, want %s", a.call, a.e, CodeSweptPlace)
			}
		case <-deadline:
			release()
			t.Fatal("a call waited for the state mutex before deciding its place")
		}
	}
}

// The order of the answers at each call, the sources that stay readable,
// the legitimate places at the calls themselves, and what the predicate
// reads (the security review of swept_place, folded in here, 2026-12-12).

// TestSweptAnswersInOrder: params for a request that is malformed,
// then swept_place, then what the state refuses (the specification's 3.4).
// For a backup the place answers before the data folder's own refusal,
// which is params and would otherwise hide the reason.
func TestSweptAnswersInOrder(t *testing.T) {
	h := passwordsHarness(t, 2)
	data := h.c.deps.DataDir
	profile := filepath.Join(data, profileDirName)
	mkdirs(t, profile, filepath.Join(data, "sub"))
	second := h.slot("Second").RecipientID
	first := EnrollOptions{Kind: EnrollPassword, Label: "Password"}
	in := func(name string) string { return filepath.Join(profile, name) }

	// Locked: the place before vault.needs_unlock, the malformed before it.
	for _, a := range []struct {
		call string
		e    *Error
		want Code
	}{
		{"ExportBackup in the profile", h.c.ExportBackup(in("b.eks"), false), CodeSweptPlace},
		{"ExportBackup in the profile under a staging name", h.c.ExportBackup(in("vault.incoming-1.eks"), false), CodeSweptPlace},
		{"ExportBackup in the data folder", h.c.ExportBackup(filepath.Join(data, "b.eks"), false), CodeParams},
		{"ExportBackup beneath the data folder", h.c.ExportBackup(filepath.Join(data, "sub", "b.eks"), false), CodeParams},
		{"ExportBackup over the settings", h.c.ExportBackup(filepath.Join(data, "settings.json"), false), CodeSweptPlace},
		{"CreateVault under a staging name in the profile", h.c.CreateVault(in("vault.incoming-1.eks"), "Mine", first, false), CodeParams},
		{"CreateVault of no kind in the profile", h.c.CreateVault(in("v.eks"), "Mine", EnrollOptions{Label: "Password"}, false), CodeParams},
		{"CreateVault in the profile", h.c.CreateVault(in("v.eks"), "Mine", first, false), CodeSweptPlace},
		{"OpenVaultFile under a staging name in the profile", h.c.OpenVaultFile(in("vault.inspect-1.eks"), ""), CodeParams},
		{"OpenVaultFile of nothing in the profile", h.c.OpenVaultFile(in("missing.eks"), ""), CodeSweptPlace},
		{"SetEntangled off with a backup", h.c.SetEntangled(false, false, in("b.eks"), false), CodeParams},
		{"SetEntangled on with a backup in the profile", h.c.SetEntangled(true, false, in("b.eks"), false), CodeSweptPlace},
		{"RemoveSlot of no slot", h.c.RemoveSlot("zz", false, in("b.eks"), false), CodeParams},
		{"RemoveSlot with a backup in the profile", h.c.RemoveSlot(second, false, in("b.eks"), false), CodeSweptPlace},
		{"RotateNow with a backup in the profile", h.c.RotateNow(in("b.eks"), false), CodeSweptPlace},
		{"ReplaceRecoveryKeys with a backup in the profile", h.c.ReplaceRecoveryKeys(in("b.eks"), false), CodeSweptPlace},
		{"ChangeEntangledPassword with a backup in the profile", h.c.ChangeEntangledPassword(false, in("b.eks"), false), CodeSweptPlace},
		{"an act with no backup, Locked", h.c.RotateNow("", false), CodeNeedsUnlock},
	} {
		if !isCode(a.e, a.want) {
			t.Errorf("Locked: %s: %v, want %s", a.call, a.e, a.want)
		}
	}
	noCeremony(t, h.c, "a refused call")

	h.unlockWithPassword()
	id, _ := h.newArchive("Kept")
	create := func(p, name, method string) *Error {
		_, e := h.c.CreateArchive(p, name, method)
		return e
	}
	for _, a := range []struct {
		call string
		e    *Error
		want Code
	}{
		{"CreateArchive at a relative path", create(filepath.Join("WebView2", "a.efd"), "A", compressionNormal), CodeParams},
		{"CreateArchive in the profile with no name and no method", create(in("a.efd"), "", "no such method"), CodeSweptPlace},
		{"CreateArchive beside the profile with no name", create(filepath.Join(h.dir, "a.efd"), "", compressionNormal), CodeArchiveName},
		{"Locate of no archive", h.c.Locate("zz", in("a.efd")), CodeParams},
		{"Locate at a relative path", h.c.Locate(id, filepath.Join("WebView2", "a.efd")), CodeParams},
		{"Locate onto nothing in the profile", h.c.Locate(id, in("missing.efd")), CodeSweptPlace},
		{"Locate onto nothing beside the profile", h.c.Locate(id, filepath.Join(h.dir, "missing.efd")), CodeArchiveMissing},
		{"a backup in the data folder, Unlocked", h.c.RotateNow(filepath.Join(data, "sub", "b.eks"), false), CodeParams},
		{"a backup in the profile, Unlocked", h.c.RotateNow(in("b.eks"), false), CodeSweptPlace},
	} {
		if !isCode(a.e, a.want) {
			t.Errorf("Unlocked: %s: %v, want %s", a.call, a.e, a.want)
		}
	}
	noCeremony(t, h.c, "a refused call")
	if entries, err := os.ReadDir(profile); err != nil || len(entries) != 0 {
		t.Fatalf("the profile holds %d entries after the refusals (%v)", len(entries), err)
	}
}

// TestSweptSourcesKeepTheirAnswers: what is only read is never refused
// for its place. A backup in the profile and one in the drag root are
// inspected, verified and offered for merging as before; a file in the drag
// root is added to an archive as before; and a file in the profile, which
// is in the data folder, keeps the answer it had (archive.source_is_vault).
func TestSweptSourcesKeepTheirAnswers(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	profile := filepath.Join(h.c.deps.DataDir, profileDirName)
	drag := h.c.dragRoot()
	mkdirs(t, profile, drag)
	backup := filepath.Join(h.dir, "backup.eks")
	if e := h.exportBackup(backup); e != nil {
		t.Fatalf("a backup beside the data folder: %v", e)
	}
	id, _ := h.newArchive("Kept")
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatal(e)
	}
	text := filepath.Join(drag, "x", "items", "note.txt")
	mkdirs(t, filepath.Dir(text))
	if err := os.WriteFile(text, []byte("staged"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{profile, drag} {
		p := filepath.Join(dir, "backup.eks")
		copyTo(t, backup, p)
		info, e := h.c.InspectFile(p)
		if e != nil || info.Kind != FileKindBackup {
			t.Errorf("InspectFile(%s): %+v, %v", p, info, e)
		}
		h.rec.reset()
		if e := h.c.InspectRecords(p, false); e != nil {
			t.Errorf("InspectRecords(%s): %v, want its ceremony", p, e)
		} else {
			h.rec.waitCeremony(t, StepPassword, true)
			if e := h.c.CancelUnlock(); e != nil {
				t.Fatal(e)
			}
			h.end()
			h.ceremonyGone()
		}
	}
	// A source in the drag root is read as it was before.
	opID, e := h.c.AddFiles(id, rootID, []string{text}, PolicySkip)
	if e != nil {
		t.Fatalf("AddFiles from the drag root: %v", e)
	}
	if o := h.rec.waitOp(t, opID); o.Error != "" {
		t.Fatalf("AddFiles from the drag root ended %s", o.Error)
	}
	// A source in the profile is in the data folder: the older answer.
	inProfile := filepath.Join(profile, "note.txt")
	copyTo(t, text, inProfile)
	if _, e := h.c.AddFiles(id, rootID, []string{inProfile}, PolicySkip); !isCode(e, CodeSourceIsVault) {
		t.Errorf("AddFiles from the profile: %v, want %s", e, CodeSourceIsVault)
	}
	h.c.CloseAllArchives()

	// Locked: a backup in the profile is verified as before.
	h.lockAndSettle()
	h.rec.reset()
	if e := h.c.VerifyBackup(filepath.Join(profile, "backup.eks")); e != nil {
		t.Fatalf("VerifyBackup of a backup in the profile: %v, want its ceremony", e)
	}
	h.rec.waitCeremony(t, StepRecovery, true)
	if e := h.c.CancelUnlock(); e != nil {
		t.Fatal(e)
	}
}

// TestSweptLegitimatePlacesAtTheCalls: nothing that worked before is
// refused. The one place by its own name, another name in the data folder,
// a retired copy used where it is, an archive in a folder of the data
// folder whose name only begins like the profile's, a backup and an archive
// beside the data folder.
func TestSweptLegitimatePlacesAtTheCalls(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	mkdirs(t, filepath.Join(data, profileDirName), filepath.Join(data, "WebView2x"))
	c, rec := freshCore(t, data)
	first := EnrollOptions{Kind: EnrollPassword, Label: "Password"}
	for _, p := range []string{
		filepath.Join(data, "vault.eks"),
		filepath.Join(data, "kept-here.eks"),
		filepath.Join(data, "WebView2x", "v.eks"),
		filepath.Join(filepath.Dir(data), "elsewhere.eks"),
	} {
		rec.reset()
		if e := c.CreateVault(p, "Mine", first, false); e != nil {
			t.Fatalf("CreateVault(%s): %v, want its ceremony", p, e)
		}
		rec.waitCeremony(t, StepPassword, true)
		c.mu.Lock()
		cer := c.cer
		c.mu.Unlock()
		if cer == nil {
			t.Fatalf("CreateVault(%s) left no ceremony to cancel", p)
		}
		if e := c.CancelUnlock(); e != nil {
			t.Fatal(e)
		}
		<-cer.done // ended: the next create is not refused for it
		if staged(filepath.Dir(p)) {
			t.Fatalf("the cancelled create left a staged file beside %s", p)
		}
	}

	h := newHarness(t, nil, nil)
	hd := h.c.deps.DataDir
	mkdirs(t, filepath.Join(hd, profileDirName), filepath.Join(hd, "WebView2-old"))
	h.unlockWithPassword()
	id, arch := h.newArchive("Kept")
	for _, p := range []string{filepath.Join(hd, "WebView2-old", "a.efd"), filepath.Join(hd, "in-the-data-folder.efd"), filepath.Join(h.dir, "beside.efd")} {
		if _, e := h.c.CreateArchive(p, filepath.Base(p), compressionNormal); e != nil {
			t.Errorf("CreateArchive(%s): %v", p, e)
		}
	}
	moved := filepath.Join(hd, "WebView2-old", "moved.efd")
	copyTo(t, arch, moved)
	if e := h.c.Locate(id, moved); e != nil {
		t.Errorf("Locate onto a copy in the data folder, outside the swept places: %v", e)
	}
	if e := h.exportBackup(filepath.Join(h.dir, "b.eks")); e != nil {
		t.Errorf("a backup beside the data folder: %v", e)
	}

	// A retired copy, used where it is.
	retired := filepath.Join(hd, "vault-replaced-1-000.eks")
	if err := os.WriteFile(retired, h.vaultBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	h.lockAndSettle()
	if e := h.c.OpenVaultFile(retired, ""); e != nil {
		t.Fatalf("OpenVaultFile of a retired copy in the data folder: %v", e)
	}
	if got := h.status().Path; !samePlace(got, retired) {
		t.Fatalf("the vault selected is %s, want the retired copy %s", got, retired)
	}
}

// TestSweptPlaceReadsOnlyDeps: the predicate reads nothing but Deps,
// which New copies and nothing writes after, so it may be decided outside
// the state mutex once. With c.mu held it still answers, for a swept place
// and for a legitimate one, and it answers the same before and after the
// core is started. A place that is its volume's root has no identity to
// give (its parent is itself).
func TestSweptPlaceReadsOnlyDeps(t *testing.T) {
	c, dir, data, profile := predicateCore(t)
	swept, legit := filepath.Join(profile, "v.eks"), filepath.Join(data, "vault.eks")
	c.mu.Lock()
	got := make(chan [2]bool, 1)
	go func() { got <- [2]bool{c.sweptPlace(swept), c.sweptPlace(legit)} }()
	// A deadline, as TestTheSweptCheckTakesNoLock has: a predicate that took
	// the mutex would otherwise hang the package until go test's own timeout.
	var answer [2]bool
	select {
	case answer = <-got:
		c.mu.Unlock()
	case <-time.After(5 * time.Second):
		c.mu.Unlock()
		t.Fatal("the predicate waited for the state mutex")
	}
	if answer != [2]bool{true, false} {
		t.Fatalf("under a held mutex the predicate answered %v", answer)
	}
	before := c.sweptPlaces()
	if _, err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	after := c.sweptPlaces()
	if len(before) != len(after) {
		t.Fatalf("the places changed at Start: %q, then %q", before, after)
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("the places changed at Start: %q, then %q", before, after)
		}
	}
	if vol := filepath.VolumeName(dir); vol != "" {
		if id := sweptID(vol + string(filepath.Separator)); id != nil {
			t.Errorf("the root of %s gave an identity, which every path on the volume passes through", vol)
		}
	}
}
