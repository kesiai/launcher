#!/usr/bin/env bash


wails3 task darwin:package:dmg GOOS=darwin GOARCH=amd64

wails3 task darwin:package:dmg GOOS=darwin GOARCH=arm64
