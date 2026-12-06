import { useState, type FormEvent, type ReactNode } from 'react';
import { PILOT } from '@/shared/config/pilot';
import { cn } from '@/shared/lib/cn';
import { useAuth } from './useAuth';

// Prefills the form and lists the demo accounts: on in the dev server, off in a
// build unless VITE_DEMO_LOGIN=true. The MODE check keeps it off when a build
// runs with NODE_ENV=development, which sets DEV. Vite replaces these values at
// build time, so a build with the flag off drops the demo strings from its output.
const SHOW_DEMO_LOGIN =
  (import.meta.env.DEV && import.meta.env.MODE !== 'production') || import.meta.env.VITE_DEMO_LOGIN === 'true';

/** Public demonstration accounts seeded by the backend. */
const DEMO_PASSWORD = 'password';
const DEMO_ACCOUNTS = [
  { username: 'admin', description: 'ผู้จัดการ (เห็นชื่อจริง)', accent: 'text-brand' },
  { username: 'viewer', description: 'PDPA Masked', accent: 'text-warn-ink' },
];

const INPUT_CLASS =
  'h-[46px] w-full rounded-[10px] border border-line-input bg-canvas px-3.5 text-[15px] text-ink outline-none focus:border-brand focus:ring-2 focus:ring-brand/20';

function Field({ id, label, children }: { id: string; label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={id} className="text-[13px] font-medium text-ink-2">
        {label}
      </label>
      {children}
    </div>
  );
}

export function LoginPage() {
  const { login } = useAuth();
  const [username, setUsername] = useState(SHOW_DEMO_LOGIN ? 'admin' : '');
  const [password, setPassword] = useState(SHOW_DEMO_LOGIN ? DEMO_PASSWORD : '');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      // On success the router replaces this page.
      await login(username, password);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'เข้าสู่ระบบไม่สำเร็จ');
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-6 bg-[radial-gradient(ellipse_60%_50%_at_50%_40%,#ffffff_0%,var(--color-canvas)_70%)] px-5 py-12">
      <div className="flex w-full max-w-[400px] flex-col gap-5 rounded-[18px] border border-line bg-surface px-8 pt-9 pb-7 shadow-[0_20px_50px_rgba(15,23,42,0.12)]">
        <div className="flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-[11px] bg-brand text-[15px] font-bold text-white">
            IQ
          </div>
          <div className="leading-tight">
            <h1 className="text-[22px] font-bold">FactIQ</h1>
            <p className="text-[13px] text-muted">by Insight AI</p>
          </div>
        </div>
        <p className="text-sm text-ink-3">เข้าสู่ระบบ iSmart OEE · ประสิทธิภาพพนักงาน</p>

        <form onSubmit={handleSubmit} className="flex flex-col gap-5">
          <Field id="username" label="ชื่อผู้ใช้">
            <input
              id="username"
              type="text"
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className={INPUT_CLASS}
              placeholder={SHOW_DEMO_LOGIN ? 'admin หรือ viewer' : undefined}
              required
            />
          </Field>

          <Field id="password" label="รหัสผ่าน">
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className={INPUT_CLASS}
              required
            />
          </Field>

          {error && (
            <div role="alert" className="rounded-[10px] border border-bad/30 bg-bad/6 px-3 py-2 text-xs text-bad-ink">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="mt-1 h-12 w-full rounded-[10px] bg-brand text-[15px] font-semibold text-white transition hover:bg-brand-dark disabled:opacity-50"
          >
            {submitting ? 'กำลังเข้าสู่ระบบ...' : 'เข้าสู่ระบบ'}
          </button>
        </form>

        {SHOW_DEMO_LOGIN && (
          <div className="rounded-[10px] border border-line bg-inset p-3">
            <div className="mb-2 text-[11px] font-medium text-muted">บัญชีสาธิต (รหัสผ่าน: {DEMO_PASSWORD})</div>
            <div className="grid grid-cols-2 gap-2">
              {DEMO_ACCOUNTS.map((account) => (
                <button
                  key={account.username}
                  type="button"
                  onClick={() => {
                    setUsername(account.username);
                    setPassword(DEMO_PASSWORD);
                  }}
                  className="rounded-lg border border-line bg-surface px-2.5 py-1.5 text-left text-xs transition hover:border-brand/50"
                >
                  <div className={cn('font-semibold', account.accent)}>{account.username}</div>
                  <div className="text-[11px] text-muted">{account.description}</div>
                </button>
              ))}
            </div>
          </div>
        )}

        <p className="border-t border-line pt-4 text-center text-xs text-muted">
          ข้อมูลสาธิต · เพื่อการนำเสนอเท่านั้น
        </p>
      </div>
      <span className="text-xs text-muted">FactIQ prototype {PILOT.appVersion}</span>
    </div>
  );
}
