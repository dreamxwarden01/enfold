package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The vault file's place and the files that arrive from elsewhere
// (APP.md §2.1, One vault): one keystore per Windows user at
// defaultVaultPath; a vault or a backup imported by proving it first on a
// staged copy and installing it only then; the setup that turns an
// adopted backup into a vault; a backup verified without touching
// anything.

const (
	incomingPrefix = "vault.incoming-" // <prefix><id>.eks: an import or a build, beside its destination, until installed
	inspectPrefix  = "vault.inspect-"  // <prefix><id>.eks: a copy being inspected or verified, removed after
	retiredPrefix  = "vault-replaced-" // <prefix><unix>-<n>.eks: a vault kept as a dated copy
	damagedPrefix  = "vault-damaged-"  // <prefix><unix>-<n>.eks: the vault's own file, refused, kept for salvage
	otherPrefix    = "file-replaced-"  // <prefix><unix>-<n>.bin: something else that sat at a chosen place
)

// maxKeystoreBytes bounds what is copied into the data folder: a keystore
// is kilobytes to a few megabytes; anything larger is not one.
const maxKeystoreBytes = 64 << 20

// reservedName reports a path that names one of the staging files, which
// can never be the vault: an import would remove it.
func reservedName(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(base, incomingPrefix) || strings.HasPrefix(base, inspectPrefix)
}

// stagingName is a fresh name for a staged file: stagings may overlap,
// and nothing of the user's is ever removed to make room.
func stagingName(prefix string) string { return prefix + randomID()[:12] + ".eks" }

// sweepStaging removes what an interrupted import, build or inspection
// left in the data folder. A build kept elsewhere leaves its incoming
// file beside its destination, outside this folder.
func (c *Core) sweepStaging() {
	entries, _ := os.ReadDir(c.deps.DataDir)
	for _, e := range entries {
		if !e.IsDir() && reservedName(e.Name()) {
			os.Remove(filepath.Join(c.deps.DataDir, e.Name()))
		}
	}
}

// stage copies src into the data folder under name, read raw: the source
// is never opened as a keystore (it may sit on read-only media, and its
// bytes may change under a reader), and what is inspected is what would
// be installed. Only a regular file of at most maxKeystoreBytes is taken.
func (c *Core) stage(src, name string) (string, error) {
	dst := filepath.Join(c.deps.DataDir, name)
	if samePath(src, dst) {
		return "", fs.ErrInvalid
	}
	if fi, err := os.Stat(src); err != nil {
		return "", err
	} else if !fi.Mode().IsRegular() || fi.Size() > maxKeystoreBytes {
		return "", fs.ErrInvalid
	}
	os.Remove(dst)
	if err := copyFile(src, dst, maxKeystoreBytes); err != nil {
		return "", err // copyFile removed its own half copy
	}
	return dst, nil
}

// inspectName is a fresh staging name: inspections may overlap.
func (c *Core) inspectName() string { return stagingName(inspectPrefix) }

