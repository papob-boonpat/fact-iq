import type { ERPScanRow } from '@/shared/api/types';
import { SourceBadge } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';

const COLUMNS: Column<ERPScanRow>[] = [
  { key: 'time', header: 'เวลา', className: 'whitespace-nowrap text-ink-2', render: (r) => r.time_range },
  { key: 'operator', header: 'พนักงาน', className: 'font-medium', render: (r) => r.operator },
  { key: 'lot', header: 'Lot', className: 'whitespace-nowrap font-mono text-[13px] text-brand', render: (r) => r.lot },
  { key: 'qty', header: 'ชิ้น', align: 'right', className: 'font-semibold', render: (r) => r.qty },
  { key: 'note', header: 'หมายเหตุ', className: 'leading-normal text-ink-3', render: (r) => r.note },
];

export function ErpScanTable({ rows }: { rows: ERPScanRow[] }) {
  return (
    <Card className="flex min-w-0 flex-col gap-4">
      <div className="flex items-center justify-between">
        <CardTitle>รอบสแกนของวันนี้ (ERP)</CardTitle>
        <SourceBadge source="จริง" />
      </div>
      <DataTable
        columns={COLUMNS}
        rows={rows}
        rowKey={(r) => `${r.lot} ${r.time_range}`}
        density="compact"
        bodyClassName="align-top [&_td]:align-top"
      />
      <p className="text-xs text-muted">ไม่นับเวลาหรือยอดซ้ำเมื่อ 2 คนลงเวลาบนเครื่องเดียวกัน</p>
    </Card>
  );
}
