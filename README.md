# DarkStory NewBorn — เปิดหลายจอ + Session Network

เครื่องมือเปิดเกม DarkStory NewBorn หลายจอบนเครื่องเดียว (ตัวเกมทางการ ไม่ใช่อีมูเลเตอร์)
พร้อมจัดการ network แยกต่อจอ — MAC Address และ Proxy ต่อ session

## ดาวน์โหลด / ติดตั้ง

ไฟล์พร้อมใช้บิ้วอัตโนมัติด้วย GitHub Actions ทุกครั้งที่ push — โหลดได้จากหน้า
**Releases → "Latest build"** (หรือ tag release `v*`):

| ไฟล์ | สำหรับ | วิธีใช้ |
|---|---|---|
| `DarkStorySessions-Setup.exe` | **Windows** — installer (แนะนำ) | ติดตั้งเหมือนโปรแกรมทั่วไป → มี shortcut Start Menu + Desktop → เปิดเป็น**หน้าต่างแอปจริง** (Edge app mode) |
| `DarkStorySessions.exe` | Windows — portable ไม่ต้องติดตั้ง | ดับเบิลคลิกใช้ได้เลย เหมาะวางใน guest VM |
| `DarkStorySessions-mac.dmg` | **macOS** (demo/preview mode — ดูหน้า UI เฉยๆ) | เปิด DMG → ลาก `DarkStory Sessions.app` ลง **Applications** → เปิดจาก Launchpad = **หน้าต่างแอปจริง** (WKWebView ห่อ server ในตัว) — ครั้งแรก คลิกขวา → **Open** เพราะยังไม่ได้ sign |

ไม่ต้องลง .NET / ไม่ต้องติดตั้งอะไรเพิ่ม — ไฟล์เดียวจบ

### บิ้วเองบน Mac

```sh
sh mac/build-mac.sh    # ได้ "DarkStory Sessions.app" + DarkStorySessions-mac.dmg
```

### ฟีเจอร์

| ฟีเจอร์ | สถานะ |
|---|---|
| เปิดเกมหลายจอ DS1, DS2, … (ไม่จำกัดการ์ด ตรวจโฟลเดอร์ `C:\Games\DS*` อัตโนมัติ) | ✅ |
| ปุ่ม + Add slot — สร้างโฟลเดอร์ DS ใหม่ (ก็อปจาก template เอง) | ✅ |
| สลับไปยังหน้าต่างเกมที่เปิดอยู่ | ✅ |
| แสดง PID แยกแต่ละจอ | ✅ |
| ตรวจสอบ CPU และ RAM แต่ละจอ | ✅ |
| แสดง MAC Address และ IP Address | ✅ |
| เปิดหน้าจัดการ Proxy ของ Windows | ✅ |
| เปิดหน้าจัดการ Network Adapter | ✅ |
| เปลี่ยน MAC Address แยกแต่ละจอ | ✅ (ตาม adapter ที่ assign ให้จอนั้น) |
| กำหนด Proxy แยกแต่ละจอ | ✅ (apply ตอนเปิดเกม แล้ว restore คืน) |
| Machine ID ปลอมแยกแต่ละจอ (fingerprint) | ✅ (MachineGuid/SQM/HwProfile คงที่ต่อจอ) |
| Bind จอเข้ากับ adapter เฉพาะ (ForceBindIP) | ✅ (ถ้ามี ForceBindIP64.exe) |

### เปลี่ยน MAC แยกแต่ละจอ — สิ่งที่ต้องเข้าใจ

MAC Address เป็นของ **network adapter** ไม่ใช่ของหน้าต่างเกม
ดังนั้น "เปลี่ยน MAC แยกแต่ละจอ" = ให้แต่ละจอใช้คนละ adapter

1. เลือก adapter ของแต่ละจอใน dropdown ของการ์ด DS1 / DS2
   - ถ้ามีการ์ดเน็ตเดียว → ทั้งสองจอเห็น MAC เดียวกันอยู่ดี (ข้อจำกัดของ Windows)
   - อยากได้ MAC คนละตัวจริงๆ → เพิ่ม adapter: USB Ethernet, Wi-Fi, หรือติดตั้ง virtual NIC
2. ใส่ MAC (หรือกด **Random** ให้สุ่มแบบ locally-administered `x2:..`) → กด **Apply**
   - ต้องเปิดโปรแกรมแบบ **Administrator** (กดปุ่ม "Restart as admin" ได้)
   - adapter จะดับไปแป๊บนึงตอนเปลี่ยน — ปกติ
3. **Reset** = ลบ override กลับไปใช้ MAC จากโรงงาน

### Proxy แยกแต่ละจอ — สิ่งที่ต้องเข้าใจ

Windows proxy เป็น per-user (ใช้ร่วมกันทั้งเครื่อง) โปรแกรมเลยทำแบบนี้แทน:

- ตั้งค่า proxy ของแต่ละจอในการ์ด → เปิดจอนั้น → โปรแกรม **set Windows proxy ตามจอนั้นก่อนเปิดเกม** แล้ว **restore ค่าเดิมหลังผ่านไป N วินาที** (ตั้งได้ใน hold)
- ได้ผลถ้าเกมอ่านค่า proxy ตอน start (login/update ผ่าน HTTPS มักจะผ่าน proxy)
- ⚠️ ถ้าเกมใช้ raw socket ตรงๆ จะ **ไม่ผ่าน HTTP proxy** — ถ้าต้องการบังคับทุก traffic ของจอไป proxy จริงๆ ต้องใช้ proxifier (เช่น Proxifier/ProxyCap/Proxifyre) หรือเปิดแต่ละจอด้วย Windows user คนละคน
- ปุ่ม **Set Windows proxy / Restore** ใต้ตาราง proxy สำหรับ set ทันทีแบบ manual