// copyFile writes dst, which must not exist, from src, and syncs it; more
// than limit bytes is refused as not a keystore. A copy that fails after
// dst was created removes dst, its own file, so that no half copy is left
// under the name; a failure before that removes nothing, since the name
// may be another's — an older kept copy stamped in the same second (the
// selection's races, ruled 2026-12-10, member 9).
func copyFile(src, dst string, limit int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	failed := func(err error) error {
		out.Close()
		os.Remove(dst)
		return err
	}
	n, err := io.CopyN(out, in, limit+1)
	if err != nil && !errors.Is(err, io.EOF) {
		return failed(err)
	}
	if n > limit {
		return failed(fs.ErrInvalid)
	}
	if err := out.Sync(); err != nil {
		return failed(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

// InspectFile reads a keystore file's plaintext facts without a
// credential and says what it is: a backup (recovery slots only, R28's
// export) or a vault, whether it is the vault kept here, and whether it is
// newer or the vault was re-keyed after it was made — plaintext claims,
// proven only by the unlock an import runs. The file is read through a
// staged copy, so read-only media and a file another process holds work
// too.
func (c *Core) InspectFile(path string) (FileInfo, *Error) {
	c.mu.Lock()
	vid, mod, own, slots := c.vault.vaultID, c.vault.modifiedAt, c.vault.path, c.vault.slots
	gen := c.vault.generation
	configured := c.vault.state != StateNone
	busy := c.cer != nil
	c.mu.Unlock()
	if busy {
		return FileInfo{}, coded(CodeCeremonyRunning)
	}
	if configured && samePath(path, own) {
		info := FileInfo{Path: path, Kind: FileKindVault, ModifiedAt: mod, VaultMatches: true}
		countSlots(&info, slots)
		return info, nil
	}
	if _, err := os.Stat(path); err != nil {
		return FileInfo{}, c.fileError("inspect", err)
	}
	staged, err := c.stage(path, c.inspectName())
	if err != nil {
		return FileInfo{}, c.fileError("inspect", err)
	}
	defer os.Remove(staged)
	ks, err := keystore.Open(staged)
	if err != nil {
		return FileInfo{}, c.fileError("inspect", err)
	}
	defer ks.Close()
	info := inspect(ks, path)
	info.VaultMatches = configured && ks.VaultID() == vid
	info.Newer = info.VaultMatches && ks.ModifiedAt() > mod
	// A backup at a retired key continues at that key when adopted
	// (FORMAT §15): the import dialog says so, and nothing is decided by it.
	info.Rekeyed = info.VaultMatches && ks.Generation() < gen
	return info, nil
}

// inspect classifies an open keystore file. Generation and the recovery
// slots are the file's own plaintext: they say which key a merge dialog
// will want before the button is pressed, and decide nothing (APP.md §13).
func inspect(ks *keystore.Keystore, path string) FileInfo {
	info := FileInfo{Path: path, ModifiedAt: ks.ModifiedAt(), Generation: ks.Generation()}
	countSlots(&info, ks.Slots())
	return info
}

func countSlots(info *FileInfo, slots []keystore.SlotInfo) {
	info.Kind = FileKindBackup
	info.RecoverySlots = []SlotBrief{}
	for _, s := range slots {
		info.SlotCount++
		switch {
		case s.PublicKey != nil:
			info.Hardware++
		case s.Type == format.SlotStandalonePassword:
			info.Password++
		case s.Type == format.SlotRecovery:
			info.Recovery++
			info.RecoverySlots = append(info.RecoverySlots, SlotBrief{
				RecipientID: hexID(s.RecipientID), Label: s.Label, CreatedAt: s.CreatedAt,
			})
		}
		if s.Type != format.SlotRecovery {
			info.Kind = FileKindVault
		}
	}
}

// fileError maps what opening a keystore file can fail with.
func (c *Core) fileError(what string, err error) *Error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return coded(CodeVaultNotFound)
	case errors.Is(err, keystore.ErrBusy):
		return coded(CodeVaultBusy)
	case errors.Is(err, format.ErrInvalid), errors.Is(err, format.ErrTruncated), errors.Is(err, fs.ErrInvalid):
		return coded(CodeVaultInvalid)
	}
	return c.fail(what, err)
}

// setupNeededLocked reports a vault with only recovery slots: an adopted
// backup whose setup did not finish. Caller holds the state mutex.
func (c *Core) setupNeededLocked() bool {
	return c.vault.state != StateNone && setupNeeded(c.vault.slots)
}

// setupNeeded reports a set of active slots that are every one a recovery
// key: no unlock method is left but a recovery key, the vault's setup is to
// finish. An empty set needs nothing, since no vault is there. The one rule
// for the cached facts (setupNeededLocked) and for what an act left committed
// (afterFactsOf).
func setupNeeded(slots []keystore.SlotInfo) bool {
	if len(slots) == 0 {
		return false
	}
	for _, s := range slots {
		if s.Type != format.SlotRecovery {
			return false
		}
	}
	return true
}

// scanRetired lists the retired vaults and the damaged copies in the data
// folder, oldest first.
func (c *Core) scanRetired() {
	entries, _ := os.ReadDir(c.deps.DataDir)
	var retired, damaged []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".eks") {
			continue
		}
		switch {
		case strings.HasPrefix(n, retiredPrefix):
			retired = append(retired, filepath.Join(c.deps.DataDir, n))
		case strings.HasPrefix(n, damagedPrefix):
			damaged = append(damaged, filepath.Join(c.deps.DataDir, n))
		}
	}
	sort.Strings(retired)
	sort.Strings(damaged)
	c.mu.Lock()
	c.retired, c.damaged = retired, damaged
	c.mu.Unlock()
}

// noteMissingLocked records a configured vault whose file could not be
// opened: missing, or damaged when the file is there and refused — the
// one case a rebuild is offered for (APP.md §2.1). Caller holds the mutex.
func (c *Core) noteMissingLocked(path string, err error) {
	c.vault.missing = path
	c.vault.damaged = notAKeystore(err)
}

// notAKeystore is the format's verdict on a file: refused as malformed,
// rather than absent, unreadable or busy.
func notAKeystore(err error) bool {
	return errors.Is(err, format.ErrInvalid) || errors.Is(err, format.ErrTruncated)
}

// vaultPlace reports whether path is where the vault is, or was: the one
// place, the configured path, or the file that could not be opened.
func (c *Core) vaultPlace(path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return samePath(path, c.defaultVaultPath()) || samePath(path, c.vault.path) || (c.vault.missing != "" && samePath(path, c.vault.missing))
}

