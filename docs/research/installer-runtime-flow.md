# The WebView2 Runtime step: a question, a second chance, a way back

**Ruled by the owner on 2026-12-13**, the day it was written, after their own words on the
step as it stood: the message after a decline "looks very crude, and it lacks an explanation
and an option for the user to launch the install again". The three questions of section 9:

1. **The tone.** Asked which tone, the owner chose the shorter, and then said of the three
   states they had been shown (the question, the dialog after a decline, the last page):
   "the third needs no change, it is just right; the first two can be shorter." So the
   stop page keeps the words of 3.2, and the two dialogs take the words below, which
   replace those of 3.2, 3.3 and the mocks of 3.4 wherever they differ. The *Install Enfold*
   page's list stays as today (3.3). Hints, codes and Windows' own error text are as in 3.2.

   The question. Instruction: `Enfold needs the WebView2 Runtime`. Text: `Microsoft's
   WebView2 Runtime draws Enfold's window, and this PC does not have it. Microsoft's
   installer adds it for the whole PC, so Windows asks for permission.` After the run as the
   user, between the two sentences: `A try for your account alone did not work.` Choices:
   `Install it` (the shield; note `Windows asks for permission next.`) and `Do not install
   it` (note `Setup stops. Nothing is installed.`).

   After a try that did not install it. Instruction: `The WebView2 Runtime is not installed
   yet`, and from the second time `The WebView2 Runtime is still not installed`. Text, by
   what happened: the prompt declined, `Windows did not get permission, so Microsoft's
   installer did not run. On a standard account, Windows asks for an administrator's
   password.`; a run that left it missing, `Microsoft's installer ran, but the runtime is
   still missing. {hint}` and, with a code, `It reported code {code}.` (`It reported code
   {code} when it ran for your account alone.` when only that run has one); Windows could
   not start it, `Windows could not start Microsoft's installer (Windows error {n}):`,
   Windows' own text, then `This PC's settings or its security software may block it.`;
   after the page was opened, `Microsoft's page is open in your browser. Install the
   runtime there, then choose Try again.`; the browser did not open, `The browser did not
   open. Microsoft's page is at:`, the address, then `Install the runtime from there, then
   choose Try again.` Choices: `Try again` (the shield; note `Windows asks for permission
   again.`), `Open Microsoft's download page` (note `Install the runtime there, then choose
   Try again.`), `Stop Setup` (note `Nothing of Enfold's has been installed.`).
2. **The stop page keeps *Back* for the runtime's stops**, as recommended; the other stops
   keep their one *Close*. This amends "one *Close*" of 2026-09-30.
3. **Microsoft's address is the end-user page**,
   `https://developer.microsoft.com/microsoft-edge/webview2/consumer/`, as recommended.

A specification, written before the ruling. Nothing was built, compiled or run for it, and
no file of the repository was written by the study. Read on 2026-12-13 against
`build/windows/inno/enfold.iss`,
docs/APP.md section 14, docs/research/installer-inno.md and docs/DECISIONS.md. The work began
at ada26e8 while another workflow added the desktop-shortcut page; that change is now 5112b45,
and the line numbers here are those of 5112b45. It did not touch the runtime step.

How to read the citations:

- **H file:line** is Inno Setup's help source at the tag `is-7_1_1`
  (https://github.com/jrsoftware/issrc/tree/is-7_1_1/ISHelp).
- **SRC file:line** is Inno Setup's source at the same tag, under `Projects/Src/`.
- **ISS n** is a line of today's `enfold.iss`. The numbers move when the file is edited.
- **MS** is a page of Microsoft's, listed at the end of 3.6.
- **UNVERIFIED** means read but not seen in a run. Section 7 says what settles each.

Every statement about Inno Setup here was read again for this document, on the help or the
source line it cites, version 7.1.1. Where the two earlier designs or their ground were
wrong, `judge.md` (beside this file in the scratch folder) has the correction and the line.

## 1. The verdict

Keep the step inside `PrepareToInstall`. Replace the Yes/No box and the instant stop with two
task dialogs. The first asks before Windows can: what the runtime is, why Windows will ask,
two named choices, Windows' shield on *Install the runtime*. The second comes after a declined
prompt or a failed run. It says what happened and offers *Try again*, *Open Microsoft's
download page* and *Stop Setup*. Only the user's own stop reaches the page *Enfold was not
installed*. That page gains a link and keeps *Back*, so Install can be clicked again. Every
ruling holds as written. The page design looked calmer, but it moves the consent onto a
wizard button and adds a second code path.

## 2. The step today, and what the owner asked

### 2.1 Today

When the runtime is absent (ISS 157-169, 268-330, 365-396; APP.md 6357-6408):

1. The *Install Enfold* page lists "Installed first: / Microsoft Edge WebView2 Runtime, by
   Microsoft's installer / Windows may ask for permission".
2. After Install, the Preparing page reads "Installing the WebView2 Runtime / Microsoft's
   installer shows its progress in its own window."
3. Microsoft's bootstrapper runs as the user, unless Edge's machine-level updater is on the
   machine. Then that run is skipped, since it cannot succeed.
4. If the runtime is still absent, a plain box asks "Enfold needs the Microsoft Edge WebView2
   Runtime. Install it now? Windows will ask for permission - it is Microsoft's installer."
   with Yes and No. Yes runs the bootstrapper elevated: one UAC prompt, Microsoft's.
5. No, a declined prompt, or a failed or cancelled Microsoft installer each END Setup on the
   page "Enfold was not installed / Nothing was installed on this computer.", with one
   paragraph of cause, Microsoft's address as plain text, "Click Close to leave Setup." and one
   Close. The user must start the installer again.

The words came from the NSIS installer and were ruled on 2026-09-30.

### 2.2 The request

The owner, 2026-12-13, after the guest passed ("the UAC prompt appeared once and it was
Microsoft's; the other behaviours were as expected"): when the user declines the prompt or
the install, the message that comes back looks crude. It lacks an explanation, and it lacks a
way to start the install again. The new installer should have a UI and wording that are
friendly and easy to understand.

So three things are asked for: say why, before and after; make a no or a slip cheap to undo;
look like the modern wizard.

### 2.3 What must stay true

These are the rulings. Section 3.5 marks where the script keeps each.

- **R1** Setup itself is never elevated (per user, `asInvoker`).
- **R2** The only elevated thing is Microsoft's signed bootstrapper. It is reached only with
  the runtime found absent and a visible consent of the user in this very run of Setup.
- **R3** A consent given once covers a retry only when the user asks for the retry.
- **R4** Nothing of Enfold's is written before the checks pass. A stop writes nothing.
- **R5** No command-line switch answers a question or skips a stop.
- **R6** A running Enfold is never killed. The running check is the last thing before the
  files.
- **R7** An error raised in `PrepareToInstall` is a stop, never a fall-through (the
  `try..except` and the `Prepared` flag).
- **R8** Microsoft's installer keeps its own window (no `/silent`).
- **R9** With Edge's machine-level updater present, the user meets one question and one prompt.
- **R10** The house voice for every word. Light or dark with Windows.

## 3. The design

Two dialogs, both made with `TaskDialogMsgBox` (H isxfunc.xml:3285):

- **Q, the question.** Shown right before the first elevated run. Two choices.
- **W, what happened.** Shown after an elevated run that left the runtime absent. Three
  choices.

The stop page stays for the user's own stop. Nothing else of the installer moves.

### 3.1 The flow, case by case

**C1. The runtime is present.** Nothing of this design shows. The Preparing page reads
"Getting ready" for a moment, then the running check, then the files. As today.

**C2. Absent, Edge's machine-level updater present** (the guest: a Windows 10 with Edge).

1. The *Install Enfold* page lists the runtime under "Installed first" (3.2.1).
2. Install. The Preparing page reads "Enfold needs the WebView2 Runtime / Setup is waiting
   for your answer." Q opens over it.
3. *Install the runtime*. The page changes to "Installing the WebView2 Runtime". Windows'
   prompt appears, for Microsoft's signed bootstrapper. Yes.
4. Microsoft's window shows its progress. Setup waits.
5. The runtime is there. "Getting ready", the running check, the files.

One question, one prompt (R9).

**C3. Absent, no machine-level updater.**

1. As C2 step 1.
2. Install. "Installing the WebView2 Runtime". Microsoft's bootstrapper runs as the user, in
   its own window, with no question and no prompt. As today.
3. The runtime is there: go on. The user met no question at all.
4. Still absent (it failed, or its window was closed): Q opens, with one more sentence that
   says Setup already ran Microsoft's installer for this account alone. From here as C2.

**C4. The user says no at the question.** *Do not install it*, Escape, or the dialog's X.
Setup stops on the page *Enfold was not installed* with the reason "You chose not to install
the WebView2 Runtime.", the link, *Back* and *Close*. W does not show: the user answered with
the facts in front of them, and asking again would nag. *Back* leads to *Install Enfold*;
Install there runs everything again, Q included. *Close* leaves with exit code 7.

**C5. The user declines Windows' prompt.** `ShellExec('runas')` returns False with 1223. W
opens at once: "The WebView2 Runtime is not installed yet", "Windows did not get permission,
so Microsoft's installer did not run.", and the three choices. A slip is one click from being
undone: *Try again* brings Windows' prompt back.

**C6. The user cancels in Microsoft's window.** The elevated run started and ended with a
code; the runtime is absent. W opens with "Microsoft's installer ran, but the runtime is still
missing.", a hint chosen by the code, and the code itself.

**C7. Microsoft's installer fails** (no network, another install running, a policy, anything
else). As C6. The hint is specific where the code is known and general otherwise (3.2.5).

**C8. Windows cannot start Microsoft's installer** (`ShellExec` False with a code other than
1223: a policy that blocks it, for one). W opens with Windows' own error text and number.

