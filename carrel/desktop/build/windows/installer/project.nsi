; Carrel setup (D-7, frame desktop-3): one question — whose copy this is —
; and three answers. «Just for me» needs no administrator, «For everyone on
; this computer» asks for one once (the setup starts itself again, elevated),
; «Portable — do not install» unpacks into a folder and writes nothing outside
; it.
;
; Built by scripts/package-windows.sh, which passes VERSION, COMMIT, PAYLOAD,
; SIZE_MB and OUTFILE. The answer can also be given on the command line, for a
; silent install (/S last): /MODE=me, /MODE=all, or /MODE=portable with
; /FOLDER=<path>; a path that holds a space takes its quotes around the path
; alone (/FOLDER="C:\My Folder").

Unicode true
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"
!include "nsDialogs.nsh"

!ifndef VERSION
  !error "VERSION is not defined"
!endif
!ifndef PAYLOAD
  !error "PAYLOAD is not defined"
!endif
!ifndef OUTFILE
  !error "OUTFILE is not defined"
!endif
!ifndef SIZE_MB
  !define SIZE_MB "?"
!endif
!ifndef COMMIT
  !define COMMIT "unknown"
!endif

!define APPNAME "Carrel"
!define APPEXE "carrel.exe"
!define SERVEREXE "carrel-server.exe"
!define PORTABLEMARKER "portable.txt"
!define UNINSTEXE "Uninstall Carrel.exe"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Carrel"
; The WebView2 runtime under EdgeUpdate: Microsoft's documented way to tell
; whether it is installed.
!define WV2GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define WV2URL "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

Name "${APPNAME}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Carrel"
RequestExecutionLevel user
ShowInstDetails show
ShowUninstDetails show

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "FileDescription" "${APPNAME} setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "Comments" "Built from ${COMMIT}"

Var Mode          ; me | all | portable
Var Elevated      ; 1 when this is the elevated run for «For everyone»
Var ChoiceMe      ; the three radio buttons
Var ChoiceAll
Var ChoicePortable
Var FolderText
Var ChooseButton

!define MUI_ABORTWARNING
!define MUI_TEXT_NEXT "Continue"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APPEXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Start ${APPNAME}"
; What the finish page starts when its box is ticked (FinishRun).
!define MUI_FINISHPAGE_RUN_FUNCTION FinishRun

Page custom ModePage ModePageLeave
!insertmacro MUI_PAGE_INSTFILES
; The finish page calls this before it shows itself (FinishShow).
!define MUI_PAGE_CUSTOMFUNCTION_SHOW FinishShow
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${GetParameters} $0
  ${GetOptions} $0 "/MODE=" $1
  ${GetOptions} $0 "/FOLDER=" $2
  ; The answer is the first word of the value. A shell that puts the quotes
  ; around a later argument that holds a space (PowerShell passes
  ; "/FOLDER=C:\My Folder" like that) leaves the rest of the line in it, and
  ; that must not turn a named answer into «Just for me» (29.12.2026).
  StrCpy $3 $1 9
  ${If} $3 == "portable "
    StrCpy $1 "portable"
  ${Else}
    StrCpy $3 $1 4
    ${If} $3 == "all "
      StrCpy $1 "all"
    ${Else}
      StrCpy $3 $1 3
      ${If} $3 == "me "
        StrCpy $1 "me"
      ${EndIf}
    ${EndIf}
  ${EndIf}
  ${If} $1 == "all"
    StrCpy $Mode "all"
    ; «For everyone» writes where only an administrator may. A run that is
    ; not elevated starts again with the choice in hand, and asks for the
    ; rights once.
    System::Call 'shell32::IsUserAnAdmin() i .r3'
    ${If} $3 == 0
      ExecShell "runas" "$EXEPATH" "$0"
      Quit
    ${EndIf}
    StrCpy $Elevated "1"
  ${ElseIf} $1 == "portable"
    StrCpy $Mode "portable"
    StrCpy $Elevated "0"
    ${If} $2 == ""
      MessageBox MB_OK|MB_ICONSTOP "A portable copy needs a folder: /FOLDER=<path>." /SD IDOK
      Quit
    ${EndIf}
    StrCpy $INSTDIR "$2"
  ${Else}
    StrCpy $Mode "me"
    StrCpy $Elevated "0"
  ${EndIf}
