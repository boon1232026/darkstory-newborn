# Releases — ไฟล์ติดตั้งอยู่ที่ไหน

## ลูกค้าโหลดจากที่นี่ (ลิงก์ถาวร)

| ไฟล์ | ลิงก์ |
|---|---|
| Windows installer (แนะนำ) | `releases/download/latest/DarkStorySessions-Setup.exe` |
| Windows portable exe | `releases/download/latest/DarkStorySessions.exe` |
| macOS dmg | `releases/download/latest/DarkStorySessions-mac.dmg` |

หน้า release รวม: `https://github.com/boon1232026/darkstory-newborn/releases/tag/latest`

## Pipeline ทำงานยังไง

1. `git push` เข้า `main` → workflow `.github/workflows/build.yml` รัน
2. Job `windows`: `go build ./cmd/dss` → `DarkStorySessions.exe` + Inno Setup → `DarkStorySessions-Setup.exe`
3. Job `mac`: build universal binary + `.app` + `.dmg`
4. Job `release`: อัปโหลดทุกไฟล์ขึ้น tag release ชื่อ **`latest`** (prerelease) — ลิงก์เดิมได้ไฟล์ใหม่เสมอ

ดูสถานะ build ล่าสุด: Actions tab ของ repo (`.../actions`) — run ล่าสุดต้อง ✅ ก่อนแจกลิงก์

## Tag release (v*)

Push tag `v*` (เช่น `git tag v1.0 && git push --tags`) → CI สร้าง release ชื่อ tag นั้น
แยกจาก `latest` — ใช้เก็บเวอร์ชันที่แจกจริงย้อนหลัง
