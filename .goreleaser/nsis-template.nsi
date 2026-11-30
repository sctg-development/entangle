; entangle NSIS installer template
; Supports per-user and per-machine installation with PATH management

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "UAC.nsh"

Name "entangle"
OutFile "$OUTDIR\entangle-${PRODUCT_VERSION}-windows-${PRODUCT_ARCH}.exe"
InstallDir "$PROGRAMFILES64\entangle"
InstallDirRegKey HKLM "Software\entangle" "InstallDir"
RequestExecutionLevel highest

!define MUI_ABORTWARNING
!define MUI_ICON "${NSISDIR}\Contrib\Graphics\Icons\modern-install.ico"
!define MUI_UNICON "${NSISDIR}\Contrib\Graphics\Icons\modern-uninstall.ico"

!define MUI_WELCOMEPAGE_TITLE "Welcome to the entangle Setup Wizard"
!define MUI_WELCOMEPAGE_TEXT "This wizard will guide you through the installation of entangle.\n\nClick Next to continue."

!define MUI_LICENSEPAGE_TEXT "Please review the license agreement before installing entangle."
!define MUI_LICENSEPAGE_CHECKBOX "I accept the terms of the license agreement"

!define MUI_DIRECTORYPAGE_TEXT_TOP "Choose the installation folder for entangle."
!define MUI_DIRECTORYPAGE_TEXT_DESTINATION "Destination Folder"
!define MUI_DIRECTORYPAGE_VARIABLE "INSTDIR"

!define MUI_COMPONENTSPAGE_TEXT_TOP "Choose which features to install."
!define MUI_COMPONENTSPAGE_TEXT_DESCRIPTION_INFO "Hover over a component to see its description."

!define MUI_FINISHPAGE_TITLE "Installation Complete"
!define MUI_FINISHPAGE_TEXT "entangle has been successfully installed.\n\nClick Finish to exit the wizard."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${LICENSE_FILE}"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_WELCOME
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "English"

Var InstallScope
Var IsAdmin

Section "Main" SecMain
  SetOutPath "$INSTDIR"
  File "${BINARY_entangle.exe}"

  ${If} $InstallScope == "perMachine"
    ; Add to system PATH
    ReadRegStr $0 HKLM "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" "PATH"
    StrCmp $0 "" 0 +2
    StrCpy $0 "%SystemRoot%\system32;%SystemRoot%;%SystemRoot%\System32\Wbem"
    StrStr $1 $0 "$INSTDIR"
    ${If} $1 == ""
      StrCpy $0 "$0;$INSTDIR"
      WriteRegStr HKLM "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" "PATH" $0
      SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment"
    ${EndIf}
  ${Else}
    ; Add to user PATH
    ReadRegStr $0 HKCU "Environment" "PATH"
    StrCmp $0 "" 0 +2
    StrCpy $0 ""
    StrStr $1 $0 "$INSTDIR"
    ${If} $1 == ""
      StrCpy $0 "$0;$INSTDIR"
      WriteRegStr HKCU "Environment" "PATH" $0
      SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment"
    ${EndIf}
  ${EndIf}

  WriteRegStr HKLM "Software\entangle" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\entangle" "InstallScope" "$InstallScope"
  WriteUninstaller "$INSTDIR\uninstall.exe"
SectionEnd

Section "Start Menu Shortcut" SecStartMenu
  CreateDirectory "$SMPROGRAMS\entangle"
  CreateShortCut "$SMPROGRAMS\entangle\entangle.lnk" "$INSTDIR\entangle.exe"
  CreateShortCut "$SMPROGRAMS\entangle\Uninstall.lnk" "$INSTDIR\uninstall.exe"
SectionEnd

Function .onInit
  ; Check if running as admin
  UserInfo::GetAccountType
  Pop $0
  StrCmp $0 "Admin" 0 +2
  StrCpy $IsAdmin 1
  StrCpy $IsAdmin 0

  ; Default to per-machine if admin, per-user if not
  ${If} $IsAdmin == 1
    StrCpy $InstallScope "perMachine"
    StrCpy $INSTDIR "$PROGRAMFILES64\entangle"
  ${Else}
    StrCpy $InstallScope "perUser"
    StrCpy $INSTDIR "$LOCALAPPDATA\entangle"
  ${EndIf}
FunctionEnd

Function .onVerifyInstDir
  ; Update install scope based on directory choice
  StrCmp $INSTDIR "$PROGRAMFILES64\entangle" 0 +2
  StrCpy $InstallScope "perMachine"
  StrCmp $INSTDIR "$LOCALAPPDATA\entangle" 0 +2
  StrCpy $InstallScope "perUser"
FunctionEnd

Function un.onInit
  ; Read install scope for uninstall
  ReadRegStr $InstallScope HKLM "Software\entangle" "InstallScope"
  StrCmp $InstallScope "" perUser
FunctionEnd

Section Uninstall
  ${If} $InstallScope == "perMachine"
    ; Remove from system PATH
    ReadRegStr $0 HKLM "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" "PATH"
    StrStr $1 $0 "$INSTDIR"
    ${If} $1 != ""
      StrCpy $2 $0 1 $1
      StrCpy $3 $0 "" $1
      StrLen $4 "$INSTDIR"
      IntOp $4 $4 + 1
      StrCpy $3 $3 $4
      StrCpy $0 "$2$3"
      WriteRegStr HKLM "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" "PATH" $0
      SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment"
    ${EndIf}
  ${Else}
    ; Remove from user PATH
    ReadRegStr $0 HKCU "Environment" "PATH"
    StrStr $1 $0 "$INSTDIR"
    ${If} $1 != ""
      StrCpy $2 $0 1 $1
      StrCpy $3 $0 "" $1
      StrLen $4 "$INSTDIR"
      IntOp $4 $4 + 1
      StrCpy $3 $3 $4
      StrCpy $0 "$2$3"
      WriteRegStr HKCU "Environment" "PATH" $0
      SendMessage ${HWND_BROADCAST} ${WM_SETTINGCHANGE} 0 "STR:Environment"
    ${EndIf}
  ${EndIf}

  Delete "$INSTDIR\entangle.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\entangle\entangle.lnk"
  Delete "$SMPROGRAMS\entangle\Uninstall.lnk"
  RMDir "$SMPROGRAMS\entangle"

  DeleteRegKey HKLM "Software\entangle"
SectionEnd