FunctionEnd

; The frame's first screen: the three answers, the folder of the portable one,
; the warning about the stick and what the setup holds.
Function ModePage
  ${If} $Elevated == "1"
    Abort
  ${EndIf}
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    ; The first screen could not be drawn, so nothing is chosen. A setup that
    ; goes on with an answer the person never gave is worse than no setup: it
    ; says so and stops (28.12.2026: the page did not open and the setup
    ; installed itself).
    MessageBox MB_OK|MB_ICONSTOP "The setup could not show its first screen, so it installed nothing. Run it again, or name the answer yourself: /MODE=me, /MODE=all, or /MODE=portable /FOLDER=<path> (add /S for a silent install)."
    Quit
  ${EndIf}

  ; The three answers of the frame (desktop-3), each with what it means, in
  ; the height its note needs: a note cut off is a note nobody reads.
  ${NSD_CreateFirstRadioButton} 0 0 96% 10 "Just for me"
  Pop $ChoiceMe
  ${NSD_CreateLabel} 14 10 96% 14 "Installs into your own profile. No administrator needed."
  Pop $0

  ${NSD_CreateAdditionalRadioButton} 0 25 96% 10 "For everyone on this computer"
  Pop $ChoiceAll
  ${NSD_CreateLabel} 14 35 96% 27 "Installs into Program Files. Asks for administrator once; each account still keeps its own data and password."
  Pop $0

  ${NSD_CreateAdditionalRadioButton} 0 63 96% 10 "Portable — do not install"
  Pop $ChoicePortable
  ${NSD_CreateLabel} 14 73 96% 27 "Unpacks into a folder you choose and keeps everything inside it: the app, the server binary and your encrypted state."
  Pop $0

  ${NSD_CreateText} 14 102 68% 13 ""
  Pop $FolderText
  ${NSD_CreateButton} 84% 102 16% 13 "Choose…"
  Pop $ChooseButton
  ${NSD_OnClick} $ChooseButton ChooseFolder
  ${NSD_CreateLabel} 14 116 96% 14 "Nothing is written outside this folder; move it, and Carrel moves with it."
  Pop $0

  ${NSD_CreateLabel} 0 133 100% 27 "Lose the stick, and the finder can guess your password as long as they like. The encryption holds only as well as the password: choose a long one."
  Pop $0
  ${NSD_CreateLabel} 0 162 100% 14 "${SIZE_MB} MB · app, server, WebView2 check"
  Pop $0

  ${NSD_SetState} $ChoiceMe ${BST_CHECKED}
  ${NSD_SetState} $ChoiceAll ${BST_UNCHECKED}
  ${NSD_SetState} $ChoicePortable ${BST_UNCHECKED}
  ; The button that goes on says what it does (desktop-3: «Continue»).
  System::Call 'user32::GetDlgItem(i $HWNDPARENT, i 1) i .r0'
  System::Call 'user32::SetWindowTextW(i r0, w "Continue")'
  ${NSD_CreateTimer} OnTick 200
  Call OnTick
  ; The page shows itself and waits here until Continue or Cancel is pressed
  ; (NSIS 3.13: a custom page that does not call Show is skipped, and the
  ; setup went on with «Just for me» — 28.12.2026).
  nsDialogs::Show
FunctionEnd

; WhichChoice puts the chosen answer into $0: 0 just for me, 1 for everyone,
; 2 portable.
Function WhichChoice
  ${NSD_GetState} $ChoiceMe $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $0 0
    Return
  ${EndIf}
  ${NSD_GetState} $ChoiceAll $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $0 1
    Return
  ${EndIf}
  StrCpy $0 2
