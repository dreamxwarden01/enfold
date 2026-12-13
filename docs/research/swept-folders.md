# Nothing kept goes where Enfold clears: the specification

**Asked for by the owner on 2026-12-12:** "do that task too", after the outside audit of the
installer noticed that Enfold empties its WebView2 profile folder at every start and at exit,
and the uninstaller removes it whole, while nothing refuses a vault created or selected inside
it (`docs/DECISIONS.md:8056-8059`). A vault kept there is deleted by Enfold itself: the silent
loss of the one file that holds every archive's key. This file is the specification that
change is built from: a map of what Enfold clears and of every path of the user's that reaches
something it keeps, one design, and a judge. The notes it cites by name (`map.md`,
`design.md`, `judge.md`) were the study's scratch files and are not in the repository.

The owner asked that the task go straight on ("just open a workflow"), so the three questions
of section 9 went ahead on their defaults, each reported to the owner and theirs to amend: the
sentence as written; the rule in its full scope, wider than the profile alone; archives kept
elsewhere in the data folder left as they are, recorded as found in passing.

Written by reading: no Go command, no test and no build was run. Every file:line is at HEAD
f7b1992 and was read for this note; Go's own sources are cited as `GOROOT/src/...` at Go
1.26.0. Where a Win32 behaviour decides something it was probed on this machine (Windows 11,
NTFS) with Python and ctypes in a scratch folder, and the text says "probed". Whatever neither
reading nor a probe settled is marked UNVERIFIED, with the test that would settle it.

## 1. The verdict (120 words)

