# แผนการพัฒนาโปรเจค FACT IQ (React + Go Architecture)

เอกสารฉบับนี้วางแนวทางการพัฒนาระบบ **FACT IQ** โดยอ้างอิงตามแบบ **UI Prototype (`FactIQ prototype v0.2`)** และใช้ **React (TypeScript)** คู่กับ **Go (Golang)** เพื่อรองรับการขยายตัวจาก **2 เครื่องจักรในเฟส Pilot (`S-TW-21`, `S-CT-11`) ไปสู่ 200 เครื่องจักรในอนาคต**

---

## 1. Design System & UI Library Recommendations

จากการวิเคราะห์ไฟล์ Design Prototype ทั้งหมด ระบบเน้น **Dark-Mode Data-Dense Industrial UI** (พื้นหลัง `#0a0e1a`, การ์ด `#131b2e`, เส้นขอบ `#1e293b`, สีหลัก Indigo `#6366f1`) และมีกราฟเฉพาะทาง (Gantt Timeline, Stacked/Grouped Bar, Pareto) จึงแนะนำ Tech Stack ฝั่ง Frontend ดังนี้:

- **Core UI & Styling:** **Tailwind CSS + shadcn/ui (Radix UI)**
  - _เหตุผล:_ คุมสี Hex และ Border-radius ให้ตรงกับไฟล์ Design ได้ 100% โดยไม่ต้องฝืน Override สไตล์ของ Library ใหญ่ๆ และได้ Component พื้นฐาน (Select Dropdown, Tabs, Dialog/Drawer, Tooltip, Badge) ที่สมบูรณ์พร้อมใช้
- **Data Tables:** **TanStack Table (React Table v8)**
  - _เหตุผล:_ รองรับตารางที่มีข้อมูลเยอะและหลายคอลัมน์ (เช่น A01, A02, R01, U01) จัดการ Sorting, Filtering และ Tabular Numbers (`tabular-nums`) ได้ลื่นไหลเมื่อข้อมูลขยายเป็น 200 เครื่อง
- **Charts & Custom Timeline:** **Recharts** (หรือ **Apache ECharts**) + **Custom SVG/Tailwind Gantt Bar**
  - _เหตุผล:_ ใช้ Recharts/ECharts สำหรับกราฟแท่ง M01, M03 และกราฟแนวนอน U02, U03, Pareto ส่วนแถบเวลา **Gantt Timeline (เครื่อง vs ERP)** ในหน้า M02 แนะนำให้เขียนเป็น Custom React/Tailwind Component เพื่อให้คุมสีช่วงเวลา (`เดิน`, `หยุด`, `พัก/ไม่ทราบสถานะ`, `รอบสแกน ERP`) และ Tooltip ได้ตรงตามภาพ Design เป๊ะที่สุด
- **Icons & Fonts:** **Lucide React** + ฟอนต์ **IBM Plex Sans Thai** / **Inter** (รองรับตัวเลขแบบ Tabular)

---

## 2. รายการอ้างอิงไฟล์ Design Prototype (UI Screen References)

