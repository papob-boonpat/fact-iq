import { useState } from 'react';
import { endpoints } from '@/shared/api/endpoints';
import type { M02DetailResponse } from '@/shared/api/types';
import { GanttLegend, GanttTimeline } from '@/shared/charts/GanttTimeline';
import { PILOT } from '@/shared/config/pilot';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { StatusPill } from '@/shared/ui/Badge';
import { Card, CardTitle } from '@/shared/ui/Card';
import { DevRulesBox } from '@/shared/ui/DevRulesBox';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { Select } from '@/shared/ui/Select';
import { KpiStatCard } from '@/shared/ui/StatCard';
import { ErpScanTable } from './components/ErpScanTable';
import { StopParetoChart } from './components/StopParetoChart';

const DEV_RULES = [
  'แถบสถานะมาจากกล่อง iSmart OEE (สัญญาณเดิน/หยุด) — ในเฟสแรกใช้ข้อมูลจำลองที่สอดคล้องกับตัวเลขรายวัน',
  'แถบล่างมาจาก ERP เพื่อบอกว่า Lot ไหนอยู่บนเครื่องและใครสแกนเข้างาน',
  'เมื่อมีพนักงาน 2 คนสแกนซ้อนบนเครื่องเดียว ระบบจะไม่นับเวลาหรือยอดชิ้นซ้ำในระดับเครื่อง',
];

export function M02MachineDetailPage() {
  const [date, setDate] = useState<string>(PILOT.defaults.detailDate);
  const query = useApiQuery(endpoints.machineDetail(date));

  return (
    <QueryBoundary query={query} label="M02">
      {(data) => <DetailContent data={data} date={date} onDateChange={setDate} />}
    </QueryBoundary>
  );
}

function DetailContent({
  data,
  date,
  onDateChange,
}: {
  data: M02DetailResponse;
  date: string;
  onDateChange: (date: string) => void;
}) {
  return (
    <div className="space-y-6">
      <PageHeader
        audience="หัวหน้างาน · ซ่อมบำรุง · QC"
        code="M02"
        title="รายละเอียดเครื่อง — ไทม์ไลน์รายวัน"
        actions={
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex items-center gap-2 text-[13px] text-muted">
              <label htmlFor="detail-date">เลือกวัน</label>
              <Select
                id="detail-date"
                options={data.available_dates.map((d) => ({ value: d, label: d }))}
                value={date}
                onValueChange={onDateChange}
                className="bg-surface"
              />
            </div>
            <StatusPill tone="amber">สถานะเครื่อง: จำลอง</StatusPill>
          </div>
        }
      />

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-5">
        {data.kpis.map((kpi) => (
          <KpiStatCard key={kpi.key} kpi={kpi} />
        ))}
      </div>

      <Card className="flex flex-col gap-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-1">
            <CardTitle>ไทม์ไลน์เครื่อง เทียบรอบสแกน ERP</CardTitle>
            <p className="text-[13px] text-muted">
              แถวบนจากกล่อง iSmart OEE (สัญญาณเดิน/หยุด) · แถวล่างจาก ERP เพื่อบอกว่า Lot ไหนอยู่บนเครื่อง
            </p>
          </div>
          <GanttLegend />
        </div>
        <GanttTimeline machineRow={data.machine_row} erpRow={data.erp_row} />
      </Card>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <ErpScanTable rows={data.erp_scans} />
        <StopParetoChart reasons={data.pareto} totalStopMin={data.total_stop_min} />
      </div>

      <DevRulesBox rules={DEV_RULES} />
    </div>
  );
}
