#!/bin/sh
# สร้าง "DarkStory Sessions.app" + DMG installer สำหรับเครื่อง Mac นี้
# ใช้:  sh mac/build-mac.sh   จากโฟลเดอร์ repo
set -e
cd "$(dirname "$0")/.."

GO=$(command -v go || echo "$HOME/sdk/go/bin/go")
APP="DarkStory Sessions.app"
DMG="DarkStorySessions-mac.dmg"

GOOS=darwin "$GO" build -trimpath -ldflags="-s -w" -o /tmp/ds-mac-build .
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp mac/Info.plist "$APP/Contents/Info.plist"
cp mac/AppIcon.icns "$APP/Contents/Resources/AppIcon.icns"
cp /tmp/ds-mac-build "$APP/Contents/MacOS/DarkStorySessions"
chmod +x "$APP/Contents/MacOS/DarkStorySessions"
rm /tmp/ds-mac-build
touch "$APP"   # refresh icon cache

# DMG installer: ลากแอปวางใน Applications
STAGE=$(mktemp -d)
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Applications"
hdiutil create -volname "DarkStory Sessions" -srcfolder "$STAGE" \
    -ov -format UDZO "$DMG" >/dev/null
rm -rf "$STAGE"

echo "สร้างเสร็จ:"
echo "  $APP  — เปิดใช้ได้เลย (ครั้งแรก คลิกขวา → Open)"
echo "  $DMG  — แจกคนอื่น: mount แล้วลากแอปลง Applications"
