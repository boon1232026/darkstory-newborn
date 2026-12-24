# DarkStory NewBorn — เปิดหลายจอ + Session Network

เครื่องมือเปิดเกม DarkStory NewBorn หลายจอบนเครื่องเดียว (ตัวเกมทางการ ไม่ใช่อีมูเลเตอร์)
พร้อมจัดการ network แยกต่อจอ — MAC Address และ Proxy ต่อ session

## 📥 ดาวน์โหลด / ติดตั้ง — ไฟล์ติดตั้งอยู่ที่นี่

**ลิงก์ตรง (ลูกค้ากดได้เลย):**

```
https://github.com/boon1232026/darkstory-newborn/releases/download/latest/DarkStorySessions-Setup.exe
```

หรือเข้าหน้า Releases เอง:
`https://github.com/boon1232026/darkstory-newborn/releases/tag/latest`
→ เลือกไฟล์ตามระบบ:

| ไฟล์ | สำหรับ | วิธีใช้ |
|---|---|---|
| `DarkStorySessions-Setup.exe` | **Windows** — installer (แนะนำ) | ติดตั้งเหมือนโปรแกรมทั่วไป → มี shortcut Start Menu + Desktop → เปิดเป็น**หน้าต่างแอปจริง** (Edge app mode) |
| `DarkStorySessions.exe` | Windows — portable ไม่ต้องติดตั้ง | ดับเบิลคลิกใช้ได้เลย เหมาะวางใน guest VM |
| `DarkStorySessions-mac.dmg` | **macOS** (demo/preview mode — ดูหน้า UI เฉยๆ) | เปิด DMG → ลาก `DarkStory Sessions.app` ลง **Applications** → เปิดจาก Launchpad = **หน้าต่างแอปจริง** (WKWebView ห่อ server ในตัว) — ครั้งแรก คลิกขวา → **Open** เพราะยังไม่ได้ sign |

ไม่ต้องลง .NET / ไม่ต้องติดตั้งอะไรเพิ่ม — ไฟล์เดียวจบ
ทุกครั้งที่ push code เข้า `main` GitHub Actions จะ build แล้วอัปเดต release `latest`
ให้เอง — **ลิงก์เดิมนี้ได้เวอร์ชันล่าสุดเสมอ ไม่ต้องถามใคร**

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
| กำหนด Proxy แยกแต่ละจอ | ✅ (per-process tunnel ผ่าน DS_SOCKS — ออก IP ของ proxy จริง) |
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

### Proxy แยกแต่ละจอ — ออก IP ต่างกันจริงต่อจอ

เซิร์ฟเวอร์เกมจำกัด **จำนวน session ต่อ public IP** (วัดแล้ว ~6 จอต่อ IP — fingerprint/เครื่องปลอมช่วยไม่ได้) ทางเดียวที่เพิ่มจอได้คือเพิ่ม IP:

- ใส่ proxy ของแต่ละจอในช่อง `proxy host:port หรือ host:port:user:pass` + ติ๊ก **ใช้ proxy ตอนเปิด** → บันทึก
- ตอนเปิด โปรแกรมเปิด **loopback relay ต่อจอ** (`127.0.0.1:<port>`) แล้วส่ง `DS_SOCKS` ให้ตัว patch ใน process เกม (DSFakes) — hook `Socket.Connect*` ให้วิ่งผ่าน relay → relay ต่อออก proxy จริงพร้อม auth (SOCKS5)
- ผล: **ทุก connection ของจอนั้นออก public IP ของ proxy** ไม่ต้อง proxifier ภายนอก ไม่กระทบจออื่น
- ปุ่ม **เช็ค IP** วัดว่าจอนั้นออก IP ไหนจริง (ผ่าน proxy / bind adapter / เน็ตตรง)

**สูตรนับจอ:** `จำนวน public IP × 6` — เน็ตบ้าน 1 IP (6 จอ) + proxy เช่า 1 ตัว (+6 จอ) = 12 จอ; อยากได้เพิ่มก็เช่า proxy เพิ่มหรือซิมมือถือ+Bind — อย่าใส่จอเกิน 6 จอต่อ IP เดียวกัน (เด้งเหมือนเดิม)

