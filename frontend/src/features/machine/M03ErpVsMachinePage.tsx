import type { ReactNode } from 'react';
import { Info } from 'lucide-react';
import { endpoints } from '@/shared/api/endpoints';
import type { M03ComparisonResponse } from '@/shared/api/types';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { formatNumber } from '@/shared/lib/format';
import { SourceBadge } from '@/shared/ui/Badge';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { StatCard } from '@/shared/ui/StatCard';
import { ComparisonChart } from './components/ComparisonChart';
import { ComparisonTable } from './components/ComparisonTable';

export function M03ErpVsMachinePage() {
  const query = useApiQuery(endpoints.comparison());

  return (
    <QueryBoundary query={query} label="M03">
      {(data) => <ComparisonContent data={data} />}
    </QueryBoundary>
  );
}

function SeriesLabel({ swatch, children }: { swatch: string; children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-2">
      <span aria-hidden="true" className={`h-2.5 w-2.5 rounded-[3px] ${swatch}`} />
      {children}
    </span>
  );
}

function ComparisonContent({ data }: { data: M03ComparisonResponse }) {
  return (
    <div className="space-y-6">
      <PageHeader
        audience="ผู้บริหาร · ฝ่ายวางแผน · หัวหน้างาน"
        code="M03"
        title="เวลาใน ERP เทียบเวลาเครื่องเดิน"
      />

      <div className="flex items-start gap-4 rounded-[14px] border border-brand/30 bg-brand/5 px-6 py-5">
        <Info className="mt-1 h-5 w-5 shrink-0 text-brand" />
        <p className="text-sm leading-7 text-ink-2">
          <strong className="font-semibold text-brand">ทำไมหน้านี้สำคัญ</strong> — ERP บอกว่าใช้เวลาเท่าไรต่องาน
          แต่ไม่รู้ว่าในเวลานั้นเครื่องเดินจริงกี่นาที ส่วนต่างคือ “เวลาที่หายไป” ซึ่งรวมทั้งช่วงข้อมูลขาดหายและเวลาเครื่องหยุดจริง{' '}
          <strong className="font-semibold text-brand">(ไม่ใช้ตัดสินความผิดพนักงานอัตโนมัติ)</strong>
        </p>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <StatCard
          label={<SeriesLabel swatch="bg-data">นาทีที่ลงใน ERP</SeriesLabel>}
          value={formatNumber(data.total_erp_min)}
          note="พ.ค. – ต.ค. 2026"
        />
        <StatCard
          label={<SeriesLabel swatch="bg-ok">นาทีเครื่องเดิน</SeriesLabel>}
          badge={<SourceBadge source="จำลอง" />}
          value={formatNumber(data.total_run_min)}
          note="จากสัญญาณกล่อง iSmart OEE"
        />
        <StatCard
          className="border-[#f3d29e]"
          label="เวลาที่หายไป"
          value={
            <>
              {formatNumber(data.total_lost_min)}{' '}
              <span className="text-base font-semibold">นาที · {data.total_diff_pct}%</span>
            </>
          }
          valueClassName="text-warn"
          note={data.peak_month}
        />
      </div>

      <ComparisonChart rows={data.monthly} />
      <ComparisonTable rows={data.monthly} />
    </div>
  );
}
