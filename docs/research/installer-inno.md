# The installer on Inno Setup's modern wizard: the specification

**Ruled by the owner on 2026-12-12**, the day it was written. The owner asked, with two
screenshots of the Visual Studio Code installer: can the installer be changed to this style;
many new open-source projects use this kind of installer; it does not look like a throwback to
the XP / Windows 7 era; with no custom logo the top right seems to be a disc. This file answers
that and is what the build is made from: a map of the NSIS installer as it is, Inno Setup read
from its documentation and source, the practice of other projects, one design and a judge. The
study built nothing: no script was compiled, no installer was run, nothing was downloaded, and
this file was the only change to the repository.

The rulings, all as section 9 recommends: the installer moves to Inno Setup (the request
itself; "NSIS only" of 2026-09-06 is amended by it); question 1, the four shapes Inno's wizard
changes are accepted, all four, the unexpanded `%LOCALAPPDATA%\Enfold` in the uninstaller's
last words included; question 2, the wizard follows Windows' dark mode (`modern dynamic`) and
Enfold's mark stands alone on the Finished page; question 3, an install made by the NSIS
installer is taken over. The owner installs Inno Setup 7.1.1 on the build machine before the
build begins, so that the script is compiled as it is written.

Written by reading alone, at HEAD 7a96d9f. Every statement about Enfold cites file:line and was
read for this note. Every statement about Inno Setup cites the page it was read on, fetched as
text on 2026-12-12:

