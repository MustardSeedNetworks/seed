/**
 * Holds seed's UI to the fleet's shared controls and scale (UI-C-GATE-FLEET).
 *
 * ui-shared's checker finds raw controls, off-scale type, literal colours and
 * local copies of shared classes. The baseline is the debt seed still owes,
 * per file and rule; the check fails when a count rises and when it falls
 * without the baseline being lowered, so the debt only goes down.
 *
 * After paying some down, rewrite the baseline with
 *   UPDATE_UI_CONFORMANCE=1 npx vitest run src/test/uiConformance.test.ts
 */
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
  assertUiConformance,
  type ConformanceBaseline,
  conformanceCounts,
  findUiConformance,
  formatBaseline,
} from '@mustardseednetworks/ui-shared/test/uiConformance';
import { expect, it } from 'vitest';

const root = resolve(import.meta.dirname, '../..');
const baselinePath = resolve(root, 'ui-conformance-baseline.json');

it('raises no UI conformance debt above the baseline', () => {
  const findings = findUiConformance({
    root,
    dirs: ['src'],
    allow: [
      {
        file: 'src/hooks/useReportSchedules.ts',
        rule: 'locale-blind-format',
        reason: "Reads the browser's time zone; formats nothing.",
      },
    ],
  });
  if (process.env.UPDATE_UI_CONFORMANCE) {
    writeFileSync(baselinePath, formatBaseline(conformanceCounts(findings)));
  }
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8')) as ConformanceBaseline;
  expect(() => assertUiConformance(findings, baseline)).not.toThrow();
});
