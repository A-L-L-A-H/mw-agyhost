#pragma explicittypes

#ifndef SourceDir
#define SourceDir "..\\..\\dist"
#endif

[Setup]
AppId={{D6A8B80A-2D51-4E24-9E5B-0C2D9E8F4A11}
AppName=A-L-L-A-H AGY Host
AppVersion=0.0.0
AppPublisher=A-L-L-A-H
AppPublisherURL=https://github.com/A-L-L-A-H/mw-agyhost
AppSupportURL=https://github.com/A-L-L-A-H/mw-agyhost/issues
DefaultDirName={localappdata}\Programs\A-L-L-A-H\AGY Host
DefaultGroupName=A-L-L-A-H AGY Host
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible arm64compatible
ArchitecturesInstallIn64BitMode=x64compatible arm64compatible
DisableProgramGroupPage=yes
CloseApplications=force
CloseApplicationsFilter=agy-host.exe,agy-hostd.exe,agy-hostctl.exe,agy-host-elevated.exe
RestartApplications=no
UninstallDisplayIcon={app}\agy-host.exe
OutputDir=..\dist

; SignTool configured via environment; if empty, unsigned installers are produced
; Set SIGNTOOL_PATH to a command that accepts SHA-256 + RFC3161 timestamp
; e.g., SIGNTOOL_PATH="signtool.exe sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 /f cert.pfx /p %PASSWORD%"
SignTool=$E(SIGNTOOL_PATH)

[Tasks]
Name: startup; Description: "Start AGY Host with Windows"; GroupDescription: "Startup"; Flags: checkedonce
Name: broker; Description: "Install the optional elevated broker (requires explicit use)"; GroupDescription: "Optional components"; Flags: unchecked

[Components]
Name: host; Description: "AGY Host tray and local web UI"; Types: full compact; Flags: fixed
Name: daemon; Description: "AGY Host per-user daemon"; Types: full compact; Flags: fixed
Name: cli; Description: "AGY Host diagnostics CLI"; Types: full compact
Name: broker; Description: "Optional narrow elevated broker"; Types: full; Flags: dontinheritcheck

[Files]
Source: "{#SourceDir}\agy-host.exe"; DestDir: "{app}"; Components: host; Flags: ignoreversion signonce
Source: "{#SourceDir}\agy-hostd.exe"; DestDir: "{app}"; Components: daemon; Flags: ignoreversion signonce
Source: "{#SourceDir}\agy-hostctl.exe"; DestDir: "{app}"; Components: cli; Flags: ignoreversion signonce
Source: "{#SourceDir}\agy-host-elevated.exe"; DestDir: "{app}"; Components: broker; Tasks: broker; Flags: ignoreversion signonce

[Icons]
Name: "{autoprograms}\A-L-L-A-H AGY Host"; Filename: "{app}\agy-host.exe"; WorkingDir: "{app}"

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "A-L-L-A-H AGY Host"; ValueData: "\"{app}\agy-host.exe\""; Tasks: startup; Flags: uninsdeletevalue

[Run]
Filename: "{app}\agy-host.exe"; Description: "Launch A-L-L-A-H AGY Host"; Flags: nowait postinstall skipifsilent

[Code]
function IsPurgeRequested(): Boolean;
var
  I: Integer;
begin
  Result := False;
  for I := 1 to ParamCount do
    if (LowerCase(ParamStr(I)) = '/purge') or (LowerCase(ParamStr(I)) = '/purge=1') then
      Result := True;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DataDir: String;
begin
  if (CurUninstallStep = usPostUninstall) and IsPurgeRequested then
  begin
    DataDir := ExpandConstant('{localappdata}\agy-host');
    if DirExists(DataDir) then
      DelTree(DataDir, True, True, True);
  end;
end;
