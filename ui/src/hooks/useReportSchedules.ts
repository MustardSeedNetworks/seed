/**
 * useReportSchedules owns the scheduled-report API calls (P-B5, #3209) for
 * ScheduledReportsCard.
 *
 * Schedules are Pro (`scheduled_reports`). Reads are open to every role;
 * create, edit and delete are operator-gated, so the card offers them only to
 * an operator. A refused schedule comes back with the reason naming the field,
 * which is returned to the editor as given.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import { reportLanguage } from '../lib/reportLanguage';
import type { ReportScheduleInfo } from '../types/generated/report-schedule-info';
import type { ReportScheduleRequest } from '../types/generated/report-schedule-request';
import type { ReportSchedulesResponse } from '../types/generated/report-schedules-response';
import type { ReportFormat } from './useReports';

const schedulesEndpoint = '/api/v1/report-schedules';

export type ReportTemplate =
  | 'executive'
  | 'vulnerability'
  | 'inventory'
  | 'performance'
  | 'summary'
  | 'capacity';

/**
 * The formats each template produces that the generator implements. Mirrors
 * the built-in templates in internal/reporting/services_template.go, less xlsx,
 * which a template may list but the generator cannot write.
 */
export const REPORT_TEMPLATE_FORMATS: Record<
  ReportTemplate,
  readonly [ReportFormat, ...ReportFormat[]]
> = {
  executive: ['pdf', 'html'],
  vulnerability: ['pdf', 'html', 'csv'],
  inventory: ['pdf', 'html', 'csv'],
  performance: ['pdf', 'html', 'json'],
  summary: ['pdf', 'json'],
  capacity: ['pdf', 'json'],
};

export const REPORT_TEMPLATES = Object.keys(REPORT_TEMPLATE_FORMATS) as ReportTemplate[];

export type ScheduleFrequency = 'daily' | 'weekly' | 'monthly';

/** The last day of the month a monthly schedule may name: every month has it. */
export const MAX_SCHEDULE_DAY_OF_MONTH = 28;

/**
 * A schedule as the editor holds it. Both day fields are kept so switching
 * frequency back and forth does not lose them; the request sends only the one
 * the frequency uses, which is the only shape the server accepts.
 */
export interface ScheduleDraft {
  name: string;
  template: ReportTemplate;
  format: ReportFormat;
  frequency: ScheduleFrequency;
  /** 0 is Sunday, as Go's time.Weekday counts. */
  dayOfWeek: number;
  dayOfMonth: number;
  /** HH:MM, 24-hour. */
  time: string;
  /** IANA zone name. */
  timezone: string;
  enabled: boolean;
  /**
   * The device group a schedule made through the API covers. The editor has no
   * field for it, and sends it back so that a save does not widen the report.
   */
  groupId?: string;
  /**
   * The language the reports are written in. Nobody is there to ask when a
   * schedule runs, so it is that of the user who set it up; an edit keeps it.
   */
  language: ReportScheduleRequest['language'];
}

/** The templates a schedule can limit to a device group. */
const GROUP_TEMPLATES: readonly ReportTemplate[] = ['summary', 'capacity'];

function browserTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

export function newScheduleDraft(): ScheduleDraft {
  return {
    name: '',
    template: 'executive',
    format: 'pdf',
    frequency: 'weekly',
    dayOfWeek: 1,
    dayOfMonth: 1,
    time: '06:00',
    timezone: browserTimezone(),
    enabled: true,
    language: reportLanguage(),
  };
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

export function scheduleTime(hour: number, minute: number): string {
  return `${pad2(hour)}:${pad2(minute)}`;
}

function isTemplate(value: string): value is ReportTemplate {
  return value in REPORT_TEMPLATE_FORMATS;
}

function isFrequency(value: string): value is ScheduleFrequency {
  return value === 'daily' || value === 'weekly' || value === 'monthly';
}

/** The editor's starting point for an existing schedule. */
export function draftFromSchedule(info: ReportScheduleInfo): ScheduleDraft {
  const defaults = newScheduleDraft();
  const template = isTemplate(info.template) ? info.template : defaults.template;
  const formats = REPORT_TEMPLATE_FORMATS[template];
  return {
    name: info.name,
    template,
    format: formats.find((f) => f === info.format) ?? formats[0],
    frequency: isFrequency(info.schedule.frequency) ? info.schedule.frequency : defaults.frequency,
    dayOfWeek: info.schedule.dayOfWeek ?? defaults.dayOfWeek,
    dayOfMonth: info.schedule.dayOfMonth ?? defaults.dayOfMonth,
    time: scheduleTime(info.schedule.hour, info.schedule.minute),
    timezone: info.schedule.timezone,
    enabled: info.enabled,
    language: info.language || defaults.language,
    ...(info.groupId ? { groupId: info.groupId } : {}),
  };
}

export function scheduleRequest(draft: ScheduleDraft): ReportScheduleRequest {
  const [hour, minute] = draft.time.split(':').map(Number);
  return {
    name: draft.name.trim(),
    template: draft.template,
    format: draft.format,
    schedule: {
      frequency: draft.frequency,
      ...(draft.frequency === 'weekly' ? { dayOfWeek: draft.dayOfWeek } : {}),
      ...(draft.frequency === 'monthly' ? { dayOfMonth: draft.dayOfMonth } : {}),
      hour: hour ?? 0,
      minute: minute ?? 0,
      timezone: draft.timezone.trim(),
    },
    enabled: draft.enabled,
    language: draft.language,
    ...(draft.groupId && GROUP_TEMPLATES.includes(draft.template)
      ? { groupId: draft.groupId }
      : {}),
  };
}

export interface UseReportSchedulesResult {
  schedules: ReportScheduleInfo[];
  loading: boolean;
  /** Why the list could not be loaded, or a schedule could not be deleted. */
  error: ActionErrorValue | null;
  /** Creates (id null) or replaces a schedule; resolves to the refusal, or null. */
  save: (id: string | null, draft: ScheduleDraft) => Promise<ActionErrorValue | null>;
  remove: (id: string) => Promise<void>;
}

export function useReportSchedules(): UseReportSchedulesResult {
  const [schedules, setSchedules] = useState<ReportScheduleInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ActionErrorValue | null>(null);

  const refresh = async (): Promise<void> => {
    await api
      .get<ReportSchedulesResponse>(schedulesEndpoint)
      .then((body) => {
        setSchedules(body.schedules);
        setError(null);
      })
      .catch((err: unknown) => {
        const failure = toApiError(err);
        logger.error(LogComponents.EXPORT, 'Failed to load report schedules', failure.message);
        setError(failure);
      });
    setLoading(false);
  };

  const save = async (
    id: string | null,
    draft: ScheduleDraft,
  ): Promise<ActionErrorValue | null> => {
    const body = scheduleRequest(draft);
    try {
      if (id === null) {
        await api.post(schedulesEndpoint, body);
      } else {
        await api.put(`${schedulesEndpoint}/${encodeURIComponent(id)}`, body);
      }
    } catch (err) {
      return toApiError(err);
    }
    await refresh();
    return null;
  };

  const remove = async (id: string): Promise<void> => {
    try {
      await api.delete(`${schedulesEndpoint}/${encodeURIComponent(id)}`);
    } catch (err) {
      const failure = toApiError(err);
      logger.error(LogComponents.EXPORT, 'Failed to delete report schedule', failure.message);
      setError(failure);
      return;
    }
    await refresh();
  };

  useEffect((): void => {
    void refresh();
  }, [refresh]);

  return { schedules, loading, error, save, remove };
}