// retire keeps whatever sits at path as a dated copy in the data folder —
// a copy, never a rename, so the vault's place is never empty — under a
// name taken with O_EXCL and a counter, so no copy is ever overwritten. A
// keystore is kept as a retired vault; the vault's own file that does not
// open as a damaged copy, for salvage (APP.md §2.1); anything else under a
// name that says so, which the status does not count. A file too large to
// be a keystore is refused.
func (c *Core) retire(path string, vaultPlace bool) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxKeystoreBytes {
		return "", fs.ErrInvalid
	}
	prefix, ext := retiredPrefix, ".eks"
	if ks, err := keystore.Open(path); err == nil {
		ks.Close()
	} else if !errors.Is(err, keystore.ErrBusy) {
		prefix, ext = otherPrefix, ".bin"
		if vaultPlace && notAKeystore(err) {
			prefix, ext = damagedPrefix, ".eks"
		}
	}
	stamp := c.now().Unix()
	for n := 0; n < 1000; n++ {
		dst := filepath.Join(c.deps.DataDir, fmt.Sprintf("%s%d-%03d%s", prefix, stamp, n, ext))
		err := copyFile(path, dst, maxKeystoreBytes)
		if err == nil {
			return dst, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			// copyFile removed its own half copy; dst is not removed here,
			// since a failure before the create leaves the name another's.
			return "", err
		}
	}
	return "", errors.New("no free name for the retired copy")
}

// install makes a staged file the vault at dst (the one place, or a
// vault kept elsewhere): a file already at dst is retired first (a copy
// into the data folder), then the staged file — which sits in dst's
// directory — is moved onto dst, never empty for an instant. Up to
// the placement nothing has happened and an error says so; from the
// placement on the install has happened whatever follows: the settings are
// pointed at the file, a reopen that fails leaves the file named as missing
// for "try again", and nil is returned. The previous vault's handle is
// closed and a pending lock's close waited for first, since a rename cannot
// pass an open handle; a previous vault kept elsewhere stays where it
// is. Nothing is deleted by this. Without mayReplace, anything at dst —
// whatever Stat does not answer as absent — is refused vault.exists before
// the handle is closed or anything retired: the third lock of the act's
// "replaced only knowingly", after its two gates (the rename audit's second
// pass of 2026-11-30, K1), for a file put there since they were decided.
// Only a creation without replace passes it false: an import's final hold
// leaves it nothing to refuse (ImportFile). A file another process puts at
// dst after that look is decided by the file system itself (place).
func (c *Core) install(staged, dst, displayName string, mayReplace bool) error {
	if !mayReplace {
		if _, err := os.Stat(dst); !errors.Is(err, fs.ErrNotExist) {
			return coded(CodeVaultExists)
		}
	}
	c.lockWG.Wait()
	c.mu.Lock()
	if old := c.vault.ks; old != nil {
		c.vault.ks = nil
		old.Close()
	}
	c.mu.Unlock()
	_, err := c.place(staged, dst, mayReplace)
	c.scanRetired()
	if err != nil {
		return err
	}
	// Committed. The settings name the file before anything else can fail.
	c.mu.Lock()
	c.settings.VaultPath, c.settings.DisplayName = c.overrideFor(dst), displayName
	c.mu.Unlock()
	c.saveSelection("install")
	if err := c.openVaultFile(dst, displayName); err != nil {
		c.log("install: reopen %s: %v", dst, err)
		if !errors.Is(err, keystore.ErrBusy) {
			// The file is the vault; only the facts are missing. Say so
			// rather than keep the previous vault's facts standing.
			c.mu.Lock()
			c.dropFactsLocked(dst, displayName)
			c.noteMissingLocked(dst, err)
			c.mu.Unlock()
		}
	}
	return nil
}

// place moves the staged file onto dst and answers the kept copy of what it
// replaced, if anything. The placement itself is exclusive (MoveFileEx with
// no replace flag): whether the name is taken and the move are decided by
// the file system as one step, so a file another process puts at dst after
// the last look is never replaced without consent and never replaced
// without a kept copy (the selection's races, ruled 2026-12-10, G1, ruling
// 3 a). Without mayReplace a file that arrived is refused vault.exists and
// left as it is. With it, a file there at the look, or one that arrived
// after it, is retired first and then replaced, as the consent promises. A
// file rewritten between its kept copy and the replacing rename is the
// window ruling 3 accepts. A replacement that fails removes its own copy:
// nothing was replaced, so no phantom copy is kept.
func (c *Core) place(staged, dst string, mayReplace bool) (string, error) {
	replace := func() (string, error) {
		r, err := c.retire(dst, c.vaultPlace(dst))
		if err != nil {
			return "", installError("retiring the file at the vault's place", err)
		}
		if err := renameRetrying(staged, dst); err != nil {
			os.Remove(r)
			return "", installError("installing the vault", err)
		}
		return r, nil
	}
	if mayReplace {
		if _, err := os.Stat(dst); err == nil {
			return replace() // a file is there and the user consented: as before
		} else if !errors.Is(err, fs.ErrNotExist) {
			// Something is there that cannot even be looked at: never overwrite it.
			return "", installError("the file at the vault's place", err)
		}
	}
	if c.seams.placing != nil {
		c.seams.placing() // a test: after the last look, before the placement
	}
	err := placeExclusiveRetrying(staged, dst)
	switch {
	case err == nil:
		return "", nil
	case !errors.Is(err, fs.ErrExist):
		return "", installError("installing the vault", err)
	case !mayReplace:
		return "", coded(CodeVaultExists) // it arrived: never touched
	}
	return replace() // it arrived and the user consented: kept first, once
}

