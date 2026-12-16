import { describe, expect, it } from 'vitest';
import type { Report, StageReport } from '../../types/generated/autotest-response';
import { expectedVlanOf, headlineStage, previousRecord, ROLLUP_STATE } from './autotestModel';

function stage(
  name: StageReport['stage'],
  outcome: StageReport['outcome'],
  reason: StageReport['reason'] = 'ok',
): StageReport {
  return { stage: name, outcome, reason, durationMs: 1 };
}

function report(over: Partial<Report>): Report {
  return {
    id: 'r',
    interface: 'eth0',
    verdict: 'pass',
    startedAt: '2026-12-14T12:00:00Z',
    durationMs: 10,
    stages: [],
    ...over,
  };
}

describe('ROLLUP_STATE', () => {
  it('reads each verdict as the rollup state the shell knows', () => {
    expect(ROLLUP_STATE).toEqual({ pass: 'ok', warn: 'warn', fail: 'crit', unknown: 'unknown' });
  });
});

describe('headlineStage', () => {
  it.each([
    {
      name: 'names the first failing stage, not a warning before it',
      r: report({
        verdict: 'fail',
        stages: [stage('link', 'warn', 'halfDuplex'), stage('dhcp', 'fail', 'noAddress')],
      }),
      want: 'dhcp',
    },
    {
      name: 'names the stage that could not be checked',
      r: report({
        verdict: 'unknown',
        stages: [stage('link', 'pass'), stage('dns', 'unknown', 'error')],
      }),
      want: 'dns',
    },
    {
      name: 'names none when the run passed',
      r: report({ verdict: 'pass', stages: [stage('link', 'pass')] }),
      want: undefined,
    },
    {
      name: 'names none when nothing answered',
      r: report({ verdict: 'unknown', stages: [stage('vlan', 'skipped', 'notAdvertised')] }),
      want: undefined,
    },
  ])('$name', ({ r, want }) => {
    expect(headlineStage(r)?.stage).toBe(want);
  });
});

describe('previousRecord', () => {
  const prev = report({ id: 'prev', jackLabel: 'J1', startedAt: '2026-12-14T11:00:00Z' });
  it.each([
    {
      name: 'follows the link the server stored',
      records: [report({ id: 'now', previousId: 'prev' }), prev],
      r: report({ id: 'now', previousId: 'prev' }),
      want: 'prev',
    },
    {
      name: 'has none for a run that re-tests nothing',
      records: [report({ id: 'now' }), prev],
      r: report({ id: 'now' }),
      want: undefined,
    },
    {
      name: 'has none when the linked record is not held here',
      records: [report({ id: 'now', previousId: 'gone' })],
      r: report({ id: 'now', previousId: 'gone' }),
      want: undefined,
    },
  ])('$name', ({ records, r, want }) => {
    expect(previousRecord(records, r)?.id).toBe(want);
  });
});

describe('expectedVlanOf', () => {
  it.each([
    { name: 'recovers the expected VLAN', value: '30', want: 30 },
    { name: 'ignores a value out of range', value: '5000', want: undefined },
    { name: 'ignores a value that is not a number', value: 'x', want: undefined },
  ])('$name', ({ value, want }) => {
    const r = report({
      stages: [
        {
          ...stage('vlan', 'pass'),
          readings: [
            { label: 'nativeVlan', value: '30' },
            { label: 'expectedVlan', value },
          ],
        },
      ],
    });
    expect(expectedVlanOf(r)).toBe(want);
  });

  it('has none when the run named no VLAN', () => {
    expect(expectedVlanOf(report({ stages: [stage('vlan', 'skipped', 'notAdvertised')] }))).toBe(
      undefined,
    );
  });
});
