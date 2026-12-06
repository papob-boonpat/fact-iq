import type { Key, ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

export interface Column<Row> {
  key: string;
  header: ReactNode;
  align?: 'right';
  className?: string;
  render: (row: Row) => ReactNode;
}

const DENSITY = {
  comfortable: { head: 'py-2.5 px-3', body: 'py-3 px-3' },
  compact: { head: 'py-2.5 px-2', body: 'py-3 px-2' },
};

interface DataTableProps<Row> {
  columns: Column<Row>[];
  rows: Row[];
  rowKey: (row: Row) => Key;
  density?: keyof typeof DENSITY;
  className?: string;
  headClassName?: string;
  bodyClassName?: string;
}

/** A read-only table. Use TanStack Table where sorting or paging is needed. */
export function DataTable<Row>({
  columns,
  rows,
  rowKey,
  density = 'comfortable',
  className,
  headClassName,
  bodyClassName,
}: DataTableProps<Row>) {
  const padding = DENSITY[density];
  const alignment = (column: Column<Row>) => column.align === 'right' && 'text-right';

  return (
    <div className="overflow-x-auto">
      <table className={cn('w-full text-left text-sm', className)}>
        <thead>
          <tr className={cn('border-b border-line text-xs text-muted', headClassName)}>
            {columns.map((column) => (
              <th key={column.key} scope="col" className={cn('font-medium', padding.head, alignment(column))}>
                {column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className={cn('divide-y divide-line-soft border-b border-line-soft text-ink', bodyClassName)}>
          {rows.map((row) => (
            <tr key={rowKey(row)} className="hover:bg-canvas/60">
              {columns.map((column) => (
                <td key={column.key} className={cn(padding.body, alignment(column), column.className)}>
                  {column.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