**C9. A standard account.** Windows' prompt asks for an administrator's name and password.
Typed by an administrator: as C2 from step 4. Cancelled: 1223, the same as a decline, and the
two cannot be told apart. W's words for a decline therefore cover both: they say that an
administrator can type the password after *Try again*.

**C10. A second and a third try.** *Try again* is the user's own request (R3). Setup looks
for the runtime first. Present (installed from the browser meanwhile): go on, no prompt.
Absent: the elevated run again, so Windows asks again. Its outcome brings W back or goes on.
There is no automatic retry and no limit. From the second failure on, W's first line reads
"is still not installed", so the user sees that the answer is new.

**C11. *Open Microsoft's download page*.** The default browser opens Microsoft's page for end
users, as the user, with nothing elevated. W comes back with "Microsoft's page is open in your
browser. Install the runtime there, then choose Try again. Setup waits here." If the browser
did not open, W says so and shows the address as text. Opening the page is no consent to
anything.

**C12. *Stop Setup* in W** (or Escape, or X). The stop page, with the reason for the last
thing that happened. *Back* and *Close* as in C4.

**C13. Back from the stop page.** *Install Enfold* again. Install runs `PrepareToInstall`
again from its first line: the registry read, the as-user run where it applies, Q, and so on.
A fresh consent each time.

**C14. A silent run.** Section 5.

### 3.2 Every word

Chosen tone: the fuller words for Q, the one place the user decides and has not met the
subject; the shorter words for W and the stop page, where the user already knows what the
runtime is. The other tone is in 3.3, for the owner. `{code}` is the exit code as Microsoft
writes it (`0x80040719`), `{n}` a Windows error number, `{msg}` Windows' own text for it.

#### 3.2.1 The *Install Enfold* page, when the runtime is absent

The last block of the list (today: "Installed first:" and two lines):

```
Installed first, by Microsoft's installer:
      Microsoft Edge WebView2 Runtime (draws Enfold's window)
      Windows may ask for permission; Setup asks you first
```

#### 3.2.2 The Preparing page while the step runs

- While a dialog is open. Title: `Enfold needs the WebView2 Runtime`. Line: `Setup is waiting
  for your answer.` No body.
- While Microsoft's installer runs (as the user, or elevated). Title: `Installing the WebView2
  Runtime`. Line: `Microsoft's installer shows its progress in its own window.` Body: `Enfold
  needs Microsoft's WebView2 Runtime to draw its window. Setup goes on when Microsoft's
  installer has finished.`
- Afterwards, as today: `Getting ready` / `Setup checks what Enfold needs before it changes
  anything.`

#### 3.2.3 Q, the question

Caption `Enfold Setup` (as every box of Setup's, ISS 56). No icon. The shield is on the first
choice. Enter takes the first choice, as Enter takes Yes today. Escape and X take the second.

- Instruction: `Install Microsoft's WebView2 Runtime?`
- Text, first paragraph: `Enfold uses this free component from Microsoft to draw its window.
  Most PCs already have it. This one does not.`
- Text, second paragraph, when nothing was tried yet (C2): `Microsoft's installer adds it for
  every account on this PC, so Windows will ask for your permission. The request comes from
  Microsoft's installer, not from Enfold.`
- Text, second paragraph, after the run as the user (C3): `Setup ran Microsoft's installer
  for your account alone, and the runtime is still missing. Adding it for every account on
  this PC needs your permission, so Windows will ask for it. The request comes from
  Microsoft's installer, not from Enfold.`
- First choice, with the shield: `Install the runtime`. Its note: `Windows asks for
  permission. Microsoft's installer then downloads the runtime and shows its progress in its
  own window.`
- Second choice: `Do not install it`. Its note: `Enfold cannot run without it, so Setup
  stops. Nothing has been installed.`

#### 3.2.4 W, what happened

Caption `Enfold Setup`. The shield is on the first choice. Enter takes the first choice.
Escape and X take the third. Icon: the information mark after a decline; the warning triangle
after a failure or a start that Windows refused.

- Instruction, first time: `The WebView2 Runtime is not installed yet`
- Instruction, from the second failure on: `The WebView2 Runtime is still not installed`

The text, by what happened:

- **Declined** (1223). `Windows did not get permission, so Microsoft's installer did not
  run.` Then: `If Windows asked for an administrator's password, an administrator of this PC
  can type it after Try again. Once the runtime is installed, Enfold installs on any account
  with no prompt.`
- **Failed** (it ran; the runtime is absent). `Microsoft's installer ran, but the runtime is
  still missing. {hint}` Then, when there is a code: `Microsoft's installer reported code
  {code}.` When only the run as the user has one: `Microsoft's installer reported code {code}
  when it ran for your account alone.`
- **Not started** (another Windows error). `Windows could not start Microsoft's installer
  (Windows error {n}):` and `{msg}` on its own line. Then: `This PC's settings or its security
  software may block it. Whoever manages this PC can install the runtime from Microsoft's
  page.`
- **After the page was opened** (the text is replaced; the instruction stays). `Microsoft's
  page is open in your browser. Install the runtime there, then choose Try again. Setup waits
  here.`
- **The browser did not open.** `The browser did not open. Microsoft's page is at:` then the
  address on its own line, then: `Install the runtime from there, then choose Try again. Setup
  waits here.`

