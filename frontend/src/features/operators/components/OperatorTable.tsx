import { useState } from 'react';
import {
  createColumnHelper,
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type SortingState,
} from '@tanstack/react-table';
import type { OperatorMetric } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { formatNumber, formatPct } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';
import { Legend } from '@/shared/ui/Legend';
import { standardBand, type StandardBand } from '../standard';

const BAND_CLASS: Record<StandardBand, string> = {
  met: 'text-ok-ink',
  close: 'text-ink',
  low: 'text-bad-ink',
};

const column = createColumnHelper<OperatorMetric>();

const COLUMNS = [
  column.accessor('name', {
    header: 'พนักงาน',
    cell: (info) => (
      <>
        <span className="font-semibold">{info.getValue()}</span>{' '}
        <span className="text-xs text-muted">{info.row.original.operator_id}</span>
      </>
    ),
  }),
  column.accessor('rounds', { header: 'รอบ' }),
  column.accessor('hours', { header: 'ชั่วโมง', cell: (info) => info.getValue().toFixed(1) }),
  column.accessor('qty', { header: 'ชิ้น', cell: (info) => formatNumber(info.getValue()) }),
  column.accessor('pieces_per_min', {
    header: 'ชิ้น/นาที',
    cell: (info) => info.getValue()?.toFixed(2) ?? '-',
  }),
  column.accessor('std_pct', {
    header: 'เทียบมาตรฐาน',
    cell: (info) => {
      const value = info.getValue();
      if (value === null) return '-';
      return (
        <span className={cn('font-semibold', BAND_CLASS[standardBand(value)])}>{formatPct(value)}</span>
      );
    },
  }),
  column.accessor('lots', { header: 'Lot' }),
  column.accessor('machine', {
    header: 'เครื่อง',
    cell: (info) => <span className="font-mono text-xs text-ink-3">{info.getValue()}</span>,
  }),
];

/** Text columns; every other column holds figures and is right-aligned. */
const LEFT_ALIGNED = new Set(['name', 'machine']);

const ARIA_SORT = { asc: 'ascending', desc: 'descending' } as const;

export function OperatorTable({ operators }: { operators: OperatorMetric[] }) {
  const [sorting, setSorting] = useState<SortingState>([]);
  // oxlint-disable-next-line react/incompatible-library -- TanStack Table is safe without the React Compiler.
  const table = useReactTable({
    data: operators,
    columns: COLUMNS,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  return (
    <Card className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <CardTitle code="U01">ภาพรวมรายคน</CardTitle>
        <Legend
          items={[
            { label: '≥ 100% มาตรฐาน', swatch: 'rounded-full bg-ok' },
            { label: '< 80% มาตรฐาน', swatch: 'rounded-full bg-bad' },
          ]}
        />
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-right text-sm">
          <thead>
            {table.getHeaderGroups().map((group) => (
              <tr key={group.id} className="border-b border-line text-xs text-muted">
                {group.headers.map((header) => {
                  const sorted = header.column.getIsSorted();
                  return (
                    <th
                      key={header.id}
                      scope="col"
                      aria-sort={sorted ? ARIA_SORT[sorted] : 'none'}
                      className={cn('px-3 py-2.5', LEFT_ALIGNED.has(header.column.id) && 'text-left')}
                    >
                      <button
                        type="button"
                        onClick={header.column.getToggleSortingHandler()}
                        className="cursor-pointer select-none font-medium hover:text-ink"
                      >
                        {flexRender(header.column.columnDef.header, header.getContext())}
                        {sorted && <span aria-hidden="true">{sorted === 'asc' ? ' ↑' : ' ↓'}</span>}
                      </button>
                    </th>
                  );
                })}
              </tr>
            ))}
          </thead>
          <tbody className="divide-y divide-line-soft border-b border-line-soft text-ink-2">
            {table.getRowModel().rows.map((row) => (
              <tr key={row.id} className="hover:bg-canvas/60">
                {row.getVisibleCells().map((cell) => (
                  <td
                    key={cell.id}
                    className={cn('p-3', LEFT_ALIGNED.has(cell.column.id) && 'text-left text-ink')}
                  >
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="text-xs text-muted">เทียบเฉพาะงานที่มีเวลามาตรฐาน (สินค้า × เครื่องเดียวกัน) · แสดงผลตามสิทธิ์ PDPA</p>
    </Card>
  );
}