| รหัสโมดูล   | ชื่อหน้าจอในระบบ              | ไฟล์ Design อ้างอิง              | องค์ประกอบหลักตามแบบ Design และข้อตกลงล่าสุด                                                                                                                                                                                                                                                                                                                                                              |
| :---------- | :---------------------------- | :------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Global**  | **App Shell & Navigation**    | _แสดงทุกหน้า (M01–R01)_          | • **Top Bar:** โลโก้ FactIQ, ชื่อระบบ/เครื่อง/ช่วงวันที่, ปุ่ม "ออกจากระบบ"<br>• **Legend Strip:** ป้ายกำกับ `ข้อมูลจริง`, `จำลอง`, `สมมติ`, และข้อความแจ้งเตือน PDPA (`ใช้ภายในเท่านั้น`)<br>• **Nav Tabs:** `M01 ภาพรวม OEE`, `M02 รายละเอียดเครื่อง`, `M03 ERP vs เครื่อง`, `U01 พนักงาน`, `A01 ข้อมูลต้องแก้`, `A02 สถานะ QC`, `R01 รายงาน`, `ถาม AI` _(แสดงป้าย "เร็วๆ นี้ — Phase 2" ในช่วง Pilot)_ |
| **Auth**    | **หน้าเข้าสู่ระบบ (Login)**   | `Design: Login Page`             | การ์ดกึ่งกลางจอ, โลโก้ FactIQ (by Insight AI), ช่อง ชื่อผู้ใช้ / รหัสผ่าน, ปุ่ม "เข้าสู่ระบบ" สี Indigo, ข้อความ "ข้อมูลสาธิต · เพื่อการนำเสนอเท่านั้น"                                                                                                                                                                                                                                                   |
| **M01**     | **ภาพรวม OEE**                | `Design: M01 ภาพรวม OEE`         | • 5 KPI Cards ด้านบน (`OEE เฉลี่ย`, `A`, `P`, `Q`, `วันที่เครื่องมีงาน`)<br>• กราฟแท่งรายวันแยกสี `A × P` กับ `OEE เต็ม` + สัญลักษณ์ `รอผล QC`<br>• ตารางสรุปรายเดือนพร้อม Badge สถานะ QC<br>• **Quick Preview Cards:** สรุปย่อ M02, M03, U01 (3 คนต่ำสุด), A01, A02 ที่คลิกไปหน้าเต็มได้                                                                                                                 |
| **M02**     | **รายละเอียดเครื่อง (Gantt)** | `Design: M02 รายละเอียดเครื่อง`  | • ตัวเลือกวัน + 5 KPI Cards ประจำวัน (`A`, `P`, `Q`, `นาทีเดิน/ตามแผน (OT)`, `ชิ้น (ERP)`)<br>• **Gantt Timeline:** แถว `เครื่อง` (เขียว=เดิน, แดง=หยุด, เทา=พัก/ไม่ทราบสถานะ) เทียบแถว `ERP` (ช่วงสแกน)<br>• ตาราง `รอบสแกนของวันนี้ (ERP)` และกราฟแนวนอน `เหตุหยุดเครื่องทั้งช่วง (Pareto)`                                                                                                             |
| **M03**     | **ERP vs Machine Time**       | `Design: M03 ERP vs เครื่อง`     | • Grouped Bar Chart รายเดือนเปรียบเทียบ `นาทีที่ลงใน ERP` (ฟ้า) vs `นาทีเครื่องเดิน` (เขียว) พร้อมตัวเลข `ส่วนต่าง (%)` ด้านบน<br>• ตารางเปรียบเทียบรายเดือนและกล่องคำอธิบายวิธีอ่านผล                                                                                                                                                                                                                    |
| **U01–U04** | **ประสิทธิภาพพนักงาน**        | `Design: U01 พนักงาน`            | • **U01:** ตารางภาพรวมรายคน (`รอบ`, `ชั่วโมง`, `ชิ้น`, `ชิ้น/นาที`, `เทียบมาตรฐาน %` สีเขียว/แดง, `Lot`, `เครื่อง`)<br>• **U02:** กราฟแท่งแนวนอน `ชิ้นต่อนาที` / **U03:** กราฟแท่งแนวนอน `เทียบมาตรฐาน (%)` พร้อมเส้นประ 100%<br>• **U04:** ตาราง `คุณภาพรายคน` แยก 2 คอลัมน์: `(ก) เฉพาะ Lot ที่ทำคนเดียว` และ `(ข) แบ่งตามสัดส่วนชิ้น — ประมาณการ`                                                      |
| **A01**     | **หลังบ้าน — ข้อมูลต้องแก้**  | `Design: A01 ข้อมูลต้องแก้`      | • Summary Cards (`รายการทั้งหมด`, `ไม่มีจำนวนและไม่มีหมายเหตุ`, `ยังไม่ใส่เวลาออก`, `ลงเวลาซ้อนบนเครื่องเดียว`, `JobNo ซ้ำในแผนผลิต`) _(หมายเหตุ: ปรับ/ซ่อนการ์ด `ไม่มีรหัสเครื่อง` เพราะระบบดึงข้อมูลแบบ Filter ตาม `machine_code` เป้าหมายตั้งแต่ต้นทาง)_<br>• Dropdown กรอง `รายการ` และตารางแสดง `ประเด็น`, `Lot`, `เครื่อง`, `พนักงาน`, `เริ่ม`, `รายละเอียด` (พร้อมอ้างอิง `erp_row_id`)            |
| **A02**     | **หลังบ้าน — สถานะผล QC**     | `Design: A02 สถานะผล QC ต่อ Lot` | • 3 Summary Cards (`นอกช่วงรายงาน QC ตัวอย่าง`, `รอผล QC จาก ERP`, `มีผล QC`)<br>• ตารางราย Lot (`Lot`, `สินค้า`, `ผลิต`, `ชิ้น`, `คน`, `สถานะ` Badge, `บันทึก QC`, `ช้า (วัน)`, `ของเสีย`, `Q`, `อาการหลัก`)                                                                                                                                                                                             |
| **R01**     | **รายงาน / ส่งออก**           | `Design: R01 รายงาน`             | • แถบเลือก `ชุดข้อมูล`, `เดือน`, และปุ่ม `ดาวน์โหลด CSV (Excel)`<br>• ตาราง Preview ข้อมูลรายวัน (`date`, `mc_code`, `planned_min`, `ot_min`, `erp_min`, `run_min`, `stop_min`, `qty`, `ideal_min`, `availability`, `performance`, `quality`, `q_coverage`, `oee`, `oee_ap`, `q_status`)                                                                                                                  |

---

## 3. สูตรคำนวณหลักและกติกาทางวิศวกรรม (Core Calculation Rules & Edge Cases)

เพื่อให้การแสดงผลในทุกหน้าจอ (**M01–M03, U01–U04, A01–A02, R01**) และไฟล์ Export ตรงกัน 100% ระบบบังคับใช้สูตรและกติกาในชั้น Calculation Engine (`internal/erp/snapshot`) ดังนี้:

### 3.1 สูตรคำนวณ OEE รายเครื่องจักร (Machine OEE — M01, M02, R01)

