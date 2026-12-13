package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// lastExport is when this machine last wrote a backup, and of which vault
// (APP.md §13). It is local and unauthenticated: it words a confirmation
// and pre-selects a checkbox, and gates nothing. Gen is the VMK generation
// the backup was made at and Recovery the hex recipient IDs of the recovery
// slots it holds, so that the backups card can say when the vault was
// re-keyed or its recovery keys replaced since (ruled 2026-10-27). Neither is
// secret: both are plaintext in the vault file. A stamp written before they
// existed carries neither and makes no claim about either.
type lastExport struct {
	VaultID  string   `json:"vaultId"`
	At       int64    `json:"at"`
	Gen      uint64   `json:"gen,omitempty"`
	Recovery []string `json:"recovery,omitempty"`
}

// settingsFile is the machine-local part of Settings: nothing secret and
// nothing security-relevant (the timeouts live in the registry, R37).
type settingsFile struct {
	VaultPath   string `json:"vaultPath"`
	DisplayName string `json:"displayName"`
	// CloseAction is the close question's answer (APP.md §2.4, ruled
	// 2026-09-13): ask — the first close asks — tray, or quit. The older
	// closeToTray destroy/hide choice is gone: destroy is the behaviour,
	// and an old file's key is simply no longer read.
	CloseAction       string `json:"closeAction"`
	Theme             string `json:"theme"`
	Look              string `json:"look"`
	RecoveryRecordPct int    `json:"recoveryRecordPct"`
	DictionaryBelow   int64  `json:"dictionaryBelow"`
	// LastArchiveFolder is the folder the last archive was created in, so
	// that the next New archive dialog opens there (APP.md §6): a convenience
	// the page reads and never sets. The folder last extracted to is not kept
	// any more — an extract's destination is the page's own rule (§3, ruled
	// 2026-09-10).
	LastArchiveFolder string `json:"lastArchiveFolder,omitempty"`
	// PreviewPane is the Archive page's View ▾ › Preview pane choice (APP.md
	// §6, direction 3 of the polish review): whether the pane beside the
	// file list is shown. A layout choice of this machine's, like Theme, and
	// true unless the user has turned it off — a file written before the
	// choice existed has no key and reads true (loadSettings).
	PreviewPane bool `json:"previewPane"`

	LastExport *lastExport `json:"lastExportAt,omitempty"`
}

// EventSettingsChanged is emitted by SetSettings once a save is written and
// applied (APP.md §2.4): the shell sets the window's caption to the theme
// from it, which Wails sets only when it makes the window. It stands here,
// beside the one call that emits it, rather than with the others in
// types.go.
const EventSettingsChanged = "settings.changed"

// SettingsChanged is the payload of EventSettingsChanged: what a listener
// outside the page needs of a save, which is the theme, and no more. The
// page made the save and holds the rest; and Settings carries the vault's
// lock times while unlocked, which are the registry's and stay off this
// event.
type SettingsChanged struct {
	Theme string `json:"theme"`
}

func defaultSettings() settingsFile {
	return settingsFile{CloseAction: CloseAsk, Theme: "system", Look: "native", RecoveryRecordPct: 3, DictionaryBelow: 256 << 10, PreviewPane: true}
}

// loadSettings reads the file; anything missing or unreadable is the
// default, silently — the file carries conveniences, not policy.
func loadSettings(dir string) settingsFile {
	s := defaultSettings()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return s
	}
	// Seeded where a missing key must not read as the zero value: the
	// preview pane is on unless the file says it is off.
	f := settingsFile{PreviewPane: true}
	if json.Unmarshal(b, &f) != nil {
		return s
	}
	if f.VaultPath != "" {
		s.VaultPath = f.VaultPath
	}
	s.DisplayName = f.DisplayName
	if validCloseAction(f.CloseAction) {
		s.CloseAction = f.CloseAction
	}
	if f.Theme == "light" || f.Theme == "dark" {
		s.Theme = f.Theme
	}
	s.PreviewPane = f.PreviewPane
	if f.RecoveryRecordPct >= 0 && f.RecoveryRecordPct <= 20 {
		s.RecoveryRecordPct = f.RecoveryRecordPct // 0: no recovery record (SCOPE.md: optional, 3% by default)
	}
	if f.DictionaryBelow >= 0 && f.DictionaryBelow <= 64<<20 {
		s.DictionaryBelow = f.DictionaryBelow
	}
	// Permissively, as a hint: whatever is there is offered to the dialog,
	// which copes with a folder that has gone.
	s.LastArchiveFolder = f.LastArchiveFolder
	// Permissively: a stamp is kept only when it names a vault id at all
	// and does not run backwards. Everything else about it is judged at
	// LastExportAt, against the vault actually kept.
	if f.LastExport != nil && f.LastExport.At >= 0 {
		if b, err := hex.DecodeString(f.LastExport.VaultID); err == nil && len(b) == 16 {
			le := *f.LastExport
			s.LastExport = &le
		}
	}
	return s
}

