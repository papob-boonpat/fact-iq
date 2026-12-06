import {
  ChartColumn,
  ClipboardCheck,
  FileText,
  LayoutDashboard,
  SlidersHorizontal,
  Sparkles,
  TriangleAlert,
  Users,
  type LucideIcon,
} from 'lucide-react';
import { PILOT } from '@/shared/config/pilot';

export interface NavItem {
  path: string;
  label: string;
  icon: LucideIcon;
  code?: string;
  badge?: { text: string | number; className: string };
}

export const NAV_GROUPS: { group: string; items: NavItem[] }[] = [
  {
    group: 'ภาพรวมเครื่อง',
    items: [
      { path: '/m01', code: 'M01', label: 'ภาพรวม OEE', icon: LayoutDashboard },
      { path: '/m02', code: 'M02', label: 'รายละเอียดเครื่อง', icon: SlidersHorizontal },
      { path: '/m03', code: 'M03', label: 'ERP vs เครื่อง', icon: ChartColumn },
    ],
  },
  {
    group: 'บุคลากร',
    items: [{ path: '/u01', code: 'U01', label: 'พนักงาน', icon: Users }],
  },
  {
    group: 'หลังบ้าน',
    items: [
      {
        path: '/a01',
        label: 'ข้อมูลต้องแก้',
        icon: TriangleAlert,
        badge: { text: PILOT.navBadges.dataIssues, className: 'bg-[#fbe4e4] text-bad-ink' },
      },
      {
        path: '/a02',
        label: 'สถานะ QC',
        icon: ClipboardCheck,
        badge: { text: PILOT.navBadges.pendingQc, className: 'bg-[#fbefdf] text-warn-ink' },
      },
    ],
  },
  {
    group: 'รายงาน',
    items: [{ path: '/r01', code: 'R01', label: 'รายงาน / ส่งออก', icon: FileText }],
  },
];

/** Shown apart from the groups, as a highlighted entry. */
export const AI_ITEM: NavItem = { path: '/ai', label: 'ถาม AI', icon: Sparkles };
