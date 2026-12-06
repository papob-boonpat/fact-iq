import { Bar, BarChart, CartesianGrid, LabelList, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import type { M03MonthlyRow } from '@/shared/api/types';
import { AXIS_PROPS, CHART_COLORS, GRID_PROPS, TOOLTIP_PROPS } from '@/shared/charts/chartTheme';
import { formatPct } from '@/shared/lib/format';
import { Card, CardTitle } from '@/shared/ui/Card';
import { Legend } from '@/shared/ui/Legend';

const BAR_GAP = 4;

const LEGEND = [
  { label: 'นาทีที่ลงใน ERP', swatch: 'bg-data' },
  { label: 'นาทีเครื่องเดิน (จำลอง)', swatch: 'bg-ok' },
  { label: '% ส่วนต่าง', swatch: 'hidden', className: 'font-semibold text-warn-ink' },
];

/** Centres the gap percentage above the pair of bars, from the ERP bar's box. */
function GapLabel({ x, y, width, value }: { x?: number | string; y?: number | string; width?: number | string; value?: unknown }) {
  return (
    <text
      x={Number(x) + Number(width) + BAR_GAP / 2}
      y={Number(y) - 8}
      textAnchor="middle"
      fontSize={12}
      fontWeight={700}
      fill={CHART_COLORS.amber}
    >
      {formatPct(Number(value))}
    </text>
  );
}

export function ComparisonChart({ rows }: { rows: M03MonthlyRow[] }) {
  return (
    <Card className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <CardTitle>เปรียบเทียบรายเดือน</CardTitle>
        <Legend items={LEGEND} />
      </div>

      <div className="h-80 w-full">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={rows} margin={{ top: 24, right: 0, left: 0, bottom: 0 }} barGap={BAR_GAP} barCategoryGap={10}>
            <CartesianGrid {...GRID_PROPS} vertical={false} />
            <XAxis dataKey="short_label" {...AXIS_PROPS} fontSize={12} axisLine={{ stroke: CHART_COLORS.baseline }} />
            <YAxis hide />
            <Tooltip
              {...TOOLTIP_PROPS}
              formatter={(val, name) => [
                `${Number(val).toLocaleString()} นาที`,
                name === 'erp_min' ? 'นาทีใน ERP' : 'นาทีเครื่องเดิน',
              ]}
            />
            <Bar dataKey="erp_min" name="erp_min" fill={CHART_COLORS.data} radius={[4, 4, 0, 0]}>
              <LabelList dataKey="diff_pct" content={GapLabel} />
            </Bar>
            <Bar dataKey="run_min" name="run_min" fill={CHART_COLORS.green} radius={[4, 4, 0, 0]} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </Card>
  );
}