- H = `https://jrsoftware.org/ishelp/` (each topic redirects to
  `https://jrsoftware.org/inno-setup/documentation/`; `topic_whatisinnosetup.htm` names
  version 7.1.1, so the help read is that version's);
- SRC = `https://github.com/jrsoftware/issrc/blob/is-7_1_1/Projects/Src/` (the source at the
  7.1.1 tag; line numbers are that tag's);
- WN = `https://jrsoftware.org/files/is7-whatsnew.htm` (the revision history of 7.x and 6.x).

What no page confirmed is marked UNVERIFIED, with the test that settles it (section 7). The
study's scratch notes (`map.md`, `inno-docs.md`, `practice.md`, `design.md`, `judge.md`) are not
in the repository; S1 to S32 are the map's list of what must be kept, restated in section 2.

## 1. The verdict (150 words)

Yes. Inno Setup 7.1.1 with `WizardStyle=modern dynamic` gives the flat wizard of the owner's
screenshots, with Enfold's mark at the top right, and follows Windows' dark mode. Every kept
behaviour S1 to S32 has a home: per user with no prompt of its own (`PrivilegesRequired=lowest`),
the WebView2 run as the user and then asked and elevated, the never-kill write test, the `.efd`
backup and restore, an uninstaller that cannot reach the vault. What the wizard cannot keep word
for word are five ruled shapes: the Welcome page (Inno's Ready page, "Install Enfold", takes its
place), the details list, the stop page's shape, the uninstaller's finish page (message boxes)
and the expanded vault path in its last words. Cost: one hand-kept script of about 350 lines for
project.nsi's 715, a small extension of tools/appicon, one Taskfile task, the guest's passes
again, and an amended ruling: "NSIS only" becomes "Inno Setup only".

## 2. The installer today

NSIS with Modern UI 1 (`build/windows/nsis/project.nsi:382`), ruled in `docs/APP.md` 14
(6298-6469) and `docs/DECISIONS.md` 2026-09-06 (2282-2308), 2026-09-21 (4190-4248) and
2026-09-30 (4296-4377). What a replacement must keep:

- S1 Per user, no UAC prompt from the installer: scope "user" (project.nsi:46-48) gives
  `RequestExecutionLevel user` (wails_tools.nsh:34-42); APP.md:6303-6308.
- S2 `%LOCALAPPDATA%\Programs\Enfold`, fixed, no directory page (project.nsi:447-448, 390-394).
- S3 No licence page, no desktop shortcut, one Start-menu shortcut (project.nsi:636;
  APP.md:6309-6313).
- S4 Welcome, progress, Finish with a ticked *Run Enfold* (project.nsi:400-412; APP.md:6309).
- S5 Three files: `enfold.exe` (wails_tools.nsh:111), `icon.ico` (project.nsi:338) and
  `uninstall.exe` (wails_tools.nsh:123).
- S6 The HKCU uninstall entry `dreamxwarden01Enfold` with Publisher, DisplayName,
  DisplayVersion from `build/config.yml:13`, DisplayIcon, UninstallString, QuietUninstallString
  and EstimatedSize (wails_tools.nsh:25-28, 125-136).
- S7 WebView2 looked for before anything is written: the machine key (WOW6432Node), then the
  user key; empty or `0.0.0.0` is absent (project.nsi:89-103; APP.md:6316-6317).
- S8 Absent, and no machine-level Edge updater: Microsoft's bootstrapper as the user, `/install`,
  its own window, its exit code in hexadecimal in the details (project.nsi:175-191).
- S9 Edge's machine-level updater present (`path` under the EdgeUpdate key): the run as the
  user is skipped (project.nsi:168-173; DECISIONS.md:4351-4358).
- S10 Before any elevation, Yes / No: "Enfold needs the Microsoft Edge WebView2 Runtime.
  Install it now? Windows will ask for permission -- it is Microsoft's installer."
  (project.nsi:199; the `--` is an em dash there; APP.md:6330-6332).
- S11 On Yes the same bootstrapper elevated, the install's only UAC prompt, and Microsoft's
  (project.nsi:206-213).
- S12 No, a declined prompt, or a runtime still absent: nothing written, and a page of the
  finish page's shape, *Enfold was not installed*, with the reason, Microsoft's address,
  "Nothing was installed on this computer.", no Run box, one *Close* (project.nsi:522-552,
  652-657; APP.md:6334-6352; DECISIONS.md:4333-4341).
- S13 Never a kill: `enfold.exe` is opened for writing; a sharing violation asks "Enfold is
  running. Quit it from the tray icon, then Retry." with Retry / Cancel (project.nsi:273-290;
  APP.md:6356-6360).
- S14 Access denied is not "running": no Retry loop, a stop that names the folder
  (project.nsi:292-301, 538-541; DECISIONS.md:4243-4245).
- S15 A stop before the first write leaves nothing and exits non-zero, 2 today
  (project.nsi:611-628, 656-657).
- S16 Upgrade and downgrade are the installer run again: no version check (project.nsi:593-606),
  nothing under `%LOCALAPPDATA%\Enfold` touched (APP.md:6366-6370).
- S17 `.efd` registered in HKCU\Software\Classes, 64-bit view: class `Enfold.efd`, "Enfold
  archive", icon and open command both quoted (project.nsi:324-337, 642).
- S18 The previous owner of `.efd` is backed up in `Enfold.efd_backup` only when the current
  default is not `Enfold.efd`, so an upgrade never overwrites it (project.nsi:325-328;
  DECISIONS.md:4237-4240).
- S19 The shell is told (SHCNE_ASSOCCHANGED) after registering and after unregistering
  (project.nsi:646, 675; DECISIONS.md:5715-5718).
- S20 No URL protocol, no other extension, no start with Windows, no machine-wide option,
  English only (wails_tools.nsh:259-262; APP.md:6442-6444).
- S21 The uninstaller runs the same check first; a stop removes nothing and ends on *Enfold was
  not removed* (project.nsi:665-668, 571-591).
- S22 `.efd` is given back only while it is still `Enfold.efd`; an empty backup, or Enfold's
  own name in it, leaves `.efd` unclaimed (project.nsi:345-366).
- S23 Uninstall removes the program folder, the shortcut, the entry and
  `%LOCALAPPDATA%\Enfold\WebView2` (project.nsi:678-703; wails_tools.nsh:151-160).
- S24 Nothing else under `%LOCALAPPDATA%\Enfold`, nor `%TEMP%\Enfold` (project.nsi:680-686;
  APP.md:6428-6433).
- S25 The last page says "Your vault and settings stay in <the expanded folder>. Delete that
  folder yourself if you mean to." (project.nsi:416-434, 571-575; APP.md:6430-6432).
- S26 The program folder is really gone afterwards, with no restart (project.nsi:691-703).
- S27 Refusal on anything but native x64 and Windows 10 or later (wails_tools.nsh:66-106).
- S28 One asset, `bin/enfold-amd64-installer.exe`, unsigned, from `wails3 task package` on a
  fresh clone, no binary committed (project.nsi:446; build/windows/Taskfile.yml:97-138;
  DECISIONS.md:5710-5711).
- S29 The installer's version resource from config.yml, description "Enfold Installer", icon
  `icon.ico` (project.nsi:369-377, 384-385).
- S30 No silent install offered (APP.md:6352-6353).
- S31 Cancel before the install asks first (project.nsi:388; Modern UI's default, not a ruling).
- S32 Room for the next release's maintenance page (project.nsi:596-605; APP.md:6452-6469).

No installer has been given to anyone: there is no tag and 1.0 is held (DECISIONS.md:4374-4376).
The owner's own host holds an NSIS install of 0.1.0 (read for this note with `reg query`,
nothing written: the entry `dreamxwarden01Enfold` with DisplayVersion 0.1.0, and `.efd` set to
`Enfold.efd` with an empty `Enfold.efd_backup`), and the VMware guest may hold one.

## 3. The design

### 3.1 What is decided

- **Version: Inno Setup 7.1.1** (2026-10-28), the current release; the site calls version 7
  the recommended one and marks 7.2.0-preview-1 as not for production
  (`https://jrsoftware.org/isdl.php`). The script refuses an older compiler. Section 8 says why
  not 6.7.4.
- **A 32-bit Setup in 64-bit install mode**: `SetupArchitecture` stays at its default `x86`
  (H topic_setup_setuparchitecture.htm) and `ArchitecturesInstallIn64BitMode=x64os` turns the
  64-bit mode on (H topic_32vs64bitinstalls.htm). A 32-bit Setup still starts on 32-bit
  Windows 10 and says why it will not install (S27); a 64-bit one would not start there.
- **Style: `WizardStyle=modern dynamic`**: the white page of the screenshots, dark when Windows
  is dark (question 2).
- **Pages: Install Enfold (Inno's Ready page), Installing, Finished.** No tasks page: the
  record rules no desktop shortcut and an unconditional `.efd` association (APP.md:6311-6313,
  6372), and nothing else is optional (APP.md:6442-6444), so the page of the first screenshot
  would have nothing true to offer (question 1).
- **Script: one tracked file, `build/windows/inno/enfold.iss`**, ASCII, hand-kept as project.nsi
  is; files and registry in sections, the behaviours with a decision in them in [Code].
- **Build chain: `wails3 task package` as today**, with ISCC where makensis was.
- **The NSIS files leave in the same commit** (`build/windows/nsis/project.nsi`,
  `wails_tools.nsh`): nothing was released, git keeps the script, and no project the study read
  keeps both tools for one target.
- **`RedirectionGuard=no`**, `AllowCancelDuringInstall=no`, `CloseApplications=no`,
  `ignoreversion`: each explained where it stands in 3.5.

### 3.2 The look

```
WizardStyle=modern dynamic
WizardSmallImageFile=wizard-small-*.png
WizardImageFile=wizard-large-*.png
WizardImageBackColor=none
WizardImageBackColorDynamicDark=none
SetupIconFile=..\icon.ico
```

- `modern` gives the page the white of the top panel and drops the line between them;
  `dynamic` follows Windows' light or dark setting, read once at start; the default is
  `classic`, with a grey page (H topic_setup_wizardstyle.htm). No custom style (polar, slate,
  stellar, windows11, zircon) is named: the screenshots show plain modern.
- In dark mode Inno's own dark style is active, which the help counts as a custom style: with
  it Setup and Uninstall draw their own message boxes and ignore colours set from script. In
  light mode the style is Windows' native one and the boxes are Windows' own. Under a
  high-contrast theme, or with `/NOSTYLE`, the dark style is not activated (same topic, its
  last part).
- The top-right picture is `WizardSmallImageFile`. Unset, Inno shows its one built-in picture,
  147 px square, which is the owner's disc; the square area is 58, 77, 97, 116, 124, 143 and
  159 px at 100 to 250 per cent; PNG with transparency is accepted, wildcards too, and Setup
  picks the file nearest the area (H topic_setup_wizardsmallimagefile.htm).
- The Finished page is the one page that keeps a picture on its left: `WizardImageFile`, areas
  202x386, 269x515, 336x643, 403x772, 430x824, 498x953 and 534x1022, ratio 164:314
  (H topic_setup_wizardimagefile.htm). The design draws Enfold's mark there on a transparent
  ground and nothing else, so the page is flat like the others. Two lines make that true: with
  a custom image the fill behind it defaults to `window` in light mode
  (H topic_setup_wizardimagebackcolor.htm) and to `#2e3a3f` in dynamic dark mode
  (H topic_setup_wizardimagebackcolordynamicdark.htm); `none` leaves the image transparent.
- The fourteen PNGs are drawn, never committed: `tools/appicon` gains a `-wizard <dir>` flag
  and writes `wizard-small-<n>.png` (`brand.Icon(n)` at each area size; `Icon` draws any size
  from 16 px on a transparent ground, internal/brand/icon.go:91-93) and
  `wizard-large-<w>x<h>.png` (a transparent canvas with the mark about 0.42 of the width,
  centred, its middle at 38 per cent of the height). They are generated and ignored like
  `icon.ico` and `appicon.png` (.gitignore:4-6; build/Taskfile.yml:64-79), which keeps "no
  binary assets in the repository" true (DECISIONS.md:5710-5711). One set serves light and
  dark; `WizardSmallImageFileDynamicDark` and `WizardImageFileDynamicDark` exist if the mark
  reads poorly on the dark page (H topic_setup_wizardstyle.htm).
- `SetupIconFile` is the icon of Setup and of Uninstall; 16, 32, 48, 64 and 256 px are
  recommended (H topic_setup_setupiconfile.htm) and `build/windows/icon.ico` holds them among
  its ten sizes (DECISIONS.md:5703). Its entries are PNG-compressed at every size
  (DECISIONS.md:5707): whether ISCC takes that is UNVERIFIED (U3).
- The default wizard is 120 per cent of the classic size and the font is Segoe UI
  (H topic_setup_wizardsizepercent.htm; WN 6.6.0); both are left alone.

### 3.3 The pages and their words

Texts are [Messages] overrides of `Files/Default.isl` (read at the tag: every ID below exists
there, and `ConfirmUninstall`, `UninstallStatusLabel`, `UninstalledAll` and `UninstalledMost`
take the application's name as `%1`). A message knows `%1`, `%n` for a line break and `%%` for
a per cent sign, and no constants (H topic_messagessection.htm), so a folder's real path can
only come from Setup itself (the Ready page's list) or from [Code].

```
[Messages]
SetupWindowTitle=Enfold Setup
WizardReady=Install Enfold
ReadyLabel1=Setup installs Enfold {#AppVersion} for your Windows account only.
ReadyLabel2a=Click Install to continue. A vault and settings you already have are not changed.
ReadyLabel2b=Click Install to continue. A vault and settings you already have are not changed.
ReadyMemoDir=Program folder:
WizardPreparing=Getting ready
PreparingDesc=Setup checks what Enfold needs before it changes anything.
CannotContinue=Click Close to leave Setup.
InstallingLabel=Please wait while Enfold is installed.
FinishedHeadingLabel=Enfold is installed
FinishedLabel=Enfold is in your Start menu. It lives in the tray, by the clock.
FinishedLabelNoIcons=Enfold is installed. It lives in the tray, by the clock.
ClickFinish=Click Finish to close Setup.
ExitSetupMessage=Setup has not changed anything yet. If you leave now, nothing is
    installed.%n%nLeave Setup?
WindowsVersionNotSupported=Enfold needs 64-bit Windows 10 or later, on an x64 processor.
ConfirmUninstall=Remove %1 from this computer?%n%nYour vault and settings are kept.
WizardUninstalling=Removing Enfold
UninstallStatusLabel=Please wait while %1 is removed.
UninstalledAll=%1 was removed from this computer.%n%nYour vault and settings stay in
    %%LOCALAPPDATA%%\Enfold. Delete that folder yourself if you mean to.
UninstalledMost=%1 was removed, but some items could not be deleted; delete them
    yourself.%n%nYour vault and settings stay in %%LOCALAPPDATA%%\Enfold. Delete that folder
    yourself if you mean to.
```

(An indented line continues the line above it: in the script each message is one line, with
one space where the break is. The window title is written out because, with the Welcome page
off, `%1` is `AppVerName`, "Enfold 0.1.0", not the name: H topic_setup_appvername.htm.
`WindowsVersionNotSupported` is the one message Setup shows both for a wrong architecture and
for an old Windows: SRC Setup.MainFunc.pas:3621-3632.)

**Page 1, Install Enfold** (Inno's Ready page; first because the Welcome page is off by default,
H topic_setup_disablewelcomepage.htm, and the directory and Start-menu pages are disabled). The
box is Inno's own list of settings, filled by `AlwaysShowDirOnReadyPage=yes`
(H topic_setup_alwaysshowdironreadypage.htm) and the `UpdateReadyMemo` event (H
topic_scriptevents.htm), so the folder is expanded by Setup:

```
+------------------------------------------------------------------------+
| Enfold Setup                                                 _  []  X  |
+------------------------------------------------------------------------+
| Install Enfold                                                 [mark]  |
|   Setup installs Enfold 0.1.0 for your Windows account only.           |
|                                                                        |
|   Click Install to continue. A vault and settings you already have     |
|   are not changed.                                                     |
|   +----------------------------------------------------------------+   |
|   | Program folder:                                                |   |
|   |       C:\Users\Jane Doe\AppData\Local\Programs\Enfold          |   |
|   |                                                                |   |
|   | Also set up:                                                   |   |
|   |       A Start menu shortcut                                    |   |
|   |       .efd archives open with Enfold                           |   |
|   +----------------------------------------------------------------+   |
|                                              [ Install ]  [ Cancel ]   |
+------------------------------------------------------------------------+
```

When the runtime is absent the list gains a third block, so the permission is no surprise:

```
    Installed first:
          Microsoft Edge WebView2 Runtime, by Microsoft's installer
          Windows may ask for permission
```

Cancel asks "Setup has not changed anything yet. If you leave now, nothing is installed. /
Leave Setup?" (Inno's Exit Setup box, S31).

**While Setup prepares.** With a `PrepareToInstall` function in the script, Setup itself shows
its Preparing page while the function runs, with Back and Next hidden and Cancel greyed (SRC
Setup.WizardForm.pas:1766-1775, 1916-1920). When the runtime is present and Enfold is not
running this page ("Getting ready") is gone in a blink. While Microsoft's installer runs, [Code]
writes the page's own three labels:

```
| Installing the WebView2 Runtime                                [mark]  |
|   Microsoft's installer shows its progress in its own window.          |
|                                                                        |
|   Enfold needs the Microsoft Edge WebView2 Runtime. Setup goes on      |
|   when Microsoft's installer has finished.                             |
|                                                           ( Cancel )   |
```

No progress bar of Enfold's stands on it: a bar left standing read as a hang
(DECISIONS.md:4336-4338), and the progress is in Microsoft's window (APP.md:6317-6321). The
question of S10 is a message box over this page, Yes / No, its words unchanged.

**The stop: Enfold was not installed.** `PrepareToInstall` returns the reason; Setup stays on
the Preparing page before its first step and shows the text beside its error icon, followed by
the `CannotContinue` message (SRC Setup.WizardForm.pas:1932-1940). [Code] sets the title and
the line under it, hides Back and the greyed Next, and names the last button *Close*:

```
| Enfold was not installed                                       [mark]  |
|   Nothing was installed on this computer.                              |
|                                                                        |
|   (x) Enfold needs the Microsoft Edge WebView2 Runtime, and it was     |
|       not installed: you chose not to install it.                      |
|                                                                        |
|       Install the runtime from                                         |
|       https://developer.microsoft.com/microsoft-edge/webview2/         |
|       and run this installer again.                                    |
|                                                                        |
|       Click Close to leave Setup.                                      |
|                                                            [ Close ]   |
```

The six bodies are today's words (project.nsi:526-542); "Nothing was ... on this computer."
moves from the end of the text to the line under the title:

- No was chosen: as drawn above.
- The elevated run never started: "Enfold needs the Microsoft Edge WebView2 Runtime, and it was
  not installed: Windows did not allow Microsoft's installer to run (the permission was
  declined). // The runtime is installed for the whole machine, so an administrator installs it
  once from / https://developer.microsoft.com/microsoft-edge/webview2/ / and after that any
  account can install Enfold." Line: "Nothing was installed on this computer."
- Microsoft's installer ran and the runtime is still absent: "...: Microsoft's installer
  reported code 0x80040719." when the elevated run's code is known and not zero; "...:
  Microsoft's installer reported code 0x80040719 when run as you." when only the run as the
  user has one; "...: Microsoft's installer did not install it." otherwise; then "Install the
  runtime from / <address> / and run this installer again." Same line.
- Enfold running and Cancel chosen: "Enfold is running, and Cancel was chosen. // Quit Enfold
  from the tray icon, then run this installer again." Line: "Nothing was changed on this
  computer."
- Access denied: "Enfold's folder cannot be written: / <folder> // Check the permissions on
  that folder, then run this installer again." Same line.
- Another error: "Enfold's folder cannot be written (Windows error N): / <folder> // Check the
  permissions on that folder, then run this installer again." Same line.

Close leaves without the "Leave Setup?" box, and Setup exits with code 7 (SRC
Setup.MainForm.pas:429-433; H topic_setupexitcodes.htm).

**Installing.**

```
| Installing                                                     [mark]  |
|   Please wait while Enfold is installed.                               |
|                                                                        |
|   Extracting files...                                                  |
|   C:\Users\Jane Doe\AppData\Local\Programs\Enfold\enfold.exe           |
|   [==========================                                    ]     |
|                                                           ( Cancel )   |
```

**Finished.**

```
+------------------------------------------------------------------------+
|              |  Enfold is installed                                    |
|              |                                                         |
|    [mark]    |  Enfold is in your Start menu. It lives in the tray,    |
|              |  by the clock.                                          |
|              |                                                         |
|              |  Click Finish to close Setup.                           |
|              |                                                         |
|              |  [x] Run Enfold                                         |
|                                                           [ Finish ]   |
+------------------------------------------------------------------------+
```

**The uninstaller** has no wizard: a confirmation box, a progress form and a last box (SRC
Setup.Uninstall.pas:692-696, 719, 764-767).

1. "Remove Enfold from this computer? / Your vault and settings are kept." Yes / No, No the
   default. NSIS asked nothing here.
2. If Enfold is running: "Enfold is running. Quit it from the tray icon, then Retry." Retry /
   Cancel, as today. Cancel, or a folder that cannot be written, ends on one box: "Enfold was
   not removed. // Enfold is running, and Cancel was chosen. // Quit Enfold from the tray icon,
   then run the uninstaller again. // Nothing was removed from this computer." (the denied and
   other-error bodies as project.nsi:581-583).
3. The progress form, with the mark: "Removing Enfold / Please wait while Enfold is removed."
4. "Enfold was removed from this computer. / Your vault and settings stay in
   %LOCALAPPDATA%\Enfold. Delete that folder yourself if you mean to." OK.

### 3.4 The table of behaviours

"today" is where NSIS does it; the notes under the table carry the citations for Inno Setup.

| S | today | Inno Setup | verdict |
|---|---|---|---|
| S1 | project.nsi:46-48 | `PrivilegesRequired=lowest`, no override directive | same |
| S2 | project.nsi:447-448 | `DefaultDirName`, `DisableDirPage=yes` | same |
| S3 | project.nsi:636 | one [Icons] entry in `{userprograms}` | same |
| S4 | project.nsi:400-412 | Ready, Installing, Finished; [Run] `postinstall` | differs: page 1 |
| S5 | wails_tools.nsh:111,123 | [Files]; `unins000.exe` and `unins000.dat` | differs: names |
| S6 | wails_tools.nsh:125-136 | `AppId`, `AppVersion`, `AppPublisher` | differs: key name |
| S7 | project.nsi:89-103 | `RegQueryStringValue` on HKLM32, then HKCU64 | same |
| S8 | project.nsi:175-191 | `Exec` in `PrepareToInstall`; code to the log | differs: no list |
| S9 | project.nsi:168-173 | `RegQueryStringValue` on HKLM32, `path` | same |
| S10 | project.nsi:199 | `MsgBox`, `mbConfirmation`, `MB_YESNO` | same |
| S11 | project.nsi:206-213 | `ShellExec('runas', ...)` | same, code now known |
| S12 | project.nsi:522-552 | `PrepareToInstall` returns the reason | differs: shape |
| S13 | project.nsi:273-290 | `CreateFileW` from [Code], `MsgBox` Retry / Cancel | same |
| S14 | project.nsi:292-301 | `DLLGetLastError` 5 against 32 | same |
| S15 | project.nsi:611-628 | the stop comes before Setup's first step | same, code 7 |
| S16 | project.nsi:593-606 | same `AppId`; `ignoreversion` | same |
| S17 | project.nsi:324-337 | [Registry], HKCU, 64-bit mode | same |
| S18 | project.nsi:325-328 | [Code] at `ssPostInstall` | same |
| S19 | project.nsi:646, 675 | `ChangesAssociations=yes` | same |
| S20 | wails_tools.nsh:259-262 | nothing of the kind in the script | same |
| S21 | project.nsi:665-668 | [Code] at `usAppMutexCheck`, then `Abort` | differs: a box |
| S22 | project.nsi:345-366 | [Code] at `usUninstall` | same |
| S23 | project.nsi:678-703 | the uninstall log; one [UninstallDelete] | same, and safer |
| S24 | project.nsi:680-686 | one fixed path, nothing else | same |
| S25 | project.nsi:416-434 | `UninstalledAll` | differs: box, path |
| S26 | project.nsi:691-703 | log; [Dirs] `{app}` `uninsalwaysuninstall` | same |
| S27 | wails_tools.nsh:66-106 | `ArchitecturesAllowed=x64os`, `MinVersion=10.0` | differs: words |
| S28 | project.nsi:446 | `OutputDir`, `OutputBaseFilename` | same |
| S29 | project.nsi:369-385 | `VersionInfo*`, `SetupIconFile` | same |
| S30 | APP.md:6352-6353 | not offered; no stop can be skipped | same |
| S31 | project.nsi:388 | Inno's Exit Setup box | same |
| S32 | project.nsi:596-605 | `AppModifyPath`, a custom page before Ready | same room |

Notes, by row:

- S1. With `lowest` Setup never asks to be run as an administrator, not even for a member of
  the Administrators group, and always installs in its non administrative mode (H
  topic_setup_privilegesrequired.htm); in the source the elevated respawn is skipped for
  `prLowest` (SRC Setup.MainFunc.pas:3442-3444). `PrivilegesRequiredOverridesAllowed` is blank
  by default, so `/ALLUSERS` has no effect (H
  topic_setup_privilegesrequiredoverridesallowed.htm, H topic_setupcmdline.htm), and
  `UsePreviousPrivileges` counts for nothing without the dialog override (H
  topic_setup_usepreviousprivileges.htm). In that mode the uninstall entry and `HKA` are HKCU
  (H topic_admininstallmode.htm).
- S2. `{localappdata}` is the user's local, non-roaming Application Data folder (H
  topic_consts.htm), the same root as `$LOCALAPPDATA`. `UsePreviousAppDir=no` keeps the folder
  fixed (H topic_setup_usepreviousappdir.htm). `/DIR=` can still move it, as NSIS's `/D=`
  can; neither is advertised, and the uninstaller removes only what Setup wrote there.
- S4. A [Run] entry with `postinstall` is a checkbox on the last page, ticked unless
  `unchecked` is given; `nowait` and `skipifsilent` are as named (H topic_runsection.htm).
- S5, S6. The uninstaller's files are `unins*.*` in `{app}` (H
  topic_setup_uninstallfilesdir.htm). The key is the `AppId` with `_is1` appended (H
  topic_setup_appid.htm): `com.dreamxwarden01.enfold_is1`, never NSIS's `dreamxwarden01Enfold`.
  Setup writes DisplayName, DisplayIcon, UninstallString, QuietUninstallString (`/SILENT`),
  DisplayVersion, Publisher, NoModify, NoRepair, InstallDate, InstallLocation and its own
  "Inno Setup: ..." values (SRC Setup.Install.pas:274-332, 358); it deletes and rewrites the
  key on every run with no version check (:248-262).