// placeExclusiveRetrying is placeExclusive with renameRetrying's patience:
// a freshly written file is often held for a moment by an antivirus
// scanner. It tries again only on what installError calls busy, never on a
// name that is taken.
func placeExclusiveRetrying(from, to string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = placeExclusive(from, to); err == nil || errors.Is(err, fs.ErrExist) || !fileBusy(err) {
			return err
		}
		time.Sleep(time.Duration(50*(attempt+1)) * time.Millisecond)
	}
	return err
}

// fileBusy is what installError answers vault.busy for: a file in use, an
// antivirus or another process holding it.
func fileBusy(err error) bool {
	var errno syscall.Errno
	return errors.Is(err, fs.ErrPermission) || errors.As(err, &errno) && (errno == 32 || errno == 33) // ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
}

// saveSelection writes the settings after the vault selected has moved in
// memory — an install, or a selection published Locked or Busy — through
// the one writer lock (writeSettings). A file that cannot be written
// raises settings.unsaved, since the next start would then open another
// vault, or none; one that is written clears it, as any later write of the
// settings does. The warning itself is kept under the writer lock, in the
// order of the writes (noteSavedLocked); the event goes out here, outside
// both locks as every emit does. what names the caller in the log.
func (c *Core) saveSelection(what string) {
	if err := c.writeSettings(true); err != nil {
		c.log("%s: settings: %v", what, err)
		c.emit(EventVaultWarning, Warning{Code: CodeSettingsUnsaved})
	}
}

// dropFactsLocked keeps a vault's path and name but forgets its facts:
// the state is None, with the file named as missing, until it opens.
// Caller holds the state mutex.
func (c *Core) dropFactsLocked(path, displayName string) {
	v := &c.vault
	// The ID forgotten here is kept aside, so that the same vault coming
	// back is not another one (lostID; the selection's races, ruled
	// 2026-12-10, G5). A second None keeps the first one's.
	switch {
	case v.vaultID != ([16]byte{}):
		v.lostID = v.vaultID
	case v.busyID != ([16]byte{}):
		v.lostID = v.busyID
	}
	v.state, v.path, v.displayName = StateNone, path, displayName
	v.vaultID, v.modifiedAt, v.slots, v.stale = [16]byte{}, 0, nil, nil
	v.entangled, v.canEnable, v.switchReason, v.vaultFileSize = false, false, "", 0
	v.tampered, v.tamperedReason = nil, ""
	v.generation, v.retireOwed, v.retireFailed = 0, false, false
	v.busyID = [16]byte{}
	v.broken = nil
	c.dropMeasurementsLocked()
	delete(v.warnings, CodeVaultStale)
	delete(v.warnings, CodeVaultTampered)
	c.syncRetireWarningLocked()
	v.rev++
	c.bump()
}

// installError maps what an install can fail with to what the user can
// act on: a file in use (an antivirus or another process holding it) is
// "busy", a file that is not a keystore "invalid"; the rest is internal.
func installError(what string, err error) error {
	switch {
	case errors.Is(err, fs.ErrInvalid):
		return coded(CodeVaultInvalid)
	case errors.Is(err, fs.ErrExist):
		// A name the exclusive placement found taken (place).
		return coded(CodeVaultExists)
	case fileBusy(err):
		return coded(CodeVaultBusy)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// renameRetrying renames with a few short retries: on Windows a freshly
// written file is often held for a moment by an antivirus scanner.
func renameRetrying(from, to string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(50*(attempt+1)) * time.Millisecond)
	}
	return err
}

// importGateLocked is the state an import, a replacement or a verification
// may start from: no vault or a locked one, no ceremony, and — when asked —
// no open archive, whose saves would land in the wrong registry: with a
// vault kept, and with one lost while archives were open (None), as the
// contract says (APP.md §2.1; the selection's races, ruled 2026-12-10, G5).
// Caller holds the state mutex.
func (c *Core) importGateLocked(needArchivesClosed bool) *Error {
	switch c.vault.state {
	case StateNone, StateLocked:
	case StateUnlocking:
		return coded(CodeCeremonyRunning)
	case StateReleasing:
		return coded(CodeReleasing)
	case StateBroken:
		return coded(CodeVaultBroken)
	case StateBusy:
		return coded(CodeVaultBusy)
	default:
		return coded(CodeVaultUnlocked)
	}
	if c.cer != nil {
		return coded(CodeCeremonyRunning)
	}
	if c.pending != nil {
		return coded(CodeTokenPending) // it holds the file, or the card
	}
	if needArchivesClosed && len(c.archives) > 0 {
		return coded(CodeArchivesOpen)
	}
	return nil
}

