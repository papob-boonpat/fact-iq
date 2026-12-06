import { cn } from '@/shared/lib/cn';

export interface LegendItem {
  label: string;
  swatch: string;
  className?: string;
}

export function Legend({ items, className }: { items: LegendItem[]; className?: string }) {
  return (
    <div className={cn('flex flex-wrap items-center gap-4 text-xs text-ink-3', className)}>
      {items.map((item) => (
        <span key={item.label} className={cn('flex items-center gap-1.5', item.className)}>
          <span className={cn('h-2.5 w-2.5 rounded-[3px]', item.swatch)} /> {item.label}
        </span>
      ))}
    </div>
  );
}
