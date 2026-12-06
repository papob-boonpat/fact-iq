import type { Key } from 'react';
import { cn } from '@/shared/lib/cn';

export interface BarListItem {
  key: Key;
  label: string;
  /** Null draws an empty track. */
  value: number | null;
  display: string;
  barClassName?: string;
  valueClassName?: string;
}

interface BarListProps {
  items: BarListItem[];
  /** The value that fills the track. */
  max: number;
  /** Draws a dashed line at this value on every track. */
  marker?: number;
  /** Width of the value column. */
  valueWidth?: string;
}

/** Horizontal bars as label / track / value rows. */
export function BarList({ items, max, marker, valueWidth = '3.5rem' }: BarListProps) {
  const percent = (value: number) => (max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0);

  return (
    <ul className="space-y-3">
      {items.map((item) => (
        <li
          key={item.key}
          title={`${item.label}: ${item.display}`}
          className="grid items-center gap-3 text-[13px]"
          style={{ gridTemplateColumns: `minmax(0, 10.5rem) minmax(0, 1fr) ${valueWidth}` }}
        >
          <span className="truncate text-ink-2">{item.label}</span>
          <div aria-hidden="true" className="relative h-2.5 rounded-full bg-inset">
            {item.value !== null && item.value > 0 && (
              <div
                className={cn('h-full min-w-1 rounded-full bg-data', item.barClassName)}
                style={{ width: `${percent(item.value)}%` }}
              />
            )}
            {marker !== undefined && (
              <div
                className="absolute -inset-y-1 border-l-2 border-dashed border-warn"
                style={{ left: `${percent(marker)}%` }}
              />
            )}
          </div>
          <span className={cn('whitespace-nowrap text-right text-ink-3', item.valueClassName)}>
            {item.display}
          </span>
        </li>
      ))}
    </ul>
  );
}
