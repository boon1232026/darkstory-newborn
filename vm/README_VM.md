# เล่นเกมในเครื่อง VM + ซ่อนว่าเป็น VM

เป้าหมาย: VM แต่ละตัวมี SMBIOS/UUID ของตัวเอง → `deviceUniqueIdentifier`
(fingerprint ที่เกมส่งให้เซิร์ฟเวอร์) **ต่างจากเครื่องจริงโดยไม่ต้องปลอม**
→ เซิร์ฟเวอร์เห็นเป็น "เครื่องอีกเครื่อง"

## ข้อจำกัดที่ต้องรู้ก่อน

- **ยังจำกัดจอต่อ VM** — ใน VM เดียวกันทุกจอ fingerprint เดียวกัน → ตามกติกา
  ทางการได้ 2 จอ/VM เช่นเดิม → N ตัว VM = 2N จอ (+ host อีก 2)
- VM 1 ตัวกิน RAM ~4-8 GB + Windows license แยก + เกม 3D บน virtual GPU
  ช้ากว่าเครื่องจริง (VMware 3D acceleration พอเล่นได้กับเกมไม่หนัก)
- การซ่อน VM **ไม่มีทางสมบูรณ์ 100%** — ถ้าเกมเช็คลึก (timing, CPU signature)
  อาจจับได้ว่าเป็น VM อยู่ดี ความเสี่ยงอยู่ที่สายตา anti-cheat

## ขั้นตอน (host = เครื่อง Windows จริง)

### 1. ติดตั้ง VMware Workstation Pro
ฟรีสำหรับใช้ส่วนตัว — โหลดจาก Broadcom/VMware

### 2. สร้าง VM
- Windows 10/11 x64
- RAM 6-8 GB, CPU 4 cores, Disk 80+ GB
- เปิด **3D acceleration** ใน settings (Display → Accelerate 3D graphics)
- Network = **Bridged** (หรือ NAT ก็ได้ — แต่ public IP เหมือน host;
  ถ้าอยากได้ IP ต่างจริง ใส่ WireGuard ใน guest ภายหลัง)
- **อย่า** install VMware Tools (ถ้าลงแล้วไม่เป็นไร — สคริปต์ guest
  จะปิด services ที่เป็นตัวบอก VM แต่เก็บ display driver ไว้ให้ 3D ใช้ได้)

### 3. ซ่อน VM — กดปุ่มในโปรแกรมได้เลย (auto)
เปิด DarkStorySessions.exe บน host → panel "เครือข่ายของเครื่อง" → ตาราง
"เครื่องเสมือน" → กด **"ซ่อน VM"** — โปรแกรมจะปิด VM → patch .vmx →
เปิดคืนให้เอง (เทียบเท่ารัน `vm-hide-host.ps1` ด้วยมือ)

สคริปต์จะ:
- ปิด hypervisor CPUID (`hypervisor.cpuid.v0`)
- ปิด backdoor/ ของ tools
- สุ่ม MAC ให้ OUI เป็นของ vendor จริง (Intel/Realtek) **ไม่ใช่ของ VMware**
- เปลี่ยนชื่อ vendor/model ดิสก์จาก "VMware Virtual..." เป็นดิสก์ Intel
- แตะ `SMBIOS.reflectHost` **ไม่ได้ตั้ง** — ตั้งใจให้ VM มี fingerprint
  ของตัวเอง (ถ้า reflect host จะกลายเป็น fingerprint เดียวกับเครื่องจริง = พังจุดประสงค์)

### 4. เปิด VM → ลง Windows + เกม
- ก็อปโฟลเดอร์ `C:\Games\DarkStory NewBorn` เข้าไปใน guest
- ก็อป `DarkStorySessions.exe` + `ForceBindIP64.exe` + `vm\run-remote.bat`
  + ลง WireGuard (ถ้าจะใช้ tunnel)

### 5. รัน guest script แบบ admin
```powershell
powershell -ExecutionPolicy Bypass -File vm-hide-guest.ps1
```
จะปิด VMware services, ลบ registry branding, เปลี่ยนชื่อ device ที่มีคำว่า
"VMware" — reboot 1 รอบ

### 6. ใช้งาน — auto ทั้งหมดจากหน้า host
- ใน guest: เปิดโปรแกรมด้วย **`vm\run-remote.bat`** (bind 0.0.0.0 + เปิด
  firewall เอง) — host จะเห็น IP + fingerprint + จำนวนจอของ guest อัตโนมัติ
- บน host: ตาราง "เครื่องเสมือน" จะขึ้นปุ่ม **"หน้าควบคุม"** ของ VM นั้น →
  กดเปิดหน้าจัดการของ guest แล้วเปิดเกม/ตั้งค่าได้เหมือนหน้า host ทุกอย่าง
- ถ้า VM ใช้ bridged แล้วหา IP ไม่เจอ → ใส่ IP ของ guest เองในคอลัมน์
  MAC/IP (จำไว้ถาวร)
- สุ่ม MAC ใหม่ในการ์ดจอ (OUI จะเป็นลายที่ patch ตั้งไว้แล้ว)
- ถ้าอยากให้ public IP ของ VM ต่างจาก host → ติดตั้ง WireGuard ใน guest
  → เพิ่ม tunnel ในหน้า "เครือข่ายของเครื่อง" → bind จอเข้า tunnel

## สรุปชั้นป้องกันที่ได้ต่อ VM หนึ่งตัว

| เลเยอร์ | ค่าที่เซิร์ฟเวอร์เห็น |
|---|---|
| fingerprint (WMI/SMBIOS) | ของ VM ตัวเอง — ต่างจาก host จริง |
| MAC | สุ่ม OUI ไม่ใช่ VMware + spoof ในโปรแกรมอีกชั้น |
| Public IP | IP บ้านเหมือน host (ถ้า NAT) — ต่างได้ด้วย WireGuard ใน guest |
| ตัวบอกว่าเป็น VM | ปิด services/backdoor/FriendlyName แล้ว — เหลือเช็คลึกเท่านั้น |
