//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// The family, member 9 (the selection's races, ruled 2026-12-10): retire
// must not remove a name it did not create. Two retirements of one file in
// one second, the second meeting a source that will not open: the first
// kept copy, whose name the second would have taken, still exists. Windows
// only, since the source is held with no sharing at all. vaultPlace is false
// both times, so both copies take the same prefix and extension
// (otherPrefix, .bin): with true the first would be a damaged copy and the
// names would differ.
func TestARetirementThatFailsKeepsTheCopyBeforeIt(t *testing.T) {
	data := t.TempDir()
	c, _ := freshCore(t, data) // a fake clock: both retirements stamp the same second
	path := filepath.Join(t.TempDir(), "junk.bin")
	if err := os.WriteFile(path, []byte("not a keystore at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := c.retire(path, false)
	if err != nil {
		t.Fatalf("the first retirement: %v", err)
	}
	u, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	held, err := windows.CreateFile(u, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("holding the source: %v", err)
	}
	defer windows.CloseHandle(held)
	if _, err := c.retire(path, false); err == nil {
		t.Fatal("the second retirement copied a source held with no sharing")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("the first kept copy %s was removed: %v", first, err)
	}
}
