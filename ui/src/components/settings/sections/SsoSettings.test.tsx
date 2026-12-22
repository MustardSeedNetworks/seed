/**
 * SsoSettings.test.tsx — the single sign-on provider list (msn-owner-decisions §33).
 *
 * PUT /sso/settings replaces the whole list and the server never returns a
 * client secret, so the page must send back every stored provider as it holds
 * it, with an empty secret meaning "keep the stored one".
 */

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
const mockPut = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
vi.mock('../../../api/client', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
    put: (path: string, body: unknown): Promise<unknown> => mockPut(path, body),
  },
}));
const features = vi.hoisted(() => ({ list: ['sso'] }));
vi.mock('../../../contexts/LicenseContext', () => ({
  useLicense: (): { status: { features: string[] } } => ({ status: { features: features.list } }),
}));

const { SsoSettings } = await import('./SsoSettings');

const STORED = {
  id: 'corp',
  displayName: 'Corp',
  enabled: true,
  issuer: 'https://idp.example.test/',
  clientId: 'stored-client-id',
  hasClientSecret: true,
  clientSecretNeedsReentry: false,
  redirectUrl: 'https://seed.example.test/api/v1/sso/callback',
  scopes: [],
  groupsClaim: '',
  roleMap: [{ group: 'seed-ops', role: 'operator' }],
};

async function open(): Promise<void> {
  render(<SsoSettings />);
  await userEvent.click(await screen.findByRole('button', { name: /single sign-on/i }));
}

beforeEach(() => {
  features.list = ['sso'];
  mockGet.mockResolvedValue({ providers: [STORED] });
  mockPut.mockResolvedValue({});
});

afterEach(() => {
  vi.clearAllMocks();
});

describe('SsoSettings', () => {
  it('shows the stored provider and its role map without the secret', async () => {
    await open();

    await waitFor(() =>
      expect(screen.getByTestId('sso-client-id-corp')).toHaveValue('stored-client-id'),
    );
    expect(screen.getByTestId('sso-client-secret-corp')).toHaveValue('');
    expect(screen.getByTestId('sso-client-secret-corp')).toHaveAttribute(
      'placeholder',
      'A secret is stored; type to replace it',
    );
    expect(screen.getByTestId('sso-id-corp')).toBeDisabled();
    expect(screen.getByTestId('sso-group-corp-0')).toHaveValue('seed-ops');
  });

  it('asks for a secret Seed can no longer read until one is typed', async () => {
    mockGet.mockResolvedValue({ providers: [{ ...STORED, clientSecretNeedsReentry: true }] });
    await open();

    expect(await screen.findByText(/can no longer read the stored value/i)).toBeInTheDocument();
    await userEvent.type(screen.getByTestId('sso-client-secret-corp'), 'x');
    expect(screen.queryByText(/can no longer read the stored value/i)).toBeNull();
  });

  it('re-saves the stored provider and leaves the secret to the server', async () => {
    await open();
    await waitFor(() => expect(screen.getByTestId('sso-save')).toBeEnabled());
    await userEvent.click(screen.getByTestId('sso-save'));

    await waitFor(() => expect(mockPut).toHaveBeenCalledTimes(1));
    expect(mockPut).toHaveBeenCalledWith('/api/v1/sso/settings', {
      providers: [{ ...STORED, clientSecret: '' }],
    });
  });

  it('adds a provider with a group mapping', async () => {
    mockGet.mockResolvedValue({ providers: [] });
    await open();
    await userEvent.click(await screen.findByTestId('sso-add-provider'));
    await userEvent.type(screen.getByTestId('sso-issuer-idp-1'), 'https://auth.example.test/');
    await userEvent.type(screen.getByTestId('sso-client-id-idp-1'), 'seed');
    await userEvent.type(screen.getByTestId('sso-client-secret-idp-1'), 's3cret');
    await userEvent.click(screen.getByTestId('sso-add-mapping-idp-1'));
    await userEvent.type(screen.getByTestId('sso-group-idp-1-0'), 'netops');
    await userEvent.click(screen.getByTestId('sso-save'));

    await waitFor(() => expect(mockPut).toHaveBeenCalledTimes(1));
    const [, body] = mockPut.mock.calls[0] ?? [];
    expect(body).toMatchObject({
      providers: [
        {
          id: 'idp-1',
          issuer: 'https://auth.example.test/',
          clientId: 'seed',
          clientSecret: 's3cret',
          redirectUrl: `${window.location.origin}/api/v1/sso/callback`,
          roleMap: [{ group: 'netops', role: 'viewer' }],
        },
      ],
    });
  });

  it('says single sign-on is Pro and asks the server for nothing below it', async () => {
    features.list = [];
    await open();

    expect(await screen.findByText('Single sign-on needs a Pro license.')).toBeInTheDocument();
    expect(mockGet).not.toHaveBeenCalled();
    expect(screen.getByTestId('sso-add-provider')).toBeDisabled();
  });
});
