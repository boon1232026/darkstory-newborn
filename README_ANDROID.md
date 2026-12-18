# เปิด DarkStory NewBorn หลายจอบน Android (Huawei P30)

เป้าหมาย: เกม 2-3 instance บนเครื่องเดียว โดยไม่ใช้ container app (เสี่ยงตรวจจับ)

> ⚠️ **ผลแกะโค้ดจริง (v1.0.29):** เกมเช็ค path ติดตั้ง `/data/user/[0-9]+/` — clone ทุกชนิด
> (App Twin, Work Profile, Shelter, Island, Parallel Space) ลงใต้ user 10+ เสมอ → มีโอกาสโดน
> `FlagCloner` เช็คเพิ่มอีกชั้นด้วย package: Parallel Space, VirtualApp, VMOS, Excelliance ฯลฯ
> ทางปลอดภัยเดียวคือ **instance บน user หลัก (ลงปกติ)** — ส่วนจอ 2-3 ต้องเทสเอาว่าเกมบล็อกหรือแค่ flag

## สเปคที่เกี่ยวข้อง

- Huawei P30 — Kirin 980, RAM 6 GB, EMUI (มี Play Store ปกติ)
- เกม 2D กิน RAM ปานกลาง — 2 จอสบาย 3 จอเริ่มตึง เครื่องจะร้อน

## จอที่ 1 — ลงเกมปกติ

1. เปิด Play Store ค้นหา "DarkStory NewBorn" หรือโหลด APK จาก https://www.ds-newborn.com/download (กดบนมือถือ → ไฟล์ผ่าน MediaFire ~1.3 GB แนะนำ Wi-Fi)
2. ถ้าลง APK เอง: อนุญาต "ติดตั้งแอปที่ไม่รู้จัก" ให้เบราว์เซอร์ → Play Protect เตือนกด "ติดตั้งต่อ"
3. เปิดเกม ครั้งแรกรอ "กำลังเตรียมข้อมูลเกม" 1-3 นาที → ล็อกอิน ID แรก

## จอที่ 2 — App Twin (ฟีเจอร์ในตัว EMUI)

1. **Settings → Apps → App Twin**
2. ดูว่า "DarkStory NewBorn" ขึ้นในลิสต์ไหม
   - **ขึ้น** → เปิด toggle → ได้ไอคอนเกมตัวที่ 2 บนหน้าโฮม → ล็อกอิน ID ที่ 2
   - **ไม่ขึ้น** → ข้ามไปจอที่ 3 ก่อน (App Twin ของ EMUI มักแสดงเฉพาะแอปแชท เช่น WhatsApp/LINE ไม่รองรับเกม — เป็นเรื่องปกติ ไม่ใช่เครื่องเสีย)

## จอที่ 3 (หรือ 2 ถ้า App Twin ไม่มีเกม) — Work Profile ผ่าน Shelter

Work Profile เป็นฟีเจอร์ Android แท้ๆ (ใช้ในองค์กร) — แยกโปรไฟล์สมบูรณ์ ลงแอปซ้ำได้ รันพร้อมกันได้ และไม่ใช่ container app

1. โหลด **Shelter** จาก F-Droid (ฟรี โอเพนซอร์ส): https://f-droid.org/packages/net.typeblog.shelter/
2. เปิด Shelter → เลือก **"Continue to profile setup"** → ยอมรับสร้าง Work Profile (เครื่องจะตั้งโปรไฟล์งานให้)
3. ในแท็บ Shelter เลือก **File Shuttle / Install APK** → ชี้ไปที่ไฟล์ APK เกมที่โหลดไว้ → ติดตั้งใน Work Profile
4. จะมีไอคอนเกมตัวใหม่ปรากฏ (มักมีป้ายกระเป๋าเอกสารสีส้มมุมไอคอน) → เปิด → ล็อกอิน ID ที่ 3

หมายเหตุ: ระหว่างตั้ง Work Profile เครื่องอาจให้ลงชื่อออกจากบัญชีบางตัวชั่วคราว — ทำตามหน้าจอ Shelter ได้เลย ถ้า Shelter ใช้ไม่ได้บน EMUI ให้ลอง **Island** (มีใน Play Store) แนวเดียวกัน

## จอที่ 4+ — ทางเลือกเสริม (เสี่ยงกว่า)

- **PrivateSpace** ของ EMUI (Settings → Security & privacy → PrivateSpace): เป็น user แยก ลงเกมซ้ำได้อีกชุด แต่เห็นหน้าจอทีละ space — เกมฝั่งที่ไม่ได้เปิดอาจยังรันเบื้องหลังอยู่ เหมาะปล่อยบอทค้าง ไม่เหมาะสลับดูบ่อย
- **Container app** (Parallel Space ฯลฯ): **ไม่แนะนำ** — เกมเพิ่งบล็อกช่องทางจำลอง ตรวจเจอได้ง่าย เสี่ยงแบน

## วิธีดู 3 จอพร้อมกัน

- หน้าจอจริงแสดงได้ทีละ 1-2 แอป (split-screen แบ่งครึ่งจอได้)
- instance ที่เหลือรันเบื้องหลัง — เกมมีบอทในตัว ปล่อยฟาร์มอัตโนมัติได้ ไม่ต้องเปิดค้างหน้าจอ
- ปิดการจัดการแบตเตอรี่ของเกมไว้ ไม่งั้น EMUI ฆ่าแอปเบื้องหลัง: **Settings → Battery → App launch → ปิด "Manage automatically" ของเกม → เลือก Run in background**

## เช็คลิสต์เทส

- [ ] จอ 1 ลงแล้วเข้าเกมได้
- [ ] App Twin มีเกมในลิสต์ไหม
- [ ] Shelter สร้าง Work Profile สำเร็จ / เกมในโปรไฟล์เปิดได้
- [ ] เปิดซ้อน 2 instance พร้อมกัน เกมไม่เด้ง/ไม่บล็อก
- [ ] ปล่อยเบื้องหลัง 30 นาที บอทยังทำงาน (EMUI ไม่ฆ่าแอป)
