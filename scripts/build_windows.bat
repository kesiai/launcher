@echo off

SET WAKE_DEBUG=true
SET WAKE_VERBOSE=true

echo "Build windows amd64 setup package..."

wails3 task windows:build GOOS=windows GOARCH=amd64