- S7, S9. `HKLM32` and `HKCU64` are script constants (SRC Compiler.ScriptFunc.pas:301-324).
  `HKLM32\SOFTWARE\Microsoft\EdgeUpdate` is the WOW6432Node key project.nsi names by hand.
- S8. `Exec` with `ewWaitUntilTerminated` returns the exit code (H topic_isxfunc_exec.htm).
  Inno has no details list: the code goes to Setup's log, written only with `/LOG` (H
  topic_setupcmdline.htm), and into the stop's text when it matters.
- S10, S13. `mbConfirmation` is the question icon and `mbError` the exclamation icon, the two
  NSIS uses (SRC Shared.CommonFunc.Vcl.pas:441-442; project.nsi:199, 287).
- S11. `ShellExec` calls ShellExecuteEx with the verb; failure returns False with
  GetLastError, success waits and reads the process's exit code (SRC
  Setup.InstFunc.pas:732-764; H topic_isxfunc_shellexec.htm states the False case only). So a
  declined prompt should be False with 1223: UNVERIFIED (U1).
- S12, S15. A non-empty string returned by `PrepareToInstall` makes Setup stop on its
  Preparing page and show the string as the error (H topic_scriptevents.htm).
  The function runs before `ssInstall`; before it the script writes only into `{tmp}`, Setup's
  own temporary folder, deleted when Setup exits (H topic_consts.htm).
