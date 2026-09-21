#!/usr/bin/env bash

PACKAGE="$1"
GOOS="$2"
GOARCH="$3"
TARGET_GOARCH="$3"

if [ "$GOARCH" = "x86_64" ]; then
  GOARCH="amd64"
  TARGET_GOARCH="amd64"
fi

echo "Build $PACKAGE of $GOOS-$GOARCH"
echo "go run ./build.go --package=\"$PACKAGE\" --goos=\"$GOOS\" --goarch=\"$TARGET_GOARCH\""

go run ./build/build.go --package="$PACKAGE" --goos="$GOOS" --goarch="$TARGET_GOARCH"
