/**
 * AlertsPage.cause.test.tsx: why an alert happened (seed#3064). The head of a
 * correlated cluster carries a narrative; an alert it explains links to it.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleProvider } from '../contexts/RoleContext';
import i18n from '../i18n';
import type { Alert } from '../types/generated/alert-list-response';

const cause: Alert = {
  id: 7,
  title: 'Uplink down',
  message: '',
  severity: 'critical',
  type: 'iface.down',
  source: 'core-sw',
  acknowledged: false,
  resolved: false,
  createdAt: '2026-12-21T10:00:00Z',
  metadata: {},
  narrative: {
    summary: 'Port Gi1/0/1 went down and 2 devices behind it stopped answering.',
    evidence: ['Gi1/0/1 reported down at 10:00', 'edge-1 stopped answering at 10:01'],
    nextCheck: 'Check the cable on Gi1/0/1.',
  },
};
const effect: Alert = {
  ...cause,
  id: 8,
  title: 'edge-1 unreachable',
  narrative: undefined,
  rootCauseId: 7,
};

const state = { alerts: [] as Alert[] };

vi.mock('../hooks/useAlerts', () => ({
  useAlerts: () => ({
    alerts: state.alerts,
    loading: false,
    error: null,
    filter: { severity: '', unacknowledgedOnly: false, unresolvedOnly: true },
    setFilter: vi.fn(),
    acknowledge: vi.fn(),
    resolve: vi.fn(),
  }),
}));

vi.mock('../api/client', () => ({
  api: { get: () => Promise.resolve({ username: 'u', role: 'admin', isActive: true }) },
}));

const { AlertsPage } = await import('./AlertsPage');

function show(alerts: Alert[]): void {
  state.alerts = alerts;
  render(
    <RoleProvider isAuthenticated={true}>
      <AlertsPage />
    </RoleProvider>,
  );
}

describe('AlertsPage: root cause', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en');
  });
  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  it('explains the head of a cluster', () => {
    show([cause]);
    const story = screen.getByTestId('alert-narrative');
    for (const text of [
      cause.narrative?.summary,
      ...(cause.narrative?.evidence ?? []),
      cause.narrative?.nextCheck,
    ]) {
      expect(story).toHaveTextContent(text ?? 'missing');
    }
  });

  it('leads from an explained alert to its cause', async () => {
    show([effect, cause]);
    expect(screen.queryByTestId('alert-narrative')).toBeNull();
    await userEvent.click(screen.getByTestId('alert-show-cause'));
    expect(screen.getByTestId('alert-narrative')).toBeVisible();
    expect(screen.queryByTestId('alert-root-cause')).toBeNull();
  });

  it('names a cause the filters hide, in Spanish too', async () => {
    await i18n.changeLanguage('es');
    show([effect]);
    expect(screen.getByTestId('alert-root-cause')).toHaveTextContent('Alerta 7');
    expect(screen.queryByTestId('alert-show-cause')).toBeNull();
  });

  it('adds nothing to an alert that stands alone', () => {
    show([{ ...cause, narrative: undefined }]);
    expect(screen.queryByTestId('alert-narrative')).toBeNull();
    expect(screen.queryByTestId('alert-root-cause')).toBeNull();
  });
});
