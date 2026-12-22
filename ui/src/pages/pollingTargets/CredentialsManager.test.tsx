/**
 * The SNMP credential manager (#2523, #1799). A PUT is a full update and the
 * server never returns a secret, so an edit locks the kind and asks for the
 * secrets again; a delete the server refuses because a device still uses the
 * credential shows the server's reason and next step.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/client';
import type { UseDeviceCredentialsResult } from '../../hooks/useDeviceCredentials';
import type { Credentials } from '../../types/generated/device-credential-list-response';
import { CredentialsManager } from './CredentialsManager';

const vault = vi.hoisted(() => ({ current: null as unknown as UseDeviceCredentialsResult }));

vi.mock('../../hooks/useDeviceCredentials', () => ({
  useDeviceCredentials: (): UseDeviceCredentialsResult => vault.current,
}));

const community: Credentials = {
  id: 'cred-000000000001',
  clientId: 'c',
  name: 'core community',
  kind: 'v2c',
  createdAt: '',
  updatedAt: '',
  needsReentry: false,
};

const backupLogin: Credentials = {
  id: 'cred-000000000009',
  clientId: 'c',
  name: 'backup ssh',
  kind: 'ssh',
  sshUser: 'backup',
  createdAt: '',
  updatedAt: '',
  needsReentry: false,
};

beforeEach(() => {
  vault.current = {
    credentials: [community, backupLogin],
    loading: false,
    error: null,
    create: vi.fn().mockResolvedValue(community),
    replace: vi.fn().mockResolvedValue(community),
    remove: vi.fn().mockResolvedValue(undefined),
  };
});

function open(canWrite = true): void {
  render(<CredentialsManager canWrite={canWrite} onClose={vi.fn()} />);
}

describe('CredentialsManager', () => {
  it('lists SNMP credentials only: a form that does not model SSH cannot re-save one', () => {
    open();
    expect(screen.getByTestId(`credential-row-${community.id}`)).toBeInTheDocument();
    expect(screen.queryByTestId(`credential-row-${backupLogin.id}`)).not.toBeInTheDocument();
  });

  it('masks the community string and both v3 passphrases', async () => {
    open();
    await userEvent.click(screen.getByTestId('credential-add'));
    expect(screen.getByTestId('credential-community')).toHaveAttribute('type', 'password');

    await userEvent.selectOptions(screen.getByTestId('credential-kind'), 'v3');
    await userEvent.selectOptions(screen.getByTestId('credential-auth-proto'), 'SHA');
    await userEvent.selectOptions(screen.getByTestId('credential-priv-proto'), 'AES');
    expect(screen.getByTestId('credential-auth-secret')).toHaveAttribute('type', 'password');
    expect(screen.getByTestId('credential-priv-secret')).toHaveAttribute('type', 'password');
  });

  it('marks a credential Seed can no longer read', () => {
    vault.current.credentials = [{ ...community, needsReentry: true }];
    open();
    const row = screen.getByTestId(`credential-row-${community.id}`);
    expect(row).toHaveTextContent(/enter them again/i);
    expect(row).toHaveTextContent('Enter again');
  });

  it('adds a v2c credential with its community', async () => {
    open();
    await userEvent.click(screen.getByTestId('credential-add'));
    await userEvent.type(screen.getByTestId('credential-name'), 'lab');
    await userEvent.type(screen.getByTestId('credential-community'), 'public');
    await userEvent.click(screen.getByTestId('credential-save'));

    await waitFor(() =>
      expect(vault.current.create).toHaveBeenCalledWith({ name: 'lab', community: 'public' }),
    );
    expect(screen.getByTestId('credential-list')).toBeInTheDocument();
  });

  it('edits with the kind locked and refuses to save without the secret again', async () => {
    open();
    await userEvent.click(screen.getByTestId('credential-edit'));

    expect(screen.getByTestId('credential-name')).toHaveValue('core community');
    expect(screen.getByTestId('credential-kind')).toBeDisabled();

    await userEvent.click(screen.getByTestId('credential-save'));
    expect(screen.getByTestId('credential-form-error')).toHaveTextContent(/community string/i);
    expect(vault.current.replace).not.toHaveBeenCalled();

    await userEvent.type(screen.getByTestId('credential-community'), 'rotated');
    await userEvent.click(screen.getByTestId('credential-save'));
    await waitFor(() =>
      expect(vault.current.replace).toHaveBeenCalledWith(community.id, {
        name: 'core community',
        community: 'rotated',
      }),
    );
  });

  it('keeps a stored v3 protocol on edit, so a rename cannot strip its security', async () => {
    const legacy: Credentials = {
      id: 'cred-000000000003',
      clientId: 'c',
      name: 'legacy v3',
      kind: 'v3',
      securityLevel: 'authPriv',
      snmpV3User: 'noc',
      snmpV3AuthProto: 'MD5',
      snmpV3PrivProto: 'AES256C',
      createdAt: '',
      updatedAt: '',
      needsReentry: false,
    };
    vault.current.credentials = [legacy];
    open();
    await userEvent.click(screen.getByTestId('credential-edit'));

    expect(screen.getByTestId('credential-auth-proto')).toHaveValue('MD5');
    expect(screen.getByTestId('credential-priv-proto')).toHaveValue('AES256C');
    await userEvent.click(screen.getByTestId('credential-save'));
    expect(screen.getByTestId('credential-form-error')).toHaveTextContent(/passphrase/i);

    await userEvent.type(screen.getByTestId('credential-auth-secret'), 'auth-pass');
    await userEvent.type(screen.getByTestId('credential-priv-secret'), 'priv-pass');
    await userEvent.click(screen.getByTestId('credential-save'));
    await waitFor(() =>
      expect(vault.current.replace).toHaveBeenCalledWith(legacy.id, {
        name: 'legacy v3',
        snmpV3User: 'noc',
        snmpV3AuthProto: 'MD5',
        snmpV3AuthSecret: 'auth-pass',
        snmpV3PrivProto: 'AES256C',
        snmpV3PrivSecret: 'priv-pass',
      }),
    );
  });

  it('refuses v3 privacy without authentication', async () => {
    open();
    await userEvent.click(screen.getByTestId('credential-add'));
    await userEvent.type(screen.getByTestId('credential-name'), 'noc');
    await userEvent.selectOptions(screen.getByTestId('credential-kind'), 'v3');
    await userEvent.type(screen.getByTestId('credential-user'), 'noc');
    await userEvent.selectOptions(screen.getByTestId('credential-priv-proto'), 'AES');
    await userEvent.click(screen.getByTestId('credential-save'));

    expect(screen.getByTestId('credential-form-error')).toHaveTextContent(/authentication/i);
    expect(vault.current.create).not.toHaveBeenCalled();
  });

  it('shows the server reason and next step when a device still uses the credential', async () => {
    vault.current.remove = vi.fn().mockRejectedValue(
      new ApiError(
        409,
        {
          code: 'conflict',
          message: 'Credential is still referenced by a polling, backup or inventory target.',
          hint: 'Point those targets at another credential or delete them, then delete this credential.',
        },
        null,
      ),
    );
    open();
    await userEvent.click(screen.getByTestId('credential-delete'));
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }));

    const reason = await screen.findByTestId('credential-delete-error');
    expect(reason).toHaveTextContent(/still referenced/);
    expect(reason).toHaveTextContent(/Point those targets at another credential/);
    expect(vault.current.remove).toHaveBeenCalledWith(community.id);
  });

  // The shared Button keeps a disabled control focusable (aria-disabled) so
  // its reason can be read.
  it('is read-only for a viewer', () => {
    open(false);
    for (const id of ['credential-add', 'credential-edit', 'credential-delete']) {
      expect(screen.getByTestId(id)).toHaveAttribute('aria-disabled', 'true');
    }
  });
});
