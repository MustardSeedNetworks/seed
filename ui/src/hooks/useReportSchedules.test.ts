import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import type { ReportScheduleInfo } from '../types/generated/report-schedule-info';
import {
  draftFromSchedule,
  newScheduleDraft,
  scheduleRequest,
  useReportSchedules,
} from './useReportSchedules';

const mockPost = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
const mockPut = vi.fn<(path: string, body: unknown) => Promise<unknown>>();

vi.mock('../api', () => ({
  api: {
    get: (): Promise<unknown> => Promise.resolve({ schedules: [] }),
    post: (path: string, body: unknown): Promise<unknown> => mockPost(path, body),
    put: (path: string, body: unknown): Promise<unknown> => mockPut(path, body),
  },
}));

function info(schedule: ReportScheduleInfo['schedule']): ReportScheduleInfo {
  return {
    id: 's1',
    name: 'Weekly inventory',
    template: 'inventory',
    format: 'csv',
    schedule,
    enabled: false,
    language: 'en',
    createdAt: '2026-10-08T00:00:00Z',
    updatedAt: '2026-10-08T00:00:00Z',
  };
}

describe('scheduleRequest', () => {
  // The server refuses a day field the frequency does not use, so the draft's
  // spare one must never reach the wire.
  it.each([
    ['daily', {}],
    ['weekly', { dayOfWeek: 3 }],
    ['monthly', { dayOfMonth: 15 }],
  ] as const)('sends only the day field %s uses', (frequency, days) => {
    const req = scheduleRequest({
      ...newScheduleDraft(),
      name: '  Nightly  ',
      frequency,
      dayOfWeek: 3,
      dayOfMonth: 15,
      time: '23:05',
      timezone: ' Europe/Berlin ',
    });
    expect(req).toEqual({
      name: 'Nightly',
      template: 'executive',
      format: 'pdf',
      schedule: { frequency, ...days, hour: 23, minute: 5, timezone: 'Europe/Berlin' },
      enabled: true,
      language: 'en',
    });
  });
});

describe('draftFromSchedule', () => {
  // Made through the API: the editor used to open it as an executive report on
  // every device, and a save made that so.
  it.each(['summary', 'capacity'] as const)(
    'keeps a %s schedule and its device group',
    (template) => {
      const stored = {
        ...info({ frequency: 'daily', hour: 6, minute: 0, timezone: 'UTC' }),
        template,
        format: 'json',
        groupId: 'g1',
      };
      const draft = draftFromSchedule(stored);
      expect(scheduleRequest(draft)).toMatchObject({ template, format: 'json', groupId: 'g1' });
      // The server refuses a group on the other templates.
      expect(scheduleRequest({ ...draft, template: 'inventory' })).not.toHaveProperty('groupId');
    },
  );

  it('round-trips a stored schedule through the editor unchanged', () => {
    const stored = info({
      frequency: 'monthly',
      dayOfMonth: 28,
      hour: 7,
      minute: 30,
      timezone: 'UTC',
    });
    const draft = draftFromSchedule(stored);
    expect(draft.time).toBe('07:30');
    expect(scheduleRequest(draft)).toEqual({
      name: stored.name,
      template: 'inventory',
      format: 'csv',
      schedule: stored.schedule,
      enabled: false,
      language: 'en',
    });
  });

  // Stored before schedules had a language; the generated type cannot say so.
  it('gives a schedule without a language the one in use, so that a save repairs it', async () => {
    const stored = info({ frequency: 'daily', hour: 6, minute: 0, timezone: 'UTC' });
    Object.assign(stored, { language: '' });
    await i18n.changeLanguage('es');
    try {
      expect(scheduleRequest(draftFromSchedule(stored)).language).toBe('es');
    } finally {
      await i18n.changeLanguage('en');
    }
  });

  it('falls back to a format the template produces', () => {
    const draft = draftFromSchedule({
      ...info({ frequency: 'daily', hour: 0, minute: 0, timezone: 'UTC' }),
      format: 'xlsx',
    });
    expect(draft.format).toBe('pdf');
  });
});

describe('useReportSchedules', () => {
  it('sets a new schedule up in the language in use, and leaves it alone on an edit', async () => {
    mockPost.mockResolvedValue({});
    mockPut.mockResolvedValue({});
    await i18n.changeLanguage('es');
    try {
      const { result } = renderHook(() => useReportSchedules());
      await waitFor(() => expect(result.current.loading).toBe(false));
      const draft = { ...newScheduleDraft(), name: 'Nightly' };
      await act(async () => {
        await result.current.save(null, draft);
        await result.current.save(
          's1',
          draftFromSchedule(info({ frequency: 'daily', hour: 6, minute: 0, timezone: 'UTC' })),
        );
      });
      expect(mockPost).toHaveBeenCalledWith(
        '/api/v1/report-schedules',
        expect.objectContaining({ language: 'es' }),
      );
      expect(mockPut.mock.calls[0]?.[1]).toHaveProperty('language', 'en');
    } finally {
      await i18n.changeLanguage('en');
    }
  });
});
