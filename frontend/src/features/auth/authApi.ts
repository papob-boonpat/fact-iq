import { ApiError, apiCommand, apiFetch, markSessionChanged } from '@/shared/api/client';
import { endpoints } from '@/shared/api/endpoints';
import type { LoginResponse, User } from '@/shared/api/types';

/** Signs in and returns the user, once the session cookie is confirmed to work. */
export async function requestLogin(username: string, password: string): Promise<User> {
  await apiFetch<LoginResponse>(endpoints.login(), {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });
  markSessionChanged();
  // A browser can drop the cookie (for example a Secure cookie over plain HTTP),
  // which would otherwise bounce the user back here without explanation.
  try {
    return await fetchCurrentUser();
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 401) {
      throw new ApiError('เบราว์เซอร์ไม่ได้บันทึกการเข้าสู่ระบบ — ต้องใช้งานผ่าน HTTPS และอนุญาตคุกกี้', 401);
    }
    throw cause;
  }
}

/** Asks the server to remove the session cookie; scripts cannot do it. */
export async function requestLogout(): Promise<void> {
  await apiCommand(endpoints.logout(), { method: 'POST' });
  markSessionChanged();
}

export function fetchCurrentUser(signal?: AbortSignal): Promise<User> {
  return apiFetch<User>(endpoints.me(), { signal });
}
