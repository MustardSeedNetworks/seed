/**
 * ScheduledReportsCard lists the report schedules (P-B5, #3209) and, for an
 * operator, creates, edits and deletes them. Each run lands in the Reports
 * card beside it.
 *
 * Presentational over its props like ReportsCard: the data and the actions
 * come from useReportSchedules. The editor is local state; a refused save keeps
 * it open with the server's reason, shown as given.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card, CardDivider, CardRow } from '@mustardseednetworks/ui-shared/Card';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import {
  draftFromSchedule,
  MAX_SCHEDULE_DAY_OF_MONTH,
  newScheduleDraft,
  REPORT_TEMPLATE_FORMATS,
  REPORT_TEMPLATES,
  type ReportTemplate,
  type ScheduleDraft,
  type ScheduleFrequency,
  scheduleTime,
} from '../../hooks/useReportSchedules';
import { cn, spacing } from '../../styles/theme';
import type { ReportScheduleInfo } from '../../types/generated/report-schedule-info';
import { ApiActionError } from '../ui/ApiActionError';

export interface ScheduledReportsCardProps {
  schedules: ReportScheduleInfo[];
  loading?: boolean;
  error?: ActionErrorValue | null;
  /** Undefined for a viewer: schedules are operator-gated. Resolves to the refusal. */
  onSave?: (id: string | null, draft: ScheduleDraft) => Promise<ActionErrorValue | null>;
  onDelete?: (id: string) => void;
}

const FREQUENCIES: readonly ScheduleFrequency[] = ['daily', 'weekly', 'monthly'];
const WEEKDAYS = [0, 1, 2, 3, 4, 5, 6] as const;
const MONTH_DAYS = Array.from({ length: MAX_SCHEDULE_DAY_OF_MONTH }, (_, i) => i + 1);

/** 2023-01-01 was a Sunday, so day n of that week is weekday n. */
function weekdayName(day: number, locale: string): string {
  return new Intl.DateTimeFormat(locale, { weekday: 'long', timeZone: 'UTC' }).format(
    Date.UTC(2023, 0, 1 + day),
  );
}

function cardStatus(
  schedules: ReportScheduleInfo[],
  loading: boolean,
  error: ActionErrorValue | null,
): CardStatus {
  if (loading) {
    return 'loading';
  }
  if (error) {
    return 'error';
  }
  if (schedules.some((s) => s.enabled && s.lastOutcome?.result === 'failed')) {
    return 'error';
  }
  return schedules.some((s) => s.enabled) ? 'success' : 'unknown';
}

/** A run this long after it was due is worth telling: a minute is the scheduler's own step. */
const LATE_MS = 60 * 60 * 1000;

/** How the last run went and, when it failed, why and what to do. */
function LastRun({ schedule }: { schedule: ReportScheduleInfo }): JSX.Element | null {
  const { t } = useTranslation('cards');
  const locale = useLocale();
  const { id, lastRun, lastOutcome } = schedule;
  if (!lastRun) {
    return null;
  }
  const at = (time: string): string => new Date(time).toLocaleString(locale);
  const due = lastOutcome?.due;
  const reason = lastOutcome?.reason;
  const values = { id, minutes: lastOutcome?.minutes, path: lastOutcome?.path };
  return (
    <div data-testid={`schedule-last-run-${id}`}>
      <CardRow
        label={t('reportSchedules.outcome.lastRun')}
        value={
          lastOutcome
            ? t(`reportSchedules.outcome.${lastOutcome.result}`, { time: at(lastRun) })
            : at(lastRun)
        }
        status={lastOutcome?.result === 'failed' ? 'error' : undefined}
      />
      {due && Date.parse(lastRun) - Date.parse(due) > LATE_MS ? (
        <p className="caption text-text-muted">
          {t('reportSchedules.outcome.late', { due: at(due), ran: at(lastRun) })}
        </p>
      ) : null}
      {reason ? (
        <ApiActionError
          error={{
            message: t(`reportSchedules.outcome.reasons.${reason}.message`, values),
            hint: t(`reportSchedules.outcome.reasons.${reason}.hint`, values),
          }}
          data-testid={`schedule-failure-${id}`}
        />
      ) : null}
    </div>
  );
}

interface EditorProps {
  initial: ScheduleDraft;
  onSave: (draft: ScheduleDraft) => Promise<ActionErrorValue | null>;
  onCancel: () => void;
}