FunctionEnd
; The folder belongs to the portable answer: it is live only when that answer
; is chosen.
Function OnTick
  Call WhichChoice
  ${If} $0 == 2
    StrCpy $1 1
  ${Else}
    StrCpy $1 0
  ${EndIf}
  System::Call 'user32::EnableWindow(i $FolderText, i $1)'
  System::Call 'user32::EnableWindow(i $ChooseButton, i $1)'
FunctionEnd

Function ChooseFolder
  ${NSD_GetText} $FolderText $0
  nsDialogs::SelectFolderDialog "Choose a folder for the portable copy" "$0"
  Pop $0
  ${If} $0 != error
    ${NSD_SetText} $FolderText "$0"
  ${EndIf}
FunctionEnd

Function ModePageLeave
  ${NSD_KillTimer} OnTick
  Call WhichChoice
  ${If} $0 == 0
    StrCpy $Mode "me"
    StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Carrel"
  ${ElseIf} $0 == 1
    ; The choice is made; the rest needs an administrator once. This run
    ; starts again with the choice in hand — as /MODE=all, the form .onInit
    ; reads: «/MODE all» is no option to GetOptions and was understood as
    ; «Just for me» (29.12.2026).
    ExecShell "runas" "$EXEPATH" "/MODE=all"
    Quit
  ${Else}
    StrCpy $Mode "portable"
    ${NSD_GetText} $FolderText $1
    ${If} $1 == ""
      MessageBox MB_OK|MB_ICONEXCLAMATION "Choose a folder for the portable copy."
      Abort
    ${EndIf}
    StrCpy $INSTDIR "$1"
  ${EndIf}
FunctionEnd

; «For everyone» runs this setup with administrator rights, and a program
; started from the finish page starts with the rights of the setup. Carrel is
; not offered there (owner's decision, 29.12.2026): every account starts it
; from its own Start menu. The box is hidden here, and FinishRun refuses the
; start whatever the box says.
Function FinishShow
  ${If} $Mode == "all"
    ; The run box of the finish page; Modern UI 2 keeps its handle here.
    ShowWindow $mui.FinishPage.Run 0
    EnableWindow $mui.FinishPage.Run 0
    SendMessage $mui.FinishPage.Run 0x00F1 0 0 ; BM_SETCHECK, unchecked
  ${EndIf}
FunctionEnd

; What the finish page starts when its box is ticked.
Function FinishRun
  ${If} $Mode != "all"
    Exec '"$INSTDIR\${APPEXE}"'
  ${EndIf}
FunctionEnd

; The app's window is WebView2: without the runtime it cannot open.
Function EnsureWebView2
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WV2GUID}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WV2GUID}" "pv"
  ${EndIf}
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WV2GUID}" "pv"
  ${EndIf}
  ${If} $0 != ""
    DetailPrint "WebView2 $0 is installed."
    Return
  ${EndIf}
  MessageBox MB_YESNO|MB_ICONEXCLAMATION "${APPNAME} needs Microsoft Edge WebView2, which is not installed on this computer. Download and install it now? It takes a few minutes and needs an internet connection." /SD IDNO IDYES +2
  Abort
  DetailPrint "Downloading the WebView2 installer…"
  nsExec::ExecToLog 'powershell -NoProfile -ExecutionPolicy Bypass -Command "Invoke-WebRequest -Uri ${WV2URL} -OutFile \"$TEMP\MicrosoftEdgeWebview2Setup.exe\""'
  Pop $0
  ${If} $0 != 0
    MessageBox MB_OK|MB_ICONSTOP "The WebView2 installer could not be downloaded. Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and run this setup again."
    Abort
  ${EndIf}
  DetailPrint "Installing WebView2…"
  ExecWait '"$TEMP\MicrosoftEdgeWebview2Setup.exe" /silent /install' $0
  ${If} $0 != 0
    MessageBox MB_OK|MB_ICONSTOP "WebView2 was not installed. Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and run this setup again."
    Abort
  ${EndIf}
