# แผนการพัฒนาโปรเจค FACT IQ (React + Go Architecture)

เอกสารฉบับนี้วางแนวทางการพัฒนาระบบ **FACT IQ** โดยอ้างอิงตามแบบ **UI Prototype (`FactIQ prototype v0.2`)** และใช้ **React (TypeScript)** คู่กับ **Go (Golang)** เพื่อรองรับการขยายตัวจาก **2 เครื่องจักรในเฟส Pilot ไปสู่ 200 เครื่องจักรในอนาคต**

---

## 1. Design System & UI Library Recommendations

จากการวิเคราะห์ไฟล์ Design Prototype ทั้งหมด ระบบเน้น **Dark-Mode Data-Dense Industrial UI** (พื้นหลัง `#0a0e1a`, การ์ด `#131b2e`, เส้นขอบ `#1e293b`, สีหลัก Indigo `#6366f1`) และมีกราฟเฉพาะทาง (Gantt Timeline, Stacked/Grouped Bar, Pareto) จึงแนะนำ Tech Stack ฝั่ง Frontend ดังนี้:

*   **Core UI & Styling:** **Tailwind CSS + shadcn/ui (Radix UI)**
    *   *เหตุผล:* คุมสี Hex และ Border-radius ให้ตรงกับไฟล์ Design ได้ 100% โดยไม่ต้องฝืน Override สไตล์ของ Library ใหญ่ๆ และได้ Component พื้นฐาน (Select Dropdown, Tabs, Dialog/Drawer, Tooltip, Badge) ที่สมบูรณ์พร้อมใช้
*   **Data Tables:** **TanStack Table (React Table v8)**
    *   *เหตุผล:* รองรับตารางที่มีข้อมูลเยอะและหลายคอลัมน์ (เช่น A01, A02, R01, U01) จัดการ Sorting, Filtering และ Tabular Numbers (`tabular-nums`) ได้ลื่นไหลเมื่อข้อมูลขยายเป็น 200 เครื่อง
*   **Charts & Custom Timeline:** **Recharts** (หรือ **Apache ECharts**) + **Custom SVG/Tailwind Gantt Bar**
    *   *เหตุผล:* ใช้ Recharts/ECharts สำหรับกราฟแท่ง M01, M03 และกราฟแนวนอน U02, U03, Pareto ส่วนแถบเวลา **Gantt Timeline (เครื่อง vs ERP)** ในหน้า M02 แนะนำให้เขียนเป็น Custom React/Tailwind Component เพื่อให้คุมสีช่วงเวลา (`เดิน`, `หยุด`, `พัก/ไม่ทราบสถานะ`, `รอบสแกน ERP`) และ Tooltip ได้ตรงตามภาพ Design เป๊ะที่สุด
*   **Icons & Fonts:** **Lucide React** + ฟอนต์ **IBM Plex Sans Thai** / **Inter** (รองรับตัวเลขแบบ Tabular)

---

## 2. รายการอ้างอิงไฟล์ Design Prototype (UI Screen References)

