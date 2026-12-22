/**
 * Changing who can use Seed asks for the password (D-SEED-167): the server
 * refuses the first request, the real step-up dialog opens, and the change is
 * sent again with the token. Cancelling sends nothing more and shows why.
 */

import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type React from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { beginSession, clearCSRFToken, STEP_UP_HEADER } from '../../../api/client';
import { LicenseProvider } from '../../../contexts/LicenseContext';
import { RoleProvider } from '../../../contexts/RoleContext';
import i18n from '../../../i18n';
import { StepUpDialog } from '../../auth/StepUpDialog';
import { ApiTokensSettings } from './ApiTokensSettings';
import { UsersSettings } from './UsersSettings';

const REFUSAL = 'Confirm with your password to make this change.';

const admin = { id: 1, username: 'root', role: 'admin', isActive: true, authProvider: 'local' };
const bob = { id: 2, username: 'bob', role: 'viewer', isActive: true, authProvider: 'local' };
const token = { id: 'tok-1', name: 'ci', prefix: 'sd_pat_ab', createdAt: '2026-01-02T03:04:05Z' };

const READS: Record<string, unknown> = {
  '/api/v1/auth/csrf': { token: 'csrf-1' },
  '/api/v1/auth/step-up/method': { method: 'password' },
  '/api/v1/license': { tier: 'Pro', canMintTokens: true, features: ['multi_user'] },
  '/api/v1/users/me': admin,
  '/api/v1/users': [admin, bob],
  '/api/v1/tokens': [token],
};

interface Sent {
  change: string;
  stepUp: string | null;
}

const json = (status: number, body: unknown): Response =>
  new Response(JSON.stringify(body), { status });

let sent: Sent[];

beforeEach(async () => {
  await i18n.changeLanguage('en');
  clearCSRFToken();
  beginSession();
  sent = [];
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
    const path = new URL(String(input), 'https://seed.test').pathname;
    const method = init?.method ?? 'GET';
    if (method === 'GET') {
      return Promise.resolve(json(200, READS[path] ?? {}));
    }
    if (path === '/api/v1/auth/step-up') {
      return Promise.resolve(json(200, { token: 'grant-1', expiresAt: '2099-01-01T00:00:00Z' }));
    }
    const stepUp = new Headers(init?.headers).get(STEP_UP_HEADER);
    sent.push({ change: `${method} ${path}`, stepUp });
    return Promise.resolve(
      stepUp
        ? json(200, {})
        : json(403, { code: 'permission_denied', message: REFUSAL, field: STEP_UP_HEADER }),
    );
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

async function openPanel(panel: React.ReactElement, heading: RegExp): Promise<void> {
  render(
    <LicenseProvider isAuthenticated={true}>
      <RoleProvider isAuthenticated={true}>
        {panel}
        <StepUpDialog />
      </RoleProvider>
    </LicenseProvider>,
  );
  await userEvent.click(await screen.findByRole('button', { name: heading }));
}

const openUsers = (): Promise<void> => openPanel(<UsersSettings />, /users/i);
const openTokens = (): Promise<void> => openPanel(<ApiTokensSettings />, /api tokens/i);

const changes: { name: string; change: string; act: () => Promise<void> }[] = [
  {
    name: 'creating a user',
    change: 'POST /api/v1/users',
    act: async () => {
      await openUsers();
      await userEvent.type(await screen.findByTestId('new-username-input'), 'alice');
      await userEvent.type(screen.getByTestId('new-password-input'), 'a long passphrase');
      await userEvent.click(screen.getByTestId('create-user-button'));
    },
  },
  {
    name: 'changing a role',
    change: 'PATCH /api/v1/users/bob',
    act: async () => {
      await openUsers();
      await userEvent.selectOptions(await screen.findByTestId('role-select-bob'), 'admin');
    },
  },
  {
    name: 'deleting a user',
    change: 'DELETE /api/v1/users/bob',
    act: async () => {
      await openUsers();
      await userEvent.click(await screen.findByTestId('delete-user-bob'));
      await userEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete user' }),
      );
    },
  },
  {
    name: 'minting an API token',
    change: 'POST /api/v1/tokens',
    act: async () => {
      await openTokens();
      await userEvent.type(await screen.findByLabelText(/token name/i), 'monitoring');
      await userEvent.click(screen.getByRole('button', { name: /create token/i }));
    },
  },
  {
    name: 'revoking an API token',
    change: 'DELETE /api/v1/tokens/tok-1',
    act: async () => {
      await openTokens();
      await userEvent.click(await screen.findByRole('button', { name: 'Revoke' }));
      await userEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', { name: 'Revoke' }),
      );
    },
  },
];

describe.each(changes)('$name', ({ change, act }) => {
  it('asks for the password, then sends the change with the token', async () => {
    await act();
    await userEvent.type(await screen.findByTestId('step-up-password'), 'secret');
    await userEvent.click(screen.getByTestId('step-up-confirm'));

    await waitFor(() => {
      expect(sent).toEqual([
        { change, stepUp: null },
        { change, stepUp: 'grant-1' },
      ]);
    });
    expect(screen.queryByText(REFUSAL)).toBeNull();
  });

  it('sends nothing more and says why when the prompt is cancelled', async () => {
    await act();
    await userEvent.click(await screen.findByTestId('step-up-cancel'));

    expect(await screen.findByText(REFUSAL)).toBeInTheDocument();
    expect(sent).toEqual([{ change, stepUp: null }]);
  });
});
