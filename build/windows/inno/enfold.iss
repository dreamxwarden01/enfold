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
{ The behaviours with a decision in them (docs/APP.md 14). Nothing of
  Enfold's is written before Setup's first step. The runtime page, shown only
  on a PC without the WebView2 Runtime, runs Microsoft's bootstrapper from
  Setup's own temporary folder (deleted when Setup exits) when the user
  presses its button, and may open Microsoft's page in the user's browser.
  PrepareToInstall only reads the registry and opens enfold.exe with
  OPEN_EXISTING, which neither creates nor truncates. A non-empty string from
  PrepareToInstall is a stop: Setup stays on its Preparing page, before
  ssInstall, and exits with code 7 when it is closed. }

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
  ErrCancelled = 1223;      { ERROR_CANCELLED: Windows' prompt was declined }

  { The runtime page's words (docs/research/installer-runtime-page.md): the
    owner's words of 2026-12-13 wherever they fit a page. The question: }
  QTitle       = 'Enfold needs the WebView2 Runtime';
  AskLine      = 'Setup is waiting for your answer.';
  QWhat        = 'Microsoft''s WebView2 Runtime draws Enfold''s window, and this PC does not have it.';
  QTried       = 'A try for your account alone did not work.';
  QWhy         = 'Microsoft''s installer adds it for the whole PC, so Windows asks for permission.';
  QUser        = 'Microsoft''s installer first tries to add it for your account alone, which ' +
                 'needs no permission.';
  QInstall     = 'Install it';
  QInstallNote = 'Windows asks for permission next.';
  QUserNote    = 'Windows does not ask for permission for this try.';
  QLeave       = 'Or click Cancel to leave Setup. Nothing is installed.';
  { While Microsoft's installer runs. }
  RunTitle = 'Installing the WebView2 Runtime';
  RunLine  = 'Microsoft''s installer shows its progress in its own window.';
  RunBody  = 'Enfold needs Microsoft''s WebView2 Runtime to draw its window. Setup goes on ' +
             'when Microsoft''s installer has finished.';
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
  WError       = 'Setup could not run Microsoft''s installer:';
  WTry         = 'Try again';
  WTryNote     = 'Windows asks for permission again.';
  WOpen        = 'Open Microsoft''s download page';
  WOpenNote    = 'Install the runtime there, then choose Try again.';
  WLeave       = 'Or click Cancel to leave Setup. Nothing of Enfold''s has been installed.';
  { A run that left the runtime missing, before its hint. }
  RanMissing   = 'Microsoft''s installer ran, but the runtime is still missing. ';
  { The runtime came. }
  DoneTitle    = 'The WebView2 Runtime is installed';
  DoneLine     = 'Enfold itself is not installed yet. Click Next to continue.';
  DoneElevated = 'Microsoft''s installer added it for the whole PC.';
  DoneUser     = 'Microsoft''s installer added it for your account alone, so Windows did not ' +
                 'ask for permission.';
  DoneFound    = 'Setup looked again and found it on this PC.';
  { Cancel, once the runtime came in this run: Setup's own question says that
    nothing was changed. }
  LeaveAfter   = 'Setup has not installed Enfold yet. If you leave now, only the WebView2 ' +
                 'Runtime stays installed.' + Para + 'Leave Setup?';
  { The stop page's reason and lines; the silent run's text. }
  ReasonAbsent = 'The WebView2 Runtime is not installed.';
  NeedsLine = 'Enfold needs Microsoft''s WebView2 Runtime to draw its window. ';
  BackLine  = 'Click Back twice to try again. Or install the runtime from Microsoft''s page, ' +
              'then run this installer again:';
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
  { What the runtime page shows. }
  TView = (vQuestion, vRunning, vHappened, vInstalled);

var
  Stopped: Boolean;         { PrepareToInstall returned a reason }
  Prepared: Boolean;        { PrepareToInstall returned the empty string; ssInstall needs it }
  NothingLine: String;      { the stop page's line under its title }
  RuntimeStop: Boolean;     { the stop came from the runtime check: Back and the link }
  StopReason: String;       { a runtime stop's reason, the stop page's first paragraph }
  StopLink: TNewLinkLabel;  { Microsoft's address on the Preparing page; hidden but there }
  { The runtime page (between Select Additional Tasks and Install Enfold). }
  RuntimePage: TWizardPage;
  BodyText, LeaveText: TNewStaticText;
  ShieldButton: TNewButton; { the elevated run; it carries Windows' shield from its creation on }
  UserButton: TNewButton;   { the run as the user; never a shield }
  PageButton: TNewButton;   { Microsoft's page in the browser }
  View: TView;
  HappenedText: String;     { the text of vHappened }
  DoneText: String;         { the text of vInstalled }
  UserTried: Boolean;       { the run as the user was made in this Setup }
  UserCode: String;         { its exit code, when it had one }
  Failures: Integer;        { how often vHappened was shown: the second says "still" }
  RuntimeCame: Boolean;     { the runtime was absent on the page and came in this run }
  Busy: Boolean;            { a handler of the page is at work }
  PaintedAt: DWORD;         { the tick at which PaintPage last drew the page }

function CreateFile(Name: String; Access, Share: Cardinal; Security: NativeInt;
  Creation, Flags: Cardinal; Template: NativeInt): NativeInt;
  external 'CreateFileW@kernel32.dll stdcall';
function CloseHandle(Handle: NativeInt): BOOL;
  external 'CloseHandle@kernel32.dll stdcall';
function GetTickCount: DWORD;
  external 'GetTickCount@kernel32.dll stdcall';
function GetDoubleClickTime: DWORD;
  external 'GetDoubleClickTime@user32.dll stdcall';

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

{ Is the next run of Microsoft's installer the elevated one? With Edge's
  machine-level updater the run as the user cannot work (S9), and that run is
  made once at most. }
function NextRunElevated: Boolean;
begin
  Result := EdgeMachineUpdater or UserTried;
end;

{ The focus, where the control can take it. }
procedure FocusOn(C: TWinControl);
begin
  try
    if C.CanFocus then
      WizardForm.ActiveControl := C;
  except
    Log('The focus could not be set: ' + GetExceptionMessage);
  end;
end;

{ The runtime page, drawn from View and what is kept beside it: the one place
  that sets its words, its buttons and, while it is the current page, the
  wizard's own buttons. Exactly one of ShieldButton and UserButton shows, by
  NextRunElevated; the shield itself never moves. Next shows only once the
  runtime is there; Back and Cancel are greyed while Microsoft's installer
  runs, since Setup greys nothing on a page of the script's. }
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

  ShieldButton.Visible := Asking and Shield;
  UserButton.Visible := Asking and not Shield;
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
    WizardForm.NextButton.Visible := View = vInstalled;
    WizardForm.BackButton.Enabled := View <> vRunning;
    WizardForm.CancelButton.Enabled := View <> vRunning;
  end;
  PaintedAt := GetTickCount;
end;

{ Drawn now, before a call that does not return for a while: Windows' prompt
  stands in front until it is answered, and only afterwards does Setup's wait
  handle messages. }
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

{ An error raised in a handler of the page: shown as what happened, with the
  error's own words. It raises nothing itself. }
procedure ShowError(const Msg: String);
begin
  try
    Log('The runtime page: ' + Msg);
    ShowHappened(WError + CRLF + Msg);
  except
    Log('The runtime page could not be drawn: ' + GetExceptionMessage);
  end;
end;

{ After a handler: Next when the runtime came; else the button that was
  pressed, when it still shows; else Cancel. Setup never moves the focus onto
  the shield by itself: only a press of ShieldButton leaves it there. }
procedure FocusAfter(Pressed: TWinControl);
begin
  if View = vInstalled then
    FocusOn(WizardForm.NextButton)
  else if Pressed.CanFocus then
    FocusOn(Pressed)
  else
    FocusOn(WizardForm.CancelButton);
end;

{ Microsoft's bootstrapper in Setup's temporary folder, unpacked when it is
  not there (security software can remove it between tries). It raises on
  any failure. }
function Bootstrapper: String;
begin
  Result := ExpandConstant('{tmp}\') + WV2Setup;
  if not FileExists(Result) then
    ExtractTemporaryFile(WV2Setup);
end;

{ A press of a button that runs Microsoft's installer counts only when the
  page has stood as it is for the time of a double click. A click made
  before the page changed - the second click of a double click, or one that
  waited in the queue while a handler ran - was made on what stood there
  before: the button without the shield, or Install it before its outcome
  was shown. It is never a press of the button that stands there now; an
  ignored press starts nothing. }
function Armed: Boolean;
begin
  Result := (GetTickCount - PaintedAt) >= GetDoubleClickTime;
  if not Result then
    Log('The runtime page: a press made before the page had settled was ignored.');
end;

{ ShieldButton: Install it, or Try again, with Windows' shield. THE ONE
  ELEVATION of the whole script is the ShellExec with runas below. It is
  reached only from here, the OnClick of the button that carries the shield -
  which Setup never presses, in no mode, and which the script never calls -
  on the runtime page, not in a silent run, and with the runtime read absent
  on the line before. Without /silent, so Microsoft's window shows; one UAC
  prompt, Microsoft's, for each press. }
procedure ElevatedClick(Sender: TObject);
var
  Setup: String;
  Rc: Integer;
begin
  try
    if not Busy and not WizardSilent and (WizardForm.CurPageID = RuntimePage.ID)
       and Armed then begin
      Busy := True;
      try
        Log('The runtime page: ' + ShieldButton.Caption + ' was chosen (the elevated run).');
        if RuntimePresent then begin
          Log('The WebView2 Runtime is present; nothing was run.');
          ShowInstalled(DoneFound);
        end else begin
          Setup := Bootstrapper;
          ShowRunning;
          if RuntimePresent then begin
            Log('The WebView2 Runtime is present; nothing was run.');
            ShowInstalled(DoneFound);
          end else if ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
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
        Busy := False;
        WizardForm.BackButton.Enabled := True;
        WizardForm.CancelButton.Enabled := True;
      end;
      FocusAfter(ShieldButton);
    end;
  except
    ShowError(GetExceptionMessage);
    FocusAfter(ShieldButton);
  end;
end;

{ UserButton: Install it, or Try again, with no shield. The run as the user,
  never elevated, once at most: it can work only without Edge's machine-level
  updater, and then with no prompt at all. When it leaves the runtime missing
  the page asks again, now with the shield; the elevated run never follows by
  itself. }
procedure UserClick(Sender: TObject);
var
  Setup: String;
  Rc: Integer;
begin
  try
    if not Busy and not WizardSilent and (WizardForm.CurPageID = RuntimePage.ID)
       and Armed then begin
      Busy := True;
      try
        Log('The runtime page: ' + UserButton.Caption + ' was chosen (the run as the user).');
        if RuntimePresent then begin
          Log('The WebView2 Runtime is present; nothing was run.');
          ShowInstalled(DoneFound);
        end else begin
          Setup := Bootstrapper;
          ShowRunning;
          if RuntimePresent then begin
            Log('The WebView2 Runtime is present; nothing was run.');
            ShowInstalled(DoneFound);
          end else begin
            if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
              Log('WebView2 bootstrapper (as user) exit code: ' + Hex(Rc));
              if HasCode(Rc) then
                UserCode := Hex(Rc);
            end else
              Log('WebView2 bootstrapper (as user) did not start: ' + SysErrorMessage(Rc));
            UserTried := True;
            if RuntimePresent then
              ShowInstalled(DoneUser)
            else
              ShowQuestion;
          end;
        end;
      finally
        Busy := False;
        WizardForm.BackButton.Enabled := True;
        WizardForm.CancelButton.Enabled := True;
      end;
      FocusAfter(UserButton);
    end;
  except
    ShowError(GetExceptionMessage);
    FocusAfter(UserButton);
  end;
end;

{ PageButton: Microsoft's page in the browser, as the user. Nothing is
  elevated and nothing is installed by Setup; the title and the count stay. }
procedure OpenClick(Sender: TObject);
begin
  try
    if not Busy and not WizardSilent and (WizardForm.CurPageID = RuntimePage.ID) then begin
      if OpenMicrosoftPage then
        HappenedText := WPageOpen
      else
        HappenedText := WPageNotOpen;
      PaintPage;
    end;
  except
    ShowError(GetExceptionMessage);
  end;
end;

{ The runtime, looked for once more before the files: the runtime page comes
  before Install Enfold and is the only place that installs it, so a normal
  run arrives here with the runtime in place. A silent run skips that page -
  nobody can answer it - and stops here, as a run does whose runtime went
  away in between. Empty when it is present, else the stop's text. }
function RuntimeCheck: String;
begin
  Result := '';
#ifdef ForcePrepareError
  { A test build only (ISCC -dForcePrepareError; never the shipped installer):
    the error PrepareToInstall must turn into a stop, raised before anything
    is read, so that the stop page can be seen on any machine. }
  RaiseException('A forced error, for the test of the stop page.');
#endif
  if not RuntimePresent then begin
    Log('Stopped: the WebView2 Runtime is not installed.');
    Result := StopText(ReasonAbsent);
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Prepared := False;
  try
    RuntimeStop := False;
    StopReason := '';
    StopLink.Visible := False;
    NothingLine := 'Nothing was installed on this computer.';
    Result := RuntimeCheck;
    RuntimeStop := Result <> '';
    if Result = '' then begin
      NothingLine := 'Nothing was changed on this computer.';
      { Last before the files, so nothing that could stop the install comes after it. }
      Result := RunningCheck(False);
    end;
  except
    { An error raised here must be a stop too: left to Setup, it is shown as a
      box and the Preparing page stays with Next enabled, and Next goes on to
      the files without this function. It is one of the other stops: one
      Close. }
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

{ A command link of the runtime page, as Setup's own dark task dialog makes
  its choices (a TNewButton of the command-link style, its label's font at
  twelve ninths): hidden until PaintPage places it. }
function NewCommandLink: TNewButton;
begin
  Result := TNewButton.Create(RuntimePage);
  Result.Style := bsCommandLink;
  Result.Left := 0;
  Result.Top := 0;
  Result.Width := RuntimePage.SurfaceWidth;
  Result.Anchors := [akLeft, akTop, akRight];
  Result.Visible := False;
  Result.Parent := RuntimePage.Surface;
  Result.Font.Height := MulDiv(Result.Font.Height, 12, 9);
end;

function NewPageText: TNewStaticText;
begin
  Result := TNewStaticText.Create(RuntimePage);
  Result.AutoSize := False;
  Result.WordWrap := True;
  Result.ShowAccelChar := False;
  Result.Left := 0;
  Result.Top := 0;
  Result.Width := RuntimePage.SurfaceWidth;
  Result.Anchors := [akLeft, akTop, akRight];
  Result.Parent := RuntimePage.Surface;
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

  { The runtime page: after Select Additional Tasks, before Install Enfold;
    shown only on a PC without the runtime (ShouldSkipPage). The shield is
    set here, once, on the one button whose press elevates. }
  RuntimePage := CreateCustomPage(wpSelectTasks, QTitle, AskLine);
  BodyText := NewPageText;
  ShieldButton := NewCommandLink;
  ShieldButton.ElevationRequired := True;
  ShieldButton.OnClick := @ElevatedClick;
  UserButton := NewCommandLink;
  UserButton.CommandLinkHint := QUserNote;
  UserButton.OnClick := @UserClick;
  PageButton := NewCommandLink;
  PageButton.Caption := WOpen;
  PageButton.CommandLinkHint := WOpenNote;
  PageButton.OnClick := @OpenClick;
  LeaveText := NewPageText;
  View := vQuestion;
  PaintPage;
  { The maintenance page goes HERE, in the next release (APP.md 14,
    "Maintenance"): a page made with CreateCustomPage before the Ready page,
    offering Update / Repair / Uninstall when the uninstall entry already
    holds a version, and AppModifyPath in [Setup] so that Modify in Apps &
    features finds it. 1.0 has no predecessor to tell apart, so it installs. }
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  { MemoTasksInfo is left out: the desktop shortcut is named here, in this list.
    The runtime is not named: the page before this one has installed it. }
  Result := MemoDirInfo + NewLine + NewLine +
            'Also set up:' + NewLine +
            Space + 'A Start menu shortcut' + NewLine;
  if WizardIsTaskSelected('desktopicon') then
    Result := Result + Space + 'A desktop shortcut' + NewLine;
  Result := Result + Space + '.efd archives open with Enfold';
end;

{ The runtime page is shown only where it can be answered and has something
  to ask: never in a silent run (Setup would press Next on it, and nobody
  could press its buttons; PrepareToInstall stops instead), and not with the
  runtime in place. Read each time Setup asks, forward and back. }
function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := (PageID = RuntimePage.ID) and (WizardSilent or RuntimePresent);
end;

{ Next on the runtime page shows only once the runtime is there, and it runs
  nothing: it reads once more and stays when the runtime is not there. }
function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID = RuntimePage.ID then begin
    Result := RuntimePresent;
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

{ Cancel before the install, once the runtime came in this run: Setup's own
  question says that nothing was changed, which is no longer so. Confirm
  comes False on a stopped Preparing page, which closes with no question. }
procedure CancelButtonClick(CurPageID: Integer; var Cancel, Confirm: Boolean);
begin
  if RuntimeCame and Confirm then begin
    Confirm := False;
    Cancel := MsgBox(LeaveAfter, mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
  end;
end;

{ Setup calls this for the Preparing page before PrepareToInstall runs and
  again when it stops there, after it has written the reason into the page;
  only the second call acts. On a stopped Preparing page Setup closes without
  the "Leave Setup?" box. A runtime stop keeps Setup's Back, which leads to
  Install Enfold and, once more, to the runtime page; the other stops keep
  one Close. For the runtime page: Setup has just put the focus on the
  page's first button, so the focus goes to Cancel first of all, as on
  Setup's own page that cannot go on - never left on a button that runs
  Microsoft's installer, even if drawing fails - then the runtime is read
  again and the page is drawn. }
procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpReady then begin
    { Back from a stop: the next Install is a new try. }
    Stopped := False;
    StopLink.Visible := False;
  end;
  if CurPageID = RuntimePage.ID then begin
    FocusOn(WizardForm.CancelButton);
    try
      if RuntimePresent then begin
        if View <> vInstalled then
          ShowInstalled(DoneFound)
        else
          PaintPage;
        FocusOn(WizardForm.NextButton);
      end else begin
        if (View = vInstalled) or (View = vRunning) then
          View := vQuestion;
        PaintPage;
        FocusOn(WizardForm.CancelButton);
      end;
    except
      Log('The runtime page could not be drawn: ' + GetExceptionMessage);
    end;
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