The three choices, the same every time:

- First, with the shield: `Try again`. Note: `Setup looks for the runtime first. If it is
  still missing, Windows asks for permission again.`
- Second: `Open Microsoft's download page`. Note: `Install the runtime from your browser,
  then come back and choose Try again.`
- Third: `Stop Setup`. Note: `Nothing of Enfold's has been installed. You can go back, or run
  this installer later.`

#### 3.2.5 The hint, by Microsoft's exit code

A hint only. The code is always shown and logged. Microsoft documents no exit codes for the
bootstrapper; the table follows the numbering of Google Omaha, which the two codes seen on
the guest match, and Microsoft's list of Edge Update errors. UNVERIFIED which code each case
gives (section 7). An unknown code gets the general hint, which is true of every failure.

- `0x80040810`: `Its window was closed before it finished.`
- `0x80040801`, `0x80040815`, `0x80072EE7`, `0x80072EFE`, `0x80072F8F`: `It could not reach
  Microsoft's servers. Check that this PC is online.`
- `0x80070652`, `1618`: `Another installation was running. Wait for it to finish.`
- `0x80040812`: `This PC's settings do not allow it. Whoever manages this PC can install the
  runtime.`
- Anything else, or no code: `It needs an internet connection, and it stops if its window is
  closed.`

#### 3.2.6 The stop page, for the runtime's stops

- Title: `Enfold was not installed` (as today). Line: `Nothing was installed on this
  computer.` (as today).
- Body: the reason, a blank line, then: `Enfold needs Microsoft's WebView2 Runtime to draw its
  window. Click Back to try again. Or install the runtime from Microsoft's page, then run this
  installer again:`
- Under it, a link that opens the browser. Its text is the address itself:
  `https://developer.microsoft.com/microsoft-edge/webview2/consumer/`
- Buttons: `< Back` (Setup's own caption) and `Close`.

The reason:

- The user's no at Q: `You chose not to install the WebView2 Runtime.`
- Declined: `Windows did not get permission, so Microsoft's installer did not run. If this
  account cannot give permission, an administrator of this PC can install the runtime once.
  After that, any account can install Enfold.`
- Failed: `Microsoft's installer ran, but the runtime is still missing. {hint}` and then `It
  reported code {code}.` or `It reported code {code} when it ran for your account alone.`
- Not started: `Windows could not start Microsoft's installer (Windows error {n}):` and
  `{msg}` on its own line.

The other stops keep their words and their one *Close*: Enfold running and Cancel chosen, a
folder that cannot be written, "Setup could not get ready:".

#### 3.2.7 The text `PrepareToInstall` returns

A silent run shows this text in a box, and Setup's log records it, so it carries the address
itself: the reason, a blank line, then `Enfold needs Microsoft's WebView2 Runtime to draw its
window. Install the runtime from Microsoft's page, then run this installer again:` and the
address on its own line. On the page of a normal run the script replaces it with 3.2.6.

#### 3.2.8 Lines for the log (not shown to the user)

Setup logs each box with its text and the button's own name ("User chose OK.", SRC
Setup.MainFunc.pas:2619-2638), which says little. The script adds: `The question: Install
the runtime was chosen.` / `Stopped: the WebView2 Runtime was not installed (Do not install
it was chosen).` / `WebView2 bootstrapper (elevated, try N) exit code: {code}` /
`The elevated run did not start (try N, Windows error N).` / `Try again was
chosen.` / `Microsoft's page was opened.` / `The browser did not open (Windows error N).` /
`The WebView2 Runtime is present; no elevated run.` / `Stopped: Stop Setup was chosen after
(declined | failed | not started).`

### 3.3 The other tone

For the owner's choice (question 1). Everything not listed here is the same in both tones.

**The *Install Enfold* page, as today:** `Installed first:` / `Microsoft Edge WebView2
Runtime, by Microsoft's installer` / `Windows may ask for permission`.

**Q, shorter.**

- Instruction: `Enfold needs the WebView2 Runtime`
- Text: `Microsoft's WebView2 Runtime draws Enfold's window, and this PC does not have it.
  Microsoft's installer adds it for the whole PC, so Windows asks for permission.` After the
  run as the user, between the two sentences: `A try for your account alone did not work.`
- `Install it`, note `Windows asks for permission next.`
- `Do not install it`, note `Setup stops. Nothing is installed.`

**W, fuller.**

- Declined: `Windows asked for permission to run Microsoft's installer, and the prompt was
  closed without a Yes. Microsoft's installer did not run, and nothing was changed.` Then: `If
  you use a standard account, Windows asks for an administrator's name and password. Someone
  with an administrator account can choose Try again and type them, or install the runtime
  once from Microsoft's page. After that, Enfold installs on any account of this PC with no
  prompt.`
- Failed: `Microsoft's installer ran, but the WebView2 Runtime is still not on this PC.
  {hint}` Then: `If you ask someone for help, tell them Microsoft's installer reported code
  {code}.`
- Not started: `Windows did not let Microsoft's installer start (Windows error {n}):` and
  `{msg}`. Then: `This often means that this PC's settings or its security software block
  installers. Whoever manages this PC can install the runtime from Microsoft's page. After
  that, Enfold installs with no prompt.`
- After the page was opened: `Microsoft's page for the WebView2 Runtime is open in your
  browser. Download and install the runtime there. When it has finished, come back and choose
  Try again. Setup waits here until you do.`
- `Try again`, note `Setup looks for the runtime first. If it is still missing, Microsoft's
  installer runs again and Windows asks for your permission.`
- `Open Microsoft's download page`, note `Microsoft's own page for the runtime opens in your
  browser. Install it there, then come back and choose Try again.`
- `Stop Setup`, note `Nothing of Enfold's has been installed. You can go back and try again,
  or run this installer another day.`

**The stop page, fuller reasons.**

