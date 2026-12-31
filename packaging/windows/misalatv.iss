; MiSalaTV's Windows installer (Inno Setup 6).
;
;   iscc /DAppVersion=0.1.0-beta.1 /DExe=path\to\misalatv.exe /DOut=dir misalatv.iss
;
; Exe is the build without a console window (go build -H windowsgui). It is
; installed for the current user only (no administrator prompt), started at
; every sign-in from the Run key, and logs to %LOCALAPPDATA%\MiSalaTV\Logs.
; Settings and history (%APPDATA%\misalatv) stay when it is uninstalled.
; Not signed: SmartScreen asks once ("More info" -> "Run anyway").

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef Exe
  #define Exe "misalatv.exe"
#endif
#ifndef Out
  #define Out "."
#endif

[Setup]
AppId={{6B7C1E52-3D2A-4F0E-9C1B-C0C4C10C0001}
AppName=misala.tv
AppVersion={#AppVersion}
AppPublisher=misala.tv
AppPublisherURL=https://misala.tv
DefaultDirName={localappdata}\Programs\MiSalaTV
DisableDirPage=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir={#Out}
OutputBaseFilename=misalatv_{#AppVersion}_windows_setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayName=misala.tv
UninstallDisplayIcon={app}\misalatv.ico
SetupIconFile=misalatv.ico
UsePreviousAppDir=no
CloseApplications=no

[Files]
Source: "{#Exe}"; DestDir: "{app}"; DestName: "misalatv.exe"; Flags: ignoreversion
Source: "misalatv.ico"; DestDir: "{app}"; Flags: ignoreversion

[Registry]
; MiSalaTV was Couchlog: Couchlog no longer starts at sign-in
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: none; ValueName: "Couchlog"; Flags: deletevalue
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "MiSalaTV"; \
  ValueData: """{app}\misalatv.exe"" server -log ""{localappdata}\MiSalaTV\Logs\misalatv.log"""; Flags: uninsdeletevalue

[Icons]
Name: "{userprograms}\misala.tv"; Filename: "http://127.0.0.1:7791/"; IconFilename: "{app}\misalatv.ico"; Comment: "Open the misala.tv dashboard"

[Run]
Filename: "{app}\misalatv.exe"; Parameters: "server -log ""{localappdata}\MiSalaTV\Logs\misalatv.log"""; Flags: nowait runasoriginaluser
Filename: "http://127.0.0.1:7791/"; Description: "Open the dashboard"; Flags: postinstall shellexec nowait skipifsilent

[InstallDelete]
; Couchlog's program and logs (its settings move to MiSalaTV's folder on the first start)
Type: filesandordirs; Name: "{localappdata}\Programs\Couchlog"
Type: filesandordirs; Name: "{localappdata}\Couchlog\Logs"
Type: files; Name: "{userprograms}\Couchlog.url"
; the shortcut up to beta 9, by the earlier name (folders and the Run key keep it)
Type: files; Name: "{userprograms}\MiSalaTV.url"

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM misalatv.exe"; Flags: runhidden; RunOnceId: "StopMiSalaTV"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\MiSalaTV\Logs"

[Code]
const
  WM_CLOSE = $0010;

// Ask a running MiSalaTV to quit, by the window behind its tray icon, so it
// takes the icon with it; then stop what is left (older versions have none).
procedure StopMiSalaTV;
var
  Wnd: HWND;
  I, Code: Integer;
begin
  Wnd := FindWindowByClassName('MiSalaTVTray');
  if Wnd <> 0 then
  begin
    PostMessage(Wnd, WM_CLOSE, 0, 0);
    for I := 1 to 50 do
    begin
      if FindWindowByClassName('MiSalaTVTray') = 0 then break;
      Sleep(100);
    end;
  end;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM misalatv.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
end;

// Stop a running MiSalaTV first, so an update can replace the file.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Code: Integer;
begin
  StopMiSalaTV;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM couchlog.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  Sleep(500);
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then StopMiSalaTV;
end;
