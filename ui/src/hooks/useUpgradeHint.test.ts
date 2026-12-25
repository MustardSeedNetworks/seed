import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import type { LicenseStatusResponse } from '../types/generated/license-status-response';
import { useUpgradeHint } from './useUpgradeHint';

let status: Partial<LicenseStatusResponse>;
let isAdmin: boolean;
vi.mock('../contexts/LicenseContext', () => ({ useLicense: () => ({ status }) }));
vi.mock('../contexts/RoleContext', () => ({ useRole: () => ({ isAdmin }) }));

const RENEW = /^To renew/;

describe('useUpgradeHint', () => {
  beforeEach(async () => {
    isAdmin = true;
    await i18n.changeLanguage('en');
  });

  it.each([
    ['Starter', 'Starter', RENEW],
    ['Starter', 'Pro', /^Enter a Pro key/],
    ['Pro', 'Starter', RENEW],
    ['Pro', 'Pro', RENEW],
  ] as const)('after an expired %s license, for %s', (expiredTier, tier, want) => {
    status = { reason: 'expired', expiredTier };
    expect(renderHook(() => useUpgradeHint(tier)).result.current).toMatch(want);
  });

  it.each([
    ['Pro', 'Pro', 'Saved: Pro. Restart Seed to use it.'],
    ['Trial', 'Pro', 'Saved: Trial. Restart Seed to use it.'],
    ['Starter', 'Starter', 'Saved: Starter. Restart Seed to use it.'],
    ['Starter', 'Pro', 'Enter a Pro key in Settings > Account > License.'],
  ] as const)('with %s saved after an expired Pro, for %s', (restartFor, tier, want) => {
    status = { reason: 'expired', expiredTier: 'Pro', restartFor };
    expect(renderHook(() => useUpgradeHint(tier)).result.current).toBe(want);
  });

  it.each([
    ['renews', { expiredTier: 'Pro' }, 'Ask an administrator to renew the license.'],
    ['enters a key', {}, 'Ask an administrator to enter a Pro key.'],
    [
      'starts the trial',
      { trialAvailable: true },
      'Ask an administrator to start a 14-day Pro trial or to enter a Pro key.',
    ],
    ['restarts', { restartFor: 'Pro' }, 'Saved: Pro. Ask an administrator to restart Seed.'],
  ])('tells a viewer that an administrator %s', (_name, value, want) => {
    isAdmin = false;
    status = value;
    expect(renderHook(() => useUpgradeHint('Pro')).result.current).toBe(want);
  });
});
