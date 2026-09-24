#!/usr/bin/env zsh

GOARCH="$1"
MODE="$2"

if [[ -z "$GOARCH" || -z "$MODE" ]]; then
        echo "[Usage] build.sh [amd64|arm64] [online|offline]"
        exit 1
fi

echo "Create DMG Package for $GOARCH $MODE"

TAR_FILE="kesi_${GOARCH}_${MODE}.app.tar.gz"
FILE="kesi_${GOARCH}_${MODE}.app"

if [ ! -f "$TAR_FILE" ]; then
        echo "Not found file $TAR_FILE"
        exit 2
fi

rm -rf /tmp/kesi
rm -rf $FILE

tar zxvf "$TAR_FILE"

chmod -R 755 "$FILE"

mkdir /tmp/kesi
cp -R $FILE /tmp/kesi/kesi.app
ln -s /Applications /tmp/kesi/Applications

cat << 'EOF' > /tmp/kesi/README.txt
⚠️ Important: You Must Run a Command Before Launching

This application package is not signed with an Apple developer certificate,
so macOS will block it from running by default. After installation, you must
run the following command before the platform can start:

xattr -cr /Applications/kesi.app

Steps:
1. Drag kesi.app into the Applications folder to install it.
2. Open Terminal.
3. Copy and paste the command above, then press Enter.
4. Once the command finishes, you can launch the platform normally by double-clicking it.

Note: This command removes the quarantine attribute from the app so macOS no
longer blocks it. It only affects this application and does not change your
system security settings.
EOF

cat << 'EOF' > "/tmp/kesi/安装说明.txt"
⚠️ 重要：安装后必须先执行一条命令才能启动

由于本平台安装包未经过苹果官方签名认证，macOS 会默认阻止其直接运行。
因此在安装完成后，必须先执行以下命令，才能正常启动平台：

xattr -cr /Applications/kesi.app

操作步骤：
1. 将 kesi.app 拖入「应用程序」文件夹完成安装。
2. 打开「终端」（Terminal）。
3. 复制并粘贴上面的命令，按回车执行。
4. 执行完成后，即可正常双击启动平台。

说明：该命令用于清除应用携带的隔离属性（quarantine），使系统不再阻止其运行。
此操作仅针对本应用，不会影响系统安全设置。
EOF

if [ -f "Finder_DS_Store" ]; then
  cp ./Finder_DS_Store /tmp/kesi/.DS_Store
  
  hdiutil create -volname "Kesi" -srcfolder /tmp/kesi -ov -format UDZO kesi_darwin_${GOARCH}_binary_${MODE}_installer.dmg
else

  hdiutil create -volname "Kesi" -srcfolder /tmp/kesi -ov -format UDRW /tmp/Kesi-temp.dmg
  
  hdiutil attach /tmp/Kesi-temp.dmg

  answer="n"
  echo -n "调整 Finder 布局, 然后输入 y/Y:"
  read answer

  cp /Volumes/Kesi/.DS_Store ./Finder_DS_Store

  hdiutil detach /Volumes/Kesi
  
  hdiutil convert /tmp/Kesi-temp.dmg -format UDZO -o kesi_darwin_${GOARCH}_binary_${MODE}_installer.dmg
fi