- The user's no: `You chose not to install the WebView2 Runtime, so Setup stopped before it
  installed anything.`
- Declined: `Windows asked for permission to run Microsoft's installer and did not get it. If
  this account cannot give permission, someone with an administrator account on this PC can
  install the runtime once. After that, any account can install Enfold.`

### 3.4 Text mocks of every state

Approximate. `[S]` is Windows' shield, `->` a command link's arrow, `(Enter)` the default.
In light mode the dialogs are Windows' own task dialogs; in dark mode Inno draws the same
parts itself (H isetup.xml:6562-6564; SRC Shared.TaskDialogFunc.pas:203-212).

**M1. The *Install Enfold* page, runtime absent.**

```
+- Enfold Setup --------------------------------------------------- _ [] X -+
|  Install Enfold                                                  [mark]   |
|  Setup installs Enfold 0.1.0 for your Windows account only.               |
|---------------------------------------------------------------------------|
|  Click Install to continue. A vault and settings you already have are     |
|  not changed.                                                             |
|  +---------------------------------------------------------------------+  |
|  | Program folder:                                                     |  |
|  |       C:\Users\Jane\AppData\Local\Programs\Enfold                   |  |
|  |                                                                     |  |
|  | Also set up:                                                        |  |
|  |       A Start menu shortcut                                         |  |
|  |       .efd archives open with Enfold                                |  |
|  |                                                                     |  |
|  | Installed first, by Microsoft's installer:                          |  |
|  |       Microsoft Edge WebView2 Runtime (draws Enfold's window)       |  |
|  |       Windows may ask for permission; Setup asks you first          |  |
|  +---------------------------------------------------------------------+  |
|                                      [ < Back ]  [ Install ]  [ Cancel ]  |
+---------------------------------------------------------------------------+
```

**M2. The Preparing page behind a dialog.**

```
|  Enfold needs the WebView2 Runtime                               [mark]   |
|  Setup is waiting for your answer.                                        |
|---------------------------------------------------------------------------|
|                                                                           |
|                                                             ( Cancel )    |
```

**M3. Q, the question (C2).**

```
+- Enfold Setup ------------------------------------------------------- X -+
|                                                                          |
|  Install Microsoft's WebView2 Runtime?                                   |
|                                                                          |
|  Enfold uses this free component from Microsoft to draw its window.      |
|  Most PCs already have it. This one does not.                            |
|                                                                          |
|  Microsoft's installer adds it for every account on this PC, so Windows  |
|  will ask for your permission. The request comes from Microsoft's        |
|  installer, not from Enfold.                                             |
|                                                                          |
|  -> [S] Install the runtime                                    (Enter)   |
|         Windows asks for permission. Microsoft's installer then          |
|         downloads the runtime and shows its progress in its own window.  |
|                                                                          |
|  ->     Do not install it                                                |
|         Enfold cannot run without it, so Setup stops. Nothing has been   |
|         installed.                                                       |
+--------------------------------------------------------------------------+
```

In C3 the second paragraph is the one that begins "Setup ran Microsoft's installer for your
account alone".

**M4. The Preparing page while Microsoft's installer runs.**

```
|  Installing the WebView2 Runtime                                 [mark]   |
|  Microsoft's installer shows its progress in its own window.              |
|---------------------------------------------------------------------------|
|  Enfold needs Microsoft's WebView2 Runtime to draw its window. Setup      |
|  goes on when Microsoft's installer has finished.                         |
|                                                                           |
|                                                             ( Cancel )    |
```

**M5. W after a declined prompt (C5, C9).**

```
+- Enfold Setup ------------------------------------------------------- X -+
|                                                                          |
|  [info]  The WebView2 Runtime is not installed yet                       |
|                                                                          |
|          Windows did not get permission, so Microsoft's installer did    |
|          not run.                                                        |
|                                                                          |
|          If Windows asked for an administrator's password, an            |
|          administrator of this PC can type it after Try again. Once the  |
|          runtime is installed, Enfold installs on any account with no    |
|          prompt.                                                         |
|                                                                          |
|  -> [S] Try again                                              (Enter)   |
|         Setup looks for the runtime first. If it is still missing,       |
|         Windows asks for permission again.                               |
|  ->     Open Microsoft's download page                                   |
|         Install the runtime from your browser, then come back and        |
|         choose Try again.                                                |
|  ->     Stop Setup                                                       |
|         Nothing of Enfold's has been installed. You can go back, or run  |
|         this installer later.                                            |
+--------------------------------------------------------------------------+
```

**M6. W after a failure, here with no network, second time (C7, C10).** The three choices
are those of M5.

```
|  [warn]  The WebView2 Runtime is still not installed                     |
|                                                                          |
|          Microsoft's installer ran, but the runtime is still missing.    |
|          It could not reach Microsoft's servers. Check that this PC is   |
|          online.                                                         |
|                                                                          |
|          Microsoft's installer reported code 0x80072EE7.                 |
```

**M7. W when Windows could not start the installer (C8).** Choices as M5.

```
|  [warn]  The WebView2 Runtime is not installed yet                       |
|                                                                          |
|          Windows could not start Microsoft's installer (Windows error    |
|          1260):                                                          |
|          This program is blocked by group policy. For more information,  |
|          contact your system administrator.                              |
|                                                                          |
|          This PC's settings or its security software may block it.       |
|          Whoever manages this PC can install the runtime from            |
|          Microsoft's page.                                               |
```

**M8. W after the page was opened (C11).** Choices as M5.

```
|  [info]  The WebView2 Runtime is not installed yet                       |
|                                                                          |
|          Microsoft's page is open in your browser. Install the runtime   |
|          there, then choose Try again. Setup waits here.                 |
```

**M9. W when the browser did not open.** Choices as M5.

```
|          The browser did not open. Microsoft's page is at:               |
|          https://developer.microsoft.com/microsoft-edge/webview2/        |
|          consumer/                                                       |
|                                                                          |
|          Install the runtime from there, then choose Try again. Setup    |
|          waits here.                                                     |
```

**M10. The stop page after *Stop Setup*, following a declined prompt (C12).**

```
+- Enfold Setup --------------------------------------------------- _ [] X -+
|  Enfold was not installed                                        [mark]   |
|  Nothing was installed on this computer.                                  |
|---------------------------------------------------------------------------|
|  [stop] Windows did not get permission, so Microsoft's installer did not  |
|         run. If this account cannot give permission, an administrator of  |
|         this PC can install the runtime once. After that, any account     |
|         can install Enfold.                                               |
|                                                                           |
|         Enfold needs Microsoft's WebView2 Runtime to draw its window.     |
|         Click Back to try again. Or install the runtime from Microsoft's  |
|         page, then run this installer again:                              |
|                                                                           |
|         https://developer.microsoft.com/microsoft-edge/webview2/consumer/ |
|         (a link)                                                          |
|---------------------------------------------------------------------------|
|                                                  [ < Back ]  [ Close ]    |
+---------------------------------------------------------------------------+
```

After the user's no at Q (C4) the first paragraph is "You chose not to install the WebView2
Runtime." The rest is the same.

**M11. The other stops.** As today: the same title and line, their own words, "Click Close
to leave Setup.", one *Close*, no link.

### 3.5 The script, in pseudo-code

Only the runtime step changes. `RuntimePresent`, `EdgeMachineUpdater`, `Hex`, `WriteTest`,
`RunningCheck`, `ShowStep`, `Associate`, `TakeOverNsisInstall`, `CurStepChanged` and the
uninstaller's code stay as they are. `Needs`, `Fix` and `RuntimeMissing` go. `[Messages]`
does not change.

```
const
  WV2Url       = 'https://developer.microsoft.com/microsoft-edge/webview2/consumer/';
  NoteSep      = #10;      { a command link's label, then its note }
  ErrCancelled = 1223;     { ERROR_CANCELLED: the prompt was declined }
  { The words of 3.2 are constants too: AskTitle, AskLine, RunTitle, RunLine, RunBody (3.2.2);
    QInstruction and the like (3.2.3); WTry and the like (3.2.4); ReasonNo (3.2.6);
    NeedsLine = "Enfold needs Microsoft's WebView2 Runtime to draw its window. ";
    BackLine = "Click Back to try again. Or install the runtime from Microsoft's page, then
    run this installer again:" (3.2.6); AgainLine = "Install the runtime from Microsoft's
    page, then run this installer again:" (3.2.7). }

type
  TOutcome = (ocDeclined, ocNotStarted, ocFailed);

var
  Stopped, Prepared: Boolean;   { as today }
  RuntimeStop: Boolean;         { the stop came from the runtime step }
  StopReason: String;           { the stop page's first paragraph }
  StopLink: TNewLinkLabel;      { on the Preparing page; hidden until a runtime stop }

function HasCode(Rc: Integer): Boolean;
  Result := (Rc <> 0) and (Rc <> 259) and (Rc <> -1);      { as ISS 321-323 }

function Hint(Rc: Integer): String;                        { the table of 3.2.5 }

function StopText(const Reason: String): String;
  StopReason := Reason;
  Result := Reason + Para + NeedsLine + AgainLine + CRLF + WV2Url;      { 3.2.7 }

{ Opens Microsoft's page as the user. Never elevated (R1). Never a consent. }
function OpenMicrosoftPage(var Err: Integer): Boolean;
  try
    Result := ShellExecAsOriginalUser('open', WV2Url, '', '', SW_SHOWNORMAL, ewNoWait, Err);
  except
    Result := False; Err := 0;       { it may raise in rare cases (H isxfunc.xml:2005) }
  end;
  Log(what happened);

{ Q. True only for the first choice. 0 (the call failed) and every other value are a no. }
function AskFirst(AfterUserTry: Boolean): Boolean;
  ShowStep(AskTitle, AskLine, '');
  Result := TaskDialogMsgBox(QInstruction, QText(AfterUserTry), mbConfirmation, MB_OKCANCEL,
              [QInstall + NoteSep + QInstallNote, QDont + NoteSep + QDontNote],
              IDOK) = IDOK;                                             { R2, R5 }

{ W. True only for Try again. Opening the page brings W back. }
function AskAfter(Outcome: TOutcome; Rc: Integer; const UserCode: String;
  Tries: Integer): Boolean;
var Choice, Err: Integer; Text: String; Icon: TMsgBoxType;
  ShowStep(AskTitle, AskLine, '');
  Text := WText(Outcome, Rc, UserCode);
  if Outcome = ocDeclined then Icon := mbInformation else Icon := mbError;
  repeat
    Choice := TaskDialogMsgBox(WInstruction(Tries), Text, Icon, MB_YESNOCANCEL,
                [WTry + NoteSep + WTryNote, WOpen + NoteSep + WOpenNote,
                 WStop + NoteSep + WStopNote], IDYES);                  { R5 }
    if Choice = IDNO then
      if OpenMicrosoftPage(Err) then Text := WPageOpen else Text := WPageNotOpen;
  until Choice <> IDNO;
  Result := Choice = IDYES;                                             { R3 }

function InstallRuntime: String;
var Setup, UserCode: String; Rc, Tries: Integer; UserTried: Boolean; Outcome: TOutcome;
begin
  Result := '';
#ifdef ForcePrepareError
  RaiseException('A forced error, for the test of the stop page.');     { as today }
#endif
  if RuntimePresent then Exit;                          { C1: nothing shows }
  Setup := ExpandConstant('{tmp}\') + WV2Setup;
  if not FileExists(Setup) then
    ExtractTemporaryFile(WV2Setup);                     { raises: a stop, by R7 }
  UserCode := '';
  UserTried := not EdgeMachineUpdater;
  if not UserTried then
    Log('Edge''s machine-level updater is present: the run as the user is skipped.')  { R9 }
  else begin
    ShowStep(RunTitle, RunLine, RunBody);
    if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
      Log('WebView2 bootstrapper (as user) exit code: ' + Hex(Rc));     { not elevated; R8 }
      if HasCode(Rc) then UserCode := Hex(Rc);
    end else
      Log('WebView2 bootstrapper (as user) did not start: ' + SysErrorMessage(Rc));
    if RuntimePresent then Exit;                        { C3: no question at all }
  end;

  if not AskFirst(UserTried) then begin                 { the consent of R2 }
    Log('Stopped: the WebView2 Runtime was not installed (Do not install it was chosen).');
    Result := StopText(ReasonNo);
    Exit;                                               { R4: nothing written }
  end;
  Log('The question: Install the runtime was chosen.');

  Tries := 0;
  repeat
    { Reached only from the yes above, or from Try again below (R2, R3). }
    if RuntimePresent then begin                        { R2: found absent now, each time }
      Log('The WebView2 Runtime is present; no elevated run.');
      Exit;
    end;
    Tries := Tries + 1;
    ShowStep(RunTitle, RunLine, RunBody);
    if ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL,         { the one elevation: }
                 ewWaitUntilTerminated, Rc) then begin                  { R1, R2, R8 }
      Log('WebView2 bootstrapper (elevated, try N) exit code: ' + Hex(Rc));
      if RuntimePresent then Exit;                      { the one sure sign of success }
      Outcome := ocFailed;
    end else begin
      Log('The elevated run did not start (try N, Windows error ' + IntToStr(Rc) + ').');
      if Rc = ErrCancelled then Outcome := ocDeclined else Outcome := ocNotStarted;
    end;
    if not AskAfter(Outcome, Rc, UserCode, Tries) then begin
      Log('Stopped: Stop Setup was chosen after ' + OutcomeName(Outcome) + '.');
      Result := StopText(ReasonFor(Outcome, Rc, UserCode));
      Exit;                                             { R4 }
    end;
    Log('Try again was chosen.');
  until False;                                          { one pass per Try again; R3 }
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Prepared := False;                                    { R7: the second barrier, first }
  try
    RuntimeStop := False;
    StopLink.Visible := False;
    NothingLine := 'Nothing was installed on this computer.';
    Result := InstallRuntime;
    RuntimeStop := Result <> '';
    if Result = '' then begin
      ShowStep(SetupMessage(msgWizardPreparing), SetupMessage(msgPreparingDesc), '');
      NothingLine := 'Nothing was changed on this computer.';
      Result := RunningCheck(False);                    { R6: last before the files }
    end;
  except
    RuntimeStop := False;                               { R7: any error, a dialog's too }
    Log('Stopped: ' + GetExceptionMessage);
    Result := 'Setup could not get ready:' + CRLF + GetExceptionMessage;
  end;
  Stopped := Result <> '';
  Prepared := Result = '';
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpReady then begin       { Back from a stop: the next Install is a new try }
    Stopped := False;
    StopLink.Visible := False;
  end;
  if (CurPageID = wpPreparing) and Stopped then begin
    WizardForm.PageNameLabel.Caption := 'Enfold was not installed';
    WizardForm.PageDescriptionLabel.Caption := NothingLine;
    if RuntimeStop then begin
      WizardForm.PreparingLabel.Caption := StopReason + Para + NeedsLine + BackLine;
      WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
      StopLink.Top := WizardForm.PreparingLabel.Top + WizardForm.PreparingLabel.Height
                      + ScaleY(8);
      StopLink.Visible := True;           { Back stays visible: Setup shows it }
    end else begin
      WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
      WizardForm.BackButton.Visible := False;           { the other stops: as today }
    end;
    WizardForm.NextButton.Visible := False;             { Next would finish Setup }
    WizardForm.CancelButton.Caption := 'Close';
  end;
end;

procedure StopLinkClick(Sender: TObject; const Link: string; LinkType: TSysLinkType);
var Err: Integer;
begin
  OpenMicrosoftPage(Err);     { the address is the link's own text, so a failure loses nothing }
end;

procedure InitializeWizard;
begin
  StopLink := TNewLinkLabel.Create(WizardForm);
  StopLink.Parent := WizardForm.PreparingPage;
  StopLink.Left := WizardForm.PreparingLabel.Left;
  StopLink.Width := WizardForm.PreparingLabel.Width;
  StopLink.Anchors := [akLeft, akTop, akRight];
  StopLink.Caption := '<a href="' + WV2Url + '">' + WV2Url + '</a>';
  StopLink.UseVisualStyle := HighContrastActive;        { as Inno's own example does }
  StopLink.OnLinkClick := @StopLinkClick;
  StopLink.Visible := False;
  WizardForm.AdjustLinkLabelHeight(StopLink);
  { the note about the maintenance page stays }
end;

function UpdateReadyMemo(same parameters): String;
  as today, but the last block is added when `not RuntimePresent` (read now, not cached),
  with the three lines of 3.2.1.
```

How each ruling is kept:

- **R1.** `PrivilegesRequired=lowest` is untouched. The browser is opened with
  `ShellExecAsOriginalUser` and the verb `open`, which in a Setup that never elevated itself is the
  same call as `ShellExec` (SRC Setup.SpawnClient.pas:174-185): as the user.
- **R2.** There is one `ShellExec` with the verb `runas` in the script. Control reaches it only
  through `AskFirst` returning exactly `IDOK` or `AskAfter` returning exactly `IDYES`, and
  each time the registry is read right before it. A dialog that fails returns 0 (H
  isxfunc.xml:3293), which is a no.
- **R3.** Every pass of the loop after the first follows one *Try again*. Nothing retries by
  itself. The choice's note says that Windows asks again, and Windows does.
- **R4.** Everything runs inside `PrepareToInstall`, before Setup's first step. The only file
  is Microsoft's bootstrapper in Setup's temporary folder, as today. The first install step
  still refuses to begin unless `Prepared` is set (ISS 465-468).
- **R5.** Both dialogs are `TaskDialogMsgBox`, which is never suppressed (H isetup.xml:4530-
  4536; SRC Setup.ScriptFunc.pas:1279-1292, Setup.MainFunc.pas:2619-2638). The suppressible
  variants are not used. The stop is still a stop under every switch (section 5).
- **R6.** `RunningCheck(False)` is unchanged and is still called only after `InstallRuntime`
  has returned its empty string. A *Try again* that finds the runtime returns the empty
  string and so comes to the running check, never past it.
- **R7.** The loop, both dialogs and the browser call are inside the existing `try..except`.
  A label count that does not match raises (SRC Shared.TaskDialogFunc.pas:193-195) and
  becomes the stop "Setup could not get ready:". `Prepared` is cleared on the first line.
- **R8.** Both runs are `/install` with `SW_SHOWNORMAL`. No `/silent`.
- **R9.** With the updater: Q, then one prompt. More prompts come only from *Try again*.
- **R10.** Words in 3.2. Both dialogs follow the dark style (3.6).

### 3.6 What the design rests on in Inno Setup 7.1.1

Each line was read on 2026-12-13 at the tag `is-7_1_1`.

- `TaskDialogMsgBox(const Instruction, Text: String; const Typ: TMsgBoxType; const Buttons:
  Cardinal; const ButtonLabels: TArrayOfString; const ShieldButton: Integer): Integer`. Any
  label turns the labelled buttons into command links. A label of two strings separated by a
  newline gives a label and a note. With `MB_OKCANCEL` or `MB_YESNOCANCEL` a last label for
  Cancel is optional. It returns the button's ID, or 0, or raises (H isxfunc.xml:3285-3300).
- `MB_OKCANCEL` with two labels gives the IDs `IDOK`, `IDCANCEL`; `MB_YESNOCANCEL` with
  three gives `IDYES`, `IDNO`, `IDCANCEL`, in that order (SRC Shared.TaskDialogFunc.pas:137-
  159, 185-191). At most three command links (SRC Setup.TaskDialogForm.pas:11, 36-38).
- `mbConfirmation` shows no icon, `mbInformation` the information mark, `mbError` the warning
  triangle, `mbCriticalError` the error mark (SRC Shared.TaskDialogFunc.pas:124-130).
- The shield goes on the button whose ID is `ShieldButton` (SRC Shared.TaskDialogFunc.pas:
  37-42, 70-73; in the styled form Setup.TaskDialogForm.pas:325).
- There is no way to pick the default. In Windows' own dialog it is the first button (MS
  TASKDIALOGCONFIG, `nDefaultButton`). The styled form is called with no default (SRC
  Shared.TaskDialogFunc.pas:209; Setup.TaskDialogForm.pas:183-194). UNVERIFIED which button
  then has the focus.
- A command link with the ID `IDCANCEL` lets Escape and X close Windows' dialog (MS
  TASKDIALOGCONFIG, `TDF_ALLOW_DIALOG_CANCELLATION`: needed only when no cancel button is
  given). The styled form makes that button its cancel button (SRC Setup.TaskDialogForm.pas:
  321-324).
- The styled form cuts a label at the line feed and leaves anything before it, a carriage
  return included, in the caption (SRC Setup.TaskDialogForm.pas:309-319). Microsoft asks for
  "a new line character" between a command link's text and its note (MS TASKDIALOG_BUTTON).
  So the separator here is `#10` alone. Inno's help example writes `#13#10` (H
  isxfunc.xml:3305). UNVERIFIED in a run either way; it is one constant.
- No link, footer or expandable text exists in either drawing of the dialog (SRC
  Shared.TaskDialogFunc.pas:55-84; Setup.TaskDialogForm.pas:28-46). Hence the choice *Open
  Microsoft's download page*, and the link on the page.
- `MsgBox` and `TaskDialogMsgBox` are never suppressed; `/SUPPRESSMSGBOXES` works only with
  `/SILENT` or `/VERYSILENT` and only on Setup's own and the suppressible boxes (H
  isetup.xml:4519, 4530-4536; SRC Setup.MainFunc.pas:2603-2638, 3289-3290).
- With the dark style active, Setup draws message boxes and task dialogs itself; in light
  mode they are Windows' own. The mode is read once, at startup (H isetup.xml:6549, 6562-
  6564; SRC Shared.TaskDialogFunc.pas:203-212).
- Before it calls `PrepareToInstall`, Setup shows the Preparing page (which calls
  `CurPageChanged`), hides Back and Next and disables Cancel. It makes a hidden wizard visible
  only under `/SILENT`, not under `/VERYSILENT` (SRC Setup.WizardForm.pas:1766-1775; the
  modes at Setup.MainFunc.pas:141, 2978-2981).
- While `Exec` or `ShellExec` waits, Setup's windows are disabled as a whole and still
  repainted (SRC Setup.ScriptFunc.pas:1088-1100, 1122-1134; Setup.InstFunc.pas:607-647;
  Shared.CommonFunc.Vcl.pas:469-516).
- `ShellExec` returns False with Windows' last error when the launch fails (SRC
  Setup.InstFunc.pas:754-758). A declined prompt is `ERROR_CANCELLED`, 1223 (MS
  ShellExecuteEx). UNVERIFIED in a run.
- A returned reason is written into the page as the reason, three line breaks and the
  `CannotContinue` message, beside the error mark; then the page is shown again and
  `CurPageChanged` runs, where the script may rewrite it (SRC Setup.WizardForm.pas:1931-
  1940, 2602-2606, 2640, 2320-2325).
- On the stopped page Setup shows Back when a page comes before it, shows Next disabled, and
  puts the focus on Cancel (SRC Setup.WizardForm.pas:2207-2208, 2240-2244). Back goes to the
  page before, which is *Install Enfold* (SRC :2218-2232, 2643-2663). Install there calls
  `PrepareToInstall` again (SRC :2588-2606). Next on a stopped page would finish Setup (SRC
  :2577-2585), so it stays hidden.
- Closing the stopped page asks nothing and exits with code 7 (SRC Setup.MainForm.pas:423-
  435; H isetup.xml:4781-4783, Setup Exit Codes).
- The list on *Install Enfold* is rebuilt only when the page is reached by Next (SRC
  Setup.WizardForm.pas:2590, 2194-2198), not by Back (SRC :2643-2663). After Back from the
  stop page it is the old list. If the runtime was installed in between, the block "Installed
  first" is stale for that one view; Install then finds the runtime and goes on.
- Setup resets the captions of Back, Next and Cancel on every page change and runs
  `CurPageChanged` last (SRC Setup.WizardForm.pas:2267-2326), so "Close" does not leak onto
  *Install Enfold* after Back.
- `TNewLinkLabel` with `<a href>` in its caption and `OnLinkClick` (H isxclasses.pas:514-
  534); `WizardForm.PreparingPage`, `PreparingLabel`, `AdjustLinkLabelHeight` (H
  isxclasses.pas:897, 946, 963). Inno's example opens links with `ShellExecAsOriginalUser`
  and sets `UseVisualStyle := HighContrastActive` (Examples/CodeClasses.iss:103-111, 282-291).
  The Preparing label stands at left 24, anchored left, top and right (SRC
  Setup.WizardForm.dfm:571-583).

Microsoft's pages, read the same day:

- MS distribution:
  https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution
  It tells applications to send end users to "Download Microsoft Edge WebView2", at
  https://developer.microsoft.com/microsoft-edge/webview2/consumer/
  That page answered, and it carries that heading and one download button. Today's `WV2Url`
  (ISS 120) is the developer page.
- MS TASKDIALOGCONFIG:
  https://learn.microsoft.com/en-us/windows/win32/api/commctrl/ns-commctrl-taskdialogconfig
  MS TASKDIALOG_BUTTON is beside it, as `ns-commctrl-taskdialog_button`.
- MS ShellExecuteEx:
  https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shellexecuteexw
- MS Edge Update errors: the page `update-install-rollback-failures` under
  https://learn.microsoft.com/en-us/troubleshoot/microsoft-edge/manageability/
- Google Omaha's numbering: https://github.com/google/omaha, `omaha/base/error.h`, lines
  268-338.

## 4. What the user sees that differs from today

1. The question has a headline, two short paragraphs that say what the runtime is and why
   Windows will ask, and two choices named by what they do. Windows' shield marks the one that
   leads to Windows' prompt. Today: one sentence, Yes and No.
2. A declined prompt no longer ends Setup. A second dialog says what happened and offers
   *Try again*. Today: the stop page, and the installer has to be started again.
3. A failed or cancelled Microsoft installer no longer ends Setup either. The dialog gives a
   plain reason where the code is known (no connection, another install, a setting), the code
   itself, and *Try again*.
4. Microsoft's download page opens from a choice in the dialog, and from a link on the stop
   page. Today: an address in plain text that cannot be clicked or copied.
5. The address is Microsoft's page for end users, not the developer page.
6. The stop page for the runtime keeps *Back*. Back leads to *Install Enfold*, and Install
   runs the checks again. Today: one *Close*.
7. Behind an open dialog the wizard says "Setup is waiting for your answer." Today it says
   "Installing the WebView2 Runtime" before the user has agreed to anything.
8. The list on *Install Enfold* says what the runtime is for, and that Setup asks first.

Nothing differs when the runtime is present, or when the as-user run succeeds.

## 5. A silent run

A silent install is not offered (APP.md section 14). Run all the same:

- **Runtime present.** Nothing of this step shows.
- **The run as the user** (no machine-level updater). It runs with Microsoft's window.
- **Q.** It shows and waits for a person, under `/SILENT` and `/VERYSILENT`, with or without
  `/SUPPRESSMSGBOXES`. No switch answers it. Under `/SILENT` the wizard is visible behind it;
  under `/VERYSILENT` the dialog stands alone (SRC Setup.WizardForm.pas:1772-1773). Today's
  box behaves the same way.
- **Windows' prompt.** Windows' own. No switch of Setup's touches it.
- **W.** Shows and waits, as Q. *Open Microsoft's download page* opens the browser.
- **A stop.** There is no page to go back from. Setup shows the returned text (3.2.7), and
  only that text, in a box that `/SUPPRESSMSGBOXES` skips, and exits with code 7 either way
  (SRC Setup.WizardForm.pas:3083-3094). Nothing is written.
- **The running check.** Unchanged: its box shows under every switch.

So no switch reaches the elevated run without a person's choice in Q, and none skips a stop.

## 6. The tests for the guest

The owner's guest (Windows 10 LTSC 2021 with Edge, the runtime removed), a test build made by
hand. Each case: what to do, then what to look at. The Setup log (`/LOG=`) is read after each.

- **G1. Present.** Install with the runtime in place. Nothing new shows.
- **G2. Yes.** Install. Look at: the list's new block; the page "Enfold needs the WebView2
  Runtime / Setup is waiting for your answer."; Q's words, no icon, the shield on the first
  choice, each note under its label on its own line. *Install the runtime*: one prompt,
  Microsoft's; Microsoft's window; Enfold installs. One question, one prompt.
- **G3. No.** At Q: *Do not install it*; again with Escape; again with X. Look at: the stop
  page's words, the link, *Back* and *Close*, no Next. *Close*: no "Leave Setup?" box, exit
  code 7, no program folder, entry, class or shortcut.
- **G4. The link.** On the stop page, click the address. The browser opens Microsoft's page,
  not elevated.
- **G5. Back.** From the stop page: *Back*, then Install. Look at: Q comes again; the page is
  not titled "Enfold was not installed" during the second try; the link is gone from the
  Preparing page. Then *Back* and Cancel on *Install Enfold*: the "Leave Setup?" box, exit
  code 2.
- **G6. Declined.** *Install the runtime*, then No at Windows' prompt. Look at: W with the
  information mark and the decline words; the log's Windows error (1223 expected). *Try
  again*: the prompt again; Yes; Enfold installs.
- **G7. A standard account.** Cancel the credentials prompt: the decline words. *Try again*
  and an administrator's password: Enfold installs for the standard account. Optional: the
  policy that denies elevation to standard users; read the code in the log.
- **G8. Cancelled in Microsoft's window.** Accept the prompt, close Microsoft's window. Look
  at: W with the warning triangle; the code; which hint. Write the code down.
- **G9. No network.** Adapter off, *Install the runtime*, Yes. Look at: the code and the
  hint. Adapter on, *Try again*: Enfold installs. The second W, if one shows, reads "is still
  not installed".
- **G10. The page.** In W: *Open Microsoft's download page*. The browser opens the page; W
  returns with the page words. Install the runtime from the page. *Try again*: no prompt, the
  log says the runtime is present, Enfold installs.
- **G11. Stop Setup.** In W: *Stop Setup*, and again with Escape. The stop page carries the
  reason of the last outcome.
- **G12. No machine-level updater** (a guest without Edge's updater, if one can be made). The
  run as the user with no question; success with no prompt. Then closed in its window: Q with
  the paragraph "Setup ran Microsoft's installer for your account alone".
- **G13. Dark, and scaling.** Q, W and the stop page in dark mode, at 100 and 150 per cent.
  Look at: command links, notes, the shield; which choice has the focus, and what Enter does;
  the link's colour and its line; no stray mark at the end of a label. Once under a
  high-contrast theme.
- **G14. Silent.** `/SILENT /SUPPRESSMSGBOXES` and `/VERYSILENT /SUPPRESSMSGBOXES`, runtime
  absent: Q shows and waits both times. *Do not install it*: exit code 7, nothing written.
  `/SILENT` alone: the box with the reason and the address.
- **G15. The forced-error build.** The stop as before: one *Close*, no *Back*, no link.
- **G16. Running Enfold after a retry.** Decline once, *Try again*, accept, with Enfold
  running: the Retry box still comes last.

## 7. What is UNVERIFIED

Each with the pass that settles it.

1. The Windows error a declined prompt gives (1223 expected), and a cancelled credentials
   prompt (the same expected). G6, G7.
2. The error when a policy denies elevation by itself. Any other number shows the "could not
   start" words, so no number is a dead end. G7.
3. The bootstrapper's exit codes for a cancel in its window, no network and a policy block.
   Microsoft documents none; the table assumes Omaha's. A wrong guess shows the general hint.
   G8, G9; a policy pass on the guest only, if wanted.
4. Which choice has the focus in the dark, styled dialog, and so what Enter does there. G13.
5. How command links, notes and the shield look in the dark dialog, and how the link label
   looks on the Preparing page in light, dark and high contrast. G13. If the link disappoints,
   the address becomes plain text in the body, as today, and the link goes.
6. `#10` as the separator of label and note, in Windows' dialog and in Inno's. G2, G13. If a
   note does not show under its label, the constant becomes `#13#10`.
7. Escape and X choosing the labelled last choice in Windows' own dialog. G3, G11.
8. The Preparing page repainting its new words before a dialog opens, and W coming to the
   front after Microsoft's window closes. G2, G8.
9. *Back* from the stop page, then Install, running cleanly a second time. Read in the source
   as sound; never run. G5.
10. Under `/VERYSILENT`, where a dialog with no wizard behind it appears. G14.
11. Whether Ctrl+C copies the text of Windows' own task dialog, for the address when the
    browser does not open. Inno's styled form copies it (SRC Setup.TaskDialogForm.pas:362-
    441). A light-mode look during G10 with the browser association broken, if wanted.
12. How the long address wraps in the dialog's text and on the page at 100 per cent. G4, G13.
13. What a second `ExtractTemporaryFile` of the same file would do. Not read. The script
    avoids the question: it unpacks only when the file is not there.

## 8. What was not chosen, and why

- **A wizard page of its own between *Install Enfold* and Preparing** (the page design). It
  explains inside the wizard and never leaves the page on a failure, which is the calmer look.
  But its Install button is the consent, on a button that Enter presses, and without the
  updater one click runs the as-user run and then the elevated run with a notice given in
  advance. That changes the ruling of 2026-09-30 (ask, then elevate). It also needs a second
  path for silent runs, an untested page position, a renamed button on *Install Enfold*, and
  buttons that look alive but are dead while Microsoft's installer runs (Setup greys nothing
  on a custom page; SRC Shared.CommonFunc.Vcl.pas:469-516).
- **That page plus a dialog before each elevated run.** It keeps the ruling but gives the
  user a page, a question and a prompt where the ruling says one question and one prompt.
- **A *Try again* button on the stop page that goes straight on.** Next on a stopped page
  finishes Setup, and no supported call presses Install from script. *Back* is Setup's own
  way.
- ***Back* on every stop.** A running Enfold or a folder that cannot be written would gain it
  too. It is a wider change than the owner asked for; the other stops keep one *Close* (see
  question 2).
- **Calling *Back* "Try again" on the stop page.** It goes back one page; the name would
  promise more than it does.
- **"Leave Setup" as the name of the no.** The choice cannot close Setup from inside
  `PrepareToInstall`; it stops on the page. So the names are *Do not install it* and *Stop
  Setup*.
- **The choices in the other order, so that Enter says no.** The no would come first and read
  backwards, and Escape and X would stop working in Q. Enter takes Yes today as well, and
  Windows' prompt still follows.
- **A third choice in Q for Microsoft's page.** One more thing to read at the first meeting.
  The page is one step away, on the stop page and in W.
- **Asking before the run as the user.** That run needs no permission and is ruled to go
  without a question.
- **A retry without a click, or a limit on tries.** The first breaks R3; the second has no
  reason.
- **The suppressible dialogs**, so that an unattended install could go on. A switch would
  then answer the question (R5).
- **Wording keyed on the exit code alone.** The codes are not documented. They choose a hint;
  the registry decides success.

## 9. Questions for the owner

1. **The tone.** Recommended: the fuller words for the question (3.2.3) and the shorter
   words after a decline or a failure and on the stop page (3.2.4 to 3.2.6). The other tone
   for each is in 3.3. Every word is the owner's to change.
2. **The stop page keeps *Back* for the runtime's stops.** This amends "one *Close*" (ruled
   2026-09-30, kept on 2026-12-12). Recommended: yes for the runtime's stops, and the other
   stops stay as they are. The other answers: no *Back* at all (then *Stop Setup* means
   starting the installer again), or *Back* on every stop.
