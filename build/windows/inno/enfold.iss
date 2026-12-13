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
; /CLOSEAPPLICATIONS or a /LOADINF file can turn closing on all the same: no file
; Setup installs is ever given to Restart Manager, so a running Enfold is never closed.
CloseApplicationsFilterExcludes=enfold.exe,icon.ico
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
; The caption of every message box Setup shows with no caption of its own (the
; script's MsgBox, Inno's own errors, the loader's); the window keeps SetupWindowTitle.
SetupAppTitle=Enfold Setup
SetupWindowTitle=Enfold Setup
; The uninstaller's boxes before it has read its log; afterwards they read
; UninstallAppFullTitle, "%1 Uninstall", which is Enfold Uninstall already.
UninstallAppTitle=Enfold Uninstall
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
ExitSetupMessage=Setup has not changed anything yet. If you leave now, nothing is installed.%n%nLeave Setup?
WindowsVersionNotSupported=Enfold needs 64-bit Windows 10 or later, on an x64 processor.
ConfirmUninstall=Remove %1 from this computer?%n%nYour vault and settings are kept.
WizardUninstalling=Removing Enfold
UninstallStatusLabel=Please wait while %1 is removed.
UninstalledAll=%1 was removed from this computer.%n%nYour vault and settings stay in %%LOCALAPPDATA%%\Enfold. Delete that folder yourself if you mean to.
UninstalledMost=%1 was removed, but some items could not be deleted; delete them yourself.%n%nYour vault and settings stay in %%LOCALAPPDATA%%\Enfold. Delete that folder yourself if you mean to.

[Dirs]
Name: "{app}"; Flags: uninsalwaysuninstall

[Files]
Source: "MicrosoftEdgeWebview2Setup.exe"; Flags: dontcopy notimestamp
Source: "{#ExeSource}"; DestDir: "{app}"; DestName: "enfold.exe"; Flags: ignoreversion notimestamp
Source: "..\icon.ico"; DestDir: "{app}"; Flags: ignoreversion notimestamp

; One box on Inno's Select Additional Tasks page, unticked (ruled 2026-12-13). An
; upgrade preselects the last choice (UsePreviousTasks, Inno's default).
[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Icons]
Name: "{userprograms}\Enfold"; Filename: "{app}\enfold.exe"
Name: "{userdesktop}\Enfold"; Filename: "{app}\enfold.exe"; Tasks: desktopicon

; No [Registry]: the class Enfold.efd and .efd both belong to [Code] (Associate,
; Unassociate; S18, S22). A [Registry] entry would be undone by a rollback, and a
; failed upgrade would then delete the class an earlier install wrote and leave
; .efd naming nothing; [Code] writes the class after the last step that can fail.

[Run]
Filename: "{app}\enfold.exe"; Description: "Run Enfold"; Flags: postinstall nowait skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\Enfold\WebView2"

[Code]
{ The behaviours with a decision in them (docs/APP.md 14). Nothing here writes
  before Setup's first step: PrepareToInstall only reads the registry, runs
  Microsoft's bootstrapper from Setup's own temporary folder (deleted when
  Setup exits), may open Microsoft's page in the user's browser and opens
  enfold.exe with OPEN_EXISTING, which neither creates nor truncates. A
  non-empty string from PrepareToInstall is a stop: Setup stays on its
  Preparing page, before ssInstall, and exits with code 7 when it is closed. }

const
  WV2Client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  { Microsoft's page for end users (ruled 2026-12-13). }
  WV2Url    = 'https://developer.microsoft.com/microsoft-edge/webview2/consumer/';
  WV2Setup  = 'MicrosoftEdgeWebview2Setup.exe';
  EfdKey    = 'Software\Classes\.efd';
  EfdClass  = 'Enfold.efd';
  EfdBackup = 'Enfold.efd_backup';
  ClassKey  = 'Software\Classes\Enfold.efd';
  NsisKey   = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\dreamxwarden01Enfold';
  CRLF      = #13#10;
  Para      = #13#10#13#10;
  { A command link's label, then its note: a line feed alone. Inno's styled
    (dark) dialog cuts the label at the line feed and keeps anything before
    it, a carriage return included, in the label. }
  NoteSep      = #10;
  ErrCancelled = 1223;      { ERROR_CANCELLED: Windows' prompt was declined }

  { The runtime step's words (docs/research/installer-runtime-flow.md; the two
    dialogs' words ruled by the owner on 2026-12-13). The Preparing page: }
  AskTitle = 'Enfold needs the WebView2 Runtime';
  AskLine  = 'Setup is waiting for your answer.';
  RunTitle = 'Installing the WebView2 Runtime';
  RunLine  = 'Microsoft''s installer shows its progress in its own window.';
  RunBody  = 'Enfold needs Microsoft''s WebView2 Runtime to draw its window. Setup goes on ' +
             'when Microsoft''s installer has finished.';
  { The question. }
  QInstruction = 'Enfold needs the WebView2 Runtime';
  QWhat        = 'Microsoft''s WebView2 Runtime draws Enfold''s window, and this PC does not have it.';
  QTried       = 'A try for your account alone did not work.';
  QWhy         = 'Microsoft''s installer adds it for the whole PC, so Windows asks for permission.';
  QInstall     = 'Install it';
  QInstallNote = 'Windows asks for permission next.';
  QDont        = 'Do not install it';
  QDontNote    = 'Setup stops. Nothing is installed.';
  { What happened. }
  WFirst       = 'The WebView2 Runtime is not installed yet';
  WAgain       = 'The WebView2 Runtime is still not installed';
  WDeclined    = 'Windows did not get permission, so Microsoft''s installer did not run. On a ' +
                 'standard account, Windows asks for an administrator''s password.';
  WBlocked     = 'This PC''s settings or its security software may block it.';
  WPageOpen    = 'Microsoft''s page is open in your browser. Install the runtime there, then ' +
                 'choose Try again.';
  WPageNotOpen = 'The browser did not open. Microsoft''s page is at:' + CRLF + WV2Url + Para +
                 'Install the runtime from there, then choose Try again.';
  WTry         = 'Try again';
  WTryNote     = 'Windows asks for permission again.';
  WOpen        = 'Open Microsoft''s download page';
  WOpenNote    = 'Install the runtime there, then choose Try again.';
  WStop        = 'Stop Setup';
  WStopNote    = 'Nothing of Enfold''s has been installed.';
  { Both: a run that left the runtime missing, before its hint. }
  RanMissing   = 'Microsoft''s installer ran, but the runtime is still missing. ';
  { The stop page's reasons and lines; the silent run's text. }
  ReasonNo       = 'You chose not to install the WebView2 Runtime.';
  ReasonDeclined = 'Windows did not get permission, so Microsoft''s installer did not run. If ' +
                   'this account cannot give permission, an administrator of this PC can ' +
                   'install the runtime once. After that, any account can install Enfold.';
  NeedsLine = 'Enfold needs Microsoft''s WebView2 Runtime to draw its window. ';
  BackLine  = 'Click Back to try again. Or install the runtime from Microsoft''s page, then ' +
              'run this installer again:';
  AgainLine = 'Install the runtime from Microsoft''s page, then run this installer again:';
  GenericWrite   = $40000000;
  ShareAll        = 7;      { FILE_SHARE_READ or FILE_SHARE_WRITE or FILE_SHARE_DELETE }
  OpenExisting    = 3;
  AttrNormal      = $80;
  InvalidHandle   = -1;
  ErrFileNotFound = 2;
  ErrPathNotFound = 3;
  ErrAccessDenied = 5;
  ErrSharing      = 32;

type
  { How an elevated try ended without the runtime. }
  TOutcome = (ocDeclined, ocNotStarted, ocFailed);

var
  Stopped: Boolean;         { PrepareToInstall returned a reason }
  Prepared: Boolean;        { PrepareToInstall returned the empty string; ssInstall needs it }
  NothingLine: String;      { the stop page's line under its title }
  RuntimeStop: Boolean;     { the stop came from the runtime step: Back and the link }
  StopReason: String;       { a runtime stop's reason, the stop page's first paragraph }
  StopLink: TNewLinkLabel;  { Microsoft's address on the Preparing page; hidden but there }

function CreateFile(Name: String; Access, Share: Cardinal; Security: NativeInt;
  Creation, Flags: Cardinal; Template: NativeInt): NativeInt;
  external 'CreateFileW@kernel32.dll stdcall';
function CloseHandle(Handle: NativeInt): BOOL;
  external 'CloseHandle@kernel32.dll stdcall';

{ Is a WebView2 Evergreen runtime installed? (S7) Microsoft, "Detect if a
  WebView2 Runtime is already installed": a `pv` that is empty or 0.0.0.0 is
  absent. The machine key is read from the 32-bit view (WOW6432Node), the
  user key from the 64-bit view, as project.nsi read them. }
function RuntimePresent: Boolean;
var
  V: String;
begin
  V := '';
  Result := RegQueryStringValue(HKLM32, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\' + WV2Client, 'pv', V)
    and (V <> '') and (V <> '0.0.0.0');
  if not Result then begin
    V := '';
    Result := RegQueryStringValue(HKCU64, 'Software\Microsoft\EdgeUpdate\Clients\' + WV2Client, 'pv', V)
      and (V <> '') and (V <> '0.0.0.0');
  end;
end;

{ Edge's machine-level updater (S9): it takes a per-user runtime install over
  and needs the machine's rights, so with one present the run as the user is
  skipped - one question, one prompt (DECISIONS.md 2026-09-30). }
function EdgeMachineUpdater: Boolean;
var
  P: String;
begin
  P := '';
  Result := RegQueryStringValue(HKLM32, 'SOFTWARE\Microsoft\EdgeUpdate', 'path', P) and (P <> '');
end;

{ An exit code as Microsoft writes it: 0x80040719, not -2147219687. }
function Hex(Code: Integer): String;
begin
  Result := Format('0x%.8x', [Code]);
end;

{ Can enfold.exe be opened for writing? (S13, S14) True when it is not there
  at all (Windows error 2 or 3), which is not "running". GENERIC_WRITE with
  every share mode and OPEN_EXISTING, the call of project.nsi: a running process holds its image,
  so that is a sharing violation (32); access denied (5) is a folder that
  cannot be written, never "running". }
function WriteTest(var Err: Integer): Boolean;
var
  Path: String;
  H: NativeInt;
begin
  Err := 0;
  Path := ExpandConstant('{app}\enfold.exe');
  H := CreateFile(Path, GenericWrite, ShareAll, 0, OpenExisting, AttrNormal, 0);
  if H <> InvalidHandle then begin
    CloseHandle(H);
    Result := True;
  end else begin
    Err := DLLGetLastError;
    { Only Windows saying the file or its folder is not there is "not there";
      FileExists cannot tell that from a file it may not look at. }
    Result := (Err = ErrFileNotFound) or (Err = ErrPathNotFound);
    if Result then
      Err := 0;
  end;
end;

{ A running Enfold is asked to quit, never killed (APP.md 14). Empty to go
  on, else the body of the stop. }
function RunningCheck(ForUninstall: Boolean): String;
var
  Err: Integer;
  Who, Code: String;
begin
  if ForUninstall then
    Who := 'the uninstaller'
  else
    Who := 'this installer';
  repeat
    if WriteTest(Err) then begin
      Result := '';
      Exit;
    end;
    if Err <> ErrSharing then
      Break;
    if MsgBox('Enfold is running. Quit it from the tray icon, then Retry.',
              mbError, MB_RETRYCANCEL) <> IDRETRY then begin
      Log('Stopped: Enfold is running, and Cancel was chosen.');
      Result := 'Enfold is running, and Cancel was chosen.' + Para +
                'Quit Enfold from the tray icon, then run ' + Who + ' again.';
      Exit;
    end;
  until False;
  if Err = ErrAccessDenied then
    Code := ''
  else
    Code := ' (Windows error ' + IntToStr(Err) + ')';
  Log('Stopped: ' + ExpandConstant('{app}') + ' cannot be written (Windows error ' + IntToStr(Err) + ').');
  Result := 'Enfold''s folder cannot be written' + Code + ':' + CRLF + ExpandConstant('{app}') +
            Para + 'Check the permissions on that folder, then run ' + Who + ' again.';
end;

{ The Preparing page's own title, line and text. Labels, not a progress page:
  a custom page's Hide returns through the ordinary page change, which shows
  Back and Next while PrepareToInstall still runs. }
procedure ShowStep(const Title, Line, Body: String);
begin
  WizardForm.PageNameLabel.Caption := Title;
  WizardForm.PageDescriptionLabel.Caption := Line;
  WizardForm.PreparingLabel.Caption := Body;
  WizardForm.PreparingLabel.Visible := Body <> '';
  if Body <> '' then
    WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
end;

{ 259 (STILL_ACTIVE) and -1 are what Setup leaves in the code when no
  process handle or no exit code was to be had: no code to show. }
function HasCode(Rc: Integer): Boolean;
begin
  Result := (Rc <> 0) and (Rc <> 259) and (Rc <> -1);
end;

{ A hint by Microsoft's exit code, as Hex writes it; a hint only, the code is
  shown beside it. Microsoft documents no codes for the bootstrapper: Google
  Omaha's numbering, which the codes seen on the guest match. Anything else,
  or no code, gets the general hint, which is true of every failure. }
function Hint(const Code: String): String;
begin
  if CompareText(Code, '0x80040810') = 0 then
    Result := 'Its window was closed before it finished.'
  else if (CompareText(Code, '0x80040801') = 0) or (CompareText(Code, '0x80040815') = 0)
       or (CompareText(Code, '0x80072EE7') = 0) or (CompareText(Code, '0x80072EFE') = 0)
       or (CompareText(Code, '0x80072F8F') = 0) then
    Result := 'It could not reach Microsoft''s servers. Check that this PC is online.'
  else if (CompareText(Code, '0x80070652') = 0) or (CompareText(Code, Hex(1618)) = 0) then
    Result := 'Another installation was running. Wait for it to finish.'
  else if CompareText(Code, '0x80040812') = 0 then
    Result := 'This PC''s settings do not allow it. Whoever manages this PC can install the ' +
              'runtime.'
  else
    Result := 'It needs an internet connection, and it stops if its window is closed.';
end;

{ An elevated run that ended with the runtime still missing: its hint and
  the code, the elevated run's or, when that has none, the as-user run's. }
function FailedText(Rc: Integer; const UserCode: String): String;
begin
  if HasCode(Rc) then
    Result := RanMissing + Hint(Hex(Rc)) + Para + 'It reported code ' + Hex(Rc) + '.'
  else if UserCode <> '' then
    Result := RanMissing + Hint(UserCode) + Para + 'It reported code ' + UserCode +
              ' when it ran for your account alone.'
  else
    Result := RanMissing + Hint('');
end;

{ Windows refused to start the elevated run: its number and its own text. }
function NotStartedText(Rc: Integer): String;
begin
  Result := 'Windows could not start Microsoft''s installer (Windows error ' + IntToStr(Rc) +
            '):' + CRLF + Trim(SysErrorMessage(Rc));
end;

function OutcomeName(Outcome: TOutcome): String;
begin
  case Outcome of
    ocDeclined: Result := 'declined';
    ocNotStarted: Result := 'not started';
  else
    Result := 'failed';
  end;
end;

{ A runtime stop: the reason is kept for the page (CurPageChanged); the text
  returned is what a silent run shows and what Setup logs, so it carries the
  address itself. }
function StopText(const Reason: String): String;
begin
  StopReason := Reason;
  Result := Reason + Para + NeedsLine + AgainLine + CRLF + WV2Url;
end;

{ Microsoft's page in the user's browser, as the user: never elevated, never
  a consent to anything. In very unusual cases the call raises; that is a
  browser that did not open. }
function OpenMicrosoftPage: Boolean;
var
  Err: Integer;
begin
  Err := 0;
  try
    Result := ShellExecAsOriginalUser('open', WV2Url, '', '', SW_SHOWNORMAL, ewNoWait, Err);
  except
    Result := False;
    Log('Opening Microsoft''s page raised: ' + GetExceptionMessage);
  end;
  if Result then
    Log('Microsoft''s page was opened.')
  else
    Log('The browser did not open (Windows error ' + IntToStr(Err) + ').');
end;

{ The question, before the first elevated run. True only for Install it; a
  dialog that fails returns 0, and that, Escape and X are a no. A task dialog,
  which no command-line switch answers. }
function AskFirst(AfterUserTry: Boolean): Boolean;
var
  Text: String;
begin
  ShowStep(AskTitle, AskLine, '');
  if AfterUserTry then
    Text := QWhat + ' ' + QTried + ' ' + QWhy
  else
    Text := QWhat + ' ' + QWhy;
  { No line of [Code] may begin with an opening bracket: ISCC reads it as a
    section tag. }
  Result := TaskDialogMsgBox(QInstruction, Text, mbConfirmation, MB_OKCANCEL, [
              QInstall + NoteSep + QInstallNote, QDont + NoteSep + QDontNote], IDOK) = IDOK;
end;

{ What happened, after an elevated try that left the runtime absent. True
  only for Try again; Open Microsoft's download page brings it back with the
  page's words; Stop Setup, Escape, X and a failed dialog (0) are a stop. }
function AskAfter(Outcome: TOutcome; Rc: Integer; const UserCode: String;
  Tries: Integer): Boolean;
var
  Choice: Integer;
  Instruction, Text: String;
  Icon: TMsgBoxType;
begin
  ShowStep(AskTitle, AskLine, '');
  if Tries > 1 then
    Instruction := WAgain
  else
    Instruction := WFirst;
  case Outcome of
    ocDeclined: Text := WDeclined;
    ocNotStarted: Text := NotStartedText(Rc) + Para + WBlocked;
  else
    Text := FailedText(Rc, UserCode);
  end;
  if Outcome = ocDeclined then
    Icon := mbInformation
  else
    Icon := mbError;
  repeat
    Choice := TaskDialogMsgBox(Instruction, Text, Icon, MB_YESNOCANCEL, [
                WTry + NoteSep + WTryNote, WOpen + NoteSep + WOpenNote,
                WStop + NoteSep + WStopNote], IDYES);
    if Choice = IDNO then begin
      if OpenMicrosoftPage then
        Text := WPageOpen
      else
        Text := WPageNotOpen;
    end;
  until Choice <> IDNO;
  Result := Choice = IDYES;
end;

{ The runtime (S8 to S12): as the user where that can work, then - asked -
  elevated, and again on each Try again. Empty when it is present or was
  installed, else the stop's text. Both runs are without /silent, so
  Microsoft's window shows its progress. The elevation is the one ShellExec
  with runas below, reached only with the runtime found absent right before
  it and, in this very try, Install it at the question or Try again in what
  happened: each elevated run shows one UAC prompt, Microsoft's. }
function InstallRuntime: String;
var
  Setup, UserCode: String;
  Rc, Tries: Integer;
  UserTried: Boolean;
  Outcome: TOutcome;
begin
  Result := '';
#ifdef ForcePrepareError
  { A test build only (ISCC -dForcePrepareError; never the shipped installer):
    the error PrepareToInstall must turn into a stop, raised before anything
    is read or run, so that the stop page can be seen on any machine. }
  RaiseException('A forced error, for the test of the stop page.');
#endif
  if RuntimePresent then
    Exit;
  { A second Install after Back finds the file already there. }
  Setup := ExpandConstant('{tmp}\') + WV2Setup;
  if not FileExists(Setup) then
    ExtractTemporaryFile(WV2Setup);
  UserCode := '';
  UserTried := not EdgeMachineUpdater;
  if not UserTried then
    Log('Edge''s machine-level updater is present: the run as the user is skipped.')
  else begin
    ShowStep(RunTitle, RunLine, RunBody);
    if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
      Log('WebView2 bootstrapper (as user) exit code: ' + Hex(Rc));
      if HasCode(Rc) then
        UserCode := Hex(Rc);
    end else
      Log('WebView2 bootstrapper (as user) did not start: ' + SysErrorMessage(Rc));
    if RuntimePresent then
      Exit;
  end;

  if not AskFirst(UserTried) then begin
    Log('Stopped: the WebView2 Runtime was not installed (Do not install it was chosen).');
    Result := StopText(ReasonNo);
    Exit;
  end;
  Log('The question: Install it was chosen.');

  Tries := 0;
  repeat
    { Reached only from Install it above or Try again below. }
    if RuntimePresent then begin
      Log('The WebView2 Runtime is present; no elevated run.');
      Exit;
    end;
    Tries := Tries + 1;
    ShowStep(RunTitle, RunLine, RunBody);
    { Unpacked again if it is gone (security software can remove it between
      tries): else every Try again would only say Windows could not start it. }
    if not FileExists(Setup) then
      ExtractTemporaryFile(WV2Setup);
    if ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
      Log('WebView2 bootstrapper (elevated, try ' + IntToStr(Tries) + ') exit code: ' + Hex(Rc));
      if RuntimePresent then
        Exit;
      Outcome := ocFailed;
    end else begin
      Log('The elevated run did not start (try ' + IntToStr(Tries) + ', Windows error ' +
          IntToStr(Rc) + ').');
      if Rc = ErrCancelled then
        Outcome := ocDeclined
      else
        Outcome := ocNotStarted;
    end;
    if not AskAfter(Outcome, Rc, UserCode, Tries) then begin
      Log('Stopped: Stop Setup was chosen after ' + OutcomeName(Outcome) + '.');
      case Outcome of
        ocDeclined: Result := StopText(ReasonDeclined);
        ocNotStarted: Result := StopText(NotStartedText(Rc));
      else
        Result := StopText(FailedText(Rc, UserCode));
      end;
      Exit;
    end;
    Log('Try again was chosen.');
  until False;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Prepared := False;
  try
    RuntimeStop := False;
    StopReason := '';
    StopLink.Visible := False;
    NothingLine := 'Nothing was installed on this computer.';
    Result := InstallRuntime;
    RuntimeStop := Result <> '';
    if Result = '' then begin
      ShowStep(SetupMessage(msgWizardPreparing), SetupMessage(msgPreparingDesc), '');
      NothingLine := 'Nothing was changed on this computer.';
      { Last before the files, so nothing that could stop the install comes after it. }
      Result := RunningCheck(False);
    end;
  except
    { An error raised here (ExtractTemporaryFile raises on any failure, a task
      dialog may) must be a stop too: left to Setup, it is shown as a box and
      the Preparing page stays with Next enabled, and Next goes on to the files
      without this function. It is one of the other stops: one Close. }
    RuntimeStop := False;
    Log('Stopped: ' + GetExceptionMessage);
    Result := 'Setup could not get ready:' + CRLF + GetExceptionMessage;
  end;
  Stopped := Result <> '';
  Prepared := Result = '';
end;

procedure StopLinkClick(Sender: TObject; const Link: string; LinkType: TSysLinkType);
begin
  { The address is the link's own text, so a browser that does not open loses nothing. }
  OpenMicrosoftPage;
end;

procedure InitializeWizard;
begin
  { Microsoft's address under a runtime stop's words (CurPageChanged places
    and shows it). Inno's own example (Examples\CodeClasses.iss) sizes a
    link label so and opens it as the original user. }
  StopLink := TNewLinkLabel.Create(WizardForm);
  StopLink.AutoSize := False;
  StopLink.Left := WizardForm.PreparingLabel.Left;
  StopLink.Top := WizardForm.PreparingLabel.Top;
  StopLink.Width := WizardForm.PreparingLabel.Width;
  StopLink.Anchors := [akLeft, akTop, akRight];
  StopLink.Caption := '<a href="' + WV2Url + '">' + WV2Url + '</a>';
  StopLink.UseVisualStyle := HighContrastActive;
  StopLink.OnLinkClick := @StopLinkClick;
  StopLink.Visible := False;
  StopLink.Parent := WizardForm.PreparingPage;
  WizardForm.AdjustLinkLabelHeight(StopLink);
  { The maintenance page goes HERE, in the next release (APP.md 14,
    "Maintenance"): a page made with CreateCustomPage before the Ready page,
    offering Update / Repair / Uninstall when the uninstall entry already
    holds a version, and AppModifyPath in [Setup] so that Modify in Apps &
    features finds it. 1.0 has no predecessor to tell apart, so it installs. }
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  { MemoTasksInfo is left out: the desktop shortcut is named here, in this list. }
  Result := MemoDirInfo + NewLine + NewLine +
            'Also set up:' + NewLine +
            Space + 'A Start menu shortcut' + NewLine;
  if WizardIsTaskSelected('desktopicon') then
    Result := Result + Space + 'A desktop shortcut' + NewLine;
  Result := Result + Space + '.efd archives open with Enfold';
  { Read each time the list is built, not once at the start. }
  if not RuntimePresent then
    Result := Result + NewLine + NewLine +
              'Installed first:' + NewLine +
              Space + 'Microsoft Edge WebView2 Runtime, by Microsoft''s installer' + NewLine +
              Space + 'Windows may ask for permission';
end;

{ Setup calls this for the Preparing page before PrepareToInstall runs and
  again when it stops there, after it has written the reason into the page;
  only the second call acts. On a stopped Preparing page Setup closes without
  the "Leave Setup?" box. A runtime stop keeps Setup's Back, which leads to
  Install Enfold, where Install runs PrepareToInstall again from its first
  line; the other stops keep one Close. }
procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpReady then begin
    { Back from a stop: the next Install is a new try. }
    Stopped := False;
    StopLink.Visible := False;
  end;
  if (CurPageID = wpPreparing) and Stopped then begin
    WizardForm.PageNameLabel.Caption := 'Enfold was not installed';
    WizardForm.PageDescriptionLabel.Caption := NothingLine;
    if RuntimeStop then begin
      WizardForm.PreparingLabel.Caption := StopReason + Para + NeedsLine + BackLine;
      WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
      StopLink.Top := WizardForm.PreparingLabel.Top + WizardForm.PreparingLabel.Height +
                      ScaleY(8);
      StopLink.Visible := True;
    end else begin
      WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
      WizardForm.BackButton.Visible := False;
    end;
    { Next on a stopped page would finish Setup. }
    WizardForm.NextButton.Visible := False;
    WizardForm.CancelButton.Caption := 'Close';
  end;
end;

{ .efd for this user (S18). The previous owner of .efd is backed up only when
  it is not Enfold's own class, so an upgrade never overwrites the backup with
  Enfold.efd; same value name as the NSIS installer's, so its backup carries
  over. The class's name is compared without case, as the registry reads it
  and as project.nsi compared it. The class is written first, here at
  ssPostInstall and not in [Registry], so that no rollback ever deletes it;
  .efd is claimed only when the class and the backup were both written, and
  never over a default that is there and cannot be read (it could not be
  backed up). }
procedure Associate;
var
  Old: String;
begin
  if not (RegWriteStringValue(HKCU64, ClassKey, '', 'Enfold archive')
      and RegWriteStringValue(HKCU64, ClassKey + '\DefaultIcon', '', '"' + ExpandConstant('{app}\icon.ico') + '",0')
      and RegWriteStringValue(HKCU64, ClassKey + '\shell', '', 'open')
      and RegWriteStringValue(HKCU64, ClassKey + '\shell\open', '', 'Open with Enfold')
      and RegWriteStringValue(HKCU64, ClassKey + '\shell\open\command', '',
                              '"' + ExpandConstant('{app}\enfold.exe') + '" "%1"')) then begin
    Log('The class ' + EfdClass + ' could not be written; .efd is not claimed.');
    Exit;
  end;
  Old := '';
  if not RegQueryStringValue(HKCU64, EfdKey, '', Old) and RegValueExists(HKCU64, EfdKey, '') then begin
    Log('.efd holds a default that cannot be read as a string; it is left alone and not claimed.');
    Exit;
  end;
  if CompareText(Old, EfdClass) <> 0 then
    if not RegWriteStringValue(HKCU64, EfdKey, EfdBackup, Old) then begin
      Log('The previous owner of .efd (' + Old + ') could not be saved; .efd is not claimed.');
      Exit;
    end;
  if not RegWriteStringValue(HKCU64, EfdKey, '', EfdClass) then
    Log('.efd could not be claimed for ' + EfdClass + '.');
end;

{ An install made by the NSIS installer is taken over (ruled 2026-12-12):
  NSIS's uninstall.exe and its uninstall entry go - one named file, one named
  key - and only when that entry's own UninstallString points at this very
  folder (what the NSIS installer wrote: the quoted path of uninstall.exe).
  The entry goes only once uninstall.exe is gone: left in place, the next run
  of this installer tries again. }
procedure TakeOverNsisInstall;
var
  S, Expected, Uninst: String;
begin
  S := '';
  Expected := '"' + ExpandConstant('{app}') + '\uninstall.exe"';
  if RegQueryStringValue(HKCU64, NsisKey, 'UninstallString', S) and (S <> '')
     and (CompareText(S, Expected) = 0) then begin
    Log('Taking over the NSIS install in ' + ExpandConstant('{app}'));
    Uninst := ExpandConstant('{app}\uninstall.exe');
    if not DeleteFile(Uninst) and FileExists(Uninst) then begin
      Log('NSIS''s uninstall.exe could not be deleted; its entry is left for the next run.');
      Exit;
    end;
    if not RegDeleteKeyIncludingSubkeys(HKCU64, NsisKey) then
      Log('NSIS''s uninstall entry could not be deleted.');
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  { The second barrier. Setup reaches ssInstall only through its Preparing
    page, which calls PrepareToInstall; if an error escaped that function, it
    did not return its empty string, and Abort here ends Setup before its
    first file, registry value or shortcut. }
  if (CurStep = ssInstall) and not Prepared then begin
    Log('Stopped at ssInstall: PrepareToInstall did not finish its checks.');
    Abort;
  end;
  { After the files, the uninstall entry and the saved log, and before Setup
    tells the shell (ChangesAssociations). Each in its own try, so that one
    failing does not skip the other. }
  if CurStep = ssPostInstall then begin
    try
      Associate;
    except
      Log('Associate failed: ' + GetExceptionMessage);
    end;
    try
      TakeOverNsisInstall;
    except
      Log('TakeOverNsisInstall failed: ' + GetExceptionMessage);
    end;
  end;
end;

{ Giving .efd back (S22): only while it is still Enfold's; an empty backup,
  or Enfold's own name in it, leaves .efd unclaimed. When .efd cannot be given
  back or cleared, the backup stays, so the previous owner is not lost. The
  class goes after .efd, in any case. }
procedure Unassociate;
var
  Cur, B: String;
  Done: Boolean;
begin
  Cur := '';
  B := '';
  Done := True;
  if RegQueryStringValue(HKCU64, EfdKey, '', Cur) and (CompareText(Cur, EfdClass) = 0) then begin
    if not RegQueryStringValue(HKCU64, EfdKey, EfdBackup, B) or (B = '') or (CompareText(B, EfdClass) = 0) then
      Done := RegDeleteValue(HKCU64, EfdKey, '')
    else
      Done := RegWriteStringValue(HKCU64, EfdKey, '', B);
  end;
  if Done then begin
    RegDeleteValue(HKCU64, EfdKey, EfdBackup);
    RegDeleteKeyIfEmpty(HKCU64, EfdKey);
  end else
    Log('.efd could not be given back or cleared; its backup (' + B + ') is kept.');
  if not RegDeleteKeyIncludingSubkeys(HKCU64, ClassKey) and RegKeyExists(HKCU64, ClassKey) then
    Log('The class ' + EfdClass + ' could not be deleted.');
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  T: String;
begin
  case CurUninstallStep of
    usAppMutexCheck:
      begin
        { After the confirmation, before anything is removed. }
        T := RunningCheck(True);
        if T <> '' then begin
          MsgBox('Enfold was not removed.' + Para + T + Para +
                 'Nothing was removed from this computer.', mbError, MB_OK);
          Abort;
        end;
      end;
    usUninstall:
      Unassociate;
  end;
end;
