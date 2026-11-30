// Package api holds the service types the shell binds into the WebView.
// Each is a struct with only unexported fields and no embedding, whose
// exported method set is the whole API the frontend can call (APP.md §1);
// every method returns the core's coded *app.Error. Nothing from
// keystore, archive, format or piv appears in a signature.
package api

import (
	"encoding/json"
	"errors"

	"github.com/dreamxwarden01/enfold/internal/app"
)

// Services builds the bound set over one core.
func Services(c *app.Core) (*Vault, *Archives, *Archive, *Keys, *Settings) {
	return &Vault{c: c}, &Archives{c: c}, &Archive{c: c}, &Keys{c: c}, &Settings{c: c}
}

// MarshalError is the error marshaller the shell registers for every
// service: the coded shape for *app.Error, "internal" for anything else,
// so no package error is ever reflected into the WebView.
func MarshalError(err error) []byte {
	var e *app.Error
	if errors.As(err, &e) {
		b, _ := json.Marshal(e)
		return b
	}
	return []byte(`{"code":"internal"}`)
}

// asErr returns a nil error interface for a nil *app.Error.
func asErr(e *app.Error) error {
	if e == nil {
		return nil
	}
	return e
}

// Vault is the session: state, ceremony, lock.
type Vault struct {
	c *app.Core
}

func (v *Vault) Status() app.VaultStatus { return v.c.Status() }

func (v *Vault) Readers() ([]app.Reader, error) {
	r, e := v.c.Readers()
	return r, asErr(e)
}

// BeginUnlock starts a ceremony: "token", "password" or "recovery". The
// secrets themselves arrive on the raw message channel, never here.
func (v *Vault) BeginUnlock(method string) error {
	return asErr(v.c.BeginUnlock(app.UnlockMethod(method)))
}

func (v *Vault) CancelUnlock() error { return asErr(v.c.CancelUnlock()) }
func (v *Vault) Lock()               { v.c.Lock() }
func (v *Vault) Reopen() error       { return asErr(v.c.Reopen()) }
func (v *Vault) Activity()           { v.c.Activity() }

func (v *Vault) OpenVaultFile(path, displayName string) error {
	return asErr(v.c.OpenVaultFile(path, displayName))
}

// InspectFile says what a keystore file is — a vault or a backup — and
// whether it is this vault and newer, without a credential.
func (v *Vault) InspectFile(path string) (app.FileInfo, error) {
	i, e := v.c.InspectFile(path)
	return i, asErr(e)
}

// CreateVault makes a new vault with a recovery key and a first slot of
// kind "token" or "password"; the recovery key is shown once through the
// ceremony's one-time URL. path empty is the one place a vault lives;
// over a vault kept there, replace must be true (a confirmed replacement).
func (v *Vault) CreateVault(path, displayName, kind, label string, entangle, replace bool) error {
	return asErr(v.c.CreateVault(path, displayName, app.EnrollOptions{Kind: app.EnrollKind(kind), Label: label, Entangle: entangle}, replace))
}

// ImportFile makes a vault or backup file the vault kept here, once it
// has proved itself: a vault by unlocking with method ("token",
// "password", "recovery"), a backup by its recovery key and then the
// first way in (kind, label, entangle). replace confirms replacing the
// vault kept here.
func (v *Vault) ImportFile(path, displayName, method, kind, label string, entangle, replace bool) error {
	return asErr(v.c.ImportFile(path, displayName, app.UnlockMethod(method), app.EnrollOptions{Kind: app.EnrollKind(kind), Label: label, Entangle: entangle}, replace))
}

// FinishSetup gives a vault that has only its recovery key its first way
// in.
func (v *Vault) FinishSetup(kind, label string, entangle bool) error {
	return asErr(v.c.FinishSetup(app.EnrollOptions{Kind: app.EnrollKind(kind), Label: label, Entangle: entangle}))
}

// InspectRecords opens a backup or a vault over a staged copy for a merge:
// a ceremony for this vault's VMK, ending with a handle in the ceremony
// state's slotLabel. Nothing of that file is installed. withRecoveryKey
// proves with one of this vault's recovery keys.
func (v *Vault) InspectRecords(path string, withRecoveryKey bool) error {
	return asErr(v.c.InspectRecords(path, withRecoveryKey))
}

