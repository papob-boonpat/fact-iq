import type { DataIssueRow } from '@/shared/api/types';
import { toCsvBlob } from '@/shared/lib/csv';

const HEADER = ['ประเด็น', 'erp_row_id', 'Lot', 'เครื่อง', 'พนักงาน', 'เริ่ม', 'รายละเอียด'];

export function buildIssuesCsv(rows: DataIssueRow[]): Blob {
  return toCsvBlob(
    HEADER,
    rows.map((r) => [r.issue_type, r.erp_row_id, r.lot, r.machine, r.operator, r.started_at, r.detail]),
  );
}
