import { useCallback, useEffect, useState } from 'react';
import { apiFetch } from '@/shared/api/client';
import type { Endpoint } from '@/shared/api/endpoints';

export interface ApiQuery<T> {
  /** Latest successful response; the previous one is kept while refetching. */
  data: T | null;
  error: Error | null;
  isLoading: boolean;
  retry: () => void;
}

interface Settled<T> {
  key: string;
  data: T | null;
  error: Error | null;
}

/**
 * Fetches an endpoint and refetches when it changes. Superseded requests are
 * aborted, so a slow earlier response can never overwrite a newer one.
 */
export function useApiQuery<T>(url: Endpoint<T>): ApiQuery<T> {
  const [attempt, setAttempt] = useState(0);
  const [settled, setSettled] = useState<Settled<T>>({ key: '', data: null, error: null });
  const key = `${attempt} ${url}`;

  useEffect(() => {
    const controller = new AbortController();
    apiFetch<T>(url, { signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) setSettled({ key, data, error: null });
      },
      (error: Error) => {
        if (controller.signal.aborted) return;
        setSettled((previous) => ({ key, data: previous.data, error }));
      },
    );
    return () => controller.abort();
  }, [url, key]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  const isLoading = settled.key !== key;

  return { data: settled.data, error: isLoading ? null : settled.error, isLoading, retry };
}