// IncomingRecords is the record list behind a merge handle, with whether
// that file fails its own slot-region hash.
func (v *Vault) IncomingRecords(handle string) (app.IncomingFile, error) {
	r, e := v.c.IncomingRecords(handle)
	return r, asErr(e)
}

// MergeRecords takes the ticked records into this vault's registry: a
// registry write, no ceremony.
func (v *Vault) MergeRecords(handle string, ids []string) error {
	return asErr(v.c.MergeRecords(handle, ids))
}

// DiscardRecords ends a merge handle: the dialog closed.
func (v *Vault) DiscardRecords(handle string) error {
	return asErr(v.c.DiscardRecords(handle))
}

// LastExportAt is when a backup of the vault kept here was last written,
// in Unix seconds; 0 means never. It words the confirmations of Forget and
// Delete and pre-selects the rotate dialog's backup checkbox, and gates
// nothing (APP.md §13).
func (v *Vault) LastExportAt() int64 { return v.c.LastExportAt() }

// BackupStatus is the Vault page's backup line (APP.md §6, The backups
// card; §3): the last backup's time and, while unlocked and not Tampered,
// the archives it lacks and the archives it holds with an older key. Like
// LastExportAt it words and gates nothing.
func (v *Vault) BackupStatus() app.BackupStatus { return v.c.BackupStatus() }

// Archives is the registry's list and the per-archive operations that do
// not need it open.
type Archives struct {
	c *app.Core
}

func (a *Archives) List(showHidden bool) ([]app.ArchiveSummary, error) {
	l, e := a.c.ListArchives(showHidden)
	return l, asErr(e)
}

func (a *Archives) Open(id string) (app.ArchiveStat, error) {
	s, e := a.c.OpenArchive(id)
	return s, asErr(e)
}

// OpenPath opens the archive a file is, for Explorer (APP.md §14): the
// file's plaintext envelope names the archive_id, and a record with that
// id opens as if its row had been double-clicked, its last_path moved to
// this file when it differs. vault.needs_unlock while the vault is locked
// — the page draws the lock scene and asks again after the unlock —
// archive.key_not_in_vault when no record holds that id, with *Import
// records…* the way in, archive.forgotten for a forgotten record, and
// archive.not_an_archive for a file whose envelope does not decode or
// that cannot be read.
func (a *Archives) OpenPath(path string) (app.OpenPathResult, error) {
	r, e := a.c.OpenPath(path)
	return r, asErr(e)
}

// Leave is the page leaving an open archive (APP.md §2.3): it closes at once
// and its keys go, unless a preview reader still holds it — then it stays
// open for the readers alone and closes with the last of them. An archive
// that is not open answers nil: it had already been left.
func (a *Archives) Leave(id string) error { return asErr(a.c.LeaveArchive(id)) }

// Close is the kill switch: it closes now, readers or not, dropping the
// preview token and failing every in-flight body (APP.md §2.3, §4).
func (a *Archives) Close(id string) error     { return asErr(a.c.CloseArchive(id)) }
func (a *Archives) CloseAll() []string        { return a.c.CloseAllArchives() }
func (a *Archives) Hide(id string) error      { return asErr(a.c.HideArchive(id, true)) }
func (a *Archives) Unhide(id string) error    { return asErr(a.c.HideArchive(id, false)) }
func (a *Archives) Locate(id, p string) error { return asErr(a.c.Locate(id, p)) }

// Create makes an archive at path with the compression method chosen in
// the dialog: store · fastest · normal · better · best (APP.md §3, §6).
// A path where a file already exists is archive.exists.
func (a *Archives) Create(path, name, method string) (string, error) {
	id, e := a.c.CreateArchive(path, name, method)
	return id, asErr(e)
}

func (a *Archives) Compact(id string) (string, error) {
	op, e := a.c.Compact(id)
	return op, asErr(e)
}

// ReclaimSpace is *Reclaim space* (APP.md §2.3): the in-place run of
// FORMAT.md R40 the user starts, for an open archive — it opens nothing by
// itself (archive.not_open) — refused only when the archive's last whole
// plan says nothing comes back (archive.nothing_to_reclaim) or a reclaim
// of it already runs (archive.busy). It answers the operation's id; the
// run is a reclaim with Requested set, and Cancel stops it at any chunk.
func (a *Archives) ReclaimSpace(id string) (string, error) {
	op, e := a.c.ReclaimSpace(id)
	return op, asErr(e)
}