function ScheduleEditor({ initial, onSave, onCancel }: EditorProps): JSX.Element {
  const { t, i18n } = useTranslation('cards');
  const [draft, setDraft] = useState(initial);
  const [refusal, setRefusal] = useState<ActionErrorValue | null>(null);
  const [saving, setSaving] = useState(false);

  const edit = (patch: Partial<ScheduleDraft>): void => {
    setDraft((current) => ({ ...current, ...patch }));
    setRefusal(null);
  };

  const submit = async (): Promise<void> => {
    setSaving(true);
    setRefusal(null);
    const refused = await onSave(draft);
    setSaving(false);
    setRefusal(refused);
  };

  return (
    <div data-testid="schedule-editor" className={cn('stack-sm', spacing.margin.top.inline)}>
      <FormField id="schedule-name" label={t('reportSchedules.name')}>
        {(control) => (
          <Input
            {...control}
            data-testid="schedule-name"
            type="text"
            autoComplete="off"
            value={draft.name}
            onChange={(e): void => edit({ name: e.target.value })}
          />
        )}
      </FormField>

      <div className="flex flex-wrap gap-default">
        <FormField id="schedule-template" label={t('reportSchedules.template')}>
          {(control) => (
            <Select
              {...control}
              data-testid="schedule-template"
              value={draft.template}
              onValueChange={(value): void => {
                const template = value as ReportTemplate;
                const formats = REPORT_TEMPLATE_FORMATS[template];
                // Keep the format when the new template produces it.
                edit({
                  template,
                  format: formats.includes(draft.format) ? draft.format : formats[0],
                });
              }}
              options={REPORT_TEMPLATES.map((template) => ({
                value: template,
                label: t(`reportSchedules.templates.${template}`),
              }))}
            />
          )}
        </FormField>
        <FormField id="schedule-format" label={t('reportSchedules.format')}>
          {(control) => (
            <Select
              {...control}
              data-testid="schedule-format"
              value={draft.format}
              onValueChange={(value): void => {
                const format = REPORT_TEMPLATE_FORMATS[draft.template].find((f) => f === value);
                if (format) {
                  edit({ format });
                }
              }}
              options={REPORT_TEMPLATE_FORMATS[draft.template].map((format) => ({
                value: format,
                label: format.toUpperCase(),
              }))}
            />
          )}
        </FormField>
      </div>

      <div className="flex flex-wrap gap-default">
        <FormField id="schedule-frequency" label={t('reportSchedules.frequency')}>
          {(control) => (
            <Select
              {...control}
              data-testid="schedule-frequency"
              value={draft.frequency}
              onValueChange={(value): void => edit({ frequency: value as ScheduleFrequency })}
              options={FREQUENCIES.map((frequency) => ({
                value: frequency,
                label: t(`reportSchedules.frequencies.${frequency}`),
              }))}
            />
          )}
        </FormField>
        {draft.frequency === 'weekly' ? (
          <FormField id="schedule-day-of-week" label={t('reportSchedules.dayOfWeek')}>
            {(control) => (
              <Select
                {...control}
                data-testid="schedule-day-of-week"
                value={String(draft.dayOfWeek)}
                onValueChange={(value): void => edit({ dayOfWeek: Number(value) })}
                options={WEEKDAYS.map((day) => ({
                  value: String(day),
                  label: weekdayName(day, i18n.language),
                }))}
              />
            )}
          </FormField>
        ) : null}
        {draft.frequency === 'monthly' ? (
          <FormField id="schedule-day-of-month" label={t('reportSchedules.dayOfMonth')}>
            {(control) => (
              <Select
                {...control}
                data-testid="schedule-day-of-month"
                value={String(draft.dayOfMonth)}
                onValueChange={(value): void => edit({ dayOfMonth: Number(value) })}
                options={MONTH_DAYS.map((day) => ({ value: String(day), label: String(day) }))}
              />
            )}
          </FormField>
        ) : null}
        <FormField id="schedule-time" label={t('reportSchedules.time')} required>
          {(control) => (
            <Input
              {...control}
              data-testid="schedule-time"
              type="time"
              required={true}
              value={draft.time}
              onChange={(e): void => edit({ time: e.target.value })}
            />
          )}
        </FormField>
      </div>

      <FormField id="schedule-timezone" label={t('reportSchedules.timezone')}>
        {(control) => (
          <Input
            {...control}
            data-testid="schedule-timezone"
            type="text"
            autoComplete="off"
            value={draft.timezone}
            onChange={(e): void => edit({ timezone: e.target.value })}
          />
        )}
      </FormField>

      <Checkbox
        id="schedule-enabled"
        data-testid="schedule-enabled"
        label={t('reportSchedules.enabled')}
        checked={draft.enabled}
        onChange={(enabled): void => edit({ enabled })}
      />

      <ApiActionError
        error={refusal}
        onRetry={(): void => void submit()}
        data-testid="schedule-error"
      />

      <div className="flex gap-compact">
        <Button
          variant="primary"
          size="sm"
          loading={saving}
          // Nothing to send without a name, or an hour once the time is cleared.
          disabled={draft.name.trim() === '' || draft.time === ''}
          onClick={(): void => void submit()}
          data-testid="schedule-save"
        >
          {t('reportSchedules.save')}
        </Button>
        <Button size="sm" variant="ghost" onClick={onCancel} data-testid="schedule-cancel">
          {t('reportSchedules.cancel')}
        </Button>
      </div>
    </div>
  );
}

