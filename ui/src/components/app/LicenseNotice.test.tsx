/**
 * A lost license is never silent (#4408): the banner names the reason, the
 * file and the command, and Settings > License says the same.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LicenseStatus } from '../../contexts/LicenseContext';
import i18n from '../../i18n';

let status: LicenseStatus | null;

vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: () => ({ status, loading: false }),
}));

vi.mock('../../contexts/RoleContext', () => ({ useRole: () => ({ isAdmin: true }) }));

const { LicenseNotice } = await import('./LicenseNotice');
const { LicenseSettings } = await import('../settings/sections/LicenseSettings');

const free: LicenseStatus = {
  tier: 'Free',
  tierValue: 0,
  isTrialMode: false,
  canMintTokens: false,
  activated: false,
  features: [],
};
const pro: LicenseStatus = { ...free, tier: 'Pro', tierValue: 2, activated: true };
const misplaced: LicenseStatus = {
  ...free,
  reason: 'misplaced',
  fix: {
    file: '/var/lib/seed/.config/seed/.license',
    command: 'sudo -u seed seed license move --from /var/lib/seed/.config/seed/.license',
    shell: 'posix',
  },
};

describe('LicenseNotice', () => {
  beforeEach(() => {
    status = null;
  });
  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  it.each([
    ['still loading', null],
    ['Free with no license', free],
    ['a live license', pro],
    ['a trial that ended before the last run', { ...free, reason: 'trialExpired' }],
  ])('is absent for %s', (_name, value) => {
    status = value;
    render(<LicenseNotice />);
    expect(screen.queryByTestId('license-notice')).toBeNull();
  });

  it('names the file and the command for a license Seed no longer reads', () => {
    status = misplaced;
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('in a place Seed no longer reads');
    expect(notice).toHaveTextContent('File: /var/lib/seed/.config/seed/.license');
    expect(screen.getByTestId('license-fix-command')).toHaveTextContent(
      'sudo -u seed seed license move --from',
    );
  });

  it('says a run is on a lower edition than the last', () => {
    status = { ...misplaced, previousTier: 'Pro' };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-notice')).toHaveTextContent(
      'running on the Free edition. It ran on Pro before.',
    );
  });

  it('reports a trial that ended since the last run', () => {
    status = { ...free, reason: 'trialExpired', previousTier: 'Pro' };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-notice')).toHaveTextContent('Your trial has ended');
  });

  it('says until when the history is kept', () => {
    status = {
      ...misplaced,
      previousTier: 'Pro',
      historyTier: 'Pro',
      historyUntil: '2027-01-21T12:00:00Z',
    };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-history')).toHaveTextContent(
      'keeps the history of the Pro edition until 1/21/2027, then deletes what Free does not include',
    );
  });

  it('says no history is deleted while the license cannot be used', () => {
    status = { ...free, reason: 'unreadable', historyTier: 'Pro' };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-history')).toHaveTextContent('deletes no history');
  });

  it("speaks the operator's language", async () => {
    await i18n.changeLanguage('es');
    status = misplaced;
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-notice')).toHaveTextContent(
      'Su licencia está en un lugar que Seed ya no lee',
    );
  });
});

describe('LicenseSettings', () => {
  it('names the date after the banner is gone', () => {
    status = { ...free, historyTier: 'Pro', historyUntil: '2027-01-21T12:00:00Z' };
    render(<LicenseNotice />);
    expect(screen.queryByTestId('license-notice')).toBeNull();
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-history')).toHaveTextContent('1/21/2027');
  });

  it('opens on a problem and shows its fix', () => {
    status = misplaced;
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-edition')).toHaveTextContent('Free');
    expect(screen.getByTestId('license-fix-command')).toBeVisible();
  });
});