Build the design, corrected. The rule: no vault, backup or archive is created at,
selected at or moved to a place Enfold clears by itself: the WebView2 profile (this run's and
the installed application's), the drag staging root, and four files Enfold rewrites in its
data folder. One predicate, `sweptPlace`, decides it outside `Core.mu`: each existing part of
the path is compared with each swept place by resolved spelling and by file identity. As
designed, a UNC spelling of the same disk, a volume-GUID spelling and an alternate data stream
walked around it; all three are closed. One new code, `swept_place`, answers at ten entry
points. No barrier in the shell. About 185 product lines, 17 tests, no page code.

## 2. What Enfold empties, and what reaches it today

### What Enfold clears without asking (W)

- **W1, the WebView2 profile, `<data>\WebView2`.** Named in the shell only
  (`main_windows.go:186-187`), given to Wails (`:225`). Removed whole and made again before
  `core.Start` (`sweepProfile`, `:277-278`, `:369-372`); removed whole again at exit, after
  `core.Close` has shut the vault's handle (`:2035-2040`). The uninstaller removes
  `{localappdata}\Enfold\WebView2`, a fixed path that ignores `ENFOLD_DATA_DIR`
  (`build/windows/inno/enfold.iss:95-96`). `<data>` is `ENFOLD_DATA_DIR` taken as it is, else
  `%LOCALAPPDATA%\Enfold` (`main_windows.go:321-334`).
- **W2, the drag staging root, `%TEMP%\Enfold\drag`** (`main_windows.go:363-365`,
  `Deps.DragRoot`, `internal/app/core.go:79-83`; the core's fallback is `<data>\drag`,
  `internal/app/dragout.go:38-43`). Swept at start, every ten minutes and at exit
  (`dragout.go:451-483`; `internal/dragout/stage.go:291-292`). A sweep takes a folder that
  carries Enfold's manifest and is an hour old, whole (`stage.go:1209-1229`, `:1313-1360`);
  the exit also removes every staging folder nothing was handed out of
  (`main_windows.go:2041-2047`). A stray file directly under the root stays (`stage.go:1335`).
- **W3, the staging names** `vault.incoming-*` and `vault.inspect-*`: removed from the data
  folder at start (`internal/app/vaultfile.go:54-61`) and by their own acts. Already refused
  as a vault's or a backup's name by `reservedName` (`vaultfile.go:42-45`).
- **W4, the log.** When `<data>\enfold.log` is over 2 MiB at a start, `enfold.log.1` is
  removed and `enfold.log` renamed onto it (`main_windows.go:2129-2132`); `enfold.log` is then
  appended to for the whole run (`:2133`).
- **W5, the settings.** Every settings write truncates `<data>\settings.json.tmp` and renames
  it over `<data>\settings.json` (`internal/app/settings.go:151-167`). An install writes the
  settings right after it places a vault (`vaultfile.go:362`): a vault created at
  `<data>\settings.json` is overwritten in the same call.
- **Not cleared:** retired and damaged copies in the data folder (listed, never pruned,
  `vaultfile.go:238-258`); the program folder, where only `enfold.exe`, `icon.ico` and Inno's
  own files are replaced or removed and a file of the user's stays (`docs/APP.md:6461-6463`);
  temporaries beside an archive or an extraction target, which carry random names.

How the removal behaves, by reading Go 1.26 (`GOROOT/src/os/removeall_at.go:15-64`): children
are opened with `OBJ_DONT_REPARSE` (`os/root_windows.go:141-142`) and deleted through a handle
opened with `FILE_OPEN_REPARSE_POINT` (`internal/syscall/windows/at_windows.go:236-257`), so a
junction inside the profile is never descended; the delete ignores the read-only attribute
(`at_windows.go:276-290`, the fallback `:310-333`); it asks for `DELETE` access, which a
handle opened without `FILE_SHARE_DELETE` refuses, and Go's own opens share read and write
only (`GOROOT/src/syscall/syscall_windows.go:395`). An entry that cannot be removed does not
stop the others (`removeall_at.go:118-129`). So the keystore's open handle protects the vault
while Enfold runs, and nothing protects it once `core.Close` has returned. **A vault made in
the profile is removed when that same run of Enfold exits**, or at the next start if the run
was killed. This paragraph is by reading and UNVERIFIED by a run (section 7).

### What reaches a swept place today (E)

| | entry | today's place check | reaches |
|---|---|---|---|
| E1 | `CreateVault` `keys.go:2820` | `reservedName` only (`:2824`) | W1, W2, W4, W5 |
| E2 | `OpenVaultFile` `session.go:601` | `reservedName` only (`:602`) | W1, W2, W4, W5 |
| E3 | `ExportBackup` `keys.go:2473` | parent is not the data folder (`:2372`) | W1, W2 |
| E4 | five acts with a `backupPath` | the same, under the hold (`:2385`) | W1, W2 |
| E5 | `CreateArchive` `ops.go:2789` | `IsAbs` only (`:2790`) | W1, W2, W4, W5 |
| E6 | `Locate` `ops.go:2939`, `:2952` | `IsAbs`, the file exists (`:2954-2959`) | W1, W2, W4, W5 |
| E7 | `OpenPath` `archives.go:432` | data folder refused (`:439`) | W2, by its `Locate` |

E4 is `SetEntangled` (`keys.go:98`, check `:115`), `ChangeEntangledPassword` (`:159`, `:172`),
`RemoveSlot` (`:1847`, `:1875`), `RotateNow` (`:2021`, `:2027`) and `ReplaceRecoveryKeys`
(`:2532`, `:2546`). E7: `OpenPath` moves the record's `last_path` to the file it was given,
through `locateFor` (`archives.go:585-592`).

Not entry points for this rule, each checked: `ImportFile` installs at the default place
whatever its source (`vaultfile.go:709`); `InspectFile`, `VerifyBackup` and `InspectRecords`
read a staged copy and write nothing at the path (`vaultfile.go:150`, `:1038`, `merge.go:75`);
`Start` and `Reopen` take no path from the user (`core.go:221-247`); `Archives.Open(id)`,
`Compact`, `ReclaimSpace`, `RotateKey` and `Verify` work at `last_path` and write their
temporaries beside it; `RenameArchive` renames the record and no file (`records.go:30`);
`SaveRecoveryKey` already refuses the data folder and everything beneath it
(`keys.go:1752`), and the key it writes can be shown again; `Extract`, `AddFiles`, `AddFolder`
and `Replace` name what can be recreated or is only read; `Settings.Set` carries no path
(`settings.go:357-379`). No other writer of `last_path` or `vaultPath` exists (grep:
`ops.go:2871`, `:2975`; `session.go:620`; `vaultfile.go:360`).

## 3. The design

### 3.1 The rule and its scope

**Nothing the user keeps through Enfold (a vault, a vault backup, an archive) is created at,
selected at or moved to a place Enfold clears by itself.** A swept place is a folder Enfold
empties, with everything beneath it, or a file Enfold removes or writes over without asking:

| place | named by | why |
|---|---|---|
| `<data>\WebView2` | the shell | W1 |
| `%LOCALAPPDATA%\Enfold\WebView2` | the shell | W1: the installed application's own |
| `<data>\enfold.log`, `<data>\enfold.log.1` | the shell | W4 |
| the drag staging root, whole | the core (`dragRoot()`) | W2 |
| `<data>\settings.json`, `<data>\settings.json.tmp` | the core | W5 |

The installed application's profile is listed apart because `ENFOLD_DATA_DIR` moves this
run's profile and not that one: the installed Enfold and its uninstaller still clear it. The
drag root is covered whole although a stray file directly under it stays today: nothing of
the user's belongs in the one folder Enfold stages plaintext into, and "the root" is a rule
that stays true when the sweep changes.

Not covered, each for a reason:

- **The staging names.** `reservedName` refuses them wherever they are, with `params`, and
  that stays: a build kept elsewhere stages beside its destination (`keys.go:2863`), so the
  name is reserved in every folder, which a place rule cannot say.
- **The data folder as a whole, for a vault or an archive.** `<data>\vault.eks` is the one
  place (`core.go:253-259`), and a retired copy there may be used where it is. For a backup
  the data folder is refused already, and section 3.4 makes that refusal reach beneath it, as
  the contract says.
- **Sources that are only read**, and `ImportFile` above all: importing a file out of a swept
  place is the way out of it.
- **What can be recreated**: an extraction, a drag, the recovery key's text file.
- **The program folder**: a user's file there stays (`docs/APP.md:6461-6463`).
- **`%TEMP%` at large**: Storage Sense is not Enfold.

### 3.2 How the core learns the places

The profile's path and the log's names are made in the shell (`main_windows.go:186`, `:2125`)
and `Deps` has no field for either (`core.go:68-84`). A new field carries them, with the
fallback pattern `DragRoot` already has (`core.go:79-83`):

```go
	// Swept are the places the shell clears by itself: the WebView2 profile
	// it empties at every start and at exit, the installed application's own
	// profile, and the log's two files (main_windows.go, sweptByShell).
	// Nothing of the user's that Enfold keeps may be put in one, or in the
	// core's own (swept.go). Empty is DataDir\WebView2, where the shell puts
	// the profile; tests name a temporary directory.
	Swept []string
```

A field and not only the convention, because a core that derived `<data>\WebView2` by itself
would keep refusing the old name, and stop refusing the real one, the day the shell renamed
it. The fallback keeps the rule alive in every existing test without a change: the harness
names `DataDir` and nothing else (`internal/app/fakes_test.go:1080`).

### 3.3 The predicate

A new file, `internal/app/swept.go`, portable; one helper per platform beside the others in
`paths_windows.go` and `paths_other.go`.

```go
// profileDirName is the WebView2 profile's folder in the data folder, as
// the shell names it (main_windows.go).
const profileDirName = "WebView2"

// sweptPlaces is every place Enfold clears by itself: a folder it empties,
// or a file it removes or writes over without asking. The shell's own come
// through Deps.Swept; the core adds the drag-out staging root, which its
// scavenge empties (dragout.go), and the two names its settings writer
// replaces (settings.go saveSettings). A name added there is added here.
func (c *Core) sweptPlaces() []string {
	shell := c.deps.Swept
	if len(shell) == 0 {
		shell = []string{filepath.Join(c.deps.DataDir, profileDirName)}
	}
	places := []string{c.dragRoot(), c.settingsPath(), c.settingsPath() + ".tmp"}
	for _, p := range shell {
		if p != "" { // "" would resolve to the working directory
			places = append(places, p)
		}
	}
	return places
}

// sweptID is a swept place's identity on its volume, nil when nothing is
// there or when the volume has none to give: a file system that answers
// every file with the same numbers would call every path on it this place,
// so an identity that cannot tell the place from its own parent is not
// used.
func sweptID(place string) os.FileInfo {
	fi, err := os.Stat(place)
	if err != nil {
		return nil
	}
	if up, err := os.Stat(filepath.Dir(place)); err == nil && os.SameFile(fi, up) {
		return nil
	}
	return fi
}

// sweptPlace reports a path Enfold itself would clear from under the user:
// a swept place, or anything beneath one (APP.md §3, ruled 2026-12-12). The
// path is judged part by part, from itself up to its volume: each part as
// the file system reaches it (resolveLinks: links, junctions, short names,
// case, prefixes) against each place resolved the same way, and each part
// that exists by its identity against the place's (os.SameFile), which is
// what sees a share or a volume name that spells the same disk another
// way. Every part, and not only the whole path, because a link inside a
// swept folder that points out of it is removed with the folder, and the
// path through it then names nothing. A stream is judged by its owner.
//
// It reads nothing but Deps, so it takes no lock; it opens every existing
// part of the path, so it is never called holding c.mu (DECISIONS
// 2026-12-10, R4). A part that cannot be opened is compared as written, so
// an unreachable share is allowed and not refused.
func (c *Core) sweptPlace(path string) bool {
	if path == "" {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	abs = streamOwner(abs)
	places := c.sweptPlaces()
	resolved := make([]string, len(places))
	ids := make([]os.FileInfo, len(places))
	for i, p := range places {
		resolved[i], ids[i] = resolveLinks(p), sweptID(p)
	}
	for cur := abs; ; {
		r := resolveLinks(cur)
		fi, err := os.Stat(cur)
		for i := range places {
			if insideDir(resolved[i], r) {
				return true
			}
			if err == nil && ids[i] != nil && os.SameFile(fi, ids[i]) {
				return true
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}
```

`paths_windows.go` (imports `path/filepath` and `strings` besides its own):

```go
// streamOwner is p, absolute, without the stream names NTFS lets a path
// carry (file:stream, folder:stream:$TYPE). A stream goes when its owner
// goes, so the owner is what a place is judged by: C:\x\WebView2:v.eks is a
// stream of the folder WebView2. No element of a Windows path holds a colon
// otherwise; the volume's own (C:, \\?\C:) is left alone.
func streamOwner(p string) string {
	vol := filepath.VolumeName(p)
	rest := p[len(vol):]
	if !strings.Contains(rest, ":") {
		return p
	}
	parts := strings.Split(rest, `\`)
	for i, s := range parts {
		if j := strings.IndexByte(s, ':'); j >= 0 {
			parts[i] = s[:j]
		}
	}
	return filepath.Clean(vol + strings.Join(parts, `\`))
}
```

`paths_other.go`: `func streamOwner(p string) string { return p }`, a colon being an ordinary
character there.

**Why one test serves folders and files.** `insideDir` answers true for a path that is the
place itself (`keys.go:1781-1787`: `rel == "."`), so `<data>\settings.json` is refused as the
profile is, and nothing can lie beneath a file.

**How it compares with the rest of the code.** The spelling leg is the one `refuseVaultPlaces`
uses (`ops.go:528-542`): `resolveLinks` on both sides, then `insideDir`, whose `filepath.Rel`
folds case element by element on Windows (`GOROOT/src/path/filepath/path_windows.go:116-118`).
The identity leg is the one `refuseOpenedSource` uses on a handle (`ops.go:598-600`); here
there is no handle, because the destination does not exist yet, so the parts that do exist
answer. `os.Stat` follows a junction and a symlink to the target's identity
(`GOROOT/src/os/stat_windows.go:91-103`, `types_windows.go:154-157`).

**Each spelling, and what closes it:**

| spelling of a swept place | closed by | checked |
|---|---|---|
| another case | the file system's final name; `Rel` folds the tail | probed |
| `/`, `.`, `..`, a trailing separator | `filepath.Abs` is `GetFullPathName` | probed |
| a trailing dot or space on the name | `GetFullPathName` removes it | probed |
| `\\?\C:\...`, `\\.\C:\...` | `plainSpelling`, `ops.go:456-466` | read |
| `\\?\Volume{...}\...` | identity | probed |
| an 8.3 short name | the final name is the long one | UNVERIFIED here |
| a junction or link into a swept folder | the final name | probed |
| a link inside a swept folder, pointing out | every part is judged | probed |
| a UNC path or mapped drive to the same disk | identity | probed |
| an alternate data stream | `streamOwner` | probed |
| a tail that does not exist yet | `resolveLinks` joins it back, `ops.go:479-490` | read |

What the probes showed. `GetFullPathNameW` turns `WebView2.\v.eks` into `WebView2\v.eks` and
`settings.json.` or `settings.json ` into `settings.json`; `filepath.Abs` is that call
(`GOROOT/src/path/filepath/path_windows.go:55-67`). `CreateFileW` and
`GetFinalPathNameByHandleW`, with the flags `canonicalPath` passes
(`paths_windows.go:114-116`, `:132`), resolve a junction to the profile, a junction to a
folder inside it, and a junction inside it that points out, each to its target. Through
`\\localhost\C$\...` and `\\127.0.0.1\C$\...` the final name is
`\\?\UNC\localhost\C$\...`, **not** `C:\...`: the spelling leg alone would allow it. The
identity (volume serial and file index) is the same through the loopback and through the
volume-GUID spelling. `plainSpelling` turns `\\?\Volume{...}\Users\...` into a relative path,
which is why the walk keeps the path as it was given and lets `resolveLinks` strip what it
knows how to strip. A stream on the profile folder is created by a plain open for write.

**What is refused although Windows would not reach the place by it** (the safe side, no act
of the user's): `WebView2 \v.eks`, a trailing space on an inner name, because the upward walk
makes that name a last element, where Windows drops the space.

**What a legitimate place needs, each a control test:** the data folder itself and
`<data>\vault.eks` (no part of either lies in a swept place, and neither is one of the four
files); a folder beside the profile whose name begins the same (`WebView2x`, `WebView2-old`:
`Rel` compares whole elements); a retired copy in the data folder; `<data>\notes\settings.json`
and `<data>\settings.json.bak`; any place on a share that cannot be opened.

### 3.4 Every entry point as it will be

The order of answers is the same everywhere: `params` for a request that is malformed, then
`swept_place`, then what the state refuses. A user who picks the profile while a vault is kept
hears why the place is wrong, which is the answer to act on. The one older place refusal, a
backup in the data folder, stays where it is today: among the state's, under the hold.

**E1 `CreateVault`** (`keys.go:2820`), after the `params` check at `:2824-2826` and before the
first `c.mu.Lock()` at `:2830`. An empty path is the default place by then (`:2821-2823`).

```go
	if c.sweptPlace(path) { // on the disk: before the first hold (R4)
		return coded(CodeSweptPlace)
	}
```

The rebuild is this call at the damaged file's own place and takes the same line.

**E2 `OpenVaultFile`** (`session.go:601`), after `reservedName` at `:602-604` and before the
gate's first hold at `:606`: the same three lines. "Try again" on a vault that is missing
(`frontend/src/components/Lock.svelte:635`) and "Find it" (`ImportDialog.svelte:151`) come
through here.

**E3 `ExportBackup`** (`keys.go:2473`), as its first statement, before `backupPlaceOK` at
`:2474`: the same three lines. Before, not after: with the next change the profile spelled
plainly would otherwise answer `params`.

**E3 and E4, the data folder.** `backupPlaceOK` (`keys.go:2371-2373`) becomes

```go
	return !reservedName(path) && !insideDir(c.deps.DataDir, path)
```

so that a backup is refused anywhere in the data folder and not only directly in it, which is
what `docs/APP.md:1977-1979` and the entry of 2026-09-07 (`docs/DECISIONS.md:2427-2428`)
already say and what its own comment says (`keys.go:2369-2370`). Textual, as
`SaveRecoveryKey` compares the same folder (`keys.go:1752`): no disk, so it stays valid under
the hold `backupRefusalLocked` calls it in (`:2385`), and the order of the older answers does
not move. The answer stays `params`.

**E4, the five acts**, each before its first `c.mu.Lock()`:

```go
	if c.sweptPlace(backupPath) { // "" is no backup and is never swept
		return coded(CodeSweptPlace)
	}
```

`SetEntangled` after its `params` check (`keys.go:99-101`, lock at `:102`);
`ChangeEntangledPassword` as its first statement (lock at `:160`); `RemoveSlot` after its
`params` check (`:1848-1851`, lock at `:1853`); `RotateNow` as its first statement (lock at
`:2022`); `ReplaceRecoveryKeys` as its first statement (lock at `:2533`). No ceremony begins
and nothing is asked.

**E5 `CreateArchive`** (`ops.go:2789`), after `IsAbs` at `:2790-2792`: the same three lines,
with `p`. Nothing is created (the `O_EXCL` create is at `:2839`), nothing registered, the
remembered folder unchanged (`:2887`).

**E6 `locateFor`** (`ops.go:2952`), after the `params` check at `:2954-2956` and before
`os.Stat` at `:2957`:

```go
	if c.sweptPlace(newPath) {
		return false, coded(CodeSweptPlace)
	}
```

`Locate` has released its marking hold by then (`:2940-2942`), and `OpenPath` its own
(`archives.go:575`). `last_path` is not written.

**E7 `OpenPath`** needs no line of its own. A file in the profile is refused before anything,
as today (`archives.go:439`, `archive.source_is_vault`). A file in the drag root whose record
names another place reaches `locateFor` (`archives.go:585-586`), which refuses; the
reservation is released and the code returned (`:587-591`). The archive is not opened: opening
the copy without moving `last_path` would put the one handle of that archive on a file the
record does not name, and `Archives.Open(id)` would then join it (`archives.go:498-534`). The
check is in `locateFor` and not at the top of `OpenPath`, so a record that already names a
file in a swept place still opens, by a double-click as from the list.

**Unchanged:** `Start`, `Reopen`, `Archives.Open(id)`, `ImportFile`, `InspectFile`,
`VerifyBackup`, `InspectRecords`, `SaveRecoveryKey`, and `backupRefusalLocked` itself.

### 3.5 The answer and its words

No existing code is exact. `archive.source_is_vault` says "Enfold's own folder and the vault
file are not yours to put in an archive, or to write over" (`frontend/src/lib/strings.ts:637`),
which is false of a vault's own place and gives no reason. `vault.recovery_place` is about a
recovery key (`strings.ts:528`). `params` says "Enfold refused the request." (`:669`), which
is true and says nothing.

A new code, beside `params` and `io` (`internal/app/errors.go:291-292`) because three services
answer it and a `vault.` or an `archive.` prefix would mislead in the log:

```go
	// CodeSweptPlace: a vault, a backup or an archive was to be kept at a
	// place Enfold clears by itself: the WebView2 profile, the drag-out
	// staging root, or a file Enfold rewrites in its data folder (swept.go;
	// APP.md §3, ruled 2026-12-12). Refused before any gate, and nothing is
	// created. "Enfold clears out that place by itself, so a file kept there
	// would be lost."
	CodeSweptPlace Code = "swept_place"
```

The sentence, in `codeCopy`:

> Enfold clears out that place by itself, so a file kept there would be lost. Choose
> somewhere else.

"Place" and not "folder", since four of the places are files. It ends as
`archive.source_is_vault` ends.

Every place that must know the code:

1. `internal/app/errors.go`: the constant and its comment.
2. `frontend/bindings/github.com/dreamxwarden01/enfold/internal/app/models.ts`: the member
   `CodeSweptPlace = "swept_place"` in `export enum Code`, with its comment. Generated
   (`build/Taskfile.yml:50-62`, `wails3 generate bindings`), committed, and its diff is a
   review item. `Deps` is not bound, so nothing else in the bindings moves.
3. `frontend/src/lib/strings.ts`: one `codeCopy` entry. The table is
   `Record<CodeKey, string>` (`strings.ts:472`; `api.ts:61`), so the page does not type-check
   without it, and `strings.test.ts:813-819` asks every code for its words.
4. The sentence is also read by the one-word-per-thing test: `everyLine()` adds every code's
   text (`strings.test.ts:106-119`, `:113`) and the banned list (`:12-37`, `:124-131`) and the
   ellipsis rule (`:760`) run over it. It holds none of those terms.
5. `docs/APP.md`, `docs/DESIGN.md`, `docs/DECISIONS.md` (section 10).
6. Nothing in `tools/`, and no screen: every page shows the code through `codeText`.

### 3.6 The mutex, and the time of the check

`sweptPlace` reads `c.deps` and nothing else (`dragRoot` and `settingsPath` read only `Deps`,
`dragout.go:38-43`, `core.go:335`), and `Deps` does not change after `New`. So it needs no
hold, and because it opens files it must have none: "`Core.mu` is never held across unbounded
file or card work" (`docs/DECISIONS.md:7464-7465`). At E1 to E5 it runs before the call's
first hold; at E6 between holds. An answer that depends on no state cannot be "decided under
one hold and acted on under another": deciding it once, outside, is sound.

What is **not** closed is the file system changing between the check and the act. The check
is on the name, before anything exists; the vault is placed at the end of a ceremony that may
last minutes (`keys.go:2902`), a backup written inside its ceremony (`keys.go:2458`, `:2496`),
an archive created a few lines later (`ops.go:2839`). A folder turned into a junction into the
profile in between carries the file there. Nothing inside Enfold can do that; it takes the
user, or another program, re-plumbing the chosen folder while the act runs. The owner's ruling
R3 of 2026-12-10 accepts windows of this kind (`docs/DECISIONS.md:7460-7463`). It is accepted
here and said plainly; section 8 names what would narrow it.

### 3.7 The shell's side

`main_windows.go` changes in three small ways and its sweeps do not change at all.

```go
const (
	profileName = "WebView2"   // the WebView2 user-data folder, in the data folder
	logName     = "enfold.log" // the log; logName + ".1" is the one before it
)

// sweptByShell is what this shell, and the installed application, clear
// without asking (app.Deps.Swept): this run's WebView2 profile, emptied at
// every start and at exit; the log's two files, which openLog rotates; and
// the installed application's own profile, which it and its uninstaller
// empty wherever ENFOLD_DATA_DIR has sent this run.
func sweptByShell(dataDir, profile string) []string {
	swept := []string{profile, filepath.Join(dataDir, logName), filepath.Join(dataDir, logName+".1")}
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		swept = append(swept, filepath.Join(base, appName, profileName))
	}
	return swept
}
```

`profile := filepath.Join(dataDir, profileName)` moves above `app.New` (it is at `:186`, after
`New` at `:147`), `Deps` gains `Swept: sweptByShell(dataDir, profile)`, and `openLog` builds
its path from `logName` (`:2125`).

**No second barrier.** A sweep that spared a profile holding the configured vault would have
to skip the whole sweep, and the sweep is DESIGN trap 13's defence: the profile may hold what
a preview left (`docs/DESIGN.md:921-930`). It would also protect nothing: after this change
the core never accepts such a path, and a vault put there by an older build was removed when
that build exited (section 2). The drag sweeps need none either: they take only folders that
carry Enfold's manifest and never follow a reparse point (`stage.go:1134-1167`).

### 3.8 What is already there

- **A vault configured inside the profile by an older build.** Gone, at that run's exit or at
  the next start, before `Start` reads the setting (`main_windows.go:277-278`). `Start` finds
  nothing, and the first-run screen names the missing path, never "no vault yet"
  (`core.go:237-245`; `docs/APP.md:193-195`). "Try again" now answers `swept_place` in place
  of `vault.not_found`: it says why the file is gone. The way on is a backup, imported.
- **If something else held the file open through both sweeps**, `Start` opens it, since
  `Start` is unchanged, and the user is in. "Use it where it is" on that path is refused;
  importing it as a copy is not, and puts it at the default place.
- **An archive whose `last_path` is in a swept place.** Gone in the same way, and
  `archive.file_missing` as today. One that survived opens by its row; `Locate` onto a copy
  elsewhere is allowed.
- **A backup written there.** Gone, and the export stamp still believes in it
  (`keys.go:2511-2518`). Not repaired here; one sentence in the record.
- **`ENFOLD_DATA_DIR` pointing inside a swept place** (inside the installed profile, or the
  drag root): every place in that data folder is refused, the default one included, which is
  true: the installed Enfold would clear it. A throwaway folder is what that variable is for
  (`main_windows.go:319-320`).

## 4. What the user sees

One sentence, as an error notice on every route but one, which says it in place. No page code
changes.

| where | call | shown by |
|---|---|---|
| setup, "keep it elsewhere"; rebuild | `CreateVault` `Lock.svelte:746` | `:749` |
| vault picker, "use it where it is" | `OpenVaultFile` `ImportDialog.svelte:151` | `:153` |
| lost vault, "Try again" | `OpenVaultFile` `Lock.svelte:635` | `:637` |
| New archive | `Archives.Create` `ArchivesPage.svelte:1206` | `:1230`, `:241` |
| Locate | `Archives.Locate` `ArchivesPage.svelte:1237` | its `run` |
| Locate, in the delete dialog | `DeleteArchiveDialog.svelte:170` | `:175`, in place `:265` |
| Export backup; an act's backup | `KeysPage.svelte:539`, its `begin` | `:135` |
| a double-click on an archive file | `OpenPath` `state.svelte.ts:845` | `:886` |

- **Creating a vault.** The create dialog closes before the call (`Lock.svelte:734`) and the
  typed password is dropped on the refusal (`:748`), as for every other refusal of a create;
  the notice appears over the first-run screen and the user begins again with another place.
  No ceremony starts, no key is touched, no file is made.
- **New archive.** The dialog stays open with its name (only a success closes it,
  `ArchivesPage.svelte:1214`); the user presses Create again and picks another folder.
- **Locate, in the delete dialog.** The sentence stands in the dialog, in its danger bar, as
  that dialog says every refusal (`DeleteArchiveDialog.svelte:261-265`).
- **A backup.** Refused before any ceremony: no PIN, no password, no touch is asked.
- **A double-click** on a copy of an archive inside the drag staging root, when the vault
  knows that archive at another place: the notice, and nothing opens. The same file already
  named by its record opens as before. A file in the profile answers as before
  (`archive.source_is_vault`).

## 5. The tests

Two new files in `internal/app`: `swept_test.go` (portable) and `swept_windows_test.go`.
Junctions as the existing tests make them, `mklink /J` with a skip when the machine refuses
(`vaultsource_windows_test.go:122-128`); short names through `shortSpelling` with its log line
when the volume makes none (`:22-38`, `:81-96`). The profile folder is made by the test: the
shell makes it in the application (`main_windows.go:371`), the core does not.

"On HEAD" is by reading and UNVERIFIED until run. On HEAD the constant and the method do not
exist, so the files do not compile; the column says what the call does there.

| | test | asserts | on HEAD |
|---|---|---|---|
| T1 | `TestSweptPlaceThePredicate` | the table of note 1 | no such method |
| T2 | `TestSweptPlaceTheShellsList` | `Deps.Swept` replaces the fallback | no such field |
| T3 | `TestCreateVaultRefusesASweptPlace` | `swept_place`; nothing made | ceremony begins |
| T4 | `TestOpenVaultFileRefusesASweptPlace` | `swept_place`; selection kept | copy selected |
| T5 | `TestBackupsRefuseASweptPlace` | six calls; no ceremony | export runs |
| T6 | `TestABackupBeneathTheDataFolder` | `params` at any depth | accepted |
| T7 | `TestCreateArchiveRefusesASweptPlace` | no file, no record | created |
| T8 | `TestLocateRefusesASweptPlace` | `last_path` unchanged | moved |
| T9 | `TestOpenPathDoesNotFollowIntoTheDragRoot` | refused; original opens | relocated |
| T10 | `TestOpenPathInTheProfileAnswersAsBefore` | `archive.source_is_vault` | passes |
| T11 | `TestSweptSourcesStayReadable` | inspect and import go on | passes |
| T12 | `TestTheSweptCheckTakesNoLock` | nine calls answer under a held `mu` | n/a |
| T13 | `TestSweptPlaceSpellingsOnWindows` | the spellings of note 13 | no such method |
| T14 | `TestSweptPlaceThroughJunctions` | three junctions, four calls | accepted |
| T15 | `TestSweptPlaceByAnotherNameOfTheVolume` | UNC loopback, volume GUID | n/a |
| T16 | `TestWhatTheShellSweepsIsNamed` | the shell's list | no such function |
| T17 | `strings.test.ts`, one pin | the sentence, word for word | no such code |

Notes, by number:

1. True for: the profile itself; `profile\v.eks`; `profile\new\deeper\v.eks` (a tail that is
   not there); `<data>\x\..\WebView2\v.eks`; the drag root and `root\id\items\f`;
   `<data>\settings.json`; `<data>\settings.json.tmp`. False for: `""`; the data folder;
   `<data>\vault.eks`; `<data>\WebView2x\v.eks`; `<data>\WebView2-old\v.eks`;
   `<data>\vault-replaced-1-000.eks`; `<data>\notes\settings.json`;
   `<data>\settings.json.bak`; a file beside the data folder.
2. `Deps.Swept = {dir\elsewhere, <data>\enfold.log, <data>\enfold.log.1}`: true for a file in
   `elsewhere` and for both log names; false for `<data>\WebView2\v.eks`; still true for
   `settings.json` and the drag root, which are the core's own. An empty entry is passed over.
3. A fresh core (`core_test.go:1565-1583`). `CreateVault(profile\v.eks)` with and without
   `replace`: `swept_place`, the state still None, no ceremony, no `vault.incoming-*` in the
   profile. `CreateVault(<data>\settings.json, replace)`: `swept_place`, and the file still
   parses as settings. `CreateVault("")` begins its ceremony. On HEAD the second case places a
   vault and overwrites it in one call (`vaultfile.go:362`, `settings.go:167`).
4. The harness vault copied to `profile\copy.eks`; `OpenVaultFile`: `swept_place`;
   `Status().Path` and the file's `vaultPath` unchanged. On HEAD `session.go:617-621`, `:650`
   select the copy.
5. `ExportBackup` and the five acts with a backup in the profile, Unlocked and Locked:
   `swept_place`, `Status()` shows no ceremony, no file. In the core's fallback drag root too.
6. `<data>\b.eks` and `<data>\sub\b.eks`: `params`. The first is `rekey_test.go:911`'s case
   and stays; the second is accepted on HEAD (`keys.go:2372`).
7. In the profile and in the drag root: `swept_place`; no file; `List` unchanged;
   `lastArchiveFolder` unchanged.
8. An archive's file copied into the profile; `Locate(id, copy)`: `swept_place`; `Details`
   still names the first path.
9. Needs a core whose drag root is outside the data folder, as the application's is; the
   harness names none, so the test builds its core by hand or the harness gains a hook for
   `Deps`. The archive's file copied to `root\x\items\a.efd`; `OpenPath(copy)`:
   `swept_place`; `last_path` unchanged; then `OpenArchive(id)` succeeds on the original,
   which proves the reservation was released. On HEAD `archives.go:585-608` relocates.
10. `OpenPath(profile\a.efd)` answers `archive.source_is_vault`, before and after.
11. `InspectFile(profile\copy.eks)` answers the file's facts; `ImportFile` of it begins its
    ceremony, which the test cancels. Neither answers `swept_place`.
12. The test takes `c.mu` and holds it. `CreateVault`, `OpenVaultFile`, `ExportBackup`, the
    five acts and `CreateArchive`, each with a path in the profile and each on a goroutine of
    its own, must answer `swept_place` within a few seconds; then the mutex is released. It
    pins that the check stands before each call's first hold. `Locate` is left out: its
    marking hold comes first by design (`ops.go:2940-2942`).
13. Refused: the profile in upper case; `\\?\` and `\\.\` before it; a trailing separator;
    forward slashes; `WebView2.\v.eks`; `profile\v.eks.`; its 8.3 spelling when the volume
    makes one; the streams `<data>\WebView2:v.eks` and `profile\x.txt:v.eks`;
    `<data>\SETTINGS.JSON`. Allowed: `\\?\` before a file in a folder beside the profile.
14. `dir\j` onto the profile: `CreateVault`, `OpenVaultFile` (a copy inside), `ExportBackup`
    and `CreateArchive` through `dir\j` each answer `swept_place`. `dir\k` onto
    `profile\sub`: the same for `CreateVault`. `profile\out` onto `dir\safe`:
    `CreateVault(profile\out\v.eks)` is `swept_place`, by the part that is the profile.
15. `sweptPlace` of `\\localhost\<drive>$\<rest of the profile>\v.eks`, skipped when the share
    cannot be reached (`os.Stat` of the profile through it fails); and of the profile spelled
    from `windows.GetVolumeNameForVolumeMountPoint`. Both true. This is the test that settles
    whether Go's `os.SameFile` sees what the probe saw.
16. In `main_windows_test.go`, with `LOCALAPPDATA` set to a temporary directory: the list is
    the profile, `<data>\enfold.log`, `<data>\enfold.log.1` and
    `<tmp>\Enfold\WebView2`; with it unset, the first three. `openLog(dir)` makes the file
    the list names first among the two.
17. `expect(codeText(Code.CodeSweptPlace)).toBe(...)`. The "covers every error code" test
    (`strings.test.ts:813-819`) and the banned list cover the entry without a new test.

## 6. The build, in order

1. `internal/app/errors.go`: the constant. Regenerate the bindings (`build/Taskfile.yml:50-62`)
   and read the diff of `models.ts`: one member and its comment.
2. `frontend/src/lib/strings.ts`: the sentence; T17. `npm test`.
3. `internal/app/core.go`: `Deps.Swept`. `internal/app/swept.go`, `streamOwner` in both
   `paths_*.go`. T1, T2, T13, T14 (its predicate half), T15.
4. `CreateVault` and `OpenVaultFile`: T3, T4, the rest of T14.
5. `ExportBackup`, the five acts, `backupPlaceOK` and its comment: T5, T6.
6. `CreateArchive` and `locateFor`: T7, T8, T9, T10, T11.
7. T12, over everything.
8. `main_windows.go`: the two names, `sweptByShell`, the profile line moved, `Deps.Swept`,
   `openLog`. T16.
9. `go vet`, the whole Go suite (with `-race` where the machine has a C compiler), `npm
   test`, a build. The existing suites must pass unchanged: no existing test names a swept
   place as a vault's, a backup's or an archive's (grep of `internal/app/*_test.go`:
   `reveal_test.go:120-121` is a recovery key, `openpath_test.go:181` an `OpenPath`).
10. The outside read-only audit of the Go diff, before the commit, as the standing rule for a
    core change has it.
11. `docs/APP.md`, `docs/DESIGN.md`, the `docs/DECISIONS.md` entry (section 10); commit.

Size, about: `swept.go` 80 lines, half of them comment; `streamOwner` 25 in two files;
`core.go` 9; `errors.go` 8; `keys.go` 24; `session.go` 3; `ops.go` 7; `main_windows.go` 22;
`strings.ts` 1; `models.ts` generated. About 185 product lines in 11 files, one of them new.
Seventeen tests, about 600 lines: fifteen in two new Go files, one in the shell's, and one
line in `strings.test.ts`.

## 7. What stays open, and what is UNVERIFIED

Not closed, and accepted:

- **The time between the check and the act** (section 3.6).
- **A share or mapped drive of the same disk that also passes through a junction into a
  folder inside a swept place.** The identity leg compares each part with the swept place
  itself, and the spelling leg sees a UNC name there.
- **A share or mapped-drive spelling of a swept file that does not exist at that moment**
  (`settings.json.tmp` between writes, `enfold.log.1` before the first rotation): no identity
  to compare.
- **Another Enfold's profile** under another `ENFOLD_DATA_DIR`: this run cannot know it.
- **A hard link** is not a spelling of a place: the name in the swept folder goes, the other
  name stays, and the rule judges the name it was given.
- **The data folder's refusal of a backup still answers `params`**, whose sentence does not
  say why. Older than this change, which widens it to what the contract already says.
- **A backup lost to the profile before this change** still counts in the export stamp.

UNVERIFIED, with what would settle each:

- Every "on HEAD" in section 5, and that the suites pass after: the build's own runs.
- That Go's `os.SameFile` matches through `\\localhost\C$` and a volume-GUID path, as the
  probe's `os.stat` did: T15. If it does not, those two spellings are allowed, nothing
  legitimate is refused, and T15 says so.
- The 8.3 spelling: this volume makes no short names (the probe's open of `WEBVIE~1` failed,
  and the existing test logs the same, `vaultsource_windows_test.go:81-96`). By
  `FILE_NAME_NORMALIZED` (`paths_windows.go:17-25`) it resolves; T13 on a volume that makes
  them.
- A `subst` drive: not probed, because it would show in Explorer. Either leg should see it;
  one line in T15 with `subst` on a CI machine.
- Go's `RemoveAll` on a junction, a read-only file and a file held open: section 2 is by
  reading. A test that runs `sweepProfile`'s two lines over a folder holding each.
- Whether a file system that gives every file one identity exists where `%TEMP%` is put: the
  guard in `sweptID` is by reasoning.
- Whether the Save dialog can return a name with a colon, an 8.3 name or a share's name for a
  local folder at all. The rule does not depend on it.

## 8. What was not chosen, and why

- **A barrier in the shell** that skips a sweep when the vault is inside: it weakens trap 13
  and protects a file that is already gone (section 3.7).
- **"Anywhere in the data folder" for the vault:** it refuses `vault.eks` and every retired
  copy used where it is.
- **An existing code:** each is false of this refusal or silent about it (section 3.5).
- **`vault.swept_place`:** archives and backups answer it too.
- **Names of the data folder's files kept in the core** (the design's `rewrittenNames`): two
  of the four are the shell's, and a second mechanism beside the folder test. One list of
  places, and each owner names its own.
- **Comparing as text** (`samePath`, `core.go:271-273`): a junction and a short name walk
  around it, which is why `resolveLinks` exists (`docs/DECISIONS.md:4117-4130`).
- **The spelling leg alone** (the design): the probe walked around it three ways.
- **The check inside `backupRefusalLocked`**, or under any hold: it opens files (R4).
- **A second check just before `c.install`** (`keys.go:2902`), three lines that would narrow
  the vault's window from minutes to milliseconds: the window needs an outside hand, R3
  accepts its kind, and a check on the name is still a check on the name.
- **Judging the created file by its handle** (its final path, after the create): the only
  thing that would close the window, for one more removal path in each of three acts.
- **Refusing at `Start`, `Reopen` or `Archives.Open(id)`:** it would strand a file that
  survived and help no file that did not.
- **Refusing sources** (`ImportFile`, `InspectFile`, `VerifyBackup`): they are the way out.
- **Refusing at the top of `OpenPath`:** a record that already names a file in the drag root
  would open from the list and not by a double-click.
- **`SaveRecoveryKey` through the same predicate:** the key can be shown again, the data
  folder is refused already, and it was not asked. One line when wanted:
  `|| c.sweptPlace(path)` at `keys.go:1752`.
- **The staging names under the new code:** they are reserved in every folder, which is not
  what the sentence says.
- **The program folder:** a user's file there is promised to stay.
- **A warning at start** for a vault path inside a swept place: the screen already names the
  missing file, and "Try again" now says why.

## 9. The questions for the owner

1. **The sentence.** "Enfold clears out that place by itself, so a file kept there would be
   lost. Choose somewhere else." It is the only thing a user sees of this change.
   Recommended: as written. If nothing is said: built as written.
2. **The rule is wider than the card.** The card named the profile. Built from this note,
   the rule also covers the installed application's profile, the whole drag staging root,
   `settings.json` and its `.tmp`, the log's two files, and makes a backup refused anywhere in
   the data folder, as `docs/APP.md` already says. Same predicate; about 30 of the 185 lines.
   Recommended: all of it, since each is the same silent loss. If nothing is said: all of it.
   "The profile only" narrows `sweptPlaces` to one entry and drops T6.
3. **Archives elsewhere in the data folder.** `CreateArchive` and `Locate` accept the data
   folder outside the swept places, and `OpenPath` then refuses every archive there
   (`archives.go:439`), so such an archive opens from the list and not by a double-click.
   Nothing is lost, so it is outside this rule. Recommended: a later card, recorded as found
   in passing (two lines, `refuseVaultPlaces` in `CreateArchive` and `locateFor`, answering
   `archive.source_is_vault`). If nothing is said: left as it is and recorded.

## 10. The sentences of the documents that change

### docs/APP.md

1. **§2.1, One vault** (`:188-195`), after "(accepted, not recommended; an override set wins
   over such a file, which then lies shadowed)": add

   > Neither a vault created elsewhere nor one used where it is may lie in a place Enfold
   > clears by itself: `CreateVault` and `OpenVaultFile` refuse it with `swept_place` before
   > any gate (§3, *A place Enfold clears*).

2. **§2.1** (`:281-282`), "those names can never be the vault or an export (`OpenVaultFile`,
   `CreateVault` and `ExportBackup` refuse them, and an export into the data folder)":
   becomes "... refuse them, and an export anywhere in the data folder; a place Enfold clears
   by itself is refused apart, with `swept_place`, §3)".

3. **§3, Archives** (`:1239-1240`), after "Enfold never overwrites a file it did not make
   (DESIGN trap 28);": add

   > a path in a place Enfold clears by itself is refused with `swept_place` before anything
   > is created, and `Locate` refuses one the same way, so an `OpenPath` whose move of
   > `last_path` would put the record there answers `swept_place` and opens nothing (§3, *A
   > place Enfold clears*);

4. **§3, Keys** (`:1977-1979`), "every backup, the export's own included, is refused before
   any ceremony with `params` for a place in the data folder or under a staging name":
   becomes

   > every backup, the export's own included, is refused before any ceremony with
   > `swept_place` for a place Enfold clears by itself, with `params` for any other place in
   > the data folder, at any depth, or under a staging name,

5. **§3, a new paragraph** after "A source that is the vault." (which ends at `:2078`):

   > **A place Enfold clears.** Nothing the user keeps through Enfold — a vault, a vault
   > backup, an archive — is created at, selected at or moved to a place Enfold clears by
   > itself (ruled 2026-12-12): the WebView2 profile, which is emptied at every start and at
   > exit and removed by the uninstaller; the installed application's own profile, when
   > `ENFOLD_DATA_DIR` has moved this run's; the drag-out staging root; and four files of the
   > data folder that Enfold removes or writes over, `settings.json`, `settings.json.tmp`,
   > `enfold.log` and `enfold.log.1`. The shell names its own of these to the core
   > (`Deps.Swept`). `CreateVault`, `OpenVaultFile`, `ExportBackup`, every act's `backupPath`,
   > `Archives.Create` and `Locate` answer `swept_place` for such a path, before any gate and
   > any ceremony, with nothing created and nothing recorded. The path is judged part by
   > part, from itself up to its volume: each part as the file system reaches it, against
   > each place resolved the same way, and each part that exists by its identity (`SameFile`)
   > against the place's, so that a link, a junction in either direction, a short name, a
   > prefix, a share or a volume name that spells the same disk, and a stream of a swept
   > folder are all the place itself. It is decided outside the state mutex, from nothing but
   > the path. A source that is only read is not refused — importing a file out of such a
   > place is the way out of it — and neither is anything that takes no path: `Start`,
   > `Reopen`, `Open(id)`. Not closed: a folder turned into a link into such a place after
   > the check.

6. **§4, WebView2 disk cache** (`:2182-2183`), after "nothing clears it at lock.": add
   "Nothing Enfold keeps for the user can be put there through Enfold (`swept_place`, §3)."

7. **§14, Uninstall** (`:6459`), "The profile folder is removed whole: a file the user put
   inside it goes with it.": add "By hand, that is: Enfold refuses to create or select a
   vault, a backup or an archive there (`swept_place`, §3)."

### docs/DESIGN.md

8. **Trap 13** (`:929`), after "swept at startup and deleted best-effort at exit;": add "the
   core keeps nothing of the user's inside it (`APP.md` §3, `swept_place`);".

### docs/DECISIONS.md, one entry

`## 2026-12-1x — Nothing kept goes where Enfold clears: swept_place`, saying:

- **What and why.** The installer's outside audit (the entry of 2026-12-12, "Found in
  passing"); the owner's "do that task too". A vault made in the profile was removed when
  that run of Enfold exited.
- **The rule**, in the words of section 3.1, and its places; what it does not cover and why
  (the staging names, the data folder as a whole, sources, what can be recreated, the program
  folder).
- **The predicate.** `Deps.Swept` with the `<data>\WebView2` fallback; every part of the
  path, by resolved spelling and by identity; a stream by its owner; an unreachable part
  allowed; outside `Core.mu` by R4, sound because it reads only `Deps`.
- **What the study got wrong first.** The spelling leg alone allowed
  `\\localhost\C$\...`, a volume-GUID path and a stream of the profile folder; each was
  probed, and each is closed.
- **The entry points and the order of answers**; `OpenPath` refuses the move and not the
  file; a backup is now refused anywhere in the data folder, which the contract and the entry
  of 2026-09-07 already said.
- **The code and its sentence**; why no existing one.
- **Accepted and not built**, as section 7 lists them: the window between the check and the
  act (R3's kind); the two share spellings; another Enfold's profile; the export stamp of a
  backup already lost; no barrier in the shell (trap 13 outranks a misplaced file, and the
  file is gone).
- **The owner's answers** to section 9.
- **How it was checked**: the tests of section 5, the outside audit of the Go diff, and what
  each run found.

### Comments in the code

9. `keys.go:2369-2370`: "backupPlaceOK is where a backup may be written: not under a staging
   name, and nowhere in the data folder, which is Enfold's own. A place Enfold clears is
   refused before this, with its own code (swept.go)."
10. `settings.go`, at `saveSettings` (`:137-142`): one line, "Both names are swept places
    (swept.go sweptPlaces): a name added here is added there."
