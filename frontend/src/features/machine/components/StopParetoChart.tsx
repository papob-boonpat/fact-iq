import type { ParetoReason } from '@/shared/api/types';
import { BarList } from '@/shared/charts/BarList';
import { formatNumber } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';

export function StopParetoChart({ reasons, totalStopMin }: { reasons: ParetoReason[]; totalStopMin: number }) {
  const share = (minutes: number) => (totalStopMin > 0 ? Math.round((minutes / totalStopMin) * 100) : 0);

  return (
    <Card className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-col gap-1">
        <CardTitle>เหตุหยุดเครื่องทั้งช่วง (Pareto)</CardTitle>
        <p className="text-xs text-muted">รวม {formatNumber(totalStopMin)} นาที · เรียงจากมากไปน้อย</p>
      </div>
      <BarList
        items={reasons.map((r) => ({
          key: r.reason,
          label: r.reason,
          value: r.minutes,
          display: `${formatNumber(r.minutes)} น. · ${share(r.minutes)}%`,
          barClassName: 'bg-bad',
        }))}
        max={Math.max(0, ...reasons.map((r) => r.minutes))}
        valueWidth="7.5rem"
      />
      <p className="border-t border-line pt-2 text-xs text-muted">
        เหตุ “ตั้งเครื่อง/ลับมีด” มาจากหมายเหตุ ERP จริง · เหตุอื่นจำลอง
      </p>
    </Card>
  );
}
