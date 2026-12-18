# DarkStory NewBorn — เปิดหลายจอ

ชุดเครื่องมือเปิดเกม DarkStory NewBorn หลายจอบนเครื่องเดียว ด้วยตัวเกมทางการ ไม่ใช่อีมูเลเตอร์

- **บน Windows (PC client ทางการ)**: อ่านคู่มือด้านล่าง — ใช้ไฟล์ `.bat` ใน repo นี้
- **บน Android (มือถือจริง)**: อ่าน [README_ANDROID.md](README_ANDROID.md) — เปิดได้ 2-3 instance ผ่านแอปคู่ + Work Profile

## วิธีดาวน์โหลดชุดนี้ไปใช้

กดปุ่ม **Code → Download ZIP** บนหน้า repo แล้วแตกไฟล์บนเครื่อง Windows ได้เลย

---

# เปิด DarkStory NewBorn หลายจอบน Windows

ชุดไฟล์สำหรับเครื่อง Windows — ก็อปทั้งโฟลเดอร์นี้ไปไว้ที่เครื่อง Windows แล้วทำตามขั้นตอน

## สิ่งที่ต้องเตรียม

1. เครื่อง Windows 10/11 (64 บิต) — RAM แนะนำ 16 GB ขึ้นไปถ้าจะเปิด 5 จอ
2. พื้นที่ว่าง ~4-5 GB (โฟลเดอร์เกม ~734 MB x จำนวนจอ)
3. ID เกมจำนวนเท่าจอที่จะเปิด — สมัครที่ https://www.ds-newborn.com
4. ไฟล์เกม `DarkStoryNewBorn_PC_x.x.xx_full.zip` โหลดจากหน้า Download ของเว็บเกม (ลิงก์ MediaFire ทางการ)

## ขั้นตอน

### 1) แตกไฟล์เกม

- คลิกขวา zip → **Extract All** → แตกไป `C:\Games`
- จะได้ `C:\Games\DarkStory NewBorn\` ข้างในมี `DarkStory NewBorn.exe`
- **ห้าม**รัน exe จากใน zip ตรงๆ

### 2) ทดสอบเปิดจอแรกก่อน

- ดับเบิลคลิก `C:\Games\DarkStory NewBorn\DarkStory NewBorn.exe`
- ถ้า Windows เตือนจอฟ้า → กด **More info → Run anyway**
- ล็อกอินด้วย ID เทส → เข้าเกมได้ปกติ = ผ่าน

### 3) สร้างโฟลเดอร์หลายชุด

ดับเบิลคลิก **`1_setup_folders.bat`**

- ค่าเริ่มต้น: ก็อป `C:\Games\DarkStory NewBorn` ไปเป็น `C:\Games\DS1` ถึง `DS5`
- ถ้าโฟลเดอร์เกมอยู่ที่อื่น ให้เปิด cmd แล้วสั่ง:
  ```
  1_setup_folders.bat "D:\path\to\DarkStory NewBorn" 5
  ```

### 4) เปิดทุกจอ

ดับเบิลคลิก **`2_start_all.bat`**

- เปิดเกมทีละจอ ห่างกัน 10 วินาที (กันเครื่องอืด)
- เปลี่ยนจำนวนจอ/เวลาหน่วง: `2_start_all.bat 6 15` = 6 จอ ห่างกัน 15 วิ
- แต่ละจอล็อกอินคนละ ID

### 5) ปิดทุกจอทีเดียว

ดับเบิลคลิก **`3_stop_all.bat`**

## ถ้าเปิดจอที่ 2 ไม่ได้

**ห้ามใช้ Sandboxie** — แกะโค้ดเกมแล้วเจอว่าเช็ค `SbieDll.dll` โดยชื่อ ตั้ง `FlagSandbox` แล้วเซิร์ฟเวอร์ปฏิเสธ

ถ้าจอ 2 ไม่ขึ้น แปลว่าเกมล็อกฝั่งเซิร์ฟเวอร์ (client limit) — ดูหัวข้อถัดไป

## สิ่งที่เจอจากการแกะโค้ดเกม (1.0.29)

- เกมมีระบบ **ClientGuard**: เก็บ fingerprint เครื่อง + flag สภาพแวดล้อมส่งเซิร์ฟเวอร์
- ตรวจ: `FlagEmulator` `FlagCloner` `FlagVm` `FlagSandbox` `FlagNoId`
- PC: เช็ค PCI vendor (vbox/vmware/xen), เช็ค process ต้องห้าม (bluestacks/mumu/ldplayer/nox/memu/x64dbg/ollydbg/rpe.exe)
- **ไม่พบ mutex** กันเปิดซ้อนในโค้ด → เปิดหลายจอฝั่ง client น่าจะผ่าน
- **เซิร์ฟเวอร์มี client limit** — ล็อกอินเกินจำนวนที่กำหนดต่อ IP = `LOGIN_NACK 60` "client limit: max" → เตะออก
- สรุป: เปิดกี่จอก็ได้ แต่**ล็อกอินได้เท่าที่เซิร์ฟเวอร์อนุญาต** — ตัวเลขจริงต้องเทส

## ข้อควรระวัง

- ตัว PC client เป็นช่องทางทางการ ไม่ใช่อีมูเลเตอร์ — ไม่โดนระบบตรวจจับอีมูเลเตอร์แน่นอน
- แต่การเปิดหลาย ID พร้อมกันอาจขัดกติกาเซิร์ฟเวอร์ — เช็คประกาศทีมงานในแฟนเพจก่อน เสี่ยงแบนถ้าเขาห้าม multi-client
- เกมอัปเดตเวอร์ชันใหม่ → โหลด zip ใหม่ แตกโฟลเดอร์ใหม่ แล้วรัน `1_setup_folders.bat` อีกรอบ (ลบ DS1-5 เก่าก่อน หรือแตกทับ)