3. **Microsoft's address.** Recommended: the page Microsoft names for end users,
   `https://developer.microsoft.com/microsoft-edge/webview2/consumer/`, in place of the
   developer page. It has one heading and one download button.

Nothing else changes a ruling. Enter still takes the first choice, as it takes Yes today.

## 10. The sentences of docs/APP.md section 14 that will change

All in the paragraph **WebView2.** (APP.md 6357-6408 as read). The rest of section 14 stays.

1. Today: "but only after asking (the user's ruling, 2026-09-30): "Enfold needs the Microsoft
   Edge WebView2 Runtime. Install it now? Windows will ask for permission - it is Microsoft's
   installer." with a message box's *Yes* and *No* (its buttons cannot be renamed, and the
   question reads as one)".
   New: "but only after asking (the user's ruling, 2026-09-30; its shape and words ruled on
   the day this is ruled): a task dialog, *Install Microsoft's WebView2 Runtime?*, that says
   what the runtime is and why Windows will ask, with two choices named by what they do,
   *Install the runtime*, which carries Windows' shield, and *Do not install it*".
2. Today: "the elevated run is the one UAC prompt the install can show, and it is Microsoft's
   signed bootstrapper's, not Enfold's."
   New: "each elevated run shows one UAC prompt, Microsoft's signed bootstrapper's, not
   Enfold's: one in an install that goes well, and one more for each *Try again* the user
   chooses."
