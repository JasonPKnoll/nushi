; Nushi's installer for Windows (ADR 0177), built by Inno Setup 6 from
; tools/package-windows.sh's package, app\build\windows\nushi: the release
; bundle (nushi.exe, its DLLs, data\) with nushid.exe beside it, as
; app_install_windows.dart looks for it. It installs for the user who runs
; it, with no admin rights: the files to %LOCALAPPDATA%\Programs\Nushi, a
; Start menu shortcut, and the uninstaller's entry in Apps (HKCU). The
; uninstaller removes what it installed, and the app's entries named
; below: the data folder, %LOCALAPPDATA%\Nushi, and the assistant's home,
; %USERPROFILE%\.nushi\assistant, stay.
; Paths here are relative to this file's folder.
;
; NUSHI_VERSION is the version (X.Y.Z or X.Y.Z-suffix), set by the script.
; The uninstaller also removes what the app wrote that names this install:
; Start at login's Run value, when it starts this install's nushi.exe, the
; registration of its AppUserModelID for notifications, and its activator's
; COM server, when that starts this install's nushi.exe.

#define Version GetEnv("NUSHI_VERSION")
#if Version == ""
  #error Set NUSHI_VERSION: tools/package-windows.sh builds this
#endif
; The version Windows's file version takes: four numbers, so no suffix.
#if Pos("-", Version) > 0
  #define FileVersion Copy(Version, 1, Pos("-", Version) - 1)
#else
  #define FileVersion Version
#endif
; The app's AppUserModelID, on its shortcut: what Windows groups its windows
; by on the taskbar and what its notifications name it by. The Mac's bundle
; id and Linux's application id.
#define AppUserModelID "com.nushihq.Nushi"
#define Package "..\..\build\windows\nushi"

