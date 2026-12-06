import { Activity, Lock, LogOut } from 'lucide-react';
import { NavLink } from 'react-router-dom';
import type { User } from '@/shared/api/types';
import { PILOT } from '@/shared/config/pilot';
import { cn } from '@/shared/lib/cn';
import { AI_ITEM, NAV_GROUPS, type NavItem } from '../navigation';

function SidebarLink({ item }: { item: NavItem }) {
  const Icon = item.icon;
  return (
    <NavLink
      to={item.path}
      className={({ isActive }) =>
        cn(
          'group flex min-h-[42px] w-full items-center gap-3 rounded-[10px] px-3 text-sm transition focus-visible:outline-2 focus-visible:outline-brand',
          isActive ? 'bg-brand font-semibold text-white' : 'text-ink-3 hover:bg-inset hover:text-ink',
        )
      }
    >
      <Icon className="h-[18px] w-[18px] shrink-0" />
      <span className="flex-1">{item.label}</span>
      {item.badge ? (
        <span className={cn('rounded-full px-2 py-0.5 text-[11px] font-bold', item.badge.className)}>
          {item.badge.text}
        </span>
      ) : (
        item.code && (
          <span className="font-mono text-[11px] text-muted group-aria-[current=page]:text-white/80">
            {item.code}
          </span>
        )
      )}
    </NavLink>
  );
}

export function Sidebar({ user, onLogout }: { user: User; onLogout: () => void }) {
  const AiIcon = AI_ITEM.icon;
  return (
    <aside className="flex h-full w-[264px] shrink-0 flex-col gap-5 border-r border-line bg-surface px-3.5 py-5">
      <div className="flex items-center gap-2.5 px-2">
        <div className="flex h-9 w-9 items-center justify-center rounded-[10px] bg-linear-135 from-brand-light to-brand text-[13px] font-bold text-white shadow-lg shadow-brand/30">
          IQ
        </div>
        <div className="leading-tight">
          <div className="text-base font-bold">FactIQ</div>
          <div className="text-[11px] text-muted">by Insight AI</div>
        </div>
      </div>

      <div className="flex min-h-[60px] items-center gap-2.5 rounded-xl border border-line px-3 py-2.5">
        <span className="flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-lg bg-ok/10">
          <Activity className="h-[18px] w-[18px] text-ok-ink" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="text-[11px] text-muted">{PILOT.machine.name}</div>
          <div className="text-sm font-semibold">{PILOT.machine.code}</div>
        </div>
        <span className="rounded-full bg-brand/8 px-2 py-0.5 text-[11px] font-medium text-brand">Pilot</span>
      </div>

      <nav aria-label="เมนูหลัก" className="-mx-1 flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-1">
        {NAV_GROUPS.map((group) => (
          <div key={group.group}>
            <div className="px-2.5 pb-1.5 text-[11px] font-semibold tracking-wider text-muted">{group.group}</div>
            <div className="space-y-0.5">
              {group.items.map((item) => (
                <SidebarLink key={item.path} item={item} />
              ))}
            </div>
          </div>
        ))}
        <NavLink
          to={AI_ITEM.path}
          className={({ isActive }) =>
            cn(
              'flex min-h-12 shrink-0 items-center gap-2.5 rounded-xl border border-brand/35 px-3 text-sm font-semibold transition focus-visible:outline-2 focus-visible:outline-brand',
              isActive ? 'bg-brand text-white' : 'bg-brand/6 text-ink hover:bg-brand/10',
            )
          }
        >
          <AiIcon className="h-[18px] w-[18px]" />
          <span className="flex-1">{AI_ITEM.label}</span>
          <span className="text-[11px]">เร็วๆ นี้ · Phase 2</span>
        </NavLink>
      </nav>

      <div className="space-y-3">
        <div
          className={cn(
            'flex items-start gap-2 rounded-[10px] border px-3 py-2.5 text-xs leading-normal',
            user.can_view_pii
              ? 'border-bad/30 bg-bad/6 text-bad-ink'
              : 'border-warn/30 bg-warn/6 text-warn-ink',
          )}
        >
          <Lock className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>
            {user.can_view_pii
              ? 'มีชื่อพนักงานจริง — ใช้ภายในเท่านั้น (PDPA)'
              : 'โหมด PDPA Masked — ซ่อนชื่อพนักงาน'}
          </span>
        </div>

        <div className="flex items-center gap-2.5 border-t border-line px-1.5 pt-3">
          <span className="flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-full bg-line text-xs font-semibold text-ink-2">
            {user.initials}
          </span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-[13px] font-semibold">{user.display_name}</div>
            <div className="text-[11px] text-muted">Prototype {PILOT.appVersion}</div>
          </div>
          <button
            type="button"
            onClick={onLogout}
            title="ออกจากระบบ"
            aria-label="ออกจากระบบ"
            className="flex h-10 w-10 items-center justify-center rounded-[10px] text-muted transition hover:bg-bad/10 hover:text-bad-ink"
          >
            <LogOut className="h-[18px] w-[18px]" />
          </button>
        </div>
      </div>
    </aside>
  );
}
