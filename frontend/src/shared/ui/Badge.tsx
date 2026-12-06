import type { ReactNode } from 'react';
import type { DataSource } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';

const PILL_TONES = {
  green: 'bg-ok/12 text-ok-ink',
  amber: 'bg-warn/12 text-warn-ink',
  red: 'bg-bad/10 text-bad-ink',
  brand: 'bg-brand/8 text-brand-dark',
  neutral: 'bg-muted/12 text-ink-3',
};

export type PillTone = keyof typeof PILL_TONES;

const DOTS: Record<PillTone, string> = {
  green: 'bg-ok',
  amber: 'bg-warn',
  red: 'bg-bad',
  brand: 'bg-brand',
  neutral: 'bg-muted',
};

export function StatusPill({
  children,
  tone = 'neutral',
  dot = false,
  className,
}: {
  children: ReactNode;
  tone?: PillTone;
  dot?: boolean;
  className?: string;
}) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-1 text-xs font-semibold',
        PILL_TONES[tone],
        className,
      )}
    >
      {dot && <span aria-hidden="true" className={cn('h-1.5 w-1.5 rounded-full', DOTS[tone])} />}
      {children}
    </span>
  );
}

const SOURCE_TONES: Record<DataSource, PillTone> = {
  'จริง': 'green',
  'จำลอง': 'amber',
  'สมมติ': 'brand',
};

export function SourceBadge({ source }: { source: DataSource }) {
  return (
    <StatusPill tone={SOURCE_TONES[source] ?? 'neutral'} className="px-2 py-0.5 text-[11px] font-medium">
      {source}
    </StatusPill>
  );
}
