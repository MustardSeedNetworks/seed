import { renderHook } from '@testing-library/react';
import { useTranslation } from 'react-i18next';
import { describe, expect, it } from 'vitest';

import { useNavGroups } from './navGroups';
import { usePages } from './pageRegistry';

// Guards finding H3 (nav/route drift): a page reachable by URL but absent from
// the sidebar is a discoverability bug. These assertions fail the build if the
// route table and the sidebar ever diverge again.
describe('navGroups <-> pageRegistry parity', () => {
  const pages = renderHook(() => usePages()).result.current;
  const navGroups = renderHook(() => useNavGroups()).result.current;

  const navPaths = new Set(navGroups.flatMap((group) => group.items.map((item) => item.path)));
  const routePaths = new Set(pages.map((page) => page.path));

  it('exposes every routable page in the sidebar', () => {
    const missing = pages.map((page) => page.path).filter((path) => !navPaths.has(path));
    expect(missing, `pages missing from navGroups: ${missing.join(', ')}`).toEqual([]);
  });

  it('has no sidebar entries pointing at a non-existent route', () => {
    const orphaned = [...navPaths].filter((path) => !routePaths.has(path));
    expect(orphaned, `navGroups entries without a page: ${orphaned.join(', ')}`).toEqual([]);
  });

  // The grouping is declared once, on the page (pageRegistry's `group`), and
  // the rail must file the route under that same group. Before #2645 the two
  // disagreed silently: `/network` sat under one rail heading while its page
  // printed the kicker of another. The kicker is now the group's own label, so
  // this assertion is what keeps the rail honest.
  it('files every route under the group its page declares', () => {
    const mismatched = navGroups.flatMap((group) =>
      group.items
        .map((item) => {
          const page = pages.find((candidate) => candidate.path === item.path);
          if (!page) return undefined;
          return group.id === page.group
            ? undefined
            : `${item.path}: rail says "${group.id}", page declares "${page.group}"`;
        })
        .filter((entry): entry is string => entry !== undefined),
    );

    expect(mismatched, mismatched.join('; ')).toEqual([]);
  });

  // The eyebrow is derived, not authored, so no page may carry one that says
  // something other than its group. A locale regaining a `pages.*.eyebrow`
  // key would be silently ignored by usePages(); this states the intent.
  it('gives every page its group label as the eyebrow', () => {
    const groupLabels = renderHook(() => useTranslation('pages')).result.current.t;
    for (const page of pages) {
      expect(page.eyebrow, `${page.path} eyebrow`).toBe(groupLabels(`groups.${page.group}`));
    }
  });

  it('labels each rail group with the same string the kicker uses', () => {
    const groupLabels = renderHook(() => useTranslation('pages')).result.current.t;
    for (const group of navGroups) {
      expect(group.label, group.id).toBe(groupLabels(`groups.${group.id}`));
    }
  });
});

// The owner-approved rail (2026-11-30): the event feed sits up top, what this
// box sees comes before the tests it runs, the NMS half splits into the
// devices Seed polls and what it monitors across them, and Logs is last.
describe('rail layout', () => {
  const navGroups = renderHook(() => useNavGroups()).result.current;

  it('orders groups and routes as approved', () => {
    expect(navGroups.map((group) => [group.id, group.items.map((item) => item.path)])).toEqual([
      ['overview', ['/dashboard', '/alerts']],
      ['thisDevice', ['/link', '/network', '/wifi']],
      ['tests', ['/autotest', '/path', '/performance', '/security']],
      ['devices', ['/polling-targets', '/device-configs', '/windows-inventory', '/lifecycle']],
      ['networkMonitoring', ['/topology', '/interfaces', '/flows', '/ip-sla', '/ipam']],
      ['reports', ['/reports']],
      ['system', ['/logs']],
    ]);
  });

  it('names the groups and the renamed routes', () => {
    expect(navGroups.map((group) => group.label)).toEqual([
      'Overview',
      'This device',
      'Tests',
      'Devices',
      'Network monitoring',
      'Results & reports',
      'System',
    ]);
    const label = new Map(
      navGroups.flatMap((group) => group.items.map((item) => [item.path, item.label] as const)),
    );
    expect(label.get('/network')).toBe('Connectivity');
    expect(label.get('/path')).toBe('Discover & Trace');
    expect(label.get('/polling-targets')).toBe('Devices');
    expect(label.get('/ipam')).toBe('IP address usage');
    expect(label.get('/logs')).toBe('Logs');
  });

  // A heading over a single item repeats the item; Reports goes without one.
  // System keeps its heading: it anchors Logs above the rail footer.
  it('drops the heading only over the lone Reports item', () => {
    expect(navGroups.filter((group) => group.hideHeading).map((group) => group.id)).toEqual([
      'reports',
    ]);
  });

  it('no longer routes device groups on their own page', () => {
    const paths = navGroups.flatMap((group) => group.items.map((item) => item.path));
    expect(paths).not.toContain('/device-groups');
  });
});