func (a *Archives) RotateKey(id string) (string, error) {
	op, e := a.c.RotateKey(id)
	return op, asErr(e)
}

func (a *Archives) Verify(id string) (string, error) {
	op, e := a.c.Verify(id)
	return op, asErr(e)
}

// Rename writes the registry's trusted name (FORMAT.md §7.4); no ceremony.
func (a *Archives) Rename(id, name string) error { return asErr(a.c.RenameArchive(id, name)) }

// SetDescription writes the record's description: at most 1 024 bytes of
// UTF-8, empty clears it (FORMAT.md §7.1).
func (a *Archives) SetDescription(id, text string) error {
	return asErr(a.c.SetArchiveDescription(id, text))
}

// Details is one registry record read whole, for the details pane and its
// modal: no key material, and refused while the vault is locked.
func (a *Archives) Details(id string) (app.ArchiveDetails, error) {
	d, e := a.c.ArchiveDetails(id)
	return d, asErr(e)
}

// Forget drops the record softly: its keys stay until the purge at an unlock
// more than thirty days later, and Restore brings it back.
func (a *Archives) Forget(id string) error  { return asErr(a.c.ForgetArchive(id)) }
func (a *Archives) Restore(id string) error { return asErr(a.c.RestoreArchive(id)) }

// Delete is Forget plus the file when alsoFile is set: the file is removed
// first and only then is the record forgotten.
func (a *Archives) Delete(id string, alsoFile bool) error {
	return asErr(a.c.DeleteArchive(id, alsoFile))
}

// CheckFiles refreshes the presence of every record's last_path and answers
// when the pass has ended, with what it measured and what it found missing,
// for *Find missing files*' line (APP.md §13); the list's Status column
// follows on archives.changed.
func (a *Archives) CheckFiles() (app.CheckReport, error) {
	r, e := a.c.CheckFiles()
	return r, asErr(e)
}

// Archive is an open archive.
type Archive struct {
	c *app.Core
}

// Page lists the children of one directory of the committed snapshot. dirID
// is a record id — the all-zero id is the archive's root — never a path, and
// one that no longer names a live directory is file.not_found. sortBy is one
// or two signed keys, comma-separated: the column — name, size, type or
// modified, a leading "-" for descending — then optionally name or -name,
// the direction the name breaks ties in; "" is name (APP.md §3). limit is
// clamped to 1 000; zero or less is 200.
func (a *Archive) Page(id, dirID, sortBy string, offset, limit int) (app.Page, error) {
	p, e := a.c.Page(id, dirID, sortBy, offset, limit)
	return p, asErr(e)
}

// Children answers every live child of dirID — its id and its kind — in the
// order sortBy names — Page's grammar — and nothing else: what the header's
// tick and Ctrl+A select is the folder, loaded or not, and what a Delete's
// question counts, files and folders apart, past the rows loaded (APP.md §3).
func (a *Archive) Children(id, dirID, sortBy string) ([]app.ChildRef, error) {
	kids, e := a.c.Children(id, dirID, sortBy)
	return kids, asErr(e)
}

func (a *Archive) Stat(id string) (app.ArchiveStat, error) {
	s, e := a.c.Stat(id)
	return s, asErr(e)
}

// CreateFolder commits a directory record and returns its id: a folder is a
// record, so an empty one is a real thing (FORMAT.md R39).
func (a *Archive) CreateFolder(id, parentID, name string) (string, error) {
	rid, e := a.c.CreateFolder(id, parentID, name)
	return rid, asErr(e)
}

func (a *Archive) AddFiles(id, parentID string, paths []string, policy string) (string, error) {
	op, e := a.c.AddFiles(id, parentID, paths, app.AddPolicy(policy))
	return op, asErr(e)
}

func (a *Archive) AddFolder(id, parentID, dir, policy string) (string, error) {
	op, e := a.c.AddFolder(id, parentID, dir, app.AddPolicy(policy))
	return op, asErr(e)
}

func (a *Archive) Replace(id, fileID, path string) (string, error) {
	op, e := a.c.ReplaceFile(id, fileID, path)
	return op, asErr(e)
}