3. Today: "*No*, or a runtime still absent after the elevated run (declined, or an installer
   that failed - its exit code shown), ends on **Inno's Preparing page, rewritten**".
   New: "A declined prompt, an installer that ran and failed, or one that Windows could not
   start brings a second task dialog, *The WebView2 Runtime is not installed yet*: what
   happened, in plain words, and three choices, *Try again* (Setup looks for the runtime
   first, then runs Microsoft's installer elevated once more), *Open Microsoft's download
   page* (the browser, as the user) and *Stop Setup*. *Do not install it* or *Stop Setup* ends
   on **Inno's Preparing page, rewritten**".
4. Today: the passage from "and why, in the words of what happened" to "and the one button
   says *Close*."
   New: "and why, in the words of the last thing that happened: the user's own no; the
   permission not given (an account that cannot give it is told that an administrator of the
   PC installs the runtime once, and that any account can install Enfold after that);
   Microsoft's installer ran and failed (a hint where its exit code is known, the code shown
   in hexadecimal: the elevated run's, or, when that one has none, the as-user run's); or
   Windows could not start it (Windows' own error). Microsoft's page for end users is a link
   on the page in every case; no *Run Enfold* box; *Back* leads to *Install Enfold*, where
   Install runs the checks again, and *Close* leaves. The stops that are not about the runtime
   keep one *Close*."
5. Today: "A silent install (`/SILENT`, `/VERYSILENT`) is not offered in 1.0."
   New: the same sentence, and: "Run all the same, both dialogs wait for a person: no switch
   answers them."

Outside APP.md, the same change touches docs/research/installer-inno.md (S10 and S12, the
words and mocks of its 3.3, the sentence on silent switches in 3.8, the passes T1 to T3 and
T14) and needs an entry in docs/DECISIONS.md.
