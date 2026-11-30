package api

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/app"
)

// TestBoundSurface is the guard of APP.md §1: the exported method set of
// every service type, names and signatures, is exactly this allowlist.
// Wails binds by reflection, promoted methods included, so a new method
// or a changed signature must be a deliberate edit here.
func TestBoundSurface(t *testing.T) {
	want := map[string][]string{
		"Vault": {
			"Activity()",
			"BackupStatus() app.BackupStatus",
			"BeginUnlock(string) error",
			"CancelUnlock() error",
			"CreateVault(string, string, string, string, bool, bool) error",
			"DiscardRecords(string) error",
			"FinishSetup(string, string, bool) error",
			"ImportFile(string, string, string, string, string, bool, bool) error",
			"IncomingRecords(string) (app.IncomingFile, error)",
			"InspectFile(string) (app.FileInfo, error)",
			"InspectRecords(string, bool) error",
			"LastExportAt() int64",
			"Lock()",
			"MergeRecords(string, []string) error",
			"OpenVaultFile(string, string) error",
			"Readers() ([]app.Reader, error)",
			"Reopen() error",
			"Status() app.VaultStatus",
		},
		"Archives": {
			"CheckFiles() (app.CheckReport, error)",
			"Close(string) error",
			"CloseAll() []string",
			"Compact(string) (string, error)",
			"Create(string, string, string) (string, error)",
			"Delete(string, bool) error",
			"Details(string) (app.ArchiveDetails, error)",
			"Forget(string) error",
			"Hide(string) error",
			"Leave(string) error",
			"List(bool) ([]app.ArchiveSummary, error)",
			"Locate(string, string) error",
			"Open(string) (app.ArchiveStat, error)",
			"OpenPath(string) (app.OpenPathResult, error)",
			"ReclaimSpace(string) (string, error)",
			"Rename(string, string) error",
			"Restore(string) error",
			"RotateKey(string) (string, error)",
			"SetDescription(string, string) error",
			"Unhide(string) error",
			"Verify(string) (string, error)",
		},
		"Archive": {
			"AddFiles(string, string, []string, string) (string, error)",
			"AddFolder(string, string, string, string) (string, error)",
			"CancelOp(string) error",
			"CheckNames(string, string, []string) ([]app.Collision, error)",
			"Children(string, string, string) ([]app.ChildRef, error)",
			"CreateFolder(string, string, string) (string, error)",
			"Delete(string, []string) error",
			"Extract(string, []string, string, string, map[string]string) (string, error)",
			"Move(string, []string, string) error",
			"Op(string) (app.OpView, error)",
			"Page(string, string, string, int, int) (app.Page, error)",
			"PreviewText(string, string, int) (app.TextPreview, error)",
			"PreviewURL(string, string) (string, error)",
			"Rename(string, string, string) error",
			"Replace(string, string, string) (string, error)",
			"Stat(string) (app.ArchiveStat, error)",
		},
		"Keys": {
			"BeginEnroll(string, string, bool) error",
			"BeginRename(string, string, bool) error",
			"BeginSwitchToToken(string, bool, bool, bool) error",
			"ChangeEntangledPassword(bool, string, bool) error",
			"DropRecoveryKey(string) error",
			"EntangledState() app.EntangledState",
			"ExportBackup(string, bool) error",
			"RemoveSlot(string, bool, string, bool) error",
			"ReplaceRecoveryKeys(string, bool) error",
			"RevealRecoveryKey(string, bool) error",
			"RotateNow(string, bool) error",
			"SaveRecoveryKey(string, string) error",
			"SetEntangled(bool, bool, string, bool) error",
			"Slots() []app.SlotView",
			"VerifyBackup(string) error",
		},
		"Settings": {
			"Get() app.Settings",
			"Set(app.Settings) error",
		},
		"Shell": {
			"ClipboardFiles() (app.Clipboard, error)",
			"CloseDecided(string, bool) error",
			"CloseWindow()",
			"DragOut(string, []string) (app.DragOutResult, error)",
			"OpenDataFolder() error",
			"PendingOpen() app.OpenRequest",
			"PickFiles(string, bool) ([]string, error)",
			"PickFolder(string) (string, error)",
			"Quit()",
			"QuitDecided(bool)",
			"Reveal(string) error",
			"SaveFile(string, string, string) (string, error)",
			"ShowWindow()",
			"StageGreen(bool, int, string)",
		},
	}
	var c *app.Core
	services := []any{&Vault{c: c}, &Archives{c: c}, &Archive{c: c}, &Keys{c: c}, &Settings{c: c}, &Shell{}}
	for _, svc := range services {
		typ := reflect.TypeOf(svc)
		name := typ.Elem().Name()
		var got []string
		for i := 0; i < typ.NumMethod(); i++ {
			m := typ.Method(i)
			switch m.Name {
			case "ServiceName", "ServiceStartup", "ServiceShutdown", "ServeHTTP":
				continue
			}
			got = append(got, signature(m))
		}
		exp := want[name]
		if strings.Join(got, "\n") != strings.Join(exp, "\n") {
			t.Errorf("%s: bound surface changed\n got: %v\nwant: %v", name, got, exp)
		}
		// No embedded fields, no exported fields: nothing is promoted.
		st := typ.Elem()
		for i := 0; i < st.NumField(); i++ {
			f := st.Field(i)
			if f.Anonymous || f.IsExported() {
				t.Errorf("%s.%s: services carry only unexported, non-embedded fields", name, f.Name)
			}
		}
	}
}

