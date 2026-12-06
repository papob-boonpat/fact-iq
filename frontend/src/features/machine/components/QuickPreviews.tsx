import type { ReactNode } from 'react';
import { ArrowRight } from 'lucide-react';
import type { QuickPreviews as Previews } from '@/shared/api/types';
import { GanttTimeline } from '@/shared/charts/GanttTimeline';
import { cn } from '@/shared/lib/cn';
import { formatNumber, formatPct } from '@/shared/lib/format';
import { SourceBadge } from '@/shared/ui/Badge';
import { LinkCard } from '@/shared/ui/Card';

function PreviewHeading({ code, title, aside }: { code: string; title: string; aside?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h3 className="text-[15px] font-semibold">
        <span className="mr-2 font-mono text-xs font-medium text-brand">{code}</span>
        {title}
      </h3>
      <span className="flex items-center gap-2.5 text-[13px] text-ink-3">
        {aside}
        <ArrowRight aria-hidden="true" className="h-4 w-4 text-muted" />
      </span>
    </div>
  );
}

function PreviewCard({ to, code, title, children }: { to: string; code: string; title: string; children: ReactNode }) {
  return (
    <LinkCard to={to} className="flex flex-col gap-4">
      <PreviewHeading code={code} title={title} />
      {children}
    </LinkCard>
  );
}

function MiniStat({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5 rounded-[10px] bg-inset px-3.5 py-3">
      <span className="text-xl font-bold">{value}</span>
      <span className="text-xs text-muted">{label}</span>
    </div>
  );
}

function Figure({ value, label, className }: { value: number; label: string; className?: string }) {
  return (
    <div className="flex flex-col gap-1">
      <span className={cn('text-[26px] font-bold', className)}>{value}</span>
      <span className="text-xs text-muted">{label}</span>
    </div>
  );
}

export function QuickPreviews({ previews }: { previews: Previews }) {
  // The server sends "run / plan (OT n)"; the overtime moves into the label.
  const [runPlan, ot] = previews.m02_run_plan.split(' (');
  const overtime = ot ? ` (${ot}` : '';

  return (
    <div className="flex flex-col gap-4">
      <div className="mt-2 flex items-baseline justify-between gap-3">
        <h2 className="text-lg font-semibold">สรุปจากหน้าอื่น</h2>
        <span className="text-[13px] text-muted">คลิกการ์ดเพื่อไปหน้าเต็ม</span>
      </div>

      <LinkCard to="/m02" className="flex flex-col gap-4">
        <PreviewHeading
          code="M02"
          title="รายละเอียดเครื่อง — ไทม์ไลน์รายวัน"
          aside={
            <>
              {previews.m02_date}
              <SourceBadge source="จำลอง" />
            </>
          }
        />
        <div className="grid grid-cols-2 gap-3 md:grid-cols-5">
          <MiniStat label="A" value={formatPct(previews.m02_a)} />
          <MiniStat label="P" value={formatPct(previews.m02_p)} />
          <MiniStat label="Q" value={formatPct(previews.m02_q)} />
          <MiniStat label={`นาทีเดิน / ตามแผน${overtime}`} value={runPlan} />
          <MiniStat label="ชิ้น (ERP)" value={formatNumber(previews.m02_qty)} />
        </div>
        <GanttTimeline machineRow={previews.m02_segments} compact />
      </LinkCard>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        <PreviewCard to="/m03" code="M03" title="เวลาใน ERP เทียบเวลาเครื่องเดิน">
          <div className="flex flex-wrap items-baseline gap-2.5">
            <span className="text-[32px] font-bold text-warn">{previews.m03_diff_pct}%</span>
            <span className="text-[13px] text-muted">{previews.m03_summary}</span>
          </div>
        </PreviewCard>

        <PreviewCard to="/u01" code="U01" title="3 คนที่เทียบมาตรฐานต่ำสุด">
          <div className="space-y-3 text-[13px]">
            {previews.u01_bottom3.map((operator) => (
              <div key={operator.row_key} className="flex items-center gap-3">
                <span className="w-32 shrink-0 truncate">{operator.name}</span>
                <div aria-hidden="true" className="h-2 flex-1 rounded-full bg-line">
                  <div
                    className="h-full rounded-full bg-bad"
                    style={{ width: `${Math.min(100, operator.std_pct ?? 0)}%` }}
                  />
                </div>
                <span className="w-12 text-right font-semibold text-bad-ink">{formatPct(operator.std_pct)}</span>
              </div>
            ))}
          </div>
        </PreviewCard>

        <PreviewCard to="/a01" code="A01" title="ข้อมูลที่ต้องแก้">
          <div className="grid grid-cols-3 gap-3">
            <Figure value={previews.a01_total} label="รายการทั้งหมด" />
            <Figure value={previews.a01_no_qty_note} label="ไม่มีจำนวนและไม่มีหมายเหตุ" />
            <Figure value={previews.a01_overlap} label="ลงเวลาซ้อนบนเครื่องเดียว" />
          </div>
        </PreviewCard>

        <PreviewCard to="/a02" code="A02" title="สถานะผล QC ต่อ Lot">
          <div aria-hidden="true" className="flex h-2.5 gap-0.5 overflow-hidden rounded-full bg-line">
            <div className="bg-ok" style={{ flexGrow: previews.a02_ready }} />
            <div className="bg-warn" style={{ flexGrow: previews.a02_pending }} />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Figure value={previews.a02_ready} label="มีผล QC" className="text-ok-ink" />
            <Figure value={previews.a02_pending} label="รอผล QC จาก ERP" className="text-warn-ink" />
          </div>
        </PreviewCard>
      </div>
    </div>
  );
}