- S13, S14. A DLL function is declared with `external '<name>@<dll> stdcall'` (H
  topic_scriptdll.htm) and `DLLGetLastError` returns the error code as it stood just after the
  script's last DLL call (H topic_isxfunc_dllgetlasterror.htm). `CloseApplications=no` keeps Restart
  Manager from offering to close Enfold (H topic_setup_closeapplications.htm).
- S16. An existing file with the same version number is kept, and a newer one too, unless
  `ignoreversion` is given (H topic_filessection.htm, Remarks). Enfold's builds share
  one version for months, so without the flag an upgrade would silently keep the old program.
- S17. In 64-bit install mode [Registry] and the `Reg*` functions use the 64-bit view (H
  topic_32vs64bitinstalls.htm; H topic_registrysection.htm). A quotation mark inside a quoted
  value is written twice (H topic_params.htm).
- S19. Setup calls `SHChangeNotify(SHCNE_ASSOCCHANGED)` after `ssPostInstall` (SRC
  Setup.MainForm.pas:241-246) and Uninstall calls it after its log (SRC
  Setup.UninstallLog.pas:1129-1130); H topic_setup_changesassociations.htm.
- S21. Uninstall calls `InitializeUninstall`, then asks its confirmation, then runs
  `usAppMutexCheck`, then shows the progress form and runs `usUninstall` (SRC
  Setup.Uninstall.pas:680, 692-696, 698, 719-721). `Abort` ends Uninstall from
  `usAppMutexCheck` (H topic_isxfunc_abort.htm); the exit code then stays 1, as it starts (:44).
- S23, S24. [UninstallDelete] entries are the uninstaller's last step;
  `filesandordirs` deletes a named directory with what is in it (H
  topic_uninstalldeletesection.htm). Inno's tree delete does not descend into a directory
  that is a junction or a link (SRC Setup.InstFunc.pas:253-254).
- S25. The progress form is freed before `usPostUninstall` and before the last box (SRC
  Setup.Uninstall.pas:760-767), and the box's only argument is the application's name: there
  is nowhere in Inno's own flow to put an expanded path (section 8 lists the ways round).
- S26. Setup records a directory for removal only when it creates it (SRC
  Setup.Install.pas:395-397), so a folder that existed before, as on the owner's host, would
  be left empty; `uninsalwaysuninstall` removes it, when it is empty, all the same (H
  topic_dirssection.htm). The uninstaller runs from a copy in a temporary folder (SRC
  Setup.Uninstall.pas:384-396).
- S27. `x64os` matches x64 Windows itself and nothing emulating it (H topic_archidentifiers.htm), as
  `IsNativeAMD64` does; `x64compatible` would admit Arm64 Windows 11. `MinVersion` takes
  `major.minor` (H topic_setup_minversion.htm).
- S29. `VersionInfoVersion` takes up to four numbers, missing ones are zeros;
  `VersionInfoDescription` would default to "Enfold Setup"; the textual product version
  defaults to `AppVersion` (H topic_setup_versioninfoversion.htm,
  topic_setup_versioninfodescription.htm, topic_setup_versioninfoproducttextversion.htm).
- S30. See 3.8, "Silent switches".
- S32. With `AppModifyPath` set Setup writes `ModifyPath` instead of `NoModify` (SRC
  Setup.Install.pas:326-330); `CreateCustomPage` adds the page (H
  topic_isxfunc_createcustompage.htm).

### 3.5 The script, section by section

`build/windows/inno/enfold.iss`. Paths are relative to the script's folder, where the
bootstrapper and the wizard images are generated. In the [Registry] section below an indented
line continues the entry above it; in the script each entry is one line.

```
; Enfold's installer (docs/APP.md 14). Inno Setup 7.1.1; built by `wails3 task package`.
#if Ver < EncodeVer(7, 1, 1)
  #error Inno Setup 7.1.1 or later is required
#endif
#ifndef ExeSource
  #define ExeSource "..\..\..\bin\enfold.exe"
#endif
#define AppVersion GetStringFileInfo(ExeSource, "ProductVersion")
#if AppVersion == ""
  #error bin\enfold.exe carries no ProductVersion: build the application first
#endif

[Setup]
AppId=com.dreamxwarden01.enfold
AppName=Enfold
AppVersion={#AppVersion}
AppVerName=Enfold {#AppVersion}
AppPublisher=dreamxwarden01
AppCopyright=(c) 2026, dreamxwarden01
UninstallDisplayName=Enfold
UninstallDisplayIcon={app}\enfold.exe
PrivilegesRequired=lowest
DefaultDirName={localappdata}\Programs\Enfold
UsePreviousAppDir=no
DisableDirPage=yes
DisableProgramGroupPage=yes
AlwaysShowDirOnReadyPage=yes
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
MinVersion=10.0
CloseApplications=no
AllowCancelDuringInstall=no
ChangesAssociations=yes
RedirectionGuard=no
WizardStyle=modern dynamic
WizardSmallImageFile=wizard-small-*.png
WizardImageFile=wizard-large-*.png
WizardImageBackColor=none
WizardImageBackColorDynamicDark=none
SetupIconFile=..\icon.ico
OutputDir=..\..\..\bin
OutputBaseFilename=enfold-amd64-installer
VersionInfoVersion={#AppVersion}
VersionInfoDescription=Enfold Installer
; No SignTool: 1.0 is unsigned (docs/SCOPE.md, ruled 2026-09-13).

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Messages]
; section 3.3

[Dirs]
Name: "{app}"; Flags: uninsalwaysuninstall

[Files]
Source: "MicrosoftEdgeWebview2Setup.exe"; Flags: dontcopy notimestamp
Source: "{#ExeSource}"; DestDir: "{app}"; DestName: "enfold.exe"; Flags: ignoreversion notimestamp
Source: "..\icon.ico"; DestDir: "{app}"; Flags: ignoreversion notimestamp

[Icons]
Name: "{userprograms}\Enfold"; Filename: "{app}\enfold.exe"

[Registry]
Root: HKCU; Subkey: "Software\Classes\Enfold.efd"; ValueType: string; ValueName: "";
    ValueData: "Enfold archive"; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Classes\Enfold.efd\DefaultIcon"; ValueType: string;
    ValueName: ""; ValueData: """{app}\icon.ico"",0"
Root: HKCU; Subkey: "Software\Classes\Enfold.efd\shell"; ValueType: string; ValueName: "";
    ValueData: "open"
Root: HKCU; Subkey: "Software\Classes\Enfold.efd\shell\open"; ValueType: string;
    ValueName: ""; ValueData: "Open with Enfold"
Root: HKCU; Subkey: "Software\Classes\Enfold.efd\shell\open\command"; ValueType: string;
    ValueName: ""; ValueData: """{app}\enfold.exe"" ""%1"""
; .efd itself belongs to [Code]: its backup and its return (S18, S22).

[Run]
Filename: "{app}\enfold.exe"; Description: "Run Enfold"; Flags: postinstall nowait skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\Enfold\WebView2"
```

Why each line that is not obvious:

- `#if Ver ...`: `Ver` and `EncodeVer` are preprocessor names (H topic_predefinedvars.htm, H
  topic_funcs.htm); the script uses types that exist from 7.0.0 (`NativeInt`, WN 7.0.0-beta)
  and was read against 7.1.1.
- `AppVersion` is the executable's own ProductVersion (`GetStringFileInfo`, H
  topic_funcs.htm), which is `build/windows/info.json:7`, which
  `common:update:build-assets` writes from `build/config.yml:13`: the chain that fed
  `INFO_PRODUCTVERSION` (wails_tools.nsh:16-18), one link shorter.
- `AllowCancelDuringInstall=no`: NSIS cannot be cancelled while it writes either, and Inno
  answers a cancel there by rolling the install back, which on an upgrade would take the
  program files written so far (H topic_setup_allowcancelduringinstall.htm; H
  topic_installorder.htm; U8).
- `RedirectionGuard=no`: by default Setup turns on, for its own process, a Windows mitigation
  that blocks junctions and links made by unprivileged users, and the processes Setup starts
  inherit it. The release notes of 7.1.1 took that inheritance away for programs started as
  the original user, except where Setup needed no elevation, as with `lowest`: there "the
  RedirectionGuard mitigation is still inherited" (WN 7.1.1). The help adds that an application
  can be affected, naming files in a OneDrive Personal Vault, and that only the instances
  Setup or Uninstall starts are (H topic_setup_redirectionguard.htm).
  So the Enfold started by *Run Enfold* would refuse archives behind a user's own junction
  until it is quit, and Microsoft's bootstrapper would run under it too. The mitigation guards
  an elevated installer against an unprivileged user; this Setup is never elevated and the
  same-user attacker is accepted (APP.md:6306-6308), so it protects nothing here. It is Inno's
  mitigation for Setup's own process, not a control of Enfold's.
- No `SolidCompression`: with it, extracting the bootstrapper means decompressing every file
  listed before it (H topic_isxfunc_extracttemporaryfile.htm); three unrelated files gain
  nothing from it. The bootstrapper is listed first all the same. `Compression` stays at its
  default, `lzma2/max` (H topic_setup_compression.htm).
- `notimestamp` keeps the source files' times out of the installer (H topic_filessection.htm;
  WN 6.6.1), toward SCOPE's "stripped and reproducible" (docs/SCOPE.md:251).
- `{userprograms}` is the Programs folder of the user's Start menu (H topic_consts.htm),
  where `$SMPROGRAMS` points today, so `Enfold.lnk` is replaced, not doubled.
- [UninstallDelete] is one fixed path under the user's own `%LOCALAPPDATA%`, the profile
  main_windows.go creates (main_windows.go:186, 319-333), exactly project.nsi:686: no wildcard,
  never `{app}`, which is what the help warns against (H topic_uninstalldeletesection.htm).

### 3.6 [Code], in pseudo-code

```
const
  WV2Client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WV2Url    = 'https://developer.microsoft.com/microsoft-edge/webview2/';
  WV2Setup  = 'MicrosoftEdgeWebview2Setup.exe';
  EfdKey    = 'Software\Classes\.efd';
  NsisKey   = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\dreamxwarden01Enfold';
  CRLF      = #13#10;
  Para      = #13#10#13#10;
  Needs     = 'Enfold needs the Microsoft Edge WebView2 Runtime, and it was not installed: ';
  Fix       = 'Install the runtime from' + CRLF + WV2Url + CRLF + 'and run this installer again.';
var
  RuntimeMissing: Boolean;   { set once in InitializeWizard, for the Ready page's list }
  Stopped: Boolean;          { PrepareToInstall returned a reason }
  NothingLine: String;       { the stop page's line under its title }

function CreateFile(Name: String; Access, Share: Cardinal; Security: NativeInt;
  Creation, Flags: Cardinal; Template: NativeInt): NativeInt;
  external 'CreateFileW@kernel32.dll stdcall';
function CloseHandle(Handle: NativeInt): Boolean;
  external 'CloseHandle@kernel32.dll stdcall';
```

(The declaration is the one a published Wails v3 script compiles with Inno Setup 7:
`https://raw.githubusercontent.com/sean2077/pairroom/main/desktop/build/windows/inno/PairRoom.iss`
lines 86-90.)

- `RuntimePresent: Boolean` (S7). `pv` from `HKLM32`, `SOFTWARE\Microsoft\EdgeUpdate\Clients\`
  + WV2Client, else from `HKCU64`, `Software\Microsoft\EdgeUpdate\Clients\` + WV2Client; True
  when the value is neither empty nor `0.0.0.0`.
- `EdgeMachineUpdater: Boolean` (S9). `path` under `HKLM32`,
  `SOFTWARE\Microsoft\EdgeUpdate`, not empty.
- `Hex(Code: Integer): String`. `Format('0x%.8x', [Code])`, so that `0x80040719` reads as
  Microsoft writes it (project.nsi:184-190). U2.
- `WriteTest(var Err: Integer): Boolean` (S13, S14). True when `{app}\enfold.exe` does not
  exist. Else `CreateFile(path, $40000000, 7, 0, 3, $80, 0)`: GENERIC_WRITE, every share mode,
  OPEN_EXISTING, the call of project.nsi:279, which neither creates nor truncates. A handle
  other than -1 is closed and True; else `Err := DLLGetLastError` and False.
- `RunningCheck(ForUninstall: Boolean): String`. Empty to go on, else the stop's body.

  ```
  repeat
    if WriteTest(Err) then return ''
    if Err <> 32 then break
    if MsgBox('Enfold is running. Quit it from the tray icon, then Retry.',
              mbError, MB_RETRYCANCEL) <> IDRETRY then
      return 'Enfold is running, and Cancel was chosen.' + Para +
             'Quit Enfold from the tray icon, then run ' + <this installer | the uninstaller>
             + ' again.'
  until False
  return 'Enfold''s folder cannot be written' + <'' | ' (Windows error N)'> + ':' + CRLF
         + {app} + Para + 'Check the permissions on that folder, then run ' + <...> + ' again.'
  ```

- `ShowStep(Title, Line, Body: String)`. Sets `WizardForm.PageNameLabel`, `PageDescriptionLabel`
  and `PreparingLabel` (made visible, its height adjusted with `WizardForm.AdjustLabelHeight`);
  all are script properties of the wizard form (H topic_scriptclasses.htm).
- `InstallRuntime: String` (S8 to S12). Empty when the runtime is present or was installed.

  ```
  if RuntimePresent then return ''
  ShowStep('Installing the WebView2 Runtime', <line>, <body>)      { 3.3 }
  ExtractTemporaryFile(WV2Setup);  Setup := {tmp}\WV2Setup
  UserCode := ''
  if EdgeMachineUpdater then
    Log('Edge''s machine-level updater is present: the run as the user is skipped')
  else begin
    if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, rc)
      then UserCode := Hex(rc)       { and Log it }
      else Log('WebView2 bootstrapper (as user) did not start')
    if RuntimePresent then return ''
  end
  if MsgBox(<the question of S10, its em dash written #$2014>,
            mbConfirmation, MB_YESNO) <> IDYES then
    return Needs + 'you chose not to install it.' + Para + Fix
  if not ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL,
                   ewWaitUntilTerminated, rc) then
    return Needs + 'Windows did not allow Microsoft''s installer to run (the permission was'
           + ' declined).' + Para + <the administrator sentence of 3.3>
  Log('WebView2 bootstrapper (elevated) exit code: ' + Hex(rc))
  if RuntimePresent then return ''
  if rc is none of 0, 259, -1 then
    return Needs + 'Microsoft''s installer reported code ' + Hex(rc) + '.' + Para + Fix
  if UserCode <> '' then
    return Needs + 'Microsoft''s installer reported code ' + UserCode + ' when run as you.'
           + Para + Fix
  return Needs + 'Microsoft''s installer did not install it.' + Para + Fix
  ```

  Both runs are without `/silent`, so Microsoft's window shows (DECISIONS.md:4343-4349). 259
  and -1 are what the source leaves in the code when no process handle or no exit code was to
  be had (SRC Setup.InstFunc.pas:760, 643). The elevation is this one call,
  reached only with the runtime absent twice over and a Yes just given.
- `PrepareToInstall(var NeedsRestart: Boolean): String`.

  ```
  NothingLine := 'Nothing was installed on this computer.'
  Result := InstallRuntime
  if Result = '' then begin
    ShowStep(<the neutral title, line and no body>)
    NothingLine := 'Nothing was changed on this computer.'
    Result := RunningCheck(False)       { last before the files: project.nsi:621-624 }
  end
  Stopped := Result <> ''
  ```

- `InitializeWizard`. `RuntimeMissing := not RuntimePresent` (two registry reads).
- `UpdateReadyMemo(Space, NewLine, ..., MemoDirInfo, ...): String`. `MemoDirInfo`, a blank line,
  "Also set up:" and its two lines, and when `RuntimeMissing` the "Installed first:" block.
- `CurPageChanged(CurPageID: Integer)`. Setup calls it for the Preparing page before
  `PrepareToInstall` runs and again when it stops there (SRC Setup.WizardForm.pas:1768,
  2606-2640, 2320-2323), so it acts only on the second:

  ```
  if (CurPageID = wpPreparing) and Stopped then begin
    WizardForm.PageNameLabel.Caption := 'Enfold was not installed'
    WizardForm.PageDescriptionLabel.Caption := NothingLine
    WizardForm.BackButton.Visible := False     { Setup shows Back here: :2240 }
    WizardForm.NextButton.Visible := False     { and a greyed Next: :2241, 2244 }
    WizardForm.CancelButton.Caption := 'Close'
  end
  ```

  Nothing is needed for the confirmation: on a stopped Preparing page Setup closes without
  asking (SRC Setup.MainForm.pas:429).
- `Associate` (S18), from `CurStepChanged(ssPostInstall)`, which comes after the files, the
  uninstall entry and the saved log (SRC Setup.MainForm.pas:225-241) and before Setup tells the
  shell (:243-246):

  ```
  Old := ''
  RegQueryStringValue(HKCU64, EfdKey, '', Old)
  if Old <> 'Enfold.efd' then RegWriteStringValue(HKCU64, EfdKey, 'Enfold.efd_backup', Old)
  RegWriteStringValue(HKCU64, EfdKey, '', 'Enfold.efd')
  ```

  It is project.nsi:325-330 line for line, with the same value name, so the backup an NSIS
  install wrote carries over, and a second run finds `Enfold.efd` and writes no backup.
- `TakeOverNsisInstall` (question 3), after `Associate`:

  ```
  if RegQueryStringValue(HKCU64, NsisKey, 'UninstallString', S)
     and (CompareText(S, '"' + {app} + '\uninstall.exe"') = 0) then begin
    DeleteFile({app}\uninstall.exe)
    RegDeleteKeyIncludingSubkeys(HKCU64, NsisKey)
  end
  ```

  One named file and one named key, and only when the NSIS entry points at this very folder
  (what wails_tools.nsh:131 writes).
- `CurUninstallStepChanged(Step)`.

  ```
  usAppMutexCheck:                    { after the confirmation, before anything is removed }
    T := RunningCheck(True)
    if T <> '' then begin
      MsgBox('Enfold was not removed.' + Para + T + Para +
             'Nothing was removed from this computer.', mbError, MB_OK)
      Abort
    end
  usUninstall:                        { S22: project.nsi:346-362 line for line }
    if RegQueryStringValue(HKCU64, EfdKey, '', Cur) and (Cur = 'Enfold.efd') then
      if not RegQueryStringValue(HKCU64, EfdKey, 'Enfold.efd_backup', B)
         or (B = '') or (B = 'Enfold.efd')
        then RegDeleteValue(HKCU64, EfdKey, '')
        else RegWriteStringValue(HKCU64, EfdKey, '', B)
    RegDeleteValue(HKCU64, EfdKey, 'Enfold.efd_backup')
    RegDeleteKeyIfEmpty(HKCU64, EfdKey)
  ```

  The class key goes with the log (`uninsdeletekey`). The functions named exist in 7.1.1 (SRC
  Setup.ScriptFunc.pas:538-554, 584, 660).

About 150 lines of [Code] and 80 of sections, with comments in project.nsi's manner.

### 3.7 The build chain

`build/windows/Taskfile.yml`, in place of lines 97-138 (`build`, `generate:syso`, `run` and
`sign` unchanged; `sign:installer`, lines 158-172, repointed at
`bin/enfold-amd64-installer.exe`, which its path never was):

```
  package:
    summary: Packages the application as an Inno Setup installer (the only installer)
    cmds:
      - task: create:inno:installer

  create:inno:installer:
    summary: Creates bin/enfold-amd64-installer.exe with Inno Setup 7.1.1
    dir: build/windows/inno
    deps:
      - task: build
    preconditions:
      - sh: 'command -v "{{.ISCC}}"'
        msg: "ISCC.exe not found: put Inno Setup 7.1.1's folder on PATH, or pass ISCC=<path>."
    cmds:
      - wails3 generate webview2bootstrapper -dir "{{.ROOT_DIR}}/build/windows/inno"
      - '"{{.ISCC}}" -q "-dExeSource={{.ROOT_DIR}}\{{.BIN_DIR}}\{{.APP_NAME}}.exe" enfold.iss'
    vars:
      ISCC: '{{.ISCC | default "ISCC.exe"}}'