// signature renders a method as "Name(in, ...) out" without the receiver.
func signature(m reflect.Method) string {
	ft := m.Type
	var in, out []string
	for i := 1; i < ft.NumIn(); i++ {
		in = append(in, ft.In(i).String())
	}
	for i := 0; i < ft.NumOut(); i++ {
		out = append(out, ft.Out(i).String())
	}
	s := m.Name + "(" + strings.Join(in, ", ") + ")"
	switch len(out) {
	case 0:
	case 1:
		s += " " + out[0]
	default:
		s += " (" + strings.Join(out, ", ") + ")"
	}
	return s
}

// TestMarshalError: only the coded shape crosses; anything else is
// "internal".
func TestMarshalError(t *testing.T) {
	if got := string(MarshalError(&app.Error{Code: app.CodeTokenPIN})); got != `{"code":"token.pin"}` {
		t.Errorf("coded: %s", got)
	}
	if got := string(MarshalError(errString("offset 0x1234 in /Users/me/vault.eks"))); got != `{"code":"internal"}` {
		t.Errorf("foreign error leaked: %s", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// TestOpenDataFolder: the shell's own data folder is opened, never a path
// the page names; a file manager that fails answers io, as Reveal does,
// and a shell that lent no folder answers internal (APP.md 2.4).
func TestOpenDataFolder(t *testing.T) {
	var got string
	s := NewShell(Hooks{DataDir: `C:\Users\me\AppData\Local\Enfold`, OpenFolder: func(p string) error { got = p; return nil }})
	if err := s.OpenDataFolder(); err != nil || got != `C:\Users\me\AppData\Local\Enfold` {
		t.Fatalf("opened %q: %v", got, err)
	}
	s = NewShell(Hooks{DataDir: `C:\x`, OpenFolder: func(string) error { return errString("explorer") }})
	if string(MarshalError(s.OpenDataFolder())) != `{"code":"io"}` {
		t.Fatalf("a failed open: %s", MarshalError(s.OpenDataFolder()))
	}
	for _, h := range []Hooks{{}, {DataDir: `C:\x`}, {OpenFolder: func(string) error { return nil }}} {
		if string(MarshalError(NewShell(h).OpenDataFolder())) != `{"code":"internal"}` {
			t.Fatalf("no folder lent: %+v", h)
		}
	}
}

// TestClipboardFiles: Paste's source is the shell's reader, called once per
// ask; its error is io, a reader the shell did not lend is internal, and an
// empty clipboard answers an empty list — never null — so the page greys
// the item rather than reading a missing field (APP.md §3, §6).
func TestClipboardFiles(t *testing.T) {
	calls := 0
	want := app.Clipboard{Files: []app.ClipFile{{Path: `D:\Pictures\a.jpg`}, {Path: `D:\Pictures\2024`, IsDir: true}}, Move: true}
	s := NewShell(Hooks{ClipboardFiles: func() (app.Clipboard, error) { calls++; return want, nil }})
	got, err := s.ClipboardFiles()
	if err != nil || calls != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v after %d calls", got, err, calls)
	}
	s = NewShell(Hooks{ClipboardFiles: func() (app.Clipboard, error) { return app.Clipboard{}, nil }})
	if got, err := s.ClipboardFiles(); err != nil || got.Files == nil || len(got.Files) != 0 || got.Move {
		t.Fatalf("an empty clipboard: %+v, %v", got, err)
	}
	s = NewShell(Hooks{ClipboardFiles: func() (app.Clipboard, error) { return app.Clipboard{}, errString("held") }})
	if got, err := s.ClipboardFiles(); string(MarshalError(err)) != `{"code":"io"}` || got.Files == nil {
		t.Fatalf("a clipboard that would not open: %+v, %s", got, MarshalError(err))
	}
	if _, err := NewShell(Hooks{}).ClipboardFiles(); string(MarshalError(err)) != `{"code":"internal"}` {
		t.Fatalf("no reader lent: %s", MarshalError(err))
	}
}

// TestStageGreen: the page's word about the touch's green reaches the
// shell's hook as it was said, with the page's duration and curve, a
// repeat included — the shell decides what a repeat changes — and a shell
// that lent no hook takes it as nothing (APP.md §2.4, §6).
func TestStageGreen(t *testing.T) {
	type word struct {
		on    bool
		ms    int
		curve string
	}
	said := []word{
		{true, 220, "cubic-bezier(0.2, 0, 0, 1)"},
		{true, 0, ""},
		{false, 160, "linear(0, 0.271, 0.488, 1)"},
	}
	var got []word
	s := NewShell(Hooks{StageGreen: func(on bool, ms int, curve string) { got = append(got, word{on, ms, curve}) }})
	for _, w := range said {
		s.StageGreen(w.on, w.ms, w.curve)
	}
	if !reflect.DeepEqual(got, said) {
		t.Fatalf("the hook heard %v", got)
	}
	NewShell(Hooks{}).StageGreen(true, 220, "ease") // no hook: no panic
}

// TestQuitDecided: the page's answer to its quit question reaches the
// shell's hook as it was given, Quit and Keep running alike, and a shell
// that lent no hook takes it as nothing (APP.md §2.4; ruled 2026-11-03).
func TestQuitDecided(t *testing.T) {
	var got []bool
	s := NewShell(Hooks{QuitDecided: func(proceed bool) { got = append(got, proceed) }})
	s.QuitDecided(false)
	s.QuitDecided(true)
	if !reflect.DeepEqual(got, []bool{false, true}) {
		t.Fatalf("the hook heard %v", got)
	}
	NewShell(Hooks{}).QuitDecided(true) // no hook: no panic
}
