Unicode True
SetCompressor /SOLID lzma

!include "MUI2.nsh"

!ifndef VERSION
  !error "缺少 VERSION"
!endif
!ifndef MAIN_EXE
  !error "缺少 MAIN_EXE"
!endif
!ifndef PET_EXE
  !error "缺少 PET_EXE"
!endif
!ifndef FFMPEG_EXE
  !error "缺少 FFMPEG_EXE"
!endif
!ifndef FFMPEG_LICENSE
  !error "缺少 FFMPEG_LICENSE"
!endif
!ifndef FFMPEG_NOTICES
  !error "缺少 FFMPEG_NOTICES"
!endif
!ifndef OUTPUT_FILE
  !error "缺少 OUTPUT_FILE"
!endif

Name "My Company ${VERSION}"
OutFile "${OUTPUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\My Company"
InstallDirRegKey HKCU "Software\My Company" "InstallDir"
RequestExecutionLevel user

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "My Company"
VIAddVersionKey "CompanyName" "My Company"
VIAddVersionKey "FileDescription" "My Company 安装程序"
VIAddVersionKey "FileVersion" "${VERSION}.0"
VIAddVersionKey "ProductVersion" "${VERSION}.0"
VIAddVersionKey "LegalCopyright" "My Company"

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\MyCompany.exe"
!define MUI_FINISHPAGE_RUN_TEXT "启动 My Company"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"

Section "My Company" SectionMain
  SetShellVarContext current
  SetOutPath "$INSTDIR"

  File /oname=MyCompany.exe "${MAIN_EXE}"
  File /oname=nocode-pet.exe "${PET_EXE}"
  File /oname=ffmpeg.exe "${FFMPEG_EXE}"
  File /oname=FFmpeg-LICENSE.txt "${FFMPEG_LICENSE}"
  File /oname=THIRD_PARTY_NOTICES.txt "${FFMPEG_NOTICES}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\My Company"
  CreateShortCut "$SMPROGRAMS\My Company\My Company.lnk" "$INSTDIR\MyCompany.exe"
  CreateShortCut "$SMPROGRAMS\My Company\卸载 My Company.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortCut "$DESKTOP\My Company.lnk" "$INSTDIR\MyCompany.exe"

  WriteRegStr HKCU "Software\My Company" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "DisplayName" "My Company"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "Publisher" "My Company"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  nsExec::ExecToLog 'taskkill /F /IM MyCompany.exe'
  nsExec::ExecToLog 'taskkill /F /IM nocode-pet.exe'

  Delete "$INSTDIR\MyCompany.exe"
  Delete "$INSTDIR\nocode-pet.exe"
  Delete "$INSTDIR\ffmpeg.exe"
  Delete "$INSTDIR\FFmpeg-LICENSE.txt"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$DESKTOP\My Company.lnk"
  Delete "$SMPROGRAMS\My Company\My Company.lnk"
  Delete "$SMPROGRAMS\My Company\卸载 My Company.lnk"
  RMDir "$SMPROGRAMS\My Company"

  DeleteRegKey HKCU "Software\My Company"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\My Company"
SectionEnd
