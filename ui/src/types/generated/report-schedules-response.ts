/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface ReportSchedulesResponse {
  schedules: ReportScheduleInfo[];
}
export interface ReportScheduleInfo {
  id: string;
  name: string;
  template: string;
  format: string;
  schedule: Schedule;
  enabled: boolean;
  groupId?: string;
  language: 'en' | 'es';
  lastRun?: string;
  lastOutcome?: ReportRunOutcome;
  nextRun?: string;
  createdAt: string;
  updatedAt: string;
}
export interface Schedule {
  frequency: string;
  dayOfWeek?: number;
  dayOfMonth?: number;
  hour: number;
  minute: number;
  timezone: string;
}
export interface ReportRunOutcome {
  result: 'running' | 'worked' | 'failed';
  due?: string;
  reason?: 'noLanguage' | 'groupUnavailable' | 'tookTooLong' | 'diskFull' | 'notWritable' | 'interrupted' | 'other';
  minutes?: number;
  path?: string;
}