```

- ISCC takes `-q` (quiet) and `-d<name>=<value>` (a preprocessor define); it exits 0 on
  success, 1 on bad parameters, 2 when the compile failed (H topic_compilercmdline.htm, H
  topic_isppcc.htm). The dash forms are used so that no shell takes `/D...` for a path.
- The wizard images come from `common:generate:icons` (build/Taskfile.yml:64-79), which `build`
  already depends on (build/windows/Taskfile.yml:46): its command gains `-wizard
  build/windows/inno` and its `generates:` list the PNGs.
- The bootstrapper is copied out of the Wails CLI module when absent, as today
  (build/windows/Taskfile.yml:128): nothing is downloaded at build time.
- ISCC is found on PATH or through `ISCC`, as makensis is found on PATH today (README.md:39).
  The compiler is installed once by the owner: `winget install --id JRSoftware.InnoSetup.7
  --version 7.1.1 --exact --scope user` (the 7.1.1 manifest offers a user scope, so no
  elevation: `github.com/microsoft/winget-pkgs`, manifests/j/JRSoftware/InnoSetup/7/7.1.1), or
  the site's installer. Its licence allows any use; non-commercial users are not asked to buy
  (`https://jrsoftware.org/files/is/license.txt`, `https://jrsoftware.org/isorder.php`).
- `.gitignore`: line 3 names the bootstrapper under `inno` (`*.exe`, line 8, covers it too),
  and a new line ignores `/build/windows/inno/wizard-*.png`.
- `wails3 task common:update:build-assets` will write `build/windows/nsis/wails_tools.nsh`
  again, since the template is in the module's updatable tree (seen in the module cache,
  `updatable_build_assets/windows/nsis/wails_tools.nsh.tmpl`); the task's comment
  (build/Taskfile.yml:91-100) gains "delete windows/nsis again", as it says for darwin, ios
  and linux. `build/config.yml`'s `fileAssociations` (55-59) then feeds no build file and
  stays the declaration the script's five [Registry] lines must match, a two-place constant
  already (project.nsi:64-70).
- End to end: go mod tidy, the frontend, the icons and wizard images, the syso, `go build
  -tags production`, the bootstrapper copy, ISCC, `bin/enfold-amd64-installer.exe`.

### 3.8 Where an installer can do harm

- **What elevates.** Setup never: 3.4, S1. The one elevation is `ShellExec('runas')` on
  Microsoft's bootstrapper, after the runtime was found absent, after the run as the user
  (unless skipped) left it absent, and after a Yes (3.6). One thing is new: when Setup itself is
  started elevated ("Run as administrator"), Inno marks the install so that its uninstaller
  asks for elevation (H topic_admininstallmode.htm, last note; SRC Setup.Install.pas:2768-2769;
  SRC Setup.Uninstall.pas:373-381). A double-click never does this. Listed in section 4.
- **What the uninstaller deletes.** What Setup's log holds: the two files, its own two, the
  shortcut, the `Enfold.efd` class, the entry, and `{app}` if it is empty. One
  [UninstallDelete] path, `%LOCALAPPDATA%\Enfold\WebView2`. Two values and perhaps the empty
  key under `.efd`. Nothing else: the vault, `settings.json`, the log and `%TEMP%\Enfold` are
  in no section and no code path, and a file the user put in the program folder stays, where
  `RMDir /r` took it (project.nsi:703).
- **The backup on an upgrade.** `Associate` writes the backup only when the default is not
  `Enfold.efd`; the uninstaller restores only while it is. The record's finding
  (DECISIONS.md:4237-4240) is the code's first line.
- **A running instance.** The write test stands last in `PrepareToInstall` and first in the
  removal. Enfold started in the instant between test and copy meets Inno's own file error
  with Try again, as NSIS's File would.
- **A downgrade, and the same version again.** `ignoreversion`; the entry is rewritten with
  whatever version the installer carries; no refusal (S16).
- **HKLM and Program Files.** Nothing is written there: the folder is under
  `{localappdata}`, every [Registry] root is HKCU, the entry is HKCU in this mode; HKLM is
  only read, for the runtime.
- **Silent switches.** `/SILENT` and `/VERYSILENT` exist in every Inno Setup and cannot be
  turned off; they are not offered (S30). No stop can be skipped with them: the two questions
  are `MsgBox`, which `/SUPPRESSMSGBOXES` does not suppress (the switch's own list of what it
  leaves alone ends with the boxes of `MsgBox`, H topic_setupcmdline.htm), so nothing
  is elevated without a visible Yes and nothing is replaced under a running Enfold; and a
  reason returned by `PrepareToInstall` ends a silent Setup with a box and code 7 (SRC
  Setup.WizardForm.pas:3083-3094). *Run Enfold* is skipped (`skipifsilent`).
- **The bootstrapper's place.** `{tmp}` is under the user's own TEMP, as `$PLUGINSDIR` is
  today; whoever can swap the file there is the same user, whom the design accepts.

## 4. What the user sees that differs

1. The first page is *Install Enfold*, with the program folder in a box and *Install*, not a
   Welcome page with a tall picture and *Next*.
2. No details list. While Microsoft's installer runs, the wizard's page says so; the exit
   codes go to Setup's log and, on a failure, into the stop's text.
3. The stop is a page with a header, an error icon and one *Close*, not the finish page's
   full-height text. Its words are today's, the "Nothing was ..." sentence under the title.
