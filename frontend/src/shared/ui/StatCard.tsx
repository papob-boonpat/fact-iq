import type { ReactNode } from 'react';
import type { KPICard } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { SourceBadge } from './Badge';
import { Card } from './Card';

interface StatCardProps {
  label: ReactNode;
  value: ReactNode;
  note: ReactNode;
  badge?: ReactNode;
  /** Draws a bar under the value, filled to this percentage. */
  progress?: { percent: number; className: string };
  className?: string;
  valueClassName?: string;
}

export function StatCard({ label, value, note, badge, progress, className, valueClassName }: StatCardProps) {
  return (
    <Card className={cn('flex flex-col gap-2.5 p-5', className)}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-semibold text-ink-2">{label}</span>
        {badge}
      </div>
      <div className={cn('text-3xl font-bold tracking-tight text-ink', valueClassName)}>{value}</div>
      {progress && (
        <div aria-hidden="true" className="h-1.5 rounded-full bg-line">
          <div
            className={cn('h-full rounded-full', progress.className)}
            style={{ width: `${Math.min(100, Math.max(0, progress.percent))}%` }}
          />
        </div>
      )}
      <div className="text-xs text-muted">{note}</div>
    </Card>
  );
}

/** A StatCard rendered straight from an API KPI. Only non-real data is flagged. */
export function KpiStatCard({
  kpi,
  badge,
  ...props
}: { kpi: KPICard } & Pick<StatCardProps, 'badge' | 'progress' | 'className' | 'valueClassName'>) {
  return (
    <StatCard
      label={kpi.label}
      value={kpi.value}
      note={kpi.note}
      badge={badge ?? (kpi.data_source !== 'จริง' && <SourceBadge source={kpi.data_source} />)}
      {...props}
    />
  );
}
