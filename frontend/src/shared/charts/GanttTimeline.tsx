import { useState } from 'react';
import type { GanttSegment } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { Legend } from '@/shared/ui/Legend';

const MIN_START = 360; // 06:00
const MIN_END = 1320; // 22:00
const TOTAL_SPAN = MIN_END - MIN_START;

const TICKS = ['6:00', '8:00', '10:00', '12:00', '14:00', '16:00', '18:00', '20:00', '22:00'];

type State = GanttSegment['state'];

const STATE_COLORS: Record<State, string> = {
  RUN: 'bg-ok',
  STOP: 'bg-bad',
  REST: 'bg-idle',
  ERP: 'rounded-[3px] border border-data bg-data/15',
};

const STATE_LABEL: Record<State, string> = {
  RUN: 'เดิน',
  STOP: 'หยุด',
  REST: 'พัก / ไม่ทราบสถานะ',
  ERP: 'รอบสแกน ERP',
};

const LEGEND = [
  { label: 'เดิน', swatch: 'bg-ok' },
  { label: 'หยุด', swatch: 'bg-bad' },
  { label: 'พัก / ไม่ทราบสถานะ', swatch: 'bg-idle' },
  { label: 'ช่วงที่พนักงานสแกนเข้าเครื่อง (ERP จริง)', swatch: 'border border-data bg-data/15' },
];

function describe(segment: GanttSegment): string {
  return `${segment.start_str}–${segment.end_str} · ${STATE_LABEL[segment.state]} · ${segment.label}`;
}

/**
 * Places ERP scans on two alternating lanes so that neighbouring and
 * overlapping scans stay distinguishable.
 */
function scanLanes(segments: GanttSegment[]): number[] {
  const laneEnds = [0, 0];
  let previous = 1;
  return segments.map((segment) => {
    const preferred = 1 - previous;
    const other = 1 - preferred;
    const lane =
      segment.start_min >= laneEnds[preferred] || segment.start_min < laneEnds[other] ? preferred : other;
    laneEnds[lane] = Math.max(laneEnds[lane], segment.end_min);
    previous = lane;
    return lane;
  });
}

interface TrackProps {
  label: string;
  segments: GanttSegment[];
  compact: boolean;
  /** Draws the bars as ERP scans on two lanes. */
  scans?: boolean;
  /** Makes the bars focusable and reports the one being inspected. */
  onHover?: (segment: GanttSegment | null) => void;
}

function Track({ label, segments, compact, scans = false, onHover }: TrackProps) {
  const lanes = scans ? scanLanes(segments) : undefined;
  const barPosition = compact
    ? ['top-0.5 h-2', 'bottom-0.5 h-2']
    : ['top-1.5 h-3', 'bottom-1.5 h-3'];

  return (
    <div className="flex items-center gap-4">
      <div className="w-14 shrink-0 text-[13px] text-ink-2">{label}</div>
      <div
        className={cn(
          'relative flex-1 overflow-hidden rounded-md bg-inset bg-[linear-gradient(90deg,var(--color-line)_1px,transparent_1px)] bg-size-[12.5%_100%]',
          compact ? 'h-[22px]' : 'h-10',
        )}
      >
        {segments.map((segment, index) => {
          const start = Math.max(MIN_START, segment.start_min);
          const end = Math.min(MIN_END, segment.end_min);
          if (end <= start) return null;
          const props = {
            title: describe(segment),
            style: {
              left: `${((start - MIN_START) / TOTAL_SPAN) * 100}%`,
              width: `${((end - start) / TOTAL_SPAN) * 100}%`,
            },
            className: cn(
              'absolute transition-[filter]',
              lanes ? barPosition[lanes[index]] : compact ? 'inset-y-0' : 'inset-y-1.5',
              STATE_COLORS[segment.state],
              onHover && 'cursor-pointer hover:brightness-110 focus-visible:outline-2 focus-visible:outline-brand',
            ),
          };
          const key = `${segment.start_min}-${segment.end_min}-${segment.state}`;
          // Without a detail box (compact) the bars are decorative, which also
          // keeps buttons out of the preview card's link.
          if (!onHover) return <div key={key} {...props} />;
          return (
            <button
              key={key}
              type="button"
              aria-label={describe(segment)}
              onMouseEnter={() => onHover(segment)}
              onMouseLeave={() => onHover(null)}
              onFocus={() => onHover(segment)}
              onBlur={() => onHover(null)}
              {...props}
            />
          );
        })}
      </div>
    </div>
  );
}

export function GanttLegend() {
  return <Legend items={LEGEND} />;
}

interface GanttTimelineProps {
  machineRow: GanttSegment[];
  erpRow?: GanttSegment[];
  compact?: boolean;
}

export function GanttTimeline({ machineRow, erpRow, compact = false }: GanttTimelineProps) {
  const [hovered, setHovered] = useState<GanttSegment | null>(null);
  const onHover = compact ? undefined : setHovered;

  return (
    <div className={compact ? 'space-y-2' : 'space-y-2.5'}>
      <Track label="เครื่อง" segments={machineRow} compact={compact} onHover={onHover} />
      {erpRow && <Track label="ERP" segments={erpRow} compact={compact} scans onHover={onHover} />}
      <div className="flex items-center gap-4">
        <div className="w-14 shrink-0" />
        <div className="flex flex-1 justify-between text-xs text-muted">
          {TICKS.map((tick) => (
            <span key={tick}>{tick}</span>
          ))}
        </div>
      </div>
      {!compact && (
        <div className="truncate pl-[4.5rem] text-xs">
          {hovered ? (
            <span className="text-ink">{describe(hovered)}</span>
          ) : (
            <span className="text-muted">วางเมาส์บนแถบเวลาเพื่อดูรายละเอียด</span>
          )}
        </div>
      )}
    </div>
  );
}