- **เวลาตามแผนสุทธิ (`net_planned_min`):**
  $$\text{net\_planned\_min} = \text{planned\_min} + \text{ot\_min}$$
  _(หมายเหตุ: ค่า `planned_min` ที่เก็บใน Snapshot และ `Calendars.Calendar` เป็นค่าที่ **หักเวลาพักตามกะออกแล้ว (Net of Breaks)** และนับรวม `ot_min` เข้าในตัวหาร เพื่อไม่ให้ค่า Availability เกิน 100% เมื่อทำงานล่วงเวลา)_[span_6](start_span)[span_6](end_span)[span_7](start_span)[span_7](end_span)
- **Availability ($A$ — สัดส่วนเวลาเดินเครื่อง):**
  $$A = \frac{\text{run\_min}}{\text{planned\_min} + \text{ot\_min}}$$
  - ใช้เฉพาะเวลาสถานะ **`RUN`** จากกล่อง IoT[span_8](start_span)[span_8](end_span)
   - ช่วงที่ไม่มีข้อมูลรองรับ (**`UNKNOWN`**) ให้แยกเก็บต่างหาก **ห้ามนำมานับรวมเป็น `run_min` หรือ `stop_min`**; `stop_min` = `IDLE` + `MINOR_STOP` + `BREAKDOWN` ส่วน `PLANNED_BREAK` (`event_break_min`) และ `OFF` (`off_min`) แยกคอลัมน์ ไม่รวมใน `stop_min`[span_9](start_span)[span_9](end_span)
- **Performance ($P$ — ความเร็วเทียบมาตรฐาน):**
  $$P = \frac{\text{ideal\_min}}{\text{rated\_run\_min}} = \frac{\sum (\text{std\_cycle\_min} \times \text{finish\_qty})}{\text{rated\_run\_min}}$$
  - `rated_run_min` นับเฉพาะเวลาเดินเครื่องของงานที่มีค่ามาตรฐาน (`std_cycle_min`) กำกับอยู่เท่านั้น เพื่อไม่ให้งานที่ยังไม่มีเวลามาตรฐานไปกดค่า $P$ ให้ต่ำกว่าความเป็นจริง[span_10](start_span)[span_10](end_span)
  - หากทั้งวันไม่มีงานที่มีค่ามาตรฐานเลย (`rated_run_min = 0`) ให้คืนค่า `P = null` / แสดง `-`[span_11](start_span)[span_11](end_span)
- **Quality ($Q$ — สัดส่วนงานดีที่ผ่านตั้งแต่ครั้งแรก):**
  $$Q = \frac{\text{good\_first\_pass\_qty}}{\text{qc\_confirmed\_qty}} \quad (\text{คำนวณเฉพาะเมื่อ } q\_coverage = 100\%)$$
  - ใน `quality-results.php` ให้นับ `feed_qty` **เพียง 1 ครั้ง** ต่อกลุ่ม `(lot_no, part_no, process_name)` และบวกรวม (`SUM`) `ng_qty` ทุกอาการเสีย[span_12](start_span)[span_12](end_span)[span_13](start_span)[span_13](end_span)
  - **Full-Day Coverage Rule:** หากในวันนั้นมีหลาย Lot และยังยืนยันผล QC ไม่ครบทุก Lot (`q_coverage < 100%`) ให้คงค่า `Q = null` และ `OEE = null` พร้อมแสดงป้าย `รอผล QC` จนกว่าผล QC ของวันนั้นจะครบ 100%[span_14](start_span)[span_14](end_span)[span_15](start_span)[span_15](end_span)
  - **QC Back-Attribution:** ผล QC ที่บันทึกช้ากว่าวันผลิต (เช่น ช้า 15–58 วัน) ต้องผูกกลับไปคำนวณ $Q$ และ OEE ใน **วันที่ผลิตจริง (`started_at`)** เสมอ ห้ามลงในวันที่บันทึก QC (`recorded_on`)[span_16](start_span)[span_16](end_span)[span_17](start_span)[span_17](end_span)[span_18](start_span)[span_18](end_span)
- **OEE และ OEE ก่อนรวมคุณภาพ (`OEE_AP`):**
  - เมื่อยืนยันผล QC ครบทั้งวัน (`q_coverage = 100%`): $\text{OEE} = A \times P \times Q$[span_19](start_span)[span_19](end_span)[span_20](start_span)[span_20](end_span)
  - ระหว่างรอผล QC (`PENDING_QC` / `q_coverage < 100%`): แสดงค่า $\text{OEE\_AP} = A \times P$ และคงค่า `Q = null`, `OEE = null` (ห้ามสมมติว่า Q = 100% หรือ NG = 0)[span_21](start_span)[span_21](end_span)[span_22](start_span)[span_22](end_span)[span_23](start_span)[span_23](end_span)

### 3.2 สูตรประเมินประสิทธิภาพพนักงาน (Operator Metrics — U01–U04)

- **เงื่อนไขการกรองและจัดกลุ่ม:**
  - คำนวณเฉพาะรอบสแกนที่ผ่านการตรวจสอบและมี `finish_qty > 0` และ `work_min > 0`[span_24](start_span)[span_24](end_span)
  - **แยกกลุ่มตาม `(employee_id, part_no, process_name, machine_code)` เสมอ** ห้ามนำอัตราการผลิตข้ามรุ่นสินค้าหรือข้ามเครื่องมาเฉลี่ยรวมกัน[span_25](start_span)[span_25](end_span)[span_26](start_span)[span_26](end_span)
