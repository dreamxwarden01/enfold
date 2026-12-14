# The WebView2 Runtime step as a page of the wizard

An addendum to `docs/research/installer-runtime-flow.md`, written on 2026-12-14. It replaces
the two task dialogs of that specification with a page of the wizard's own. Everything of
that document that this one does not change still holds: the address, the hints by exit code,
the words wherever they are quoted here as kept.

**The ruling.** On 2026-12-13 the step was built as two Windows task dialogs inside
`PrepareToInstall` (commit 30180df). On 2026-12-14 the owner saw the question on a real guest,
where it worked as built, and said: "did this UI fall back to something? It looks a bit odd;
why do we not show it inside the installer itself?" The task dialog is Windows' own and does
not look like the wizard. Offered a page of the wizard's own, with the ruled words, the
choices as buttons on the page and the what-happened state on the same page, at the price
that the runtime is installed on that page before the *Install Enfold* page, the owner said
yes. This document is the design of that page. The earlier study preferred dialogs for three
reasons (its section 8, and the judge's notes); section 3.13 says how the page meets each.

Nothing was run for this document. Its script (section 5) was compiled as a probe, a copy of
`enfold.iss` with section 5 written out in full, by ISCC 7.1.1, as shipped and with
`-dForcePrepareError`: both compiles ended with exit code 0 and no warning or hint. No compiled
Setup was started. What only a run can show is in section 9.

How to read the citations:

- **H file:line** is Inno Setup's help source at the tag `is-7_1_1`
  (https://github.com/jrsoftware/issrc/tree/is-7_1_1/ISHelp).
- **SRC file:line** is Inno Setup's source at the same tag, under `Projects/Src/` unless a
  folder is named (`Components/`).
- **EX file:line** is an example script that ships beside the compiler, in `Examples/`.
- **ISS n** is a line of `build/windows/inno/enfold.iss` at 30180df.
- **UNVERIFIED** means read but not seen in a run. Section 9 says what settles each.

Every statement about Inno Setup here was read for this document on the line it cites.

## 1. The verdict

The runtime step becomes one page of the wizard, between *Select Additional Tasks* and *Install
Enfold*, shown only on a PC without the runtime, never in a silent run. It carries the ruled
words. Its own button, *Install it*, with Windows' shield, is the consent and the only way to
the elevated run; *Next* is hidden until the runtime is there. What happened is said on the
same page, with *Try again* and *Open Microsoft's download page*. *Cancel* is the no.
`PrepareToInstall` keeps its second look, its stop, its `try..except`, and the running check
last. The two task dialogs go.

## 2. Where the page stands

### 2.1 Its position

The pages, in order: *Select Additional Tasks*, **the runtime page**, *Install Enfold* (Inno's
Ready page), Preparing, Installing, Finished. The page is made with
`CreateCustomPage(wpSelectTasks, ...)` (section 5, K1); Setup inserts a new page right after
the page whose ID is given (SRC Setup.WizardForm.pas:1313-1341).

Before *Install Enfold*, as ruled. That keeps the click on *Install* the last click before the
files: after it come only `PrepareToInstall`, with the second look and the running check, and
the install. The other place, between *Install Enfold* and Preparing, would put a page of
questions after the user has said Install.

The maintenance page planned for the next release also goes before the Ready page (ISS
604-608). When it is built, it should come before this one: the choice of Update, Repair or
Uninstall is made first.

### 2.2 When it is shown

Only with the runtime absent, and never in a silent run. The script's `ShouldSkipPage` answers
`WizardSilent or RuntimePresent` for this page. Setup asks that question each time it steps
over the page, forward (SRC Setup.WizardForm.pas:2638) and back (SRC :2218-2232, 2660), and
when it decides whether *Back* shows on the page after it (SRC :2240). So the registry is read
when the page is reached, each time, and the function does nothing else.

The runtime is read again:

- when the page becomes the current page (`CurPageChanged`): present by then, the page says
  so at once (3.11);
- when a button of the page is pressed, first thing, and once more on the line before
  Microsoft's installer is started (section 5, K23, K25, K31, K32);
- when *Next* is pressed on the page (K12);
- in `PrepareToInstall`, before the files (K40).

### 2.3 Back, Next and Cancel on it

- **Back** is Setup's own. It leads to *Select Additional Tasks* and runs nothing. The page
  keeps what it showed, and the count of failures, for when the user comes forward again.
- **Next is not shown while the runtime is absent.** The script hides it when it draws the
  page. Setup shows it again by itself on every change of page (SRC Setup.WizardForm.pas:
  2234-2265, called at 2285) and touches the wizard's buttons nowhere else while a page of the
  script's is current (the other places belong to the licence, user-information and
  Preparing pages: SRC :1769-1771, 1888, 1924, 2305-2311, 2609-2619, 2798-2818), so the
  hidden *Next* stays hidden and does not leak onto another page. Hidden, not greyed: a grey
  *Next* beside the page's own buttons asks "what do I press?"; with no *Next* the only
  things to press are the page's choices, *Back* and *Cancel*. The stop page hides *Next* in
  the same way (ISS 655-656).
- **Next is shown once the runtime is there** (2.4). Pressed, it reads the registry once more
  and goes on to *Install Enfold*. It never starts Microsoft's installer. If the runtime is
  not there after all, the page stays and asks again.
- **Cancel** is Setup's own: the box "Setup has not changed anything yet. If you leave now,
  nothing is installed. Leave Setup?" (ISS 74), then exit code 2 (H isetup.xml:4745-4747). It
  is the no of this page (3.12). During a run of Microsoft's installer it is greyed.

### 2.4 When the runtime appears

The page says so and lets the user go on: its title becomes *The WebView2 Runtime is
installed*, one sentence says how it came, *Next* appears and has the focus (3.11). It does
not move on by itself, for three reasons.

- A page that changes by itself, right after Microsoft's window has closed, shows no sign of
  what happened. The user who looked away finds *Install Enfold* and has to guess.
- *Next* coming back is the wizard's own sign that the way is open. It cannot be read as
  anything else.
- The help offers no call that moves the wizard to its next page, and the class reference
  lists no method that presses a button (H isxclasses.pas:463-478). The only way would be to
  call the *Next* button's `OnClick` event from the script, which the help does not describe.
  The design rests on nothing of that kind.

The price is one more click in the run that goes well.

The page learns that the runtime is there at the moments of 2.2. It does not watch the
registry while the user is in the browser: the ruled words already say what to do then,
"Install the runtime there, then choose Try again", and *Try again* looks first.

### 2.5 A silent run

No act of the user can be given in a silent run, so the page is not shown and nothing is
started. The path, with the runtime absent:

1. Setup presses *Next* page by page (`ClickThroughPages`, SRC Setup.WizardForm.pas:
   3076-3123). Stepping forward from *Select Additional Tasks*, it asks `ShouldSkipPage` for
   the runtime page (SRC :2638, 2351-2365).
2. `WizardSilent` is True in both silent modes (H isxfunc.xml:148-150; SRC
   Setup.ScriptFunc.pas:1794-1797: `InstallMode <> imNormal`). The page is skipped: it never
   becomes the current page, `CurPageChanged` is not called for it, and *Next* is never
   pressed on it.
3. *Install Enfold* is never skipped while the wizard is hidden (SRC :2330-2333). Setup
   presses *Next* on it and comes to the Preparing page, which calls `PrepareToInstall` (SRC
   :2592-2606).
4. `PrepareToInstall` reads the runtime: absent. It returns the runtime's stop (3.14): the
   reason, why Enfold needs the runtime, and Microsoft's address written out.
5. Setup shows that text in a box, which `/SUPPRESSMSGBOXES` skips, sets exit code 7 and ends
   (SRC :3083-3094; H isetup.xml:4781-4783). Nothing of Enfold's was written: the first step
   of the install was not reached.

With the runtime present the page is skipped as well, and the silent run installs as today.

Why the skip and not a page that refuses *Next*: with the page current and its *Next* hidden,
Setup would not press it (SRC :3104-3107: only a *Next* that can take the focus is pressed),
would find the page unchanged and end with "Failed to proceed to next wizard page; aborting."
(SRC :3120-3123). That writes nothing either, but it is not the runtime's stop and tells the
person who reads the log nothing about the runtime.

No switch stands in for the press. Setup's simulated clicks are on the *Next* button only
(SRC :3068-3074, 3104-3107). The page's buttons are the script's own controls: nothing in
Setup presses them, in any mode, and no command-line parameter names them. As a second
barrier, each handler returns at once when `WizardSilent` is True (K21, K29, K36).

## 3. The page's states

Four views, drawn by one procedure (section 5, `PaintPage`):

- **the question** (3.2 to 3.4): the runtime is absent and nothing was tried, or only the run
  as the user was;
- **running** (3.5): Microsoft's installer is at work;
- **what happened** (3.6 to 3.10): a try left the runtime absent;
- **installed** (3.11): the runtime is there.

### 3.1 What is common to all of them

**The layout** is the modern wizard's: the bold title and the line under it are the page's
caption and description (`TWizardPage.Caption`, `Description`: H isxclasses.pas:763-764; set
while the page is current, Setup puts them into the two labels at once, SRC
Setup.WizardForm.pas:655-673); the mark at the top right is Enfold's small image, as on every
inner page; the body is the page's surface, about 516 by 309 pixels at 100 per cent (the
inner page of 417 by 237 in a wizard of 497 by 360, SRC Setup.WizardForm.dfm:7-8, 121-125,
grown by Setup's default size of 120 per cent, H isetup.xml:6458-6463); under it the
wizard's own buttons.

**The body** holds, from the top: one text; the page's buttons, one or two; one sentence
about *Cancel*. The buttons are command links: a `TNewButton` of the style `bsCommandLink`
with a note under its label (`CommandLinkHint`) and, on one of them, Windows' shield
(`ElevationRequired`) (H isxclasses.pas:461-478). That is the control Setup's own dark task
dialog is made of (SRC Setup.TaskDialogForm.pas:305-327; its dfm 177-186), so in dark mode
the choices are drawn by the code that draws the dark dialog's, and in light mode they are
Windows' command links, the kind Windows' own task dialog shows. The label's font is set to twelve
ninths of the wizard's, as Setup's dialog and Inno's example do (SRC
Setup.TaskDialogForm.pas:318; EX CodeClasses.iss:214-225); the dark drawing takes the label
from that font and the note at two thirds of it (SRC Components/NewCtrls.pas:264, 289). The
shield stands where the arrow stands on a link without it (SRC Components/NewCtrls.pas:
309-355 for the dark drawing; in light mode Windows draws it).