| รหัสโมดูล | ชื่อหน้าจอในระบบ | ไฟล์ Design อ้างอิง | องค์ประกอบหลักตามแบบ Design |
| :--- | :--- | :--- | :--- |
| **Global** | **App Shell & Navigation** | *แสดงทุกหน้า (M01–R01)* | • **Top Bar:** โลโก้ FactIQ, ชื่อระบบ/เครื่อง/ช่วงวันที่, ปุ่ม "ออกจากระบบ"<br>• **Legend Strip:** ป้ายกำกับ `ข้อมูลจริง`, `จำลอง`, `สมมติ`, และข้อความแจ้งเตือน PDPA<br>• **Nav Tabs:** `M01 ภาพรวม OEE`, `M02 รายละเอียดเครื่อง`, `M03 ERP vs เครื่อง`, `U01 พนักงาน`, `A01 ข้อมูลต้องแก้`, `A02 สถานะ QC`, `R01 รายงาน`, `ถาม AI` |
| **Auth** | **หน้าเข้าสู่ระบบ (Login)** | `Design: Login Page` | การ์ดกึ่งกลางจอ, โลโก้ FactIQ (by Insight AI), ช่อง ชื่อผู้ใช้ / รหัสผ่าน, ปุ่ม "เข้าสู่ระบบ" สี Indigo, ข้อความ "ข้อมูลสาธิต · เพื่อการนำเสนอเท่านั้น" |
| **M01** | **ภาพรวม OEE** | `Design: M01 ภาพรวม OEE` | • 5 KPI Cards ด้านบน (`OEE เฉลี่ย`, `A`, `P`, `Q`, `วันที่เครื่องมีงาน`)<br>• กราฟแท่งรายวันแยกสี `A × P` กับ `OEE เต็ม` + สัญลักษณ์ `รอผล QC`<br>• ตารางสรุปรายเดือนพร้อม Badge สถานะ QC<br>• **Quick Preview Cards:** สรุปย่อ M02, M03, U01 (3 คนต่ำสุด), A01, A02 ที่คลิกไปหน้าเต็มได้ |
| **M02** | **รายละเอียดเครื่อง (Gantt)** | `Design: M02 รายละเอียดเครื่อง` | • ตัวเลือกวัน + 5 KPI Cards ประจำวัน (`A`, `P`, `Q`, `นาทีเดิน/ตามแผน (OT)`, `ชิ้น (ERP)`)<br>• **Gantt Timeline:** แถว `เครื่อง` (เขียว=เดิน, แดง=หยุด, เทา=พัก) เทียบแถว `ERP` (ช่วงสแกน)<br>• ตาราง `รอบสแกนของวันนี้ (ERP)` และกราฟแนวนอน `เหตุหยุดเครื่องทั้งช่วง (Pareto)` |
| **M03** | **ERP vs Machine Time** | `Design: M03 ERP vs เครื่อง` | • Grouped Bar Chart รายเดือนเปรียบเทียบ `นาทีที่ลงใน ERP` (ฟ้า) vs `นาทีเครื่องเดิน` (เขียว) พร้อมตัวเลข `ส่วนต่าง (%)` ด้านบน<br>• ตารางเปรียบเทียบรายเดือนและกล่องคำอธิบายวิธีอ่านผล |
| **U01–U04** | **ประสิทธิภาพพนักงาน** | `Design: U01 พนักงาน` | • **U01:** ตารางภาพรวมรายคน (`รอบ`, `ชั่วโมง`, `ชิ้น`, `ชิ้น/นาที`, `เทียบมาตรฐาน %` สีเขียว/แดง, `Lot`, `เครื่อง`)<br>• **U02:** กราฟแท่งแนวนอน `ชิ้นต่อนาที` / **U03:** กราฟแท่งแนวนอน `เทียบมาตรฐาน (%)` พร้อมเส้นประ 100%<br>• **U04:** ตาราง `คุณภาพรายคน` แยก 2 คอลัมน์: `(ก) เฉพาะ Lot ที่ทำคนเดียว` และ `(ข) แบ่งตามสัดส่วนชิ้น — ประมาณการ` |
| **A01** | **หลังบ้าน — ข้อมูลต้องแก้** | `Design: A01 ข้อมูลต้องแก้` | • 5 Summary Cards (`รายการทั้งหมด`, `ไม่มีรหัสเครื่อง`, `ไม่มีจำนวนและไม่มีหมายเหตุ`, `ยังไม่ใส่เวลาออก`, `ลงเวลาซ้อนบนเครื่องเดียว`, `JobNo ซ้ำในแผนผลิต`)<br>• Dropdown กรอง `รายการ` และตารางแสดง `ประเด็น`, `Lot`, `เครื่อง`, `พนักงาน`, `เริ่ม`, `รายละเอียด` |
| **A02** | **หลังบ้าน — สถานะผล QC** | `Design: A02 สถานะผล QC ต่อ Lot` | • 3 Summary Cards (`นอกช่วงรายงาน QC ตัวอย่าง`, `รอผล QC จาก ERP`, `มีผล QC`)<br>• ตารางราย Lot (`Lot`, `สินค้า`, `ผลิต`, `ชิ้น`, `คน`, `สถานะ` Badge, `บันทึก QC`, `ช้า (วัน)`, `ของเสีย`, `Q`, `อาการหลัก`) |
| **R01** | **รายงาน / ส่งออก** | `Design: R01 รายงาน` | • แถบเลือก `ชุดข้อมูล`, `เดือน`, และปุ่ม `ดาวน์โหลด CSV (Excel)`<br>• ตาราง Preview ข้อมูลรายวัน (`date`, `mc_code`, `planned_min`, `ot_min`, `erp_min`, `run_min`, `stop_min`, `qty`, `ideal_min`, `availability`, `performance`, `quality`, `q_coverage`, `oee`, `oee_ap`, `q_status`) |