// gateHook, set by a test, runs just before the final hold of ImportFile and
// CreateVault, the one that creates the ceremony (kind "import" or
// "create"): the first gate has released the state mutex by then, so the
// test lands another import, a creation or an unlock in exactly the window
// the rename audit's second pass of 2026-11-30 named (K1). It runs too in
// OpenVaultFile's and Reopen's open (openVaultFileGated), before its wait for
// a pending lock's close (kind "open"), after that wait and before its first
// hold (kind "waited": a lock that lands there is one the wait could not see;
// the selection's races, ruled 2026-12-10), and before its last hold (kind
// "opened"), the same window in those calls. nil outside tests; an atomic
// pointer, as beginHook is.
var gateHook atomic.Pointer[func(kind string)]

// importRefusalLocked is everything an import refuses from the state: the
// gate, then, with a vault configured, a replacement without replace
// (vault.exists). ImportFile decides it at its first gate, before anything
// is staged, and again under the hold that creates its ceremony, since
// another import may have installed a vault in between (the rename audit's
// second pass of 2026-11-30, K1). Caller holds the state mutex.
func (c *Core) importRefusalLocked(replace bool) *Error {
	if e := c.importGateLocked(true); e != nil {
		return e
	}
	if c.vault.state != StateNone && !replace {
		return coded(CodeVaultExists)
	}
	return nil
}

