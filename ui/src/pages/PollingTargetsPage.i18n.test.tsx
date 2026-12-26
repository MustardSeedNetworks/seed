/**
 * PollingTargetsPage.i18n.test.tsx — the polling targets page renders real
 * locale copy.
 *
 * #1942, S1-14. Six of this page's strings already came from the locale files
 * and the rest — the count, the facet chips, the search placeholder and its
 * accessible name, both empty states, every detail label and every status
 * badge — were hardcoded English.
 *
 * `SNMP`, the version strings and the collector names stay untranslated: they
 * are protocol names and the collector ids the chain is configured with.
 */
import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { LicenseProvider } from '../contexts/LicenseContext';
import { type CurrentUser, RoleProvider } from '../contexts/RoleContext';
import i18n from '../i18n';
import { must } from '../test/must';
import type { PollingTargetResponse } from '../types/generated/polling-target-response';

const healthy: PollingTargetResponse = {
  id: 'healthy',
  clientId: 'c',
  name: 'core-01',
  ipAddress: '10.44.10.2',
  addressUsable: true,
  snmpVersion: 'v3',
  credentialsId: '',
  pollIntervalSeconds: 300,
  enabled: true,
  collectorChain: ['sys_info', 'if_table'],
  lastStatus: 'ok',
  lastError: '',
  lastPolledAt: '2026-08-17T10:00:00Z',
  createdAt: '',
  updatedAt: '',
};

// Never polled and not enabled: the two states whose words are the point.
const paused: PollingTargetResponse = {
  ...healthy,
  id: 'paused',
  name: 'acc-sw-12',
  enabled: false,
  collectorChain: [],
  lastPolledAt: undefined,
};

const state = { targets: [healthy, paused] as PollingTargetResponse[], needed: false };
let licenseStatus = {};

vi.mock('../hooks/usePollingTargets', () => ({
  usePollingTargets: () => ({
    targets: state.targets,
    license: { limit: 0, pastLimit: 0, needed: state.needed },
    loading: false,
    error: null,
    create: vi.fn(),
    update: vi.fn(),
    remove: vi.fn(),
  }),
}));

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
vi.mock('../api/client', () => ({
  api: { get: (path: string): Promise<unknown> => mockGet(path) },
  setActionRefusedCallback: vi.fn(),
}));

const { PollingTargetsPage } = await import('./PollingTargetsPage');

async function renderIn(language: string, role: CurrentUser['role'] = 'admin'): Promise<void> {
  await i18n.changeLanguage(language);
  mockGet.mockImplementation((path: string) =>
    path.includes('/users/me')
      ? Promise.resolve({ username: 'u', role, isActive: true })
      : Promise.resolve(path.endsWith('/license') ? licenseStatus : {}),
  );
  render(
    <RoleProvider isAuthenticated={true}>
      <LicenseProvider isAuthenticated={true}>
        <PollingTargetsPage />
      </LicenseProvider>
    </RoleProvider>,
  );
  const first = must(state.targets[0]);
  await waitFor(() => expect(screen.getAllByText(first.name).length).toBeGreaterThan(0));
}

beforeEach(() => {
  mockGet.mockReset();
  state.targets = [healthy, paused];
  state.needed = false;
  licenseStatus = {};
});

afterEach(async () => {
  vi.clearAllMocks();
  await i18n.changeLanguage('en');
});

