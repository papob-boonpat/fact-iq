import type { OperatorMetric } from '@/shared/api/types';
import { BarList } from '@/shared/charts/BarList';
import { formatPct } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';
import { standardBand, type StandardBand } from '../standard';

const STANDARD = 100;
const STANDARD_SCALE = 120;

const BAND_STYLES: Record<StandardBand, { bar: string; value: string }> = {
  met: { bar: 'bg-ok', value: 'text-ok-ink' },
  close: { bar: 'bg-data', value: 'text-ink' },
  low: { bar: 'bg-bad', value: 'text-bad-ink' },
};

export function OperatorCharts({ operators }: { operators: OperatorMetric[] }) {
  const maxRate = Math.max(0, ...operators.map((op) => op.pieces_per_min ?? 0));

  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
      <Card className="flex flex-col gap-4">
        <CardTitle code="U02">ชิ้นต่อนาที</CardTitle>
        <BarList
          items={operators.map((op) => ({
            key: op.operator_id,
            label: op.name,
            value: op.pieces_per_min,
            display: op.pieces_per_min?.toFixed(2) ?? '—',
            valueClassName: 'font-semibold text-ink',
          }))}
          max={maxRate * 1.02}
        />
      </Card>

      <Card className="flex flex-col gap-4">
        <CardTitle code="U03">เทียบมาตรฐาน (%)</CardTitle>
        <BarList
          items={operators.map((op) => {
            const style = op.std_pct === null ? undefined : BAND_STYLES[standardBand(op.std_pct)];
            return {
              key: op.operator_id,
              label: op.name,
              value: op.std_pct,
              display: formatPct(op.std_pct),
              barClassName: style?.bar,
              valueClassName: `font-semibold ${style?.value ?? ''}`,
            };
          })}
          max={STANDARD_SCALE}
          marker={STANDARD}
        />
        <p className="flex items-center gap-2 text-xs text-muted">
          <span aria-hidden="true" className="h-3 border-l-2 border-dashed border-warn" />
          เส้นประ = มาตรฐาน {STANDARD}% · สเกลเต็ม {STANDARD_SCALE}%
        </p>
      </Card>
    </div>
  );
}