// ImportFile makes the keystore file at path the vault kept here, once it
// has proved itself on a staged copy: a vault by unlocking with method,
// a backup by the recovery key and then the first way in of the setup
// ceremony (kind, label, entangle). Only then is the vault kept here
// retired (a dated copy) and the staged file installed; the ceremony ends
// Locked, since the install needs the handle closed. Over a vault kept
// here the call needs replace — every replacement, the "same vault,
// newer" one included, since both are plaintext claims — and no open
// archive.
func (c *Core) ImportFile(path, displayName string, method UnlockMethod, first EnrollOptions, replace bool) *Error {
	c.mu.Lock()
	e := c.importRefusalLocked(replace)
	c.mu.Unlock()
	if e != nil {
		return e
	}
	if keystore.CheckLabel(first.Label) != nil {
		return coded(CodeParams) // the format's limit and the house's 120 characters, before any ceremony
	}
	if displayName == "" {
		displayName = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if _, err := os.Stat(path); err != nil {
		return c.fileError("import", err)
	}
	staged, err := c.stage(path, stagingName(incomingPrefix))
	if err != nil {
		return c.fileError("import", err)
	}
	ks, err := keystore.Open(staged)
	if err != nil {
		os.Remove(staged)
		return c.fileError("import", err)
	}
	info := inspect(ks, path)
	ks.Close()
	if info.Kind == FileKindBackup {
		method = MethodRecovery
		if first.Kind != EnrollToken && first.Kind != EnrollPassword {
			os.Remove(staged)
			return coded(CodeParams)
		}
	}
	if (method == MethodToken || first.Kind == EnrollToken && info.Kind == FileKindBackup) && c.deps.Cards == nil {
		os.Remove(staged)
		return coded(CodeTokenNoService)
	}
	if method != MethodToken && method != MethodPassword && method != MethodRecovery {
		os.Remove(staged)
		return coded(CodeParams)
	}
	if h := gateHook.Load(); h != nil {
		(*h)("import")
	}
	c.mu.Lock()
	// Decided again under the hold that creates the ceremony, from the state
	// as it is now: another import may have installed a vault since the
	// first gate (the rename audit's second pass of 2026-11-30, K1). From
	// here the ceremony holds the state, so nothing else installs a vault
	// before this one's install.
	if e := c.importRefusalLocked(replace); e != nil {
		c.mu.Unlock()
		os.Remove(staged)
		return e
	}
	// The rule just decided is the import's whole consent to replace: with
	// a vault configured it passed only with replace, and with none,
	// whatever is at the vault's place (a damaged file, a stray one) is
	// retired, as at first run. The install is therefore told it may
	// replace; its own refusal is a creation's (the review of the second
	// pass's repair).
	cer := c.newCeremonyLocked("import")
	cer.commits = true // installs at the vault's place: shutdown waits for it
	c.vault.state = StateUnlocking
	c.mu.Unlock()
	c.emitState()
	go cer.run(func(ctx context.Context) error {
		installed, disowned := false, false
		defer func() {
			if !installed && !disowned {
				os.Remove(staged)
			}
		}()
		ks, err := cer.openVault(staged)
		if err != nil {
			return err
		}
		// A cancel during the proof's touch leaves the staged copy to the
		// pending touch when that attempt holds the handle (prove's own
		// agreement), which removes it when it ends (§2.2); a YubiKey's
		// proof that holds only the card leaves it here (startAttempt).
		cer.cleanup = func() { os.Remove(staged) }
		var unl *keystore.Unlocked
		if info.Kind == FileKindBackup {
			unl, err = cer.adoptBackup(ks, first, nil)
		} else {
			unl, err = cer.prove(ks, method)
		}
		if err != nil {
			if unl != nil {
				// A failed first way in: the staged copy it wrote to is
				// removed below, with whatever the commit left in it.
				unl.Close()
			}
			if errors.Is(err, errDisowned) && cer.pendingOwns(ks) {
				// The proof's agreement on the copy itself holds the handle
				// as the pending touch: it closes it and removes the copy
				// after the close, at its end (attempt.release).
				disowned = true
				return err
			}
			// Every other end — the new YubiKey's proof gone on as the
			// pending touch included, which holds only the card, and an
			// agreement on the copy that has already ended — closes the
			// handle here, and the deferred removal follows the close:
			// Windows refuses to delete a file still open (the 2026-11-06
			// outside audit's second pass, U2).
			ks.Close()
			return err
		}
		tampered := unl.Tampered()
		unl.Close()
		ks.Close()
		if tampered != nil {
			return &parkAt{StepFailed, CodeVaultTampered}
		}
		if err := cer.check(); err != nil {
			return err
		}
		if err := c.install(staged, c.defaultVaultPath(), displayName, true); err != nil {
			return err
		}
		installed = true
		cer.set(func(s *CeremonyState) { s.Step = StepDone })
		return nil
	})
	return nil
}

// prove unlocks an incoming vault file with one of its own ways in: what
// makes a file the user's, rather than its plaintext.
func (cer *ceremony) prove(ks *keystore.Keystore, method UnlockMethod) (*keystore.Unlocked, error) {
	for {
		// The incoming file's own switch decides whether its password is
		// asked: importing an entangled vault into a machine whose kept
		// vault is not entangled still needs that file's password.
		cred, hc, card, err := cer.credential(method, ks.Slots(), ks.Entangled())
		if err != nil {
			return nil, err
		}
		// From here the card is the agreement's answer, not the one
		// opened: nil once the attempt gave it back for a wrong password's
		// retry, so that it is neither closed twice nor shown a release
		// step again (attempt.card).
		unl, card, err := cer.unlockFileHeld(ks, cred, hc)
		if hc != nil {
			hc.Token = nil
		}
		if errors.Is(err, errDisowned) {
			return nil, err // the pending touch holds the file and the card
		}
		if err != nil && hc != nil && keyGone(err) {
			// The plain close is deliberate: the pull took the verified
			// state with it, so there is no reset to report.
			cer.closeGone(card)
			if err := cer.away(err); err != nil {
				return nil, err
			}
			continue
		}
		cer.closeCard(card)
		return unl, err
	}
}

// adoptBackup opens an incoming backup with its recovery key and gives it
// its first way in; the file is a vault when it returns. A backup's header
// carries entangle 0 (R28), so its recovery key is never asked for a
// password and the vault's entanglement is chosen afresh here — slot and
// header landing in one commit, so the adopted vault is never a key without
// its password for a moment (FORMAT.md §15). before, when set, runs once the
// recovery key has given an Unlocked and before anything else is asked or
// written: FinishSetup's retirement of what the file owes. A failed
// AddFirstWayIn returns its Unlocked still open beside the error, since a
// commit that failed after writing left the file owed and FinishSetup, whose
// file is the vault kept here, retires it through that Unlocked at once
// (FORMAT R41); a caller handed an Unlocked with an error closes it.
func (cer *ceremony) adoptBackup(ks *keystore.Keystore, first EnrollOptions, before func(unl *keystore.Unlocked) error) (*keystore.Unlocked, error) {
	// A key generated for this first way in is this file's (madeScope): an
	// import's staged copy may be another vault than the one kept here.
	cer.c.mu.Lock()
	cer.scope.vault = ks.VaultID()
	cer.c.mu.Unlock()
	cred, _, _, err := cer.credential(MethodRecovery, nil, false)
	if err != nil {
		return nil, err
	}
	unl, err := cer.unlockFile(ks, cred, nil)
	if err != nil {
		return nil, err
	}
	if before != nil {
		if err := before(unl); err != nil {
			unl.Close()
			return nil, err
		}
	}
	// The file the recovery key opened is asked before the first way in is,
	// and before any card work: the facts that let the act begin were
	// cached while Locked, and another process may have changed the file
	// since — turned its password on, given it a password or a YubiKey —
	// so nothing is asked of the user or written to a YubiKey for a first
	// way in AddFirstWayIn would refuse (the switch audit of 2026-11-07,
	// findings 1 and 3).
	again, err := firstWayInAdmitted(unl.Keystore(), first)
	if err != nil {
		unl.Close()
		return nil, err
	}
	cer.nameAdmits = again
	// The backup's hardware records go with the first way in: its active
	// slots are recovery keys alone, but the reader accepts a retired
	// record of a YubiKey, which AddFirstWayIn's duplicate rule refuses,
	// so that YubiKey is waited out on insertion as on the Vault page
	// (ruled 2026-11-06, APP.md §3 Keys).
	spec, ent, err := cer.firstWayIn(first, hardwareRecords(unl.Keystore()))
	if err != nil {
		unl.Close()
		return nil, err
	}
	if err := cer.check(); err != nil {
		unl.Close()
		return nil, err
	}
	cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
	if err := unl.AddFirstWayIn(spec, ent); err != nil {
		return unl, err
	}
	// A key the first way in generated is enrolled now, as landChange
	// forgets one after every other commit (forgetEnrolled).
	cer.c.forgetEnrolled(unl.Keystore())
	return unl, nil
}

// firstWayInAdmitted is AddFirstWayIn's verdict on first from the file
// itself, with no secret asked: vault.setup_password_on for a header whose
// switch is on (the refusal FinishSetup gives from the cached facts), then
// keystore.CanAddFirstWayIn over the slot it would add — vault.slot_policy
// beside a standalone password, or for a password beside a YubiKey,
// vault.slots_full, params for a label refused. For a YubiKey with no
// name given, again is the verdict to ask once the card's serial is known,
// when the room for its name could not be decided before (tokenAdmitted).
func firstWayInAdmitted(ks *keystore.Keystore, first EnrollOptions) (again func(label string) error, err error) {
	if ks.Entangled() {
		return nil, coded(CodeSetupPasswordOn)
	}
	switch first.Kind {
	case EnrollPassword:
		return nil, ks.CanAddFirstWayIn(keystore.PasswordSlot{Argon2: defaultArgon2, Label: mustString(first.Label, "Password")}, false)
	case EnrollToken:
		return tokenAdmitted(first.Label, func(label string) error {
			return ks.CanAddFirstWayIn(keystore.HardwareSlot{Label: label}, first.Entangle)
		})
	}
	return nil, coded(CodeParams)
}

// firstWayIn collects the first way in of a new vault: the chosen secret
// first, then the key (APP.md §3, Vault). The vault's password is returned
// beside the slot rather than on it — since Revision 2 it is the file's,
// not the slot's (FORMAT.md §18.1) — so a create passes it in CreateOptions
// and an adopted backup to AddFirstWayIn. No card is held here. vault is
// the file's hardware records, which a YubiKey is refused for (enrollToken):
// none at a creation, where there is no file yet.
func (cer *ceremony) firstWayIn(first EnrollOptions, vault []keystore.SlotInfo) (keystore.SlotSpec, *keystore.Entangle, error) {
	switch first.Kind {
	case EnrollPassword:
		pw, err := cer.askNew("password", StepPassword)
		if err != nil {
			return nil, nil, err
		}
		return keystore.PasswordSlot{Password: pw, Argon2: defaultArgon2, Label: mustString(first.Label, "Password")}, nil, nil
	case EnrollToken:
		var ent *keystore.Entangle
		if first.Entangle {
			pw, err := cer.askNew("password", StepPassword)
			if err != nil {
				return nil, nil, err
			}
			ent = &keystore.Entangle{Password: pw, Argon2: defaultArgon2}
		}
		pub, serial, err := cer.enrollToken(nil, first.Label, vault) // nothing unlocked: no key to wait out
		if err != nil {
			return nil, nil, err
		}
		return keystore.HardwareSlot{PublicKey: pub, Label: mustString(first.Label, keyName(serial))}, ent, nil
	}
	return nil, nil, coded(CodeParams)
}

// FinishSetup gives a vault that has only its recovery slot — an adopted
// backup whose setup did not finish — its first way in: the recovery key,
// then the same ceremony as at creation, ending Unlocked. Refused before any
// ceremony while the vault's password is on, a header AddFirstWayIn would
// refuse only after the whole ceremony: such a vault is unlocked with a
// recovery key and given an unlock method on the Vault page instead. It runs
// while Locked, with no Session for the barrier, so what the file owes is
// retired inside its ceremony, once the recovery key has given an Unlocked
// and before its first way in is written (FORMAT R41). Every write it makes
// is retired inside it too, and the lock screen's facts follow the file
// after each: a first way in that failed after writing is retired at once,
// as a failed change is (retireFailedCommit), and one that landed is retired
// whether the act then unlocks or a cancel or a lock trigger came after
// the commit, which changes nothing of it: the act then ends Done over the
// Locked state, the facts read again from the file.
func (c *Core) FinishSetup(first EnrollOptions) *Error {
	if first.Kind != EnrollToken && first.Kind != EnrollPassword {
		return coded(CodeParams)
	}
	if first.Kind == EnrollToken && c.deps.Cards == nil {
		return coded(CodeTokenNoService)
	}
	if keystore.CheckLabel(first.Label) != nil {
		return coded(CodeParams) // the format's limit and the house's 120 characters, before any ceremony
	}
	c.mu.Lock()
	if e := c.importGateLocked(false); e != nil {
		c.mu.Unlock()
		return e
	}
	if !c.setupNeededLocked() {
		none := c.vault.state == StateNone
		c.mu.Unlock()
		if none {
			return coded(CodeNoVault)
		}
		return coded(CodeParams)
	}
	if c.vault.entangled {
		c.mu.Unlock()
		return coded(CodeSetupPasswordOn)
	}
	path, name := c.vault.path, c.vault.displayName
	cer := c.newCeremonyLocked("setup")
	cer.mutation = true // AddSlot commits to the vault kept here: shutdown waits, an unknown outcome is Broken
	c.vault.state = StateUnlocking
	c.mu.Unlock()
	c.emitState()
	go cer.run(func(ctx context.Context) error {
		ks, err := cer.openVault(path)
		if err != nil {
			return err
		}
		unl, err := cer.adoptBackup(ks, first, c.retireBeforeSetup)
		if err != nil {
			if unl != nil {
				// The first way in failed: what its commit wrote before
				// failing, a record wrapping the VMK for a key or a password
				// the vault never enrolled, is not left in the file.
				err = c.retireFailedCommit(cer, unl, err)
				unl.Close()
			}
			ks.Close()
			return err
		}
		// The file is a vault from here on, whatever happens next.
		c.mu.Lock()
		if cer.latch || cer.ctx.Err() != nil {
			// The first way in has landed: a cancel or a lock trigger after
			// the commit changes nothing of it (landChange's rule), so the
			// act is not reported Cancelled, which the page reads as nothing
			// written. Its retirement runs as the unlock's would, and the
			// act ends Done over the Locked state, the facts read again.
			if err := c.finishRetireLocked(unl); err != nil {
				// An unknown outcome is Broken, the handle kept so that
				// Reopen closes it, as publishUnlockedLocked keeps it.
				unl.Close()
				if c.vault.ks != nil && c.vault.ks != ks {
					c.vault.ks.Close()
				}
				c.vault.ks = ks
				c.brokenLocked(err)
				c.mu.Unlock()
				return err
			}
			c.mu.Unlock()
			unl.Close()
			ks.Close()
			if err := c.openVaultFile(path, name); err != nil { // the facts, refreshed
				c.log("setup: refresh: %v", err)
			}
			cer.set(func(s *CeremonyState) { s.Step = StepDone })
			return nil
		}
		if err := c.publishUnlockedLocked(ks, unl); err != nil { // finish() pays the owed receipts of a mutation
			c.mu.Unlock()
			return err // Broken: the retirement of the setup's own change could not be confirmed
		}
		c.mu.Unlock()
		cer.set(func(s *CeremonyState) { s.Step = StepDone })
		return nil
	})
	return nil
}

// retireBeforeSetup is FinishSetup's barrier: the retirement the file owes,
// finished in full before the first way in is written, as every mutation
// that writes a secret waits for (FORMAT R41, ruled 2026-10-27). An unknown
// outcome is returned as it is, so that the act enters Broken; a tampered
// region's is vault.tampered, as at the barrier, the warning cleared; any
// other failure ends the act with vault.retire_owed, nothing of it written.
// The cached facts follow what the retirement wrote, whatever the act does
// next: the lock screen shows the file's date and size.
func (c *Core) retireBeforeSetup(unl *keystore.Unlocked) error {
	ks := unl.Keystore()
	if !ks.RetireOwed() {
		return nil
	}
	err := c.seams.fail("retire")
	if err == nil {
		err = unl.Retire()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	o, err := c.settleRetireLocked(ks, err)
	switch o {
	case retireLanded:
		c.log("setup: finished a retirement left owed")
		return nil
	case retireUnknown:
		return err
	case retireTampered:
		c.log("setup: retirement on a tampered region: %v", err)
		return coded(CodeVaultTampered)
	}
	c.log("setup: the retirement left owed could not be finished: %v", err)
	return coded(CodeRetireOwed)
}

// VerifyBackup proves a backup opens — the recovery key unlocks a staged
// copy of it — and reports how many archives it names. Nothing is kept
// and nothing here changes (FORMAT §15: an untested backup is a belief).
func (c *Core) VerifyBackup(path string) *Error {
	if fi, err := os.Stat(path); err != nil {
		return c.fileError("verify", err)
	} else if !fi.Mode().IsRegular() || fi.Size() > maxKeystoreBytes {
		return coded(CodeVaultInvalid)
	}
	c.mu.Lock()
	if e := c.importGateLocked(false); e != nil {
		c.mu.Unlock()
		return e
	}
	cer := c.newCeremonyLocked("verify")
	c.vault.state = StateUnlocking
	c.mu.Unlock()
	c.emitState()
	go cer.run(func(ctx context.Context) error {
		staged, err := c.stage(path, c.inspectName())
		if err != nil {
			return c.fileError("verify", err)
		}
		defer os.Remove(staged)
		ks, err := cer.openVault(staged)
		if err != nil {
			return err
		}
		defer ks.Close()
		cred, _, _, err := cer.credential(MethodRecovery, nil, false)
		if err != nil {
			return err
		}
		unl, err := cer.unlockFile(ks, cred, nil)
		if err != nil {
			return err
		}
		defer unl.Close()
		if unl.Tampered() != nil {
			return &parkAt{StepFailed, CodeVaultTampered}
		}
		sess, err := unl.Session()
		if err != nil {
			return err
		}
		n := 0
		if g := sess.Registry(); g != nil {
			n = len(g.Archives)
		}
		sess.Lock()
		cer.set(func(s *CeremonyState) { s.Step, s.Archives = StepDone, n })
		return nil
	})
	return nil
}
