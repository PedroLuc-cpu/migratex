Unicode True
RequestExecutionLevel user
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"
!define NOME "MigrateX Desktop"
!define REGISTRO "Software\Microsoft\Windows\CurrentVersion\Uninstall\MigrateXDesktop"
!define RECURSOS "..\..\cmd\migratex-desktop\build"
Name "${NOME}"
OutFile "..\..\bin\MigrateX-Setup-x64.exe"
InstallDir "$LOCALAPPDATA\Programs\MigrateX"
Icon "${RECURSOS}\windows\icon.ico"
UninstallIcon "${RECURSOS}\windows\icon.ico"
SetCompressor /SOLID lzma
VIProductVersion "0.1.0.0"
VIAddVersionKey "FileDescription" "Instalador do MigrateX Desktop"
VIAddVersionKey "ProductName" "MigrateX Desktop"
VIAddVersionKey "FileVersion" "0.1.0"
VIAddVersionKey "LegalCopyright" "MigrateX"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\MigrateX.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "PortugueseBR"
Section "Aplicativo"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "${RECURSOS}\bin\MigrateX.exe"
  WriteUninstaller "$INSTDIR\Desinstalar.exe"
  ${GetParameters} $0
  ${GetOptions} $0 "/Extrair" $1
  ${If} ${Errors}
    CreateShortcut "$SMPROGRAMS\MigrateX Desktop.lnk" "$INSTDIR\MigrateX.exe"
    CreateShortcut "$DESKTOP\MigrateX Desktop.lnk" "$INSTDIR\MigrateX.exe"
    WriteRegStr HKCU "${REGISTRO}" "DisplayName" "${NOME}"
    WriteRegStr HKCU "${REGISTRO}" "DisplayVersion" "0.1.0"
    WriteRegStr HKCU "${REGISTRO}" "DisplayIcon" "$INSTDIR\MigrateX.exe"
    WriteRegStr HKCU "${REGISTRO}" "UninstallString" '"$INSTDIR\Desinstalar.exe"'
  ${EndIf}
SectionEnd
Section "Uninstall"
  SetShellVarContext current
  Delete "$INSTDIR\MigrateX.exe"
  Delete "$INSTDIR\Desinstalar.exe"
  Delete "$SMPROGRAMS\MigrateX Desktop.lnk"
  Delete "$DESKTOP\MigrateX Desktop.lnk"
  DeleteRegKey HKCU "${REGISTRO}"
  RMDir "$INSTDIR"
SectionEnd
