/**
 * VaultLogin: choose the login Seed signs in to a device with, from the
 * credential vault. A device may be the first to need one, so a new login can
 * be stored in place.
 */

import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api/client';
import { useDeviceCredentials } from '../../hooks/useDeviceCredentials';
import type { Credentials } from '../../types/generated/device-credential-list-response';
import type { DeviceCredentialRequest } from '../../types/generated/device-credential-request';

/** A login over SSH, or to Windows over WinRM. */
export type LoginKind = 'ssh' | 'winrm';

/** The select's value for "store a new login". */
const NEW_LOGIN = 'new';

interface LoginDraft {
  name: string;
  user: string;
  password: string;
}

const EMPTY_DRAFT: LoginDraft = { name: '', user: '', password: '' };

export interface VaultLogin {
  kind: LoginKind;
  /** The chosen credential's id, NEW_LOGIN, or empty while none is chosen. */
  credential: string;
  pick: (credential: string) => void;
  stored: Credentials[];
  draft: LoginDraft;
  setDraft: (draft: LoginDraft) => void;
  loading: boolean;
  error: string | null;
  /** The credential's id, storing the new login first when there is one. */
  resolve: () => Promise<string>;
}

export function useVaultLogin({
  kind,
  current = '',
  exclude,
}: {
  kind: LoginKind;
  current?: string;
  /** A credential that may not be chosen. */
  exclude?: string;
}): VaultLogin {
  const vault = useDeviceCredentials();
  const [picked, setPicked] = useState(current);
  const [draft, setDraft] = useState(EMPTY_DRAFT);
  // A login stored by this form, which the vault list read on open lacks.
  const [added, setAdded] = useState<Credentials | null>(null);

  // The services refuse a login of another kind.
  const stored = [
    ...vault.credentials.filter((c) => c.kind === kind && c.id !== exclude),
    ...(added ? [added] : []),
  ];
  // With no such login stored, storing one is the only way forward.
  const credential = picked || (!vault.loading && stored.length === 0 ? NEW_LOGIN : '');

  async function resolve(): Promise<string> {
    if (credential !== NEW_LOGIN) {
      return credential;
    }
    const name = draft.name.trim();
    const user = draft.user.trim();
    const body: DeviceCredentialRequest =
      kind === 'ssh'
        ? { name, sshUser: user, sshPassword: draft.password }
        : { name, winrmUser: user, winrmPassword: draft.password };
    const saved = await api.post<Credentials>('/api/v1/device-credentials', body);
    // A retry after the device is refused must not store the login twice.
    setAdded(saved);
    setPicked(saved.id);
    setDraft(EMPTY_DRAFT);
    return saved.id;
  }

  return {
    kind,
    credential,
    pick: setPicked,
    stored,
    draft,
    setDraft,
    loading: vault.loading,
    error: vault.error,
    resolve,
  };
}

function loginLabel(c: Credentials): string {
  const user = c.sshUser ?? c.winrmUser;
  return user ? `${c.name} (${user})` : c.name;
}

export function VaultLoginFields({
  login,
  testId,
}: {
  login: VaultLogin;
  testId: string;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  return (
    <>
      <FormField
        label={t(`vaultLogin.label.${login.kind}`)}
        {...(login.error
          ? { error: t('vaultLogin.loadFailed', { reason: login.error }) }
          : login.stored.find((c) => c.id === login.credential)?.needsReentry
            ? {
                error: t('vaultLogin.needsReentry', {
                  newLogin: t(`vaultLogin.new.${login.kind}`),
                }),
              }
            : {})}
      >
        {(control) => (
          <Select
            {...control}
            value={login.credential}
            onValueChange={login.pick}
            disabled={login.loading}
            placeholder={login.loading ? t('common:status.loading') : t('vaultLogin.pick')}
            options={[
              ...login.stored.map((c) => ({
                value: c.id,
                label: loginLabel(c),
              })),
              { value: NEW_LOGIN, label: t(`vaultLogin.new.${login.kind}`) },
            ]}
            data-testid={`${testId}-credential`}
          />
        )}
      </FormField>
      {login.credential === NEW_LOGIN ? (
        <fieldset data-testid={`${testId}-new-login`} className="space-y-3">
          <legend className="mb-1.5 text-xs text-text-muted">{t('vaultLogin.newHint')}</legend>
          <FormField label={t('vaultLogin.name')} required>
            {(control) => (
              <Input
                {...control}
                value={login.draft.name}
                onChange={(e): void => login.setDraft({ ...login.draft, name: e.target.value })}
                required
                data-testid={`${testId}-login-name`}
              />
            )}
          </FormField>
          <FormField
            label={t('vaultLogin.user')}
            {...(login.kind === 'winrm' ? { hint: t('vaultLogin.userHint') } : {})}
            required
          >
            {(control) => (
              <Input
                {...control}
                value={login.draft.user}
                onChange={(e): void => login.setDraft({ ...login.draft, user: e.target.value })}
                required
                autoComplete="off"
                data-testid={`${testId}-login-user`}
              />
            )}
          </FormField>
          <FormField label={t('vaultLogin.password')} required>
            {(control) => (
              <Input
                {...control}
                type="password"
                value={login.draft.password}
                onChange={(e): void => login.setDraft({ ...login.draft, password: e.target.value })}
                required
                autoComplete="new-password"
                data-testid={`${testId}-login-password`}
              />
            )}
          </FormField>
        </fieldset>
      ) : null}
    </>
  );
}
