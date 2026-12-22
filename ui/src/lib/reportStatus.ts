import type { ReportInfo } from '../types/generated/reports-response';

/** Whether Seed is still working on a report, or has yet to start. */
export function isUnfinished(report: ReportInfo): boolean {
  return report.status === 'pending' || report.status === 'generating';
}