// Delete removes each record in one commit; a directory takes its subtree,
// tombstoned in the same write. The page asks first — a delete cannot be
// undone (APP.md §3, §6).
func (a *Archive) Delete(id string, recordIDs []string) error {
	return asErr(a.c.DeleteRecords(id, recordIDs))
}

func (a *Archive) Rename(id, recordID, newName string) error {
	return asErr(a.c.RenameRecord(id, recordID, newName))
}

// Move re-parents each record onto parentID, pre-flighted whole against
// FORMAT.md R39 and refused whole and in place.
func (a *Archive) Move(id string, recordIDs []string, parentID string) error {
	return asErr(a.c.MoveRecords(id, recordIDs, parentID))
}

// Extract writes the chosen records under dir, which it creates if it is not
// there. policy is what happens to a file already in the destination:
// "replace" (the default when empty), "skip", "rename", or "ask" — which
// extracts everything that collides with nothing and reports each collision
// as a conflict outcome carrying the existing file's size and date, for the
// page to ask about and re-issue (APP.md §3). names, usually empty, maps a
// record id to the one path element to write it under in this extract only
// — what Shorten and Rename… send after a name_refused outcome: the record
// is untouched, a name that breaks R20 is params, a directory's new name
// carries its subtree, and the outcome's path is the one actually written.
func (a *Archive) Extract(id string, recordIDs []string, dir, policy string, names map[string]string) (string, error) {
	op, e := a.c.Extract(id, recordIDs, dir, app.ExtractPolicy(policy), names)
	return op, asErr(e)
}

func (a *Archive) PreviewURL(id, fileID string) (string, error) {
	u, e := a.c.PreviewURL(id, fileID)
	return u, asErr(e)
}

// PreviewText returns up to maxBytes of a text file and whether it was cut.
func (a *Archive) PreviewText(id, fileID string, maxBytes int) (app.TextPreview, error) {
	t, trunc, e := a.c.PreviewText(id, fileID, maxBytes)
	return app.TextPreview{Text: t, Truncated: trunc}, asErr(e)
}

// CheckNames lets the UI ask once before an add: which of the offered names
// a live child of parentID already holds. A name given with a trailing "/"
// is offered as a directory, and the collision carries the kind on both
// sides.
func (a *Archive) CheckNames(id, parentID string, names []string) ([]app.Collision, error) {
	c, e := a.c.CheckNames(id, parentID, names)
	return c, asErr(e)
}

func (a *Archive) CancelOp(opID string) error { return asErr(a.c.CancelOp(opID)) }

func (a *Archive) Op(opID string) (app.OpView, error) {
	o, e := a.c.Op(opID)
	return o, asErr(e)
}

// Keys is the ways in, and backups.
type Keys struct {
	c *app.Core
}

func (k *Keys) Slots() []app.SlotView { return k.c.Slots() }

// BeginEnroll adds a way in: "token", "password" or "recovery". An
// enrolled key inherits the vault's entangled password and is wrapped from
// the kept K_P, so no password is chosen here (APP.md §13). withRecoveryKey
// proves with a recovery key instead of a YubiKey: the user has none of the
// vault's at hand; for a YubiKey or a recovery key added to a vault with a
// YubiKey and a recovery key (ruled 2026-10-27).
func (k *Keys) BeginEnroll(kind, label string, withRecoveryKey bool) error {
	return asErr(k.c.BeginEnroll(app.EnrollOptions{Kind: app.EnrollKind(kind), Label: label, WithRecoveryKey: withRecoveryKey}))
}

// BeginSwitchToToken switches a password vault to a YubiKey, the password
// going on as the vault's, asked after the YubiKey's PIN, in one commit:
// keepPassword carries it over in the same words, typed once as the proof,
// else a new one is chosen in the ceremony; rekey re-keys the vault in the
// same commit; withRecoveryKey proves with a recovery key, and only with a
// new password (ruled 2026-11-07). No password is an argument: each is typed
// into the ceremony's prompt.
func (k *Keys) BeginSwitchToToken(label string, keepPassword, rekey, withRecoveryKey bool) error {
	return asErr(k.c.BeginSwitchToToken(app.SwitchOptions{Label: label, KeepPassword: keepPassword, Rekey: rekey, WithRecoveryKey: withRecoveryKey}))
}

