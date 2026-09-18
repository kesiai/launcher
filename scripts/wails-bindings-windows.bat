@echo off

rem cmd 目录已按安装方式重组为 cmd/<variant>/{install,uninstall}/main.go；
rem 各 install 变体注册的都是同一个 LauncherService，任选一个入口生成即可。
wails3 generate bindings -i -names -clean=false -ts -d .\internal\install\assets\bindings .\cmd\windows_lite_supervisor_offline\install\main.go

wails3 generate bindings -i -names -clean=false -ts -d .\internal\uninstall\assets\bindings .\cmd\windows_lite_supervisor_offline\uninstall\main.go
