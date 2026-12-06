import { useState, type ReactNode } from 'react';
import { endpoints } from '@/shared/api/endpoints';
import type { U01OperatorsResponse } from '@/shared/api/types';
import { useApiQuery } from '@/shared/hooks/useApiQuery';
import { cn } from '@/shared/lib/cn';
import { Card } from '@/shared/ui/Card';
import { DevRulesBox } from '@/shared/ui/DevRulesBox';
import { PageHeader } from '@/shared/ui/PageHeader';
import { QueryBoundary } from '@/shared/ui/QueryBoundary';
import { CONTROL_CLASS, Select } from '@/shared/ui/Select';
import { OperatorCharts } from './components/OperatorCharts';
import { OperatorQualityTable } from './components/OperatorQualityTable';
import { OperatorTable } from './components/OperatorTable';

const DEV_RULES = [
  'เปรียบเทียบเฉพาะสินค้าเดียวกันบนเครื่องเดียวกัน — ต่างสินค้าเทียบกันไม่ได้ และไม่เฉลี่ยข้ามรุ่น',
  'ของเสียใน ERP บันทึกระดับ Lot ไม่ใช่รายคน ⇒ (ก) แสดงเฉพาะ Lot ที่ทำคนเดียว หรือ (ข) แบ่งตามสัดส่วนชิ้น + ติดป้าย “ประมาณการ”',
];

interface Filters {
  search: string;
  sku: string;
  machine: string;
}

export function U01OperatorsPage() {
  const [filters, setFilters] = useState<Filters>({ search: '', sku: 'ALL', machine: 'ALL' });
  const query = useApiQuery(endpoints.operators(filters.sku, filters.machine));
  const update = (change: Partial<Filters>) => setFilters((current) => ({ ...current, ...change }));

  return (
    <QueryBoundary query={query} label="U01">
      {(data) => <OperatorsContent data={data} filters={filters} onFiltersChange={update} />}
    </QueryBoundary>
  );
}

function FilterField({ label, className, children }: { label: string; className: string; children: ReactNode }) {
  return (
    <label className={cn('flex min-w-0 flex-col gap-1.5 text-xs text-muted', className)}>
      {label}
      {children}
    </label>
  );
}

function OperatorsContent({
  data,
  filters,
  onFiltersChange,
}: {
  data: U01OperatorsResponse;
  filters: Filters;
  onFiltersChange: (change: Partial<Filters>) => void;
}) {
  const search = filters.search.trim().toLowerCase();
  const operators = search
    ? data.operators.filter(
        (op) =>
          op.name.toLowerCase().includes(search) || op.operator_id.toLowerCase().includes(search),
      )
    : data.operators;

  return (
    <div className="space-y-6">
      <PageHeader
        audience="ผู้บริหาร · หัวหน้างาน"
        code="U01–U04"
        title="ประสิทธิภาพพนักงาน — ขั้นตีเกลียว"
      />
      <Card className="flex flex-wrap items-end gap-3 p-4">
        <FilterField label="ค้นหาพนักงาน" className="flex-[2_1_220px]">
          <input
            type="search"
            value={filters.search}
            onChange={(e) => onFiltersChange({ search: e.target.value })}
            placeholder="ชื่อ หรือรหัสพนักงาน"
            className={cn(CONTROL_CLASS, 'h-11 w-full')}
          />
        </FilterField>
        <FilterField label="สินค้า" className="flex-[1_1_180px]">
          <Select
            value={filters.sku}
            onValueChange={(sku) => onFiltersChange({ sku })}
            options={data.skus.map((s) => ({ value: s, label: s === 'ALL' ? 'ทุกสินค้า' : s }))}
            className="h-11 w-full"
          />
        </FilterField>
        <FilterField label="เครื่องจักร" className="flex-[1_1_150px]">
          <Select
            value={filters.machine}
            onValueChange={(machine) => onFiltersChange({ machine })}
            options={data.machines.map((m) => ({ value: m, label: m === 'ALL' ? 'ทุกเครื่อง' : m }))}
            className="h-11 w-full"
          />
        </FilterField>
      </Card>

      <OperatorTable operators={operators} />
      <OperatorCharts operators={operators} />
      <OperatorQualityTable rows={data.quality} />
      <DevRulesBox rules={DEV_RULES} />
    </div>
  );
}
