import { useState, type ReactNode } from 'react';
import { Download, TriangleAlert } from 'lucide-react';
import { useAuth } from '@/features/auth/useAuth';
import { downloadFile } from '@/shared/api/client';
import { endpoints } from '@/shared/api/endpoints';
import type { R01ReportResponse, ReportDataset } from '@/shared/api/types';
import { PILOT } from '@/shared/config/pilot';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { StatusPill } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DevRulesBox } from '@/shared/ui/DevRulesBox';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { Select } from '@/shared/ui/Select';
import { ReportPreviewTable } from './components/ReportPreviewTable';

const DATASETS: { value: ReportDataset; label: string }[] = [
  { value: 'oee_daily', label: `OEE รายวัน ${PILOT.machine.code}` },
  { value: 'erp_scans', label: 'รอบสแกนตีเกลียว' },
  { value: 'operators', label: 'ผลงานรายพนักงาน' },
  { value: 'data_issues', label: 'ข้อมูลที่ต้องแก้' },
  { value: 'qc_lots', label: 'สถานะ QC ต่อ Lot' },
];

const MONTHS = [
  { value: '2026-10', label: 'ต.ค. 2569 (2026-10)' },
  { value: '2026-09', label: 'ก.ย. 2569 (2026-09)' },
  { value: '2026-08', label: 'ส.ค. 2569 (2026-08)' },
  { value: '2026-11', label: 'พ.ย. 2569 (2026-11 — ไม่มีข้อมูล)' },
];

const DEV_RULES = [
  'ส่งออกครั้งละ 1 เดือน (ยกเว้นผลงานรายพนักงาน ซึ่งเป็นยอดรวมทั้งช่วง) · ตัวอย่าง ไฟล์ Excel และไฟล์ CSV ใช้ข้อมูลที่กรองชุดเดียวกัน (CSV มี UTF-8 BOM สำหรับเปิดใน Excel)',
  'เมื่อ q_status = “รอผล QC” คอลัมน์ quality และ oee จะเว้นว่างไว้ (ไม่ใส่ 0 หรือ 100%) แต่ยังคงส่งออก oee_ap (A × P)',
  'เดือนที่ไม่มีข้อมูลจะแสดงข้อความแจ้งเตือนและปิดปุ่มดาวน์โหลด',
];

interface Selection {
  dataset: ReportDataset;
  month: string;
}

export function R01ReportsPage() {
  const [selection, setSelection] = useState<Selection>({
    dataset: 'oee_daily',
    month: PILOT.defaults.reportMonth,
  });
  const query = useApiQuery(endpoints.report(selection.dataset, selection.month));

  return (
    <QueryBoundary query={query} label="R01">
      {(data) => (
        <ReportContent
          data={data}
          selection={selection}
          onSelectionChange={(change) => setSelection((current) => ({ ...current, ...change }))}
          isLoading={query.isLoading}
        />
      )}
    </QueryBoundary>
  );
}

function LabeledSelect({ label, className, children }: { label: string; className: string; children: ReactNode }) {
  return (
    <label className={`flex min-w-0 flex-col gap-1.5 text-xs text-muted ${className}`}>
      {label}
      {children}
    </label>
  );
}

const BANNER_TONES = {
  red: 'border-bad/30 bg-bad/6',
  amber: 'border-warn/30 bg-warn/6',
  green: 'border-ok/30 bg-ok/6',
  neutral: 'border-line bg-surface',
};

function completenessTone(data: R01ReportResponse): keyof typeof BANNER_TONES {
  if (data.rows.length === 0) return 'red';
  if (!data.completeness) return 'neutral';
  return data.completeness.pending_days > 0 ? 'amber' : 'green';
}

function CompletenessStatus({ data }: { data: R01ReportResponse }) {
  if (data.rows.length === 0) {
    return <StatusPill tone="red">ไม่มีข้อมูลในเดือนที่เลือก</StatusPill>;
  }
  if (!data.completeness) {
    return <StatusPill tone="neutral">{data.rows.length} แถว</StatusPill>;
  }
  const { pending_days, total_days } = data.completeness;
  if (pending_days > 0) {
    return (
      <>
        <StatusPill tone="amber">
          รอผล QC {pending_days} / {total_days} วัน
        </StatusPill>
        <StatusPill tone="neutral">quality / oee ว่าง จนกว่าผล QC ครบ</StatusPill>
      </>
    );
  }
  return (
    <StatusPill tone="green">
      ผล QC ครบ {total_days} / {total_days} วัน
    </StatusPill>
  );
}

