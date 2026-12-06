/**
 * Pilot-phase constants that the API does not provide yet. Replace them with
 * API data when more machines are onboarded.
 */
export const PILOT = {
  appVersion: 'v0.2',
  machine: { code: 'S-TW-21', name: 'เครื่องตีเกลียว' },
  erpDateRange: 'ERP 2026-01-06 → 2026-10-29',
  navBadges: { dataIssues: 115, pendingQc: 3 },
  defaults: { overviewMonth: '2026-09', detailDate: '2026-09-10', reportMonth: '2026-10' },
} as const;
