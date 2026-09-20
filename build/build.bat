@echo off
setlocal

set "PACKAGE=%~1"
set "GOOS=%~2"
set "GOARCH=%~3"
set "TARGET_GOARCH=%~3"

if "%GOARCH%"=="x86_64" (
    set "TARGET_GOARCH=amd64"
    set "GOARCH=amd64"
)

echo Build %PACKAGE% of %GOOS%-%GOARCH%
echo go run ./build/build.go --package="%PACKAGE%" --goos="%GOOS%" --goarch="%TARGET_GOARCH%"

go run ./build/build.go --package="%PACKAGE%" --goos="%GOOS%" --goarch="%TARGET_GOARCH%"

endlocal