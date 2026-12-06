import type { ReportColumn } from '@/shared/api/types';
import { StatusPill, type PillTone } from '@/shared/ui/Badge';
import { DataTable, type Column } from '@/shared/ui/DataTable';

/** Emphasis by column name; other columns use the table's default. */
const COLUMN_CLASS: Record<string, string> = {
  date: 'whitespace-nowrap text-ink',
  prod_date: 'whitespace-nowrap',
  operator_id: 'whitespace-nowrap',
  sku: 'whitespace-nowrap',
  qc_recorded: 'whitespace-nowrap',
  started_at: 'whitespace-nowrap',
  time_range: 'whitespace-nowrap',
  mc_code: 'whitespace-nowrap text-ink',
  machine: 'whitespace-nowrap',
  lot: 'whitespace-nowrap text-brand',
  name: 'font-sans whitespace-nowrap text-ink',
  operator: 'font-sans whitespace-nowrap text-ink',
  note: 'font-sans',
  detail: 'font-sans min-w-64',
  main_symptom: 'font-sans',
};

/** Columns shown as a coloured pill. */
const STATUS_COLUMNS = new Set(['q_status', 'status']);

const STATUS_TONE: Record<string, PillTone> = {
  'มีผล QC': 'green',
  'รอผล QC': 'amber',
};

interface PreviewRow {
  index: number;
  cells: string[];
}

function toColumn({ name, numeric }: ReportColumn, position: number): Column<PreviewRow> {
  return {
    key: name,
    header: name,
    align: numeric ? 'right' : undefined,
    className: STATUS_COLUMNS.has(name) ? 'font-sans whitespace-nowrap' : COLUMN_CLASS[name],
    render: ({ cells }) => {
      const value = cells[position];
      if (!value) return '-';
      if (!STATUS_COLUMNS.has(name)) return value;
      return <StatusPill tone={STATUS_TONE[value] ?? 'neutral'}>{value}</StatusPill>;
    },
  };
}

/** Shows a report as the server tabulated it, with the CSV field names as headers. */
export function ReportPreviewTable({ columns, rows }: { columns: ReportColumn[]; rows: string[][] }) {
  return (
    <DataTable
      columns={columns.map(toColumn)}
      rows={rows.map((cells, index) => ({ index, cells }))}
      rowKey={(row) => row.index}
      className="font-mono text-[13px]"
      headClassName="bg-inset"
      bodyClassName="border-b-0 text-ink-2"
    />
  );
}