### Machine ID ปลอมต่อจอ (fingerprint)

เกมมี ClientGuard เก็บ fingerprint เครื่องส่งเซิร์ฟเวอร์ — โปรแกรมให้แต่ละจอมี
**Machine ID (GUID ปลอม) ของตัวเอง คงที่ถาวร** (เก็บใน `session-network.json`)

- ติ๊ก **fake machine-id at launch** → ตอนกด Open โปรแกรมจะ:
  1. จำค่าจริงของ registry (`MachineGuid`, `SQMClient\MachineId`, `HwProfileGuid`)
  2. เขียน GUID ปลอมของจอนั้นลงไป
  3. เปิดเกม → เกมอ่าน fingerprint ได้ค่าปลอม
  4. หลังผ่าน hold วินาที → **คืนค่าจริงของเครื่อง**
- ปุ่ม **New** = สุ่ม GUID ใหม่ (ใช้ตอนอยากเปลี่ยนตัวตนจอนั้น)
- ต้องเปิดโปรแกรมแบบ **Administrator**
- ⚠️ ช่วง hold ค่า registry เป็นของปลอมชั่วคราว — โปรแกรมอื่นที่อ่าน MachineGuid
  ช่วงนั้นจะเห็นค่าปลอมด้วย (ปกติใช้เวลาไม่นาน)
- ถ้า ClientGuard อ่าน fingerprint จากแหล่งอื่นที่เปลี่ยนไม่ได้ (BIOS/disk serial
  ผ่าน WMI, PCI vendor) ค่าพวกนั้นยังเป็นของจริง — ไม่มีทางปลอมได้โดยไม่ hook เกม
  (และการ hook มีโอกาสโดนตรวจจับว่า tamper มากกว่า)

### Bind adapter ต่อจอ (ForceBindIP)

ถ้าอยากให้จอออกเน็ตผ่าน adapter เฉพาะจริงๆ (source IP/MAC ต่างกัน):

1. โหลด **ForceBindIP** (freeware) แล้ววาง `ForceBindIP64.exe` ไว้ข้าง `DarkStorySessions.exe`
2. ติ๊ก **bind adapter (ForceBindIP)** ในการ์ดจอ + เลือก adapter
3. กด Open — เกมจะถูกเปิดผ่าน `ForceBindIP64.exe <ip> <exe>`

หมายเหตุ: ForceBindIP ผูกกับ process ที่ launch เท่านั้น — ถ้า launcher ไป spawn ตัวเกมจริง (DarkstoryMobile) เป็น child อาจต้องตรวจว่า bind ติดหรือไม่

## วิธีใช้

```
DarkStorySessions.exe         ← เปิดโปรแกรม (เปิด browser ให้อัตโนมัติ)
```

- ตั้งค่าแต่ละจอ บันทึกอัตโนมัติลง `session-network.json` ข้าง exe
- ถ้าจะเปลี่ยน MAC → เปิดด้วย "Restart as admin"

## Build เอง

```bash
go build -o DarkStorySessions.exe .          # บน Windows
GOOS=windows GOARCH=amd64 go build .          # cross-compile จาก Mac/Linux
```

## ไฟล์เดิม (legacy)

- `1_setup_folders.bat` — ก็อปโฟลเดอร์เกมเป็น DS1, DS2
- `2_start_all.bat` — เปิดเกมทุกจอ (ใช้แทนปุ่ม Open ในโปรแกรมได้)
- `3_stop_all.bat` — ปิดเกมทุกจอ
- `PerformanceMonitor.cs` + `build_sessions.bat` — monitor ตัวเก่า (C# WinForms)
- `2b_start_sandboxie.bat` — ห้ามใช้ เกมตรวจจับ Sandboxie ได้

## เพิ่มจอมากกว่า 2

- กด **+ Add slot** → ใส่ชื่อเช่น `DS3` → โปรแกรมก็อป `C:\Games\DarkStory NewBorn`
  ไป `C:\Games\DS3` ให้ใน background (ดูความคืบหน้าใน Process Events)
- แต่ละการ์ดตั้ง adapter/MAC/proxy แยกกันได้เหมือนเดิม
- ⚠️ **กติกาทางการจำกัด 2 จอ/เครื่อง** — เปิดจอเพิ่มได้ แต่เซิร์ฟเวอร์นับ client limit
  และเตะ (`LOGIN_NACK 60`) — ล็อกอินเกินอาจไม่ผ่านหรือเสี่ยงแบน fingerprint เครื่องก็ยังเครื่องเดียวกัน

## กติกาทางการเกม

จำกัด **2 จอต่อเครื่อง** (นับรวมบอทออฟไลน์) · ห้าม emulator/VM · ล็อกอินเกิน limit =
เซิร์ฟเวอร์เตะ (`LOGIN_NACK 60`) — เปิดเกินเสี่ยงแบน เช็คประกาศทีมงานก่อน
