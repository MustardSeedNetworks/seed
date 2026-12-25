/**
 * UsersSettings.sso.test.tsx — single sign-on identities in the user list
 * (msn-owner-decisions §33).
 *
 * An admin links an identity (issuer + subject) to a local account, which then
 * keeps its own role. An account single sign-on created takes its role from
 * the group map at every sign-in, so its role is not offered for editing.
 */

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { LicenseProvider } from '../../../contexts/LicenseContext';
import { RoleProvider } from '../../../contexts/RoleContext';
import i18n from '../../../i18n';
import { UsersSettings } from './UsersSettings';

const { mockGet, mockPut, mockDelete, client } = vi.hoisted(() => {
  const get = vi.fn<(path: string) => Promise<unknown>>();
  const put = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
  const del = vi.fn<(path: string) => Promise<unknown>>();
  return {
    mockGet: get,
    mockPut: put,
    mockDelete: del,
    client: {
      get: (path: string): Promise<unknown> => get(path),
      put: (path: string, body: unknown): Promise<unknown> => put(path, body),
      delete: (path: string): Promise<unknown> => del(path),
      post: (): Promise<unknown> => Promise.resolve({}),
      patch: (): Promise<unknown> => Promise.resolve({}),
    },
  };
});
vi.mock('../../../api/client', () => ({
  api: client,
  setActionRefusedCallback: (): void => undefined,
}));
vi.mock('../../../api', () => ({ api: client }));

const ISSUER = 'https://idp.example.test/';
const admin = { id: 1, username: 'root', role: 'admin', isActive: true, authProvider: 'local' };
const ops = { id: 2, username: 'ops', role: 'operator', isActive: true, authProvider: 'local' };
const linked = {
  id: 3,
  username: 'kris',
  role: 'admin',
  isActive: true,
  authProvider: 'local',
  ssoIssuer: ISSUER,
  ssoSubject: 'kris-sub',
};
const created = {
  id: 4,
  username: 'oidc-0123',
  role: 'viewer',
  isActive: true,
  authProvider: 'oidc',
  ssoIssuer: ISSUER,
  ssoSubject: 'alice-sub',
};

beforeEach(async () => {
  await i18n.changeLanguage('en');
  mockPut.mockResolvedValue({});
  mockDelete.mockResolvedValue({});
  mockGet.mockImplementation((path: string) => {
    if (path === '/api/v1/users/me') return Promise.resolve(admin);
    if (path.includes('/license')) {
      return Promise.resolve({ tier: 'Pro', features: ['multi_user', 'sso'] });
    }
    if (path === '/api/v1/sso/settings') {
      return Promise.resolve({ providers: [{ id: 'corp', displayName: 'Corp', issuer: ISSUER }] });
    }
    return Promise.resolve([admin, ops, linked, created]);
  });
});

afterEach(() => {
  vi.clearAllMocks();
});

async function openPanel(): Promise<void> {
  render(
    <LicenseProvider isAuthenticated={true}>
      <RoleProvider isAuthenticated={true}>
        <UsersSettings />
      </RoleProvider>
    </LicenseProvider>,
  );
  await userEvent.click(await screen.findByRole('button', { name: /users/i }));
}

describe('UsersSettings single sign-on', () => {
  it('links an identity to a local account', async () => {
    await openPanel();
    await userEvent.click(await screen.findByTestId('link-sso-ops'));
    await userEvent.type(screen.getByTestId('link-sso-subject'), ' ops-sub ');
    await userEvent.click(screen.getByTestId('link-sso-save'));

    await waitFor(() =>
      expect(mockPut).toHaveBeenCalledWith('/api/v1/users/ops/sso-identity', {
        issuer: ISSUER,
        subject: 'ops-sub',
      }),
    );
  });

  it('unlinks a linked account', async () => {
    await openPanel();
    await userEvent.click(await screen.findByTestId('unlink-sso-kris'));

    await waitFor(() => expect(mockDelete).toHaveBeenCalledWith('/api/v1/users/kris/sso-identity'));
  });

  it('labels each account and leaves a sign-on account role to its groups', async () => {
    await openPanel();

    expect(await screen.findByText('Local + single sign-on')).toBeInTheDocument();
    expect(screen.getByText('Single sign-on')).toBeInTheDocument();
    expect(screen.getByTestId('role-select-ops')).toBeInTheDocument();
    expect(screen.queryByTestId('role-select-oidc-0123')).not.toBeInTheDocument();
    expect(screen.queryByTestId('link-sso-oidc-0123')).not.toBeInTheDocument();
  });
});
