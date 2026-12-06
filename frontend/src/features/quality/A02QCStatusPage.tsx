import { CircleCheck } from 'lucide-react';
import { endpoints } from '@/shared/api/endpoints';
import type { A02QCStatusResponse, QCLotRow, QCStatus } from '@/shared/api/types';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { cn } from '@/shared/lib/cn';
import { formatPct } from '@/shared/lib/format';
import { StatusPill, type PillTone } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';
import { DevRulesBox } from '@/shared/ui/DevRulesBox';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';

const STATUS_TONE: Record<QCStatus, PillTone> = {
  'มีผล QC': 'green',
  'รอผล QC': 'amber',
  'นอกช่วงรายงาน QC': 'neutral',
};

/** Recording delays from this many days are highlighted. */
const LATE_DAYS = 30;

const COLUMNS: Column<QCLotRow>[] = [
  { key: 'lot', header: 'Lot', className: 'whitespace-nowrap font-mono text-[13px] text-brand', render: (r) => r.lot },
  { key: 'sku', header: 'สินค้า', className: 'whitespace-nowrap font-mono text-xs text-ink-3', render: (r) => r.sku },
  { key: 'produced', header: 'ผลิต', className: 'whitespace-nowrap text-ink-2', render: (r) => r.prod_date },
  { key: 'qty', header: 'ชิ้น', align: 'right', render: (r) => r.qty },
  { key: 'operators', header: 'คน', align: 'right', className: 'text-ink-2', render: (r) => r.operators },
  { key: 'status', header: 'สถานะ', render: (r) => <StatusPill tone={STATUS_TONE[r.status]}>{r.status}</StatusPill> },
  { key: 'recorded', header: 'บันทึก QC', className: 'whitespace-nowrap text-ink-2', render: (r) => r.qc_recorded },
  {
    key: 'delay',
    header: 'ช้า (วัน)',
    align: 'right',
    className: 'text-ink-2',
    render: (r) => (
      <span className={cn((r.delay_days ?? 0) >= LATE_DAYS && 'font-semibold text-bad-ink')}>{r.delay_days ?? '-'}</span>
    ),
  },
  { key: 'defects', header: 'ของเสีย', align: 'right', className: 'text-ink-2', render: (r) => r.defect_qty ?? '-' },
  { key: 'quality', header: '% Q', align: 'right', className: 'font-semibold', render: (r) => formatPct(r.quality_pct, 2) },
  { key: 'symptom', header: 'อาการหลัก', className: 'text-ink-3', render: (r) => r.main_symptom },
];

const DEV_RULES = [
  'ผล QC มาจาก ERP เป็นหลัก — ไม่มีหน้ากดยืนยันผลในแอป',
  'Lot ที่ไม่อยู่ในรายงานของเสีย = “รอผล QC” ไม่ใช่ “ผ่านหมด” จนกว่า ERP จะส่งสถานะตรวจเสร็จ',
];

export function A02QCStatusPage() {
  const query = useApiQuery(endpoints.qcStatus());

  return (
    <QueryBoundary query={query} label="A02">
      {(data) => <QcStatusContent data={data} />}
    </QueryBoundary>
  );
}

function QcStatusContent({ data }: { data: A02QCStatusResponse }) {
  const summaries = [
    { label: 'มีผล QC', count: data.ready_count, note: 'ใช้คำนวณ Q และ OEE แล้ว', swatch: 'bg-ok', value: 'text-ink' },
    { label: 'รอผล QC จาก ERP', count: data.pending_count, note: 'ต้องตามกับ QC / หัวหน้า', swatch: 'bg-warn', value: 'text-warn-ink' },
    { label: 'นอกช่วงรายงาน QC ตัวอย่าง', count: data.out_of_range_count, note: 'ผลิตก่อนช่วงรายงานตัวอย่าง', swatch: 'bg-idle', value: 'text-ink' },
  ];

  return (
    <div className="space-y-6">
      <PageHeader audience="QC · QC Manager" code="A02" title="หลังบ้าน — สถานะผล QC ต่อ Lot" />

      <Card className="flex flex-col gap-5">
        <div className="grid grid-cols-1 gap-6 md:grid-cols-3">
          {summaries.map((s) => (
            <div key={s.label} className="flex flex-col gap-1.5">
              <span className="flex items-center gap-2 text-[13px] text-ink-3">
                <span aria-hidden="true" className={cn('h-2.5 w-2.5 rounded-[3px]', s.swatch)} />
                {s.label}
              </span>
              <span className={cn('text-[32px] font-bold leading-tight', s.value)}>
                {s.count} <span className="text-sm font-medium text-muted">Lot</span>
              </span>
              <span className="text-xs text-muted">{s.note}</span>
            </div>
          ))}
        </div>
        <div aria-hidden="true" className="flex h-3 gap-[3px] overflow-hidden rounded-full bg-line">
          {summaries.map((s) => (
            <div key={s.label} className={s.swatch} style={{ flexGrow: s.count }} />
          ))}
        </div>
      </Card>

      <Card className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <CardTitle>สถานะผล QC ราย Lot</CardTitle>
          <span className="text-[13px] text-muted">เรียงจากผลิตล่าสุด</span>
        </div>
        <DataTable columns={COLUMNS} rows={data.rows} rowKey={(r) => r.lot} density="compact" />
      </Card>

      <div className="flex items-start gap-4 rounded-[14px] border border-ok/30 bg-ok/5 px-6 py-5">
        <CircleCheck className="mt-1 h-5 w-5 shrink-0 text-ok-ink" />
        <p className="text-sm leading-7 text-ink-2">
          <strong className="font-semibold text-ok-ink">เมื่อมีผล QC ยืนยันแล้ว</strong> ระบบใช้ค่า Q ของ Lot นั้นคำนวณ OEE
          ย้อนกลับไปยังวันที่ผลิต — วันใน M01 จะเปลี่ยนจาก “รอผล QC” เป็น OEE เต็มโดยอัตโนมัติ
        </p>
      </div>

      <DevRulesBox rules={DEV_RULES} />
    </div>
  );
}
