import { lazy, type ComponentType } from 'react';

/** Lazily loads a named page export so each page ships as its own chunk. */
function page<Name extends string>(load: () => Promise<Record<Name, ComponentType>>, name: Name) {
  return lazy(async () => ({ default: (await load())[name] }));
}

export const HOME_PATH = '/m01';

export const PAGE_ROUTES = [
  { path: '/m01', Page: page(() => import('@/features/machine/M01OverviewPage'), 'M01OverviewPage') },
  { path: '/m02', Page: page(() => import('@/features/machine/M02MachineDetailPage'), 'M02MachineDetailPage') },
  { path: '/m03', Page: page(() => import('@/features/machine/M03ErpVsMachinePage'), 'M03ErpVsMachinePage') },
  { path: '/u01', Page: page(() => import('@/features/operators/U01OperatorsPage'), 'U01OperatorsPage') },
  { path: '/a01', Page: page(() => import('@/features/quality/A01DataIssuesPage'), 'A01DataIssuesPage') },
  { path: '/a02', Page: page(() => import('@/features/quality/A02QCStatusPage'), 'A02QCStatusPage') },
  { path: '/r01', Page: page(() => import('@/features/reports/R01ReportsPage'), 'R01ReportsPage') },
  { path: '/ai', Page: page(() => import('@/features/assistant/AiAssistantPlaceholderPage'), 'AiAssistantPlaceholderPage') },
];