---

## 3. แผนการดำเนินงานแบ่งตามเฟส (6-Week Pilot Roadmap)

### Phase 1: Project Setup, Infrastructure & Design Tokens (สัปดาห์ที่ 1)
*   [ ] สร้าง Monorepo (`frontend/`, `backend/`, `infra/`) และตั้งค่า `docker-compose.yml` (TimescaleDB, Redis, Mosquitto, Autoheal)
*   [ ] ตั้งค่า **React + TypeScript + Vite + Tailwind CSS + shadcn/ui** พร้อมกำหนด Design Tokens สีและฟอนต์ตามไฟล์ Prototype
*   [ ] วางโครงสร้าง Go Project (`cmd/api`, `cmd/worker`, `internal/...`)

### Phase 2: Authentication & Global Layout (สัปดาห์ที่ 1 - 2)
*   [ ] **Go API:** ระบบ Login JWT (`POST /api/v1/auth/login`, `GET /api/v1/auth/me`) และสิทธิ์ตามบทบาท (PDPA Masking สำหรับรายชื่อพนักงาน)
*   [ ] **React UI:** สร้างหน้า **Login** และ **Global Layout** (Top Header Bar, Data Legend Strip, Primary Nav Tabs M01–R01) ตามแบบ Design

### Phase 3: Full UI & Go Mock Data APIs (สัปดาห์ที่ 2 - 4)
พัฒนาหน้าจอครบทุกหน้าตามตารางอ้างอิง Design ในข้อ 2 โดยดึงข้อมูลจาก **Go Mock Endpoints**:
*   [ ] **Sprint 3A (Machine Views):** หน้า **M01** (รวม Quick Preview Sections ด้านล่าง), **M02** (Gantt Timeline + ตารางรอบสแกน + Pareto), และ **M03** (Grouped Bar + ตารางส่วนต่าง)
*   [ ] **Sprint 3B (Operator & Admin/Report Views):** หน้า **U01–U04** (ตารางรายคน + กราฟแนวนอน U02/U03 + ตารางคุณภาพ U04), **A01**, **A02**, และ **R01** (พร้อม Mock CSV/Excel Download)

### Phase 4: Hybrid Database & Core Calculation Engine (สัปดาห์ที่ 4 - 5)
*   [ ] สร้าง SQL Migrations สำหรับ **TimescaleDB Hypertables** และตาราง ERP/QC
*   [ ] เขียน **OEE & Operator Math Engine** ใน Go (รวมตัวตั้งหารด้วยรวมตัวหาร, จัดการตัวหาร 0, คำนวณ Q/OEE ย้อนกลับตามวันที่ผลิต)
*   [ ] สลับ API จาก Mock Data มาใช้ข้อมูลจาก Database จริง และสร้างไฟล์ Export `.xlsx`/`.csv` จริงในหน้า R01

### Phase 5: IoT MQTT Ingestion & Today ERP Sync Pipeline (สัปดาห์ที่ 5 - 6)
*   [ ] **Go MQTT Worker:** Subscribe ผ่าน `$share/factiq_workers/...` แยกช่วง `RUN / STOP / UNKNOWN` + Batch Insert
*   [ ] **Go ERP Sync Scheduler:** ดึงข้อมูลจาก Today ERP ทุก 1 ชั่วโมง แบบ Idempotent Upsert และคัดกรอง Error เข้าหน้า A01
*   [ ] ทดสอบ SIT และ Self-Healing Test ก่อนส่งมอบเข้าสู่ช่วง UAT