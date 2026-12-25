import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../../i18n';
import { AuditLogSettings } from './AuditLogSettings';

const { get } = vi.hoisted(() => ({ get: vi.fn<(path: string) => Promise<unknown>>() }));
vi.mock('../../../api/client', () => ({ api: { get } }));

const roleChange = {
  id: 9,
  timestamp: '2026-12-21T18:00:00Z',
  action: 'auth.user.updated',
  user: 'admin',
  resourceType: 'user',
  resourceId: 'dana',
  before: { role: 'viewer' },
  after: { role: 'operator' },
  ipAddress: '192.0.2.7',
};
const recovery = { id: 4, timestamp: '2026-12-20T18:00:00Z', action: 'auth.password.recovered' };

function show(): void {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <AuditLogSettings />
    </QueryClientProvider>,
  );
}

describe('AuditLogSettings', () => {
  beforeEach(() => {
    get.mockReset();
  });

  it('reads the log when it is opened, and pages back to the oldest entry', async () => {
    get.mockImplementation((path) =>
      Promise.resolve(
        path === '/api/v1/audit'
          ? { entries: [roleChange], nextBefore: 9 }
          : { entries: [recovery] },
      ),
    );
    show();
    expect(get).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole('button', { name: /audit log/i }));
    expect(await screen.findByText('auth.user.updated')).toBeVisible();

    await userEvent.click(screen.getByTestId('audit-log-older'));
    expect(await screen.findByText('auth.password.recovered')).toBeVisible();
    expect(get).toHaveBeenLastCalledWith('/api/v1/audit?before=9');
    expect(screen.getByText(/^No sign-in · /)).toBeVisible();
    await waitFor(() => expect(screen.queryByTestId('audit-log-older')).toBeNull());
  });

  it('shows what changed, on which resource and from where', async () => {
    get.mockResolvedValue({ entries: [roleChange] });
    show();
    await userEvent.click(screen.getByRole('button', { name: /audit log/i }));
    await userEvent.click(await screen.findByText('auth.user.updated'));
    const details = within(screen.getByTestId('audit-log-entry'));
    for (const text of ['user / dana', '192.0.2.7', /"viewer"/, /"operator"/]) {
      expect(details.getByText(text)).toBeVisible();
    }
  });

  it.each([
    ['en', /audit log/i, 'Single sign-on client secret (corp): changed', 'SSH password: removed'],
    [
      'es',
      /registro de auditoría/i,
      'Secreto de cliente del inicio de sesión único (corp): valor cambiado',
      'Contraseña SSH: valor eliminado',
    ],
  ])('names the passwords and keys that changed in %s', async (language, title, ...lines) => {
    await i18n.changeLanguage(language);
    try {
      get.mockResolvedValue({
        entries: [
          {
            ...roleChange,
            after: {
              credentialChanges: [
                { field: 'ssoClientSecret', of: 'corp', change: 'changed' },
                { field: 'sshPassword', change: 'removed' },
              ],
            },
          },
        ],
      });
      show();
      await userEvent.click(screen.getByRole('button', { name: title }));
      await userEvent.click(await screen.findByText('auth.user.updated'));
      const details = within(screen.getByTestId('audit-log-entry'));
      for (const line of lines) {
        expect(details.getByText(line)).toBeVisible();
      }
      expect(details.queryByText(/credentialChanges/)).toBeNull();
      expect(details.queryByText(i18n.t('settings:auditLog.after'))).toBeNull();
    } finally {
      await i18n.changeLanguage('en');
    }
  });

  it("writes the time in the language picked in Seed, not the browser's", async () => {
    await i18n.changeLanguage('es');
    try {
      get.mockResolvedValue({ entries: [roleChange] });
      show();
      await userEvent.click(screen.getByRole('button', { name: /registro de auditoría/i }));
      const time = new Date(roleChange.timestamp).toLocaleString('es');
      expect(await screen.findByTestId('audit-log-entry')).toHaveTextContent(time);
    } finally {
      await i18n.changeLanguage('en');
    }
  });

  it('says why the log could not be read', async () => {
    get.mockRejectedValue(new Error('down'));
    show();
    await userEvent.click(screen.getByRole('button', { name: /audit log/i }));
    expect(await screen.findByTestId('audit-log-error')).toBeVisible();
    expect(screen.queryByTestId('audit-log-entries')).toBeNull();
  });
});
