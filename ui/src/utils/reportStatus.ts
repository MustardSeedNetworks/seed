import type { ReportInfo } from '../types/generated/reports-response';

const finishedStatuses: ReadonlySet<string> = new Set(['complete', 'failed', 'expired']);

/** Whether the generator is done with a report, whatever came of it. */
export function isReportFinished(report: ReportInfo): boolean {
  return finishedStatuses.has(report.status);
}
