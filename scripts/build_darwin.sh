#!/usr/bin/env bash


wails3 task darwin:package:dmg GOOS=darwin GOARCH=amd64 BUILD_MODE=offline
wails3 task darwin:package:dmg GOOS=darwin GOARCH=amd64 BUILD_MODE=online

wails3 task darwin:package:dmg GOOS=darwin GOARCH=arm64 BUILD_MODE=offline
wails3 task darwin:package:dmg GOOS=darwin GOARCH=arm64 BUILD_MODE=online
