import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { ApiError, onSessionExpired } from '@/shared/api/client';
import { fetchCurrentUser, requestLogin, requestLogout } from './authApi';
import { AuthContext, type Session } from './authContext';

// Earlier versions kept the token in localStorage, where any script on the page
// could read it. Remove what they left behind.
try {
  localStorage.removeItem('factiq_token');
} catch {
  // Storage is blocked, so nothing was stored.
}

export function AuthProvider({ children }: { children: ReactNode }) {
  // Only the server can tell whether there is a session: the cookie is HttpOnly.
  const [session, setSession] = useState<Session>({ status: 'checking' });

  useEffect(
    () =>
      onSessionExpired(() =>
        // Other states handle their own 401.
        setSession((current) => (current.status === 'authenticated' ? { status: 'anonymous' } : current)),
      ),
    [],
  );

  const isChecking = session.status === 'checking';
  useEffect(() => {
    if (!isChecking) return;
    const controller = new AbortController();
    fetchCurrentUser(controller.signal).then(
      (user) => {
        if (!controller.signal.aborted) setSession({ status: 'authenticated', user });
      },
      (error: Error) => {
        if (controller.signal.aborted) return;
        // A 401 means signed out; an outage says nothing about the session.
        const signedOut = error instanceof ApiError && error.status === 401;
        setSession(signedOut ? { status: 'anonymous' } : { status: 'error', message: error.message });
      },
    );
    return () => controller.abort();
  }, [isChecking]);

  const login = useCallback(async (username: string, password: string) => {
    const user = await requestLogin(username, password);
    setSession({ status: 'authenticated', user });
  }, []);

  const logout = useCallback(() => {
    requestLogout().then(
      () => setSession({ status: 'anonymous' }),
      // The cookie is still there, so do not pretend to be signed out.
      (error: Error) =>
        setSession({ status: 'error', message: `ออกจากระบบไม่สำเร็จ ยังคงอยู่ในระบบ — ${error.message}` }),
    );
  }, []);

  const retry = useCallback(() => setSession({ status: 'checking' }), []);

  const value = useMemo(() => ({ session, login, logout, retry }), [session, login, logout, retry]);

  return <AuthContext value={value}>{children}</AuthContext>;
}
