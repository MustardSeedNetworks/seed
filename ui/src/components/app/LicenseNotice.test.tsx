/**
 * A lost license is never silent (#4408): the banner names the reason, the
 * file and the command, and Settings > License says the same.
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LicenseStatus } from '../../contexts/LicenseContext';
import i18n from '../../i18n';

let status: LicenseStatus | null;
let isAdmin = true;

vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: () => ({ status, loading: false }),
}));

vi.mock('../../contexts/RoleContext', () => ({ useRole: () => ({ isAdmin }) }));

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

const noLicensing: LicenseStatus = {
  ...free,
  reason: 'unavailable',
  fix: { file: '', command: 'sudo -u seed seed license status', shell: 'posix' },
};

describe('LicenseNotice', () => {
  beforeEach(() => {
    status = null;
    isAdmin = true;
    // The browser is in Denver. Changing TZ has no effect in Vitest's threads.
    vi.spyOn(Date.prototype, 'toLocaleString').mockImplementation(function (
      this: Date,
      locales?: Intl.LocalesArgument,
      options?: Intl.DateTimeFormatOptions,
    ) {
      return new Intl.DateTimeFormat(locales, { timeZone: 'America/Denver', ...options })
        .format(this)
        .replaceAll('\u202f', ' ');
    });
  });
  afterEach(async () => {
    vi.restoreAllMocks();
    sessionStorage.clear();
    await i18n.changeLanguage('en');
  });

  it.each<[string, LicenseStatus | null]>([
    ['still loading', null],
    ['Free with no license', free],
    ['a live license', pro],
    ['a trial that ended before the last run', { ...free, reason: 'trialExpired' }],
    ['no licensing on a host that ran as Free', noLicensing],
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

  it.each([
    ['en', 'Enter a new license key.'],
    ['es', 'Escriba una clave de licencia nueva.'],
  ])('asks for a new key when the saved one does not verify (%s)', async (language, text) => {
    await i18n.changeLanguage(language);
    status = { ...misplaced, reason: 'unverified' };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-notice')).toHaveTextContent(text);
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

  it('says that licensing could not start, without naming a file', () => {
    status = { ...noLicensing, previousTier: 'Pro' };
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('could not start licensing on this computer');
    expect(notice).toHaveTextContent('prints the reason and what to fix');
    expect(notice).not.toHaveTextContent('File:');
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
      'keeps the history of the Pro edition until Jan 21, 2027, 5:00 AM, then deletes what Free does not include',
    );
  });

  it('says no history is deleted while the license cannot be used', () => {
    status = { ...free, reason: 'unreadable', historyTier: 'Pro' };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-history')).toHaveTextContent('deletes no history');
  });

  it('says when an expired license ended, how to renew and what still works', () => {
    status = {
      ...free,
      reason: 'expired',
      previousTier: 'Pro',
      expiresAt: '2027-01-21T02:00:00Z',
      fix: {
        file: '/etc/seed/.license',
        command: 'seed license activate -k <KEY>',
        shell: 'posix',
      },
    };
    render(<LicenseNotice />);
    const notice = screen.getByRole('alert');
    expect(notice).toHaveTextContent('Your license expired on Jan 20, 2027, 7:00 PM,');
    expect(notice).toHaveTextContent('The features of the Free edition still work.');
    expect(screen.getByTestId('license-renew')).toHaveTextContent(
      'To renew, contact Mustard Seed Networks, then enter the new key in Settings > Account > License.',
    );
    expect(notice).not.toHaveTextContent('trial');
  });

  it.each([
    [30, 'status', 'in 30 days'],
    [8, 'status', 'in 8 days'],
    [7, 'alert', 'in 7 days'],
    [1, 'alert', 'in less than a day.'],
  ])('warns %i days before the end as %s', (daysLeft, role, text) => {
    status = { ...pro, expiresAt: '2027-01-21T02:00:00Z', daysLeft };
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveAttribute('role', role);
    expect(notice).toHaveTextContent('Your license ends on Jan 20, 2027, 7:00 PM,');
    expect(notice).toHaveTextContent(text);
    expect(notice).toHaveTextContent('To renew, contact Mustard Seed Networks');
  });

  it('says no date for an expired license without one', () => {
    status = { ...free, reason: 'expired' };
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('Your license has expired, so its features are off.');
    expect(notice).not.toHaveTextContent(/19[67]\d/);
  });

  const ending: LicenseStatus = { ...pro, expiresAt: '2027-01-21T02:00:00Z', daysLeft: 7 };
  const expired: LicenseStatus = { ...free, reason: 'expired', expiresAt: ending.expiresAt };

  it.each([
    ['ending', ending],
    ['expired', expired],
  ])('asks only for a restart once the renewal of an %s license is saved', (_name, before) => {
    status = { ...before, restartFor: 'Pro' };
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('Saved: Pro. Restart Seed to use it.');
    expect(notice).not.toHaveTextContent('To renew');
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-settings-section')).not.toHaveTextContent('To renew');
  });

  it.each([
    ['ending', ending, 'Ask an administrator to renew the license.'],
    ['expired', expired, 'Ask an administrator to renew the license.'],
    ['saved', { ...expired, restartFor: 'Pro' }, 'Ask an administrator to restart Seed.'],
  ])('warns a viewer of an %s license and names who can act', (_name, value, text) => {
    isAdmin = false;
    status = value;
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('Jan 20, 2027, 7:00 PM');
    expect(notice).toHaveTextContent(text);
    expect(notice).not.toHaveTextContent('contact');
  });

  const show = (value: LicenseStatus): HTMLElement | null => {
    cleanup();
    status = value;
    render(<LicenseNotice />);
    return screen.queryByTestId('license-notice');
  };
  const close = (): HTMLElement | null =>
    screen.queryByRole('button', { name: 'Close until you open Seed again' });

  it('can be closed for this session until the last 7 days, for this license', () => {
    const early = { ...ending, daysLeft: 20 };
    show(early);
    fireEvent.click(screen.getByRole('button', { name: 'Close until you open Seed again' }));
    expect(screen.queryByTestId('license-notice')).toBeNull();

    expect(show(early)).toBeNull();
    expect(show({ ...early, expiresAt: '2028-01-21T02:00:00Z' })).toBeInTheDocument();
    expect(close()).toBeInTheDocument();
  });

  it.each([
    ['in its last 7 days', ending],
    ['expired', expired],
    ['renewed and waiting for a restart', { ...ending, daysLeft: 20, restartFor: 'Pro' }],
  ])('stays for a license %s', (_name, value) => {
    sessionStorage.setItem('seed-license-notice-closed', '2027-01-21T02:00:00Z');
    expect(show(value)).toBeInTheDocument();
    expect(close()).toBeNull();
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
    expect(screen.getByTestId('license-history')).toHaveTextContent('Jan 21, 2027');
  });

  it('sends the holder of a withdrawn key for a new one, and offers no command', () => {
    status = {
      ...free,
      reason: 'withdrawn',
      fix: { file: '/etc/seed/.license', command: 'sudo seed license activate', shell: 'posix' },
    };
    render(<LicenseSettings />);
    const problem = screen.getByTestId('license-problem');
    expect(problem).toHaveTextContent('This license key is no longer valid.');
    expect(screen.getByTestId('license-new-key')).toHaveTextContent(
      'Contact Mustard Seed Networks for a new key, then enter it in Settings > Account > License.',
    );
    expect(screen.queryByTestId('license-fix-command')).toBeNull();
  });

  it.each([
    [true, 'Install the newer version again, or enter your license key in Settings'],
    [false, 'Ask an administrator to install the newer version of Seed again'],
  ])('says what to do about a license of a newer version (administrator: %s)', (admin, step) => {
    isAdmin = admin;
    status = {
      ...free,
      reason: 'newerVersion',
      fix: { file: '/etc/seed/.license', command: 'sudo seed license activate', shell: 'posix' },
    };
    render(<LicenseNotice />);
    expect(screen.getByTestId('license-newer')).toHaveTextContent(step);
    expect(screen.queryByTestId('license-fix-command')).toBeNull();
  });

  it.each([
    [true, 'Set the date and time of the computer Seed runs on, then restart Seed.'],
    [false, 'Ask an administrator to set the date and time of the computer Seed runs on'],
  ])('sends a trial without a valid start to the clock (administrator: %s)', (admin, step) => {
    isAdmin = admin;
    status = {
      ...free,
      reason: 'trialStart',
      fix: { file: '/etc/seed/.license', command: 'sudo seed license activate', shell: 'posix' },
    };
    render(<LicenseNotice />);
    const notice = screen.getByTestId('license-notice');
    expect(notice).toHaveTextContent('Your trial has no valid start date');
    expect(notice).toHaveTextContent(step);
    expect(screen.queryByTestId('license-fix-command')).toBeNull();
  });

  it('opens on a problem and shows its fix', () => {
    status = misplaced;
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-edition')).toHaveTextContent('Free');
    expect(screen.getByTestId('license-fix-command')).toBeVisible();
  });

  it("counts a trial's last day as less than a day", () => {
    status = { ...pro, tier: 'Trial', isTrialMode: true, trialDaysLeft: 1 };
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-expires')).toHaveTextContent(
      'Less than a day of the trial left',
    );
  });

  it('shows no end for a trial that has ended', () => {
    status = { ...free, reason: 'trialExpired' };
    render(<LicenseSettings />);
    expect(screen.getByTestId('license-edition')).toHaveTextContent('Free');
    expect(screen.queryByTestId('license-expires')).toBeNull();
  });
});
