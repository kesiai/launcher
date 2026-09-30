@echo off

echo "Build windows amd64 setup package..."

wails3 task windows:build GOOS=windows GOARCH=amd64