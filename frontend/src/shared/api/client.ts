import { saveBlob } from '@/shared/lib/download';

export class ApiError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

type Listener = () => void;
const sessionExpiredListeners = new Set<Listener>();

// Counts sign-ins and sign-outs, so that a late 401 for an earlier session
// cannot end a newer one.
let sessionGeneration = 0;

/** Call after the user signs in or out. */
export function markSessionChanged(): void {
  sessionGeneration += 1;
}

/** Notifies when the server rejects the session. Returns an unsubscribe. */
export function onSessionExpired(listener: Listener): () => void {
  sessionExpiredListeners.add(listener);
  return () => {
    sessionExpiredListeners.delete(listener);
  };
}

// The session is an HttpOnly cookie, which the browser attaches to same-origin
// requests by itself; scripts never see the token.
async function send(path: string, init: RequestInit = {}): Promise<Response> {
  const generation = sessionGeneration;
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  let response: Response;
  try {
    response = await fetch(path, { ...init, headers, credentials: 'same-origin' });
  } catch (cause) {
    if (init.signal?.aborted) throw cause;
    throw new ApiError('ไม่สามารถเชื่อมต่อเซิร์ฟเวอร์ได้', 0);
  }
  if (response.ok) return response;

  if (response.status === 401 && generation === sessionGeneration) {
    sessionExpiredListeners.forEach((listener) => listener());
  }
  const body = (await response.json().catch(() => null)) as { error?: string } | null;
  throw new ApiError(body?.error ?? `Request failed (${response.status})`, response.status);
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await send(path, init);
  return (await response.json()) as T;
}

/** For requests whose response has no body to read. */
export async function apiCommand(path: string, init?: RequestInit): Promise<void> {
  await send(path, init);
}

export async function downloadFile(path: string, filename: string): Promise<void> {
  const response = await send(path);
  saveBlob(await response.blob(), filename);
}