**Three buttons, one press each:**

- `ShieldButton`: *Install it*, or *Try again* after a failure. It carries the shield from
  the moment it is made and never loses it. Its press is the elevated run, and nothing else
  in the script is.
- `UserButton`: *Install it* with no shield. It exists only for the PC without Edge's
  machine-level updater, before the run as the user was made (section 4). Its press is that
  run, never an elevated one.
- `PageButton`: *Open Microsoft's download page*. Shown in the what-happened view only.

Exactly one of `ShieldButton` and `UserButton` shows at a time. The shield is never switched
on or off on a button: which button shows is the switch. So what the button showed when it
was pressed is what the press does.

**No icon.** The task dialog showed an information mark after a decline and a warning
triangle after a failure. A wizard page has no place for one beside its title, and the title
already says which state this is. The stop page keeps Setup's own error mark.

**The focus, Enter and Escape.**

- When the page is entered, in whatever view, the focus is put on *Cancel*, as Setup does on
  its own page that cannot go on (SRC Setup.WizardForm.pas:2207-2208). Setup would otherwise
  put it on the first control of the page, the command link (SRC :2212), and the script's
  `CurPageChanged` runs after that (SRC :2300, 2320-2325), so the script's choice stands. In
  the installed view the focus is on *Next* instead. Why *Cancel* and not *Back*: an Enter
  held down would then walk back and forth between two pages. Why not on no button at all:
  Setup itself gives every page a focus (SRC :2201-2216), and what a page without one does
  with Enter and Tab is nothing the help describes.
- Enter presses the button that has the focus. On arrival that is *Cancel*: Setup's "Leave
  Setup?" box, whose default is No (SRC Setup.MainFunc.pas:4063-4067), so a second Enter
  stays. An Enter held down, or pressed once too often on the page before, starts nothing.
- Tab goes from *Cancel* to the page's first command link (the page comes first in the
  wizard's tab order, then *Back*, *Next*, *Cancel*: SRC Setup.WizardForm.dfm:29-70). Tab,
  then Space or Enter, is the keyboard's press of *Install it*: two keys, on purpose.
- After a press, the focus goes back to the button that was pressed, if it still shows;
  to *Next* when the runtime came; else to *Cancel*. So after a try that the user started
  from the shield button, *Try again* has the focus and Enter presses it, as Enter took *Try
  again* in the dialog. Setup never moves the focus onto the shield button by itself (K20).
- Escape presses *Cancel* in every view (it is the wizard's cancel button, SRC
  Setup.WizardForm.dfm:29-39): the "Leave Setup?" box. During a run nothing answers (3.5).
- The window's close button does what *Cancel* does (SRC Setup.WizardForm.pas:2665-2687).

In the mocks: `[S]` is Windows' shield, `->` the arrow of a command link without it, the box
around a command link its outline (drawn here for all; on screen only the one under the
mouse or with the focus has one), `( )` the button that has the focus when the view appears,
`(focus)` the same for a command link, `{ }` a greyed button, `[mark]` Enfold's small image.
Widths are approximate.

### 3.2 The question, with Edge's machine-level updater present

The common case, and the guest's. Words: the ruled question. The title is its instruction;
the text its text; *Install it* and its note as ruled. The line under the title is the ruled
line of the Preparing page behind the dialog, which now stands on the page itself.

- Title: `Enfold needs the WebView2 Runtime`
- Line: `Setup is waiting for your answer.`
- Text: `Microsoft's WebView2 Runtime draws Enfold's window, and this PC does not have it.
  Microsoft's installer adds it for the whole PC, so Windows asks for permission.`
- `ShieldButton`: `Install it`, note `Windows asks for permission next.`
- Sentence: `Or click Cancel to leave Setup. Nothing is installed.` (3.12)
- Wizard buttons: *Back*, *Cancel*. No *Next*.
- Focus: *Cancel*. Enter: the "Leave Setup?" box. Escape: the same.