4. A failed elevated run now shows its own code; NSIS could not read it (APP.md:6343-6345).
5. Finished says "Enfold is installed", with the mark on the left and no banner.
6. The wizard, the uninstaller and their boxes are dark when Windows is dark.
7. The uninstaller asks "Remove Enfold from this computer?" first; NSIS asked nothing.
8. Its stops and its last words are message boxes, and the vault's folder reads
   `%LOCALAPPDATA%\Enfold`, not the expanded path (the ruled form, APP.md:6430-6432).
9. A file of the user's own in the program folder survives the uninstall, and the folder with
   it.
10. `unins000.exe` and `unins000.dat` stand where `uninstall.exe` stood; the entry's key is
    `com.dreamxwarden01.enfold_is1`, with more values; QuietUninstallString is `/SILENT`.
11. Exit codes: a stop is 7 (2 today), a cancel on the first page 2, a refused machine 1
    (65 and 64 when silent today). The uninstaller's stop is 1 (2 today).
12. A wrong architecture and an old Windows get one sentence, not two.
13. A failure after the files have started is rolled back by Inno, which then says that Setup
    did not finish; NSIS left what it had written under *Installation Aborted*.
14. Installed from an elevated process, Enfold's uninstaller asks for elevation (3.8).

Nothing else: the folder, the shortcut, the class and its values, the backup's name, the
question, the Retry box, what is removed and what is kept are the same.

## 5. The test plan for the guest

The owner's VMware guest, Windows 10 Enterprise LTSC 2021 x64 with Edge, the runtime removed,
as on 2026-09-30 (DECISIONS.md:4298-4369). T0 is the dev machine; nothing is installed there.

- **T0, the build.** `wails3 task package` from a clean clone: ISCC exits 0; the asset exists;
  its version resource says 0.1.0.0 and "Enfold Installer"; `git status` shows nothing new.
  This is where U3 (the icon), U11 (the Taskfile's precondition) and the compile-time half of
  U2 are met.
- **T1, the runtime, Yes.** The first page lists "Installed first: ..."; Install; the page
  "Installing the WebView2 Runtime"; the question; Yes; one UAC prompt, Microsoft's; its
  window; Installing; Finished with *Run Enfold* ticked; Enfold starts. No prompt names
  Enfold's installer at any point. (U1, U6.)
- **T2, No.** *Enfold was not installed*, the No text, one *Close*, no Back, no "Leave
  Setup?". Afterwards: no program folder, no entry, no class, no shortcut. Exit code 7.
- **T3, declined and failed.** Yes, then No at Windows' prompt: the not-allowed text. Cancel in
  Microsoft's window: the failed text with a code in the form `0x........` (U2). A standard
  account: the prompt asks for credentials; cancel gives the not-allowed text.
- **T4, first run and the running check.** A vault is made; an `.efd` double-clicked opens in
  Enfold, with Enfold's icon on the file and the shortcut. The installer over the running
  Enfold: the Retry box; Retry while it runs asks again; quit from the tray, Retry, it
  installs. Cancel instead: the stop page, "Nothing was changed on this computer."
- **T5, uninstall.** The question; the form; the last box (read its `%LOCALAPPDATA%`, U4).
  Afterwards: no program folder at all, no shortcut, no entry, no class, `.efd` unclaimed, no
  `WebView2` folder; `vault.eks`, `settings.json` and the log in place. With Enfold running:
  the Retry box, Cancel, "Enfold was not removed", nothing removed, exit code 1.
- **T6, reinstall** opens the same vault. Enfold started from *Run Enfold* opens an archive
  through a junction the user made (`RedirectionGuard=no`).
- **T7, the application itself**, as on 2026-09-30.
- **T8, the backup.** Give `.efd` to another class, install: the backup holds it; install
  again: it still does; uninstall: `.efd` is the other class again. Then: install, let another
  program take `.efd`, uninstall: it is left alone.
- **T9, downgrade and same version.** A build stamped 0.1.1, then 0.1.0 over it: the older
  file is in place and the entry says 0.1.0. Two different builds both stamped 0.1.0: the
  second replaces the first.
- **T10, over the NSIS install.** The last NSIS build first, then this one: one entry in Apps
  and features, no `uninstall.exe`, the backup value untouched; then uninstall: the folder is
  gone (the [Dirs] line).
- **T11, the look.** Light and dark, each at 100 and 150 per cent: the mark sharp, the pages
  flat, the Finished page's mark on the page's own ground, the boxes, the uninstaller's form;
  once under a high-contrast theme. (U4.)
- **T12, a profile with a space, and one beginning with r, n or t.** The folder in the box, the
  class's command and icon read back quoted, the denied text's folder.
- **T13, SmartScreen** with a hand-written Zone.Identifier, as before: the same two clicks.
- **T14, silent.** `/VERYSILENT /SUPPRESSMSGBOXES` with the runtime absent: the question still
  shows; No: exit code 7 and nothing written. With Enfold running: the Retry box still shows.
- **T15, elevated.** The installer by "Run as administrator": where it installs, and that the
  uninstaller then asks for elevation; recorded, not fixed.
- **T16, the owner's host**, last: the installer over the 0.1.0 NSIS install (as T10), with
  Kaspersky on (U14).

## 6. The build, in order

1. The owner rules section 9 and installs Inno Setup 7.1.1. Checked by: `ISCC --version`.
2. `tools/appicon -wizard` and whatever `internal/brand` needs for the large image, with a
   test that holds the fourteen sizes, the transparent ground and the same bytes on two runs.
   Checked by: the Go gates (`scripts/test.ps1`).
3. `build/windows/inno/enfold.iss`, the Taskfiles, `.gitignore`; the NSIS files removed.
   Checked by: T0.
4. An outside read-only audit of the script before the commit, as the NSIS script had
   (DECISIONS.md:4236-4248): what elevates, what is deleted, the backup on an upgrade, the
   silent switches, against 3.8.
5. The documents of section 10 and the DECISIONS entry, with "built" and "reviewed"
   paragraphs. Checked by: reading against the script.
6. One commit, pushed. Checked by: the tree clean after `wails3 task package`.
7. The owner's passes T1 to T16; each finding is its own commit and a "tested" paragraph, as
   on 2026-09-30.

## 7. What stays open, and what is UNVERIFIED

Each is settled where named; none blocks the ruling.

- U1. `ShellExec('runas', ...)`: that Windows' prompt shows (Inno passes
  SEE_MASK_FLAG_NO_UI, SRC Setup.InstFunc.pas:746), that a decline gives False with 1223, and
  that the elevated process's exit code can be read. The source says so; no page does. T1, T3.
  If the code cannot be read it arrives as -1 and the text falls back to today's.
- U2. `Format('0x%.8x', [Code])` prints a negative code as its eight hexadecimal digits. T3.
- U3. `icon.ico`, PNG-compressed at every size, as `SetupIconFile`. T0. If refused, the build
  gives tools/appicon a second icon with uncompressed small sizes.
- U4. How it renders: the transparent images with a `none` fill in light and dark, the mark's
  size in the 58 px corner, `%%LOCALAPPDATA%%` as one per cent sign each side, the dark
  boxes. T5, T11.
- U5. Setup's own manifest was not read; that Setup never asks for elevation with `lowest` is
  read from the source (SRC Setup.MainFunc.pas:3442-3444) and the help. T1.
- U6. That labels written from [Code] during `PrepareToInstall` are painted in time, and that
  the stop page shows one button. T1, T2.
- U7. Whether two builds of the same tree give the same installer bytes with `notimestamp`.
  Not needed for T0; SCOPE's line (docs/SCOPE.md:251) is no further from true than today.
- U8. That a rollback on an upgrade removes the program files written so far; read from the
  install order (H topic_installorder.htm), not tried. `AllowCancelDuringInstall=no` leaves a
  file error as its only cause.
- U9. Exit code 1 for a refused machine: the refusal aborts initialisation (SRC
  Setup.MainFunc.pas:2775-2779), which the exit-code table calls 1; not tried.
- U10. Size and start-up against today's 8,321,061 bytes (`bin/`, 2026-11-02): unmeasured. By
  a maintainer's forum post that the study's practice step read, Inno's loader unpacks Setup
  to a temporary file and runs that: one more unsigned executable for security software to
  judge.
- U11. The Taskfile's precondition and `generates:` patterns under Task on Windows. T0.
- U12. A later Enfold built with a newer Inno Setup, then an older Enfold over it: whether the
  older Setup appends to the newer uninstall log or starts a second one. Not read.
- U13. Where winget's user-scope install puts ISCC, and whether it lands on PATH.
- U14. Security software on an unsigned Inno installer: no source measures it against NSIS;
  SmartScreen judges the file and its certificate, not the tool. The owner's host runs
  Kaspersky, which has flagged Go test binaries there (docs/SCOPE.md:216). T13, T16.
- U15. The guest's present state, and GitHub's releases page: not looked at.
- U16. `GetStringFileInfo(ExeSource, "ProductVersion")` with the name as a plain string. T0;
  the `#error` after it fails the compile loudly if it reads nothing.

## 8. What was not chosen, and why

