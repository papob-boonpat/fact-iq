import type { MonthlySummary } from '@/shared/api/types';
import { formatNumber, formatPct } from '@/shared/lib/format';
import { StatusPill } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';

const COLUMNS: Column<MonthlySummary>[] = [
  { key: 'month', header: 'เดือน', className: 'font-medium', render: (m) => m.month_label },
  { key: 'days', header: 'วัน', align: 'right', className: 'text-ink-2', render: (m) => m.work_days },
  { key: 'qty', header: 'ชิ้น', align: 'right', className: 'text-ink-2', render: (m) => formatNumber(m.qty) },
  { key: 'a', header: 'A', align: 'right', className: 'text-ink-2', render: (m) => formatPct(m.a) },
  { key: 'p', header: 'P', align: 'right', className: 'text-ink-2', render: (m) => formatPct(m.p) },
  { key: 'q', header: 'Q', align: 'right', className: 'text-ink-2', render: (m) => formatPct(m.q) },
  { key: 'oee', header: 'OEE', align: 'right', className: 'font-bold', render: (m) => formatPct(m.oee) },
  {
    key: 'status',
    header: 'สถานะ QC',
    render: (m) => <StatusPill tone={m.pending_days > 0 ? 'amber' : 'green'}>{m.q_status}</StatusPill>,
  },
];

export function MonthlySummaryTable({ rows }: { rows: MonthlySummary[] }) {
  return (
    <Card className="flex flex-col gap-4">
      <CardTitle>สรุปรายเดือน</CardTitle>
      <DataTable columns={COLUMNS} rows={rows} rowKey={(m) => m.month} />
    </Card>
  );
}