- **U02 — อัตราการผลิต (Output Rate):**
  $$\text{Pieces/Min} = \frac{\sum \text{finish\_qty}}{\sum \text{work\_min}} \quad \left(\text{หรือ } \times 60 \text{ สำหรับชิ้น/ชั่วโมง}\right)$$[span_27](start_span)[span_27](end_span)
- **U03 — เทียบเวลามาตรฐาน (Standard Efficiency %):**
  $$\text{Standard Efficiency (\%)} = \frac{\sum (\text{std\_cycle\_min} \times \text{finish\_qty})}{\sum \text{work\_min}} \times 100$$[span_28](start_span)[span_28](end_span)[span_29](start_span)[span_29](end_span)
- **U04 — คุณภาพรายบุคคล (First Pass Yield % — แยก 2 โหมด):**
  - **วิธี (ก) เฉพาะ Lot ที่ทำคนเดียว 100%:** คำนวณเฉพาะ `lot_no` ที่มีพนักงานสแกนเพียง 1 คนตลอดทั้ง Lot (หากไม่มี Lot ที่ทำคนเดียว ให้แสดง `ไม่มี Lot คนเดียวที่มีผล QC`)[span_30](start_span)[span_30](end_span)[span_31](start_span)[span_31](end_span)
  - **วิธี (ข) แบ่งตามสัดส่วนชิ้นงาน (ประมาณการ):** กรณีทำหลายคนใน Lot เดียว ให้ปันส่วนยอดดี/ของเสียตามสัดส่วน `finish_qty` ของแต่ละคนใน Lot นั้น และติดป้ายกำกับ **"ประมาณการ"** เสมอ (**ห้ามหารกระจายของเสียให้ทุกคนเท่ากัน**)[span_32](start_span)[span_32](end_span)[span_33](start_span)[span_33](end_span)[span_34](start_span)[span_34](end_span)

### 3.3 กฎเหล็กการรวมผลและจัดการข้อยกเว้น (Aggregation & Edge Cases)

1. **ห้ามเฉลี่ยค่า `%` โดยตรง (No Averaging of Percentages):** การสรุปผลรายเดือนหรือหลายวัน ต้องเก็บตัวตั้งและตัวหารไว้ใน Snapshot แล้วนำ $\frac{\sum \text{Numerator}}{\sum \text{Denominator}}$ มาหารกันใหม่เสมอ[span_35](start_span)[span_35](end_span)[span_36](start_span)[span_36](end_span)
2. **การรวมเวลาทับซ้อน (`Interval Merging` สำหรับ `erp_min`):** หากพนักงานหลายคนสแกนเปิดจ็อบบนเครื่องเดียวกันในช่วงเวลาซ้อนทับกัน ต้องยุบรวมช่วงเวลาที่ทับซ้อนก่อนเทียบกับเวลาเดินเครื่อง (`run_min`) ในหน้า M02/M03 เพื่อไม่ให้นับเวลาเครื่องซ้ำ[span_37](start_span)[span_37](end_span)[span_38](start_span)[span_38](end_span)
3. **การจัดการตัวหารเป็นศูนย์ (`Division by Zero`):** หากตัวหาร $\le 0$ หรือไม่มีข้อมูลตั้งต้น ให้คืนค่า `null` และแสดงเป็น `-` (ห้ามแสดง `0%` หรือ `NaN`)[span_39](start_span)[span_39](end_span)
4. **ไม่ตัดสินสาเหตุโดยไม่มีข้อมูลรองรับ:** แสดง **"เครื่องเสีย (Breakdown)"** ได้เฉพาะเมื่อกล่องส่ง Event `Machine Break Down On` อย่างชัดเจน (ห้ามอนุมานจากการหยุดทั่วไป); หาก `cause` เป็น `null` ให้แสดง "ไม่ระบุสาเหตุ" และในหน้า M03 ให้แสดงส่วนต่างเวลา ERP vs เครื่องเดินควบคู่กับหมายเหตุโดยไม่ตัดสินเป็นความผิดพนักงานอัตโนมัติ[span_40](start_span)[span_40](end_span)[span_41](start_span)[span_41](end_span)


### 3.4 สถาปัตยกรรมแบบ Lean (PostgreSQL / TimescaleDB อย่างเดียว — ไม่ใช้ Redis)

