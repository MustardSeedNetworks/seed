/**
 * autotestHelpCoverage.test.ts — every AutoTest finding has a fix link that
 * opens a real HelpDrawer section (seed#4132).
 *
 * The TypeScript tables already fail the build for a reason missing from the
 * generated union; this reads the published schema at run time as well, so a
 * schema regenerated without the UI types being regenerated is caught too.
 */
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import i18next from 'i18next';
import { describe, expect, it } from 'vitest';
import {
  type AutotestReason,
  type AutotestStage,
  helpSectionFor,
  REASON_HELP,
  STAGE_HELP,
} from '../../pages/autotest/autotestHelp';
import { helpSections } from './helpSections';
import '../../i18n/helpTexts';

const schemaPath = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '../../../../docs/schemas/api/autotest-response.schema.json',
);

interface StageSchema {
  properties: { stage: { enum: string[] }; reason: { enum: string[] } };
}
const schema = JSON.parse(readFileSync(schemaPath, 'utf8')) as {
  $defs: { StageReport: StageSchema };
};
const schemaReasons = schema.$defs.StageReport.properties.reason.enum;
const schemaStages = schema.$defs.StageReport.properties.stage.enum;
const sectionIds = new Set(helpSections.map((section) => section.id));

describe('AutoTest fix links', () => {
  it('maps every reason and stage the schema publishes', () => {
    expect(new Set(Object.keys(REASON_HELP))).toEqual(new Set(schemaReasons));
    expect(new Set(Object.keys(STAGE_HELP))).toEqual(new Set(schemaStages));
  });

  it('opens an existing section for every stage and reason', () => {
    const dangling: string[] = [];
    for (const stage of schemaStages as AutotestStage[]) {
      for (const reason of schemaReasons as AutotestReason[]) {
        const id = helpSectionFor(stage, reason);
        if (!sectionIds.has(id)) {
          dangling.push(`${stage}/${reason} -> ${id}`);
        }
      }
    }
    expect(dangling).toEqual([]);
  });

  it.each(['en', 'es'])('titles every linked section in %s', (language) => {
    const targets = new Set([
      ...Object.values(STAGE_HELP),
      ...Object.values(REASON_HELP).filter((id): id is string => id !== null),
    ]);
    for (const id of targets) {
      const title: unknown = i18next.getResource(language, 'help', `sections.${id}`);
      expect(typeof title, `${language}:${id}`).toBe('string');
    }
  });

  it('sends a shared reason to the stage that gave it', () => {
    expect(helpSectionFor('dns', 'slow')).toBe('dns');
    expect(helpSectionFor('gateway', 'slow')).toBe('gateway');
    expect(helpSectionFor('internet', 'unreachable')).toBe('internet');
    expect(helpSectionFor('link', 'error')).toBe('autotest');
  });
});
