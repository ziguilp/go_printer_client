; Print Agent Windows 安装脚本（NSIS 3.x，Unicode）
; 构建：makensis print-agent.nsi（在 windows runner 或安装 NSIS 的机器）
; 输入：..\..\dist\print-agent-windows-amd64.exe 与 pdfium.dll（scripts/fetch-pdfium.sh 下载）

Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"

!define PRODUCT_NAME "Print Agent"
!define PRODUCT_VERSION "1.2.2"
!define PRODUCT_PUBLISHER "Print Agent Contributors"
!define SERVICE_NAME "PrintAgent"

Name "${PRODUCT_NAME} ${PRODUCT_VERSION}"
OutFile "..\..\release\print-agent-windows-amd64-setup.exe"
InstallDir "$PROGRAMFILES64\PrintAgent"
InstallDirRegKey HKLM "Software\PrintAgent" "InstallDir"
RequestExecutionLevel admin
SetCompressor lzma

!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Section "核心程序" SecCore
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "..\..\dist\print-agent-windows-amd64.exe"
  Rename "$INSTDIR\print-agent-windows-amd64.exe" "$INSTDIR\print-agent.exe"
  ; pdfium 原生库（PDF 静默打印渲染，BSD 许可）
  File /nonfatal "..\..\dist\pdfium-windows-amd64\pdfium.dll"
  File "..\..\LICENSE"
  File "..\..\THIRD_PARTY_NOTICES.md"

  ; 卸载信息
  WriteRegStr HKLM "Software\PrintAgent" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrintAgent" "DisplayName" "${PRODUCT_NAME}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrintAgent" "DisplayVersion" "${PRODUCT_VERSION}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrintAgent" "Publisher" "${PRODUCT_PUBLISHER}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrintAgent" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteUninstaller "$INSTDIR\uninstall.exe"

  ; 注册并启动 Windows Service（失败不阻断安装，可用户模式运行）
  nsExec::ExecToLog '"$INSTDIR\print-agent.exe" service install'
  nsExec::ExecToLog '"$INSTDIR\print-agent.exe" service start'

  ; 开始菜单快捷方式
  CreateDirectory "$SMPROGRAMS\PrintAgent"
  CreateShortcut "$SMPROGRAMS\PrintAgent\Print Agent 管理控制台.lnk" "http://127.0.0.1:17890"
  CreateShortcut "$SMPROGRAMS\PrintAgent\卸载 Print Agent.lnk" "$INSTDIR\uninstall.exe"
SectionEnd

Section "桌面托盘（可选）" SecTray
  SetOutPath "$INSTDIR"
  File /nonfatal "..\..\dist\print-agent-manager-windows-amd64.exe"
  Rename /nonfatal "$INSTDIR\print-agent-manager-windows-amd64.exe" "$INSTDIR\print-agent-manager.exe"
  ; 当前用户登录自启动托盘
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PrintAgentTray" '"$INSTDIR\print-agent-manager.exe"'
SectionEnd

Section "Uninstall"
  ; 停止并删除服务
  nsExec::ExecToLog '"$INSTDIR\print-agent.exe" service stop'
  nsExec::ExecToLog '"$INSTDIR\print-agent.exe" service uninstall'
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PrintAgentTray"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "PrintAgent"

  Delete "$INSTDIR\print-agent.exe"
  Delete "$INSTDIR\print-agent-manager.exe"
  Delete "$INSTDIR\pdfium.dll"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\PrintAgent\Print Agent 管理控制台.lnk"
  Delete "$SMPROGRAMS\PrintAgent\卸载 Print Agent.lnk"
  RMDir "$SMPROGRAMS\PrintAgent"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrintAgent"
  DeleteRegKey HKLM "Software\PrintAgent"
  ; 注意：用户数据（%APPDATA%\print-agent）默认保留，避免误删任务与配置
SectionEnd