**M1.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  Enfold needs the WebView2 Runtime                             [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Microsoft's WebView2 Runtime draws Enfold's window, and this PC does     |
|  not have it. Microsoft's installer adds it for the whole PC, so Windows  |
|  asks for permission.                                                     |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Install it                                                     |  |
|  |      Windows asks for permission next.                              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing is installed.                    |
|                                                                           |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     ( Cancel )    |
+---------------------------------------------------------------------------+
```

### 3.3 The question, without the updater, before the run as the user

Section 4 says why this case differs. The second sentence of the text and the note are new
words: the ruled question was written for the moment after the run as the user.

- Title and line: as 3.2.
- Text: `Microsoft's WebView2 Runtime draws Enfold's window, and this PC does not have it.
  Microsoft's installer first tries to add it for your account alone, which needs no
  permission.`
- `UserButton`: `Install it`, no shield, note `Windows does not ask for permission for this
  try.`
- Sentence, wizard buttons, focus, Enter, Escape: as 3.2.

**M2.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  Enfold needs the WebView2 Runtime                             [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Microsoft's WebView2 Runtime draws Enfold's window, and this PC does     |
|  not have it. Microsoft's installer first tries to add it for your        |
|  account alone, which needs no permission.                                |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | ->   Install it                                                     |  |
|  |      Windows does not ask for permission for this try.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing is installed.                    |
|                                                                           |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     ( Cancel )    |
+---------------------------------------------------------------------------+
```

### 3.4 The question, after the run as the user did not work

The ruled question with its middle sentence, word for word.

- Title and line: as 3.2.
- Text: `Microsoft's WebView2 Runtime draws Enfold's window, and this PC does not have it. A
  try for your account alone did not work. Microsoft's installer adds it for the whole PC, so
  Windows asks for permission.`
- `ShieldButton`: `Install it`, note `Windows asks for permission next.`
- Focus: *Cancel*, not the shield button: the button that was pressed, `UserButton`, is gone,
  and the shield button stands in its place only now. A second press of the same spot must
  be meant.

**M3.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  Enfold needs the WebView2 Runtime                             [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Microsoft's WebView2 Runtime draws Enfold's window, and this PC does     |
|  not have it. A try for your account alone did not work. Microsoft's      |
|  installer adds it for the whole PC, so Windows asks for permission.      |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Install it                                                     |  |
|  |      Windows asks for permission next.                              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing is installed.                    |
|                                                                           |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     ( Cancel )    |
+---------------------------------------------------------------------------+
```

### 3.5 Microsoft's installer is running

Words: the ruled words of the Preparing page while Microsoft's installer ran, unchanged. They
are drawn before the installer is started, and the script makes the wizard paint them at
once (`PaintNow`), because Windows' prompt stands in front until it is answered and Setup
handles messages only afterwards, in its wait (SRC Setup.InstFunc.pas:754-763, 607-647).

- Title: `Installing the WebView2 Runtime`
- Line: `Microsoft's installer shows its progress in its own window.`
- Text: `Enfold needs Microsoft's WebView2 Runtime to draw its window. Setup goes on when
  Microsoft's installer has finished.`
- No button of the page shows. *Back* and *Cancel* are greyed; *Next* is not shown.
- Nothing can be pressed, and nothing has the focus.

Why its controls cannot be pressed, in the source: `Exec` and `ShellExec` each create a
`TWindowDisabler` around the call, so that the user cannot use Setup's windows meanwhile
(SRC Setup.ScriptFunc.pas:1088-1100, 1122-1134; the comments there say so). It disables every
window of Setup as a whole and takes the keyboard focus away, since in a disabled window
"keystrokes will still reach the focused control" otherwise (SRC
Shared.CommonFunc.Vcl.pas:469-516; the words at 512-514). While it
waits, Setup still handles messages, so the page is painted (SRC Setup.InstFunc.pas:607-647;
Setup.MainFunc.pas:4069-4072). Closing the window is refused too: Setup closes only a wizard
that is enabled and whose *Cancel* can take the focus (SRC Setup.MainForm.pas:423-426).

That disabling greys nothing: a disabled window looks as before. Setup greys *Cancel* and
hides *Back* and *Next* only around `PrepareToInstall` (SRC Setup.WizardForm.pas:1766-1775),
which is not where this page runs. So the script does it: it hides the page's buttons and
greys *Back* and *Cancel* for the run (K19, K24), and brings them back when the run has
ended, in a `finally` (K27, K34). Nothing on the page then looks alive that is not.

**M4.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  Installing the WebView2 Runtime                               [mark]     |
|  Microsoft's installer shows its progress in its own window.              |
|---------------------------------------------------------------------------|
|  Enfold needs Microsoft's WebView2 Runtime to draw its window. Setup      |
|  goes on when Microsoft's installer has finished.                         |
|                                                                           |
|                                                                           |
|                                                                           |
|---------------------------------------------------------------------------|
|                                              { < Back }     { Cancel }    |
+---------------------------------------------------------------------------+
```

### 3.6 After a declined prompt

`ShellExec` with `runas` returned False with Windows error 1223 (a declined prompt, or a
cancelled credentials prompt on a standard account: the two cannot be told apart). Words:
the ruled ones.

- Title: `The WebView2 Runtime is not installed yet`
- Line: `Setup is waiting for your answer.`
- Text: `Windows did not get permission, so Microsoft's installer did not run. On a standard
  account, Windows asks for an administrator's password.`
- `ShieldButton`: `Try again`, note `Windows asks for permission again.`
- `PageButton`: `Open Microsoft's download page`, note `Install the runtime there, then
  choose Try again.`
- Sentence: `Or click Cancel to leave Setup. Nothing of Enfold's has been installed.` (3.12)
- Wizard buttons: *Back*, *Cancel*. No *Next*.
- Focus: *Try again*, the button the user pressed. Enter: the try, so Windows' prompt again.
  Escape: *Cancel*.

*Try again* looks for the runtime first. Present (installed from the browser meanwhile): no
run, no prompt, the installed view. Absent: the elevated run, one prompt.

**M5.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is not installed yet                     [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Windows did not get permission, so Microsoft's installer did not run.    |
|  On a standard account, Windows asks for an administrator's password.     |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                              (focus) |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                                 |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

### 3.7 After a run that left the runtime missing

The elevated run started and ended; the runtime is absent. Words: the ruled ones, with the
hint by exit code and the code (the table of `installer-runtime-flow.md` 3.2.5, unchanged;
`Hint` and `FailedText` of the script stay as they are, ISS 329-357).

- Title: as 3.6, or from the second failure on `The WebView2 Runtime is still not installed`.
- Text: `Microsoft's installer ran, but the runtime is still missing. {hint}`, then on a line
  of its own `It reported code {code}.`, or `It reported code {code} when it ran for your
  account alone.` when only that run has a code.
- Buttons, sentence, focus, Enter, Escape: as 3.6.

The mock shows the second failure, with no network.

**M6.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is still not installed                   [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Microsoft's installer ran, but the runtime is still missing. It could    |
|  not reach Microsoft's servers. Check that this PC is online.             |
|                                                                           |
|  It reported code 0x80072EE7.                                             |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                              (focus) |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                                 |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

### 3.8 When Windows could not start it

`ShellExec` returned False with another Windows error. Words: the ruled ones.

- Title: as 3.6 or 3.7.
- Text: `Windows could not start Microsoft's installer (Windows error {n}):`, Windows' own
  text on the next line, a blank line, `This PC's settings or its security software may
  block it.`
- Buttons, sentence, focus, Enter, Escape: as 3.6.

**M7.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is not installed yet                     [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Windows could not start Microsoft's installer (Windows error 1260):      |
|  This program is blocked by group policy. For more information, contact   |
|  your system administrator.                                               |
|                                                                           |
|  This PC's settings or its security software may block it.                |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                              (focus) |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                                 |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

### 3.9 After Microsoft's page was opened

*Open Microsoft's download page* starts the user's browser, as the user, with nothing
elevated (`OpenMicrosoftPage`, ISS 388-403, unchanged). The text is replaced; the title and
the count of failures stay. Words: the ruled ones.

- Text: `Microsoft's page is open in your browser. Install the runtime there, then choose Try
  again.`
- Focus: stays on *Open Microsoft's download page*, the button that was pressed. Enter there
  opens the page once more. The focus is not moved to *Try again*: that would put it on the
  shield button with no press of that button before it.

**M8.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is not installed yet                     [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Microsoft's page is open in your browser. Install the runtime there,     |
|  then choose Try again.                                                   |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                                      |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                         (focus) |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

### 3.10 The browser that did not open; an error in a handler

**The browser did not open.** Words: the ruled ones, the address as text. It cannot be copied
from the page, as it could not from the stop page; it can be read and typed.

- Text: `The browser did not open. Microsoft's page is at:`, the address on the next line, a
  blank line, `Install the runtime from there, then choose Try again.`

**M9.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is not installed yet                     [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  The browser did not open. Microsoft's page is at:                        |
|  https://developer.microsoft.com/microsoft-edge/webview2/consumer/        |
|                                                                           |
|  Install the runtime from there, then choose Try again.                   |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                                      |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                         (focus) |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

**An error raised in a handler** (the bootstrapper that cannot be unpacked, for one) is
caught there and shown as what happened; it counts as a failure, so a second one says
"still". New words, modelled on the stop "Setup could not get ready:".

- Text: `Setup could not run Microsoft's installer:` and the error's own words on the next
  line.
- The first button is the one that was showing: `ShieldButton`, or `UserButton` with the
  label `Try again` and its own note when the run as the user was not made yet.

**M10.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is not installed yet                     [mark]     |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|  Setup could not run Microsoft's installer:                               |
|  Could not extract the file MicrosoftEdgeWebview2Setup.exe.               |
|                                                                           |
|  +---------------------------------------------------------------------+  |
|  | [S]  Try again                                              (focus) |  |
|  |      Windows asks for permission again.                             |  |
|  +---------------------------------------------------------------------+  |
|  +---------------------------------------------------------------------+  |
|  | ->   Open Microsoft's download page                                 |  |
|  |      Install the runtime there, then choose Try again.              |  |
|  +---------------------------------------------------------------------+  |
|                                                                           |
|  Or click Cancel to leave Setup. Nothing of Enfold's has been installed.  |
|---------------------------------------------------------------------------|
|                                              [ < Back ]     [ Cancel ]    |
+---------------------------------------------------------------------------+
```

**The second failure onward.** Each time the what-happened view is shown after a try, a count
goes up; from the second on the title is `The WebView2 Runtime is still not installed`
(M6). Opening Microsoft's page does not count. There is no limit and no automatic try.

### 3.11 The runtime is installed

New words: the dialogs had no such state, since `PrepareToInstall` went on without a word.

- Title: `The WebView2 Runtime is installed`
- Line: `Enfold itself is not installed yet. Click Next to continue.`
- Text, by how it came:
  - after the elevated run: `Microsoft's installer added it for the whole PC.`
  - after the run as the user: `Microsoft's installer added it for your account alone, so
    Windows did not ask for permission.`
  - found by a look (at *Try again*, at *Install it*, or on entering the page): `Setup looked
    again and found it on this PC.`
- No button of the page. Wizard buttons: *Back*, *Next*, *Cancel*.
- Focus: *Next*. Enter: on to *Install Enfold*. Escape: *Cancel*, with the words of 3.12.

The line says that Enfold is not installed yet because a title that ends in "is installed"
could be taken for the end of Setup.

Once the runtime is there the page is skipped: *Back* from *Install Enfold* leads to *Select
Additional Tasks*, and *Next* from there to *Install Enfold*.

**M11.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  The WebView2 Runtime is installed                             [mark]     |
|  Enfold itself is not installed yet. Click Next to continue.              |
|---------------------------------------------------------------------------|
|  Microsoft's installer added it for the whole PC.                         |
|                                                                           |
|                                                                           |
|                                                                           |
|---------------------------------------------------------------------------|
|                                     [ < Back ]  ( Next > )  [ Cancel ]    |
+---------------------------------------------------------------------------+
```

### 3.12 What becomes of *Do not install it* and *Stop Setup*

They become one sentence under the buttons, and the wizard's *Cancel* does their work.

- In the question: `Or click Cancel to leave Setup. Nothing is installed.`
- In what happened: `Or click Cancel to leave Setup. Nothing of Enfold's has been installed.`

Not kept as buttons: in the dialog each led to the stop page, and on this page there is no
stop page to lead to, since Setup's Preparing page comes after *Install Enfold*. A button on
the page could only do what *Cancel* does (the script can close the wizard no other way:
`Close` asks the same question, SRC Setup.WizardForm.pas:2665-2687; Setup.MainForm.pas:
411-442). Two controls for one act, side by side, are a way to be mistaken.

Not dropped: the notes carried a fact that a person who hesitates wants, that nothing is
installed, and of Enfold's nothing even after a failed run of Microsoft's installer. The
sentence keeps each note's second half word for word and replaces "Setup stops." by where
the way out is.

What differs from the dialog's no: *Cancel* asks Setup's own "Leave Setup?" and then closes
Setup with exit code 2. *Do not install it* and *Stop Setup* ended on the stop page, exit
code 7. *Back* is the other way out, and leaves Setup open.

**Cancel after the runtime came.** Setup's question says "Setup has not changed anything yet.
If you leave now, nothing is installed." Once Microsoft's installer has added the runtime in
this run, at the user's own press, that is no longer so. From then on, wherever Setup would
have asked its own question, the script asks instead (K14):

`Setup has not installed Enfold yet. If you leave now, only the WebView2 Runtime stays
installed.`, a blank line, `Leave Setup?`, with Yes and No, No the default as in Setup's own
box.

New words; the shape and the default are Setup's. On a stopped Preparing page nothing is
asked, as today: Setup passes `Confirm` as False there (SRC Setup.MainForm.pas:413-435), and
the script asks only where `Confirm` came True.

### 3.13 How the three objections are met

**"The consent on a wizard button that Enter presses."** The consent is not on a wizard
button. *Next* is not shown while the runtime is absent and starts nothing when it is shown.
The consent is a press of a button in the page's body that says what it does, *Install it*,
and carries Windows' shield, as the ruled choice of the dialog did. Setup never presses it:
its own clicks, at the start of a normal run and all through a silent one, are on *Next*
(SRC Setup.WizardForm.pas:3068-3074, 3104-3107). And Enter does not press it on arrival: the
focus is on *Cancel*, so the Enter that brought the user to the page, or one too many, opens
at most the "Leave Setup?" box, whose default is No.

**"An elevation on a notice given in advance."** Every press starts Microsoft's installer
once at most, and the button says which kind of run: the one with the shield elevates, the
one without never does. After a run as the user that did not work, the page asks again, with
the shield and the ruled sentence "A try for your account alone did not work.", and waits.
The elevated run never follows in the same press.

**"A control on the Preparing page cannot be clicked while a script waits."** This is not the
Preparing page. Between presses no script runs: Setup sits in its message loop on an
ordinary wizard page, where a page's controls work as on any page (Inno's example puts a
button with an `OnClick` on a custom page, EX CodeClasses.iss:197-225). A script waits only
inside a press, while Microsoft's installer runs, and for that time the page shows no
control to press and says where to look (3.5).

### 3.14 The stop that remains

`PrepareToInstall` still looks for the runtime and stops when it is absent. With the page
before it, that happens in a silent run (2.5) and in a normal run only when the runtime went
away after the page. The stop page keeps its ruled shape for a runtime stop (K11): the title
and line, the reason, why, the link, *Back* and *Close*.

- Reason (new: the four reasons of the dialogs, the user's no, the decline, the failure, the
  start that Windows refused, are now said on the page and have no stop left): `The WebView2
  Runtime is not installed.`
- Then, on the page: `Enfold needs Microsoft's WebView2 Runtime to draw its window. Click Back
  twice to try again. Or install the runtime from Microsoft's page, then run this installer
  again:` and the link. "twice" is new: *Back* leads to *Install Enfold*, and *Back* again to
  the runtime page, which is shown because the runtime is absent.
- The text returned, which a silent run shows in its box and Setup logs: the reason, a blank
  line, `Enfold needs Microsoft's WebView2 Runtime to draw its window. Install the runtime from
  Microsoft's page, then run this installer again:` and the address on its own line (as
  ruled).

**M12.**

```
+- Enfold Setup ------------------------------------------------------ _ X -+
|  Enfold was not installed                                      [mark]     |
|  Nothing was installed on this computer.                                  |
|---------------------------------------------------------------------------|
|  [x] The WebView2 Runtime is not installed.                               |
|                                                                           |
|      Enfold needs Microsoft's WebView2 Runtime to draw its window. Click  |
|      Back twice to try again. Or install the runtime from Microsoft's     |
|      page, then run this installer again:                                 |
|                                                                           |
|      https://developer.microsoft.com/microsoft-edge/webview2/consumer/    |
|      (a link)                                                             |
|---------------------------------------------------------------------------|
|                                               [ < Back ]     ( Close )    |
+---------------------------------------------------------------------------+
```

The other stops keep their words and their one *Close*.

## 4. The run as the user

Without Edge's machine-level updater, Microsoft's bootstrapper run as the user installs the
runtime for that account alone, with no prompt (ISS 227-236; `installer-runtime-flow.md` C3).
Until now that run was made right after *Install*, with no question. On the page it is made
only after the user's own press, and before any elevated run:

1. The question of 3.3: the text says that Microsoft's installer first tries for the account
   alone, and the button, `UserButton`, carries no shield. Its note says that Windows does
   not ask for this try.
2. A press: the running view (3.5), Microsoft's window, no prompt.
3. **It worked.** The page says: `The WebView2 Runtime is installed`, `Enfold itself is not
   installed yet. Click Next to continue.`, and `Microsoft's installer added it for your
   account alone, so Windows did not ask for permission.` The user met one question and no
   prompt.
4. **It did not work** (it failed, its window was closed, or Windows did not start it). The
   page asks again, as 3.4: the ruled question with "A try for your account alone did not
   work.", now with the shield. Nothing elevated has run. A second press is the consent to
   the elevated run. The exit code of the run as the user is kept, and shown later only when
   the elevated run has none, as today.

The run as the user is made once at most in a Setup (`UserTried`). With the machine-level
updater present it is never made, and the first question is the one of 3.2: one question, one
prompt.

Why two presses when it does not work: the first button promised a run without permission.
An elevated run in the same press would be an elevation on a notice given in advance (3.13).

## 5. The script

Only the runtime step changes. `RuntimePresent`, `EdgeMachineUpdater`, `Hex`, `WriteTest`,
`RunningCheck`, `HasCode`, `Hint`, `FailedText`, `NotStartedText`, `StopText`,
`OpenMicrosoftPage`, `StopLinkClick`, `Associate`, `TakeOverNsisInstall`, `CurStepChanged`
and the uninstaller's code stay as they are. `[Setup]`, `[Messages]`, `[Tasks]`, `[Files]`
and the test switch `-dForcePrepareError` do not change.

A `[Code]` line must not begin with `[`; none below does. A brace inside a brace comment ends
the comment, so no comment names the temporary folder by its constant.

### 5.1 What goes

- `AskFirst`, `AskAfter`, `InstallRuntime` (ISS 405-550): the two task dialogs, and the loop
  that held them.
- `ShowStep` (ISS 305-316): the Preparing page's words are no longer changed while
  `PrepareToInstall` runs. Setup sets that page's title and line each time it shows the page
  (SRC Setup.WizardForm.pas:2279) and hides its text before it calls the function (SRC
  :1899-1903), so nothing is left to reset.
- `TOutcome` and `OutcomeName` (ISS 191-193, 366-374).
- The constants `NoteSep`, `AskTitle`, `QInstruction`, `QDont`, `QDontNote`, `WStop`,
  `WStopNote`, `ReasonNo`, `ReasonDeclined` (ISS 131-134, 139, 146, 152-153, 168-169,
  173-176). `QInstruction`'s words stay as the page's title, `QTitle`.
- The block "Installed first:" of `UpdateReadyMemo` (ISS 621-626): when *Install Enfold* is
  reached, the runtime is in place.
- The sentence of the head comment that says `PrepareToInstall` runs Microsoft's bootstrapper
  and may open Microsoft's page (ISS 111-117): the page does that now.

### 5.2 The words, as constants

Kept from the script: `QWhat`, `QTried`, `QWhy`, `QInstall`, `QInstallNote`, `AskLine`,
`RunTitle`, `RunLine`, `RunBody`, `WFirst`, `WAgain`, `WDeclined`, `WBlocked`, `WPageOpen`,
`WPageNotOpen`, `WTry`, `WTryNote`, `WOpen`, `WOpenNote`, `RanMissing`, `NeedsLine`,
`AgainLine`, `ErrCancelled`.

New or changed, each with its words in section 3: `QTitle` (3.2), `QUser`, `QUserNote` (3.3),
`QLeave`, `WLeave` (3.12), `WError` (3.10), `DoneTitle`, `DoneLine`, `DoneElevated`,
`DoneUser`, `DoneFound` (3.11), `LeaveAfter` (3.12, with the blank line and `Leave Setup?`),
`ReasonAbsent`, `BackLine` (3.14).

### 5.3 The state

```
type
  TView = (vQuestion, vRunning, vHappened, vInstalled);

var
  Stopped, Prepared: Boolean;       { as today }
  NothingLine, StopReason: String;  { as today }
  RuntimeStop: Boolean;             { as today }
  StopLink: TNewLinkLabel;          { as today }
  RuntimePage: TWizardPage;
  BodyText, LeaveText: TNewStaticText;
  ShieldButton: TNewButton;   { the elevated run; Windows' shield from its creation on }
  UserButton: TNewButton;     { the run as the user; never a shield }
  PageButton: TNewButton;     { Microsoft's page in the browser }
  View: TView;
  HappenedText: String;       { the text of vHappened }
  DoneText: String;           { the text of vInstalled }
  UserTried: Boolean;         { the run as the user was made in this Setup }
  UserCode: String;           { its exit code, when it had one }
  Failures: Integer;          { how often vHappened was shown after a try }
  RuntimeCame: Boolean;       { absent on the page, then there, in this run }
  Busy: Boolean;              { a handler of the page is at work }
```

### 5.4 The page's creation, in InitializeWizard

After the stop link, which stays as it is (ISS 589-603):

```
function NewCommandLink: TNewButton;
begin
  Result := TNewButton.Create(RuntimePage);
  Result.Style := bsCommandLink;
  Result.Left := 0;
  Result.Top := 0;
  Result.Width := RuntimePage.SurfaceWidth;
  Result.Anchors := [akLeft, akTop, akRight];
  Result.Visible := False;                      { PaintPage places and shows it }
  Result.Parent := RuntimePage.Surface;
  Result.Font.Height := MulDiv(Result.Font.Height, 12, 9);   { once, after Parent }
end;

function NewPageText: TNewStaticText;
begin
  Result := TNewStaticText.Create(RuntimePage);
  Result.AutoSize := False;
  Result.WordWrap := True;
  Result.ShowAccelChar := False;       { Windows' own error text may hold an ampersand }
  Result.Left := 0;
  Result.Top := 0;
  Result.Width := RuntimePage.SurfaceWidth;
  Result.Anchors := [akLeft, akTop, akRight];
  Result.Parent := RuntimePage.Surface;
end;

procedure InitializeWizard;
begin
  { the stop link: as today }
  RuntimePage := CreateCustomPage(wpSelectTasks, QTitle, AskLine);          { K1 }
  BodyText := NewPageText;
  ShieldButton := NewCommandLink;
  ShieldButton.ElevationRequired := True;      { here, once, and nowhere else }  { K2 }
  ShieldButton.OnClick := @ElevatedClick;                                   { K3 }
  UserButton := NewCommandLink;                { ElevationRequired stays False }  { K4 }
  UserButton.CommandLinkHint := QUserNote;
  UserButton.OnClick := @UserClick;                                         { K5 }
  PageButton := NewCommandLink;
  PageButton.Caption := WOpen;
  PageButton.CommandLinkHint := WOpenNote;
  PageButton.OnClick := @OpenClick;                                         { K6 }
  LeaveText := NewPageText;
  View := vQuestion;
  PaintPage;
  { the note about the maintenance page: as today }
end;
```

The order of creation is the tab order on the page: the shield button or the user button
(one shows), then *Open Microsoft's download page*. Neither button is the wizard's default or
cancel button (`Default` and `Cancel` stay False), and no caption holds an ampersand, so no
key but the focus and Space or Enter presses one.

The names `ElevatedClick`, `UserClick` and `OpenClick` appear in the script twice each: where
they are declared and at K3, K5, K6. The script never calls them.

### 5.5 Setup's questions about the page

```
function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := (PageID = RuntimePage.ID) and (WizardSilent or RuntimePresent);  { K7 }
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID = RuntimePage.ID then begin
    Result := RuntimePresent;       { Next starts nothing; it looks, and stays }  { K12 }
    if not Result then begin
      Log('The runtime page: Next was refused; the WebView2 Runtime is not there.');
      try
        ShowQuestion;
        FocusOn(WizardForm.CancelButton);
      except
        Log('The runtime page could not be drawn: ' + GetExceptionMessage);
      end;
    end;
  end;
end;

procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  if RuntimeCame and Confirm then begin                                     { K14 }
    Confirm := False;
    Cancel := MsgBox(LeaveAfter, mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
  end;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpReady then begin            { as today }
    Stopped := False;
    StopLink.Visible := False;
  end;
  if CurPageID = RuntimePage.ID then begin
    try
      if RuntimePresent then begin             { read when the page is reached }  { K8 }
        if View <> vInstalled then
          ShowInstalled(DoneFound)
        else
          PaintPage;
        FocusOn(WizardForm.NextButton);
      end else begin
        if (View = vInstalled) or (View = vRunning) then
          View := vQuestion;
        PaintPage;                             { draws; starts nothing }       { K9 }
        FocusOn(WizardForm.CancelButton);      { never a button that runs }    { K10 }
      end;
    except
      Log('The runtime page could not be drawn: ' + GetExceptionMessage);
    end;
  end;
  if (CurPageID = wpPreparing) and Stopped then begin
    { as today, ISS 642-658, with the new BackLine }                        { K11 }
  end;
end;
```

### 5.6 How the views are painted

```
function NextRunElevated: Boolean;
begin
  Result := EdgeMachineUpdater or UserTried;                                { K15 }
end;

procedure FocusOn(C: TWinControl);
begin
  try
    if C.CanFocus then
      WizardForm.ActiveControl := C;
  except
    Log('The focus could not be set: ' + GetExceptionMessage);
  end;
end;

procedure PaintPage;
var
  Asking, Shield: Boolean;
  Y: Integer;
begin
  Asking := (View = vQuestion) or (View = vHappened);
  Shield := NextRunElevated;
  case View of
    vQuestion:
      begin
        RuntimePage.Caption := QTitle;
        RuntimePage.Description := AskLine;
        if UserTried then
          BodyText.Caption := QWhat + ' ' + QTried + ' ' + QWhy
        else if Shield then
          BodyText.Caption := QWhat + ' ' + QWhy
        else
          BodyText.Caption := QWhat + ' ' + QUser;
      end;
    vRunning:
      begin
        RuntimePage.Caption := RunTitle;
        RuntimePage.Description := RunLine;
        BodyText.Caption := RunBody;
      end;
    vHappened:
      begin
        if Failures > 1 then
          RuntimePage.Caption := WAgain
        else
          RuntimePage.Caption := WFirst;
        RuntimePage.Description := AskLine;
        BodyText.Caption := HappenedText;
      end;
  else
    begin
      RuntimePage.Caption := DoneTitle;
      RuntimePage.Description := DoneLine;
      BodyText.Caption := DoneText;
    end;
  end;
  BodyText.AdjustHeight;
  Y := BodyText.Top + BodyText.Height + ScaleY(12);

  ShieldButton.Visible := Asking and Shield;       { one of the two, never both }  { K16 }
  UserButton.Visible := Asking and not Shield;                              { K17 }
  PageButton.Visible := View = vHappened;
  LeaveText.Visible := Asking;
  if Asking then begin
    if View = vQuestion then begin
      ShieldButton.Caption := QInstall;
      ShieldButton.CommandLinkHint := QInstallNote;
      UserButton.Caption := QInstall;
      LeaveText.Caption := QLeave;
    end else begin
      ShieldButton.Caption := WTry;
      ShieldButton.CommandLinkHint := WTryNote;
      UserButton.Caption := WTry;
      LeaveText.Caption := WLeave;
    end;
    if Shield then begin
      ShieldButton.Top := Y;
      ShieldButton.AdjustHeightIfCommandLink;
      Y := Y + ShieldButton.Height;
    end else begin
      UserButton.Top := Y;
      UserButton.AdjustHeightIfCommandLink;
      Y := Y + UserButton.Height;
    end;
    if View = vHappened then begin
      PageButton.Top := Y + ScaleY(4);
      PageButton.AdjustHeightIfCommandLink;
      Y := PageButton.Top + PageButton.Height;
    end;
    LeaveText.Top := Y + ScaleY(12);
    LeaveText.AdjustHeight;
  end;

  if WizardForm.CurPageID = RuntimePage.ID then begin
    WizardForm.NextButton.Visible := View = vInstalled;                     { K18 }
    WizardForm.BackButton.Enabled := View <> vRunning;                      { K19 }
    WizardForm.CancelButton.Enabled := View <> vRunning;
  end;
end;

{ Painted now, before a call that does not return for a while. }
procedure PaintNow;
begin
  WizardForm.PageNameLabel.Update;
  WizardForm.PageDescriptionLabel.Update;
  RuntimePage.Surface.Update;
  BodyText.Update;
  WizardForm.BackButton.Update;
  WizardForm.CancelButton.Update;
  WizardForm.Update;
end;

procedure ShowQuestion;
begin
  View := vQuestion;
  PaintPage;
end;

procedure ShowRunning;
begin
  View := vRunning;
  PaintPage;
  PaintNow;
end;

procedure ShowHappened(const Text: String);
begin
  Failures := Failures + 1;
  HappenedText := Text;
  View := vHappened;
  PaintPage;
end;

procedure ShowInstalled(const Text: String);
begin
  RuntimeCame := True;
  DoneText := Text;
  View := vInstalled;
  PaintPage;
end;

{ An error raised in a handler: shown as what happened. It raises nothing itself. }
procedure ShowError(const Msg: String);
begin
  try
    Log('The runtime page: ' + Msg);
    ShowHappened(WError + CRLF + Msg);
  except
    Log('The runtime page could not be drawn: ' + GetExceptionMessage);
  end;
end;

procedure FocusAfter(Pressed: TWinControl);
begin
  if View = vInstalled then
    FocusOn(WizardForm.NextButton)
  else if Pressed.CanFocus then        { still showing: the user's own press put it there }
    FocusOn(Pressed)
  else
    FocusOn(WizardForm.CancelButton);                                       { K20 }
end;

{ Unpacked when it is not there; raises on any failure. }
function Bootstrapper: String;
begin
  Result := ExpandConstant('{tmp}\') + WV2Setup;
  if not FileExists(Result) then
    ExtractTemporaryFile(WV2Setup);
end;
```

`PaintPage` is the one place that sets the page's words, shows or hides its buttons, and
changes the wizard's own buttons, and it changes those only while this page is the current
one. It starts nothing.

### 5.7 The handlers, and the one place of the runas

```
procedure ElevatedClick(Sender: TObject);          { the OnClick of ShieldButton only }
var
  Setup: String;
  Rc: Integer;
begin
  try
    if not Busy and not WizardSilent                                        { K21 }
       and (WizardForm.CurPageID = RuntimePage.ID) then begin               { K22 }
      Busy := True;
      try
        Log('The runtime page: ' + ShieldButton.Caption + ' was chosen (the elevated run).');
        if RuntimePresent then begin                                        { K23 }
          Log('The WebView2 Runtime is present; nothing was run.');
          ShowInstalled(DoneFound);
        end else begin
          Setup := Bootstrapper;
          ShowRunning;                                                      { K24 }
          if RuntimePresent then begin         { read again: the line before the run }  { K25 }
            Log('The WebView2 Runtime is present; nothing was run.');
            ShowInstalled(DoneFound);
          end else if ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL,
                                ewWaitUntilTerminated, Rc) then begin       { K26 }
            Log('WebView2 bootstrapper (elevated) exit code: ' + Hex(Rc));
            if RuntimePresent then
              ShowInstalled(DoneElevated)
            else
              ShowHappened(FailedText(Rc, UserCode));
          end else begin
            Log('The elevated run did not start (Windows error ' + IntToStr(Rc) + ').');
            if Rc = ErrCancelled then
              ShowHappened(WDeclined)
            else
              ShowHappened(NotStartedText(Rc) + Para + WBlocked);
          end;
        end;
      finally
        Busy := False;                                                      { K27 }
        WizardForm.BackButton.Enabled := True;
        WizardForm.CancelButton.Enabled := True;
      end;
      FocusAfter(ShieldButton);
    end;
  except
    ShowError(GetExceptionMessage);                                         { K28 }
    FocusAfter(ShieldButton);
  end;
end;

procedure UserClick(Sender: TObject);              { the OnClick of UserButton only }
var
  Setup: String;
  Rc: Integer;
begin
  try
    if not Busy and not WizardSilent                                        { K29 }
       and (WizardForm.CurPageID = RuntimePage.ID) then begin               { K30 }
      Busy := True;
      try
        Log('The runtime page: ' + UserButton.Caption + ' was chosen (the run as the user).');
        if RuntimePresent then begin                                        { K31 }
          Log('The WebView2 Runtime is present; nothing was run.');
          ShowInstalled(DoneFound);
        end else begin
          Setup := Bootstrapper;
          ShowRunning;
          if RuntimePresent then begin                                      { K32 }
            Log('The WebView2 Runtime is present; nothing was run.');
            ShowInstalled(DoneFound);
          end else begin
            if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated,
                    Rc) then begin             { as the user; never elevated }  { K33 }
              Log('WebView2 bootstrapper (as user) exit code: ' + Hex(Rc));
              if HasCode(Rc) then
                UserCode := Hex(Rc);
            end else
              Log('WebView2 bootstrapper (as user) did not start: ' + SysErrorMessage(Rc));
            UserTried := True;
            if RuntimePresent then
              ShowInstalled(DoneUser)
            else
              ShowQuestion;                    { asks again, now with the shield; waits }
          end;
        end;
      finally
        Busy := False;                                                      { K34 }
        WizardForm.BackButton.Enabled := True;
        WizardForm.CancelButton.Enabled := True;
      end;
      FocusAfter(UserButton);                  { gone after a failure: Cancel }
    end;
  except
    ShowError(GetExceptionMessage);                                         { K35 }
    FocusAfter(UserButton);
  end;
end;

procedure OpenClick(Sender: TObject);              { the OnClick of PageButton only }
begin
  try
    if not Busy and not WizardSilent                                        { K36 }
       and (WizardForm.CurPageID = RuntimePage.ID) then begin
      if OpenMicrosoftPage then                { as the user; elevates nothing }  { K37 }
        HappenedText := WPageOpen
      else
        HappenedText := WPageNotOpen;
      PaintPage;                               { the title and the count stay }
    end;
  except
    ShowError(GetExceptionMessage);                                         { K38 }
  end;
end;
```

**The one place of the runas is K26.** It is the only `ShellExec` with the verb `runas` in
the script, and the script holds no other call that elevates. Every path to it:

1. `ElevatedClick` is entered. Only the wizard's form calls it, as the `OnClick` of
   `ShieldButton` (K3): a click on that button, or Space or Enter while it has the focus.
   Setup never presses it and the script never calls it (5.4).
2. `ShieldButton` is on screen only in the question and in what happened, and only when the
   next run is the elevated one (K15, K16). It carries the shield whenever it is on screen
   (K2).
3. No handler is at work, Setup is not silent, and the runtime page is the current page (K21,
   K22).
4. The runtime was read absent at K23 and again at K25, the line before.

So K26 is reached only by the user's press of the button with the shield, on that page, in
that very try, with the runtime read absent right before. Entering the page (K8 to K10),
leaving it, *Back*, *Next* (K12), `PaintPage`, *Open Microsoft's download page* (K37), the
run as the user (K33) and a silent run (K7, K21) do not come to it.

**Inside `try..except`.** Each handler is one `try..except` from its first statement to its
last. An error raised inside is shown as what happened (K28, K35, K38) by `ShowError`, which
catches whatever its own drawing raises. The `finally` inside (K27, K34) runs first and
gives *Back* and *Cancel* back. Nothing is left to Inno, which would show a box of its own.
No `Exit` is used inside a `try`.

### 5.8 PrepareToInstall

```
function RuntimeCheck: String;
begin
  Result := '';
#ifdef ForcePrepareError
  RaiseException('A forced error, for the test of the stop page.');   { as today }
#endif
  if not RuntimePresent then begin                                          { K40 }
    Log('Stopped: the WebView2 Runtime is not installed.');
    Result := StopText(ReasonAbsent);                                       { K41 }
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Prepared := False;                                                        { K42 }
  try                                                                       { K43 }
    RuntimeStop := False;
    StopReason := '';
    StopLink.Visible := False;
    NothingLine := 'Nothing was installed on this computer.';
    Result := RuntimeCheck;
    RuntimeStop := Result <> '';               { Back and the link, as ruled }
    if Result = '' then begin
      NothingLine := 'Nothing was changed on this computer.';
      Result := RunningCheck(False);           { last before the files }      { K44 }
    end;
  except
    RuntimeStop := False;
    Log('Stopped: ' + GetExceptionMessage);
    Result := 'Setup could not get ready:' + CRLF + GetExceptionMessage;    { K45 }
  end;
  Stopped := Result <> '';
  Prepared := Result = '';                                                  { K46 }
end;
```

What stays: `Prepared` cleared on the first line and set only by the empty string; the
`try..except` around everything; the second look at the runtime and its stop, with the ruled
words and *Back*; the running check last; the forced error of the test build, raised before
anything is read. `CurStepChanged` still refuses to begin the install unless `Prepared` is
set (ISS 728-731).

What goes from it: the two task dialogs, both runs of Microsoft's installer, the loop, and
the changes to the Preparing page's words. `PrepareToInstall` now starts nothing and shows
nothing but the Retry box of the running check.

`UpdateReadyMemo` loses its last block and reads the registry no more:

```
  Result := MemoDirInfo + NewLine + NewLine + 'Also set up:' + NewLine +
            Space + 'A Start menu shortcut' + NewLine;
  if WizardIsTaskSelected('desktopicon') then
    Result := Result + Space + 'A desktop shortcut' + NewLine;
  Result := Result + Space + '.efd archives open with Enfold';
```

### 5.9 Every support function and class member used, as documented

Event functions (H isx.xml):

- `procedure InitializeWizard;` (168). Custom pages are made here (614).
- `function ShouldSkipPage(PageID: Integer): Boolean;` (205-208). True skips the page. Not
  called for the Preparing and Installing pages. A silent run asks it as a normal run does
  (SRC Setup.WizardForm.pas:2351-2365 holds no test of the mode).
- `function NextButtonClick(CurPageID: Integer): Boolean;` (189-192). False stays on the
  page. Called on silent installs too; False there, before the install, ends Setup.
- `procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);` (200-202).
  Called for *Cancel* and for the window's close button. `Confirm` False suppresses Setup's
  own question.
- `procedure CurPageChanged(CurPageID: Integer);` (211-213). Called after the page is shown;
  last in Setup's change of page, after it has set the buttons and the focus (SRC
  Setup.WizardForm.pas:2267-2326).
- `function PrepareToInstall(var NeedsRestart: Boolean): String;` (249-254). A non-empty
  string stops Setup on the Preparing page; exit code 7.

Support functions (H isxfunc.xml):

- `function CreateCustomPage(const AfterID: Integer; const ACaption, ADescription: String):
  TWizardPage;` (3087-3088). An empty page; controls take its `Surface` as `Parent`.
- `function WizardSilent: Boolean;` (149-150). True under `/SILENT` and `/VERYSILENT`.
- `function Exec(const Filename, Params, WorkingDir: String; const ShowCmd: Integer; const
  Wait: TExecWait; var ResultCode: Integer): Boolean;` (1942-1945). With Setup's own
  credentials. True and `ewWaitUntilTerminated`: `ResultCode` is the exit code. False:
  `ResultCode` is the Windows error. A silent run changes nothing in it.
- `function ShellExec(const Verb, Filename, Params, WorkingDir: String; const ShowCmd:
  Integer; const Wait: TExecWait; var ErrorCode: Integer): Boolean;` (1982-1983). False:
  `ErrorCode` is the Windows error (SRC Setup.InstFunc.pas:754-758). True with a wait:
  the exit code, or 259 or -1 when none was to be had (SRC :760-763, 641-643).
- `function ShellExecAsOriginalUser(...)`, the same parameters (2002-2005). Inside
  `OpenMicrosoftPage`, unchanged. It may raise in unusual cases; that function catches it.
- `procedure ExtractTemporaryFile(const FileName: String);` (2032-2035). Into Setup's
  temporary folder, deleted when Setup exits. Raises on any failure.
- `function MsgBox(const Text: String; const Typ: TMsgBoxType; const Buttons: Integer):
  Integer;` (3251-3258). `MB_YESNO`, `MB_DEFBUTTON2`; returns `IDYES` or `IDNO`, 0 on
  failure (then `Cancel` becomes False: Setup stays open). Never suppressed (H
  isetup.xml:4530-4536); a silent run does not come to it, since `RuntimeCame` is set only
  on the page, which a silent run never shows.
- `function MulDiv(const Number, Numerator, Denominator: Integer): Integer;` (3617).
- `function ScaleY(Y: Integer): Integer;` (3151).
- `function FileExists(const Name: String): Boolean;` (1635).
- `function ExpandConstant(const S: String): String;` (182).
- `procedure Log(const S: String);` (3458).
- `function GetExceptionMessage: String;` (402).
- `function SysErrorMessage(ErrorCode: Cardinal): String;` (1503).
- `function IntToStr(I: Int64): String;` (1197).
- `procedure RaiseException(const Msg: String);` (371).
- `function WizardIsTaskSelected(const Tasks: String): Boolean;` (138).

Classes (H isxclasses.pas):

- `TWizardPage` (761-776): `ID: Integer` (read), `Caption`, `Description: String` (read
  write), `Surface: TNewNotebookPage` (read), `SurfaceWidth: Integer` (read).
- `TButton` (463-474): `Anchors`, `Caption`, `CommandLinkHint: String`, `ElevationRequired:
  Boolean`, `Font: TFont`, `Style: TButtonStyle` with `bsCommandLink` (461), `OnClick:
  TNotifyEvent`, all read write. `Default` and `Cancel` are left False.
- `TNewButton` (476-478): `function AdjustHeightIfCommandLink: Integer;`. It measures at the
  button's width, in dark mode with Setup's own drawing (SRC Components/NewCtrls.pas:
  148-176).
- `TNewStaticText` (600-614): `function AdjustHeight: Integer;`, `Anchors`, `AutoSize`,
  `Caption`, `ShowAccelChar`, `WordWrap`.
- `TControl` (210-236): `Left`, `Top`, `Width`, `Height`, `Visible`, `Enabled`, `Parent`,
  `procedure Update;`.
- `TWinControl` (240-250): `function CanFocus: Boolean;`.
- `TFont` (117-127): `Height: Integer` (read write).
- `TForm` (297-333): `ActiveControl: TWinControl` (read write).
- `TWizardForm` (879-966): `CancelButton`, `NextButton`, `BackButton: TNewButton` (read),
  `PageNameLabel`, `PageDescriptionLabel: TNewStaticText` (read), `CurPageID: Integer`
  (read).

## 6. What must stay true, and the lines that keep it

- **Setup itself is never elevated.** `PrivilegesRequired=lowest` is untouched (ISS 22).
  Nothing in section 5 starts Setup again or asks for rights for it.
- **The only elevated thing is Microsoft's signed bootstrapper, started with `runas` at one
  place.** K26, and no other line. The file is the bootstrapper from Setup's temporary folder
  (`Bootstrapper`), as today.
- **Reached only with the runtime read absent immediately before.** K23, and K25 on the line
  before K26.
- **And an explicit act of the user on that page in that very try, on the button with
  Windows' shield.** K3: the handler is the `OnClick` of `ShieldButton` and of nothing else.
  K2: that button always carries the shield, and the other button of that place never does
  (K4). K16: it shows only when the next run is the elevated one. K22: only while the page
  is current (K30 for the run as the user). One press, one run at most: the handler holds no
  loop.
- **A press counts only once the page has stood for a double click's time.** Added after the
  review, not in section 5: a click made before the page changed - the second click of a
  double click on the button without the shield, or one that waited while a handler ran - is
  not a press of the button that stands there now. `PaintPage` notes the tick of each draw;
  `Armed` refuses a press of *Install it* or *Try again* made sooner than
  `GetDoubleClickTime` after it, and logs that. *Open Microsoft's download page* is not held
  back: it elevates nothing. UNVERIFIED until a run, like the rest of section 9.
- **Entering the page, leaving it, Next, Back and a silent run never start it.** Entering:
  K8, K9 and K10 read, draw and set the focus, on *Cancel*. Leaving and *Back*: Setup's own, no
  script. *Next*: K12 reads and returns; K18 shows *Next* only when the runtime is there. A
  silent run: K7 skips the page, K21 and K29 refuse in the handlers.
- **No command-line switch can stand in for that act.** Setup's simulated clicks are on
  *Next* (SRC Setup.WizardForm.pas:3068-3074, 3104-3107); K7 keeps the page out of a silent
  run; no parameter of Setup's names a control of the script's. The page asks with no
  suppressible box.
- **In a silent run Setup stops with the runtime's stop and writes nothing.** K7, then K40
  and K41 inside `PrepareToInstall`; Setup's box and exit code 7 (2.5).
- **Nothing of Enfold's is written before the checks pass.** The page writes one file, the
  bootstrapper, into Setup's temporary folder, as `PrepareToInstall` did. Setup writes
  nothing of Enfold's before its first step, and that step still needs `Prepared` (K42, K46;
  ISS 728-731).
- **PrepareToInstall still reads the runtime again and stops when it is absent.** K40, K41.
- **It still wraps everything in its try..except.** K43, K45.
- **It still keeps the Prepared flag.** K42, K46.
- **The running check is still the last thing before the files.** K44.
- **An error raised in a button's handler is caught and shown as what happened.** K28, K35,
  K38, and `ShowError`.
- **A running Enfold is never killed.** `RunningCheck` is untouched; nothing on the page
  touches a process of Enfold's.
- **Microsoft's installer keeps its own window.** K26 and K33: `/install` alone, with
  `SW_SHOWNORMAL`. No `/silent`.
- **With Edge's machine-level updater, one question and one prompt.** K15: the first view is
  the question with the shield (3.2); K26 once per press. The run as the user is not made
  (K17: `UserButton` does not show).
- **Opening Microsoft's page starts the user's browser and elevates nothing.** K37:
  `OpenMicrosoftPage`, `ShellExecAsOriginalUser` with the verb `open`, unchanged.
- **The words are the owner's ruled ones wherever they still fit.** Section 3, and the list
  of 7.2.
- **Everything else of the script is untouched.** 5.1 lists all that goes; the opening of
  section 5 lists what stays.

## 7. What changes for the user, against commit 30180df

### 7.1 What the user sees that differs

1. The question is a page of the wizard, after *Select Additional Tasks*. It was a Windows
   task dialog after the click on *Install*.
2. The runtime is installed before *Install Enfold*, not after the click on *Install*. The
   list on *Install Enfold* no longer names it. After *Install*, nothing of the runtime shows.
3. One more click in the run that goes well: *Next* on the page that says the runtime is
   installed. That page did not exist; Setup went on by itself.
4. The no is the wizard's *Cancel*, with Setup's own "Leave Setup?" question, or *Back*. It
   was a choice of the dialog that ended on the stop page with *Back* and *Close*. Setup's
   exit code after a no is 2, not 7.
5. What happened is said on the same page, and *Try again* and *Open Microsoft's download
   page* are buttons on it. It was a second dialog.
6. Enter does not install on arrival: the focus is on *Cancel*. In the dialog Enter took the
   first choice. After a try, Enter takes *Try again*, as before.
7. No icon beside what happened.
8. Without Edge's machine-level updater: the run for the account alone needs a press of
   *Install it*. It ran with no question after *Install*.
9. A silent run on a PC without the runtime stops at once with the runtime's stop. Until now
   the dialogs showed and waited for a person even then.
10. *Cancel*, once the runtime came in this run, asks with words of its own (3.12).
11. The stop page for the runtime is reached only in a silent run or when the runtime went
    away; it has one reason, and says "Back twice".

Nothing differs when the runtime is present.

### 7.2 The words that changed from the ruled ones

Each as was / is / why.

1. Was: the choice `Do not install it`, note `Setup stops. Nothing is installed.` Is: the
   sentence `Or click Cancel to leave Setup. Nothing is installed.` Why: on a page the choice
   could only do what *Cancel* does (3.12).
2. Was: the choice `Stop Setup`, note `Nothing of Enfold's has been installed.` Is: the
   sentence `Or click Cancel to leave Setup. Nothing of Enfold's has been installed.` Why:
   the same.
3. Was, on the stop page: `Click Back to try again.` Is: `Click Back twice to try again.`
   Why: *Back* leads to *Install Enfold*; the page that installs the runtime is one more
   *Back* away.
4. Was, on the stop page: four reasons (`You chose not to install the WebView2 Runtime.`;
   the decline, with the sentences about an administrator; the failed run; the start that
   Windows refused). Is: one, `The WebView2 Runtime is not installed.` Why: those four are
   said on the page now; `PrepareToInstall` knows only that the runtime is absent. The
   sentences "If this account cannot give permission, an administrator of this PC can
   install the runtime once. After that, any account can install Enfold." are shown nowhere
   any more; the page's words after a decline are the ruled ones of the dialog.
5. Was, in the list of *Install Enfold*: `Installed first:` / `Microsoft Edge WebView2
   Runtime, by Microsoft's installer` / `Windows may ask for permission`. Is: nothing. Why:
   the runtime is installed before that page.
6. Was: `Enfold needs the WebView2 Runtime` and `Setup is waiting for your answer.` as the
   Preparing page's title and line behind a dialog. Is: the same words as the runtime page's
   own title and line; behind what happened, the line alone, under the ruled title of that
   state. Why: the page is the question now. Not a change of words; a change of place.

New words, where no ruled ones existed:

7. The question before the run as the user (3.3): `Microsoft's installer first tries to add
   it for your account alone, which needs no permission.` and the note `Windows does not ask
   for permission for this try.`
8. The installed view (3.11): its title, its line, its three sentences.
9. An error in a handler (3.10): `Setup could not run Microsoft's installer:`
10. *Cancel* after the runtime came (3.12): `Setup has not installed Enfold yet. If you leave
    now, only the WebView2 Runtime stays installed.` and `Leave Setup?`

Everything else is word for word as ruled: the question's text in both forms, *Install it*
and its note, both titles of what happened, the five texts of what happened, *Try again* and
its note, *Open Microsoft's download page* and its note, the words while Microsoft's
installer runs, the hints, the stop page's title, line and second paragraph but for "twice",
and the text a silent run shows.

## 8. The passes for the guest

The owner's guest: Windows 10 LTSC 2021 with Edge, the snapshot without the runtime (Edge's
machine-level updater is present), a test build made by hand, Setup started with `/LOG=`.
Each pass: what to do, then what to look at. Passes G1 to G12 once in light mode and once in
dark; G13 says what to compare.

- **G1. The runtime present** (the guest once it has the runtime). The page does not show: *Select
  Additional Tasks*, then *Install Enfold*. The list names no runtime. Enfold installs.
- **G2. The question.** *Next* on *Select Additional Tasks*. Look at: the page of 3.2, its
  title bold, the line under it, the mark at the top right; one command link with the shield
  and its note under the label; the sentence about *Cancel*; no *Next*; *Back* and *Cancel*.
  Nothing has started: no prompt, and the log holds no "was chosen". The focus: press Tab
  once and look where the focus mark goes (to *Install it*, from *Cancel*).
- **G3. Enter and Escape on arrival.** Come to the page by pressing Enter on the page before,
  and keep it pressed a moment. Look at: the "Leave Setup?" box at most, never Windows'
  prompt. Enter in the box: it closes, the page stays. Escape on the page: the same box.
  Then switch to another window and back, and press Enter: still the box, never the prompt.
- **G4. Yes.** Click *Install it*. Look at: the page changes at once to "Installing the
  WebView2 Runtime", its links are gone, *Back* and *Cancel* are grey, and it looks that way
  behind Windows' prompt too; one prompt, Microsoft's; Microsoft's window with its progress;
  when it closes, Setup is in front again and says "The WebView2 Runtime is installed" and
  "Microsoft's installer added it for the whole PC."; *Next* is there and has the focus.
  *Next*: *Install Enfold*, with no runtime in its list. *Install*: Enfold installs. One
  question, one prompt.
- **G5. By keyboard.** As G4, with Tab and Space on *Install it*.
- **G6. Declined.** *Install it*, then No at Windows' prompt. Look at: the page of 3.6;
  *Try again* has the focus; the log's Windows error (1223 expected). Enter: the prompt
  again. Yes: as G4.
- **G7. Closed in Microsoft's window.** Accept the prompt, close Microsoft's window. Look at:
  the page of 3.7, the hint, the code. Write the code down. Do it twice: the second time the
  title says "still".
- **G8. No network.** Adapter off, *Install it*, Yes. Look at: the code and the hint. Adapter
  on, *Try again*: installed.
- **G9. Microsoft's page.** After a decline: *Open Microsoft's download page*. Look at: the
  browser opens Microsoft's page, not elevated; the page's text changes (3.9), the title
  stays. Install the runtime from the browser. Back in Setup, *Try again*: no prompt; "Setup
  looked again and found it on this PC."; *Next*.
- **G10. Cancel and Back.** On the question, *Cancel*: Setup's "Leave Setup?"; Yes: exit code
  2, no program folder, no entry, no shortcut. On the question, *Back*, then *Next*: the page
  again, as it was left. After a failure, *Back* and *Next*: what happened is still shown,
  and the focus is on *Cancel*, not on *Try again*.
- **G11. Cancel after the runtime came.** After G4's "is installed", *Cancel* there, and
  again on *Install Enfold*. Look at: the words of 3.12, No as the default. No: stays. Yes:
  exit code 2; the runtime stays installed.
- **G12. After the runtime came.** From *Install Enfold*, *Back*: *Select Additional Tasks*,
  not the runtime page. *Next*: *Install Enfold*.
- **G13. Dark, light and scaling.** G2, G4, G6 and "is installed" in both modes, at 100 and
  at 150 per cent. Look at: the command links (the outline under the mouse and with the
  focus, the label larger than the note, the note readable, the shield in place of the
  arrow); the same size of label in light and dark; the text and both links and the sentence
  all inside the page in the longest state (G7 with a code, or 3.8); the grey of *Back* and
  *Cancel* during the run. Once under a high-contrast theme.
- **G14. A standard account.** Cancel the credentials prompt: the page of 3.6. *Try again*
  and an administrator's password: installed, and Enfold installs for the standard account.
- **G15. Silent.** `/SILENT` and `/VERYSILENT`, each with and without `/SUPPRESSMSGBOXES`,
  runtime absent. Look at: no page, no prompt, Microsoft's installer never starts; without
  the switch a box with the reason, the sentence and the address; exit code 7 each time;
  nothing written. With the runtime present: installs silently.
- **G16. The forced-error build**, on a machine with the runtime: the stop as before, one
  *Close*, no *Back*, no link.
- **G17. Running Enfold.** With Enfold running and the runtime present: *Install*, the Retry
  box, as before.
- **G18. The runtime's stop in a normal run** (optional; it needs the runtime removed while
  Setup stands on *Install Enfold*, on the guest only). *Install*: the stop page of 3.14.
  *Back*, *Back*: the runtime page with the question.
- **G19. No machine-level updater** (a guest without Edge's updater, if one can be made). The
  question of 3.3, no shield. *Install it*: Microsoft's window, no prompt; "added it for your
  account alone". Again from the snapshot, closing Microsoft's window: the question of 3.4
  with the shield, the focus on *Cancel*, and no prompt until *Install it* is pressed.

## 9. What is UNVERIFIED until a run

The compile settled the names and types of everything in section 5. A run settles the rest.

1. How command links look on a wizard page: in light mode (Windows draws them) and in dark
   (Setup draws them), the label's size in each, the shield, the heights that
   `AdjustHeightIfCommandLink` gives. G2, G13. If the label is too large in light mode, the
   font line of `NewCommandLink` is made to depend on the style.
2. The focus on *Cancel* on arrival, Tab from there to the command link, the focus after a
   press, and that it is not on the shield button when Setup's window is left and comes
   back. G2, G3, G5, G6, G10. If it ever lands on the shield button by itself, that is a
   fault to repair before release, not a matter of look.
3. That the running view is painted before Windows' prompt (`PaintNow`), and that Setup is
   in front again when Microsoft's window has closed. G4. If Setup stays behind, the handler
   ends with `BringToFrontAndRestore` (H isxfunc.xml:3700).
4. *Back* and *Cancel* grey during the run and alive after it; the window's close button
   dead during the run. G4.
5. That hiding the pressed button from inside its own `OnClick` leaves nothing odd behind,
   in both modes. G4, G6.
6. The fit of the longest state inside the page, at 100 and 150 per cent. G13. If it does not
   fit, the gaps of `PaintPage` shrink first.
7. The Windows error of a declined prompt (1223 expected), and of a cancelled credentials
   prompt. G6, G14. As before.
8. The bootstrapper's exit codes and so the hints. G7, G8. As before.
9. The path of a silent run, its box and its exit code. G15. Read in the source; never run.
10. The box after the runtime came: its look, its caption (the script's box carries Setup's
    caption "Enfold Setup", not "Exit Setup"). G11.
11. Everything about the button without the shield (3.3, 3.4, the sentence after a run for
    the account alone). G19. The guest has the updater, so this is seen only if such a
    machine can be made.
12. `ExtractTemporaryFile`, `Exec` and `ShellExec` called from a button's `OnClick` on a
    wizard page before the install. The help sets no time for them; its own example calls
    `ExtractTemporaryFile` from `InitializeSetup` (H isxfunc.xml:2041-2050). G4.
13. That a title or line set through `TWizardPage.Caption` and `Description` while the page
    is current shows at once. Read in the source (SRC Setup.WizardForm.pas:655-673). G4.
14. The runtime's stop in a normal run, and *Back* twice from it. G18.

## 10. The sentences of docs/APP.md section 14 that change

Line numbers are APP.md's at 30180df.

1. **The pages** (6342-6344). Today: "The installer's pages are, in order, Inno's *Select
   Additional Tasks* (one box, *Create a desktop shortcut*, unticked), *Install Enfold* (what
   is installed and where), the progress, and Finish with *Run Enfold*". New: after "unticked)"
   insert ", on a PC without the WebView2 Runtime a page that installs it (below),".
2. **When the runtime is looked for** (6357-6358). Today: "Before the files, the Evergreen
   runtime is looked for ... and Microsoft's bootstrapper is run when it is absent, online
   only, as SCOPE says". New: "The Evergreen runtime is looked for ... when the wizard comes
   to the page after *Select Additional Tasks*, and once more before the files. When it is
   absent that page is shown, a page of the wizard's own (ruled 2026-12-14), and Microsoft's
   bootstrapper is run from it, only when the user presses the page's button, online only, as
   SCOPE says".
3. **The run as the user** (6362-6363). Today: "first as the user (a per-user runtime, no
   prompt), its exit code written into Setup's log". New: "first, at a press of *Install it*
   that carries no shield, as the user (a per-user runtime, no prompt), its exit code written
   into Setup's log".
4. **The question** (6372-6377). Today: from "but only after asking (the user's ruling,
   2026-09-30; its shape and words ruled on 2026-12-13): a task dialog, *Enfold needs the
   WebView2 Runtime*" to "and one more for each *Try again* the user chooses." New: "but only
   after asking (the user's ruling, 2026-09-30; its words ruled on 2026-12-13, its place on
   2026-12-14): the page, *Enfold needs the WebView2 Runtime*, says what the runtime is and
   why Windows will ask, and carries one button named by what it does, *Install it*, with
   Windows' shield; the wizard's *Next* is not shown until the runtime is there, and *Cancel*
   is the no, which the page says; on arrival the focus is on *Cancel*, so Enter installs
   nothing; each press of the button with the shield shows one UAC prompt, Microsoft's signed
   bootstrapper's, not Enfold's: one in an install that goes well, and one more for each *Try
   again* the user chooses."
