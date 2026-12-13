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
  Setup exits) and opens enfold.exe with OPEN_EXISTING, which neither
  creates nor truncates. A non-empty string from PrepareToInstall is a stop:
  Setup stays on its Preparing page, before ssInstall, and exits with code 7. }

const
  WV2Client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WV2Url    = 'https://developer.microsoft.com/microsoft-edge/webview2/';
  WV2Setup  = 'MicrosoftEdgeWebview2Setup.exe';
  EfdKey    = 'Software\Classes\.efd';
  EfdClass  = 'Enfold.efd';
  EfdBackup = 'Enfold.efd_backup';
  ClassKey  = 'Software\Classes\Enfold.efd';
  NsisKey   = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\dreamxwarden01Enfold';
  CRLF      = #13#10;
  Para      = #13#10#13#10;
  Needs     = 'Enfold needs the Microsoft Edge WebView2 Runtime, and it was not installed: ';
  Fix       = 'Install the runtime from' + CRLF + WV2Url + CRLF + 'and run this installer again.';
  GenericWrite    = $40000000;
  ShareAll        = 7;      { FILE_SHARE_READ or FILE_SHARE_WRITE or FILE_SHARE_DELETE }
  OpenExisting    = 3;
  AttrNormal      = $80;
  InvalidHandle   = -1;
  ErrFileNotFound = 2;
  ErrPathNotFound = 3;
  ErrAccessDenied = 5;
  ErrSharing      = 32;

var
  RuntimeMissing: Boolean;  { set once in InitializeWizard, for the Ready page's list }
  Stopped: Boolean;         { PrepareToInstall returned a reason }
  Prepared: Boolean;        { PrepareToInstall returned the empty string; ssInstall needs it }
  NothingLine: String;      { the stop page's line under its title }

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

{ The runtime (S8 to S12): as the user, then - asked - elevated; a stop if it
  is still absent. Empty when it is present or was installed. Both runs are
  without /silent, so Microsoft's window shows its progress. The elevation is
  the ShellExec below, reached only with the runtime still absent (after the
  run as the user, where that run is made) and a Yes just given: the one UAC
  prompt this install can show, Microsoft's. }
function InstallRuntime: String;
var
  Setup, UserCode: String;
  Rc: Integer;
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
  ShowStep('Installing the WebView2 Runtime',
           'Microsoft''s installer shows its progress in its own window.',
           'Enfold needs the Microsoft Edge WebView2 Runtime. Setup goes on when Microsoft''s ' +
           'installer has finished.');
  ExtractTemporaryFile(WV2Setup);
  Setup := ExpandConstant('{tmp}\') + WV2Setup;
  UserCode := '';
  if EdgeMachineUpdater then
    Log('Edge''s machine-level updater is present: the run as the user is skipped.')
  else begin
    if Exec(Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
      Log('WebView2 bootstrapper (as user) exit code: ' + Hex(Rc));
      { Kept for the stop only when it is a real failure code, as below. }
      if (Rc <> 0) and (Rc <> 259) and (Rc <> -1) then
        UserCode := Hex(Rc);
    end else
      Log('WebView2 bootstrapper (as user) did not start: ' + SysErrorMessage(Rc));
    if RuntimePresent then
      Exit;
  end;
  if MsgBox('Enfold needs the Microsoft Edge WebView2 Runtime. Install it now? Windows will ' +
            'ask for permission ' + #$2014 + ' it is Microsoft''s installer.',
            mbConfirmation, MB_YESNO) <> IDYES then begin
    Log('Stopped: the WebView2 Runtime was not installed (No was chosen).');
    Result := Needs + 'you chose not to install it.' + Para + Fix;
    Exit;
  end;
  if not ShellExec('runas', Setup, '/install', '', SW_SHOWNORMAL, ewWaitUntilTerminated, Rc) then begin
    Log('Stopped: the elevated run did not start (Windows error ' + IntToStr(Rc) + ').');
    Result := Needs + 'Windows did not allow Microsoft''s installer to run (the permission ' +
              'was declined).' + Para + 'The runtime is installed for the whole machine, so ' +
              'an administrator installs it once from' + CRLF + WV2Url + CRLF +
              'and after that any account can install Enfold.';
    Exit;
  end;
  Log('WebView2 bootstrapper (elevated) exit code: ' + Hex(Rc));
  if RuntimePresent then
    Exit;
  Log('Stopped: the WebView2 Runtime is still absent after the elevated run.');
  { 259 (STILL_ACTIVE) and -1 are what Setup leaves in the code when no
    process handle or no exit code was to be had. }
  if (Rc <> 0) and (Rc <> 259) and (Rc <> -1) then
    Result := Needs + 'Microsoft''s installer reported code ' + Hex(Rc) + '.' + Para + Fix
  else if UserCode <> '' then
    Result := Needs + 'Microsoft''s installer reported code ' + UserCode + ' when run as you.' +
              Para + Fix
  else
    Result := Needs + 'Microsoft''s installer did not install it.' + Para + Fix;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Prepared := False;
  NothingLine := 'Nothing was installed on this computer.';
  try
    Result := InstallRuntime;
    if Result = '' then begin
      ShowStep(SetupMessage(msgWizardPreparing), SetupMessage(msgPreparingDesc), '');
      NothingLine := 'Nothing was changed on this computer.';
      { Last before the files, so nothing that could stop the install comes after it. }
      Result := RunningCheck(False);
    end;
  except
    { An error raised here (ExtractTemporaryFile raises on any failure) must be a
      stop too: left to Setup, it is shown as a box and the Preparing page stays
      with Next enabled, and Next goes on to the files without this function. }
    Log('Stopped: ' + GetExceptionMessage);
    Result := 'Setup could not get ready:' + CRLF + GetExceptionMessage;
  end;
  Stopped := Result <> '';
  Prepared := Result = '';
end;

procedure InitializeWizard;
begin
  RuntimeMissing := not RuntimePresent;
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
  if RuntimeMissing then
    Result := Result + NewLine + NewLine +
              'Installed first:' + NewLine +
              Space + 'Microsoft Edge WebView2 Runtime, by Microsoft''s installer' + NewLine +
              Space + 'Windows may ask for permission';
end;

{ Setup calls this for the Preparing page before PrepareToInstall runs and
  again when it stops there, after it has written the reason into the page;
  only the second call acts. On a stopped Preparing page Setup closes without
  the "Leave Setup?" box. }
procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpPreparing) and Stopped then begin
    WizardForm.PageNameLabel.Caption := 'Enfold was not installed';
    WizardForm.PageDescriptionLabel.Caption := NothingLine;
    WizardForm.AdjustLabelHeight(WizardForm.PreparingLabel);
    WizardForm.BackButton.Visible := False;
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