- **MQTT (Topic เดียว):** Subscribe `jkb/bang_khun_thian/area01/G02/+/event` (เลิกใช้ `Data`, `Event`, `ProductOK`, `ProductNG`, `Summary`) ดึงรหัสเครื่องจาก `<McCode>` ต้องตรงกับ `machineId` ใน payload และตรวจ `macLan1` กับ `iot.machine_id_mapping`; Validate ครบ 9 ฟิลด์ (`timestamp`, `macLan1`, `machineId`, `event`, `eventTime`, `partId`, `lotId`, `user`, `cause` — `user`/`cause` เป็น `null` ได้); `event` มี 10 ค่า = 5 คู่ On/Off (Power, Running, Minor Stop, Break Down, Planned Break); เก็บใน Go channel แบบมีขนาดจำกัดแล้ว Bulk Insert ด้วย `pgx` ทุก 1–2 วินาที และ **ACK QoS 1 หลัง Transaction Commit เท่านั้น**
- **State & Duration:** จับคู่ On/Off ต่อหมวดด้วย `timestamp` (Unix ms) เป็น `iot.machine_state_sessions` แล้วแปลงเป็น Timeline แบบไม่ซ้อน (`iot.machine_state_intervals`) ตามลำดับความสำคัญ `OFF > PLANNED_BREAK > BREAKDOWN > MINOR_STOP > RUN > IDLE` (รอเจ้าของระบบยืนยัน); คำนวณใหม่จากตาราง `machine_state_events` (Pure function `ingest.Derive`) เมื่อมี Event มาช้า/ซ้ำ/สลับลำดับ; `partId`/`lotId` เปลี่ยนกลางช่วงให้ตัดช่วงเวลา ณ จุดนั้น; **ไม่มี Heartbeat** จึงเลิก Watchdog 60 วินาที — `UNKNOWN` เกิดจาก Orphan Off, สถานะค้างเกิน `MQTT_MAX_OPEN_STATE_HOURS` หรือไม่มีข้อมูลก่อน Event แรก (รายละเอียด: `backend/docs/erp-ingestion-plan.md` หัวข้อ 4.A/4.B)
- **Sync ตามคำขอ:** ใช้ PostgreSQL `LISTEN/NOTIFY` (มี Polling เป็น Fallback) ปลุก Worker; จำกัดอัตราเรียก TodayERP ด้วย Token Bucket ในโปรเซส
- **Dashboard:** Query ตาราง Snapshot (Layer 3) โดยตรง ไม่มี Cache ภายนอก
- **Retention:** `iot.raw_machine_telemetry` เก็บ 90 วัน (TimescaleDB `add_retention_policy`) ส่วน `iot.machine_state_intervals` เก็บถาวร
- **ข้อมูลว่าง:** ค่า `""` ของรหัส (เช่น `machine_code`) ถือเป็น `nil` เสมอ; การ์ด A01 `ไม่มีรหัสเครื่อง` ซ่อนไว้เพราะดึงเฉพาะเครื่องเป้าหมาย
- **สูตร:** โค้ดใน `internal/erp/snapshot` และ `internal/oee` คือแหล่งอ้างอิงเดียว (A = run ÷ (planned_net + ot), P = ideal ÷ rated_run, Q/OEE เฉพาะวันที่ QC ครบ 100% มิฉะนั้นแสดง `OEE_AP`; ผล QC ผูกกับวันผลิต `started_at` เสมอ)

---

## 4. แผนการดำเนินงานแบ่งตามเฟส (6-Week Pilot Roadmap)

### Phase 1: Project Setup, Infrastructure & Design Tokens (สัปดาห์ที่ 1)

- [x] สร้าง Monorepo (`frontend/`, `backend/`, `infra/`) และตั้งค่า `docker-compose.yml` (TimescaleDB, Mosquitto, Autoheal; ไม่ใช้ Redis)
- [x] ตั้งค่า **React + TypeScript + Vite + Tailwind CSS + shadcn/ui** พร้อมกำหนด Design Tokens สีและฟอนต์ตามไฟล์ Prototype
- [x] วางโครงสร้าง Go Project (`cmd/api`, `cmd/worker`, `internal/...`)

### Phase 2: Authentication & Global Layout (สัปดาห์ที่ 1 - 2)

- [x] **Go API:** ระบบ Login JWT (`POST /api/v1/auth/login`, `GET /api/v1/auth/me`) และสิทธิ์ตามบทบาท (PDPA Masking สำหรับรายชื่อพนักงาน)
- [x] **React UI:** สร้างหน้า **Login** และ **Global Layout** (Top Header Bar, Data Legend Strip, Primary Nav Tabs M01–R01) ตามแบบ Design

### Phase 3: Full UI & Go Mock Data APIs (สัปดาห์ที่ 2 - 4)

พัฒนาหน้าจอครบทุกหน้าตามตารางอ้างอิง Design ในข้อ 2 โดยดึงข้อมูลจาก **Go Mock Endpoints**:

- [x] **Sprint 3A (Machine Views):** หน้า **M01** (รวม Quick Preview Sections ด้านล่าง), **M02** (Gantt Timeline + ตารางรอบสแกน + Pareto), และ **M03** (Grouped Bar + ตารางส่วนต่าง)
- [x] **Sprint 3B (Operator & Admin/Report Views):** หน้า **U01–U04** (ตารางรายคน + กราฟแนวนอน U02/U03 + ตารางคุณภาพ U04), **A01**, **A02**, และ **R01** (พร้อม Mock CSV/Excel Download)
- [x] **UI Spec Alignment Adjustments:**
  - [x] ปรับแท็บ `ถาม AI` บน Navigation Bar ให้แสดงสถานะ **"เร็วๆ นี้ (Phase 2)"** หรือปิดการใช้งานชั่วคราวในเฟส Pilot เพื่อป้องกันการกดเข้าหน้าว่างช่วง UAT
  - [x] ปรับ/ซ่อนการ์ด `ไม่มีรหัสเครื่อง` ในหน้า **A01** ให้สอดคล้องกับการดึงข้อมูลแบบ Filter `machine_code` ตั้งแต่ต้นทาง

### Phase 4: Hybrid Database & Core Calculation Engine (สัปดาห์ที่ 4 - 5)

