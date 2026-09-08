@echo off

wails3 generate bindings -i -names -clean=false -ts -d .\internal\install\assets\bindings .\cmd\install\windows_lite_offline\main.go

wails3 generate bindings -i -names -clean=false -ts -d .\internal\uninstall\assets\bindings .\cmd\uninstall\windows\main.go