/** Recharts needs literal colours; these mirror the tokens in index.css. */
export const CHART_COLORS = {
  grid: '#eceff3',
  baseline: '#d7dee8',
  axis: '#6b7280',
  data: '#0284c7',
  dataSoft: '#a8c6e8',
  green: '#16a34a',
  amber: '#d97706',
} as const;

export const TOOLTIP_PROPS = {
  cursor: { fill: 'rgba(0, 69, 131, 0.05)' },
  contentStyle: {
    backgroundColor: '#ffffff',
    border: '1px solid #e3e8ef',
    borderRadius: '10px',
    boxShadow: '0 8px 24px rgba(15, 23, 42, 0.12)',
    fontSize: '12px',
  },
};

export const GRID_PROPS = { stroke: CHART_COLORS.grid };

export const AXIS_PROPS = { tickLine: false, fontSize: 11, tick: { fill: CHART_COLORS.axis } };
