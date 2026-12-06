import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { cn } from '@/shared/lib/cn';

const BASE = 'rounded-[14px] border border-line bg-surface p-6';
const INTERACTIVE =
  'cursor-pointer transition hover:border-brand/40 hover:shadow-md focus-visible:outline-2 focus-visible:outline-brand';

interface CardProps {
  children: ReactNode;
  className?: string;
}

export function Card({ children, className }: CardProps) {
  return <div className={cn(BASE, className)}>{children}</div>;
}

/** A whole card that navigates to another page. */
export function LinkCard({ to, children, className }: CardProps & { to: string }) {
  return (
    <Link to={to} className={cn(BASE, INTERACTIVE, 'block', className)}>
      {children}
    </Link>
  );
}

/** A card that toggles a selection. Children must be phrasing content. */
export function ToggleCard({
  selected,
  onSelect,
  children,
}: {
  selected: boolean;
  onSelect: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={onSelect}
      className={cn(
        BASE,
        INTERACTIVE,
        'flex min-h-24 flex-col items-start justify-start px-[18px] py-4 text-left',
        selected && 'border-brand bg-brand/8',
      )}
    >
      {children}
    </button>
  );
}

/** A card or section title, optionally prefixed with a screen code. */
export function CardTitle({ code, children }: { code?: string; children: ReactNode }) {
  return (
    <h2 className="text-lg font-semibold text-ink">
      {code && <span className="mr-2 font-mono text-xs font-medium text-brand">{code}</span>}
      {children}
    </h2>
  );
}
