; Couchlog's Windows installer (Inno Setup 6).
;
;   iscc /DAppVersion=0.1.0-beta.1 /DExe=path\to\couchlog.exe /DOut=dir couchlog.iss
;
; Exe is the build without a console window (go build -H windowsgui). It is
; installed for the current user only (no administrator prompt), started at
; every sign-in from the Run key, and logs to %LOCALAPPDATA%\Couchlog\Logs.
; Settings and history (%APPDATA%\couchlog) stay when it is uninstalled.
; Not signed: SmartScreen asks once ("More info" -> "Run anyway").

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef Exe
  #define Exe "couchlog.exe"
#endif
#ifndef Out
  #define Out "."
#endif

[Setup]
AppId={{6B7C1E52-3D2A-4F0E-9C1B-C0C4C10C0001}
AppName=Couchlog
AppVersion={#AppVersion}
AppPublisher=Couchlog
AppPublisherURL=https://github.com/ALi3naTEd0/tv-discord-presence
DefaultDirName={localappdata}\Programs\Couchlog
DisableDirPage=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir={#Out}
OutputBaseFilename=couchlog_{#AppVersion}_windows_setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayName=Couchlog
UninstallDisplayIcon={app}\couchlog.exe
CloseApplications=no

[Files]
Source: "{#Exe}"; DestDir: "{app}"; DestName: "couchlog.exe"; Flags: ignoreversion

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Couchlog"; \
  ValueData: """{app}\couchlog.exe"" server -log ""{localappdata}\Couchlog\Logs\couchlog.log"""; Flags: uninsdeletevalue

[Icons]
Name: "{userprograms}\Couchlog"; Filename: "http://127.0.0.1:7791/"; IconFilename: "{app}\couchlog.exe"; Comment: "Open Couchlog's dashboard"

[Run]
Filename: "{app}\couchlog.exe"; Parameters: "server -log ""{localappdata}\Couchlog\Logs\couchlog.log"""; Flags: nowait runasoriginaluser
Filename: "http://127.0.0.1:7791/"; Description: "Open the dashboard"; Flags: postinstall shellexec nowait skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM couchlog.exe"; Flags: runhidden; RunOnceId: "StopCouchlog"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\Couchlog\Logs"

[Code]
// Stop a running Couchlog first, so an update can replace the file.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Code: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM couchlog.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  Sleep(500);
  Result := '';
end;

