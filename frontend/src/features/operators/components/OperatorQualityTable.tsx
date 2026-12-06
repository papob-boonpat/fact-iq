import type { OperatorQualityRow } from '@/shared/api/types';
import { formatPct } from '@/shared/lib/format';
import { StatusPill } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';

const COLUMNS: Column<OperatorQualityRow>[] = [
  { key: 'name', header: 'พนักงาน', className: 'font-medium', render: (q) => q.name },
  {
    key: 'sku',
    header: 'สินค้า / เครื่อง',
    className: 'text-ink-2',
    render: (q) => [q.sku, q.process, q.machine].filter(Boolean).join(' · ') || '-',
  },
  {
    key: 'solo',
    header: '(ก) เฉพาะ Lot ที่ทำคนเดียว',
    align: 'right',
    render: (q) =>
      q.solo_quality_pct === null ? (
        <span className="text-[13px] text-muted">ไม่มี Lot คนเดียวที่มีผล QC</span>
      ) : (
        <span className="font-semibold">{`${formatPct(q.solo_quality_pct)} (${q.solo_lot_count} Lot)`}</span>
      ),
  },
  {
    key: 'estimate',
    header: '(ข) แบ่งตามสัดส่วนชิ้น — ประมาณการ',
    align: 'right',
    className: 'text-ink-2',
    render: (q) =>
      q.est_quality_pct === null ? '-' : `${formatPct(q.est_quality_pct)} (${q.shared_lot_count} Lot ร่วม)`,
  },
];

export function OperatorQualityTable({ rows }: { rows: OperatorQualityRow[] }) {
  return (
    <Card className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <CardTitle code="U04">คุณภาพรายคน — 2 วิธีที่รอเลือก</CardTitle>
        <StatusPill tone="amber">รอผู้บริหารเลือกวิธี</StatusPill>
      </div>
      <DataTable columns={COLUMNS} rows={rows} rowKey={(q) => q.row_key} />
    </Card>
  );
}