5. **What happened, and the stop** (6377-6394). Today: from "A declined prompt, an installer
   that ran and failed, or one that Windows could not start brings a second task dialog" to
   "The stops that are not about the runtime keep one *Close*." New: "A declined prompt, an
   installer that ran and failed, or one that Windows could not start changes the same page
   to *The WebView2 Runtime is not installed yet*: what happened, in plain words (a hint where
   the exit code is known, the code in hexadecimal; Windows' own error when it could not
   start), and two buttons, *Try again* (Setup looks for the runtime first, then runs
   Microsoft's installer elevated once more) and *Open Microsoft's download page* (the
   browser, as the user). Once the runtime is there the page says *The WebView2 Runtime is
   installed* and shows *Next*. A stop ends on **Inno's Preparing page, rewritten** (no
   progress bar, no details list, since a progress page left standing reads as a hang, the
   user's second test, 2026-09-30), titled *Enfold was not installed*: the text says that
   nothing was installed, which is true of Enfold, the check running before any file, key or
   shortcut of Enfold's is written, and why. For the runtime the stop is reached only when it
   is not found as Setup gets ready, in a silent run or after it went away: the reason,
   Microsoft's page for end users as a link, *Back* (twice, to the page that installs it) and
   *Close*; no *Run Enfold* box. The stops that are not about the runtime keep one *Close*."
6. **What was written by then** (6395-6397). Today: "(Microsoft's installer may by then have
   installed the runtime;". New: "(Microsoft's installer, run from the page before, may by
   then have installed the runtime, and *Cancel* asked after that says so: "Setup has not
   installed Enfold yet. If you leave now, only the WebView2 Runtime stays installed.";".
7. **An error that is caught** (6399-6402). Today: "an error raised while Setup gets ready
   (the bootstrapper that cannot be unpacked, for one) is caught and is a stop of the same
   kind, *Setup could not get ready:* with the error's own words". New: "an error raised on
   the runtime page (the bootstrapper that cannot be unpacked, for one) is caught there and
   shown on the page as what happened, *Setup could not run Microsoft's installer:* with the
   error's own words; an error raised while Setup gets ready is caught and is a stop of the
   same kind, *Setup could not get ready:* with the error's own words".
8. **A silent install** (6412-6414). Today: "Run all the same, both dialogs wait for a
   person: no switch answers them." New: "Run all the same on a PC without the runtime, it
   installs nothing: the page is not shown, since nobody could press its button, and Setup
   stops before the files with the runtime's stop, exit code 7; no switch presses that
   button."
9. **The clean-machine test** (6520-6523). Today: "install (the bootstrapper runs; its
   question answered *No*; its prompt declined)". New: "install (the runtime page; *Cancel*
   there; its prompt declined, then *Try again*)".

Outside APP.md, the same change needs an entry in `docs/DECISIONS.md` (the ruling of
2026-12-14 and what it amends: the dialogs of 2026-12-13, "Enter takes the first choice", the
list on *Install Enfold*, the stop page's reasons), a note at the head of
`docs/research/installer-runtime-flow.md` that this addendum replaces its dialogs, and the
passes and mocks of `docs/research/installer-inno.md` that show the question (S10, S12, its
3.3, T1 to T3, T14). The head comment of `[Code]` in `enfold.iss` is rewritten with the
script.