FunctionEnd

; Files of a running app cannot be replaced, and killing it would leave its
; local server behind (D-5.1). The person quits it from the tray.
Function EnsureNotRunning
  ${Do}
    nsExec::Exec 'powershell -NoProfile -Command "if (Get-Process -Name carrel -ErrorAction SilentlyContinue) { exit 1 } else { exit 0 }"'
    Pop $0
    ${If} $0 == 0
      ${Break}
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${APPNAME} is running. Quit it from its tray menu (Quit), then continue." /SD IDCANCEL IDRETRY +2
    Abort
  ${Loop}
FunctionEnd

; The same for the uninstaller, which may only call functions of its own.
Function un.EnsureNotRunning
  ${Do}
    nsExec::Exec 'powershell -NoProfile -Command "if (Get-Process -Name carrel -ErrorAction SilentlyContinue) { exit 1 } else { exit 0 }"'
    Pop $0
    ${If} $0 == 0
      ${Break}
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${APPNAME} is running. Quit it from its tray menu (Quit), then continue." /SD IDCANCEL IDRETRY +2
    Abort
  ${Loop}
FunctionEnd

Section "Carrel"
  ${If} $Mode == "all"
    StrCpy $INSTDIR "$PROGRAMFILES64\Carrel"
    SetShellVarContext all
    SetRegView 64
  ${ElseIf} $Mode == "me"
    StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Carrel"
    SetShellVarContext current
  ${EndIf}

  Call EnsureNotRunning
  Call EnsureWebView2

  SetOutPath "$INSTDIR"
  File "${PAYLOAD}\${APPEXE}"
  File "${PAYLOAD}\${SERVEREXE}"

  ${If} $Mode == "portable"
    ; Nothing outside the folder: no shortcut, no registry, no uninstaller.
    File "${PAYLOAD}\${PORTABLEMARKER}"
  ${Else}
    CreateDirectory "$SMPROGRAMS\Carrel"
    CreateShortcut "$SMPROGRAMS\Carrel\Carrel.lnk" "$INSTDIR\${APPEXE}"
    WriteUninstaller "$INSTDIR\${UNINSTEXE}"
    ${If} $Mode == "all"
      WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "${APPNAME}"
      WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
      WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
      WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\${UNINSTEXE}"'
      WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
      WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
    ${Else}
      WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
      WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
      WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
      WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\${UNINSTEXE}"'
      WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
      WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
    ${EndIf}
  ${EndIf}
SectionEnd

Section Uninstall
  SetRegView 64
  ReadRegStr $0 HKLM "${UNINSTKEY}" "InstallLocation"
  ${If} $0 != ""
    ; A copy for everyone lives where only an administrator writes.
    System::Call 'shell32::IsUserAnAdmin() i .r1'
    ${If} $1 == 0
      ExecShell "runas" "$EXEPATH"
      Quit
    ${EndIf}
    SetShellVarContext all
  ${Else}
    SetShellVarContext current
  ${EndIf}

  Call un.EnsureNotRunning

  Delete "$INSTDIR\${APPEXE}"
  Delete "$INSTDIR\${SERVEREXE}"
  Delete "$INSTDIR\${UNINSTEXE}"
  Delete "$SMPROGRAMS\Carrel\Carrel.lnk"
  RMDir "$SMPROGRAMS\Carrel"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKCU "${UNINSTKEY}"

  ; The data are the person's (encrypted connections and settings): kept
  ; unless they say otherwise (D-7).
  MessageBox MB_YESNO|MB_DEFBUTTON2 "${APPNAME} is removed. Also delete your data — the encrypted connections and settings in $LOCALAPPDATA\Carrel\data? Nothing else is deleted either way." /SD IDNO IDNO +2
  RMDir /r "$LOCALAPPDATA\Carrel\data"
  RMDir "$INSTDIR"
SectionEnd