- [x] สร้าง SQL Migrations (`backend/migrations/0001_erp_ingestion.up.sql`, `0002_iot_devices.up.sql`) และตัวรัน Migration (`backend/cmd/migrate`)
- [x] Implement Layer 2 & Layer 3 (`internal/erp/reconcile`, `internal/erp/snapshot`) เพื่อคำนวณ OEE/Operator snapshots (Modes A & B) ตามสูตรในข้อ 3 ลงตาราง `oee.*`
- [x] สร้าง `repository/postgres` สำหรับ `cmd/api` และเพิ่มพารามิเตอร์ `machine_code` / `date` ใน `service/ports.go` เพื่อสลับจาก `repository/memory` มาใช้ PostgreSQL จริง และสร้างไฟล์ Export `.xlsx`/`.csv` จริงในหน้า R01

### Phase 4.5: Phase 4 Spec Gap Closure, Master Data & Verification

- [x] **TimescaleDB 90-Day Retention Policy:** เพิ่ม SQL Migration ตั้งค่า `add_retention_policy` (90 วัน) บน `iot.raw_machine_telemetry` และยืนยันการใช้ตาราง `core.part_standards` (`std_ct_min`) ตาม Schema จริง (ตรวจบน DB จริงแล้ว: migration `0003`, `drop_after` = 90 days)
- [x] **Business Rule Alignment:** ยืนยันนิยาม `stop_min` และ Availability ($A$) (`run + stop + unknown = erp` vs `planned + ot`) ให้ตรงกันระหว่าง `backend/docs/erp-ingestion-plan.md` และ Calculation Engine
- [x] **MQTT Worker Throughput (`internal/ingest`):** เพิ่ม Memory Buffer + Bulk Insert (flush ทุก 1–2 วินาที) และรองรับ Shared Subscription (`$share/factiq_workers/...`) (Batcher 1–2 วินาที, `$share/factiq_workers/...`, ack หลัง commit; ทดสอบด้วย unit test + DB verifier — ยังไม่ได้ทดสอบกับ broker จริง)
- [x] **Master Data, Shift/OT & Device Mapping:**
  - [x] สร้างตารางและ API/ช่องทางจัดการ **Daily Shift, Break & OT (`planned_min`, `ot_min`, `break_min`)** รายวันต่อเครื่อง (รองรับการกรอกผ่านหน้า Admin หรือ Import CSV เพื่อให้ค่า Availability ตรงตามตารางกะและ OT จริงของโรงงาน) (API `/api/v1/admin/calendar` + CSV import; ยังไม่มีหน้า Admin UI)
  - [x] สร้าง Admin Config / API สำหรับจัดการ **`target_machines`** (เพิ่ม/เปิด-ปิดเครื่องเป้าหมาย รองรับขยายจาก 2 เป็น 200 เครื่อง) และอัปเดต **`core.part_standards` (`std_ct_min`)** เมื่อโรงงานรับรองค่ามาตรฐาน (API `/api/v1/admin/machines`, `/part-standards`; ยังไม่มีหน้า Admin UI)
  - [x] ผูกตาราง **`iot_devices`** เพื่อ Map ค่า `MACLan1` / `Product.MachineID` จากกล่อง IoT เข้ากับ `mc_code` (`S-TW-21`, `S-CT-11`) ก่อนประมวลผล (ตาราง `iot.machine_id_mapping`; API `/api/v1/admin/devices`)
- [ ] **RBAC & PDPA Masking on Real Data:** ตรวจสอบสิทธิ์การมองเห็นชื่อพนักงาน (PDPA Masking) และสิทธิ์ Admin เมื่อสลับมาใช้ `repository/postgres` จริง
- [ ] **Phase 4 Verification Checklist:**
  - [x] รัน Migration + ตรวจสอบ Hypertables และ Retention Policy บน PostgreSQL/TimescaleDB จริง (ตรวจแล้ว: 3 hypertables + retention 90 วัน; ยังไม่ได้ทดสอบ down แล้ว up ซ้ำ)
  - [x] ทดสอบ MQTT Signal Dropout > 60 วินาที → สร้างช่วง `UNKNOWN` ใน `iot.machine_state_intervals` โดยไม่เพิ่ม `stop_min` (unit test `internal/ingest`)
  - [x] ทดสอบ ERP Idempotency & Soft-Delete (`erp_row_id`) เมื่อ Sync ซ้ำหรือมีการแก้ไข/ลบฝั่ง TodayERP (unit test `syncer`/`reconcile` + DB verifier; ยังไม่ได้ลองกับ TodayERP จริง)
  - [ ] ทดสอบ QC Back-Attribution (`recorded_on` ช้ากว่า `started_at` 30 วัน → อัปเดต $Q$ และ OEE กลับไปยัง `production_date` เดิม)
  - [x] ทดสอบ A01 Audit Rules (`MISSING_END_TIME`, `OVERLAPPING_TIME`, `ZERO_QTY_NO_NOTE`, `DUPLICATE_JOB_NO`) พร้อม `erp_row_id` (unit test `layer2_test.go`; `erp_row_id` อยู่ใน API และ CSV)

### Phase 5: IoT MQTT Ingestion & TodayERP Sync Pipeline (สัปดาห์ที่ 5 - 6)