// EntangledState is the Keys page's row for the vault's password: whether
// it is on, whether the invariant would let it be turned on, whether the
// vault has a YubiKey or a standalone password, and whether Switch to a
// YubiKey… could begin.
func (k *Keys) EntangledState() app.EntangledState { return k.c.EntangledState() }

// SetEntangled turns the vault's password on or off; turning it on asks
// for the new password in the ceremony, and rekey re-keys the vault in the
// same commit. Turning it off takes neither rekey nor a backup.
// withRecoveryKey, here and in every act below that takes it, proves with
// one of the vault's recovery keys instead of a YubiKey (ruled 2026-11-29).
func (k *Keys) SetEntangled(on, rekey bool, backupPath string, withRecoveryKey bool) error {
	return asErr(k.c.SetEntangled(on, rekey, backupPath, withRecoveryKey))
}

// ChangeEntangledPassword replaces the vault's password; a ceremony, and the
// old password is never a field. rekey re-keys the vault in the same commit;
// a backupPath that is not empty exports a backup inside the ceremony, after
// the change.
func (k *Keys) ChangeEntangledPassword(rekey bool, backupPath string, withRecoveryKey bool) error {
	return asErr(k.c.ChangeEntangledPassword(rekey, backupPath, withRecoveryKey))
}

// RemoveSlot removes an unlock method; rekey re-keys the vault in the same
// commit; backupPath as above.
func (k *Keys) RemoveSlot(recipientID string, rekey bool, backupPath string, withRecoveryKey bool) error {
	return asErr(k.c.RemoveSlot(recipientID, rekey, backupPath, withRecoveryKey))
}

// BeginRename gives a YubiKey or a recovery key a new name: a ceremony that
// proves first, then one commit re-wrapping that record under the name. An
// empty label is the default ("Recovery key"; a YubiKey's serial's name,
// proved with that YubiKey alone, so withRecoveryKey is refused there).
func (k *Keys) BeginRename(recipientID, label string, withRecoveryKey bool) error {
	return asErr(k.c.BeginRename(recipientID, label, withRecoveryKey))
}

// RotateNow re-keys the vault; backupPath as above.
func (k *Keys) RotateNow(backupPath string, withRecoveryKey bool) error {
	return asErr(k.c.RotateNow(backupPath, withRecoveryKey))
}

// ReplaceRecoveryKeys makes as many new recovery keys as the vault has,
// shows each to be kept, and on the user's confirmation replaces every old
// one and re-keys the vault in one commit; backupPath as above. The digits
// arrive over the one-time URL, never here.
func (k *Keys) ReplaceRecoveryKeys(backupPath string, withRecoveryKey bool) error {
	return asErr(k.c.ReplaceRecoveryKeys(backupPath, withRecoveryKey))
}

func (k *Keys) ExportBackup(path string, withRecoveryKey bool) error {
	return asErr(k.c.ExportBackup(path, withRecoveryKey))
}

// RevealRecoveryKey shows a recovery slot's key again, after a protector
// unlock (a YubiKey or the password); withRecoveryKey is refused params,
// since a showing is never a recovery key's (DESIGN §5). The digits arrive
// over the one-time URL, never here.
func (k *Keys) RevealRecoveryKey(recipientID string, withRecoveryKey bool) error {
	return asErr(k.c.RevealRecoveryKey(recipientID, withRecoveryKey))
}

// SaveRecoveryKey writes the key behind a reveal's handle to a path the
// user chose; the handle is the URL's token, not the digits.
func (k *Keys) SaveRecoveryKey(handle, path string) error {
	return asErr(k.c.SaveRecoveryKey(handle, path))
}

// DropRecoveryKey ends a reveal's handle when its dialog closes.
func (k *Keys) DropRecoveryKey(handle string) error { return asErr(k.c.DropRecoveryKey(handle)) }

// VerifyBackup proves a backup opens with its recovery key, on a copy;
// nothing changes.
func (k *Keys) VerifyBackup(path string) error { return asErr(k.c.VerifyBackup(path)) }

// Settings is the machine-local settings plus the registry's timeouts.
type Settings struct {
	c *app.Core
}

func (s *Settings) Get() app.Settings        { return s.c.GetSettings() }
func (s *Settings) Set(v app.Settings) error { return asErr(s.c.SetSettings(v)) }
