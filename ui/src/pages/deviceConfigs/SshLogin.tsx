/**
 * SshLogin: choose the SSH login a backup or a push signs in with. A device
 * may be the first to need one, so a new login can be stored in place.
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

/** The select's value for "store a new SSH login". */
const NEW_LOGIN = 'new';

interface LoginDraft {
  name: string;
  user: string;
  password: string;
}

export interface SshLogin {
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

export function useSshLogin({
  current = '',
  exclude,
}: {
  current?: string;
  /** A credential that may not be chosen. */
  exclude?: string;
}): SshLogin {
  const vault = useDeviceCredentials();
  const [picked, setPicked] = useState(current);
  const [draft, setDraft] = useState<LoginDraft>({ name: '', user: '', password: '' });
  // A login stored by this form, which the vault list read on open lacks.
  const [added, setAdded] = useState<Credentials | null>(null);

  // The service refuses any other kind (checkSSHCredential).
  const stored = [
    ...vault.credentials.filter((c) => c.kind === 'ssh' && c.id !== exclude),
    ...(added ? [added] : []),
  ];
  // With no SSH login stored, storing one is the only way forward.
  const credential = picked || (!vault.loading && stored.length === 0 ? NEW_LOGIN : '');

  async function resolve(): Promise<string> {
    if (credential !== NEW_LOGIN) {
      return credential;
    }
    const body: DeviceCredentialRequest = {
      name: draft.name.trim(),
      sshUser: draft.user.trim(),
      sshPassword: draft.password,
    };
    const saved = await api.post<Credentials>('/api/v1/device-credentials', body);
    // A retry after the device is refused must not store the login twice.
    setAdded(saved);
    setPicked(saved.id);
    return saved.id;
  }

  return {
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

export function SshLoginFields({
  login,
  testId,
}: {
  login: SshLogin;
  testId: string;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  return (
    <>
      <FormField
        label={t('deviceConfigs.form.credential')}
        {...(login.error
          ? { error: t('deviceConfigs.form.credentialsLoadFailed', { reason: login.error }) }
          : login.stored.find((c) => c.id === login.credential)?.needsReentry
            ? { error: t('deviceConfigs.form.loginNeedsReentry') }
            : {})}
      >
        {(control) => (
          <Select
            {...control}
            value={login.credential}
            onValueChange={login.pick}
            disabled={login.loading}
            placeholder={
              login.loading ? t('common:status.loading') : t('deviceConfigs.form.credentialPick')
            }
            options={[
              ...login.stored.map((c) => ({
                value: c.id,
                label: c.sshUser ? `${c.name} (${c.sshUser})` : c.name,
              })),
              { value: NEW_LOGIN, label: t('deviceConfigs.form.credentialNew') },
            ]}
            data-testid={`${testId}-credential`}
          />
        )}
      </FormField>
      {login.credential === NEW_LOGIN ? (
        <fieldset data-testid={`${testId}-new-login`} className="space-y-3">
          <legend className="mb-1.5 text-xs text-text-muted">
            {t('deviceConfigs.form.newLoginHint')}
          </legend>
          <FormField label={t('deviceConfigs.form.loginName')} required>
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
          <FormField label={t('deviceConfigs.form.loginUser')} required>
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
          <FormField label={t('deviceConfigs.form.loginPassword')} required>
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
