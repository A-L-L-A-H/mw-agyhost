#pragma explicittypes

; Build with Inno Setup 6 (64-bit). Stage these files in SourceDir:
;   agy-host.exe, agy-hostd.exe, agy-hostctl.exe, checksums.txt
;   ISCC.exe /DAppVersion=1.2.1 /DSourceDir="C:\release\windows_amd64" deploy\inno\agyhost.iss
#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\dist"
#endif

[Setup]
AppId={{D6A8B80A-2D51-4E24-9E5B-0C2D9E8F4A11}
AppName=A-L-L-A-H AGY Host
AppVersion={#AppVersion}
AppPublisher=A-L-L-A-H
AppPublisherURL=https://github.com/A-L-L-A-H/mw-agyhost
AppSupportURL=https://github.com/A-L-L-A-H/mw-agyhost/issues
DefaultDirName={localappdata}\Programs\A-L-L-A-H\AGY Host
DefaultGroupName=A-L-L-A-H AGY Host
PrivilegesRequired=lowest
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
DisableProgramGroupPage=yes
CloseApplications=yes
CloseApplicationsFilter=agy-host.exe,agy-hostd.exe,agy-hostctl.exe
RestartApplications=no
UninstallDisplayIcon={app}\agy-host.exe
OutputDir=..\..\dist
OutputBaseFilename=mw-agyhost-setup-{#AppVersion}-windows-amd64
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
InfoAfterFile={#SourceDir}\checksums.txt

; Signing is opt-in: pass /Srelease="<sign command>" to ISCC to enable it.
; Without it the installer is built unsigned (CI default), which keeps the
; compile gate green on runners without a code-signing certificate.
#ifdef SignTool
  SignTool={#SignTool}
  SignedUninstaller=yes
#endif

[Files]
Source: "{#SourceDir}\agy-host.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\agy-hostd.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\agy-hostctl.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\checksums.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\A-L-L-A-H AGY Host"; Filename: "{app}\agy-host.exe"; WorkingDir: "{app}"
Name: "{userdesktop}\A-L-L-A-H AGY Host"; Filename: "{app}\agy-host.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional shortcuts:"; Flags: unchecked

[Run]
Filename: "{app}\agy-host.exe"; Description: "Launch A-L-L-A-H AGY Host tray"; WorkingDir: "{app}"; Flags: nowait postinstall skipifsilent
