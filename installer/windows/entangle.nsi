; entangle NSIS installer (EXE).
; Build: makensis -DVERSION=1.2.3 -DEXE_FILE=entangle.exe -DLICENSE_FILE=LICENSE -DOUT_FILE=out.exe entangle.nsi
; Asks "all users" (Program Files, system PATH, needs admin) or "current user"
; (%LOCALAPPDATA%\Programs, user PATH, no admin) and puts entangle.exe in PATH.

Unicode true
!include "MUI2.nsh"

!define APPNAME "entangle"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}"

!define MULTIUSER_EXECUTIONLEVEL Highest
!define MULTIUSER_MUI
!define MULTIUSER_INSTALLMODE_COMMANDLINE
!define MULTIUSER_USE_PROGRAMFILES64
!define MULTIUSER_INSTALLMODE_INSTDIR "${APPNAME}"
!define MULTIUSER_INSTALLMODE_INSTDIR_REGISTRY_KEY "${UNINST_KEY}"
!define MULTIUSER_INSTALLMODE_INSTDIR_REGISTRY_VALUENAME "InstallLocation"
!define MULTIUSER_INSTALLMODE_DEFAULT_REGISTRY_KEY "${UNINST_KEY}"
!define MULTIUSER_INSTALLMODE_DEFAULT_REGISTRY_VALUENAME "InstallLocation"
!include "MultiUser.nsh"

Name "${APPNAME} ${VERSION}"
OutFile "${OUT_FILE}"
BrandingText "${APPNAME} ${VERSION}"
SetCompressor /SOLID lzma

!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_LICENSE "${LICENSE_FILE}"
!insertmacro MULTIUSER_PAGE_INSTALLMODE
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  !insertmacro MULTIUSER_INIT
FunctionEnd

Function un.onInit
  !insertmacro MULTIUSER_UNINIT
FunctionEnd

Function PathScope
  ${If} $MultiUser.InstallMode == "AllUsers"
    StrCpy $0 "machine"
  ${Else}
    StrCpy $0 "user"
  ${EndIf}
FunctionEnd

Function un.PathScope
  ${If} $MultiUser.InstallMode == "AllUsers"
    StrCpy $0 "machine"
  ${Else}
    StrCpy $0 "user"
  ${EndIf}
FunctionEnd

Section "Install"
  SetOutPath "$INSTDIR"
  File "/oname=entangle.exe" "${EXE_FILE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  ; PATH update (helper script is extracted, run, then discarded)
  InitPluginsDir
  File "/oname=$PLUGINSDIR\path.ps1" "path.ps1"
  Call PathScope
  nsExec::ExecToLog 'powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\path.ps1" -Action add -Scope $0 -Dir "$INSTDIR"'
  Pop $1
  ${If} $1 != 0
    MessageBox MB_OK|MB_ICONEXCLAMATION "Could not add entangle to PATH (code $1). You can add $INSTDIR manually."
  ${EndIf}

  ; Start-menu entry that opens the Claude multi-account picker (pin it to the
  ; taskbar). Per-account shortcuts are made later by: entangle --launch-claude --dock
  ${If} $MultiUser.InstallMode == "AllUsers"
    SetShellVarContext all
  ${Else}
    SetShellVarContext current
  ${EndIf}
  CreateDirectory "$SMPROGRAMS\Entangle Claude"
  CreateShortCut "$SMPROGRAMS\Entangle Claude\Entangle Claude (choose).lnk" "$INSTDIR\entangle.exe" "--launch-claude --menu --alert" "$INSTDIR\entangle.exe" 0

  ; Add/Remove Programs entry (HKLM or HKCU depending on install mode)
  WriteRegStr SHCTX "${UNINST_KEY}" "DisplayName" "${APPNAME}"
  WriteRegStr SHCTX "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr SHCTX "${UNINST_KEY}" "Publisher" "sctg-development"
  WriteRegStr SHCTX "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr SHCTX "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe" /$MultiUser.InstallMode'
  WriteRegDWORD SHCTX "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD SHCTX "${UNINST_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  InitPluginsDir
  File "/oname=$PLUGINSDIR\path.ps1" "path.ps1"
  Call un.PathScope
  nsExec::ExecToLog 'powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PLUGINSDIR\path.ps1" -Action remove -Scope $0 -Dir "$INSTDIR"'
  Pop $1

  ${If} $MultiUser.InstallMode == "AllUsers"
    SetShellVarContext all
  ${Else}
    SetShellVarContext current
  ${EndIf}
  RMDir /r "$SMPROGRAMS\Entangle Claude"

  Delete "$INSTDIR\entangle.exe"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey SHCTX "${UNINST_KEY}"
SectionEnd