function ReportContent({
  data,
  selection,
  onSelectionChange,
  isLoading,
}: {
  data: R01ReportResponse;
  selection: Selection;
  onSelectionChange: (change: Partial<Selection>) => void;
  isLoading: boolean;
}) {
  const { session } = useAuth();
  const canExport = session.status === 'authenticated' && session.user.can_export;
  const [downloading, setDownloading] = useState(false);
  const [downloadError, setDownloadError] = useState('');
  const isEmpty = data.rows.length === 0;
  // While the next dataset loads, data still describes the previous one.
  const ignoresMonth = !data.monthly && data.dataset === selection.dataset;

  const download = async (format: 'csv' | 'xlsx') => {
    setDownloading(true);
    setDownloadError('');
    try {
      // The server names the CSV; the Excel file keeps the name with its own extension.
      const filename = format === 'xlsx' ? data.filename.replace(/\.csv$/, '.xlsx') : data.filename;
      await downloadFile(endpoints.reportExport(selection.dataset, selection.month, format), filename);
    } catch (cause) {
      setDownloadError(cause instanceof Error ? cause.message : 'ไม่สามารถดาวน์โหลดไฟล์ได้');
    } finally {
      setDownloading(false);
    }
  };

  const tone = completenessTone(data);

  return (
    <div className="space-y-6">
      <PageHeader audience="ผู้มีสิทธิ์ส่งออก" code="R01" title="รายงาน / ส่งออก" />

      <Card className="py-5">
        <div className="flex flex-wrap items-end gap-4">
          <LabeledSelect label="ชุดข้อมูล" className="flex-[2_1_240px]">
            <Select
              options={DATASETS}
              value={selection.dataset}
              onValueChange={(dataset) => onSelectionChange({ dataset })}
              className="h-11 w-full"
            />
          </LabeledSelect>
          <LabeledSelect label="เดือน" className="flex-[1_1_160px]">
            <Select
              options={ignoresMonth ? [{ value: selection.month, label: 'ทั้งช่วง (ไม่แยกเดือน)' }] : MONTHS}
              value={selection.month}
              onValueChange={(month) => onSelectionChange({ month })}
              disabled={ignoresMonth}
              className="h-11 w-full disabled:cursor-not-allowed disabled:opacity-50"
            />
          </LabeledSelect>
          <button
            type="button"
            disabled={!canExport || isEmpty || isLoading || downloading}
            onClick={() => download('xlsx')}
            className="inline-flex h-11 items-center gap-2 rounded-[10px] bg-brand px-[18px] text-sm font-semibold text-white transition hover:bg-brand-dark disabled:cursor-not-allowed disabled:bg-line disabled:text-muted"
          >
            <Download className="h-4 w-4" />
            ดาวน์โหลด Excel (.xlsx)
          </button>
          <button
            type="button"
            disabled={!canExport || isEmpty || isLoading || downloading}
            onClick={() => download('csv')}
            className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-line bg-white px-[18px] text-sm font-semibold text-ink-2 transition hover:bg-bg disabled:cursor-not-allowed disabled:text-muted"
          >
            <Download className="h-4 w-4" />
            ดาวน์โหลด CSV
          </button>
        </div>

        {!canExport && (
          <div className="mt-3 text-xs text-warn-ink">บัญชีนี้ไม่มีสิทธิ์ส่งออกรายงาน — ดูตัวอย่างข้อมูลได้อย่างเดียว</div>
        )}

        {downloadError && (
          <div role="alert" className="mt-3 text-xs text-bad-ink">
            {downloadError}
          </div>
        )}
      </Card>

      <div className={`flex flex-wrap items-center gap-3 rounded-xl border px-[18px] py-3.5 text-[13px] ${BANNER_TONES[tone]}`}>
        {tone !== 'green' && tone !== 'neutral' && (
          <TriangleAlert className={`h-[18px] w-[18px] ${tone === 'red' ? 'text-bad-ink' : 'text-warn-ink'}`} />
        )}
        <strong className="font-semibold text-ink-2">ความสมบูรณ์ของข้อมูลที่แนบไปกับรายงาน:</strong>
        <CompletenessStatus data={data} />
        {data.note && <p className="w-full text-xs text-warn-ink">{data.note}</p>}
      </div>

      <Card className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <CardTitle>ตัวอย่างข้อมูลส่งออก</CardTitle>
          <span className="break-all font-mono text-xs text-muted">{data.filename}</span>
        </div>

        {isEmpty ? (
          <div className="rounded-[10px] border border-dashed border-line-input py-14 text-center">
            <div className="text-base font-semibold">ไม่มีข้อมูลในเดือนที่เลือก</div>
            <div className="mt-2 text-[13px] text-muted">ปุ่มดาวน์โหลดถูกปิดไว้ · เลือกเดือนหรือชุดข้อมูลอื่น</div>
          </div>
        ) : (
          <>
            <div className="overflow-hidden rounded-[10px] border border-line">
              <ReportPreviewTable columns={data.columns} rows={data.rows} />
            </div>
            <span className="text-xs text-muted">
              แสดง {data.rows.length} แถว{canExport && ' · ไฟล์ดาวน์โหลดมีครบทุกแถว'}
            </span>
          </>
        )}
      </Card>

      <DevRulesBox rules={DEV_RULES} />
    </div>
  );
}
