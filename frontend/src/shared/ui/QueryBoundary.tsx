import type { ReactNode } from 'react';
import type { ApiQuery } from '@/shared/hooks/useApiQuery';
import { ErrorState, LoadingState } from './States';

interface QueryBoundaryProps<T> {
  query: ApiQuery<T>;
  /** Page code shown in the loading message. */
  label: string;
  children: (data: T) => ReactNode;
}

/** Renders the loading and error states of a query, then its data. */
export function QueryBoundary<T>({ query, label, children }: QueryBoundaryProps<T>) {
  if (query.error) {
    return (
      <ErrorState
        message={`โหลดข้อมูล ${label} ไม่สำเร็จ: ${query.error.message}`}
        onRetry={query.retry}
      />
    );
  }
  if (!query.data) {
    return <LoadingState message={`กำลังโหลดข้อมูล ${label}...`} />;
  }
  return children(query.data);
}
