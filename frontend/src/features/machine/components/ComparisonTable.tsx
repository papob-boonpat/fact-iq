import type { M03MonthlyRow } from '@/shared/api/types';
import { formatNumber, formatPct } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';

/** The gap that fills the inline bar, unless a month exceeds it. */
const GAP_SCALE = 30;

function columns(scale: number): Column<M03MonthlyRow>[] {
  return [
    { key: 'month', header: 'เดือน', className: 'font-medium', render: (m) => m.month_label },
    { key: 'erp', header: 'นาทีใน ERP', align: 'right', className: 'text-ink-2', render: (m) => formatNumber(m.erp_min) },
    { key: 'run', header: 'นาทีเครื่องเดิน', align: 'right', className: 'text-ink-2', render: (m) => formatNumber(m.run_min) },
    { key: 'lost', header: 'นาทีที่หายไป', align: 'right', className: 'text-ink-2', render: (m) => formatNumber(m.lost_min) },
    {
      key: 'diff',
      header: 'ส่วนต่าง (%)',
      align: 'right',
      className: 'w-64',
      render: (m) => (
        <div className="flex items-center justify-end gap-3">
          <div aria-hidden="true" className="h-2 max-w-40 flex-1 rounded-full bg-inset">
            <div
              className="h-full rounded-full bg-warn"
              style={{ width: `${Math.min(100, Math.max(0, (m.diff_pct / scale) * 100))}%` }}
            />
          </div>
          <span className="w-14 font-bold text-warn-ink">{formatPct(m.diff_pct)}</span>
        </div>
      ),
    },
  ];
}

export function ComparisonTable({ rows }: { rows: M03MonthlyRow[] }) {
  const scale = Math.max(GAP_SCALE, ...rows.map((m) => m.diff_pct));
  return (
    <Card className="flex flex-col gap-3">
      <CardTitle>ตารางเปรียบเทียบรายเดือน</CardTitle>
      <DataTable columns={columns(scale)} rows={rows} rowKey={(m) => m.month} />
    </Card>
  );
}
