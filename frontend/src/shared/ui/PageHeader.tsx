import type { ReactNode } from 'react';

interface PageHeaderProps {
  /** Who the page is for. */
  audience: string;
  code?: string;
  title: ReactNode;
  description?: string;
  actions?: ReactNode;
}

export function PageHeader({ audience, code, title, description, actions }: PageHeaderProps) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] text-muted">{audience}</span>
        <h1 className="flex flex-wrap items-center gap-3 text-[28px] font-bold leading-tight text-ink">
          {code && (
            <span className="rounded-md bg-brand/8 px-2 py-1 font-mono text-[13px] font-medium text-brand">
              {code}
            </span>
          )}
          {title}
        </h1>
        {description && <p className="text-[13px] text-muted">{description}</p>}
      </div>
      {actions}
    </div>
  );
}
