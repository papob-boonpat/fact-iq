import { useState } from 'react';
import { PILOT } from '@/shared/config/pilot';
import { endpoints } from '@/shared/api/endpoints';
import type { KPICard, M01OverviewResponse } from '@/shared/api/types';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { StatusPill, type PillTone } from '@/shared/ui/Badge';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { KpiStatCard } from '@/shared/ui/StatCard';
import { DailyOeeChart } from './components/DailyOeeChart';
import { MonthlySummaryTable } from './components/MonthlySummaryTable';
import { QuickPreviews } from './components/QuickPreviews';

function badgeTone(badge: string): PillTone {
  if (badge.includes('รอ QC')) return 'amber';
  if (badge.includes('ข้อมูลครบ')) return 'green';
  return 'neutral';
}

const KPI_BARS: Record<string, string> = { oee: 'bg-brand', a: 'bg-data', p: 'bg-data', q: 'bg-ok' };

/** A bar for the percentage KPIs; counts and missing values get none. */
function kpiProgress({ key, value }: KPICard) {
  const percent = Number.parseFloat(value);
  const className = KPI_BARS[key];
  return className && !Number.isNaN(percent) ? { percent, className } : undefined;
}

export function M01OverviewPage() {
  const [month, setMonth] = useState<string>(PILOT.defaults.overviewMonth);
  const query = useApiQuery(endpoints.overview(month));

  return (
    <QueryBoundary query={query} label="M01">
      {(data) => <OverviewContent data={data} month={month} onMonthChange={setMonth} />}
    </QueryBoundary>
  );
}

function OverviewContent({
  data,
  month,
  onMonthChange,
}: {
  data: M01OverviewResponse;
  month: string;
  onMonthChange: (month: string) => void;
}) {
  return (
    <div className="space-y-6">
      <PageHeader
        audience="ผู้บริหาร · หัวหน้างาน"
        code="M01"
        title={`ภาพรวม OEE ${data.machine.name} (${data.machine.code})`}
        actions={
          <div className="flex flex-wrap gap-2">
            {data.status_badges.map((badge) => (
              <StatusPill key={badge} tone={badgeTone(badge)} dot className="py-1.5 font-medium">
                {badge}
              </StatusPill>
            ))}
          </div>
        }
      />

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-5">
        <KpiStatCard
          kpi={data.hero_oee}
          className="border-[#bfd6ec]"
          valueClassName="text-4xl"
          progress={kpiProgress(data.hero_oee)}
        />
        {data.kpis.map((kpi) => (
          <KpiStatCard key={kpi.key} kpi={kpi} valueClassName="text-4xl" progress={kpiProgress(kpi)} />
        ))}
      </div>

      <DailyOeeChart
        days={data.daily_bars}
        months={data.monthly_table}
        month={month}
        onMonthChange={onMonthChange}
      />
      <MonthlySummaryTable rows={data.monthly_table} />
      <QuickPreviews previews={data.quick_previews} />
    </div>
  );
}