- [x] *(เวอร์ชันเดิม — ถูกแทนที่ด้วย Phase 5B ด้านล่าง)* **Go MQTT Worker (`cmd/worker` + `internal/ingest`):** Subscribe topics `Data`/`Event` บันทึก `iot.raw_machine_telemetry` แยกช่วง `RUN / STOP / UNKNOWN` พร้อม Watchdog (แปลง Format วันที่ `"YYYY-MM-DD,HH:mm"` ใน `Event` และ Epoch ms ใน `Data` เป็น `Asia/Bangkok +07:00` และไม่สรุป Breakdown จาก Flag ของกล่องเพียงอย่างเดียว)
- [ ] **Wire TodayERP Sync Pipeline (`cmd/worker` + `internal/erp`):** เชื่อมต่อ `client`, `pool`, `staging`, `syncer` เข้ากับ `cmd/worker` (ดูรายละเอียดใน `backend/docs/erp-ingestion-plan.md`):
  > **สถานะ (ตรวจแล้ว):** ข้อ 2–6 เชื่อมเข้า `cmd/worker` / `cmd/api` ครบและผ่าน unit test + DB verifier (ข้อมูลสังเคราะห์ `ZZ-TEST` บน dev DB, ลบแล้ว). **ค้างอยู่:** ข้อ 1 ยังไม่ได้เทียบกับ JSON จริงของ TodayERP (ชื่อฟิลด์ยังเป็นข้อสมมติ); ทดสอบ R5/R6/R13 (QC back-attribution) ระดับ SQL; RBAC/PDPA ผ่าน HTTP เมื่อ `DATA_STORE=postgres`; ยังไม่ได้รัน worker กับ ERP/MQTT จริง
  1. **Verify Contracts & Rate Limit:** ตรวจสอบ JSON response จริงของ TodayERP (`/api/v1/work-sessions.php`, `daily-plans.php`, `quality-results.php`), เพิ่ม Retry/Backoff/Circuit Breaker ใน `client.HTTP`
  2. **PostgreSQL Adapters (`internal/erp/postgres`):** Implement `staging.Store`, `syncer.State`, `syncer.Locker` (`pg_advisory_lock`), และ `syncer.Requests`
  3. **Sync Orchestrator (`cmd/worker`):** เปิดใช้งาน Scheduler ตามรอบ `06:30, 14:30, 22:30` (Asia/Bangkok), Backfill รายเดือน, Restart Recovery และคิว On-Demand/Manual
  4. **Data Hygiene & 90-Day Pending QC Queue (`ERP_QC_WINDOW_DAYS=90`):**
     - รวม `lot_no` ในช่วง 90 วันล่าสุด (ปรับได้ด้วย `ERP_QC_WINDOW_DAYS`)ที่ยังค้างสถานะ `PENDING_QC` เข้ากับ Unique Lot Array เพื่อตามเก็บผล QC ที่ออกช้า
     - บังคับกฎนับ `feed_qty` เพียง 1 ครั้งต่อกลุ่ม `(lot_no, part_no, process_name)`, แปลง `html.UnescapeString` ใน `part_name`, แยก `null` ออกจาก `0` และทำ Interval Merging สำหรับ `erp_min`
  5. **Reconcile & Snapshot Loop:** เชื่อม `oee.recompute_queue` ให้ `reconcile.Engine` และ `snapshot.Processor` ทำงานอัตโนมัติหลัง Sync และคัดกรอง Issue เข้า A01 / สถานะ QC เข้า A02
  6. **API Sync Endpoints (`cmd/api`):** เพิ่ม `POST /api/v1/admin/sync`, `POST /api/v1/sync/requests` และ `GET` สถานะการ Sync

### Phase 5B: ย้ายไป MQTT Topic เดียว `jkb/bang_khun_thian/area01/G02/+/event`

สเปกใหม่: Topic `jkb/bang_khun_thian/area01/G02/<McCode>/event`, Payload `timestamp`, `macLan1`, `machineId`, `event`, `eventTime`, `partId`, `lotId`, `user`, `cause`; `event` 10 ค่า = 5 คู่ (`Machine On/Off`, `Machine Running On/Off`, `Machine Minor Stop On/Off`, `Machine Break Down On/Off`, `Machine Break On/Off`). แผนละเอียดและตาราง Test: `backend/docs/erp-ingestion-plan.md` หัวข้อ 3, 4.A, 4.B, 8 (ข้อ 3.3–3.12)