describe('PollingTargetsPage — real locale copy', () => {
  it.each([
    {
      name: 'Free',
      language: 'en',
      status: { tier: 'Free', trialAvailable: true },
      notice: /does not poll them\. .* Start a 14-day Pro trial, or enter a Starter key/,
      pill: 'Not polled without a license',
      interval: 'Poll interval',
      test: 'Test device',
    },
    {
      name: 'a trial that ended',
      language: 'en',
      status: { tier: 'Free', reason: 'trialExpired' },
      notice: /does not poll them\. .* Enter a Starter key/,
      pill: 'Not polled without a license',
      interval: 'Poll interval',
      test: 'Test device',
    },
    {
      name: 'a saved license',
      language: 'es',
      status: { tier: 'Free', restartFor: 'Starter' },
      notice: /no los sondea\. .* Guardado: Starter\. Reinicie Seed para usarla\./,
      pill: 'Sin sondeo: falta la licencia',
      interval: 'Intervalo de sondeo',
      test: 'Probar dispositivo',
    },
  ])('says once that a device is only kept: $name', async (tc) => {
    state.targets = [{ ...healthy, lastPolledAt: undefined, lastStatus: '' }];
    state.needed = true;
    licenseStatus = tc.status;
    await renderIn(tc.language);

    await waitFor(() =>
      expect(screen.getByTestId('polling-needs-license')).toHaveTextContent(tc.notice),
    );
    expect(screen.getByText(tc.pill)).toBeVisible();
    expect(screen.queryByText(tc.interval)).toBeNull();
    expect(screen.queryByText(/every 300s|cada 300 s/)).toBeNull();
    expect(screen.queryByText(/No poll completed yet|Aún no se ha completado/)).toBeNull();
    const test = screen.getByRole('button', { name: tc.test });
    expect(test).toHaveAttribute('aria-disabled', 'true');
    expect(test).toHaveAccessibleDescription(tc.notice);
  });

  it('says that an address cannot be polled also without a license', async () => {
    state.targets = [{ ...healthy, addressUsable: false }];
    state.needed = true;
    await renderIn('en');

    expect(screen.getByText('Address cannot be polled')).toBeVisible();
    expect(screen.queryByText('Not polled without a license')).toBeNull();
  });

  it('renders the English count, filters and detail', async () => {
    await renderIn('en');

    expect(screen.getByText('2 devices')).toBeVisible();
    expect(screen.getByRole('searchbox', { name: 'Filter devices' })).toBeVisible();
    expect(screen.getByPlaceholderText('Filter 2 devices')).toBeVisible();
    expect(screen.getByRole('button', { name: /All/ })).toBeVisible();
    expect(screen.getByRole('button', { name: /Failing/ })).toBeVisible();
    expect(screen.getByRole('button', { name: /Paused/ })).toBeVisible();

    expect(screen.getByText('Selected device')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Edit' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeVisible();
    for (const label of ['Poll interval', 'Enabled', 'Last poll', 'Last status']) {
      expect(screen.getByText(label)).toBeVisible();
    }
    expect(screen.getByText('Polling normally')).toBeVisible();
  });

  it('names both empty states in English', async () => {
    state.targets = [];
    await i18n.changeLanguage('en');
    mockGet.mockImplementation(() => Promise.resolve({ username: 'u', role: 'admin' }));
    render(
      <RoleProvider isAuthenticated={true}>
        <LicenseProvider isAuthenticated={true}>
          <PollingTargetsPage />
        </LicenseProvider>
      </RoleProvider>,
    );

    expect(screen.getByText('0 devices')).toBeVisible();
    expect(screen.getByText('No devices yet. Add one to start polling it.')).toBeVisible();
    expect(screen.getByText('Add a device to see its polling detail here.')).toBeVisible();
  });

  it('renders Spanish under es, with no English left behind', async () => {
    await renderIn('es');

    for (const english of [
      '2 devices',
      'Selected device',
      'Poll interval',
      'Enabled',
      'Last poll',
      'Last status',
      'Polling normally',
      'Collector chain',
      'yes',
      'never',
    ]) {
      expect(screen.queryByText(english)).toBeNull();
    }
    expect(screen.queryByPlaceholderText('Filter 2 devices')).toBeNull();
    expect(screen.queryByRole('searchbox', { name: 'Filter devices' })).toBeNull();
    for (const english of ['Edit', 'Delete', 'Test device']) {
      expect(screen.queryByRole('button', { name: english })).toBeNull();
    }

    expect(screen.getByText('2 dispositivos')).toBeVisible();
    expect(screen.getByText('Dispositivo seleccionado')).toBeVisible();
    expect(screen.getByText('Intervalo de sondeo')).toBeVisible();
    expect(screen.getByText('Sondeo normal')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Editar' })).toBeVisible();
  });

  it('says in Spanish that a paused target has never been polled', async () => {
    state.targets = [paused];
    await renderIn('es');

    expect(screen.queryByText('Polling paused')).toBeNull();
    expect(screen.queryByText('No poll completed yet')).toBeNull();
    expect(screen.getByText('Sondeo pausado')).toBeVisible();
    // Never polled, so never answered either: last poll and last success.
    expect(screen.getAllByText('Nunca')).toHaveLength(2);
    expect(screen.getByText('Último sondeo correcto')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Probar dispositivo' })).toBeVisible();
  });

  it('leaves protocol names and collector ids alone under es', async () => {
    await renderIn('es');

    expect(screen.getAllByText(/SNMP v3/).length).toBeGreaterThan(0);
    expect(screen.getByText('sys_info')).toBeVisible();
    expect(screen.getByText('if_table')).toBeVisible();
  });
});
