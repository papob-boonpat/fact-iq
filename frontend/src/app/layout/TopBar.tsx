import type { DataSource } from '@/shared/api/types';
import { PILOT } from '@/shared/config/pilot';
import { cn } from '@/shared/lib/cn';

const SOURCES: { source: DataSource; dot: string; text: string; description: string }[] = [
  { source: 'จริง', dot: 'bg-ok', text: 'text-ok-ink', description: 'รอบสแกน · ของเสีย · แผนผลิต จาก Today ERP' },
  { source: 'จำลอง', dot: 'bg-warn', text: 'text-warn-ink', description: 'สถานะเครื่อง — กล่อง iSmart OEE ยังไม่ติดตั้ง' },
  { source: 'สมมติ', dot: 'bg-brand', text: 'text-brand-dark', description: 'กะ 08:00–17:00 พัก 60 นาที · เวลามาตรฐานรอโรงงานรับรอง' },
];

export function TopBar() {
  return (
    <header className="flex shrink-0 flex-col gap-3 border-b border-line bg-surface px-8 py-3.5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <span className="text-xs text-muted">iSmart OEE · ประสิทธิภาพพนักงาน</span>
          <span className="text-sm font-semibold">
            {PILOT.machine.name} {PILOT.machine.code}{' '}
            <span className="font-normal text-muted">· Prototype สำหรับทีมพัฒนา</span>
          </span>
        </div>
        <div className="text-xs text-muted">{PILOT.erpDateRange}</div>
      </div>

      <div className="flex flex-wrap items-center gap-2 text-xs text-ink-3">
        <span className="mr-1 font-semibold text-muted">แหล่งข้อมูล</span>
        {SOURCES.map(({ source, dot, text, description }) => (
          <span
            key={source}
            className="inline-flex items-center gap-1.5 rounded-full border border-line bg-canvas/50 px-2.5 py-1"
          >
            <span aria-hidden="true" className={cn('h-[7px] w-[7px] rounded-full', dot)} />
            <strong className={cn('font-semibold', text)}>{source}</strong>
            {description}
          </span>
        ))}
      </div>
    </header>
  );
}