- **Staying on NSIS and restyling it.** As the study's practice step read them: Modern UI 2
  can drop the Welcome and Finish pages, put a logo at the header's right and recolour each
  control by hand (`https://nsis.sourceforge.io/Docs/Modern%20UI%202/Readme.html`); it has no
  dark mode, and the changelog through 3.13 adds none
  (`https://nsis.sourceforge.io/Docs/AppendixF.html`). The skins it found are archived
  (UltraModernUI), without a licence (nsNiuniuSkin) or a whole second UI toolkit
  (nsis-ui-plugin). None of this was read again for this note. The price would be a larger
  and more fragile project.nsi, with the finish-page rewrite (project.nsi:522-591) built
  again, for a look Inno gives with one line.
- **Inno Setup 6.7.4.** It has the same style, images and directives, and winget's 6.x package
  stops at 6.7.3. The online help is 7.1.1's, so every citation here holds for 7.1.1 and
  would have to be read again in the 6.x help; `NativeInt` is 7.0's (WN 7.0.0-beta); and the
  RedirectionGuard inheritance is promised a remedy in version 7 only (WN 6.7.4). Nothing was
  found in its favour.
- **A 64-bit Setup** (`SetupArchitecture=x64`). The help recommends it for new 64-bit
  installers; it would not start on 32-bit Windows 10, where today's refusal is a sentence,
  and every script the study read uses the 32-bit Setup.
- **A tasks page**, as in the screenshot (desktop shortcut, association as choices). It would
  revise decisions 2 and 3 of APP.md 14 for the sake of a page.
- **A Welcome page** (`DisableWelcomePage=no`). It is the one inner page with the tall picture
  the owner wants gone.
- **`CreateOutputProgressPage` for the runtime step.** Its page has no buttons, which is
  right, but hiding it returns to the Preparing page through the ordinary page change, which
  shows Back and an enabled Next while `PrepareToInstall` is still running (SRC
  Setup.WizardForm.CustomPages.pas, Hide; SRC Setup.WizardForm.pas:2234-2250). Writing the
  Preparing page's own labels has no such moment.
- **`AppMutex` and `CloseApplications`.** Enfold's single-instance mutex exists
  (main_windows.go:45), but the mutex check cannot tell access denied from running (S14) and
  has its own words; Restart Manager closes applications, which the record forbids
  (APP.md:6356-6357).
- **The expanded vault path at uninstall.** Three ways were weighed. Two boxes, Enfold's own
  with the path and then Inno's: clumsy. Rewriting the entry's UninstallString to run the
  uninstaller with `/SILENT` plus a switch of Enfold's, and drawing both boxes from [Code]:
  it keeps the ruled words, at the price of a doctored entry that Setup rewrites on every
  run. Inno's own last box with `%LOCALAPPDATA%\Enfold`: chosen, and put to the owner in
  question 1, since Explorer's address bar opens that text as typed.
- **Refusing to run over an NSIS install**, as one project the study read does. It breaks
  "upgrade is the installer run again" once; see question 3.
- **MSIX, an MSI.** MSIX is dropped by the record (DECISIONS.md:2306-2308); an MSI gives
  neither this look nor a per-user install without more machinery than either script.

## 9. The questions for the owner

The ruling itself comes first: "the installer is NSIS only" (DECISIONS.md:2287) becomes "the
installer is Inno Setup only". Its recorded reason, "a personal project, distributed from
GitHub" (DECISIONS.md:4046-4047), holds for Inno Setup as it stands; MSIX's exclusion is
untouched. Then three questions.

**Q1. The four ruled shapes that Inno's wizard changes: accept them?** (a) Page 1 is *Install
Enfold*, Inno's Ready page, where the record says "Welcome, the files, Finish"
(DECISIONS.md:4199; APP.md:6309). (b) The stop is the Preparing page rewritten, a header page,
where the record says "the finish page's shape" (APP.md:6335). (c) The uninstaller asks
first, and its stops and last words are message boxes, where the record says pages
(APP.md:6350-6352, 6430). (d) The vault's folder in those last words reads
`%LOCALAPPDATA%\Enfold`, where the record says "shown expanded" (APP.md:6431-6432).
Recommended: accept all four; they are what every Inno Setup installer does, and the words
on them are the ruled ones. If (d) is refused, the way to keep the expanded path is the
doctored UninstallString of section 8, about 20 more lines.

**Q2. The look: follow Windows' dark mode, and the mark on the Finished page?** Recommended:
`modern dynamic`, as the application's page follows the same setting
(frontend/src/app.css:205-207), and Enfold's mark alone on the left of the Finished page. The
other ways: `WizardStyle=modern`, light only, exactly the screenshots; and a Finished page with
no picture (`WizardImageFile=` left blank keeps an empty column, H
topic_setup_wizardimagefile.htm). Both are one line each; T11 is where the eye decides.

**Q3. The NSIS install on the host, and perhaps on the guest: taken over, or removed by hand
first?** Recommended: taken over. The new installer runs over it like any upgrade, then
deletes NSIS's `uninstall.exe` and its entry, and only when that entry points at the same
folder; "upgrade is the installer run again" (APP.md:6366) stays true, and no NSIS uninstaller
is left that would remove the folder under Inno's files (project.nsi:703). The other way: no
such code, and the owner uninstalls the old Enfold from Settings once on each machine before
the first run (the vault stays, APP.md:6425-6433); with no release ever made, nobody else is
in that position.

## 10. The sentences of the documents that will change

`docs/APP.md` 14:

- 6303-6305 "The NSIS installer (`build/windows/nsis`, the only installer ...)" and
  "`REQUEST_EXECUTION_LEVEL user`, `WAILS_INSTALL_SCOPE user`": the installer built with Inno
  Setup (`build/windows/inno/enfold.iss`), `PrivilegesRequired=lowest`.
- 6309-6310 "The installer's pages are Welcome, the files, and Finish with *Run Enfold*": the
  pages are *Install Enfold* (what is installed and where), the progress, and Finish with
  *Run Enfold*.
- 6311-6312 "It writes `enfold.exe`, `uninstall.exe` and a Start-menu shortcut": `enfold.exe`,
  `icon.ico`, Inno's uninstaller `unins000.exe` with its log, and a Start-menu shortcut (the
  sentence omits `icon.ico` today, project.nsi:338).
- 6313-6314 "The uninstall entry (HKCU)": its key named, `com.dreamxwarden01.enfold_is1`.
- 6319-6322 "the installer's details say that the window is Microsoft's" and "its exit code
  written into the installer's details": the wizard's page says it; the code goes to Setup's
  log.
- 6334-6352 the stop: "a page of its own, the finish page's shape" becomes Inno's Preparing
  page under the same title; "the elevated run's is not reported -- NSIS's `ExecShellWait`
  throws it away -- and the details say so" becomes the failed run's code shown; "It is the
  finish page with its fields rewritten ... keeps Modern UI's own *Installation Aborted*"
  becomes `PrepareToInstall` returning the reason before Setup's first step, a later failure
  being Inno's own error and rollback; "its finish page titled *Enfold was not removed*"
  becomes a message box.
- 6352-6353 "A silent install (`/S`) is not offered": `/SILENT`, `/VERYSILENT`.
- 6357 "opens `enfold.exe` for appending": for writing, without creating or truncating it
  (what project.nsi:279 does today).
- 6361-6362 the denied sentence: said on the stop page, not in a box of its own (as
  project.nsi:268-271 already has it).
- 6373-6374 "since the installer is a 32-bit image": through Inno's 64-bit install mode.
- 6430-6436 "the uninstaller's last page says so", "the path shown expanded", and the NSIS
  self-copy with `_?=`: its last message; the path as Q1 rules; Inno's uninstaller runs from a
  temporary copy and removes itself, and a file the user put in the folder keeps the folder.
- 6446-6450 the clean-machine test: section 5's passes.
- 6455-6464 the maintenance page: "instead of the welcome" becomes instead of the first page;
  "`uninstall.exe`" the installed uninstaller; "`ModifyPath`" set through `AppModifyPath`.

Elsewhere:

- `README.md` 30-32 "the last page of the uninstaller says as much": its last message. 38-40
  "wraps it in an NSIS installer ... it needs NSIS 3.x on `PATH`, and it is per user because
  `build/windows/Taskfile.yml` defaults `INSTALL_SCOPE` to `user`": an Inno Setup installer;
  Inno Setup 7.1.1's ISCC on PATH; per user because the script says so. 43-45
  "`wails3 task common:update:build-assets` is what carries it into
  `build/windows/nsis/wails_tools.nsh`": the script's [Registry] lines must match it.
- `docs/SCOPE.md` 238-239 "which is also why the installer is NSIS": why it is built with a
  free tool, Inno Setup.
- `docs/DESIGN.md` 1302-1303 names no tool and stays.
- Comments: `build/config.yml` 1-3 and 53-54; `build/Taskfile.yml` 89-100; `Taskfile.yml` 22;
  `build/windows/Taskfile.yml` 97-108; `tools/appicon/main.go` 1-7.
- `docs/DECISIONS.md`, a new entry, "The installer moves to Inno Setup's modern wizard": the
  ask in the owner's words; the ruling amended and its reason kept; why Inno Setup (the look
  in one line, dark mode, every S kept); the answers to Q1 to Q3; the version pinned;
  `RedirectionGuard=no`, `AllowCancelDuringInstall=no` and `ignoreversion` with their
  reasons; the NSIS files removed; what differs for the user (section 4); then "built",
  "reviewed" and "tested" paragraphs as the 2026-09-21 and 2026-09-30 entries have.
