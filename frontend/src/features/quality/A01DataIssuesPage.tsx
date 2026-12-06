import { useState } from 'react';
import { Download, RefreshCw } from 'lucide-react';
import { endpoints } from '@/shared/api/endpoints';
import type { A01IssuesResponse, DataIssueRow, IssueFilter, IssueSummaryCard, IssueType } from '@/shared/api/types';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { cn } from '@/shared/lib/cn';
import { saveBlob } from '@/shared/lib/download';
import { StatusPill, type PillTone } from '@/shared/ui/Badge';
import { Card, CardTitle, ToggleCard } from '@/shared/ui/Card';
import { DataTable, type Column } from '@/shared/ui/DataTable';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { buildIssuesCsv } from './issuesCsv';

const ISSUE_TONES: Record<IssueType, PillTone> = {
  NO_MC: 'red',
  NO_QTY_NOTE: 'amber',
  NO_OUT_TIME: 'amber',
  OVERLAP_MC: 'red',
  DUP_JOB: 'neutral',
};

const DOTS: Record<IssueFilter, string> = {
  ALL: 'bg-brand',
  NO_MC: 'bg-bad',
  NO_QTY_NOTE: 'bg-warn',
  NO_OUT_TIME: 'bg-warn',
  OVERLAP_MC: 'bg-bad',
  DUP_JOB: 'bg-muted',
};

function columns(summaries: IssueSummaryCard[]): Column<DataIssueRow>[] {
  const labels = new Map(summaries.map((s) => [s.issue_type, s.label]));
  return [
    {
      key: 'type',
      header: 'ประเด็น',
      render: (r) => (
        <StatusPill tone={ISSUE_TONES[r.issue_type]}>{labels.get(r.issue_type) ?? r.issue_type}</StatusPill>
      ),
    },
    { key: 'erp', header: 'erp_row_id', className: 'whitespace-nowrap font-mono text-[13px] text-ink-2', render: (r) => r.erp_row_id },
    { key: 'lot', header: 'Lot', className: 'whitespace-nowrap font-mono text-[13px] text-brand', render: (r) => r.lot },
    { key: 'machine', header: 'เครื่อง', className: 'whitespace-nowrap font-mono text-[13px] text-ink-2', render: (r) => r.machine },
    { key: 'operator', header: 'พนักงาน', className: 'whitespace-nowrap', render: (r) => r.operator },
    { key: 'started', header: 'เริ่ม', className: 'whitespace-nowrap text-ink-2', render: (r) => r.started_at },
    { key: 'detail', header: 'รายละเอียด', className: 'text-ink-3', render: (r) => r.detail },
  ];
}

export function A01DataIssuesPage() {
  const [filter, setFilter] = useState<IssueFilter>('ALL');
  const query = useApiQuery(endpoints.dataIssues(filter));

  return (
    <QueryBoundary query={query} label="A01">
      {(data) => (
        <IssuesContent data={data} filter={filter} onFilterChange={setFilter} isLoading={query.isLoading} />
      )}
    </QueryBoundary>
  );
}

function IssuesContent({
  data,
  filter,
  onFilterChange,
  isLoading,
}: {
  data: A01IssuesResponse;
  filter: IssueFilter;
  onFilterChange: (filter: IssueFilter) => void;
  isLoading: boolean;
}) {
  const exportCsv = () =>
    saveBlob(buildIssuesCsv(data.rows), `factiq_a01_issues_${filter.toLowerCase()}.csv`);

  // Sessions are fetched per target machine, so a row without a machine code never
  // reaches this list: the card would always read zero and is left out.
  const cards = data.summaries.filter((s) => s.issue_type !== 'NO_MC');
  const current = data.summaries.find((s) => s.issue_type === filter);

  return (
    <div className="space-y-6">
      <PageHeader
        audience="แอดมิน · ผู้ประสานงาน"
        code="A01"
        title="หลังบ้าน — ข้อมูลที่ต้องแก้"
        actions={
          <span className="inline-flex items-center gap-2 rounded-[10px] border border-line bg-surface px-3 py-2 text-[13px] text-ink-3">
            <RefreshCw className="h-4 w-4 shrink-0 text-ok-ink" />
            แก้ใน Today ERP แล้วระบบซิงก์ใหม่วันละ 3 รอบ (06:30 / 14:30 / 22:30) โดยไม่นับซ้ำ
          </span>
        }
      />

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
        {cards.map((summary) => (
          <ToggleCard
            key={summary.issue_type}
            selected={filter === summary.issue_type}
            onSelect={() => onFilterChange(summary.issue_type)}
          >
            <span className="flex items-center gap-2">
              <span aria-hidden="true" className={cn('h-2 w-2 rounded-full', DOTS[summary.issue_type])} />
              <span className="text-[28px] font-bold leading-tight">{summary.count}</span>
            </span>
            <span className="mt-1 block text-[13px] text-ink-3">{summary.label}</span>
          </ToggleCard>
        ))}
      </div>

      <Card className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-baseline gap-3">
            <CardTitle>รายการ</CardTitle>
            {current && (
              <span className="text-[13px] text-muted">
                {current.label} ({current.count})
              </span>
            )}
          </div>
          <button
            type="button"
            onClick={exportCsv}
            disabled={isLoading}
            className="inline-flex h-10 items-center gap-2 rounded-[10px] border border-line-input bg-canvas px-3.5 text-[13px] text-ink transition hover:border-brand disabled:cursor-wait disabled:opacity-50"
          >
            <Download className="h-4 w-4" />
            ส่งรายการให้ทีมแก้ (CSV)
          </button>
        </div>
        <DataTable columns={columns(data.summaries)} rows={data.rows} rowKey={(r) => r.id} />
        <span className="text-[13px] text-muted">แสดงตัวอย่าง {data.rows.length} รายการ</span>
      </Card>
    </div>
  );
}
