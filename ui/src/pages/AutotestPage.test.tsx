/**
 * AutoTest page (seed#4132): the rollup names the worst stage, unknown prints
 * no figures, each finding's fix link opens its help section, a re-test
 * carries the labels and shows the earlier run, and exports keep their gates.
 */
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AppContext, type AppContextValue } from '../contexts/AppContext';
import type { UseAutotestReturn } from '../hooks/useAutotest';
import type { Report } from '../types/generated/autotest-response';
import { AutotestPage } from './AutotestPage';

const failing: Report = {
  id: '6f1c1d3e-0000-4000-8000-000000000002',
  previousId: '6f1c1d3e-0000-4000-8000-000000000001',
  interface: 'eth0',
  jackLabel: 'B2-104',
  verdict: 'fail',
  startedAt: '2026-12-14T12:00:00Z',
  durationMs: 900,
  stages: [
    {
      stage: 'link',
      outcome: 'pass',
      reason: 'ok',
      durationMs: 1,
      readings: [{ label: 'speed', value: '1000Mb/s' }],
    },
    { stage: 'dhcp', outcome: 'fail', reason: 'noAddress', durationMs: 1 },
    {
      stage: 'vlan',
      outcome: 'pass',
      reason: 'ok',
      durationMs: 1,
      readings: [
        { label: 'nativeVlan', value: '30' },
        { label: 'expectedVlan', value: '30' },
      ],
    },
  ],
};

const earlier: Report = {
  ...failing,
  previousId: undefined,
  id: '6f1c1d3e-0000-4000-8000-000000000001',
  verdict: 'pass',
  startedAt: '2026-12-14T10:00:00Z',
  stages: failing.stages.map((s) => ({ ...s, outcome: 'pass', reason: 'ok' })),
};

const unknownRun: Report = {
  ...failing,
  id: '6f1c1d3e-0000-4000-8000-000000000003',
  jackLabel: undefined,
  verdict: 'unknown',
  stages: [
    {
      stage: 'link',
      outcome: 'unknown',
      reason: 'error',
      message: 'no such interface',
      durationMs: 1,
    },
  ],
};

let hook: UseAutotestReturn;
let canWrite = true;
let features: string[] = [];

vi.mock('../hooks/useAutotest', () => ({ useAutotest: () => hook }));
vi.mock('../contexts/RoleContext', () => ({ useRole: () => ({ canWrite }) }));
vi.mock('../contexts/LicenseContext', () => ({
  useLicense: () => ({ hasFeature: (f: string) => features.includes(f) }),
}));

const openHelp = vi.fn();

function renderPage(): void {
  render(
    <AppContext.Provider value={{ openHelp } as unknown as AppContextValue}>
      <AutotestPage />
    </AppContext.Provider>,
  );
}

beforeEach(() => {
  openHelp.mockReset();
  canWrite = true;
  features = [];
  hook = {
    run: { state: 'idle', jobId: '', progress: 0, error: null },
    report: null,
    records: [failing, earlier],
    recordsError: null,
    start: vi.fn(async () => {}),
    cancel: vi.fn(async () => {}),
  };
});

describe('AutotestPage', () => {
  it('names the failing stage in the rollup and links its fix', async () => {
    renderPage();
    const rollup = screen.getByTestId('autotest-rollup');
    expect(within(rollup).getByRole('heading').textContent).toBe(
      'DHCP failed: No lease and no address',
    );
    expect(screen.queryByTestId('autotest-fix-link')).toBeNull();
    await userEvent.click(screen.getByTestId('autotest-fix-dhcp'));
    expect(openHelp).toHaveBeenCalledWith('dhcp');
  });

  it('prints em dashes, not counts, for a run that could not be checked', async () => {
    hook.records = [unknownRun];
    renderPage();
    const rollup = screen.getByTestId('autotest-rollup');
    expect(within(rollup).getByRole('heading').textContent).toBe(
      'Link could not be checked: The check could not run',
    );
    expect(within(rollup).getAllByText('—')).toHaveLength(4);
    await userEvent.click(screen.getByTestId('autotest-fix-link'));
    expect(openHelp).toHaveBeenCalledWith('autotest');
  });

  it("re-tests with the run's labels and shows the earlier run beside it", async () => {
    renderPage();
    expect(screen.getByTestId('autotest-compared')).toBeTruthy();
    expect(within(screen.getByTestId('autotest-before-dhcp')).getByText('Pass')).toBeTruthy();
    await userEvent.click(screen.getByTestId('autotest-retest'));
    expect(hook.start).toHaveBeenCalledWith({ jackLabel: 'B2-104', expectedVlan: 30 });
  });

  it('starts a run from the form', async () => {
    renderPage();
    await userEvent.type(screen.getByTestId('autotest-jack'), ' B3-001 ');
    await userEvent.type(screen.getByTestId('autotest-vlan'), '40');
    await userEvent.click(screen.getByTestId('autotest-run'));
    expect(hook.start).toHaveBeenCalledWith({ jackLabel: 'B3-001', expectedVlan: 40 });
  });

  it('hides the run controls from a viewer', () => {
    canWrite = false;
    renderPage();
    expect(screen.queryByTestId('autotest-form')).toBeNull();
    expect(screen.queryByTestId('autotest-retest')).toBeNull();
    expect(screen.getByTestId('autotest-viewer-hint')).toBeTruthy();
  });

  it.each([
    { name: 'Free', granted: [], present: [], locked: 'autotest-export-locked' },
    {
      name: 'Starter',
      granted: ['export_csv_json'],
      present: ['autotest-export-csv', 'autotest-export-json'],
      locked: 'autotest-export-pdf-locked',
    },
    {
      name: 'Pro',
      granted: ['export_csv_json', 'audit_pdf'],
      present: ['autotest-export-csv', 'autotest-export-json', 'autotest-export-pdf'],
      locked: null,
    },
  ])('offers exports by the existing gates on $name', ({ granted, present, locked }) => {
    features = granted;
    renderPage();
    for (const id of ['autotest-export-csv', 'autotest-export-json', 'autotest-export-pdf']) {
      expect(screen.queryByTestId(id) !== null, id).toBe(present.includes(id));
    }
    if (locked) {
      expect(screen.getByTestId(locked)).toBeTruthy();
    }
  });

  it('says so when there is no run yet', () => {
    hook.records = [];
    renderPage();
    expect(within(screen.getByTestId('autotest-rollup')).getByRole('heading').textContent).toBe(
      'No AutoTest run yet',
    );
  });
});
