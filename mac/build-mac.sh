#!/bin/sh
# สร้าง "DarkStory Sessions.app" + DMG installer สำหรับเครื่อง Mac นี้
# แอปจริง: Swift/WKWebView window ห่อ Go server — ใช้:  sh mac/build-mac.sh
set -e
cd "$(dirname "$0")/.."

GO=$(command -v go || echo "$HOME/sdk/go/bin/go")
APP="DarkStory Sessions.app"
DMG="DarkStorySessions-mac.dmg"

# Go server (backend + embedded web UI)
GOOS=darwin "$GO" build -trimpath -ldflags="-s -w" -o /tmp/ds-mac-build ./cmd/dss

# Native window shell — WKWebView ชี้ไปที่ server ในแอป
swiftc -O mac/AppMain.swift -o /tmp/ds-mac-ui

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp mac/Info.plist "$APP/Contents/Info.plist"
cp mac/AppIcon.icns "$APP/Contents/Resources/AppIcon.icns"
cp /tmp/ds-mac-ui "$APP/Contents/MacOS/DarkStorySessions"
cp /tmp/ds-mac-build "$APP/Contents/MacOS/dsserver"
chmod +x "$APP/Contents/MacOS/DarkStorySessions" "$APP/Contents/MacOS/dsserver"
rm /tmp/ds-mac-build /tmp/ds-mac-ui
touch "$APP"   # refresh icon cache

# DMG installer: ลากแอปวางใน Applications
STAGE=$(mktemp -d)
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Applications"
hdiutil create -volname "DarkStory Sessions" -srcfolder "$STAGE" \
    -ov -format UDZO "$DMG" >/dev/null
rm -rf "$STAGE"

echo "สร้างเสร็จ:"
echo "  $APP  — แอปจริง เปิดเป็นหน้าต่างของตัวเอง (ครั้งแรก คลิกขวา → Open)"
echo "  $DMG  — แจกคนอื่น: mount แล้วลากแอปลง Applications"
