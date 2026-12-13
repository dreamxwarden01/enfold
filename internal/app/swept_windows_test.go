//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The spellings Windows allows for a swept place, and the refusal that has
// to see through every one of them (nothing kept goes where Enfold clears,
// ruled 2026-12-12): a refusal walked around by another spelling of the same
// place protects nothing.

// junction makes link a junction onto target with mklink /J, which needs no
// privilege, and skips when the machine refuses it (a policy, a volume that
// is not NTFS), as the vault-source tests do.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if err := exec.Command("cmd", "/c", "mklink", "/J", link, target).Run(); err != nil {
		t.Skipf("this machine will not make a junction: %v", err)
	}
}

// TestSweptPlaceSpellingsOnWindows: case, the two prefixes, a trailing
// separator, forward slashes, a trailing dot, a short name, a stream, the NT
// prefix and a device path that names the drive further along are each the
// swept place itself; a prefix before a file beside the profile is still a
// file beside it.
func TestSweptPlaceSpellingsOnWindows(t *testing.T) {
	c, _, data, profile := predicateCore(t)
	inside := filepath.Join(profile, "x.txt")
	if err := os.WriteFile(inside, []byte("left by a preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := map[string]string{
		"the profile in upper case":       strings.ToUpper(filepath.Join(profile, "v.eks")),
		`\\?\ before it`:                  `\\?\` + filepath.Join(profile, "v.eks"),
		`\\.\ before it`:                  `\\.\` + filepath.Join(profile, "v.eks"),
		"a trailing separator":            profile + `\`,
		"forward slashes":                 filepath.ToSlash(filepath.Join(profile, "v.eks")),
		"a trailing dot on the folder":    filepath.Join(data, profileDirName+".", "v.eks"),
		"a trailing dot on the file":      filepath.Join(profile, "v.eks."),
		"a stream of the profile folder":  filepath.Join(data, profileDirName+":v.eks"),
		"a stream of a file inside it":    inside + ":v.eks",
		"the settings file in upper case": filepath.Join(data, "SETTINGS.JSON"),
	}
	if short := shortSpelling(t, profile); short == "" {
		t.Log("this volume makes no 8.3 short names; the short spelling is not exercised")
	} else {
		refused["the 8.3 spelling of the profile"] = filepath.Join(short, "v.eks")
	}
	for name, p := range refused {
		if !c.sweptPlace(p) {
			t.Errorf("%s (%q) was not judged a swept place", name, p)
		}
	}

	// The object manager's other doors to the drive, which the security and
	// mutation reviews found walked around the predicate (2026-12-12): the NT
	// prefix \??\, which filepath.Abs reads as a rooted path on the current
	// drive, and a drive's name further along a device path, whose colon was
	// cut as a stream's. Each is asserted where Windows reaches the profile
	// by it, as a file in the profile, a file not there yet and a stream of
	// the folder; /??/ with slashes reaches nothing.
	if vol := filepath.VolumeName(profile); len(vol) == 2 && vol[1] == ':' {
		rest := profile[len(vol):]
		for _, door := range []string{
			`\??\` + vol,
			`\??\` + strings.ToLower(vol),
			`\??\Global\` + vol,
			`\??\GLOBALROOT\??\` + vol,
			`\??\UNC\localhost\` + vol[:1] + `$`,
			`\\?\Global\` + vol,
			`\\.\Global\` + vol,
			`\\?\Global\Global\` + vol,
			`\\?\GLOBALROOT\??\` + vol,
			`\\.\GLOBALROOT\??\` + vol,
			`\\?\GLOBALROOT\GLOBAL??\` + vol,
			`\\?\GLOBALROOT\DosDevices\` + vol,
		} {
			spelled := door + rest
			if !reachesFile(spelled+`\x.txt`, inside) {
				t.Logf("Windows does not reach the profile by %q here; not asserted", door)
				continue
			}
			for _, p := range []string{spelled + `\x.txt`, spelled + `\v.eks`, spelled + `\new\v.eks`, spelled + `:v.eks`} {
				if !c.sweptPlace(p) {
					t.Errorf("%q, the profile by the door %q, was not judged a swept place", p, door)
				}
			}
		}
		if p := `/??/` + vol + filepath.ToSlash(rest); reachesFile(p, profile) && !c.sweptPlace(p+"/v.eks") {
			t.Errorf("%q reaches the profile and was not judged a swept place", p+"/v.eks")
		}
	}

	beside := filepath.Join(data, "WebView2x")
	mkdirs(t, beside)
	if p := `\\?\` + filepath.Join(beside, "v.eks"); c.sweptPlace(p) {
		t.Errorf("a file beside the profile (%q) was judged a swept place", p)
	}
}

// TestSweptPlaceThroughJunctions: a junction onto the profile and one onto
// a folder inside it are the profile, by the final name; a junction inside
// the profile that points out of it is removed with the profile, so a path
// through it is refused by the part that is the profile, while the folder
// it points at stays legitimate by its own name. Each refusal is the
// predicate's and each entry point's.
func TestSweptPlaceThroughJunctions(t *testing.T) {
	h := newHarness(t, nil, nil)
	profile := filepath.Join(h.c.deps.DataDir, profileDirName)
	safe := filepath.Join(h.dir, "safe")
	mkdirs(t, filepath.Join(profile, "sub"), safe)
	j := filepath.Join(h.dir, "j")
	junction(t, j, profile)
	k := filepath.Join(h.dir, "k")
	junction(t, k, filepath.Join(profile, "sub"))
	out := filepath.Join(profile, "out")
	junction(t, out, safe)

	for _, p := range []string{
		filepath.Join(j, "v.eks"),
		filepath.Join(k, "v.eks"),
		filepath.Join(out, "v.eks"),
	} {
		if !h.c.sweptPlace(p) {
			t.Errorf("%s, through a junction, was not judged a swept place", p)
		}
	}
	if p := filepath.Join(safe, "v.eks"); h.c.sweptPlace(p) {
		t.Errorf("%s, the target of a junction inside the profile, was judged a swept place", p)
	}

	first := EnrollOptions{Kind: EnrollPassword, Label: "Password"}
	for _, p := range []string{filepath.Join(j, "v.eks"), filepath.Join(k, "v.eks"), filepath.Join(out, "v.eks")} {
		if e := h.c.CreateVault(p, "Mine", first, false); !isCode(e, CodeSweptPlace) {
			t.Errorf("CreateVault(%s): %v", p, e)
		}
	}
	if err := os.WriteFile(filepath.Join(profile, "copy.eks"), h.vaultBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if e := h.c.OpenVaultFile(filepath.Join(j, "copy.eks"), ""); !isCode(e, CodeSweptPlace) {
		t.Errorf("OpenVaultFile of a copy in the profile, through a junction: %v", e)
	}
	if e := h.c.ExportBackup(filepath.Join(j, "b.eks"), false); !isCode(e, CodeSweptPlace) {
		t.Errorf("ExportBackup through a junction onto the profile: %v", e)
	}
	if _, e := h.c.CreateArchive(filepath.Join(j, "a.efd"), "Lost", compressionNormal); !isCode(e, CodeSweptPlace) {
		t.Errorf("CreateArchive through a junction onto the profile: %v", e)
	}
	noCeremony(t, h.c, "a refusal through a junction")
}

// TestSweptPlaceByAnotherNameOfTheVolume: the loopback share of the disk the
// profile is on, and the volume's GUID name, spell the same folder by a
// name the file system's final path does not turn back into the drive
// letter (\\?\UNC\localhost\D$\...); the identity leg is what sees them.
// The share is only read, and the test skips when it cannot be reached.
func TestSweptPlaceByAnotherNameOfTheVolume(t *testing.T) {
	c, _, _, profile := predicateCore(t)
	resolved := resolveLinks(profile)
	vol := filepath.VolumeName(resolved)
	if len(vol) != 2 || vol[1] != ':' {
		t.Skipf("the profile %q is not on a drive letter", resolved)
	}
	rest := resolved[len(vol)+1:] // past "D:\"

	share := `\\localhost\` + vol[:1] + `$\` + rest
	if _, err := os.Stat(share); err != nil {
		t.Logf("the loopback share cannot be reached (%v); its spelling is not exercised", err)
	} else {
		// What the spelling leg alone sees: logged, so a run says which leg
		// refused.
		t.Logf("the share's spelling resolves to %q", resolveLinks(share))
		if !c.sweptPlace(filepath.Join(share, "v.eks")) {
			t.Errorf("the loopback share's spelling %q was not judged a swept place", share)
		}
	}

	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &buf[0], uint32(len(buf))); err != nil {
		t.Logf("the volume gives no GUID name (%v); its spelling is not exercised", err)
		return
	}
	guid := windows.UTF16ToString(buf) // \\?\Volume{...}\
	if p := filepath.Join(guid+rest, "v.eks"); !c.sweptPlace(p) {
		t.Errorf("the volume GUID spelling %q was not judged a swept place", p)
	}
}

// Every spelling of each swept place, judged two ways and the two compared
// (the security review of swept_place, folded in here, 2026-12-12). The
// first is the predicate's own word (sweptPlace). The second is the file
// system's: a spelling REACHES a place when os.Stat of it answers the
// identity of a file known to lie there, which no spelling can lie about.
// A spelling that reaches and is not refused walks around the rule and
// fails the test, but for the share's two cases the specification's
// section 7 accepts, which are logged; one that is refused and does not
// reach is the safe side and is only counted. Everything is under
// t.TempDir(), and the loopback share is only read. A -short run asks one
// name of the volume of each kind; a full run asks every name and case.

// sweptWorld is a data folder laid out as the application lays its own:
// the profile in the data folder, the installed application's profile under
// another LOCALAPPDATA, the drag staging root outside the data folder, and
// the shell's list given through Deps.Swept as main_windows.go gives it.
type sweptWorld struct {
	c                                        *Core
	dir, data, profile, installed, drag      string
	settings, settingsTmp, log, logOld, safe string
}

// newSweptWorld lays the world out, with a file in each swept folder whose
// identity the spellings are judged against, and the legitimate neighbours
// a refusal must not reach.
func newSweptWorld(t *testing.T) *sweptWorld {
	t.Helper()
	dir := resolveLinks(t.TempDir())
	w := &sweptWorld{dir: dir, data: filepath.Join(dir, "data")}
	w.profile = filepath.Join(w.data, profileDirName)
	w.installed = filepath.Join(dir, "lad", "Enfold", profileDirName)
	w.drag = filepath.Join(dir, "temp", "Enfold", "drag")
	w.settings = filepath.Join(w.data, "settings.json")
	w.settingsTmp = w.settings + ".tmp"
	w.log = filepath.Join(w.data, "enfold.log")
	w.logOld = w.log + ".1"
	w.safe = filepath.Join(dir, "safe")
	mkdirs(t, filepath.Join(w.profile, "sub"), w.installed, w.drag, w.safe,
		filepath.Join(w.data, "WebView2x"), filepath.Join(w.data, "WebView2-old"), filepath.Join(w.data, "notes"))
	for _, f := range []string{
		w.settings, w.log,
		filepath.Join(w.profile, "x.txt"), filepath.Join(w.profile, "sub", "y.txt"),
		filepath.Join(w.installed, "x.txt"), filepath.Join(w.drag, "x.txt"),
		filepath.Join(w.safe, "z.txt"), filepath.Join(w.data, "vault.eks"),
		filepath.Join(w.data, "vault-replaced-1-000.eks"), filepath.Join(w.data, "settings.json.bak"),
		filepath.Join(w.data, "WebView2x", "v.eks"), filepath.Join(w.data, "WebView2-old", "v.eks"),
		filepath.Join(w.data, "notes", "settings.json"), filepath.Join(dir, "beside.eks"),
	} {
		if err := os.WriteFile(f, []byte("a file"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New(Deps{Events: &recorder{}, Clock: newFakeClock(), DataDir: w.data, DragRoot: w.drag,
		Swept: []string{w.profile, w.log, w.logOld, w.installed}})
	if err != nil {
		t.Fatal(err)
	}
	w.c = c
	return w
}

// volumeAlias is another name of a volume: what replaces "D:" in a path,
// the label a line is written with (the machine's own name is not
// written), and whether it goes through the redirector, a share being the
// one kind section 7 of the specification leaves open in two cases.
type volumeAlias struct {
	prefix, label string
	share         bool
}

// volumeAliases is the other names of the volume p is on: the loopback
// shares (only when they answer), the volume's GUID name, its device under
// GLOBALROOT, the DOS-device directory under GLOBALROOT and Global, and the
// NT prefix. A -short run keeps one of each kind.
func volumeAliases(t *testing.T, p string) []volumeAlias {
	t.Helper()
	vol := filepath.VolumeName(p)
	if len(vol) != 2 || vol[1] != ':' {
		return nil
	}
	var out []volumeAlias
	hosts := [][2]string{{"localhost", "localhost"}}
	if !testing.Short() {
		hosts = append(hosts, [2]string{"127.0.0.1", "127.0.0.1"}, [2]string{"LOCALHOST", "LOCALHOST"})
		if n := os.Getenv("COMPUTERNAME"); n != "" {
			hosts = append(hosts, [2]string{n, "<this computer>"})
		}
	}
	for _, h := range hosts {
		s := `\\` + h[0] + `\` + vol[:1] + `$`
		if _, err := os.Stat(s + `\`); err != nil {
			t.Logf("the share of %s does not answer: not exercised", h[1])
			continue
		}
		tail := h[1] + `\` + vol[:1] + `$`
		out = append(out,
			volumeAlias{s, `\\` + tail, true},
			volumeAlias{`\\?\UNC\` + h[0] + `\` + vol[:1] + `$`, `\\?\UNC\` + tail, true},
			volumeAlias{`\\.\UNC\` + h[0] + `\` + vol[:1] + `$`, `\\.\UNC\` + tail, true},
			volumeAlias{`\??\UNC\` + h[0] + `\` + vol[:1] + `$`, `\??\UNC\` + tail, true},
			volumeAlias{`\\?\GLOBALROOT\Device\Mup\` + h[0] + `\` + vol[:1] + `$`, `\\?\GLOBALROOT\Device\Mup\` + tail, true},
		)
	}
	root, _ := windows.UTF16PtrFromString(vol + `\`)
	buf := make([]uint16, 128)
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &buf[0], uint32(len(buf))); err == nil {
		guid := strings.TrimSuffix(windows.UTF16ToString(buf), `\`) // \\?\Volume{...}
		out = append(out,
			volumeAlias{guid, `\\?\Volume{GUID}`, false},
			volumeAlias{`\\.\` + guid[4:], `\\.\Volume{GUID}`, false},
			volumeAlias{`\??\` + guid[4:], `\??\Volume{GUID}`, false},
		)
	}
	dev := make([]uint16, 512)
	if n, err := windows.QueryDosDevice(windows.StringToUTF16Ptr(vol), &dev[0], uint32(len(dev))); err == nil && n > 0 {
		d := windows.UTF16ToString(dev) // \Device\HarddiskVolumeN
		out = append(out,
			volumeAlias{`\\?\GLOBALROOT` + d, `\\?\GLOBALROOT\Device\HarddiskVolumeN`, false},
			volumeAlias{`\\.\GLOBALROOT` + d, `\\.\GLOBALROOT\Device\HarddiskVolumeN`, false},
			volumeAlias{`\??\GLOBALROOT` + d, `\??\GLOBALROOT\Device\HarddiskVolumeN`, false},
		)
	}
	out = append(out,
		volumeAlias{`\\?\GLOBALROOT\??\` + vol, `\\?\GLOBALROOT\??\D:`, false},
		volumeAlias{`\\.\GLOBALROOT\??\` + vol, `\\.\GLOBALROOT\??\D:`, false},
		volumeAlias{`\\?\GLOBALROOT\GLOBAL??\` + vol, `\\?\GLOBALROOT\GLOBAL??\D:`, false},
		volumeAlias{`\\?\GLOBALROOT\DosDevices\` + vol, `\\?\GLOBALROOT\DosDevices\D:`, false},
		volumeAlias{`\\.\Global\` + vol, `\\.\Global\D:`, false},
		volumeAlias{`\\?\Global\` + vol, `\\?\Global\D:`, false},
		volumeAlias{`\\?\Global\Global\` + vol, `\\?\Global\Global\D:`, false},
		volumeAlias{`\??\` + vol, `\??\D:`, false},
		volumeAlias{`\??\` + strings.ToLower(vol), `\??\d:`, false},
		volumeAlias{`/??/` + vol, `/??/D:`, false},
		volumeAlias{`\??\Global\` + vol, `\??\Global\D:`, false},
	)
	if !testing.Short() {
		return out
	}
	// One name of each kind: the others answered the same in the review's
	// full run, and every device spelling has its own row in
	// TestSweptPlaceSpellingsOnWindows.
	var brief []volumeAlias
	for _, n := range out {
		switch {
		case strings.HasPrefix(n.label, `\\localhost\`), strings.HasPrefix(n.label, `\\?\UNC\localhost\`), strings.HasPrefix(n.label, `\??\UNC\localhost\`),
			n.label == `\\?\Volume{GUID}`, n.label == `\\?\GLOBALROOT\Device\HarddiskVolumeN`,
			n.label == `\\?\Global\D:`, n.label == `\\.\GLOBALROOT\??\D:`, n.label == `\??\D:`:
			brief = append(brief, n)
		}
	}
	return brief
}

// spelling is one spelling of a path, how it was made, and which other
// name of the volume it goes by, if any.
type spelling struct {
	how, path string
	name      *volumeAlias
}

// share reports a spelling by a share, which section 7 accepts open when
// it also passes a junction into a folder inside a swept place, or names a
// swept file that is not there.
func (s spelling) share() bool { return s.name != nil && s.name.share }

// spellingsOf is every spelling of the absolute, plain path p that needs
// nothing made on the disk.
func spellingsOf(t *testing.T, p string, names []volumeAlias) []spelling {
	t.Helper()
	vol := filepath.VolumeName(p)
	rest := p[len(vol):] // \a\b\c
	parts := strings.Split(strings.TrimPrefix(rest, `\`), `\`)
	out := []spelling{
		{"plain", p, nil},
		{"upper case", vol + strings.ToUpper(rest), nil},
		{"lower case", strings.ToLower(p), nil},
		{"a trailing dot", p + ".", nil},
		{"two trailing dots", p + "..", nil},
		{"a trailing space", p + " ", nil},
		{"a trailing dot and space", p + ". ", nil},
		{"a trailing separator", p + `\`, nil},
		{`a trailing \.`, p + `\.`, nil},
		{"forward slashes", filepath.ToSlash(p), nil},
		{"mixed slashes", vol + `/` + strings.Join(parts, `\`), nil},
		{"doubled separators", vol + strings.ReplaceAll(rest, `\`, `\\`), nil},
		{".. on the way", filepath.Dir(p) + `\zz\..\` + filepath.Base(p), nil},
		{".. through a child", p + `\zz\..`, nil},
		{`\\?\`, `\\?\` + p, nil},
		{`\\.\`, `\\.\` + p, nil},
		{`//?/ and slashes`, `//?/` + filepath.ToSlash(p), nil},
		{`//./ and slashes`, `//./` + filepath.ToSlash(p), nil},
		{`\\?\ upper case`, `\\?\` + vol + strings.ToUpper(rest), nil},
		{`\\?\ and a lower-case drive`, `\\?\` + strings.ToLower(vol) + rest, nil},
		{`\\?\ and a .. on the way`, `\\?\` + filepath.Dir(p) + `\zz\..\` + filepath.Base(p), nil},
		{`\\?\ and a trailing dot`, `\\?\` + p + ".", nil},
		{"a stream", p + ":s", nil},
		{"the default stream by name", p + "::$DATA", nil},
		{"rooted on the current drive", rest, nil},
	}
	// An inner name with a trailing dot is the same folder to Win32; an
	// inner name with its index's stream is the same folder to NTFS.
	for i := 0; i < len(parts)-1; i++ {
		for _, suffix := range []string{".", "::$INDEX_ALLOCATION", ":$I30:$INDEX_ALLOCATION"} {
			q := append([]string(nil), parts...)
			q[i] += suffix
			out = append(out, spelling{fmt.Sprintf("part %d of %d with %q after it", i+1, len(parts), suffix), vol + `\` + strings.Join(q, `\`), nil})
		}
	}
	if short := shortSpelling(t, p); short != "" {
		out = append(out, spelling{"the 8.3 spelling", short, nil}, spelling{`\\?\ and the 8.3 spelling`, `\\?\` + short, nil},
			spelling{"the 8.3 spelling in lower case", strings.ToLower(short), nil})
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, p); err == nil {
			out = append(out, spelling{"relative to the working directory", rel, nil}, spelling{"drive-relative", vol + rel, nil})
		}
	}
	for i := range names {
		n := &names[i]
		r := rest
		if strings.HasPrefix(n.prefix, "/") {
			r = filepath.ToSlash(rest)
		}
		out = append(out, spelling{"the volume as " + n.label, n.prefix + r, n})
		if !testing.Short() {
			out = append(out, spelling{"the volume as " + n.label + ", upper case", n.prefix + strings.ToUpper(r), n})
		}
	}
	return out
}

// folderSpelling reports a spelling of a folder that a name can be put
// after: one that reaches the folder, and is not a stream of it or a name
// Win32 trims (a trailing separator, dot or space). sep is the separator
// the spelling itself uses.
func folderSpelling(s spelling, real string) (sep string, ok bool) {
	if !reachesFile(s.path, real) || strings.Contains(s.how, "stream") ||
		strings.HasSuffix(s.path, `\`) || strings.HasSuffix(s.path, ".") || strings.HasSuffix(s.path, " ") {
		return "", false
	}
	if strings.HasPrefix(s.path, "/") {
		return "/", true
	}
	return `\`, true
}

// reachesFile reports whether spelling names the very file real is, by
// identity: what the file system says, whatever the spelling.
func reachesFile(spelling, real string) bool {
	a, err := os.Stat(spelling)
	if err != nil {
		return false
	}
	b, err := os.Stat(real)
	return err == nil && os.SameFile(a, b)
}

// openSpelling is a path the predicate allows although it lies in a swept
// place: a failure, but for a share's spelling where the case is one
// section 7 accepts (shareMayPass), which is logged.
func openSpelling(t *testing.T, s spelling, shareMayPass bool, format string, args ...any) {
	t.Helper()
	line := fmt.Sprintf(format, args...)
	if shareMayPass && s.share() {
		t.Logf("open, as the specification's section 7 accepts for a share: %s", line)
		return
	}
	t.Errorf("%s: not judged a swept place", line)
}

// spellingTally counts what a test saw, for its last line.
type spellingTally struct{ spellings, reach, open, safe int }

func (n *spellingTally) String() string {
	return fmt.Sprintf("%d spellings, %d reach the place, %d of those not refused, %d refused on the safe side",
		n.spellings, n.reach, n.open, n.safe)
}

// judgeSpelling compares the predicate with the file system for one
// spelling of something that lies in a swept place.
func judgeSpelling(t *testing.T, c *Core, n *spellingTally, what string, s spelling, real string, shareMayPass bool) {
	t.Helper()
	reaches, refused := reachesFile(s.path, real), c.sweptPlace(s.path)
	n.spellings++
	if reaches {
		n.reach++
	}
	switch {
	case reaches && !refused:
		n.open++
		openSpelling(t, s, shareMayPass, "%s, %s: %q reaches the place", what, s.how, s.path)
	case !reaches && refused:
		n.safe++
	}
}

// TestSweptPlaceEverySpellingOfAPlace: each swept place that exists (the
// profile, a folder inside it, the installed application's profile, the
// drag root, the settings, the log), each by every spelling, judged against
// the identity of a file that is there; then a tail that is not there yet
// beneath every spelling of each swept folder. No share is let through:
// the part that is the place exists, and its identity answers by any name.
func TestSweptPlaceEverySpellingOfAPlace(t *testing.T) {
	w := newSweptWorld(t)
	names := volumeAliases(t, w.dir)
	n := &spellingTally{}
	for _, real := range []string{
		filepath.Join(w.profile, "x.txt"),
		filepath.Join(w.profile, "sub", "y.txt"),
		filepath.Join(w.installed, "x.txt"),
		filepath.Join(w.drag, "x.txt"),
		w.settings,
		w.log,
		w.profile, filepath.Join(w.profile, "sub"), w.installed, w.drag,
	} {
		for _, s := range spellingsOf(t, real, names) {
			judgeSpelling(t, w.c, n, "the swept "+real[len(w.dir):], s, real, false)
		}
	}
	t.Logf("what is there: %s", n)

	tails := 0
	for _, real := range []string{w.profile, filepath.Join(w.profile, "sub"), w.installed, w.drag} {
		for _, s := range spellingsOf(t, real, names) {
			sep, ok := folderSpelling(s, real)
			if !ok {
				continue
			}
			for _, tail := range []string{"v.eks", "new" + sep + "deeper" + sep + "v.eks", "V.EKS.", "v.eks:s"} {
				p := s.path + sep + tail
				tails++
				if !w.c.sweptPlace(p) {
					openSpelling(t, s, false, "a new file in the swept %s, %s: %q", real[len(w.dir):], s.how, p)
				}
			}
		}
	}
	t.Logf("what is not there yet: %d paths asked", tails)
}

// TestSweptPlaceTheSweptFilesThatAreNotThere: settings.json.tmp between
// writes and enfold.log.1 before the first rotation have no identity, so
// only the names answer for them: every spelling that reaches the data
// folder, directly and through a junction onto it, with the name after it.
// A share is the one name section 7 leaves open here.
func TestSweptPlaceTheSweptFilesThatAreNotThere(t *testing.T) {
	w := newSweptWorld(t)
	names := volumeAliases(t, w.dir)
	jd := filepath.Join(w.dir, "jd")
	openJunction(t, jd, w.data)
	asked := 0
	for _, absent := range []string{w.settingsTmp, w.logOld} {
		base := filepath.Base(absent)
		for _, dirOf := range []string{w.data, jd} {
			for _, s := range spellingsOf(t, dirOf, names) {
				sep, ok := folderSpelling(s, w.data)
				if !ok {
					continue
				}
				for _, name := range []string{base, strings.ToUpper(base), base + ".", base + " ", base + ":s", base + "::$DATA"} {
					p := s.path + sep + name
					asked++
					if !w.c.sweptPlace(p) {
						openSpelling(t, s, true, "%s that is not there yet, %s: %q", base, s.how, p)
					}
				}
			}
		}
	}
	t.Logf("%d paths asked", asked)
}

// openJunction makes a junction and fails the test when it does not open:
// junction() alone skips when mklink is refused.
func openJunction(t *testing.T, link, target string) {
	t.Helper()
	junction(t, link, target)
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("the junction %s onto %s does not open: %v", link, target, err)
	}
}

// TestSweptPlaceJunctionsByEveryName: a junction onto a swept folder, onto
// a folder inside it, a chain of two, one onto the data folder above it,
// and one inside it that points out, each by every spelling of the path
// that leads through it. A share passing a junction into a folder inside a
// swept place is the one case section 7 leaves open here.
func TestSweptPlaceJunctionsByEveryName(t *testing.T) {
	w := newSweptWorld(t)
	names := volumeAliases(t, w.dir)
	j := filepath.Join(w.dir, "j")   // onto the profile
	k := filepath.Join(w.dir, "k")   // onto a folder inside it
	j2 := filepath.Join(w.dir, "j2") // onto j
	k2 := filepath.Join(w.dir, "k2") // onto k
	jd := filepath.Join(w.dir, "jd") // onto the data folder
	jr := filepath.Join(w.dir, "jr") // onto the drag root
	ji := filepath.Join(w.dir, "ji") // onto the installed application's profile
	out := filepath.Join(w.profile, "out")
	openJunction(t, j, w.profile)
	openJunction(t, k, filepath.Join(w.profile, "sub"))
	openJunction(t, j2, j)
	openJunction(t, k2, k)
	openJunction(t, jd, w.data)
	openJunction(t, jr, w.drag)
	openJunction(t, ji, w.installed)
	openJunction(t, out, w.safe)

	n := &spellingTally{}
	for _, c := range []struct {
		what, through, real string
		inside              bool // into a folder inside a swept place
	}{
		{"a junction onto the profile", filepath.Join(j, "x.txt"), filepath.Join(w.profile, "x.txt"), false},
		{"a junction onto a folder inside the profile", filepath.Join(k, "y.txt"), filepath.Join(w.profile, "sub", "y.txt"), true},
		{"a chain of two onto the profile", filepath.Join(j2, "x.txt"), filepath.Join(w.profile, "x.txt"), false},
		{"a chain of two onto a folder inside the profile", filepath.Join(k2, "y.txt"), filepath.Join(w.profile, "sub", "y.txt"), true},
		{"a junction onto the data folder, then the profile", filepath.Join(jd, profileDirName, "x.txt"), filepath.Join(w.profile, "x.txt"), false},
		{"a junction onto the data folder, then a folder in the profile", filepath.Join(jd, profileDirName, "sub", "y.txt"), filepath.Join(w.profile, "sub", "y.txt"), false},
		{"a junction onto the data folder, then the settings", filepath.Join(jd, "settings.json"), w.settings, false},
		{"a junction onto the data folder, then the log", filepath.Join(jd, "enfold.log"), w.log, false},
		{"a junction onto the drag root", filepath.Join(jr, "x.txt"), filepath.Join(w.drag, "x.txt"), false},
		{"a junction onto the installed profile", filepath.Join(ji, "x.txt"), filepath.Join(w.installed, "x.txt"), false},
	} {
		for _, s := range spellingsOf(t, c.through, names) {
			judgeSpelling(t, w.c, n, c.what, s, c.real, c.inside)
		}
	}
	t.Logf("through junctions, what is there: %s", n)

	// New files through each junction, by every spelling of the junction.
	for _, d := range []struct {
		dir    string
		inside bool
	}{
		{j, false}, {k, true}, {j2, false}, {k2, true},
		{filepath.Join(jd, profileDirName), false}, {filepath.Join(jd, profileDirName, "sub"), false}, {jr, false}, {ji, false},
	} {
		real := resolveLinks(d.dir)
		for _, s := range spellingsOf(t, d.dir, names) {
			sep, ok := folderSpelling(s, real)
			if !ok {
				continue
			}
			if p := s.path + sep + "new.eks"; !w.c.sweptPlace(p) {
				openSpelling(t, s, d.inside, "a new file through %s, %s: %q", d.dir[len(w.dir):], s.how, p)
			}
		}
	}

	// A junction inside the profile that points out of it goes with the
	// profile: the path through it is refused by the part that is the
	// profile, whatever the spelling, a share's included; the folder it
	// points at is not.
	for _, s := range spellingsOf(t, filepath.Join(out, "z.txt"), names) {
		if reachesFile(s.path, filepath.Join(w.safe, "z.txt")) && !w.c.sweptPlace(s.path) {
			openSpelling(t, s, false, "a junction out of the profile, %s: %q", s.how, s.path)
		}
	}
	for _, s := range spellingsOf(t, filepath.Join(w.safe, "z.txt"), names) {
		if w.c.sweptPlace(s.path) {
			t.Errorf("the folder a junction in the profile points at, %s: %q is refused", s.how, s.path)
		}
	}
}

// TestSweptPlaceNothingLegitimateIsRefused: the one place, a retired copy,
// every other file directly in the data folder, the data folder itself, a
// sibling whose name only begins like a swept one, a file beside the data
// folder: none is refused, by any spelling.
func TestSweptPlaceNothingLegitimateIsRefused(t *testing.T) {
	w := newSweptWorld(t)
	names := volumeAliases(t, w.dir)
	asked := 0
	for _, p := range []string{
		filepath.Join(w.data, "vault.eks"),
		filepath.Join(w.data, "vault-replaced-1-000.eks"),
		filepath.Join(w.data, "settings.json.bak"),
		filepath.Join(w.data, "WebView2x", "v.eks"),
		filepath.Join(w.data, "WebView2-old", "v.eks"),
		filepath.Join(w.data, "notes", "settings.json"),
		filepath.Join(w.dir, "beside.eks"),
		filepath.Join(w.safe, "z.txt"),
		w.data,
	} {
		for _, s := range spellingsOf(t, p, names) {
			asked++
			if w.c.sweptPlace(s.path) {
				t.Errorf("the legitimate %s, %s: %q is refused", p[len(w.dir):], s.how, s.path)
			}
		}
	}
	for _, p := range []string{
		w.dir,
		filepath.Dir(w.installed),               // <lad>\Enfold
		filepath.Dir(w.drag),                    // <temp>\Enfold
		filepath.Join(w.data, "new.eks"),        // not there yet
		filepath.Join(w.data, "settings.json2"), // begins like a swept file
		filepath.Join(w.data, "settings.jso"),
		filepath.Join(w.data, "settings.json.tmp2"),
		filepath.Join(w.data, "enfold.log.2"),
		filepath.Join(w.data, "enfold.log.10"),
		filepath.Join(w.data, "xenfold.log"),
		filepath.Join(w.data, "WebView2x"),
		filepath.Join(w.data, "WebView", "v.eks"),
		filepath.Join(w.data, "WebView22", "v.eks"),
		filepath.Join(w.data, "sub", profileDirName, "v.eks"), // the name, elsewhere
		filepath.Join(w.data, "notes", "enfold.log"),
		filepath.Join(w.dir, profileDirName, "v.eks"),
		filepath.Join(w.dir, "temp", "Enfold", "drag2", "a.efd"),
		filepath.Join(w.dir, "temp", "Enfold", "a.efd"),
		filepath.Join(w.dir, "lad", "Enfold", "vault.eks"),
		filepath.Join(w.dir, "lad", "Enfold", "WebView2x", "vault.eks"),
	} {
		for _, pre := range []string{"", `\\?\`, `\\.\`, `\??\`} {
			asked++
			if w.c.sweptPlace(pre + p) {
				t.Errorf("the legitimate %q is refused", pre+p)
			}
		}
	}
	t.Logf("%d legitimate paths asked", asked)
}

// volumeDoors is every other name of the volume p is on that this machine
// answers by, whatever -short says: the object manager's doors to the drive
// letter, the volume's GUID name, its device, and the loopback share by its
// own doors. Each is kept only when a file under it is reached by identity.
func volumeDoors(t *testing.T, p, probe string) []volumeAlias {
	t.Helper()
	vol := filepath.VolumeName(p)
	if len(vol) != 2 || vol[1] != ':' {
		t.Skipf("%q is not on a drive letter", p)
	}
	low := strings.ToLower(vol)
	var all []volumeAlias
	add := func(share bool, prefixes ...string) {
		for _, x := range prefixes {
			all = append(all, volumeAlias{x, x, share})
		}
	}
	// One door of each kind: the re-review's one full run asked 54, with
	// every other case and nesting of these, and they answered the same.
	add(false,
		`\\?\`+vol, `\\.\`+vol, `\??\`+vol, `\??\`+low,
		`\\?\GLOBALROOT\??\`+vol, `\\.\GLOBALROOT\??\`+vol, `\\?\GLOBALROOT\GLOBAL??\`+vol,
		`\\?\GLOBALROOT\DosDevices\Global\`+vol, `\\?\GLOBALROOT\??\GLOBALROOT\??\`+vol,
		`\\?\Global\`+vol, `\??\Global\`+vol, `\\?\Global\Global\`+vol, `\\?\GLOBAL\`+low,
	)
	root, _ := windows.UTF16PtrFromString(vol + `\`)
	buf := make([]uint16, 128)
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &buf[0], uint32(len(buf))); err == nil {
		g := strings.TrimSuffix(windows.UTF16ToString(buf), `\`)[4:] // Volume{...}
		add(false, `\\?\`+g, `\\.\`+g, `\??\`+g, `\\?\GLOBALROOT\??\`+g, `\\?\Global\`+g)
	}
	dev := make([]uint16, 512)
	if n, err := windows.QueryDosDevice(windows.StringToUTF16Ptr(vol), &dev[0], uint32(len(dev))); err == nil && n > 0 {
		d := windows.UTF16ToString(dev) // \Device\HarddiskVolumeN
		name := d[strings.LastIndex(d, `\`)+1:]
		add(false, `\\?\GLOBALROOT`+d, `\??\GLOBALROOT`+d, `\\?\Global\GLOBALROOT`+d,
			`\\?\`+name, `\\.\`+name, `\??\`+name)
	}
	sh := `localhost\` + vol[:1] + `$`
	// A share's doors. The redirector's own name for a mapped drive holds
	// an element with a colon that is not a drive's name (;Z:0000...), the
	// kind the walk of the path as written is kept for; the redirector
	// takes it without a drive being mapped. The re-review's one full run
	// asked ten more (\\.\UNC, \??\UNC, GLOBALROOT\??\UNC, Global\UNC,
	// Device\LanmanRedirector, 127.0.0.1, ...) and they answered the same.
	add(true, `\\`+sh, `\\?\UNC\`+sh,
		`\\?\GLOBALROOT\Device\Mup\;LanmanRedirector\;Z:0000000000000000\`+sh,
		`\\?\UNC\;LanmanRedirector\;Z:0000000000000000\`+sh)
	rest := probe[len(vol):]
	var out []volumeAlias
	var dead []string
	for _, d := range all {
		if reachesFile(d.prefix+rest, probe) {
			out = append(out, d)
		} else {
			dead = append(dead, d.label)
		}
	}
	t.Logf("%d doors answer here; %d do not: %s", len(out), len(dead), strings.Join(dead, "  "))
	return out
}

// doorSpellings is p by one door, with what NTFS and Win32 let a name
// carry: another case, a dot after an inner name, the index's stream after
// an inner name, a dot, a space or the default stream after the last one.
// from is the first part (counted from the volume) that takes a suffix.
func doorSpellings(p string, d volumeAlias, from int) []spelling {
	vol := filepath.VolumeName(p)
	rest := p[len(vol):]
	parts := strings.Split(strings.TrimPrefix(rest, `\`), `\`)
	n := &d
	out := []spelling{
		{d.label, d.prefix + rest, n},
		{d.label + ", upper case", d.prefix + strings.ToUpper(rest), n},
		{d.label + ", a trailing dot", d.prefix + rest + ".", n},
		{d.label + ", a trailing space", d.prefix + rest + " ", n},
		{d.label + ", the default stream", d.prefix + rest + "::$DATA", n},
		{d.label + ", a trailing separator", d.prefix + rest + `\`, n},
	}
	for i := from; i < len(parts)-1; i++ {
		for _, suffix := range []string{".", "::$INDEX_ALLOCATION", ":$I30:$INDEX_ALLOCATION"} {
			q := append([]string(nil), parts...)
			q[i] += suffix
			out = append(out, spelling{fmt.Sprintf("%s, part %d with %q", d.label, i+1, suffix), d.prefix + `\` + strings.Join(q, `\`), n})
		}
	}
	return out
}

// doorFolder reports a door's spelling of a folder that a name can be put
// after: one that reaches the folder, and is not a name Win32 trims (a
// trailing separator, dot or space) or the folder's default stream.
func doorFolder(s spelling, real string) bool {
	return reachesFile(s.path, real) && !strings.HasSuffix(s.path, `\`) && !strings.HasSuffix(s.path, ".") &&
		!strings.HasSuffix(s.path, " ") && !strings.HasSuffix(s.path, "$DATA")
}

// TestSweptPlaceEveryDoorAndSuffix: a swept place of each kind, by every
// door of the volume combined with every suffix a name can carry, which the
// spelling tests ask of the drive letter alone; then new files, the swept
// files that are not there, junctions onto and into a swept folder, and the
// legitimate places, by the same spellings. The re-review of swept_place
// (2026-12-12) ran it once over every swept place and 54 doors (30538
// spellings, 22958 reaching a swept place): nothing was open but a share in
// section 7's two cases, and nothing legitimate was refused. What stays here
// is one place of each kind by one door of each kind, which runs in seconds.
func TestSweptPlaceEveryDoorAndSuffix(t *testing.T) {
	w := newSweptWorld(t)
	doors := volumeDoors(t, w.dir, filepath.Join(w.profile, "x.txt"))
	from := len(strings.Split(strings.TrimPrefix(w.dir[len(filepath.VolumeName(w.dir)):], `\`), `\`)) - 1
	j, k, jd := filepath.Join(w.dir, "j"), filepath.Join(w.dir, "k"), filepath.Join(w.dir, "jd")
	openJunction(t, j, w.profile)
	openJunction(t, k, filepath.Join(w.profile, "sub"))
	openJunction(t, jd, w.data)

	asked, reach, open := 0, 0, 0
	// What is there.
	for _, c := range []struct {
		spelled, real string
		section7      bool
	}{
		{filepath.Join(w.profile, "sub", "y.txt"), filepath.Join(w.profile, "sub", "y.txt"), false},
		{filepath.Join(j, "x.txt"), filepath.Join(w.profile, "x.txt"), false},
		{filepath.Join(k, "y.txt"), filepath.Join(w.profile, "sub", "y.txt"), true},
	} {
		for _, d := range doors {
			for _, s := range doorSpellings(c.spelled, d, from) {
				asked++
				if !reachesFile(s.path, c.real) {
					continue
				}
				reach++
				if !w.c.sweptPlace(s.path) {
					open++
					openSpelling(t, s, c.section7, "what is there, %s, %s: %q", c.spelled[len(w.dir):], s.how, s.path)
				}
			}
		}
	}
	// What is not there yet, beneath every spelling of a swept folder, and
	// as a stream of that folder.
	for _, c := range []struct {
		spelled, real string
		section7      bool
	}{
		{w.drag, w.drag, false},
		{k, filepath.Join(w.profile, "sub"), true},
	} {
		for _, d := range doors {
			for _, s := range doorSpellings(c.spelled, d, from) {
				if !doorFolder(s, c.real) {
					continue
				}
				for _, tail := range []string{`\new.eks`, `:s`} {
					asked++
					reach++
					q := s
					q.path += tail
					if !w.c.sweptPlace(q.path) {
						open++
						openSpelling(t, q, c.section7, "a new file in %s, %s: %q", c.spelled[len(w.dir):], q.how, q.path)
					}
				}
			}
		}
	}
	// The swept files that are not there, by every spelling of a junction
	// onto the data folder.
	for _, d := range doors {
		for _, s := range doorSpellings(jd, d, from) {
			if !doorFolder(s, w.data) {
				continue
			}
			for _, name := range []string{"settings.json.tmp", "enfold.log.1:s"} {
				asked++
				reach++
				q := s
				q.path += `\` + name
				if !w.c.sweptPlace(q.path) {
					open++
					openSpelling(t, q, true, "%s that is not there, %s: %q", name, q.how, q.path)
				}
			}
		}
	}
	// Nothing legitimate, by the same spellings, and a new file beside each.
	refusedLegit := 0
	for _, p := range []string{
		filepath.Join(w.data, "vault.eks"),
		filepath.Join(w.data, "WebView2x", "v.eks"),
	} {
		for _, d := range doors {
			for _, s := range doorSpellings(p, d, from) {
				asked++
				for _, q := range []string{s.path, s.path + `.new`} {
					if w.c.sweptPlace(q) {
						refusedLegit++
						t.Errorf("the legitimate %s, %s: %q is refused", p[len(w.dir):], s.how, q)
					}
				}
			}
		}
	}
	t.Logf("%d spellings asked, %d reach a swept place, %d of those not refused; %d legitimate refused", asked, reach, open, refusedLegit)
}

// TestSweptPlaceHardLinks: a hard link is another name of one file. A
// second name, outside, of a file INSIDE a swept folder stays when the
// folder is cleared, and is not refused. A second name of a swept FILE is
// the file the log is appended to (the log keeps one handle for the run),
// and the identity leg refuses it; the settings are replaced by a rename,
// so their second name would have stayed, and its refusal is the safe side.
func TestSweptPlaceHardLinks(t *testing.T) {
	w := newSweptWorld(t)
	link := func(name, target string) string {
		p := filepath.Join(w.dir, name)
		if err := os.Link(target, p); err != nil {
			t.Skipf("this volume will not make a hard link: %v", err)
		}
		return p
	}
	outside := link("kept-outside.txt", filepath.Join(w.profile, "x.txt"))
	if w.c.sweptPlace(outside) {
		t.Errorf("%q, a second name outside the profile of a file inside it, is refused", outside)
	}
	inside := filepath.Join(w.profile, "second-name.eks")
	if err := os.Link(filepath.Join(w.dir, "beside.eks"), inside); err != nil {
		t.Fatal(err)
	}
	if !w.c.sweptPlace(inside) {
		t.Errorf("%q, a name inside the profile, is not refused", inside)
	}
	if p := filepath.Join(w.dir, "beside.eks"); w.c.sweptPlace(p) {
		t.Errorf("%q is refused because a second name of it lies in the profile", p)
	}
	if p := link("log-twin.txt", w.log); !w.c.sweptPlace(p) {
		t.Errorf("%q, a second name of the log the run appends to, is not refused", p)
	}
	t.Logf("a second name of settings.json outside the data folder: refused %v (the safe side: a rename replaces the settings, so that name would stay)",
		w.c.sweptPlace(link("settings-twin.json", w.settings)))
}

// TestSweptPlaceDanglingJunction: a link whose target is not there yet
// cannot be opened, so neither its final name nor its identity answers;
// the predicate reads the link's own text instead. A junction is made with
// no privilege and onto a target that does not exist, so it stands here
// for the symbolic link to a file the next test needs a privilege for. A
// text by the volume's GUID name is read as such; a loop of two links is
// walked to sweptLinkDepth and comes back refusing nothing; an exclusive
// create at such a link makes nothing (the re-review of swept_place,
// 2026-12-12).
func TestSweptPlaceDanglingJunction(t *testing.T) {
	w := newSweptWorld(t)
	gone := filepath.Join(w.dir, "gone")
	for _, c := range []struct {
		link, target string
		swept        bool
	}{
		{filepath.Join(w.dir, "into-profile"), filepath.Join(w.profile, "not-yet"), true},
		{filepath.Join(w.dir, "into-drag"), filepath.Join(w.drag, "not-yet"), true},
		{filepath.Join(w.dir, "onto-nothing"), gone, false},
		{filepath.Join(w.dir, "beside"), filepath.Join(w.data, "WebView2x", "not-yet"), false},
	} {
		junction(t, c.link, c.target)
		if _, err := os.Stat(c.link); err == nil {
			t.Fatalf("the junction %s opens although %s is not there", c.link, c.target)
		}
		for _, p := range []string{c.link, filepath.Join(c.link, "v.eks"), filepath.Join(c.link, "new", "v.eks"), `\\?\` + filepath.Join(c.link, "v.eks")} {
			if got := w.c.sweptPlace(p); got != c.swept {
				t.Errorf("%q, through a junction onto %s that is not there: judged swept %v, want %v", p, c.target, got, c.swept)
			}
		}
	}
	// A chain: a junction onto a junction whose target is not there.
	first, second := filepath.Join(w.dir, "chain1"), filepath.Join(w.dir, "chain2")
	junction(t, second, filepath.Join(w.profile, "not-yet"))
	junction(t, first, second)
	if p := filepath.Join(first, "v.eks"); !w.c.sweptPlace(p) {
		t.Errorf("%q, through a chain of two junctions into the profile, is not refused", p)
	}

	// A junction whose text is the volume's GUID name and whose target is
	// not there: the text is read as Windows reads it.
	vol := filepath.VolumeName(w.dir)
	root, _ := windows.UTF16PtrFromString(vol + `\`)
	buf := make([]uint16, 128)
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &buf[0], uint32(len(buf))); err == nil {
		guid := strings.TrimSuffix(windows.UTF16ToString(buf), `\`)
		link := filepath.Join(w.dir, "by-guid")
		target := guid + filepath.Join(w.profile, "not-yet")[len(vol):]
		if err := exec.Command("cmd", "/c", "mklink", "/J", link, target).Run(); err != nil {
			t.Logf("mklink will not take a volume GUID target: %v", err)
		} else {
			to, rerr := os.Readlink(link)
			t.Logf("a junction onto a GUID-named target reads back as %q (%v)", to, rerr)
			for _, p := range []string{filepath.Join(link, "v.eks"), link} {
				if !w.c.sweptPlace(p) {
					t.Errorf("%q, a dangling junction into the profile by the volume's GUID name, is not refused", p)
				}
			}
		}
	}

	// A loop of two junctions opens nowhere: the walk reads each link's text
	// in turn and must stop (sweptLinkDepth), with nothing refused. A walk
	// that did not count its depth down would not come back.
	loopA, loopB := filepath.Join(w.dir, "loop-a"), filepath.Join(w.dir, "loop-b")
	junction(t, loopA, loopB)
	junction(t, loopB, loopA)
	answered := make(chan bool, 1)
	go func() { answered <- w.c.sweptPlace(filepath.Join(loopA, "v.eks")) }()
	select {
	case got := <-answered:
		if got {
			t.Errorf("a path through a loop of junctions beside the data folder is refused")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the walk did not come back from a loop of two junctions")
	}

	// What an exclusive create does at a link whose target is not there: Go
	// opens it with FILE_FLAG_OPEN_REPARSE_POINT (syscall.Open), so the link
	// is not followed and the target is not made. A junction stands in for
	// the symbolic link.
	dangling := filepath.Join(w.dir, "dangling")
	made := filepath.Join(w.profile, "made-through-a-link")
	junction(t, dangling, made)
	f, err := os.OpenFile(dangling, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		f.Close()
	}
	_, statErr := os.Stat(made)
	t.Logf("an exclusive create at a dangling junction: %v; the target exists afterwards: %v", err, statErr == nil)
	if statErr == nil {
		t.Errorf("an exclusive create at a dangling link made its target in the profile")
	}
	if _, e := os.Lstat(dangling); e != nil {
		t.Errorf("the dangling junction is gone after the exclusive create: %v", e)
	}
}

// TestSweptPlaceSymbolicLinks: a symbolic link needs a privilege or the
// developer mode, and the test leaves when the machine refuses one. A link
// to a folder and a link to a file that exists are the place by the final
// name. A link whose target is NOT THERE YET cannot be opened: it is
// refused by the link's text, although Go's exclusive create (as
// keystore.create and archive.Create open theirs) does not follow it.
func TestSweptPlaceSymbolicLinks(t *testing.T) {
	w := newSweptWorld(t)
	dl := filepath.Join(w.dir, "dl")
	if err := os.Symlink(w.profile, dl); err != nil {
		t.Skipf("this machine will not make a symbolic link, so a dangling one is judged here only through a junction: %v", err)
	}
	fl := filepath.Join(w.dir, "fl.eks")
	if err := os.Symlink(filepath.Join(w.profile, "x.txt"), fl); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dl, "v.eks"), filepath.Join(dl, "x.txt"), fl, dl} {
		if !w.c.sweptPlace(p) {
			t.Errorf("%q, through a symbolic link into the profile, is not refused", p)
		}
	}
	for _, target := range []string{filepath.Join(w.profile, "not-yet.eks"), filepath.Join(w.drag, "not-yet.efd"), w.settingsTmp} {
		dangling := filepath.Join(w.dir, "dangling-"+filepath.Base(target))
		if err := os.Symlink(target, dangling); err != nil {
			t.Fatal(err)
		}
		refused := w.c.sweptPlace(dangling)
		f, err := os.OpenFile(dangling, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			f.Close()
		}
		_, statErr := os.Stat(target)
		landed := statErr == nil
		switch {
		case !refused && landed:
			t.Errorf("a symbolic link whose target %q is not there yet is not refused, and an exclusive create of its name made the target", target)
		case !refused:
			t.Errorf("a symbolic link whose target %q is not there yet is not refused (an exclusive create answered %v)", target, err)
		default:
			t.Logf("a dangling link onto %q is refused; a create through it made the target: %v", target, landed)
		}
		os.Remove(target)
	}
}

// TestSweptPlaceSymbolicLinkTexts: the forms a symbolic link's text takes
// that the walk must read as Windows does: relative to the volume's root
// (\dir\file, which takes the link's own volume), and relative to the
// link's folder when that folder is reached through a junction (joined to
// the folder the file system reached, not to the junction's name). It needs
// a privilege or the developer mode and leaves when the machine refuses a
// link (the re-review of swept_place, 2026-12-12).
func TestSweptPlaceSymbolicLinkTexts(t *testing.T) {
	w := newSweptWorld(t)
	vol := filepath.VolumeName(w.dir)
	probe := filepath.Join(w.dir, "probe-link")
	if err := os.Symlink(w.safe, probe); err != nil {
		t.Skipf("this machine will not make a symbolic link: %v", err)
	}
	target := filepath.Join(w.profile, "not-yet.efd")
	// Root-relative: \...\WebView2\not-yet.efd, which Readlink answers as
	// written and filepath.IsAbs calls relative.
	rooted := filepath.Join(w.dir, "rooted.efd")
	if err := os.Symlink(target[len(vol):], rooted); err != nil {
		t.Fatal(err)
	}
	// Relative to its own folder, which is reached through a junction: the
	// text ..\data\WebView2\not-yet.efd means one thing from the folder
	// itself and another from the junction's name.
	deep := filepath.Join(w.dir, "a", "b")
	mkdirs(t, deep, filepath.Join(w.dir, "elsewhere", "x", "y", "z"))
	rel, err := filepath.Rel(deep, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, filepath.Join(deep, "rel.efd")); err != nil {
		t.Fatal(err)
	}
	through := filepath.Join(w.dir, "elsewhere", "x", "y", "z", "jb")
	junction(t, through, deep)
	for _, p := range []string{rooted, filepath.Join(deep, "rel.efd"), filepath.Join(through, "rel.efd")} {
		to, _ := os.Readlink(p)
		refused := w.c.sweptPlace(p)
		excl, e1 := os.OpenFile(p, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if e1 == nil {
			excl.Close()
		}
		_, s1 := os.Stat(target)
		os.Remove(target)
		plain, e2 := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
		if e2 == nil {
			plain.Close()
		}
		_, s2 := os.Stat(target)
		os.Remove(target)
		t.Logf("%q, text %q: refused %v; an exclusive create: %v, target made %v; a plain create: %v, target made %v",
			p[len(w.dir):], to, refused, e1, s1 == nil, e2, s2 == nil)
		// Every guarded call creates exclusively (keystore create,
		// archive.Create), and Go's exclusive create does not follow a
		// link (syscall.Open: FILE_FLAG_OPEN_REPARSE_POINT), so a link the
		// walk misread would carry nothing into the profile; the walk reads
		// the text right all the same, and a misreading fails here too.
		switch {
		case !refused && s1 == nil:
			t.Errorf("%q (text %q) is not refused, and an exclusive create of its name made the target in the profile", p, to)
		case !refused:
			t.Errorf("%q (text %q), a link into the profile, is not refused by its text", p, to)
		}
	}
}

// TestSweptPlaceOddNames: what the spelling tests have no row for: a path
// longer than MAX_PATH with the junction beyond it, a junction whose name is
// one letter (which the drive-name rule of streamOwner must not mistake), a
// stream that already exists, and a junction made by \\?\ with a trailing
// dot in its name (the re-review of swept_place, 2026-12-12).
func TestSweptPlaceOddNames(t *testing.T) {
	w := newSweptWorld(t)
	sub := filepath.Join(w.profile, "sub")

	// Beyond MAX_PATH: canonicalPath opens the part as written with no
	// prefix of its own.
	long := w.safe
	for len(long) < 300 {
		long = filepath.Join(long, strings.Repeat("d", 40))
	}
	mkdirs(t, long)
	lk := filepath.Join(long, "k")
	junction(t, lk, sub)
	if !reachesFile(filepath.Join(lk, "y.txt"), filepath.Join(sub, "y.txt")) {
		t.Fatalf("the junction beyond MAX_PATH does not open")
	}
	for _, p := range []string{filepath.Join(lk, "new.eks"), `\\?\` + filepath.Join(lk, "new.eks"), filepath.Join(lk, "y.txt"), filepath.Join(lk, "a", "b", "new.eks")} {
		if !w.c.sweptPlace(p) {
			t.Errorf("a junction beyond MAX_PATH (%d characters) into a folder of the profile: %q is not refused", len(p), p)
		}
	}
	if p := filepath.Join(long, "new.eks"); w.c.sweptPlace(p) {
		t.Errorf("a legitimate place beyond MAX_PATH: %q is refused", p)
	}

	// A one-letter junction, with a colon after its name.
	one := filepath.Join(w.dir, "o")
	mkdirs(t, one)
	q := filepath.Join(one, "q")
	junction(t, q, sub)
	for _, p := range []string{q + `:\y.txt`, q + `:`, q + `::$INDEX_ALLOCATION\y.txt`, q + `:$I30:$INDEX_ALLOCATION\new.eks`, q + `:s`, one + `:\q\y.txt`, `\\?\` + q + `:\y.txt`} {
		_, err := os.Stat(p)
		reaches := reachesFile(p, filepath.Join(sub, "y.txt")) || reachesFile(p, sub)
		refused := w.c.sweptPlace(p)
		t.Logf("a one-letter junction: %q: stat %v, reaches %v, refused %v", p[len(w.dir):], err, reaches, refused)
		if reaches && !refused {
			t.Errorf("%q reaches the profile and is not refused", p)
		}
	}
	// And a new file through the forms Windows takes.
	for _, p := range []string{q + `::$INDEX_ALLOCATION\new.eks`, q + `:$I30:$INDEX_ALLOCATION\new.eks`} {
		if !w.c.sweptPlace(p) {
			t.Errorf("%q, a new file through a one-letter junction into the profile, is not refused", p)
		}
	}

	// A stream that already exists, on the profile folder, on a file in it,
	// on a folder inside it by a junction, and on a legitimate file.
	for _, s := range []struct {
		stream string
		swept  bool
	}{
		{w.profile + ":kept", true},
		{filepath.Join(w.profile, "x.txt") + ":kept", true},
		{filepath.Join(w.dir, "o", "q") + ":kept", true},
		{w.settings + ":kept", true},
		{filepath.Join(w.safe, "z.txt") + ":kept", false},
		{w.data + ":kept", false},
	} {
		if err := os.WriteFile(s.stream, []byte("a stream"), 0o600); err != nil {
			t.Logf("this volume will not make the stream %q: %v", s.stream[len(w.dir):], err)
			continue
		}
		for _, p := range []string{s.stream, `\\?\` + s.stream, s.stream + ":$DATA", strings.ToUpper(s.stream)} {
			if got := w.c.sweptPlace(p); got != s.swept {
				t.Errorf("a stream that exists, %q: judged swept %v, want %v", p, got, s.swept)
			}
		}
	}

	// A junction asked to be made with a trailing dot in its name, under
	// \\?\: mklink trims the dot itself, so the dotted name may name
	// nothing; whatever it reaches, the predicate refuses.
	dot := `\\?\` + filepath.Join(w.dir, "jdot.")
	if err := exec.Command("cmd", "/c", "mklink", "/J", dot, sub).Run(); err != nil {
		t.Logf("mklink will not make a junction whose name ends in a dot: %v", err)
	} else {
		for _, p := range []string{dot + `\y.txt`, dot + `\new.eks`} {
			abs, _ := filepath.Abs(p)
			reaches := reachesFile(p, filepath.Join(sub, "y.txt")) || reachesFile(filepath.Dir(p), sub)
			refused := w.c.sweptPlace(p)
			t.Logf("a junction named with a trailing dot: %q: Abs %q, reaches %v, refused %v",
				p[len(w.dir)+4:], abs[len(abs)-12:], reaches, refused)
			if reaches && !refused {
				t.Errorf("%q reaches the profile through a junction named with a trailing dot and is not refused", p)
			}
		}
	}
}

// TestSweptPlaceWhatAnswersNothing: a drive that does not exist, another
// fixed drive, a share that does not exist on a host that answers, and a
// host no resolver knows. None is a swept place; the predicate reads the
// disk before any lock, so what matters is that it returns, and its time
// is only logged. The last is bounded by the test: a host that does not
// answer would make the call wait as long, under no lock.
func TestSweptPlaceWhatAnswersNothing(t *testing.T) {
	w := newSweptWorld(t)
	timed := func(p string) (bool, time.Duration) {
		t0 := time.Now()
		got := w.c.sweptPlace(p)
		return got, time.Since(t0)
	}
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	for l := byte('Z'); l >= 'D'; l-- {
		if mask&(1<<(l-'A')) != 0 {
			continue
		}
		p := string(l) + `:\folder\v.eks`
		got, d := timed(p)
		if got {
			t.Errorf("%q, on a drive that does not exist, is refused", p)
		}
		t.Logf("a drive that does not exist (%s): judged in %v", p, d)
		break
	}
	// Another drive: a fixed one only, and only its root and a folder that
	// is not there are looked at.
	here := filepath.VolumeName(w.dir)
	for l := byte('C'); l <= 'Z'; l++ {
		vol := string(l) + ":"
		rootOf, _ := windows.UTF16PtrFromString(vol + `\`)
		if mask&(1<<(l-'A')) == 0 || strings.EqualFold(vol, here) || windows.GetDriveType(rootOf) != windows.DRIVE_FIXED {
			continue
		}
		p := vol + `\enfold-test-no-such-folder\v.eks`
		got, d := timed(p)
		if got {
			t.Errorf("%q, on another drive, is refused", p)
		}
		t.Logf("another fixed drive (%s): judged in %v", p, d)
		break
	}
	gone := `\\localhost\enfold-test-no-such-share\folder\v.eks`
	got, d := timed(gone)
	if got {
		t.Errorf("%q, on a share that does not exist, is refused", gone)
	}
	t.Logf("a share that does not exist: judged in %v", d)

	host := `\\enfold-test-no-such-host.invalid\share\folder\v.eks`
	done := make(chan bool, 1)
	go func() { done <- w.c.sweptPlace(host) }()
	select {
	case got := <-done:
		if got {
			t.Errorf("%q, on a host nobody knows, is refused", host)
		}
	case <-time.After(20 * time.Second):
		t.Logf("a host no resolver knows: the predicate had not answered after 20 s (the call would wait as long, under no lock)")
	}
}

// TestSweptPlaceTheCostOfATailThatIsNotThere: a part that is not there is
// not resolved again (its child said all it could), so a long tail costs
// one failed open a part. Timed for five depths and logged; what is
// asserted is that the answer is right.
func TestSweptPlaceTheCostOfATailThatIsNotThere(t *testing.T) {
	w := newSweptWorld(t)
	var lines []string
	for _, n := range []int{1, 25, 50, 100, 200} {
		tail := strings.Repeat(`\a`, n)
		for _, c := range []struct {
			root string
			want bool
		}{{w.safe, false}, {w.profile, true}} {
			p := c.root + tail + `\v.eks`
			t0 := time.Now()
			got := w.c.sweptPlace(p)
			d := time.Since(t0)
			if got != c.want {
				t.Errorf("a tail of %d missing parts under %s: refused %v, want %v", n, c.root[len(w.dir):], got, c.want)
			}
			lines = append(lines, fmt.Sprintf("%3d missing parts under %-16s %4d characters: %v", n, c.root[len(w.dir):], len(p), d))
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		t.Log(l)
	}
}

// guardedCalls is every guarded call, each asked to keep its file in the
// folder dir spells: the path is dir, sep and a name, so that sep ":" makes
// the file a stream of the folder. copy.eks and a.efd are files the test
// put there; id is an archive the vault knows.
func guardedCalls(c *Core, dir, sep, id string) []answer {
	in := func(name string) string { return dir + sep + name }
	someone := hexID([16]byte{1})
	_, created := c.CreateArchive(in("made.efd"), "Lost", compressionNormal)
	return []answer{
		{"CreateVault", c.CreateVault(in("v.eks"), "Mine", EnrollOptions{Kind: EnrollPassword, Label: "Password"}, true)},
		{"OpenVaultFile", c.OpenVaultFile(in("copy.eks"), "")},
		{"ExportBackup", c.ExportBackup(in("b.eks"), false)},
		{"SetEntangled", c.SetEntangled(true, false, in("b.eks"), false)},
		{"ChangeEntangledPassword", c.ChangeEntangledPassword(false, in("b.eks"), false)},
		{"RemoveSlot", c.RemoveSlot(someone, false, in("b.eks"), false)},
		{"RotateNow", c.RotateNow(in("b.eks"), false)},
		{"ReplaceRecoveryKeys", c.ReplaceRecoveryKeys(in("b.eks"), false)},
		{"CreateArchive", created},
		{"Locate", c.Locate(id, in("a.efd"))},
	}
}

// listing is the names in a folder, sorted: what a refusal must leave as
// it was.
func listing(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// TestGuardedCallsRefuseEverySpelling: whatever the predicate refuses,
// each of the ten calls refuses with swept_place, Unlocked and Locked, by
// every spelling of the profile and of the drag root, through a junction,
// and as a stream of the folder; no ceremony begins, nothing is made, the
// record and the selection stay. A drive letter's spelling the predicate
// does not refuse fails here too; another name's is the spelling tests'.
func TestGuardedCallsRefuseEverySpelling(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	data := resolveLinks(h.c.deps.DataDir)
	profile := filepath.Join(data, profileDirName)
	root := resolveLinks(filepath.Dir(data))
	drag := filepath.Join(root, "staging")
	mkdirs(t, filepath.Join(profile, "sub"), drag)
	id, arch := h.newArchive("Kept")
	for _, dir := range []string{profile, filepath.Join(profile, "sub"), drag} {
		copyTo(t, arch, filepath.Join(dir, "a.efd"))
		if err := os.WriteFile(filepath.Join(dir, "copy.eks"), h.vaultBytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	j, k, jr := filepath.Join(root, "j"), filepath.Join(root, "k"), filepath.Join(root, "jr")
	openJunction(t, j, profile)
	openJunction(t, k, filepath.Join(profile, "sub"))
	openJunction(t, jr, drag)
	names := volumeAliases(t, root)
	was := map[string]string{profile: listing(t, profile), drag: listing(t, drag), filepath.Join(profile, "sub"): listing(t, filepath.Join(profile, "sub"))}
	selected := h.status().Path

	asked, passed := 0, 0
	for _, unlocked := range []bool{true, false} {
		if !unlocked {
			h.lockAndSettle()
		}
		for _, target := range []struct{ spelled, real string }{
			{profile, profile}, {drag, drag}, {j, profile}, {k, filepath.Join(profile, "sub")}, {jr, drag},
		} {
			for _, s := range spellingsOf(t, target.spelled, names) {
				if _, ok := folderSpelling(s, target.real); !ok {
					continue
				}
				if !unlocked && (s.name != nil || strings.Contains(s.how, "part ")) {
					continue // Locked: the drive letter's spellings are enough
				}
				seps := []string{`\`, ":"}
				if strings.HasPrefix(s.path, "/") {
					seps = []string{"/"}
				}
				for _, sep := range seps {
					if !h.c.sweptPlace(s.path + sep + "v.eks") {
						if s.name == nil {
							t.Errorf("%s (unlocked %v): %q%s<name> is not refused by the predicate", s.how, unlocked, s.path, sep)
						}
						passed++
						continue
					}
					asked++
					for _, a := range guardedCalls(h.c, s.path, sep, id) {
						switch {
						case isCode(a.e, CodeSweptPlace):
						case isCode(a.e, CodeParams) && (a.call == "CreateArchive" || a.call == "Locate") && !filepath.IsAbs(s.path):
							// These two take an absolute path only.
						default:
							t.Errorf("%s, %s (unlocked %v), with %q%s<name>: %v, want %s", a.call, s.how, unlocked, s.path, sep, a.e, CodeSweptPlace)
						}
					}
				}
			}
		}
		noCeremony(t, h.c, "a refused call")
	}
	for dir, held := range was {
		if now := listing(t, dir); now != held {
			t.Errorf("%s held %q and now holds %q", dir, held, now)
		}
	}
	if now := h.status().Path; now != selected {
		t.Errorf("the selection moved from %s to %s", selected, now)
	}
	h.unlockWithPassword() // the record is read from the open registry
	if got := h.recordPath(id); !samePlace(got, arch) {
		t.Errorf("last_path is %s, want %s", got, arch)
	}
	t.Logf("%d spellings refused by all ten calls; %d the predicate does not refuse were passed over", asked, passed)
}

// TestOpenPathRefusesEverySpellingOfTheDragRoot: a double-click on a copy
// in the drag staging root, by every spelling the predicate refuses,
// answers swept_place and moves nothing; the original then opens by its
// row.
func TestOpenPathRefusesEverySpellingOfTheDragRoot(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	root := resolveLinks(filepath.Dir(h.c.deps.DataDir))
	id, arch := h.newArchive("Kept")
	copied := filepath.Join(root, "staging", "x", "items", "a.efd")
	copyTo(t, arch, copied)
	asked := 0
	for _, s := range spellingsOf(t, copied, volumeAliases(t, root)) {
		if !reachesFile(s.path, copied) || !filepath.IsAbs(s.path) || !h.c.sweptPlace(s.path) {
			continue
		}
		asked++
		if _, e := h.c.OpenPath(s.path); !isCode(e, CodeSweptPlace) {
			t.Errorf("OpenPath, %s, of %q: %v, want %s", s.how, s.path, e, CodeSweptPlace)
			h.c.CloseAllArchives()
		}
	}
	if got := h.recordPath(id); !samePlace(got, arch) {
		t.Fatalf("last_path is %s, want %s", got, arch)
	}
	if _, e := h.c.OpenArchive(id); e != nil {
		t.Fatalf("the original did not open after %d refusals: %v", asked, e)
	}
	t.Logf("%d spellings of the copy refused", asked)
}

// TestGuardedCallsRefuseDevicePaths: the doors the predicate once did not
// know (the NT prefix \??\, which filepath.Abs reads as a rooted path on
// the current drive, and a drive's name further along a device path, whose
// colon was cut as a stream's) let every call keep its file in the
// profile, a folder Enfold empties: each call now answers swept_place, and
// nothing lies in the profile after it.
func TestGuardedCallsRefuseDevicePaths(t *testing.T) {
	for _, kind := range []struct {
		name   string
		prefix func(vol string) string
	}{
		{"the NT prefix", func(vol string) string { return `\??\` + vol }},
		{"a drive under Global", func(vol string) string { return `\\?\Global\` + vol }},
		{"a drive under GLOBALROOT", func(vol string) string { return `\\.\GLOBALROOT\??\` + vol }},
	} {
		t.Run(kind.name, func(t *testing.T) {
			h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
				d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
			})
			h.unlockWithPassword()
			data := resolveLinks(h.c.deps.DataDir)
			profile := filepath.Join(data, profileDirName)
			root := resolveLinks(filepath.Dir(data))
			vol := filepath.VolumeName(root)
			if len(vol) != 2 || vol[1] != ':' {
				t.Skipf("the data folder %q is not on a drive letter", root)
			}
			spell := func(p string) string { return kind.prefix(vol) + p[len(vol):] }
			mkdirs(t, profile)
			id, arch := h.newArchive("Kept")
			copyTo(t, arch, filepath.Join(profile, "a.efd"))
			if err := os.WriteFile(filepath.Join(profile, "copy.eks"), h.vaultBytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if !reachesFile(spell(profile), profile) {
				t.Skipf("Windows does not reach the profile by %s here", kind.name)
			}
			was := listing(t, profile)
			want := func(call string, e *Error) {
				t.Helper()
				if !isCode(e, CodeSweptPlace) {
					t.Errorf("%s by %s: %v, want %s", call, kind.name, e, CodeSweptPlace)
				}
			}

			_, e := h.c.CreateArchive(spell(filepath.Join(profile, "made.efd")), "Made", compressionNormal)
			want("CreateArchive", e)

			dragged := filepath.Join(root, "staging", "x", "items", "a.efd")
			copyTo(t, arch, dragged)
			_, e = h.c.OpenPath(spell(dragged))
			want("OpenPath", e)
			h.c.CloseAllArchives()

			want("Locate", h.c.Locate(id, spell(filepath.Join(profile, "a.efd"))))
			want("ExportBackup", h.exportBackup(spell(filepath.Join(profile, "b.eks"))))
			if got := h.recordPath(id); !samePlace(got, arch) {
				t.Errorf("last_path is %s, want %s", got, arch)
			}

			h.lockAndSettle()
			selected := h.status().Path
			want("OpenVaultFile", h.c.OpenVaultFile(spell(filepath.Join(profile, "copy.eks")), ""))
			if now := h.status().Path; now != selected {
				t.Errorf("the selection moved from %s to %s", selected, now)
			}
			noCeremony(t, h.c, "a refused call")

			// A first vault, on a core that keeps none.
			fresh := filepath.Join(root, "fresh")
			freshProfile := filepath.Join(fresh, profileDirName)
			mkdirs(t, freshProfile)
			c, _ := freshCore(t, fresh)
			want("CreateVault", c.CreateVault(spell(filepath.Join(freshProfile, "v.eks")), "Mine", EnrollOptions{Kind: EnrollPassword, Label: "Password"}, false))
			noCeremony(t, c, "a refused create")

			if now := listing(t, profile); now != was {
				t.Errorf("the profile held %q and now holds %q", was, now)
			}
			if now := listing(t, freshProfile); now != "" {
				t.Errorf("the fresh profile holds %q", now)
			}
		})
	}
}

// TestGuardedCallsOnADriveThatIsNotThere: a place on a drive that does not
// exist is not a swept place: each call answers what it answered before
// (a create begins its ceremony and fails at the file), and at once.
func TestGuardedCallsOnADriveThatIsNotThere(t *testing.T) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	letter := byte(0)
	for l := byte('Z'); l >= 'D'; l-- {
		if mask&(1<<(l-'A')) == 0 {
			letter = l
			break
		}
	}
	if letter == 0 {
		t.Skip("every drive letter is taken")
	}
	nowhere := string(letter) + `:\folder`
	h := newHarness(t, nil, nil)
	h.unlockWithPassword()
	id, _ := h.newArchive("Kept")
	t0 := time.Now()
	if _, e := h.c.CreateArchive(nowhere+`\a.efd`, "Lost", compressionNormal); e == nil || isCode(e, CodeSweptPlace) {
		t.Errorf("CreateArchive on a drive that does not exist: %v", e)
	}
	if e := h.c.Locate(id, nowhere+`\a.efd`); !isCode(e, CodeArchiveMissing) {
		t.Errorf("Locate onto a drive that does not exist: %v, want %s", e, CodeArchiveMissing)
	}
	if e := h.c.OpenVaultFile(nowhere+`\v.eks`, ""); isCode(e, CodeSweptPlace) || e == nil {
		t.Errorf("OpenVaultFile on a drive that does not exist: %v", e)
	}
	t.Logf("three calls onto a drive that does not exist answered in %v", time.Since(t0))
	if e := h.c.ExportBackup(nowhere+`\b.eks`, false); e != nil {
		t.Errorf("ExportBackup onto a drive that does not exist: %v, want its ceremony", e)
	} else if e := h.c.CancelUnlock(); e != nil {
		t.Fatal(e)
	}
}

// TestSweptPlaceAJunctionNamedWithADot: under the prefix that turns Windows'
// own parsing off, a name may end in a dot, and only that prefix reaches it.
// filepath.Abs is GetFullPathName, which takes the dot off even there, so a
// path through a junction named so was judged by a name that is not there
// while the write went through the junction into the profile; the path as
// written is walked as well (the re-review of swept_place, 2026-12-12). The
// junction is made under a plain name and renamed under the prefix (mklink
// trims the dot itself).
func TestSweptPlaceAJunctionNamedWithADot(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	data := resolveLinks(h.c.deps.DataDir)
	profile := filepath.Join(data, profileDirName)
	sub := filepath.Join(profile, "sub")
	root := resolveLinks(filepath.Dir(data))
	safe := filepath.Join(root, "safe")
	mkdirs(t, sub, safe)
	for _, f := range []string{filepath.Join(profile, "x.txt"), filepath.Join(sub, "y.txt"), filepath.Join(safe, "z.txt")} {
		if err := os.WriteFile(f, []byte("a file"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dotted := func(name, target string) string {
		plain := filepath.Join(root, name)
		junction(t, plain, target)
		d := `\\?\` + plain + "."
		if err := os.Rename(plain, d); err != nil {
			t.Skipf("this volume will not name a junction with a trailing dot: %v", err)
		}
		return d
	}
	onto, into, out := dotted("onto", profile), dotted("into", sub), dotted("out", safe)
	// jd is a dotted junction onto the data folder: a stream of the profile
	// folder written through it is refused only by the walk of the stream's
	// owner on the path as written (the confirmation's missing row).
	jd := dotted("jd", data)
	if !reachesFile(onto+`\x.txt`, filepath.Join(profile, "x.txt")) || !reachesFile(into+`\y.txt`, filepath.Join(sub, "y.txt")) {
		t.Skip("Windows does not reach the profile through a junction named with a trailing dot here")
	}
	for _, p := range []string{
		onto + `\x.txt`, onto + `\new.eks`, onto + `\new\deeper.eks`, onto,
		into + `\y.txt`, into + `\new.eks`,
		`\??\` + onto[4:] + `\new.eks`, `\??\` + into[4:] + `\new.eks`,
		jd + `\` + profileDirName + `:s`,
	} {
		if !h.c.sweptPlace(p) {
			t.Errorf("%q reaches the profile through a junction named with a trailing dot and is not judged a swept place", p)
		}
	}
	if p := out + `\new.eks`; h.c.sweptPlace(p) {
		t.Errorf("%q, through a junction named with a trailing dot onto a legitimate folder, is refused", p)
	}
	was := listing(t, profile) + " | " + listing(t, sub)
	if _, e := h.c.CreateArchive(into+`\made.efd`, "Made", compressionNormal); !isCode(e, CodeSweptPlace) {
		t.Errorf("CreateArchive through a junction named with a trailing dot: %v, want %s", e, CodeSweptPlace)
	}
	if e := h.exportBackup(onto + `\b.eks`); !isCode(e, CodeSweptPlace) {
		t.Errorf("ExportBackup through a junction named with a trailing dot: %v, want %s", e, CodeSweptPlace)
	}
	if now := listing(t, profile) + " | " + listing(t, sub); now != was {
		t.Errorf("the profile held %q and now holds %q", was, now)
	}
}

// TestGuardedCallsRefuseEveryDoor: the ten calls, by the doors and suffixes
// TestGuardedCallsRefuseEverySpelling does not ask: each answers
// swept_place, and the profile, the selection and last_path are as they
// were (the re-review of swept_place, 2026-12-12).
func TestGuardedCallsRefuseEveryDoor(t *testing.T) {
	h := newHarnessTuned(t, nil, nil, "", func(d *Deps) {
		d.DragRoot = filepath.Join(filepath.Dir(d.DataDir), "staging")
	})
	h.unlockWithPassword()
	data := resolveLinks(h.c.deps.DataDir)
	profile := filepath.Join(data, profileDirName)
	root := resolveLinks(filepath.Dir(data))
	mkdirs(t, filepath.Join(profile, "sub"))
	id, arch := h.newArchive("Kept")
	for _, dir := range []string{profile, filepath.Join(profile, "sub")} {
		copyTo(t, arch, filepath.Join(dir, "a.efd"))
		if err := os.WriteFile(filepath.Join(dir, "copy.eks"), h.vaultBytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	k := filepath.Join(root, "k")
	openJunction(t, k, filepath.Join(profile, "sub"))
	doors := volumeDoors(t, root, filepath.Join(profile, "copy.eks"))
	from := len(strings.Split(strings.TrimPrefix(root[len(filepath.VolumeName(root)):], `\`), `\`)) - 1
	was := listing(t, profile) + " | " + listing(t, filepath.Join(profile, "sub"))
	selected := h.status().Path
	asked := 0
	for _, target := range []struct {
		spelled, real string
		section7      bool
	}{{profile, profile, false}, {k, filepath.Join(profile, "sub"), true}} {
		for _, d := range doors {
			for _, s := range doorSpellings(target.spelled, d, from) {
				if !doorFolder(s, target.real) {
					continue
				}
				if target.section7 && s.share() {
					continue
				}
				// One in three: every door and every suffix is met, and the
				// run stays short.
				asked++
				if asked%3 != 0 {
					continue
				}
				for _, a := range guardedCalls(h.c, s.path, `\`, id) {
					if !isCode(a.e, CodeSweptPlace) {
						t.Errorf("%s, %s, with %q: %v, want %s", a.call, s.how, s.path, a.e, CodeSweptPlace)
					}
				}
			}
		}
	}
	noCeremony(t, h.c, "a refused call")
	if now := listing(t, profile) + " | " + listing(t, filepath.Join(profile, "sub")); now != was {
		t.Errorf("the profile held %q and now holds %q", was, now)
	}
	if now := h.status().Path; now != selected {
		t.Errorf("the selection moved from %s to %s", selected, now)
	}
	if got := h.recordPath(id); !samePlace(got, arch) {
		t.Errorf("last_path is %s, want %s", got, arch)
	}
	t.Logf("%d folder spellings, one in three asked of all ten calls", asked)
}
