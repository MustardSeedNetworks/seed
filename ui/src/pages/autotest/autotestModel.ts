/**
 * autotestModel — the pure rules behind the AutoTest page (seed#4132): how a
 * verdict reads in the rollup, which stage the headline names, and which
 * earlier record a re-test is compared against.
 */

import type { StatusTone } from '@mustardseednetworks/ui-shared/StatusPill';
import type { RollupState } from '@mustardseednetworks/ui-shared/StatusRollup';
import type { Report, StageReport } from '../../types/generated/autotest-response';

export type Outcome = StageReport['outcome'];
export type Verdict = Report['verdict'];

export const ROLLUP_STATE: Record<Verdict, RollupState> = {
  pass: 'ok',
  warn: 'warn',
  fail: 'crit',
  unknown: 'unknown',
};

/** Skipped is not a verdict: the stage had nothing to answer, which is information, not doubt. */
export const OUTCOME_TONE: Record<Outcome, StatusTone> = {
  pass: 'success',
  warn: 'warning',
  fail: 'error',
  unknown: 'unknown',
  skipped: 'info',
};

/**
 * headlineStage is the stage the rollup names: the first stage whose outcome
 * is the verdict. A passing run, or one in which nothing answered, names none.
 */
export function headlineStage(report: Report): StageReport | undefined {
  if (report.verdict === 'pass') {
    return undefined;
  }
  return report.stages.find((stage) => stage.outcome === report.verdict);
}

/** countOutcomes tallies the stages by outcome, for the rollup's figures. */
export function countOutcomes(report: Report): Record<Outcome, number> {
  const counts: Record<Outcome, number> = { pass: 0, warn: 0, fail: 0, unknown: 0, skipped: 0 };
  for (const stage of report.stages) {
    counts[stage.outcome] += 1;
  }
  return counts;
}

/** A run is labelled when it carries a jack label or an asset tag. */
export function isLabelled(report: Report): boolean {
  return Boolean(report.jackLabel || report.assetTag);
}

/**
 * previousRecord is the record a re-test is compared with. The server links
 * a labelled run to the newest earlier run of the same jack label and asset
 * tag when it keeps it; a link to a record not held here compares nothing.
 */
export function previousRecord(records: readonly Report[], report: Report): Report | undefined {
  return report.previousId ? records.find((r) => r.id === report.previousId) : undefined;
}

/** beforeOutcomes maps each stage of the earlier run to its outcome. */
export function beforeOutcomes(before: Report): Map<StageReport['stage'], Outcome> {
  return new Map(before.stages.map((stage) => [stage.stage, stage.outcome]));
}

/**
 * expectedVlanOf recovers the expected VLAN a run was given, which the VLAN
 * stage records as a reading, so a re-test asks the same question.
 */
export function expectedVlanOf(report: Report): number | undefined {
  const reading = report.stages
    .find((stage) => stage.stage === 'vlan')
    ?.readings?.find((r) => r.label === 'expectedVlan');
  const vlan = reading ? Number.parseInt(reading.value, 10) : Number.NaN;
  return Number.isInteger(vlan) && vlan > 0 && vlan <= 4094 ? vlan : undefined;
}
