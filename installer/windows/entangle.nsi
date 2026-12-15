; entangle NSIS installer (EXE).
; Build: makensis -DVERSION=1.2.3 -DEXE_FILE=entangle.exe -DLICENSE_FILE=LICENSE -DOUT_FILE=out.exe entangle.nsi
; Asks "all users" (Program Files, system PATH, needs admin) or "current user"
; (%LOCALAPPDATA%\Programs, user PATH, no admin) and puts entangle.exe in PATH.
;
; Optional settings (all may be left empty): a custom page lets the user set the
; ENTANGLE_RENDEZVOUS, ENTANGLE_RELAY and ENTANGLE_WORDLIST environment variables
; (machine or user scope, like PATH). Silent installs can pass them on the command
; line: /S /RENDEZVOUS="wss://host/v1" /RELAY="host:4001" /WORDLIST=fr
; Quote values containing "/" (URLs, paths): NSIS' option parser stops at the first
; slash of an unquoted value.
; Only non-empty values are written, and the uninstaller always removes all three.

Unicode true
!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"

!define APPNAME "entangle"
; Environment registry keys, one per scope (same places path.ps1 edits for PATH).
!define ENV_KEY_MACHINE "SYSTEM\CurrentControlSet\Control\Session Manager\Environment"
!define ENV_KEY_USER "Environment"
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
Page custom EnvPageCreate EnvPageLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; Values of the optional ENTANGLE_* settings. Filled from the command line first
; so that silent installs (which skip every page) still get them.
Var EnvRendezvous
Var EnvRelay
Var EnvWordlist
Var EnvRendezvousField
Var EnvRelayField
Var EnvWordlistField

Function .onInit
  !insertmacro MULTIUSER_INIT
  ${GetParameters} $R0
  ClearErrors
  ${GetOptions} $R0 "/RENDEZVOUS=" $EnvRendezvous
  ClearErrors
  ${GetOptions} $R0 "/RELAY=" $EnvRelay
  ClearErrors
  ${GetOptions} $R0 "/WORDLIST=" $EnvWordlist
  ClearErrors
FunctionEnd

Function EnvPageCreate
  !insertmacro MUI_HEADER_TEXT "Server settings (optional)" "Leave a field empty to use the public defaults."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ${NSD_CreateLabel} 0 0 100% 24u "Only needed to use your own magic-wormhole servers or a fixed wordlist. They are stored as the ENTANGLE_RENDEZVOUS, ENTANGLE_RELAY and ENTANGLE_WORDLIST environment variables and removed when entangle is uninstalled."
  Pop $0

  ${NSD_CreateLabel} 0 34u 100% 10u "Rendezvous server URL (e.g. wss://wormhole.example.org/v1)"
  Pop $0
  ${NSD_CreateText} 0 45u 100% 12u "$EnvRendezvous"
  Pop $EnvRendezvousField

  ${NSD_CreateLabel} 0 64u 100% 10u "Transit relay host:port (e.g. wormhole.example.org:4001)"
  Pop $0
  ${NSD_CreateText} 0 75u 100% 12u "$EnvRelay"
  Pop $EnvRelayField

  ${NSD_CreateLabel} 0 94u 100% 10u "Wordlist: en, fr, de, es, it, pt, or the path of a custom file"
  Pop $0
  ${NSD_CreateText} 0 105u 100% 12u "$EnvWordlist"
  Pop $EnvWordlistField

  nsDialogs::Show
FunctionEnd

Function EnvPageLeave
  ${NSD_GetText} $EnvRendezvousField $EnvRendezvous
  ${NSD_GetText} $EnvRelayField $EnvRelay
  ${NSD_GetText} $EnvWordlistField $EnvWordlist
FunctionEnd

; Writes variable $1 = value $2 into the environment key of the current install
; mode. An empty value means "use the default": the variable is deleted (interactive
; installs only, see the Install section). Plain REG_SZ: values must not be expanded.
Function WriteEnvVar
  ${If} $2 == ""
    IfSilent done
    ${If} $MultiUser.InstallMode == "AllUsers"
      DeleteRegValue HKLM "${ENV_KEY_MACHINE}" "$1"
    ${Else}
      DeleteRegValue HKCU "${ENV_KEY_USER}" "$1"
    ${EndIf}
    Return
  ${EndIf}
  ${If} $MultiUser.InstallMode == "AllUsers"
    WriteRegStr HKLM "${ENV_KEY_MACHINE}" "$1" "$2"
  ${Else}
    WriteRegStr HKCU "${ENV_KEY_USER}" "$1" "$2"
  ${EndIf}
  done:
FunctionEnd

Function un.onInit
  !insertmacro MULTIUSER_UNINIT
FunctionEnd

; Uninstaller only: deletes the three ENTANGLE_* values from the environment key
; of the current install mode (the installer handles them in WriteEnvVar).
Function un.RemoveEnvVars
    ${If} $MultiUser.InstallMode == "AllUsers"
      DeleteRegValue HKLM "${ENV_KEY_MACHINE}" "ENTANGLE_RENDEZVOUS"
      DeleteRegValue HKLM "${ENV_KEY_MACHINE}" "ENTANGLE_RELAY"
      DeleteRegValue HKLM "${ENV_KEY_MACHINE}" "ENTANGLE_WORDLIST"
    ${Else}
      DeleteRegValue HKCU "${ENV_KEY_USER}" "ENTANGLE_RENDEZVOUS"
      DeleteRegValue HKCU "${ENV_KEY_USER}" "ENTANGLE_RELAY"
      DeleteRegValue HKCU "${ENV_KEY_USER}" "ENTANGLE_WORDLIST"
    ${EndIf}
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

  ; Optional ENTANGLE_* variables. Interactive: an empty field clears a value left
  ; by a previous install. Silent: an empty value leaves existing variables alone,
  ; so a scripted upgrade without the options does not wipe the configuration.
  StrCpy $1 "ENTANGLE_RENDEZVOUS"
  StrCpy $2 $EnvRendezvous
  Call WriteEnvVar
  StrCpy $1 "ENTANGLE_RELAY"
  StrCpy $2 $EnvRelay
  Call WriteEnvVar
  StrCpy $1 "ENTANGLE_WORDLIST"
  StrCpy $2 $EnvWordlist
  Call WriteEnvVar
  ; Tell running programs (Explorer, new terminals) to reload the environment.
  System::Call 'user32::SendMessageTimeout(i 0xffff, i 0x1A, i 0, t "Environment", i 2, i 5000, *i .r0)'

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

  Call un.RemoveEnvVars
  System::Call 'user32::SendMessageTimeout(i 0xffff, i 0x1A, i 0, t "Environment", i 2, i 5000, *i .r0)'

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
