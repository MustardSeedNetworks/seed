/**
 * A new token can only look unless someone picks more, and never offers more
 * than the caller's own role.
 */

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { LicenseProvider } from '../../../contexts/LicenseContext';
import { RoleProvider } from '../../../contexts/RoleContext';
import i18n from '../../../i18n';
import { ApiTokensSettings } from './ApiTokensSettings';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
const mockPost = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
let role = 'admin';

vi.mock('../../../api/client', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
    post: (path: string, body: unknown): Promise<unknown> => mockPost(path, body),
  },
  setActionRefusedCallback: (): void => undefined,
}));
vi.mock('../../../api', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
    post: (path: string, body: unknown): Promise<unknown> => mockPost(path, body),
  },
}));

beforeEach(async () => {
  await i18n.changeLanguage('en');
  mockGet.mockReset();
  mockPost.mockReset();
  mockPost.mockResolvedValue({ id: 'tok-2', token: 'sd_pat_x' });
  role = 'admin';
  mockGet.mockImplementation((path: string) => {
    if (path.includes('/users/me')) {
      return Promise.resolve({ username: 'u', role, isActive: true });
    }
    if (path.includes('/license')) {
      return Promise.resolve({ tier: 'Pro', canMintTokens: true });
    }
    return Promise.resolve([
      { id: 'tok-1', name: 'monitoring', prefix: 'seed_ab', createdAt: '2026-01-02T03:04:05Z' },
      {
        id: 'tok-3',
        name: 'deploy',
        prefix: 'seed_cd',
        createdAt: '2026-01-02T03:04:05Z',
        scope: 'operator',
      },
    ]);
  });
});

afterEach(() => {
  vi.clearAllMocks();
});

async function openPanel(): Promise<void> {
  render(
    <LicenseProvider isAuthenticated={true}>
      <RoleProvider isAuthenticated={true}>
        <ApiTokensSettings />
      </RoleProvider>
    </LicenseProvider>,
  );
  await userEvent.click(await screen.findByRole('button', { name: /api tokens/i }));
}

describe('ApiTokensSettings access', () => {
  it('creates a viewer token by default', async () => {
    await openPanel();
    await userEvent.type(await screen.findByLabelText('Token name'), 'prometheus');
    await userEvent.click(screen.getByRole('button', { name: 'Create token' }));

    await waitFor(() => {
      expect(mockPost).toHaveBeenCalledWith('/api/v1/tokens', {
        name: 'prometheus',
        scope: 'viewer',
      });
    });
  });

  it('sends the access that was picked', async () => {
    await openPanel();
    await userEvent.type(await screen.findByLabelText('Token name'), 'deploy');
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Access' }), 'Operator');
    await userEvent.click(screen.getByRole('button', { name: 'Create token' }));

    await waitFor(() => {
      expect(mockPost).toHaveBeenCalledWith('/api/v1/tokens', {
        name: 'deploy',
        scope: 'operator',
      });
    });
  });

  it('does not offer an operator administrator access', async () => {
    role = 'operator';
    await openPanel();
    const offered = (await screen.findAllByRole('option')).map((option) => option.textContent);
    expect(offered).toEqual(['Viewer', 'Operator']);
  });

  it('says what each token may do', async () => {
    await openPanel();
    expect(
      await screen.findByRole('cell', { name: /Access\s*None: this token no longer works/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: /Access\s*Operator/ })).toBeInTheDocument();
  });
});
