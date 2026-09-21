#!/usr/bin/env zsh

GOARCH="$1"

if [ -z "$GOARCH" ]; then
        echo "[Usage] build.sh [amd64|arm64]"
        exit 1
fi

if [ ! -f "kesi_$GOARCH.app.tar.gz" ]; then
        echo "Not found file kesi_$GOARCH.app.tar.gz"
        exit 2
fi

rm -rf /tmp/kesi
rm -rf kesi_$GOARCH.app

tar zxvf "kesi_$GOARCH.app.tar.gz"

chmod -R 755 "kesi_$GOARCH.app"

mkdir /tmp/kesi
cp -R kesi_$GOARCH.app /tmp/kesi/kesi.app
ln -s /Applications /tmp/kesi/Applications

hdiutil create -volname "Kesi" -srcfolder /tmp/kesi -ov -format UDRW /tmp/Kesi-temp.dmg

hdiutil attach /tmp/Kesi-temp.dmg

answer="n"
echo -n "调整 Finder 布局, 然后输入 y/Y:"
read answer

hdiutil detach /Volumes/Kesi
hdiutil convert /tmp/Kesi-temp.dmg -format UDZO -o kesi_darwin_${GOARCH}_binary_installer.dmg