import { Navigate, Route, Routes } from 'react-router-dom';
import { LoginPage } from '@/features/auth/LoginPage';
import { useAuth } from '@/features/auth/useAuth';
import { ErrorState } from '@/shared/ui/States';
import { AppShell } from './layout/AppShell';
import { HOME_PATH, PAGE_ROUTES } from './routes';

export function App() {
  const { session, logout, retry } = useAuth();

  if (session.status === 'checking') {
    return (
      <div className="flex min-h-screen items-center justify-center bg-canvas text-sm text-muted">
        กำลังตรวจสอบสิทธิ์เข้าใช้งาน...
      </div>
    );
  }

  if (session.status === 'error') {
    return <ErrorState message={session.message} onRetry={retry} />;
  }

  if (session.status === 'anonymous') {
    return (
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="*" element={<Navigate to="/login" replace />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route element={<AppShell user={session.user} onLogout={logout} />}>
        {PAGE_ROUTES.map(({ path, Page }) => (
          <Route key={path} path={path} element={<Page />} />
        ))}
        {/* Also covers "/" and "/login" once signed in. */}
        <Route path="*" element={<Navigate to={HOME_PATH} replace />} />
      </Route>
    </Routes>
  );
}