- [x] **5B.1 Migration `0004_single_event_topic` (up/down):** เพิ่มคอลัมน์ `event_code`, `event_ts_ms`, `event_time`, `part_id`, `lot_id`, `event_user`, `reject_reason` ใน `iot.raw_machine_telemetry` + Unique Index กัน Event ซ้ำ; ขยาย `iot.machine_state_events` / `machine_state_intervals` (สถานะ `RUN, IDLE, MINOR_STOP, BREAKDOWN, PLANNED_BREAK, OFF, UNKNOWN`, เก็บ `part_id`, `lot_id`, `cause`); สร้าง `iot.machine_state_sessions` (คู่ On/Off ต่อหมวด); เพิ่ม `minor_stop_min`, `breakdown_min`, `event_break_min`, `off_min` ใน `oee.daily_machine_oee_snapshots` (`break_min` เดิมคือพักตามปฏิทิน)  และปรับ Check Constraint
- [x] **5B.2 Consumer & Routing:** เปลี่ยน Config เป็น `MQTT_TOPIC_FILTER` (+ `MQTT_SHARE_GROUP`, `MQTT_MAX_OPEN_STATE_HOURS`), Subscribe Topic เดียว, ดึง `<McCode>` จาก Topic และเทียบกับ `machineId`, ลบ Subscription `Data`/`Event`
- [x] **5B.3 Schema Validation:** บังคับครบ 9 ฟิลด์ (`null` ได้เฉพาะ `user`, `cause`), `timestamp` เป็น Unix ms จำนวนเต็ม, `eventTime` เป็น RFC 3339 พร้อม Offset, `event` อยู่ใน 10 ค่า; ข้อความที่ไม่ผ่านเก็บ Raw พร้อม `reject_reason` และ ACK (ไม่ให้คิวค้าง)
- [x] **5B.4 Pairing Engine:** จับคู่ On/Off ต่อหมวดด้วย `timestamp`; รองรับ Duplicate, Orphan Off, On ไม่มี Off (ปิดด้วย Power Off / ค้างเกิน `MQTT_MAX_OPEN_STATE_HOURS`), Out-of-order (Rebuild จาก Raw), Event เวลาเท่ากัน, `partId`/`lotId` เปลี่ยนกลางช่วง, Restart Recovery
- [x] **5B.5 KPI/OEE Alignment** *(Layer 2/3 + API เสร็จ; คอลัมน์ R01 ยังค้าง)*: Layer 2/3 อ่าน Interval แบบใหม่ → `run_min` (RUN), `stop_min` (IDLE+MINOR_STOP+BREAKDOWN), `event_break_min`, `off_min`, `unknown_min`; ปรับสูตร A เฉพาะถ้าเจ้าของระบบตัดสินใจ (D-1); อัปเดต M02 Gantt/Pareto (แยกตาม `cause`) และคอลัมน์ R01
- [x] **5B.6 Tests** *(เขียนแล้ว คอมไพล์ผ่าน แต่ยังไม่ได้รัน)*: Unit/Integration ครบ 10 Event (E1–E5, V1–V6, P1t–P10t, K1–K2, D10, L9, L10) และลบ Test ของ Heartbeat/Watchdog/Multi-topic เดิม
- [ ] **5B.7 Open Items (ต้องคอนเฟิร์ม):** R-1 กล่องมี Heartbeat/State Snapshot หรือไม่ (ไม่มี = เครื่องดับ/เน็ตหลุดแยกจากเครื่องนิ่งไม่ได้); R-2 ลำดับความสำคัญของสถานะซ้อน; D-1 `PLANNED_BREAK`/`OFF` ภายในช่วง ERP นับในตัวหาร A หรือไม่; บันทึก Fixture จริงจากกล่องครบ 10 Event

### Phase 6: Production Deployment (DigitalOcean), CI/CD & UAT Handover (สัปดาห์ที่ 6)

- [ ] **DigitalOcean Infrastructure Provisioning:**
  - [ ] สร้าง **DO Droplet** (2 vCPU / 4 GB RAM สำหรับรัน Web, API, Workers, Mosquitto) เชื่อมต่อกับ **DO Managed PostgreSQL + TimescaleDB** ผ่าน Private VPC และตั้งค่า Cloud Firewall
  - [ ] ตั้งค่า **Caddy/Nginx** สำหรับ SSL/HTTPS (พอร์ต `443`) และตั้งค่า **MQTTS (TLS พอร์ต `8883`)** พร้อมแยก Credentials/ACL สำหรับกล่อง IoT หน้างานจริง
  - [ ] ตรวจสอบเงื่อนไข **Outbound IP Whitelist** กับ TodayERP (`jkb.todayerp.com`) และผูก Reserved IP ให้ Droplet
- [ ] **CI/CD Pipeline & Self-Healing Observability:**
  - [ ] ตั้งค่า **GitHub Actions (`.github/workflows/deploy-factiq.yml`)** Build Image ขึ้น GHCR และ SSH Deploy ไปยัง `/opt/factiq` บน Droplet อัตโนมัติ (รัน SQL Migration ก่อน `docker compose up -d`)
  - [ ] เปิดใช้งาน Docker Active Healthchecks + Autoheal Watchdog (รีสตาร์ท Service ที่ค้างภายใน 30 วินาที), Endpoint `/health`, Automated Daily Backup บน Managed DB และระบบแจ้งเตือน (Webhook/Alert) หาก Worker หรือ ERP Sync ล้มเหลว
- [ ] **SIT, Business Rule Sign-off & UAT Handover:**
  - [ ] ทดสอบ SIT ครบวงจร, Pilot Hand-Calculation Verification (เทียบสูตรในข้อ 3) และ Self-Healing / Failover Test (Kill worker mid-chunk / DB & Broker reconnect) บน Production Server
  - [ ] จัดทำ **คู่มือการใช้งาน (User Manual)** และ **เอกสารยืนยันกติกาหน้างาน (Sign-off)** เรื่องค่า Standard Cycle Time, วิธีนับงานแก้ (Rework) และตารางกะ/พัก/OT ร่วมกับลูกค้าก่อนเข้าสู่ช่วง UAT (พร้อมรับประกัน Warranty 3 เดือนหลังส่งมอบ)