export function ScheduledReportsCard({
  schedules,
  loading = false,
  error = null,
  onSave,
  onDelete,
}: ScheduledReportsCardProps): JSX.Element {
  const { t, i18n } = useTranslation('cards');
  const locale = useLocale();
  const statusLabel = useCardStatusLabel();
  const status = cardStatus(schedules, loading, error);
  // null id: a new schedule. Only one editor is open at a time.
  const [editing, setEditing] = useState<{ id: string | null; draft: ScheduleDraft } | null>(null);

  const cadence = (s: ReportScheduleInfo): string => {
    const time = scheduleTime(s.schedule.hour, s.schedule.minute);
    const zone = s.schedule.timezone;
    switch (s.schedule.frequency) {
      case 'weekly':
        return t('reportSchedules.cadence.weekly', {
          day: weekdayName(s.schedule.dayOfWeek ?? 0, i18n.language),
          time,
          zone,
        });
      case 'monthly':
        return t('reportSchedules.cadence.monthly', { day: s.schedule.dayOfMonth, time, zone });
      default:
        return t('reportSchedules.cadence.daily', { time, zone });
    }
  };

  const editor =
    editing && onSave ? (
      <ScheduleEditor
        // A fresh editor per target, so its draft starts from that schedule.
        key={editing.id ?? 'new'}
        initial={editing.draft}
        onSave={async (draft) => {
          const refused = await onSave(editing.id, draft);
          if (refused === null) {
            setEditing(null);
          }
          return refused;
        }}
        onCancel={(): void => setEditing(null)}
      />
    ) : null;

  return (
    <Card
      title={t('reportSchedules.title')}
      status={status}
      statusLabel={statusLabel(status)}
      headerAction={
        onSave && editing === null ? (
          <Button
            variant="primary"
            size="sm"
            onClick={(): void => setEditing({ id: null, draft: newScheduleDraft() })}
            data-testid="schedule-new"
          >
            {t('reportSchedules.new')}
          </Button>
        ) : undefined
      }
    >
      <p className="caption text-text-muted">{t('reportSchedules.description')}</p>
      <ApiActionError error={error} data-testid="schedules-error" />

      {editing?.id === null ? editor : null}

      {!error && schedules.length === 0 && !loading && editing === null ? (
        <p data-testid="schedules-empty" className={cn('caption', spacing.margin.top.inline)}>
          {t('reportSchedules.empty')}
        </p>
      ) : null}

      {schedules.map((s, index) => (
        <div key={s.id} data-testid="schedule-row">
          {index > 0 ? <CardDivider /> : null}
          <CardRow
            label={s.name}
            value={`${t(`reportSchedules.templates.${s.template}`, { defaultValue: s.template })} · ${s.format.toUpperCase()}`}
          />
          <CardRow label={t('reportSchedules.when')} value={cadence(s)} />
          <CardRow
            label={t('reportSchedules.nextRun')}
            value={
              s.enabled && s.nextRun
                ? new Date(s.nextRun).toLocaleString(locale)
                : t('reportSchedules.paused')
            }
          />
          <LastRun schedule={s} />
          {editing?.id === s.id ? (
            editor
          ) : onSave && onDelete && editing === null ? (
            <div className={cn('flex gap-compact', spacing.margin.top.inline)}>
              <Button
                variant="ghost"
                size="sm"
                onClick={(): void => setEditing({ id: s.id, draft: draftFromSchedule(s) })}
                data-testid={`schedule-edit-${s.id}`}
              >
                {t('reportSchedules.edit')}
              </Button>
              <Button
                variant="destructive"
                size="sm"
                onClick={(): void => onDelete(s.id)}
                data-testid={`schedule-delete-${s.id}`}
              >
                {t('reportSchedules.delete')}
              </Button>
            </div>
          ) : null}
        </div>
      ))}
    </Card>
  );
}
