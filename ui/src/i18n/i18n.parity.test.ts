/**
 * i18n.parity.test.ts — locks en/es locale parity in CI.
 *
 * Key parity, namespace coverage and do-not-translate compliance run through
 * ui-shared's describeI18nParity, with seed's own DNT_TERMS. Seed adds one
 * rule of its own below: Wi-Fi is spelled one way.
 */

import { describeI18nParity } from '@mustardseednetworks/ui-shared/test/i18nParity';
import { describe, expect, it } from 'vitest';

import { DNT_TERMS } from './dnt';
import { namespaces } from './index';

type Json = string | number | boolean | null | Json[] | { [k: string]: Json };

// Read from disk rather than listed by hand: a hand list skipped `pages`, the
// namespace every page title is drawn from (seed#2639). The Go side serves
// `api` and `validation`, which the UI never loads, so the runtime namespace
// list cannot stand in for this one either.
const EN = import.meta.glob<Json>('@locales/en/*.json', { eager: true, import: 'default' });
const ES = import.meta.glob<Json>('@locales/es/*.json', { eager: true, import: 'default' });

describeI18nParity({
  reference: EN,
  translations: { es: ES },
  namespaces,
  doNotTranslate: DNT_TERMS,
});

function flatStringEntries(node: Json, prefix = ''): [string, string][] {
  if (typeof node === 'string') return [[prefix, node]];
  if (node === null || typeof node !== 'object') return [];
  if (Array.isArray(node)) {
    return node.flatMap((v, i) => flatStringEntries(v, `${prefix}[${i}]`));
  }
  return Object.entries(node).flatMap(([k, v]) =>
    flatStringEntries(v, prefix === '' ? k : `${prefix}.${k}`),
  );
}

const namespaceOf = (path: string): string => path.replace(/^.*\/(.+)\.json$/, '$1');

/**
 * Canonical spelling of Wi-Fi (seed#2296).
 *
 * The DNT check above cannot do this job. It asserts that a term present in an
 * en value survives into es — so writing "WiFi" in *both* locales removes the
 * term from en and the check has nothing left to enforce. Proved: reverting one
 * en value to "WiFi" left all 18 DNT cases green.
 *
 * Spelling needs its own assertion, and it is what made `Wi-Fi` addable to
 * DNT_TERMS at all: the tree used to carry both spellings, so neither could be
 * called canonical. "Wi-Fi" is the Wi-Fi Alliance's own, and it is what
 * pages.json and common.json already used.
 *
 * Identifiers are not copy: `wifiSettings`, `isWifi` and `WiFiCard` are code and
 * are deliberately out of scope. This reads locale *values* only.
 */
const NON_CANONICAL_WIFI = /(?:^|[^\w-])(WiFi|WIFI|Wifi|wi-fi)(?:[^\w-]|$)/;

describe('i18n spelling — Wi-Fi is spelled one way', () => {
  for (const [locale, files] of [
    ['en', EN],
    ['es', ES],
  ] as const) {
    for (const [file, tree] of Object.entries(files)) {
      const ns = namespaceOf(file);
      it(`${locale}/${ns}: no locale value spells it any way but "Wi-Fi"`, () => {
        const offenders: string[] = [];
        for (const [path, value] of flatStringEntries(tree)) {
          const found = NON_CANONICAL_WIFI.exec(value);
          if (found) {
            offenders.push(`${locale}/${ns} ${path}: "${found[1]}" — write "Wi-Fi"`);
          }
        }
        expect(offenders).toEqual([]);
      });
    }
  }
});
