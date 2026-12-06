import { Suspense } from 'react';
import { Outlet, useLocation } from 'react-router-dom';
import type { User } from '@/shared/api/types';
import { LoadingState } from '@/shared/ui/States';
import { ErrorBoundary } from '../ErrorBoundary';
import { Sidebar } from './Sidebar';
import { TopBar } from './TopBar';

export function AppShell({ user, onLogout }: { user: User; onLogout: () => void }) {
  const { pathname } = useLocation();

  return (
    <div className="flex h-screen overflow-hidden bg-canvas text-ink">
      <Sidebar user={user} onLogout={onLogout} />
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <TopBar />
        <main className="flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-[1280px] px-8 pt-8 pb-12">
            {/* Keyed by path so that navigating away clears a page error. */}
            <ErrorBoundary key={pathname}>
              <Suspense fallback={<LoadingState message="กำลังโหลดหน้า..." />}>
                <Outlet />
              </Suspense>
            </ErrorBoundary>
          </div>
        </main>
      </div>
    </div>
  );
}
