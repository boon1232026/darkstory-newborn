#define MyAppName "DarkStory Sessions"
#define MyAppExe "DarkStorySessions.exe"

[Setup]
AppName={#MyAppName}
AppVersion=1.0.0
AppPublisher=boon1232026
DefaultDirName={autopf}\DarkStorySessions
DefaultGroupName=DarkStory Sessions
OutputBaseFilename=DarkStorySessions-Setup
OutputDir=Output
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\{#MyAppExe}
PrivilegesRequired=lowest

[Files]
Source: "..\DarkStorySessions.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\vm\*"; DestDir: "{app}\vm"; Flags: recursesubdirs skipifsourcedoesntexist

[Icons]
Name: "{group}\DarkStory Sessions"; Filename: "{app}\{#MyAppExe}"
Name: "{group}\Uninstall DarkStory Sessions"; Filename: "{uninstallexe}"
Name: "{autodesktop}\DarkStory Sessions"; Filename: "{app}\{#MyAppExe}"

[Run]
Filename: "{app}\{#MyAppExe}"; Description: "เปิด DarkStory Sessions"; Flags: postinstall nowait shellexec
