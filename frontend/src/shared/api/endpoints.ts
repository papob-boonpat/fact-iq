import type {
  A01IssuesResponse,
  A02QCStatusResponse,
  IssueFilter,
  M01OverviewResponse,
  M02DetailResponse,
  M03ComparisonResponse,
  R01ReportResponse,
  ReportDataset,
  U01OperatorsResponse,
} from './types';

/** A URL that remembers the type of its JSON response. */
export type Endpoint<T> = string & { readonly __response?: T };

function endpoint<T>(path: string, query?: Record<string, string>): Endpoint<T> {
  const search = query ? `?${new URLSearchParams(query)}` : '';
  return `/api/v1${path}${search}`;
}

export const endpoints = {
  login: () => endpoint('/auth/login'),
  logout: () => endpoint('/auth/logout'),
  me: () => endpoint('/auth/me'),
  overview: (month: string) => endpoint<M01OverviewResponse>('/m01/overview', { month }),
  machineDetail: (date: string) => endpoint<M02DetailResponse>('/m02/detail', { date }),
  comparison: () => endpoint<M03ComparisonResponse>('/m03/comparison'),
  operators: (sku: string, mc: string) => endpoint<U01OperatorsResponse>('/u01/operators', { sku, mc }),
  dataIssues: (issueType: IssueFilter) =>
    endpoint<A01IssuesResponse>('/a01/issues', { issue_type: issueType }),
  qcStatus: () => endpoint<A02QCStatusResponse>('/a02/qc-status'),
  report: (dataset: ReportDataset, month: string) =>
    endpoint<R01ReportResponse>('/r01/report', { dataset, month }),
  reportExport: (dataset: ReportDataset, month: string, format: 'csv' | 'xlsx' = 'csv') =>
    endpoint('/r01/export', { dataset, month, format }),
};
