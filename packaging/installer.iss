; Per-user installer: no administrator rights. Build with scripts/package.ps1.
#ifndef Version
  #error Define Version, SourceDir, OutputDir and IconFile (see scripts/package.ps1)
#endif

[Setup]
AppId={{6F0B8B0A-3C1E-4C57-9B8F-2D7C1B9A4E31}
AppName=Live Delay Controller
AppVersion={#Version}
AppPublisher=Live Delay Controller
DefaultDirName={autopf}\Live Delay Controller
DefaultGroupName=Live Delay Controller
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
; refuses to install or uninstall while the application is open, so a live
; broadcast is never cut by an update
AppMutex=LiveDelayControllerRunning
CloseApplications=no
UninstallDisplayIcon={app}\LiveDelayController.exe
OutputDir={#OutputDir}
OutputBaseFilename=LiveDelayController-{#Version}-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
SetupIconFile={#IconFile}

[Languages]
Name: "ptbr"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
ptbr.Startup=Iniciar com o Windows (minimizado na bandeja)
en.Startup=Start with Windows (minimized to the tray)
ptbr.Guide=Guia de uso do Live Delay Controller
en.Guide=Live Delay Controller user guide (Portuguese)
ptbr.RemoveData=Apagar também as configurações, os logs e as chaves de transmissão salvas?
en.RemoveData=Also delete the settings, logs and stored stream keys?
ptbr.RemoveFailed=Não foi possível apagar todos os dados. O que restou está em %APPDATA%\LiveDelayController e no Gerenciador de Credenciais do Windows (entradas LiveDelayController). Apague esses itens manualmente antes de instalar novamente.
en.RemoveFailed=Not all data could be deleted. What remains is in %APPDATA%\LiveDelayController and in Windows Credential Manager (LiveDelayController entries). Delete those by hand before installing again.

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; Flags: unchecked
Name: "startup"; Description: "{cm:Startup}"; Flags: unchecked

[Files]
Source: "{#SourceDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs

[Icons]
Name: "{group}\Live Delay Controller"; Filename: "{app}\LiveDelayController.exe"
Name: "{group}\{cm:Guide}"; Filename: "{app}\Guia-de-uso.html"
Name: "{autodesktop}\Live Delay Controller"; Filename: "{app}\LiveDelayController.exe"; Tasks: desktopicon

[Registry]
; the same entry the Settings page manages
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "LiveDelayController"; ValueData: """{app}\LiveDelayController.exe"" -minimized"; Tasks: startup

[Run]
Filename: "{app}\LiveDelayController.exe"; Description: "{cm:LaunchProgram,Live Delay Controller}"; Flags: nowait postinstall skipifsilent

[Code]
{ An update started by the application: wait for it to finish closing, so the
  check for the running application does not stop the installation. }
function InitializeSetup: Boolean;
var
  I: Integer;
begin
  if ExpandConstant('{param:AFTEREXIT|no}') = 'yes' then
    for I := 1 to 150 do begin
      if not CheckForMutexes('LiveDelayControllerRunning') then
        break;
      Sleep(200);
    end;
  Result := True;
end;

procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Code: Integer;
begin
  if Step <> usUninstall then
    exit;
  RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'LiveDelayController');
  { keeping the data is the default, and the only choice when silent }
  if not UninstallSilent and
     (MsgBox(CustomMessage('RemoveData'), mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES) then
    { a removal that failed, in part or whole, must not pass for a complete one }
    if not Exec(ExpandConstant('{app}\LiveDelayController.exe'), '-remove-data -no-tray', '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 0) then
      MsgBox(CustomMessage('RemoveFailed'), mbError, MB_OK);
end;