ปุ่ม **Set Windows proxy / Restore** ใต้ตาราง proxy เหลือไว้สำหรับ manual/emergency เท่านั้น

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
go build -o DarkStorySessions.exe ./cmd/dss          # บน Windows
GOOS=windows GOARCH=amd64 go build -o DarkStorySessions.exe ./cmd/dss   # cross-compile จาก Mac/Linux
```

## โครงสร้าง repo

```
cmd/dss/            entry point (main)
internal/app/       โค้ดทั้งหมด — web server, API, slot, VM, identity
  web/index.html    หน้า UI (embed เข้า exe)
scripts/            .bat ช่วยเปิด/ปิดเกมแบบ manual (ทางเลือก ไม่บังคับ)
win/                Inno Setup installer script
mac/                macOS app wrapper + build script
vm/                 VMware helpers (ขั้นสูง — ซ่อน VM, run ใน guest)
legacy/             monitor ตัวเก่า (C# WinForms — ไม่ใช้แล้ว)
docs/               เอกสารเพิ่มเติม
.github/workflows/  CI: build exe + installer + mac dmg → release 'latest'
```

## ไฟล์เดิม (legacy)

- `scripts/1_setup_folders.bat` — ก็อปโฟลเดอร์เกมเป็น DS1, DS2
- `scripts/2_start_all.bat` — เปิดเกมทุกจอ (ใช้แทนปุ่ม Open ในโปรแกรมได้)
- `scripts/3_stop_all.bat` — ปิดเกมทุกจอ
- `legacy/PerformanceMonitor.cs` + `legacy/build_sessions.bat` — monitor ตัวเก่า (C# WinForms)
- `scripts/2b_start_sandboxie.bat` — ห้ามใช้ เกมตรวจจับ Sandboxie ได้

## เพิ่มจอมากกว่า 2 — ทุกจอเป็นเครื่องของตัวเอง (วิธีที่ใช้จริง)

เซิร์ฟเวอร์นับล็อกอินต่อ fingerprint key ของเครื่อง (`LOGIN_NACK 60` ถ้าเกิน 2)
โปรแกรมให้ **ทุกจอเป็นเครื่องของตัวเอง (1 จอ = 1 เครื่อง)** — แต่ละจอมี key + fake
MachineGuid + MAC ของตัวเอง จำไว้ถาวรใน config และ **key ที่ออกไปแล้วจะไม่ถูก
สุ่มซ้ำอีกเลย** (server จำ key ได้ — เลขถูกเบิร์นถาวรแม้ลบจอทิ้ง)
โดย patch prefix ใน `Assembly-CSharp.dll` + inject fingerprint ปลอมเข้า process เกม
อัตโนมัติตอนกดเปิดเกม

**วิธีใช้ (auto — ไม่ต้องตั้งอะไร):**

1. กด **+ เพิ่มจอ** สร้าง DS1, DS2, DS3, ... ตามต้องการ
2. กดเปิดเกมทีละจอ → ล็อกอินปกติ
3. จอใหม่ได้ key ใหม่ที่ไม่ชนกับจอไหนเสมอ (ดู key # ได้ใน ⚙ ตั้งค่า / event log)
4. ถ้า key ของจอนั้นมี session เก่าค้างฝั่ง server (เคยโดนเตะ `CLIENTLIMIT`)
   ระบบเบิร์น key นั้นแล้วออก identity ใหม่ทั้งชุดให้อัตโนมัติ

**⚙ ตั้งค่า → เครื่องจริง (ไม่ปลอม)** — เปิดจอนั้นโดยไม่ inject อะไรเลย
— จอที่เปิดนอกแอพ (จากโฟลเดอร์เกมตรงๆ) นับเข้าเครื่องจริงเช่นกัน

- ถ้าเกมอัปเดต dll ใหม่ patch จะหาย → แค่กดเปิดผ่านโปรแกรมอีกครั้ง แอพ patch ให้ใหม่อัตโนมัติ
- ข้อมูลที่ส่ง server สะอาด (flags=0) — ใช้กลไกเดียวกับ client ปกติ ไม่ใช่ dev flag
- ⚠️ อยู่นอกกติกาทางการของเกม (max 2/เครื่อง) — เสี่ยงโดนแบนถ้าทีมงานตรวจสอบ manual

## กติกาทางการเกม

จำกัด **2 จอต่อเครื่อง** (นับรวมบอทออฟไลน์) · ห้าม emulator/VM · ล็อกอินเกิน limit =
เซิร์ฟเวอร์เตะ (`LOGIN_NACK 60`) — เปิดเกินเสี่ยงแบน เช็คประกาศทีมงานก่อน
