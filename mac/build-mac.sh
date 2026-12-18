#!/bin/sh
# สร้าง "DarkStory Sessions.app" สำหรับเครื่อง Mac นี้ (demo/preview mode)
# ใช้:  sh mac/build-mac.sh   จากโฟลเดอร์ repo
set -e
cd "$(dirname "$0")/.."

GO=$(command -v go || echo "$HOME/sdk/go/bin/go")
APP="DarkStory Sessions.app"

GOOS=darwin "$GO" build -trimpath -ldflags="-s -w" -o /tmp/ds-mac-build .
mkdir -p "$APP/Contents/MacOS"
cp mac/Info.plist "$APP/Contents/Info.plist"
cp /tmp/ds-mac-build "$APP/Contents/MacOS/DarkStorySessions"
chmod +x "$APP/Contents/MacOS/DarkStorySessions"
rm /tmp/ds-mac-build

echo "สร้างเสร็จ: $APP"
echo "เปิดใช้: double-click ที่แอป (ครั้งแรก คลิกขวา → Open เพราะยังไม่ได้ sign)"