[Setup]
; Never changed: Windows knows the install by it, for upgrades and Apps.
AppId={{218123F6-E223-4E43-B3EB-4559E4600DA6}
AppName=Nushi
AppVersion={#Version}
AppVerName=Nushi {#Version}
AppPublisher=Nushi
AppPublisherURL=https://github.com/afrase/nushi
AppSupportURL=https://github.com/afrase/nushi/issues
AppUpdatesURL=https://github.com/afrase/nushi/releases
VersionInfoVersion={#FileVersion}
; Per user, never elevated: {autopf} is then %LOCALAPPDATA%\Programs and
; {autoprograms} the user's Start menu; the uninstaller's entry goes in
; HKCU. Without PrivilegesRequiredOverridesAllowed there's no asking for an
; install for everyone.
PrivilegesRequired=lowest
DefaultDirName={autopf}\Nushi
UsePreviousAppDir=no
DisableDirPage=yes
DisableProgramGroupPage=yes
; x64 only: Flutter builds the app for the machine it builds on.
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; Windows 10 1809: the daemon's terminals need its ConPTY.
MinVersion=10.0.17763
OutputDir=..\..\build\windows
OutputBaseFilename=nushi-{#Version}-windows-amd64-setup
SetupIconFile=..\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\nushi.exe
UninstallDisplayName=Nushi
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
; nushid -stop-for-setup stops the daemon first (the [Code] below); the
; Restart Manager then closes anything else holding the files. What starts
; Nushi again after an upgrade is the last page's Launch Nushi box, ticked
; unless the user unticks it, and never shown in a silent run.
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Files]
; This build's nushid, unpacked alone first, stops the old install's
; daemons (PrepareToInstall): it runs from {tmp}, so it holds no file of
; the install's, and an older nushid needn't know the subcommand.
Source: "{#Package}\nushid.exe"; DestDir: "{tmp}"; Flags: dontcopy
Source: "{#Package}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
; Started in the home folder, so the app, and the daemon it starts, don't
; hold the install's folder as their current folder. A daemon started
; another way may: it's stopped before any file goes all the same.
Name: "{autoprograms}\Nushi"; Filename: "{app}\nushi.exe"; WorkingDir: "{%USERPROFILE}"; AppUserModelID: "{#AppUserModelID}"

[Run]
; Through the shortcut, so the app runs with its AppUserModelID.
Filename: "{autoprograms}\Nushi.lnk"; Description: "{cm:LaunchProgram,Nushi}"; Flags: shellexec nowait postinstall skipifsilent

[Code]
const
  UninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{218123F6-E223-4E43-B3EB-4559E4600DA6}_is1';
  { nushid -stop-for-setup's exit codes (cmd/nushid/stopforsetup_windows.go). }
  SetupStopped = 0;
  SetupAppOpen = 3;
  { Start at login's entry, as the app writes it (login_item_windows.dart):
    a value of the user's Run key, and Windows's record of whether it's
    turned off in Settings > Apps > Startup. }
  RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
  ApprovedKey = 'Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run';
  LoginValue = 'Nushi daemon';
  { Where the app registers its AppUserModelID's name and icon for its
    notifications, and the COM server a click on one starts, as the
    notifications' runner code writes them (app_identity.cpp). }
  AppIdKey = 'Software\Classes\AppUserModelId\{#AppUserModelID}';
  ActivatorKey = 'Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}';

{ Hiding the directory page still allows /DIR and /LOADINF. Only upgrade
  a populated folder when this installer's uninstall entry names it.
  Leave old files to the uninstall log, never delete a whole asset tree. }
function InstallFolderOK(): Boolean;
var
  Folder, Previous: String;
  Entry: TFindRec;
begin
  Result := False;
  Folder := ExpandConstant('{app}');
  if Folder <> ExpandConstant('{autopf}\Nushi') then
    Exit;
  if not DirExists(Folder) then
    Result := True
  else if RegQueryStringValue(HKCU, UninstallKey, 'InstallLocation', Previous) and
    (RemoveBackslashUnlessRoot(Previous) = Folder) then
    Result := True
  else if FindFirst(Folder + '\*', Entry) then
  begin
    try
      repeat
        if (Entry.Name <> '.') and (Entry.Name <> '..') then
          Exit;
      until not FindNext(Entry);
      Result := True;
    finally
      FindClose(Entry);
    end;
  end;
end;

{ StopInstall runs Daemon (a nushid.exe) with -stop-for-setup on the
  install's folder until nothing of Nushi's runs from there, asking the
  user to quit Nushi, or to end a daemon that won't stop, between tries.
  False when the user cancels. A silent run asks too, and waits, unless it
  has /SUPPRESSMSGBOXES, which answers Cancel: then it fails at once.
  Continue only after the helper has confirmed the install is idle. }
function StopInstall(const Daemon: String): Boolean;
var
  Code: Integer;
  Msg: String;
begin
  Result := False;
  while True do
  begin
    if not Exec(Daemon, '-stop-for-setup ' + AddQuotes(ExpandConstant('{app}')), '', SW_HIDE,
      ewWaitUntilTerminated, Code) then
    begin
      Log('nushid -stop-for-setup did not run: ' + SysErrorMessage(Code));
      Msg := 'Could not check whether Nushi is running. Check nushid.exe, then click Retry.';
    end
    else if Code = SetupStopped then
    begin
      Result := True;
      Exit;
    end
    else if Code = SetupAppOpen then
      Msg := 'Nushi is open. Quit Nushi, then click Retry.'
    else
      Msg := 'Nushi''s daemon (nushid.exe) didn''t stop. End it in Task Manager, then click Retry.';
    if SuppressibleMsgBox(Msg, mbError, MB_RETRYCANCEL, IDCANCEL) <> IDRETRY then
      Exit;
  end;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  if not InstallFolderOK() then
  begin
    Result := ExpandConstant('Nushi needs an empty folder or an existing installation at {autopf}\Nushi.');
    Exit;
  end;
  Result := '';
  ExtractTemporaryFile('nushid.exe');
  if not StopInstall(ExpandConstant('{tmp}\nushid.exe')) then
    Result := 'Could not confirm that Nushi stopped. No files were changed.';
end;

{ The uninstaller stops the daemon at usUninstall: after the user said yes
  to removing Nushi and before any file goes. InitializeUninstall would
  run before that question, stopping chats for an uninstall the user then
  turns down. Abort there ends the uninstall with nothing removed. }
procedure StopForUninstall();
var
  Daemon: String;
begin
  Daemon := ExpandConstant('{app}\nushid.exe');
  if not StopInstall(Daemon) then
    Abort;
end;

{ Once the files are gone: Start at login's entry if it starts this
  install's app (another copy's is that copy's), as Linux's install.sh
  --uninstall removes its autostart entry; the AppUserModelID's
  registration, so Windows's notification settings don't list Nushi; and
  its activator's COM server if it starts this install's app, so nothing
  starts a program that's gone when a notification is clicked. }
procedure RemoveAppEntries();
var
  App, Command, Icon: String;
begin
  App := ExpandConstant('{app}\nushi.exe');
  if RegQueryStringValue(HKCU, RunKey, LoginValue, Command) and
    ((Command = '"' + App + '" -login') or
     ((Pos(' ', App) = 0) and (Command = App + ' -login'))) then
  begin
    RegDeleteValue(HKCU, RunKey, LoginValue);
    RegDeleteValue(HKCU, ApprovedKey, LoginValue);
  end;
  { Copies share the id. Check both paths in case a different copy
    has registered its own icon or activation command since setup. }
  if RegQueryStringValue(HKCU, ActivatorKey + '\LocalServer32', '', Command) and
    ((Command = '"' + App + '"') or ((Pos(' ', App) = 0) and (Command = App))) then
  begin
    if RegQueryStringValue(HKCU, AppIdKey, 'IconUri', Icon) and
      (Icon = ExpandConstant('{app}\app_icon.png')) then
      RegDeleteKeyIncludingSubkeys(HKCU, AppIdKey);
    RegDeleteKeyIncludingSubkeys(HKCU, ActivatorKey);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    StopForUninstall()
  else if CurUninstallStep = usPostUninstall then
    RemoveAppEntries();
end;
