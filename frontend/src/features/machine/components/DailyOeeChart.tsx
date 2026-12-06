import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis, type BarShapeProps } from 'recharts';
import type { ComputedDailyOEE, MonthlySummary, QCStatus } from '@/shared/api/types';
import { AXIS_PROPS, CHART_COLORS, GRID_PROPS, TOOLTIP_PROPS } from '@/shared/charts/chartTheme';
import { formatPct } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';
import { Legend } from '@/shared/ui/Legend';
import { Select } from '@/shared/ui/Select';

const LEGEND = [
  { label: 'A × P (ยังไม่รวมคุณภาพ)', swatch: 'bg-data-soft' },
  { label: 'OEE เต็ม (มีผล QC ครบ)', swatch: 'bg-data' },
  { label: 'รอผล QC (แสดงเฉพาะ A × P)', swatch: 'border-[1.5px] border-dashed border-warn bg-data-soft' },
];

interface DayBar {
  day: string;
  date: string;
  /** Bar height: full OEE when it exists, otherwise A × P. */
  value: number;
  oee: number | null;
  oee_ap: number | null;
  q_status: QCStatus;
}

/** A bar with rounded top corners; days waiting for QC get a dashed outline. */
function DayShape({ x, y, width, height, payload }: BarShapeProps) {
  if (!(height > 0) || !(width > 0)) return null;
  const { oee, q_status } = payload as DayBar;
  const r = Math.min(4, width / 2, height);
  const bottom = y + height;
  const outline = `M${x},${bottom}V${y + r}Q${x},${y} ${x + r},${y}H${x + width - r}Q${x + width},${y} ${x + width},${y + r}V${bottom}`;
  const pending = oee === null && q_status === 'รอผล QC';
  return (
    <path
      d={outline}
      fill={oee === null ? CHART_COLORS.dataSoft : CHART_COLORS.data}
      stroke={pending ? CHART_COLORS.amber : 'none'}
      strokeWidth={1.5}
      strokeDasharray="4 3"
    />
  );
}

function DayTooltip({ active, payload }: { active?: boolean; payload?: readonly { payload?: DayBar }[] }) {
  const row = payload?.[0]?.payload;
  if (!active || !row) return null;
  return (
    <div style={TOOLTIP_PROPS.contentStyle} className="px-3 py-2">
      <div className="font-semibold text-ink">
        {row.date} ({row.q_status})
      </div>
      <div className="text-ink-3">A × P: {formatPct(row.oee_ap)}</div>
      <div className="text-ink-3">OEE เต็ม: {row.oee === null ? 'ยังไม่มี' : formatPct(row.oee)}</div>
    </div>
  );
}

interface DailyOeeChartProps {
  days: ComputedDailyOEE[];
  months: MonthlySummary[];
  month: string;
  onMonthChange: (month: string) => void;
}

export function DailyOeeChart({ days, months, month, onMonthChange }: DailyOeeChartProps) {
  const chartData: DayBar[] = days.map((d) => ({
    day: d.date.slice(8),
    date: d.date,
    value: d.oee ?? d.oee_ap ?? 0,
    oee: d.oee,
    oee_ap: d.oee_ap,
    q_status: d.q_status,
  }));

  return (
    <Card className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <CardTitle>OEE รายวัน</CardTitle>
          <p className="text-[13px] text-muted">วันที่ยังไม่มีผล QC แสดงเฉพาะ A × P และติดป้าย “รอผล QC”</p>
        </div>
        <div className="flex flex-wrap items-center gap-4">
          <Legend items={LEGEND} />
          <div className="flex items-center gap-2 text-[13px] text-muted">
            <label htmlFor="overview-month">เดือน</label>
            <Select
              id="overview-month"
              options={months.map((m) => ({ value: m.month, label: m.month_label }))}
              value={month}
              onValueChange={onMonthChange}
            />
          </div>
        </div>
      </div>

      <div className="h-[272px] w-full">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={chartData} margin={{ top: 8, right: 0, left: -12, bottom: 0 }} barCategoryGap={3}>
            <CartesianGrid {...GRID_PROPS} vertical={false} />
            <XAxis dataKey="day" {...AXIS_PROPS} axisLine={{ stroke: CHART_COLORS.baseline }} />
            <YAxis
              {...AXIS_PROPS}
              axisLine={false}
              domain={[0, 100]}
              ticks={[0, 25, 50, 75, 100]}
              tickFormatter={(v) => `${v}%`}
            />
            <Tooltip cursor={TOOLTIP_PROPS.cursor} content={<DayTooltip />} />
            <Bar dataKey="value" shape={DayShape} maxBarSize={48} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </Card>
  );
}