// validCloseAction reports whether v is one of the close question's three
// answers. Anything else — an older file's value, a page's typo — is not
// read and not stored; the default stands.
func validCloseAction(v string) bool {
	return v == CloseAsk || v == CloseTray || v == CloseQuit
}

// settingsHook, set by a test, runs at the top of every saveSettings, before
// anything is written: a test lands another writer of the settings in the
// window between a writer's copy and its write (the selection's races, ruled
// 2026-12-10, G4). nil outside tests; an atomic pointer, as gateHook is.
var settingsHook atomic.Pointer[func()]

// saveSettings writes temp-then-rename in the same directory, the temporary
// flushed before the rename, so that a power cut never leaves an empty file
// under the real name and the next start at "no vault yet" (core.go's Start;
// the selection's races, ruled 2026-12-10, member 13). One temp name serves
// every write: the writes are serialised (Core.settingsMu), so it cannot
// tear. Called only by persistSettings and commitSettings, under that lock.
// Both names are swept places (swept.go sweptPlaces): a name added here is
// added there.
func saveSettings(dir string, s settingsFile) error {
	if h := settingsHook.Load(); h != nil {
		(*h)()
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "settings.json.tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "settings.json"))
}

// persistSettings writes the settings as they stand in memory. Every change
// of c.settings made under mu, memory first, is followed by one call: the
// selection, the install, the export stamp and the last archive folder.
// The copy is taken under the writer lock, so that whichever write lands
// last is of memory after every change made before it (the selection's
// races, ruled 2026-12-10, G4). Caller holds neither lock.
func (c *Core) persistSettings() error {
	return c.writeSettings(false)
}

// writeSettings is persistSettings; selection says that the write follows a
// move of the vault selected, whose failure is settings.unsaved. The warning
// is kept here, under the writer lock, so that it follows the writes in
// their order: of two selections, the one whose write came last decides it,
// whichever returns first (the outside audit of the selection's races,
// 2026-12-10). A write that clears the warning says so in a status, sent
// after both locks are released: the page holds the warning as a standing
// one and learns that it is gone from nothing else.
func (c *Core) writeSettings(selection bool) error {
	cleared, err := func() (bool, error) {
		c.settingsMu.Lock()
		defer c.settingsMu.Unlock()
		c.mu.Lock()
		file := c.settings
		c.mu.Unlock()
		err := saveSettings(c.deps.DataDir, file)
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.noteSavedLocked(err, selection), err
	}()
	if cleared {
		c.emitState()
	}
	return err
}

// noteSavedLocked keeps settings.unsaved true to the file, and answers
// whether it cleared a warning that stood. A written file is memory as it
// stood, the vault selected included, so it clears the warning whoever wrote
// it; a selection whose write failed raises it, since the next start would
// open another vault, or none. A failure of any other write leaves the
// warning as it stands: the place the file names has not moved. Caller holds
// the writer lock and the state mutex.
func (c *Core) noteSavedLocked(err error, selection bool) (cleared bool) {
	if err == nil {
		cleared = c.vault.warnings[CodeSettingsUnsaved]
		delete(c.vault.warnings, CodeSettingsUnsaved)
	} else if selection {
		c.vault.warnings[CodeSettingsUnsaved] = true
	}
	return cleared
}

// commitSettings is the write-first save: edit is made on a copy of the
// settings, the copy is written, and only a written file moves memory, by
// the same edit, with applied run in that same hold. edit touches the
// caller's own fields only and is safe to run twice: the copy may have been
// overtaken by a change of another writer's fields, which applying a whole
// copy would put back. Caller holds neither lock.
func (c *Core) commitSettings(edit func(*settingsFile), applied func()) error {
	cleared, err := func() (bool, error) {
		c.settingsMu.Lock()
		defer c.settingsMu.Unlock()
		c.mu.Lock()
		file := c.settings
		edit(&file)
		c.mu.Unlock()
		if err := saveSettings(c.deps.DataDir, file); err != nil {
			return false, err
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		edit(&c.settings)
		if applied != nil {
			applied()
		}
		return c.noteSavedLocked(nil, false), nil
	}()
	if cleared {
		// As writeSettings: the status that says the warning is gone.
		c.emitState()
	}
	return err
}

// Timeout policy (DESIGN §10, R37): defaults, and the clamps a reader
// applies to what the registry holds. There is no value that means off.
const (
	defaultIdle     = 10 * time.Minute
	defaultAbsolute = 60 * time.Minute
	maxIdle         = 30 * time.Minute
	maxAbsolute     = 8 * time.Hour
	minTimeout      = time.Minute
)

// timeouts clamps the registry's minutes; clamped reports whether a
// stored value was replaced.
func timeouts(idleMin, absMin uint16) (idle, abs time.Duration, clamped bool) {
	idle, abs = defaultIdle, defaultAbsolute
	if idleMin != 0 {
		d := time.Duration(idleMin) * time.Minute
		if d < minTimeout || d > maxIdle {
			clamped = true
		} else {
			idle = d
		}
	}
	if absMin != 0 {
		d := time.Duration(absMin) * time.Minute
		if d < minTimeout || d > maxAbsolute {
			clamped = true
		} else {
			abs = d
		}
	}
	if abs < idle {
		abs = idle
	}
	return idle, abs, clamped
}

// GetSettings returns the settings as the frontend edits them.
func (c *Core) GetSettings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Settings{
		VaultPath: c.settings.VaultPath, DisplayName: c.settings.DisplayName, CloseAction: c.settings.CloseAction,
		Theme: c.settings.Theme, Look: c.settings.Look, RecoveryRecordPct: c.settings.RecoveryRecordPct,
		DictionaryBelow: c.settings.DictionaryBelow, LastArchiveFolder: c.settings.LastArchiveFolder,
		PreviewPane: c.settings.PreviewPane,
	}
	if c.vault.state == StateUnlocked && c.vault.sess != nil {
		g := c.vault.sess.Registry()
		if g != nil {
			s.IdleMinutes, s.AbsoluteMinutes = int(g.IdleMinutes), int(g.AbsoluteMinutes)
			s.TimeoutsFromVault, s.TimeoutsAdjustable = true, true
		}
	}
	return s
}

// SetCloseAction writes the close question's answer and nothing else
// (APP.md §2.4). Shell.CloseDecided remembers through this rather than
// through a whole-snapshot Set: a Get-mutate-Set from the shell takes the
// lock twice and writes every field, so a settings save the page has in
// flight — a theme, a timeout, staged and saved a moment before the user
// closed the window — would be overwritten by a snapshot taken before it,
// or would itself put the asking back. Here one field moves, over the
// settings as they are at this moment.
//
// Accepted, and small: a page save whose own snapshot carries the old
// closeAction and lands *after* this one still puts the asking back. The
// user would have had to be mid-save at the instant they answered the
// close question, and the answer is theirs to give again.
func (c *Core) SetCloseAction(action string) *Error {
	if !validCloseAction(action) {
		return coded(CodeParams)
	}
	// Commit, then apply (SetSettings says why).
	if err := c.commitSettings(func(f *settingsFile) { f.CloseAction = action }, nil); err != nil {
		return c.fail("settings", err)
	}
	return nil
}

// SetSettings stores the machine-local part and, while unlocked, the
// timeouts into the registry. Out-of-range timeouts are refused.
//
// The timeouts are applied only from a struct that carries them from an
// unlocked read — TimeoutsFromVault true (APP.md §3, Settings; ruled
// 2026-10-19). The page echoes the struct it read, and a read taken while
// Locked carries false and zeros: a theme or a name saved from it after an
// unlock would otherwise put the defaults over the vault's own lock times.
// Without the flag the registry's values stand and nothing is written to it.
//
// The write commits before anything is applied: the new values are built
// on a copy, the file is written, and only a written file moves the
// settings in memory (commitSettings). A settings file that cannot be
// written is refused with the values in memory exactly as they were, so
// what the shell and the page read is never a setting that was not stored —
// the close question's gate reads CloseAction the moment the window closes,
// and a remembered answer that was refused must not be obeyed anyway. Only
// the fields this call owns are edited, on the copy and then in memory: the
// vault's path, the export stamp and the last archive folder are written
// from elsewhere and are nobody's to put back here, and the display name is
// this call's only when the page sent one (the selection's races, ruled
// 2026-12-10, G4).
func (c *Core) SetSettings(s Settings) *Error {
	if s.RecoveryRecordPct < 0 || s.RecoveryRecordPct > 20 {
		return coded(CodeParams)
	}
	if !validCloseAction(s.CloseAction) {
		return coded(CodeParams)
	}
	if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
		return coded(CodeParams)
	}
	if s.IdleMinutes < 0 || s.IdleMinutes > int(maxIdle/time.Minute) || s.AbsoluteMinutes < 0 || s.AbsoluteMinutes > int(maxAbsolute/time.Minute) {
		return coded(CodeParams)
	}
	edit := func(f *settingsFile) {
		f.CloseAction, f.Theme, f.RecoveryRecordPct = s.CloseAction, s.Theme, s.RecoveryRecordPct
		f.PreviewPane = s.PreviewPane
		if s.DictionaryBelow >= 0 && s.DictionaryBelow <= 64<<20 {
			f.DictionaryBelow = s.DictionaryBelow
		}
		if s.DisplayName != "" {
			f.DisplayName = s.DisplayName
		}
	}
	// The vault the lock times would be written to, read before the save:
	// they are written after it only to that vault, still Unlocked (below).
	// asked is whether this call changes them at all, read as GetSettings
	// reads them: a change that finds its vault gone at the second hold is
	// refused, never answered as saved (the selection's races, ruled
	// 2026-12-10, site I).
	c.mu.Lock()
	id0 := c.vault.vaultID
	unlocked := c.vault.state == StateUnlocked
	asked := false
	if unlocked && s.TimeoutsFromVault && c.vault.sess != nil {
		if g := c.vault.sess.Registry(); g != nil {
			asked = int(g.IdleMinutes) != s.IdleMinutes || int(g.AbsoluteMinutes) != s.AbsoluteMinutes
		}
	}
	c.mu.Unlock()
	renamed := false
	applied := func() {
		// The vault's name is Rename… on the Vault page (APP.md §3, Settings;
		// §6, the Vault page): the status takes it at once, in the hold that
		// moves the settings' name, so the tray's header and tooltip (§2.4),
		// which read only VaultStatus, never name the vault otherwise than
		// the window does. Only a name this call gives, and only while a
		// vault file is open — the settings' name is that file's.
		renamed = s.DisplayName != "" && c.vault.path != "" && c.vault.displayName != s.DisplayName
		if renamed {
			c.vault.displayName = s.DisplayName
		}
	}
	if err := c.commitSettings(edit, applied); err != nil {
		return c.fail("settings", err)
	}
	// Written and applied: the machine-local part has moved whatever the
	// lock times do below, so the event goes now, outside the mutex as
	// every emit does — a registry write refused below must not leave the
	// caption on the old theme while the file holds the new one.
	c.emit(EventSettingsChanged, SettingsChanged{Theme: s.Theme})
	changed := false
	var e *Error
	if s.TimeoutsFromVault && unlocked {
		// One hold decides and writes: the registry is read as GetSettings
		// reads it, from the session of the vault read before the save, and
		// the lock times are written to it in the same hold, never to a vault
		// selected or unlocked meanwhile (member 8). The key is the vault ID
		// and not the Session: a re-key installs the next Session while
		// Unlocked and must not cancel the user's choice. Holding the mutex
		// across the registry commit is the bounded exception the rule names
		// (updateRegistry).
		c.mu.Lock()
		if c.vault.state == StateUnlocked && c.vault.sess != nil && c.vault.vaultID == id0 {
			if g := c.vault.sess.Registry(); g != nil {
				changed = int(g.IdleMinutes) != s.IdleMinutes || int(g.AbsoluteMinutes) != s.AbsoluteMinutes
			}
		} else if asked {
			// The vault was locked or another selected during the write: the
			// lock times the page sent were not stored, and the page is told
			// so, as it was before the races were closed.
			e = coded(CodeNeedsUnlock)
		}
		if changed {
			e = c.updateRegistryLocked(func(g *registry) error {
				g.IdleMinutes, g.AbsoluteMinutes = uint16(s.IdleMinutes), uint16(s.AbsoluteMinutes)
				return nil
			})
			if e == nil {
				c.armTimersLocked()
			}
		}
		c.mu.Unlock()
	}
	if e != nil {
		if renamed {
			c.emitState() // the name moved even though the timeouts did not
		}
		return e
	}
	// One status for both: a new name, new lock times, or the two together.
	if renamed || changed {
		c.emitState()
	}
	return nil
}

var errNoSettings = errors.New("no settings")
