/**
 * useReports owns the reports API calls for ReportsCard.
 *
 * Kept apart from the card so the card stays a pure render of its props, and so
 * the mapping from the wire shape to those props has somewhere to be tested.
 */
import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import { LogComponents, logger } from '../lib/logger';
import { isUnfinished } from '../lib/reportStatus';
import type { ReportInfo, ReportsResponse } from '../types/generated/reports-response';

const reportsEndpoint = '/api/v1/reports';

/** How often the list is read again while a report is not finished. */
export const REPORT_REFRESH_MS = 5000;

/** Report formats the generator implements. xlsx and md are defined but not. */
export type ReportFormat = 'pdf' | 'html' | 'csv' | 'json';

export interface UseReportsResult {
  reports: ReportInfo[];
  loading: boolean;
  /** Why the list could not be loaded. */
  error: ActionErrorValue | null;
  /** Why the last generate or delete failed; kept until the next attempt. */
  actionError: ActionErrorValue | null;
  generating: boolean;
  refresh: () => Promise<void>;
  generate: (type: string, format: ReportFormat) => Promise<void>;
  remove: (id: string) => Promise<void>;
}

function isReportsResponse(value: unknown): value is ReportsResponse {
  return (
    typeof value === 'object' &&
    value !== null &&
    Array.isArray((value as { reports?: unknown }).reports)
  );
}

export function useReports(): UseReportsResult {
  const [reports, setReports] = useState<ReportInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);
  const [generating, setGenerating] = useState(false);
  const action = useApiActionError([]);

  const refresh = async () => {
    setLoading(true);
    await api
      .get<unknown>(reportsEndpoint)
      .then((body) => {
        setReports(isReportsResponse(body) ? body.reports : []);
        setError(null);
      })
      .catch((thrown: unknown) => {
        const failure = toApiError(thrown);
        logger.error(LogComponents.EXPORT, 'Failed to load reports', failure.message);
        setReports([]);
        setError(failure);
      });
    setLoading(false);
  };

  const generate = async (type: string, format: ReportFormat) => {
    setGenerating(true);
    // Through the api client, not a raw fetch: the client attaches the
    // X-CSRF-Token this route requires.
    const result = await action.run(() =>
      api.post(`${reportsEndpoint}/generate`, { type, format }),
    );
    if (result.ok) {
      // 202: the record exists, the file does not yet. Re-read rather than
      // trusting the snapshot, so the row shows its real current status.
      await refresh();
    } else {
      logger.error(LogComponents.EXPORT, 'Failed to generate report', result.error.message);
    }
    setGenerating(false);
  };

  const remove = async (id: string) => {
    const result = await action.run(() =>
      api.delete(`${reportsEndpoint}/${encodeURIComponent(id)}`),
    );
    if (result.ok) {
      await refresh();
    } else {
      logger.error(LogComponents.EXPORT, 'Failed to delete report', result.error.message);
    }
  };

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // Reports are generated one at a time, so a new one can wait for minutes. The
  // list follows it without showing the card as loading each time.
  const unfinished = reports.some(isUnfinished);
  useEffect(() => {
    if (!unfinished) {
      return;
    }
    const timer = setInterval(() => {
      api
        .get<unknown>(reportsEndpoint)
        .then((body) => {
          if (isReportsResponse(body)) {
            setReports(body.reports);
          }
        })
        .catch((thrown: unknown) => {
          logger.warn(
            LogComponents.EXPORT,
            'Failed to refresh reports',
            toApiError(thrown).message,
          );
        });
    }, REPORT_REFRESH_MS);
    return () => clearInterval(timer);
  }, [unfinished]);

  return {
    reports,
    loading,
    error,
    actionError: action.error,
    generating,
    refresh,
    generate,
    remove,
  };
}
